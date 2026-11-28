---
id: 59dea9db1656
kind: bug
title: Report pages show 'undefined' for the date range
seq: 12
status: done
priority: p2
created: 2026-11-28T00:24:30.432762Z
assignee: claude-opus5.5-s741
sprint: 741
sprint_id: 258af253-76e9-5a18-bd74-b9c1d294671e
sprint_title: 'ClassGo: fix production bugs pinned by the sprint 733 characterization tests'
closed: 2026-11-28T13:53:17.34768Z
closed_by: claude-opus5.5-s741
---

Found during the sprint 733 S3 review. reports.DateRange (internal/reports/reports.go) has no json tags, so the API sends date_range as {"From","To"}, while templates/reports.html (and, after the S3 lift, static/js/reports-weekly-summary.js) read range.from/range.to. Every report that carries date_range therefore prints 'undefined' in the line above the cards. Pinned by the S1b report goldens (keys From/To). Fix options: add json:"from"/json:"to" tags (changes the API shape; update goldens and the scheduled report files), or read From/To in the page. This is the natural first AOC wish for the Reports app ('show the date range above the totals').
