# Evidence (Sprint 741: refresh after the owner-approved fix B1)

Gate runs of 2026-11-28 on the sprint-741 tree at `6faaea5` (merged into
`sprint-741-evidence`), through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). They certify the contract as it ships after
the owner-approved shaped fix B1, which closed **KI-1**: restore keeps `''` in
a TEXT NOT NULL column and logs the rows that arrived (`9150e7d`), keeps an
empty text key and rolls back a table on a row error (`a108351`). The tree
also carries the backup hardening merged from `main` (owner-only backups,
temp-file-then-rename, recorded-backup checks; `e2d4db5` to `dbc8cf9`, and
the permission helpers of `9dbd0e8`/`13dc542`). The first certification of
this folder (contract `4ec19393...65ea`, 16 assertions) described the build
before the fix; its review-fix and grader trials are kept below as history.

All data is synthetic: the fixtures under `examples/`, loaded into SQLite
files the harness made under a fresh temporary folder per run and removed
afterwards. No real ClassGo database, data folder, configuration, session or
credential was used, ClassGo was not started, and nothing but `alone` used
the network (and that only to clone a local mirror).

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `6faaea5421699df49ae8b524465d2f649c460794` (the sprint-741 tip with every code fix; `SKILL.md` `metadata.reference-commit` and the `source` pin name it). The work tree differs from it only in `shapeware/` |
| Contract | `CONTRACT.md`, sha256 `04b6aa5377ed8c7f0dbebdb8ab892a3dae3eef3c4960c706eb6fa511858840b7` (the `contract_sha256` in `cert.json`), 18 assertions |
| Judge | conform 0.1.1, a standalone build of conform `main` at `75bc1c2`, built with `GOWORK=off` outside the repository, passed in as `CONFORM` |
| Go | `go1.26.1 darwin/arm64` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for all five surfaces | under 1 s |
| `test` | 18 PASS, no TBD, no FAIL (`restore-keeps-empty-text`, TBD before the fix, now PASS) | 6 s |
| `cert` | PASS: 18 of 18 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 17 s |
| `mutate` | 36 mutants in 2 shards run side by side, strength 18/18 in each: every mutant killed (`mutate.K-of-2.log`) | 108 s |
| `alone` | the mechanical half only: source (a clone of a local mirror, `REPO=<local checkout>`, at the pinned `6faaea5`), build, test all ok (18 PASS) | 19 s |

`checks/selftest.bsh`, the candidate-grader trials and the repository
`make test` were not repeated in this refresh. The same gates were also run
once on the tree before the merge of `6faaea5` (`08250b7`): cert 18/18 in 3
runs, mutate 36/36; the merge changed no file this surface builds against
except `internal/database/timeoff.go`.

## Review fixes (history: an independent review of the first version)

Each was shown failing on the first version and passing after the fix.

| Finding | Fix | Before | After |
|---|---|---|---|
| Fixtures ran as unrestricted SQL: `ATTACH` or `VACUUM INTO` could open or write any database file | the harness checks both fixture parts before it makes a database and refuses any statement that is not an INSERT; the fixture's connection may attach no database (SQLite's attached-database limit 0, read back) | `checks/hostile/attach.sql`, `commented.sql`, `smuggled.sql`, `target-attach.sql` and `vacuum-into.sql` ran (`VACUUM INTO` wrote a database file into the working directory); `load-extension.sql` was already refused by SQLite | all six refused, B-11 to B-16 and the `fixture-insert-only` lines |
| The grader built and ran a copy after a protected-file FAIL, and an extra Go file in the copy's `harness/` compiled into the harness and ran its `init()` | `checks/candidate.bsh` fails fast: every comparison first, and after any FAIL nothing of the copy is built or run; the `build` step lays this folder's `harness/main.go` over a fresh package directory that does not exist in the implementation, so no other file joins the package | `selftest.bsh` cases `harness-extra` and `build-alone` failed: the copy was built and the `init()` ran | both ok |
| `config.json` in `metadata.build-outputs` let a copy change it unnoticed | removed; the regression suite runs on a scratch copy of the work copy, after the comparisons | case `config` failed (a changed `config.json` passed) and case `unchanged` failed (the regression suite wrote `config.json` into the copy) | both ok |
| The launcher's `gotest` spliced NAME into the `-run` pattern unchecked: `gotest ./internal/backup Test.*` printed `PASS Test.*` | NAME must be `Test` and then letters, digits or `_`; the run must show exactly one top-level result line, `--- PASS: NAME` | `Test.*` and `TestBackup.*` printed PASS | case `gotest`: one named test passes; 12 refusals (patterns, a prefix, `./...`, `..`, `//`, no `./`, a trailing `/`) print FAIL with exit 1 |

## The known issue, now fixed

**KI-1** (todo `5aececfa7bf5`), as first observed: `backup-restore roundtrip
examples/empty-not-null.sql` exported all 6 rows, and restore returned no
error but brought back 3 (`result: lossy (3 missing, 0 changed)`): the rows
with `''` in a TEXT NOT NULL column were lost. With the fix B1 the same
command brings back all 6, logs `restored 2 rows` for each of `attendance`,
`students` and `users`, and ends `result: complete` (B-02). The
characterization test that pinned the loss was replaced by
`TestBackupWipeRestore_EmptyNotNullColumnsRoundTrip` (B-09); B-17 (an empty
text primary key keeps its identity) and B-18 (a failing row rolls back only
its table) were added with the fix.

A separate run in the first version, not kept as a fixture, put `''` in a
nullable column (a room's `notes`): the room came back with `notes` NULL.
That reading is an open question in `CONTRACT.md`.

## Candidate check (history)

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
  a local mirror (`REPO=<local checkout>`) at the reference commit `6faaea5`. The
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
