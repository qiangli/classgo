# Sprint 741 — Fix the production bugs pinned by sprint 733's characterization tests

Planning only (2026-11-27). No engineering has started.

**Primary goal:** fix the four production bugs that sprint 733's characterization tests pinned. Each fix flips its pinned test to assert the correct behavior, without changing routes, auth or unrelated behavior.

## Start gate

Start after sprint 733 is completed and its branch (`sprint-733`) is merged to `main`. Every fix lands on code that 733 added or pinned: the S1b/S1c tests, the S2 route files, and the S3 report module and shapeware folder.

ClassGo is in production. Every fix is a small, targeted change in one area, proven by its pinned test changing from "pins the bug" to "asserts the fix".

## Stories

| # | Story | Prio | Area (files) | Pinned by |
|---|---|---|---|---|
| B1 | `5aececfa` Backup restore silently drops rows whose `NOT NULL` text columns are empty | p1 | `internal/backup/backup.go` (`Restore`, the `""` → NULL conversion near line 249) | `TestBackupWipeRestore_EmptyNotNullColumnsPinnedBehavior` |
| B2 | `1729d79a` Legacy `tracker_items` are never migrated to `task_items` on upgrade; a second `MigrateDB` can fail | p1 | `internal/database/migrate.go` (`MigrateDB` → `migrateToTaskItems`, the `idx_tr_due_date` index); boot order in `main.go` (`MigrateDB` then `SeedSampleData`) | `TestLegacyInstall_LegacyTrackerItemsMigration_PinnedBehavior` |
| B3 | `59dea9db` Report pages show "undefined" for the date range | p2 | `static/js/reports-weekly-summary.js`, `templates/reports.html` (generic renderer), and `shapeware/reports-weekly-summary/` (close KI-3) | S1b report goldens (`From`/`To`); shapeware `CONTRACT.md` W-01 |
| B4 | `2e4900ff` Tracker respond and time-off save accept invalid input silently | p3 | `internal/handlers/tracker.go` (`HandleTrackerRespond`), `internal/handlers/timeoff.go` and `internal/database/timeoff.go` (`INSERT OR REPLACE`) | S1c `TestS1C_TrackerRespond_UnknownStudentName` and the time-off tests |

## Triage

- **B1 (defect).** Keep `""` as `""` for `NOT NULL` columns; map to NULL only for nullable columns, or read the column's nullability from the schema. Restoring onto an empty DB must bring back every exported row.
- **B2 (defect, upgrade path).** It cuts directly against "without breaking upgrades." Make `migrateToTaskItems` run after `task_items` exists and before seed data, and make it idempotent. Recreate `tracker_responses` with `due_date` so the index always succeeds. A repeated `MigrateDB` must be a no-op. The B2 test also needs an assertion that legacy rows arrive in `task_items`.
- **B3 (design decision, operator).** Two fixes are possible:
  - **(a) The view reads `From`/`To`.** Recommended: smallest blast radius, no API change, and the scheduled report files and S1b goldens stay as they are.
  - **(b) Add `json:"from"`/`json:"to"` tags to `reports.DateRange`.** This changes the API shape and every report file the scheduler writes.

  B3 is also the starter wish that sprint 733's S4 exercised through Bashy shaping ("show the date range above the totals"). If S4 produced a verified candidate, landing that shaped revision is the preferred delivery, so the Reports app's shaping path carries the production fix. Either way, close KI-3 and re-certify the shapeware folder (`cert`, `mutate`, `parity` with the change declared).
- **B4 (defect, minor).**
  - Tracker respond: refuse an unknown student before any write, with the same status the plain check-in uses for an unknown name.
  - Time-off save: report a nonexistent id instead of returning `ok:true`. Turn a duplicate `(user_id, user_type, date, schedule_type)` into an explicit update or a conflict, not a silent replace with a new id.
  - Check the admin UI's time-off modal still works with whichever behavior is chosen.

## Waves

All four stories touch different files and can run in parallel, one agent per vendor.

1. **Wave 1:** B1, B2 and B4 in parallel. B3 waits for the operator's choice of (a) or (b) and for S4's outcome.
2. **Wave 2:** B3.
3. **Integration:** merge in priority order (B1, B2, B3, B4) and test the merged tip.

Each story needs an independent review from a different vendor than its author. B1 and B2 change data paths in production, so the reviewer checks them against a synthetic legacy-install DB and a backup round-trip.

## Gate

- `make test` passes, with each pinned test flipped to the correct behavior.
- The S1 route golden (in-process and browser) is unchanged.
- `bashy --bashsharp shapeware/index.bsh check` passes, and the `reports-weekly-summary` cert, mutate and parity runs pass, with KI-3 closed.
- The credentialed browser suite shows no new failures against the sprint 733 baseline.

## Decisions for the operator

1. **B3:** fix in the view (recommended), or change the API keys.
2. **B4:** for a duplicate time-off entry, update in place, or refuse with a conflict.
