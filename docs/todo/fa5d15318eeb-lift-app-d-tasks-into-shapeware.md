---
id: fa5d15318eeb
kind: doc
title: Lift app D, Tasks, into shapeware
seq: 22
status: done
priority: p0
labels:
    - shapeware
created: 2026-11-28T06:50:59.344192Z
weave: 36
assignee: agy-gemini4-carbon
sprint: 743
sprint_id: 38c32f41-d85b-587b-9d4b-e2b58a29633f
sprint_title: 'ClassGo: lift the remaining feature apps into shapeware'
closed: 2026-11-29T04:45:17.143875Z
resolution: fixed
closed_by: agy-gemini4-carbon-j
---

Lift only, per kb runbook shapeware-lift-app and the Go-backed variant (bashy sprint 742 M3): spec from real runs on a synthetic temp DB, no Go, template, route, config or schema change. Real bugs become known issues per shapeware-issue-to-spec. Order (owner 2026-11-28): G Data management first, then A Shell (both needed for production), then C, E, F, D, H at lower priority. Gate: conform spec check clean, cert 3/3, every mutant killed, make test and route golden unchanged.
