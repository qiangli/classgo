---
id: 56bccacce9db
kind: bug
title: B4c Time-off edit moves the record to the new date
seq: 31
status: done
priority: p3
labels:
    - shapeware
created: 2026-11-28T15:21:55.205653Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:41:27.533959Z
closed_by: claude-opus5.5-s741
---

Owner decision 2026-11-28 for schedule-timeoff KI-3: editing a time-off record's date returns ok but keeps the old date. Make an edit move the record to the new date; if that (user_id, user_type, date, schedule_type) is taken, answer 409 like a duplicate save. Through shaping on shapeware/schedule-timeoff: a tbd feature resolving KI-3 with acceptance, then the shaped fix (code + pinned test + spec change, --spec-change), owner approval.
