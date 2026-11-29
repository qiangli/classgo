#!/usr/bin/env python3
"""Drive the People & Profiles HTTP surface against a disposable ClassGo e2efake process."""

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
from html.parser import HTMLParser
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
IMPL = Path(os.environ["PEOPLE_IMPL"])
BIN = Path(os.environ["PEOPLE_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-people-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
OWNER = STATE / "owner.cookie"
DB = STATE / "classgo.db"

os.umask(0o077)

IDENTITIES = {
    "student": "alice.s001@people.invalid",
    "student15": "nora.s015@people.invalid",
    "student16": "owen.s016@people.invalid",
    "student17": "maya.s017@people.invalid",
    "parent": "wei@example.com",
    "parent99": "unlinked.p099@people.invalid",
    "teacher": "johnson@example.com",
    "admin": "admin@people.invalid",
    "cloud-super": "super@people.invalid",
}

SECTIONS = {
    "auth": [
        ("GET", "/profile"),
        ("GET", "/api/v1/user/profile"),
        ("GET", "/api/dashboard/my-students"),
    ],
    "admin-pages": [
        ("GET", "/admin/directory"),
        ("GET", "/admin/profile?id=S001"),
    ],
    "admin-api": [
        ("GET", "/api/v1/directory"),
        ("GET", "/api/v1/student/profile?id=S001"),
        ("POST", "/api/v1/data"),
        ("POST", "/api/v1/password-reset"),
    ],
}

ENTITIES = ("students", "parents", "teachers", "rooms", "schedules")


def owner_username():
    return subprocess.check_output(["id", "-un"], text=True).strip()


def emit(value):
    text = json.dumps(value, sort_keys=True, separators=(",", ":"))
    owner_user = owner_username()
    if owner_user and re.search(rf"\b{re.escape(owner_user)}\b", text):
        raise ValueError("unmasked process owner name in output")
    print(text)


def db_query(sql, params=()):
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        return db.execute(sql, params).fetchall()


def mask_value(val, owner_user):
    if isinstance(val, dict):
        out = {}
        for k, v in val.items():
            if k in ("deleted_at", "created_at", "updated_at", "responded_at") and isinstance(v, str) and v:
                out[k] = re.sub(r"\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}:\d{2})?", "<TIMESTAMP>", v)
            elif k == "deleted_by" and isinstance(v, str) and v == owner_user:
                out[k] = "<OWNER>"
            else:
                out[k] = mask_value(v, owner_user)
        return out
    if isinstance(val, list):
        return [mask_value(item, owner_user) for item in val]
    if isinstance(val, str) and owner_user and val == owner_user:
        return "<OWNER>"
    return val


def seed():
    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")
    students = DATA / "csv/students.csv"
    with students.open(newline="") as file:
        rows = list(csv.reader(file))
    email_col = rows[0].index("email")
    for row in rows[1:]:
        if row[0] == "S001":
            row[email_col] = IDENTITIES["student"]
    with students.open("w", newline="") as file:
        csv.writer(file).writerows(rows)
    with students.open("a") as file:
        file.write((HERE / "scripts/seed/students.csv").read_text())
    with (DATA / "csv/parents.csv").open("a") as file:
        file.write((HERE / "scripts/seed/parents.csv").read_text())

    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "People Spec",
        "pin_mode": "off",
        "administrators": [
            {"username": secrets.token_hex(8), "email": IDENTITIES["admin"], "role": "admin"},
            {"username": secrets.token_hex(8), "email": IDENTITIES["cloud-super"], "role": "superadmin"},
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
        str(BIN / "classgo-people"),
        "--port", str(state["port"]),
        "--data-dir", str(DATA),
        "--db", str(DB),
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
            body = {"username": owner_username(), "password": control["password"]}
            response, data = request("anonymous", "POST", "/admin/api/login", json.dumps(body).encode())
            if response.status != 200 or not json.loads(data)["ok"]:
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
    prefix = "/fixture/people"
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
    elif role == "owner-cloud":
        headers["Cookie"] = OWNER.read_text()
        headers["X-Forwarded-Prefix"] = "/fixture/people"
    elif role == "forwarded":
        headers["X-Forwarded-Prefix"] = "/fixture/people"
    elif role in IDENTITIES:
        headers.update(signed_identity(IDENTITIES[role]))
    elif role != "anonymous":
        raise ValueError("unknown fixture identity")
    if body is not None:
        headers["Content-Type"] = content_type
    conn = http.client.HTTPConnection("127.0.0.1", server()["port"], timeout=4)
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
        result["body"] = mask_value(json.loads(body), owner_username())
    elif media.startswith("text/plain"):
        result["body"] = body.decode().rstrip("\n")
    return result


class PageSummaryParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_tag = None
        self.buf = []
        self.skip_depth = 0
        self.title = ""
        self.headings = []
        self.buttons = []
        self.pfields = []
        self.input_ids = []

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if self.skip_depth > 0:
            if tag == "div":
                self.skip_depth += 1
            return
        if tag == "div" and attr_map.get("id") == "account-switcher":
            self.skip_depth = 1
            return
        if tag in ("title", "h1", "h2", "button"):
            self.in_tag = tag
            self.buf = []
        if "data-pfield" in attr_map:
            self.pfields.append(attr_map["data-pfield"])
        if tag in ("input", "textarea", "select") and attr_map.get("id"):
            self.input_ids.append(attr_map["id"])

    def handle_data(self, data):
        if self.skip_depth > 0:
            return
        if self.in_tag:
            self.buf.append(data)

    def handle_endtag(self, tag):
        if self.skip_depth > 0:
            if tag == "div":
                self.skip_depth -= 1
            return
        if tag == self.in_tag:
            text = " ".join("".join(self.buf).split())
            if tag == "title":
                self.title = text
            elif tag in ("h1", "h2") and text:
                self.headings.append(text)
            elif tag == "button" and text:
                self.buttons.append(text)
            self.in_tag = None
            self.buf = []


def page_view(role, path):
    response, body = request(role, "GET", path)
    view = http_view(response, body)
    if response.status == 200 and view["type"].startswith("text/html"):
        html = body.decode("utf-8", errors="replace")
        parser = PageSummaryParser()
        parser.feed(html)
        summary = {
            "title": parser.title,
            "headings": parser.headings,
            "buttons": parser.buttons,
        }
        if parser.pfields:
            summary["pfields"] = parser.pfields
        if parser.input_ids:
            summary["input_ids"] = parser.input_ids
        m_sid = re.search(r"const studentID = '([^']*)'", html)
        if m_sid:
            summary["student_id_var"] = m_sid.group(1)
        m_ut = re.search(r"const userType = '([^']*)'", html)
        if m_ut:
            summary["user_type_var"] = m_ut.group(1)
        view["page"] = summary
    return view


def profile_summary(role, query=""):
    path = "/api/v1/user/profile" + query
    view = http_view(*request(role, "GET", path))
    body = view.get("body")
    if isinstance(body, dict) and "tracker_items" in body:
        items = body.pop("tracker_items") or []
        body["tracker_item_count"] = len(items)
        body["tracker_item_categories"] = sorted({it.get("category", "") for it in items})
    return view


def my_students(role):
    view = http_view(*request(role, "GET", "/api/dashboard/my-students"))
    body = view.get("body")
    if view["status"] == 200 and isinstance(body, list):
        body.sort(key=lambda s: s.get("id", ""))
    return view


def directory_summary(role, query=""):
    path = "/api/v1/directory" + query
    view = http_view(*request(role, "GET", path))
    body = view.get("body")
    if view["status"] == 200 and isinstance(body, dict):
        counts = {}
        deleted_ids = {}
        deleted_meta = {}
        for entity in ENTITIES:
            rows = body.get(entity) or []
            counts[entity] = len(rows)
            d_ids = []
            for row in rows:
                if row.get("deleted"):
                    d_ids.append(row["id"])
                    deleted_meta[row["id"]] = {
                        "deleted_at": row.get("deleted_at", ""),
                        "deleted_by": row.get("deleted_by", ""),
                    }
            deleted_ids[entity] = d_ids
        view["body"] = {
            "counts": counts,
            "deleted_ids": deleted_ids,
            "deleted_meta": deleted_meta,
        }
    return view


def directory_item(role, entity, entity_id, query=""):
    if entity not in ENTITIES:
        raise ValueError("unknown entity type")
    path = "/api/v1/directory" + query
    view = http_view(*request(role, "GET", path))
    body = view.get("body")
    if view["status"] == 200 and isinstance(body, dict):
        rows = body.get(entity) or []
        match = [row for row in rows if row.get("id") == entity_id]
        view["body"] = match[0] if match else None
    return view


def post_example(role, path, name):
    example_path = HERE / name
    if not re.fullmatch(r"examples/[\w.-]+\.json", name) or not example_path.is_file():
        raise ValueError("choose a JSON fixture from examples")
    return http_view(*request(role, "POST", path, example_path.read_bytes()))


def auto_tasks(student_id):
    tasks = db_query(
        "SELECT name, type, priority, recurrence, COALESCE(category,''), created_by, owner_type "
        "FROM task_items WHERE scope = 3 AND student_id = ? AND deleted = 0 AND created_by = 'system' "
        "ORDER BY name",
        (student_id,),
    )
    responses = db_query(
        "SELECT item_id, item_name, status, COALESCE(notes,'') "
        "FROM tracker_responses WHERE student_id = ? AND item_type = 'global' "
        "ORDER BY item_id, id",
        (student_id,),
    )
    return {
        "count": len(tasks),
        "names": [row[0] for row in tasks],
        "types": sorted({row[1] for row in tasks}),
        "recurrences": sorted({row[3] for row in tasks}),
        "creators": sorted({row[5] for row in tasks}),
        "owner_types": sorted({row[6] for row in tasks}),
        "responses": [
            {"item_id": r[0], "item_name": r[1], "status": r[2], "notes": r[3]}
            for r in responses
        ],
    }


def record_state(entity, entity_id):
    if entity not in ENTITIES:
        raise ValueError("unknown fixture entity")
    owner_user = owner_username()
    if entity == "students":
        rows = db_query(
            "SELECT first_name, last_name, COALESCE(grade,''), COALESCE(school,''), "
            "COALESCE(profile_status,''), deleted, deleted_at IS NOT NULL, COALESCE(deleted_by,'') "
            "FROM students WHERE id = ?",
            (entity_id,),
        )
        return [
            {
                "first_name": r[0],
                "last_name": r[1],
                "grade": r[2],
                "school": r[3],
                "profile_status": r[4],
                "deleted": r[5],
                "has_deleted_at": bool(r[6]),
                "deleted_by": "<OWNER>" if r[7] == owner_user else r[7],
            }
            for r in rows
        ]
    if entity in ("parents", "teachers"):
        rows = db_query(
            f"SELECT first_name, last_name, COALESCE(email,''), deleted, deleted_at IS NOT NULL, COALESCE(deleted_by,'') "
            f"FROM {entity} WHERE id = ?",
            (entity_id,),
        )
        return [
            {
                "first_name": r[0],
                "last_name": r[1],
                "email": r[2],
                "deleted": r[3],
                "has_deleted_at": bool(r[4]),
                "deleted_by": "<OWNER>" if r[5] == owner_user else r[5],
            }
            for r in rows
        ]
    if entity == "rooms":
        rows = db_query(
            "SELECT name, COALESCE(capacity,0), deleted, deleted_at IS NOT NULL, COALESCE(deleted_by,'') "
            "FROM rooms WHERE id = ?",
            (entity_id,),
        )
        return [
            {
                "name": r[0],
                "capacity": r[1],
                "deleted": r[2],
                "has_deleted_at": bool(r[3]),
                "deleted_by": "<OWNER>" if r[4] == owner_user else r[4],
            }
            for r in rows
        ]
    rows = db_query(
        "SELECT day_of_week, start_time, end_time, COALESCE(type,''), deleted, deleted_at IS NOT NULL, COALESCE(deleted_by,'') "
        "FROM schedules WHERE id = ?",
        (entity_id,),
    )
    return [
        {
            "day_of_week": r[0],
            "start_time": r[1],
            "end_time": r[2],
            "type": r[3],
            "deleted": r[4],
            "has_deleted_at": bool(r[5]),
            "deleted_by": "<OWNER>" if r[6] == owner_user else r[6],
        }
        for r in rows
    ]


def login_check(email, password):
    payload = json.dumps({"action": "login", "email": email, "password": password}).encode()
    return http_view(*request("anonymous", "POST", "/api/login", payload))


def gotest(package, name):
    if package != "." or not re.fullmatch(r"Test\w+", name, re.ASCII):
        raise ValueError("expected root Go package and top-level test name")
    with tempfile.TemporaryDirectory(prefix="people-gotest-") as scratch:
        shutil.copytree(IMPL / "templates", Path(scratch) / "templates")
        shutil.copytree(IMPL / "data/csv.example", Path(scratch) / "data/csv.example")
        result = subprocess.run(
            [str(BIN / "test-root"), "-test.v", "-test.count=1", f"-test.run=^{name}$"],
            env={**os.environ, "HOME": scratch},
            cwd=scratch,
            capture_output=True,
            text=True,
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
            emit({path: http_view(*request(role, method, path)) for method, path in SECTIONS[section]})
        case ["request", role, method, path, "--json"]:
            emit(http_view(*request(role, method, path)))
        case ["request", role, method, path, body, "--json"]:
            emit(http_view(*request(role, method, path, body.encode())))
        case ["post", role, path, example, "--json"]:
            emit(post_example(role, path, example))
        case ["page", role, path, "--json"]:
            emit(page_view(role, path))
        case ["profile-summary", role, "--json"]:
            emit(profile_summary(role))
        case ["profile-summary", role, query, "--json"]:
            emit(profile_summary(role, query))
        case ["my-students", role, "--json"]:
            emit(my_students(role))
        case ["directory", role, "--json"]:
            emit(directory_summary(role))
        case ["directory", role, query, "--json"]:
            emit(directory_summary(role, query))
        case ["directory-item", role, entity, entity_id, "--json"]:
            emit(directory_item(role, entity, entity_id))
        case ["directory-item", role, entity, entity_id, query, "--json"]:
            emit(directory_item(role, entity, entity_id, query))
        case ["auto-tasks", student_id, "--json"]:
            emit(auto_tasks(student_id))
        case ["record", entity, entity_id, "--json"]:
            emit(record_state(entity, entity_id))
        case ["login-check", email, password, "--json"]:
            emit(login_check(email, password))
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
