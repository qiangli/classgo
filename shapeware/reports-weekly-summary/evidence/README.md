# Evidence (Sprint 733, story 4: lift #1, Reports weekly summary)

Gate runs of 2026-11-27 (rework round 1: the spec now describes the payload
the Go builder really emits, `date_range` with `From` and `To`), through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the fixtures of
`examples/`, the samples inside `preview/parity.mjs`, and the builder's golden
payloads in `internal/reports/testdata` (themselves synthetic). No ClassGo database,
session, credential or deployment was used, and nothing left loopback.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `72eb47b5d0cf03d1af71f78db36b19e5eb083ad1`; the module and `templates/reports.html` are unchanged since then |
| Presentation module | `static/js/reports-weekly-summary.js`, sha256 `b1f6e8031d814467dbc23ec15ff4c08432bc020591d708c568faf09c7c13995a` |
| Contract | `CONTRACT.md`, sha256 `9a789de21944c6a19ba656c4981846f2004a13060e7c26da043977e981ed5879` (the `contract_sha256` in `cert.json`) |
| Judge | conform 0.1.1, a standalone build of commit `51481167c86cea3f8ac0030504ebe55034c16b96` kept outside the repository (binary sha256 `3ced102456f4d505c15b5d9dfb16f720d2d2eee9506b2eba7798b61d7802269f`), passed in as `CONFORM` |
| Cross-check | the same lint, 3-run certification and mutation run with `bashy conform` of bashy `345f01d`: no finding; PASS, 35 of 35 in each of 3 runs, none noisy; strength 81/81 |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names a local path; the module's own digest is the
one in the table.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS | under 1 s |
| `test` | 25 PASS, 2 TBD (`page-in-browser`), no FAIL | 2 s |
| `cert` | PASS: 35 of 35 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 8 s |
| `mutate` | strength 81/81, every mutant killed (`mutate.log`) | 199 s |
| `parity` | 28/28 samples byte-identical to the report page before the lift, commit `d9b73f559a58` (`parity.log`) | under 1 s |
| `alone` | the mechanical half only, from a local mirror: source, build, test all ok (25 PASS, 2 TBD) | 3 s |

`parity` backs one scoped claim: the report page puts byte-identical markup
into the page before and after the lift **for every payload the Go builder
emits**. It was checked on 28 samples: the builder's 14 golden payloads, one
per report type (`internal/reports/testdata`, among them the student weekly
summary); nine builder-shaped samples of the other reports (cards, tables,
the previous-period comparison, profile gaps, the parent report's children,
an empty period, no data); and the five object fixtures of `examples/`. It is
a check on samples, not a proof, and it says nothing about an object the
builder never sends. In round 1 a copy of the module with one label changed
was reported as `DIFF` on the fixtures that show that label, so the check can
fail; that trial was not repeated in this round.

## What the app really shows

The builder sends `date_range` with the keys `From` and `To`; the view reads
`from` and `to`. So for every builder payload the date line is the word
`undefined` in every judged output here (W-01, W-03, W-04). That ClassGo
shows the same follows from the builder's golden payload and the page's
script; no running ClassGo was looked at in this story. The behaviour is older than the lift: `parity` shows the page before
the lift printing the same. It is pinned as it is, recorded as known issue
KI-3 in `SKILL.md`, and not fixed in this story. `examples/week.json` is a
copy of the builder's golden payload; `examples/lowercase-range.json` (W-35)
shows the dates appearing when the keys are lowercase.

## Candidate check

`checks/candidate.bsh` was tried in this round on four work copies of the
current tree:

| Work copy | Result |
|---|---|
| changes only the module's styling | passed: 42 PASS, 2 TBD |
| renames a card label | failed on 4 acceptance lines |
| carries out the starter wish (the view also reads `From` and `To`) | failed on 3 acceptance lines, those that expect `undefined` |
| touches a Go file | failed on `protected root Go files unchanged` |

The third row is by design and matters for the next story: the starter wish
"show the date range above the totals" changes text the contract pins, so a
copy that carries it out cannot pass this grader until the owner also accepts
a spec change (rule 1 and its assertions, KI-3 closed). The round 1 trial of
a copy that edits this folder's checks contract was not repeated.

`run`, `serve` and `stop` were run through the lifecycle with a scratch HOME.
`install` was run once in round 1 with a scratch HOME and installed the
folder as a skill; it was not repeated in this round.

## Read this before relying on it

- **The venue was a shared development machine** (macOS, arm64), not a
  disposable test host. Each run used a fresh HOME and loopback only, and no
  server was left running. A run on a test host, and one on Linux, are owed.
- **`alone` did not clone from the network.** The reference commit is not
  published yet, so the copy's `source` step cloned a local mirror
  (`REPO=<local checkout>`). The stand-alone proof, where an agent given only
  this folder reaches a passing Check, is tbd.
- **No rebuild drill has run.** No builder has rebuilt the module from this
  folder, so every model band in `dag.md` is `unmeasured` and no minimum band
  is set.
- **No browser opened the page.** The judged view is the served module run on
  the served fixture with Node.js.
- `bashy dag` prints `effect cap` lines for some steps (it does not know
  `node`, the launcher or `chmod`). They are warnings; no step was refused.
- The reference commit `72eb47b5` is on the sprint branch as merged. This
  round changed only this folder (spec, fixtures, the preview's lift check
  and one constant in the preview); the module and the template are the
  bytes of that commit.
