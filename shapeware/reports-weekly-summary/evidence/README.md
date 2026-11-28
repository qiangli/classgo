# Evidence (Sprint 741: refresh after the owner-approved fix B3)

Gate runs of 2026-11-28 on the sprint-741 tree at `6faaea5` (merged into
`sprint-741-evidence`), through this
folder's lifecycle targets (`bashy dag -f dag.md <target>`). They certify the
contract as it ships after the owner-approved shaped fix B3, which closed
**KI-3**: the date line shows the report's dates (`From`, or `From to To`)
instead of `undefined`, in the weekly summary and in the generic report
renderer. The earlier certification (sprint 733, contract
`9a789de2...5879`) described the page before that fix.

All data is synthetic: the fixtures of `examples/`, the samples inside
`preview/parity.mjs`, and the builder's golden payloads in
`internal/reports/testdata` (themselves synthetic). No ClassGo database,
session, credential or deployment was used, and nothing left loopback.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `6faaea5421699df49ae8b524465d2f649c460794` (the sprint-741 tip with every code fix; `SKILL.md` `metadata.reference-commit` and the `source` pin name it, bumped from `72eb47b5`, which predates B3). The work tree differs from it only in `shapeware/`. The module and the template last changed in `b4f377f` and `18a32df` (B3, KI-3) and `9289d32` (escaping in the template, merged by `d7b408a`) |
| Presentation module | `static/js/reports-weekly-summary.js`, sha256 `23a3ebc59b8b8fffb39d6033d32c80f2a9589119f5ebf3f274f312ffaf8d0538` |
| Contract | `CONTRACT.md`, 35 assertions, sha256 `9f1b1c3b091f627978576427ca8b6b7b470ba34f28c8f583e2747b281676f96e` (the `contract_sha256` in `cert.json`) |
| Judge | conform 0.1.1, a standalone build of conform `main` at `75bc1c2` built with `GOWORK=off` outside the repository, passed in as `CONFORM` |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names a local path; the module's own digest is the
one in the table.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS for all five surfaces | under 1 s |
| `test` | 27 PASS, 2 TBD (`page-in-browser`), no FAIL | 2 s |
| `cert` | PASS: 35 of 35 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 11 s |
| `mutate` | strength 81/81, every mutant killed (`mutate.log`) | 277 s |
| `parity` | 28/28: markup identical to the report page before the lift, commit `d9b73f559a58`, apart from the date line, which shows the payload's dates; 0 DIFF, 0 FAIL (`parity.log`) | under 1 s |
| `alone` | the mechanical half only: source (a clone of a local mirror, `REPO=<local checkout>`, at the pinned `6faaea5`), build, test all ok (27 PASS, 2 TBD). At the earlier pin `72eb47b5` the same copy failed 5 lines (`summary-view#1`, `date-line#1`, `date-line#2`, `card-rules#2`, `card-rules#3`: that module prints `undefined`), which is why the pin was bumped | 4 s |

### `parity` after B3

B3 changed the text of the date line on purpose, so the earlier byte-for-byte
check reported 9/28 identical on this tree (19 DIFF, all of them the date
line). The check now strips the leading
`<div class="text-xs text-gray-400 mb-4">…</div>` on both sides, compares the
rest byte for byte (`DIFF` otherwise), and checks the date text of the
current page on its own: for every payload carrying `date_range` it must read
`From`, or `From to To` when they differ, falling back to lowercase `from`
and `to` (`FAIL` otherwise). A renderer that draws no date line on either
side is compared whole: the parent reports' renderer resets the markup, so
`parent-weekly-summary` and `parent-child-activity` show no date line before
or after (whether they should is an open owner question). A payload without
`date_range` (`admin-daily-attendance` with `date`) must show the same date
line on both sides.

It was checked on 28 samples: the builder's 14 golden payloads, one per
report type (`internal/reports/testdata`, among them the student weekly
summary); nine builder-shaped samples of the other reports; and the five
object fixtures of `examples/`. It is a check on samples, not a proof, and it
says nothing about an object the builder never sends.

The check can still fail. Two scratch clones of this tree, each with one
change to the module, removed afterwards:

| Scratch module | Result |
|---|---|
| the card label `Late` changed to `Late Tasks` | 24/28, 4 DIFF (the fixtures and the golden payload that show that card), exit 1 |
| `to` read from `From` (a wrong date line) | 24/28, 4 FAIL (`lowercase-range`, `sparse`, `week` and the golden payload: each a range whose dates differ), exit 1 |

## What the app shows now

The builder sends `date_range` with the keys `From` and `To`; the view reads
them (falling back to `from` and `to`), so the date line shows the dates
(W-01, W-03, W-04, W-25, W-26, W-33; `examples/week.txt` opens with
`2026-02-09 to 2026-02-15`). `examples/lowercase-range.json` (W-35) keeps the
lowercase fallback pinned. KI-3 is recorded as fixed in `SKILL.md`.

## Not repeated in this refresh

- `checks/candidate.bsh` trials. The sprint 733 trials (styling-only copy
  passed; a renamed label, the starter wish and a Go change failed) were made
  against the contract before B3; the starter wish is now carried out by B3.
  Replacing the grader with the 6a/4.3b one is a separate story.
- `run`, `serve`, `stop` and `install`.
- The AOC runs in `evidence/aoc/` are from the earlier baseline (see
  `checks/aoc/README.md`).

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and loopback only, and no
  server was left running. A run on a test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The copy's `source` step cloned
  a local mirror at the reference commit `6faaea5`. The stand-alone proof, where an agent given only this folder
  reaches a passing Check, is tbd.
- **No rebuild drill has run.** No builder has rebuilt the module from this
  folder, so every model band in `dag.md` is `unmeasured` and no minimum band
  is set.
- **No browser opened the page.** The judged view is the served module run on
  the served fixture with Node.js.
- `bashy dag` prints `effect cap` lines for some steps (it does not know
  `node`, the launcher or `chmod`). They are warnings; no step was refused.
