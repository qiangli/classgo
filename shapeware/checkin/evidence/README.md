# Evidence (Sprint 741: refresh after the owner-approved fix B4, Check-in half)

Gate runs of 2026-11-28 on the sprint-741 tree at `6faaea5` (merged into
`sprint-741-evidence`), through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). They certify the contract of version 0.1.1
as it ships after the owner-approved shaped fix B4 (Check-in half,
`a375526` and `167e425`, merged by `0c6f5cd`), which closed **KI-1**: the
sign-off checkout `POST /api/tracker/respond` with no `student_id` and a name
that resolves to no student answers `400 {"error":"Student not found. Please
check the name and try again.","ok":false}`, before the PIN check and before
anything is written, in either PIN mode (C-040); a request with a
`student_id` is judged by that id, whatever the name (C-125, added by B4).
The first certification of this folder (124 assertions) described the build
before the fix; its grader trials are kept below as history.

All data is synthetic: the committed sample `data/csv.example` and this
folder's additions in `scripts/seed/` (copied into a fresh temp state folder
per run), and the task items ClassGo seeds into an empty database. No real
ClassGo database, data folder, configuration, session or credential was
used, nothing logged in, and every request went to `127.0.0.1`.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `6faaea5421699df49ae8b524465d2f649c460794` (the sprint-741 tip with every code fix; `SKILL.md` `metadata.reference-commit` and the `source` pin name it). The work tree differs from it only in `shapeware/` |
| Contract | `CONTRACT.md`, 125 assertions, sha256 `7f14d6b520d34aaa7f04767f3db3236c466c8e0d9c86b5c03599ef89ff4d5eb8` (the `contract_sha256` in `cert.json`) |
| Judge | conform 0.1.1, a standalone build of conform `main` at `75bc1c2`, built and run with `GOWORK=off` outside the repository, passed in as `CONFORM` |
| Go | `go1.26.1 darwin/arm64` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for all five surfaces | under 1 s |
| `test` | 119 PASS and 5 TBD from the acceptance lines (the TBD are the lines of `respond-class-item`, `one-open-checkin` and `shared-first-name` that state the fixed behaviour of KI-5, KI-2 and KI-6; the KI-1 line `respond-unknown-student` now PASS), then 9 PASS from `checks/gotest-refusals.bsh`; no FAIL | 27 s |
| `cert` | PASS: 125 of 125 assertions in each of 3 runs, fresh HOME and TMPDIR per run, none noisy (`cert.json`) | 74 s |
| `mutate` | 258 mutants in 4 shards run side by side, strength 65/65, 65/65, 64/64 and 64/64: every mutant killed (`mutate.K-of-4.log`); no app left running afterwards | 1585 s |
| `alone` | the mechanical half only: source (a clone of a local mirror, `REPO=<local checkout>`, at the pinned `6faaea5`), build, test all ok (128 PASS, 5 TBD) | 34 s |

The candidate-grader trials and the repository `make test` were not
repeated in this refresh. `test` and `cert` were also run once on the tree
before the merge of `6faaea5` (`08250b7`), with the same results; the merge
changed `internal/handlers/timeoff.go`, `internal/database/timeoff.go` and
`s1c_cross_app_test.go`, which this surface's build compiles, so `mutate`
was run on the merged tree only.

## The known issues

- **KI-1, fixed by B4** (todo `2e4900ff3135`). As first observed: with PIN
  mode `off`, `POST /api/tracker/respond` with
  `{"student_name":"Ghost Student","responses":[]}` answered
  `200 {"error":"No active check-in found","ok":false}`, while the plain
  check-in refused the same name with 400 `Student not found...` (C-010).
  Now the same request answers that 400 (C-040), and with Alice Wang's
  `student_id` the unknown name gets her pending-task refusal (C-125).

The rest are open as observed in the first certification:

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

KI-2, KI-5 and KI-6 each have a `tbd` feature with `resolves:` whose
acceptance lines state the fixed behaviour; they print TBD today.

## Candidate check (history, before B4)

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
  a local mirror (`REPO=<local checkout>`) at the reference commit `6faaea5`. The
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
