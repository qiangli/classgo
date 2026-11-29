# Shell frame contract (`CONTRACT.md`)

Behaviour of the frame half of ClassGo's Shell (app A of `docs/sub-apps.md`): the pages and APIs every other app sits in — the home tile page, the dashboard and admin frames and their navigation, the version, settings and preferences APIs, the people searches, the static files and the superadmin's scheduler monitor — as they answer on the local network and through the cloud tunnel. Spec v0.1 (2026-11-28), lifted from the running app on a synthetic state folder. Login, logout, the account switcher, sessions and the access-control middleware themselves are specified by the sibling surface `shell-session`; this contract only signs in to judge the frame per role. Nothing here reads a real ClassGo database, configuration or credential.

## How assertions are judged

- Commands run from this folder. `shellframe` is the launcher the lifecycle's `build` step writes; it runs the app through the verbs under "Commands".
- **State model: ordered assertions against one app and one state folder.** A run starts with a fresh HOME and TMPDIR and no app. C-002 starts the app, C-010 to C-013 sign in, C-127 stops it, C-129 starts it again on the same state folder, and C-137 stops it. Every assertion depends on the ones before it; C-138 to C-142 need no app.
- `{PORT}` binds on first match and applies in later steps; after the restart the port is new and is matched with `...`. The judge rewrites loopback addresses to `localhost` before comparing. In plain text, `...` matches any text: it stands for the build's commit, commit time, dirty flag and Go version (C-005), and for the month-dependent day count of KI-2 (C-110).
- `--json` outputs are compared structurally. An object without `"...": "..."` is **closed**: exactly the keys shown.
- Every other output, including the JSON bodies `request` prints, is compared as text, exactly as a console block gives it. Standard output and standard error are judged together.
- The scheduler's schedule text is derived from the gap between a job's next two runs, so a run must not fall within a day before a daylight-saving change (a daily job would then read `Every 23 hours` or `Every 25 hours`).
- An assertion that pins a known bug says so and names the issue (KI-2). Its correct behaviour is a `tbd` feature in `features.yaml`.

## The data

The state folder is seeded with a copy of the implementation's committed, synthetic sample `data/csv.example`, plus this folder's synthetic addition in `scripts/seed/`: the student S014 Nora Quinn, with the synthetic email `nora.quinn@example.test`. On the app's first start the launcher gives three people a password through the app's own first-time setup (`POST /api/login`, action `setup`), a random one kept in the state folder. The launcher's configuration names two synthetic administrators known only by email, so they can only arrive through the (simulated) cloud sign-in: `frame.admin@example.test` (role `admin`) and `frame.super@example.test` (role `superadmin`). The account running the app is the superadmin by rule; in this e2efake sandbox build its admin login takes the state folder's random password and never asks the operating system.

| Who | Session | Role in the assertions |
|---|---|---|
| sandbox superadmin | `--as superadmin` (LAN admin login) | sees the admin tiles, the Scheduler entry and the scheduler monitor |
| S014 Nora Quinn (student) | `--as student`, or `--sso nora.quinn@example.test` | user tiles, student navigation, preferences |
| T01 Sarah Smith (teacher) | `--as teacher`, or `--sso smith@example.com` | teacher navigation (Students) |
| P001 Wei Wang (parent) | `--as parent` | parent navigation |
| frame admin | `--sso frame.admin@example.test` | a plain admin through the cloud tunnel: admin frame without Scheduler, refused by the monitor |
| frame super | `--sso frame.super@example.test` | a superadmin email through the cloud tunnel: never elevated, refused |
| nobody | `--sso nobody@example.test` | an unknown email through the cloud tunnel: refused |

The people searches run against the sample roster: active students S001 to S010 and S014 (S011 Karen Davis and S012 Leo Martinez are not active), teachers T01 to T03 (T04 Michael Brown is not active), parents P001 to P008.

## The routes

| Route | Who | Reach | Assertions |
|---|---|---|---|
| `/api/version` | anyone | LAN and cloud | C-005 to C-009 |
| `/home` | anyone; tiles per session | LAN and cloud | C-014 to C-023 |
| `/dashboard` | any session (`RequireAuth`) | LAN and cloud | C-024 to C-030 |
| `/admin` | admin session (`RequireAdmin`) | LAN and cloud | C-031 to C-038 |
| `/api/settings` | anyone, read only | LAN and cloud | C-039 to C-043, C-135 |
| `/api/v1/preferences` | any session (`RequireAuth`) | LAN and cloud | C-044 to C-061, C-130 to C-134 |
| `/api/students/search`, `/api/teachers/search` | anyone | LAN and cloud | C-062 to C-075, C-152 to C-154 |
| `/api/users/search` | admin session (`RequireAdminAPI`) | LAN and cloud | C-076 to C-080, C-148 to C-151 |
| `/static/` | anyone | LAN and cloud | C-081 to C-091 |
| `/api/v1/scheduler/status`, `/api/v1/scheduler/jobs`, `/api/v1/scheduler/jobs/<id>`, `/api/v1/scheduler/jobs/<id>/run` | superadmin session (`RequireSuperAdminAPI`) | LAN only (404 over the tunnel) | C-092 to C-116, C-136, C-143 to C-145, C-147 |
| `/api/v1/scheduler/ws` | superadmin session (`RequireSuperAdminAPI`) | LAN only (404 over the tunnel) | C-117 to C-123, C-146 |
| `/static/scheduler/` | anyone (a static script) | LAN and cloud | C-124 to C-126 |

The scheduler monitor routes are mounted after the background scheduler starts (`main.go`); with the six jobs ClassGo schedules: `daily-backup`, `daily-attendance-export`, `report-daily-attendance`, `report-weekly-audit`, `report-monthly-dashboard` and `report-subscriptions`.

## Rules

1. **The version is public.** `/api/version` answers anyone, on the LAN and through the cloud tunnel, whatever the method, with exactly `app` (the configured app name), `commit` (the first 12 characters of the build's VCS revision), `commit_time`, `dirty` and `go` (C-005 to C-009).
2. **`/home` is the entry page without a session and the tile page with one.** Without a session it is the entry page with the login form, title `ClassGo` (C-014, C-015). With a session it is the tile page, title `ClassGo - Home`: Tasks and Classes for everyone, Profile when the session has a roster entity, and Admin, Mobile and Kiosk for an admin session (C-016 to C-019). Mobile and Kiosk are LAN-only surfaces: through the cloud tunnel they are shown greyed out as available on the local network only (C-021). The tiles are what the page's own app registry shows for that session; their layout, favourites and recent list are not specified.
3. **The dashboard frame needs a session; its navigation follows the user type.** Without a session the caller is redirected (302) to `/login`, on the LAN and through the cloud tunnel (C-024, C-025). With one, the navigation is Home, Tasks, My Items, Classes, Progress, plus Students for a teacher (C-026 to C-030). The sections themselves belong to other apps.
4. **The admin frame needs an admin session; Scheduler is for the superadmin.** Without a session, or with a user session (student, teacher, parent; LAN or cloud), the caller is redirected (302) to `/admin/login` (C-031 to C-036). The admin navigation is Home, Check In/Out, Attendance, Schedule, Progress, Audit, Reports, Import, Data, Staff, and Scheduler for a superadmin only (C-037, C-038).
5. **Cloud identities are never superadmin.** A superadmin email that arrives by cloud SSO with no roster entity, and an email that is neither on the roster nor an administrator, get the 403 Access denied page (C-022, C-023), also on the scheduler routes (C-095, C-120). A plain admin email arrives as a plain admin (C-021, C-038).
6. **Settings are read-only here.** `/api/settings` answers anyone `{"pin_mode", "require_pin"}`, whatever the method or body, and changes nothing (C-039 to C-043). The PIN settings are changed by the Check-in app's admin routes, not here.
7. **Preferences are per user, behind a session.** Without a session, reads and writes are redirected to `/login` and store nothing (C-044 to C-046). A session reads its own flat object of string values (`{}` when none) and writes any string keys; a write merges into the stored keys (C-047 to C-051). A body that is not a JSON object of strings is 400 `Invalid request`; methods other than GET and POST are 405 (C-053 to C-056). Preferences are keyed by the session's user, so another user sees none of them, and the same person signed in by cloud SSO sees the same ones (C-052, C-059). They are stored in the database and survive a restart (C-132, C-134).
8. **Student and teacher searches are public and list active people only, without contact details.** `q` matches the id, first, last or full name as a case-insensitive substring, ordered by first and last name, at most ten rows (C-153); inactive people are left out; no `q`, an empty `q` or no match is `[]` (C-062 to C-075). The student result carries id, names, grade, school and the PIN flag; the teacher result carries id, names and subjects; the other fields are empty.
9. **The people search** covers students, parents and teachers (up to five of each, inactive included) by id, name, email or phone, and needs at least two characters (C-076 to C-080). It answers admin sessions only (`RequireAdminAPI`), on the LAN and through the cloud tunnel: no session 401 `Authentication required`, a user session 403 `Admin access required` (C-148 to C-151).
10. **Static files.** `/static/` serves the app's embedded static folder to anyone, with media types by extension, lists a folder without an index, and answers 404 for a missing file (C-081 to C-087). A `..` segment never reaches a file outside it: the router cleans the path and redirects (307) to the cleaned path, which the root does not serve (404), and an encoded `..` is 404 (C-088 to C-091).
11. **The scheduler monitor is for the superadmin only, on the LAN only.** Over the cloud tunnel its APIs and its WebSocket answer 404 whatever the session, a plain admin's and a superadmin session made on the LAN included (C-094, C-096, C-099, C-102, C-119, C-121, C-143 to C-146). On the LAN its APIs answer 401 `Authentication required` without a session and 403 `Superadmin access required` for any session that is not a superadmin's (C-092, C-093, C-097, C-098, C-100, C-101, C-111). For the superadmin: the status (one scheduler, six jobs), the job list, one job by id, and running a job now (C-103 to C-116). A job id that is not a UUID is 400, an unknown one 404; a job takes GET, and POST only on `/run` (C-112 to C-116).
12. **The live WebSocket opens only for the superadmin.** The same gate runs before the upgrade: on the LAN no session 401 and other sessions 403; over the cloud tunnel 404, whatever the session (C-117 to C-121, C-146). The superadmin's handshake answers 101 with `Upgrade: websocket` (C-122); a plain GET without the upgrade headers is 400 (C-123). The upgrade takes only a same-origin handshake or one without an `Origin`, as a non-browser client sends (C-155). Same-origin means exactly one `Origin` header holding a valid `http` or `https` origin (scheme, host and optional port, nothing else) whose scheme, host (any letter case) and effective port (the scheme's default when none is written) equal the request's own (a host in brackets must be a valid unzoned IPv6 literal, `[::1]`, an IPv4-mapped `[::ffff:127.0.0.1]` included; a bracketed name or IPv4 address, or a zone, is malformed, in the `Origin` and in the request's `Host` alike, ClassGo's own `TestHostPortBrackets`); the request's scheme is `https` over TLS or when a loopback peer (Outpost) sends `X-Forwarded-Proto: https`, else `http`. Another origin, another scheme or port, and a present but empty, malformed, `null` or repeated `Origin` are refused with 403 before the upgrade (ClassGo's own `TestSchedulerWebSocketSameOrigin`; the launcher sends no `Origin`).
13. **The monitor's script** is a static file under `/static/scheduler/`, reachable for the superadmin's admin page and, holding no data, for anyone (C-124 to C-126).
14. **Stored state survives a restart; sessions do not** (C-127 to C-136).

## Commands

- **`shellframe serve`** starts this user's app when none runs, and prints its address, `http://127.0.0.1:PORT/`. The port is chosen at random among free ports. Run again while it runs, it prints the same address (C-002, C-003). After a stop it starts on the same state folder (C-129). On the first start of a state folder it gives the synthetic student, teacher and parent their password through the app's first-time setup.
- **`shellframe status --json`** reports whether the app runs (C-001, C-004, C-128).
- **`shellframe login superadmin|student|teacher|parent`** signs in through the app's own login route (`/admin/api/login` for the superadmin, `/api/login` for the others) with the state folder's random passwords, keeps the session cookie in the state folder, and prints the reply as `request` does (C-010 to C-013). Another name prints `error: unknown user: NAME (use superadmin, student, teacher or parent)` with exit 1 (C-140).
- **`shellframe request METHOD PATH [JSON-BODY] [--as NAME] [--cloud] [--sso EMAIL] [--jq FILTER] [--raw]`** sends one request to the running app on `127.0.0.1` and prints:
  - line 1: the status code, one space, and the media type of the reply in lowercase without parameters, or `-` when the reply has none;
  - for a redirect (3xx), line 2: `-> ` and the `Location` header as sent;
  - for an `application/json` reply to any method but HEAD, line 2: the body through `jq -cS FILTER` (default `.`), compact with object keys sorted;
  - nothing else.

  `JSON-BODY`, when given, is sent as is with `Content-Type: application/json`. `--as NAME` sends the session cookie of an earlier `login NAME`; without one it prints `error: not signed in as NAME (run: shellframe login NAME)` with exit 1 (C-130). `--cloud` adds `X-Forwarded-Prefix: /cloud`, which is how the app tells a request that came through the cloud tunnel. `--sso EMAIL` simulates an Outpost-signed cloud request for EMAIL: `X-Forwarded-Prefix: /cloud`, `Remote-User` and `X-Periscope-User` set to EMAIL, a fresh `X-Outpost-Identity-Ts`, and `X-Outpost-Identity-Sig`, the HMAC-SHA256 of the canonical payload under the state folder's synthetic `sso_secret`. `--raw` sends the path exactly as given (no client-side `..` folding). In PATH, `@job:NAME` stands for the id of the scheduler job NAME, which is random per start; the launcher looks it up with the superadmin session (it needs one), whoever the request is sent as. It exits 0 whatever the status code. Without a running app it prints `error: the app is not running (start it with: shellframe serve)` with exit 1 (C-139).
- **`shellframe page PATH [--as NAME] [--cloud] [--sso EMAIL]`** sends a GET and prints the first lines `request` prints, then, for an HTML reply, what the page shows: `title: TITLE`; `nav: A, B, ...`, the titles of the frame's navigation entries (`id="nav-..."`), in order; `listing: A, B, ...`, the entries of a file-server folder listing; and `tiles: A, B, ...`, the tiles of the home page's app registry as the page's script evaluates it for the session (a tile that needs a roster entity or an admin session is left out without one; a LAN-only tile on a cloud-tunnel page is suffixed ` (local network only)`). A line is printed only when the page has that part.
- **`shellframe ws [--as NAME] [--cloud] [--sso EMAIL]`** sends a WebSocket handshake (HTTP/1.1, `Connection: Upgrade`, `Upgrade: websocket`, version 13 and a fixed key) to `/api/v1/scheduler/ws`. When it upgrades it prints `101 upgrade: websocket` (the `Upgrade` header in lowercase) and closes after two seconds; otherwise it prints what `request` prints (C-117 to C-122).
- **`shellframe stop`** stops this user's app, drops the launcher's session cookies, and prints `stopped`, or `not running` when there was none, and exits 0 either way; the state folder is kept (C-127, C-137, C-138).
- A command line that names no known form prints the usage text, starting `usage: shellframe`, with exit 2 (C-141, C-142).

## Output rules

- **`status --json`** is one JSON object on one line with `"schema_version": "classgo-shellframe-launcher-v1"` and `running`; when the app runs it also has `url` (the address `serve` printed). It is **closed**: it describes the launcher, not the implementation.
- **Reply bodies** are ClassGo's own. They are compared as the text `request` prints; their key sets are as the assertions show.
- **Errors** of the launcher go to standard error as `error: <message>`, exit 1.

## Not covered

- Login, logout, the account switcher, session lifetime and cookies, login rate limiting and the access-control middleware as such: specified by `shell-session`. This contract signs in only to judge the frame per role.
- The pages' markup, styling and scripts beyond the title, navigation entries, folder listings and home tiles; the sections inside the dashboard and admin frames (other apps); the account switcher partial.
- Whether a redirect target is rewritten for the cloud tunnel: the frame's gates redirect to `/login` and `/admin/login` without the tunnel prefix (C-025, C-036); the proxy in front is out of scope.
- The scheduler WebSocket's messages after the upgrade (an initial job list, then updates every second), and the scheduler monitor's page in the admin frame.
- `tailwind.css`: a build output of `make build`, not committed; a `go build` alone serves no stylesheet (404).
- A database error in the searches or preferences (500 `Database error` or `Save failed`): no assertion can cause one.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the launcher and app built by this folder's lifecycle from the base commit, on the venue recorded in `SKILL.md`.

### C-001
Before anything is started, no app runs.
```console
$ shellframe status --json
{"running":false,"schema_version":"classgo-shellframe-launcher-v1"}
```
exit: 0

### C-002
Start the app on a fresh synthetic state folder, on a port the system chooses.
```console
$ shellframe serve
http://localhost:{PORT}/
```
exit: 0

### C-003
Starting again keeps the running app and prints the same address.
```console
$ shellframe serve
http://localhost:{PORT}/
```
exit: 0

### C-004
The app runs, at that address.
```console
$ shellframe status --json
{"running":true,"schema_version":"classgo-shellframe-launcher-v1","url":"http://localhost:{PORT}/"}
```
exit: 0

### C-005
Anyone, with no session, reads the build's version: the app name, the 12-character commit, its time, whether the tree was dirty and the Go version.
```console
$ shellframe request GET /api/version
200 application/json
{"app":"ClassGo","commit":"...","commit_time":"...","dirty":...,"go":"go..."}
```
exit: 0

### C-006
The version object has exactly these keys.
```console
$ shellframe request GET /api/version --jq keys
200 application/json
["app","commit","commit_time","dirty","go"]
```
exit: 0

### C-007
The commit is the 12-character short hash of the build's VCS stamp.
```console
$ shellframe request GET /api/version --jq '.commit | test("^[0-9a-f]{12}$")'
200 application/json
true
```
exit: 0

### C-008
The cloud tunnel gets the same reply, with no session.
```console
$ shellframe request GET /api/version --cloud --jq '[.app, (.go | startswith("go"))]'
200 application/json
["ClassGo",true]
```
exit: 0

### C-009
Any method is answered the same way.
```console
$ shellframe request POST /api/version --jq .app
200 application/json
"ClassGo"
```
exit: 0

### C-010
The checks sign in as the sandbox superadmin (the account running the app, with this state folder's random e2efake password) through the admin login.
```console
$ shellframe login superadmin
200 application/json
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-011
The checks sign in as the synthetic student S014 Nora Quinn (password set through the app's first-time setup by the launcher).
```console
$ shellframe login student
200 application/json
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-012
The checks sign in as the teacher T01 Sarah Smith.
```console
$ shellframe login teacher
200 application/json
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-013
The checks sign in as the parent P001 Wei Wang.
```console
$ shellframe login parent
200 application/json
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-014
With no session, /home is the entry page with the login form (title `ClassGo`), not the tile page.
```console
$ shellframe page /home
200 text/html
title: ClassGo
```
exit: 0

### C-015
The same through the cloud tunnel with no identity.
```console
$ shellframe page /home --cloud
200 text/html
title: ClassGo
```
exit: 0

### C-016
A student sees the user tiles: Tasks, Classes and Profile.
```console
$ shellframe page /home --as student
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Profile
```
exit: 0

### C-017
A teacher sees the same tiles.
```console
$ shellframe page /home --as teacher
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Profile
```
exit: 0

### C-018
A parent sees the same tiles.
```console
$ shellframe page /home --as parent
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Profile
```
exit: 0

### C-019
The superadmin (no roster entity, so no Profile) sees Tasks and Classes and the admin tiles Admin, Mobile and Kiosk, all usable on the LAN.
```console
$ shellframe page /home --as superadmin
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Admin, Mobile, Kiosk
```
exit: 0

### C-020
Through the cloud tunnel, a roster student signed in by Outpost SSO sees the same user tiles.
```console
$ shellframe page /home --sso nora.quinn@example.test
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Profile
```
exit: 0

### C-021
Through the cloud tunnel, a plain admin known by email gets the admin tiles, and Mobile and Kiosk are greyed out as local-network only.
```console
$ shellframe page /home --sso frame.admin@example.test
200 text/html
title: ClassGo - Home
tiles: Tasks, Classes, Admin, Mobile (local network only), Kiosk (local network only)
```
exit: 0

### C-022
A superadmin email arriving by cloud SSO is never elevated; with no roster entity it is refused with the Access denied page.
```console
$ shellframe page /home --sso frame.super@example.test
403 text/html
title: Access denied
```
exit: 0

### C-023
An email that is neither on the roster nor an administrator is refused the same way.
```console
$ shellframe page /home --sso nobody@example.test
403 text/html
title: Access denied
```
exit: 0

### C-024
With no session, the dashboard redirects to the login page.
```console
$ shellframe page /dashboard
302 text/html
-> /login
```
exit: 0

### C-025
The same through the cloud tunnel with no identity.
```console
$ shellframe page /dashboard --cloud
302 text/html
-> /login
```
exit: 0

### C-026
A student's dashboard navigation: Home, Tasks, My Items, Classes, Progress.
```console
$ shellframe page /dashboard --as student
200 text/html
title: ClassGo - Dashboard
nav: Home, Tasks, My Items, Classes, Progress
```
exit: 0

### C-027
A teacher's adds Students.
```console
$ shellframe page /dashboard --as teacher
200 text/html
title: ClassGo - Dashboard
nav: Home, Tasks, My Items, Classes, Students, Progress
```
exit: 0

### C-028
A parent's is the student's.
```console
$ shellframe page /dashboard --as parent
200 text/html
title: ClassGo - Dashboard
nav: Home, Tasks, My Items, Classes, Progress
```
exit: 0

### C-029
The superadmin's (no user type) is the student's.
```console
$ shellframe page /dashboard --as superadmin
200 text/html
title: ClassGo - Dashboard
nav: Home, Tasks, My Items, Classes, Progress
```
exit: 0

### C-030
A teacher signed in by cloud SSO gets the teacher navigation.
```console
$ shellframe page /dashboard --sso smith@example.com
200 text/html
title: ClassGo - Dashboard
nav: Home, Tasks, My Items, Classes, Students, Progress
```
exit: 0

### C-031
With no session, the admin page redirects to the admin login.
```console
$ shellframe page /admin
302 text/html
-> /admin/login
```
exit: 0

### C-032
A student session is not an admin session: redirected to the admin login.
```console
$ shellframe page /admin --as student
302 text/html
-> /admin/login
```
exit: 0

### C-033
A teacher session likewise.
```console
$ shellframe page /admin --as teacher
302 text/html
-> /admin/login
```
exit: 0

### C-034
A parent session likewise.
```console
$ shellframe page /admin --as parent
302 text/html
-> /admin/login
```
exit: 0

### C-035
A teacher signed in by cloud SSO likewise.
```console
$ shellframe page /admin --sso smith@example.com
302 text/html
-> /admin/login
```
exit: 0

### C-036
The cloud tunnel with no identity likewise.
```console
$ shellframe page /admin --cloud
302 text/html
-> /admin/login
```
exit: 0

### C-037
The superadmin's admin navigation ends with Scheduler.
```console
$ shellframe page /admin --as superadmin
200 text/html
title: ClassGo - Admin
nav: Home, Check In/Out, Attendance, Schedule, Progress, Audit, Reports, Import, Data, Staff, Scheduler
```
exit: 0

### C-038
A plain admin (cloud SSO, administrators list) gets the same navigation without Scheduler.
```console
$ shellframe page /admin --sso frame.admin@example.test
200 text/html
title: ClassGo - Admin
nav: Home, Check In/Out, Attendance, Schedule, Progress, Audit, Reports, Import, Data, Staff
```
exit: 0

### C-039
Anyone reads the check-in settings: PIN mode and whether a PIN is required.
```console
$ shellframe request GET /api/settings
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-040
The route writes nothing: a POST with new values answers the same settings.
```console
$ shellframe request POST /api/settings '{"pin_mode":"center","require_pin":true}'
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-041
The settings are unchanged after it.
```console
$ shellframe request GET /api/settings
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-042
The cloud tunnel reads the same.
```console
$ shellframe request GET /api/settings --cloud
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-043
An admin session reads the same.
```console
$ shellframe request GET /api/settings --as superadmin
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-044
With no session, reading preferences redirects to the login page.
```console
$ shellframe request GET /api/v1/preferences
302 text/html
-> /login
```
exit: 0

### C-045
With no session, writing preferences redirects to the login page and stores nothing.
```console
$ shellframe request POST /api/v1/preferences '{"theme":"dark"}'
302 -
-> /login
```
exit: 0

### C-046
The same through the cloud tunnel with no identity.
```console
$ shellframe request GET /api/v1/preferences --cloud
302 text/html
-> /login
```
exit: 0

### C-047
A user with no saved preferences reads an empty object.
```console
$ shellframe request GET /api/v1/preferences --as student
200 application/json
{}
```
exit: 0

### C-048
A user saves string preferences, any keys.
```console
$ shellframe request POST /api/v1/preferences '{"home_bg_enabled":"true","theme":"dark"}' --as student
200 application/json
{"ok":true}
```
exit: 0

### C-049
They read back as one flat object of strings.
```console
$ shellframe request GET /api/v1/preferences --as student
200 application/json
{"home_bg_enabled":"true","theme":"dark"}
```
exit: 0

### C-050
Saving a key again replaces its value and keeps the others.
```console
$ shellframe request POST /api/v1/preferences '{"theme":"light"}' --as student
200 application/json
{"ok":true}
```
exit: 0

### C-051
The merged result.
```console
$ shellframe request GET /api/v1/preferences --as student
200 application/json
{"home_bg_enabled":"true","theme":"light"}
```
exit: 0

### C-052
Preferences are per user: the teacher sees none of the student's.
```console
$ shellframe request GET /api/v1/preferences --as teacher
200 application/json
{}
```
exit: 0

### C-053
A body that is not JSON is refused.
```console
$ shellframe request POST /api/v1/preferences 'not json' --as teacher
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-054
A value that is not a string is refused.
```console
$ shellframe request POST /api/v1/preferences '{"n":1}' --as teacher
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-055
Only GET and POST are taken.
```console
$ shellframe request PUT /api/v1/preferences '{}' --as teacher
405 text/plain
```
exit: 0

### C-056
The refused writes stored nothing.
```console
$ shellframe request GET /api/v1/preferences --as teacher
200 application/json
{}
```
exit: 0

### C-057
An admin session has preferences of its own.
```console
$ shellframe request POST /api/v1/preferences '{"theme":"contrast"}' --as superadmin
200 application/json
{"ok":true}
```
exit: 0

### C-058
Read back.
```console
$ shellframe request GET /api/v1/preferences --as superadmin
200 application/json
{"theme":"contrast"}
```
exit: 0

### C-059
The same student signed in by cloud SSO reads the same preferences.
```console
$ shellframe request GET /api/v1/preferences --sso nora.quinn@example.test
200 application/json
{"home_bg_enabled":"true","theme":"light"}
```
exit: 0

### C-060
An empty object saves nothing and succeeds.
```console
$ shellframe request POST /api/v1/preferences '{}' --as parent
200 application/json
{"ok":true}
```
exit: 0

### C-061
The parent still has none.
```console
$ shellframe request GET /api/v1/preferences --as parent
200 application/json
{}
```
exit: 0

### C-062
Anyone searches active students by name; the result is a list of student objects (id, names, grade, school and PIN flag filled; contact fields empty).
```console
$ shellframe request GET '/api/students/search?q=nora'
200 application/json
[{"active":true,"address":"","birthplace":"","courses_outside":"","deleted":false,"dob":"","email":"","english_name":"","enroll_term":"","first_language":"","first_name":"Nora","grade":"9","graduation":"","id":"S014","last_name":"Quinn","major":"","notes":"","package":"","parent_id":"","phone":"","previous_schools":"","profile_status":"","require_pin":false,"school":"Washington High","years_in_us":""}]
```
exit: 0

### C-063
Matching is a case-insensitive substring of the last name, ordered by first name.
```console
$ shellframe request GET '/api/students/search?q=WANG' --jq 'map(.id)'
200 application/json
["S001","S002"]
```
exit: 0

### C-064
The id matches too; inactive students (S011, S012) are left out.
```console
$ shellframe request GET '/api/students/search?q=S01' --jq 'map(.id)'
200 application/json
["S010","S014"]
```
exit: 0

### C-065
The full name matches.
```console
$ shellframe request GET '/api/students/search?q=nora%20q' --jq 'map(.id)'
200 application/json
["S014"]
```
exit: 0

### C-066
An inactive student's own name finds nothing.
```console
$ shellframe request GET '/api/students/search?q=Leo'
200 application/json
[]
```
exit: 0

### C-067
No match is an empty list.
```console
$ shellframe request GET '/api/students/search?q=zzz'
200 application/json
[]
```
exit: 0

### C-068
No query is an empty list.
```console
$ shellframe request GET /api/students/search
200 application/json
[]
```
exit: 0

### C-069
An empty query is an empty list.
```console
$ shellframe request GET '/api/students/search?q='
200 application/json
[]
```
exit: 0

### C-152
The student search answers the cloud tunnel the same way.
```console
$ shellframe request GET '/api/students/search?q=WANG' --cloud --jq 'map(.id)'
200 application/json
["S001","S002"]
```
exit: 0

### C-153
It lists at most ten students: eleven active ids contain `S0`.
```console
$ shellframe request GET '/api/students/search?q=S0' --jq 'length'
200 application/json
10
```
exit: 0

### C-070
Anyone searches active teachers; the result is a list of teacher objects with their subjects (contact fields empty).
```console
$ shellframe request GET '/api/teachers/search?q=smith'
200 application/json
[{"active":true,"address":"","deleted":false,"email":"","first_name":"Sarah","id":"T01","last_name":"Smith","phone":"","subjects":["math","science"]}]
```
exit: 0

### C-071
Ordered by first name.
```console
$ shellframe request GET '/api/teachers/search?q=s' --jq 'map(.id)'
200 application/json
["T02","T01"]
```
exit: 0

### C-072
An inactive teacher (T04 Michael Brown) is not found.
```console
$ shellframe request GET '/api/teachers/search?q=brown'
200 application/json
[]
```
exit: 0

### C-073
No match is an empty list.
```console
$ shellframe request GET '/api/teachers/search?q=zzz'
200 application/json
[]
```
exit: 0

### C-074
No query is an empty list.
```console
$ shellframe request GET /api/teachers/search
200 application/json
[]
```
exit: 0

### C-075
Any method is answered the same way.
```console
$ shellframe request POST '/api/teachers/search?q=smith' --jq 'map(.id)'
200 application/json
["T01"]
```
exit: 0

### C-154
The teacher search answers the cloud tunnel the same way.
```console
$ shellframe request GET '/api/teachers/search?q=smith' --cloud --jq 'map(.id)'
200 application/json
["T01"]
```
exit: 0

### C-076
With an admin session, the people search covers students, parents and teachers, up to five of each, matching id, name, email or phone; each result carries its type and contact fields.
```console
$ shellframe request GET '/api/users/search?q=wang' --as superadmin
200 application/json
[{"email":"","first_name":"Alice","id":"S001","last_name":"Wang","phone":"","type":"Student"},{"email":"","first_name":"Bob","id":"S002","last_name":"Wang","phone":"","type":"Student"},{"email":"wei@example.com","first_name":"Wei","id":"P001","last_name":"Wang","phone":"555-1234","type":"Parent"}]
```
exit: 0

### C-077
Inactive people are included (T04).
```console
$ shellframe request GET '/api/users/search?q=t0' --as superadmin --jq 'map(.type + " " + .id)'
200 application/json
["Teacher T01","Teacher T02","Teacher T03","Teacher T04"]
```
exit: 0

### C-078
At most five per table.
```console
$ shellframe request GET '/api/users/search?q=example.com' --as superadmin --jq 'map(.type + " " + .id)'
200 application/json
["Student S007","Parent P001","Parent P002","Parent P003","Parent P004","Parent P005","Teacher T01","Teacher T02","Teacher T03","Teacher T04"]
```
exit: 0

### C-079
A query shorter than two characters is an empty list.
```console
$ shellframe request GET '/api/users/search?q=w' --as superadmin
200 application/json
[]
```
exit: 0

### C-080
No match is an empty list.
```console
$ shellframe request GET '/api/users/search?q=zz' --as superadmin
200 application/json
[]
```
exit: 0

### C-148
Without a session the people search is refused with 401.
```console
$ shellframe request GET '/api/users/search?q=wang'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-149
A user session is refused with 403.
```console
$ shellframe request GET '/api/users/search?q=wang' --as student
403 application/json
{"error":"Admin access required"}
```
exit: 0

### C-150
The cloud tunnel with no identity is refused with 401.
```console
$ shellframe request GET '/api/users/search?q=wang' --cloud
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-151
A plain admin through the cloud tunnel searches people.
```console
$ shellframe request GET '/api/users/search?q=wang' --sso frame.admin@example.test --jq 'map(.id)'
200 application/json
["S001","S002","P001"]
```
exit: 0

### C-081
A known script is served with its media type.
```console
$ shellframe request GET /static/js/theme.js
200 text/javascript
```
exit: 0

### C-082
An SVG answers HEAD with its media type.
```console
$ shellframe request HEAD /static/favicon.svg
200 image/svg+xml
```
exit: 0

### C-083
A PNG image.
```console
$ shellframe request GET /static/lern.png
200 image/png
```
exit: 0

### C-084
The same assets are served through the cloud tunnel without a session.
```console
$ shellframe request GET /static/js/theme.js --cloud
200 text/javascript
```
exit: 0

### C-085
A missing asset is 404.
```console
$ shellframe request GET /static/nope.js
404 text/plain
```
exit: 0

### C-086
A folder without an index is listed.
```console
$ shellframe page /static/
200 text/html
listing: css/, favicon-classgo.svg, favicon.svg, js/, lern.png, logo-classgo.svg, logo.svg
```
exit: 0

### C-087
A sub-folder likewise.
```console
$ shellframe page /static/js/
200 text/html
listing: confirm.js, fingerprint.js, reports-weekly-summary.js, theme.js, toast.js
```
exit: 0

### C-088
A `..` segment never leaves the static folder: the path is cleaned and redirected to the root path it names.
```console
$ shellframe request GET /static/../main.go --raw
307 text/html
-> /main.go
```
exit: 0

### C-089
Which is not a static file (the root serves only `/`).
```console
$ shellframe request GET /main.go
404 text/plain
```
exit: 0

### C-090
An encoded `..` segment is refused.
```console
$ shellframe request GET /static/%2e%2e/main.go --raw
404 text/plain
```
exit: 0

### C-091
An encoded slash inside a `..` segment is refused.
```console
$ shellframe request GET /static/..%2fmain.go --raw
404 text/plain
```
exit: 0

### C-092
With no session, the scheduler status is refused with 401.
```console
$ shellframe request GET /api/v1/scheduler/status
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-093
A student session is refused with 403.
```console
$ shellframe request GET /api/v1/scheduler/status --as student
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-094
A plain admin (cloud SSO) gets 404: the route is LAN-only.
```console
$ shellframe request GET /api/v1/scheduler/status --sso frame.admin@example.test
404 text/plain
```
exit: 0

### C-095
A superadmin email arriving by cloud SSO is not elevated: Access denied (403).
```console
$ shellframe request GET /api/v1/scheduler/status --sso frame.super@example.test
403 text/html
```
exit: 0

### C-096
The cloud tunnel with no identity gets 404.
```console
$ shellframe request GET /api/v1/scheduler/status --cloud
404 text/plain
```
exit: 0

### C-097
The job list refuses no session.
```console
$ shellframe request GET /api/v1/scheduler/jobs
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-098
The job list refuses a teacher.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as teacher
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-099
The job list answers a plain admin (cloud SSO) 404.
```console
$ shellframe request GET /api/v1/scheduler/jobs --sso frame.admin@example.test
404 text/plain
```
exit: 0

### C-100
One job refuses no session.
```console
$ shellframe request GET /api/v1/scheduler/jobs/00000000-0000-0000-0000-000000000000
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-101
Running a job refuses a parent.
```console
$ shellframe request POST /api/v1/scheduler/jobs/00000000-0000-0000-0000-000000000000/run --as parent
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-102
Running a job answers a plain admin (cloud SSO) 404.
```console
$ shellframe request POST /api/v1/scheduler/jobs/00000000-0000-0000-0000-000000000000/run --sso frame.admin@example.test
404 text/plain
```
exit: 0

### C-103
The superadmin reads the scheduler status: one scheduler, six jobs.
```console
$ shellframe request GET /api/v1/scheduler/status --as superadmin
200 application/json
{"schedulers":1,"totalJobs":6}
```
exit: 0

### C-104
Status takes GET only.
```console
$ shellframe request POST /api/v1/scheduler/status --as superadmin
405 application/json
{"error":"Method not allowed"}
```
exit: 0

### C-105
The six jobs by name.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as superadmin --jq 'sort_by(.name) | map(.name)'
200 application/json
["daily-attendance-export","daily-backup","report-daily-attendance","report-monthly-dashboard","report-subscriptions","report-weekly-audit"]
```
exit: 0

### C-106
Every job object has the same keys.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as superadmin --jq 'map(keys) | unique'
200 application/json
[["id","lastRun","name","nextRun","nextRuns","schedule","scheduleDetail","schedulerName","tags"]]
```
exit: 0

### C-107
Every job is in the scheduler `Default`, lists its next five runs and has no tags.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as superadmin --jq 'map(.schedulerName + " " + (.nextRuns | length | tostring) + " " + (.tags | tostring)) | unique'
200 application/json
["Default 5 null"]
```
exit: 0

### C-108
The daily and weekly jobs are described by the gap between their next two runs.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as superadmin --jq 'map(select(.name != "report-monthly-dashboard")) | sort_by(.name) | map(.name + ": " + .schedule + ", " + .scheduleDetail)'
200 application/json
["daily-attendance-export: Every 1 days, Duration: 1d","daily-backup: Every 1 days, Duration: 1d","report-daily-attendance: Every 1 days, Duration: 1d","report-subscriptions: Every 1 days, Duration: 1d","report-weekly-audit: Every 7 days, Duration: 7d"]
```
exit: 0

### C-109
One job by id (`@job:NAME` is the launcher's stand-in for the random id): not yet run, next run first in its list.
```console
$ shellframe request GET /api/v1/scheduler/jobs/@job:daily-backup --as superadmin --jq '{name, schedule, lastRun, first: (.nextRun == .nextRuns[0])}'
200 application/json
{"first":true,"lastRun":"","name":"daily-backup","schedule":"Every 1 days"}
```
exit: 0

### C-110
The monthly job is described the same way, so its text is the length in days of the coming month (known issue KI-2).
```console
$ shellframe request GET /api/v1/scheduler/jobs/@job:report-monthly-dashboard --as superadmin --jq '.schedule + " / " + .scheduleDetail'
200 application/json
"Every ... days / Duration: ...d"
```
exit: 0

### C-111
One job refuses a student, with the real id too.
```console
$ shellframe request GET /api/v1/scheduler/jobs/@job:daily-backup --as student
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-112
An id that is not a UUID is refused.
```console
$ shellframe request GET /api/v1/scheduler/jobs/not-a-uuid --as superadmin
400 application/json
{"error":"Invalid job ID"}
```
exit: 0

### C-113
An unknown UUID is not found.
```console
$ shellframe request GET /api/v1/scheduler/jobs/00000000-0000-0000-0000-000000000000 --as superadmin
404 application/json
{"error":"Job not found"}
```
exit: 0

### C-114
A job takes GET, and POST only on `/run`.
```console
$ shellframe request DELETE /api/v1/scheduler/jobs/@job:daily-backup --as superadmin
405 application/json
{"error":"Method not allowed"}
```
exit: 0

### C-115
The superadmin runs a job now.
```console
$ shellframe request POST /api/v1/scheduler/jobs/@job:report-daily-attendance/run --as superadmin
200 application/json
{"message":"Job executed"}
```
exit: 0

### C-116
Running an unknown job is not found.
```console
$ shellframe request POST /api/v1/scheduler/jobs/00000000-0000-0000-0000-000000000000/run --as superadmin
404 application/json
{"error":"Job not found"}
```
exit: 0

### C-117
With no session, the WebSocket handshake is refused with 401 before any upgrade.
```console
$ shellframe ws
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-118
A student session is refused with 403.
```console
$ shellframe ws --as student
403 application/json
{"error":"Superadmin access required"}
```
exit: 0

### C-119
A plain admin (cloud SSO) gets 404 before any upgrade.
```console
$ shellframe ws --sso frame.admin@example.test
404 text/plain
```
exit: 0

### C-120
A superadmin email by cloud SSO is refused (Access denied).
```console
$ shellframe ws --sso frame.super@example.test
403 text/html
```
exit: 0

### C-121
The cloud tunnel with no identity gets 404 before any upgrade.
```console
$ shellframe ws --cloud
404 text/plain
```
exit: 0

### C-122
The superadmin's handshake upgrades to a WebSocket.
```console
$ shellframe ws --as superadmin
101 upgrade: websocket
```
exit: 0

### C-123
A plain GET without the upgrade headers is refused by the WebSocket server.
```console
$ shellframe request GET /api/v1/scheduler/ws --as superadmin
400 text/plain
```
exit: 0

### C-155
A handshake without an Origin header, as a non-browser client sends it, still upgrades for the superadmin.
```console
$ shellframe ws --as superadmin
101 upgrade: websocket
```
exit: 0

### C-143
The scheduler status is LAN-only: a superadmin session made on the LAN gets 404 through the tunnel.
```console
$ shellframe request GET /api/v1/scheduler/status --as superadmin --cloud
404 text/plain
```
exit: 0

### C-144
So does the job list.
```console
$ shellframe request GET /api/v1/scheduler/jobs --as superadmin --cloud
404 text/plain
```
exit: 0

### C-145
Running a job through the tunnel gets 404 and runs nothing.
```console
$ shellframe request POST /api/v1/scheduler/jobs/@job:report-daily-attendance/run --as superadmin --cloud
404 text/plain
```
exit: 0

### C-146
The WebSocket handshake through the tunnel gets 404 before any upgrade.
```console
$ shellframe ws --as superadmin --cloud
404 text/plain
```
exit: 0

### C-147
The same session still reads the scheduler status on the LAN.
```console
$ shellframe request GET /api/v1/scheduler/status --as superadmin
200 application/json
{"schedulers":1,"totalJobs":6}
```
exit: 0

### C-124
The monitor's script folder is reachable for the superadmin and lists its script.
```console
$ shellframe page /static/scheduler/ --as superadmin
200 text/html
listing: app.js
```
exit: 0

### C-125
The script is served with its media type.
```console
$ shellframe request GET /static/scheduler/app.js --as superadmin
200 text/javascript
```
exit: 0

### C-126
It is a static file with no data: served without a session too.
```console
$ shellframe request GET /static/scheduler/app.js
200 text/javascript
```
exit: 0

### C-127
Stop the app; the state folder is kept.
```console
$ shellframe stop
stopped
```
exit: 0

### C-128
No app runs.
```console
$ shellframe status --json
{"running":false,"schema_version":"classgo-shellframe-launcher-v1"}
```
exit: 0

### C-129
Start it again on the same state folder; the port is new.
```console
$ shellframe serve
http://localhost:.../
```
exit: 0

### C-130
Sessions do not outlive the app: the launcher dropped its cookies at the stop.
```console
$ shellframe request GET /api/v1/preferences --as student
error: not signed in as student (run: shellframe login student)
```
exit: 1

### C-131
Sign in again.
```console
$ shellframe login student
200 application/json
{"ok":true,"redirect":"/home","role":"user"}
```
exit: 0

### C-132
The student's preferences survived the restart.
```console
$ shellframe request GET /api/v1/preferences --as student
200 application/json
{"home_bg_enabled":"true","theme":"light"}
```
exit: 0

### C-133
Sign in again as the superadmin.
```console
$ shellframe login superadmin
200 application/json
{"ok":true,"redirect":"/admin","role":"admin"}
```
exit: 0

### C-134
The superadmin's preferences survived too.
```console
$ shellframe request GET /api/v1/preferences --as superadmin
200 application/json
{"theme":"contrast"}
```
exit: 0

### C-135
The settings are unchanged.
```console
$ shellframe request GET /api/settings
200 application/json
{"pin_mode":"off","require_pin":false}
```
exit: 0

### C-136
The scheduler monitor is mounted again after the restart.
```console
$ shellframe request GET /api/v1/scheduler/status --as superadmin
200 application/json
{"schedulers":1,"totalJobs":6}
```
exit: 0

### C-137
Stop the app.
```console
$ shellframe stop
stopped
```
exit: 0

### C-138
Stopping again is not an error.
```console
$ shellframe stop
not running
```
exit: 0

### C-139
A request needs a running app.
```console
$ shellframe request GET /api/version
error: the app is not running (start it with: shellframe serve)
```
exit: 1

### C-140
Signing in needs a known user.
```console
$ shellframe login nobody
error: unknown user: nobody (use superadmin, student, teacher or parent)
```
exit: 1

### C-141
A request without a path prints the usage text.
```console
$ shellframe request GET
usage: shellframe ...
```
exit: 2

### C-142
An unknown verb prints the usage text.
```console
$ shellframe restart
usage: shellframe ...
```
exit: 2
