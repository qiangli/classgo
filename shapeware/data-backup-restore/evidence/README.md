# Evidence (Sprint 741, story L-G1: lift a narrow backup and restore surface)

Gate runs of 2026-11-28 through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the fixtures under
`examples/`, loaded into SQLite files the harness made under a fresh
temporary folder per run and removed afterwards. No real ClassGo database,
data folder, configuration, session or credential was used, ClassGo was not
started, and nothing used the network.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `1dd60641b46b27c3f2defeb2208873aee65da0b0`; no Go file outside `shapeware/`, template, route, config or schema differs from it on the lift branch |
| Contract | `CONTRACT.md`, sha256 `4ec1939391925b979fe69fed8c3ffa166b5adeee4b255731decf4a7c230a65ea` (the `contract_sha256` in `cert.json`), 16 assertions |
| Judge | conform, a standalone build of commit `75bc1c2`, passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `data-backup-restore` and `reports-weekly-summary` | under 1 s |
| `test` | 14 PASS, 1 TBD (`restore-keeps-empty-text`), no FAIL | about 8 s |
| `cert` | PASS: 16 of 16 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 10 s |
| `mutate` | 32 mutants in 2 shards run side by side, strength 16/16 in each: every mutant killed (`mutate.K-of-2.log`) | 60 s |
| `checks/selftest.bsh` | 5 of 5 cases ok: `unchanged`, `harness-extra`, `config`, `build-alone`, `gotest` | 62 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit), build, test all ok (14 PASS, 1 TBD) | 12 s |
| repository `make test` | all 8 packages ok, no test failed | 15 s |

## Review fixes (an independent review of the first version)

Each was shown failing on the first version and passing after the fix.

| Finding | Fix | Before | After |
|---|---|---|---|
| Fixtures ran as unrestricted SQL: `ATTACH` or `VACUUM INTO` could open or write any database file | the harness checks both fixture parts before it makes a database and refuses any statement that is not an INSERT; the fixture's connection may attach no database (SQLite's attached-database limit 0, read back) | `checks/hostile/attach.sql`, `commented.sql`, `smuggled.sql`, `target-attach.sql` and `vacuum-into.sql` ran (`VACUUM INTO` wrote a database file into the working directory); `load-extension.sql` was already refused by SQLite | all six refused, B-11 to B-16 and the `fixture-insert-only` lines |
| The grader built and ran a copy after a protected-file FAIL, and an extra Go file in the copy's `harness/` compiled into the harness and ran its `init()` | `checks/candidate.bsh` fails fast: every comparison first, and after any FAIL nothing of the copy is built or run; the `build` step lays this folder's `harness/main.go` over a fresh package directory that does not exist in the implementation, so no other file joins the package | `selftest.bsh` cases `harness-extra` and `build-alone` failed: the copy was built and the `init()` ran | both ok |
| `config.json` in `metadata.build-outputs` let a copy change it unnoticed | removed; the regression suite runs on a scratch copy of the work copy, after the comparisons | case `config` failed (a changed `config.json` passed) and case `unchanged` failed (the regression suite wrote `config.json` into the copy) | both ok |
| The launcher's `gotest` spliced NAME into the `-run` pattern unchecked: `gotest ./internal/backup Test.*` printed `PASS Test.*` | NAME must be `Test` and then letters, digits or `_`; the run must show exactly one top-level result line, `--- PASS: NAME` | `Test.*` and `TestBackup.*` printed PASS | case `gotest`: one named test passes; 12 refusals (patterns, a prefix, `./...`, `..`, `//`, no `./`, a trailing `/`) print FAIL with exit 1 |

## The known issue, as observed

**KI-1** (todo `5aececfa7bf5`). `backup-restore roundtrip examples/empty-not-null.sql`
exported all 6 rows (`backup: entries=20 rows=6`), and restore returned no
error and 3 restored tables, logged `restored 2 rows` for each of
`attendance`, `students` and `users`, and brought back 3 rows: attendance
row 2 (`student_id` `''`), student `S002` (`profile_status` `''`) and user
`u2` (`email` `''`) were lost (`result: lossy (3 missing, 0 changed)`, B-02).
The control fixture with the same kinds of rows and no empty TEXT NOT NULL
value came back complete (B-01). ClassGo's own characterization test
`TestBackupWipeRestore_EmptyNotNullColumnsPinnedBehavior` passes because it
expects the two rows lost (B-09). The correct behaviour is the tbd feature
`restore-keeps-empty-text`.

A separate run, not kept as a fixture, put `''` in a nullable column (a
room's `notes`): the room came back with `notes` NULL (`changed rooms R01`).
That reading is an open question in `CONTRACT.md`.

## Candidate check

`checks/candidate.bsh` graded four git worktrees of the lift branch (commit
`5fe0ec5`) in the first version, each removed afterwards:

| Work copy | Result |
|---|---|
| unchanged | passed: no FAIL, 1 TBD, regression suite passed, `VARIANT 0.1.0+shaped.none` |
| one comment line added to `internal/database/migrate.go` (not a candidate file) | failed on `change within metadata.candidate-files` only |
| a trial fix of KI-1 in `internal/backup/backup.go` only (map an empty field to NULL only for a nullable column) | `restore-keeps-empty-text` PASS, but failed on the regression suite: the pinned test still expects the rows lost |
| the same fix, the pinned test flipped to expect both rows back, and the spec change (feature `verified`, KI-1 `fixed` with `fixed-by: restore-keeps-empty-text`, B-02 updated), graded with `--spec-change` | passed: no FAIL, regression suite passed, `SPEC-CHANGE` listed `CONTRACT.md SKILL.md features.yaml`, the `status:` line and assertion B-02; the copy's folder linted clean. Without `--spec-change` it failed on the protected spec files |

The last row is the intended path for the fix story (B1): code, pinned test
and spec change as one candidate. The trial fix was not kept and is not a
recommendation of how to fix it. With the fail-fast grader the second row
now stops after the comparison, and `checks/selftest.bsh` covers the
unchanged copy again.

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. A run on a test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror (`REPO=<local checkout>`) at the reference commit. The
  stand-alone proof, where an agent given only this folder reaches a passing
  Check, is tbd.
- **No rebuild drill has run.** Every model band in `dag.md` is `unmeasured`
  and no minimum band is set.
- **The ClassGo paths around the functions are described, not driven.** The
  start-up restore (only when `attendance` is empty) and the daily and
  shutdown backups live in `main.go`; the harness calls `backup.Run` and
  `backup.Restore` directly.
- ClassGo's root-package tests write a `config.json` into the checkout they
  run in (filed separately). The grader runs them on a scratch copy, so
  nothing lands in a work copy; but an installed checkout that has run
  `make test` holds that file, and every candidate then fails on it until it
  is removed.
- `bashy dag` prints `effect cap` lines for `build` (it does not know that
  `go build` here runs with `GOPROXY=off`, nor `chmod`). They are warnings;
  no step was refused.
