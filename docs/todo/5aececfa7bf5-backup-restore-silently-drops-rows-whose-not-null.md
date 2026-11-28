---
id: 5aececfa7bf5
kind: bug
title: Backup restore silently drops rows whose NOT NULL text columns are empty
seq: 10
status: done
priority: p1
created: 2026-11-28T00:14:30.028783Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T13:49:29.999922Z
closed_by: claude-opus5.5-s741
---

Found by the sprint 733 S1b characterization (internal/backup/backup_characterization_test.go TestBackupWipeRestore_EmptyNotNullColumnsPinnedBehavior). backup.Restore converts "" to NULL, so INSERT OR IGNORE skips every row with an empty TEXT NOT NULL DEFAULT '' column (for example a student with the default empty profile_status, or a user with no email). Restore on an empty DB therefore loses those rows without an error. Fix: keep "" as "" for NOT NULL columns (or only map to NULL for nullable columns), then update the pinned test to expect the rows back.
