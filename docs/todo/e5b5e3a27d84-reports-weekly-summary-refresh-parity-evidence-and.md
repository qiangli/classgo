---
id: e5b5e3a27d84
kind: chore
title: 'reports-weekly-summary: refresh parity, evidence and READMEs after B3; install the 6a grader'
seq: 30
status: todo
priority: p3
labels:
    - shapeware
created: 2026-11-28T13:53:27.436619Z
---

After the owner-approved B3 fix (sprint-741 10f95f2). (1) preview/parity.mjs and dag.md: parity should allow the leading date line to differ and check it equals From, or 'From to To', for every payload with date_range (strip that div on both sides, compare the date text separately); currently 9/28 identical by design. (2) Refresh evidence/ (cert.json, mutate.log, parity.log) and the stale README.md, checks/aoc/README.md and evidence/README.md that still describe 'undefined' and KI-3 as open. (3) Replace checks/candidate.bsh with the 6a/4.3b grader (bashy examples/shapeware/lifted-surface, --spec-change, fail-fast) with metadata.candidate-files static/js/reports-weekly-summary.js, so the next change is graded by machine. These are protected-file changes: an owner-approved spec maintenance change. Owner question kept: should the parent-child-activity report show a date line (today its renderer resets the markup).
