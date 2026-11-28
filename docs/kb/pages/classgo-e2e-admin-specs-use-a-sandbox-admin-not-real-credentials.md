---
id: 01a2235c-ea7b-7249-b0c7-1ad424c6fa6f
seq: 1
form: page
type: gotcha
title: ClassGo e2e admin specs use a sandbox admin, not real credentials
description: 'When running ClassGo Playwright admin specs: with no CLASSGO_TEST_ADMIN_* set, e2e/global-setup builds bin/classgo-e2e with -tags e2efake and logs in as the process owner with a random per-run password (internal/auth/fake_e2e.go). Do not ask the owner for real credentials. An e2efake binary refuses to start without CLASSGO_E2E_FAKE_ADMIN_PASS. CLASSGO_E2E_FAKE_ADMIN=0 restores the old skip. Baseline on main d627ece: 634 pass / 24 fail; mobile-checkout ''checkout after check-in succeeds'' is flaky.'
status: validated
evidence: 'sprint 741 gate 2026-11-28: full suite with the sandbox admin on sprint-741 and origin/main+sandbox, 634/24 both; story b7552ac3 accepted'
source:
    tool: claude-opus5.5-s741
created: "2026-11-28T18:13:41Z"
updated: "2026-11-28T18:13:48Z"
---
