---
id: 9b682cd03b5a
kind: refactor
title: S2 Organize routes into four ClassGo sub-apps
seq: 3
status: todo
priority: p1
created: 2026-11-26T20:47:00.485081Z
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
---

Group the existing route registrations and corresponding UI ownership in one Go deployment. Local Check-in owns mobile and kiosk attendance, PINs, and checkout signoff. Learning owns the student, parent, and teacher dashboard, including tasks, progress, classes, and profiles. Operations owns admin attendance corrections, roster, import/export, scheduling, rooms, time off, task administration, and backup/recovery. Reports owns the catalog, role-scoped views, subscriptions, and scheduled reports. Keep home/navigation, login, account switching, and Outpost authentication shared.

Acceptance: existing paths, response shapes, middleware, config, and schema are preserved. Maintain the atomic checkout and tracker signoff transaction, profile-triggered task assignment, and single scheduler. Repeat S1 and compare results. Keep security fixes and product behavior changes outside the partition diff.
