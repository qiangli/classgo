# Check-in contract (`CONTRACT.md`)

Behaviour of ClassGo's Check-in app (app B of `docs/sub-apps.md`: the front desk for students and staff), as its 21 routes answer on the local network and through the cloud tunnel. Spec v0.1 (2026-11-28), lifted from the running app on a synthetic state folder. Nothing here reads a real ClassGo database, configuration or credential, and nothing logs in.

## How assertions are judged

- Commands run from this folder. `checkin` is the launcher the lifecycle's `build` step writes; it runs the app through the verbs under "Commands".
- **State model: ordered assertions against one app and one state folder.** A run starts with a fresh HOME and no app. C-002 starts the app with PIN mode `off`, C-078 stops it, C-079 starts it again on the same state folder with PIN mode `center`, and C-096 stops it. Every assertion depends on the ones before it; C-100 to C-102 need no app.
- `{PORT}` binds on first match and applies in later steps; after the restart the port is new and is matched with `...`. The judge rewrites loopback addresses to `localhost` before comparing. In plain text, `...` matches any text.
- `--json` outputs are compared structurally. An object without `"...": "..."` is **closed**: exactly the keys shown.
- Every other output, including the JSON bodies `request` prints, is compared as text, exactly as a console block gives it. Standard output and standard error are judged together.
- The dates the app writes are those of the day of the run, so a run must not cross local midnight.

## The data

The state folder is seeded with a copy of the implementation's committed, synthetic sample `data/csv.example`. The people the assertions use:

| Id | Name | Role in the assertions |
|---|---|---|
| S001 | Alice Wang | has two pending sign-off tasks (22 and 23); answers them at checkout |
| S002 | Bob Wang | checks in by id at the kiosk; stays checked in across the restart |
| S003 | Carlos Garcia | refused by the device cooldown, then by the center PIN |
| S006 | Frank Miller | has no sign-off task; plain checkout |
| T01 | Sarah Smith | teacher check-in and checkout |
| T02 | James Johnson | teacher check-in in center PIN mode |

The task items are the ones ClassGo seeds into an empty database: S001 has "Algebra Chapter 5 Homework" (22) and "Essay Draft: My Summer" (23), both personal to-dos that require sign-off; S002 has "Geometry Worksheet" (24); S006 has none.

## The routes

| Route | Who | Reach | Assertions |
|---|---|---|---|
| `/` | anyone | LAN and cloud | C-049, C-050 |
| `/kiosk` | front desk | LAN only | C-051, C-053 |
| `/api/checkin`, `/api/checkout`, `/api/status` | student | LAN only | C-005 to C-018, C-029 to C-033, C-054 to C-056, C-083 to C-086 |
| `/api/teacher/checkin`, `/api/teacher/checkout`, `/api/teacher/status` | staff | LAN only | C-034 to C-045, C-057 to C-059, C-088, C-089 |
| `/api/pin/check`, `/api/student/pin/setup` | student | LAN only | C-046 to C-048, C-060, C-061, C-082 |
| `/api/tracker/due`, `/api/tracker/respond` | student, at checkout | not asserted here | C-016, C-018 to C-028, C-087 |
| `/api/tracker/late-signoff` | staff, admin (session) | session required | C-071, C-077 |
| `/api/admin/pin`, `/api/admin/pin/toggle`, `/api/admin/pin/mode` | admin (session) | admin API | C-063 to C-065, C-073 |
| `/api/v1/student/pin/reset`, `/api/v1/student/pin/require` | admin (session) | admin API | C-066, C-067, C-074, C-075 |
| `/api/v1/audit/flags`, `/api/v1/audit/devices`, `/api/v1/audit/dismiss` | admin (session) | admin API | C-068 to C-070, C-076 |

Parents have no feature in this app.

## Rules

1. **A student checks in once a day.** By full name or by student id (C-006, C-009). A second check-in the same day, while the first is open, is acknowledged with `Already checked in today!` and records nothing (C-007). "The same" is decided by the exact name string the request carries; known issue KI-2 (C-033).
2. **Only roster names are accepted at check-in.** A name is a roster name when it equals a student's first and last name joined by one space, ignoring case, or a student's first name alone. Boundary pair: `Ghost Student` is refused with 400 (C-010); `Alice Wang` is accepted (C-006). A request with neither name nor id is refused (C-011); a body that is not JSON is refused (C-012). The same holds for teachers against the teacher roster (C-041 to C-043).
3. **A device cannot check in a second student within its cooldown:** two minutes from the mobile page, 30 seconds from the kiosk. A device is the caller's address plus the `fingerprint` and `device_id` the page sends. The refusal is 429 with the seconds left (C-015). The same student again is not refused (C-007).
4. **Pending sign-off tasks block the plain checkout.** A student with a due task that requires sign-off gets `pending_tasks: true` and the list of those tasks, and stays checked in (C-016, C-017, C-021). Teachers have no such gate (C-038).
5. **The sign-off checkout commits responses and checkout together.** `/api/tracker/respond` takes one response per task, with `status` `done` or `not_done` and `item_type` `global` or `personal`; anything else refuses the whole request before anything is written. Boundary pairs: `finished` is refused and `not_done` accepted (C-019, C-022); `other` is refused and `personal` accepted (C-020, C-022). On success the student is checked out and the responses are stored with that attendance row (C-022, C-023, C-027); a task answered `not_done` stays due (C-024). With no open check-in nothing is stored (C-025). A name not on the roster is not refused as such today: known issue KI-1 (C-028).
6. **A checkout needs an open check-in of the day** (C-031, C-039).
7. **PIN modes.** The app's PIN mode is `off` or `center`; the launcher sets it in the app's configuration at start (C-002, C-079) and refuses any other value (C-100). With `off`, no PIN is asked (C-046, C-047). With `center`, every student check-in, plain checkout and sign-off checkout needs the day's center PIN: without one the reply is 200 with `needs_pin: true`, a wrong one is 401 `Invalid PIN` (C-082 to C-087), the right one is accepted (C-090, C-091). Teachers never need a PIN (C-088, C-089, C-092). A student the admin flagged needs their own daily PIN in either mode (C-093 to C-095).
8. **Students cannot set a PIN.** The setup route refuses every request with 403 (C-048); known issue KI-3.
9. **The physical surfaces are LAN-only.** A request carrying `X-Forwarded-Prefix` (every request through the cloud tunnel carries it) gets 404 on `/kiosk`, `/api/checkin`, `/api/checkout`, `/api/status`, `/api/teacher/checkin`, `/api/teacher/checkout`, `/api/teacher/status`, `/api/pin/check` and `/api/student/pin/setup`, whatever the method (C-053 to C-062). The same routes answer on the LAN (C-005 to C-051).
10. **The admin routes need an admin session.** Without a session the admin APIs answer 401 `Authentication required` (C-063 to C-070) and the late sign-off redirects to `/login` (C-071); the refused requests change nothing (C-072). What an admin can do is pinned by ClassGo's own tests (C-073 to C-077), because the launcher never logs in.
11. **Stored state survives a stop** (C-081).
12. **Methods.** The write routes take POST only and answer any other method with 405 (C-013, C-026, C-044); other paths are 404 (C-052).

## Commands

- **`checkin serve [--pin-mode off|center]`** starts this user's app when none runs, and prints its address, `http://127.0.0.1:PORT/`. The port is chosen at random among free ports; there is no fixed port. Run again while it runs, it prints the same address and ignores `--pin-mode` (C-002, C-003). The default PIN mode is `off`. After a stop it starts on the same state folder (C-079). An unknown PIN mode prints `error: unknown PIN mode: MODE (use off or center)` with exit 1 and starts nothing (C-100).
- **`checkin status --json`** reports whether the app runs (C-001, C-004, C-080, C-098).
- **`checkin request METHOD PATH [JSON-BODY] [--cloud]`** sends one request to the running app on `127.0.0.1` and prints:
  - line 1: the status code, one space, and the media type of the reply in lowercase without parameters (`application/json`, `text/html`, `text/plain`), or `-` when the reply has none;
  - for a redirect (3xx), line 2: `-> ` and the `Location` header as sent;
  - for an `application/json` reply to any method but HEAD, line 2: the body as `jq -cS .` prints it, compact with object keys sorted;
  - nothing else.

  `JSON-BODY`, when given, is sent as is with `Content-Type: application/json`. `--cloud` adds the header `X-Forwarded-Prefix: /cloud`, which is how the app tells a request that came through the cloud tunnel (C-053 to C-061). It exits 0 whatever the status code. Without a running app it prints `error: the app is not running (start it with: checkin serve)` with exit 1 (C-099).
- **`checkin stop`** stops this user's app and prints `stopped`, or `not running` when there was none, and exits 0 either way; the state folder is kept (C-078, C-096, C-097).
- **`checkin gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation and prints exactly `PASS NAME` with exit 0, or `FAIL NAME` with exit 1 (shapeware spec §6).
- A command line that names no known form prints the usage text, starting `usage: checkin`, with exit 2 (C-101, C-102).

## Output rules

- **`status --json`** is one JSON object on one line with `"schema_version": "classgo-checkin-launcher-v1"` and `running`; when the app runs it also has `url` (the address `serve` printed) and `pin_mode`. It is **closed**: it describes the launcher, not the implementation, so an implementation has nothing to add.
- **Reply bodies** are ClassGo's own. They are compared as the text `request` prints; their key sets are as the assertions show.
- **Errors** of the launcher go to standard error as `error: <message>`, exit 1.

## Not covered

- The pages' content. `/` and `/kiosk` are asserted by status and media type only: they carry the machine's network addresses and a QR code of them, which differ per host.
- A correct center or personal PIN through the launcher. The day's PIN is random and only an admin can read it, and the launcher never logs in; ClassGo's own tests cover it (C-090, C-091, C-093 to C-095).
- What an admin sees and changes through a session: covered by ClassGo's own tests only, and of those not the center PIN change (`/api/admin/pin`), the PIN toggle (`/api/admin/pin/toggle`), the device summary and the dismissal of an audit flag, which have no test of their own today.
- `device_type` values other than `mobile` and `kiosk` (the app treats them as `mobile`), and the `fingerprint` field.
- Behaviour over the cloud tunnel beyond the LAN-only 404s.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the launcher and app built by this folder's lifecycle from the certified commit, on the venue recorded in `SKILL.md`.

### C-001
Before anything is started, no app runs.
```console
$ checkin status --json
{"running":false,"schema_version":"classgo-checkin-launcher-v1"}
```
exit: 0

### C-002
Start the app on a fresh state folder, PIN mode `off`, on a port the system chooses.
```console
$ checkin serve
http://localhost:{PORT}/
```
exit: 0

### C-003
Starting again keeps the running app and prints the same address.
```console
$ checkin serve
http://localhost:{PORT}/
```
exit: 0

### C-004
The app runs, at that address, with PIN mode `off`.
```console
$ checkin status --json
{"pin_mode":"off","running":true,"schema_version":"classgo-checkin-launcher-v1","url":"http://localhost:{PORT}/"}
```
exit: 0

### C-005
No one is checked in yet: status by full name.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":false}
```
exit: 0

### C-006
A student checks in by full name from the mobile page.
```console
$ checkin request POST /api/checkin '{"student_name":"Alice Wang","device_type":"mobile","device_id":"d1"}'
200 application/json
{"message":"Welcome, Alice Wang!","ok":true,"require_pin":false}
```
exit: 0

### C-007
A second check-in the same day is acknowledged and records nothing new.
```console
$ checkin request POST /api/checkin '{"student_name":"Alice Wang","device_type":"mobile","device_id":"d1"}'
200 application/json
{"message":"Already checked in today!","ok":true}
```
exit: 0

### C-008
Status after check-in: checked in, not checked out, no PIN.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-009
A student checks in by id from the kiosk; the reply names the student.
```console
$ checkin request POST /api/checkin '{"student_id":"S002","device_type":"kiosk","device_id":"d2"}'
200 application/json
{"message":"Welcome, Bob Wang!","ok":true,"require_pin":false}
```
exit: 0

### C-010
A name that is not on the roster is refused (the status KI-1's fix must reuse).
```console
$ checkin request POST /api/checkin '{"student_name":"Ghost Student"}'
400 application/json
{"error":"Student not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-011
A request without a name or an id is refused.
```console
$ checkin request POST /api/checkin '{}'
400 application/json
{"error":"Name is required","ok":false}
```
exit: 0

### C-012
A body that is not JSON is refused.
```console
$ checkin request POST /api/checkin 'not json'
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-013
Check-in takes POST only.
```console
$ checkin request GET /api/checkin
405 text/plain
```
exit: 0

### C-014
Status needs a name.
```console
$ checkin request GET /api/status
400 application/json
{"checked_in":false,"error":"student_name required"}
```
exit: 0

### C-015
The same device cannot check in a second student within the cooldown; the wait in seconds varies.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d1"}'
429 application/json
{"error":"Please wait ... seconds before checking in another student","ok":false}
```
exit: 0

### C-016
The student's due sign-off tasks: the two seeded tasks of S001.
```console
$ checkin request GET '/api/tracker/due?student_id=S001&signoff_only=true'
200 application/json
[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}]
```
exit: 0

### C-017
Plain checkout is refused while sign-off tasks are pending; the refusal lists them.
```console
$ checkin request POST /api/checkout '{"student_name":"Alice Wang"}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-018
Due tasks for no student: an empty list.
```console
$ checkin request GET /api/tracker/due
200 application/json
[]
```
exit: 0

### C-019
A response with an unknown status is refused before anything is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"personal","item_id":22,"status":"finished"}]}'
400 application/json
{"error":"Invalid status: finished","ok":false}
```
exit: 0

### C-020
A response with an unknown item type is refused before anything is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"other","item_id":22,"status":"done"}]}'
400 application/json
{"error":"Invalid item type","ok":false}
```
exit: 0

### C-021
The refused responses did not check the student out.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-022
Responses and checkout commit together; one task answered done, one not done.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"personal","item_id":22,"item_name":"Algebra Chapter 5 Homework","status":"done"},{"item_type":"personal","item_id":23,"item_name":"Essay Draft: My Summer","status":"not_done","notes":"tomorrow"}]}'
200 application/json
{"message":"Goodbye, Alice Wang!","ok":true}
```
exit: 0

### C-023
The student is now checked out.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":true,"checked_out":true,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-024
The task answered not done is still due; the one answered done is not.
```console
$ checkin request GET '/api/tracker/due?student_id=S001&signoff_only=true'
200 application/json
[{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}]
```
exit: 0

### C-025
With no open check-in, the sign-off checkout refuses and writes nothing.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[]}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-026
The sign-off checkout takes POST only.
```console
$ checkin request GET /api/tracker/respond
405 text/plain
```
exit: 0

### C-027
ClassGo's own test: responses are stored with the attendance row the checkout closed.
```console
$ checkin gotest . TestS1C_TrackerRespond_ChecksOutAndRecordsResponses
PASS TestS1C_TrackerRespond_ChecksOutAndRecordsResponses
```
exit: 0

### C-028
Today's behaviour for a name not on the roster, PIN mode `off`: the no-check-in message with 200 (KI-1).
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Ghost Student","responses":[]}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-029
A student with no sign-off task checks in.
```console
$ checkin request POST /api/checkin '{"student_name":"Frank Miller","device_type":"mobile","device_id":"d6"}'
200 application/json
{"message":"Welcome, Frank Miller!","ok":true,"require_pin":false}
```
exit: 0

### C-030
That student checks out with the plain checkout.
```console
$ checkin request POST /api/checkout '{"student_name":"Frank Miller"}'
200 application/json
{"message":"Goodbye, Frank Miller!","ok":true}
```
exit: 0

### C-031
A second checkout finds no open check-in.
```console
$ checkin request POST /api/checkout '{"student_name":"Frank Miller"}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-032
Status after checkout.
```console
$ checkin request GET '/api/status?student_name=Frank%20Miller'
200 application/json
{"checked_in":true,"checked_out":true,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-033
Today's behaviour for another spelling of a checked-in student's name: a second open check-in (KI-2).
```console
$ checkin request POST /api/checkin '{"student_name":"bob wang","device_type":"mobile","device_id":"d5"}'
200 application/json
{"message":"Welcome, bob wang!","ok":true,"require_pin":false}
```
exit: 0

### C-034
No teacher is checked in yet.
```console
$ checkin request GET '/api/teacher/status?teacher_name=Sarah%20Smith'
200 application/json
{"checked_in":false}
```
exit: 0

### C-035
A teacher checks in by name, with no PIN.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"Sarah Smith"}'
200 application/json
{"message":"Welcome, Sarah Smith!","ok":true}
```
exit: 0

### C-036
The same teacher by id the same day: acknowledged, nothing new.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_id":"T01"}'
200 application/json
{"message":"Already checked in today!","ok":true}
```
exit: 0

### C-037
Teacher status after check-in.
```console
$ checkin request GET '/api/teacher/status?teacher_id=T01'
200 application/json
{"checked_in":true,"checked_out":false}
```
exit: 0

### C-038
A teacher checks out by id; there is no sign-off gate.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_id":"T01"}'
200 application/json
{"message":"Goodbye, Sarah Smith!","ok":true}
```
exit: 0

### C-039
A second teacher checkout finds no open check-in.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Sarah Smith"}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-040
Teacher status after checkout.
```console
$ checkin request GET '/api/teacher/status?teacher_name=Sarah%20Smith'
200 application/json
{"checked_in":true,"checked_out":true}
```
exit: 0

### C-041
A teacher name that is not on the roster is refused at check-in.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"Nobody Here"}'
400 application/json
{"error":"Teacher not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-042
And at checkout, with a shorter message.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Nobody Here"}'
400 application/json
{"error":"Teacher not found","ok":false}
```
exit: 0

### C-043
A teacher request without a name or an id is refused.
```console
$ checkin request POST /api/teacher/checkin '{}'
400 application/json
{"error":"Name is required","ok":false}
```
exit: 0

### C-044
Teacher check-in takes POST only.
```console
$ checkin request GET /api/teacher/checkin
405 text/plain
```
exit: 0

### C-045
Teacher status with no name or id: not checked in.
```console
$ checkin request GET /api/teacher/status
200 application/json
{"checked_in":false}
```
exit: 0

### C-046
PIN check by id with PIN mode `off`: no PIN needed.
```console
$ checkin request GET '/api/pin/check?student_id=S001'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-047
PIN check by name gives the same answer.
```console
$ checkin request GET '/api/pin/check?student_name=Bob%20Wang'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-048
Students cannot set their own PIN (KI-3).
```console
$ checkin request POST /api/student/pin/setup '{"student_id":"S001","pin":"1234"}'
403 application/json
{"error":"PINs are managed by the admin. Please ask the admin for your PIN.","ok":false}
```
exit: 0

### C-049
The mobile entry page.
```console
$ checkin request GET /
200 text/html
```
exit: 0

### C-050
HEAD is answered like GET.
```console
$ checkin request HEAD /
200 text/html
```
exit: 0

### C-051
The front-desk kiosk page, on the local network.
```console
$ checkin request GET /kiosk
200 text/html
```
exit: 0

### C-052
Any other path is not found.
```console
$ checkin request GET /nope
404 text/plain
```
exit: 0

### C-053
Through the cloud tunnel the kiosk page is not found.
```console
$ checkin request GET /kiosk --cloud
404 text/plain
```
exit: 0

### C-054
Nor is student check-in.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_id":"d3"}' --cloud
404 text/plain
```
exit: 0

### C-055
Nor student checkout.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang"}' --cloud
404 text/plain
```
exit: 0

### C-056
Nor student status.
```console
$ checkin request GET '/api/status?student_name=Bob%20Wang' --cloud
404 text/plain
```
exit: 0

### C-057
Nor teacher check-in.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"James Johnson"}' --cloud
404 text/plain
```
exit: 0

### C-058
Nor teacher checkout.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Sarah Smith"}' --cloud
404 text/plain
```
exit: 0

### C-059
Nor teacher status.
```console
$ checkin request GET '/api/teacher/status?teacher_id=T01' --cloud
404 text/plain
```
exit: 0

### C-060
Nor the PIN check.
```console
$ checkin request GET '/api/pin/check?student_id=S001' --cloud
404 text/plain
```
exit: 0

### C-061
Nor the PIN setup.
```console
$ checkin request POST /api/student/pin/setup '{}' --cloud
404 text/plain
```
exit: 0

### C-062
ClassGo's own test: the same nine routes, signed cloud requests 404, LAN requests reach the handler.
```console
$ checkin gotest . TestLANOnlyRoutesBlockedOverCloud
PASS TestLANOnlyRoutesBlockedOverCloud
```
exit: 0

### C-063
Without a session the center PIN cannot be set.
```console
$ checkin request POST /api/admin/pin '{"pin":"1234"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-064
Nor PIN enforcement toggled.
```console
$ checkin request POST /api/admin/pin/toggle '{"require_pin":true}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-065
Nor the PIN mode changed.
```console
$ checkin request POST /api/admin/pin/mode '{"pin_mode":"center"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-066
Nor a student's PIN reset.
```console
$ checkin request POST /api/v1/student/pin/reset '{"student_id":"S001"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-067
Nor a student flagged for a personal PIN.
```console
$ checkin request POST /api/v1/student/pin/require '{"student_id":"S001","require_pin":true}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-068
Nor the audit flags read.
```console
$ checkin request GET /api/v1/audit/flags
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-069
Nor the device summary read.
```console
$ checkin request GET /api/v1/audit/devices
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-070
Nor an audit flag dismissed.
```console
$ checkin request POST /api/v1/audit/dismiss '{"id":1}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-071
A late sign-off without a session is sent to the login page.
```console
$ checkin request POST /api/tracker/late-signoff '{"student_id":"S001","item_id":23,"due_date":"2026-01-05"}'
302 -
-> /login
```
exit: 0

### C-072
The refused requests changed nothing: PIN mode is still `off`.
```console
$ checkin request GET '/api/pin/check?student_id=S001'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-073
ClassGo's own test: an admin changes the PIN mode (off, center, legacy per-student, invalid).
```console
$ checkin gotest . TestHandlePINModeChange
PASS TestHandlePINModeChange
```
exit: 0

### C-074
ClassGo's own test: an admin flags and unflags a student for a personal PIN.
```console
$ checkin gotest . TestHandleStudentRequirePIN_FlagAndUnflag
PASS TestHandleStudentRequirePIN_FlagAndUnflag
```
exit: 0

### C-075
ClassGo's own test: an admin resets a flagged student's PIN.
```console
$ checkin gotest . TestHandleStudentPINReset
PASS TestHandleStudentPINReset
```
exit: 0

### C-076
ClassGo's own test: two students checked in from one device are flagged for review.
```console
$ checkin gotest . TestAudit_BuddyPunchFlagged
PASS TestAudit_BuddyPunchFlagged
```
exit: 0

### C-077
ClassGo's own test: a late sign-off is recorded for a past day and covers that day only.
```console
$ checkin gotest . TestTaskItems_LateSignoff
PASS TestTaskItems_LateSignoff
```
exit: 0

### C-078
Stop the app; the state folder stays.
```console
$ checkin stop
stopped
```
exit: 0

### C-079
Start it again on the same state folder with PIN mode `center`; the port is new.
```console
$ checkin serve --pin-mode center
http://localhost:.../
```
exit: 0

### C-080
The app runs with PIN mode `center`.
```console
$ checkin status --json
{"pin_mode":"center","running":true,"schema_version":"classgo-checkin-launcher-v1","url":"http://localhost:.../"}
```
exit: 0

### C-081
A check-in from before the restart is still there.
```console
$ checkin request GET '/api/status?student_name=Bob%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"center","require_pin":false}
```
exit: 0

### C-082
PIN check in center mode: a PIN is needed.
```console
$ checkin request GET '/api/pin/check?student_id=S003'
200 application/json
{"needs_pin":true,"pin_mode":"center"}
```
exit: 0

### C-083
A student check-in without the PIN is asked for it; the reply carries the student id.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d3"}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false,"student_id":"S003"}
```
exit: 0

### C-084
A wrong PIN is refused. (`wrong` is not four digits, so it never equals the day's PIN.)
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d3","pin":"wrong"}'
401 application/json
{"error":"Invalid PIN","ok":false}
```
exit: 0

### C-085
A plain checkout without the PIN is asked for it.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang"}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false}
```
exit: 0

### C-086
A plain checkout with a wrong PIN is refused.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang","pin":"wrong"}'
401 application/json
{"error":"Invalid PIN","ok":false}
```
exit: 0

### C-087
The sign-off checkout without the PIN is asked for it.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Bob Wang","responses":[]}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false}
```
exit: 0

### C-088
A teacher checks in with no PIN in center mode.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"James Johnson"}'
200 application/json
{"message":"Welcome, James Johnson!","ok":true}
```
exit: 0

### C-089
And checks out with no PIN.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"James Johnson"}'
200 application/json
{"message":"Goodbye, James Johnson!","ok":true}
```
exit: 0

### C-090
ClassGo's own test: the day's center PIN admits a mobile check-in.
```console
$ checkin gotest . TestPinCenter_MobileCheckinWithPin
PASS TestPinCenter_MobileCheckinWithPin
```
exit: 0

### C-091
ClassGo's own test: the day's center PIN admits a checkout.
```console
$ checkin gotest . TestPinCenter_CheckoutWithPin
PASS TestPinCenter_CheckoutWithPin
```
exit: 0

### C-092
ClassGo's own test: teachers need no PIN in center mode.
```console
$ checkin gotest . TestS1C_TeacherCheckIn_NoPinEvenInCenterMode
PASS TestS1C_TeacherCheckIn_NoPinEvenInCenterMode
```
exit: 0

### C-093
ClassGo's own test: a flagged student needs a PIN even with PIN mode `off`.
```console
$ checkin gotest . TestPinOverride_FlaggedStudentNeedsPin
PASS TestPinOverride_FlaggedStudentNeedsPin
```
exit: 0

### C-094
ClassGo's own test: a flagged student checks in with their own PIN.
```console
$ checkin gotest . TestPinOverride_FlaggedStudentWithPin
PASS TestPinOverride_FlaggedStudentWithPin
```
exit: 0

### C-095
ClassGo's own test: the PIN check reports a flagged student with PIN mode `off`.
```console
$ checkin gotest . TestPinCheck_OffModeFlagged
PASS TestPinCheck_OffModeFlagged
```
exit: 0

### C-096
Stop the app.
```console
$ checkin stop
stopped
```
exit: 0

### C-097
Stopping with nothing running is not an error.
```console
$ checkin stop
not running
```
exit: 0

### C-098
No app runs.
```console
$ checkin status --json
{"running":false,"schema_version":"classgo-checkin-launcher-v1"}
```
exit: 0

### C-099
A request needs a running app.
```console
$ checkin request GET /
error: the app is not running (start it with: checkin serve)
```
exit: 1

### C-100
An unknown PIN mode is refused, and nothing is started.
```console
$ checkin serve --pin-mode strict
error: unknown PIN mode: strict (use off or center)
```
exit: 1

### C-101
A request without a path prints the usage text.
```console
$ checkin request GET
usage: checkin ...
```
exit: 2

### C-102
`status` without `--json` is not a known form.
```console
$ checkin status
usage: checkin ...
```
exit: 2

