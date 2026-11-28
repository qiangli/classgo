---
id: 4de078bedc5d
kind: test
title: S1 Capture the existing behavior before moving routes
seq: 2
status: done
priority: p0
created: 2026-11-26T20:47:00.270871Z
assignee: codex-gpt6.2-sol
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:02:48.508055Z
closed_by: claude-opus5.5-s733
---

After S0 approval, record the public baseline revision and run Go and browser checks with synthetic data. Cover local student and teacher attendance, PIN and checkout signoff, profile task assignment, schedule and enrollment, role-scoped reports, Outpost login and logout, deep links, and backup and restore. Record failures, skips, and fixture or venue limitations explicitly.

Acceptance: a repeatable baseline and evidence for comparing the same behavior after partitioning. Use a synthetic legacy-install fixture for upgrade tests. Leave production data and credentials out of the public test setup.

Scope of this story after the 2026-11-27 split (Go characterization moved to S1b and S1c):
1. docs/baseline/sprint-733.md: baseline revision, Go and Playwright versions, the config keys the e2e server reads (key names only).
2. Route wiring golden: e2e/tests/route-matrix.spec.ts probes every registered route (101: 96 in main.go + 5 from scheduler.RegisterRoutes) as (a) anonymous LAN and (b) anonymous with an X-Forwarded-Prefix header. Record status, Location, Cache-Control, content type, and the owning app A-H from the partition table in docs/sprint-733-master-execution-plan.md into a committed golden JSON (e2e/golden/route-matrix.json). The spec fails on any difference from the golden; an env var regenerates it. Document that anonymous probes cannot tell RequireAdminAPI from RequireSuperAdminAPI.
3. Run `make test` and `make test-e2e` WITHOUT admin credentials; record pass/skip/fail counts and every venue limitation in the baseline doc. The manager runs the credentialed browser pass separately.
Only test, e2e and docs files change.
