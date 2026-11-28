---
id: c50dc36387a3
kind: doc
title: 'L-P1 Lift a narrow platform surface: the upgrade and migration path'
seq: 17
status: done
priority: p1
labels:
    - shapeware
created: 2026-11-28T06:50:36.167807Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:23:03.810085Z
closed_by: claude-opus5.5-s741
---

Surface shapeware/platform-upgrade-migration/ for B2 (1729d79a): MigrateDB and the boot order (MigrateDB then SeedSampleData) on a synthetic legacy-schema DB. The Shell stays unlifted as a platform; this narrow surface is the owner-approved exception (2026-11-27). Lift only. The bug is a known issue (todo: 1729d79a); the contract cites TestLegacyInstall_LegacyTrackerItemsMigration_PinnedBehavior. After L-B.
