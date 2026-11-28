# Evidence (Sprint 741, story L-B: lift the Check-in app)

Gate runs of 2026-11-28 through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the committed sample
`data/csv.example` and this folder's additions in `scripts/seed/` (copied into
a fresh temp state folder per run), and the task items ClassGo seeds into an
empty database. No real ClassGo database, data folder, configuration, session
or credential was used, nothing logged in, and every request went to
`127.0.0.1`.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `1dd60641b46b27c3f2defeb2208873aee65da0b0`; no file outside `shapeware/` differs from it on the lift branch |
| Contract | `CONTRACT.md`, 124 assertions; its sha256 is the `contract_sha256` in `cert.json` |
| Judge | conform 0.1.1, a standalone build of commit `75bc1c2`, built and run with `GOWORK=off`, passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for `checkin` and `reports-weekly-summary` | under 1 s |
| `test` | 118 PASS and 6 TBD from the acceptance lines (the TBD are the lines of `respond-unknown-student`, `respond-class-item`, `one-open-checkin`, `shared-first-name` that state the fixed behaviour), then 9 PASS from `checks/gotest-refusals.bsh`; no FAIL | not timed |
| `cert` | PASS: 124 of 124 assertions in each of 3 runs, fresh HOME and TMPDIR per run, none noisy (`cert.json`) | 68 s |
| `mutate` | 256 mutants in 4 shards run side by side, strength 64/64 in each: every mutant killed (`mutate.K-of-4.log`); no app left running afterwards | 1756 s |
| `alone` | the mechanical half only, from a local mirror: source (a clone at the reference commit), build, test all ok (127 PASS, 6 TBD) | not timed |
| repository `make test` | all 8 packages ok, 555 tests passed, none failed; the route golden `e2e/golden/route-matrix.json` is unchanged | not timed |

## The known issues, as observed

- **KI-1** (todo `2e4900ff3135`): with PIN mode `off`,
  `POST /api/tracker/respond` with `{"student_name":"Ghost Student","responses":[]}`
  answers `200 {"error":"No active check-in found","ok":false}` (C-040), while
  the plain check-in refuses the same name with 400 `Student not found...`
  (C-010). Nothing is written.
- **KI-2**: a student checked in as `Bob Wang` who checks in again as
  `bob wang` gets `Welcome, bob wang!` and a second open attendance row
  (C-048). A separate run showed the same for the first name alone, and that
  one checkout by any spelling then closes both rows.
- **KI-3**: `docs/sub-apps.md` lists first-time PIN setup as a student
  feature; the route refuses every request with 403 (C-066).
- **KI-4**: the app listens on every interface on its random port; ClassGo
  has no bind-address option. The launcher only seeds and serves synthetic
  data, and its `forbidden:` line bars real data.
- **KI-5**: Henry Kim (S008), with the seeded class-scoped sign-off task 32,
  sees it in the due list with `item_type` `class` (C-023); the plain
  checkout refuses him for it (C-024), and the sign-off checkout refuses the
  answer with 400 `Invalid item type` (C-041), so he stays checked in
  (C-042). Answering it as `global` is refused as pending (separate run).
- **KI-6**: with S009 Ivy Patel checked in, a checkout as `Ivy` answers
  `Goodbye, Ivy!` and closes her check-in (C-049 to C-051), although S013 Ivy
  Nguyen has the same first name. In a separate run with both checked in,
  that checkout closed Ivy Patel's row and left Ivy Nguyen's open.

Each issue except KI-3 and KI-4 has a `tbd` feature with `resolves:` whose
acceptance lines state the fixed behaviour; they print TBD today.

## Candidate check

`checks/candidate.bsh` is the reviewed reusable grader (bashy `13e33577`)
with this surface's additions on top: it fails fast (every comparison first;
on any FAIL nothing of the copy is built or run), and after acceptance it
runs `metadata.regression` (`go test -count=1 ./internal/... .`, `GOWORK=off`)
on a scratch copy of the work tree. The trials are in the table below.

Six git worktrees of the lift branch (commit `f2af9d5`):

| Work copy | Result |
|---|---|
| unchanged | passed: 125 PASS, 6 TBD, regression passes, `VARIANT 0.1.0+shaped.none` |
| a comment added to `internal/handlers/app.go` (not a candidate file) | failed on the file set; nothing built or run |
| a line added to this folder's `CONTRACT.md` in the copy | failed on the protected file; nothing built or run |
| the check-in greeting changed in `internal/handlers/api.go` | failed on 5 acceptance lines; regression passes |
| a four-line KI-1 fix in `internal/handlers/tracker.go` | acceptance passes (the KI-1 line turns PASS, 5 TBD), but the regression suite fails on `TestS1C_TrackerRespond_UnknownStudentName`, which pins today's behaviour |
| the same fix plus a change to `s1c_cross_app_test.go` | failed on the file set: the test file is not a candidate file |

Those two rows led to an owner decision: a fix must be able to flip its
pinned test in the same change. The Go test files holding the cited tests or
pinning Check-in behaviour are now candidate files, a changed test file
needs `--spec-change`, and the SPEC-CHANGE section lists each changed test
function. Trial on commit `f26e31f`, one work copy with the KI-1 fix in
`tracker.go`, `TestS1C_TrackerRespond_UnknownStudentName` flipped to expect
the 400, `respond-unknown-student` promoted to `verified`, KI-1 set to
`fixed` with `fixed-by: respond-unknown-student`, and C-040 changed to the
fixed reply (the copy lints clean):

| Grading | Result |
|---|---|
| without `--spec-change` | failed fast: `test edits ride with a spec change` (s1c_cross_app_test.go), the protected spec files, `features.yaml only adds lines`; nothing built or run |
| with `--spec-change` | passed: 126 PASS, 5 TBD, `respond-unknown-student#1` PASS, regression passes; SPEC-CHANGE lists `CONTRACT.md SKILL.md features.yaml`, the `status: tbd` to `verified` line, `assertion C-040 changed` and `test s1c_cross_app_test.go TestS1C_TrackerRespond_UnknownStudentName changed`; `VARIANT 0.1.0+shaped.b8dc8c4` |

No trial left a file in its work copy (the regression suite ran on a scratch
copy, the pinned tests on the build snapshot), and no app was left running.

One `test` run on this host failed 4 lines with `fork: Resource temporarily
unavailable`: the host was near its per-user process limit because of
processes unrelated to this surface. The rerun passed (127 PASS, 6 TBD).

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and TMPDIR and loopback
  requests only, but the app was reachable from the local network on its
  random port for the length of each run (KI-4); it served synthetic data
  only. A run on a test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror (`REPO=<local checkout>`) at the reference commit. The
  stand-alone proof, where an agent given only this folder reaches a passing
  Check, is tbd.
- **No rebuild drill has run.** Every model band in `dag.md` is `unmeasured`
  and no minimum band is set.
- **The admin side is cited, not driven.** The launcher never logs in. The
  cited tests call the PIN-mode, personal-PIN flag, PIN-reset and late
  sign-off handlers directly; the center PIN change, the PIN toggle, the
  audit flag and device reads and the audit dismissal are covered only by
  the anonymous refusals.
- **A pending-lookup database error** (500 on both checkouts) is not driven
  by any assertion.
- The installed implementation must itself be free of test artefacts when
  `checks/candidate.bsh` runs: the comparison counts git-ignored files, and
  the repository's own tests write a `config.json` in the repository root
  (ClassGo todo e4db3c2e). The one such file in the lift worktree was a test
  artefact and was removed before the trials.
- The launcher's `gotest` takes one package (`.` or a clean `./path`) and
  one name (`^Test[A-Za-z0-9_]+$`), refuses anything else with exit 2, and
  needs exactly one `--- PASS: NAME` line. It runs the tests in a snapshot of
  the implementation made by `build`: before that change the cited tests ran
  in the implementation itself and left a test-written `config.json` there.
- A mutated contract run whose stop step is the mutant can leave its app
  running until the launcher's watchdog ends it, at most 30 minutes, when the
  judge does not remove that run's HOME.
- `bashy dag` prints `effect cap` lines for `build` (it does not know that
  `go build` here uses only the local module cache, nor `chmod`). They are
  warnings; no step was refused.
