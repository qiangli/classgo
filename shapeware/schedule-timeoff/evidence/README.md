# Evidence (Sprint 741, story L-E1: lift a narrow staff time-off surface)

Gate runs of 2026-11-28 through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the scenarios under
`examples/`, sent in-process to ClassGo's real handler chain on SQLite files
the harness made under a fresh temporary folder per run and removed
afterwards. Every session was minted in that run's in-memory session store.
No real ClassGo database, data folder, configuration, login or credential
was used, no ClassGo server was started, nothing listened on a port, and
nothing but `alone` used the network.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `1dd60641b46b27c3f2defeb2208873aee65da0b0`; no Go file outside `shapeware/`, template, route, config or schema differs from it on the lift branch |
| Contract | `CONTRACT.md`, sha256 `e1cd137ef3840250a40cd383d675e54faa6664b2405418b30da26c5ff4262d7d` (the `contract_sha256` in `cert.json`), 15 assertions |
| Judge | conform, a standalone build of commit `75bc1c2`, passed in as `CONFORM` |
| Go | `go1.26.1 darwin/arm64` (`go-version.txt`; the `go_version` in `cert.json` is the judge's own build) |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names local paths; it identifies this run only.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for all four surfaces | under 1 s |
| `test` | 14 PASS, 2 TBD (`timeoff-save-reports-missing-id`, `timeoff-refuses-duplicate`), no FAIL; `checks/selftest.bsh` 24 of 24 PASS | about 10 s |
| `cert` | PASS: 15 of 15 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 9 s |
| `mutate` | 30 mutants in 3 shards run side by side, strength 10/10 in each: every mutant killed (`mutate.K-of-3.log`) | under 1 min |
| `alone` | the mechanical half only: source (a clone of the public repository at the reference commit), build, test all ok (14 PASS, 2 TBD, selftest 24 PASS) | 19 s |
| repository `make test` | all 8 packages ok, no test failed; the `config.json` it leaves in the checkout was removed | about 15 s |

## Candidate-grader trials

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

## The known issues, as observed

**KI-1** (todo `2e4900ff3135`). `timeoff run examples/update-missing-id.txt`:
after one create (id 1), a save with `"id":999` answered
`200 {"id":999,"ok":true}`, and the table still held only row 1, unchanged
(T-02). ClassGo's `TestS1C_TimeOffListSaveDelete` passes because it expects
exactly that for id 999999 (T-14).

**KI-2** (todo `2e4900ff3135`). `timeoff run examples/duplicate.txt`: two
creates for `T002`, `teacher`, `2026-06-12`, schedule type `""` answered ids
1 and 2, both `ok`; the table then held only row 2, with the second request's
type (`sick`), hours (`0`), notes (`replaced`) and creator (`frontdesk`): row
1, its hours `3`, notes `dentist` and creator `T009`, was gone (T-03). The
same test expects the duplicate collapsed into one replaced row (T-14).

**KI-3** (no todo yet). `timeoff run examples/edit-date.txt`: an edit of id 1
from `2026-06-10` to `2026-07-01` answered `200 {"id":1,"ok":true}`; the row
kept `2026-06-10` (T-04).

Seen in the same runs and recorded as today's behaviour, not as known issues
(open questions in `CONTRACT.md`): an update that would duplicate another
record answers `500 {"error":"Database error"}` and writes nothing (T-05); a
create with an unknown `user_id`, a `user_type` of `martian`, a `date` of
`not-a-date` and `hours` `-3` is stored as sent (T-06); the own list,
reached without a valid session, redirects to `/login` rather than answering
the handler's `401` (T-08).
