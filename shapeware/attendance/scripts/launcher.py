#!/usr/bin/env python3
"""Drive the Attendance HTTP surface against a disposable ClassGo e2efake process."""

import csv
import hashlib
import hmac
import http.client
import json
import os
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
IMPL = Path(os.environ["ATTENDANCE_IMPL"])
BIN = Path(os.environ["ATTENDANCE_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-attendance-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
OWNER = STATE / "owner.cookie"
DB = STATE / "classgo.db"

os.umask(0o077)

GATED_ROUTES = [
    ("GET", "/api/attendees"),
    ("GET", "/api/attendees/metrics"),
    ("POST", "/api/v1/attendance/edit"),
]


def emit(value):
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))


def db_query(sql, params=()):
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        return db.execute(sql, params).fetchall()


def identities():
    return json.loads((STATE / "identities.json").read_text())


def seed():
    suffix = f"{secrets.token_hex(8)}.invalid"
    emails = {
        "student": f"alice.wang@{suffix}",
        "teacher": f"sarah.smith@{suffix}",
        "parent": f"wei.wang@{suffix}",
        "admin": f"admin@{suffix}",
        "cloud-super": f"cloud-super@{suffix}",
    }
    (STATE / "identities.json").write_text(json.dumps(emails))
    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")

    students = DATA / "csv/students.csv"
    with students.open(newline="") as file:
        rows = list(csv.reader(file))
    email_idx = rows[0].index("email")
    for row in rows[1:]:
        if row[0] == "S001":
            row[email_idx] = emails["student"]
    with students.open("w", newline="") as file:
        csv.writer(file).writerows(rows)

    teachers = DATA / "csv/teachers.csv"
    with teachers.open(newline="") as file:
        trows = list(csv.reader(file))
    temail_idx = trows[0].index("email")
    for row in trows[1:]:
        if row[0] == "T01":
            row[temail_idx] = emails["teacher"]
    with teachers.open("w", newline="") as file:
        csv.writer(file).writerows(trows)

    parents = DATA / "csv/parents.csv"
    with parents.open(newline="") as file:
        prows = list(csv.reader(file))
    pemail_idx = prows[0].index("email")
    for row in prows[1:]:
        if row[0] == "P001":
            row[pemail_idx] = emails["parent"]
    with parents.open("w", newline="") as file:
        csv.writer(file).writerows(prows)

    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "Attendance Spec",
        "pin_mode": "off",
        "administrators": [
            {"username": "adm-spec", "email": emails["admin"], "role": "admin"},
            {"username": "super-spec", "email": emails["cloud-super"], "role": "superadmin"},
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
        str(BIN / "classgo-attendance"), "--port", str(state["port"]),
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
                with sqlite3.connect(DB) as db:
                    db.executescript((HERE / "scripts/seed/state.sql").read_text())
                (STATE / "seeded").touch()
            current_user = subprocess.check_output(["id", "-un"], text=True).strip()
            body = {"username": current_user, "password": control["password"]}
            response, data = request("anonymous", "POST", "/admin/api/login", json.dumps(body).encode())
            if response.status != 200 or not json.loads(data).get("ok"):
                raise ValueError("sandbox admin login failed")
            cookie = response.getheader("Set-Cookie")
            if not cookie:
                raise ValueError("sandbox admin response lacks session cookie")
            OWNER.write_text(cookie.split(";", 1)[0])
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
            return
        time.sleep(0.05)
    raise ValueError("server did not stop")


def signed_identity(email):
    prefix = "/fixture/attendance"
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
    elif role == "forwarded":
        headers["X-Forwarded-Prefix"] = "/fixture/attendance"
    elif role in {"student", "teacher", "parent", "admin", "cloud-super"}:
        headers.update(signed_identity(identities()[role]))
    elif role != "anonymous":
        raise ValueError(f"unknown fixture identity: {role}")
    if body is not None:
        headers["Content-Type"] = content_type
    conn = http.client.HTTPConnection("127.0.0.1", server()["port"], timeout=2)
    try:
        conn.request(method, path, body, headers)
        response = conn.getresponse()
        return response, response.read()
    finally:
        conn.close()


def normalize_floats(obj):
    if isinstance(obj, float):
        r = round(obj, 2)
        return int(r) if r.is_integer() else r
    elif isinstance(obj, dict):
        return {k: normalize_floats(v) for k, v in obj.items()}
    elif isinstance(obj, list):
        return [normalize_floats(x) for x in obj]
    return obj


def http_view(response, body):
    media = response.getheader("Content-Type", "")
    result = {
        "status": response.status,
        "type": media,
        "cache": response.getheader("Cache-Control"),
        "location": response.getheader("Location"),
    }
    current_user = subprocess.check_output(["id", "-un"], text=True).strip()
    if media.startswith("application/json"):
        clean_bytes = body
        try:
            ids = identities()
            for k, em in ids.items():
                clean_bytes = clean_bytes.replace(em.encode(), f"<{k.upper()}_EMAIL>".encode())
        except Exception:
            pass
        clean_bytes = clean_bytes.replace(current_user.encode(), b"<USER>")
        parsed = json.loads(clean_bytes.decode())
        result["body"] = normalize_floats(parsed)
    elif media.startswith("text/plain"):
        clean = body.decode().replace(current_user, "<USER>").rstrip("\n")
        result["body"] = clean
    return result


def audit_log():
    current_user = subprocess.check_output(["id", "-un"], text=True).strip()
    rows = db_query(
        "SELECT attendance_id, user_type, old_check_in_time, new_check_in_time, "
        "old_check_out_time, new_check_out_time, reason, edited_by "
        "FROM attendance_edits ORDER BY id"
    )
    result = []
    for r in rows:
        edited_by = "<USER>" if r[7] == current_user else r[7]
        result.append({
            "attendance_id": r[0],
            "user_type": r[1],
            "old_check_in_time": r[2],
            "new_check_in_time": r[3],
            "old_check_out_time": r[4],
            "new_check_out_time": r[5],
            "reason": r[6],
            "edited_by": edited_by,
        })
    return result


def attendance_row(table, row_id):
    if table not in {"attendance", "teacher_attendance"}:
        raise ValueError(f"unknown attendance table: {table}")
    if table == "attendance":
        cols = ["id", "student_id", "student_name", "device_type", "check_in_time", "check_out_time"]
    else:
        cols = ["id", "teacher_id", "teacher_name", "device_type", "check_in_time", "check_out_time"]
    rows = db_query(f"SELECT {', '.join(cols)} FROM {table} WHERE id=?", (int(row_id),))
    if not rows:
        return None
    r = rows[0]
    return {cols[i]: r[i] for i in range(len(cols))}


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
        case ["gates", role, "--json"]:
            res = {}
            for method, path in GATED_ROUTES:
                body = None
                if method == "POST":
                    body = b"{}"
                response, data = request(role, method, path, body)
                res[f"{method} {path}"] = http_view(response, data)
            emit(res)
        case ["request", role, method, path, "--json"]:
            emit(http_view(*request(role, method, path)))
        case ["request", role, method, path, body, "--json"]:
            emit(http_view(*request(role, method, path, body.encode())))
        case ["edit-file", role, file_path, "--json"]:
            content = (HERE / file_path).read_bytes()
            emit(http_view(*request(role, "POST", "/api/v1/attendance/edit", content)))
        case ["attendees", role, query, "--json"]:
            path = "/api/attendees"
            if query:
                path += f"?{query}"
            emit(http_view(*request(role, "GET", path)))
        case ["metrics", role, "--json"]:
            emit(http_view(*request(role, "GET", "/api/attendees/metrics")))
        case ["metrics", role, query, "--json"]:
            emit(http_view(*request(role, "GET", f"/api/attendees/metrics?{query}")))
        case ["audit-log", "--json"]:
            emit(audit_log())
        case ["attendance-row", table, row_id, "--json"]:
            emit(attendance_row(table, row_id))
        case _:
            raise ValueError("see CONTRACT.md for launcher commands")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, sqlite3.Error, http.client.HTTPException) as err:
        print(f"error: {err}", file=sys.stderr)
        sys.exit(1)
