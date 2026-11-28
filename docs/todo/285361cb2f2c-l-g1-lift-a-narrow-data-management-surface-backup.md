---
id: 285361cb2f2c
kind: doc
title: 'L-G1 Lift a narrow Data management surface: backup and restore'
seq: 16
status: done
priority: p1
labels:
    - shapeware
created: 2026-11-28T06:50:35.879286Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:23:03.225612Z
closed_by: claude-opus5.5-s741
---

Surface shapeware/data-backup-restore/ for B1 (5aececfa): backup export and restore (/api/v1/restore, superadmin-only, LAN) on a synthetic temp DB. Lift only, no code change. The bug is KI-1 (todo: 5aececfa) with its failing example per bashy 742 M1a, and the contract cites TestBackupWipeRestore_EmptyNotNullColumnsPinnedBehavior (742 M4). Grows into the full Data management lift later. After L-B.
