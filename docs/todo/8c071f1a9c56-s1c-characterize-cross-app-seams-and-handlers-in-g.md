---
id: 8c071f1a9c56
kind: test
title: S1c Characterize cross-app seams and handlers in Go tests
seq: 9
status: done
priority: p0
created: 2026-11-27T23:48:13.869876Z
assignee: claude-opus5.5-s733
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:27:09.123554Z
closed_by: claude-opus5.5-s733
---

Part of the S1 baseline (split from S1 by the manager, 2026-11-27). Test-only: no production code changes. Reuse setupTest(t) in the root package tests.

Pin CURRENT behavior of the links between the planned feature apps (docs/sprint-733-master-execution-plan.md):
- Check-in -> Tasks: /api/tracker/respond commits responses and checkout atomically; cover the success path and every error branch, including no active check-in and an empty responses array (pin what it does today).
- People -> Tasks: user profile save auto-assigns tracker items; admin profile save does not.
- Staff check-in: /api/teacher/checkin, /checkout and /status need no PIN and have no sign-off gate.
- Attendance records: /api/v1/attendance/edit for both student and teacher records records the editor; non-admin is refused.
- Classes & Schedule: enroll/unenroll, teacher schedule save/delete, rooms, time-off list/save/delete and my-timeoff.

Acceptance: `go test -count=1 .` and `make test` pass; `make tidy` leaves no diff; only *_test.go files change. If a behavior looks like a bug, pin it as-is and list it in the submission, do not fix it.
