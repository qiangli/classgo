# Backup and restore contract (`CONTRACT.md`)

Behaviour of ClassGo's database backup export (`backup.Run`) and restore (`backup.Restore`), the narrow first part of the Data management app (app G of `docs/sub-apps.md`). Spec v0.1 (2026-11-28), lifted from the reference on synthetic temporary databases. Nothing here reads a real ClassGo database, data folder, configuration or credential, nothing starts ClassGo, and nothing logs in.

## Where this behaviour runs in ClassGo

- **Export.** ClassGo writes a backup of its database into its backup folder every day at 22:00 local time and when it shuts down. Both call `backup.Run`.
- **Restore.** ClassGo restores from its backup folder only at start-up, and only when the `attendance` table is empty. It calls `backup.Restore`; the outcome reaches only the log. **No HTTP route restores a backup.** The route `/api/v1/restore` (superadmin only) is something else: it un-deletes one soft-deleted record (`{"type","id"}`), and it is not part of this surface.
- Neither path can be driven from outside without starting ClassGo on real folders, so this surface drives the two functions directly through a small harness (`harness/main.go`), compiled against the implementation by the `build` step. The harness is surface tooling: it is not part of ClassGo and is never built into its binary.

## How assertions are judged

- Commands run from this folder. `backup-restore` is the launcher the lifecycle's `build` step writes; it runs the verbs under "Commands".
- **State model: independent assertions.** Every `roundtrip` makes its own temporary folder, with its own source database, backup folder and target database, and removes it on exit. Nothing carries over from one assertion to the next, and the order does not matter.
- Every output is plain text and compared exactly, as a console block gives it. Standard output and standard error are judged together. There are no placeholders: no output carries a time, a path or a port.

## Rules

1. **A backup is one ZIP of CSV files.** `backup.Run` writes `backup-YYYY-MM-DD_HHMMSS.zip` into the backup folder, with one entry `classgo/<table>.csv` for every table of the database (every `sqlite_master` table whose name does not start with `sqlite_`), a header row of column names, and one CSV row per table row. A NULL is written as an empty field, so a NULL and the empty text `''` look the same in a backup. Today's schema has 20 such tables (B-01 to B-03).
2. **Restore uses the latest backup.** It reads the `backup-*.zip` whose name sorts last in the backup folder. A missing or empty backup folder is not an error: nothing is restored (B-10).
3. **Restore fills empty tables only.** A table that holds at least one row in the target is left as it is, whatever the backup holds for it (B-03, B-10). Boundary pair: `parents` with one row in the target is skipped; `rooms` with none is filled.
4. **A restored row comes back unchanged when every text value in it is non-empty.** Into an empty table, every such row returns with the same values (B-01, B-08).
5. **A row with an empty TEXT NOT NULL column comes back too, with its `''`.** Restore reads each target table's columns from its schema (`PRAGMA table_info`) and maps an empty field to NULL only for a nullable column; a `NOT NULL` column, and a primary-key column (which SQLite reports as nullable for `TEXT PRIMARY KEY`), keeps the empty text `''`. So into an empty table every exported row returns, but not always unchanged: an empty text in a nullable column comes back as NULL (rule 1; the owner's default, still an open question). Boundary pairs: student `S002` with `profile_status` `''` returns with `''`, as does student `S001` with `complete` (B-02, B-09); a student whose `id` is `''` returns with the key `''`, not NULL (B-17). This was known issue KI-1, fixed by the feature `restore-keeps-empty-text`.
6. **The restored-table count** is the number of tables into which at least one row arrived, and the logged row count of a table is the number of its rows in the target after the restore, so both report the rows that arrived, not the rows tried. The table was empty before, so that count is exactly the restored rows (B-01 to B-03).
7. **A row that fails rolls back its table.** When inserting a row returns an error (for example a datatype mismatch on an `INTEGER PRIMARY KEY`), restore rolls back that table's transaction, so nothing of the table is committed, goes on with the other tables, and returns an error that names the table (`restore classgo.TABLE: row N: ...`). It never commits part of a table silently (B-18).

## Commands

- **`backup-restore roundtrip FIXTURE`** runs one round trip on synthetic temporary databases:
  1. makes a source database, an SQLite file with ClassGo's schema (`database.OpenDB`, then `database.MigrateDB`, which creates every table and adds no row), and runs the fixture's source part on it;
  2. backs it up with `backup.Run` into a temporary backup folder;
  3. makes a second database the same way, the target, and runs the fixture's target part on it;
  4. restores the backup into the target with `backup.Restore`;
  5. prints the lines under "Output rules" and exits 0, whatever came back.
- **`backup-restore gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation and prints exactly `PASS NAME` with exit 0, or `FAIL NAME` with exit 1 (shapeware spec §6). `PKG` is `.` or `./` and a clean relative path (no empty, `.` or `..` segment, no `...` pattern, no trailing `/`); `NAME` is `Test` followed by one or more letters, digits or `_`, so it is never a pattern. It runs `go test -count=1 -v -run '^NAME$' PKG` and prints `PASS NAME` only when that run exits 0 and its log holds exactly one top-level result line, `--- PASS: NAME`. Anything else prints `FAIL NAME` with exit 1: boundary pair, `TestBackup.*` is refused, `TestBackupWipeRestore_CompareRowCountsAndContents` passes (B-08; the refusals are exercised by `checks/selftest.bsh`, because a `gotest` assertion may only expect `PASS`).
- A command line that names neither form prints `usage: backup-restore roundtrip FIXTURE | gotest PKG NAME` on standard error with exit 2 (B-07).

## Input: the fixture file

- A fixture is a UTF-8 text file of SQLite statements, separated by `;`. A `;` inside a quoted string or identifier (`'...'`, `"..."`, `` `...` ``, `[...]`) does not separate. Comments (`--` to the end of the line, `/* ... */`) are dropped before anything else is read.
- **Only INSERT statements.** Every statement of a part must start with the keyword `INSERT` (any case; `INSERT OR IGNORE` and the like included). The harness checks every statement of both parts before it makes a database or runs anything, and refuses the fixture at the first statement that does not, source part first: `error: fixture source part: statement N is not an INSERT (WORD)`, where N counts that part's statements from 1 and WORD is the statement's first word, upper-cased. So a fixture can never `ATTACH` or `DETACH` a database, `VACUUM INTO` a file, run a `PRAGMA`, or create anything. Boundary pair: `INSERT INTO rooms ...` runs (B-01); `/* INSERT */ ATTACH ...` is refused, because the comment is dropped first (B-14). An unterminated quote or block comment is refused as `error: fixture source part: unterminated ...`.
- The statements run one at a time on a connection that may attach no database at all (SQLite's attached-database limit is set to 0 and read back), a second guard behind the INSERT rule. SQLite's `load_extension()` is off, so an INSERT that calls it fails with SQLite's `not authorized` (B-16).
- A line that is exactly `-- @target` (no other text, no leading space) splits the file: the statements before it are the **source part**, run on the source database before the backup; the statements after it are the **target part**, run on the target database before the restore. A file without that line has an empty target part, so the target is empty. Boundary pair: `-- @target` splits (`examples/target-not-empty.sql`); `-- @target rows` is an ordinary comment.
- An empty part (only comments or white space) runs nothing.
- The fixtures of this folder, all synthetic:

| File | Source part | Target part | Used by |
|---|---|---|---|
| `examples/non-empty.sql` | 2 students, 2 users, 2 attendance rows; every TEXT NOT NULL value non-empty | none | B-01 |
| `examples/empty-not-null.sql` | the same kinds of rows; one of each has `''` in a TEXT NOT NULL column (`profile_status`, `email`, `student_id`) | none | B-02 |
| `examples/target-not-empty.sql` | 2 rooms, 1 parent | 1 other parent | B-03 |
| `examples/not-sql.sql` | a statement that is not SQL | none | B-04 |
| `checks/hostile/*.sql` | hostile fixtures, each refused: `attach.sql`, `vacuum-into.sql`, `smuggled.sql` (an ATTACH after an INSERT whose strings hold `;`), `commented.sql`, `target-attach.sql` (in the target part), `load-extension.sql` | | B-11 to B-16 |

## Output rules

`roundtrip` prints these lines, in this order, and nothing else:

1. `backup: entries=E rows=R`: E is the number of CSV entries in the backup ZIP, R the number of data rows in them (header rows not counted).
2. `restore: tables=N error=ERR`: N is the count `backup.Restore` returned (rule 6); ERR is `none` or the error it returned.
3. `log: restored K rows into classgo.TABLE`, once for each such line the backup package logged during the restore, in its order. K is the number of rows that arrived in that table (rule 6).
4. `table NAME source=S target=T after=A MODE`, one line per table that holds rows in the source or in the target before the restore, sorted by name. S, T and A are the row counts of the table in the source, in the target before the restore, and in the target after it. MODE is `filled` when T is 0, else `skipped` (rule 3).
5. For each `filled` table, in table order, then key order: `missing TABLE KEY` for a source row that is not in the target after the restore, and `changed TABLE KEY` for one that is there with other values. KEY is the row's primary key values joined by `|` (a table without a primary key is keyed by all its values). Rows of `skipped` tables are not compared.
6. `result: complete` when there is no `missing` and no `changed` line, else `result: lossy (M missing, C changed)`.

Errors: a fixture that cannot be read prints `error: read fixture: <reason>`; a source or target part that is refused or fails prints `error: fixture source part: <reason>` or `error: fixture target part: <reason>`, the reason being the INSERT rule's or SQLite's error. Each exits 1, and nothing else is printed (B-04, B-05, B-11 to B-16).

## Open questions (for the owner)

- **An empty text in a nullable column.** A backup cannot tell NULL from `''` (rule 1). The fix of KI-1 keeps `''` only for a `NOT NULL` column, read from the schema; an empty field in a nullable column still comes back as NULL, as before the fix (a run of 2026-11-28 on the fixed build, with a room whose `notes` was `''` and another whose `notes` was NULL, printed `changed rooms R01`). That is the default applied, for the owner to confirm: is it the intended reading, or should restore keep `''` where a nullable column's default is `''`, or should the backup format tell NULL from `''`? No fixture of this folder has `''` in a nullable column, so `restore-keeps-empty-text` holds whichever answer is chosen.
- **What restore reports.** Default applied with the fix, for the owner to confirm: the logged row count and the restored-table count report the rows that arrived (the table's row count after the restore), not the rows tried (rule 6). On every fixture of this folder the two are the same, so no `log:` line changed.

## Not covered

- BLOB columns: no table of today's schema (`internal/database/migrate.go`) has one, so no rule says how an empty BLOB is restored.
- A row that `INSERT OR IGNORE` skips for a constraint (a `CHECK` or `UNIQUE` violation) is still not an error; only the logged row count (rule 6) shows it. A backup of a valid database holds no such row; no fixture exercises it.

- The start-up condition (restore only when `attendance` is empty) and the daily and shutdown schedules: they live in `main.go`, outside this surface's candidate files, and are described above but not asserted.
- Backups of more than one database at once: ClassGo passes only `classgo`.
- A backup whose CSV no longer matches the target's columns (a schema change between backup and restore): restore skips such a table without an error today; no fixture exercises it.
- The other Data management routes (exports, imports, purge, the soft-delete un-delete at `/api/v1/restore`): they belong to the full Data management lift.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the harness and launcher built by this folder's lifecycle against the certified commit, on the venue recorded in `SKILL.md`.

### B-01
A round trip whose text values are all non-empty brings every row back (rules 1, 4).
```console
$ backup-restore roundtrip examples/non-empty.sql
backup: entries=20 rows=6
restore: tables=3 error=none
log: restored 2 rows into classgo.attendance
log: restored 2 rows into classgo.students
log: restored 2 rows into classgo.users
table attendance source=2 target=0 after=2 filled
table students source=2 target=0 after=2 filled
table users source=2 target=0 after=2 filled
result: complete
```
exit: 0

### B-02
All six rows are exported and all six come back, also each row with `''` in a TEXT NOT NULL column, unchanged; the log reports the two rows that arrived in each table (rules 5, 6; KI-1 fixed).
```console
$ backup-restore roundtrip examples/empty-not-null.sql
backup: entries=20 rows=6
restore: tables=3 error=none
log: restored 2 rows into classgo.attendance
log: restored 2 rows into classgo.students
log: restored 2 rows into classgo.users
table attendance source=2 target=0 after=2 filled
table students source=2 target=0 after=2 filled
table users source=2 target=0 after=2 filled
result: complete
```
exit: 0

### B-03
A table that already holds rows in the target is skipped; an empty one is filled (rule 3).
```console
$ backup-restore roundtrip examples/target-not-empty.sql
backup: entries=20 rows=3
restore: tables=1 error=none
log: restored 2 rows into classgo.rooms
table parents source=1 target=1 after=1 skipped
table rooms source=2 target=0 after=2 filled
result: complete
```
exit: 0

### B-04
A fixture part that is not SQL is refused: its first word is not INSERT.
```console
$ backup-restore roundtrip examples/not-sql.sql
error: fixture source part: statement 1 is not an INSERT (THIS)
```
exit: 1

### B-05
A fixture that does not exist is refused.
```console
$ backup-restore roundtrip examples/no-such-file.sql
error: read fixture: open examples/no-such-file.sql: no such file or directory
```
exit: 1

### B-06
`roundtrip` takes exactly one fixture.
```console
$ backup-restore roundtrip
usage: backup-restore roundtrip FIXTURE | gotest PKG NAME
```
exit: 2

### B-07
No verb prints the usage.
```console
$ backup-restore
usage: backup-restore roundtrip FIXTURE | gotest PKG NAME
```
exit: 2

### B-08
ClassGo's own round-trip test: every table seeded with non-empty text values, backed up, wiped, restored in place and into a fresh database, compared row for row (rules 1, 4).
```console
$ backup-restore gotest ./internal/backup TestBackupWipeRestore_CompareRowCountsAndContents
PASS TestBackupWipeRestore_CompareRowCountsAndContents
```
exit: 0

### B-09
ClassGo's own round-trip test of empty TEXT NOT NULL values: a student with `profile_status` `''`, a user with `email` `''` and an attendance row with `student_id` `''` (as on older installs) are backed up, wiped and restored, and come back row for row with their `''` (rule 5). It replaces the characterization test `TestBackupWipeRestore_EmptyNotNullColumnsPinnedBehavior`, which pinned KI-1 and was flipped by the fix.
```console
$ backup-restore gotest ./internal/backup TestBackupWipeRestore_EmptyNotNullColumnsRoundTrip
PASS TestBackupWipeRestore_EmptyNotNullColumnsRoundTrip
```
exit: 0

### B-10
ClassGo's own test of the edges: a missing backup folder restores nothing without an error, the latest backup is used, and a non-empty table is left untouched (rules 2, 3).
```console
$ backup-restore gotest ./internal/backup TestBackupRestore_SkipsNonEmptyTablesAndPicksLatest
PASS TestBackupRestore_SkipsNonEmptyTablesAndPicksLatest
```
exit: 0

### B-11
An ATTACH is refused before anything runs.
```console
$ backup-restore roundtrip checks/hostile/attach.sql
error: fixture source part: statement 1 is not an INSERT (ATTACH)
```
exit: 1

### B-12
A VACUUM INTO, which would write a database file, is refused.
```console
$ backup-restore roundtrip checks/hostile/vacuum-into.sql
error: fixture source part: statement 1 is not an INSERT (VACUUM)
```
exit: 1

### B-13
An ATTACH after an INSERT on the same line is found: the `;` inside the INSERT's strings do not split it.
```console
$ backup-restore roundtrip checks/hostile/smuggled.sql
error: fixture source part: statement 2 is not an INSERT (ATTACH)
```
exit: 1

### B-14
An ATTACH behind a block comment that names INSERT is refused: comments are dropped first.
```console
$ backup-restore roundtrip checks/hostile/commented.sql
error: fixture source part: statement 1 is not an INSERT (ATTACH)
```
exit: 1

### B-15
The target part is held to the same rule.
```console
$ backup-restore roundtrip checks/hostile/target-attach.sql
error: fixture target part: statement 1 is not an INSERT (ATTACH)
```
exit: 1

### B-16
An INSERT that calls `load_extension()` fails: SQLite refuses it.
```console
$ backup-restore roundtrip checks/hostile/load-extension.sql
error: fixture source part: SQL logic error: not authorized (1)
```
exit: 1

### B-17
ClassGo's own test of an empty text primary key: a student whose `id` is `''` and a user whose `username` is `''` come back with the key `''`, not NULL, into a fresh database (rule 5).
```console
$ backup-restore gotest ./internal/backup TestBackupRestore_EmptyTextPrimaryKeyKeepsIdentity
PASS TestBackupRestore_EmptyTextPrimaryKeyKeepsIdentity
```
exit: 0

### B-18
ClassGo's own test of a failing row: a backup whose `attendance` CSV has a row that cannot be inserted restores nothing of `attendance`, still restores `rooms`, and returns an error naming `classgo.attendance` (rule 7).
```console
$ backup-restore gotest ./internal/backup TestBackupRestore_RowErrorRollsBackTable
PASS TestBackupRestore_RowErrorRollsBackTable
```
exit: 0
