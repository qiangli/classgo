---
id: 931de33d544f
kind: bug
title: B2b Recover legacy tracker items on installs the buggy build already upgraded
seq: 27
status: done
priority: p2
labels:
    - shapeware
created: 2026-11-28T13:50:12.775497Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:21:54.638036Z
closed_by: claude-opus5.5-s741
---

Owner decision 2026-11-28: add a recovery step. Installs upgraded by the pre-B2 build got the 31 sample items while their legacy tracker_items stayed behind, and the B2 row-count gate skips them forever. Add a separate idempotent step in MigrateDB: append each legacy tracker_items / student_tracker_items row that has no task_items row with the same legacy marker (legacy_table, legacy_id); never relink responses (their item ids are ambiguous on such installs); log the count; decide whether recovered items arrive active. Through shaping on shapeware/platform-upgrade-migration: a fixture of a buggy-upgraded install, a KI with a failing example, then the shaped fix.
