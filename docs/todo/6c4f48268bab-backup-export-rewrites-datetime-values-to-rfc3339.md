---
id: 6c4f48268bab
kind: bug
title: Backup export rewrites DATETIME values to RFC3339 with Z
seq: 26
status: todo
priority: p2
labels:
    - backup
created: 2026-11-28T10:52:59.175795Z
---

Found 2026-11-28 by the sprint 741 B1 shaped fix: in a legacy-shaped backup round trip, a DATETIME stored as '2025-09-01 09:00:00' comes back as '2025-09-01T09:00:00Z'. The export writes the driver's parsed time in RFC3339 with a Z suffix (the same misleading Z that models.ParseTimestamp strips, see AGENTS.md). Predates B1. The data-backup-restore contract's 'changed' check reads both sides through the same driver, so it does not see it. Fix in export (write the stored text form), then add a contract assertion comparing raw text.
