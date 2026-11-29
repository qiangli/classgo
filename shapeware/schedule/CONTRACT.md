# Classes & Schedule contract

Observed on the 11 non-time-off ClassGo Classes & Schedule routes (app E in
[docs/sub-apps.md](../../docs/sub-apps.md); staff time-off routes live in
[schedule-timeoff](../schedule-timeoff/CONTRACT.md)). Execute the assertions in
order against one synthetic state folder. Each test, certification or mutation
run starts with a fresh temporary home and state directory. No request follows
redirects.

## How assertions are judged

- The launcher assigns an initial loopback port on `127.0.0.1` and prints
  `http://localhost:{PORT}/` (`{PORT}` matches the chosen port).
- HTTP summary objects are closed and compared structurally as JSON (`--json`).
  Summary objects carry `status`, `type`, `cache`, `location`, and either `body`,
  `count` (for calendar-invariant 200 JSON arrays in `gates`), or `non_empty`
  (for calendar-dependent `/api/v1/schedule/today` and `/api/v1/schedule/conflicts`
  in `gates`). Error text bodies are stripped of a trailing newline.
- `week` masks each session's `date_str` as `<WEEK+k>` and `date` as
  `<WEEK+k>T00:00:00Z` where `k` is `0..6` from Monday of the current UTC week,
  after verifying the raw date equals `monday + k`.
- `conflicts` verifies each conflict date falls in `[today, today+28]` UTC,
  masks `date_str` and the date inside `detail` as `<DATE>` and `date` as
  `<DATE_TS>`, checks each recurring pattern appears `4` or `5` times, and
  sorts unique conflicts by `(type, session1.schedule_id, session2.schedule_id,
  detail)` because the server iterates a Go map in non-deterministic order
  (KI-2).
- Every route or state rule that names a set states the decision rule and is
  paired with an accepted case and a refused near-miss in the assertions below.

## Fixture and actors

Start from the committed sample CSVs, append
[scripts/seed/rooms.csv](scripts/seed/rooms.csv) (`R90` and `R91`), replace
the roster emails for `S001`, `S003`, `P001`, `P002`, `T01` and `T02` with
random per-run `.invalid` addresses, and apply
[scripts/seed/state.sql](scripts/seed/state.sql) (`R90` soft-deleted;
`SCH012`–`SCH019` active boundary/weekend fixtures; `SCH020` soft-deleted) plus
one synthetic `timeoff` row for `T01` on the current UTC Monday.

| Launcher role | Session presented to ClassGo |
|---|---|
| `anonymous` | Direct LAN request with no cookie |
| `forwarded` | Forwarded prefix with no signed identity |
| `stale` | Direct LAN request with an unknown `classgo_session` cookie |
| `student-lan` | Direct LAN `S001` session from `/api/login` (`setup`) |
| `student` | Signed Outpost roster identity for `S001` (`Alice Wang`) |
| `student2` | Signed Outpost roster identity for `S003` (`Carlos Garcia`) |
| `parent` | Signed Outpost roster identity for `P001` (children `S001`, `S002`) |
| `teacher` | Signed Outpost roster identity for `T01` (`Sarah Smith`) |
| `teacher2` | Signed Outpost roster identity for `T02` (`James Johnson`) |
| `admin` | Signed Outpost identity for a configured `admin` email absent from the roster |
| `owner` | Process owner's LAN superadmin session from `e2efake` `/admin/api/login` |

## Route and state rules

| Route | Gate | Current behavior |
|---|---|---|
| `GET /admin/schedule` | `RequireAdmin` | Redirects `role == "admin"` to `/admin#schedule`; redirects all others to `/admin/login`. |
| `GET /api/v1/schedule/today` | `RequireAdminAPI` | Materializes active schedules for today's local weekday and date (`[]` when empty); ignores `?date=` and `timeoff`. |
| `GET /api/v1/schedule/week` | `RequireAdminAPI` | Materializes active schedules for Monday–Sunday of the current calendar week; ignores `?date=` and `timeoff`. |
| `GET /api/v1/schedule/conflicts` | `RequireAdminAPI` | Detects `room`, same-type `teacher`, and `student` overlaps across `[today, today+28]`. |
| `GET /api/dashboard/my-classes` | `RequireAuth` | Teachers only (`user_type == "teacher"`); returns own active classes ordered Monday–Sunday then `start_time`. |
| `GET /api/dashboard/classes` | `RequireAuth` | Role-scoped catalog with teacher/room names, capacity, `enrolled_count`, and `is_enrolled`. |
| `GET /api/dashboard/rooms` | `RequireAuth` | Any authenticated role; returns active non-deleted rooms ordered by `name`. |
| `POST /api/dashboard/enroll` | `RequireAuth` | Enrolls a student in an active schedule with duplicate and room-capacity checks. |
| `POST /api/dashboard/unenroll` | `RequireAuth` | Removes an enrolled student from an active schedule. |
| `POST /api/dashboard/schedule` | `RequireAuth` | Teachers only; creates (`SCH%03d`) or updates an owned active schedule. |
| `POST /api/dashboard/schedule/delete` | `RequireAuth` | Teachers only; soft-deletes an owned active schedule with `deleted_at` and `deleted_by`. |

- **Admin gate (`RequireAdmin` / `RequireAdminAPI`).** Allowed iff a valid
  session exists and `sess.Role == "admin"` (both LAN `owner` and cloud SSO
  `admin`). Boundary pair: `admin` and `owner` are accepted (`302 /admin#schedule`
  on `/admin/schedule`, `200` on `/api/v1/schedule/*`); `teacher` is refused
  (`302 /admin/login` on page, `403 {"error":"Admin access required"}` on API).
  Unauthenticated callers (`anonymous`, `forwarded`, `stale`) get `302 /admin/login`
  on `/admin/schedule` and `401` JSON on `/api/v1/schedule/*` (`"Authentication
  required"` with no cookie, `"Session expired"` with an unknown cookie).
- **Dashboard authentication (`RequireAuth`).** Every `/api/dashboard/*` route
  requires a valid session (`anonymous`, `forwarded`, and `stale` all redirect
  `302` to `/login`).
- **Teachers-only endpoints.** `/api/dashboard/my-classes`,
  `/api/dashboard/schedule` and `/api/dashboard/schedule/delete` allow only
  callers whose `sess.UserType == "teacher"`. Boundary pair: `teacher` (`T01`)
  is accepted; `student`, `parent`, `admin` and `owner` (`UserType == ""`) are
  refused with `403 {"error":"Teachers only"}`.
- **Dashboard classes visibility and `?student_id=`.** `teacher` sees only
  active schedules with `teacher_id == sess.EntityID` and `is_enrolled: false`.
  `student`, `parent`, `admin` and `owner` see all active (`deleted == 0`)
  schedules. For `student`, `is_enrolled` always checks `sess.EntityID` and
  ignores `?student_id=`. For `parent`, if `?student_id=` is non-empty, it must
  equal an active non-deleted child of `sess.EntityID` (`GetParentStudentIDs`);
  otherwise it returns `403 {"error":"Not your child"}`. Boundary pair: `parent`
  (`P001`) with `student_id=S001` gets `200`; `P001` with `student_id=S003` gets
  `403`. In `/api/dashboard/my-classes`, an empty student list leaves both
  `student_ids` and `students` as `null`; in `/api/dashboard/classes`, `students`
  is `[]` while `student_ids` is `null`.
- **Enrollment and unenrollment access (`verifyStudentAccess`).** Both
  `/api/dashboard/enroll` and `/api/dashboard/unenroll` require `POST` (other
  methods return `405 {"error":"POST required"}`) and non-empty JSON
  `schedule_id` and `student_id` (else `400 {"error":"schedule_id and
  student_id required"}`). Access is granted iff: `student` with
  `sess.EntityID == student_id`; `parent` whose `GetParentStudentIDs` includes
  `student_id`; or `teacher` (`sess.UserType == "teacher"`, any `student_id`).
  Boundary pairs: `student` (`S001`) acting for `S001` succeeds, for `S003` gets
  `403 {"error":"Cannot act on behalf of another student"}`; `parent` (`P001`)
  acting for `S001` succeeds, for `S003` gets `403 {"error":"Not your child"}`;
  `owner` (`UserType == ""`) gets `403 {"error":"Unauthorized"}`.
- **Enrollment state and capacity rules.** Missing schedule returns `404
  {"error":"Schedule not found"}` on both routes. A soft-deleted schedule returns
  `400 {"error":"Schedule is deleted"}` on enroll and `404 {"error":"Schedule not
  found"}` on unenroll. On enroll, duplicate membership is checked first (`409
  {"error":"Already enrolled"}`), then room capacity when `room_id != ""` and
  the room has `capacity > 0` (`len(ids) >= capacity` returns `409 {"error":"Class
  is full"}`; boundary pair: `0` of `1` enrolled in `R91` accepts `S001`, then `1`
  of `1` refuses `S003`). On unenroll, an absent student returns `400 {"error":"Not
  enrolled"}`.
- **Teacher schedule save and delete rules.** Both require `POST` (`405
  {"error":"POST required"}`) and `sess.UserType == "teacher"`. On save, invalid
  JSON returns `400 {"error":"Invalid request"}`; empty `day_of_week`,
  `start_time`, or `end_time` returns `400 {"error":"day_of_week, start_time, and
  end_time are required"}`. An empty `id` allocates `SCH%03d` from the max
  numeric suffix in `schedules` (`SCH021` after `SCH020`) and defaults empty
  `type` to `"class"`. A non-empty `id` requires an active (`deleted == 0`) row
  (else `404 {"error":"Schedule not found"}`) owned by `sess.EntityID` (else `403
  {"error":"Not your schedule"}`; boundary pair: `T01` updates `SCH021`, `T02` is
  refused). Delete requires non-empty `id` (else `400 {"error":"id required"}`),
  an active row (`404`), and `teacher_id == sess.EntityID` (`403`), then sets
  `deleted = 1, deleted_at = datetime('now','localtime'), deleted_by =
  sess.EntityID`.
- **Materialization and conflict detection rules.** `TodaySessions`,
  `WeekSessions` and `HandleScheduleConflicts` read active schedules
  (`deleted == 0`) only and ignore `timeoff` rows. A schedule materializes on
  date `d` iff `strings.EqualFold(day_of_week, d.Weekday().String())`,
  `effective_from` is empty/unparseable or `d >= effective_from`, and
  `effective_until` is empty/unparseable or `d <= effective_until` (boundary
  pair: `effective_from = effective_until = today` materializes in `today` and
  `week`; `effective_from = 2099-01-01` (`SCH014`) and `effective_until =
  2020-12-31` (`SCH015`) are excluded). Two sessions on the same date overlap iff
  `start1 < end2 && start2 < end1` (boundary pair: `16:00-17:30` vs `16:30-17:30`
  conflicts; touching `15:00-16:00` vs `16:00-17:00` does not). Overlapping
  sessions emit a conflict per shared non-empty `room_id` (`type: "room"`), per
  shared non-empty `teacher_id` with equal `type` (`type: "teacher"`; boundary
  pair: `class` vs `class` conflicts on `T01`, `class` vs `office` on `T02` does
  not), and per shared student token (`type: "student"`).
- **Rooms list rule.** `/api/dashboard/rooms` returns every row of `rooms` with
  `deleted == 0` ordered by `name` ascending (boundary pair: `R91` included,
  soft-deleted `R90` excluded).

## Commands

- `status --json`, `serve`, and `stop` manage the isolated sandbox process.
- `gates ROLE SECTION --json` inspects every route in `admin-page`,
  `admin-api`, `dashboard-read`, or `dashboard-write` as the named actor.
- `request ROLE METHOD PATH [JSON] --json` sends one direct HTTP request.
- `post ROLE PATH EXAMPLE --json` sends a JSON file under `examples/` matching
  `examples/[\w.-]+` (`enroll.json`, `unenroll.json`, `schedule-create.json`,
  `schedule-update.json`, `schedule-delete.json`).
- `class-item ROLE SCHEDULE_ID [QUERY] --json` extracts one schedule object from
  `/api/dashboard/classes` for concise read-back checks.
- `today ROLE [PATH] --json`, `week ROLE [PATH] --json`, `conflicts ROLE --json`,
  and `probe-today create|delete --json` exercise the admin schedule endpoints
  with deterministic week/date masking.
- `schedule-row ID --json` reads one row of `schedules` directly from SQLite.
- `gotest PKG NAME` runs one existing top-level Go test (`NAME` matching
  `^Test[A-Za-z0-9_]+$`) in `PKG` (`"."` or `"./internal/scheduling"`) inside a
  clean scratch directory. Boundary pair: `TestMaterializeSessions` runs,
  `Test.*` is refused.

## Coverage limits

The checks use simulated Outpost headers and the `e2efake` admin build on
macOS loopback; they do not drive a browser UI, a real Outpost proxy, Windows
OS authentication, or the 4 staff time-off routes (covered in
[schedule-timeoff](../schedule-timeoff/CONTRACT.md)).

## Assertions from real runs

### E-001

A fresh venue has no running app.

```console
$ cg-schedule status --json
{"running":false}
```
exit: 0

### E-002

Start on a random loopback port and initialize fixture identities and cookies.

```console
$ cg-schedule serve
http://localhost:{PORT}/
```
exit: 0

### E-003

Serving again returns the running URL without starting a second process.

```console
$ cg-schedule serve
http://localhost:{PORT}/
```
exit: 0

### E-004

Status reports the running loopback URL.

```console
$ cg-schedule status --json
{"running":true,"url":"http://localhost:{PORT}/"}
```
exit: 0

### E-005

Anonymous LAN requests to /admin/schedule redirect to /admin/login.

```console
$ cg-schedule gates anonymous admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-006

Cloud-forwarded anonymous requests to /admin/schedule redirect to /admin/login.

```console
$ cg-schedule gates forwarded admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-007

Unknown session cookies on /admin/schedule redirect to /admin/login.

```console
$ cg-schedule gates stale admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-008

Signed student sessions redirect to /admin/login on /admin/schedule.

```console
$ cg-schedule gates student admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-009

Signed parent sessions redirect to /admin/login on /admin/schedule.

```console
$ cg-schedule gates parent admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-010

Signed teacher sessions redirect to /admin/login on /admin/schedule.

```console
$ cg-schedule gates teacher admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-011

Cloud SSO admin sessions redirect to /admin#schedule on /admin/schedule.

```console
$ cg-schedule gates admin admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin#schedule","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-012

LAN superadmin sessions redirect to /admin#schedule on /admin/schedule.

```console
$ cg-schedule gates owner admin-page --json
{"/admin/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/admin#schedule","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-013

Anonymous LAN callers receive 401 Authentication required on every /api/v1/schedule/* route.

```console
$ cg-schedule gates anonymous admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### E-014

Forwarded anonymous callers receive 401 Authentication required on /api/v1/schedule/*.

```console
$ cg-schedule gates forwarded admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### E-015

Unknown session cookies receive 401 Session expired on /api/v1/schedule/*.

```console
$ cg-schedule gates stale admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### E-016

Students receive 403 Admin access required on /api/v1/schedule/*.

```console
$ cg-schedule gates student admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### E-017

Parents receive 403 Admin access required on /api/v1/schedule/*.

```console
$ cg-schedule gates parent admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### E-018

Teachers receive 403 Admin access required on /api/v1/schedule/*.

```console
$ cg-schedule gates teacher admin-api --json
{"/api/v1/schedule/conflicts":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/today":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/schedule/week":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### E-019

Cloud SSO admin callers access all /api/v1/schedule/* endpoints with 200 JSON.

```console
$ cg-schedule gates admin admin-api --json
{"/api/v1/schedule/conflicts":{"cache":"no-cache, no-store, must-revalidate","location":null,"non_empty":true,"status":200,"type":"application/json"},"/api/v1/schedule/today":{"cache":"no-cache, no-store, must-revalidate","location":null,"non_empty":true,"status":200,"type":"application/json"},"/api/v1/schedule/week":{"cache":"no-cache, no-store, must-revalidate","count":17,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-020

LAN superadmin callers access all /api/v1/schedule/* endpoints with 200 JSON.

```console
$ cg-schedule gates owner admin-api --json
{"/api/v1/schedule/conflicts":{"cache":"no-cache, no-store, must-revalidate","location":null,"non_empty":true,"status":200,"type":"application/json"},"/api/v1/schedule/today":{"cache":"no-cache, no-store, must-revalidate","location":null,"non_empty":true,"status":200,"type":"application/json"},"/api/v1/schedule/week":{"cache":"no-cache, no-store, must-revalidate","count":17,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-021

Anonymous LAN callers redirect to /login on dashboard read routes.

```console
$ cg-schedule gates anonymous dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/my-classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-022

Forwarded anonymous callers redirect to /login on dashboard read routes.

```console
$ cg-schedule gates forwarded dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/my-classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-023

Unknown session cookies redirect to /login on dashboard read routes.

```console
$ cg-schedule gates stale dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/my-classes":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### E-024

Anonymous LAN POSTs redirect to /login on dashboard write routes.

```console
$ cg-schedule gates anonymous dashboard-write --json
{"/api/dashboard/enroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule/delete":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/unenroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""}}
```
exit: 0

### E-025

Forwarded anonymous POSTs redirect to /login on dashboard write routes.

```console
$ cg-schedule gates forwarded dashboard-write --json
{"/api/dashboard/enroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule/delete":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/unenroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""}}
```
exit: 0

### E-026

Unknown session cookies redirect to /login on dashboard write routes.

```console
$ cg-schedule gates stale dashboard-write --json
{"/api/dashboard/enroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/schedule/delete":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"/api/dashboard/unenroll":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""}}
```
exit: 0

### E-027

LAN students read classes and rooms but get 403 Teachers only on /api/dashboard/my-classes.

```console
$ cg-schedule gates student-lan dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","count":19,"location":null,"status":200,"type":"application/json"},"/api/dashboard/my-classes":{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","count":5,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-028

Parents read classes and rooms but get 403 Teachers only on /api/dashboard/my-classes.

```console
$ cg-schedule gates parent dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","count":19,"location":null,"status":200,"type":"application/json"},"/api/dashboard/my-classes":{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","count":5,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-029

Teachers read their own 8 classes on both my-classes and classes, plus 5 active rooms.

```console
$ cg-schedule gates teacher dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","count":8,"location":null,"status":200,"type":"application/json"},"/api/dashboard/my-classes":{"cache":"no-cache, no-store, must-revalidate","count":8,"location":null,"status":200,"type":"application/json"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","count":5,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-030

Cloud SSO admins read all 19 active classes and 5 rooms but get 403 Teachers only on my-classes.

```console
$ cg-schedule gates admin dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","count":19,"location":null,"status":200,"type":"application/json"},"/api/dashboard/my-classes":{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","count":5,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-031

LAN superadmins read all 19 active classes and 5 rooms but get 403 Teachers only on my-classes.

```console
$ cg-schedule gates owner dashboard-read --json
{"/api/dashboard/classes":{"cache":"no-cache, no-store, must-revalidate","count":19,"location":null,"status":200,"type":"application/json"},"/api/dashboard/my-classes":{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/dashboard/rooms":{"cache":"no-cache, no-store, must-revalidate","count":5,"location":null,"status":200,"type":"application/json"}}
```
exit: 0

### E-032

Today sessions match the current UTC weekday subset of the week schedule and ignore staff time-off.

```console
$ cg-schedule today owner --json
{"all_dates_today":true,"cache":"no-cache, no-store, must-revalidate","has_sessions":true,"matches_week_today":true,"status":200,"type":"application/json"}
```
exit: 0

### E-033

Supplying ?date=YYYY-MM-DD to /api/v1/schedule/today is ignored; today's date is still returned.

```console
$ cg-schedule today owner /api/v1/schedule/today?date=2099-01-01 --json
{"all_dates_today":true,"cache":"no-cache, no-store, must-revalidate","has_sessions":true,"matches_week_today":true,"status":200,"type":"application/json"}
```
exit: 0

### E-034

The week endpoint materializes Monday through Sunday active sessions, respects effective bounds, excludes deleted rows, and is unaffected by T01 time-off on Monday.

```console
$ cg-schedule week owner --json
{"body":[{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"16:00","room_id":"R01","schedule_id":"SCH008","start_time":"15:00","student_ids":["S008","S005"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH017","start_time":"16:00","student_ids":["S007"],"subject":"office hours","teacher_id":"T02","type":"office"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"11:00","room_id":"R91","schedule_id":"SCH019","start_time":"10:00","student_ids":null,"subject":"pod tutoring","teacher_id":"T02","type":"tutoring"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:00","room_id":"R01","schedule_id":"SCH002","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH007","start_time":"16:00","student_ids":["S005","S010"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH004","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"16:00","room_id":"R04","schedule_id":"SCH009","start_time":"15:00","student_ids":["S008","S010"],"subject":"reading","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:00","room_id":"R04","schedule_id":"SCH018","start_time":"16:00","student_ids":["S008"],"subject":"study hall","teacher_id":"T03","type":"class"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R03","schedule_id":"SCH005","start_time":"15:00","student_ids":["S001","S003"],"subject":"science","teacher_id":"T01","type":"class"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R01","schedule_id":"SCH011","start_time":"15:00","student_ids":["S007","S006"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+5>T00:00:00Z","date_str":"<WEEK+5>","day_of_week":"Saturday","end_time":"11:00","room_id":"R01","schedule_id":"SCH012","start_time":"10:00","student_ids":["S001"],"subject":"saturday math","teacher_id":"T01","type":"class"},{"date":"<WEEK+6>T00:00:00Z","date_str":"<WEEK+6>","day_of_week":"Sunday","end_time":"11:00","room_id":"R02","schedule_id":"SCH013","start_time":"10:00","student_ids":["S003"],"subject":"sunday reading","teacher_id":"T02","type":"class"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-035

Cloud SSO admin receives the same week view, and ?date= is ignored.

```console
$ cg-schedule week admin /api/v1/schedule/week?date=2099-01-01 --json
{"body":[{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"16:00","room_id":"R01","schedule_id":"SCH008","start_time":"15:00","student_ids":["S008","S005"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH017","start_time":"16:00","student_ids":["S007"],"subject":"office hours","teacher_id":"T02","type":"office"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"11:00","room_id":"R91","schedule_id":"SCH019","start_time":"10:00","student_ids":null,"subject":"pod tutoring","teacher_id":"T02","type":"tutoring"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:00","room_id":"R01","schedule_id":"SCH002","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH007","start_time":"16:00","student_ids":["S005","S010"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH004","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"16:00","room_id":"R04","schedule_id":"SCH009","start_time":"15:00","student_ids":["S008","S010"],"subject":"reading","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:00","room_id":"R04","schedule_id":"SCH018","start_time":"16:00","student_ids":["S008"],"subject":"study hall","teacher_id":"T03","type":"class"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R03","schedule_id":"SCH005","start_time":"15:00","student_ids":["S001","S003"],"subject":"science","teacher_id":"T01","type":"class"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R01","schedule_id":"SCH011","start_time":"15:00","student_ids":["S007","S006"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+5>T00:00:00Z","date_str":"<WEEK+5>","day_of_week":"Saturday","end_time":"11:00","room_id":"R01","schedule_id":"SCH012","start_time":"10:00","student_ids":["S001"],"subject":"saturday math","teacher_id":"T01","type":"class"},{"date":"<WEEK+6>T00:00:00Z","date_str":"<WEEK+6>","day_of_week":"Sunday","end_time":"11:00","room_id":"R02","schedule_id":"SCH013","start_time":"10:00","student_ids":["S003"],"subject":"sunday reading","teacher_id":"T02","type":"class"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-036

Conflicts across the 29-day window detect room (R02), student (S009), and same-type teacher (T01) overlaps while skipping touching times (SCH009/SCH018), cross-type teacher pairs (SCH003/SCH017), out-of-range dates, and deleted schedules.

```console
$ cg-schedule conflicts owner --json
{"all_counts_4_or_5":true,"all_dates_in_29d_window":true,"cache":"no-cache, no-store, must-revalidate","conflicts":[{"detail":"Room R02 double-booked on <DATE>: 16:00-17:30 (english) vs 16:30-17:30 (art)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},"type":"room"},{"detail":"Student S009 double-booked on <DATE>: 15:30-17:00 (computer science) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"student"},{"detail":"Teacher T01 double-booked on <DATE>: 15:30-17:00 (math) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"teacher"}],"status":200,"type":"application/json"}
```
exit: 0

### E-037

Rooms returns active rooms sorted by name, excluding soft-deleted R90.

```console
$ cg-schedule request student-lan GET /api/dashboard/rooms --json
{"body":[{"capacity":6,"id":"R03","name":"Computer Lab"},{"capacity":10,"id":"R04","name":"Conference Room"},{"capacity":8,"id":"R01","name":"Main Room"},{"capacity":1,"id":"R91","name":"Overflow Pod"},{"capacity":3,"id":"R02","name":"Small Room"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-038

Teacher T02 receives their 7 active classes on /api/dashboard/my-classes ordered Monday through Sunday; SCH019 has null student arrays.

```console
$ cg-schedule request teacher2 GET /api/dashboard/my-classes --json
{"body":[{"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","id":"SCH019","room_id":"R91","room_name":"Overflow Pod","start_time":"10:00","student_ids":null,"students":null,"subject":"pod tutoring"},{"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","id":"SCH003","room_id":"R02","room_name":"Small Room","start_time":"16:00","student_ids":["S003","S004"],"students":[{"id":"S003","name":"Carlos Garcia"},{"id":"S004","name":"Diana Chen"}],"subject":"english"},{"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","id":"SCH017","room_id":"R04","room_name":"Conference Room","start_time":"16:00","student_ids":["S007"],"students":[{"id":"S007","name":"Grace Lee"}],"subject":"office hours"},{"day_of_week":"Thursday","effective_from":"2026-01-06","effective_until":"","end_time":"16:00","id":"SCH009","room_id":"R04","room_name":"Conference Room","start_time":"15:00","student_ids":["S008","S010"],"students":[{"id":"S008","name":"Henry Kim"},{"id":"S010","name":"Jack Brown"}],"subject":"reading"},{"day_of_week":"Thursday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","id":"SCH004","room_id":"R02","room_name":"Small Room","start_time":"16:00","student_ids":["S003","S004"],"students":[{"id":"S003","name":"Carlos Garcia"},{"id":"S004","name":"Diana Chen"}],"subject":"english"},{"day_of_week":"Friday","effective_from":"2026-01-06","effective_until":"","end_time":"16:30","id":"SCH011","room_id":"R01","room_name":"Main Room","start_time":"15:00","student_ids":["S007","S006"],"students":[{"id":"S007","name":"Grace Lee"},{"id":"S006","name":"Frank Miller"}],"subject":"english"},{"day_of_week":"Sunday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","id":"SCH013","room_id":"R02","room_name":"Small Room","start_time":"10:00","student_ids":["S003"],"students":[{"id":"S003","name":"Carlos Garcia"}],"subject":"sunday reading"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-039

Teacher T02 sees the same 7 active classes on /api/dashboard/classes with capacity, enrolled_count, and non-null students [].

```console
$ cg-schedule request teacher2 GET /api/dashboard/classes --json
{"body":[{"capacity":1,"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","enrolled_count":0,"id":"SCH019","is_enrolled":false,"room_id":"R91","room_name":"Overflow Pod","start_time":"10:00","student_ids":null,"students":[],"subject":"pod tutoring","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":3,"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","enrolled_count":2,"id":"SCH003","is_enrolled":false,"room_id":"R02","room_name":"Small Room","start_time":"16:00","student_ids":["S003","S004"],"students":[{"id":"S003","name":"Carlos Garcia"},{"id":"S004","name":"Diana Chen"}],"subject":"english","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":10,"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","enrolled_count":1,"id":"SCH017","is_enrolled":false,"room_id":"R04","room_name":"Conference Room","start_time":"16:00","student_ids":["S007"],"students":[{"id":"S007","name":"Grace Lee"}],"subject":"office hours","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":10,"day_of_week":"Thursday","effective_from":"2026-01-06","effective_until":"","end_time":"16:00","enrolled_count":2,"id":"SCH009","is_enrolled":false,"room_id":"R04","room_name":"Conference Room","start_time":"15:00","student_ids":["S008","S010"],"students":[{"id":"S008","name":"Henry Kim"},{"id":"S010","name":"Jack Brown"}],"subject":"reading","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":3,"day_of_week":"Thursday","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","enrolled_count":2,"id":"SCH004","is_enrolled":false,"room_id":"R02","room_name":"Small Room","start_time":"16:00","student_ids":["S003","S004"],"students":[{"id":"S003","name":"Carlos Garcia"},{"id":"S004","name":"Diana Chen"}],"subject":"english","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":8,"day_of_week":"Friday","effective_from":"2026-01-06","effective_until":"","end_time":"16:30","enrolled_count":2,"id":"SCH011","is_enrolled":false,"room_id":"R01","room_name":"Main Room","start_time":"15:00","student_ids":["S007","S006"],"students":[{"id":"S007","name":"Grace Lee"},{"id":"S006","name":"Frank Miller"}],"subject":"english","teacher_id":"T02","teacher_name":"James Johnson"},{"capacity":3,"day_of_week":"Sunday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","enrolled_count":1,"id":"SCH013","is_enrolled":false,"room_id":"R02","room_name":"Small Room","start_time":"10:00","student_ids":["S003"],"students":[{"id":"S003","name":"Carlos Garcia"}],"subject":"sunday reading","teacher_id":"T02","teacher_name":"James Johnson"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-040

A student sees is_enrolled: true for a class they are enrolled in.

```console
$ cg-schedule class-item student-lan SCH001 --json
{"item":{"capacity":8,"day_of_week":"Monday","effective_from":"2026-01-06","effective_until":"","end_time":"17:00","enrolled_count":2,"id":"SCH001","is_enrolled":true,"room_id":"R01","room_name":"Main Room","start_time":"15:30","student_ids":["S001","S002"],"students":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"subject":"math","teacher_id":"T01","teacher_name":"Sarah Smith"},"status":200}
```
exit: 0

### E-041

A student's ?student_id= query parameter is ignored; enrollment still reflects self.

```console
$ cg-schedule class-item student-lan SCH001 student_id=S003 --json
{"item":{"capacity":8,"day_of_week":"Monday","effective_from":"2026-01-06","effective_until":"","end_time":"17:00","enrolled_count":2,"id":"SCH001","is_enrolled":true,"room_id":"R01","room_name":"Main Room","start_time":"15:30","student_ids":["S001","S002"],"students":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"subject":"math","teacher_id":"T01","teacher_name":"Sarah Smith"},"status":200}
```
exit: 0

### E-042

A parent omitting ?student_id= receives the catalog with is_enrolled: false.

```console
$ cg-schedule class-item parent SCH001 --json
{"item":{"capacity":8,"day_of_week":"Monday","effective_from":"2026-01-06","effective_until":"","end_time":"17:00","enrolled_count":2,"id":"SCH001","is_enrolled":false,"room_id":"R01","room_name":"Main Room","start_time":"15:30","student_ids":["S001","S002"],"students":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"subject":"math","teacher_id":"T01","teacher_name":"Sarah Smith"},"status":200}
```
exit: 0

### E-043

A parent supplying an active child's ?student_id= receives is_enrolled for that child.

```console
$ cg-schedule class-item parent SCH001 student_id=S001 --json
{"item":{"capacity":8,"day_of_week":"Monday","effective_from":"2026-01-06","effective_until":"","end_time":"17:00","enrolled_count":2,"id":"SCH001","is_enrolled":true,"room_id":"R01","room_name":"Main Room","start_time":"15:30","student_ids":["S001","S002"],"students":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"subject":"math","teacher_id":"T01","teacher_name":"Sarah Smith"},"status":200}
```
exit: 0

### E-044

A parent requesting ?student_id= for another family's student is refused 403 Not your child.

```console
$ cg-schedule request parent GET /api/dashboard/classes?student_id=S003 --json
{"body":{"error":"Not your child"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-045

An admin sees the full active catalog with is_enrolled: false.

```console
$ cg-schedule class-item admin SCH001 --json
{"item":{"capacity":8,"day_of_week":"Monday","effective_from":"2026-01-06","effective_until":"","end_time":"17:00","enrolled_count":2,"id":"SCH001","is_enrolled":false,"room_id":"R01","room_name":"Main Room","start_time":"15:30","student_ids":["S001","S002"],"students":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"subject":"math","teacher_id":"T01","teacher_name":"Sarah Smith"},"status":200}
```
exit: 0

### E-046

Soft-deleted schedule SCH020 is absent from /api/dashboard/classes.

```console
$ cg-schedule class-item student SCH020 --json
{"item":null,"status":200}
```
exit: 0

### E-047

GET /api/dashboard/enroll is refused with 405 POST required.

```console
$ cg-schedule request student GET /api/dashboard/enroll --json
{"body":{"error":"POST required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"application/json"}
```
exit: 0

### E-048

GET /api/dashboard/unenroll is refused with 405 POST required.

```console
$ cg-schedule request student GET /api/dashboard/unenroll --json
{"body":{"error":"POST required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"application/json"}
```
exit: 0

### E-049

Enroll with missing fields returns 400 schedule_id and student_id required.

```console
$ cg-schedule request student POST /api/dashboard/enroll '{}' --json
{"body":{"error":"schedule_id and student_id required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-050

Enroll with malformed JSON returns 400 schedule_id and student_id required.

```console
$ cg-schedule request student POST /api/dashboard/enroll '{' --json
{"body":{"error":"schedule_id and student_id required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-051

Admin/owner sessions cannot enroll students (403 Unauthorized).

```console
$ cg-schedule request owner POST /api/dashboard/enroll '{"schedule_id":"SCH019","student_id":"S001"}' --json
{"body":{"error":"Unauthorized"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-052

A student cannot enroll another student (403 Cannot act on behalf of another student).

```console
$ cg-schedule request student POST /api/dashboard/enroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"error":"Cannot act on behalf of another student"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-053

A parent cannot enroll a non-child student (403 Not your child).

```console
$ cg-schedule request parent POST /api/dashboard/enroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"error":"Not your child"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-054

A student enrolls self in SCH019 (capacity 1) using examples/enroll.json.

```console
$ cg-schedule post student /api/dashboard/enroll examples/enroll.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-055

Enrollment persists and is immediately visible through /api/dashboard/classes.

```console
$ cg-schedule class-item parent SCH019 student_id=S001 --json
{"item":{"capacity":1,"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","enrolled_count":1,"id":"SCH019","is_enrolled":true,"room_id":"R91","room_name":"Overflow Pod","start_time":"10:00","student_ids":["S001"],"students":[{"id":"S001","name":"Alice Wang"}],"subject":"pod tutoring","teacher_id":"T02","teacher_name":"James Johnson"},"status":200}
```
exit: 0

### E-056

Enrolling the same student again returns 409 Already enrolled before the capacity check.

```console
$ cg-schedule post student /api/dashboard/enroll examples/enroll.json --json
{"body":{"error":"Already enrolled"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### E-057

Enrolling a second student into capacity-1 SCH019 returns 409 Class is full.

```console
$ cg-schedule request student2 POST /api/dashboard/enroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"error":"Class is full"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### E-058

Enrolling into a soft-deleted schedule returns 400 Schedule is deleted.

```console
$ cg-schedule request teacher POST /api/dashboard/enroll '{"schedule_id":"SCH020","student_id":"S003"}' --json
{"body":{"error":"Schedule is deleted"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-059

Enrolling into a missing schedule returns 404 Schedule not found.

```console
$ cg-schedule request teacher POST /api/dashboard/enroll '{"schedule_id":"SCH404","student_id":"S003"}' --json
{"body":{"error":"Schedule not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### E-060

A parent cannot unenroll a non-child student (403 Not your child).

```console
$ cg-schedule request parent POST /api/dashboard/unenroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"error":"Not your child"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-061

A parent unenrolls their own child S001 using examples/unenroll.json.

```console
$ cg-schedule post parent /api/dashboard/unenroll examples/unenroll.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-062

Unenrollment clears student_ids and resets enrolled_count and is_enrolled.

```console
$ cg-schedule class-item student SCH019 --json
{"item":{"capacity":1,"day_of_week":"Tuesday","effective_from":"2026-01-06","effective_until":"","end_time":"11:00","enrolled_count":0,"id":"SCH019","is_enrolled":false,"room_id":"R91","room_name":"Overflow Pod","start_time":"10:00","student_ids":null,"students":[],"subject":"pod tutoring","teacher_id":"T02","teacher_name":"James Johnson"},"status":200}
```
exit: 0

### E-063

Unenrolling a student who is not enrolled returns 400 Not enrolled.

```console
$ cg-schedule post parent /api/dashboard/unenroll examples/unenroll.json --json
{"body":{"error":"Not enrolled"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-064

Unenrolling from a soft-deleted schedule returns 404 Schedule not found.

```console
$ cg-schedule request teacher POST /api/dashboard/unenroll '{"schedule_id":"SCH020","student_id":"S001"}' --json
{"body":{"error":"Schedule not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### E-065

A teacher enrolls S003 in SCH019.

```console
$ cg-schedule request teacher POST /api/dashboard/enroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-066

A teacher unenrolls S003 from SCH019.

```console
$ cg-schedule request teacher POST /api/dashboard/unenroll '{"schedule_id":"SCH019","student_id":"S003"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-067

GET /api/dashboard/schedule returns 405 POST required.

```console
$ cg-schedule request teacher GET /api/dashboard/schedule --json
{"body":{"error":"POST required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"application/json"}
```
exit: 0

### E-068

GET /api/dashboard/schedule/delete returns 405 POST required.

```console
$ cg-schedule request teacher GET /api/dashboard/schedule/delete --json
{"body":{"error":"POST required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"application/json"}
```
exit: 0

### E-069

Students are refused 403 Teachers only on /api/dashboard/schedule.

```console
$ cg-schedule request student POST /api/dashboard/schedule '{"day_of_week":"Wednesday","start_time":"11:00","end_time":"12:00"}' --json
{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-070

LAN superadmin sessions are refused 403 Teachers only on /api/dashboard/schedule.

```console
$ cg-schedule request owner POST /api/dashboard/schedule '{"day_of_week":"Wednesday","start_time":"11:00","end_time":"12:00"}' --json
{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-071

Malformed JSON on /api/dashboard/schedule returns 400 Invalid request.

```console
$ cg-schedule request teacher POST /api/dashboard/schedule '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-072

Missing day_of_week, start_time, or end_time returns 400.

```console
$ cg-schedule request teacher POST /api/dashboard/schedule '{"subject":"Missing"}' --json
{"body":{"error":"day_of_week, start_time, and end_time are required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-073

Creating a schedule without id auto-generates SCH021 from examples/schedule-create.json.

```console
$ cg-schedule post teacher /api/dashboard/schedule examples/schedule-create.json --json
{"body":{"id":"SCH021","ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-074

SCH021 is stored in SQLite with teacher_id T01 and deleted 0.

```console
$ cg-schedule schedule-row SCH021 --json
[{"day_of_week":"Wednesday","deleted":0,"deleted_at_is_null":1,"deleted_by":"","effective_from":"2026-01-06","effective_until":"","end_time":"12:00","id":"SCH021","room_id":"R01","start_time":"11:00","student_ids":"S001;S002","subject":"Geometry","teacher_id":"T01","type":"class"}]
```
exit: 0

### E-075

Another teacher (T02) cannot update T01's SCH021 (403 Not your schedule).

```console
$ cg-schedule post teacher2 /api/dashboard/schedule examples/schedule-update.json --json
{"body":{"error":"Not your schedule"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-076

Owner T01 updates SCH021 to Thursday 16:30-17:30 in R02 using examples/schedule-update.json.

```console
$ cg-schedule post teacher /api/dashboard/schedule examples/schedule-update.json --json
{"body":{"id":"SCH021","ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-077

The updated SCH021 appears on Thursday (<WEEK+3>) in /api/v1/schedule/week.

```console
$ cg-schedule week owner --json
{"body":[{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+0>T00:00:00Z","date_str":"<WEEK+0>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"16:00","room_id":"R01","schedule_id":"SCH008","start_time":"15:00","student_ids":["S008","S005"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH017","start_time":"16:00","student_ids":["S007"],"subject":"office hours","teacher_id":"T02","type":"office"},{"date":"<WEEK+1>T00:00:00Z","date_str":"<WEEK+1>","day_of_week":"Tuesday","end_time":"11:00","room_id":"R91","schedule_id":"SCH019","start_time":"10:00","student_ids":null,"subject":"pod tutoring","teacher_id":"T02","type":"tutoring"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:00","room_id":"R01","schedule_id":"SCH002","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},{"date":"<WEEK+2>T00:00:00Z","date_str":"<WEEK+2>","day_of_week":"Wednesday","end_time":"17:30","room_id":"R04","schedule_id":"SCH007","start_time":"16:00","student_ids":["S005","S010"],"subject":"computer science","teacher_id":"T03","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH004","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"16:00","room_id":"R04","schedule_id":"SCH009","start_time":"15:00","student_ids":["S008","S010"],"subject":"reading","teacher_id":"T02","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:00","room_id":"R04","schedule_id":"SCH018","start_time":"16:00","student_ids":["S008"],"subject":"study hall","teacher_id":"T03","type":"class"},{"date":"<WEEK+3>T00:00:00Z","date_str":"<WEEK+3>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH021","start_time":"16:30","student_ids":["S001"],"subject":"Algebra","teacher_id":"T01","type":"tutoring"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R03","schedule_id":"SCH005","start_time":"15:00","student_ids":["S001","S003"],"subject":"science","teacher_id":"T01","type":"class"},{"date":"<WEEK+4>T00:00:00Z","date_str":"<WEEK+4>","day_of_week":"Friday","end_time":"16:30","room_id":"R01","schedule_id":"SCH011","start_time":"15:00","student_ids":["S007","S006"],"subject":"english","teacher_id":"T02","type":"class"},{"date":"<WEEK+5>T00:00:00Z","date_str":"<WEEK+5>","day_of_week":"Saturday","end_time":"11:00","room_id":"R01","schedule_id":"SCH012","start_time":"10:00","student_ids":["S001"],"subject":"saturday math","teacher_id":"T01","type":"class"},{"date":"<WEEK+6>T00:00:00Z","date_str":"<WEEK+6>","day_of_week":"Sunday","end_time":"11:00","room_id":"R02","schedule_id":"SCH013","start_time":"10:00","student_ids":["S003"],"subject":"sunday reading","teacher_id":"T02","type":"class"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-078

Moving SCH021 to Thursday 16:30-17:30 in R02 creates a new room conflict with SCH004 in /api/v1/schedule/conflicts.

```console
$ cg-schedule conflicts owner --json
{"all_counts_4_or_5":true,"all_dates_in_29d_window":true,"cache":"no-cache, no-store, must-revalidate","conflicts":[{"detail":"Room R02 double-booked on <DATE>: 16:00-17:30 (english) vs 16:30-17:30 (art)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},"type":"room"},{"detail":"Room R02 double-booked on <DATE>: 16:00-17:30 (english) vs 16:30-17:30 (Algebra)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH004","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Thursday","end_time":"17:30","room_id":"R02","schedule_id":"SCH021","start_time":"16:30","student_ids":["S001"],"subject":"Algebra","teacher_id":"T01","type":"tutoring"},"type":"room"},{"detail":"Student S009 double-booked on <DATE>: 15:30-17:00 (computer science) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"student"},{"detail":"Teacher T01 double-booked on <DATE>: 15:30-17:00 (math) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"teacher"}],"status":200,"type":"application/json"}
```
exit: 0

### E-079

Students are refused 403 Teachers only on /api/dashboard/schedule/delete.

```console
$ cg-schedule request student POST /api/dashboard/schedule/delete '{"id":"SCH021"}' --json
{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-080

Cloud SSO admins are refused 403 Teachers only on /api/dashboard/schedule/delete.

```console
$ cg-schedule request admin POST /api/dashboard/schedule/delete '{"id":"SCH021"}' --json
{"body":{"error":"Teachers only"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-081

Delete without id returns 400 id required.

```console
$ cg-schedule request teacher POST /api/dashboard/schedule/delete '{}' --json
{"body":{"error":"id required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### E-082

Another teacher (T02) cannot delete T01's SCH021 (403 Not your schedule).

```console
$ cg-schedule post teacher2 /api/dashboard/schedule/delete examples/schedule-delete.json --json
{"body":{"error":"Not your schedule"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### E-083

Owner T01 soft-deletes SCH021 using examples/schedule-delete.json.

```console
$ cg-schedule post teacher /api/dashboard/schedule/delete examples/schedule-delete.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### E-084

Soft delete sets deleted=1, deleted_at, and deleted_by=T01.

```console
$ cg-schedule schedule-row SCH021 --json
[{"day_of_week":"Thursday","deleted":1,"deleted_at_is_null":0,"deleted_by":"T01","effective_from":"2026-01-06","effective_until":"","end_time":"17:30","id":"SCH021","room_id":"R02","start_time":"16:30","student_ids":"S001","subject":"Algebra","teacher_id":"T01","type":"tutoring"}]
```
exit: 0

### E-085

Deleting an already soft-deleted schedule returns 404 Schedule not found.

```console
$ cg-schedule post teacher /api/dashboard/schedule/delete examples/schedule-delete.json --json
{"body":{"error":"Schedule not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### E-086

Updating a soft-deleted schedule returns 404 Schedule not found.

```console
$ cg-schedule post teacher /api/dashboard/schedule examples/schedule-update.json --json
{"body":{"error":"Schedule not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### E-087

After soft-deleting SCH021, its room conflict disappears from /api/v1/schedule/conflicts.

```console
$ cg-schedule conflicts owner --json
{"all_counts_4_or_5":true,"all_dates_in_29d_window":true,"cache":"no-cache, no-store, must-revalidate","conflicts":[{"detail":"Room R02 double-booked on <DATE>: 16:00-17:30 (english) vs 16:30-17:30 (art)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH003","start_time":"16:00","student_ids":["S003","S004"],"subject":"english","teacher_id":"T02","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Tuesday","end_time":"17:30","room_id":"R02","schedule_id":"SCH016","start_time":"16:30","student_ids":["S005"],"subject":"art","teacher_id":"T03","type":"class"},"type":"room"},{"detail":"Student S009 double-booked on <DATE>: 15:30-17:00 (computer science) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R03","schedule_id":"SCH006","start_time":"15:30","student_ids":["S007","S009"],"subject":"computer science","teacher_id":"T03","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"student"},{"detail":"Teacher T01 double-booked on <DATE>: 15:30-17:00 (math) vs 15:30-17:00 (math)","session1":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R01","schedule_id":"SCH001","start_time":"15:30","student_ids":["S001","S002"],"subject":"math","teacher_id":"T01","type":"class"},"session2":{"date":"<DATE_TS>","date_str":"<DATE>","day_of_week":"Monday","end_time":"17:00","room_id":"R02","schedule_id":"SCH010","start_time":"15:30","student_ids":["S006","S009"],"subject":"math","teacher_id":"T01","type":"class"},"type":"teacher"}],"status":200,"type":"application/json"}
```
exit: 0

### E-088

Creating a schedule on today's weekday with inclusive today effective bounds makes it visible in /api/v1/schedule/today.

```console
$ cg-schedule probe-today create --json
{"id":"SCH022","in_today":true,"status":200}
```
exit: 0

### E-089

Soft-deleting that today probe schedule removes it from /api/v1/schedule/today.

```console
$ cg-schedule probe-today delete --json
{"in_today":false,"ok":true,"status":200}
```
exit: 0

### E-090

The existing Go test pins /api/v1/schedule/conflicts end-to-end overlap detection.

```console
$ cg-schedule gotest . TestScheduleConflictsAPI_ReportsOverlap
PASS TestScheduleConflictsAPI_ReportsOverlap
```
exit: 0

### E-091

The existing Go test pins enroll and unenroll access and error paths.

```console
$ cg-schedule gotest . TestS1C_EnrollUnenroll
PASS TestS1C_EnrollUnenroll
```
exit: 0

### E-092

The existing Go test pins room capacity enforcement on enroll.

```console
$ cg-schedule gotest . TestS1C_EnrollCapacity
PASS TestS1C_EnrollCapacity
```
exit: 0

### E-093

The existing Go test pins deleted schedule refusal on enroll and unenroll.

```console
$ cg-schedule gotest . TestS1C_EnrollDeletedSchedule
PASS TestS1C_EnrollDeletedSchedule
```
exit: 0

### E-094

The existing Go test pins teacher schedule save, ownership, and soft-delete.

```console
$ cg-schedule gotest . TestS1C_TeacherScheduleSaveAndDelete
PASS TestS1C_TeacherScheduleSaveAndDelete
```
exit: 0

### E-095

The existing Go test pins schedule delete role and input guards.

```console
$ cg-schedule gotest . TestS1C_ScheduleDeleteGuards
PASS TestS1C_ScheduleDeleteGuards
```
exit: 0

### E-096

The existing Go test pins /api/dashboard/rooms filtering and empty-array JSON.

```console
$ cg-schedule gotest . TestS1C_Rooms
PASS TestS1C_Rooms
```
exit: 0

### E-097

The existing scheduling unit test pins weekly session materialization.

```console
$ cg-schedule gotest ./internal/scheduling TestMaterializeSessions
PASS TestMaterializeSessions
```
exit: 0

### E-098

The existing scheduling unit test pins effective_from and effective_until filtering.

```console
$ cg-schedule gotest ./internal/scheduling TestMaterializeSessionsEffectiveDates
PASS TestMaterializeSessionsEffectiveDates
```
exit: 0

### E-099

The existing scheduling unit test pins room conflict detection.

```console
$ cg-schedule gotest ./internal/scheduling TestDetectConflictsRoom
PASS TestDetectConflictsRoom
```
exit: 0

### E-100

The existing scheduling unit test pins adjacent non-overlapping sessions.

```console
$ cg-schedule gotest ./internal/scheduling TestNoConflicts
PASS TestNoConflicts
```
exit: 0

### E-101

Stop the isolated app.

```console
$ cg-schedule stop
stopped
```
exit: 0

### E-102

After stopping, status reports stopped.

```console
$ cg-schedule status --json
{"running":false}
```
exit: 0
