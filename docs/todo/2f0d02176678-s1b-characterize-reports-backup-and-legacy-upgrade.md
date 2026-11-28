---
id: 2f0d02176678
kind: test
title: S1b Characterize reports, backup and legacy upgrade in Go tests
seq: 8
status: done
priority: p0
created: 2026-11-27T23:48:13.559791Z
assignee: agy-gemini4-carbon
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:14:29.281754Z
closed_by: claude-opus5.5-s733
---

Part of the S1 baseline (split from S1 by the manager, 2026-11-27). Test-only: no production code changes.

Add Go characterization tests that pin CURRENT behavior, using synthetic data only:
- internal/reports: every builder in the catalog against a synthetic attendance/tracker fixture; JSON shape golden files under testdata/; role scoping (a parent cannot read another family's child; a teacher sees only their own students; a student sees only themselves).
- internal/backup: backup -> wipe -> backup.Restore -> compare row counts and contents.
- Legacy install: generate in code an old-schema classgo.db and a minimal legacy Memos credential DB under a temp dir (internal/database/testdata/ helpers, no binary blobs), then exercise MigrateDB and MigrateUsersFromMemos: idempotent, Memos DB untouched, users imported once.

Acceptance: `go test -count=1 ./internal/...` passes; `make tidy` leaves no diff; no file outside *_test.go and testdata/ changes. If a behavior looks like a bug, pin it as-is and list it in the submission, do not fix it.
