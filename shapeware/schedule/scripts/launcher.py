#!/usr/bin/env python3
"""Drive the ClassGo Classes & Schedule HTTP surface against a disposable e2efake process."""

import csv
import datetime as dt
import hashlib
import hmac
import http.client
import json
import os
import re
import secrets
import shutil
import signal
import socket
import sqlite3
import stat
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
IMPL = Path(os.environ["SCHEDULE_IMPL"])
BIN = Path(os.environ["SCHEDULE_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-schedule-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
OWNER = STATE / "owner.cookie"
STUDENT_LAN = STATE / "student-lan.cookie"
DB = STATE / "classgo.db"

os.umask(0o077)

SECTIONS = {
    "admin-page": [("GET", "/admin/schedule")],
    "admin-api": [
        ("GET", "/api/v1/schedule/today"),
        ("GET", "/api/v1/schedule/week"),
        ("GET", "/api/v1/schedule/conflicts"),
    ],
    "dashboard-read": [
        ("GET", "/api/dashboard/my-classes"),
        ("GET", "/api/dashboard/classes"),
        ("GET", "/api/dashboard/rooms"),
    ],
    "dashboard-write": [
        ("POST", "/api/dashboard/enroll"),
        ("POST", "/api/dashboard/unenroll"),
        ("POST", "/api/dashboard/schedule"),
        ("POST", "/api/dashboard/schedule/delete"),
    ],
}

ROSTER_EMAIL_ENTITIES = {
    "student": ("students.csv", "S001"),
    "student2": ("students.csv", "S003"),
    "parent": ("parents.csv", "P001"),
    "parent2": ("parents.csv", "P002"),
    "teacher": ("teachers.csv", "T01"),
    "teacher2": ("teachers.csv", "T02"),
}


def emit(value):
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))


def db_query(sql, params=()):
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        return db.execute(sql, params).fetchall()


def identities():
    return json.loads((STATE / "identities.json").read_text())


def set_csv_email(csv_path, entity_id, new_email):
    with csv_path.open(newline="") as file:
        rows = list(csv.reader(file))
    col = rows[0].index("email")
    for row in rows[1:]:
        if row[0] == entity_id:
            row[col] = new_email
    with csv_path.open("w", newline="") as file:
        csv.writer(file).writerows(rows)


def seed():
    suffix = f"{secrets.token_hex(8)}.invalid"
    roles = list(ROSTER_EMAIL_ENTITIES.keys()) + ["admin", "cloud-super"]
    emails = {role: f"{role}@{suffix}" for role in roles}
    (STATE / "identities.json").write_text(json.dumps(emails))
    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")
    with (DATA / "csv/rooms.csv").open("a") as rooms:
        rooms.write((HERE / "scripts/seed/rooms.csv").read_text())
    for role, (fname, eid) in ROSTER_EMAIL_ENTITIES.items():
        set_csv_email(DATA / "csv" / fname, eid, emails[role])
    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "Schedule Spec",
        "pin_mode": "off",
        "administrators": [
            {"username": secrets.token_hex(8), "email": emails["admin"], "role": "admin"},
            {"username": secrets.token_hex(8), "email": emails["cloud-super"], "role": "superadmin"},
        ],
        "outpost": {"sso": True, "sso_secret": secrets.token_hex(32)},
    }
    (RUN / "config.json").write_text(json.dumps(config))


def check_state():
    if STATE.is_symlink():
        raise ValueError("the synthetic state directory cannot be a symlink")
    if STATE.exists():
        info = STATE.stat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
            raise ValueError("the synthetic state directory must be private to the current user")


def status():
    if not CONTROL.exists():
        return {"running": False}
    return {"running": True, "url": f"http://localhost:{server()['port']}/"}


def server():
    return json.loads(CONTROL.read_text())


def supervise():
    state = server()
    env = {
        **os.environ,
        "HOME": str(STATE / "home"),
        "CLASSGO_E2E_FAKE_ADMIN_PASS": state["password"],
        "TZ": "UTC",
    }
    command = [
        str(BIN / "classgo-schedule"), "--port", str(state["port"]),
        "--data-dir", str(DATA), "--db", str(DB),
        "--backup-dir", str(STATE / "backups"),
        "--export-dir", str(STATE / "exports"),
        "--report-dir", str(STATE / "reports"),
    ]
    if sys.platform == "darwin":
        profile = ('(version 1)(allow default)'
                   '(deny network-inbound (remote ip "*:*"))'
                   '(allow network-inbound (remote ip "localhost:*"))')
        command = ["sandbox-exec", "-p", profile, *command]
    with (STATE / "server.log").open("wb") as log:
        process = subprocess.Popen(command, env=env, cwd=RUN, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 1800
            while CONTROL.exists() and time.monotonic() < deadline and process.poll() is None:
                time.sleep(0.05)
        finally:
            if process.poll() is None:
                process.send_signal(signal.SIGTERM)
                try:
                    process.wait(timeout=6)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait()
            CONTROL.unlink(missing_ok=True)
            (STATE / "starting").unlink(missing_ok=True)


def serve():
    if sys.platform != "darwin" or not shutil.which("sandbox-exec"):
        raise ValueError("serving requires the macOS loopback sandbox")
    if CONTROL.exists():
        return status()["url"]
    STATE.mkdir(mode=0o700, exist_ok=True)
    if not RUN.exists():
        seed()
    for _ in range(3):
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        control = {"port": port, "password": secrets.token_hex(32)}
        CONTROL.write_text(json.dumps(control))
        pending = STATE / "starting"
        pending.touch()
        process = subprocess.Popen(
            [sys.executable, __file__, "supervise"],
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            start_new_session=True,
        )
        until = time.monotonic() + 4
        while time.monotonic() < until and process.poll() is None and CONTROL.exists():
            try:
                response, _ = request("anonymous", "GET", "/api/version")
                if response.status == 200:
                    break
            except (OSError, http.client.HTTPException):
                pass
            time.sleep(0.04)
        else:
            CONTROL.unlink(missing_ok=True)
            process.wait(timeout=8)
            continue

        try:
            if not (STATE / "seeded").exists():
                today = dt.datetime.now(dt.timezone.utc).date()
                monday = today - dt.timedelta(days=today.weekday())
                with sqlite3.connect(DB) as db:
                    db.executescript((HERE / "scripts/seed/state.sql").read_text())
                    db.execute(
                        "INSERT INTO timeoff (user_id, user_type, date, type, schedule_type, hours, notes, created_by) "
                        "VALUES ('T01', 'teacher', ?, 'sick', 'class', 4, 'Synthetic timeoff fixture', 'spec')",
                        (monday.isoformat(),),
                    )
                (STATE / "seeded").touch()
            body = {"username": subprocess.check_output(["id", "-un"], text=True).strip(),
                    "password": control["password"]}
            response, data = request("anonymous", "POST", "/admin/api/login", json.dumps(body).encode())
            if response.status != 200 or not json.loads(data)["ok"]:
                raise ValueError("sandbox admin login failed")
            cookie = response.getheader("Set-Cookie")
            if not cookie:
                raise ValueError("sandbox admin response lacks session cookie")
            OWNER.write_text(cookie.split(";", 1)[0])

            stu_pw = secrets.token_hex(16)
            stu_body = {"action": "setup", "email": identities()["student"], "password": stu_pw}
            response, data = request("anonymous", "POST", "/api/login", json.dumps(stu_body).encode())
            if response.status != 200 or not json.loads(data).get("ok"):
                raise ValueError("sandbox student LAN setup failed")
            stu_cookie = response.getheader("Set-Cookie")
            if not stu_cookie:
                raise ValueError("sandbox student response lacks session cookie")
            STUDENT_LAN.write_text(stu_cookie.split(";", 1)[0])
            return status()["url"]
        except BaseException:
            stop()
            raise
    raise ValueError("server startup failed; inspect the synthetic server log")


def stop():
    CONTROL.unlink(missing_ok=True)
    for _ in range(160):
        if not (STATE / "starting").exists():
            OWNER.unlink(missing_ok=True)
            STUDENT_LAN.unlink(missing_ok=True)
            return
        time.sleep(0.05)
    raise ValueError("server did not stop")


def signed_identity(email):
    prefix = "/fixture/schedule"
    stamp = str(int(time.time()))
    secret = json.loads((RUN / "config.json").read_text())["outpost"]["sso_secret"]
    payload = "\n".join([email, "user", prefix, stamp])
    signature = hmac.new(secret.encode(), payload.encode(), hashlib.sha256).hexdigest()
    return {
        "X-Forwarded-Prefix": prefix,
        "X-Periscope-User": email,
        "X-Periscope-Role": "user",
        "Remote-User": email,
        "X-Outpost-Identity-Ts": stamp,
        "X-Outpost-Identity-Sig": signature,
    }


def request(role, method, path, body=None, content_type="application/json"):
    if not path.startswith("/") or path.startswith("//"):
        raise ValueError("expected a path on the synthetic server")
    headers = {}
    if role == "owner":
        headers["Cookie"] = OWNER.read_text()
    elif role == "student-lan":
        headers["Cookie"] = STUDENT_LAN.read_text()
    elif role == "stale":
        headers["Cookie"] = "classgo_session=invalid-expired-token"
    elif role == "forwarded":
        headers["X-Forwarded-Prefix"] = "/fixture/schedule"
    elif role in {"student", "student2", "parent", "parent2", "teacher", "teacher2", "admin", "cloud-super"}:
        headers.update(signed_identity(identities()[role]))
    elif role != "anonymous":
        raise ValueError("unknown fixture identity")
    if body is not None:
        headers["Content-Type"] = content_type
    conn = http.client.HTTPConnection("127.0.0.1", server()["port"], timeout=2)
    try:
        conn.request(method, path, body, headers)
        response = conn.getresponse()
        return response, response.read()
    finally:
        conn.close()


def http_view(response, body):
    media = response.getheader("Content-Type", "")
    result = {
        "status": response.status,
        "type": media,
        "cache": response.getheader("Cache-Control"),
        "location": response.getheader("Location"),
    }
    if media == "application/json":
        result["body"] = json.loads(body)
    elif media.startswith("text/plain"):
        result["body"] = body.decode().rstrip("\n")
    return result


def gate_view(path, response, body):
    view = http_view(response, body)
    if response.status == 200 and isinstance(view.get("body"), list):
        items = view.pop("body")
        if path in {"/api/v1/schedule/today", "/api/v1/schedule/conflicts"}:
            view["non_empty"] = len(items) > 0
        else:
            view["count"] = len(items)
    return view


def post_example(role, path, name):
    example_path = HERE / name
    if not re.fullmatch(r"examples/[\w.-]+", name) or not example_path.is_file():
        raise ValueError("choose a JSON fixture from examples")
    return http_view(*request(role, "POST", path, example_path.read_bytes()))


def mask_session(sess, monday):
    d = dt.date.fromisoformat(sess["date_str"])
    offset = (d - monday).days
    if not (0 <= offset <= 6):
        raise ValueError(f"session date {sess['date_str']} outside current week")
    if not sess["date"].startswith(sess["date_str"] + "T"):
        raise ValueError(f"session date timestamp {sess['date']} mismatches {sess['date_str']}")
    out = dict(sess)
    out["date_str"] = f"<WEEK+{offset}>"
    out["date"] = f"<WEEK+{offset}>T00:00:00Z"
    return out


def week_view(role, path="/api/v1/schedule/week"):
    response, body = request(role, "GET", path)
    view = http_view(response, body)
    if response.status == 200:
        today = dt.datetime.now(dt.timezone.utc).date()
        monday = today - dt.timedelta(days=today.weekday())
        view["body"] = [mask_session(s, monday) for s in view["body"]]
    return view


def today_check(role, path="/api/v1/schedule/today"):
    response, body = request(role, "GET", path)
    view = http_view(response, body)
    if response.status != 200:
        return view
    today = dt.datetime.now(dt.timezone.utc).date()
    today_str = today.isoformat()
    today_day = today.strftime("%A")
    sessions = view["body"]
    all_dates_today = all(
        s["date_str"] == today_str
        and s["day_of_week"] == today_day
        and s["date"].startswith(today_str + "T")
        for s in sessions
    )
    w_resp, w_body = request(role, "GET", "/api/v1/schedule/week")
    if w_resp.status != 200:
        raise ValueError("week lookup failed during today check")
    week_today_ids = sorted(s["schedule_id"] for s in json.loads(w_body) if s["date_str"] == today_str)
    today_ids = sorted(s["schedule_id"] for s in sessions)
    return {
        "status": view["status"],
        "type": view["type"],
        "cache": view["cache"],
        "has_sessions": len(sessions) > 0,
        "all_dates_today": all_dates_today,
        "matches_week_today": today_ids == week_today_ids,
    }


def probe_today(action):
    today = dt.datetime.now(dt.timezone.utc).date()
    today_day = today.strftime("%A")
    today_str = today.isoformat()
    if action == "create":
        payload = {
            "day_of_week": today_day,
            "start_time": "08:00",
            "end_time": "08:45",
            "room_id": "R04",
            "subject": "Today Probe",
            "student_ids": "S001",
            "effective_from": today_str,
            "effective_until": today_str,
            "type": "class",
        }
        resp, data = request("teacher", "POST", "/api/dashboard/schedule", json.dumps(payload).encode())
        res = http_view(resp, data)
        if resp.status != 200 or not res["body"].get("ok"):
            return res
        sid = res["body"]["id"]
        (STATE / "probe-id").write_text(sid)
        t_resp, t_data = request("owner", "GET", "/api/v1/schedule/today")
        in_today = any(s["schedule_id"] == sid and s["subject"] == "Today Probe" for s in json.loads(t_data))
        return {"status": resp.status, "id": sid, "in_today": in_today}
    if action == "delete":
        sid = (STATE / "probe-id").read_text().strip()
        resp, data = request("teacher", "POST", "/api/dashboard/schedule/delete", json.dumps({"id": sid}).encode())
        res = http_view(resp, data)
        t_resp, t_data = request("owner", "GET", "/api/v1/schedule/today")
        in_today = any(s["schedule_id"] == sid for s in json.loads(t_data))
        return {"status": resp.status, "ok": res["body"].get("ok"), "in_today": in_today}
    raise ValueError("probe-today action must be create or delete")


def conflicts_view(role):
    response, body = request(role, "GET", "/api/v1/schedule/conflicts")
    view = http_view(response, body)
    if response.status != 200:
        return view
    today = dt.datetime.now(dt.timezone.utc).date()
    window_end = today + dt.timedelta(days=28)
    counts = {}
    all_in_window = True
    for c in view["body"]:
        s1 = c["session1"]
        s2 = c["session2"]
        d1 = dt.date.fromisoformat(s1["date_str"])
        d2 = dt.date.fromisoformat(s2["date_str"])
        if d1 != d2 or not (today <= d1 <= window_end):
            all_in_window = False
        if s1["date_str"] not in c["detail"]:
            all_in_window = False
        s1_masked = dict(s1, date_str="<DATE>", date="<DATE_TS>")
        s2_masked = dict(s2, date_str="<DATE>", date="<DATE_TS>")
        detail_masked = c["detail"].replace(s1["date_str"], "<DATE>")
        key = (c["type"], s1["schedule_id"], s2["schedule_id"], detail_masked)
        if key not in counts:
            counts[key] = {
                "count": 0,
                "conflict": {
                    "type": c["type"],
                    "session1": s1_masked,
                    "session2": s2_masked,
                    "detail": detail_masked,
                },
            }
        counts[key]["count"] += 1
    ordered = [counts[k]["conflict"] for k in sorted(counts)]
    counts_valid = all(4 <= counts[k]["count"] <= 5 for k in counts)
    return {
        "status": view["status"],
        "type": view["type"],
        "cache": view["cache"],
        "all_dates_in_29d_window": all_in_window,
        "all_counts_4_or_5": counts_valid,
        "conflicts": ordered,
    }


def schedule_row(schedule_id):
    rows = db_query(
        "SELECT id, day_of_week, start_time, end_time, COALESCE(teacher_id,''), COALESCE(room_id,''), "
        "COALESCE(subject,''), COALESCE(student_ids,''), COALESCE(effective_from,''), COALESCE(effective_until,''), "
        "COALESCE(type,''), deleted, deleted_at IS NULL, COALESCE(deleted_by,'') "
        "FROM schedules WHERE id = ?",
        (schedule_id,),
    )
    cols = (
        "id", "day_of_week", "start_time", "end_time", "teacher_id", "room_id",
        "subject", "student_ids", "effective_from", "effective_until",
        "type", "deleted", "deleted_at_is_null", "deleted_by",
    )
    return [dict(zip(cols, row)) for row in rows]


def gotest(package, name):
    if package not in {".", "./internal/scheduling"} or not re.fullmatch(r"Test\w+", name, re.ASCII):
        raise ValueError("expected one Go package and top-level test name")
    test_bin = "test-root" if package == "." else "test-scheduling"
    with tempfile.TemporaryDirectory(prefix="schedule-gotest-") as scratch:
        if package == ".":
            shutil.copytree(IMPL / "templates", Path(scratch) / "templates")
            shutil.copytree(IMPL / "data/csv.example", Path(scratch) / "data/csv.example")
        result = subprocess.run(
            [str(BIN / test_bin), "-test.v", "-test.count=1", f"-test.run=^{name}$"],
            env={**os.environ, "HOME": scratch}, cwd=scratch, capture_output=True, text=True,
        )
    if result.returncode or len(re.findall(rf"^--- PASS: {name} ", result.stdout, re.M)) != 1:
        print(f"FAIL {name}")
        return 1
    print(f"PASS {name}")
    return 0


def main():
    check_state()
    match sys.argv[1:]:
        case ["status", "--json"]:
            emit(status())
        case ["serve"]:
            print(serve())
        case ["supervise"]:
            supervise()
        case ["stop"]:
            stop()
            print("stopped")
        case ["gates", role, section, "--json"]:
            out = {}
            for method, path in SECTIONS[section]:
                body = b"{}" if method == "POST" else None
                out[path] = gate_view(path, *request(role, method, path, body))
            emit(out)
        case ["class-item", role, schedule_id, "--json"]:
            resp, body = request(role, "GET", "/api/dashboard/classes")
            view = http_view(resp, body)
            if resp.status != 200:
                emit(view)
            else:
                matches = [c for c in view["body"] if c["id"] == schedule_id]
                emit({"status": view["status"], "item": matches[0] if matches else None})
        case ["class-item", role, schedule_id, query, "--json"]:
            resp, body = request(role, "GET", f"/api/dashboard/classes?{query}")
            view = http_view(resp, body)
            if resp.status != 200:
                emit(view)
            else:
                matches = [c for c in view["body"] if c["id"] == schedule_id]
                emit({"status": view["status"], "item": matches[0] if matches else None})
        case ["request", role, method, path, "--json"]:
            emit(http_view(*request(role, method, path)))
        case ["request", role, method, path, body, "--json"]:
            emit(http_view(*request(role, method, path, body.encode())))
        case ["post", role, path, name, "--json"]:
            emit(post_example(role, path, name))
        case ["week", role, "--json"]:
            emit(week_view(role))
        case ["week", role, path, "--json"]:
            emit(week_view(role, path))
        case ["today", role, "--json"]:
            emit(today_check(role))
        case ["today", role, path, "--json"]:
            emit(today_check(role, path))
        case ["probe-today", action, "--json"]:
            emit(probe_today(action))
        case ["conflicts", role, "--json"]:
            emit(conflicts_view(role))
        case ["schedule-row", schedule_id, "--json"]:
            emit(schedule_row(schedule_id))
        case ["gotest", package, name]:
            return gotest(package, name)
        case _:
            raise ValueError("see CONTRACT.md for launcher commands")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, sqlite3.Error, http.client.HTTPException) as err:
        print(f"error: {err}", file=sys.stderr)
        sys.exit(1)
