---
id: 7b92ea177cb1
kind: doc
title: Lift app E, Classes & Schedule (grows schedule-timeoff), into shapeware
seq: 20
status: done
priority: p0
labels:
    - shapeware
created: 2026-11-28T06:50:57.910494Z
weave: 34
assignee: agy-gemini4-hydrogen
sprint: 743
sprint_id: 38c32f41-d85b-587b-9d4b-e2b58a29633f
sprint_title: 'ClassGo: lift the remaining feature apps into shapeware'
closed: 2026-11-29T04:31:38.744634Z
resolution: fixed
closed_by: agy-gemini4-hydrogen-h
---

Lift only, per kb runbook shapeware-lift-app and the Go-backed variant (bashy sprint 742 M3): spec from real runs on a synthetic temp DB, no Go, template, route, config or schema change. Real bugs become known issues per shapeware-issue-to-spec. Order (owner 2026-11-28): G Data management first, then A Shell (both needed for production), then C, E, F, D, H at lower priority. Gate: conform spec check clean, cert 3/3, every mutant killed, make test and route golden unchanged.
