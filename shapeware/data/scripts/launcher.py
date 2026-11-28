#!/usr/bin/env python3
"""Drive the Data HTTP surface against a disposable ClassGo e2efake process."""

import csv
import hashlib
import hmac
import http.client
import io
import json
import os
import posixpath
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
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
IMPL = Path(os.environ["DATA_IMPL"])
BIN = Path(os.environ["DATA_BIN"])
STATE = Path(tempfile.gettempdir()) / f"classgo-data-spec-{os.getuid()}"
DATA = STATE / "data"
RUN = STATE / "run"
CONTROL = STATE / "server.json"
OWNER = STATE / "owner.cookie"
DB = STATE / "classgo.db"

os.umask(0o077)

EXPORT = "/admin/export"
API = "/api/v1"
UPLOAD = f"{API}/import/upload"
EXECUTE = f"{API}/import/execute"
SECTION = {
    "exports": [("GET", EXPORT), ("GET", EXPORT + "/xlsx"),
                ("GET", EXPORT + "/csv?type=rooms"), ("GET", EXPORT + "/csv/zip")],
    "imports": [("POST", UPLOAD), ("POST", EXECUTE)],
    "destructive": [("POST", API + "/restore"), ("POST", API + "/purge"),
                    ("POST", API + "/purge/bulk"), ("GET", API + "/purge/preview?type=students")],
}


def emit(value):
    print(json.dumps(value, sort_keys=True, separators=(",", ":")))


def db_query(sql, params=()):
    with sqlite3.connect(DB.as_uri() + "?mode=ro", uri=True) as db:
        return db.execute(sql, params).fetchall()


def identities():
    return json.loads((STATE / "identities.json").read_text())


def seed():
    suffix = f"{secrets.token_hex(8)}.invalid"
    emails = {role: f"{role}@{suffix}" for role in ("student", "admin", "cloud-super")}
    (STATE / "identities.json").write_text(json.dumps(emails))
    shutil.copytree(IMPL / "data/csv.example", DATA / "csv")
    with (DATA / "csv/rooms.csv").open("a") as rooms:
        rooms.write((HERE / "scripts/seed/rooms.csv").read_text())
    students = DATA / "csv/students.csv"
    with students.open(newline="") as file:
        rows = list(csv.reader(file))
    email = rows[0].index("email")
    for row in rows[1:]:
        if row[0] == "S001":
            row[email] = emails["student"]
    with students.open("w", newline="") as file:
        csv.writer(file).writerows(rows)
    RUN.mkdir()
    (STATE / "home").mkdir()
    config = {
        "app_name": "Data Spec",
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


def supervise(rebuild):
    state = server()
    env = {
        **os.environ,
        "HOME": str(STATE / "home"),
        "CLASSGO_E2E_FAKE_ADMIN_PASS": state["password"],
        "TZ": "UTC",
    }
    command = [
        str(BIN / "classgo-data"), "--port", str(state["port"]),
        "--data-dir", str(DATA), "--db", str(DB),
        "--backup-dir", str(STATE / "backups"),
        "--export-dir", str(STATE / "exports"),
        "--report-dir", str(STATE / "reports"),
    ]
    if rebuild:
        command.append("--rebuild-db")
    if sys.platform == "darwin":
        # Leave bind/listen available to the app's wildcard listener. Apply
        # the remote-address restriction to inbound TCP connections.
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


def serve(rebuild=False):
    if sys.platform != "darwin" or not shutil.which("sandbox-exec"):
        raise ValueError("serving requires the macOS loopback sandbox")
    if CONTROL.exists():
        if rebuild:
            raise ValueError("stop the server before rebuilding")
        return status()["url"]
    STATE.mkdir(mode=0o700, exist_ok=True)
    if not RUN.exists():
        seed()
    # Ask the OS for a loopback port. A competing bind can win after close,
    # so retry startup with a new port if readiness fails.
    for _ in range(3):
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        control = {"port": port, "password": secrets.token_hex(32)}
        CONTROL.write_text(json.dumps(control))
        pending = STATE / "starting"
        pending.touch()
        process = subprocess.Popen(
            [sys.executable, __file__, "supervise", *([] if not rebuild else ["rebuild"])],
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
            body = {"username": subprocess.check_output(["id", "-un"], text=True).strip(),
                    "password": control["password"]}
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
    prefix = "/fixture/data"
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
        headers["X-Forwarded-Prefix"] = "/fixture/data"
    elif role in {"student", "admin", "cloud-super"}:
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
    result = {"status": response.status, "type": media,
              "cache": response.getheader("Cache-Control"),
              "location": response.getheader("Location")}
    disposition = response.getheader("Content-Disposition")
    if disposition is not None:
        result["disposition"] = re.sub(r"\d{4}-\d{2}-\d{2}(?=\.)", "<DATE>", disposition)
    if media == "application/json":
        result["body"] = json.loads(body.replace(identities()["student"].encode(), b"<STUDENT_EMAIL>"))
    elif media.startswith("text/plain") or (media == "text/csv" and response.status >= 400):
        result["body"] = body.decode().rstrip("\n")
    return result


def csv_view(body):
    header, *rows = csv.reader(io.StringIO(body.decode("utf-8"), newline=""))
    return {"header": header, "rows": len(rows)}


def xlsx_view(archive):
    main = "{http://schemas.openxmlformats.org/spreadsheetml/2006/main}"
    doc_rel = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}"
    workbook = ET.fromstring(archive.read("xl/workbook.xml"))
    relationships = ET.fromstring(archive.read("xl/_rels/workbook.xml.rels"))
    targets = {rel.attrib["Id"]: rel.attrib["Target"] for rel in relationships}
    shared = []
    if "xl/sharedStrings.xml" in archive.namelist():
        for item in ET.fromstring(archive.read("xl/sharedStrings.xml")):
            shared.append("".join(node.text or "" for node in item.iter(main + "t")))
    output = {}
    for sheet in workbook.find(main + "sheets"):
        target = targets[sheet.attrib[doc_rel + "id"]]
        path = target[1:] if target.startswith("/") else posixpath.normpath("xl/" + target)
        rows = ET.fromstring(archive.read(path)).find(main + "sheetData")
        if sheet.attrib["name"] in output:
            raise ValueError("duplicate workbook sheet")
        header = []
        for cell in (rows[0] if len(rows) else []):
            value = cell.findtext(main + "v")
            if cell.get("t") == "s":
                value = shared[int(value)]
            if cell.get("t") == "inlineStr":
                value = "".join(node.text or "" for node in cell.iter(main + "t"))
            header.append(value)
        output[sheet.attrib["name"]] = {"header": header, "rows": max(0, len(rows) - 1)}
    return output


def export(role, path):
    response, body = request(role, "GET", path)
    result = http_view(response, body)
    if response.status == 200:
        if result["type"] == "text/csv":
            result["data"] = csv_view(body)
        else:
            with zipfile.ZipFile(io.BytesIO(body)) as archive:
                if result["type"] == "application/zip":
                    entries = archive.namelist()
                    if len(entries) != len(set(entries)):
                        raise ValueError("duplicate CSV archive member")
                    result["data"] = {name: csv_view(archive.read(name)) for name in entries}
                else:
                    result["data"] = xlsx_view(archive)
    return result


def upload(role, name, field):
    path = HERE / name
    if not re.fullmatch(r"examples/[\w.-]+", name) or not path.is_file():
        raise ValueError("choose an upload fixture from examples")
    if not field.isidentifier():
        raise ValueError("invalid multipart field")
    return upload_bytes(role, path.name, path.read_bytes(), field)


def upload_bytes(role, name, contents, field):
    boundary = secrets.token_hex(16)
    body = (
        f'--{boundary}\r\nContent-Disposition: form-data; name="{field}"; filename="{name}"\r\n'
        "Content-Type: application/octet-stream\r\n\r\n"
    ).encode() + contents + f"\r\n--{boundary}--\r\n".encode()
    response, data = request(role, "POST", UPLOAD, body, f"multipart/form-data; boundary={boundary}")
    view = http_view(response, data)
    key = view.get("body", {}).get("upload_id") if isinstance(view.get("body"), dict) else None
    if key is not None:
        if not re.fullmatch(r"[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}", key):
            raise ValueError("upload ID is not a UUID")
        (STATE / "upload-id").write_text(key)
        view["body"]["upload_id"] = "<UPLOAD>"
    return view


def execute(role, decisions):
    payload = {"upload_id": (STATE / "upload-id").read_text(), "decisions": json.loads(decisions)}
    return http_view(*request(role, "POST", EXECUTE, json.dumps(payload).encode()))


def soft_delete(entity, entity_id):
    body = json.dumps({"action": "delete", "type": entity, "id": entity_id}).encode()
    return http_view(*request("owner", "POST", API + "/data", body))


def record(entity, entity_id):
    if entity not in {"students", "parents", "teachers", "rooms", "schedules"}:
        raise ValueError("unknown fixture entity")
    rows = db_query(
        f"SELECT deleted, deleted_at IS NULL, deleted_by IS NULL FROM {entity} WHERE id=?",
        (entity_id,),
    )
    return [dict(zip(("deleted", "deleted_at_is_null", "deleted_by_is_null"), row)) for row in rows]


def roster():
    names = ("parents", "students", "teachers", "rooms", "schedules",
             "attendance", "teacher_attendance", "import_log")
    return {name: db_query(f"SELECT count(*) FROM {name}")[0][0] for name in names}


def room_rows():
    return db_query("SELECT id, name, capacity FROM rooms ORDER BY id")


def student_dependencies(student_id):
    return {
        "attendance": db_query("SELECT count(*) FROM attendance WHERE student_id=?", (student_id,))[0][0],
        "detached": db_query("SELECT count(*) FROM attendance WHERE student_id='' AND student_name='Bob Wang'")[0][0],
        "schedule_lists": [
            schedule for schedule, ids in db_query("SELECT id, student_ids FROM schedules ORDER BY id")
            if student_id in (ids or "").split(";")
        ],
        "students": record("students", student_id),
        "task_items": db_query("SELECT count(*) FROM task_items WHERE scope=3 AND student_id=?", (student_id,))[0][0],
    }


def watch(where):
    if where not in {"nested", "root-event"}:
        raise ValueError("unknown watcher fixture step")
    if where == "nested":
        path = DATA / "csv/rooms.csv"
        path.write_text(path.read_text().replace("Lift Lab", "Watched Lab"))
    else:
        (DATA / "refresh.csv").write_text("refresh\n")
    deadline = time.monotonic() + (1.1 if where == "nested" else 3)
    while time.monotonic() < deadline:
        name = db_query("SELECT name FROM rooms WHERE id='R90'")[0][0]
        if name == "Watched Lab":
            return {"room": name}
        time.sleep(0.05)
    return {"room": db_query("SELECT name FROM rooms WHERE id='R90'")[0][0]}


def gotest(package, name):
    if package not in {".", "./internal/datastore"} or not re.fullmatch(r"Test\w+", name, re.ASCII):
        raise ValueError("expected one Go package and top-level test name")
    test_bin = "test-root" if package == "." else "test-datastore"
    with tempfile.TemporaryDirectory(prefix="data-gotest-") as scratch:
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
        case ["serve", "--rebuild-db"]:
            print(serve(rebuild=True))
        case ["supervise", *args]:
            supervise(args == ["rebuild"])
        case ["stop"]:
            stop()
            print("stopped")
        case ["gates", role, section, "--json"]:
            emit({path: http_view(*request(role, method, path)) for method, path in SECTION[section]})
        case ["request", role, method, path, "--json"]:
            emit(http_view(*request(role, method, path)))
        case ["request", role, method, path, body, "--json"]:
            emit(http_view(*request(role, method, path, body.encode())))
        case ["export", role, path, "--json"]:
            emit(export(role, path))
        case ["upload", role, name, field, "--json"]:
            emit(upload(role, name, field))
        case ["reupload-workbook", role, "--json"]:
            response, data = request(role, "GET", EXPORT + "/xlsx")
            if response.status != 200:
                raise ValueError("workbook download failed")
            emit(upload_bytes(role, "export.xlsx", data, "file"))
        case ["execute", role, decisions, "--json"]:
            emit(execute(role, decisions))
        case ["soft-delete", entity, entity_id, "--json"]:
            emit(soft_delete(entity, entity_id))
        case ["record", entity, entity_id, "--json"]:
            emit(record(entity, entity_id))
        case ["csv-rows", role, path, "--json"]:
            response, body = request(role, "GET", path)
            if response.status != 200 or response.getheader("Content-Type") != "text/csv":
                raise ValueError("expected a CSV download")
            emit(list(csv.reader(io.StringIO(body.decode())))[1:])
        case ["roster", "--json"]:
            emit(roster())
        case ["rooms", "--json"]:
            emit(room_rows())
        case ["student-dependencies", student_id, "--json"]:
            emit(student_dependencies(student_id))
        case ["namelist-state", "--json"]:
            emit(db_query(
                "SELECT first_name, last_name, grade, school FROM students "
                "WHERE id IN ('S001', 'S002') OR first_name='Lift' ORDER BY first_name"
            ))
        case ["watch", where, "--json"]:
            emit(watch(where))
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
