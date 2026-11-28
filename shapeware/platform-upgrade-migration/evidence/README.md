# Evidence (Sprint 741, story L-P1: lift the upgrade and migration path)

Gate runs of 2026-11-28 (rerun after the grader was hardened and the pinned test became a candidate file) through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the SQL fixtures of
`examples/`, loaded into a new temporary SQLite file per run. No real ClassGo
database, data folder, configuration, session or credential was used, no
ClassGo server was started, and nothing reached the network.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `1dd60641b46b27c3f2defeb2208873aee65da0b0`; no Go file outside `shapeware/`, template, route, config or schema differs from it on the lift branch |
| Upgrade code | `internal/database/migrate.go`, sha256 `2cf20b26ab58cdb6ee23383289e352650f71f5731e7bf347788fe6e37fa10bd3` |
| Harness | `harness/main.go`, sha256 `ae4aae21c2ef2ef92d44fb1b86b8fa1c2d40976c2e67ee3976981e6e26b0d32c` |
| Contract | `CONTRACT.md`, sha256 `7e6d7e1b359e8811c053ce6829902b1ed7b94faf91d9cc3ac4ade767e7c1d225` (the `contract_sha256` in `cert.json`), 15 assertions |
| Judge | conform 0.1.1, a standalone build of commit `75bc1c2`, passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `platform-upgrade-migration` and `reports-weekly-summary` | under 1 s |
| `test` | 12 PASS, 4 TBD (`legacy-items-carried`, `repeat-migrate-noop`), no FAIL | 4 s |
| `cert` | PASS: 15 of 15 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 12 s |
| `mutate` | 30 mutants in 4 shards run side by side, strength 8/8, 7/7, 8/8, 7/7: every mutant killed (`mutate.K-of-4.log`) | 32 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit, which does not contain this folder: the harness was compiled from the copied folder through the Go overlay), build, test all ok (12 PASS, 4 TBD) | 12 s |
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

`checks/candidate.bsh` graded five git worktrees of the lift branch (commit
`9522465`). The trial fix (in `migrate.go`: run the copy into `task_items`
after the schema, drop `requires_signoff` from its inserts, keep `due_date`,
`is_late` and `responded_by` and recreate `idx_tr_due_date` when it rebuilds
`tracker_responses`; in `legacy_install_test.go`: expect 2 legacy rows and a
second `MigrateDB` that succeeds) was written only to test the grader and
the tbd lines; it is not proposed here and was removed afterwards.

| Work copy | Result |
|---|---|
| unchanged | passed: 12 PASS, 4 TBD, regression ok, `VARIANT 0.1.0+shaped.none` (30 s) |
| one comment line added to `main.go` (not a candidate file) | failed fast on `change within metadata.candidate-files (main.go)`: nothing built or run (5 s) |
| an extra Go file in the copy's `harness/` | failed fast on `protected .../harness/extra.go unchanged`: nothing built or run (5 s). Built directly with the `build` step, a copy whose `harness/extra.go` does not compile still built: only this folder's `harness/` reaches the harness |
| the trial fix and the flipped test, no spec change | failed on the four verified lines that pin KI-1 and KI-2 (`legacy-upgrade#2`, `#3`, `interrupted-upgrade#1`, `#2`); the regression passed in the snapshot; `VARIANT 0.1.0+shaped.6cb3caf` |
| the same plus the spec change, graded with `--spec-change` | passed: 16 PASS, 0 TBD, regression ok, `SPEC-CHANGE files: CONTRACT.md SKILL.md features.yaml`, assertions U-04 to U-07 changed, `VARIANT 0.1.0+shaped.d52e9fe`. Its spec: the four pinning lines and U-04 to U-07 show 2 legacy rows (and `task_items: 2`, no sample items) and `ok` for every `MigrateDB`, both tbd features `verified`, KI-1 and KI-2 `fixed` with `fixed-by:`. The copy's changed contract also passed `conform cert`, 3 runs, none noisy; `conform spec check` on its folder: no finding |

The last row is the intended path for the fix story. The `task_items: 2`
of that trial spec assumes no sample items on an upgraded install; that is
the owner's open question in `SKILL.md`, not a decision.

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
