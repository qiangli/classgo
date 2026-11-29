# People & Profiles contract

Observed on the ClassGo People & Profiles routes (app F in
[docs/sub-apps.md](../../docs/sub-apps.md)) and the in-process F-to-D profile
auto-assignment link. Execute the assertions in order against one synthetic
state folder. Each test, certification or mutation run starts with a fresh
temporary home and state. No request follows redirects.

## How assertions are judged

- Commands run from this folder using the built `cg-people` launcher on PATH.
- `{PORT}` binds on first match (`P-002`) and applies to `P-003` and `P-004`;
  after the restart (`P-124`), the new random loopback port is matched with
  `...`.
- Every command ending in `--json` is compared structurally as a **closed**
  JSON value (exact keys and exact values, any object key order). Plain-text
  commands (`serve`, `stop`, `gotest`) are compared as exact text lines.
- The launcher masks SQLite timestamps as `<TIMESTAMP>` and the process
  owner's OS username as `<OWNER>` so committed assertions carry no run-time
  timestamps or host user names. The launcher refuses to emit any JSON
  containing the unmasked process owner name.
- HTTP summaries always carry `status`, `type`, `cache` and `location`, plus
  parsed `body` for `application/json` and `text/plain` replies.

## Fixture and actors

Start from the committed synthetic sample `data/csv.example`, assign S001 a
synthetic `.invalid` email, and append three synthetic students (`S015` blank
profile, `S016` grade 11, `S017` partial-save target) from
[scripts/seed/students.csv](scripts/seed/students.csv) and one unlinked parent
(`P099`) from [scripts/seed/parents.csv](scripts/seed/parents.csv). All sample
center tracker items (21 rows in `task_items` with `scope = 1`) are seeded by
ClassGo on first startup.

| Launcher role | Session presented to ClassGo |
|---|---|
| `anonymous` | Direct LAN request with no cookie and no proxy headers |
| `forwarded` | `X-Forwarded-Prefix` with no trusted SSO identity |
| `owner` | LAN superadmin session from e2efake `/admin/api/login` using the process owner and a random per-run password |
| `owner-cloud` | The `owner` LAN superadmin cookie sent together with `X-Forwarded-Prefix` |
| `admin` | HMAC-signed Outpost cloud request for a configured plain `admin` email absent from the roster |
| `cloud-super` | HMAC-signed Outpost cloud request for a configured `superadmin` email absent from the roster |
| `student` | HMAC-signed Outpost identity for `S001` (Alice Wang, grade 6, parent `P001`) |
| `student15` | HMAC-signed Outpost identity for `S015` (Nora Lin, blank grade/school/dob, no parent) |
| `student16` | HMAC-signed Outpost identity for `S016` (Owen Park, grade 11, no parent) |
| `student17` | HMAC-signed Outpost identity for `S017` (Maya Xu, grade 9, no parent) |
| `parent` | HMAC-signed Outpost identity for `P001` (Wei Wang, linked to `S001` and `S002`) |
| `parent99` | HMAC-signed Outpost identity for `P099` (Unlinked Parent, zero linked students) |
| `teacher` | HMAC-signed Outpost identity for `T02` (James Johnson, teaches `S003`, `S004`, `S006`, `S007`, `S008`, `S010`) |

## Route and state rules

| Route | Gate | Current behavior |
|---|---|---|
| `/profile` | `RequireAuth` | Anonymous redirects `302 /login`. Authenticated callers receive `200 text/html` (`profile_standalone.html`) tailored by `UserType`. |
| `/api/v1/user/profile` | `RequireAuth` | `GET`/`POST` only (other methods `405`). Students read/save self, parents read/save linked children, teachers read/save teacher fields. `POST` triggers F-to-D tracker auto-assignment. |
| `/api/dashboard/my-students` | `RequireAuth` | Returns active students in caller scope with embedded parent summary (`student`: self; `parent`: linked active non-deleted children; `teacher`: students in non-deleted schedules; non-roster `admin`: `[]`). |
| `/admin/directory` | `RequireAdmin` | Anonymous and non-admin callers redirect `302 /admin/login`. LAN and cloud admins redirect `302 /admin#data`. |
| `/admin/profile` | `RequireAdmin` | Anonymous and non-admin callers redirect `302 /admin/login`. Admins receive `400 Student ID required` without `?id`, else `200 text/html` (`profile.html`). |
| `/api/v1/directory` | `RequireAdminAPI` | Returns all five roster tables (`students`, `parents`, `teachers`, `rooms`, `schedules`) ordered by `id`. Omits soft-deleted rows unless `?include_deleted=1`. |
| `/api/v1/student/profile` | `RequireAdminAPI` | `GET`/`POST` only (other methods `405`). Reads or saves student and parent profile fields with `profile_status` `draft` or `final`, without running tracker auto-assignment. |
| `/api/v1/password-reset` | `RequireAdminAPI` | `POST` only (other methods `405`). Creates or overwrites bcrypt credentials in `users` for a roster student, parent or teacher under lowercased entity ID. |
| `/api/v1/data` | `RequireAdminAPI` + `SuperAdminSession` for `delete` | `POST` only (other methods `405`). `action="save"` creates or updates any of the five entity tables for LAN and cloud admins while preserving deletion state and `profile_status`. `action="delete"` is LAN-only superadmin (`404` over cloud tunnel, `403` for LAN plain admin, `200` soft-delete for LAN superadmin). |

### Decision rules and boundaries

1. **Access gates.** Every route sets `Cache-Control: no-cache, no-store, must-revalidate`. `RequireAuth` redirects unauthenticated LAN and forwarded callers to `/login` (`P-005`, `P-006`). `RequireAdmin` redirects unauthenticated and non-admin callers to `/admin/login` (`P-007` to `P-010`). `RequireAdminAPI` returns `401 {"error":"Authentication required"}` without a session (`P-011`, `P-012`) and `403 {"error":"Admin access required"}` for non-admin sessions (`P-013` to `P-015`); Outpost SSO rejects an unknown-roster configured superadmin email with `403 text/html` (`P-016`).
2. **HTTP methods.** `/api/v1/user/profile` and `/api/v1/student/profile` accept exactly `GET` and `POST` and reject all other methods with `405 Method not allowed` (boundary pair: `GET`/`POST` accepted in `P-033`, `P-046`, `P-063`, `P-066`; `PUT`/`DELETE` refused in `P-032`, `P-060`). `/api/v1/password-reset` and `/api/v1/data` accept `POST` only and reject all other methods with `405 Method not allowed` (`P-069`, `P-084` vs `P-077`, `P-095`).
3. **User profile scope and empty-profile predicate.** On `/api/v1/user/profile`:
   - `is_empty_profile` is `true` if and only if `dob`, `school`, and `grade` are all empty strings; any non-empty value yields `false` (boundary pair: `S015` all three empty -> `true` in `P-034`; `S001` empty `dob` with non-empty `school` and `grade` -> `false` in `P-033`).
   - A student may read and save only `student.id == sess.EntityID`; any other student ID returns `403 Access denied` (boundary pair: `S001` in `P-046` vs `S002` in `P-043`).
   - A parent may read and save only a student ID present in `students` with `parent_id = sess.EntityID AND active = 1 AND deleted = 0`; omitting `student_id` on `GET` selects the first linked child, zero linked children returns `400 No student profile available`, and any unlinked student ID returns `403 Access denied` (boundary pairs: `S002` accepted in `P-036`, `P-055` vs `S003` refused in `P-037`, `P-044`; `P001` in `P-035` vs `P099` in `P-038`).
   - A teacher reads own record under both `teacher` and `student` keys and updates `first_name`, `last_name`, `email`, `phone`, `address` while leaving `subjects` unchanged (`P-039`, `P-056`, `P-057`).
   - A non-roster admin session has empty `UserType` and receives `400 No student profile available` on `GET` (`P-040`) and `403 Access denied` on `POST` with a student ID (`P-045`).
   - `POST /api/v1/user/profile` writes all 16 student columns from the payload (`updateStudentFields`), so omitted columns become empty strings (`P-058`, `P-059`, pinning KI-3).
4. **F-to-D tracker auto-assignment rule.** Saving a student via `POST /api/v1/user/profile` first writes any non-empty string values in `tracker_values` (keyed by integer center item ID) into `tracker_responses` (`item_type='global'`, `status='done'`), then runs `AutoAssignProfileTasks(studentID, grade)`:
   - For every active, non-deleted center item (`scope = 1`), skip if the student already has a non-empty latest response for that item ID OR already has a non-deleted personal item (`scope = 3`) with the same `name`.
   - Parse digits of `grade` as `gradeNum` (empty or non-numeric yields `0`). When `criteria` is empty, assign if and only if: `gradeNum == 0`, OR (name contains `"PSAT 8/9"` implies `gradeNum <= 9`), AND (name contains `"PSAT 10"` implies `gradeNum >= 10`), AND (name contains `"PSAT 11"` or `"NMSQT"` implies `gradeNum >= 11`), AND (category equals `"SAT"` implies `gradeNum >= 10`), AND (category equals `"AP"` implies `gradeNum >= 9`), with all other items assigned unconditionally.
   - Each assigned item is inserted as `scope = 3`, `type = 'task'`, `recurrence = 'none'`, `created_by = 'system'`, `owner_type = 'admin'`, `active = 1`.
   - Boundary cases exercised: grade 6 with 2 responded center items assigns 13 tasks (`P-048`) and re-saving does not create duplicates (`P-049`, `P-050`); grade 11 assigns 20 tasks including PSAT 10/11, SAT, AP and excluding PSAT 8/9 (`P-051`, `P-052`); blank grade (`gradeNum = 0`) assigns all 21 center items (`P-053`, `P-054`).
   - **Admin route contrast:** `POST /api/v1/student/profile` saves student (`profile_status = "final"` when `finalize: true`, else `"draft"`) and parent fields ONLY and creates zero system personal tasks (`P-066` to `P-068`).
5. **Dashboard roster (`/api/dashboard/my-students`).** Returns students with `active = 1` in caller scope (`P-026` to `P-031`). Server order for teachers is non-deterministic (unordered Go map iteration in `GetTeacherStudentIDs`), so the launcher sorts by `id`. Because the student lookup filters `active = 1` without `deleted = 0`, a soft-deleted student with `active = 1` remains in a teacher's roster (`P-116`, `P-117`, pinning KI-2).
6. **Directory `include_deleted` rule.** `GET /api/v1/directory` includes soft-deleted rows across all five tables if and only if the query parameter `include_deleted` equals the literal string `"1"`; any other value (including omitted or `"true"`) omits soft-deleted rows (boundary pair: `"1"` in `P-111` vs omitted in `P-109` and `"true"` in `P-110`).
7. **Password reset rules.** `POST /api/v1/password-reset` accepts `type` in the exact 3-element set `{students, parents, teachers}` (boundary pair: `students`/`parents`/`teachers` accepted in `P-077`, `P-082`, `P-083` vs `rooms` refused in `P-073`), requires non-empty `id` and `password` (`P-071`), requires `len(password) >= 4` (boundary pair: 3 chars `"abc"` refused in `P-072` vs 4 chars `"abcd"` accepted in `P-077`), returns `404` when the entity is absent (`P-074` to `P-076`), stores bcrypt hashes under lowercased `id`, and overwrites existing hashes (`P-078` to `P-081`).
8. **Entity CRUD (`POST /api/v1/data`) rules.**
   - Accepted `action` set: exactly `{save, delete}`; any other value returns `400 Unknown action` (boundary pair: `save`/`delete` in `P-095`, `P-104` vs `archive` in `P-086`).
   - Accepted `type` set: exactly `{students, parents, teachers, rooms, schedules}`; any other value returns `400 Unknown type` (boundary pair: all 5 accepted in `P-095` to `P-099` and `P-104` to `P-108` vs `users` refused in `P-088`, `P-103`).
   - `save` requires non-null `data` (`P-087`), non-empty `data.id` (`P-089`), immutable ID when `original_id` is non-empty (`P-090`), unique ID when `original_id` is empty (`409` on duplicate in `P-091`), and per-type required fields (`first_name` and `last_name` for people in `P-092`; `name` for rooms in `P-093`; `day_of_week`, `start_time`, and `end_time` for schedules in `P-094`). `save` is open to both LAN superadmins and cloud plain admins (`P-095` to `P-099`), and `saveEntity` preserves `deleted`, `deleted_at`, `deleted_by`, and `profile_status` regardless of any `deleted` key in `data` (`P-112` to `P-115`, `P-120`).
   - `delete` calls `SuperAdminSession`: every cloud-tunnel request receives `404` (`P-100` for cloud plain admin, `P-101` for a LAN superadmin cookie sent with `X-Forwarded-Prefix`), a LAN plain admin receives `403` (`P-119`), and a LAN superadmin sets `deleted = 1`, `deleted_at`, and `deleted_by` (`P-104` to `P-108`).
9. **Persistence across restart.** On startup, ClassGo re-imports the five entity tables from the configured CSV files, while local credentials in `users`, auto-assigned personal tasks in `task_items`, and responses in `tracker_responses` persist across stop and restart (`P-121` to `P-127`).

## Commands

- `cg-people status --json`, `cg-people serve`, and `cg-people stop` manage the isolated sandbox process. `stop` exits 0 even when already stopped.
- `cg-people gates ROLE SECTION --json` issues the requests in section `auth`, `admin-pages`, or `admin-api` as `ROLE`.
- `cg-people request ROLE METHOD PATH [JSON-BODY] --json` sends one HTTP request and prints its structured summary.
- `cg-people post ROLE PATH EXAMPLE --json` posts a worked JSON file from `examples/` (`examples/user-profile-save.json`, `examples/admin-profile-finalize.json`, `examples/data-save-student.json`, `examples/data-delete.json`, `examples/password-reset.json`).
- `cg-people page ROLE PATH --json` fetches a page route and summarizes its HTML title, headings, form buttons (excluding the Shell account switcher), `data-pfield` attributes, form input IDs, and inline `studentID`/`userType` variables.
- `cg-people profile-summary ROLE [QUERY] --json` calls `GET /api/v1/user/profile` and summarizes the 21 `tracker_items` as `tracker_item_count` and sorted `tracker_item_categories` while keeping all profile fields exact.
- `cg-people my-students ROLE --json` calls `GET /api/dashboard/my-students` and sorts the returned array by `id`.
- `cg-people directory ROLE [QUERY] --json` calls `GET /api/v1/directory` and reports per-table counts, soft-deleted IDs, and masked deletion metadata; `cg-people directory-item ROLE ENTITY ID [QUERY] --json` returns one full entity object from `/api/v1/directory`.
- `cg-people auto-tasks STUDENT_ID --json` reads SQLite `task_items` (`scope = 3`, `created_by = 'system'`) and global `tracker_responses` for `STUDENT_ID`.
- `cg-people record ENTITY ID --json` reads one row's key columns and deletion metadata from SQLite.
- `cg-people login-check EMAIL PASSWORD --json` posts `action="login"` to `/api/login` on LAN to verify password-reset credentials.
- `cg-people gotest . TEST` runs one cited root-package Go test in a scratch directory and prints `PASS TEST` or `FAIL TEST`.

## Coverage limits

The checks simulate Outpost SSO headers locally and do not run an Outpost
proxy, a browser JavaScript engine, Windows OS authentication, Outpost
bottom-up provisioning HTTP callbacks, or injected SQLite 500 errors. The LAN
plain-admin `403` branch on `/api/v1/data` `action="delete"` is covered by
citing ClassGo's own `TestDataDeleteIsLANOnly` (`P-119`), because the e2efake
build authenticates only the process owner (superadmin) on LAN.

## Assertions from real runs

### P-001

A fresh venue has no running app.

```console
$ cg-people status --json
{"running":false}
```
exit: 0

### P-002

Start on a random loopback port and authenticate the sandbox owner.

```console
$ cg-people serve
http://localhost:{PORT}/
```
exit: 0

### P-003

Serving again returns the running instance URL.

```console
$ cg-people serve
http://localhost:{PORT}/
```
exit: 0

### P-004

Status reports the running instance and bound port.

```console
$ cg-people status --json
{"running":true,"url":"http://localhost:{PORT}/"}
```
exit: 0

### P-005

Anonymous LAN callers receive 302 /login on all three RequireAuth People routes.

```console
$ cg-people gates anonymous auth --json
{"/api/dashboard/my-students":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/user/profile":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/profile":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-006

Forwarded anonymous callers receive the same 302 /login redirects.

```console
$ cg-people gates forwarded auth --json
{"/api/dashboard/my-students":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/user/profile":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/profile":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-007

Anonymous LAN callers receive 302 /admin/login on both RequireAdmin page routes.

```console
$ cg-people gates anonymous admin-pages --json
{"/admin/directory":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/profile?id=S001":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-008

Student callers receive 302 /admin/login on both RequireAdmin page routes.

```console
$ cg-people gates student admin-pages --json
{"/admin/directory":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/profile?id=S001":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-009

Parent callers receive 302 /admin/login on both RequireAdmin page routes.

```console
$ cg-people gates parent admin-pages --json
{"/admin/directory":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/profile?id=S001":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-010

Teacher callers receive 302 /admin/login on both RequireAdmin page routes.

```console
$ cg-people gates teacher admin-pages --json
{"/admin/directory":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/profile?id=S001":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-011

Anonymous LAN callers receive 401 JSON on all four RequireAdminAPI routes.

```console
$ cg-people gates anonymous admin-api --json
{"/api/v1/data":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/directory":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/password-reset":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/student/profile?id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### P-012

Forwarded anonymous callers receive 401 JSON on all four RequireAdminAPI routes.

```console
$ cg-people gates forwarded admin-api --json
{"/api/v1/data":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/directory":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/password-reset":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/student/profile?id=S001":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### P-013

Student callers receive 403 JSON on all four RequireAdminAPI routes.

```console
$ cg-people gates student admin-api --json
{"/api/v1/data":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/directory":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/password-reset":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/student/profile?id=S001":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### P-014

Parent callers receive 403 JSON on all four RequireAdminAPI routes.

```console
$ cg-people gates parent admin-api --json
{"/api/v1/data":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/directory":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/password-reset":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/student/profile?id=S001":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### P-015

Teacher callers receive 403 JSON on all four RequireAdminAPI routes.

```console
$ cg-people gates teacher admin-api --json
{"/api/v1/data":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/directory":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/password-reset":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/student/profile?id=S001":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### P-016

A signed cloud superadmin alias absent from the roster is rejected by Outpost SSO with 403 HTML on every admin API route.

```console
$ cg-people gates cloud-super admin-api --json
{"/api/v1/data":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/directory":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/password-reset":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/student/profile?id=S001":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}}
```
exit: 0

### P-017

Authenticated student GET /profile renders profile_standalone.html with the student sections and fields.

```console
$ cg-people page student /profile --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Edit","Cancel","Save","Cancel","Save Profile"],"headings":["My Profile","Personal Information","Parent / Guardian Information","High School Education","Notes"],"pfields":["s-first_name","s-last_name","s-dob","s-birthplace","s-years_in_us","s-first_language","s-email","s-phone","s-address","p-first_name","p-last_name","p-email","p-phone","p-email2","p-phone2","p-address","s-school","s-grade","s-previous_schools","s-courses_outside","s-notes"],"title":"People Spec - Profile","user_type_var":"student"},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-018

Authenticated parent GET /profile renders the parent layout with the child selector.

```console
$ cg-people page parent /profile --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Edit","Cancel","Save","Edit","Cancel","Save","Cancel","Save Profile"],"headings":["My Profile","Parent / Guardian","Child","Personal Information"],"input_ids":["profile-child-select"],"pfields":["p-first_name","p-last_name","p-email","p-phone","p-email2","p-phone2","p-address","s-first_name","s-last_name","s-email","s-phone","s-address"],"title":"People Spec - Profile","user_type_var":"parent"},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-019

Authenticated teacher GET /profile renders the compact teacher personal-information layout.

```console
$ cg-people page teacher /profile --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Edit","Cancel","Save","Cancel","Save Profile"],"headings":["My Profile","Personal Information"],"pfields":["s-first_name","s-last_name","s-email","s-phone","s-address"],"title":"People Spec - Profile","user_type_var":"teacher"},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-020

Authenticated non-roster LAN superadmin GET /profile renders 200 HTML with an empty userType binding.

```console
$ cg-people page owner /profile --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Edit","Cancel","Save","Cancel","Save Profile"],"headings":["My Profile","Personal Information"],"pfields":["s-first_name","s-last_name","s-email","s-phone","s-address"],"title":"People Spec - Profile","user_type_var":""},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-021

LAN superadmin GET /admin/directory redirects to /admin#data.

```console
$ cg-people page owner /admin/directory --json
{"cache":"no-cache, no-store, must-revalidate","location":"/admin#data","status":302,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-022

Cloud plain admin GET /admin/directory receives the same redirect to /admin#data.

```console
$ cg-people page admin /admin/directory --json
{"cache":"no-cache, no-store, must-revalidate","location":"/admin#data","status":302,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-023

Admin GET /admin/profile without ?id returns 400 text.

```console
$ cg-people page owner /admin/profile --json
{"body":"Student ID required","cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-024

LAN superadmin GET /admin/profile?id=S001 renders profile.html with student form controls and S001 binding.

```console
$ cg-people page owner '/admin/profile?id=S001' --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Print","Finalize","Save","Save Profile"],"headings":["Personal Information","Parent / Guardian Information","High School Education","Notes","Tracked Items"],"input_ids":["s-id","profile-date","s-first_name","s-last_name","s-dob","s-birthplace","s-years_in_us","s-first_language","s-email","s-phone","s-address","p-id","p-first_name","p-last_name","p-email","p-phone","p-email2","p-phone2","p-address","s-school","s-grade","s-previous_schools","s-courses_outside","s-notes"],"student_id_var":"S001","title":"People Spec - Student Profile"},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-025

Cloud plain admin GET /admin/profile?id=S001 renders the same admin student profile form.

```console
$ cg-people page admin '/admin/profile?id=S001' --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"page":{"buttons":["Print","Finalize","Save","Save Profile"],"headings":["Personal Information","Parent / Guardian Information","High School Education","Notes","Tracked Items"],"input_ids":["s-id","profile-date","s-first_name","s-last_name","s-dob","s-birthplace","s-years_in_us","s-first_language","s-email","s-phone","s-address","p-id","p-first_name","p-last_name","p-email","p-phone","p-email2","p-phone2","p-address","s-school","s-grade","s-previous_schools","s-courses_outside","s-notes"],"student_id_var":"S001","title":"People Spec - Student Profile"},"status":200,"type":"text/html; charset=utf-8"}
```
exit: 0

### P-026

Student GET /api/dashboard/my-students returns only self with embedded parent summary.

```console
$ cg-people my-students student --json
{"body":[{"email":"alice.s001@people.invalid","first_name":"Alice","grade":"6","id":"S001","last_name":"Wang","parent":{"email":"wei@example.com","id":"P001","name":"Wei Wang","phone":"555-1234"},"parent_id":"P001","phone":"","school":"Lincoln Middle"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-027

Student with no parent receives null parent in /api/dashboard/my-students.

```console
$ cg-people my-students student15 --json
{"body":[{"email":"nora.s015@people.invalid","first_name":"Nora","grade":"","id":"S015","last_name":"Lin","parent":null,"parent_id":"","phone":"","school":""}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-028

Parent GET /api/dashboard/my-students returns all linked active non-deleted children.

```console
$ cg-people my-students parent --json
{"body":[{"email":"alice.s001@people.invalid","first_name":"Alice","grade":"6","id":"S001","last_name":"Wang","parent":{"email":"wei@example.com","id":"P001","name":"Wei Wang","phone":"555-1234"},"parent_id":"P001","phone":"","school":"Lincoln Middle"},{"email":"","first_name":"Bob","grade":"8","id":"S002","last_name":"Wang","parent":{"email":"wei@example.com","id":"P001","name":"Wei Wang","phone":"555-1234"},"parent_id":"P001","phone":"","school":"Washington High"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-029

Parent with zero linked students receives an empty array from /api/dashboard/my-students.

```console
$ cg-people my-students parent99 --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-030

Teacher GET /api/dashboard/my-students returns the distinct active students across the teacher's schedules (sorted by ID by the launcher).

```console
$ cg-people my-students teacher --json
{"body":[{"email":"","first_name":"Carlos","grade":"7","id":"S003","last_name":"Garcia","parent":{"email":"maria@example.com","id":"P002","name":"Maria Garcia","phone":"555-5678"},"parent_id":"P002","phone":"","school":"Lincoln Middle"},{"email":"","first_name":"Diana","grade":"5","id":"S004","last_name":"Chen","parent":{"email":"david@example.com","id":"P003","name":"David Chen","phone":"555-9012"},"parent_id":"P003","phone":"","school":"Lincoln Elementary"},{"email":"","first_name":"Frank","grade":"7","id":"S006","last_name":"Miller","parent":{"email":"robert@example.com","id":"P005","name":"Robert Miller","phone":"555-7890"},"parent_id":"P005","phone":"","school":"Washington High"},{"email":"grace@example.com","first_name":"Grace","grade":"9","id":"S007","last_name":"Lee","parent":{"email":"jennifer@example.com","id":"P006","name":"Jennifer Lee","phone":"555-2345"},"parent_id":"P006","phone":"","school":"Washington High"},{"email":"","first_name":"Henry","grade":"4","id":"S008","last_name":"Kim","parent":{"email":"soo@example.com","id":"P007","name":"Soo Kim","phone":"555-6789"},"parent_id":"P007","phone":"555-3333","school":"Lincoln Elementary"},{"email":"","first_name":"Jack","grade":"6","id":"S010","last_name":"Brown","parent":{"email":"lisa@example.com","id":"P004","name":"Lisa Taylor","phone":"555-3456"},"parent_id":"P004","phone":"","school":"Lincoln Middle"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-031

Non-roster admin GET /api/dashboard/my-students returns an empty array.

```console
$ cg-people my-students owner --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-032

Unsupported HTTP method PUT on /api/v1/user/profile returns 405 Method not allowed.

```console
$ cg-people request student PUT /api/v1/user/profile --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-033

Student S001 GET /api/v1/user/profile returns student, parent, 21 center tracker items, empty tracker values and is_empty_profile=false (boundary near-miss: dob is empty but school and grade are non-empty).

```console
$ cg-people profile-summary student --json
{"body":{"children":null,"is_empty_profile":false,"ok":true,"parent":{"address":"","email":"wei@example.com","email2":"li.wang@example.com","first_name":"Wei","id":"P001","last_name":"Wang","phone":"555-1234","phone2":"555-1235"},"student":{"active":1,"address":"","birthplace":"China","courses_outside":"","dob":"","email":"alice.s001@people.invalid","first_language":"Mandarin","first_name":"Alice","grade":"6","id":"S001","last_name":"Wang","notes":"","parent_id":"P001","phone":"","previous_schools":"","profile_status":"","school":"Lincoln Middle","years_in_us":"6"},"tracker_item_categories":["AP","College Prep","Extracurricular","GPA","Math Competition","PSAT","Personal","SAT"],"tracker_item_count":21,"tracker_values":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-034

Student S015 GET /api/v1/user/profile returns is_empty_profile=true (dob, school and grade are all empty) and parent=null.

```console
$ cg-people profile-summary student15 --json
{"body":{"children":null,"is_empty_profile":true,"ok":true,"parent":null,"student":{"active":1,"address":"","birthplace":"","courses_outside":"","dob":"","email":"nora.s015@people.invalid","first_language":"","first_name":"Nora","grade":"","id":"S015","last_name":"Lin","notes":"","parent_id":"","phone":"","previous_schools":"","profile_status":"","school":"","years_in_us":""},"tracker_item_categories":["AP","College Prep","Extracurricular","GPA","Math Competition","PSAT","Personal","SAT"],"tracker_item_count":21,"tracker_values":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-035

Parent P001 GET /api/v1/user/profile without student_id defaults to the first linked child (S001) and includes children.

```console
$ cg-people profile-summary parent --json
{"body":{"children":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"is_empty_profile":false,"ok":true,"parent":{"address":"","email":"wei@example.com","email2":"li.wang@example.com","first_name":"Wei","id":"P001","last_name":"Wang","phone":"555-1234","phone2":"555-1235"},"student":{"active":1,"address":"","birthplace":"China","courses_outside":"","dob":"","email":"alice.s001@people.invalid","first_language":"Mandarin","first_name":"Alice","grade":"6","id":"S001","last_name":"Wang","notes":"","parent_id":"P001","phone":"","previous_schools":"","profile_status":"","school":"Lincoln Middle","years_in_us":"6"},"tracker_item_categories":["AP","College Prep","Extracurricular","GPA","Math Competition","PSAT","Personal","SAT"],"tracker_item_count":21,"tracker_values":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-036

Parent P001 GET /api/v1/user/profile?student_id=S002 reads the second linked child (boundary accepted).

```console
$ cg-people profile-summary parent '?student_id=S002' --json
{"body":{"children":[{"id":"S001","name":"Alice Wang"},{"id":"S002","name":"Bob Wang"}],"is_empty_profile":false,"ok":true,"parent":{"address":"","email":"wei@example.com","email2":"li.wang@example.com","first_name":"Wei","id":"P001","last_name":"Wang","phone":"555-1234","phone2":"555-1235"},"student":{"active":1,"address":"","birthplace":"USA","courses_outside":"","dob":"","email":"","first_language":"English","first_name":"Bob","grade":"8","id":"S002","last_name":"Wang","notes":"","parent_id":"P001","phone":"","previous_schools":"Lincoln Middle","profile_status":"","school":"Washington High","years_in_us":"8"},"tracker_item_categories":["AP","College Prep","Extracurricular","GPA","Math Competition","PSAT","Personal","SAT"],"tracker_item_count":21,"tracker_values":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-037

Parent P001 GET /api/v1/user/profile?student_id=S003 is refused with 403 Access denied (boundary refused: unlinked student).

```console
$ cg-people profile-summary parent '?student_id=S003' --json
{"body":{"error":"Access denied","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### P-038

Parent P099 with zero linked children receives 400 No student profile available.

```console
$ cg-people profile-summary parent99 --json
{"body":{"error":"No student profile available","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-039

Teacher T02 GET /api/v1/user/profile returns own teacher record under both teacher and student keys.

```console
$ cg-people profile-summary teacher --json
{"body":{"ok":true,"student":{"address":"","email":"johnson@example.com","first_name":"James","id":"T02","last_name":"Johnson","phone":"555-2222","subjects":"english;history"},"teacher":{"address":"","email":"johnson@example.com","first_name":"James","id":"T02","last_name":"Johnson","phone":"555-2222","subjects":"english;history"}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-040

Non-roster admin GET /api/v1/user/profile receives 400 No student profile available because admin sessions have empty UserType.

```console
$ cg-people profile-summary owner --json
{"body":{"error":"No student profile available","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-041

Malformed JSON on POST /api/v1/user/profile returns 400 Invalid request.

```console
$ cg-people request student POST /api/v1/user/profile '{' --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-042

Missing student.id on POST /api/v1/user/profile returns 400 Student ID required.

```console
$ cg-people request student POST /api/v1/user/profile '{"student":{}}' --json
{"body":{"error":"Student ID required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-043

Student S001 attempting to save another student (S002) via POST /api/v1/user/profile is refused with 403 Access denied.

```console
$ cg-people request student POST /api/v1/user/profile '{"student":{"id":"S002","first_name":"Bob","last_name":"Wang"}}' --json
{"body":{"error":"Access denied","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### P-044

Parent P001 attempting to save an unlinked student (S003) via POST /api/v1/user/profile is refused with 403 Access denied.

```console
$ cg-people request parent POST /api/v1/user/profile '{"student":{"id":"S003","first_name":"Carlos","last_name":"Garcia"}}' --json
{"body":{"error":"Access denied","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### P-045

Non-roster admin POST /api/v1/user/profile with a student ID is refused with 403 Access denied.

```console
$ cg-people request owner POST /api/v1/user/profile '{"student":{"id":"S001"}}' --json
{"body":{"error":"Access denied","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### P-046

Student S001 saves profile, parent address and two tracker values via examples/user-profile-save.json, triggering F-to-D auto-assignment.

```console
$ cg-people post student /api/v1/user/profile examples/user-profile-save.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-047

Re-reading S001 via GET /api/v1/user/profile shows draft status, updated fields, updated parent address and saved tracker_values.

```console
$ cg-people profile-summary student --json
{"body":{"children":null,"is_empty_profile":false,"ok":true,"parent":{"address":"100 Main St","email":"wei@example.com","email2":"li.wang@example.com","first_name":"Wei","id":"P001","last_name":"Wang","phone":"555-1234","phone2":"555-1235"},"student":{"active":1,"address":"100 Main St","birthplace":"China","courses_outside":"","dob":"2014-05-10","email":"alice.s001@people.invalid","first_language":"Mandarin","first_name":"Alice","grade":"6","id":"S001","last_name":"Wang","notes":"Updated via user profile","parent_id":"P001","phone":"555-0101","previous_schools":"","profile_status":"draft","school":"Lincoln Middle","years_in_us":"6"},"tracker_item_categories":["AP","College Prep","Extracurricular","GPA","Math Competition","PSAT","Personal","SAT"],"tracker_item_count":21,"tracker_values":{"1":"4.0","3":"1120"}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-048

F-to-D grade-6 auto-assign proof: S001 receives 13 system personal tasks (skipping responded items 1 and 3 and grade >= 9/10/11 items) and 2 global tracker_responses.

```console
$ cg-people auto-tasks S001 --json
{"count":13,"creators":["system"],"names":["AMC/AIME Score","Awards & Honors","Club Activities","College Major Interest","Favorite Subjects","Hobbies & Interests","Internship Update","Leadership Roles","Sports","Summer Experience","Talents & Instruments","Unweighted GPA Update","Volunteer Work"],"owner_types":["admin"],"recurrences":["none"],"responses":[{"item_id":1,"item_name":"Weighted GPA Update","notes":"4.0","status":"done"},{"item_id":3,"item_name":"PSAT 8/9 Score","notes":"1120","status":"done"}],"types":["task"]}
```
exit: 0

### P-049

Saving S001 again via examples/user-profile-save.json succeeds.

```console
$ cg-people post student /api/v1/user/profile examples/user-profile-save.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-050

Re-saving S001 does not duplicate auto-assigned personal tasks (still 13 system tasks), while appending response rows.

```console
$ cg-people auto-tasks S001 --json
{"count":13,"creators":["system"],"names":["AMC/AIME Score","Awards & Honors","Club Activities","College Major Interest","Favorite Subjects","Hobbies & Interests","Internship Update","Leadership Roles","Sports","Summer Experience","Talents & Instruments","Unweighted GPA Update","Volunteer Work"],"owner_types":["admin"],"recurrences":["none"],"responses":[{"item_id":1,"item_name":"Weighted GPA Update","notes":"4.0","status":"done"},{"item_id":1,"item_name":"Weighted GPA Update","notes":"4.0","status":"done"},{"item_id":3,"item_name":"PSAT 8/9 Score","notes":"1120","status":"done"},{"item_id":3,"item_name":"PSAT 8/9 Score","notes":"1120","status":"done"}],"types":["task"]}
```
exit: 0

### P-051

Grade-11 student S016 saves profile via POST /api/v1/user/profile.

```console
$ cg-people request student16 POST /api/v1/user/profile '{"student":{"id":"S016","first_name":"Owen","last_name":"Park","grade":"11","school":"Oak High","email":"owen.s016@people.invalid"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-052

F-to-D grade-11 boundary proof: S016 receives 20 system tasks including PSAT 10, PSAT 11 (NMSQT), SAT and AP, and excludes PSAT 8/9.

```console
$ cg-people auto-tasks S016 --json
{"count":20,"creators":["system"],"names":["AMC/AIME Score","AP Course (In-Progress)","AP Exam Score","Awards & Honors","Club Activities","College Major Interest","Favorite Subjects","Hobbies & Interests","Internship Update","Leadership Roles","PSAT 10 Score","PSAT 11 (NMSQT) Score","SAT Score (1st Attempt)","SAT Score (2nd Attempt)","Sports","Summer Experience","Talents & Instruments","Unweighted GPA Update","Volunteer Work","Weighted GPA Update"],"owner_types":["admin"],"recurrences":["none"],"responses":[],"types":["task"]}
```
exit: 0

### P-053

Blank-grade student S015 saves profile via POST /api/v1/user/profile.

```console
$ cg-people request student15 POST /api/v1/user/profile '{"student":{"id":"S015","first_name":"Nora","last_name":"Lin","grade":"","school":"","email":"nora.s015@people.invalid"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-054

F-to-D blank-grade (gradeNum=0) boundary proof: S015 receives all 21 center items as system personal tasks.

```console
$ cg-people auto-tasks S015 --json
{"count":21,"creators":["system"],"names":["AMC/AIME Score","AP Course (In-Progress)","AP Exam Score","Awards & Honors","Club Activities","College Major Interest","Favorite Subjects","Hobbies & Interests","Internship Update","Leadership Roles","PSAT 10 Score","PSAT 11 (NMSQT) Score","PSAT 8/9 Score","SAT Score (1st Attempt)","SAT Score (2nd Attempt)","Sports","Summer Experience","Talents & Instruments","Unweighted GPA Update","Volunteer Work","Weighted GPA Update"],"owner_types":["admin"],"recurrences":["none"],"responses":[],"types":["task"]}
```
exit: 0

### P-055

Parent P001 saves linked child S002 via POST /api/v1/user/profile.

```console
$ cg-people request parent POST /api/v1/user/profile '{"student":{"id":"S002","first_name":"Bob","last_name":"Wang","grade":"8","school":"Washington High","parent_id":"P001","notes":"Parent edit"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-056

Teacher T02 updates own phone and address via POST /api/v1/user/profile.

```console
$ cg-people request teacher POST /api/v1/user/profile '{"student":{"first_name":"James","last_name":"Johnson","email":"johnson@example.com","phone":"555-2299","address":"50 School Rd"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-057

Re-reading teacher T02 confirms phone and address persisted while subjects remain unchanged.

```console
$ cg-people profile-summary teacher --json
{"body":{"ok":true,"student":{"address":"50 School Rd","email":"johnson@example.com","first_name":"James","id":"T02","last_name":"Johnson","phone":"555-2299","subjects":"english;history"},"teacher":{"address":"50 School Rd","email":"johnson@example.com","first_name":"James","id":"T02","last_name":"Johnson","phone":"555-2299","subjects":"english;history"}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-058

Partial student payload on POST /api/v1/user/profile for S017 returns 200 (pins KI-3).

```console
$ cg-people request student17 POST /api/v1/user/profile '{"student":{"id":"S017"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-059

Inspecting S017 confirms omitted student columns were overwritten with empty strings (pins KI-3).

```console
$ cg-people record students S017 --json
[{"deleted":0,"deleted_by":"","first_name":"","grade":"","has_deleted_at":false,"last_name":"","profile_status":"draft","school":""}]
```
exit: 0

### P-060

Unsupported HTTP method DELETE on /api/v1/student/profile returns 405 Method not allowed.

```console
$ cg-people request owner DELETE /api/v1/student/profile --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-061

Admin GET /api/v1/student/profile without ?id returns 400 Student ID required.

```console
$ cg-people request owner GET /api/v1/student/profile --json
{"body":{"error":"Student ID required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-062

Admin GET /api/v1/student/profile with unknown ?id=S999 returns 404 Student not found.

```console
$ cg-people request owner GET '/api/v1/student/profile?id=S999' --json
{"body":{"error":"Student not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### P-063

Admin GET /api/v1/student/profile?id=S003 returns student S003 and linked parent P002.

```console
$ cg-people request owner GET '/api/v1/student/profile?id=S003' --json
{"body":{"ok":true,"parent":{"address":"","email":"maria@example.com","email2":"","first_name":"Maria","id":"P002","last_name":"Garcia","phone":"555-5678","phone2":""},"student":{"active":1,"address":"","birthplace":"Mexico","courses_outside":"","dob":"","email":"","first_language":"Spanish","first_name":"Carlos","grade":"7","id":"S003","last_name":"Garcia","notes":"","parent_id":"P002","phone":"","previous_schools":"","profile_status":"","school":"Lincoln Middle","years_in_us":"5"}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-064

Malformed JSON on POST /api/v1/student/profile returns 400 Invalid request.

```console
$ cg-people request owner POST /api/v1/student/profile '{' --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-065

Missing student.id on POST /api/v1/student/profile returns 400 Student ID required.

```console
$ cg-people request owner POST /api/v1/student/profile '{"student":{}}' --json
{"body":{"error":"Student ID required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-066

Cloud plain admin saves and finalizes S003 plus parent P002 via examples/admin-profile-finalize.json.

```console
$ cg-people post admin /api/v1/student/profile examples/admin-profile-finalize.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-067

Re-reading S003 confirms profile_status=final and updated student and parent fields.

```console
$ cg-people request owner GET '/api/v1/student/profile?id=S003' --json
{"body":{"ok":true,"parent":{"address":"200 Oak Ave","email":"maria@example.com","email2":"","first_name":"Maria","id":"P002","last_name":"Garcia","phone":"555-5679","phone2":""},"student":{"active":1,"address":"200 Oak Ave","birthplace":"Mexico","courses_outside":"","dob":"2013-08-20","email":"carlos.s003@people.invalid","first_language":"Spanish","first_name":"Carlos","grade":"7","id":"S003","last_name":"Garcia","notes":"Reviewed by admin","parent_id":"P002","phone":"555-0103","previous_schools":"","profile_status":"final","school":"Lincoln Middle","years_in_us":"5"}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-068

F-to-D contrast proof: saving S003 through the admin route POST /api/v1/student/profile creates zero auto-assigned system tasks.

```console
$ cg-people auto-tasks S003 --json
{"count":0,"creators":[],"names":[],"owner_types":[],"recurrences":[],"responses":[],"types":[]}
```
exit: 0

### P-069

Unsupported HTTP method GET on /api/v1/password-reset returns 405 Method not allowed.

```console
$ cg-people request owner GET /api/v1/password-reset --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-070

Malformed JSON on POST /api/v1/password-reset returns 400 Invalid request.

```console
$ cg-people request owner POST /api/v1/password-reset '{' --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-071

Empty id on POST /api/v1/password-reset returns 400 ID and password are required.

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"students","id":"","password":"abcd"}' --json
{"body":{"error":"ID and password are required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-072

3-character password on POST /api/v1/password-reset is refused with 400 (boundary refused: length < 4).

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"students","id":"S007","password":"abc"}' --json
{"body":{"error":"Password must be at least 4 characters","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-073

Non-user entity type rooms on POST /api/v1/password-reset is refused with 400 (boundary refused).

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"rooms","id":"R01","password":"abcd"}' --json
{"body":{"error":"Type must be students, parents, or teachers","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-074

Unknown student ID on POST /api/v1/password-reset returns 404 Student not found.

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"students","id":"S999","password":"abcd"}' --json
{"body":{"error":"Student not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### P-075

Unknown parent ID on POST /api/v1/password-reset returns 404 Parent not found.

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"parents","id":"P999","password":"abcd"}' --json
{"body":{"error":"Parent not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### P-076

Unknown teacher ID on POST /api/v1/password-reset returns 404 Teacher not found.

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"teachers","id":"T99","password":"abcd"}' --json
{"body":{"error":"Teacher not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### P-077

Cloud plain admin sets a 4-character password for S007 (boundary accepted: length == 4) and creates local username s007.

```console
$ cg-people request admin POST /api/v1/password-reset '{"type":"students","id":"S007","password":"abcd"}' --json
{"body":{"message":"Password set for Grace Lee (s007)","ok":true,"username":"s007"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-078

Local login via POST /api/login succeeds for grace@example.com with the 4-character password.

```console
$ cg-people login-check grace@example.com abcd --json
{"body":{"ok":true,"redirect":"/home","role":"user"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-079

LAN superadmin overwrites S007's password via examples/password-reset.json.

```console
$ cg-people post owner /api/v1/password-reset examples/password-reset.json --json
{"body":{"message":"Password set for Grace Lee (s007)","ok":true,"username":"s007"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-080

The previous password is now rejected with 401 Invalid credentials on /api/login.

```console
$ cg-people login-check grace@example.com abcd --json
{"body":{"error":"Invalid credentials","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}
```
exit: 0

### P-081

The new password succeeds on /api/login.

```console
$ cg-people login-check grace@example.com 'ResetPass123!' --json
{"body":{"ok":true,"redirect":"/home","role":"user"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-082

Admin sets a password for parent P002 (username p002).

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"parents","id":"P002","password":"ParentPass1!"}' --json
{"body":{"message":"Password set for Maria Garcia (p002)","ok":true,"username":"p002"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-083

Admin sets a password for teacher T01 (username t01).

```console
$ cg-people request owner POST /api/v1/password-reset '{"type":"teachers","id":"T01","password":"TeacherPass1!"}' --json
{"body":{"message":"Password set for Sarah Smith (t01)","ok":true,"username":"t01"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-084

Unsupported HTTP method GET on /api/v1/data returns 405 Method not allowed.

```console
$ cg-people request owner GET /api/v1/data --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-085

Malformed JSON on POST /api/v1/data returns 400 Invalid request.

```console
$ cg-people request owner POST /api/v1/data '{' --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-086

Unknown action archive on POST /api/v1/data returns 400 Unknown action.

```console
$ cg-people request owner POST /api/v1/data '{"action":"archive","type":"students"}' --json
{"body":{"error":"Unknown action","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-087

Null data on POST /api/v1/data action=save returns 400 Data is required.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"students","data":null}' --json
{"body":{"error":"Data is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-088

Unknown entity type users on POST /api/v1/data action=save returns 400 Unknown type.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"users","data":{"id":"U1"}}' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-089

Missing data.id on POST /api/v1/data action=save returns 400 ID is required.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"students","data":{"first_name":"No","last_name":"ID"}}' --json
{"body":{"error":"ID is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-090

Changing a record's ID (original_id != data.id) returns 400 Cannot change record ID.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"students","original_id":"S001","data":{"id":"S999","first_name":"Alice","last_name":"Wang"}}' --json
{"body":{"error":"Cannot change record ID","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-091

Creating with an existing ID (original_id empty) returns 409 Conflict.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"students","original_id":"","data":{"id":"S001","first_name":"Dup","last_name":"Student"}}' --json
{"body":{"error":"ID \"S001\" already exists. Please use a different ID.","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### P-092

Missing last_name for a student save returns 400 first_name and last_name are required.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"students","original_id":"","data":{"id":"S902","first_name":"OnlyFirst"}}' --json
{"body":{"error":"first_name and last_name are required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-093

Missing name for a room save returns 400 name is required.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"rooms","original_id":"","data":{"id":"R99"}}' --json
{"body":{"error":"name is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-094

Missing start_time and end_time for a schedule save returns 400.

```console
$ cg-people request owner POST /api/v1/data '{"action":"save","type":"schedules","original_id":"","data":{"id":"SCH99","day_of_week":"Monday"}}' --json
{"body":{"error":"day_of_week, start_time, and end_time are required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-095

Cloud plain admin creates student S901 via POST /api/v1/data and examples/data-save-student.json.

```console
$ cg-people post admin /api/v1/data examples/data-save-student.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-096

Cloud plain admin creates parent P901 via POST /api/v1/data.

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"parents","original_id":"","data":{"id":"P901","first_name":"Raj","last_name":"Nair","email":"raj.p901@people.invalid"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-097

Cloud plain admin creates teacher T91 via POST /api/v1/data.

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"teachers","original_id":"","data":{"id":"T91","first_name":"Sam","last_name":"Patel","email":"sam.t91@people.invalid","subjects":"physics"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-098

Cloud plain admin creates room R91 via POST /api/v1/data.

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"rooms","original_id":"","data":{"id":"R91","name":"Studio B","capacity":6}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-099

Cloud plain admin creates schedule SCH91 via POST /api/v1/data (default type=class).

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"schedules","original_id":"","data":{"id":"SCH91","day_of_week":"Saturday","start_time":"09:00","end_time":"10:00","teacher_id":"T91","room_id":"R91","subject":"physics","student_ids":"S901"}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-100

Cloud plain admin attempting POST /api/v1/data action=delete via examples/data-delete.json receives 404 (LAN-only superadmin gate).

```console
$ cg-people post admin /api/v1/data examples/data-delete.json --json
{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-101

LAN superadmin session cookie presented over the cloud tunnel receives 404 on action=delete.

```console
$ cg-people post owner-cloud /api/v1/data examples/data-delete.json --json
{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}
```
exit: 0

### P-102

LAN superadmin delete with empty id returns 400 ID is required.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"students","id":""}' --json
{"body":{"error":"ID is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-103

LAN superadmin delete with unknown type returns 400 Unknown type.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"users","id":"U1"}' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### P-104

LAN superadmin soft-deletes student S901 via examples/data-delete.json.

```console
$ cg-people post owner /api/v1/data examples/data-delete.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-105

LAN superadmin soft-deletes parent P901.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"parents","id":"P901"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-106

LAN superadmin soft-deletes teacher T91.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"teachers","id":"T91"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-107

LAN superadmin soft-deletes room R91.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"rooms","id":"R91"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-108

LAN superadmin soft-deletes schedule SCH91.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"schedules","id":"SCH91"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-109

Default GET /api/v1/directory (as cloud plain admin) omits all five soft-deleted rows.

```console
$ cg-people directory admin --json
{"body":{"counts":{"parents":9,"rooms":4,"schedules":11,"students":15,"teachers":4},"deleted_ids":{"parents":[],"rooms":[],"schedules":[],"students":[],"teachers":[]},"deleted_meta":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-110

GET /api/v1/directory?include_deleted=true omits soft-deleted rows (boundary refused: only literal '1' includes deleted rows).

```console
$ cg-people directory owner '?include_deleted=true' --json
{"body":{"counts":{"parents":9,"rooms":4,"schedules":11,"students":15,"teachers":4},"deleted_ids":{"parents":[],"rooms":[],"schedules":[],"students":[],"teachers":[]},"deleted_meta":{}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-111

GET /api/v1/directory?include_deleted=1 includes all five soft-deleted rows across all five tables with deleted_at and deleted_by.

```console
$ cg-people directory owner '?include_deleted=1' --json
{"body":{"counts":{"parents":10,"rooms":5,"schedules":12,"students":16,"teachers":5},"deleted_ids":{"parents":["P901"],"rooms":["R91"],"schedules":["SCH91"],"students":["S901"],"teachers":["T91"]},"deleted_meta":{"P901":{"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>"},"R91":{"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>"},"S901":{"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>"},"SCH91":{"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>"},"T91":{"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>"}}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-112

Cloud plain admin updates soft-deleted student S901 with deleted=false in data.

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"students","original_id":"S901","data":{"id":"S901","first_name":"Priya","last_name":"Nair-Edited","grade":"11","deleted":false}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-113

Inspecting S901 confirms last_name updated to Nair-Edited while deleted=1, deleted_at and deleted_by are preserved.

```console
$ cg-people record students S901 --json
[{"deleted":1,"deleted_by":"<OWNER>","first_name":"Priya","grade":"11","has_deleted_at":true,"last_name":"Nair-Edited","profile_status":"","school":""}]
```
exit: 0

### P-114

Cloud plain admin updates live finalized student S003 with deleted=true in data.

```console
$ cg-people request admin POST /api/v1/data '{"action":"save","type":"students","original_id":"S003","data":{"id":"S003","first_name":"Carlos","last_name":"Garcia","grade":"7","school":"Lincoln Middle","parent_id":"P002","deleted":true}}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-115

Inspecting S003 confirms deleted remains 0, deleted_at remains absent, and profile_status remains final.

```console
$ cg-people record students S003 --json
[{"deleted":0,"deleted_by":"","first_name":"Carlos","grade":"7","has_deleted_at":false,"last_name":"Garcia","profile_status":"final","school":"Lincoln Middle"}]
```
exit: 0

### P-116

LAN superadmin soft-deletes S004 to test teacher my-students filtering.

```console
$ cg-people request owner POST /api/v1/data '{"action":"delete","type":"students","id":"S004"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-117

Teacher T02 GET /api/dashboard/my-students still includes soft-deleted S004 because the query checks active=1 without deleted=0 (pins KI-2).

```console
$ cg-people my-students teacher --json
{"body":[{"email":"","first_name":"Carlos","grade":"7","id":"S003","last_name":"Garcia","parent":{"email":"maria@example.com","id":"P002","name":"Maria Garcia","phone":"555-5679"},"parent_id":"P002","phone":"","school":"Lincoln Middle"},{"email":"","first_name":"Diana","grade":"5","id":"S004","last_name":"Chen","parent":{"email":"david@example.com","id":"P003","name":"David Chen","phone":"555-9012"},"parent_id":"P003","phone":"","school":"Lincoln Elementary"},{"email":"","first_name":"Frank","grade":"7","id":"S006","last_name":"Miller","parent":{"email":"robert@example.com","id":"P005","name":"Robert Miller","phone":"555-7890"},"parent_id":"P005","phone":"","school":"Washington High"},{"email":"grace@example.com","first_name":"Grace","grade":"9","id":"S007","last_name":"Lee","parent":{"email":"jennifer@example.com","id":"P006","name":"Jennifer Lee","phone":"555-2345"},"parent_id":"P006","phone":"","school":"Washington High"},{"email":"","first_name":"Henry","grade":"4","id":"S008","last_name":"Kim","parent":{"email":"soo@example.com","id":"P007","name":"Soo Kim","phone":"555-6789"},"parent_id":"P007","phone":"555-3333","school":"Lincoln Elementary"},{"email":"","first_name":"Jack","grade":"6","id":"S010","last_name":"Brown","parent":{"email":"lisa@example.com","id":"P004","name":"Lisa Taylor","phone":"555-3456"},"parent_id":"P004","phone":"","school":"Lincoln Middle"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-118

GET /api/v1/directory?include_deleted=1 returns the full student JSON record for soft-deleted S901.

```console
$ cg-people directory-item owner students S901 '?include_deleted=1' --json
{"body":{"active":true,"address":"","birthplace":"","courses_outside":"","deleted":true,"deleted_at":"<TIMESTAMP>","deleted_by":"<OWNER>","dob":"","email":"","english_name":"","enroll_term":"","first_language":"","first_name":"Priya","grade":"11","graduation":"","id":"S901","last_name":"Nair-Edited","major":"","notes":"","package":"","parent_id":"","phone":"","previous_schools":"","profile_status":"","require_pin":false,"school":"","years_in_us":""},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-119

The cited Go test pins LAN plain-admin 403, cloud 404 and LAN superadmin 200 on /api/v1/data action=delete.

```console
$ cg-people gotest . TestDataDeleteIsLANOnly
PASS TestDataDeleteIsLANOnly
```
exit: 0

### P-120

The cited Go test pins saveEntity deletion-state preservation across all five entity tables.

```console
$ cg-people gotest . TestDataSaveKeepsDeletionState
PASS TestDataSaveKeepsDeletionState
```
exit: 0

### P-121

Stop the isolated app.

```console
$ cg-people stop
stopped
```
exit: 0

### P-122

After stopping, status reports running=false.

```console
$ cg-people status --json
{"running":false}
```
exit: 0

### P-123

Stopping when already stopped exits 0 and prints stopped.

```console
$ cg-people stop
stopped
```
exit: 0

### P-124

Restart the isolated app on the same state folder.

```console
$ cg-people serve
http://localhost:.../
```
exit: 0

### P-125

The reset password for S007 in the local users table survives restart.

```console
$ cg-people login-check grace@example.com 'ResetPass123!' --json
{"body":{"ok":true,"redirect":"/home","role":"user"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### P-126

Auto-assigned personal tasks and profile tracker responses for S001 survive restart.

```console
$ cg-people auto-tasks S001 --json
{"count":13,"creators":["system"],"names":["AMC/AIME Score","Awards & Honors","Club Activities","College Major Interest","Favorite Subjects","Hobbies & Interests","Internship Update","Leadership Roles","Sports","Summer Experience","Talents & Instruments","Unweighted GPA Update","Volunteer Work"],"owner_types":["admin"],"recurrences":["none"],"responses":[{"item_id":1,"item_name":"Weighted GPA Update","notes":"4.0","status":"done"},{"item_id":1,"item_name":"Weighted GPA Update","notes":"4.0","status":"done"},{"item_id":3,"item_name":"PSAT 8/9 Score","notes":"1120","status":"done"},{"item_id":3,"item_name":"PSAT 8/9 Score","notes":"1120","status":"done"}],"types":["task"]}
```
exit: 0

### P-127

Stop the isolated app at the end of the contract run.

```console
$ cg-people stop
stopped
```
exit: 0
