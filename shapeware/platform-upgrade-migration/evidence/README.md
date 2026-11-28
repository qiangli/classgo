# Evidence (Sprint 741, story L-P1: lift the upgrade and migration path)

Gate runs of 2026-11-28 (rerun after the grader was hardened, the pinned test became a candidate file, and the review fixes below) through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the SQL fixtures of
`examples/`, loaded into a new temporary SQLite file per run. No real ClassGo
database, data folder, configuration, session or credential was used, no
ClassGo server was started, and nothing reached the network.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `1dd60641b46b27c3f2defeb2208873aee65da0b0`; no Go file outside `shapeware/`, template, route, config or schema differs from it on the lift branch |
| Upgrade code | `internal/database/migrate.go`, sha256 `2cf20b26ab58cdb6ee23383289e352650f71f5731e7bf347788fe6e37fa10bd3` |
| Harness | `harness/main.go`, sha256 `18b118a49f53fa71ec826753d3d7db455bb0dcb7bc64b8529c295f7197ef4207` |
| Contract | `CONTRACT.md`, sha256 `4c6d6133c0ab7fdbaf516e1a9367f2132e42c74f529f2e5ba4ab045e397dd0fc` (the `contract_sha256` in `cert.json`), 18 assertions |
| Judge | conform 0.1.1, a standalone build of commit `75bc1c2`, passed in as `CONFORM`; it reports its own build's Go (`go_version` in `cert.json`) |
| Go that built and ran ClassGo | `go version go1.26.1 darwin/arm64` (`go-version.txt`, written by the `build` step in the implementation and copied by `cert`) |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `platform-upgrade-migration` and `reports-weekly-summary` | under 1 s |
| `test` | 15 PASS, 8 TBD (`legacy-items-carried`, `repeat-migrate-noop`), no FAIL; then `checks/selftest.bsh` 16 PASS | 5 s |
| `cert` | PASS: 18 of 18 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 13 s |
| `mutate` | 36 mutants in 4 shards run side by side, strength 9/9 in each: every mutant killed (`mutate.K-of-4.log`) | 52 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit, which does not contain this folder: the harness was compiled from the copied folder through the Go overlay), build, test all ok (31 PASS with the self-test, 8 TBD) | 21 s |
| repository `make test` | all 8 packages ok, 555 tests passed, none failed | not timed |

## The known issues, as observed

- **KI-1** (todo `1729d79ab1b5`): `upgrade examples/legacy-tracker-items.sql`
  succeeds, and `rows task_items (legacy)` is `0` after the first start
  (U-04) and after the next (U-05); `task_items` holds the 31 sample items
  only, and the two legacy rows stay in `tracker_items` and
  `student_tracker_items`. Two causes, both run: the copy step runs before
  the schema creates `task_items`, and is skipped once the sample items fill
  it; and when it does run, its inserts name `requires_signoff`, a column
  `task_items` does not have (a probe insert answered
  `SQL logic error: table task_items has no column named requires_signoff (1)`),
  and the errors are ignored, so it copies nothing. The correct behaviour is
  the tbd feature `legacy-items-carried`.
- **KI-2** (todo `1729d79ab1b5`): on `examples/upgraded-once-empty-task-items.sql`
  (a first start that stopped between `MigrateDB` and `SeedSampleData`),
  `MigrateDB` fails with `SQL logic error: no such column: due_date (1)`;
  `tracker_responses` is left without `due_date` (and without `is_late` and
  `responded_by`) and without `idx_tr_due_date` (U-06). The next start fails
  the same way (U-07): such an install cannot start. The correct behaviour
  is the tbd feature `repeat-migrate-noop`.

## Candidate check

`checks/candidate.bsh` graded work copies of the lift branch. The trial fix
(in `migrate.go`: run the copy into `task_items` after the schema, drop
`requires_signoff` from its inserts, keep `due_date`, `is_late` and
`responded_by` and recreate `idx_tr_due_date` when it rebuilds
`tracker_responses`; in `legacy_install_test.go`: expect 2 legacy rows and a
second `MigrateDB` that succeeds) was written only to test the grader and the
tbd lines; it is not proposed here and was removed afterwards.

On commit `6d250c3` (after the review fixes):

| Work copy | Result |
|---|---|
| unchanged | passed: 15 PASS, 8 TBD, self-test 16 PASS, regression ok, `VARIANT 0.1.0+shaped.none` (42 s) |
| the trial fix, the flipped test and the spec change, graded with `--spec-change` | passed: 23 PASS, 0 TBD, self-test 16 PASS, regression ok, `SPEC-CHANGE files: CONTRACT.md SKILL.md features.yaml`, assertions U-04 to U-07, U-16 and U-17 changed, `VARIANT 0.1.0+shaped.6a9551c` (41 s). Its spec: the six pinning lines and those assertions take the fixed output, both tbd features `verified`, KI-1 and KI-2 `fixed` with `fixed-by:`. Its contract also passed `conform cert` (3 runs, none noisy) and `conform spec check` |

On commit `9522465` (before the review fixes; the grader is unchanged since):

| Work copy | Result |
|---|---|
| one comment line added to `main.go` (not a candidate file) | failed fast on `change within metadata.candidate-files (main.go)`: nothing built or run (5 s) |
| an extra Go file in the copy's `harness/` | failed fast on `protected .../harness/extra.go unchanged`: nothing built or run (5 s). Built directly with the `build` step, a copy whose `harness/extra.go` does not compile still built: only this folder's `harness/` reaches the harness |
| the trial fix and the flipped test, no spec change | failed on the verified lines that pin KI-1 and KI-2; the regression passed in the snapshot |

The `task_items: 2` of the trial spec assumes no sample items on an upgraded
install; that is the owner's open question in `SKILL.md`, not a decision.

## KI-3: recovery of a buggy-upgraded install (story B2b, 2026-11-28)

Issue to spec, then the shaped fix, on sprint-741 after B2 (commit `448e7fc`).

- **Reproduced.** `examples/buggy-upgrade-sample-items.sql` is one boot of commit
  `1dd6064` (the build before the KI-1/KI-2 fix) on `legacy-tracker-items.sql`,
  dumped, plus two responses made since. On the B2 build, `upgrade` and
  `remigrate` of it report `rows task_items: 31`, `rows task_items (legacy): 0`
  and `legacy item: none` (U-22, U-23 as first pinned); the tbd lines of
  `recover-buggy-upgrade` printed TBD (acceptance 44 PASS, 3 TBD, 0 FAIL).
- **Go test.** `TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered` failed on
  the B2 build (no legacy row, no log line, 31 items instead of 34) and passes
  on the fix.
- **Candidate.** Graded from the installed folder of the main checkout with
  `IMPL` a `git archive sprint-741` export and `--spec-change`: passed, 2
  candidate files changed, self-test 16 PASS, regression ok,
  `SPEC-CHANGE files: CONTRACT.md SKILL.md examples/buggy-upgrade-sample-items.sql features.yaml`,
  assertions U-22, U-23, U-24 added (and U-21 listed as changed: its block now
  ends at the U-22 heading, one blank line; its text is unchanged),
  `VARIANT 0.1.1+shaped.2814526`.
- **Gates on the changed contract, fixed build.** `migrate.go` sha256
  `d53ea5041c756d6e98693e88c6e6a0582e2d6d19c77849da172f3c69d9958a39`, harness
  unchanged, `CONTRACT.md` sha256
  `bd9dadaa59d76d6171a0d12e8c656883da3a5891d065cf65837f96d2ef643a8a`, 24
  assertions. `check`: no finding (conform main `75bc1c2`). `test`: 31 PASS
  and self-test 16 PASS, no TBD, no FAIL. `cert`: 24 of 24 in each of 3 runs,
  none noisy (`cert.json`). `mutate`: 48 mutants in 4 shards, strength 12/12 in
  each, all killed. Repository `make test`: 8 packages ok, 565 PASS, 0 FAIL;
  `go vet ./...` and `gofmt -l .` clean.
- **Boot of the real binary.** A copy of the fixture as a SQLite file, a temp
  data folder, database, HOME and working directory, a random port, booted
  twice (HTTP 200 each time). Boot 1 logged
  `Recovered 2 legacy tracker item(s) into task_items` and left 33 task items
  (`tracker_items #1 -> #32`, `student_tracker_items #1 -> #33`, both active),
  the 31 sample rows byte-identical and `tracker_responses` unchanged. Boot 2
  logged no recovery and changed nothing (same digests of `task_items` and
  `tracker_responses`).

### KI-3 review fixes (codex gpt-6-sol review of `cd9d99c`, 2026-11-28)

Five findings, fixed in one change (`df75f8a`); each has a check that fails
on `cd9d99c` and passes after: the subtests of
`TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered` named below, and the
fixture `buggy-upgrade-orphan-student.sql` (U-25).

| Finding | Check | Before (`cd9d99c`) | After |
|---|---|---|---|
| 1 (high): a `task_items` without `legacy_table`/`legacy_id` made `MigrateDB` fail | `TaskItemsWithoutMarkerColumns` | `MigrateDB` failed: `no such column: ti.legacy_table` | succeeds; one skip line per start |
| 2 (high): a correlated, unindexed marker scan at every start | the gate of 3 (`PartlyMarkedInstallIsLeftAlone`, `InstallUpgradedByFixedCopy`) | every start ran the scan, and appended a legacy row added later | a few `EXISTS` checks; no scan, nothing appended |
| 3 (medium): a half marker (NULL `legacy_table` or `legacy_id`) duplicated items | `PartlyMarkedInstallIsLeftAlone` | recovered 3 again | nothing recovered, `task_items` unchanged |
| 4 (medium): a hard-deleted recovered item came back | `HardDeletedRecoveredItemStaysDeleted` | recovered 1 again | stays deleted |
| 5 (medium): an item of a student not in `students` was copied | `UnknownStudentItemSkipped`, U-25; and `DeferredWhileStudentsEmpty` for the empty-`students` case | orphan recovered as `#34` (U-25), and with no student at all, everything recovered at once | skipped and counted; with `students` empty the step waits |

Re-graded from the installed folder of the main checkout, `IMPL` a
`git archive sprint-741` export, work copy a `git archive df75f8a` export
with `evidence/` as on sprint-741: passed, 2 candidate files, self-test 16
PASS, regression ok, U-22 to U-25 added (U-21 listed as changed, as above),
`VARIANT 0.1.1+shaped.35a78e2`.

Gates on the fixed build: `migrate.go` sha256 `ec7878b6a081693ad85fd81329d5c715a65602430005f083bd5c549c9f573982`,
`CONTRACT.md` sha256 `4bd87cb910345ff48aa3f9ecc911feb6af7400890e40a12c39d24e7e11d60511`, 25 assertions. `check`: no
finding. `test`: 32 PASS and self-test 16 PASS, no TBD, no FAIL. `cert`: 25
of 25 in each of 3 runs, none noisy. `mutate`: 50 mutants in 4 shards
(13/13, 13/13, 12/12, 12/12), all killed. `make test`: 8 packages ok, 570
PASS, 0 FAIL; `go vet ./...` and `gofmt -l .` clean. Two boots of the real
binary (temp data folder, database, HOME and working directory, random
port, HTTP 200 each), on each of the two buggy-upgrade fixtures: boot 1
logged `Recovered 2 legacy tracker item(s) into task_items` (and, on the
orphan fixture, `Skipped 1 legacy student tracker item(s) whose student is
not in students`), giving 33 task items (`#32`, `#33`), the 31 sample rows
and the responses byte-identical; boot 2 logged nothing and changed
nothing.

### KI-3 re-review fixes (codex re-review of `df75f8a`, 2026-11-28)

The five fixes above confirmed; two more, in one change (`b48b89c`), each
with a subtest of `TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered`
that fails on `df75f8a` and passes after, and one limit recorded in
`CONTRACT.md`, "Not covered".

| Finding | Check | Before (`df75f8a`) | After |
|---|---|---|---|
| P1: an empty `task_items` without the marker columns, with legacy rows: the first-start copy inserts into them and `MigrateDB` failed | `EmptyTaskItemsWithoutMarkerColumns`, `NonEmptyTaskItemsWithoutMarkerColumns` | `migrate task_items: ... table task_items has no column named legacy_table`; the non-empty case was skipped and never got the columns | `addMissingColumns` adds both; first start copies, second is a no-op; the non-empty case is recovered |
| Doc: every marker of a table set to null by direct edits makes the next start copy that table again | "Not covered" | not recorded | recorded as a known limit |
| P2: an empty `students` deferred the global items too | `StudentItemsDeferredWhileStudentsEmpty` | nothing recovered while `students` was empty, then 3 at once | 2 global items at once, the per-student item on the start after `students` is filled; the gate is per legacy table |

Re-graded as before (`IMPL` a `git archive sprint-741` export, work copy a
`git archive b48b89c` export with `evidence/` as on sprint-741): passed, 2
candidate files, self-test 16 PASS, regression ok,
`VARIANT 0.1.1+shaped.6113d2b`. Gates on the fixed build: `migrate.go`
sha256 `64fd53caec64cca6fee84c5f3d3373adb10efdc38ebbfb85bfde40b61a2b2380`, `CONTRACT.md` sha256 `83beb708d0c78ce54e8fabe0eaf346e9c92c31e11412c1d78966a786cb217bb3`, 25
assertions. `check`: no finding. `test`: 32 PASS and self-test 16 PASS.
`cert`: 25 of 25 in each of 3 runs, none noisy. `mutate`: 50 mutants, all
killed. `make test`: 8 packages ok, 571 PASS, 0 FAIL; vet and gofmt clean.
Two boots on each buggy-upgrade fixture: the same results as above
(recovered 2, and skipped 1 on the orphan fixture; then nothing).

### KI-3 limits recorded (codex review of `3ffb013`, 2026-11-28)

Docs only (`54aa2cf`): two known limits for the owner in `CONTRACT.md`,
"Not covered", and the KI-3 text (a restore into a freshly migrated
database brings no `migration_state` back; per-student items skipped while
`students` is partly filled are not retried, with the manual way out). No
code and no assertion changed, so `mutate` was not rerun. Re-graded on
sprint-741 `d7b408a` as before: passed, `VARIANT 0.1.1+shaped.7724801`.
`cert` on the new contract (sha256 `66cb99f450add29b52f9c71cd2f9e3b7c909022427c8b6eceeb45d3ccff7b00d`): 25 of 25 in each
of 3 runs, none noisy.

### KI-3 round 3: completion recorded per table (re-review of `b48b89c`, 2026-11-28)

One change (`3ffb013`). Completion of each legacy table is recorded in
`migration_state` (keys `legacy_recovery:tracker_items`,
`legacy_recovery:student_tracker_items`) instead of being read from the
markers; the marker columns are checked after the schema. Each new subtest
of `TestLegacyInstall_BuggyUpgrade_LegacyItemsRecovered` fails on `b48b89c`
and passes after:

| Check | Before (`b48b89c`) | After |
|---|---|---|
| `HardDeletedSoleStudentItemStaysDeleted` | recovered again (`Recovered 1`) | stays deleted |
| `AllOrphanStudentTableRunsOnce` | skip line at every start | once |
| `FailedAddColumnSkipsBothSteps` (a second connection holds the write lock, so every ALTER gets SQLITE_BUSY) | `MigrateDB` failed: `no column named legacy_table` | skip line, start succeeds; next start copies |
| `RecordsWrittenByCopyStepNotByFreshInstall` | cleared markers re-copied (4 items) | copy step writes both records, nothing re-copied; a new install has no `migration_state` |
| `RecordsWrittenForCopyStepInstallWithoutThem` | no records | records written, no recovery |

Not as first asked: a new install writes no record, and `migration_state`
is created by the first record. With the table in the schema and records
written at once, `TestBackupWipeRestore_CompareRowCountsAndContents`
(internal/backup, not a candidate file) failed: on the branch base, every
table of a freshly migrated database must be seeded; on sprint-741
`d7b408a`, a restore into a freshly migrated database restored 20 of 21
tables, because the restore fills only empty tables.

`sprint-741` moved to `d7b408a` (a backup hotfix merge, no file of
`internal/database` or this surface) during this round. Graded from the
installed folder with `IMPL` a `git archive` of `d7b408a`, the work copy that
export with the 7 changed files of `3ffb013` laid over it: passed, 2
candidate files, self-test 16 PASS, regression ok,
`VARIANT 0.1.1+shaped.2410eff`. Gates on the fixed build: `migrate.go`
sha256 `d65ccf9fcf7836aac74d37cf429762e07bba2e358f9636e15c186a2aecbd7f59`, `CONTRACT.md` sha256 `766bcc9ce3ff967ab14481e4798d8c62f95622aa4404196f6668228f167c49f6`, 25
assertions. `check`: no finding. `test`: 32 PASS, self-test 16 PASS.
`cert`: 25 of 25 in each of 3 runs, none noisy. `mutate`: 50 of 50 killed.
`make test`: 8 packages ok, 576 PASS, 0 FAIL; vet and gofmt clean. Two boots
on each buggy-upgrade fixture: boot 1 recovered 2 (and skipped 1 on the
orphan fixture) and wrote both records; boot 2 logged nothing and changed
nothing.

## Review fixes (codex review, 2026-11-28), each with a check that fails before

| Finding | Check | Before | After |
|---|---|---|---|
| 1 (high): a fixture ran unrestricted SQL; `ATTACH DATABASE` and `VACUUM INTO` with an absolute path wrote files outside the temporary directory | `checks/selftest.bsh` `fixture-*` cases, hostile fixtures written on the fly | `fixture-attach`, `fixture-vacuum-into`, `fixture-attach-after-quoted-semicolon`, `fixture-trigger` FAIL; run by hand, the old harness exited 0 and left `attached.db` and `copy.db` in the target folder. `load_extension` was already refused by SQLite (`fixture-load-extension` PASS) | all 6 `fixture-*` cases PASS; nothing is written |
| 2 (high): `gotest` took any package and spliced `NAME` into the regex | `checks/selftest.bsh` `gotest-*` cases | `gotest-pattern-package` (`./... Test.*` printed `PASS Test.*`), `gotest-pattern-name`, `gotest-dotdot`, `gotest-empty-segment` FAIL | all 10 `gotest-*` cases PASS |
| 3 (medium): the resolves: features checked counts only | `--rows` lines in `legacy-items-carried` and `repeat-migrate-noop` (item table, legacy id, scope, student, the same rows and ids after a second start, `due_date`/`is_late`/`responded_by` values), new fixture `upgraded-once-late-signoff.sql`, U-16 to U-18 | TBD on the reference (today no legacy item arrives, and the values are lost: U-16, U-17) | PASS under the trial fix |
| 4 (low): the venue named Go 1.26.1 while `cert.json` said go1.27.4 | `go-version.txt` | the Go that ran was not recorded; `cert.json`'s `go_version` is the judge's own build | `go version go1.26.1 darwin/arm64` recorded from the build step; the venue is Go at least the `go.mod` requirement |

Before = the current `checks/selftest.bsh` run against a build of commit
`ca23b43`: 8 of 16 cases failed. (The commit message of `7408687` says 11:
that first count also included three cases whose output carried advice
lines from the interactive shell, which the self-test now drops.)

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and a temporary SQLite
  file; nothing listened on a port. A run on a test host, and on Linux, is owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror (`REPO=<local checkout>`) at the reference commit. The
  stand-alone proof, where an agent given only this folder reaches a passing
  Check, is tbd.
- **No rebuild drill has run.** Every model band in `dag.md` is `unmeasured`
  and no minimum band is set.
- The first `cert` was INCONCLUSIVE: the captured output of U-03 held a
  line of advice that the interactive shell used to capture it had printed
  (a suggestion to register the launcher as a command). The line was
  removed from the contract and `cert` and `mutate` were rerun; the judge
  itself never saw such a line.
- `bashy dag` prints `effect cap` lines for `build` (it does not know that
  `go build` here uses only the local module cache, nor `chmod`). They are
  warnings; no step was refused.
