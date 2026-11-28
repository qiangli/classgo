---
id: 7160fa792a28
kind: doc
title: L-B Lift the Check-in app (students + staff) into shapeware, before any other app
seq: 15
status: done
priority: p0
labels:
    - shapeware
created: 2026-11-28T06:50:35.588643Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T15:23:02.678628Z
closed_by: claude-opus5.5-s741
---

Check-in is the production front desk, so it is lifted first (owner 2026-11-27), ahead of the narrow lifts and the remaining apps. Surface shapeware/checkin/: the 21 routes of app B (routes_checkin.go), behaviour by user type (student, staff, admin; parent none) per docs/sub-apps.md. Lift only: no Go, template, route, config or schema change; describe today's behaviour from real runs on a synthetic temp DB, including the atomic checkout sign-off link to Tasks (B -> D). Strictest effect cap: loopback serve and temp-dir writes only; the physical surfaces stay LAN-only (RequireLAN) and a contract assertion shows the cloud-prefix 404. Record the respond gap of 2e4900ff as a known issue (todo: 2e4900ff). Needs bashy sprint 742 M3 (Go-backed surface) and M1a (known-issue format). Gate: conform spec check clean, cert 3/3, every mutant killed, make test and the route golden unchanged.
