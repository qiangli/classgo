---
id: a0ea377f7484
kind: task
title: S6 Prepare the separately approved private upgrade rehearsal
seq: 7
status: done
priority: p3
created: 2026-11-26T20:47:01.396015Z
assignee: claude-opus5.5-s733
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:01:15.049779Z
closed_by: claude-opus5.5-s733
---

Record deferral or get separate approval before opening the private deployment or using its backup. If approved, rehearse on an isolated copy inside the private environment using its normal deployment workflow. Verify login, historical attendance and signoff, report results, scheduled jobs, and rollback to the previous binary. Keep evidence containing deployment data private.

Acceptance if approved: retain the first reviewed public-to-private merge as the upstream baseline for later shared features. Deployment-specific shapes stay private and are re-verified after upstream changes. This story does not authorize a rollout or any push from private to public.
