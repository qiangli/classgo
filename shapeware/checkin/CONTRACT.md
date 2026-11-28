# Check-in contract (`CONTRACT.md`)

Behaviour of ClassGo's Check-in app (app B of `docs/sub-apps.md`: the front desk for students and staff), as its 21 routes answer on the local network and through the cloud tunnel. Spec v0.1 (2026-11-28), lifted from the running app on a synthetic state folder. Nothing here reads a real ClassGo database, configuration or credential, and nothing logs in.

## How assertions are judged

- Commands run from this folder. `checkin` is the launcher the lifecycle's `build` step writes; it runs the app through the verbs under "Commands".
- **State model: ordered assertions against one app and one state folder.** A run starts with a fresh HOME and TMPDIR and no app. C-002 starts the app with PIN mode `off`, C-100 stops it, C-101 starts it again on the same state folder with PIN mode `center`, and C-118 stops it. Every assertion depends on the ones before it; C-122 to C-124 need no app.
- `{PORT}` binds on first match and applies in later steps; after the restart the port is new and is matched with `...`. The judge rewrites loopback addresses to `localhost` before comparing. In plain text, `...` matches any text.
- `--json` outputs are compared structurally. An object without `"...": "..."` is **closed**: exactly the keys shown.
- Every other output, including the JSON bodies `request` prints, is compared as text, exactly as a console block gives it. Standard output and standard error are judged together.
- The dates the app writes are those of the day of the run, so a run must not cross local midnight.
- An assertion that pins a known bug says so and names the issue (KI-2, KI-5, KI-6). Its correct behaviour is a `tbd` feature in `features.yaml`; the fix changes the assertion and closes the issue in the same change.

## The data

The state folder is seeded with a copy of the implementation's committed, synthetic sample `data/csv.example`, plus this folder's synthetic additions in `scripts/seed/`: the student S013 Ivy Nguyen, and one class-scoped to-do that requires sign-off, "Reading Log Sign-off" (item 32), for the students of schedule SCH009. The people the assertions use:

| Id | Name | Role in the assertions |
|---|---|---|
| S001 | Alice Wang | has two pending personal sign-off tasks (22 and 23); answers them at checkout |
| S002 | Bob Wang | checks in by id at the kiosk; stays checked in across the restart |
| S003 | Carlos Garcia | refused by the device cooldown, then by the center PIN |
| S006 | Frank Miller | has no sign-off task; plain checkout |
| S008 | Henry Kim | enrolled in SCH009, so the class task 32 is pending for him |
| S009 | Ivy Patel | shares her first name with S013 |
| S012 | Leo Martinez | on the roster but not active |
| S013 | Ivy Nguyen | has no sign-off task; checks out with an empty answer |
| T01 | Sarah Smith | teacher check-in and checkout |
| T02 | James Johnson | teacher check-in in center PIN mode |

The other task items are the ones ClassGo seeds into an empty database: S001 has "Algebra Chapter 5 Homework" (22) and "Essay Draft: My Summer" (23), both personal to-dos that require sign-off; S002 has "Geometry Worksheet" (24).

## The routes

| Route | Who | Reach | Assertions |
|---|---|---|---|
| `/` | anyone | LAN and cloud | C-067, C-068 |
| `/kiosk` | front desk | LAN only | C-069, C-071 |
| `/api/checkin`, `/api/checkout`, `/api/status` | student | LAN only | C-005 to C-016, C-020, C-022, C-024, C-035, C-043 to C-046, C-048 to C-051, C-072 to C-074, C-082, C-103, C-105 to C-108 |
| `/api/teacher/checkin`, `/api/teacher/checkout`, `/api/teacher/status` | staff | LAN only | C-052 to C-063, C-075 to C-077, C-110, C-111 |
| `/api/tracker/due`, `/api/tracker/respond` | student, at checkout | LAN only | C-019, C-021, C-023, C-025 to C-042, C-078, C-079, C-109, C-125 |
| `/api/pin/check`, `/api/student/pin/setup` | student | LAN only | C-064 to C-066, C-080, C-081, C-093, C-104 |
| `/api/tracker/late-signoff` | staff, admin (session) | session required | C-092, C-097 |
| `/api/admin/pin`, `/api/admin/pin/toggle`, `/api/admin/pin/mode` | admin (session) | admin API | C-084 to C-086, C-094 |
| `/api/v1/student/pin/reset`, `/api/v1/student/pin/require` | admin (session) | admin API | C-087, C-088, C-095, C-096 |
| `/api/v1/audit/flags`, `/api/v1/audit/devices`, `/api/v1/audit/dismiss` | admin (session) | admin API | C-089 to C-091 |

Parents have no feature in this app.

## Rules

1. **A student checks in once a day.** By full name or by student id (C-006, C-009). A second check-in the same day, while the first is open, is acknowledged with `Already checked in today!` and records nothing (C-007). "The same" is decided by the exact name string the request carries; known issue KI-2 (C-048).
2. **Only active roster names are accepted at check-in.** A name is a roster name when it equals an active student's first and last name joined by one space, ignoring case, or an active student's first name alone (the first such student; known issue KI-6). Boundary pair: `Ghost Student` is refused with 400 (C-010); `Alice Wang` is accepted (C-006). `Leo Martinez` is on the roster but not active and is refused the same way (C-011). A request with neither name nor id is refused (C-012); a body that is not JSON is refused (C-013). The same holds for teachers against the teacher roster (C-059 to C-061).
3. **A device cannot check in a second student within its cooldown:** two minutes from the mobile page, 30 seconds from the kiosk. A device is the caller's address plus the `fingerprint` and `device_id` the page sends. The refusal is 429 with the seconds left (C-016 to C-018). The same student again is not refused (C-007).
4. **Pending sign-off tasks block the plain checkout.** A student with a due to-do that requires sign-off, personal or class-scoped, gets `pending_tasks: true` and the list of those tasks, and stays checked in (C-019, C-020, C-022 to C-024). Teachers have no such gate (C-056).
5. **The sign-off checkout commits every pending answer and the checkout together.** `/api/tracker/respond` takes one response per task, with `status` `done` or `not_done` and `item_type` `global` or `personal`; anything else refuses the whole request before anything is written. Boundary pairs: `finished` is refused and `not_done` accepted (C-025, C-031); `other` is refused and `personal` accepted (C-026, C-031). `class`, the type the due list gives a class-scoped task, is refused today: known issue KI-5 (C-041). While sign-off tasks are pending, an empty or partial answer is refused with the same `pending_tasks` reply as the plain checkout, listing the tasks still unanswered, and writes nothing (C-027 to C-030, C-039). When every pending task is answered, the student is checked out and the responses are stored with that attendance row (C-031, C-032, C-038); a task answered `not_done` stays due (C-033). With nothing pending, an empty answer checks out (C-036). A request that carries no `student_id` and whose name resolves to no student is refused before anything is checked or written, with the 400 and message the plain check-in gives (C-040 against C-010). A request that carries a `student_id` is not resolved by name: the checks and the open check-in of that id apply, whatever the name (C-125).
6. **A checkout closes the open check-ins of the day of the resolved student id** (C-044, C-047) and needs one (C-045, C-057). A first name alone resolves to the first active student with it, so a checkout by a shared first name can close another student's check-in: known issue KI-6 (C-050, C-051).
7. **PIN modes.** The app's PIN mode is `off` or `center`; the launcher sets it in the app's configuration at start (C-002, C-101) and refuses any other value (C-122). With `off`, no PIN is asked (C-064, C-065). With `center`, every student check-in, plain checkout and sign-off checkout needs the day's center PIN: without one the reply is 200 with `needs_pin: true`, a wrong one is 401 `Invalid PIN` (C-104 to C-109), the right one is accepted (C-112, C-113). Teachers never need a PIN (C-110, C-111, C-114). A student the admin flagged needs their own daily PIN in either mode (C-115 to C-117).
8. **Students cannot set a PIN.** The setup route refuses every request with 403 (C-066); known issue KI-3.
9. **The physical surfaces are LAN-only.** A request carrying `X-Forwarded-Prefix` (every request through the cloud tunnel carries it) gets 404 on `/kiosk`, `/api/checkin`, `/api/checkout`, `/api/status`, `/api/teacher/checkin`, `/api/teacher/checkout`, `/api/teacher/status`, `/api/tracker/due`, `/api/tracker/respond`, `/api/pin/check` and `/api/student/pin/setup`, whatever the method, and changes nothing (C-071 to C-083). The same routes answer on the LAN (C-005 to C-069).
10. **The admin routes need an admin session.** Without a session the admin APIs answer 401 `Authentication required` (C-084 to C-091) and the late sign-off redirects to `/login` (C-092); the refused requests change nothing (C-093). ClassGo's own tests call some admin handlers directly (C-094 to C-097): the launcher never logs in, so no assertion goes through an admin session.
11. **Stored state survives a stop** (C-103).
12. **Methods.** The write routes take POST only and answer any other method with 405 (C-014, C-037, C-062); other paths are 404 (C-070).

## Commands

- **`checkin serve [--pin-mode off|center]`** starts this user's app when none runs, and prints its address, `http://127.0.0.1:PORT/`. The port is chosen at random among free ports; there is no fixed port. Run again while it runs, it prints the same address and ignores `--pin-mode` (C-002, C-003). The default PIN mode is `off`. After a stop it starts on the same state folder (C-101). An unknown PIN mode prints `error: unknown PIN mode: MODE (use off or center)` with exit 1 and starts nothing (C-122).
- **`checkin status --json`** reports whether the app runs (C-001, C-004, C-102, C-120).
- **`checkin request METHOD PATH [JSON-BODY] [--cloud]`** sends one request to the running app on `127.0.0.1` and prints:
  - line 1: the status code, one space, and the media type of the reply in lowercase without parameters (`application/json`, `text/html`, `text/plain`), or `-` when the reply has none;
  - for a redirect (3xx), line 2: `-> ` and the `Location` header as sent;
  - for an `application/json` reply to any method but HEAD, line 2: the body as `jq -cS .` prints it, compact with object keys sorted;
  - nothing else.

  `JSON-BODY`, when given, is sent as is with `Content-Type: application/json`. `--cloud` adds the header `X-Forwarded-Prefix: /cloud`, which is how the app tells a request that came through the cloud tunnel (C-071 to C-081). It exits 0 whatever the status code. Without a running app it prints `error: the app is not running (start it with: checkin serve)` with exit 1 (C-121).
- **`checkin stop`** stops this user's app and prints `stopped`, or `not running` when there was none, and exits 0 either way; the state folder is kept (C-100, C-118, C-119).
- **`checkin gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation (`go test -count=1 -v -run '^NAME$' PKG`) and prints exactly `PASS NAME` with exit 0 when the run passes and reports exactly one `--- PASS: NAME` line and no other test result, or `FAIL NAME` with exit 1 (shapeware spec §6). `PKG` is `.` or a clean `./path` (no `...` pattern, no `..` or `.` segment); `NAME` matches `^Test[A-Za-z0-9_]+$`. Anything else prints `error: gotest takes one package, . or ./path (got: PKG)` or `error: gotest takes one top-level test name, Test[A-Za-z0-9_]+ (got: NAME)` with exit 2 and runs nothing; the spec lint admits no such line as an assertion, so `checks/gotest-refusals.bsh` checks these refusals.
- A command line that names no known form prints the usage text, starting `usage: checkin`, with exit 2 (C-123, C-124).

## Output rules

- **`status --json`** is one JSON object on one line with `"schema_version": "classgo-checkin-launcher-v1"` and `running`; when the app runs it also has `url` (the address `serve` printed) and `pin_mode`. It is **closed**: it describes the launcher, not the implementation, so an implementation has nothing to add.
- **Reply bodies** are ClassGo's own. They are compared as the text `request` prints; their key sets are as the assertions show.
- **Errors** of the launcher go to standard error as `error: <message>`, exit 1.

## Not covered

- The pages' content. `/` and `/kiosk` are asserted by status and media type only: they carry the machine's network addresses and a QR code of them, which differ per host.
- A correct center or personal PIN through the launcher. The day's PIN is random and only an admin can read it, and the launcher never logs in; ClassGo's own tests cover it (C-112, C-113, C-115 to C-117).
- Admin behaviour through a session. The cited tests call the PIN-mode, personal-PIN flag, PIN-reset and late sign-off handlers directly. Nothing exercises the center PIN change (`/api/admin/pin`), the PIN toggle, reading the audit flags or the device summary, or dismissing an audit flag, beyond the anonymous refusals.
- A database error while the pending sign-off tasks are looked up: the plain and the sign-off checkout then answer 500 `Database error`; no assertion can cause one.
- `device_type` values other than `mobile` and `kiosk` (the app treats them as `mobile`), and the `fingerprint` field.
- Cloud-tunnel behaviour of the routes that are not LAN-only.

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
A name that is not on the roster is refused (the sign-off checkout gives the same reply, C-040).
```console
$ checkin request POST /api/checkin '{"student_name":"Ghost Student"}'
400 application/json
{"error":"Student not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-011
A student who is on the roster but not active is refused the same way.
```console
$ checkin request POST /api/checkin '{"student_name":"Leo Martinez","device_type":"mobile","device_id":"d12"}'
400 application/json
{"error":"Student not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-012
A request without a name or an id is refused.
```console
$ checkin request POST /api/checkin '{}'
400 application/json
{"error":"Name is required","ok":false}
```
exit: 0

### C-013
A body that is not JSON is refused.
```console
$ checkin request POST /api/checkin 'not json'
400 application/json
{"error":"Invalid request","ok":false}
```
exit: 0

### C-014
Check-in takes POST only.
```console
$ checkin request GET /api/checkin
405 text/plain
```
exit: 0

### C-015
Status needs a name.
```console
$ checkin request GET /api/status
400 application/json
{"checked_in":false,"error":"student_name required"}
```
exit: 0

### C-016
The same device cannot check in a second student within the cooldown; the wait in seconds varies.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d1"}'
429 application/json
{"error":"Please wait ... seconds before checking in another student","ok":false}
```
exit: 0

### C-017
ClassGo's own test: the mobile cooldown refuses a second student from one device.
```console
$ checkin gotest . TestRateLimit_MobileDifferentStudents
PASS TestRateLimit_MobileDifferentStudents
```
exit: 0

### C-018
ClassGo's own test: the kiosk cooldown is shorter than the mobile one.
```console
$ checkin gotest . TestRateLimit_KioskShorterCooldown
PASS TestRateLimit_KioskShorterCooldown
```
exit: 0

### C-019
The student's due sign-off tasks: the two seeded personal tasks of S001.
```console
$ checkin request GET '/api/tracker/due?student_id=S001&signoff_only=true'
200 application/json
[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}]
```
exit: 0

### C-020
Plain checkout is refused while sign-off tasks are pending; the refusal lists them.
```console
$ checkin request POST /api/checkout '{"student_name":"Alice Wang"}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-021
Due tasks for no student: an empty list.
```console
$ checkin request GET /api/tracker/due
200 application/json
[]
```
exit: 0

### C-022
A student of schedule SCH009 checks in.
```console
$ checkin request POST /api/checkin '{"student_name":"Henry Kim","device_type":"mobile","device_id":"d8"}'
200 application/json
{"message":"Welcome, Henry Kim!","ok":true,"require_pin":false}
```
exit: 0

### C-023
Their due sign-off task is the class-scoped one, with item type `class`.
```console
$ checkin request GET '/api/tracker/due?student_id=S008&signoff_only=true'
200 application/json
[{"category":"Reading","end_date":"","item_id":32,"item_type":"class","name":"Reading Log Sign-off","priority":"high","recurrence":"none","requires_signoff":true,"scope":2,"type":"todo"}]
```
exit: 0

### C-024
Plain checkout is refused for the pending class task too.
```console
$ checkin request POST /api/checkout '{"student_name":"Henry Kim"}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"Reading","end_date":"","item_id":32,"item_type":"class","name":"Reading Log Sign-off","priority":"high","recurrence":"none","requires_signoff":true,"scope":2,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-025
A response with an unknown status is refused before anything is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"personal","item_id":22,"status":"finished"}]}'
400 application/json
{"error":"Invalid status: finished","ok":false}
```
exit: 0

### C-026
A response with an unknown item type is refused before anything is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"other","item_id":22,"status":"done"}]}'
400 application/json
{"error":"Invalid item type","ok":false}
```
exit: 0

### C-027
An empty answer while sign-off tasks are pending is refused, listing them all; nothing is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[]}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-028
A partial answer is refused, listing the tasks still unanswered; nothing is written.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"personal","item_id":22,"item_name":"Algebra Chapter 5 Homework","status":"done"}]}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-029
The refused answers did not check the student out.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-030
Both tasks are still due: the partial answer stored nothing.
```console
$ checkin request GET '/api/tracker/due?student_id=S001&signoff_only=true'
200 application/json
[{"category":"Math","end_date":"","item_id":22,"item_type":"personal","name":"Algebra Chapter 5 Homework","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"},{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}]
```
exit: 0

### C-031
Every pending task answered, one done and one not done: responses and checkout commit together.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[{"item_type":"personal","item_id":22,"item_name":"Algebra Chapter 5 Homework","status":"done"},{"item_type":"personal","item_id":23,"item_name":"Essay Draft: My Summer","status":"not_done","notes":"tomorrow"}]}'
200 application/json
{"message":"Goodbye, Alice Wang!","ok":true}
```
exit: 0

### C-032
The student is now checked out.
```console
$ checkin request GET '/api/status?student_name=Alice%20Wang'
200 application/json
{"checked_in":true,"checked_out":true,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-033
The task answered not done is still due; the one answered done is not.
```console
$ checkin request GET '/api/tracker/due?student_id=S001&signoff_only=true'
200 application/json
[{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}]
```
exit: 0

### C-034
With no open check-in and a task still due, the sign-off checkout refuses again on the pending task.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Alice Wang","responses":[]}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-035
A student with no sign-off task checks in.
```console
$ checkin request POST /api/checkin '{"student_name":"Ivy Nguyen","device_type":"mobile","device_id":"d13"}'
200 application/json
{"message":"Welcome, Ivy Nguyen!","ok":true,"require_pin":false}
```
exit: 0

### C-036
For them an empty answer checks out.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Ivy Nguyen","responses":[]}'
200 application/json
{"message":"Goodbye, Ivy Nguyen!","ok":true}
```
exit: 0

### C-037
The sign-off checkout takes POST only.
```console
$ checkin request GET /api/tracker/respond
405 text/plain
```
exit: 0

### C-038
ClassGo's own test: responses are stored with the attendance row the checkout closed.
```console
$ checkin gotest . TestS1C_TrackerRespond_ChecksOutAndRecordsResponses
PASS TestS1C_TrackerRespond_ChecksOutAndRecordsResponses
```
exit: 0

### C-039
ClassGo's own test: an empty or partial answer is refused while sign-offs are pending, and writes nothing.
```console
$ checkin gotest . TestTrackerRespond_RequiresEveryPendingSignoff
PASS TestTrackerRespond_RequiresEveryPendingSignoff
```
exit: 0

### C-040
A name not on the roster is refused by the sign-off checkout as by the plain check-in (C-010); KI-1, fixed. That nothing is written, in either PIN mode, is pinned by ClassGo's test `TestS1C_TrackerRespond_UnknownStudentName`.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Ghost Student","responses":[]}'
400 application/json
{"error":"Student not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-125
With a `student_id`, the name is not resolved: an unknown name with Alice Wang's id gets her pending-task refusal, the same reply as C-034, and writes nothing.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Ghost Student","student_id":"S001","responses":[]}'
200 application/json
{"error":"Please complete required tasks before checking out","items":[{"category":"English","end_date":"","item_id":23,"item_type":"personal","name":"Essay Draft: My Summer","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"ok":false,"pending_tasks":true}
```
exit: 0

### C-041
Today's behaviour for a response to the class task: refused as an invalid item type (KI-5).
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Henry Kim","responses":[{"item_type":"class","item_id":32,"item_name":"Reading Log Sign-off","status":"done"}]}'
400 application/json
{"error":"Invalid item type","ok":false}
```
exit: 0

### C-042
So the student with the class task stays checked in (KI-5).
```console
$ checkin request GET '/api/status?student_name=Henry%20Kim'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-043
A student with no sign-off task checks in.
```console
$ checkin request POST /api/checkin '{"student_name":"Frank Miller","device_type":"mobile","device_id":"d6"}'
200 application/json
{"message":"Welcome, Frank Miller!","ok":true,"require_pin":false}
```
exit: 0

### C-044
That student checks out with the plain checkout.
```console
$ checkin request POST /api/checkout '{"student_name":"Frank Miller"}'
200 application/json
{"message":"Goodbye, Frank Miller!","ok":true}
```
exit: 0

### C-045
A second checkout finds no open check-in.
```console
$ checkin request POST /api/checkout '{"student_name":"Frank Miller"}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-046
Status after checkout.
```console
$ checkin request GET '/api/status?student_name=Frank%20Miller'
200 application/json
{"checked_in":true,"checked_out":true,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-047
ClassGo's own test: a checkout closes the attendance row of the student id the checks ran for.
```console
$ checkin gotest . TestCheckout_ClosesTheRowOfTheCheckedID
PASS TestCheckout_ClosesTheRowOfTheCheckedID
```
exit: 0

### C-048
Today's behaviour for another spelling of a checked-in student's name: a second open check-in (KI-2).
```console
$ checkin request POST /api/checkin '{"student_name":"bob wang","device_type":"mobile","device_id":"d5"}'
200 application/json
{"message":"Welcome, bob wang!","ok":true,"require_pin":false}
```
exit: 0

### C-049
A student whose first name another active student shares (S013 Ivy Nguyen) checks in.
```console
$ checkin request POST /api/checkin '{"student_name":"Ivy Patel","device_type":"mobile","device_id":"d9"}'
200 application/json
{"message":"Welcome, Ivy Patel!","ok":true,"require_pin":false}
```
exit: 0

### C-050
Today's behaviour for a checkout by that first name alone: it resolves to the first match and checks out (KI-6).
```console
$ checkin request POST /api/checkout '{"student_name":"Ivy"}'
200 application/json
{"message":"Goodbye, Ivy!","ok":true}
```
exit: 0

### C-051
So Ivy Patel's check-in was closed by the first-name checkout (KI-6).
```console
$ checkin request GET '/api/status?student_name=Ivy%20Patel'
200 application/json
{"checked_in":true,"checked_out":true,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-052
No teacher is checked in yet.
```console
$ checkin request GET '/api/teacher/status?teacher_name=Sarah%20Smith'
200 application/json
{"checked_in":false}
```
exit: 0

### C-053
A teacher checks in by name, with no PIN.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"Sarah Smith"}'
200 application/json
{"message":"Welcome, Sarah Smith!","ok":true}
```
exit: 0

### C-054
The same teacher by id the same day: acknowledged, nothing new.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_id":"T01"}'
200 application/json
{"message":"Already checked in today!","ok":true}
```
exit: 0

### C-055
Teacher status after check-in.
```console
$ checkin request GET '/api/teacher/status?teacher_id=T01'
200 application/json
{"checked_in":true,"checked_out":false}
```
exit: 0

### C-056
A teacher checks out by id; there is no sign-off gate.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_id":"T01"}'
200 application/json
{"message":"Goodbye, Sarah Smith!","ok":true}
```
exit: 0

### C-057
A second teacher checkout finds no open check-in.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Sarah Smith"}'
200 application/json
{"error":"No active check-in found","ok":false}
```
exit: 0

### C-058
Teacher status after checkout.
```console
$ checkin request GET '/api/teacher/status?teacher_name=Sarah%20Smith'
200 application/json
{"checked_in":true,"checked_out":true}
```
exit: 0

### C-059
A teacher name that is not on the roster is refused at check-in.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"Nobody Here"}'
400 application/json
{"error":"Teacher not found. Please check the name and try again.","ok":false}
```
exit: 0

### C-060
And at checkout, with a shorter message.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Nobody Here"}'
400 application/json
{"error":"Teacher not found","ok":false}
```
exit: 0

### C-061
A teacher request without a name or an id is refused.
```console
$ checkin request POST /api/teacher/checkin '{}'
400 application/json
{"error":"Name is required","ok":false}
```
exit: 0

### C-062
Teacher check-in takes POST only.
```console
$ checkin request GET /api/teacher/checkin
405 text/plain
```
exit: 0

### C-063
Teacher status with no name or id: not checked in.
```console
$ checkin request GET /api/teacher/status
200 application/json
{"checked_in":false}
```
exit: 0

### C-064
PIN check by id with PIN mode `off`: no PIN needed.
```console
$ checkin request GET '/api/pin/check?student_id=S001'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-065
PIN check by name gives the same answer.
```console
$ checkin request GET '/api/pin/check?student_name=Bob%20Wang'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-066
Students cannot set their own PIN (KI-3).
```console
$ checkin request POST /api/student/pin/setup '{"student_id":"S001","pin":"1234"}'
403 application/json
{"error":"PINs are managed by the admin. Please ask the admin for your PIN.","ok":false}
```
exit: 0

### C-067
The mobile entry page.
```console
$ checkin request GET /
200 text/html
```
exit: 0

### C-068
HEAD is answered like GET.
```console
$ checkin request HEAD /
200 text/html
```
exit: 0

### C-069
The front-desk kiosk page, on the local network.
```console
$ checkin request GET /kiosk
200 text/html
```
exit: 0

### C-070
Any other path is not found.
```console
$ checkin request GET /nope
404 text/plain
```
exit: 0

### C-071
Through the cloud tunnel the kiosk page is not found.
```console
$ checkin request GET /kiosk --cloud
404 text/plain
```
exit: 0

### C-072
Nor is student check-in.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_id":"d3"}' --cloud
404 text/plain
```
exit: 0

### C-073
Nor student checkout.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang"}' --cloud
404 text/plain
```
exit: 0

### C-074
Nor student status.
```console
$ checkin request GET '/api/status?student_name=Bob%20Wang' --cloud
404 text/plain
```
exit: 0

### C-075
Nor teacher check-in.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"James Johnson"}' --cloud
404 text/plain
```
exit: 0

### C-076
Nor teacher checkout.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"Sarah Smith"}' --cloud
404 text/plain
```
exit: 0

### C-077
Nor teacher status.
```console
$ checkin request GET '/api/teacher/status?teacher_id=T01' --cloud
404 text/plain
```
exit: 0

### C-078
Nor the due list.
```console
$ checkin request GET '/api/tracker/due?student_id=S002&signoff_only=true' --cloud
404 text/plain
```
exit: 0

### C-079
Nor the sign-off checkout.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Bob Wang","responses":[]}' --cloud
404 text/plain
```
exit: 0

### C-080
Nor the PIN check.
```console
$ checkin request GET '/api/pin/check?student_id=S001' --cloud
404 text/plain
```
exit: 0

### C-081
Nor the PIN setup.
```console
$ checkin request POST /api/student/pin/setup '{}' --cloud
404 text/plain
```
exit: 0

### C-082
The refused cloud requests changed nothing: Bob Wang is still checked in.
```console
$ checkin request GET '/api/status?student_name=Bob%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"off","require_pin":false}
```
exit: 0

### C-083
ClassGo's own test: signed cloud requests to the LAN-only routes get 404, LAN requests reach the handler.
```console
$ checkin gotest . TestLANOnlyRoutesBlockedOverCloud
PASS TestLANOnlyRoutesBlockedOverCloud
```
exit: 0

### C-084
Without a session the center PIN cannot be set.
```console
$ checkin request POST /api/admin/pin '{"pin":"1234"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-085
Nor PIN enforcement toggled.
```console
$ checkin request POST /api/admin/pin/toggle '{"require_pin":true}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-086
Nor the PIN mode changed.
```console
$ checkin request POST /api/admin/pin/mode '{"pin_mode":"center"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-087
Nor a student's PIN reset.
```console
$ checkin request POST /api/v1/student/pin/reset '{"student_id":"S001"}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-088
Nor a student flagged for a personal PIN.
```console
$ checkin request POST /api/v1/student/pin/require '{"student_id":"S001","require_pin":true}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-089
Nor the audit flags read.
```console
$ checkin request GET /api/v1/audit/flags
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-090
Nor the device summary read.
```console
$ checkin request GET /api/v1/audit/devices
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-091
Nor an audit flag dismissed.
```console
$ checkin request POST /api/v1/audit/dismiss '{"id":1}'
401 application/json
{"error":"Authentication required"}
```
exit: 0

### C-092
A late sign-off without a session is sent to the login page.
```console
$ checkin request POST /api/tracker/late-signoff '{"student_id":"S001","item_id":23,"due_date":"2026-01-05"}'
302 -
-> /login
```
exit: 0

### C-093
The refused requests changed nothing: PIN mode is still `off`.
```console
$ checkin request GET '/api/pin/check?student_id=S001'
200 application/json
{"needs_pin":false,"pin_mode":"off"}
```
exit: 0

### C-094
ClassGo's own test, calling the handler directly: the PIN mode changes (off, center, legacy per-student, invalid).
```console
$ checkin gotest . TestHandlePINModeChange
PASS TestHandlePINModeChange
```
exit: 0

### C-095
ClassGo's own test, calling the handler directly: a student is flagged and unflagged for a personal PIN.
```console
$ checkin gotest . TestHandleStudentRequirePIN_FlagAndUnflag
PASS TestHandleStudentRequirePIN_FlagAndUnflag
```
exit: 0

### C-096
ClassGo's own test, calling the handler directly: a flagged student's PIN is reset.
```console
$ checkin gotest . TestHandleStudentPINReset
PASS TestHandleStudentPINReset
```
exit: 0

### C-097
ClassGo's own test, calling the handler directly: a late sign-off is recorded for a past day and covers that day only.
```console
$ checkin gotest . TestTaskItems_LateSignoff
PASS TestTaskItems_LateSignoff
```
exit: 0

### C-098
ClassGo's own test: a check-in writes an audit record.
```console
$ checkin gotest . TestAudit_CheckinCreatesAuditRecord
PASS TestAudit_CheckinCreatesAuditRecord
```
exit: 0

### C-099
ClassGo's own test: two students checked in from one device are flagged.
```console
$ checkin gotest . TestAudit_BuddyPunchFlagged
PASS TestAudit_BuddyPunchFlagged
```
exit: 0

### C-100
Stop the app; the state folder stays.
```console
$ checkin stop
stopped
```
exit: 0

### C-101
Start it again on the same state folder with PIN mode `center`; the port is new.
```console
$ checkin serve --pin-mode center
http://localhost:.../
```
exit: 0

### C-102
The app runs with PIN mode `center`.
```console
$ checkin status --json
{"pin_mode":"center","running":true,"schema_version":"classgo-checkin-launcher-v1","url":"http://localhost:.../"}
```
exit: 0

### C-103
A check-in from before the restart is still there.
```console
$ checkin request GET '/api/status?student_name=Bob%20Wang'
200 application/json
{"checked_in":true,"checked_out":false,"pin_mode":"center","require_pin":false}
```
exit: 0

### C-104
PIN check in center mode: a PIN is needed.
```console
$ checkin request GET '/api/pin/check?student_id=S003'
200 application/json
{"needs_pin":true,"pin_mode":"center"}
```
exit: 0

### C-105
A student check-in without the PIN is asked for it; the reply carries the student id.
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d3"}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false,"student_id":"S003"}
```
exit: 0

### C-106
A wrong PIN is refused. (`wrong` is not four digits, so it never equals the day's PIN.)
```console
$ checkin request POST /api/checkin '{"student_name":"Carlos Garcia","device_type":"mobile","device_id":"d3","pin":"wrong"}'
401 application/json
{"error":"Invalid PIN","ok":false}
```
exit: 0

### C-107
A plain checkout without the PIN is asked for it.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang"}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false}
```
exit: 0

### C-108
A plain checkout with a wrong PIN is refused.
```console
$ checkin request POST /api/checkout '{"student_name":"Bob Wang","pin":"wrong"}'
401 application/json
{"error":"Invalid PIN","ok":false}
```
exit: 0

### C-109
The sign-off checkout without the PIN is asked for it.
```console
$ checkin request POST /api/tracker/respond '{"student_name":"Bob Wang","responses":[]}'
200 application/json
{"error":"PIN is required","needs_pin":true,"ok":false}
```
exit: 0

### C-110
A teacher checks in with no PIN in center mode.
```console
$ checkin request POST /api/teacher/checkin '{"teacher_name":"James Johnson"}'
200 application/json
{"message":"Welcome, James Johnson!","ok":true}
```
exit: 0

### C-111
And checks out with no PIN.
```console
$ checkin request POST /api/teacher/checkout '{"teacher_name":"James Johnson"}'
200 application/json
{"message":"Goodbye, James Johnson!","ok":true}
```
exit: 0

### C-112
ClassGo's own test: the day's center PIN admits a mobile check-in.
```console
$ checkin gotest . TestPinCenter_MobileCheckinWithPin
PASS TestPinCenter_MobileCheckinWithPin
```
exit: 0

### C-113
ClassGo's own test: the day's center PIN admits a checkout.
```console
$ checkin gotest . TestPinCenter_CheckoutWithPin
PASS TestPinCenter_CheckoutWithPin
```
exit: 0

### C-114
ClassGo's own test: teachers need no PIN in center mode.
```console
$ checkin gotest . TestS1C_TeacherCheckIn_NoPinEvenInCenterMode
PASS TestS1C_TeacherCheckIn_NoPinEvenInCenterMode
```
exit: 0

### C-115
ClassGo's own test: a flagged student needs a PIN even with PIN mode `off`.
```console
$ checkin gotest . TestPinOverride_FlaggedStudentNeedsPin
PASS TestPinOverride_FlaggedStudentNeedsPin
```
exit: 0

### C-116
ClassGo's own test: a flagged student checks in with their own PIN.
```console
$ checkin gotest . TestPinOverride_FlaggedStudentWithPin
PASS TestPinOverride_FlaggedStudentWithPin
```
exit: 0

### C-117
ClassGo's own test: the PIN check reports a flagged student with PIN mode `off`.
```console
$ checkin gotest . TestPinCheck_OffModeFlagged
PASS TestPinCheck_OffModeFlagged
```
exit: 0

### C-118
Stop the app.
```console
$ checkin stop
stopped
```
exit: 0

### C-119
Stopping with nothing running is not an error.
```console
$ checkin stop
not running
```
exit: 0

### C-120
No app runs.
```console
$ checkin status --json
{"running":false,"schema_version":"classgo-checkin-launcher-v1"}
```
exit: 0

### C-121
A request needs a running app.
```console
$ checkin request GET /
error: the app is not running (start it with: checkin serve)
```
exit: 1

### C-122
An unknown PIN mode is refused, and nothing is started.
```console
$ checkin serve --pin-mode strict
error: unknown PIN mode: strict (use off or center)
```
exit: 1

### C-123
A request without a path prints the usage text.
```console
$ checkin request GET
usage: checkin ...
```
exit: 2

### C-124
`status` without `--json` is not a known form.
```console
$ checkin status
usage: checkin ...
```
exit: 2

