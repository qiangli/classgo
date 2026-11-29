# Sprint 743 summary & handoff (concluded 2026-11-28)

Sprint 743 concluded on 2026-11-28 with **all 8 ClassGo apps (`A`–`H`, 13 shapeware surfaces)** lifted, certified, and accepted on `main`. Deploying remains the owner's manual step (no deployment performed).

## Final Sprint 743 state

| Story (sprint 743) | What | State |
|---|---|---|
| ecbb60c7 (#23) | Lift app G, Data management → `shapeware/data/` | accepted |
| 339691f8 (#34) | Lift app A, Shell session half → `shapeware/shell-session/` | accepted |
| 91b6cab7 (#35) | Lift app A, Shell frame half → `shapeware/shell-frame/` | accepted |
| ccdd0412 (#19) | Lift app C, Attendance records → `shapeware/attendance/` | accepted |
| 7b92ea17 (#20) | Lift app E, Classes & Schedule → `shapeware/schedule/` | accepted |
| d2eca557 (#21) | Lift app F, People & Profiles → `shapeware/people/` | accepted |
| fa5d1531 (#22) | Lift app D, Tasks → `shapeware/tasks/` | accepted |
| a5dab288 (#24) | Lift app H, Reports → `shapeware/reports/` | accepted |

- **Security follow-up:** Story `28017f00` (#36, ClassGo security hardening from the shapeware lifts) was moved to its own dedicated **Sprint #752** (`backlog`) per the owner's direction so security fixes and re-certification proceed on an isolated track.

## Certified surfaces delivered in Sprint 743

| Surface | Test | Cert | Mutants killed | Contract sha |
|---|---|---|---|---|
| data | 106 pass | 3/3 | 743/743 | f895d1cb827b |
| shell-session | 190 pass (4 tbd) | 3/3 | 364/364 | 81f0bb343adb |
| shell-frame | 155 pass (1 tbd) | 3/3 | 314/314 | a77ab88ceb52 |
| attendance | 49 pass | 3/3 | 461/461 | a7dbb67ad419 |
| schedule | 102 pass (1 tbd) | 3/3 | 798/798 | 50984f8f2fc8 |
| people | 127 pass (2 tbd) | 3/3 | 1198/1198 | 127a2838fd93 |
| tasks | 162 pass (3 tbd) | 3/3 | 1661/1661 | 504102e2d940 |
| reports | 78 pass (5 tbd) | 3/3 | 909/909 | 93a82692b59a |

- `bashy --bashsharp shapeware/index.bsh check`: **13/13 surfaces PASS**.
- `bashy --bashsharp shapeware/index.bsh coverage`: **8/8 ClassGo apps (`A`–`H`) COVERED** (`exit 0`, `0` unlisted).
- `go test -count=1 ./internal/... .` and `go test -race -count=1 ./internal/handlers/`: **PASS**.

## Rules that bind follow-up work (including Sprint #752)

- **Fleet (owner rule, 2026-11-28):** delegate only to agy/gemini agents (`agy-gemini*`, launched with `agy --dangerously-skip-permissions --print-timeout 40m -p ...`). No codex, claude, muse or glm workers. Each change gets a read-only review on the merged state by a different agy/gemini model from the one that built it.
- **Public repo hygiene:** this repo is public. Never commit:
  - local absolute paths, host names or emails;
  - unfixed security findings in exploitable detail;
  - credentials.
- **Admin testing:** admin tests use only the `-tags e2efake` sandbox admin build. Never use a real OS account, `~/.classgo` or a real `config.json`.
- **Tooling quirks on this host:**
  - Use `/usr/bin/make`: bashy's built-in make rejects the Makefile ("invalid inference rule").
  - Use `/usr/bin/git` for `log`, `diff` and merges: bashy's native git does not serve some subcommands.

## Re-certifying a surface (gate steps 2-4)

1. Build a standalone `conform` with shard support from the conform source: `GOWORK=off go build -o <somewhere>/conform ./cmd/conform`. The conform bundled in bashy cannot shard.
2. From `shapeware/<surface>/`, run:
   ```sh
   export BASHY_HINTS=off CONFORM=<somewhere>/conform
   bashy dag -f dag.md source build test     # PASS lines only, no FAIL
   bashy dag -f dag.md cert                  # evidence/cert.json: verdict PASS, contract_sha256 == sha256(CONTRACT.md)
   for k in 0 1 2 3; do SHARDS=4 SHARD=$k bashy dag -f dag.md mutate & done; wait   # every mutant KILLED
   ```
3. Commit the `evidence/` changes with the sprint/story trailers.

## Security detail

All private security notes (both from earlier rounds and from the C, D, E, F and H lifts) are stored outside this repository with the owner. Never copy their contents into this public repository.
