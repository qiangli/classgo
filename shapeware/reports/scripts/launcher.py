#!/usr/bin/env python3
"""Drive the ClassGo Reports HTTP surface against a disposable e2efake process."""

import csv
import datetime
import hashlib
import hmac
import html.parser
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
IMPL = Path(os.environ["REPORTS_IMPL"])
BIN = Path(os.environ["REPORTS_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-reports-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
DB = STATE / "classgo.db"

os.umask(0o077)

PREFIX = "/fixture/reports"
ROUTES = [
    "/reports",
    "/api/v1/reports/catalog",
    "/api/v1/reports/data?type=student-weekly-summary",
    "/api/v1/reports/subscriptions",
]
LAN_ROLES = {"owner", "lan-student", "lan-parent", "lan-teacher"}
SSO_ROLES = {"admin", "cloud-super", "unknown-sso", "student", "student3", "parent", "parent2", "teacher", "teacher2"}
TIMESTAMP_RE = re.compile(r"^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$")


class ReportsPageParser(html.parser.HTMLParser):
    """Extract structural metadata and report selector options from reports.html."""

    def __init__(self):
        super().__init__()
        self.title = ""
        self._in_title = False
        self.base_href = None
        self.has_weekly_script = False
        self.has_subscriptions = False
        self._in_select = False
        self._in_option = False
        self._opt_val = ""
        self._opt_text = []
        self.options = []

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag == "title":
            self._in_title = True
        elif tag == "base" and self.base_href is None:
            self.base_href = attr.get("href", "")
        elif tag == "script" and "reports-weekly-summary.js" in attr.get("src", ""):
            self.has_weekly_script = True
        elif tag == "div" and attr.get("id") == "subscriptions-section":
            self.has_subscriptions = True
        elif tag == "select" and attr.get("id") == "report-select":
            self._in_select = True
        elif tag == "option" and self._in_select:
            self._in_option = True
            self._opt_val = attr.get("value", "")
            self._opt_text = []

    def handle_endtag(self, tag):
        if tag == "title":
            self._in_title = False
        elif tag == "select":
            self._in_select = False
        elif tag == "option" and self._in_option:
            self._in_option = False
            self.options.append({
                "value": self._opt_val,
                "label": "".join(self._opt_text).strip(),
            })

    def handle_data(self, data):
        if self._in_title:
            self.title += data
        elif self._in_option:
            self._opt_text.append(data)


def emit(value):
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))


def check_state():
    if STATE.is_symlink():
        raise ValueError("the synthetic state directory cannot be a symlink")
    if STATE.exists():
        info = STATE.stat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
            raise ValueError("the synthetic state directory must be private to the current user")


def identities():
    return json.loads((STATE / "identities.json").read_text())


def server():
    return json.loads(CONTROL.read_text())


def status():
    if not CONTROL.exists():
        return {"running": False}
    return {"running": True, "url": f"http://localhost:{server()['port']}/"}


def patch_csv_emails(path, updates):
    with path.open(newline="") as f:
        rows = list(csv.reader(f))
    col = rows[0].index("email")
    for row in rows[1:]:
        if row[0] in updates:
            row[col] = updates[row[0]]
    with path.open("w", newline="") as f:
        csv.writer(f).writerows(rows)


def seed():
    suffix = f"{secrets.token_hex(8)}.invalid"
    emails = {
        "student": f"s001@{suffix}",
        "student3": f"s003@{suffix}",
        "parent": f"p001@{suffix}",
        "parent2": f"p002@{suffix}",
        "teacher": f"t01@{suffix}",
        "teacher2": f"t02@{suffix}",
        "admin": f"admin@{suffix}",
        "cloud-super": f"cloud-super@{suffix}",
        "unknown-sso": f"unknown@{suffix}",
    }
    (STATE / "identities.json").write_text(json.dumps(emails))
    (STATE / "user_pass").write_text(secrets.token_hex(16))

    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")
    patch_csv_emails(DATA / "csv/students.csv", {"S001": emails["student"], "S003": emails["student3"]})
    patch_csv_emails(DATA / "csv/parents.csv", {"P001": emails["parent"], "P002": emails["parent2"]})
    patch_csv_emails(DATA / "csv/teachers.csv", {"T01": emails["teacher"], "T02": emails["teacher2"]})

    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "Reports Spec",
        "pin_mode": "off",
        "administrators": [
            {"username": secrets.token_hex(8), "email": emails["admin"], "role": "admin"},
            {"username": secrets.token_hex(8), "email": emails["cloud-super"], "role": "superadmin"},
        ],
        "outpost": {"sso": True, "sso_secret": secrets.token_hex(32)},
    }
    (RUN / "config.json").write_text(json.dumps(config))


def supervise():
    state = server()
    env = {
        **os.environ,
        "HOME": str(STATE / "home"),
        "CLASSGO_E2E_FAKE_ADMIN_PASS": state["password"],
        "TZ": "UTC",
    }
    command = [
        str(BIN / "classgo-reports"), "--port", str(state["port"]),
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


def login_lan_actors(control_password, first_boot):
    # Owner (LAN superadmin via e2efake)
    owner_body = {
        "username": subprocess.check_output(["id", "-un"], text=True).strip(),
        "password": control_password,
    }
    resp, data = raw_request("anonymous", "POST", "/admin/api/login", json.dumps(owner_body).encode())
    if resp.status != 200 or not json.loads(data).get("ok"):
        raise ValueError("sandbox admin login failed")
    cookie = resp.getheader("Set-Cookie")
    if not cookie:
        raise ValueError("sandbox admin response lacks session cookie")
    (STATE / "owner.cookie").write_text(cookie.split(";", 1)[0])

    # LAN roster actors via /api/login (setup on first boot, login on restart)
    emails = identities()
    user_pass = (STATE / "user_pass").read_text()
    action = "setup" if first_boot else "login"
    for role_name, email_key in [("lan-student", "student"), ("lan-parent", "parent"), ("lan-teacher", "teacher")]:
        body = {"email": emails[email_key], "password": user_pass, "action": action}
        resp, data = raw_request("anonymous", "POST", "/api/login", json.dumps(body).encode())
        parsed = json.loads(data)
        if resp.status != 200 or not parsed.get("ok"):
            raise ValueError(f"LAN {action} failed for {role_name}: {data.decode(errors='replace')}")
        cookie = resp.getheader("Set-Cookie")
        if not cookie:
            raise ValueError(f"LAN {action} lacks cookie for {role_name}")
        (STATE / f"{role_name}.cookie").write_text(cookie.split(";", 1)[0])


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
                response, _ = raw_request("anonymous", "GET", "/api/version")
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
            login_lan_actors(control["password"], first_boot)
            return status()["url"]
        except BaseException:
            stop()
            raise
    raise ValueError("server startup failed; inspect the synthetic server log")


def stop():
    CONTROL.unlink(missing_ok=True)
    for _ in range(160):
        if not (STATE / "starting").exists():
            for name in LAN_ROLES:
                (STATE / f"{name}.cookie").unlink(missing_ok=True)
            return
        time.sleep(0.05)
    raise ValueError("server did not stop")


def signed_identity(email):
    stamp = str(int(time.time()))
    secret = json.loads((RUN / "config.json").read_text())["outpost"]["sso_secret"]
    payload = "\n".join([email, "user", PREFIX, stamp])
    signature = hmac.new(secret.encode(), payload.encode(), hashlib.sha256).hexdigest()
    return {
        "X-Forwarded-Prefix": PREFIX,
        "X-Periscope-User": email,
        "X-Periscope-Role": "user",
        "Remote-User": email,
        "X-Outpost-Identity-Ts": stamp,
        "X-Outpost-Identity-Sig": signature,
    }


def raw_request(role, method, path, body=None, content_type="application/json"):
    if not path.startswith("/") or path.startswith("//"):
        raise ValueError("expected a path on the synthetic server")
    headers = {}
    if role in LAN_ROLES:
        headers["Cookie"] = (STATE / f"{role}.cookie").read_text()
    elif role == "bad-cookie":
        headers["Cookie"] = "classgo_session=invalid-nonexistent-session"
    elif role == "forwarded":
        headers["X-Forwarded-Prefix"] = PREFIX
    elif role in SSO_ROLES:
        headers.update(signed_identity(identities()[role]))
    elif role != "anonymous":
        raise ValueError(f"unknown fixture identity: {role}")
    if body is not None:
        headers["Content-Type"] = content_type
    conn = http.client.HTTPConnection("127.0.0.1", server()["port"], timeout=5)
    try:
        conn.request(method, path, body, headers)
        response = conn.getresponse()
        return response, response.read()
    finally:
        conn.close()


def mask_timestamps(obj):
    if isinstance(obj, list):
        return [mask_timestamps(x) for x in obj]
    if isinstance(obj, dict):
        out = {}
        for k, v in obj.items():
            if k in {"created_at", "updated_at"} and isinstance(v, str) and v != "":
                if not TIMESTAMP_RE.match(v):
                    raise ValueError(f"unexpected timestamp format for {k}: {v!r}")
                out[k] = "<TIMESTAMP>"
            else:
                out[k] = mask_timestamps(v)
        return out
    return obj


def sanitize_bytes(raw):
    if not (STATE / "identities.json").exists():
        return raw
    for k, email in identities().items():
        raw = raw.replace(email.encode(), f"<{k.upper()}_EMAIL>".encode())
    return raw


def normalize_report_body(obj):
    if isinstance(obj, list):
        return [normalize_report_body(x) for x in obj]
    if isinstance(obj, dict):
        out = {}
        for k, v in obj.items():
            val = normalize_report_body(v)
            if k in {"hours_by_type", "total_by_type"} and isinstance(val, list):
                val = sorted(val, key=lambda x: x.get("type", ""))
            elif k == "students" and isinstance(val, list) and val and "completion_pct" in val[0]:
                val = sorted(val, key=lambda x: (x.get("completion_pct", 0), x.get("student_id", "")))
            out[k] = val
        return out
    return obj


def http_view(response, body, include_body=True):
    media = response.getheader("Content-Type", "")
    result = {
        "status": response.status,
        "type": media,
        "cache": response.getheader("Cache-Control"),
        "location": response.getheader("Location"),
    }
    if not include_body:
        return result
    cleaned = sanitize_bytes(body)
    if media == "application/json":
        result["body"] = normalize_report_body(mask_timestamps(json.loads(cleaned)))
    elif media.startswith("text/plain"):
        result["body"] = cleaned.decode().rstrip("\n")
    return result


def gates(role):
    out = {}
    for path in ROUTES:
        resp, body = raw_request(role, "GET", path)
        include = resp.getheader("Content-Type", "") == "application/json"
        out[path] = http_view(resp, body, include_body=include)
    return out


def page(role):
    resp, body = raw_request(role, "GET", "/reports")
    view = http_view(resp, body, include_body=False)
    if resp.status == 200:
        parser = ReportsPageParser()
        parser.feed(body.decode("utf-8", errors="replace"))
        view["title"] = parser.title.strip()
        view["base_href"] = parser.base_href
        view["has_weekly_script"] = parser.has_weekly_script
        view["has_subscriptions"] = parser.has_subscriptions
        view["options"] = parser.options
    return view


def check_default_ranges():
    now = datetime.datetime.now(datetime.timezone.utc).date()
    today_s = now.isoformat()
    week_from = (now - datetime.timedelta(days=now.weekday())).isoformat()
    week_to = (now - datetime.timedelta(days=now.weekday()) + datetime.timedelta(days=6)).isoformat()
    month_from = now.replace(day=1).isoformat()
    next_month = (now.replace(day=28) + datetime.timedelta(days=4)).replace(day=1)
    month_to = (next_month - datetime.timedelta(days=1)).isoformat()

    checks = [
        ("admin", "admin-daily-attendance", lambda d: d["date"] == today_s),
        ("admin", "admin-weekly-performance", lambda d: d["date_range"] == {"From": week_from, "To": week_to}),
        ("admin", "admin-monthly-dashboard", lambda d: d["date_range"] == {"From": month_from, "To": month_to}),
        ("teacher", "teacher-biweekly-summary", lambda d: d["date_range"] == {"From": week_from, "To": week_to}),
        ("parent", "parent-child-activity", lambda d: d["date_range"] == {"From": week_from, "To": week_to}),
    ]
    out = {}
    for role, rtype, pred in checks:
        resp, body = raw_request(role, "GET", f"/api/v1/reports/data?type={rtype}")
        if resp.status != 200:
            raise ValueError(f"default range check failed for {rtype}: status={resp.status}")
        data = json.loads(body)
        if not pred(data):
            raise ValueError(f"default range mismatch for {rtype}: got {data.get('date') or data.get('date_range')}")
        out[rtype] = "matches-utc-default"
    return out


def subscriptions_db():
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        rows = db.execute(
            "SELECT id, user_id, user_type, report_type, frequency, day_of_week, channel, active "
            "FROM report_subscriptions ORDER BY id"
        ).fetchall()
    return [
        {
            "id": r[0], "user_id": r[1], "user_type": r[2], "report_type": r[3],
            "frequency": r[4], "day_of_week": r[5], "channel": r[6], "active": bool(r[7]),
        }
        for r in rows
    ]


def resolve_body_arg(raw_arg):
    if re.fullmatch(r"examples/[\w.-]+", raw_arg):
        p = HERE / raw_arg
        if not p.is_file():
            raise ValueError(f"example file not found: {raw_arg}")
        return p.read_bytes()
    return raw_arg.encode()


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
            emit(gates(role))
        case ["page", role, "--json"]:
            emit(page(role))
        case ["catalog", role, "--json"]:
            emit(http_view(*raw_request(role, "GET", "/api/v1/reports/catalog")))
        case ["report", role, query, "--json"]:
            emit(http_view(*raw_request(role, "GET", f"/api/v1/reports/data?{query}")))
        case ["default-ranges", "--json"]:
            emit(check_default_ranges())
        case ["subscriptions-db", "--json"]:
            emit(subscriptions_db())
        case ["request", role, method, path, "--json"]:
            emit(http_view(*raw_request(role, method, path)))
        case ["request", role, method, path, body_arg, "--json"]:
            emit(http_view(*raw_request(role, method, path, resolve_body_arg(body_arg))))
        case _:
            raise ValueError("see CONTRACT.md for launcher commands")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, sqlite3.Error, http.client.HTTPException) as err:
        print(f"error: {err}", file=sys.stderr)
        sys.exit(1)
