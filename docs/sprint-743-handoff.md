# Sprint 743 handoff (for any agent taking over)

Written 2026-11-28 by the outgoing sprint manager. Sprint 743 is handed to the owner's live agy session **agy+2**, which takes the lease itself (`bashy sprint take 743 --owner <its agent name>`); sprint-743 was merged into `main` the same day at the owner's request. Read this, then `docs/sprint-743-master-execution-plan.md`. Everything you need is here or in a file this note names. Nothing depends on a past session.

## Where things stand

- **Branch:** `sprint-743` was merged into `main` and pushed on 2026-11-28 (owner's call). Deploying is the owner's step; do not do it unasked.
- **Status:** **paused for the owner.** Do not start new work until the owner answers the open decisions below.

| Story (sprint 743) | What | State |
|---|---|---|
| ecbb60c7 (#23) | Lift app G, Data management → `shapeware/data/` | accepted |
| 339691f8 (#34) | Lift app A, Shell session half → `shapeware/shell-session/` | accepted |
| 91b6cab7 (#35) | Lift app A, Shell frame half → `shapeware/shell-frame/` | accepted |
| 28017f00 (#36) | ClassGo security hardening found during the lifts | **open**: five fix rounds merged; the final review still asked for changes |
| (goals) | Lift C attendance, D tasks, F people, the rest of E schedule and H reports | not started (lower priority, waiting for the owner) |

- **Lift evidence:** last measured on `96310e3`, the final code tree; later commits change only docs and records. Each surface's `evidence/` folder holds `cert.json` and `mutate.K-of-4.log`.

| Surface | Test | Cert | Mutants killed | Contract sha |
|---|---|---|---|---|
| data | 106 pass | 3/3 | 743/743 | f895d1cb827b |
| shell-session | 190 pass (4 tbd) | 3/3 | 364/364 | 81f0bb343adb |
| shell-frame | 155 pass (1 tbd) | 3/3 | 314/314 | a77ab88ceb52 |

- `make test` passes, and so does `go test -race ./internal/handlers/`.
- Lifted so far:
  - **Fully:** A (Shell), B (Check-in) and G (Data). `shapeware/apps` maps each app to its surfaces.
  - **Partly:** E (time off only) and H (weekly summary only).

## Open decisions (ask the owner; do not guess)

1. **Security story 28017f00:** run another fix round, and on which items? The remaining items are recorded privately (see "Security detail" below). Do not write them into this repo.
2. **Release:** when to deploy `main` (merged and pushed 2026-11-28).
3. **Remaining lifts:** when to start C, D, F and the rest of E and H.

## How to take over

```sh
cd <classgo-public checkout>; git switch main; git pull
bashy weave baton take --as <you>      # conductor lock + the previous baton
bashy sprint take 743 --owner <you>     # sprint lease (needed for checkpoint/accept)
bashy sprint show 743                   # stories, goals, continuity line
bashy weave list                        # worker queue (no runs are active)
bashy --bashsharp shapeware/index.bsh   # list and lint every surface
```

## Rules that bind this sprint

- **Fleet (owner rule, 2026-11-28):** delegate only to agy/gemini agents (`agy-gemini*`, launched with `agy --dangerously-skip-permissions --print-timeout 40m -p ...`). No codex, claude, muse or glm workers. Each lift still gets a review that reads only, on the merged state, by a different agy/gemini model from the one that built it.
- **Lifts change only their own `shapeware/<surface>/` folder.** A real bug becomes a known issue (kb runbook `shapeware-issue-to-spec`), not a code fix inside the lift.
- **One story per issue, one repo per sprint.** Bashy workflow problems found here go to bashy sprint 748, never into this sprint.
- **Public repo hygiene:** this repo is public. Never commit:
  - local absolute paths, host names or emails;
  - unfixed security findings in exploitable detail;
  - credentials.
- **Admin testing:** admin tests use only the `-tags e2efake` sandbox admin build. Never use a real OS account, `~/.classgo` or a real `config.json`.
- **Commits:** the commit-msg hook wants exactly one trailer set:
  ```
  Sprint: #743
  Story: #N
  Story-ID: <12-hex>
  Agent: <you>
  ```
  `--no-edit` merges are rejected; give `-m` with the trailers.
- **Tooling quirks on this host:**
  - Use `/usr/bin/make`: bashy's built-in make rejects the Makefile ("invalid inference rule").
  - Use `/usr/bin/git` for `log`, `diff` and merges: bashy's native git does not serve some subcommands.
- **Weave:**
  - A run you merged by hand must be settled before `sprint accept` will close its story: `bashy weave abandon N --yes --disposition superseded --reason "..."`.
  - Workspace `issue-12` is still retained (a file inside it can't be deleted, permission denied); `bashy weave prune` later.

## Re-certifying a surface (gate steps 2-4)

1. Build a standalone `conform` with shard support from the conform source: `GOWORK=off go build -o <somewhere>/conform ./cmd/conform`. The conform bundled in bashy cannot shard.
2. From `shapeware/<surface>/`, run:
   ```sh
   export BASHY_HINTS=off CONFORM=<somewhere>/conform
   bashy dag -f dag.md source build test     # PASS lines only, no FAIL
   bashy dag -f dag.md cert                  # evidence/cert.json: verdict PASS, contract_sha256 == sha256(CONTRACT.md)
   for k in 0 1 2 3; do SHARDS=4 SHARD=$k bashy dag -f dag.md mutate & done; wait   # every mutant KILLED
   ```
3. Commit the `evidence/` changes with the trailers.

## Security detail

The finding list, the round-by-round history, the remaining items with file locations, the reviewer reports, the worker briefs, the gate scripts and the re-cert script are kept outside this repo with the owner. Ask the owner for the private handoff note. Never copy its contents here.
