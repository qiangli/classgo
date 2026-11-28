---
id: 2e4900ff3135
kind: bug
title: Tracker respond and time-off save accept invalid input silently
seq: 13
status: done
priority: p3
created: 2026-11-28T00:30:13.284241Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:21:53.674454Z
closed_by: claude-opus5.5-s741
---

Pinned by the sprint 733 S1c characterization (s1c_cross_app_test.go, commit 3af3103). (1) /api/tracker/respond does not check that the student exists: an unknown name passes with PIN mode off and only fails at checkout. (2) time-off save with a nonexistent id returns ok:true and updates nothing. (3) a duplicate time-off (user_id, user_type, date, schedule_type) is silently replaced (INSERT OR REPLACE) with a new row id. Fix each, then update the pinned tests.
