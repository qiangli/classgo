---
id: 2c6c78e92e08
kind: chore
title: reports-weekly-summary AOC scenario still expects the pre-B3 'undefined' date line
seq: 32
status: todo
priority: p3
labels:
    - shapeware
created: 2026-11-28T16:14:43.001379Z
---

checks/aoc/sandbox.py (lines ~390 and ~641) asserts the shared page shows 'undefined' before the starter wish, which B3 (owner-approved, sprint 741) fixed; the AOC scenario therefore cannot run as-is on today's tree. checks/aoc/README.md now notes it was written against the pre-B3 baseline. Update the scenario to a wish that still has a visible result (for example a new label or card) and re-run it in the offline container.
