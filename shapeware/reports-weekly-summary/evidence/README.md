# Evidence (Sprint 733, story 4: lift #1, Reports weekly summary)

Gate runs of 2026-11-27, through this folder's lifecycle targets
(`bashy dag -f dag.md <target>`). All data is synthetic: the fixtures of
`examples/` and the samples inside `preview/parity.mjs`. No ClassGo database,
session, credential or deployment was used, and nothing left loopback.

## What was judged

| Item | Identity |
|---|---|
| Reference implementation | ClassGo commit `72eb47b5d0cf03d1af71f78db36b19e5eb083ad1` |
| Presentation module | `static/js/reports-weekly-summary.js`, sha256 `b1f6e8031d814467dbc23ec15ff4c08432bc020591d708c568faf09c7c13995a` |
| Contract | `CONTRACT.md`, sha256 `1117e072c88c66f495b1d2be9906028bef758bf6e186ca4eb7dbcead1eedaaa3` (the `contract_sha256` in `cert.json`) |
| Judge | conform 0.1.1, a standalone build of commit `51481167c86cea3f8ac0030504ebe55034c16b96` kept outside the repository (binary sha256 `3ced102456f4d505c15b5d9dfb16f720d2d2eee9506b2eba7798b61d7802269f`), passed in as `CONFORM` |
| Cross-check | the same lint, 3-run certification and mutation run with `bashy conform` of bashy `345f01d`: no finding; PASS, none noisy; strength 79/79 |

The digest `cert.json` records for the reference is that of the launcher the
`build` step writes, which names a local path; the module's own digest is the
one in the table.

## Results

| Target | Result | Wall |
|---|---|---|
| `check` | `conform spec check`: no finding; `shapeware/index.bsh check`: PASS | under 1 s |
| `test` | 24 PASS, 2 TBD (`page-in-browser`), no FAIL | 2 s |
| `cert` | PASS: 34 of 34 assertions in each of 3 runs, fresh HOME per run, none noisy (`cert.json`) | 8 s |
| `mutate` | strength 79/79, every mutant killed (`mutate.log`) | 204 s |
| `parity` | 13/13 samples byte-identical to the report page before the lift, commit `d9b73f559a58` (`parity.log`) | under 1 s |
| `alone` | the mechanical half only, from a local mirror: source, build, test all ok (24 PASS, 2 TBD) | 2 s |

`parity` covers the four student weekly summary fixtures and nine samples of
the other report shapes (cards, tables, the previous-period comparison,
profile gaps, the parent report's children, an empty period, no data). A copy
of the module with one label changed was reported as `DIFF` on the three
fixtures that show that label, so the check can fail.

`checks/candidate.bsh` was tried on four work copies: one that changes only
the module's styling passed (41 PASS, 2 TBD); one that touches a Go file, one
that renames a label, and one that edits this folder's checks contract and an
existing acceptance line each failed on the expected line.

`install` was run once with a scratch HOME and installed the folder as a
skill; `run`, `serve` and `stop` were run through the lifecycle.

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
- If the merge of this work rewrites commit `72eb47b5`, the reference commit
  in `SKILL.md` and `dag.md` must be updated to the merged commit and `cert`
  run again.
