# Tasks (tracker) contract

Observed on the ClassGo Tasks routes (app D in [docs/sub-apps.md](../../docs/sub-apps.md),
15 routes registered in `internal/handlers/routes_tasks.go`). Checkout sign-off
(`/api/tracker/due`, `/api/tracker/respond`, `/api/tracker/late-signoff`) is
covered by [checkin](../checkin/CONTRACT.md), and profile-save task
auto-assignment (`AutoAssignProfileTasks`) belongs to People & Profiles.

## How assertions are judged

- **State model**: execute the assertions in order against one synthetic state
  folder and one isolated server process. Each test, certification or mutation
  run starts with a fresh `HOME` and `TMPDIR`. No HTTP client follows redirects.
- **Placeholders and open markers**: `{PORT}` binds on the first `serve` output
  (T-002) and matches the second `serve` call while running (T-003). After
  stopping and restarting on a new ephemeral port (T-160), the plain-text open
  marker `...` matches the new port.
- **Output envelope and closed versus open comparison**:
  - Every command carrying `--json` emits one compact JSON value on `stdout`
    with sorted keys and is compared structurally. Every JSON object in this
    contract is **closed** (exact key set, no extra keys) so role, scope and
    audit fields are fully pinned.
  - Commands without `--json` (`serve`, `stop`, `gotest`) emit plain text;
    the judge compares trimmed `stdout` followed by `stderr`.
  - HTTP responses returned by `request` and `gates` use a closed envelope of
    `status`, `type` (`Content-Type`), `cache` (`Cache-Control`), `location`
    (`Location`) and, when the media type is `application/json` or `text/plain`,
    `body`.
- **Dynamic value masking**:
  - Non-empty timestamp strings matching `^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}Z?$`
    under keys `created_at`, `updated_at`, `completed_at`, `deleted_at` and
    `responded_at` are masked as `"<TIMESTAMP>"`; empty strings stay `""`.
  - `response_date` equal to the run's UTC calendar date (`YYYY-MM-DD`) is
    masked as `"<TODAY>"`; fixed fixture dates (`2026-04-13` through `2026-04-17`)
    remain literal.
  - The host process owner's OS username under keys `deleted_by`, `completed_by`,
    `responded_by`, `created_by`, `username` and `display_name` is masked as
    `"<OWNER>"`. Synthetic `@<hex>.invalid` addresses are masked as
    `"<ROLE_EMAIL>"`.
- **Errors**: launcher usage, state or connection errors write `error: <reason>`
  to `stderr` and exit `1`. HTTP `3xx`, `4xx` and `5xx` responses from the
  running server are data: the launcher prints their HTTP summary on `stdout`
  and exits `0`.

## Shared flag

- `--json`: supported on `status`, `gates`, `request`, `item` and `responses`.
  Formats the command's result as a single-line closed JSON value on `stdout`.

## Fixture and actors

Starting from a copy of `data/csv.example`, the launcher appends teacher `T05`
([scripts/seed/teachers.csv](scripts/seed/teachers.csv)) and schedule `SCH090`
assigning `S001` to `T05` ([scripts/seed/schedules.csv](scripts/seed/schedules.csv)),
assigns disposable `@<hex>.invalid` addresses, and on first start executes
[scripts/seed/state.sql](scripts/seed/state.sql): six `task_items` rows (center
items `1` and `2`, class item `3` on `SCH001`, personal items `4` for `S001` and
`5` for `S002`, and unassigned personal library template `6` owned by `T01`)
plus five historical `tracker_responses` rows across `2026-04-13`..`2026-04-16`.

| Launcher role | Session presented to ClassGo |
|---|---|
| `anonymous` | Direct LAN request with no session cookie |
| `forwarded` | Cloud-tunnel header `X-Forwarded-Prefix: /fixture/tasks` with no identity |
| `stale` | Direct LAN request with unknown cookie `classgo_session=0000...` |
| `owner` | LAN superadmin session from `/admin/api/login` (`e2efake` sandbox password) |
| `owner-cloud` | The `owner` cookie sent with `X-Forwarded-Prefix: /fixture/tasks` |
| `admin` | Signed Outpost SSO identity for configured plain admin `cloud-admin` (`role: admin`) |
| `cloud-super` | Signed Outpost SSO identity for a configured `superadmin` email absent from the roster |
| `cloud-s001` | Signed Outpost SSO identity for roster student `S001` |
| `s001`, `s002` | LAN student sessions (`S001` Alice Wang, `S002` Bob Wang) via `/api/login` |
| `p001`, `p005` | LAN parent sessions (`P001` Wei Wang -> `S001, S002`; `P005` Robert Miller -> active `S006`, inactive `S011`) |
| `t01`, `t02`, `t04`, `t05` | LAN teacher sessions (`T01` -> 7 students; `T02` -> 6 students; `T04` -> 0 students; `T05` -> `S001`) |

## Worked input examples

Every JSON input format in [examples/](examples/) is exercised by an assertion:

| File | Payload format | Exercised by |
|---|---|---|
| [examples/center-item.json](examples/center-item.json) | `POST /api/v1/tracker/items` center library item with `criteria` JSON string, date window, `requires_signoff` and `active` | T-060 |
| [examples/personal-item.json](examples/personal-item.json) | `POST /api/tracker/student-items` new student-assigned personal item (`id` omitted -> `0`) | T-087 |
| [examples/bulk-assign.json](examples/bulk-assign.json) | `POST /api/dashboard/bulk-assign` class schedule fan-out with `requires_signoff: false` | T-114 |
| [examples/assign-library.json](examples/assign-library.json) | `POST /api/dashboard/assign-library-item` copying an unassigned template onto `student_ids` | T-121, T-122 |
| [examples/override-done.json](examples/override-done.json) | `POST /api/v1/tracker/override` setting a student task `done` with an audit note | T-144 |

## Route and state rules

| Route | Gate | Methods | Current behavior |
|---|---|---|---|
| `/api/tracker/student-items` | Handler session check (`401` JSON) | `GET`, `POST` | Read or save `scope=3` personal items; `canAccessStudent` on read/insert; owner-or-admin on update; negative `id` refused (`400`). |
| `/api/tracker/student-items/delete` | Handler session check (`401` JSON) | `POST` | Soft-deletes live `scope=3` items only: admin any personal item, non-admin own items (`403` otherwise, `404` if missing/deleted/non-personal). |
| `/api/tracker/complete` | Handler session check (`401` JSON) | `POST` | Marks a live student-assigned item complete or uncompleted (`canAccessStudent`), writing or removing dashboard `tracker_responses` (`attendance_id=0`). |
| `/api/dashboard/all-tasks` | `RequireAuth` (`302 /login`) | `GET` | Returns `due_items`, `student_items` and `global_items` for the target student, or `[]` when no student resolves. |
| `/api/dashboard/teacher-items` | `RequireAuth` (`302 /login`) | `GET` | Lists live items with `created_by = sess.EntityID` and `owner_type = sess.UserType`, resolving `student_name`. |
| `/api/dashboard/progress` | `RequireAuth` (`302 /login`) | `GET` | Computes expected-vs-done `ProgressStats` over `start_date`..`end_date` for `todo` items in `scope=1` and `scope=3`. |
| `/api/dashboard/bulk-assign` | `RequireAuth` (`302 /login`) + teacher/admin check | `POST` | Creates `scope=3` personal items across `student_ids` or `schedule_id` (`403` for students and parents). |
| `/api/dashboard/assign-library-item` | `RequireAuth` (`302 /login`) + owner/admin check | `POST` | Copies a live `scope=3` item to `student_ids` and retires the source if and only if its `student_id` is empty. |
| `/api/v1/tracker/items` | `RequireAdminAPI` (`401`/`403` JSON) | `GET`, `POST` | Lists (`include_deleted=1` optional) and creates/updates `scope=1` center items. |
| `/api/v1/tracker/items/delete` | `RequireSuperAdminAPI` (LAN-only, `404` cloud) | `POST` | Soft-deletes `scope=1` center items only; every cloud-tunnel request gets `404` text regardless of session. |
| `/api/v1/tracker/field-values` | `RequireAdminAPI` (`401`/`403` JSON) | `GET` | Distinct non-empty values on active non-deleted students for `field` in the four-column allowlist. |
| `/api/v1/tracker/responses` | `RequireAdminAPI` (`401`/`403` JSON) | `GET` | Lists `tracker_responses` for required `student_id` on `date` (defaults to today). |
| `/api/v1/tracker/override` | `RequireAdminAPI` (`401`/`403` JSON) | `POST` | Flips `task_items.completed` and upserts today's `tracker_responses` row in place (`done` or `not_done`). |
| `/api/v1/admin/user-tasks` | `RequireAdminAPI` (`401`/`403` JSON) | `GET` | Admin drill-down across `student`, `parent` or `teacher` with `latest_responses` date-window overlay. |
| `/api/v1/admin/progress-summary` | `RequireAdminAPI` (`401`/`403` JSON) | `GET` | Cached `ProgressStats` across all non-deleted students sorted by `student_name`, with `refresh=true` reset. |

### Decision rules and boundary pairs

1. **Middleware and gate tiers**:
   - All 15 routes emit `Cache-Control: no-cache, no-store, must-revalidate`.
   - Personal routes (`/api/tracker/student-items`, `/api/tracker/student-items/delete`, `/api/tracker/complete`) check sessions in the handler (`401` JSON when anonymous, T-004, T-006). On `/api/tracker/complete`, JSON decoding runs before session lookup: `{` as `anonymous` returns `400` `{"error":"Invalid request"}` (T-005), while `{}` as `anonymous` returns `401` `{"error":"Not authenticated"}` (T-004).
   - Dashboard routes use `RequireAuth`: missing or unknown cookies return `302` to `/login` (`text/html; charset=utf-8` on `GET`, empty `Content-Type` on `POST`, T-007, T-008).
   - Admin API routes use `RequireAdminAPI`: no cookie returns `401` `{"error":"Authentication required"}` (T-009), an unknown cookie returns `401` `{"error":"Session expired"}` (T-010), a `role: user` session returns `403` `{"error":"Admin access required"}` (T-011), and both LAN `owner` and cloud SSO `admin` succeed (T-027, T-028). A signed `superadmin` email absent from the roster is rejected by Outpost SSO with `403` HTML (T-018).
   - `/api/v1/tracker/items/delete` uses `RequireSuperAdminAPI`: any request carrying `X-Forwarded-Prefix` answers `404` `404 page not found`, including `forwarded` (T-015), signed cloud `admin` (T-016), and the LAN `owner` cookie forwarded through the tunnel (`owner-cloud`, T-017). On the LAN, no cookie -> `401` (T-012), unknown cookie -> `401` (T-013), non-admin -> `403` `{"error":"Superadmin access required"}` (T-014), plain LAN admin -> `403` (`TestTrackerItemDeleteIsLANOnly`, T-151), and LAN `owner` -> `200` (T-068).

2. **Student access rule (`canAccessStudent`)**:
   - Evaluated on `GET` and insert `POST` of `/api/tracker/student-items` and on `POST /api/tracker/complete`.
   - Access holds if and only if: (a) `sess.Role == "admin"`; (b) `sess.UserType == "student"` and `student_id` equals `sess.EntityID` ignoring ASCII case; (c) `sess.UserType == "parent"` and `student_id` matches (ignoring case) a `students` row with `parent_id = sess.EntityID`, `active = 1` and `deleted = 0`; or (d) `sess.UserType == "teacher"` and `student_id` matches (ignoring case) a `;`- or `,`-delimited entry of `student_ids` on a `schedules` row with `teacher_id = sess.EntityID` and `deleted = 0`.
   - Boundary pairs: `s001` reading `S001` is accepted (T-073) and `S002` is refused with `403` (T-074); `p005` reading active child `S006` is accepted (T-077) and inactive child `S011` (`active = 0`) is refused with `403` (T-078); `p001` reading child `S002` is accepted (T-075) and non-child `S003` is refused with `403` (T-076); `t01` reading scheduled student `S001` is accepted (T-079) and unscheduled student `S004` is refused with `403` (T-080).

3. **Personal item save ID, ownership and scope isolation (`POST /api/tracker/student-items`)**:
   - `name` must be non-empty (`400` `{"error":"name is required"}`, T-083).
   - `id` is an integer: `id == 0` (or omitted) takes the insert branch, `id > 0` takes the update branch, and `id < 0` is refused before any write with `400` `{"error":"Invalid id"}`. Boundary pair: `id: 0` (omitted) inserts item `9` (T-087), while `id: -1` is refused with `400` (T-084; `TestStudentTrackerItemsRejectsNonPositiveID`, T-154).
   - On insert (`id == 0`): `active` is set to `true`; `priority` defaults to `"medium"` and `recurrence` to `"none"`. When `type` is empty, `requires_signoff: true` maps to `"todo"` and omitted/`false` maps to `"task"`, except callers with `user_type` in `{"student", "parent"}` always get `type = "task"` and `student` callers always get `student_id = sess.EntityID` (T-088..T-091). Ownership (`created_by`, `owner_type`) is always server-assigned (`"admin"/"admin"` for admins, `sess.EntityID/sess.UserType` otherwise).
   - On update (`id > 0`): `UpdateStudentTrackerItem` filters `WHERE id = ? AND scope = 3 AND deleted = 0` (plus `AND created_by = ?` when non-admin). Center-scoped (`scope = 1`) and deleted items are never modified: a non-admin receives `403` `{"error":"Only the owner can edit this item"}` (T-092, T-094) and an admin receives `404` `{"error":"Item not found"}` on a center item (T-093), while updating any live personal item preserves its original `created_by` (T-096, T-097).

4. **Personal deletion vs superadmin center deletion**:
   - `POST /api/tracker/student-items/delete` runs `DeleteStudentTrackerItem` (`WHERE id = ? AND deleted = 0 AND scope = 3` plus `AND created_by = ?` for non-admins). A live `scope = 3` item owned by another user answers `403` `{"error":"Only the owner can delete this item"}` (T-103); a missing, already-deleted or `scope = 1` center item answers `404` `{"error":"Item not found"}` even for an admin (T-101, T-106).
   - `POST /api/v1/tracker/items/delete` runs `DeleteTrackerItem` (`WHERE id = ? AND deleted = 0 AND scope = 1`). Passing a `scope = 3` personal item ID answers `200` `{"ok":true}` and leaves the personal item untouched (`deleted = false`, T-066, T-067); passing a live `scope = 1` ID sets `deleted = 1`, `deleted_at` and `deleted_by` (T-068, T-069).

5. **Library template assignment and retirement (`POST /api/dashboard/assign-library-item`)**:
   - Requires `item_id != 0` and non-empty `student_ids` (`400` `{"error":"item_id and student_ids are required"}`, T-119).
   - Reads the source with `WHERE id = ? AND deleted = 0 AND scope = 3`: a `scope = 1` center item answers `404` `{"error":"Item not found"}` even for an admin (T-120). Non-admins may assign only items with `created_by == sess.EntityID` (`403` `{"error":"Only the owner can assign this item"}`, T-121).
   - Retirement (`RetireLibraryItem`) soft-deletes the source if and only if `COALESCE(student_id, '') = ''`. Boundary pair: unassigned personal template `6` (`student_id = ""`) is retired on assignment (T-122, T-123), whereas assigned personal item `4` (`student_id = "S001"`) is copied without retiring item `4` (T-125, T-126).

6. **Bulk assignment (`POST /api/dashboard/bulk-assign`)**:
   - Requires non-empty `name` (`400` `{"error":"Name is required"}`, T-110).
   - Permitted if and only if `sess.UserType == "teacher"`, `sess.UserType == "admin"`, or `sess.Role == "admin"`; `student` and `parent` callers receive `403` `{"error":"Only teachers and admins can bulk-assign"}` (T-111, T-112).
   - Resolves target students from `student_ids` when non-empty, else from `schedules.student_ids` for `schedule_id`; an empty result returns `400` `{"error":"No students specified"}` (T-113).
   - Defaults `priority` to `"medium"`, `recurrence` to `"none"`, and `type` to `"todo"` unless `requires_signoff` is explicitly `false` (`"task"`, T-114..T-117).

7. **Task completion and undo (`POST /api/tracker/complete`)**:
   - Target item must exist with `deleted = 0` (`404` `{"error":"Item not found"}`, T-127) and have non-empty `student_id` (`400` `{"error":"Item is not assigned to a student"}` for `scope = 1` center item `1` and `scope = 2` class item `3`, T-128, T-129), and `canAccessStudent(sess, target.StudentID)` must hold (`403`, T-130, T-131).
   - `complete: true` sets `completed = 1`, `completed_at`, `completed_by = sess.EntityID` and inserts a `tracker_responses` row with `status = 'done'` and `attendance_id = 0` (T-132..T-134).
   - `complete: false` clears `completed`, `completed_at`, `completed_by` and deletes from `tracker_responses` only rows matching `item_id`, `item_type`, `student_id`, `status = 'done'` and `attendance_id = 0`, preserving checkout responses with `attendance_id > 0` (T-136..T-138; `TestTrackerCompleteScope`, T-155).

8. **Center library items (`GET` and `POST /api/v1/tracker/items`)**:
   - `GET` returns `scope = 1` rows ordered by `priority = 'high' DESC, priority = 'medium' DESC, id` (T-054). Soft-deleted rows are included if and only if query parameter `include_deleted` equals `"1"`. Boundary pair: `include_deleted=1` includes deleted item `8` (T-071) while `include_deleted=true` omits it (T-070).
   - `POST` requires non-empty `name` (`400` `{"error":"Name is required"}`, T-056). Defaults: `priority = "medium"`, `recurrence = "daily"`, `created_by = "admin"`, `type = "todo"` unless `type` is set or `requires_signoff` is `false` (`"task"`), and `active` takes the JSON boolean (`false` when omitted, T-061, T-062). Negative IDs currently return `500` and unknown positive IDs return `200` without writing (KI-6, T-057..T-059).

9. **Field values allowlist (`GET /api/v1/tracker/field-values`)**:
   - Query parameter `field` must be an exact case-sensitive match in `{"grade", "birthplace", "school", "first_language"}`; any other value returns `400` `{"error":"Invalid field"}`. Boundary pair: `first_language` is accepted (T-030) while `email` and `GRADE` are refused with `400` (T-031, T-032).
   - Queries `active = 1 AND deleted = 0` students ordered ascending, excluding inactive student `S011` (`grade = "10"`, T-027).

10. **Admin override (`POST /api/v1/tracker/override`) and responses (`GET /api/v1/tracker/responses`)**:
    - Override requires `task_id != 0` (`400` `{"error":"task_id is required"}`, T-140) and `status` in exact lowercase set `{"done", "not_done"}`. Boundary pair: `not_done` is accepted (T-147) while `DONE` is refused with `400` `{"error":"status must be 'done' or 'not_done'"}` (T-141). Missing or unassigned `task_id` values currently return `500` (KI-7, T-142, T-143).
    - Valid overrides update `task_items.completed`/`completed_by` and upsert a single `tracker_responses` row for today (`attendance_id = 0`, `responded_by = adminID`), updating in place on a second flip the same day without creating a duplicate row (T-144..T-149).
    - `/api/v1/tracker/responses` requires non-empty `student_id` (`400`, T-033), defaults `date` to today when omitted (T-135), and returns rows ordered by `id` (T-034, T-035).

11. **Dashboard views, user-task drill-down and progress summaries**:
    - `/api/dashboard/all-tasks` resolves `student_id` from the query, else `sess.EntityID` for a student or first active child for a parent, else returns `[]` (T-036..T-041). `GetAllTasksForStudent` includes `scope = 2` class items if and only if the student is enrolled in the non-deleted schedule: `S002` (in `SCH001`) receives item `3` (T-039) while `S003` (not in `SCH001`) does not (T-040).
    - `/api/v1/admin/user-tasks` requires `user_id` (`400`, T-049) and `user_type` in `{"", "student", "parent", "teacher"}` (`""` defaults to `"student"`). Boundary pair: `teacher` is accepted (T-053) while `admin` is refused with `400` (T-050). `start_date` and `end_date` bound `latest_responses` by `COALESCE(due_date, response_date)` (T-051, T-052).
    - `/api/dashboard/progress` and `/api/v1/admin/progress-summary` require `YYYY-MM-DD` date strings when supplied; boundary pair: `2026-04-13` succeeds (T-042) while `2026/04/13` returns `500` `{"error":"Database error"}` (T-047). Expected counts include only `active = 1, deleted = 0, type = 'todo'` items in `scope = 1` and `scope = 3`. `/api/v1/admin/progress-summary` sorts by `student_name`, currently includes `active = 0` students `S011` and `S012` (KI-8, T-048), and clears its cache when `refresh` equals `"true"` (T-150).

## Commands

- `cg-tasks status --json`: report `{"running":false}` or `{"running":true,"url":"http://localhost:<PORT>/"}`.
- `cg-tasks serve`: start the isolated sandbox server on a random loopback port, seed on first boot, and print `http://localhost:<PORT>/`.
- `cg-tasks stop`: stop the sandbox server while retaining the SQLite database and state folder; print `stopped`.
- `cg-tasks gates ROLE SECTION --json`: send every route check in `SECTION` (`personal`, `dashboard`, `admin` or `superadmin`) as `ROLE` and emit a closed JSON map keyed by `"METHOD PATH"`.
- `cg-tasks request ROLE METHOD PATH [BODY] --json`: send one HTTP request as `ROLE`. `BODY` is literal JSON or `@examples/<name>.json` read from `examples/`.
- `cg-tasks item ID --json`: read `task_items` row `ID` from the synthetic SQLite database (`null` when absent).
- `cg-tasks responses STUDENT_ID ITEM_ID --json`: read `tracker_responses` rows for `(STUDENT_ID, ITEM_ID)` ordered by `id`.
- `cg-tasks gotest PACKAGE TEST`: run one precompiled Go test (`^TEST$`) from `.` or `./internal/database` in an isolated scratch directory and print `PASS <TEST>`.

## Assertions from real runs

### T-001

A fresh venue has no running app.

```console
$ cg-tasks status --json
{"running":false}
```
exit: 0

### T-002

Start on a random loopback port and authenticate the sandbox owner.

```console
$ cg-tasks serve
http://localhost:{PORT}/
```
exit: 0

### T-003

Serving again while running returns the same bound URL.

```console
$ cg-tasks serve
http://localhost:{PORT}/
```
exit: 0

### T-004

Anonymous LAN callers receive 401 JSON on every personal tracker route; complete decodes JSON before checking the session.

```console
$ cg-tasks gates anonymous personal --json
{"GET /api/tracker/student-items?student_id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/complete":{"body":{"error":"Not authenticated"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/student-items":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/student-items/delete":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-005

Anonymous callers with malformed JSON on complete receive 400 Invalid request before the session check.

```console
$ cg-tasks request anonymous POST /api/tracker/complete '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-006

Forwarded anonymous callers receive the same 401 JSON on personal tracker routes.

```console
$ cg-tasks gates forwarded personal --json
{"GET /api/tracker/student-items?student_id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/complete":{"body":{"error":"Not authenticated"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/student-items":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/tracker/student-items/delete":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-007

Anonymous callers are redirected to /login on all five dashboard task routes.

```console
$ cg-tasks gates anonymous dashboard --json
{"GET /api/dashboard/all-tasks":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"GET /api/dashboard/progress":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"GET /api/dashboard/teacher-items":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"POST /api/dashboard/assign-library-item":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"POST /api/dashboard/bulk-assign":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""}}
```
exit: 0

### T-008

Callers carrying an unknown or expired session cookie are redirected to /login on dashboard task routes.

```console
$ cg-tasks gates stale dashboard --json
{"GET /api/dashboard/all-tasks":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"GET /api/dashboard/progress":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"GET /api/dashboard/teacher-items":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"POST /api/dashboard/assign-library-item":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""},"POST /api/dashboard/bulk-assign":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":""}}
```
exit: 0

### T-009

Anonymous callers receive 401 Authentication required on all seven admin tracker routes.

```console
$ cg-tasks gates anonymous admin --json
{"GET /api/v1/admin/progress-summary":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/admin/user-tasks?user_id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/field-values?field=grade":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/items":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/responses?student_id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/tracker/items":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/tracker/override":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-010

Callers with an expired session cookie receive 401 Session expired on admin tracker routes.

```console
$ cg-tasks gates stale admin --json
{"GET /api/v1/admin/progress-summary":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/admin/user-tasks?user_id=S001":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/field-values?field=grade":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/items":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/v1/tracker/responses?student_id=S001":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/tracker/items":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/tracker/override":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-011

Non-admin roster sessions receive 403 Admin access required on admin tracker routes.

```console
$ cg-tasks gates s001 admin --json
{"GET /api/v1/admin/progress-summary":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/v1/admin/user-tasks?user_id=S001":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/v1/tracker/field-values?field=grade":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/v1/tracker/items":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/v1/tracker/responses?student_id=S001":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"POST /api/v1/tracker/items":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"POST /api/v1/tracker/override":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### T-012

Anonymous LAN callers receive 401 Authentication required on the superadmin delete route.

```console
$ cg-tasks gates anonymous superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-013

Expired session cookies on the LAN receive 401 Session expired on the superadmin delete route.

```console
$ cg-tasks gates stale superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":{"error":"Session expired"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### T-014

Non-admin roster sessions on the LAN receive 403 Superadmin access required on the superadmin delete route.

```console
$ cg-tasks gates s001 superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":{"error":"Superadmin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### T-015

Unsigned cloud-tunnel requests receive 404 on the superadmin delete route.

```console
$ cg-tasks gates forwarded superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}}
```
exit: 0

### T-016

Signed cloud plain-admin requests receive 404 on the superadmin delete route.

```console
$ cg-tasks gates admin superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}}
```
exit: 0

### T-017

Even the LAN superadmin session cookie sent over the cloud tunnel receives 404 on the superadmin delete route.

```console
$ cg-tasks gates owner-cloud superadmin --json
{"POST /api/v1/tracker/items/delete":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}}
```
exit: 0

### T-018

A signed Outpost superadmin email absent from the roster is refused with 403 by SSO.

```console
$ cg-tasks request cloud-super GET /api/v1/tracker/items --json
{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}
```
exit: 0

### T-019

Unsupported HTTP methods on /api/tracker/student-items return 405 for authenticated callers.

```console
$ cg-tasks request s001 PUT /api/tracker/student-items --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-020

GET on /api/tracker/student-items/delete returns 405 before session lookup.

```console
$ cg-tasks request anonymous GET /api/tracker/student-items/delete --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-021

GET on /api/tracker/complete returns 405 before body or session checks.

```console
$ cg-tasks request anonymous GET /api/tracker/complete --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-022

GET on /api/dashboard/bulk-assign returns 405 for authenticated callers.

```console
$ cg-tasks request t01 GET /api/dashboard/bulk-assign --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-023

GET on /api/dashboard/assign-library-item returns 405 for authenticated callers.

```console
$ cg-tasks request t01 GET /api/dashboard/assign-library-item --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-024

Unsupported HTTP methods on /api/v1/tracker/items return 405 for admins.

```console
$ cg-tasks request admin DELETE /api/v1/tracker/items --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-025

GET on /api/v1/tracker/items/delete returns 405 for the LAN superadmin.

```console
$ cg-tasks request owner GET /api/v1/tracker/items/delete --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-026

GET on /api/v1/tracker/override returns 405 for admins.

```console
$ cg-tasks request admin GET /api/v1/tracker/override --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### T-027

Distinct active non-deleted student grades are ordered ascending and exclude inactive grade 10 (S011).

```console
$ cg-tasks request admin GET '/api/v1/tracker/field-values?field=grade' --json
{"body":["4","5","6","7","8","9"],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-028

Distinct active student birthplaces.

```console
$ cg-tasks request owner GET '/api/v1/tracker/field-values?field=birthplace' --json
{"body":["China","India","Korea","Mexico","USA"],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-029

Distinct active student schools.

```console
$ cg-tasks request admin GET '/api/v1/tracker/field-values?field=school' --json
{"body":["Lincoln Elementary","Lincoln Middle","Washington High"],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-030

Boundary accepted field first_language returns distinct active values.

```console
$ cg-tasks request admin GET '/api/v1/tracker/field-values?field=first_language' --json
{"body":["English","Hindi","Korean","Mandarin","Spanish"],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-031

Boundary refused field email is rejected with 400 Invalid field.

```console
$ cg-tasks request admin GET '/api/v1/tracker/field-values?field=email' --json
{"body":{"error":"Invalid field"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-032

Field names are case-sensitive: GRADE is rejected with 400 Invalid field.

```console
$ cg-tasks request admin GET '/api/v1/tracker/field-values?field=GRADE' --json
{"body":{"error":"Invalid field"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-033

Missing student_id on /api/v1/tracker/responses returns 400.

```console
$ cg-tasks request admin GET /api/v1/tracker/responses --json
{"body":{"error":"student_id is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-034

Querying responses for S001 on 2026-04-15 returns that date's recorded response.

```console
$ cg-tasks request admin GET '/api/v1/tracker/responses?student_id=S001&date=2026-04-15' --json
{"body":[{"attendance_id":103,"id":3,"item_id":1,"item_name":"Daily Reading Log","item_type":"global","notes":"forgot log","responded_at":"<TIMESTAMP>","response_date":"2026-04-15T00:00:00Z","status":"not_done","student_id":"S001","student_name":"Alice Wang"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-035

Querying responses for a date with no entries returns an empty array.

```console
$ cg-tasks request admin GET '/api/v1/tracker/responses?student_id=S001&date=2026-04-17' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-036

A student calling /api/dashboard/all-tasks receives center, enrolled class, and own personal items.

```console
$ cg-tasks request s001 GET /api/dashboard/all-tasks --json
{"body":{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"student_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-037

A cloud-tunnel SSO student receives the same tasks view.

```console
$ cg-tasks request cloud-s001 GET /api/dashboard/all-tasks --json
{"body":{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"student_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-038

A parent omitting student_id defaults to their first active child (S001).

```console
$ cg-tasks request p001 GET /api/dashboard/all-tasks --json
{"body":{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"student_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-039

A parent supplying student_id=S002 views their second child's items, including enrolled class item 3.

```console
$ cg-tasks request p001 GET '/api/dashboard/all-tasks?student_id=S002' --json
{"body":{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"English","end_date":"","item_id":5,"item_type":"personal","name":"Essay Outline","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"student_items":[{"active":true,"category":"English","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T02","deleted":false,"end_date":"","id":5,"name":"Essay Outline","notes":"Three paragraphs","owner_type":"teacher","priority":"medium","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S002","type":"todo","updated_at":"<TIMESTAMP>"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-040

Boundary on class enrollment: S003 is not enrolled in SCH001, so class item 3 is omitted.

```console
$ cg-tasks request t01 GET '/api/dashboard/all-tasks?student_id=S003' --json
{"body":{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"}],"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"student_items":[]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-041

A teacher calling /api/dashboard/all-tasks without student_id receives an empty array.

```console
$ cg-tasks request t01 GET /api/dashboard/all-tasks --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-042

Student progress over 2026-04-13..2026-04-17 counts only active todo items (5 daily center + 1 personal = 6 expected, 3 done).

```console
$ cg-tasks request s001 GET '/api/dashboard/progress?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[{"completion_pct":50,"done_count":3,"not_done_count":3,"student_id":"S001","student_name":"Alice Wang","total_items":6}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-043

Parent progress without student_id fans out across active children S001 and S002.

```console
$ cg-tasks request p001 GET '/api/dashboard/progress?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[{"completion_pct":50,"done_count":3,"not_done_count":3,"student_id":"S001","student_name":"Alice Wang","total_items":6},{"completion_pct":16.666666666666664,"done_count":1,"not_done_count":5,"student_id":"S002","student_name":"Bob Wang","total_items":6}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-044

Teacher T05 progress without student_id returns their scheduled student S001.

```console
$ cg-tasks request t05 GET '/api/dashboard/progress?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[{"completion_pct":50,"done_count":3,"not_done_count":3,"student_id":"S001","student_name":"Alice Wang","total_items":6}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-045

A teacher with no scheduled students (T04) receives an empty progress array.

```console
$ cg-tasks request t04 GET '/api/dashboard/progress?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-046

An admin calling /api/dashboard/progress without student_id receives an empty array.

```console
$ cg-tasks request owner GET '/api/dashboard/progress?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-047

Boundary on date format: slash-separated start_date fails YYYY-MM-DD parsing with 500.

```console
$ cg-tasks request s001 GET '/api/dashboard/progress?start_date=2026/04/13&end_date=2026-04-17' --json
{"body":{"error":"Database error"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### T-048

Admin progress summary returns all non-deleted students sorted by name, currently including inactive S011 and S012 (KI-8).

```console
$ cg-tasks request admin GET '/api/v1/admin/progress-summary?start_date=2026-04-13&end_date=2026-04-17' --json
{"body":[{"completion_pct":50,"done_count":3,"not_done_count":3,"student_id":"S001","student_name":"Alice Wang","total_items":6},{"completion_pct":16.666666666666664,"done_count":1,"not_done_count":5,"student_id":"S002","student_name":"Bob Wang","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S003","student_name":"Carlos Garcia","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S004","student_name":"Diana Chen","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S005","student_name":"Emma Taylor","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S006","student_name":"Frank Miller","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S007","student_name":"Grace Lee","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S008","student_name":"Henry Kim","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S009","student_name":"Ivy Patel","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S010","student_name":"Jack Brown","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S011","student_name":"Karen Davis","total_items":5},{"completion_pct":0,"done_count":0,"not_done_count":5,"student_id":"S012","student_name":"Leo Martinez","total_items":5}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-049

Missing user_id on /api/v1/admin/user-tasks returns 400.

```console
$ cg-tasks request admin GET /api/v1/admin/user-tasks --json
{"body":{"error":"user_id is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-050

Boundary refused user_type=admin returns 400.

```console
$ cg-tasks request admin GET '/api/v1/admin/user-tasks?user_id=S001&user_type=admin' --json
{"body":{"error":"user_type must be student, parent, or teacher"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-051

Omitting user_type defaults to student and overlays latest_responses within the date bounds.

```console
$ cg-tasks request admin GET '/api/v1/admin/user-tasks?user_id=S001&start_date=2026-04-13&end_date=2026-04-16' --json
{"body":{"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"students":[{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"latest_responses":{"1":{"attendance_id":104,"id":4,"item_id":1,"item_name":"Daily Reading Log","item_type":"global","notes":"30 pages","responded_at":"<TIMESTAMP>","response_date":"2026-04-16T00:00:00Z","status":"done","student_id":"S001","student_name":"Alice Wang"}},"personal_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"student_id":"S001","student_name":"Alice Wang"}],"user_id":"S001","user_type":"student"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-052

Parent user_type fans out to active children and respects end_date=2026-04-15 on latest_responses.

```console
$ cg-tasks request admin GET '/api/v1/admin/user-tasks?user_id=P001&user_type=parent&start_date=2026-04-13&end_date=2026-04-15' --json
{"body":{"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"students":[{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"latest_responses":{"1":{"attendance_id":103,"id":3,"item_id":1,"item_name":"Daily Reading Log","item_type":"global","notes":"forgot log","responded_at":"<TIMESTAMP>","response_date":"2026-04-15T00:00:00Z","status":"not_done","student_id":"S001","student_name":"Alice Wang"}},"personal_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"student_id":"S001","student_name":"Alice Wang"},{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"English","end_date":"","item_id":5,"item_type":"personal","name":"Essay Outline","priority":"medium","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"latest_responses":{"1":{"attendance_id":105,"id":5,"item_id":1,"item_name":"Daily Reading Log","item_type":"global","notes":"15 pages","responded_at":"<TIMESTAMP>","response_date":"2026-04-13T00:00:00Z","status":"done","student_id":"S002","student_name":"Bob Wang"}},"personal_items":[{"active":true,"category":"English","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T02","deleted":false,"end_date":"","id":5,"name":"Essay Outline","notes":"Three paragraphs","owner_type":"teacher","priority":"medium","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S002","type":"todo","updated_at":"<TIMESTAMP>"}],"student_id":"S002","student_name":"Bob Wang"}],"user_id":"P001","user_type":"parent"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-053

Boundary accepted user_type=teacher fans out to scheduled students.

```console
$ cg-tasks request owner GET '/api/v1/admin/user-tasks?user_id=T05&user_type=teacher&start_date=2026-04-13&end_date=2026-04-17' --json
{"body":{"global_items":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"students":[{"due_items":[{"category":"Reading","end_date":"2026-04-17","item_id":1,"item_type":"global","name":"Daily Reading Log","priority":"high","recurrence":"daily","requires_signoff":true,"scope":1,"type":"todo"},{"category":"College Prep","end_date":"","item_id":2,"item_type":"global","name":"Upper Grade Portfolio","priority":"medium","recurrence":"monthly","requires_signoff":false,"scope":1,"type":"task"},{"category":"Math","end_date":"","item_id":3,"item_type":"class","name":"Math Warmup","priority":"medium","recurrence":"weekly","requires_signoff":true,"scope":2,"type":"todo"},{"category":"Math","end_date":"2026-04-17","item_id":4,"item_type":"personal","name":"Algebra Chapter 5","priority":"high","recurrence":"none","requires_signoff":true,"scope":3,"type":"todo"}],"latest_responses":{"1":{"attendance_id":104,"id":4,"item_id":1,"item_name":"Daily Reading Log","item_type":"global","notes":"30 pages","responded_at":"<TIMESTAMP>","response_date":"2026-04-16T00:00:00Z","status":"done","student_id":"S001","student_name":"Alice Wang"}},"personal_items":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"student_id":"S001","student_name":"Alice Wang"}],"user_id":"T05","user_type":"teacher"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-054

List live center items ordered by high priority, medium priority, then ID.

```console
$ cg-tasks request admin GET /api/v1/tracker/items --json
{"body":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-055

Malformed JSON on POST /api/v1/tracker/items returns 400.

```console
$ cg-tasks request admin POST /api/v1/tracker/items '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-056

Missing Name on POST /api/v1/tracker/items returns 400.

```console
$ cg-tasks request admin POST /api/v1/tracker/items '{}' --json
{"body":{"error":"Name is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-057

Negative ID on POST /api/v1/tracker/items currently returns 500 Database error (KI-6).

```console
$ cg-tasks request admin POST /api/v1/tracker/items '{"id":-1,"name":"Neg"}' --json
{"body":{"error":"Database error"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### T-058

Unknown positive ID on POST /api/v1/tracker/items currently returns 200 ok while writing nothing (KI-6).

```console
$ cg-tasks request admin POST /api/v1/tracker/items '{"id":999,"name":"Ghost","active":true}' --json
{"body":{"id":999,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-059

Confirm no row 999 was created.

```console
$ cg-tasks item 999 --json
null
```
exit: 0

### T-060

Create a center item from examples/center-item.json as a cloud plain admin.

```console
$ cg-tasks request admin POST /api/v1/tracker/items @examples/center-item.json --json
{"body":{"id":7,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-061

Create a center item with minimal fields and requires_signoff=false; active defaults to false when omitted.

```console
$ cg-tasks request owner POST /api/v1/tracker/items '{"name":"Optional Reading","requires_signoff":false}' --json
{"body":{"id":8,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-062

Inspect defaults stored on center item 8.

```console
$ cg-tasks item 8 --json
{"active":false,"completed":false,"completed_by":"","created_by":"admin","deleted":false,"deleted_at_set":false,"deleted_by":"","id":8,"name":"Optional Reading","owner_type":"","priority":"medium","recurrence":"daily","scope":1,"student_id":"","type":"task"}
```
exit: 0

### T-063

Update center item 8 with positive id, setting type=reminder and active=true.

```console
$ cg-tasks request admin POST /api/v1/tracker/items '{"id":8,"name":"Optional Reading v2","priority":"low","recurrence":"monthly","type":"reminder","active":true}' --json
{"body":{"id":8,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-064

Inspect updated center item 8.

```console
$ cg-tasks item 8 --json
{"active":true,"completed":false,"completed_by":"","created_by":"admin","deleted":false,"deleted_at_set":false,"deleted_by":"","id":8,"name":"Optional Reading v2","owner_type":"","priority":"low","recurrence":"monthly","scope":1,"student_id":"","type":"reminder"}
```
exit: 0

### T-065

Malformed JSON on /api/v1/tracker/items/delete returns 400.

```console
$ cg-tasks request owner POST /api/v1/tracker/items/delete '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-066

Calling superadmin delete with personal item 4 leaves personal item 4 untouched.

```console
$ cg-tasks request owner POST /api/v1/tracker/items/delete '{"id":4}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-067

Confirm personal item 4 remains live.

```console
$ cg-tasks item 4 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":4,"name":"Algebra Chapter 5","owner_type":"teacher","priority":"high","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-068

LAN superadmin soft-deletes center item 8.

```console
$ cg-tasks request owner POST /api/v1/tracker/items/delete '{"id":8}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-069

Inspect soft-delete metadata on center item 8.

```console
$ cg-tasks item 8 --json
{"active":true,"completed":false,"completed_by":"","created_by":"admin","deleted":true,"deleted_at_set":true,"deleted_by":"<OWNER>","id":8,"name":"Optional Reading v2","owner_type":"","priority":"low","recurrence":"monthly","scope":1,"student_id":"","type":"reminder"}
```
exit: 0

### T-070

Boundary on include_deleted: include_deleted=true does not match '1' and omits deleted center item 8.

```console
$ cg-tasks request admin GET '/api/v1/tracker/items?include_deleted=true' --json
{"body":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Science","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":6,\"grade_max\":8}","deleted":false,"end_date":"2026-04-17","id":7,"name":"Science Fair Check","notes":"Bring project board","owner_type":"","priority":"high","recurrence":"weekly","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-071

Boundary on include_deleted: include_deleted=1 returns soft-deleted center item 8.

```console
$ cg-tasks request admin GET '/api/v1/tracker/items?include_deleted=1' --json
{"body":[{"active":true,"category":"Reading","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":false,"end_date":"2026-04-17","id":1,"name":"Daily Reading Log","notes":"Bring signed log","owner_type":"admin","priority":"high","recurrence":"daily","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Science","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":6,\"grade_max\":8}","deleted":false,"end_date":"2026-04-17","id":7,"name":"Science Fair Check","notes":"Bring project board","owner_type":"","priority":"high","recurrence":"weekly","schedule_id":"","scope":1,"start_date":"2026-04-13","student_id":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"College Prep","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","criteria":"{\"grade_min\":8}","deleted":false,"end_date":"","id":2,"name":"Upper Grade Portfolio","notes":"Grades 8 and up","owner_type":"admin","priority":"medium","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"task","updated_at":"<TIMESTAMP>"},{"active":true,"category":"","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"admin","deleted":true,"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>","end_date":"","id":8,"name":"Optional Reading v2","notes":"","owner_type":"","priority":"low","recurrence":"monthly","schedule_id":"","scope":1,"start_date":"","student_id":"","type":"reminder","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-072

Missing student_id on GET /api/tracker/student-items returns 400.

```console
$ cg-tasks request s001 GET /api/tracker/student-items --json
{"body":{"error":"student_id is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-073

Student S001 reads own personal items (case-insensitive access check).

```console
$ cg-tasks request s001 GET '/api/tracker/student-items?student_id=S001' --json
{"body":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-074

Boundary refused: student S001 cannot read S002's personal items (403).

```console
$ cg-tasks request s001 GET '/api/tracker/student-items?student_id=S002' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-075

Parent P001 reads active child S002's personal items.

```console
$ cg-tasks request p001 GET '/api/tracker/student-items?student_id=S002' --json
{"body":[{"active":true,"category":"English","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T02","deleted":false,"end_date":"","id":5,"name":"Essay Outline","notes":"Three paragraphs","owner_type":"teacher","priority":"medium","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S002","type":"todo","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-076

Boundary refused: parent P001 cannot read non-child S003's items (403).

```console
$ cg-tasks request p001 GET '/api/tracker/student-items?student_id=S003' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-077

Boundary accepted: parent P005 reads active child S006's items.

```console
$ cg-tasks request p005 GET '/api/tracker/student-items?student_id=S006' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-078

Boundary refused: parent P005 cannot read inactive child S011's items (403).

```console
$ cg-tasks request p005 GET '/api/tracker/student-items?student_id=S011' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-079

Teacher T01 reads scheduled student S001's personal items.

```console
$ cg-tasks request t01 GET '/api/tracker/student-items?student_id=S001' --json
{"body":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-080

Boundary refused: teacher T01 cannot read unscheduled student S004's items (403).

```console
$ cg-tasks request t01 GET '/api/tracker/student-items?student_id=S004' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-081

Admin reads any student's personal items.

```console
$ cg-tasks request admin GET '/api/tracker/student-items?student_id=S004' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-082

Malformed JSON on POST /api/tracker/student-items returns 400.

```console
$ cg-tasks request s001 POST /api/tracker/student-items '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-083

Empty name on POST /api/tracker/student-items returns 400.

```console
$ cg-tasks request s001 POST /api/tracker/student-items '{}' --json
{"body":{"error":"name is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-084

Negative id on POST /api/tracker/student-items is refused with 400 Invalid id before any write.

```console
$ cg-tasks request t01 POST /api/tracker/student-items '{"id":-1,"student_id":"S001","name":"Neg"}' --json
{"body":{"error":"Invalid id"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-085

Parent P001 cannot create an item for non-child S003 (403).

```console
$ cg-tasks request p001 POST /api/tracker/student-items '{"student_id":"S003","name":"Blocked"}' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-086

Teacher T01 cannot create an item for unscheduled student S004 (403).

```console
$ cg-tasks request t01 POST /api/tracker/student-items '{"student_id":"S004","name":"Blocked"}' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-087

Teacher T01 creates assigned item 9 from examples/personal-item.json (id 0).

```console
$ cg-tasks request t01 POST /api/tracker/student-items @examples/personal-item.json --json
{"body":{"id":9,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-088

Student S001 creating an item has student_id forced to S001, type forced to task, and owner assigned from session.

```console
$ cg-tasks request s001 POST /api/tracker/student-items '{"student_id":"S002","name":"Self Notes","requires_signoff":true,"created_by":"T01","owner_type":"teacher"}' --json
{"body":{"id":10,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-089

Inspect server-assigned ownership and type on student-created item 10.

```console
$ cg-tasks item 10 --json
{"active":true,"completed":false,"completed_by":"","created_by":"S001","deleted":false,"deleted_at_set":false,"deleted_by":"","id":10,"name":"Self Notes","owner_type":"student","priority":"medium","recurrence":"none","scope":3,"student_id":"S001","type":"task"}
```
exit: 0

### T-090

Parent P001 creating an item for S001 has type forced to task and owner assigned from session.

```console
$ cg-tasks request p001 POST /api/tracker/student-items '{"student_id":"S001","name":"Practice Piano","requires_signoff":true}' --json
{"body":{"id":11,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-091

Inspect parent-created item 11.

```console
$ cg-tasks item 11 --json
{"active":true,"completed":false,"completed_by":"","created_by":"P001","deleted":false,"deleted_at_set":false,"deleted_by":"","id":11,"name":"Practice Piano","owner_type":"parent","priority":"medium","recurrence":"none","scope":3,"student_id":"S001","type":"task"}
```
exit: 0

### T-092

Non-admin cannot edit a center item through /api/tracker/student-items (403).

```console
$ cg-tasks request t01 POST /api/tracker/student-items '{"id":1,"name":"OverwriteCenter","active":true}' --json
{"body":{"error":"Only the owner can edit this item"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-093

Even an admin cannot edit a center item through /api/tracker/student-items (404).

```console
$ cg-tasks request admin POST /api/tracker/student-items '{"id":1,"name":"OverwriteCenter","active":true}' --json
{"body":{"error":"Item not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### T-094

Non-owner P001 cannot edit teacher T01's personal item 9 (403).

```console
$ cg-tasks request p001 POST /api/tracker/student-items '{"id":9,"student_id":"S001","name":"Hijack","active":true}' --json
{"body":{"error":"Only the owner can edit this item"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-095

Owner T01 updates own personal item 9.

```console
$ cg-tasks request t01 POST /api/tracker/student-items '{"id":9,"student_id":"S001","name":"Fraction Drill v2","priority":"high","recurrence":"none","type":"todo","active":true}' --json
{"body":{"id":9,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-096

Admin updates any live personal item while preserving its original creator.

```console
$ cg-tasks request admin POST /api/tracker/student-items '{"id":9,"student_id":"S001","name":"Fraction Drill Final","priority":"high","recurrence":"none","type":"todo","active":true}' --json
{"body":{"id":9,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-097

Inspect item 9 after admin update.

```console
$ cg-tasks item 9 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":9,"name":"Fraction Drill Final","owner_type":"teacher","priority":"high","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-098

GET /api/dashboard/teacher-items returns caller T01's unassigned templates and assigned items with resolved student names.

```console
$ cg-tasks request t01 GET /api/dashboard/teacher-items --json
{"body":[{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":3,"name":"Math Warmup","notes":"Monday set","owner_type":"teacher","priority":"medium","recurrence":"weekly","schedule_id":"SCH001","scope":2,"start_date":"","student_id":"","student_name":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Science","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":6,"name":"Lab Report Template","notes":"Reusable template","owner_type":"teacher","priority":"low","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"","student_name":"","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":9,"name":"Fraction Drill Final","notes":"","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","student_name":"Alice Wang","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","student_name":"Alice Wang","type":"todo","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-099

GET /api/dashboard/teacher-items returns parent P001's created items.

```console
$ cg-tasks request p001 GET /api/dashboard/teacher-items --json
{"body":[{"active":true,"category":"","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"P001","deleted":false,"end_date":"","id":11,"name":"Practice Piano","notes":"","owner_type":"parent","priority":"medium","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","student_name":"Alice Wang","type":"task","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-100

Malformed JSON on /api/tracker/student-items/delete returns 400.

```console
$ cg-tasks request t01 POST /api/tracker/student-items/delete '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-101

Center item 1 cannot be deleted via /api/tracker/student-items/delete by teacher or admin (404).

```console
$ cg-tasks request admin POST /api/tracker/student-items/delete '{"id":1}' --json
{"body":{"error":"Item not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### T-102

Confirm center item 1 remains live.

```console
$ cg-tasks item 1 --json
{"active":true,"completed":false,"completed_by":"","created_by":"admin","deleted":false,"deleted_at_set":false,"deleted_by":"","id":1,"name":"Daily Reading Log","owner_type":"admin","priority":"high","recurrence":"daily","scope":1,"student_id":"","type":"todo"}
```
exit: 0

### T-103

Non-owner teacher T02 cannot delete T01's personal item 9 (403).

```console
$ cg-tasks request t02 POST /api/tracker/student-items/delete '{"id":9}' --json
{"body":{"error":"Only the owner can delete this item"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-104

Owner parent P001 soft-deletes own personal item 11.

```console
$ cg-tasks request p001 POST /api/tracker/student-items/delete '{"id":11}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-105

Inspect soft-deleted item 11.

```console
$ cg-tasks item 11 --json
{"active":true,"completed":false,"completed_by":"","created_by":"P001","deleted":true,"deleted_at_set":true,"deleted_by":"P001","id":11,"name":"Practice Piano","owner_type":"parent","priority":"medium","recurrence":"none","scope":3,"student_id":"S001","type":"task"}
```
exit: 0

### T-106

Deleting an already soft-deleted personal item returns 404.

```console
$ cg-tasks request p001 POST /api/tracker/student-items/delete '{"id":11}' --json
{"body":{"error":"Item not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### T-107

Admin soft-deletes student S001's personal item 10.

```console
$ cg-tasks request admin POST /api/tracker/student-items/delete '{"id":10}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-108

Inspect admin-deleted item 10.

```console
$ cg-tasks item 10 --json
{"active":true,"completed":false,"completed_by":"","created_by":"S001","deleted":true,"deleted_at_set":true,"deleted_by":"cloud-admin","id":10,"name":"Self Notes","owner_type":"student","priority":"medium","recurrence":"none","scope":3,"student_id":"S001","type":"task"}
```
exit: 0

### T-109

Malformed JSON on /api/dashboard/bulk-assign returns 400.

```console
$ cg-tasks request t01 POST /api/dashboard/bulk-assign '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-110

Missing name on /api/dashboard/bulk-assign returns 400.

```console
$ cg-tasks request t01 POST /api/dashboard/bulk-assign '{}' --json
{"body":{"error":"Name is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-111

Students are refused with 403 on /api/dashboard/bulk-assign.

```console
$ cg-tasks request s001 POST /api/dashboard/bulk-assign '{"student_ids":["S001"],"name":"Nope"}' --json
{"body":{"error":"Only teachers and admins can bulk-assign"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-112

Parents are refused with 403 on /api/dashboard/bulk-assign.

```console
$ cg-tasks request p001 POST /api/dashboard/bulk-assign '{"student_ids":["S001"],"name":"Nope"}' --json
{"body":{"error":"Only teachers and admins can bulk-assign"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-113

Empty student list and unknown schedule_id return 400 No students specified.

```console
$ cg-tasks request t01 POST /api/dashboard/bulk-assign '{"schedule_id":"UNKNOWN","name":"Empty"}' --json
{"body":{"error":"No students specified"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-114

Teacher T01 bulk-assigns examples/bulk-assign.json across schedule SCH001 (S001 and S002) with requires_signoff=false -> type task.

```console
$ cg-tasks request t01 POST /api/dashboard/bulk-assign @examples/bulk-assign.json --json
{"body":{"count":2,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-115

Inspect bulk-created item 12 for S001.

```console
$ cg-tasks item 12 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":12,"name":"Quiz Corrections","owner_type":"teacher","priority":"high","recurrence":"none","scope":3,"student_id":"S001","type":"task"}
```
exit: 0

### T-116

Bulk-assigning without requires_signoff defaults type to todo.

```console
$ cg-tasks request t01 POST /api/dashboard/bulk-assign '{"student_ids":["S001"],"name":"Signoff Default"}' --json
{"body":{"count":1,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-117

Inspect default type=todo on bulk-created item 14.

```console
$ cg-tasks item 14 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":14,"name":"Signoff Default","owner_type":"teacher","priority":"medium","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-118

Malformed JSON on /api/dashboard/assign-library-item returns 400.

```console
$ cg-tasks request t01 POST /api/dashboard/assign-library-item '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-119

Missing item_id or empty student_ids returns 400.

```console
$ cg-tasks request t01 POST /api/dashboard/assign-library-item '{"item_id":6,"student_ids":[]}' --json
{"body":{"error":"item_id and student_ids are required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-120

Center item 1 is invisible to /api/dashboard/assign-library-item (404), even for an admin.

```console
$ cg-tasks request admin POST /api/dashboard/assign-library-item '{"item_id":1,"student_ids":["S001"]}' --json
{"body":{"error":"Item not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### T-121

Non-owner T02 cannot assign T01's personal library template 6 (403).

```console
$ cg-tasks request t02 POST /api/dashboard/assign-library-item @examples/assign-library.json --json
{"body":{"error":"Only the owner can assign this item"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-122

Owner T01 assigns unassigned template 6 via examples/assign-library.json to S001 and S002, retiring template 6.

```console
$ cg-tasks request t01 POST /api/dashboard/assign-library-item @examples/assign-library.json --json
{"body":{"count":2,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-123

Confirm unassigned template 6 was retired (soft-deleted by T01).

```console
$ cg-tasks item 6 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":true,"deleted_at_set":true,"deleted_by":"T01","id":6,"name":"Lab Report Template","owner_type":"teacher","priority":"low","recurrence":"none","scope":3,"student_id":"","type":"todo"}
```
exit: 0

### T-124

Confirm copied item 15 was created for S001.

```console
$ cg-tasks item 15 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":15,"name":"Lab Report Template","owner_type":"teacher","priority":"low","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-125

Assigning from already-assigned personal item 4 copies it without retiring the assigned source.

```console
$ cg-tasks request t01 POST /api/dashboard/assign-library-item '{"item_id":4,"student_ids":["S002"]}' --json
{"body":{"count":1,"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-126

Confirm assigned source item 4 remains live.

```console
$ cg-tasks item 4 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":4,"name":"Algebra Chapter 5","owner_type":"teacher","priority":"high","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-127

Missing or retired item returns 404 on /api/tracker/complete.

```console
$ cg-tasks request s001 POST /api/tracker/complete '{"id":6,"complete":true}' --json
{"body":{"error":"Item not found"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### T-128

Center item 1 has no student and returns 400 on /api/tracker/complete.

```console
$ cg-tasks request admin POST /api/tracker/complete '{"id":1,"complete":true}' --json
{"body":{"error":"Item is not assigned to a student"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-129

Class item 3 has no student and returns 400 on /api/tracker/complete.

```console
$ cg-tasks request s001 POST /api/tracker/complete '{"id":3,"complete":true}' --json
{"body":{"error":"Item is not assigned to a student"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-130

Student S002 cannot complete S001's item 4 (403).

```console
$ cg-tasks request s002 POST /api/tracker/complete '{"id":4,"complete":true}' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-131

Unscheduled teacher T02 cannot complete S001's item 4 (403).

```console
$ cg-tasks request t02 POST /api/tracker/complete '{"id":4,"complete":true}' --json
{"body":{"error":"Access denied"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### T-132

Student S001 completes own item 4, recording completed_by and a dashboard tracker_response.

```console
$ cg-tasks request s001 POST /api/tracker/complete '{"id":4,"complete":true}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-133

Inspect completed item 4.

```console
$ cg-tasks item 4 --json
{"active":true,"completed":true,"completed_by":"S001","created_by":"T01","deleted":false,"deleted_at_set":false,"deleted_by":"","id":4,"name":"Algebra Chapter 5","owner_type":"teacher","priority":"high","recurrence":"none","scope":3,"student_id":"S001","type":"todo"}
```
exit: 0

### T-134

Inspect dashboard response (attendance_id=0) created for S001 item 4.

```console
$ cg-tasks responses S001 4 --json
[{"attendance_id":0,"id":6,"item_type":"personal","notes":"","responded_by":"","response_date":"<TODAY>","status":"done"}]
```
exit: 0

### T-135

GET /api/v1/tracker/responses omitting date defaults to today and returns today's completion.

```console
$ cg-tasks request admin GET '/api/v1/tracker/responses?student_id=S001' --json
{"body":[{"attendance_id":0,"id":6,"item_id":4,"item_name":"Algebra Chapter 5","item_type":"personal","notes":"","responded_at":"<TIMESTAMP>","response_date":"2026-11-29T00:00:00Z","status":"done","student_id":"S001","student_name":"Alice Wang"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-136

Student S001 undoes completion of item 4.

```console
$ cg-tasks request s001 POST /api/tracker/complete '{"id":4,"complete":false}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-137

Confirm item 4 is uncompleted and its dashboard response is removed while S001's checkout responses on item 1 remain.

```console
$ cg-tasks responses S001 4 --json
[]
```
exit: 0

### T-138

Confirm S001's historical checkout responses (attendance_id > 0) are untouched.

```console
$ cg-tasks responses S001 1 --json
[{"attendance_id":101,"id":1,"item_type":"global","notes":"20 pages","responded_by":"","response_date":"2026-04-13","status":"done"},{"attendance_id":102,"id":2,"item_type":"global","notes":"25 pages","responded_by":"","response_date":"2026-04-14","status":"done"},{"attendance_id":103,"id":3,"item_type":"global","notes":"forgot log","responded_by":"","response_date":"2026-04-15","status":"not_done"},{"attendance_id":104,"id":4,"item_type":"global","notes":"30 pages","responded_by":"","response_date":"2026-04-16","status":"done"}]
```
exit: 0

### T-139

Malformed JSON on /api/v1/tracker/override returns 400.

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-140

Missing task_id (0) on /api/v1/tracker/override returns 400.

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{"status":"done"}' --json
{"body":{"error":"task_id is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-141

Boundary refused status DONE (uppercase) returns 400.

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{"task_id":5,"status":"DONE"}' --json
{"body":{"error":"status must be 'done' or 'not_done'"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### T-142

Missing task_id 999 on /api/v1/tracker/override currently returns 500 (KI-7).

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{"task_id":999,"status":"done"}' --json
{"body":{"error":"task lookup: sql: no rows in result set"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### T-143

Unassigned center item 1 on /api/v1/tracker/override currently returns 500 (KI-7).

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{"task_id":1,"status":"done"}' --json
{"body":{"error":"task lookup: sql: Scan error on column index 0, name \"student_id\": converting NULL to string is unsupported"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### T-144

LAN superadmin overrides S002's item 5 to done via examples/override-done.json.

```console
$ cg-tasks request owner POST /api/v1/tracker/override @examples/override-done.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-145

Inspect item 5 after done override.

```console
$ cg-tasks item 5 --json
{"active":true,"completed":true,"completed_by":"<OWNER>","created_by":"T02","deleted":false,"deleted_at_set":false,"deleted_by":"","id":5,"name":"Essay Outline","owner_type":"teacher","priority":"medium","recurrence":"none","scope":3,"student_id":"S002","type":"todo"}
```
exit: 0

### T-146

Inspect today's response row created for S002 item 5.

```console
$ cg-tasks responses S002 5 --json
[{"attendance_id":0,"id":7,"item_type":"personal","notes":"verified in binder","responded_by":"<OWNER>","response_date":"<TODAY>","status":"done"}]
```
exit: 0

### T-147

Boundary accepted status not_done on the same day updates today's response row in place without duplicating.

```console
$ cg-tasks request admin POST /api/v1/tracker/override '{"task_id":5,"status":"not_done","note":"needs revision"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-148

Inspect item 5 reverted to uncompleted.

```console
$ cg-tasks item 5 --json
{"active":true,"completed":false,"completed_by":"","created_by":"T02","deleted":false,"deleted_at_set":false,"deleted_by":"","id":5,"name":"Essay Outline","owner_type":"teacher","priority":"medium","recurrence":"none","scope":3,"student_id":"S002","type":"todo"}
```
exit: 0

### T-149

Confirm today's single response row for S002 item 5 was updated in place.

```console
$ cg-tasks responses S002 5 --json
[{"attendance_id":0,"id":7,"item_type":"personal","notes":"needs revision","responded_by":"cloud-admin","response_date":"<TODAY>","status":"not_done"}]
```
exit: 0

### T-150

Boundary accepted refresh=true recomputes cached progress summary across all students.

```console
$ cg-tasks request admin GET '/api/v1/admin/progress-summary?start_date=2026-04-13&end_date=2026-04-17&refresh=true' --json
{"body":[{"completion_pct":30,"done_count":3,"not_done_count":7,"student_id":"S001","student_name":"Alice Wang","total_items":10},{"completion_pct":11.11111111111111,"done_count":1,"not_done_count":8,"student_id":"S002","student_name":"Bob Wang","total_items":9},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S003","student_name":"Carlos Garcia","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S004","student_name":"Diana Chen","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S005","student_name":"Emma Taylor","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S006","student_name":"Frank Miller","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S007","student_name":"Grace Lee","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S008","student_name":"Henry Kim","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S009","student_name":"Ivy Patel","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S010","student_name":"Jack Brown","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S011","student_name":"Karen Davis","total_items":6},{"completion_pct":0,"done_count":0,"not_done_count":6,"student_id":"S012","student_name":"Leo Martinez","total_items":6}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-151

Existing Go test pins plain-admin LAN 403 and cloud 404 on superadmin tracker delete.

```console
$ cg-tasks gotest . TestTrackerItemDeleteIsLANOnly
PASS TestTrackerItemDeleteIsLANOnly
```
exit: 0

### T-152

Existing Go test pins personal delete and library retirement scope boundaries.

```console
$ cg-tasks gotest . TestTrackerDeleteScope
PASS TestTrackerDeleteScope
```
exit: 0

### T-153

Existing Go test pins personal tracker item read/save scope and center isolation.

```console
$ cg-tasks gotest . TestStudentTrackerItemsScope
PASS TestStudentTrackerItemsScope
```
exit: 0

### T-154

Existing Go test pins rejection of negative IDs in handler and database helpers.

```console
$ cg-tasks gotest . TestStudentTrackerItemsRejectsNonPositiveID
PASS TestStudentTrackerItemsRejectsNonPositiveID
```
exit: 0

### T-155

Existing Go test pins completion scope and selective response removal on undo.

```console
$ cg-tasks gotest . TestTrackerCompleteScope
PASS TestTrackerCompleteScope
```
exit: 0

### T-156

Existing database test pins monthly due-item recurrence after daily and weekly deletes.

```console
$ cg-tasks gotest ./internal/database TestDueList_MonthlyAfterDailyWeekly
PASS TestDueList_MonthlyAfterDailyWeekly
```
exit: 0

### T-157

Stop the isolated app.

```console
$ cg-tasks stop
stopped
```
exit: 0

### T-158

Status reports not running after stop.

```console
$ cg-tasks status --json
{"running":false}
```
exit: 0

### T-159

Stopping again while already stopped exits 0 cleanly.

```console
$ cg-tasks stop
stopped
```
exit: 0

### T-160

Restart the app on the same synthetic state folder.

```console
$ cg-tasks serve
http://localhost:.../
```
exit: 0

### T-161

Personal items persisted in SQLite survive the stop and restart, and existing user accounts log in.

```console
$ cg-tasks request s001 GET '/api/tracker/student-items?student_id=S001' --json
{"body":[{"active":true,"category":"","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":9,"name":"Fraction Drill Final","notes":"","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":12,"name":"Quiz Corrections","notes":"Show all steps","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","type":"task","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Math","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"2026-04-17","id":4,"name":"Algebra Chapter 5","notes":"Odd problems","owner_type":"teacher","priority":"high","recurrence":"none","schedule_id":"","scope":3,"start_date":"2026-04-13","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":14,"name":"Signoff Default","notes":"","owner_type":"teacher","priority":"medium","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"},{"active":true,"category":"Science","completed":false,"completed_at":"","completed_by":"","created_at":"<TIMESTAMP>","created_by":"T01","deleted":false,"end_date":"","id":15,"name":"Lab Report Template","notes":"Reusable template","owner_type":"teacher","priority":"low","recurrence":"none","schedule_id":"","scope":3,"start_date":"","student_id":"S001","type":"todo","updated_at":"<TIMESTAMP>"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### T-162

Stop the isolated app at the end of the run.

```console
$ cg-tasks stop
stopped
```
exit: 0
