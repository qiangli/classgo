---
id: 83473f37cc8b
kind: bug
title: Class-scope sign-off items cannot be answered (respond refuses item_type class; tracker_responses CHECK lacks class)
seq: 28
status: todo
priority: p2
labels:
    - checkin
created: 2026-11-28T13:50:13.001879Z
---

Recorded as KI-5 in shapeware/checkin and confirmed by the B2 review: /api/tracker/respond refuses item_type 'class' with 'Invalid item type' while /api/tracker/due returns class items and both pages submit them; /api/checkout also blocks the student on that task, so they cannot check out. Fresh installs and installs without legacy items keep a tracker_responses CHECK allowing only global/personal. Fix both (handler + an idempotent schema rebuild when the CHECK lacks class) through shaping on checkin and platform-upgrade-migration.
