# Evidence (Sprint 741, story L-B: lift the Check-in app)

Gate runs of 2026-11-28 through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the committed sample
`data/csv.example` (copied into a fresh state folder per run) and the task
items ClassGo seeds into an empty database. No real ClassGo database, data
folder, configuration, session or credential was used, nothing logged in,
and every request went to `127.0.0.1`.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `e44015d2b8761f598a192cf0ec9e0db6ee13dd00`; no Go file, template, route, config or schema differs from it on the lift branch |
| Contract | `CONTRACT.md`, sha256 `62d78a8abc06d9cbfa053a5d78d102ceff4a0ee745cc1d8ee457282c12a61f81` (the `contract_sha256` in `cert.json`), 102 assertions |
| Judge | conform, a standalone build of commit `d5abf6c` (the branch that lints `candidate-files`, `resolves:`, `fixed-by:` and the `gotest` form), passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `checkin` and `reports-weekly-summary` | under 1 s |
| `test` | 100 PASS, 2 TBD (`respond-unknown-student`, `one-open-checkin`), no FAIL | 18 s |
| `cert` | PASS: 102 of 102 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 53 s |
| `mutate` | 212 mutants in 4 shards run side by side, strength 53/53 in each: every mutant killed (`mutate.K-of-4.log`) | 939 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit), build, test all ok (100 PASS, 2 TBD) | 28 s |
| repository `make test` | all 8 packages ok, 553 tests passed, none failed; the route golden `e2e/golden/route-matrix.json` is unchanged | not timed |

## The known issues, as observed

- **KI-1** (todo `2e4900ff3135`): with PIN mode `off`, `POST /api/tracker/respond`
  with `{"student_name":"Ghost Student","responses":[]}` answers
  `200 {"error":"No active check-in found","ok":false}` (C-028), while the
  plain check-in refuses the same name with
  `400 {"error":"Student not found. Please check the name and try again.","ok":false}`
  (C-010). Nothing is written: the checkout update matches no open
  check-in. With PIN mode `center` the PIN is asked for first, for any name.
  The correct behaviour is the tbd feature `respond-unknown-student`.
- **KI-2**: a student checked in as `Bob Wang` who checks in again as
  `bob wang` gets `Welcome, bob wang!` and a second open check-in (C-033).
  A separate run showed the same for the first name alone (`Frank` after
  `Frank Miller`), and that a checkout by one spelling leaves the other open.
  The correct behaviour is the tbd feature `one-open-checkin`.
- **KI-3**: `docs/sub-apps.md` lists first-time PIN setup as a student
  feature; the route refuses every request with 403 (C-048).

## Candidate check

`checks/candidate.bsh` graded four git worktrees of the lift branch (commit
`52738c3`):

| Work copy | Result |
|---|---|
| unchanged | passed: 106 PASS, 2 TBD, `VARIANT 0.1.0+shaped.none` |
| one comment line added to `internal/handlers/app.go` (not a candidate file) | failed on `change within metadata.candidate-files` only |
| the check-in greeting changed in `internal/handlers/api.go` | failed on 3 acceptance lines (C-006, C-009, C-029) |
| a four-line fix of KI-1 in `internal/handlers/tracker.go` (refuse an id-less name with the plain check-in's 400) | passed: 107 PASS, 1 TBD; `respond-unknown-student` now PASS, `VARIANT 0.1.0+shaped.0de6454` |

The last row is the intended path for the fix story: the tbd line turns PASS
under this grader. `cert` would still fail it on C-028, which pins today's
behaviour; the fix promotes the feature, sets KI-1 to `fixed` with
`fixed-by: respond-unknown-student` and updates C-028 in the same change (spec
§4.2). The work copies were removed afterwards.

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and loopback requests
  only. ClassGo binds every interface on the random port it is given (it
  has no bind-address option), so the app was reachable from the local
  network for the length of each run; it served synthetic data only. A run
  on a test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror (`REPO=<local checkout>`) at the reference commit. The
  stand-alone proof, where an agent given only this folder reaches a passing
  Check, is tbd.
- **No rebuild drill has run.** Every model band in `dag.md` is `unmeasured`
  and no minimum band is set.
- **The admin side is cited, not driven.** The launcher never logs in, so
  admin behaviour rests on 14 pinned ClassGo go tests; the center PIN
  change, the PIN toggle, the device summary and the audit dismissal have no
  test of their own and are covered only by the anonymous refusals.
- A first mutate attempt with four shards failed its baseline: the launcher
  then seeded its random port from the time in seconds, so shards started in
  the same second picked the same port. The launcher now reads
  `/dev/urandom`.
- A second defect was found after that run: the launcher started the app
  through the `sh` found on PATH, which on this machine was a shell that runs
  `exec` as a child process. The recorded process id was then that shell's,
  so `stop` and the watchdog ended the shell and left the app running (452
  stray apps after the mutation run, all on synthetic temp folders; they
  were stopped by hand). The launcher now starts the app with `/bin/sh` by
  path, and every stop also ends the children of the recorded process; a
  run then leaves no app behind. A mutated contract run whose stop step is
  the mutant can leave its app running until the launcher's watchdog ends
  it, at most 30 minutes, when the judge does not remove that run's HOME. `test`, `cert`, `mutate`, `alone` and the
  candidate trials above were all rerun on the fixed launcher.
- `bashy dag` prints `effect cap` lines for `build` (it does not know that
  `go build` here uses only the local module cache, nor `chmod`). They are
  warnings; no step was refused.
