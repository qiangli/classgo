---
id: 1b9039958e04
kind: test
title: Triage 25 credentialed browser tests that already fail on main
seq: 14
status: todo
priority: p2
created: 2026-11-28T01:24:55.057978Z
---

Measured by the sprint 733 manager (docs/baseline/sprint-733.md, 'Credentialed browser comparison'): on main 56b8cd0, with admin credentials, 632 pass and 25 fail. The failures cluster in mobile PIN flows, checkout with sign-off (the sign-off submit button stays disabled), PIN changes mid-session, admin PIN, home-page edit mode, and the schedule edit modal pickers. mobile-checkout 'checkout after check-in succeeds' is flaky. First decide per cluster: product bug, test drift, or venue (for example, the e2e build does not produce static/css/tailwind.css).
