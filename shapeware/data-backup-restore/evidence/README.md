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
| Contract | `CONTRACT.md`, sha256 `ae278f52b17a4e9ab64e757fa0ae6d5e76a8199d0959a1514878cc00b1080a49` (the `contract_sha256` in `cert.json`), 10 assertions |
| Judge | conform, a standalone build of commit `75bc1c2`, passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `data-backup-restore` and `reports-weekly-summary` | under 1 s |
| `test` | 8 PASS, 1 TBD (`restore-keeps-empty-text`), no FAIL | about 5 s |
| `cert` | PASS: 10 of 10 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 11 s |
| `mutate` | 20 mutants in 2 shards run side by side, strength 10/10 in each: every mutant killed (`mutate.K-of-2.log`) | 46 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit), build, test all ok (8 PASS, 1 TBD) | 15 s |
| repository `make test` | all 8 packages ok, no test failed | 12 s |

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
`5fe0ec5`, with the `build-outputs` line of the next commit), each removed
afterwards:

| Work copy | Result |
|---|---|
| unchanged | passed: no FAIL, 1 TBD, regression suite passed, `VARIANT 0.1.0+shaped.none` |
| one comment line added to `internal/database/migrate.go` (not a candidate file) | failed on `change within metadata.candidate-files` only |
| a trial fix of KI-1 in `internal/backup/backup.go` only (map an empty field to NULL only for a nullable column) | `restore-keeps-empty-text` PASS, but failed on the regression suite: the pinned test still expects the rows lost |
| the same fix, the pinned test flipped to expect both rows back, and the spec change (feature `verified`, KI-1 `fixed` with `fixed-by: restore-keeps-empty-text`, B-02 updated), graded with `--spec-change` | passed: no FAIL, regression suite passed, `SPEC-CHANGE` listed `CONTRACT.md SKILL.md features.yaml`, the `status:` line and assertion B-02, `VARIANT 0.1.0+shaped.e9b846c`; the copy's folder linted clean. Without `--spec-change` it failed on the protected spec files |

The last row is the intended path for the fix story (B1): code, pinned test
and spec change as one candidate. The trial fix was not kept and is not a
recommendation of how to fix it.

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
  run in. A first candidate trial failed every copy on that file, which the
  installed checkout held after `make test` and a fresh copy did not;
  `metadata.build-outputs` now leaves it out.
- `bashy dag` prints `effect cap` lines for `build` (it does not know that
  `go build` here runs with `GOPROXY=off`, nor `chmod`). They are warnings;
  no step was refused.
