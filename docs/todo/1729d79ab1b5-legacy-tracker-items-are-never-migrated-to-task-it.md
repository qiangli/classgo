---
id: 1729d79ab1b5
kind: bug
title: Legacy tracker_items are never migrated to task_items on upgrade; second MigrateDB can fail
seq: 11
status: done
priority: p1
created: 2026-11-28T00:14:30.26595Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T13:49:30.795331Z
closed_by: claude-opus5.5-s741
---

Found by the sprint 733 S1b characterization (internal/database/legacy_install_test.go TestLegacyInstall_LegacyTrackerItemsMigration_PinnedBehavior). On an old-schema DB with tracker_items rows: (1) the production boot order (MigrateDB -> SeedSampleData) runs migrateToTaskItems before task_items exists and then skips it once seed data fills task_items, so legacy items are never carried over; (2) if task_items is still empty, a second MigrateDB enters migrateToTaskItems, recreates tracker_responses without due_date and fails creating idx_tr_due_date. Fix the migration order and make the step idempotent; update the pinned test.
