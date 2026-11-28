# Staff time-off contract (`CONTRACT.md`)

Behaviour of ClassGo's staff time-off routes, the narrow first part of the Classes & Schedule app (app E of `docs/sub-apps.md`): the administrator's list, save and delete (`/api/v1/timeoff`, `/api/v1/timeoff/save`, `/api/v1/timeoff/delete`) and the signed-in user's own list (`/api/dashboard/my-timeoff`). Spec v0.1 (2026-11-28), lifted from the reference on synthetic temporary databases. Nothing here reads a real ClassGo database, data folder, configuration or credential, nothing starts a ClassGo server, and nothing logs in.

## Where this behaviour runs in ClassGo

- The four routes are registered in `internal/handlers/routes_schedule.go`; the handlers are in `internal/handlers/timeoff.go` and the storage in `internal/database/timeoff.go`, on the `timeoff` table of `classgo.db` (schema in `internal/database/migrate.go`: `id` autoincrement, `UNIQUE(user_id, user_type, date, schedule_type)`, `type` checked to be `holiday`, `sick` or `personal`).
- The admin page's Staff section (`templates/admin.html`, "STAFF TIME OFF") lists, adds, edits and deletes teachers' time off through the three admin routes. Its save shows the reply's `error` text as a toast and keeps the dialog open whenever the reply has no `ok: true`, whatever the status; it sends `user_type` `teacher` and, when editing, the record's `id`. No page of ClassGo calls `/api/dashboard/my-timeoff` today.
- The time-off records also feed the teacher timesheet report (`internal/reports/`); that reading is not part of this surface.

## How the routes are driven (the harness and its sessions)

The three admin routes need an administrator's session, and the own list a signed-in user's. A contract cannot get either: the only administrator login is the operating system's password login, which this spec must never use. So this surface drives the routes through a small harness (`harness/main.go`), compiled against the implementation by the `build` step. It is surface tooling, not part of ClassGo.

- It builds ClassGo's real HTTP handler as `main.go` does: a new SQLite file in a new temporary directory, `database.OpenDB`, `database.MigrateDB`, an `App` with a new in-memory session store, `App.RegisterRoutes` on a new `ServeMux`, wrapped in `OutpostSSO` and `AllowPrivateNetwork` (both pass everything through when no outpost block is configured, as here). So every request passes the production route table and middleware (`NoCache`, `RequireAdminAPI`, `RequireAuth`).
- It sends each request in-process (`net/http/httptest`); nothing listens on a port.
- A caller's session is minted directly in the app's session store (`SessionStore.Create`), the way ClassGo's own Go tests mint one (`reqWithSession` in `tracker_test.go`), and sent as the `classgo_session` cookie. No password, login route or credential is involved, and a session lives only as long as one harness run.

The alternative, only cited Go tests plus anonymous refusals over HTTP, was not chosen: the Go tests call the handlers directly and skip the middleware, and the observable replies (status, type, body, the table after) are the behaviour a fix must keep or change. The two time-off tests of ClassGo's own suite are cited as well (T-14, T-15).

## How assertions are judged

- Commands run from this folder. `timeoff` is the launcher the lifecycle's `build` step writes; it runs the verbs under "Commands".
- **State model: independent assertions.** Every `run` and `request` makes its own temporary database, applies ClassGo's schema, and removes it on exit. The steps of one scenario share that database, in order; nothing carries over from one assertion to the next, and the order of assertions does not matter.
- Every output is plain text and compared exactly, as a console block gives it. Standard output and standard error are judged together. There are no placeholders: the harness masks the one value that changes from run to run (rule 9), and no output carries a path, a port or a session token.

## Rules

1. **Admin only.** `/api/v1/timeoff`, `/api/v1/timeoff/save` and `/api/v1/timeoff/delete` answer only a caller whose session has the role `admin`. No session cookie: `401` `{"error":"Authentication required"}`. A cookie that names no session: `401` `{"error":"Session expired"}`. A session of another role (a teacher, student or parent): `403` `{"error":"Admin access required"}`. A refused request writes nothing (T-08, T-09).
2. **The own list needs a session.** `/api/dashboard/my-timeoff` answers any valid session; with no cookie, or one that names no session, it redirects (`302`) to `/login` (T-08). The handler's own `401` (`{"error":"Not authenticated"}`, pinned by T-15's test, which calls the handler directly) is never reached through the route.
3. **Methods.** The list and the own list take `GET` only; save and delete take `POST` only. Any other method is `405` `text/plain` `Method not allowed`, checked after the session rule (T-06, T-07).
4. **Create.** A save whose `id` is missing, `0` or negative creates a record from `user_id`, `user_type`, `date`, `type`, `schedule_type`, `hours` and `notes` and answers `200` `{"id":N,"ok":true}` with the new row id. `created_by` is the caller's entity id, or, when the session has none, its username (T-01). Ids count up from 1 in a fresh database.
5. **Required and allowed values.** `user_id`, `date` and `type` must be non-empty, else `400` `{"error":"user_id, date, and type are required"}`; `type` must be `holiday`, `sick` or `personal` (exact, lower case), else `400` `{"error":"type must be holiday, sick, or personal"}`. Boundary pair: `sick` is accepted, `vacation` is refused. A body that is not a JSON object of the expected field types (for example `{`, or `"id":"1"`) is `400` `{"error":"Invalid request"}`. `date` must be a valid calendar date written `YYYY-MM-DD` (it parses with Go's layout `2006-01-02` and formats back to the same text), else `400` `{"error":"Date must be YYYY-MM-DD"}`, on a create and on an edit, and nothing is written; this is checked after `type`, and an empty `date` is the required-fields refusal above. Boundary pair: `2028-02-29` is accepted, `2027-02-29` is refused, and so are `2026-02-30`, `2026-6-1` and a date followed by a time (T-06, T-19). Nothing else is checked: an unknown `user_id`, any `user_type` and negative `hours` are stored as sent (T-19). `schedule_type` is `""` (all), `office`, `tutoring` or `class` in the admin page, but the route stores any text.
6. **Update by id.** A save with an `id` above 0 sets that record's `date`, `type`, `schedule_type`, `hours` and `notes` and answers `200` `{"id":ID,"ok":true}`; its id, `user_id`, `user_type` and `created_by` stay as they were, whatever the body says (T-01, T-04, T-16, T-18). Further:
   - an `id` that no record has is refused with `404` `{"error":"Time off not found"}` and writes nothing (KI-1 fixed, T-02);
   - a new `date` in an edit moves the record to that date (KI-3 fixed, T-04, T-16); before the fix it was ignored without a word, and the rest of the edit landed on the old date;
   - an update whose new `date` or `schedule_type` makes it equal, on `(user_id, user_type, date, schedule_type)`, to another record is refused with `409` `{"error":"Time off already exists for this date and schedule type"}` and writes nothing (T-05, T-17; a new schedule type was `500` `{"error":"Database error"}` before the fix of KI-2, a new date was ignored before the fix of KI-3). Boundary pair: another person's record on the new date is no collision (T-16), the same person's is (T-17).
7. **One record per person, user type, date and schedule type.** A create for a key that already has a record is refused with `409` `{"error":"Time off already exists for this date and schedule type"}`; the existing record keeps its id, type, hours, notes and creator, and nothing is written (KI-2 fixed, T-03). Boundary pair: the same person and date with schedule type `office` and with `class` are two records (T-05).
8. **Delete.** `{"id":N}` deletes that record and answers `200` `{"ok":true}`; an id that no record has answers the same and deletes nothing; a malformed body is `400` `{"error":"Invalid request"}` (T-01, T-06).
9. **Lists.** The list returns a JSON array of every record (or `[]`), each with `id`, `user_id`, `user_type`, `date`, `type`, `schedule_type`, `hours`, `notes`, `created_by` and `created_at`, ordered by `date` descending, then `user_id`. `user_id`, `user_type`, `from` and `to` filter by equality and by `from <= date <= to` (text comparison); an empty or missing filter is not applied (T-01). The own list applies the caller's session entity id and user type as the two equality filters, plus `from` and `to`: a teacher sees only rows with their id and `user_type` `teacher`, and a caller with no records gets `[]` (T-07). `created_at` is the local time of the insert; the harness prints every such value as `"<datetime>"`.

## Commands

- **`timeoff run SCENARIO`** reads the scenario file (below), checks every line, then runs its steps in order on one fresh temporary database and prints, per step, the lines under "Output rules". It exits 0 once the steps ran, whatever the replies were.
- **`timeoff request CALLER METHOD PATH [BODY]`** is a scenario of one request on a fresh, empty database, with the same checks and output (T-09, T-10).
- **`timeoff gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation and prints exactly `PASS NAME` with exit 0, or `FAIL NAME` with exit 1 (shapeware spec §6). `PKG` is `.` or `./` and a clean relative path (letters, digits, `_` and `-` in each segment; no empty, `.` or `..` segment, no `...` pattern) that resolves inside the implementation; `NAME` is `Test` followed by one or more letters, digits or `_`, so it is never a pattern. Anything else is `FAIL NAME` before go runs. It runs `go test -count=1 -v -run '^NAME$' PKG` in the build's snapshot of the implementation (so a file the tests write never lands in the checkout) and prints `PASS NAME` only when that run exits 0, its log holds exactly one top-level result line, `--- PASS: NAME (`, and no other, and `go.mod` and `go.sum` are unchanged. Boundary pair: `TestS1C_.*` is refused, `TestS1C_MyTimeOff` passes (T-15; the refusals are exercised by `checks/selftest.bsh`, because a `gotest` assertion may only expect `PASS`).
- Any other command line prints `usage: timeoff run SCENARIO | request CALLER METHOD PATH [BODY] | gotest PKG NAME` on standard error with exit 2 (T-13).

## Input: the scenario file

- A UTF-8 text file, one step per line. A line that is empty or white space only, or whose first non-blank character is `#`, is not a step. Leading and trailing blanks of a line are ignored.
- **`rows`** prints the `timeoff` table (Output rules, 5).
- **`CALLER METHOD PATH [BODY]`**, separated by single spaces; `BODY` is the rest of the line, sent as is with `Content-Type: application/json` (no body when absent).
  - `CALLER` is exactly one of: `anon` (no session cookie); `stale` (a cookie that names no session); `admin` (an admin session with username `frontdesk` and no entity id); `admin:ID` (an admin session with entity id `ID`, username `admin-ID`); `teacher:ID`, `student:ID` or `parent:ID` (a session of role `user` with that user type and entity id, username the lower-cased `ID`). `ID` is one or more letters, digits, `_` or `-`. Boundary pair: `admin:T009` is a caller, `superadmin` is refused. No caller can be a superadmin.
  - `METHOD` is one or more upper-case letters.
  - `PATH` is one of the four time-off routes, exactly, optionally followed by `?` and a query string. Boundary pair: `/api/v1/timeoff?user_id=T001` runs; `/api/v1/timeoff/saveX` and `/api/v1/schedule/week` are refused.
- A scenario is checked whole before anything runs: the first bad line prints `error: scenario line N: <reason>` (N counts every line of the file from 1) with exit 1, and no step runs (T-11). A file with no step is `error: scenario has no steps`. A file that cannot be read is `error: read scenario: <reason>` (T-12). `request` reports a bad operand as `error: request: <reason>`.
- A scenario holds no SQL: every record is made through the routes.
- The scenarios of this folder, all synthetic (the ids are made up, as in ClassGo's own tests):

| File | What it does | Used by |
|---|---|---|
| `examples/crud.txt` | two creates (an admin with an entity id, one without), an update by id, the list, two filters, a delete | T-01 |
| `examples/update-missing-id.txt` | a create, then a save with id 999 | T-02 |
| `examples/duplicate.txt` | two creates for the same person, user type, date and schedule type | T-03 |
| `examples/edit-date.txt` | a create, then an edit that changes the date | T-04 |
| `examples/edit-move.txt` | a create, another person's record on a later date, then an edit of the first to that date with every other field changed, by another admin | T-16; `timeoff-edit-moves-date` |
| `examples/edit-date-taken.txt` | two records of one person on two dates, then an edit of the first onto the second's date | T-17; `timeoff-edit-moves-date` |
| `examples/edit-same-date.txt` | a create, then an edit that keeps the date and changes every other field, by another admin | T-18; `timeoff-edit-moves-date` |
| `examples/update-collision.txt` | two records that differ only in schedule type, then an update that would make them equal | T-05 |
| `examples/validation.txt` | each refusal of save and delete, two wrong methods, a delete of an id that no record has, a create with a date that is not a date | T-06 |
| `examples/date-format.txt` | three creates with dates that are not `YYYY-MM-DD` calendar dates, a create on 29 February of a leap year with unchecked other values, two edits of it to malformed dates | T-19; `timeoff-date-format` |
| `examples/my-timeoff.txt` | three records, then the own list of a teacher, with a date filter, of a student, and with the wrong method | T-07 |
| `examples/access.txt` | each kind of refused caller on each route | T-08 |
| `examples/other-route.txt` | a valid step, then a step on a route outside this surface | T-11 |

## Output rules

For each request step, in order:

1. `> CALLER METHOD PATH`, the step as written (without the body).
2. `STATUS TYPE`: the reply's status code and its `Content-Type` without parameters, lower-cased (`-` when absent).
3. For a `3xx` reply, `-> LOCATION` (`-` when absent).
4. For `application/json`, the body on one line: object keys sorted, no spaces, numbers as sent, and every `created_at` value that starts with a date and time (`YYYY-MM-DD HH:MM:SS`, or with `T`) replaced by `"<datetime>"`. For `text/plain`, the body trimmed, when it is not empty. Other bodies (the redirect's HTML) are not printed.

5. For `rows`: `rows: N`, then one line per row of `timeoff` by id, `row ID user_id=... user_type=... date=... type=... schedule_type=... hours=H notes=... created_by=...`, each text value in double quotes with Go escaping (`""` when empty), `NULL` for a NULL, and `hours` as the shortest decimal (`4`, `2.5`, `-3`).

Errors of the harness itself (a scenario or request it refuses, a database it cannot make) print one `error: ...` line on standard error, exit 1, and nothing else.

## Open questions (for the owner)

- **Settled by the fix of KI-1 and KI-2 (story B4).** A save with an unknown id is `404` (the status ClassGo already gives a missing record), a duplicate create is `409`, and an update into a duplicate (T-05) is `409` as well, all in the handlers' error shape (`{"error": "<message>"}`, no `ok` key). The fix chose the messages `Time off not found` and `Time off already exists for this date and schedule type`; the admin page shows them as is, so the owner may still rename them (a spec change of T-02, T-03, T-05 and their lines).
- **An edit of the date (KI-3), settled by the owner on 2026-11-28 (story B4c).** An edit moves the record to the new date. If the new `(user_id, user_type, date, schedule_type)` is another record's, the edit answers `409` with the duplicate save's message, `Time off already exists for this date and schedule type`, and changes nothing. Fixed: `timeoff-edit-moves-date` (`resolves: KI-3`) is verified, and T-04, T-16, T-17 and T-14 carry the fixed output. The admin page shows the `409` message as is, so the owner may still rename it (a spec change of T-03, T-05, T-17 and their lines).
- **The date's form (rule 5), settled by the owner on 2026-11-28 (story B4c).** Create and edit refuse a `date` that is not a valid calendar date written `YYYY-MM-DD` (Go's `time.Parse("2006-01-02", date)` succeeds and formatting the result gives the input back), with `400` `{"error":"Date must be YYYY-MM-DD"}`, and write nothing; an empty `date` keeps the required-fields refusal. Fixed: `timeoff-date-format` is verified, and T-06, T-19 and T-14 carry the fixed output. Before the fix every such date was stored as sent.
- **Unchecked values (rule 5).** Should save refuse a `user_id` that is no teacher, negative `hours`, or a `schedule_type` outside the four the page offers? Recorded as today's behaviour, not as known issues.

## Not covered

- The admin page itself (the Staff section of `templates/admin.html`) is read, not driven: no browser runs here. Its handling of a refused save is described under "Where this behaviour runs".
- The timesheet report's use of time off (`internal/reports/`), the rest of Classes & Schedule (classes, enrolment, schedules, rooms, conflicts): the full Classes & Schedule lift.
- A superadmin session, cloud (outpost SSO) callers and the LAN-only rule: the time-off routes are not LAN-only and treat a superadmin as any admin; no caller of the harness is either.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the harness and launcher built by this folder's lifecycle against the certified commit, on the venue recorded in `SKILL.md`.

### T-01
The happy path: two creates (the creator is the session's entity id, or its username), an update by id, the list in date order, a filter by person and range, an empty range, a delete (rules 4, 6, 8, 9).
```console
$ timeoff run examples/crud.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin POST /api/v1/timeoff/save
200 application/json
{"id":2,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
rows: 2
row 1 user_id="T001" user_type="teacher" date="2026-06-10" type="personal" schedule_type="" hours=2 notes="changed" created_by="T009"
row 2 user_id="T002" user_type="teacher" date="2026-06-12" type="personal" schedule_type="office" hours=0 notes="" created_by="frontdesk"
> admin:T009 GET /api/v1/timeoff
200 application/json
[{"created_at":"<datetime>","created_by":"frontdesk","date":"2026-06-12","hours":0,"id":2,"notes":"","schedule_type":"office","type":"personal","user_id":"T002","user_type":"teacher"},{"created_at":"<datetime>","created_by":"T009","date":"2026-06-10","hours":2,"id":1,"notes":"changed","schedule_type":"","type":"personal","user_id":"T001","user_type":"teacher"}]
> admin:T009 GET /api/v1/timeoff?user_id=T001&user_type=teacher&from=2026-06-01&to=2026-06-10
200 application/json
[{"created_at":"<datetime>","created_by":"T009","date":"2026-06-10","hours":2,"id":1,"notes":"changed","schedule_type":"","type":"personal","user_id":"T001","user_type":"teacher"}]
> admin:T009 GET /api/v1/timeoff?from=2027-01-01&to=2027-12-31
200 application/json
[]
> admin:T009 POST /api/v1/timeoff/delete
200 application/json
{"ok":true}
rows: 1
row 2 user_id="T002" user_type="teacher" date="2026-06-12" type="personal" schedule_type="office" hours=0 notes="" created_by="frontdesk"
```
exit: 0

### T-02
KI-1, fixed: a save with an id that no record has is refused with 404 and writes nothing; the existing record is unchanged (rule 6).
```console
$ timeoff run examples/update-missing-id.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
404 application/json
{"error":"Time off not found"}
rows: 1
row 1 user_id="T001" user_type="teacher" date="2026-06-10" type="sick" schedule_type="" hours=0 notes="flu" created_by="T009"
```
exit: 0

### T-03
KI-2, fixed: a second create for the same person, user type, date and schedule type is refused with 409; the record with id 1 keeps its type, hours, notes and creator, and no row is added (rule 7).
```console
$ timeoff run examples/duplicate.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin POST /api/v1/timeoff/save
409 application/json
{"error":"Time off already exists for this date and schedule type"}
rows: 1
row 1 user_id="T002" user_type="teacher" date="2026-06-12" type="personal" schedule_type="" hours=3 notes="dentist" created_by="T009"
```
exit: 0

### T-04
KI-3, fixed: an edit that changes the date moves the record to the new date; it keeps its id, person, user type and creator (rule 6).
```console
$ timeoff run examples/edit-date.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
rows: 1
row 1 user_id="T001" user_type="teacher" date="2026-07-01" type="sick" schedule_type="" hours=0 notes="" created_by="T009"
```
exit: 0

### T-05
Two records that differ only in schedule type are both kept; an update that would make them equal is refused with 409 and writes nothing (rules 6, 7).
```console
$ timeoff run examples/update-collision.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":2,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
409 application/json
{"error":"Time off already exists for this date and schedule type"}
rows: 2
row 1 user_id="T001" user_type="teacher" date="2026-06-10" type="sick" schedule_type="office" hours=0 notes="" created_by="T009"
row 2 user_id="T001" user_type="teacher" date="2026-06-10" type="sick" schedule_type="class" hours=0 notes="" created_by="T009"
```
exit: 0

### T-06
Each refusal of save and delete, the wrong methods, a delete of an id that no record has, and a create whose `date` is `not-a-date`, refused since the date check (it was stored as sent, with its unknown user, user type `martian` and hours `-3`); nothing is written (rules 3, 5, 8).
```console
$ timeoff run examples/validation.txt
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"user_id, date, and type are required"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"user_id, date, and type are required"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"user_id, date, and type are required"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"type must be holiday, sick, or personal"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Invalid request"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Invalid request"}
> admin:T009 GET /api/v1/timeoff/save
405 text/plain
Method not allowed
> admin:T009 POST /api/v1/timeoff
405 text/plain
Method not allowed
> admin:T009 POST /api/v1/timeoff/delete
400 application/json
{"error":"Invalid request"}
> admin:T009 POST /api/v1/timeoff/delete
200 application/json
{"ok":true}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
rows: 0
```
exit: 0

### T-07
The own list holds only the caller's rows, by entity id and user type; the date filter applies; a caller with none gets `[]`; only GET (rules 3, 9).
```console
$ timeoff run examples/my-timeoff.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":2,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":3,"ok":true}
> teacher:T001 GET /api/dashboard/my-timeoff
200 application/json
[{"created_at":"<datetime>","created_by":"T009","date":"2026-06-10","hours":4,"id":1,"notes":"mine","schedule_type":"","type":"sick","user_id":"T001","user_type":"teacher"}]
> teacher:T001 GET /api/dashboard/my-timeoff?from=2027-01-01&to=2027-12-31
200 application/json
[]
> student:S001 GET /api/dashboard/my-timeoff
200 application/json
[]
> teacher:T001 POST /api/dashboard/my-timeoff
405 text/plain
Method not allowed
```
exit: 0

### T-08
Every refused caller, on every route: no session, an unknown session, a non-admin session; the own list redirects to the login page; nothing was written (rules 1, 2).
```console
$ timeoff run examples/access.txt
> anon GET /api/v1/timeoff
401 application/json
{"error":"Authentication required"}
> stale GET /api/v1/timeoff
401 application/json
{"error":"Session expired"}
> teacher:T001 GET /api/v1/timeoff
403 application/json
{"error":"Admin access required"}
> anon POST /api/v1/timeoff/save
401 application/json
{"error":"Authentication required"}
> teacher:T001 POST /api/v1/timeoff/save
403 application/json
{"error":"Admin access required"}
> parent:P001 POST /api/v1/timeoff/delete
403 application/json
{"error":"Admin access required"}
> anon GET /api/dashboard/my-timeoff
302 text/html
-> /login
> stale GET /api/dashboard/my-timeoff
302 text/html
-> /login
rows: 0
```
exit: 0

### T-09
The one-request form: a delete with no session is refused (rule 1).
```console
$ timeoff request anon POST /api/v1/timeoff/delete '{"id":1}'
> anon POST /api/v1/timeoff/delete
401 application/json
{"error":"Authentication required"}
```
exit: 0

### T-10
The one-request form on a fresh database: the list is empty (rule 9).
```console
$ timeoff request admin:T009 GET /api/v1/timeoff
> admin:T009 GET /api/v1/timeoff
200 application/json
[]
```
exit: 0

### T-11
A scenario with a step outside the four routes is refused before its first step runs.
```console
$ timeoff run examples/other-route.txt
error: scenario line 3: /api/v1/schedule/week is not a time-off route
```
exit: 1

### T-12
A scenario that does not exist is refused.
```console
$ timeoff run examples/no-such-file.txt
error: read scenario: open examples/no-such-file.txt: no such file or directory
```
exit: 1

### T-13
No verb prints the usage.
```console
$ timeoff
usage: timeoff run SCENARIO | request CALLER METHOD PATH [BODY] | gotest PKG NAME
```
exit: 2

### T-14
ClassGo's own time-off test, flipped with the fix of KI-1 and KI-2 and extended with the fix of KI-3: it expects `404` with an error for an update of id 999999 and nothing written, `409` with an error for a duplicate create, the existing row keeping its id, type, notes and creator, `409` with the duplicate message for an edit onto a taken date, the row unchanged, an edit to a free date moving the same row (same id, no row added, the old date empty, user and creator kept), and `400` `Date must be YYYY-MM-DD` for a create or an edit with a date that is not a `YYYY-MM-DD` calendar date, nothing written.
```console
$ timeoff gotest . TestS1C_TimeOffListSaveDelete
PASS TestS1C_TimeOffListSaveDelete
```
exit: 0

### T-15
ClassGo's own test of the own list: scoped to the caller's id and user type, date-filtered, `[]` when empty (the handler, called directly, also answers 401 to no session and 405 to POST).
```console
$ timeoff gotest . TestS1C_MyTimeOff
PASS TestS1C_MyTimeOff
```
exit: 0

### T-16
KI-3, fixed: an edit of id 1 to a date on which another person has a record, with every other field changed, by another admin, moves record 1 to that date with the type, schedule type, hours and notes as sent; its id, person, user type and creator stay, and record 2 is untouched (rule 6).
```console
$ timeoff run examples/edit-move.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":2,"ok":true}
> admin POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
rows: 2
row 1 user_id="T001" user_type="teacher" date="2026-07-01" type="personal" schedule_type="office" hours=2 notes="moved" created_by="T009"
row 2 user_id="T002" user_type="teacher" date="2026-07-01" type="holiday" schedule_type="" hours=0 notes="" created_by="T009"
```
exit: 0

### T-17
KI-3, fixed: an edit of id 1 onto the date of the same person's record 2 (same user type and schedule type) is refused with 409 and the duplicate save's message; both records are unchanged (rules 6, 7).
```console
$ timeoff run examples/edit-date-taken.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":2,"ok":true}
> admin POST /api/v1/timeoff/save
409 application/json
{"error":"Time off already exists for this date and schedule type"}
rows: 2
row 1 user_id="T001" user_type="teacher" date="2026-06-10" type="sick" schedule_type="" hours=4 notes="flu" created_by="T009"
row 2 user_id="T001" user_type="teacher" date="2026-07-01" type="holiday" schedule_type="" hours=0 notes="trip" created_by="T009"
```
exit: 0

### T-18
An edit that keeps the date updates the record in place: the type, schedule type, hours and notes as sent; its person, user type, date and creator stay (rule 6).
```console
$ timeoff run examples/edit-same-date.txt
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
rows: 1
row 1 user_id="T001" user_type="teacher" date="2026-06-10" type="personal" schedule_type="class" hours=1.5 notes="changed" created_by="T009"
```
exit: 0

### T-19
A date that is not a valid calendar date written `YYYY-MM-DD` is refused with 400 on a create (`2026-02-30`, `2026-6-1`, a date with a time) and on an edit (`2027-02-29`, `2028-3-01`), and nothing is written; `2028-02-29` is accepted, with the other values unchecked (rule 5).
```console
$ timeoff run examples/date-format.txt
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
> admin:T009 POST /api/v1/timeoff/save
200 application/json
{"id":1,"ok":true}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
> admin:T009 POST /api/v1/timeoff/save
400 application/json
{"error":"Date must be YYYY-MM-DD"}
rows: 1
row 1 user_id="NOBODY" user_type="martian" date="2028-02-29" type="holiday" schedule_type="" hours=-3 notes="" created_by="T009"
```
exit: 0
