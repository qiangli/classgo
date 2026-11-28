# Upgrade and migration contract (`CONTRACT.md`)

Behaviour of ClassGo's database upgrade path: what the production boot order, `database.MigrateDB` then `database.SeedSampleData` (as `main.go` runs them at every start), does to a SQLite database, a fresh one or one from an older install. Spec v0.1 (2026-11-28), lifted from the running code on synthetic legacy-schema databases. Nothing here reads a real ClassGo database, data folder, configuration or credential, and nothing reaches the network.

This is a narrow surface of the platform (the Shell), which is otherwise not lifted: it covers the upgrade of the database only.

## How assertions are judged

- Commands run from this folder, so `examples/` paths are relative to it. `migration` is the launcher the lifecycle's `build` step writes; it runs the verbs under "Commands".
- **State model: independent assertions.** Every `upgrade`, `remigrate` and `fresh` makes a new SQLite file in a new temporary directory, loads the fixture into it, runs the steps, prints the report and removes the directory. No assertion depends on another, and a run leaves nothing behind.
- Plain text is compared exactly as a console block gives it. Standard output and standard error are judged together. No output of this surface is JSON, so there is no open marker and no placeholder.
- The reports hold no time, path or other run-specific value.

## Scope

| Part | Where it lives | In this spec |
|---|---|---|
| `MigrateDB` and the steps it runs (column renames, the `adhoc` to `personal` item type, added columns, the copy into `task_items`, `user_preferences`, the schema) | `internal/database/migrate.go` | yes; the only candidate file |
| `SeedSampleData` (the sample task items of an empty `task_items`) | `internal/database/seed.go` | yes, as the second boot step; not a candidate file |
| The boot order | `main.go` (`MigrateDB`, then `SeedSampleData`, then the legacy Memos credential import) | the first two steps; not a candidate file |
| The legacy Memos credential import (`MigrateUsersFromMemos`) | `internal/database/migrate.go` | cited only, through ClassGo's own test (U-09) |
| `--rebuild-db` (`DropIndexTables`), the spreadsheet import, backup and restore | Go | no |

## Fixtures

All fixtures are synthetic: made-up names, `example.test` addresses, no real data. Each is a plain SQL file that the harness runs on an empty SQLite file before the boot order, under rule 8.

| File | What it is | Assertions |
|---|---|---|
| `examples/legacy-no-tracker-items.sql` | an install from before the schema migrations, with no legacy tracker items: the control | U-02, U-03 |
| `examples/legacy-tracker-items.sql` | the same install with one legacy global tracker item (`tracker_items`) and one legacy per-student item (`student_tracker_items`): the B2 case | U-04, U-05 |
| `examples/upgraded-once-empty-task-items.sql` | the B2 install after exactly one `MigrateDB` of the build before the fix and no `SeedSampleData`: a first start that stopped between the two. The schema is current, `task_items` exists and is empty, the two legacy items are still there | U-06, U-07 |
| `examples/upgraded-once-late-signoff.sql` | the interrupted install with one more tracker response, a late sign-off as the current schema stores it (`due_date` 2026-02-15, `is_late` 1, `responded_by` T01): that fixture's dump plus one hand-written INSERT | U-17 |
| `examples/legacy-adhoc-late-columns.sql` | the B2 install whose `tracker_responses` still has the old `adhoc` CHECK but already has `due_date`, `is_late` and `responded_by`, with one late sign-off response (`due_date` 2026-02-15, `is_late` 1, `responded_by` T01): written by hand for the review of the fix | U-19 |
| `examples/legacy-personal-other-student.sql` | the B2 install with a second student, S002, whose personal (`adhoc`) response names item id 1, the id of S001's legacy per-student item: written by hand for the review of the fix | U-20 |
| `examples/buggy-upgrade-sample-items.sql` | the B2 install after one boot (`MigrateDB`, then `SeedSampleData`) of the build before the KI-1/KI-2 fix: the schema is current, `task_items` holds the 31 sample items and no legacy-derived row, the two legacy items are still in the legacy tables; plus two tracker responses made since (one to sample item 1, whose id is also that of legacy `tracker_items` #1, and a late sign-off to S001's sample item 22): the KI-3 case, that boot's dump plus one hand-written INSERT | U-22, U-23 |
| `examples/buggy-upgrade-orphan-student.sql` | the buggy-upgraded install with one more legacy per-student item, #2, whose student S999 is not in `students`: that fixture plus one hand-written INSERT, written for the review of the KI-3 fix | U-25 |
| `examples/not-sql.sql` | a file that is not SQL | U-11 |

The two legacy fixtures mirror `legacyfixture.CreateOldSchemaClassGoDB` (`internal/database/testdata/legacyfixture`), which ClassGo's own tests use: `sign_in_time` and `sign_out_time` on `attendance`, the item type `adhoc` on `tracker_responses`, `due_date` on the tracker tables, a two-column key on `user_preferences`, and no `users` or `task_items` table. The third was made by running that one `MigrateDB` on the second fixture and dumping the result with the `sqlite3` shell's `.dump`; it is the state that one `MigrateDB` of the build before the KI-1/KI-2 fix (commit `1dd6064`) left, which the second subtest of the then pinned test reached. The fixed build no longer leaves this state, but an install that an earlier build left in it must still start.

## Rules

1. **The boot order is the production one.** Step 1 is `MigrateDB`; step 2 is `SeedSampleData`, and it runs only when step 1 succeeded, because `main.go` stops the program when `MigrateDB` fails. `remigrate` adds step 3, a second `MigrateDB`: the next start of the program. It runs whether or not step 1 succeeded, because the next start runs `MigrateDB` again either way (U-07).
2. **A fresh database gets the current schema and the sample items.** `SeedSampleData` adds its 31 sample task items only when `task_items` has no row that is not deleted (U-01). A legacy install with no legacy items gets the same 31 (U-02).
3. **An upgrade keeps the tracker responses**: the two legacy responses are still there after it (U-02, U-04, U-06), and responses of legacy items are relinked to the ids those items get in `task_items` (U-16, U-17). A personal response is relinked only onto an item of its own student; one whose legacy item id belongs to another student's item keeps its item id as it is (U-20). Every rebuild of `tracker_responses` (the `adhoc` to `personal` one and the one of the copy step) keeps every column the old table has, with its values, and recreates its three indexes (U-19).
4. **Legacy tracker items arrive in `task_items`** (known issue KI-1, fixed by `legacy-items-carried`). A row of `task_items` that came from a legacy table carries that table's name in `legacy_table` and its id in `legacy_id` (`MigrateDB` adds those two columns, nullable, to a `task_items` that lacks them, before either step below, and then checks that both are there; if adding them failed, it logs one line and skips both steps for that start, and the start goes on); the report counts those rows as `rows task_items (legacy)`. Completion is recorded per legacy table in a small table, `migration_state` (`key` primary key, `done_at`; ClassGo had no settings table that `--rebuild-db` leaves alone), under the keys `legacy_recovery:tracker_items` and `legacy_recovery:student_tracker_items`. The table is created by its first record, so an install whose legacy tables are empty (every new install) never gets it, and a freshly migrated database has the same, empty tables as before for a backup restore. `MigrateDB` copies the legacy items after the schema exists and before `SeedSampleData`, only while `task_items` has no row at all and neither record is there, and writes both records in the same transaction: global items as scope 1, per-student items as scope 3 with their student, in one transaction, and any error stops `MigrateDB` instead of copying nothing. On the B2 fixture both items arrive on the first start (U-04, U-16) and the next start copies nothing again (U-05). Because `task_items` is then not empty, `SeedSampleData` adds no sample items to such an install (owner default, an open question: "Not covered"). An install that a build before this fix already upgraded (the sample items in `task_items`, the legacy items left behind) was known issue KI-3, fixed by `recover-buggy-upgrade`: rule 4a.
4a. **Legacy items left behind by an earlier build are recovered** (known issue KI-3, fixed by `recover-buggy-upgrade`). After the copy step, `MigrateDB` runs a separate recovery step. It works per legacy table, once: a legacy table with no row needs no record (nothing writes the legacy tables) and costs one `EXISTS` check; a table whose record is in `migration_state` is never looked at again, so every later start costs two primary-key lookups, and a recovered item that is later deleted, even from the table and even if it was the table's only one, stays deleted. A table without its record is recovered when it shows the signature of such an install: it has rows, no `task_items` row carries its marker (`legacy_table` equal to that table's name), and no `task_items` row has only half a marker (`legacy_id` set, `legacy_table` null). Either way its record is then written in the same transaction, whether it appended many items, none (every item skipped), or there was nothing to recover; an install the copy step upgraded on a build without the records gets them this way, without a recovery. It appends every item of an open table, mapped as the copy step maps it, global items first, each in id order, and each with its legacy `active` and `deleted` values (owner default: recovered items keep their own active state), except a per-student item whose student is not in `students` (active or not): that item stays in its legacy table and the count is logged (U-25). It copies no response, relinks no response (on such an install a response's item id may name a legacy item or a task item made since), changes no existing row of `task_items`, runs in one transaction, returns any error of the copy, and logs how many items it recovered. It never stops a start for its own preconditions: when there are legacy per-student items but `students` has no row yet (as during `--rebuild-db`, before the spreadsheet import) it recovers the global items, logs one line, and leaves the per-student items, and their record, for a later start. On the buggy-upgraded fixture both legacy items arrive after the 31 sample items, and the four responses are unchanged (U-22); the next start adds nothing (U-23). On a new install and on an install the copy step upgraded it does nothing (U-01, U-05, U-24).
5. **A repeated `MigrateDB` is a no-op** (known issue KI-2, fixed by `repeat-migrate-noop`). The copy step rebuilds `tracker_responses` with every column, `due_date`, `is_late` and `responded_by` included, and with its three indexes, so their values are kept (U-17). An install whose first start stopped between `MigrateDB` and `SeedSampleData` on an earlier build starts normally and gets its legacy items (U-06), and every later `MigrateDB` succeeds and changes nothing (U-03, U-05, U-07, U-17).
6. **ClassGo's own tests check the same behaviour** (U-08, U-09, U-21, U-24): `TestLegacyInstall_LegacyTrackerItemsMigration_CarriedAndIdempotent` (it replaced the test that pinned KI-1 and KI-2), `TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered` (the recovery of rule 4a: the active state of each recovered item, an inactive one included, the log lines, the unchanged sample items and responses, no recovery on a new install, a second start, a partly marked install or after a recovered item was deleted from the table, the skip of an item of an unknown student, the wait of only the per-student items while `students` is empty, a first start and a recovery that succeed when `task_items`, empty or not, lacks the marker columns, a start that skips both steps with a log line when adding them fails, the records of each table (a hard-deleted sole per-student item stays deleted, a table of unknown students only is tried once), both records written by the copy step, which then never enters the recovery, even with its markers cleared, and no record and no `migration_state` on a new install) and the legacy Memos credential import.
7. **A fixture is refused when it cannot be read or does not load**, and then no step runs (U-10, U-11).
8. **A fixture can only build the database it is loaded into.** It is split into statements at the semicolons outside quotes (`'...'`, `"..."`, a backquote pair, `[...]`) and comments (`--` to the end of the line, `/* */`). Before any statement runs, each must be of one of these kinds, keywords ignoring case: `CREATE TABLE`, `CREATE INDEX`, `CREATE UNIQUE INDEX`, `INSERT INTO`, `BEGIN`, `BEGIN TRANSACTION`, `COMMIT`, `PRAGMA foreign_keys`; and no statement may name `load_extension`. Any other statement refuses the whole fixture: `ATTACH`, `VACUUM` (`VACUUM INTO` writes a file), `CREATE TRIGGER` or `VIEW`, `SELECT`, `DELETE`, `UPDATE`, `DROP`, any other `PRAGMA`. Boundary pair: `INSERT INTO t VALUES ('x;ATTACH')` is one allowed statement (the semicolon is inside a quote), while a following `ATTACH '...' AS y` refuses the fixture (`checks/selftest.bsh`; U-11 refuses a first statement that is not SQL). The statements then run on one connection whose limit of attached databases is 0.

## Commands

- **`migration upgrade FIXTURE [--rows]`** loads `FIXTURE` (a path to a SQL file) into a new SQLite file, runs steps 1 and 2, and prints the report (U-02, U-04, U-06); with `--rows`, the report and its rows (U-16).
- **`migration remigrate FIXTURE [--rows]`** does the same, then step 3, and prints the report (U-03, U-05, U-07); with `--rows`, the report and its rows (U-17).
- **`migration fresh`** runs steps 1 and 2 on an empty SQLite file, with no fixture, and prints the report (U-01).
- **`migration gotest PKG NAME`** runs ClassGo's own go test `NAME` in package `PKG` of the implementation and prints exactly `PASS NAME` with exit 0, or `FAIL NAME` with exit 1 (shapeware spec §6) (U-08, U-09). `NAME` must match `^Test[A-Za-z0-9_]+$` and `PKG` must be `.` or `./` followed by segments of letters, digits, `_` and `-` joined by `/` (so no empty, `.` or `..` segment and no `...`); anything else prints `FAIL NAME`, exit 1, without running go. The test runs as `-run '^NAME$'`, and passes only with exit 0, exactly one top-level `--- PASS: NAME` line and no `--- FAIL` line. The refusals are checked by `checks/selftest.bsh` (a `gotest` assertion in this contract may only take the passing form).
- These are the only forms. Any other command line, including a verb with too few or too many operands or an option other than `--rows` in third place, prints the usage text `usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME` on standard error with exit 2 (U-12 to U-15, U-18).

## Output rules

The report is closed: exactly these lines, in this order, and nothing else, with exit 0 whatever a step returned. It describes the surface, not the implementation's internals, so an implementation has nothing to add.

1. One line per step that the verb has: `step 1 MigrateDB: R`, `step 2 SeedSampleData: R`, and for `remigrate` `step 3 MigrateDB: R`. `R` is `ok`; or `error: ` and the error text; or `not run` (rule 1). The error text is the error as the database layer returns it, normalized: every run of white space, line breaks included, becomes one space, and the ends are trimmed.
2. `rows T: N` for `T` = `tracker_items`, `student_tracker_items`, `task_items`, in that order; then `rows task_items (legacy): N`, the rows of `task_items` whose `legacy_table` is not null; then `rows T: N` for `tracker_responses` and `users`. `N` is the row count, or the word `absent` when the table does not exist.
3. `column tracker_responses.due_date: present` or `absent`.
4. `index idx_tr_due_date: present` or `absent`.
5. With `--rows`, then: one line per task item that came from a legacy table, ordered by that table's name and its id, `legacy item: TABLE #LEGACY_ID -> task_items #ID scope SCOPE student STUDENT name NAME` (`STUDENT` is `-` when the item has none), or the single line `legacy item: none`; for `remigrate`, the line `legacy items after step 3: same as after step 2` or `legacy items after step 3: differ from after step 2`, comparing those lines, ids included; then one line per tracker response, ordered by id, `response #ID: ITEM_TYPE item ITEM_ID ITEM_NAME STATUS due_date V is_late V responded_by V`, where `V` is the stored value as text, `null`, or `absent` when the column does not exist (U-16, U-17).

Errors of the launcher itself go to standard error as one line, exit 1: `error: cannot read fixture FIXTURE` (U-10), and `error: fixture FIXTURE does not load: TEXT` (U-11), where `TEXT` is `statement N is not allowed: ` and the statement's first three words (rule 8), or the database layer's error normalized as above.

## Not covered

- The legacy Memos credential import, beyond ClassGo's own test (U-09).
- Whether an upgraded install with legacy items should also get the 31 sample items. Owner default, applied and open for the owner: no; sample items are for a new install, or a legacy install without legacy items (U-02). U-04 to U-07 show `rows task_items: 2`; the features `legacy-items-carried` and `repeat-migrate-noop` leave the total open (`...`).
- Whether items recovered on an install that an earlier build upgraded (rule 4a) should arrive active. Owner default, applied and open for the owner: each keeps its legacy `active` value (U-24). The responses of such an install are never relinked, so a response to a legacy item keeps the item id it had, which may now name a sample item.
- The copy step of a first start (rule 4) shares the recovery's column mapping (the same two statement builders), but not its check of the student: it still copies a per-student item whose student is not in `students`, as before. The check is the recovery's own filter, so the copy step is unchanged; adding it there is open for the owner, because a first start under `--rebuild-db` runs `MigrateDB` before the spreadsheet import fills `students`, and the copy step, which runs only once, would then drop every per-student item for good.
- A known limit, open for the owner: after the recovery, a legacy per-student item it skipped (its student not in `students`) stays in its legacy table, and nothing retries it, because the table's record is written. So if `students` is only partly filled at that start, a later import of the missing students does not bring their items back. The way out by hand: delete the `legacy_recovery:student_tracker_items` row of `migration_state` and restart; the next start recovers the per-student items again, if no `task_items` row carries their marker (otherwise delete those rows as well, or nothing is recovered).
- A known limit: the records in `migration_state` are what makes both steps one-time. If someone deletes them by editing the database directly (no page of ClassGo shows or edits that table), an install that still shows the signature (legacy rows, no marker of that table) is recovered again. A known limit, open for the owner: a backup restored into a freshly migrated database brings no `migration_state` back, because that table is created by its first record and the restore skips a table the target lacks. The next start then judges the restored install by the signature alone: a table whose recovered items are all still there is only recorded, but if a recovered item was deleted from the table before the backup and no other row of that table carries its marker, that table's legacy items are appended again, once, and then recorded. While the marker columns cannot be added, every start logs the skip line and copies nothing.
- Item type `class` on an install that has never had the copy step's rebuild (every new install, and every install with no legacy items): its `tracker_responses` keeps the CHECK of `global` and `personal`, so a response to a class-scope item cannot be inserted. The same bug was recorded by the check-in lift for respond. Recommendation: its own story, not B2: it touches the schema of every install, not only the upgrade of legacy ones, and needs its own rebuild on a gate of the CHECK text, with the check-in surface's own tests.
- Responses whose legacy item no longer exists, and personal responses whose legacy item id belongs to another student's item (U-20), keep their item id unchanged; such a response may then name an unrelated task item id. Open for the owner.
- Databases from versions between the oldest legacy schema and today, other than the interrupted first start.
- A `gotest` of a test that fails: the lint allows a `gotest` assertion only in its passing form.
- Concurrency (two processes starting on one file), file permissions, a full disk.

## Assertions from real runs

Captured on 2026-11-28 from the reference: the harness built by this folder's lifecycle against the certified commit, on the venue recorded in `SKILL.md`. Assertions U-22 and U-23 pinned known issue KI-3 on the fixed build of KI-1 and KI-2 (sprint-741, commit `448e7fc`); they, U-24 and U-25 (added with the review of that fix), now hold the output of the KI-3 candidate (`internal/database/migrate.go`), captured on 2026-11-28 on the same venue. Assertions U-04 to U-08, U-16 and U-17 pinned known issues KI-1 and KI-2 on that reference; they, and U-19 to U-21 (added with the review of the fix), now hold the output of the fixed build (the KI-1/KI-2 candidate, `internal/database/migrate.go`), captured on 2026-11-28 on the same venue.

### U-01
A new install: an empty database through the boot order gets the current schema and the 31 sample task items.
```console
$ migration fresh
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 0
rows student_tracker_items: 0
rows task_items: 31
rows task_items (legacy): 0
rows tracker_responses: 0
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-02
The control: a legacy install with no legacy tracker items upgrades; its two tracker responses are kept.
```console
$ migration upgrade examples/legacy-no-tracker-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 0
rows student_tracker_items: 0
rows task_items: 31
rows task_items (legacy): 0
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-03
The control started again: the second MigrateDB is a no-op.
```console
$ migration remigrate examples/legacy-no-tracker-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 0
rows student_tracker_items: 0
rows task_items: 31
rows task_items (legacy): 0
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-04
A legacy install with tracker items upgrades (KI-1 fixed): both legacy items reach task_items, and no sample items are added.
```console
$ migration upgrade examples/legacy-tracker-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-05
The same install on the next start (KI-1 fixed): MigrateDB is a no-op; the two legacy items are still the only task items.
```console
$ migration remigrate examples/legacy-tracker-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-06
An install whose first start on an earlier build stopped between MigrateDB and SeedSampleData starts again (KI-2 fixed): MigrateDB succeeds, the legacy items are carried over, and due_date and idx_tr_due_date are present.
```console
$ migration upgrade examples/upgraded-once-empty-task-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-07
The same install on the next start (KI-2 fixed): MigrateDB succeeds again and changes nothing.
```console
$ migration remigrate examples/upgraded-once-empty-task-items.sql
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
```
exit: 0

### U-08
ClassGo's test of the legacy tracker items passes: the boot order carries them into task_items (KI-1), and a repeated MigrateDB, with or without SeedSampleData, is a no-op (KI-2).
```console
$ migration gotest ./internal/database TestLegacyInstall_LegacyTrackerItemsMigration_CarriedAndIdempotent
PASS TestLegacyInstall_LegacyTrackerItemsMigration_CarriedAndIdempotent
```
exit: 0

### U-09
ClassGo's characterization test of the legacy install without tracker items passes: three MigrateDB runs succeed and the Memos credential import is idempotent and leaves its source untouched.
```console
$ migration gotest ./internal/database TestLegacyInstall_MigrateDBAndMemos_IdempotentAndUntouched
PASS TestLegacyInstall_MigrateDBAndMemos_IdempotentAndUntouched
```
exit: 0

### U-10
A fixture that does not exist is refused.
```console
$ migration upgrade examples/missing.sql
error: cannot read fixture examples/missing.sql
```
exit: 1

### U-11
A fixture whose first statement is not of an allowed kind (here, not SQL at all) is refused before anything of it runs.
```console
$ migration upgrade examples/not-sql.sql
error: fixture examples/not-sql.sql does not load: statement 1 is not allowed: this is not
```
exit: 1

### U-12
A verb without its fixture prints the usage.
```console
$ migration upgrade
usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME
```
exit: 2

### U-13
No verb prints the usage.
```console
$ migration
usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME
```
exit: 2

### U-14
An unknown verb prints the usage.
```console
$ migration downgrade examples/legacy-tracker-items.sql
usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME
```
exit: 2

### U-15
`fresh` takes no fixture.
```console
$ migration fresh examples/legacy-tracker-items.sql
usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME
```
exit: 2

### U-16
The rows for a legacy install with tracker items (KI-1 fixed): each legacy item is in task_items with its table, id, scope and student, and the two legacy responses keep their contents and are relinked to the new item ids.
```console
$ migration upgrade examples/legacy-tracker-items.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 2
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #2 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #1 scope 1 student - name Legacy Global Check
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 2 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
```
exit: 0

### U-17
The rows for an interrupted install with a late sign-off response (KI-2 fixed): every MigrateDB succeeds, the second leaves the same legacy items with the same ids, and the due date, late flag and signer of every response are kept.
```console
$ migration remigrate examples/upgraded-once-late-signoff.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 3
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #2 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #1 scope 1 student - name Legacy Global Check
legacy items after step 3: same as after step 2
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 2 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: personal item 2 Legacy Adhoc Homework done due_date 2026-02-15 is_late 1 responded_by T01
```
exit: 0

### U-18
`--rows` is the only option, and only after the fixture.
```console
$ migration upgrade examples/legacy-tracker-items.sql --all
usage: migration upgrade FIXTURE [--rows] | remigrate FIXTURE [--rows] | fresh | gotest PKG NAME
```
exit: 2

### U-19
An install whose tracker_responses still has the old 'adhoc' CHECK but already holds the late sign-off columns, with data: the 'adhoc' rebuild keeps every column and its values, every MigrateDB succeeds, and the late response keeps its due date, late flag and signer.
```console
$ migration remigrate examples/legacy-adhoc-late-columns.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 3
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #2 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #1 scope 1 student - name Legacy Global Check
legacy items after step 3: same as after step 2
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 2 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: personal item 2 Legacy Adhoc Homework done due_date 2026-02-15 is_late 1 responded_by T01
```
exit: 0

### U-20
A personal response of a second student whose item id is another student's legacy item: it is not relinked onto that student's new task item and keeps its item id.
```console
$ migration upgrade examples/legacy-personal-other-student.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 2
rows task_items (legacy): 2
rows tracker_responses: 3
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #2 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #1 scope 1 student - name Legacy Global Check
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 2 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: personal item 1 Other Student Homework done due_date null is_late 0 responded_by null
```
exit: 0

### U-21
ClassGo's test of the response states passes: the 'adhoc' rebuild keeps every column and its data (one the schema does not know included) and all three indexes, and the relink never moves a personal response onto another student's item.
```console
$ migration gotest ./internal/database TestLegacyInstall_TrackerResponsesKeptThroughUpgrade
PASS TestLegacyInstall_TrackerResponsesKeptThroughUpgrade
```
exit: 0

### U-22
An install that an earlier build already upgraded, with responses made since (KI-3 fixed): the two legacy items are recovered into task_items after the 31 sample items, and the four responses are kept as they are, none relinked.
```console
$ migration upgrade examples/buggy-upgrade-sample-items.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 33
rows task_items (legacy): 2
rows tracker_responses: 4
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #33 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #32 scope 1 student - name Legacy Global Check
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 1 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: global item 1 Weighted GPA Update done due_date null is_late 0 responded_by null
response #4: personal item 22 Algebra Chapter 5 Homework done due_date 2026-03-10 is_late 1 responded_by T01
```
exit: 0

### U-23
The same install on the next start (KI-3 fixed): MigrateDB succeeds again and recovers nothing more; the legacy items keep their ids.
```console
$ migration remigrate examples/buggy-upgrade-sample-items.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 1
rows task_items: 33
rows task_items (legacy): 2
rows tracker_responses: 4
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #33 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #32 scope 1 student - name Legacy Global Check
legacy items after step 3: same as after step 2
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 1 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: global item 1 Weighted GPA Update done due_date null is_late 0 responded_by null
response #4: personal item 22 Algebra Chapter 5 Homework done due_date 2026-03-10 is_late 1 responded_by T01
```
exit: 0

### U-24
ClassGo's test of the recovery passes: on a buggy-upgraded install each legacy item is appended once with its own active state and the count is logged, no sample item or response changes; a second start, a new install, an install the copy step upgraded, a partly marked install and a restart after a recovered item was deleted from the table recover nothing; an item of an unknown student is skipped and counted, only the per-student items wait while students is empty, a task_items without the marker columns, empty or not, gets them and does not stop the start, a failed ALTER skips both steps with a log line, and the per-table records in migration_state make each table one-time (written by the copy step too; a new install has none).
```console
$ migration gotest ./internal/database TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered
PASS TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered
```
exit: 0

### U-25
A buggy-upgraded install with a legacy per-student item of a student not in students: the recovery skips that item (it stays in student_tracker_items) and recovers the other two; a second start changes nothing.
```console
$ migration remigrate examples/buggy-upgrade-orphan-student.sql --rows
step 1 MigrateDB: ok
step 2 SeedSampleData: ok
step 3 MigrateDB: ok
rows tracker_items: 1
rows student_tracker_items: 2
rows task_items: 33
rows task_items (legacy): 2
rows tracker_responses: 4
rows users: 0
column tracker_responses.due_date: present
index idx_tr_due_date: present
legacy item: student_tracker_items #1 -> task_items #33 scope 3 student S001 name Legacy Adhoc Homework
legacy item: tracker_items #1 -> task_items #32 scope 1 student - name Legacy Global Check
legacy items after step 3: same as after step 2
response #1: global item 1 Legacy Global Check done due_date null is_late 0 responded_by null
response #2: personal item 1 Legacy Adhoc Homework not_done due_date null is_late 0 responded_by null
response #3: global item 1 Weighted GPA Update done due_date null is_late 0 responded_by null
response #4: personal item 22 Algebra Chapter 5 Homework done due_date 2026-03-10 is_late 1 responded_by T01
```
exit: 0
