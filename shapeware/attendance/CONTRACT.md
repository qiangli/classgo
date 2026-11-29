# Attendance records contract

Observed on the ClassGo Attendance records routes (app C in
[docs/sub-apps.md](../../docs/sub-apps.md)). Execute the assertions in order
against one synthetic state folder. Each test, certification or mutation run
starts with a fresh temporary home and state. No request follows redirects.

The system assigns the initial loopback port. HTTP summaries include status,
cache policy, location and media type. JSON objects are closed and compared
structurally. Text error bodies are preserved. The process owner's OS username
is masked as `<USER>`.

## Fixture and actors

Start with the committed sample CSVs in `data/csv.example/` and seed the
synthetic attendance, teacher attendance and metadata rows from
[the state fixture](scripts/seed/state.sql).

| Launcher role | Session presented to ClassGo |
|---|---|
| anonymous | Direct anonymous request with no session |
| forwarded | Forwarded prefix request with no trusted identity |
| student | Signed Outpost roster identity for S001 (Alice Wang) |
| teacher | Signed Outpost roster identity for T01 (Sarah Smith) |
| parent | Signed Outpost roster identity for P001 (Wei Wang) |
| admin | Signed Outpost identity for an ordinary admin in configuration |
| cloud-super | Signed Outpost identity for a superadmin alias absent from roster |
| owner | Process owner admin session from direct e2efake LAN login |

## Route and state rules

| Route | Gate | Current behavior |
|---|---|---|
| `/api/attendees` | Admin API gate | List student and teacher attendees ordered newest first. Unfiltered calls return today's check-ins; query parameters support date range and student/teacher/parent filtering. |
| `/api/attendees/metrics` | Admin API gate | Return attendance summary statistics and daily breakdown. Defaults to 7-day window ending today when from/to omitted. |
| `/api/v1/attendance/edit` | Admin API gate | POST JSON to correct check-in and/or check-out times on existing student or teacher attendance rows with audit logging. |

### Decision rules and boundary pairs

1. **Authorization gate**: The set of authorized roles is sessions with `Role == "admin"`.
   - Decision rule: The caller must present an active session with `Role == "admin"` (either a LAN OS admin or a verified cloud admin email from configuration). Anonymous requests receive 401 JSON; authenticated non-admin callers (student, teacher, parent, or superadmin alias barred from cloud elevation) receive 403.
   - Boundary pair: Accepted near-miss is a cloud admin session (exercised by A-010, A-020, A-025, A-042); refused near-miss is a signed teacher or student roster session (exercised by A-006, A-007, A-008).

2. **HTTP method for edit**: The set of allowed HTTP methods for `/api/v1/attendance/edit` is `{"POST"}`.
   - Decision rule: The request method must be POST. Any other HTTP method is rejected with 405 Method Not Allowed.
   - Boundary pair: Accepted method is `POST` (exercised by A-039); refused near-miss is `GET` (exercised by A-012).

3. **User type for edit**: The set of accepted user types is `{"student", "teacher"}`.
   - Decision rule: `user_type` must match `"student"` or `"teacher"` exactly.
   - Boundary pair: Accepted user type is `"teacher"` (exercised by A-043); refused near-miss is `"parent"` (exercised by A-029).

4. **Timestamp format for edit**: The set of accepted timestamp layouts in `parseEditTime` is `YYYY-MM-DD HH:MM[:SS]`.
   - Decision rule: After replacing `T` with a space and stripping trailing `Z` and timezone offsets, the string must match `2006-01-02 15:04:05` or `2006-01-02 15:04`.
   - Boundary pair: Accepted timestamp is `2024-02-01 09:15:00` (exercised by A-042); refused near-miss is `not-a-datetime` (exercised by A-033).

5. **Target attendance table**: The set of corrected tables is `{"attendance", "teacher_attendance"}`.
   - Decision rule: A request with `user_type: "student"` updates `attendance`; `user_type: "teacher"` updates `teacher_attendance`.
   - Boundary pair: Accepted student update (exercised by A-039, A-045); accepted teacher update (exercised by A-043, A-046).

6. **Attendance metadata linkage**: The set of student filters requiring `attendance_meta` joins is `{"student_id", "parent_id"}`.
   - Decision rule: Filtering by `student_id` or `parent_id` joins `attendance_meta`; attendance rows lacking metadata are omitted from results, and teacher rows are excluded.
   - Boundary pair: Accepted student row with metadata (exercised by A-016); refused student row without metadata (exercised by A-017).

7. **Timestamp sequence and bounds**:
   - Decision rule: `check_in_time` must not be in the future, and `check_out_time` must be on or after `check_in_time`.
   - Boundary pair: Accepted ordered timestamps (exercised by A-042); refused checkout before checkin (exercised by A-035).

8. **Checkout clearing**:
   - Decision rule: Supplying `check_out_time: ""` clears the check-out time to NULL; supplying `check_in_time: ""` is rejected with 400.
   - Boundary pair: Accepted check-out clear (exercised by A-041, A-044); refused check-in clear (exercised by A-032).

## Commands

- The `status --json`, `serve`, and `stop` verbs control the isolated process.
- The `gates ROLE --json` verb queries all three routes under the specified role.
- The `request ROLE METHOD PATH [BODY] --json` verb issues an arbitrary HTTP request.
- The `edit-file ROLE FILE --json` verb posts a JSON fixture file to `/api/v1/attendance/edit`.
- The `attendees ROLE QUERY --json` verb queries `/api/attendees` with optional parameters.
- The `metrics ROLE [QUERY] --json` verb queries `/api/attendees/metrics`.
- The `audit-log --json` verb returns the list of recorded edits from `attendance_edits`.
- The `attendance-row TABLE ID --json` verb inspects a raw attendance record from the database.

## Assertions from real runs

### A-001

A fresh venue has no running app.

```console
$ cg-attendance status --json
{"running":false}
```
exit: 0

### A-002

Start on a random local port and log in as the sandbox owner.

```console
$ cg-attendance serve
http://localhost:{PORT}/
```
exit: 0

### A-003

The app is running on the bound port.

```console
$ cg-attendance status --json
{"running":true,"url":"http://localhost:{PORT}/"}
```
exit: 0

### A-004

Anonymous LAN callers are rejected with 401 on all routes.

```console
$ cg-attendance gates anonymous --json
{"GET /api/attendees":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### A-005

Forwarded anonymous cloud callers receive the same 401 JSON.

```console
$ cg-attendance gates forwarded --json
{"GET /api/attendees":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### A-006

A signed student session is rejected with 403 on all routes.

```console
$ cg-attendance gates student --json
{"GET /api/attendees":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### A-007

A signed teacher session is rejected with 403 on all routes.

```console
$ cg-attendance gates teacher --json
{"GET /api/attendees":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### A-008

A signed parent session is rejected with 403 on all routes.

```console
$ cg-attendance gates parent --json
{"GET /api/attendees":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### A-009

A configured cloud superadmin absent from the roster is barred by SSO.

```console
$ cg-attendance gates cloud-super --json
{"GET /api/attendees":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"GET /api/attendees/metrics":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"POST /api/v1/attendance/edit":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}}
```
exit: 0

### A-010

A configured cloud admin passes authentication on all routes.

```console
$ cg-attendance gates admin --json
{"GET /api/attendees":{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"avg_duration_mins":0,"by_day":null,"day_count":0,"total_checkins":0,"total_checkouts":0,"unique_students":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"id is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}}
```
exit: 0

### A-011

The LAN owner admin passes authentication on all routes.

```console
$ cg-attendance gates owner --json
{"GET /api/attendees":{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"GET /api/attendees/metrics":{"body":{"avg_duration_mins":0,"by_day":null,"day_count":0,"total_checkins":0,"total_checkouts":0,"unique_students":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"},"POST /api/v1/attendance/edit":{"body":{"error":"id is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}}
```
exit: 0

### A-012

GET on /api/v1/attendance/edit returns 405 Method Not Allowed.

```console
$ cg-attendance request owner GET /api/v1/attendance/edit --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### A-013

Unfiltered attendees queries today's attendance, returning empty when none exist today.

```console
$ cg-attendance attendees owner '' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-014

Filter attendees by inclusive date range returns student and teacher records newest first.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-03' --json
{"body":[{"check_in_raw":"2024-02-03T14:00:00Z","check_in_time":"2:00 PM","check_out_raw":"2024-02-03T15:00:00Z","check_out_time":"3:00 PM","date":"2024-02-03","device_type":"mobile","duration":"1h 0m","duration_minutes":60,"id":4,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-02T09:15:00Z","check_in_time":"9:15 AM","check_out_raw":"","check_out_time":"","date":"2024-02-02","device_type":"kiosk","duration":"","duration_minutes":0,"id":3,"student_id":"S003","student_name":"Carlos Garcia"},{"check_in_raw":"2024-02-02T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"","check_out_time":"","date":"2024-02-02","device_type":"kiosk","duration":"","duration_minutes":0,"id":2,"student_id":"T02","student_name":"James Johnson","user_type":"teacher"},{"check_in_raw":"2024-02-01T10:00:00Z","check_in_time":"10:00 AM","check_out_raw":"2024-02-01T11:30:00Z","check_out_time":"11:30 AM","date":"2024-02-01","device_type":"mobile","duration":"1h 30m","duration_minutes":90,"id":2,"student_id":"S002","student_name":"Bob Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T08:45:00Z","check_in_time":"8:45 AM","check_out_raw":"2024-02-01T12:00:00Z","check_out_time":"12:00 PM","date":"2024-02-01","device_type":"kiosk","duration":"3h 15m","duration_minutes":195,"id":1,"student_id":"T01","student_name":"Sarah Smith","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-015

Filter attendees for a single day returns both staff and student check-ins for that date.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-01' --json
{"body":[{"check_in_raw":"2024-02-01T10:00:00Z","check_in_time":"10:00 AM","check_out_raw":"2024-02-01T11:30:00Z","check_out_time":"11:30 AM","date":"2024-02-01","device_type":"mobile","duration":"1h 30m","duration_minutes":90,"id":2,"student_id":"S002","student_name":"Bob Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T08:45:00Z","check_in_time":"8:45 AM","check_out_raw":"2024-02-01T12:00:00Z","check_out_time":"12:00 PM","date":"2024-02-01","device_type":"kiosk","duration":"3h 15m","duration_minutes":195,"id":1,"student_id":"T01","student_name":"Sarah Smith","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-016

Filter by student_id finds records with matching attendance_meta linkage and excludes teacher rows.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-03&student_id=S001' --json
{"body":[{"check_in_raw":"2024-02-03T14:00:00Z","check_in_time":"2:00 PM","check_out_raw":"2024-02-03T15:00:00Z","check_out_time":"3:00 PM","date":"2024-02-03","device_type":"mobile","duration":"1h 0m","duration_minutes":60,"id":4,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-017

Filter by student_id returns empty when attendance rows lack attendance_meta records.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-03&student_id=S002' --json
{"body":[],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-018

Filter by parent_id resolves students of that parent via attendance_meta.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-03&parent_id=P001' --json
{"body":[{"check_in_raw":"2024-02-03T14:00:00Z","check_in_time":"2:00 PM","check_out_raw":"2024-02-03T15:00:00Z","check_out_time":"3:00 PM","date":"2024-02-03","device_type":"mobile","duration":"1h 0m","duration_minutes":60,"id":4,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-019

Filter by teacher_id returns class attendees taught by that teacher plus the teacher's own attendance.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-03&teacher_id=T01' --json
{"body":[{"check_in_raw":"2024-02-03T14:00:00Z","check_in_time":"2:00 PM","check_out_raw":"2024-02-03T15:00:00Z","check_out_time":"3:00 PM","date":"2024-02-03","device_type":"mobile","duration":"1h 0m","duration_minutes":60,"id":4,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T08:45:00Z","check_in_time":"8:45 AM","check_out_raw":"2024-02-01T12:00:00Z","check_out_time":"12:00 PM","date":"2024-02-01","device_type":"kiosk","duration":"3h 15m","duration_minutes":195,"id":1,"student_id":"T01","student_name":"Sarah Smith","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-020

A cloud admin session can retrieve attendance records.

```console
$ cg-attendance attendees admin 'from=2024-02-01&to=2024-02-03' --json
{"body":[{"check_in_raw":"2024-02-03T14:00:00Z","check_in_time":"2:00 PM","check_out_raw":"2024-02-03T15:00:00Z","check_out_time":"3:00 PM","date":"2024-02-03","device_type":"mobile","duration":"1h 0m","duration_minutes":60,"id":4,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-02T09:15:00Z","check_in_time":"9:15 AM","check_out_raw":"","check_out_time":"","date":"2024-02-02","device_type":"kiosk","duration":"","duration_minutes":0,"id":3,"student_id":"S003","student_name":"Carlos Garcia"},{"check_in_raw":"2024-02-02T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"","check_out_time":"","date":"2024-02-02","device_type":"kiosk","duration":"","duration_minutes":0,"id":2,"student_id":"T02","student_name":"James Johnson","user_type":"teacher"},{"check_in_raw":"2024-02-01T10:00:00Z","check_in_time":"10:00 AM","check_out_raw":"2024-02-01T11:30:00Z","check_out_time":"11:30 AM","date":"2024-02-01","device_type":"mobile","duration":"1h 30m","duration_minutes":90,"id":2,"student_id":"S002","student_name":"Bob Wang"},{"check_in_raw":"2024-02-01T09:00:00Z","check_in_time":"9:00 AM","check_out_raw":"2024-02-01T09:30:00Z","check_out_time":"9:30 AM","date":"2024-02-01","device_type":"kiosk","duration":"30m","duration_minutes":30,"id":1,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T08:45:00Z","check_in_time":"8:45 AM","check_out_raw":"2024-02-01T12:00:00Z","check_out_time":"12:00 PM","date":"2024-02-01","device_type":"kiosk","duration":"3h 15m","duration_minutes":195,"id":1,"student_id":"T01","student_name":"Sarah Smith","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-021

Default attendance metrics cover the last 7 days ending today, returning zero totals when empty.

```console
$ cg-attendance metrics owner --json
{"body":{"avg_duration_mins":0,"by_day":null,"day_count":0,"total_checkins":0,"total_checkouts":0,"unique_students":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-022

Explicit date range computes summary metrics and per-day breakdown for student check-ins.

```console
$ cg-attendance metrics owner 'from=2024-02-01&to=2024-02-03' --json
{"body":{"avg_duration_mins":60,"by_day":[{"avg_mins":60,"checkins":2,"checkouts":2,"date":"2024-02-01"},{"avg_mins":0,"checkins":1,"checkouts":0,"date":"2024-02-02"},{"avg_mins":60,"checkins":1,"checkouts":1,"date":"2024-02-03"}],"day_count":3,"total_checkins":4,"total_checkouts":3,"unique_students":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-023

Single-day metrics calculate student check-ins and average duration for that day.

```console
$ cg-attendance metrics owner 'from=2024-02-01&to=2024-02-01' --json
{"body":{"avg_duration_mins":60,"by_day":[{"avg_mins":60,"checkins":2,"checkouts":2,"date":"2024-02-01"}],"day_count":1,"total_checkins":2,"total_checkouts":2,"unique_students":2},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-024

Date range with no check-ins returns zero statistics and null daily breakdown.

```console
$ cg-attendance metrics owner 'from=2024-02-10&to=2024-02-15' --json
{"body":{"avg_duration_mins":0,"by_day":null,"day_count":0,"total_checkins":0,"total_checkouts":0,"unique_students":0},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-025

A cloud admin session can retrieve attendance metrics.

```console
$ cg-attendance metrics admin 'from=2024-02-01&to=2024-02-03' --json
{"body":{"avg_duration_mins":60,"by_day":[{"avg_mins":60,"checkins":2,"checkouts":2,"date":"2024-02-01"},{"avg_mins":0,"checkins":1,"checkouts":0,"date":"2024-02-02"},{"avg_mins":60,"checkins":1,"checkouts":1,"date":"2024-02-03"}],"day_count":3,"total_checkins":4,"total_checkouts":3,"unique_students":3},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-026

Malformed JSON in edit payload is rejected with 400.

```console
$ cg-attendance request owner POST /api/v1/attendance/edit '{' --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-027

An edit request with non-positive ID zero is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-invalid-id.json --json
{"body":{"error":"id is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-028

An edit request with negative ID is rejected with 400.

```console
$ cg-attendance request owner POST /api/v1/attendance/edit '{"id":-1,"user_type":"student","reason":"test"}' --json
{"body":{"error":"id is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-029

An edit request with invalid user_type is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-invalid-user.json --json
{"body":{"error":"user_type must be 'student' or 'teacher'","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-030

An edit request missing both check_in_time and check_out_time is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-missing-times.json --json
{"body":{"error":"Provide check_in_time and/or check_out_time","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-031

An edit request with empty reason is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-empty-reason.json --json
{"body":{"error":"Reason is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-032

Attempting to clear check_in_time with empty string is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-clear-checkin.json --json
{"body":{"error":"check_in_time cannot be cleared","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-033

An unparseable check_in_time is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-unparseable-time.json --json
{"body":{"error":"Invalid check_in_time: expected YYYY-MM-DD HH:MM[:SS]","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-034

An unparseable check_out_time is rejected with 400.

```console
$ cg-attendance request owner POST /api/v1/attendance/edit '{"id":1,"user_type":"student","check_out_time":"bad-time","reason":"test"}' --json
{"body":{"error":"Invalid check_out_time: expected YYYY-MM-DD HH:MM[:SS]","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-035

A check_out_time preceding check_in_time is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-unordered-times.json --json
{"body":{"error":"check_out_time must be on or after check_in_time","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-036

A check_in_time in the future is rejected with 400.

```console
$ cg-attendance edit-file owner examples/edit-future-time.json --json
{"body":{"error":"check_in_time cannot be in the future","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-037

An edit request for a nonexistent row ID is rejected with 404.

```console
$ cg-attendance edit-file owner examples/edit-nonexistent-id.json --json
{"body":{"error":"Attendance row not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### A-038

Submitting an edit with values matching current record returns 400 No changes provided.

```console
$ cg-attendance edit-file owner examples/edit-no-changes.json --json
{"body":{"error":"No changes provided","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### A-039

Update student check-in time only succeeds with 200.

```console
$ cg-attendance edit-file owner examples/edit-student-checkin.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-040

Update student check-out time on previously open session succeeds with 200.

```console
$ cg-attendance edit-file owner examples/edit-student-checkout.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-041

Clear student check-out time with empty string sets check_out_time to NULL.

```console
$ cg-attendance edit-file owner examples/edit-student-clear-checkout.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-042

Cloud admin updates both student check-in and check-out times.

```console
$ cg-attendance edit-file admin examples/edit-student-both.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-043

Update teacher check-in and check-out times in teacher_attendance table.

```console
$ cg-attendance edit-file owner examples/edit-teacher-both.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-044

Clear teacher check-out time in teacher_attendance table.

```console
$ cg-attendance edit-file owner examples/edit-teacher-clear-checkout.json --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-045

Database row in attendance table reflects updated timestamps.

```console
$ cg-attendance attendance-row attendance 1 --json
{"check_in_time":"2024-02-01 09:15:00","check_out_time":"2024-02-01 10:00:00","device_type":"kiosk","id":1,"student_id":"S001","student_name":"Alice Wang"}
```
exit: 0

### A-046

Database row in teacher_attendance table reflects updated check-in and cleared check-out.

```console
$ cg-attendance attendance-row teacher_attendance 1 --json
{"check_in_time":"2024-02-01 08:30:00","check_out_time":null,"device_type":"kiosk","id":1,"teacher_id":"T01","teacher_name":"Sarah Smith"}
```
exit: 0

### A-047

Attendee query reflects modified durations and flags edited rows with edited true.

```console
$ cg-attendance attendees owner 'from=2024-02-01&to=2024-02-01' --json
{"body":[{"check_in_raw":"2024-02-01T10:00:00Z","check_in_time":"10:00 AM","check_out_raw":"","check_out_time":"","date":"2024-02-01","device_type":"mobile","duration":"","duration_minutes":0,"edited":true,"id":2,"student_id":"S002","student_name":"Bob Wang"},{"check_in_raw":"2024-02-01T09:15:00Z","check_in_time":"9:15 AM","check_out_raw":"2024-02-01T10:00:00Z","check_out_time":"10:00 AM","date":"2024-02-01","device_type":"kiosk","duration":"45m","duration_minutes":45,"edited":true,"id":1,"student_id":"S001","student_name":"Alice Wang"},{"check_in_raw":"2024-02-01T08:30:00Z","check_in_time":"8:30 AM","check_out_raw":"","check_out_time":"","date":"2024-02-01","device_type":"kiosk","duration":"","duration_minutes":0,"edited":true,"id":1,"student_id":"T01","student_name":"Sarah Smith","user_type":"teacher"}],"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### A-048

Audit log records all changes with old and new values, reason, user type and editor identity.

```console
$ cg-attendance audit-log --json
[{"attendance_id":1,"edited_by":"<USER>","new_check_in_time":"2024-02-01 09:10:00","new_check_out_time":"2024-02-01 09:30:00","old_check_in_time":"2024-02-01 09:00:00","old_check_out_time":"2024-02-01 09:30:00","reason":"Student arrived 10 mins late","user_type":"student"},{"attendance_id":3,"edited_by":"<USER>","new_check_in_time":"2024-02-02 09:15:00","new_check_out_time":"2024-02-02 11:45:00","old_check_in_time":"2024-02-02 09:15:00","old_check_out_time":null,"reason":"Forgot to tap checkout at kiosk","user_type":"student"},{"attendance_id":2,"edited_by":"<USER>","new_check_in_time":"2024-02-01 10:00:00","new_check_out_time":null,"old_check_in_time":"2024-02-01 10:00:00","old_check_out_time":"2024-02-01 11:30:00","reason":"Premature checkout tap by student","user_type":"student"},{"attendance_id":1,"edited_by":"adm-spec","new_check_in_time":"2024-02-01 09:15:00","new_check_out_time":"2024-02-01 10:00:00","old_check_in_time":"2024-02-01 09:10:00","old_check_out_time":"2024-02-01 09:30:00","reason":"Adjusted kiosk check-in and check-out","user_type":"student"},{"attendance_id":1,"edited_by":"<USER>","new_check_in_time":"2024-02-01 08:30:00","new_check_out_time":"2024-02-01 12:15:00","old_check_in_time":"2024-02-01 08:45:00","old_check_out_time":"2024-02-01 12:00:00","reason":"Corrected staff arrival and departure times","user_type":"teacher"},{"attendance_id":1,"edited_by":"<USER>","new_check_in_time":"2024-02-01 08:30:00","new_check_out_time":null,"old_check_in_time":"2024-02-01 08:30:00","old_check_out_time":"2024-02-01 12:15:00","reason":"Teacher returned for afternoon session","user_type":"teacher"}]
```
exit: 0

### A-049

Stop the running server and confirm it terminates cleanly.

```console
$ cg-attendance stop
stopped
```
exit: 0
