# Evidence (Sprint 741: refresh after the owner-approved fixes B4 and B4c)

Gate runs of 2026-11-28 on the sprint-741 tree at `6faaea5` (merged into
`sprint-741-evidence`), through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). They certify the contract of version 0.1.2
as it ships after two owner-approved shaped fixes:

- **B4** (`572eb73`, merged by `bf04ff5`; version 0.1.1): **KI-1** fixed, a
  save of a missing id answers `404 {"error":"Time off not found"}` and
  writes nothing (T-02); **KI-2** fixed, a duplicate create answers `409` and
  the existing record is kept (T-03).
- **B4c** (`6a05e19`, merged by `6faaea5`; version 0.1.2): **KI-3** fixed, an
  edit of the date moves the record, keeping its id, person, user type and
  creator (T-04, T-16); onto a date the person already has it answers `409`
  and changes nothing (T-17); an edit that keeps the date updates in place
  (T-18). Dates are now checked: a date that is not a valid calendar date
  written `YYYY-MM-DD` is refused with 400 on a create and on an edit (T-19,
  and the `not-a-date` create of T-06).

The first certification of this folder (contract `e1cd137e...2d7d`, 15
assertions) described the build before both fixes; its grader trials are
kept below as history.

All data is synthetic: the scenarios under `examples/`, sent in-process to
ClassGo's real handler chain on SQLite files the harness made under a fresh
temporary folder per run and removed afterwards. Every session was minted in
that run's in-memory session store. No real ClassGo database, data folder,
configuration, login or credential was used, no ClassGo server was started,
nothing listened on a port, and nothing but `alone` used the network (and
that only to clone a local mirror).

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `6faaea5421699df49ae8b524465d2f649c460794` (the sprint-741 tip with every code fix; `SKILL.md` `metadata.reference-commit` and the `source` pin name it). The work tree differs from it only in `shapeware/` |
| Contract | `CONTRACT.md`, sha256 `917214405f2400ad12dd52bf66eb966c6831fe3ae6bba70e77b9896e98d761aa` (the `contract_sha256` in `cert.json`), 19 assertions |
| Judge | conform 0.1.1, a standalone build of conform `main` at `75bc1c2`, built with `GOWORK=off` outside the repository, passed in as `CONFORM` |
| Go | `go1.26.1 darwin/arm64` (`go-version.txt`; the `go_version` in `cert.json` is the judge's own build) |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for all five surfaces | under 1 s |
| `test` | 22 PASS, no TBD, no FAIL from the acceptance lines (the former TBD lines of KI-1, KI-2 and KI-3 now PASS); `checks/selftest.bsh` 24 of 24 PASS | 10 s |
| `cert` | PASS: 19 of 19 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 13 s |
| `mutate` | 38 mutants in 3 shards run side by side, strength 13/13, 13/13 and 12/12: every mutant killed (`mutate.K-of-3.log`) | 64 s |
| `alone` | the mechanical half only: source (a clone of a local mirror, `REPO=<local checkout>`, at the pinned `6faaea5`), build, test all ok (22 PASS, selftest 24 PASS) | 26 s |

The candidate-grader trials and the repository `make test` were not
repeated in this refresh.

## Candidate-grader trials (history, before B4)

`checks/candidate.bsh` run from this folder on four throwaway `git worktree`
copies of the lift commit under `.shapeware/work/` (removed afterwards; none
was kept, merged or committed).

| Copy | Change | Result |
|---|---|---|
| a | none | PASS: 0 changed files, build, 14 PASS and 2 TBD, selftest, regression (`go test -count=1 ./internal/... .`) in a scratch copy; `VARIANT 0.1.0+shaped.none` (26 s) |
| b | a line added to `internal/handlers/app.go` and to the copy's `harness/main.go`, a new root `zz_extra_test.go` | FAIL on all three comparisons, then `FAIL build, acceptance and regression not run`: nothing of the copy was built or run |
| c | an assertion of `TestS1C_TimeOffListSaveDelete` weakened in `s1c_cross_app_test.go`, without `--spec-change` | FAIL `test edits ride with a spec change`; nothing built or run |
| d | a minimal fix of KI-1 and KI-2 (`UpdateTimeOff` reports no row, `CreateTimeOff` uses a plain INSERT, the handler answers 404 and 409 with `{"error": ...}`), the pinned test flipped, and the spec change (both tbd features `verified`, KI-1 and KI-2 `fixed` with `fixed-by:`, T-02, T-03 and `timeoff-admin-crud#2`, `#3` with the correct output), with `--spec-change` | PASS: 3 changed files, `SPEC-CHANGE` lists the four removed and four added `features.yaml` lines, assertions T-02 and T-03, and `test s1c_cross_app_test.go TestS1C_TimeOffListSaveDelete changed`; build, acceptance (all 16 lines PASS, the two former tbd lines among them), regression PASS; `VARIANT 0.1.0+shaped.6e3ce38` |

Trial d shows that the two failing examples can be met by a fix confined to
the candidate files and that the grader carries the spec change with it. It
was a check of the spec, not the fix of bug B4: that fix, its messages and
its review belong to story B4.

## The known issues, now fixed

As first observed, before the fixes:

- **KI-1** (todo `2e4900ff3135`): after one create (id 1), a save with
  `"id":999` answered `200 {"id":999,"ok":true}` and wrote nothing. Now
  `404 {"error":"Time off not found"}`, nothing written (T-02).
- **KI-2** (todo `2e4900ff3135`): a second create for the same person, user
  type, date and schedule type replaced the first record under a new id. Now
  `409 {"error":"Time off already exists for this date and schedule type"}`,
  and the first record keeps its id, type, hours, notes and creator (T-03).
- **KI-3**: an edit of id 1 from `2026-06-10` to `2026-07-01` answered
  `200 {"id":1,"ok":true}` and the row kept `2026-06-10`. Now the row moves to
  `2026-07-01` (T-04, T-16), a move onto a date already taken answers `409`
  (T-17), and an edit that keeps the date updates in place (T-18).

Still recorded as today's behaviour, not as known issues (open questions in
`CONTRACT.md`): save does not check that `user_id` is a teacher, that `hours`
is not negative, or the `schedule_type` (rule 5); the first runs saw a create
with an unknown user, user type `martian` and hours `-3` stored as sent (that
create's `not-a-date` date is now refused, T-06). The own list, reached
without a valid session, redirects to `/login` rather than answering the
handler's `401` (T-08).

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and no port. A run on a
  test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror at the reference commit `6faaea5`. The stand-alone proof,
  where an agent given only this folder reaches a passing Check, is tbd.
- **No rebuild drill has run.** Every model band in `dag.md` is `unmeasured`
  and no minimum band is set.
- **The admin page is read, not driven**: no browser runs here.
