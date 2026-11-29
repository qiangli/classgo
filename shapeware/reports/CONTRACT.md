# Reports contract

Observed on the ClassGo Reports routes (app H in
[docs/sub-apps.md](../../docs/sub-apps.md)). The sibling view-only contract for
the student weekly summary card component lives in
[reports-weekly-summary](../reports-weekly-summary/CONTRACT.md).

## How assertions are judged

- Execute the assertions in order against one sandbox server and one synthetic
  state folder (`cg-reports` on PATH). Each `test`, `cert` or `mutate` run
  starts with a fresh temporary `HOME` and `TMPDIR`, and no server running.
- Assertions `R-001` and `R-002` verify the stopped state; `R-003` starts the
  sandbox server on a system-assigned loopback port; `R-060` stops and restarts
  it to verify SQLite persistence; `R-063` stops it at the end.
- `{PORT}` binds on first match and applies in later assertions. The judge
  rewrites loopback addresses to `localhost` before comparing.
- The launcher masks `created_at` and `updated_at` timestamps as `<TIMESTAMP>`
  after verifying `YYYY-MM-DD HH:MM:SS` format, and replaces any disposable
  per-run `.invalid` email address with `<ROLE_EMAIL>`.
- Every `--json` output is a single JSON object or array, closed (unless
  otherwise noted), and compared structurally. Text error bodies preserve the
  HTTP response text without trailing newlines.
- When a Go report builder derives an array from a Go map without a secondary
  sort (`hours_by_type`, `total_by_type`, and tied `completion_pct` rows in
  `teacher-biweekly-summary` / `teacher-monthly-summary`), the launcher sorts
  those entries deterministically by `type` or `(completion_pct, student_id)` so
  repeated runs are noise-free.

## Fixture and actors

The launcher seeds from the committed `data/csv.example` CSVs, assigns
disposable per-run `.invalid` emails to `S001`, `S003`, `P001`, `P002`, `T01`
and `T02`, and applies [scripts/seed/state.sql](scripts/seed/state.sql) on first
boot (clearing startup `SeedSampleData` task items and inserting fixed Feb 2026
attendance, teacher attendance, task items, tracker responses, audit flags,
time off, inactive student `S013` and deleted student `S014`).

| Launcher role | Session presented to ClassGo |
|---|---|
| `anonymous` | Direct unsigned LAN request |
| `forwarded` | `X-Forwarded-Prefix: /fixture/reports` with no signed user |
| `bad-cookie` | Direct LAN request with nonexistent `classgo_session` cookie |
| `unknown-sso` | Signed Outpost headers for an email absent from roster and config |
| `cloud-super` | Signed Outpost headers for a configured `superadmin` email absent from roster |
| `owner` | LAN superadmin cookie via `/admin/api/login` (`UserType: ""`, `EntityID: ""`) |
| `admin` | Signed Outpost headers for configured `admin` email (`UserType: ""`, `EntityID: ""`) |
| `lan-student`, `lan-parent`, `lan-teacher` | LAN cookies via `/api/login` for `S001`, `P001`, `T01` |
| `student`, `student3` | Signed Outpost headers for students `S001` (`Alice Wang`) and `S003` (`Carlos Garcia`) |
| `parent`, `parent2` | Signed Outpost headers for parents `P001` (`Wei Wang`) and `P002` (`Maria Garcia`) |
| `teacher`, `teacher2` | Signed Outpost headers for teachers `T01` (`Sarah Smith`) and `T02` (`James Johnson`) |

## Route and gate rules

| Route | Gate | Current behavior |
|---|---|---|
| `GET /reports` | `NoCache` + `RequireAuth` | Serves `reports.html` with `<base href>` (`/` on LAN, prefix on cloud) and role-filtered `<select id="report-select">`. |
| `GET /api/v1/reports/catalog` | `NoCache` + `RequireAuth` | Returns JSON array of `ReportDef` objects visible to caller's role. |
| `GET /api/v1/reports/data` | `NoCache` + `RequireAuth` | Executes role-allowed report builder for `type`, `from`, `to` and returns JSON. |
| `GET/POST/PUT/DELETE /api/v1/reports/subscriptions` | `NoCache` + `RequireAuth` | Lists, creates, updates and deletes user-scoped report subscriptions in SQLite. |

- **Authentication gate decision rule:** Every one of the four routes requires
  a valid `classgo_session` cookie (or a valid Outpost-signed identity that
  mints one). Any unauthenticated caller (`anonymous`, `forwarded`,
  `bad-cookie`) receives `302 Found` with `Location: /login` and
  `Cache-Control: no-cache, no-store, must-revalidate` on all four routes (both
  page and `/api/v1/reports/*`). Signed Outpost callers whose email is unknown
  or maps only to `superadmin` without a roster record receive `403` HTML from
  Outpost SSO before reaching the Reports handlers. Boundary pair: `bad-cookie`
  gets `302 /login` (`R-007`) and `unknown-sso` gets `403` (`R-008`), while
  `owner` and `admin` get `200` (`R-010`, `R-011`).
- **Role catalog decision rule:** `ReportsForRole(userType)` returns the exact
  ordered subset of the 14 reports whose `roles` contains `userType`, treating
  `""` as `"admin"`. No role sees reports of another role (an admin does not see
  teacher, parent or student reports). Boundary pair: `admin` receives the 7
  admin reports (`R-018`, `R-019`) and gets `403` on `student-weekly-summary`
  (`R-010`), while `student` receives the 2 student reports (`R-022`) and gets
  `200` on `student-weekly-summary` (`R-051`).

## Report data query and scoping rules

- **Allowed query parameters:** `/api/v1/reports/data` reads only `type`,
  `from` and `to`. Other query parameters (`student_id`, `teacher_id`,
  `format=csv`, `report`, `id`) are ignored: entity scoping always comes from
  the authenticated session, and responses are always `application/json` (CSV
  export in `reports.html` is client-side DOM table scraping only). Boundary
  pair: `student3` passing `type=student-weekly-summary&student_id=S001&format=csv`
  receives `200 application/json` scoped to `S003` (`R-052`), while omitting
  `type` returns `400 {"error":"Missing type parameter"}` (`R-023`).
- **Type validation rule:** `type` must be non-empty (`""` -> `400 Missing type
  parameter`, `R-024`) and present in `ReportsForRole(sess.UserType)`. Any
  `type` absent from the caller's role catalog—including an unknown name such as
  `nonexistent-report`—returns `403 {"error":"Not authorized for this report"}`
  (KI-3; `R-025` to `R-033`).
- **Default date range decision rule:** When either `from` or `to` is empty,
  the server uses current UTC time (`TZ=UTC` in launcher): if `type` contains
  `"daily"`, `from = to = today`; else if `type` contains `"weekly"` or
  `"biweekly"`, `from..to = WeekRange(now)` (ISO Monday..Sunday, including
  `teacher-biweekly-summary` per KI-4); else if `type` contains `"monthly"`,
  `from..to = MonthRange(now)` (first..last day of month); otherwise
  `WeekRange(now)` (`R-036`). Explicit `from` and `to` override defaults;
  inverted or malformed date strings are not rejected at the HTTP boundary and
  flow through to the underlying SQL/date helpers (`R-034`, `R-035`).
- **Entity scoping rules:**
  - **Teacher** (`teacher-weekly-hours`, `teacher-biweekly-summary`,
    `teacher-monthly-summary`, `teacher-timesheet`): scoped strictly to
    `sess.EntityID` (`T01` vs `T02` in `R-044` to `R-048`).
  - **Parent** (`parent-child-activity`): scoped strictly to active,
    non-deleted students (`active = 1 AND deleted = 0`) with `parent_id =
    sess.EntityID` (`P001` sees `S001`, `S002` and excludes deleted `S014`;
    `P002` sees `S003` and excludes inactive `S013`; `R-049`, `R-050`).
  - **Student** (`student-weekly-summary`, `student-monthly-progress`): scoped
    strictly to `sess.EntityID` (`S001` vs `S003` in `R-051` to `R-054`). Note
    `date_range` uses capitalized JSON keys `From` and `To`.
  - **Admin** (`admin-daily-attendance` merges student and teacher attendance
    and counts all flagged audits per KI-7; `admin-weekly-performance` includes
    all `deleted = 0` students in `no_shows`; `admin-teacher-workload` and
    `admin-staff-timesheet` include only `active = 1 AND deleted = 0` teachers,
    excluding `T04`; `R-037` to `R-043`).

## Subscription rules

- **Allowed HTTP methods:** `GET` (list), `POST` (create), `PUT` (update) and
  `DELETE` (delete). Other HTTP methods such as `PATCH` fall through the handler
  switch and return `200` with an empty body (`R-062`, KI-5).
- **Listing (`GET`):** Scoped to `WHERE user_id = ? AND user_type = ?` ordered
  by `created_at DESC`. Returns JSON `null` when empty (KI-6, `R-055`) or a
  JSON array of subscription objects. LAN `owner` and cloud `admin` both have
  empty `user_id` and `user_type` (`""`), so they share the admin bucket.
- **Creation (`POST`):** Decodes JSON body (`report_type`, `frequency`,
  `day_of_week`, `channel`); malformed JSON returns `400 {"error":"Invalid
  request"}` (`R-056`). `day_of_week` defaults to `"friday"` and `channel`
  defaults to `"email"` (`R-057`). Allowed `frequency` values are the closed
  set `{"weekly", "biweekly", "monthly"}`, and allowed `channel` values are
  the closed set `{"email", "text", "chat"}`, enforced by SQLite `CHECK`
  constraints returning `500` on invalid values (KI-5). Boundary pair:
  `frequency: "daily"` and `channel: "sms"` fail with `500` (`R-056`), while
  `examples/sub-teacher-weekly.json` (`weekly`, `email`) and `monthly` /
  `chat` succeed with `201 {"id": ...}` (`R-057`).
- **Update (`PUT`):** Decodes JSON body (`id`, `frequency`, `day_of_week`,
  `channel`, `active`); malformed JSON returns `400` (`R-058`). Valid updates
  return `200 {"ok":true}` and persist in SQLite (`R-058`, `R-060`).
- **Deletion (`DELETE`):** Requires integer query parameter `id` (missing or
  non-integer `id` returns `400 {"error":"Invalid id"}`, `R-059`). Deletes
  with `WHERE id = ? AND user_id = ? AND user_type = ?`: cross-user `DELETE`
  leaves the owner's subscription intact while still returning `200
  {"ok":true}` (`R-059`, KI-5); owner `DELETE` removes the row (`R-061`).

## Worked examples

- [examples/sub-teacher-weekly.json](examples/sub-teacher-weekly.json): `POST`
  create payload used in `R-057`.
- [examples/sub-update.json](examples/sub-update.json): `PUT` update payload
  used in `R-058`.

## Coverage limits

The checks use simulated Outpost headers and the e2efake sandbox build on
macOS loopback; they do not run the Outpost proxy, Windows/PAM OS auth, a live
browser (DOM rendering of `student-weekly-summary` is covered by
[reports-weekly-summary](../reports-weekly-summary/CONTRACT.md)), or real-time
gocron cron ticks (`internal/reports/reports_characterization_test.go` covers
background XLSX archive generation).

## Assertions from real runs

### R-001

A fresh venue has no running server.

```console
$ cg-reports status --json
{"running":false}
```
exit: 0

### R-002

Stopping when no server is running succeeds cleanly.

```console
$ cg-reports stop
stopped
```
exit: 0

### R-003

Start the sandbox server on a random loopback port and authenticate LAN actors.

```console
$ cg-reports serve
http://localhost:{PORT}/
```
exit: 0

### R-004

Serving again while running returns the same URL.

```console
$ cg-reports serve
http://localhost:{PORT}/
```
exit: 0

### R-005

Anonymous LAN callers receive `302 /login` with `NoCache` on all four Reports routes.

```console
$ cg-reports gates anonymous --json
{"/api/v1/reports/catalog":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/data?type=student-weekly-summary":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/subscriptions":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/reports":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-006

Unsigned cloud-tunnel callers receive the same `302 /login` redirects.

```console
$ cg-reports gates forwarded --json
{"/api/v1/reports/catalog":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/data?type=student-weekly-summary":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/subscriptions":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/reports":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-007

An invalid or nonexistent `classgo_session` cookie redirects to `/login`.

```console
$ cg-reports gates bad-cookie --json
{"/api/v1/reports/catalog":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/data?type=student-weekly-summary":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/api/v1/reports/subscriptions":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"},"/reports":{"cache":"no-cache, no-store, must-revalidate","location":"/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-008

Signed Outpost SSO with an unknown email is refused with `403` HTML on every route.

```console
$ cg-reports gates unknown-sso --json
{"/api/v1/reports/catalog":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/reports/data?type=student-weekly-summary":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/reports/subscriptions":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/reports":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-009

A signed `superadmin` email with no roster entity is barred over the cloud tunnel with `403` HTML.

```console
$ cg-reports gates cloud-super --json
{"/api/v1/reports/catalog":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/reports/data?type=student-weekly-summary":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/reports/subscriptions":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/reports":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-010

LAN `owner` reaches `/reports`, `/api/v1/reports/catalog` and `/api/v1/reports/subscriptions`, and receives `403` on a student report.

```console
$ cg-reports gates owner --json
{"/api/v1/reports/catalog":{"body":[{"description":"Full attendance log with check-in/out times, duration, open sessions, device breakdown","name":"Daily Attendance Record","roles":["admin"],"schedulable":false,"type":"admin-daily-attendance"},{"description":"Attendance trends, no-shows, new students, week-over-week comparison","name":"Weekly Center Performance","roles":["admin"],"schedulable":false,"type":"admin-weekly-performance"},{"description":"Per-teacher hours, classes, students, room utilization","name":"Teacher Workload & Utilization","roles":["admin"],"schedulable":false,"type":"admin-teacher-workload"},{"description":"Enrollment growth, completion rates, utilization, profile gaps","name":"Monthly Center Dashboard","roles":["admin"],"schedulable":false,"type":"admin-monthly-dashboard"},{"description":"Per-student composite score, at-risk identification, trends","name":"Student Engagement Scorecard","roles":["admin"],"schedulable":false,"type":"admin-engagement-scorecard"},{"description":"Fraud flags, device analysis, repeat offenders","name":"Audit & Compliance Log","roles":["admin"],"schedulable":false,"type":"admin-audit-compliance"},{"description":"Staff hours with time-off deductions for payroll reference","name":"Staff Timesheet","roles":["admin"],"schedulable":true,"type":"admin-staff-timesheet"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"/api/v1/reports/data?type=student-weekly-summary":{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/reports/subscriptions":{"body":null,"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"/reports":{"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-011

Cloud `admin` via Outpost SSO has the exact same catalog and gates as LAN `owner`.

```console
$ cg-reports gates admin --json
{"/api/v1/reports/catalog":{"body":[{"description":"Full attendance log with check-in/out times, duration, open sessions, device breakdown","name":"Daily Attendance Record","roles":["admin"],"schedulable":false,"type":"admin-daily-attendance"},{"description":"Attendance trends, no-shows, new students, week-over-week comparison","name":"Weekly Center Performance","roles":["admin"],"schedulable":false,"type":"admin-weekly-performance"},{"description":"Per-teacher hours, classes, students, room utilization","name":"Teacher Workload & Utilization","roles":["admin"],"schedulable":false,"type":"admin-teacher-workload"},{"description":"Enrollment growth, completion rates, utilization, profile gaps","name":"Monthly Center Dashboard","roles":["admin"],"schedulable":false,"type":"admin-monthly-dashboard"},{"description":"Per-student composite score, at-risk identification, trends","name":"Student Engagement Scorecard","roles":["admin"],"schedulable":false,"type":"admin-engagement-scorecard"},{"description":"Fraud flags, device analysis, repeat offenders","name":"Audit & Compliance Log","roles":["admin"],"schedulable":false,"type":"admin-audit-compliance"},{"description":"Staff hours with time-off deductions for payroll reference","name":"Staff Timesheet","roles":["admin"],"schedulable":true,"type":"admin-staff-timesheet"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"/api/v1/reports/data?type=student-weekly-summary":{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"/api/v1/reports/subscriptions":{"body":null,"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"/reports":{"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"text/html; charset=utf-8"}}
```
exit: 0

### R-012

`/reports` on LAN for `owner` renders `<base href="/">`, the title, weekly-summary script, subscriptions section and the 7 admin options.

```console
$ cg-reports page owner --json
{"base_href":"/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"Daily Attendance Record","value":"admin-daily-attendance"},{"label":"Weekly Center Performance","value":"admin-weekly-performance"},{"label":"Teacher Workload & Utilization","value":"admin-teacher-workload"},{"label":"Monthly Center Dashboard","value":"admin-monthly-dashboard"},{"label":"Student Engagement Scorecard","value":"admin-engagement-scorecard"},{"label":"Audit & Compliance Log","value":"admin-audit-compliance"},{"label":"Staff Timesheet","value":"admin-staff-timesheet"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-013

`/reports` over the cloud tunnel for `admin` sets `<base href="/fixture/reports/">` and renders the same 7 admin options.

```console
$ cg-reports page admin --json
{"base_href":"/fixture/reports/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"Daily Attendance Record","value":"admin-daily-attendance"},{"label":"Weekly Center Performance","value":"admin-weekly-performance"},{"label":"Teacher Workload & Utilization","value":"admin-teacher-workload"},{"label":"Monthly Center Dashboard","value":"admin-monthly-dashboard"},{"label":"Student Engagement Scorecard","value":"admin-engagement-scorecard"},{"label":"Audit & Compliance Log","value":"admin-audit-compliance"},{"label":"Staff Timesheet","value":"admin-staff-timesheet"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-014

`/reports` on LAN for `lan-student` renders `<base href="/">` and the 2 student options.

```console
$ cg-reports page lan-student --json
{"base_href":"/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"My Weekly Summary","value":"student-weekly-summary"},{"label":"My Monthly Progress","value":"student-monthly-progress"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-015

`/reports` over cloud for `student` sets `<base href="/fixture/reports/">` and renders the 2 student options.

```console
$ cg-reports page student --json
{"base_href":"/fixture/reports/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"My Weekly Summary","value":"student-weekly-summary"},{"label":"My Monthly Progress","value":"student-monthly-progress"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-016

`/reports` for `parent` renders the 1 parent option.

```console
$ cg-reports page parent --json
{"base_href":"/fixture/reports/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"Child Attendance & Progress","value":"parent-child-activity"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-017

`/reports` for `teacher` renders the 4 teacher options.

```console
$ cg-reports page teacher --json
{"base_href":"/fixture/reports/","cache":"no-cache, no-store, must-revalidate","has_subscriptions":true,"has_weekly_script":true,"location":null,"options":[{"label":"-- Select a report --","value":""},{"label":"Weekly Hours & Activity","value":"teacher-weekly-hours"},{"label":"Biweekly Student Summary","value":"teacher-biweekly-summary"},{"label":"Monthly Teaching Summary","value":"teacher-monthly-summary"},{"label":"My Timesheet","value":"teacher-timesheet"}],"status":200,"title":"Reports Spec - Reports","type":"text/html; charset=utf-8"}
```
exit: 0

### R-018

`GET /api/v1/reports/catalog` for `teacher` (SSO) returns the exact 4 teacher reports.

```console
$ cg-reports catalog teacher --json
{"body":[{"description":"Total hours taught, classes conducted, students served","name":"Weekly Hours & Activity","roles":["teacher"],"schedulable":false,"type":"teacher-weekly-hours"},{"description":"Per-student attendance and completion over 2 weeks","name":"Biweekly Student Summary","roles":["teacher"],"schedulable":false,"type":"teacher-biweekly-summary"},{"description":"Monthly hours with per-student breakdown","name":"Monthly Teaching Summary","roles":["teacher"],"schedulable":false,"type":"teacher-monthly-summary"},{"description":"Personal timesheet with scheduled hours and time off","name":"My Timesheet","roles":["teacher"],"schedulable":true,"type":"teacher-timesheet"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-019

`GET /api/v1/reports/catalog` for `lan-teacher` (LAN cookie) matches `teacher`.

```console
$ cg-reports catalog lan-teacher --json
{"body":[{"description":"Total hours taught, classes conducted, students served","name":"Weekly Hours & Activity","roles":["teacher"],"schedulable":false,"type":"teacher-weekly-hours"},{"description":"Per-student attendance and completion over 2 weeks","name":"Biweekly Student Summary","roles":["teacher"],"schedulable":false,"type":"teacher-biweekly-summary"},{"description":"Monthly hours with per-student breakdown","name":"Monthly Teaching Summary","roles":["teacher"],"schedulable":false,"type":"teacher-monthly-summary"},{"description":"Personal timesheet with scheduled hours and time off","name":"My Timesheet","roles":["teacher"],"schedulable":true,"type":"teacher-timesheet"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-020

`GET /api/v1/reports/catalog` for `parent` and `lan-parent` returns the exact 1 parent report (`schedulable: true`).

```console
$ cg-reports catalog parent --json
{"body":[{"description":"Per-child attendance, hours, task completion, upcoming tasks","name":"Child Attendance & Progress","roles":["parent"],"schedulable":true,"type":"parent-child-activity"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-021

`GET /api/v1/reports/catalog` for `lan-parent` matches `parent`.

```console
$ cg-reports catalog lan-parent --json
{"body":[{"description":"Per-child attendance, hours, task completion, upcoming tasks","name":"Child Attendance & Progress","roles":["parent"],"schedulable":true,"type":"parent-child-activity"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-022

`GET /api/v1/reports/catalog` for `student` and `lan-student` returns the exact 2 student reports.

```console
$ cg-reports catalog student --json
{"body":[{"description":"Days attended, hours, completion, streak","name":"My Weekly Summary","roles":["student"],"schedulable":false,"type":"student-weekly-summary"},{"description":"Monthly trends, category breakdown, engagement level","name":"My Monthly Progress","roles":["student"],"schedulable":false,"type":"student-monthly-progress"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-023

Omitting `type` on `/api/v1/reports/data` returns `400 Missing type parameter`.

```console
$ cg-reports request owner GET /api/v1/reports/data --json
{"body":{"error":"Missing type parameter"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### R-024

An empty `type=` parameter also returns `400 Missing type parameter`.

```console
$ cg-reports request owner GET '/api/v1/reports/data?type=' --json
{"body":{"error":"Missing type parameter"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### R-025

An unknown report type returns `403 Not authorized for this report` (KI-3).

```console
$ cg-reports request owner GET '/api/v1/reports/data?type=nonexistent-report' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-026

A student cannot request teacher reports.

```console
$ cg-reports request student GET '/api/v1/reports/data?type=teacher-weekly-hours' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-027

A student cannot request admin reports.

```console
$ cg-reports request student GET '/api/v1/reports/data?type=admin-daily-attendance' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-028

A parent cannot request student reports.

```console
$ cg-reports request parent GET '/api/v1/reports/data?type=student-weekly-summary' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-029

A parent cannot request admin reports.

```console
$ cg-reports request parent GET '/api/v1/reports/data?type=admin-staff-timesheet' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-030

A teacher cannot request student reports.

```console
$ cg-reports request teacher GET '/api/v1/reports/data?type=student-weekly-summary' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-031

A teacher cannot request admin reports.

```console
$ cg-reports request teacher GET '/api/v1/reports/data?type=admin-daily-attendance' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-032

An admin cannot request teacher-scoped reports via `/api/v1/reports/data`.

```console
$ cg-reports request owner GET '/api/v1/reports/data?type=teacher-weekly-hours' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-033

An admin cannot request parent-scoped reports via `/api/v1/reports/data`.

```console
$ cg-reports request admin GET '/api/v1/reports/data?type=parent-child-activity' --json
{"body":{"error":"Not authorized for this report"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}
```
exit: 0

### R-034

An inverted date range (`from > to`) returns `200` with zero matching rows.

```console
$ cg-reports report student 'type=student-weekly-summary&from=2026-02-20&to=2026-02-10' --json
{"body":{"completion_pct":0,"date_range":{"From":"2026-02-20","To":"2026-02-10"},"days_attended":0,"late_count":0,"streak":0,"student_id":"S001","student_name":"Alice Wang","tasks_completed":0,"tasks_total":0,"total_hours":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-035

A malformed `from` date is not rejected at the HTTP boundary and flows through to the query builders.

```console
$ cg-reports report student 'type=student-weekly-summary&from=bad-date&to=2026-02-15' --json
{"body":{"completion_pct":0,"date_range":{"From":"bad-date","To":"2026-02-15"},"days_attended":0,"late_count":0,"streak":2,"student_id":"S001","student_name":"Alice Wang","tasks_completed":0,"tasks_total":0,"total_hours":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-036

When `from` and `to` are omitted, UTC default ranges apply (`daily` -> today, `weekly`/`biweekly` -> `WeekRange` including KI-4, `monthly` -> `MonthRange`, other -> `WeekRange`).

```console
$ cg-reports default-ranges --json
{"admin-daily-attendance":"matches-utc-default","admin-monthly-dashboard":"matches-utc-default","admin-weekly-performance":"matches-utc-default","parent-child-activity":"matches-utc-default","teacher-biweekly-summary":"matches-utc-default"}
```
exit: 0

### R-037

Admin daily attendance (`2026-02-11`) merges teacher attendance (`T01`), flags open sessions (`S002`), compares with the prior week, and reports all flagged audits (KI-7).

```console
$ cg-reports report owner 'type=admin-daily-attendance&from=2026-02-11&to=2026-02-11' --json
{"body":{"avg_duration_mins":90,"date":"2026-02-11","device_breakdown":{"kiosk":2,"mobile":2},"fraud_flags":3,"open_session_list":[{"check_in":"2:05 PM","check_out":"","device_type":"kiosk","duration":"","duration_min":0,"student_id":"S002","student_name":"Bob Wang"}],"open_sessions":1,"prev_week_compare":{"delta_checkins":2,"delta_unique":2,"prev_checkins":1,"prev_unique":1},"records":[{"check_in":"2:05 PM","check_out":"","device_type":"kiosk","duration":"","duration_min":0,"student_id":"S002","student_name":"Bob Wang"},{"check_in":"2:00 PM","check_out":"4:00 PM","device_type":"mobile","duration":"2h 0m","duration_min":120,"student_id":"S001","student_name":"Alice Wang"},{"check_in":"10:00 AM","check_out":"11:00 AM","device_type":"mobile","duration":"1h 0m","duration_min":60,"student_id":"S003","student_name":"Carlos Garcia"},{"check_in":"8:45 AM","check_out":"4:15 PM","device_type":"kiosk","duration":"7h 30m","duration_min":450,"student_id":"T01","student_name":"Sarah Smith"}],"total_checkins":3,"total_checkouts":2,"unique_students":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-038

Admin weekly center performance (`2026-02-09`..`2026-02-15`) reports daily breakdown, consistent/sporadic counts, no-shows (all `deleted=0` students), new students and week-over-week deltas.

```console
$ cg-reports report owner 'type=admin-weekly-performance&from=2026-02-09&to=2026-02-15' --json
{"body":{"avg_daily_attendance":1.4,"by_day":[{"avg_mins":120.00000022351742,"checkins":1,"date":"2026-02-09","day_name":"Monday"},{"avg_mins":90,"checkins":1,"date":"2026-02-10","day_name":"Tuesday"},{"avg_mins":90,"checkins":3,"date":"2026-02-11","day_name":"Wednesday"},{"avg_mins":120.00000022351742,"checkins":1,"date":"2026-02-14","day_name":"Saturday"},{"avg_mins":90,"checkins":1,"date":"2026-02-15","day_name":"Sunday"}],"completion_rate":20,"consistent_count":1,"date_range":{"From":"2026-02-09","To":"2026-02-15"},"fraud_flag_count":3,"new_students":[{"id":"S002","name":"Bob Wang"},{"id":"S003","name":"Carlos Garcia"}],"no_shows":[{"id":"S004","name":"Diana Chen"},{"id":"S005","name":"Emma Taylor"},{"id":"S006","name":"Frank Miller"},{"id":"S007","name":"Grace Lee"},{"id":"S008","name":"Henry Kim"},{"id":"S009","name":"Ivy Patel"},{"id":"S010","name":"Jack Brown"},{"id":"S011","name":"Karen Davis"},{"id":"S012","name":"Leo Martinez"},{"id":"S013","name":"Inactive Garcia"}],"prev_week_compare":{"delta_checkins":4,"delta_unique":2,"prev_checkins":3,"prev_unique":1},"sporadic_count":1,"total_checkins":7,"unique_students":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-039

Admin teacher workload (`2026-02-09`..`2026-02-15`) reports active teachers (`T01`, `T02`, `T03`; excludes inactive `T04`) and room utilization.

```console
$ cg-reports report owner 'type=admin-teacher-workload&from=2026-02-09&to=2026-02-15' --json
{"body":{"date_range":{"From":"2026-02-09","To":"2026-02-15"},"rooms":[{"avg_enrolled":2,"capacity":6,"room_id":"R03","room_name":"Computer Lab","utilization_pct":33.33333333333333},{"avg_enrolled":2,"capacity":10,"room_id":"R04","room_name":"Conference Room","utilization_pct":20},{"avg_enrolled":2,"capacity":8,"room_id":"R01","room_name":"Main Room","utilization_pct":25},{"avg_enrolled":2,"capacity":3,"room_id":"R02","room_name":"Small Room","utilization_pct":66.66666666666666}],"teachers":[{"attended_count":0,"class_count":2,"enrolled_count":4,"tasks_created":0,"teacher_id":"T03","teacher_name":"Amy Zhang","total_hours":3},{"attended_count":1,"class_count":4,"enrolled_count":6,"tasks_created":1,"teacher_id":"T02","teacher_name":"James Johnson","total_hours":5.5},{"attended_count":2,"class_count":5,"enrolled_count":7,"tasks_created":3,"teacher_id":"T01","teacher_name":"Sarah Smith","total_hours":7}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-040

Admin monthly dashboard (`2026-02-01`..`2026-02-28`) reports weekly breakdown, inactive students and profile gaps.

```console
$ cg-reports report admin 'type=admin-monthly-dashboard&from=2026-02-01&to=2026-02-28' --json
{"body":{"avg_daily_attendance":1.25,"completion_rate":5.970149253731343,"date_range":{"From":"2026-02-01","To":"2026-02-28"},"fraud_flag_count":3,"inactive_students":7,"new_students":3,"profile_gaps":{"missing_dob":10,"missing_grade":0,"missing_parent":0,"parents_no_email":0,"total_students":10},"total_checkins":10,"unique_students":3,"weekly_breakdown":[{"checkins":3,"from":"2026-02-01","to":"2026-02-07","unique_students":1,"week_label":"Week 1"},{"checkins":6,"from":"2026-02-08","to":"2026-02-14","unique_students":3,"week_label":"Week 2"},{"checkins":1,"from":"2026-02-15","to":"2026-02-21","unique_students":1,"week_label":"Week 3"},{"checkins":0,"from":"2026-02-22","to":"2026-02-28","unique_students":0,"week_label":"Week 4"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-041

Admin engagement scorecard (`2026-02-09`..`2026-02-15`) ranks students ascending by composite score and marks the bottom quartile at-risk.

```console
$ cg-reports report owner 'type=admin-engagement-scorecard&from=2026-02-09&to=2026-02-15' --json
{"body":{"at_risk_count":3,"avg_score":12.865384618250223,"date_range":{"From":"2026-02-09","To":"2026-02-15"},"students":[{"at_risk":true,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"5","school":"Lincoln Elementary","student_id":"S004","student_name":"Diana Chen"},{"at_risk":true,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"6","school":"Lincoln Middle","student_id":"S005","student_name":"Emma Taylor"},{"at_risk":true,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"7","school":"Washington High","student_id":"S006","student_name":"Frank Miller"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"9","school":"Washington High","student_id":"S007","student_name":"Grace Lee"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"4","school":"Lincoln Elementary","student_id":"S008","student_name":"Henry Kim"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"8","school":"Lincoln Middle","student_id":"S009","student_name":"Ivy Patel"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"6","school":"Lincoln Middle","student_id":"S010","student_name":"Jack Brown"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"10","school":"Washington High","student_id":"S011","student_name":"Karen Davis"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"5","school":"Lincoln Elementary","student_id":"S012","student_name":"Leo Martinez"},{"at_risk":false,"attendance_score":0,"completion_score":0,"composite_score":0,"duration_score":0,"grade":"11","school":"Lincoln High","student_id":"S013","student_name":"Inactive Garcia"},{"at_risk":false,"attendance_score":20,"completion_score":0,"composite_score":8,"duration_score":0,"grade":"8","school":"Washington High","student_id":"S002","student_name":"Bob Wang"},{"at_risk":false,"attendance_score":40,"completion_score":100,"composite_score":68.5000000372529,"duration_score":62.500000186264515,"grade":"7","school":"Lincoln Middle","student_id":"S003","student_name":"Carlos Garcia"},{"at_risk":false,"attendance_score":80,"completion_score":100,"composite_score":90.75,"duration_score":93.75,"grade":"6","school":"Lincoln Middle","student_id":"S001","student_name":"Alice Wang"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-042

Admin audit compliance log (`2026-02-09`..`2026-02-15`) returns all flagged events (including the January row per KI-7) and repeat offenders within the requested dates.

```console
$ cg-reports report owner 'type=admin-audit-compliance&from=2026-02-09&to=2026-02-15' --json
{"body":{"date_range":{"From":"2026-02-09","To":"2026-02-15"},"flagged_events":[{"client_ip":"10.0.0.50","created_at":"<TIMESTAMP>","device_type":"mobile","flag_reason":"Same device checked in 3+ different students today","student_id":"S002","student_name":"Bob Wang"},{"client_ip":"10.0.0.50","created_at":"<TIMESTAMP>","device_type":"mobile","flag_reason":"Same device checked in multiple students within 5 minutes","student_id":"S002","student_name":"Bob Wang"},{"client_ip":"10.0.0.99","created_at":"<TIMESTAMP>","device_type":"mobile","flag_reason":"Same device checked in multiple students within 5 minutes","student_id":"S001","student_name":"Alice Wang"}],"repeat_offenders":[{"flag_count":2,"student_id":"S002","student_name":"Bob Wang"}],"total_flags":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-043

Admin staff timesheet (`2026-02-09`..`2026-02-15`) computes materialized scheduled hours, time-off deductions (`T01` 1.0h sick leave on `2026-02-11`), multi-type breakdown (`T02` `class` and `tutoring`) and weekly summaries for all active teachers.

```console
$ cg-reports report owner 'type=admin-staff-timesheet&from=2026-02-09&to=2026-02-15' --json
{"body":{"period":"2026-02-09 to 2026-02-15","staff":[{"days":[{"date":"2026-02-09","day_of_week":"Monday","hours_by_type":[{"hours":3,"type":"class"}],"net_hours":3,"scheduled_hours":3},{"date":"2026-02-10","day_of_week":"Tuesday","hours_by_type":[{"hours":1,"type":"class"}],"net_hours":1,"scheduled_hours":1},{"date":"2026-02-11","day_of_week":"Wednesday","hours_by_type":[{"hours":0.5,"type":"class"}],"net_hours":0.5,"scheduled_hours":1.5,"time_off":[{"created_at":"<TIMESTAMP>","created_by":"admin","date":"2026-02-11","hours":1,"id":1,"notes":"Synthetic appointment","schedule_type":"class","type":"sick","user_id":"T01","user_type":"teacher"}]},{"date":"2026-02-12","day_of_week":"Thursday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-13","day_of_week":"Friday","hours_by_type":[{"hours":1.5,"type":"class"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-14","day_of_week":"Saturday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-15","day_of_week":"Sunday","hours_by_type":null,"net_hours":0,"scheduled_hours":0}],"net_hours":6,"period":"2026-02-09 to 2026-02-15","teacher_id":"T01","teacher_name":"Sarah Smith","total_by_type":[{"hours":6,"type":"class"}],"total_scheduled":7,"total_time_off":1,"weekly_summary":[{"end_date":"2026-02-15","hours_by_type":[{"hours":6,"type":"class"}],"net_hours":6,"scheduled_hours":7,"start_date":"2026-02-09","time_off_hours":1,"week_number":7}]},{"days":[{"date":"2026-02-09","day_of_week":"Monday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-10","day_of_week":"Tuesday","hours_by_type":[{"hours":1.5,"type":"tutoring"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-11","day_of_week":"Wednesday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-12","day_of_week":"Thursday","hours_by_type":[{"hours":2.5,"type":"class"}],"net_hours":2.5,"scheduled_hours":2.5},{"date":"2026-02-13","day_of_week":"Friday","hours_by_type":[{"hours":1.5,"type":"class"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-14","day_of_week":"Saturday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-15","day_of_week":"Sunday","hours_by_type":null,"net_hours":0,"scheduled_hours":0}],"net_hours":5.5,"period":"2026-02-09 to 2026-02-15","teacher_id":"T02","teacher_name":"James Johnson","total_by_type":[{"hours":4,"type":"class"},{"hours":1.5,"type":"tutoring"}],"total_scheduled":5.5,"total_time_off":0,"weekly_summary":[{"end_date":"2026-02-15","hours_by_type":[{"hours":4,"type":"class"},{"hours":1.5,"type":"tutoring"}],"net_hours":5.5,"scheduled_hours":5.5,"start_date":"2026-02-09","time_off_hours":0,"week_number":7}]},{"days":[{"date":"2026-02-09","day_of_week":"Monday","hours_by_type":[{"hours":1.5,"type":"class"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-10","day_of_week":"Tuesday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-11","day_of_week":"Wednesday","hours_by_type":[{"hours":1.5,"type":"class"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-12","day_of_week":"Thursday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-13","day_of_week":"Friday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-14","day_of_week":"Saturday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-15","day_of_week":"Sunday","hours_by_type":null,"net_hours":0,"scheduled_hours":0}],"net_hours":3,"period":"2026-02-09 to 2026-02-15","teacher_id":"T03","teacher_name":"Amy Zhang","total_by_type":[{"hours":3,"type":"class"}],"total_scheduled":3,"total_time_off":0,"weekly_summary":[{"end_date":"2026-02-15","hours_by_type":[{"hours":3,"type":"class"}],"net_hours":3,"scheduled_hours":3,"start_date":"2026-02-09","time_off_hours":0,"week_number":7}]}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-044

Teacher weekly hours for `T01` (`2026-02-09`..`2026-02-15`) lists only `T01`'s 5 schedules, attended counts and absent student names.

```console
$ cg-reports report teacher 'type=teacher-weekly-hours&from=2026-02-09&to=2026-02-15' --json
{"body":{"class_count":5,"classes":[{"absent":["Bob Wang"],"attended":1,"day_of_week":"Monday","end_time":"17:00","enrolled":2,"room_name":"Main Room","schedule_id":"SCH001","start_time":"15:30","subject":"math"},{"absent":["Frank Miller","Ivy Patel"],"attended":0,"day_of_week":"Monday","end_time":"17:00","enrolled":2,"room_name":"Small Room","schedule_id":"SCH010","start_time":"15:30","subject":"math"},{"absent":["Henry Kim","Emma Taylor"],"attended":0,"day_of_week":"Tuesday","end_time":"16:00","enrolled":2,"room_name":"Main Room","schedule_id":"SCH008","start_time":"15:00","subject":"math"},{"absent":null,"attended":2,"day_of_week":"Wednesday","end_time":"17:00","enrolled":2,"room_name":"Main Room","schedule_id":"SCH002","start_time":"15:30","subject":"math"},{"absent":["Alice Wang","Carlos Garcia"],"attended":0,"day_of_week":"Friday","end_time":"16:30","enrolled":2,"room_name":"Computer Lab","schedule_id":"SCH005","start_time":"15:00","subject":"science"}],"date_range":{"From":"2026-02-09","To":"2026-02-15"},"teacher_id":"T01","teacher_name":"Sarah Smith","total_hours":7,"unique_students":7},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-045

Teacher weekly hours for `T02` is scoped strictly to `T02`'s 4 schedules.

```console
$ cg-reports report teacher2 'type=teacher-weekly-hours&from=2026-02-09&to=2026-02-15' --json
{"body":{"class_count":4,"classes":[{"absent":["Diana Chen"],"attended":1,"day_of_week":"Tuesday","end_time":"17:30","enrolled":2,"room_name":"Small Room","schedule_id":"SCH003","start_time":"16:00","subject":"english"},{"absent":["Henry Kim","Jack Brown"],"attended":0,"day_of_week":"Thursday","end_time":"16:00","enrolled":2,"room_name":"Conference Room","schedule_id":"SCH009","start_time":"15:00","subject":"reading"},{"absent":["Carlos Garcia","Diana Chen"],"attended":0,"day_of_week":"Thursday","end_time":"17:30","enrolled":2,"room_name":"Small Room","schedule_id":"SCH004","start_time":"16:00","subject":"english"},{"absent":["Grace Lee","Frank Miller"],"attended":0,"day_of_week":"Friday","end_time":"16:30","enrolled":2,"room_name":"Main Room","schedule_id":"SCH011","start_time":"15:00","subject":"english"}],"date_range":{"From":"2026-02-09","To":"2026-02-15"},"teacher_id":"T02","teacher_name":"James Johnson","total_hours":5.5,"unique_students":6},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-046

Teacher biweekly student summary for `T01` (`2026-02-02`..`2026-02-15`) scores `T01`'s 7 assigned students with trends and incomplete items.

```console
$ cg-reports report teacher 'type=teacher-biweekly-summary&from=2026-02-02&to=2026-02-15' --json
{"body":{"at_risk_count":5,"date_range":{"From":"2026-02-02","To":"2026-02-15"},"students":[{"at_risk":true,"completion_pct":0,"days_attended":1,"incomplete_items":1,"student_id":"S002","student_name":"Bob Wang","total_hours":0,"trend":"flat"},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S005","student_name":"Emma Taylor","total_hours":0,"trend":"flat"},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S006","student_name":"Frank Miller","total_hours":0,"trend":"flat"},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S008","student_name":"Henry Kim","total_hours":0,"trend":"flat"},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S009","student_name":"Ivy Patel","total_hours":0,"trend":"flat"},{"at_risk":false,"completion_pct":50,"days_attended":2,"incomplete_items":0,"student_id":"S003","student_name":"Carlos Garcia","total_hours":2.5000000074505806,"trend":"improving"},{"at_risk":false,"completion_pct":100,"days_attended":7,"incomplete_items":0,"student_id":"S001","student_name":"Alice Wang","total_hours":13.500000011175871,"trend":"improving"}],"teacher_id":"T01","teacher_name":"Sarah Smith"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-047

Teacher monthly summary for `T01` (`2026-02-01`..`2026-02-28`) returns weekly hours, student progress and class averages.

```console
$ cg-reports report teacher 'type=teacher-monthly-summary&from=2026-02-01&to=2026-02-28' --json
{"body":{"class_avg_attendance":17.857142857142858,"class_avg_completion":10,"date_range":{"From":"2026-02-01","To":"2026-02-28"},"students":[{"at_risk":true,"completion_pct":0,"days_attended":1,"incomplete_items":0,"student_id":"S002","student_name":"Bob Wang","total_hours":0,"trend":""},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S005","student_name":"Emma Taylor","total_hours":0,"trend":""},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S006","student_name":"Frank Miller","total_hours":0,"trend":""},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S008","student_name":"Henry Kim","total_hours":0,"trend":""},{"at_risk":true,"completion_pct":0,"days_attended":0,"incomplete_items":0,"student_id":"S009","student_name":"Ivy Patel","total_hours":0,"trend":""},{"at_risk":true,"completion_pct":20,"days_attended":2,"incomplete_items":0,"student_id":"S003","student_name":"Carlos Garcia","total_hours":2.5000000074505806,"trend":""},{"at_risk":false,"completion_pct":50,"days_attended":7,"incomplete_items":0,"student_id":"S001","student_name":"Alice Wang","total_hours":13.500000011175871,"trend":""}],"teacher_id":"T01","teacher_name":"Sarah Smith","total_hours":27,"weekly_hours":[{"hours":7,"week_label":"Week 1"},{"hours":7,"week_label":"Week 2"},{"hours":7,"week_label":"Week 3"},{"hours":7,"week_label":"Week 4"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-048

Teacher personal timesheet for `T02` returns only `T02`'s scheduled hours (`class` and `tutoring`), distinct from `T01`.

```console
$ cg-reports report teacher2 'type=teacher-timesheet&from=2026-02-09&to=2026-02-15' --json
{"body":{"days":[{"date":"2026-02-09","day_of_week":"Monday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-10","day_of_week":"Tuesday","hours_by_type":[{"hours":1.5,"type":"tutoring"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-11","day_of_week":"Wednesday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-12","day_of_week":"Thursday","hours_by_type":[{"hours":2.5,"type":"class"}],"net_hours":2.5,"scheduled_hours":2.5},{"date":"2026-02-13","day_of_week":"Friday","hours_by_type":[{"hours":1.5,"type":"class"}],"net_hours":1.5,"scheduled_hours":1.5},{"date":"2026-02-14","day_of_week":"Saturday","hours_by_type":null,"net_hours":0,"scheduled_hours":0},{"date":"2026-02-15","day_of_week":"Sunday","hours_by_type":null,"net_hours":0,"scheduled_hours":0}],"net_hours":5.5,"period":"2026-02-09 to 2026-02-15","teacher_id":"T02","teacher_name":"James Johnson","total_by_type":[{"hours":4,"type":"class"},{"hours":1.5,"type":"tutoring"}],"total_scheduled":5.5,"total_time_off":0,"weekly_summary":[{"end_date":"2026-02-15","hours_by_type":[{"hours":4,"type":"class"},{"hours":1.5,"type":"tutoring"}],"net_hours":5.5,"scheduled_hours":5.5,"start_date":"2026-02-09","time_off_hours":0,"week_number":7}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-049

Parent child activity for `P001` returns only `P001`'s active children (`S001`, `S002`), excluding deleted `S014` and other families' children.

```console
$ cg-reports report parent 'type=parent-child-activity&from=2026-02-09&to=2026-02-15' --json
{"body":{"children":[{"completion_pct":100,"daily_detail":[{"check_in":"10:00 AM","check_out":"11:30 AM","date":"2026-02-15","duration":"1h 30m"},{"check_in":"10:00 AM","check_out":"12:00 PM","date":"2026-02-14","duration":"2h 0m"},{"check_in":"2:00 PM","check_out":"4:00 PM","date":"2026-02-11","duration":"2h 0m"},{"check_in":"9:00 AM","check_out":"11:00 AM","date":"2026-02-09","duration":"2h 0m"}],"days_attended":4,"engagement_level":"Excellent","incomplete_items":null,"student_id":"S001","student_name":"Alice Wang","total_hours":7.5,"upcoming_tasks":[{"due_date":"2026-02-18","name":"Essay Outline","priority":"high"}]},{"completion_pct":0,"daily_detail":[{"check_in":"2:05 PM","check_out":"","date":"2026-02-11","duration":""}],"days_attended":1,"engagement_level":"Needs Attention","incomplete_items":[{"is_late":true,"name":"Science Lab Prep","status":"not_done"}],"student_id":"S002","student_name":"Bob Wang","total_hours":0,"upcoming_tasks":null}],"date_range":{"From":"2026-02-09","To":"2026-02-15"},"parent_id":"P001","parent_name":"Wei Wang"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-050

Parent child activity for `P002` returns only `S003`, excluding inactive `S013` and `P001`'s children.

```console
$ cg-reports report parent2 'type=parent-child-activity&from=2026-02-09&to=2026-02-15' --json
{"body":{"children":[{"completion_pct":100,"daily_detail":[{"check_in":"10:00 AM","check_out":"11:30 AM","date":"2026-02-10","duration":"1h 30m"}],"days_attended":1,"engagement_level":"Excellent","incomplete_items":null,"student_id":"S003","student_name":"Carlos Garcia","total_hours":1.5,"upcoming_tasks":[{"due_date":"2026-02-19","name":"Reading Chapter 4","priority":"medium"}]}],"date_range":{"From":"2026-02-09","To":"2026-02-15"},"parent_id":"P002","parent_name":"Maria Garcia"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-051

Student weekly summary for `S001` returns capitalized `date_range` (`From`/`To`), attendance, task completion, late count and streak.

```console
$ cg-reports report student 'type=student-weekly-summary&from=2026-02-09&to=2026-02-15' --json
{"body":{"completion_pct":100,"date_range":{"From":"2026-02-09","To":"2026-02-15"},"days_attended":4,"late_count":1,"streak":2,"student_id":"S001","student_name":"Alice Wang","tasks_completed":2,"tasks_total":2,"total_hours":7.5},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-052

Passing `student_id=S001&format=csv` as `student3` (`S003`) is ignored: the response stays `application/json` and strictly scoped to `S003`.

```console
$ cg-reports report student3 'type=student-weekly-summary&from=2026-02-09&to=2026-02-15&student_id=S001&format=csv' --json
{"body":{"completion_pct":100,"date_range":{"From":"2026-02-09","To":"2026-02-15"},"days_attended":2,"late_count":0,"streak":0,"student_id":"S003","student_name":"Carlos Garcia","tasks_completed":1,"tasks_total":1,"total_hours":2.5000000074505806},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-053

Student monthly progress for `S001` (`2026-02-01`..`2026-02-28`) includes `S001`'s `Math` and `Reflection` categories and weekly trend.

```console
$ cg-reports report student 'type=student-monthly-progress&from=2026-02-01&to=2026-02-28' --json
{"body":{"category_breakdown":[{"category":"Math","completion_pct":100},{"category":"Reflection","completion_pct":100}],"completion_pct":50,"date_range":{"From":"2026-02-01","To":"2026-02-28"},"days_attended":7,"engagement_level":"Good","student_id":"S001","student_name":"Alice Wang","total_hours":13.500000011175871,"weekly_trend":[{"completion_pct":50,"week_label":"Week 1"},{"completion_pct":66.66666666666666,"week_label":"Week 2"},{"completion_pct":0,"week_label":"Week 3"},{"completion_pct":0,"week_label":"Week 4"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-054

Student monthly progress for `S003` excludes `S001`'s `Math` item and reports only `Reflection`.

```console
$ cg-reports report student3 'type=student-monthly-progress&from=2026-02-01&to=2026-02-28' --json
{"body":{"category_breakdown":[{"category":"Reflection","completion_pct":100}],"completion_pct":20,"date_range":{"From":"2026-02-01","To":"2026-02-28"},"days_attended":2,"engagement_level":"Needs Attention","student_id":"S003","student_name":"Carlos Garcia","total_hours":2.5000000074505806,"weekly_trend":[{"completion_pct":0,"week_label":"Week 1"},{"completion_pct":50,"week_label":"Week 2"},{"completion_pct":0,"week_label":"Week 3"},{"completion_pct":0,"week_label":"Week 4"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-055

`GET /api/v1/reports/subscriptions` returns `null` when the caller has no subscriptions (KI-6).

```console
$ cg-reports request teacher GET /api/v1/reports/subscriptions --json
{"body":null,"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-056

`POST /api/v1/reports/subscriptions` returns `400` on invalid JSON and `500` on invalid `frequency` or `channel` (KI-5).

```console
$ cg-reports request teacher POST /api/v1/reports/subscriptions '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### R-057

Invalid `frequency` hits the SQLite CHECK constraint and returns `500` (KI-5).

```console
$ cg-reports request teacher POST /api/v1/reports/subscriptions '{"report_type":"teacher-timesheet","frequency":"daily"}' --json
{"body":{"error":"constraint failed: CHECK constraint failed: frequency IN ('weekly','biweekly','monthly') (275)"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### R-058

Invalid `channel` hits the SQLite CHECK constraint and returns `500` (KI-5).

```console
$ cg-reports request teacher POST /api/v1/reports/subscriptions '{"report_type":"teacher-timesheet","frequency":"weekly","channel":"sms"}' --json
{"body":{"error":"constraint failed: CHECK constraint failed: channel IN ('email','text','chat') (275)"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":500,"type":"application/json"}
```
exit: 0

### R-059

Creating a subscription from `examples/sub-teacher-weekly.json` returns `201 {"id": 1}`.

```console
$ cg-reports request teacher POST /api/v1/reports/subscriptions examples/sub-teacher-weekly.json --json
{"body":{"id":1},"cache":"no-cache, no-store, must-revalidate","location":null,"status":201,"type":"application/json"}
```
exit: 0

### R-060

Omitting `day_of_week` and `channel` defaults them to `"friday"` and `"email"`.

```console
$ cg-reports request parent POST /api/v1/reports/subscriptions '{"report_type":"parent-child-activity","frequency":"monthly"}' --json
{"body":{"id":2},"cache":"no-cache, no-store, must-revalidate","location":null,"status":201,"type":"application/json"}
```
exit: 0

### R-061

An admin subscription uses `biweekly`, `wednesday` and `chat`.

```console
$ cg-reports request owner POST /api/v1/reports/subscriptions '{"report_type":"admin-staff-timesheet","frequency":"biweekly","day_of_week":"wednesday","channel":"chat"}' --json
{"body":{"id":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":201,"type":"application/json"}
```
exit: 0

### R-062

`GET /api/v1/reports/subscriptions` returns only `teacher`'s own subscription; `teacher2` sees `null`.

```console
$ cg-reports request teacher GET /api/v1/reports/subscriptions --json
{"body":[{"active":true,"channel":"email","created_at":"<TIMESTAMP>","day_of_week":"friday","frequency":"weekly","id":1,"report_type":"teacher-timesheet","updated_at":"<TIMESTAMP>","user_id":"T01","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-063

`teacher2` does not see `T01`'s subscription.

```console
$ cg-reports request teacher2 GET /api/v1/reports/subscriptions --json
{"body":null,"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-064

`parent` sees only `P001`'s defaulted subscription.

```console
$ cg-reports request parent GET /api/v1/reports/subscriptions --json
{"body":[{"active":true,"channel":"email","created_at":"<TIMESTAMP>","day_of_week":"friday","frequency":"monthly","id":2,"report_type":"parent-child-activity","updated_at":"<TIMESTAMP>","user_id":"P001","user_type":"parent"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-065

`admin` (cloud SSO) sees the same `("", "")` subscription created by LAN `owner`.

```console
$ cg-reports request admin GET /api/v1/reports/subscriptions --json
{"body":[{"active":true,"channel":"chat","created_at":"<TIMESTAMP>","day_of_week":"wednesday","frequency":"biweekly","id":3,"report_type":"admin-staff-timesheet","updated_at":"<TIMESTAMP>","user_id":"","user_type":""}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-066

`PUT /api/v1/reports/subscriptions` returns `400` on invalid JSON.

```console
$ cg-reports request teacher PUT /api/v1/reports/subscriptions '{' --json
{"body":{"error":"Invalid request"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### R-067

`PUT /api/v1/reports/subscriptions` with `examples/sub-update.json` updates `frequency`, `day_of_week`, `channel` and `active`.

```console
$ cg-reports request teacher PUT /api/v1/reports/subscriptions examples/sub-update.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-068

`DELETE /api/v1/reports/subscriptions` requires an integer `id` query parameter (`400 Invalid id` when missing or non-numeric).

```console
$ cg-reports request teacher DELETE '/api/v1/reports/subscriptions?id=abc' --json
{"body":{"error":"Invalid id"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### R-069

A cross-user `DELETE` from `teacher2` for `id=1` returns `200 {"ok":true}` (KI-5) without deleting `T01`'s row.

```console
$ cg-reports request teacher2 DELETE '/api/v1/reports/subscriptions?id=1' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-070

The SQLite `report_subscriptions` table retains all three rows after the update and blocked cross-user delete.

```console
$ cg-reports subscriptions-db --json
[{"active":false,"channel":"text","day_of_week":"monday","frequency":"biweekly","id":1,"report_type":"teacher-timesheet","user_id":"T01","user_type":"teacher"},{"active":true,"channel":"email","day_of_week":"friday","frequency":"monthly","id":2,"report_type":"parent-child-activity","user_id":"P001","user_type":"parent"},{"active":true,"channel":"chat","day_of_week":"wednesday","frequency":"biweekly","id":3,"report_type":"admin-staff-timesheet","user_id":"","user_type":""}]
```
exit: 0

### R-071

An unsupported HTTP method (`PATCH`) on `/api/v1/reports/subscriptions` falls through with `200` and an empty body (KI-5).

```console
$ cg-reports request teacher PATCH /api/v1/reports/subscriptions --json
{"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":""}
```
exit: 0

### R-072

Stop the sandbox server and restart it against the same state folder.

```console
$ cg-reports stop
stopped
```
exit: 0

### R-073

Restarting `serve` restores the server on a new loopback port with SQLite state intact.

```console
$ cg-reports serve
http://localhost:.../
```
exit: 0

### R-074

`teacher`'s updated subscription survives the server restart.

```console
$ cg-reports request teacher GET /api/v1/reports/subscriptions --json
{"body":[{"active":false,"channel":"text","created_at":"<TIMESTAMP>","day_of_week":"monday","frequency":"biweekly","id":1,"report_type":"teacher-timesheet","updated_at":"<TIMESTAMP>","user_id":"T01","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-075

The owning `teacher` deletes `id=1`.

```console
$ cg-reports request teacher DELETE '/api/v1/reports/subscriptions?id=1' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-076

After deleting `id=1`, `teacher`'s subscription list is empty (`null`).

```console
$ cg-reports request teacher GET /api/v1/reports/subscriptions --json
{"body":null,"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### R-077

Stop the sandbox server at the end of the contract.

```console
$ cg-reports stop
stopped
```
exit: 0

### R-078

Confirm no server remains running.

```console
$ cg-reports status --json
{"running":false}
```
exit: 0
