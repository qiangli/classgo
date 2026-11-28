---
id: 00f3e2538aeb
kind: task
title: S0 Review the ClassGo partition and shaping plan
seq: 1
status: done
priority: p0
created: 2026-11-26T20:47:00.065647Z
assignee: claude-opus5.5-s733
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-27T23:48:54.378528Z
closed_by: claude-opus5.5-s733
---

This sprint starts in planning. An independent reviewer should validate the partition boundaries, the shared report presentation, the existing Bashy Account member / Owner / Contractor (AOC) flow, and isolation for an optional AWS demo. Record feedback and the owner's explicit implementation approval before starting S1–S4. Creating or reviewing these stories does not authorize coding, AWS provisioning, or private deployment work.

The public deliverable is usable by any Bashy user. Keep one Go binary, one SQLite database, and the existing session and deployment model. ClassGo is in production: the partition is a lift with minimal change. Re-analysed 2026-11-27 at the owner's request, the partition is eight feature apps instead of four sub-apps: Shell (shared), Check-in (students + staff), Attendance records, Tasks, Classes & Schedule, People & Profiles, Data management, and Reports. Check-in and Attendance records each stay one app, with different features per user type. Preserve existing URLs, responses, config, data, and authorization. Use generic public examples and synthetic fixtures. Keep deployment-specific wishes and shapes in the owner's Bashy environment or private repository and keep credentials outside Git.

Dependency order: S0 review, S1 baseline, S2 partition, S3 report contract and preview, S4 local AOC proof. S5 describes the separately authorized AWS venue. S6 describes the separately authorized private upgrade rehearsal. Record approval or deferral for those last two without making either a prerequisite for local public use.

The start gate on sprint 732 is met (732 done, 2026-11-27). Review, partition, and plan: docs/sprint-733-master-execution-plan.md.
