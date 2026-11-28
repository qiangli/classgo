---
id: 76d1eedc2ce8
kind: doc
title: 'L-E1 Lift a narrow Classes & Schedule surface: staff time off'
seq: 18
status: done
priority: p3
labels:
    - shapeware
created: 2026-11-28T06:50:36.47335Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:23:04.408307Z
closed_by: claude-opus5.5-s741
---

Surface shapeware/schedule-timeoff/ for the time-off half of B4 (2e4900ff): /api/v1/timeoff, /save, /delete on a synthetic temp DB. Lift only. Known issues: save with a nonexistent id returns ok:true; a duplicate (user_id, user_type, date, schedule_type) is silently replaced with a new id. Owner decision 2026-11-27: the fix refuses a duplicate with 409 conflict; check the admin time-off modal. Grows into the full Classes & Schedule lift later.
