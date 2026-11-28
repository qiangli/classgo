# Data management contract

Observed on the ClassGo Data management routes (app G in
[docs/sub-apps.md](../../docs/sub-apps.md)). Execute the assertions in order
against one synthetic state folder. Each test, certification or mutation run
starts with a fresh temporary home and state. No request follows redirects.

The system assigns the initial loopback port. The launcher masks the server's
export date as <DATE> and UUID upload IDs as <UPLOAD> after checking their
format. HTTP summaries include status, cache policy, location and media type.
JSON objects are closed and compared structurally. Text error bodies are preserved. The synthetic student email is masked as <STUDENT_EMAIL>. ZIP and XLSX
reports contain exact member or sheet names, ordered header cells and data-row
counts.

## Fixture and actors

Start with the committed sample CSVs, replace the S001 email with a disposable
SSO identity, and add R90 Lift Lab. The two student attendance rows, the one
teacher attendance row and the import-log marker come from
[the state fixture](scripts/seed/state.sql). The room addition lives in
[scripts/seed/rooms.csv](scripts/seed/rooms.csv).

| Launcher role | Session presented to ClassGo |
|---|---|
| anonymous | Direct anonymous request |
| forwarded | Forwarded prefix with no trusted identity |
| student | Signed Outpost roster identity for S001 |
| admin | Signed Outpost identity for an ordinary admin in the temp configuration |
| cloud-super | Signed Outpost identity for a configured superadmin alias absent from the roster |
| owner | Process owner's admin session from direct e2efake login |

## Route and state rules

| Route | Gate | Current behavior |
|---|---|---|
| /admin/export | Admin page gate | CSV attachment with student and teacher attendance ordered newest first. Inclusive from/to date filtering requires both bounds. |
| /admin/export/xlsx | Admin page gate | Dated workbook with five roster sheets, student attendance and an empty Sheet1. |
| /admin/export/csv?type=… | Admin page gate | One named entity CSV with an undated filename. Unknown or missing types return 400. |
| /admin/export/csv/zip | Admin page gate | Dated archive of the five entity CSVs. ZIP member order can vary. |
| /api/v1/import/upload | Admin API gate | POST multipart file. Upload classifies, validates and previews in memory. |
| /api/v1/import/execute | Superadmin API gate | POST JSON with upload_id and optional decisions. Execute consumes the staged upload. |
| /api/v1/restore | Superadmin API gate | POST JSON type and id. Clears the soft-delete flag and both metadata fields on one row. |
| /api/v1/purge/preview | Superadmin API gate | GET with type and optional id. Single-row and whole-tab summaries count incoming references. |
| /api/v1/purge | Superadmin API gate | POST JSON type, id and mode. Hard-deletes one soft-deleted row when the chosen mode permits it. |
| /api/v1/purge/bulk | Superadmin API gate | POST JSON type and mode. Attempts all soft-deleted rows of the type and reports rows skipped. |

- The admin export gate redirects unsigned and non-admin callers to
  /admin/login. API gates return 401 JSON for anonymous requests and
  403 JSON for insufficient session roles. The superadmin API gate is
  LAN-only: every cloud-tunnel request gets 404 text, whatever its session.
  The signed superadmin alias with no roster record is refused by Outpost
  SSO itself with 403 HTML.
- Import is two phases with two gates: upload and preview stay open to
  every admin, on the LAN and through the cloud tunnel; executing a staged
  upload is a superadmin action, so the cloud gets 404 whatever the session
  and only the owner's LAN session executes. A plain admin on the LAN gets
  403 (cited from the Go test TestImportExecuteIsSuperAdminOnly; the
  launcher has no LAN plain-admin actor).
- Exports read SQLite, omitting soft-deleted entities. Students and parents
  have additional columns in XLSX. The Attendance sheet uses student
  attendance, whereas the /admin/export CSV includes staff attendance.
- Upload accepts xls, xlsx and csv extensions case-insensitively. For CSV or
  XLSX the first row containing an id header selects data format. Otherwise
  the first sheet or CSV rows are read as a positional namelist. XLS always
  takes the namelist path. A namelist preview reports new entries, matches
  and conflicts. A data preview reports counts by entity type. A staged
  upload is held in memory for up to 30 minutes.
- Namelist execution recomputes matching, inserts new rows by default,
  supports merge or insert for conflicts, and skips undecided conflicts.
  Data execution replaces each entity index with the uploaded rows. A
  single-entity data CSV currently clears even the absent indexes (KI-2).
- Restore and purge accept students, parents, teachers, rooms and schedules.
  Strict purge refuses any incoming references. Cascade deletes dependent
  rows where applicable, clearing some foreign keys and exact schedule list
  references. Detach keeps applicable dependent rows with blank or NULL
  references, removes exact schedule-list tokens, and deletes certain
  dependents such as matching user preferences. Bulk processes soft-deleted
  rows individually and an individual failure is included in skipped.
- Startup reads tutoros.xlsx first, then data/csv, then CSV files directly
  under the configured data directory. The watcher debounces qualifying
  writes or creates in that top-level directory for 500 ms. A nested CSV
  write alone does not produce an import (KI-1). An event on a top-level
  CSV while data/csv exists triggers a reread of the nested source.
- The rebuild flag drops the five entity indexes, attendance_meta and
  import_log, recreates the schema and imports from the spreadsheet before
  serving HTTP. The marker in import_log distinguishes rebuilding from a
  normal startup import. Student and teacher attendance survive.
- The HTTP restore action reverses a soft delete. Backup archive creation
  and the database backup restore engine are covered by
  [data-backup-restore](../data-backup-restore/CONTRACT.md).

## Commands

- The serve, serve --rebuild-db, status --json and stop verbs control the
  isolated process. Use stop before rebuilding on the same state.
- The gates ROLE SECTION --json verb reports each route response in the
  exports, imports or destructive group. The request ROLE METHOD PATH
  [JSON] --json verb sends one direct request as the named fixture actor.
- The export ROLE PATH --json verb inspects a download. The csv-rows ROLE
  PATH --json verb returns CSV data rows. The reupload-workbook ROLE --json
  verb uploads the current XLSX download without executing the import.
- The upload ROLE EXAMPLE FIELD --json verb sends an example as multipart
  form data. The execute ROLE DECISIONS --json verb uses the ID from the
  last successful upload. DECISIONS is a JSON object keyed by row index.
- The soft-delete verb prepares a row through the People API. The record,
  roster, rooms, student-dependencies and namelist-state verbs read only
  the fixture SQLite database. The watch verb modifies only synthetic
  spreadsheet files and polls for a visible index change.
- The gotest PACKAGE TEST verb runs exactly one cited existing Go test
  from a scratch directory. The status and exit of that named test are
  checked, and raw test output stays out of the evidence.

## Coverage limits

The checks use simulated Outpost headers and do not run the proxy, Windows
OS authentication, a browser, upload expiry timing, or server error
injection. ZIP and XLSX payloads are inspected structurally. The workbook
round trip covers the current rejection of this exported workbook. Successful
legacy XLS and externally prepared XLSX samples are outside this evidence.

## Assertions from real runs

### D-001

A fresh venue has no running app.

```console
$ cg-data status --json
{"running":false}
```
exit: 0

### D-002

Start on a random local port and log in as the sandbox owner.

```console
$ cg-data serve
http://localhost:{PORT}/
```
exit: 0

### D-003

Serving again returns the running instance.

```console
$ cg-data serve
http://localhost:{PORT}/
```
exit: 0

### D-004

Anonymous LAN callers are redirected on every export route.

```console
$ cg-data gates anonymous exports --json
{"/admin/export":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv/zip":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv?type=rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/xlsx":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### D-005

A forwarded anonymous caller receives the same redirects.

```console
$ cg-data gates forwarded exports --json
{"/admin/export":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv/zip":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv?type=rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/xlsx":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### D-006

A signed roster user receives the redirects too.

```console
$ cg-data gates student exports --json
{"/admin/export":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv/zip":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/csv?type=rooms":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"},"/admin/export/xlsx":{"cache":"no-cache, no-store, must-revalidate","location":"/admin/login","status":302,"type":"text/html; charset=utf-8"}}
```
exit: 0

### D-007

The base export route sends an attendance CSV attachment.

```console
$ cg-data export owner /admin/export --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["ID","Name","Type","Device Type","Check In","Check Out","Duration"],"rows":3},"disposition":"attachment; filename=\"classgo-export-<DATE>.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-008

The inclusive date filter uses both date bounds and includes staff and student records newest first.

```console
$ cg-data csv-rows owner '/admin/export?from=2024-02-01&to=2024-02-01' --json
[["T01","Sarah Smith","teacher","kiosk","2024-02-01 10:00 AM","2024-02-01 11:00 AM","1h 0m"],["S001","Alice Wang","student","kiosk","2024-02-01 9:00 AM","2024-02-01 9:30 AM","30m"]]
```
exit: 0

### D-009

Supplying only one bound leaves all attendance visible, including an open check-in.

```console
$ cg-data csv-rows owner '/admin/export?from=2024-02-03' --json
[["S002","Bob Wang","student","mobile","2024-02-02 10:00 AM","",""],["T01","Sarah Smith","teacher","kiosk","2024-02-01 10:00 AM","2024-02-01 11:00 AM","1h 0m"],["S001","Alice Wang","student","kiosk","2024-02-01 9:00 AM","2024-02-01 9:30 AM","30m"]]
```
exit: 0

### D-010

The signed ordinary admin can download the workbook. Compare all sheet names, headers and data-row counts.

```console
$ cg-data export admin /admin/export/xlsx --json
{"cache":"no-cache, no-store, must-revalidate","data":{"Attendance":{"header":["Student ID","Student Name","Device Type","Check In","Check Out","Duration"],"rows":2},"Parents":{"header":["id","first_name","last_name","email","phone","email2","phone2","address","notes"],"rows":8},"Rooms":{"header":["id","name","capacity","notes"],"rows":5},"Schedules":{"header":["id","day_of_week","start_time","end_time","teacher_id","room_id","subject","student_ids","effective_from","effective_until","type"],"rows":11},"Sheet1":{"header":[],"rows":0},"Students":{"header":["id","first_name","last_name","grade","school","parent_id","email","phone","address","notes","dob","birthplace","years_in_us","first_language","previous_schools","courses_outside","english_name","package","major","enroll_term","graduation","active"],"rows":12},"Teachers":{"header":["id","first_name","last_name","email","phone","address","subjects","active"],"rows":4}},"disposition":"attachment; filename=\"classgo-export-<DATE>.xlsx\"","location":null,"status":200,"type":"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
```
exit: 0

### D-011

An ordinary admin can export all five entity CSVs in one archive.

```console
$ cg-data export admin /admin/export/csv/zip --json
{"cache":"no-cache, no-store, must-revalidate","data":{"parents.csv":{"header":["id","first_name","last_name","email","phone","address","notes"],"rows":8},"rooms.csv":{"header":["id","name","capacity","notes"],"rows":5},"schedules.csv":{"header":["id","day_of_week","start_time","end_time","teacher_id","room_id","subject","student_ids","effective_from","effective_until"],"rows":11},"students.csv":{"header":["id","first_name","last_name","grade","school","parent_id","email","phone","address","notes","english_name","package","major","enroll_term","graduation","active"],"rows":12},"teachers.csv":{"header":["id","first_name","last_name","email","phone","address","subjects","active"],"rows":4}},"disposition":"attachment; filename=\"classgo-csv-<DATE>.zip\"","location":null,"status":200,"type":"application/zip"}
```
exit: 0

### D-012

Single-entity CSV for students.

```console
$ cg-data export owner '/admin/export/csv?type=students' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","first_name","last_name","grade","school","parent_id","email","phone","address","notes","english_name","package","major","enroll_term","graduation","active"],"rows":12},"disposition":"attachment; filename=\"students.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-013

Single-entity CSV for parents.

```console
$ cg-data export owner '/admin/export/csv?type=parents' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","first_name","last_name","email","phone","address","notes"],"rows":8},"disposition":"attachment; filename=\"parents.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-014

Single-entity CSV for teachers.

```console
$ cg-data export owner '/admin/export/csv?type=teachers' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","first_name","last_name","email","phone","address","subjects","active"],"rows":4},"disposition":"attachment; filename=\"teachers.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-015

Single-entity CSV for rooms.

```console
$ cg-data export owner '/admin/export/csv?type=rooms' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","name","capacity","notes"],"rows":5},"disposition":"attachment; filename=\"rooms.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-016

Single-entity CSV for schedules.

```console
$ cg-data export owner '/admin/export/csv?type=schedules' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","day_of_week","start_time","end_time","teacher_id","room_id","subject","student_ids","effective_from","effective_until"],"rows":11},"disposition":"attachment; filename=\"schedules.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-017

An unknown entity gives a plain error body under the selected CSV media type.

```console
$ cg-data export owner '/admin/export/csv?type=unknown' --json
{"body":"Unknown entity type","cache":"no-cache, no-store, must-revalidate","disposition":"attachment; filename=\"unknown.csv\"","location":null,"status":400,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-018

Anonymous callers cannot upload or execute.

```console
$ cg-data gates anonymous imports --json
{"/api/v1/import/execute":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/import/upload":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### D-019

A signed student cannot upload (403) or execute (404: execution is LAN-only).

```console
$ cg-data gates student imports --json
{"/api/v1/import/execute":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/import/upload":{"body":{"error":"Admin access required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":403,"type":"application/json"}}
```
exit: 0

### D-020

GET cannot upload.

```console
$ cg-data request admin GET /api/v1/import/upload --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-021

GET cannot execute.

```console
$ cg-data request owner GET /api/v1/import/execute --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-106

A signed cloud admin can upload but cannot execute: the superadmin gate answers 404 to every cloud-tunnel request.

```console
$ cg-data request admin POST /api/v1/import/execute '{"upload_id":"missing"}' --json
{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-022

A non-multipart request fails parsing.

```console
$ cg-data request admin POST /api/v1/import/upload '{}' --json
{"body":{"error":"Failed to parse upload: request Content-Type isn't multipart/form-data"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-023

The file field is required.

```console
$ cg-data upload admin examples/rooms.csv other --json
{"body":{"error":"No file provided"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-024

Only xls, xlsx and csv filename extensions are accepted.

```console
$ cg-data upload admin examples/unsupported.txt file --json
{"body":{"error":"Unsupported file type. Use .xls, .xlsx, or .csv"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-025

Invalid XLSX bytes fail parsing.

```console
$ cg-data upload admin examples/invalid.xlsx file --json
{"body":{"error":"Failed to parse file: zip: not a valid zip file"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-026

A malformed CSV fails parsing.

```console
$ cg-data upload admin examples/malformed.csv file --json
{"body":{"error":"Failed to parse file: record on line 2: wrong number of fields"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-027

A header-only CSV has no data rows.

```console
$ cg-data upload admin examples/header-only.csv file --json
{"body":{"error":"File has no data rows"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-028

Namelist input with no named rows returns an error in a 200 response.

```console
$ cg-data upload admin examples/blank-namelist.csv file --json
{"body":{"error":"No valid entries found in file"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-029

Re-uploading the app's own workbook reads the blank first sheet and reports no data rows (KI-4).

```console
$ cg-data reupload-workbook admin --json
{"body":{"error":"File has no data rows"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-030

Execution requires an upload ID.

```console
$ cg-data request owner POST /api/v1/import/execute '{}' --json
{"body":{"error":"upload_id is required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-031

An unknown upload ID must be uploaded again.

```console
$ cg-data request owner POST /api/v1/import/execute '{"upload_id":"missing"}' --json
{"body":{"error":"Upload expired or not found. Please upload the file again."},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-032

Anonymous callers cannot restore, preview or purge.

```console
$ cg-data gates anonymous destructive --json
{"/api/v1/purge":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/purge/bulk":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/purge/preview?type=students":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"},"/api/v1/restore":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### D-033

The destructive routes are LAN-only: a forwarded anonymous caller gets 404.

```console
$ cg-data gates forwarded destructive --json
{"/api/v1/purge":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/purge/bulk":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/purge/preview?type=students":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/restore":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}}
```
exit: 0

### D-034

A signed ordinary admin over the cloud tunnel gets 404.

```console
$ cg-data gates admin destructive --json
{"/api/v1/purge":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/purge/bulk":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/purge/preview?type=students":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/restore":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"}}
```
exit: 0

### D-035

A signed configured superadmin alias without a matching roster entry is barred by SSO.

```console
$ cg-data gates cloud-super destructive --json
{"/api/v1/purge":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/purge/bulk":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/purge/preview?type=students":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"},"/api/v1/restore":{"cache":null,"location":null,"status":403,"type":"text/html; charset=utf-8"}}
```
exit: 0

### D-036

Restore requires POST.

```console
$ cg-data request owner GET /api/v1/restore --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-037

Restore must decode JSON.

```console
$ cg-data request owner POST /api/v1/restore invalid --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-038

Restore checks entity type.

```console
$ cg-data request owner POST /api/v1/restore '{"type":"unknown","id":"S003"}' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-039

Restore requires an ID.

```console
$ cg-data request owner POST /api/v1/restore '{"type":"students"}' --json
{"body":{"error":"ID is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-040

Restore reports a missing row.

```console
$ cg-data request owner POST /api/v1/restore '{"type":"students","id":"missing"}' --json
{"body":{"error":"Record not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"application/json"}
```
exit: 0

### D-041

Soft-delete the synthetic student using the People API as setup.

```console
$ cg-data soft-delete students S003 --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-042

The soft delete leaves a row with all three markers set.

```console
$ cg-data record students S003 --json
[{"deleted":1,"deleted_at_is_null":0,"deleted_by_is_null":0}]
```
exit: 0

### D-043

Restore the same student through the HTTP endpoint.

```console
$ cg-data request owner POST /api/v1/restore '{"type":"students","id":"S003"}' --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-044

The existing row has its delete flag cleared and both metadata fields NULL.

```console
$ cg-data record students S003 --json
[{"deleted":0,"deleted_at_is_null":1,"deleted_by_is_null":1}]
```
exit: 0

### D-045

Preview requires GET.

```console
$ cg-data request owner POST /api/v1/purge/preview '{}' --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-046

Preview rejects unknown types.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=unknown' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-047

A single ID counts exact list references and shows nonzero dependency counts and their sum.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=students&id=S001' --json
{"body":{"dependents":{"attendance":1,"schedules":3,"task_items":2},"id":"S001","ok":true,"total":6,"type":"students"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-048

A whole-tab preview counts only soft-deleted rows and sums their dependencies.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=students' --json
{"body":{"dependents":{},"ok":true,"records":0,"type":"students"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-049

Single purge requires POST.

```console
$ cg-data request owner GET /api/v1/purge --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-050

Single purge rejects non-JSON bodies.

```console
$ cg-data request owner POST /api/v1/purge invalid --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-051

Single purge checks type before ID and mode.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"unknown"}' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-052

Single purge requires an ID.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","mode":"strict"}' --json
{"body":{"error":"ID is required","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-053

Single purge validates the mode.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"S001","mode":"unknown"}' --json
{"body":{"error":"Mode must be strict, cascade, or detach","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-054

Even cascade refuses an active record.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"S001","mode":"cascade"}' --json
{"body":{"error":"record is not soft-deleted; soft-delete first","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### D-055

Purge reports a missing row as a conflict.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"missing","mode":"strict"}' --json
{"body":{"error":"record not found","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### D-056

Soft-delete student S001, which has attendance, task assignments and class references.

```console
$ cg-data soft-delete students S001 --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-057

Whole-tab preview now counts the one soft-deleted row.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=students' --json
{"body":{"dependents":{"attendance":1,"schedules":3,"task_items":2},"ok":true,"records":1,"type":"students"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-058

Strict mode refuses the soft-deleted record while dependencies exist.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"S001","mode":"strict"}' --json
{"body":{"error":"strict: 1 dependent row(s) in attendance","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":409,"type":"application/json"}
```
exit: 0

### D-059

The strict refusal keeps the soft-deleted student and dependent data.

```console
$ cg-data student-dependencies S001 --json
{"attendance":1,"detached":0,"schedule_lists":["SCH001","SCH002","SCH005"],"students":[{"deleted":1,"deleted_at_is_null":0,"deleted_by_is_null":0}],"task_items":2}
```
exit: 0

### D-060

Cascade deletes the student and dependent rows and removes schedule list references.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"S001","mode":"cascade"}' --json
{"body":{"affected":{"attendance":1,"schedules":3,"students":1,"task_items":2},"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-061

Cascade leaves neither the record, its attendance or personal tasks, nor its exact tokens in class lists.

```console
$ cg-data student-dependencies S001 --json
{"attendance":0,"detached":0,"schedule_lists":[],"students":[],"task_items":0}
```
exit: 0

### D-062

Soft-delete S002 to isolate the detach example.

```console
$ cg-data soft-delete students S002 --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-063

Detach reports its affected rows and list updates.

```console
$ cg-data request owner POST /api/v1/purge '{"type":"students","id":"S002","mode":"detach"}' --json
{"body":{"affected":{"attendance":1,"schedules":2,"students":1,"task_items":1},"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-064

The student is gone and Bob's attendance survives with a blank student ID.

```console
$ cg-data student-dependencies S002 --json
{"attendance":0,"detached":1,"schedule_lists":[],"students":[],"task_items":0}
```
exit: 0

### D-065

Bulk purge requires POST.

```console
$ cg-data request owner GET /api/v1/purge/bulk --json
{"body":"Method not allowed","cache":"no-cache, no-store, must-revalidate","location":null,"status":405,"type":"text/plain; charset=utf-8"}
```
exit: 0

### D-066

Bulk purge rejects non-JSON input.

```console
$ cg-data request owner POST /api/v1/purge/bulk invalid --json
{"body":{"error":"Invalid request","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-067

Bulk purge validates the type.

```console
$ cg-data request owner POST /api/v1/purge/bulk '{"type":"unknown","mode":"strict"}' --json
{"body":{"error":"Unknown type","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-068

Bulk purge validates the mode.

```console
$ cg-data request owner POST /api/v1/purge/bulk '{"type":"rooms"}' --json
{"body":{"error":"Mode must be strict, cascade, or detach","ok":false},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-069

Mark one used room and one independent room as soft-deleted.

```console
$ cg-data soft-delete rooms R01 --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-070

The synthetic room has no schedule dependencies.

```console
$ cg-data soft-delete rooms R90 --json
{"body":{"ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-071

Bulk room preview counts both records and only the inbound references.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=rooms' --json
{"body":{"dependents":{"schedules":4},"ok":true,"records":2,"type":"rooms"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-072

Strict bulk purges the independent record and returns a reason for the one it skips.

```console
$ cg-data request owner POST /api/v1/purge/bulk '{"type":"rooms","mode":"strict"}' --json
{"body":{"affected":{"rooms":1},"ok":true,"purged":1,"skipped":[{"id":"R01","reason":"strict: 4 dependent row(s) in schedules"}]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-073

The skipped room remains soft-deleted.

```console
$ cg-data record rooms R01 --json
[{"deleted":1,"deleted_at_is_null":0,"deleted_by_is_null":0}]
```
exit: 0

### D-074

The unreferenced room no longer exists.

```console
$ cg-data record rooms R90 --json
[]
```
exit: 0

### D-075

An active room survives bulk purge.

```console
$ cg-data record rooms R02 --json
[{"deleted":0,"deleted_at_is_null":1,"deleted_by_is_null":1}]
```
exit: 0

### D-076

Detach bulk clears the remaining room reference and deletes that soft-deleted room.

```console
$ cg-data request owner POST /api/v1/purge/bulk '{"type":"rooms","mode":"detach"}' --json
{"body":{"affected":{"rooms":1,"schedules":4},"ok":true,"purged":1,"skipped":[]},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-077

No deleted room is left to purge.

```console
$ cg-data request owner GET '/api/v1/purge/preview?type=rooms' --json
{"body":{"dependents":{},"ok":true,"records":0,"type":"rooms"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-078

Before rebuilding, the SQL indexes reflect purge and the synthetic import-log row is present.

```console
$ cg-data roster --json
{"attendance":1,"import_log":1,"parents":8,"rooms":3,"schedules":11,"students":10,"teacher_attendance":1,"teachers":4}
```
exit: 0

### D-079

Stop the app to rebuild from the unchanged spreadsheet.

```console
$ cg-data stop
stopped
```
exit: 0

### D-080

Start with the rebuild flag and resume serving on a new port.

```console
$ cg-data serve --rebuild-db
http://localhost:.../
```
exit: 0

### D-081

Rebuild drops the import-log marker, reloads the five spreadsheet indexes and preserves attendance.

```console
$ cg-data roster --json
{"attendance":1,"import_log":0,"parents":8,"rooms":5,"schedules":11,"students":12,"teacher_attendance":1,"teachers":4}
```
exit: 0

### D-082

Export after rebuild still serves the restored room roster.

```console
$ cg-data export owner '/admin/export/csv?type=rooms' --json
{"cache":"no-cache, no-store, must-revalidate","data":{"header":["id","name","capacity","notes"],"rows":5},"disposition":"attachment; filename=\"rooms.csv\"","location":null,"status":200,"type":"text/csv"}
```
exit: 0

### D-083

Editing a file inside data/csv alone leaves the indexed room name unchanged during a bounded wait (KI-1).

```console
$ cg-data watch nested --json
{"room":"Lift Lab"}
```
exit: 0

### D-084

A subsequent write to a CSV in the watched data directory triggers import from data/csv.

```console
$ cg-data watch root-event --json
{"room":"Watched Lab"}
```
exit: 0

### D-085

Read the newly imported room through the HTTP export without restarting.

```console
$ cg-data csv-rows owner '/admin/export/csv?type=rooms' --json
[["R01","Main Room","8","whiteboard"],["R02","Small Room","3","quiet study"],["R03","Computer Lab","6","6 workstations"],["R04","Conference Room","10","projector and screen"],["R90","Watched Lab","16","Synthetic fixture"]]
```
exit: 0

### D-086

Namelist preview classifies new, existing and conflicting rows; a blank name row is omitted.

```console
$ cg-data upload admin examples/namelist.csv file --json
{"body":{"format":"namelist","preview":{"conflicts":[{"differences":["grade"],"entry":{"address":"","email":"","english_name":"","enroll_term":"","first_name":"Alice","grade":"99","graduation":"","group_label":"Alpha","last_name":"Wang","major":"","package":"","parent_email":"","parent_name":"","parent_phone":"","phone":"","row_index":2,"school":"","student_name":"Alice Wang"},"existing":{"active":true,"address":"","birthplace":"China","courses_outside":"","deleted":false,"dob":"","email":"<STUDENT_EMAIL>","english_name":"","enroll_term":"","first_language":"Mandarin","first_name":"Alice","grade":"6","graduation":"","id":"S001","last_name":"Wang","major":"","notes":"","package":"","parent_id":"P001","phone":"","previous_schools":"","profile_status":"","require_pin":false,"school":"Lincoln Middle","years_in_us":"6"},"existing_id":"S001"}],"filename":"namelist.csv","matches":[{"address":"","email":"","english_name":"","enroll_term":"","first_name":"Bob","grade":"","graduation":"","group_label":"Alpha","last_name":"Wang","major":"","package":"","parent_email":"","parent_name":"","parent_phone":"","phone":"","row_index":3,"school":"","student_name":"Bob Wang"}],"new_entries":[{"address":"","email":"","english_name":"","enroll_term":"","first_name":"Lift","grade":"8","graduation":"","group_label":"Alpha","last_name":"Student","major":"","package":"","parent_email":"","parent_name":"","parent_phone":"","phone":"","row_index":1,"school":"Demo School","student_name":"Lift Student"}],"total_rows":3},"upload_id":"<UPLOAD>"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-087

Preview does not add the new student or change the grade of the existing one.

```console
$ cg-data namelist-state --json
[["Alice","Wang","6","Lincoln Middle"],["Bob","Wang","8","Washington High"]]
```
exit: 0

### D-088

Execute inserts the new entry, merges the conflict on request, and leaves the matching row alone.

```console
$ cg-data execute owner '{"2":"merge"}' --json
{"body":{"format":"namelist","message":"Imported: 1 inserted, 1 merged, 0 skipped, 0 parents created, 0 parents updated","ok":true,"result":{"parents_created":0,"parents_updated":0,"students_inserted":1,"students_merged":1,"students_skipped":0}},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-089

Read the changed student values back from SQLite.

```console
$ cg-data namelist-state --json
[["Alice","Wang","99","Lincoln Middle"],["Bob","Wang","8","Washington High"],["Lift","Student","8","Demo School"]]
```
exit: 0

### D-090

The consumed upload cannot execute twice.

```console
$ cg-data execute owner '{}' --json
{"body":{"error":"Upload expired or not found. Please upload the file again."},"cache":"no-cache, no-store, must-revalidate","location":null,"status":400,"type":"application/json"}
```
exit: 0

### D-091

A header-based CSV uploads as data and reports counts by entity.

```console
$ cg-data upload admin examples/rooms.csv file --json
{"body":{"filename":"rooms.csv","format":"data","summary":{"parents":0,"rooms":2,"schedules":0,"students":0,"teachers":0},"upload_id":"<UPLOAD>"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-092

Preview leaves the existing room index untouched.

```console
$ cg-data rooms --json
[["R01","Main Room",8],["R02","Small Room",3],["R03","Computer Lab",6],["R04","Conference Room",10],["R90","Watched Lab",16]]
```
exit: 0

### D-093

Execute loads the two uploaded rooms.

```console
$ cg-data execute owner '{}' --json
{"body":{"format":"data","message":"Imported 0 students, 0 parents, 0 teachers, 2 rooms, 0 schedules","ok":true},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-094

The room index replaces old rows and returns the new values.

```console
$ cg-data rooms --json
[["R90","Imported Lab",20],["R91","New Lab",12]]
```
exit: 0

### D-095

A single-entity CSV also clears the four absent entity indexes (KI-2); attendance remains.

```console
$ cg-data roster --json
{"attendance":1,"import_log":0,"parents":0,"rooms":2,"schedules":0,"students":0,"teacher_attendance":1,"teachers":0}
```
exit: 0

### D-096

The existing Go test pins soft-delete restoration in the handler.

```console
$ cg-data gotest . TestRestore_SoftDeletedStudent
PASS TestRestore_SoftDeletedStudent
```
exit: 0

### D-097

The existing Go test pins exact-token removal from schedule lists.

```console
$ cg-data gotest . TestPurge_StudentRemovedFromScheduleList
PASS TestPurge_StudentRemovedFromScheduleList
```
exit: 0

### D-098

The existing Go test pins strict bulk skip handling.

```console
$ cg-data gotest . TestPurgeBulk_StrictSkipsDependents
PASS TestPurgeBulk_StrictSkipsDependents
```
exit: 0

### D-099

The existing datastore test covers insert, conflict choices and read-back.

```console
$ cg-data gotest ./internal/datastore TestFullImportFlow
PASS TestFullImportFlow
```
exit: 0

### D-100

Stop the isolated app.

```console
$ cg-data stop
stopped
```
exit: 0

### D-101

After stopping, the app reports stopped.

```console
$ cg-data status --json
{"running":false}
```
exit: 0

### D-102

Restart the isolated app for the import follow-up.

```console
$ cg-data serve
http://localhost:.../
```
exit: 0

### D-103

An uppercase CSV extension is accepted and the preview preserves the filename.

```console
$ cg-data upload admin examples/rooms-uppercase.CSV file --json
{"body":{"filename":"rooms-uppercase.CSV","format":"data","summary":{"parents":0,"rooms":1,"schedules":0,"students":0,"teachers":0},"upload_id":"<UPLOAD>"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":200,"type":"application/json"}
```
exit: 0

### D-104

Forwarded anonymous callers receive 401 JSON from upload and 404 from the LAN-only execute.

```console
$ cg-data gates forwarded imports --json
{"/api/v1/import/execute":{"body":"404 page not found","cache":"no-cache, no-store, must-revalidate","location":null,"status":404,"type":"text/plain; charset=utf-8"},"/api/v1/import/upload":{"body":{"error":"Authentication required"},"cache":"no-cache, no-store, must-revalidate","location":null,"status":401,"type":"application/json"}}
```
exit: 0

### D-105

Stop the isolated app after the import follow-up.

```console
$ cg-data stop
stopped
```
exit: 0
