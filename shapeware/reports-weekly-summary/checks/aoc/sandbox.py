"""AOC scenario for the reports-weekly-summary shaped app. Run only inside the disposable image.

Account member A wishes, owner O reviews the spec change and consents to the
venue, contractor C builds in an isolated work copy and verifies with the
installed folder's checks, O approves the exact verified revision and undoes
it. Every step is asserted; the browser captures and a scrubbed summary are
written to /out. All identities and data are synthetic.
"""
import base64
import difflib
import io
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import tarfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

APP = "weekly-summary"
MOUNT = "/app/" + APP
SURFACE = "shapeware/reports-weekly-summary"
MODULE = "static/js/reports-weekly-summary.js"
FRONT = "http://127.0.0.1:18880"
ORIGIN = "http://127.0.0.1:18881"
ADMIN = "127.0.0.1:18882"
PAGES = 18883
ENGINE = 18884
VIEWER = 18890
OWNER, A, C = [f"{name}@example.invalid" for name in ("o", "a", "c")]
ROLES = {OWNER: "O", A: "A", C: "C"}
TOKEN = secrets.token_hex(24)
GRANTED = threading.Event()
HOME = Path.home()
BASHY_HOME = HOME / ".bashy"
CONFIG = HOME / ".config/matrix/agent.json"
OUT = Path("/out")
CLASSGO = Path("/classgo")
TOOLS = Path("/tools")
NODE_BIN = TOOLS / "node/bin"
CHROME = TOOLS / "chrome/shell/chrome-headless-shell"
APP_SRC = HOME / "app-src"
DEPLOY = HOME / "deploy"
INSTALLED = DEPLOY / SURFACE
WISH = "show the date range above the totals"
WHY = "the week's dates are what a student reads first, and the line above the totals does not show them"
EXPECT = "the summary shows the week's first and last day above the seven totals"
REQUEST = f"{WISH}\n\nWHY:\n- {WHY}\n\nEXPECT:\n- {EXPECT}\n"
SUMMARY = {"schema": "aoc-run-v1", "app": APP, "steps": []}

# The root verifier check of the shaped app: the trusted verifier freezes it
# from the base revision and runs it in its isolated clone of the candidate.
# It grades that clone with the INSTALLED folder's own checks (candidate.bsh,
# which also runs acceptance.bsh), exactly as the folder's Build step says.
INSTALLED_CHECK = """# Verifier check of the shaped weekly-summary preview (AOC harness).
# Grades the candidate clone (the working directory) with the installed
# shapeware folder's checks: candidate.bsh, which runs acceptance.bsh.
set -u
export PATH="@NODE@:@TOOLS@:$PATH"
exec "@TOOLS@/bashy" --bashsharp "@INSTALLED@/checks/candidate.bsh" "$PWD"
"""


def check(condition, message):
    if not condition:
        raise AssertionError(message)
    print(f"ok - {message}", flush=True)
    SUMMARY["steps"].append(message)


def run(*args, **kw):
    print("+", *args, flush=True)
    return subprocess.run(args, check=True, timeout=kw.pop("timeout", 300), **kw)


def output(*args, env=None, cwd=None, timeout=300, check_rc=True):
    print("+", *args, flush=True)
    proc = subprocess.run(args, env=env, cwd=cwd, text=True, capture_output=True, timeout=timeout)
    print(proc.stdout, proc.stderr, sep="", flush=True)
    if check_rc and proc.returncode:
        raise RuntimeError(f"{args[0]} exited {proc.returncode}")
    return proc


def ready(process, port):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"{process.args[0]} exited {process.returncode} before readiness")
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=.5):
                return
        except OSError:
            time.sleep(.1)
    raise TimeoutError(f"listener {port} did not start")


# ---- the fake satellite: the host grant copy ------------------------------

class Satellite(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/api/v1/hosts/self/grants":
            self.send_error(404)
            return
        if self.headers.get("Authorization") != "Bearer " + TOKEN:
            self.send_error(401)
            return
        data = {"host": "test-host", "owner": OWNER, "revision": 1,
                "members": [{"email": A, "circle": "company"},
                            {"email": C, "circle": "contractor"}],
                "groups": {"support": [A, C]}, "apps": {APP: [{"groups": ["support"]}]}}
        GRANTED.set()
        raw = json.dumps(data).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def log_message(self, *args):
        pass


# ---- owner CLI and site MCP clients ----------------------------------------

def owner_cli(*args):
    cmd = ["bashy", "shape", *args, "--json"]
    print("+", *cmd, flush=True)
    raw = subprocess.check_output(cmd, env=dict(os.environ, BASHY_PRINCIPAL=OWNER), text=True, timeout=120)
    print(raw, flush=True)
    return json.loads(raw)


def headers(user):
    result = {"X-Forwarded-Prefix": MOUNT}
    if user:
        result["X-Periscope-User"] = user
    return result


def call(user, tool, args):
    body = {"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": tool, "arguments": args}}
    hdr = dict(headers(user), Accept="application/json, text/event-stream",
               **{"Content-Type": "application/json", "MCP-Protocol-Version": "2025-06-18"})
    req = Request(FRONT + MOUNT + "/mcp", json.dumps(body).encode(), hdr)
    try:
        with urlopen(req, timeout=300) as res:
            raw = res.read().decode()
            print(user or "anonymous", tool, res.status, raw, flush=True)
            if res.headers.get_content_type() == "text/event-stream":
                raw, = [line[6:] for line in raw.splitlines() if line.startswith("data: ")]
            return json.loads(raw)["result"]
    except HTTPError as exc:
        print(user or "anonymous", tool, exc.code, exc.read().decode(), flush=True)
        raise


def success(user, tool, args):
    result = call(user, tool, args)
    if result.get("isError") or "structuredContent" not in result:
        raise AssertionError(f"{tool}: {result}")
    return result["structuredContent"]


def shape(user, verb, args):
    result = success(user, "shape_" + verb, args)
    check((result["principal"], result["app"], result["verb"]) == (user, APP, verb),
          f"{verb} attributed to {ROLES[user]} on the mounted app")
    return result["result"]


def refused(user, tool, args, reason):
    result = call(user, tool, args)
    text = (result.get("content") or [{}])[0].get("text", "")
    check(result.get("isError") and reason in text, f"{ROLES[user]} refused {tool}: {reason}")
    return text


def get(user, path):
    with urlopen(Request(FRONT + MOUNT + path, headers=headers(user)), timeout=30) as response:
        return response.read().decode(), dict(response.headers)


def served_version(user=A):
    return json.loads(get(user, "/_shaping/api/version")[0])["version"]


def wait_version(revision):
    deadline = time.monotonic() + 60
    last = None
    while time.monotonic() < deadline:
        try:
            last = served_version()
            if last == revision and served_version(C) == revision:
                return
        except (HTTPError, URLError, ConnectionError) as exc:
            last = str(exc)
        time.sleep(.5)
    raise AssertionError(f"served version {last!r}, expected {revision}")


def ledger():
    return owner_cli("ledger", APP, "--max-bytes", "-1")


def attempts(view):
    return [a for p in view["problems"] for a in p.get("attempts", [])]


def attempt(view, cid):
    found, = [a for a in attempts(view) if a.get("candidate") == cid]
    return found


def owner_candidate(cid):
    found, = [c for c in owner_cli("status", APP)["candidates"] if c["id"] == cid]
    return found


# ---- the shaped app's host: serves the owner's active revision -------------
#
# Like the website template's server, the app follows the owner's active
# revision of its managed checkout. Each revision is extracted once and served
# by the folder's own preview server (preview/weekly-summary.mjs, loopback).
# Candidate previews (/shape/APP/preview/ID/) are served from the verified
# candidate revision. The host adds a one-line banner naming the revision.

class Host:
    lock = threading.Lock()
    servers = {}

    @staticmethod
    def owner_status():
        raw = subprocess.check_output(["bashy", "shape", "status", APP, "--json"],
                                      env=dict(os.environ, BASHY_PRINCIPAL=OWNER), text=True, timeout=60)
        return json.loads(raw)

    @classmethod
    def server(cls, rev, repo=None):
        with cls.lock:
            if rev in cls.servers:
                return cls.servers[rev]
            tree = HOME / "host" / rev
            if not tree.exists():
                tmp = tree.with_name(rev + ".tmp")
                shutil.rmtree(tmp, ignore_errors=True)
                extract(rev, tmp, repo)
                tmp.rename(tree)
            env = dict(os.environ, WEEKLY_SUMMARY_IMPL=str(tree), WEEKLY_SUMMARY_STATE=str(tree.with_name(rev + ".state")))
            url = subprocess.check_output(["node", str(tree / SURFACE / "preview/weekly-summary.mjs"), "serve"],
                                          env=env, text=True, timeout=30).strip()
            cls.servers[rev] = url.rstrip("/")
            return cls.servers[rev]


class HostHandler(BaseHTTPRequestHandler):
    def reply(self, status, ctype, body, rev=None):
        raw = body if isinstance(body, bytes) else body.encode()
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(raw)))
        self.send_header("Cache-Control", "no-store")
        if rev:
            self.send_header("X-Served-Revision", rev)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(raw)

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        try:
            status = Host.owner_status()
            active = status["active"]
            path = self.path
            if path == "/_shaping/api/version":
                self.reply(200, "application/json", json.dumps({"version": active}), active)
                return
            rev, label = active, "served revision"
            m = re.match(rf"^/shape/{APP}/preview/([0-9a-f]+)(/.*)$", path)
            if m:
                found = [c for c in status["candidates"] if c["id"] == m.group(1)]
                if not found or found[0].get("status") != "verified" or not found[0].get("rev"):
                    self.reply(404, "text/plain", "no verified candidate\n")
                    return
                rev, label, path = found[0]["rev"], "candidate preview", m.group(2)
                repo = found[0].get("workspace")  # not imported into the managed checkout before approval
            else:
                repo = None
            base = Host.server(rev, repo)
            with urlopen(base + path, timeout=30) as res:
                body, ctype, code = res.read(), res.headers.get("Content-Type", "text/plain"), res.status
            if ctype.startswith("text/html"):
                banner = (f'<div id="aoc-revision" style="margin:1rem auto 0;max-width:72rem;font:12px monospace;'
                          f'color:#374151">{label}: {rev[:12]}</div>')
                body = body.decode().replace("</body>", banner + "</body>").encode()
            self.reply(code, ctype, body, rev)
        except HTTPError as exc:
            self.reply(exc.code, exc.headers.get("Content-Type", "text/plain"), exc.read())
        except Exception as exc:  # the host reports, the scenario asserts
            self.reply(502, "text/plain", f"host error: {exc}\n")

    def log_message(self, *args):
        pass


class ViewerFront(BaseHTTPRequestHandler):
    """The synthetic cloud front for a browser: stamps A's identity and the mount prefix."""

    def do_GET(self):
        if not self.path.startswith(MOUNT + "/"):
            self.send_error(404)
            return
        try:
            with urlopen(Request(FRONT + self.path, headers=headers(A)), timeout=30) as res:
                body, ctype, code = res.read(), res.headers.get("Content-Type", "text/plain"), res.status
        except HTTPError as exc:
            body, ctype, code = exc.read(), exc.headers.get("Content-Type", "text/plain"), exc.code
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


# ---- headless browser -------------------------------------------------------

def browser_env():
    conf = HOME / "fonts.conf"
    if not conf.exists():
        conf.write_text(f'<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig>'
                        f'<dir>{TOOLS / "fonts"}</dir><cachedir>{HOME / ".cache/fontconfig"}</cachedir></fontconfig>')
    return dict(os.environ, LD_LIBRARY_PATH=str(TOOLS / "chrome/lib"), FONTCONFIG_FILE=str(conf))


def browse(args, url):
    profile = HOME / "chrome-profile"
    argv = [str(CHROME), "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage", "--hide-scrollbars",
            "--no-first-run", f"--user-data-dir={profile}", "--window-size=1100,560",
            "--virtual-time-budget=8000", "--run-all-compositor-stages-before-draw", *args, url]
    proc = subprocess.run(argv, env=browser_env(), capture_output=True, timeout=120)
    if proc.returncode:
        print(proc.stderr.decode(errors="replace")[-4000:], flush=True)
        raise RuntimeError(f"headless browser exited {proc.returncode}")
    return proc.stdout.decode(errors="replace")


def capture(name, path=MOUNT + "/"):
    """Screenshot and rendered DOM of the served page, as the viewer A sees it in a browser."""
    url = f"http://127.0.0.1:{VIEWER}{path}"
    png = OUT / f"{name}.png"
    browse([f"--screenshot={png}"], url)
    dom = browse(["--dump-dom"], url)
    m = re.search(r'<div id="report-content"[^>]*>(.*?)</div>\s*</main>', dom, re.S)
    panel = m.group(1) if m else ""
    lines = [s for s in (re.sub(r"\s+", " ", t).strip() for t in re.sub(r"<[^>]*>", "\n", panel).split("\n")) if s]
    rev = re.search(r'<div id="aoc-revision"[^>]*>[^:<]*: ([0-9a-f]+)</div>', dom)
    (OUT / f"{name}.txt").write_text("\n".join(lines) + "\n")
    check(png.stat().st_size > 1000 and lines, f"browser captured {name}: {len(lines)} text lines, first {lines[:1]}")
    return {"png": png.name, "text": lines, "banner_revision": rev.group(1) if rev else ""}


# ---- the wish-to-spec step (manual review this sprint) ----------------------

def date_text(fixture):
    rng = (fixture or {}).get("date_range") or {}
    start, end = rng.get("From", rng.get("from")), rng.get("To", rng.get("to"))
    if not start:
        return None
    return start if start == end or not end else f"{start} to {end}"


def draft_spec_change(folder):
    """The spec change that A's wish implies, drafted from the spec alone.

    The view's first line is the date range. Wherever the spec expects the
    builder-shaped fixture's date line to read "undefined", the wish expects
    the fixture's own dates. Returns {relative path: new text} for changed files.
    """
    examples = folder / "examples"

    def fixture(name):
        try:
            return json.loads((examples / f"{name}.json").read_text())
        except (OSError, ValueError):
            return None

    changed = {}
    features = (folder / "features.yaml").read_text()
    out = []
    for line in features.splitlines(keepends=True):
        m = re.match(r"^(\s+- weekly-summary (?:render examples/([a-z0-9-]+)\.json|view --fixture ([a-z0-9-]+))(?: [^=]*)? => )(.*?)(\r?\n?)$", line)
        if m and " / " in m.group(4) + " / ":
            name = m.group(2) or m.group(3)
            want = date_text(fixture(name))
            parts = m.group(4).split(" / ")
            if want and parts and parts[0] == "undefined":
                line = m.group(1) + " / ".join([want] + parts[1:]) + m.group(5)
        out.append(line)
        m = re.match(r"^\s+- weekly-summary render examples/([a-z0-9-]+)\.json --expect examples/([a-z0-9-]+\.txt) => match", line)
        if m:
            want, txt = date_text(fixture(m.group(1))), examples / m.group(2)
            body = txt.read_text()
            first, _, rest = body.partition("\n")
            if want and first.strip() == "undefined":
                changed[f"examples/{m.group(2)}"] = want + "\n" + rest
    if "".join(out) != features:
        changed["features.yaml"] = "".join(out)
    return changed


def unified(rel, old, new):
    return "".join(difflib.unified_diff(old.splitlines(True), new.splitlines(True),
                                        fromfile=f"a/{rel}", tofile=f"b/{rel}"))


# ---- the contractor's edits --------------------------------------------------

MODULE_FIX = (
    "            var from = range.From !== undefined ? range.From : range.from;\n"
    "            var to = range.To !== undefined ? range.To : range.to;\n"
    "            out += '<div class=\"text-xs text-gray-400 mb-4\">' + from +\n"
    "                (from !== to ? ' to ' + to : '') + '</div>';\n")
MODULE_ALT = MODULE_FIX.replace('<div class=\"text-xs text-gray-400 mb-4\">', '<h2 class=\"date-range mb-4\">').replace("'</div>'", "'</h2>'")


def edit_module(text, replacement):
    pattern = re.compile(r"            out \+= '<div class=\"text-xs text-gray-400 mb-4\">' \+ range\.from \+\n"
                         r"\s+\(range\.from !== range\.to \? ' to ' \+ range\.to : ''\) \+ '</div>';\n")
    new, n = pattern.subn(lambda _: replacement, text)
    if n != 1:
        raise AssertionError("the module's date line is not where the contractor expected it")
    return new


# ---- set up ---------------------------------------------------------------------

def assemble_app():
    """The shaped app: the S3 standalone preview with the files it reads, as a git repo."""
    shutil.rmtree(APP_SRC, ignore_errors=True)
    (APP_SRC / "static/js").mkdir(parents=True)
    (APP_SRC / "templates").mkdir()
    shutil.copy(CLASSGO / MODULE, APP_SRC / MODULE)
    shutil.copy(CLASSGO / "templates/reports.html", APP_SRC / "templates/reports.html")
    shutil.copytree(CLASSGO / "shapeware", APP_SRC / "shapeware",
                    ignore=lambda d, names: [n for n in names if n in ("aoc", ".shapeware")])
    (APP_SRC / "checks").mkdir()
    (APP_SRC / "checks/installed.bsh").write_text(
        INSTALLED_CHECK.replace("@NODE@", str(NODE_BIN)).replace("@TOOLS@", str(TOOLS)).replace("@INSTALLED@", str(INSTALLED)))
    shutil.copy(APP_SRC / SURFACE / "shaped.json", APP_SRC / "shaped.json")
    (APP_SRC / ".gitignore").write_text(".shapeware/\n")
    run("git", "-C", str(APP_SRC), "init", "-q", "-b", "main")
    run("git", "-C", str(APP_SRC), "add", "-A")
    run("git", "-C", str(APP_SRC), "commit", "-q", "-m", "weekly summary preview: baseline")


def extract(rev, dest, repo=None):
    """The tree of rev (in the managed checkout, or a candidate's clone) written to dest; git archive needs no transport helpers."""
    archive = subprocess.check_output(["git", "-C", str(repo or BASHY_HOME / "src" / APP), "archive", rev], timeout=60)
    dest.mkdir(parents=True)
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        tar.extractall(dest, filter="data")


def install_folder(base):
    """The installed implementation and the installed folder, at the baseline revision."""
    extract(base, DEPLOY)
    run("git", "-C", str(DEPLOY), "init", "-q", "-b", "installed")
    run("git", "-C", str(DEPLOY), "add", "-A")
    run("git", "-C", str(DEPLOY), "commit", "-q", "-m", f"installed at {base}")
    lines = {}
    for step in ("source", "build", "test", "install"):
        proc = output("bashy", "dag", "-f", "dag.md", step, cwd=INSTALLED, check_rc=False, timeout=300)
        lines[step] = [ln for ln in proc.stdout.splitlines() if re.match(r"^(PASS|FAIL|TBD) ", ln)]
        check(proc.returncode == 0, f"installed folder lifecycle step {step} ran")
    impl = (INSTALLED / ".shapeware/impl").read_text().strip()
    check(Path(impl).resolve() == DEPLOY.resolve(), "the source step resolved the installed implementation")
    fails = [ln for ln in lines["test"] if ln.startswith("FAIL")]
    check(lines["test"] and not fails, f"installed checks pass on the baseline: {len(lines['test'])} lines, no FAIL")
    return lines["test"]


def start_outpost():
    proc = subprocess.Popen(["outpost", "start"])
    ready(proc, 18880)
    return proc


def serve(handler, port):
    server = ThreadingHTTPServer(("127.0.0.1", port), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()


# ---- the scenario -------------------------------------------------------------

def scenario(baseline_lines):
    record = SUMMARY.setdefault("record", {})
    policy = owner_cli("scope", "set", "--app", APP, "edit", "--circle", "company")
    check(policy["scopes"]["edit"]["circles"] == ["company"], "O granted the company circle edit scope (A)")
    status = owner_cli("status", APP)
    base = status["active"]
    check(base and served_version() == base and served_version(C) == base,
          "every member is served the owner's baseline revision")
    page, hdr = get(A, "/")
    check(hdr.get("X-Served-Revision") == base and "reports-weekly-summary.js" in page,
          "the mounted page is the S3 preview at the baseline revision")
    record["baseline"] = base
    before = capture("before")
    check(before["banner_revision"] == base[:12], "the browser shows the baseline revision before approval")
    record["capture_before"] = before

    # 1. A wishes: the wish is a request on O's queue; nothing builds.
    evidence_dir = BASHY_HOME / "src" / ".evidence"
    evidence_before = sorted(p.name for p in evidence_dir.rglob("*")) if evidence_dir.exists() else []
    req = shape(A, "wish", {"request": REQUEST})
    queued = owner_candidate(req["id"])
    check(queued["kind"] == "request" and queued["status"] == "requested" and queued["principal"] == A
          and queued["activation_principal"] == OWNER and not queued.get("rev"),
          "A's wish is a request on O's queue with no revision")
    found = [p for p in (BASHY_HOME / "shape-work").rglob(req["id"]) if (p / "candidate.json").is_file()]
    check(len(found) == 1 and not (found[0] / "work").exists() and not queued.get("workspace"),
          "A's request has a record and no work directory")
    evidence_after = sorted(p.name for p in evidence_dir.rglob("*")) if evidence_dir.exists() else []
    check(evidence_after == evidence_before and owner_cli("status", APP)["active"] == base and served_version() == base,
          "no build or verification ran for A's request; the served revision is unchanged")
    filed = attempt(ledger(), req["id"])
    check(filed["principal"] == A and filed["standing"] == "pending" and WHY in filed["request"]
          and EXPECT in filed["request"],
          "the ledger records A's wish with its reason and expected result, pending")
    record["request"] = {"id": req["id"], "ledger_why_field": filed.get("why", ""),
                         "ledger_expect_field": filed.get("expect", ""), "standing": filed["standing"]}
    for tool in ("shape_verify", "shape_preview", "shape_approve"):
        refused(A, tool, {"id": req["id"]}, "is not authorized for " + tool)

    # 2. C has no shape scope yet: the venue is not consented.
    refused(C, "shape_pull", {}, "shape scope required")

    # 3. O reviews the request and the spec change it implies (manual this sprint).
    shown = owner_cli("show", APP, req["id"])
    check(shown["request"].startswith(WISH), "O reads A's request on the queue")
    proposal = draft_spec_change(INSTALLED)
    diff = "".join(unified(f"{SURFACE}/{rel}", (INSTALLED / rel).read_text(), new) for rel, new in sorted(proposal.items()))
    print("proposed spec change\n" + diff, flush=True)
    changed = [ln for ln in diff.splitlines() if ln[:1] in "+-" and not ln.startswith(("+++", "---"))]
    removed = [ln[1:] for ln in changed if ln.startswith("-")]
    added = [ln[1:] for ln in changed if ln.startswith("+")]
    only_dates = len(removed) == len(added) and all(
        r.replace("undefined", "", 1) == re.sub(r"\d{4}-\d{2}-\d{2}( to \d{4}-\d{2}-\d{2})?", "", a, count=1)
        for r, a in zip(removed, added))
    check(only_dates, f"O reviewed the proposed spec change: {len(added)} expected lines, only the date line changes")
    protected = {"CONTRACT.md", "checks", "contract.bsh", "dag.md", "shaped.json", "preview"}
    check(not any(rel.split("/")[0] in protected for rel in proposal),
          "the spec change leaves the contract text, checks, effect cap, lifecycle and preview alone")
    for rel, new in proposal.items():
        (INSTALLED / rel).write_text(new)
    spec = [ln for ln in output("bashy", "dag", "-f", "dag.md", "test", cwd=INSTALLED, check_rc=False).stdout.splitlines()
            if re.match(r"^(PASS|FAIL|TBD) ", ln)]
    base_fails = [ln for ln in spec if ln.startswith("FAIL")]
    check(not proposal or base_fails, f"the accepted spec is not met by the baseline: {len(base_fails)} FAIL lines")
    owner_dir = HOME / "owner"
    owner_dir.mkdir(exist_ok=True)
    consent = {"request": req["id"], "spec_change_sha256": __import__("hashlib").sha256(diff.encode()).hexdigest(),
               "spec_change_files": sorted(proposal), "venue": {"kind": "oci", "network": "none", "app": APP},
               "contractor": "C", "scope": "shape"}
    (owner_dir / "consent.json").write_text(json.dumps(consent, indent=2))
    policy = owner_cli("scope", "set", "--app", APP, "shape", "--circle", "contractor")
    check(policy["scopes"]["shape"]["circles"] == ["contractor"], "O consented to the venue: C holds shape scope")
    record["spec_change"] = {"files": sorted(proposal), "expected_lines_changed": len(added), "diff": diff,
                             "baseline_fail_lines": base_fails}

    # 4. C builds in an isolated work copy and verifies with the installed checks.
    snapshot = shape(C, "pull", {})
    check(snapshot["revision"] == base, "C pulled O's active baseline source")
    stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime())
    work = HOME / "contractor" / ".shapeware/work" / f"reports-weekly-summary-{stamp}"
    work.mkdir(parents=True)
    originals = {}
    for f in snapshot["files"]:
        path = work / f["path"]
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(base64.b64decode(f["content"], validate=True))
        originals[f["path"]] = path.read_text(errors="replace")
    check(MODULE in originals and f"{SURFACE}/features.yaml" in originals, "the work copy holds the module and the spec")

    def build(variant, replacement):
        copy = work.with_name(work.name + "-" + variant)
        shutil.copytree(work, copy)
        (copy / MODULE).write_text(edit_module(originals[MODULE], replacement))
        for rel in proposal:
            shutil.copy(INSTALLED / rel, copy / SURFACE / rel)
        proc = output("bashy", "--bashsharp", str(INSTALLED / "checks/candidate.bsh"), str(copy),
                      env=dict(os.environ, PATH=f"{NODE_BIN}:{os.environ['PATH']}"), check_rc=False)
        grade = [ln for ln in proc.stdout.splitlines() if re.match(r"^(PASS|FAIL|TBD|VARIANT) ", ln)]
        check(proc.returncode == 0 and grade and not [ln for ln in grade if ln.startswith("FAIL")],
              f"C's {variant} work copy passes the installed checks ({sum(ln.startswith('PASS') for ln in grade)} PASS)")
        patch = "".join(unified(rel, originals[rel], (copy / rel).read_text())
                        for rel in sorted(originals) if (copy / rel).read_text(errors="replace") != originals[rel])
        return patch, grade

    patch1, grade1 = build("fix", MODULE_FIX)
    patch2, grade2 = build("alt", MODULE_ALT)
    cand1 = shape(C, "push", {"base_revision": base, "patch": patch1, "why": WHY, "expect": EXPECT,
                              "agent": "contractor-local"})
    check(cand1["status"] == "verified" and cand1["base_rev"] == base and cand1["rev"] != base
          and "activation_principal" not in cand1, "C's pushed work copy is a verified candidate on O's line")
    cand2 = shape(C, "push", {"base_revision": base, "patch": patch2, "why": WHY, "expect": EXPECT,
                              "agent": "contractor-local"})
    check(cand2["status"] == "verified" and cand2["base_rev"] == base and cand2["rev"] not in (base, cand1["rev"]),
          "C's alternative is a second verified candidate on the same base")
    full = owner_candidate(cand1["id"])
    evidence = json.loads(Path(full["verdict"]["evidence"]).read_text())
    named = [c for c in evidence["checks"] if c["name"] == "checks/installed.bsh"]
    check(full["verdict"]["pass"] and evidence["verdict"] == "pass" and named and named[0]["status"] == "pass"
          and (evidence["binding"]["principal"], evidence["binding"]["base"], evidence["binding"]["candidate"])
          == (OWNER, base, cand1["rev"]),
          "the trusted verifier ran the installed checks on the candidate revision for O's line")
    detail = named[0].get("detail", "")
    record["candidates"] = {"fix": {"id": cand1["id"], "rev": cand1["rev"], "grade": grade1},
                            "alt": {"id": cand2["id"], "rev": cand2["rev"], "grade": grade2},
                            "verifier_check_lines": [ln for ln in detail.splitlines() if re.match(r"^(PASS|FAIL|TBD|VARIANT) ", ln)]}
    vlines = record["candidates"]["verifier_check_lines"]
    check(any(ln.startswith("PASS ") for ln in vlines) and not any(ln.startswith("FAIL ") for ln in vlines),
          "the verifier's sealed evidence carries the installed checks' PASS lines and no FAIL")

    preview = shape(C, "preview", {"id": cand1["id"]})
    path = urlsplit(preview["url"]).path
    check(preview["candidate"]["rev"] == cand1["rev"] and path == f"/shape/{APP}/preview/{cand1['id']}/",
          "C received the isolated preview of the verified candidate")
    page, hdr = get(C, path)
    module, mhdr = get(C, path + "reports-weekly-summary.js")
    check(hdr.get("X-Served-Revision") == cand1["rev"] and "range.From" in module and mhdr.get("X-Served-Revision") == cand1["rev"],
          "C opened the mounted preview: it serves the candidate revision")
    record["capture_preview"] = capture("preview", MOUNT + path)
    check(owner_cli("status", APP)["active"] == base and served_version() == base,
          "the preview left the active and served revision at the baseline")
    refused(C, "shape_approve", {"id": cand1["id"]}, "owner tier required")
    check(owner_cli("status", APP)["active"] == base, "C's refused approve changed nothing")

    # 5. O approves the exact verified revision.
    approved = shape(OWNER, "approve", {"id": cand1["id"]})
    check(approved["id"] == cand1["id"] and approved["rev"] == cand1["rev"] and approved["status"] == "approved",
          "O approved the exact verified revision")
    history = owner_cli("history", APP)
    entry, = [v for v in history["versions"] if v["revision"] == cand1["rev"]]
    check(history["active"] == cand1["rev"] and entry["principal"] == OWNER and entry["author"] == C,
          "O's history makes C's revision active and credits C")
    wait_version(cand1["rev"])
    after = capture("after")
    check(after["banner_revision"] == cand1["rev"][:12] and after["text"] != before["text"],
          "the browser shows the approved revision, and the page changed")
    record["capture_after"] = after

    # 6. A stale candidate is refused, naming both revisions.
    text = refused(OWNER, "shape_approve", {"id": cand2["id"]}, f"active revision changed (base {base}, active {cand1['rev']})")
    check(owner_cli("status", APP)["active"] == cand1["rev"] and served_version() == cand1["rev"],
          "the stale approval left the approved revision served")
    record["stale_refusal"] = text
    before_undo = attempts(ledger())
    count = len(before_undo)

    # 7. O undoes; the baseline is served again; the ledger keeps every attempt.
    # Undo restores through the trusted gate, which grades the baseline with
    # the installed checks: while O's accepted spec is installed the baseline
    # fails it and the gate refuses. O's undo is therefore two steps: withdraw
    # the spec change from the installed folder (manual, as its review was),
    # then `bashy shape undo`.
    proc = subprocess.run(["bashy", "shape", "undo", APP, "--json"], env=dict(os.environ, BASHY_PRINCIPAL=OWNER),
                          text=True, capture_output=True, timeout=300)
    print(proc.stdout, proc.stderr, sep="", flush=True)
    gate = [ln.strip() for ln in (proc.stdout + proc.stderr).splitlines() if "refused" in ln]
    if proc.returncode == 0:
        record["undo_with_spec_installed"] = "allowed"
    else:
        check(gate and owner_cli("status", APP)["active"] == cand1["rev"],
              f"while O's accepted spec is installed, the trusted gate refuses to restore the baseline: {gate[-1] if gate else ''}")
        record["undo_with_spec_installed"] = gate[-1]
        for rel in proposal:
            (INSTALLED / rel).write_text(subprocess.check_output(
                ["git", "-C", str(DEPLOY), "show", f"HEAD:{SURFACE}/{rel}"], text=True))
        spec = [ln for ln in output("bashy", "dag", "-f", "dag.md", "test", cwd=INSTALLED, check_rc=False).stdout.splitlines()
                if re.match(r"^(PASS|FAIL|TBD) ", ln)]
        check(spec and not [ln for ln in spec if ln.startswith("FAIL")],
              "O withdrew the spec change: the installed checks pass on the baseline again")
        owner_cli("undo", APP)
    check(owner_cli("status", APP)["active"] == base, "O's undo made the baseline active")
    wait_version(base)
    undone = capture("undo")
    check(undone["banner_revision"] == base[:12] and undone["text"] == before["text"],
          "the browser shows the baseline again after undo, as before approval")
    record["capture_undo"] = undone
    view = ledger()
    kept = {a.get("candidate") for a in attempts(view)}
    check(len(attempts(view)) >= count and all(a.get("candidate") in kept for a in before_undo),
          f"the ledger deleted nothing ({count} attempts before undo, {len(attempts(view))} after)")
    fix, alt, filed = attempt(view, cand1["id"]), attempt(view, cand2["id"]), attempt(view, req["id"])
    check(fix["standing"] == "undone" and fix["principal"] == C and fix["why"] == WHY and fix["expect"] == EXPECT,
          "the ledger shows C's approved attempt undone, with A's reason and expected result")
    check(alt["standing"] in ("failed", "pending") and filed["standing"] == "pending",
          f"the ledger keeps the stale attempt ({alt['standing']}) and A's request (pending)")
    for cid in (req["id"], cand1["id"], cand2["id"]):
        check(any(p.is_dir() for p in (BASHY_HOME / "shape-work").rglob(cid)), f"candidate record {cid[:8]} still exists")
    record["ledger"] = [{"candidate": a.get("candidate", ""), "principal": a.get("principal", ""),
                         "standing": a["standing"], "rev": a.get("rev", ""), "why": a.get("why", ""),
                         "expect": a.get("expect", ""), "observed": a.get("observed", "")} for a in attempts(view)]


def scrub(value, home):
    """Public artifacts carry roles, revisions and loopback ports only."""
    if isinstance(value, dict):
        return {k: scrub(v, home) for k, v in value.items()}
    if isinstance(value, list):
        return [scrub(v, home) for v in value]
    if not isinstance(value, str):
        return value
    for email, role in ROLES.items():
        value = value.replace(email, role)
    value = value.replace(TOKEN, "<token>")
    value = value.replace(str(home), "~")
    value = re.sub(r"[\w.+-]+@[\w-]+(\.[\w-]+)+", "<email>", value)
    value = re.sub(r"(/[\w.-]+)*/(tmp|home|root|Users|var)/[^\s\"']*", "<path>", value)
    return value


def main():
    os.environ.update(PATH=f"/tools:{NODE_BIN}:/python/bin:/usr/bin:/bin",
                      BASHY_HOME=str(BASHY_HOME), BASHY_HINTS="off",
                      GIT_TERMINAL_PROMPT="0", USER="bashy", LOGNAME="bashy", GOMAXPROCS="4",
                      OUTPOST_ADMIN_ADDR=ADMIN, OUTPOST_INGRESS_TRUST_LOOPBACK="1")
    started = time.time()
    for tool in ("bashy", "outpost", "git", "node"):
        check(shutil.which(tool), f"{tool} found on the sandbox PATH")
    SUMMARY["tools"] = {"node": subprocess.check_output(["node", "--version"], text=True).strip(),
                        "browser": subprocess.check_output([str(CHROME), "--version"], env=browser_env(), text=True).strip()}
    run("git", "config", "--global", "user.name", "Fixture")
    run("git", "config", "--global", "user.email", OWNER)
    CONFIG.parent.mkdir(parents=True, exist_ok=True)
    config = {"agent_name": "test-host", "oauth2_email": OWNER, "portal_url": ORIGIN, "access_token": TOKEN,
              "token": secrets.token_hex(24), "server_addr": "127.0.0.1",
              "server_port": 18885, "remote_port": 18886, "local_addr": "127.0.0.1:18880", "apps": []}
    CONFIG.write_text(json.dumps(config))
    CONFIG.chmod(0o600)
    serve(Satellite, 18881)
    proc = start_outpost()
    check(GRANTED.wait(15), "outpost fetched the synthetic grant copy")

    assemble_app()
    run("bashy", "app", "add", APP, "--type", "shaped", "--source", str(APP_SRC), "--label", "Weekly summary preview")
    shown = json.loads(output("bashy", "app", "show", APP, "--json").stdout)
    check(shown.get("type") == "shaped", "the S3 preview is registered as a shaped app")
    base = owner_cli("status", APP)["active"]
    check(re.fullmatch(r"[0-9a-f]{40}", base or ""), "the owner's line has a baseline revision")
    baseline_lines = install_folder(base)
    SUMMARY["installed_baseline_lines"] = len(baseline_lines)

    serve(HostHandler, PAGES)
    run("outpost", "apps", "add", APP, "--port", str(PAGES), "--trust-cloud-identity")
    proc.terminate()
    proc.wait(timeout=30)
    config = json.loads(CONFIG.read_text())
    app, = [a for a in config["apps"] if a["name"] == APP]
    check(app["trust_cloud_identity"] and app["sso_secret"], "outpost provisioned the app's signing key")
    app.update(mcp_port=ENGINE, require_login=True)
    CONFIG.write_text(json.dumps(config))
    GRANTED.clear()
    start_outpost()
    check(GRANTED.wait(15), "grants fetched after mounting the site MCP")
    engine = subprocess.Popen(["bashy", "mcp", "serve", "--transport", "http", "--tools", "site",
                               "--outpost", "--site-app", APP, "--listen", f"127.0.0.1:{ENGINE}"])
    ready(engine, ENGINE)
    serve(ViewerFront, VIEWER)

    scenario(baseline_lines)
    SUMMARY["seconds"] = round(time.time() - started)
    SUMMARY["result"] = "PASS"
    (OUT / "summary.json").write_text(json.dumps(scrub(SUMMARY, HOME), indent=2) + "\n")
    for name in ("before", "preview", "after", "undo"):
        text = OUT / f"{name}.txt"
        text.write_text(scrub(text.read_text(), HOME))
    print("PASS aoc weekly-summary shaping", flush=True)


def reaper():
    """As the container's PID 1, reap orphans (the preview servers detach) and run the scenario in a child.

    Without this an exited, detached preview server stays a zombie of PID 1,
    and the folder's `stop` reports that it did not stop.
    """
    child = os.fork()
    if child == 0:
        main()
        os._exit(0)
    while True:
        pid, status = os.wait()
        if pid == child:
            os._exit(os.waitstatus_to_exitcode(status))


if __name__ == "__main__":
    if os.getpid() == 1:
        reaper()
    else:
        main()
