#!/usr/bin/env python3
"""Drive the Tasks (tracker) HTTP surface against a disposable ClassGo e2efake process."""

import csv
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
IMPL = Path(os.environ["TASKS_IMPL"])
BIN = Path(os.environ["TASKS_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-tasks-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
COOKIES = STATE / "cookies.json"
DB = STATE / "classgo.db"

os.umask(0o077)

LAN_USERS = ("s001", "s002", "p001", "p005", "t01", "t02", "t04", "t05")
CLOUD_SSO_ROLES = {"admin", "cloud-super", "cloud-s001"}
TIMESTAMP_KEYS = {"created_at", "updated_at", "completed_at", "deleted_at", "responded_at"}
ACTOR_KEYS = {"deleted_by", "completed_by", "responded_by", "created_by", "username", "display_name"}
TIMESTAMP_RE = re.compile(r"^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}Z?$")

SECTION = {
    "personal": [
        ("GET", "/api/tracker/student-items?student_id=S001", None),
        ("POST", "/api/tracker/student-items", b"{}"),
        ("POST", "/api/tracker/student-items/delete", b"{}"),
        ("POST", "/api/tracker/complete", b"{}"),
    ],
    "dashboard": [
        ("GET", "/api/dashboard/all-tasks", None),
        ("GET", "/api/dashboard/teacher-items", None),
        ("GET", "/api/dashboard/progress", None),
        ("POST", "/api/dashboard/bulk-assign", b"{}"),
        ("POST", "/api/dashboard/assign-library-item", b"{}"),
    ],
    "admin": [
        ("GET", "/api/v1/tracker/items", None),
        ("POST", "/api/v1/tracker/items", b"{}"),
        ("GET", "/api/v1/tracker/field-values?field=grade", None),
        ("GET", "/api/v1/tracker/responses?student_id=S001", None),
        ("POST", "/api/v1/tracker/override", b"{}"),
        ("GET", "/api/v1/admin/user-tasks?user_id=S001", None),
        ("GET", "/api/v1/admin/progress-summary", None),
    ],
    "superadmin": [
        ("POST", "/api/v1/tracker/items/delete", b"{}"),
    ],
}


def emit(value):
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))


def db_query(sql, params=()):
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        return db.execute(sql, params).fetchall()


def identities():
    return json.loads((STATE / "identities.json").read_text())


def check_state():
    if STATE.is_symlink():
        raise ValueError("the synthetic state directory cannot be a symlink")
    if STATE.exists():
        info = STATE.stat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
            raise ValueError("the synthetic state directory must be private to the current user")


def rewrite_csv_emails(path, mapping, clear_cols=()):
    with path.open(newline="") as file:
        rows = list(csv.reader(file))
    header = rows[0]
    email_idx = header.index("email")
    clear_indices = [header.index(c) for c in clear_cols if c in header]
    for row in rows[1:]:
        entity_id = row[0].lower()
        row[email_idx] = mapping.get(entity_id, "")
        for idx in clear_indices:
            row[idx] = ""
    with path.open("w", newline="") as file:
        csv.writer(file).writerows(rows)


def seed():
    suffix = f"{secrets.token_hex(8)}.invalid"
    emails = {
        role: f"{role}@{suffix}"
        for role in (*LAN_USERS, "admin", "cloud-super")
    }
    emails["cloud-s001"] = emails["s001"]
    meta = {
        "emails": emails,
        "user_password": secrets.token_hex(16),
        "owner_user": subprocess.check_output(["id", "-un"], text=True).strip(),
        "today": time.strftime("%Y-%m-%d", time.gmtime()),
    }
    (STATE / "identities.json").write_text(json.dumps(meta))

    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")
    with (DATA / "csv/teachers.csv").open("a") as teachers:
        teachers.write((HERE / "scripts/seed/teachers.csv").read_text())
    with (DATA / "csv/schedules.csv").open("a") as schedules:
        schedules.write((HERE / "scripts/seed/schedules.csv").read_text())

    rewrite_csv_emails(DATA / "csv/students.csv", emails)
    rewrite_csv_emails(DATA / "csv/parents.csv", emails, clear_cols=("email2",))
    rewrite_csv_emails(DATA / "csv/teachers.csv", emails)

    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "Tasks Spec",
        "pin_mode": "off",
        "administrators": [
            {"username": "cloud-admin", "email": emails["admin"], "role": "admin"},
            {"username": "cloud-super-acct", "email": emails["cloud-super"], "role": "superadmin"},
        ],
        "outpost": {"sso": True, "sso_secret": secrets.token_hex(32)},
    }
    (RUN / "config.json").write_text(json.dumps(config))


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
        str(BIN / "classgo-tasks"), "--port", str(state["port"]),
        "--data-dir", str(DATA), "--db", str(DB),
        "--backup-dir", str(STATE / "backups"),
        "--export-dir", str(STATE / "exports"),
        "--report-dir", str(STATE / "reports"),
    ]
    if sys.platform == "darwin":
        profile = (
            '(version 1)(allow default)'
            '(deny network-inbound (remote ip "*:*"))'
            '(allow network-inbound (remote ip "localhost:*"))'
        )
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


def extract_cookie(response):
    for header, value in response.getheaders():
        if header.lower() == "set-cookie" and value.startswith("classgo_session="):
            return value.split(";", 1)[0]
    raise ValueError("login response lacks classgo_session cookie")


def login_owner(admin_password):
    meta = identities()
    body = {"username": meta["owner_user"], "password": admin_password}
    resp, data = raw_request("POST", "/admin/api/login", json.dumps(body).encode(), {"Content-Type": "application/json"})
    if resp.status != 200 or not json.loads(data).get("ok"):
        raise ValueError("sandbox admin login failed")
    COOKIES.write_text(json.dumps({"owner": extract_cookie(resp)}))


def get_cookie(role):
    cookies = json.loads(COOKIES.read_text()) if COOKIES.exists() else {}
    if role in cookies:
        return cookies[role]
    if role not in LAN_USERS:
        raise ValueError(f"missing session cookie for {role}")
    meta = identities()
    setup_file = STATE / "setup_roles.json"
    setup_roles = set(json.loads(setup_file.read_text())) if setup_file.exists() else set()
    action = "login" if role in setup_roles else "setup"
    payload = {
        "action": action,
        "email": meta["emails"][role],
        "password": meta["user_password"],
    }
    resp, data = raw_request("POST", "/api/login", json.dumps(payload).encode(), {"Content-Type": "application/json"})
    if resp.status != 200 or not json.loads(data).get("ok"):
        raise ValueError(f"sandbox user {action} failed for {role}")
    cookie = extract_cookie(resp)
    cookies[role] = cookie
    COOKIES.write_text(json.dumps(cookies))
    if role not in setup_roles:
        setup_roles.add(role)
        setup_file.write_text(json.dumps(sorted(setup_roles)))
    return cookie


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
        until = time.monotonic() + 5
        while time.monotonic() < until and process.poll() is None and CONTROL.exists():
            try:
                response, _ = raw_request("GET", "/api/version")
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
            first_boot = not (STATE / "seeded").exists()
            if first_boot:
                with sqlite3.connect(DB) as db:
                    db.executescript((HERE / "scripts/seed/state.sql").read_text())
                (STATE / "seeded").touch()
            login_owner(control["password"])
            return status()["url"]
        except BaseException:
            stop()
            raise
    raise ValueError("server startup failed; inspect the synthetic server log")


def stop():
    CONTROL.unlink(missing_ok=True)
    for _ in range(160):
        if not (STATE / "starting").exists():
            COOKIES.unlink(missing_ok=True)
            return
        time.sleep(0.05)
    raise ValueError("server did not stop")


def signed_identity(email):
    prefix = "/fixture/tasks"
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


def raw_request(method, path, body=None, headers=None):
    conn = http.client.HTTPConnection("127.0.0.1", server()["port"], timeout=4)
    try:
        conn.request(method, path, body, headers or {})
        response = conn.getresponse()
        return response, response.read()
    finally:
        conn.close()


def request(role, method, path, body=None, content_type="application/json"):
    if not CONTROL.exists():
        raise ValueError("server is not running")
    if not path.startswith("/") or path.startswith("//"):
        raise ValueError("expected a path on the synthetic server")
    headers = {}
    if role == "anonymous":
        pass
    elif role == "forwarded":
        headers["X-Forwarded-Prefix"] = "/fixture/tasks"
    elif role == "stale":
        headers["Cookie"] = "classgo_session=00000000000000000000000000000000"
    elif role == "owner-cloud":
        headers["Cookie"] = get_cookie("owner")
        headers["X-Forwarded-Prefix"] = "/fixture/tasks"
    elif role in CLOUD_SSO_ROLES:
        headers.update(signed_identity(identities()["emails"][role]))
    elif role in {"owner", *LAN_USERS}:
        headers["Cookie"] = get_cookie(role)
    else:
        raise ValueError(f"unknown fixture identity: {role}")
    if body is not None:
        headers["Content-Type"] = content_type
    return raw_request(method, path, body, headers)


def mask_value(value, meta, key=None):
    if isinstance(value, dict):
        return {k: mask_value(v, meta, k) for k, v in value.items()}
    if isinstance(value, list):
        return [mask_value(item, meta, key) for item in value]
    if isinstance(value, str):
        if key in TIMESTAMP_KEYS and value != "":
            if not TIMESTAMP_RE.match(value):
                raise ValueError(f"malformed timestamp in {key}: {value}")
            return "<TIMESTAMP>"
        if key == "response_date" and value in {meta["today"], time.strftime("%Y-%m-%d", time.gmtime())}:
            return "<TODAY>"
        if key in ACTOR_KEYS and value == meta["owner_user"]:
            return "<OWNER>"
        for role, email in meta["emails"].items():
            if email in value:
                value = value.replace(email, f"<{role.upper().replace('-', '_')}_EMAIL>")
    return value


def http_view(response, body):
    meta = identities()
    media = response.getheader("Content-Type", "")
    result = {
        "status": response.status,
        "type": media,
        "cache": response.getheader("Cache-Control"),
        "location": response.getheader("Location"),
    }
    if media == "application/json":
        result["body"] = mask_value(json.loads(body), meta)
    elif media.startswith("text/plain"):
        result["body"] = mask_value(body.decode().rstrip("\n"), meta)
    return result


def resolve_body(spec):
    if spec.startswith("@"):
        rel = spec[1:]
        path = HERE / rel
        if not re.fullmatch(r"examples/[\w.-]+\.json", rel) or not path.is_file():
            raise ValueError("choose a JSON fixture from examples")
        return path.read_bytes()
    return spec.encode()


def inspect_item(item_id):
    meta = identities()
    rows = db_query(
        """SELECT id, scope, COALESCE(student_id,''), type, name, priority, recurrence,
                  COALESCE(created_by,''), COALESCE(owner_type,''),
                  completed, COALESCE(completed_by,''),
                  active, deleted, deleted_at IS NOT NULL AND deleted_at != '', COALESCE(deleted_by,'')
           FROM task_items WHERE id = ?""",
        (int(item_id),),
    )
    if not rows:
        return None
    r = rows[0]
    raw = {
        "id": r[0],
        "scope": r[1],
        "student_id": r[2],
        "type": r[3],
        "name": r[4],
        "priority": r[5],
        "recurrence": r[6],
        "created_by": r[7],
        "owner_type": r[8],
        "completed": bool(r[9]),
        "completed_by": r[10],
        "active": bool(r[11]),
        "deleted": bool(r[12]),
        "deleted_at_set": bool(r[13]),
        "deleted_by": r[14],
    }
    return mask_value(raw, meta)


def inspect_responses(student_id, item_id):
    meta = identities()
    rows = db_query(
        """SELECT id, item_type, status, COALESCE(notes,''), response_date,
                  COALESCE(attendance_id,0), COALESCE(responded_by,'')
           FROM tracker_responses
           WHERE student_id = ? AND item_id = ?
           ORDER BY id""",
        (student_id, int(item_id)),
    )
    out = []
    for r in rows:
        out.append(mask_value({
            "id": r[0],
            "item_type": r[1],
            "status": r[2],
            "notes": r[3],
            "response_date": r[4],
            "attendance_id": r[5],
            "responded_by": r[6],
        }, meta))
    return out


def gotest(package, name):
    if package not in {".", "./internal/database"} or not re.fullmatch(r"Test\w+", name, re.ASCII):
        raise ValueError("expected one Go package and top-level test name")
    test_bin = "test-root" if package == "." else "test-database"
    with tempfile.TemporaryDirectory(prefix="tasks-gotest-") as scratch:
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
            if section not in SECTION:
                raise ValueError("unknown gate section")
            emit({
                f"{method} {path}": http_view(*request(role, method, path, body))
                for method, path, body in SECTION[section]
            })
        case ["request", role, method, path, "--json"]:
            emit(http_view(*request(role, method, path)))
        case ["request", role, method, path, body, "--json"]:
            emit(http_view(*request(role, method, path, resolve_body(body))))
        case ["item", item_id, "--json"]:
            emit(inspect_item(item_id))
        case ["responses", student_id, item_id, "--json"]:
            emit(inspect_responses(student_id, item_id))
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
