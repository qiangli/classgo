---
id: 0ce84155bbe9
kind: task
title: S5 Prepare the optional AWS satellite test and demo
seq: 6
status: done
priority: p3
created: 2026-11-26T20:47:01.185379Z
assignee: claude-opus5.5-s733
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:01:13.762029Z
closed_by: claude-opus5.5-s733
---

After S4, record either explicit deferral of AWS or approval for the AWS account, region, budget, and teardown date before provisioning. If approved, use one dedicated disposable Linux EC2 test satellite for the live AOC check and scheduled demos. Use synthetic fixtures, dedicated test identities, invite-only demo access, and demo pairing material. Serve through the test Outpost mount and keep the ClassGo listener off public ingress.

Acceptance if approved: repeat the AOC browser scenario, show reset to the approved revision and fixture data between sessions, retain sanitized evidence, and tear down associated resources after the approved window. AWS is optional for public users and has no production or private-data dependencies.
