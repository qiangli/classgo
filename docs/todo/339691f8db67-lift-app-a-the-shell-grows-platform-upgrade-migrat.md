---
id: 339691f8db67
kind: doc
title: Lift app A, the Shell (grows platform-upgrade-migration; sessions, login, Outpost SSO, NoCache/RequireLAN, scheduler monitor), into shapeware
seq: 34
status: done
priority: p0
labels:
    - shapeware
created: 2026-11-28T18:29:57.530142Z
assignee: claude-opus5.5
sprint: 743
sprint_id: 38c32f41-d85b-587b-9d4b-e2b58a29633f
sprint_title: 'ClassGo: lift the remaining feature apps into shapeware'
closed: 2026-11-29T01:08:25.31272Z
closed_by: claude-opus5.5-s743
---

Lift only, per kb runbook shapeware-lift-app and the Go-backed variant (bashy sprint 742 M3): spec from real runs on a synthetic temp DB, no Go, template, route, config or schema change. Real bugs become known issues per shapeware-issue-to-spec. Scope: the 24 app A routes in docs/sub-apps.md and routes_shell.go (home, login/logout, account switcher, search, settings, preferences, version, admin login and frames, dashboard frame, static, scheduler monitor), plus shared sessions, Outpost SSO (incl. the cloud superadmin bar) and the NoCache and RequireLAN middleware. Grows the existing platform-upgrade-migration surface (the sprint 741 exception) instead of starting a parallel one. Needed for production. Order (owner 2026-11-28): G Data management first, then A Shell (both needed for production), then C, E, F, D, H at lower priority. Gate: conform spec check clean, cert 3/3, every mutant killed, make test and route golden unchanged.
