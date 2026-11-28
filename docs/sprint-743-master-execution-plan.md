# Sprint 743 master execution plan: lift Data management and the Shell first

Sprint: 743, "ClassGo: lift the remaining apps into shapeware (Data and Shell first, for production)".
Branch: `sprint-743`, cut from `main` 27f3356. Manager: claude-opus5.5-s743.

## Owner direction (2026-11-28)

- Close Data management (app G) first, and add the Shell (app A); production needs both.
- The other apps (C, E, F, D, H) come later at lower priority.
- The manager delegates to the fleet with at most one concurrent worker per vendor (codex, claude, agy, muse, glm).
- Report to the owner when **both Shell and Data are done**, then pause for further instructions. The p2/p3 lifts do not start before that.

## Rules every lift follows

- Lift only: kb runbook `shapeware-lift-app` (umbrella `docs/kb/pages/shapeware-lift-app.md`), Go-backed variant (bashy sprint 742 M3). Spec from real runs on a synthetic temp state folder. **No Go, template, route, config or schema change.** The only paths a lift may touch are its own `shapeware/<surface>/` folder.
- Model surfaces: `shapeware/checkin/` (a served app with launcher, random port and `serve`/`stop`) and `shapeware/data-backup-restore/` (a Go harness). Copy their `dag.md` shape, launcher and checks.
- Real bugs become known issues per `shapeware-issue-to-spec` (KI entry, `tbd` feature with `resolves:`); they are not fixed in this sprint.
- Admin and superadmin logins use the e2efake sandbox admin build (`-tags e2efake`, `internal/auth/fake_e2e.go`) with a random per-run password. Never a real OS account, never `~/.classgo`, never a real data folder.
- Public repo scrubbing: no local absolute paths, host names, emails or unfixed security findings in committed files. A security-relevant bug found during a lift is reported to the manager, not written into the public spec in exploitable detail.

## Gate (per surface)

1. `bashy conform spec check shapeware/<surface>` reports nothing.
2. `bashy dag -f dag.md source build test`: PASS lines only, no FAIL.
3. `cert`: 3/3 runs, no noisy assertion (`evidence/cert.json`).
4. `mutate`: every mutant killed (`evidence/mutate*.log`).
5. `make test` and the route golden (`e2e/golden/route-matrix.json`) unchanged; `git diff --name-only` against the base touches only `shapeware/<surface>/`.
6. An independent review by a second vendor, read-only, on the merged state.

## Stories and surfaces

| Story | App | Surface | Scope | Worker (vendor) |
|---|---|---|---|---|
| ecbb60c7 (p0) | G Data management | `shapeware/data/` (new sibling of `data-backup-restore`) | `/admin/export`, `/admin/export/{xlsx,csv,csv/zip}`, `/api/v1/import/{upload,execute}`, `/api/v1/restore` (the HTTP gate; the restore engine stays in `data-backup-restore`), `/api/v1/purge`, `/api/v1/purge/{bulk,preview}`; the admin/superadmin gates and the cloud superadmin bar on them; the spreadsheet file watcher reimport and `--rebuild-db` | codex |
| 339691f8 (p0) | A Shell, session half | `shapeware/shell-session/` | `/login`, `/logout`, `/api/login`, `/api/account/{list,switch,remove,add}`, `/admin/login`, `/admin/api/login`; sessions and cookies, login rate limiting, admin role resolution, Outpost trusted-header SSO and the cloud superadmin bar, `RequireAuth`/`RequireAdmin`/`RequireLAN`/`NoCache` behaviour (critical features) | claude |
| 339691f8 (p0) | A Shell, frame half | `shapeware/shell-frame/` | `/home`, `/dashboard` frame, `/admin` frame, `/api/version`, `/api/settings`, `/api/v1/preferences`, `/api/{users,students,teachers}/search`, `/static/`, the scheduler monitor `/api/v1/scheduler/{jobs,jobs/,status,ws}` and `/static/scheduler/` | agy |
| reviews | | | read-only review of `data` after merge, then of `shell-frame` | muse |
| reviews | | | read-only review of `shell-session` after merge | glm (genie) |

The Shell is one story with two surfaces so two vendors can work it in parallel with disjoint folders. The existing `platform-upgrade-migration` surface stays as is and is listed under app A in `shapeware/apps`.

The manager alone edits shared files: `shapeware/apps` (A-shell → `shell-session,shell-frame,platform-upgrade-migration`; G → `data-backup-restore,data`), this plan, and the sprint card.

## Sequence

1. Commit this plan and the re-prioritized todos on `sprint-743`; start the sprint.
2. Launch the three lifts in parallel (codex, claude, agy) on weave, each gated by a verify command that runs spec check and the surface's `test` and refuses changes outside the surface folder.
3. As each lift submits: re-run its gate by hand, pull, run `make test` and the route golden, then launch the read-only review (muse or glm).
4. Fix review findings with the same worker (resume) or a fresh run.
5. When `data`, `shell-session` and `shell-frame` pass the gate and review: update `shapeware/apps`, run `index.bsh check` and `coverage`, accept ecbb60c7 and 339691f8, and report to the owner. **Pause.** C, E, F, D and H wait for the owner.

## Out of scope now

C, E, F, D and H lifts (p2/p3); merging `sprint-743` into `main` and pushing (owner's call at the report).
