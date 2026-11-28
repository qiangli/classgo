# Sprint 741 — Fix the production bugs pinned by sprint 733, through shaping

Plan of record, revised 2026-11-27 by the owner. No engineering has started.

**Primary goal:** fix the four production bugs that sprint 733's characterization tests pinned. Each fix goes through the shaping workflow: the bug becomes a known issue in a lifted surface, an owner-reviewed spec change states the correct behavior, and a graded candidate carries the fix. Each fix also flips its pinned test. Routes, auth and unrelated behavior do not change.

## What changed from the first plan

- **The fixes go through shaping, not straight to code.** The owner chose the shaping route on 2026-11-27.
- **Only one surface was lifted.** Sprint 733 lifted the Reports weekly summary (`shapeware/reports-weekly-summary/`) and listed the other apps as a lift order. B1, B2 and B4 sit in code that no spec covers yet, so this sprint lifts the surfaces it needs first.
- **Check-in is lifted first.** It is the production front desk. The owner set it ahead of every other remaining app.
- **The shaping method has gaps,** tracked in bashy sprint 742 (below). Sprint 741 depends on it.
- **The remaining apps move to sprint 743:** Attendance records, Classes & Schedule, People & Profiles, Tasks, Data management, and the rest of Reports.

## Gaps in the shaping method (bashy sprint 742)

| # | Gap | Story | Prio | Needed by |
|---|---|---|---|---|
| M1a | The spec format does not say where a bug's failing example lives or how a known issue links to its fix. A failing example under a verified feature blocks the release. | `ab766c14` | p0 | every lift and fix here |
| M1b | There is no runbook that turns a bug, a new feature or a missing feature into a spec change (`shapeware-issue-to-spec`). | `237c8e0f` | p0 | every fix here |
| M3 | A lifted surface can only cover a JS presentation module. There is no Go build, no contract on a synthetic temp DB, and no declared file set for candidates. | `fa74df82` | p0 | L-B, L-G1, L-P1, L-E1 |
| M2 | A fix that changes pinned behavior cannot pass `candidate.bsh`. Approve and undo do not carry the spec change with the candidate: sprint 733 S4 had to restore the spec by hand. | `49ad972c` | p1 | the shaped fixes |
| M4 | A contract cannot cite the pinned Go tests that hold the real evidence. | `0a5eafd5` | p1 | B1, B2, B4 |
| M5 | `index.bsh` does not show which apps have no surface. | `26d107a0` | p3 | sprint 743 |

M1a and M1b revive the parts of sprint 734's L0 and L1 that were closed as won't-fix.

## Stories

| # | Story | Prio | Kind | Area | Depends on |
|---|---|---|---|---|---|
| L-B | `7160fa79` Lift the Check-in app (students + staff) | p0 | lift | `shapeware/checkin/`: the 21 routes of app B, by user type, including the atomic checkout sign-off | 742 M1a, M3 |
| L-G1 | `285361cb` Lift a narrow backup and restore surface | p1 | lift | `shapeware/data-backup-restore/` | L-B |
| L-P1 | `c50dc363` Lift a narrow upgrade and migration surface | p1 | lift | `shapeware/platform-upgrade-migration/`. The Shell stays unlifted; this surface is the approved exception. | L-B |
| B1 | `5aececfa` Backup restore silently drops rows whose `NOT NULL` text columns are empty | p1 | bug | `internal/backup/backup.go` (`Restore`) | L-G1, 742 M2, M4 |
| B2 | `1729d79a` Legacy `tracker_items` are never migrated to `task_items`; a second `MigrateDB` can fail | p1 | bug | `internal/database/migrate.go`; the boot order in `main.go` | L-P1, 742 M2, M4 |
| B3 | `59dea9db` Report pages show "undefined" for the date range | p2 | bug | `static/js/reports-weekly-summary.js` (shaped) and the generic renderer in `templates/reports.html` | 742 M1b, M2 |
| L-E1 | `76d1eedc` Lift a narrow staff time-off surface | p3 | lift | `shapeware/schedule-timeoff/` | L-B |
| B4 | `2e4900ff` Tracker respond and time-off save accept invalid input silently | p3 | bug | `internal/handlers/tracker.go`, `internal/handlers/timeoff.go`, `internal/database/timeoff.go` | L-B, L-E1, 742 M2, M4 |

## Owner decisions (2026-11-27)

1. **Scope:** use the shaping route. The p1 fixes (B1, B2) go first once the 742 MVP (M1a, M3, then M2, M4) is in place.
2. **Method work:** lives in its own bashy sprint, 742.
3. **B3:** fix it in the view. The `From`/`To` keys and the API shape stay as they are. The weekly-summary module is changed by a shaped candidate, which closes KI-3. The generic renderer in `templates/reports.html` gets the same fix as a plain change, because it lies outside that surface.
4. **B4:** a duplicate time-off `(user_id, user_type, date, schedule_type)` is refused with 409 conflict. A save with an id that does not exist reports an error. Check the admin time-off modal with this behavior.
5. **B2 surface:** a narrow platform upgrade surface is approved, although the Shell itself is not lifted.

## How each bug is fixed

Each bug goes through four steps, using the runbook `shapeware-issue-to-spec` (742 M1b):

1. **Lift.** The surface describes today's behavior from real runs on a synthetic temp DB, with no code change. The bug becomes a known issue, and its failing example is a `tbd` feature that resolves it.
2. **Spec change (owner gate 1).** The new expected behavior, the known issue marked `fixed-by:`, and a patch version bump. The owner reviews the four spec changes in one pass.
3. **Shaping pass.** A fresh work copy changes only the surface's declared files. `candidate.bsh` grades it against the reviewed spec, and the pinned Go test flips from "pins the bug" to "asserts the fix".
4. **Owner approval.** The owner approves the candidate together with its spec change (742 M2). Undo reverts both.

Fix details:

- **B1.** Keep `""` as `""` for `NOT NULL` columns, and map it to NULL only for nullable columns, reading nullability from the schema. A restore onto an empty DB brings back every exported row.
- **B2.** Run `migrateToTaskItems` after `task_items` exists and before seed data, and make it idempotent. Recreate `tracker_responses` with `due_date`. A repeated `MigrateDB` is a no-op. The test asserts that legacy rows arrive in `task_items`.
- **B3.** The module and the generic renderer read `From`/`To`. The surface's rule 1 and its assertions W-01, W-03 and W-04 change to show the dates, and KI-3 is closed. Recertify with `cert`, `mutate`, and `parity` with the change declared.
- **B4.** Respond refuses an unknown student before any write, with the same status that check-in uses for an unknown name. Time-off save reports an id that does not exist and refuses a duplicate with 409.

## Waves

0. **Bashy sprint 742 MVP:** M1a and M3, then M2 and M4. Each is tried first on KI-3.
1. **L-B, the Check-in lift.** It is spec only, with the strictest effect cap (loopback serve and temp-dir writes only). The physical surfaces stay LAN-only, and an assertion shows the cloud-prefix 404.
2. **L-G1 and L-P1, then B1 and B2** (p1).
3. **B3** (p2).
4. **L-E1, then B4** (p3).
5. **Integration:** merge in priority order and test the merged tip.

Each story gets an independent review from a different vendor than its author. B1 and B2 change data paths in production, so their reviewer also checks them against a synthetic legacy-install DB and a backup round-trip.

## Gate

- `make test` passes, with each pinned test flipped to the correct behavior.
- The S1 route golden is unchanged, both in-process and in the browser.
- `bashy --bashsharp shapeware/index.bsh check` passes. Every surface's `cert` (3 runs) and `mutate` pass, and `parity` passes for `reports-weekly-summary` with KI-3 closed.
- Each fix has an owner-approved spec change, and its known issue is marked `fixed-by:`.
- The credentialed browser suite shows no new failures against the sprint 733 baseline.
