---
id: ccdd04127b7e
kind: doc
title: Lift app C, Attendance records, into shapeware
seq: 19
status: done
priority: p0
labels:
    - shapeware
created: 2026-11-28T06:50:57.189128Z
weave: 33
assignee: agy-gemini3.8-flash
sprint: 743
sprint_id: 38c32f41-d85b-587b-9d4b-e2b58a29633f
sprint_title: 'ClassGo: lift the remaining feature apps into shapeware'
closed: 2026-11-29T04:31:18.058Z
resolution: fixed
closed_by: agy-gemini3.8-flash-g
---

Lift only, per kb runbook shapeware-lift-app and the Go-backed variant (bashy sprint 742 M3): spec from real runs on a synthetic temp DB, no Go, template, route, config or schema change. Real bugs become known issues per shapeware-issue-to-spec. Order (owner 2026-11-28): G Data management first, then A Shell (both needed for production), then C, E, F, D, H at lower priority. Gate: conform spec check clean, cert 3/3, every mutant killed, make test and route golden unchanged.
