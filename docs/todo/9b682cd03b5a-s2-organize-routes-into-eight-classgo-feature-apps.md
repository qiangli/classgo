---
id: 9b682cd03b5a
kind: refactor
title: S2 Organize routes into eight ClassGo feature apps
seq: 3
status: done
priority: p1
created: 2026-11-26T20:47:00.485081Z
assignee: codex-gpt6.2-sol
sprint: 733
sprint_id: 3c30ec91-67f6-5b4d-822d-32181b401eba
sprint_title: ClassGo sub-apps and Bashy shaping pilot
closed: 2026-11-28T00:17:39.519125Z
closed_by: claude-opus5.5-s733
---

Group the existing route registrations and the matching UI ownership in one Go deployment, by feature (re-scoped 2026-11-27 from four sub-apps). Each app gets its own route file; every registration moves verbatim with its wrappers.

- Shell (shared): home and navigation, login, account switching, Outpost authentication, preferences, shared lookups, the admin and dashboard frames, and the scheduler monitor.
- Check-in: mobile and kiosk attendance for students and staff, PINs, PIN and audit admin, and checkout sign-off. One app; features differ by user type.
- Attendance records: admin attendee lists, metrics, and corrections. One app; features differ by user type.
- Tasks: the tracker library, assignments, completion, progress, and admin overrides.
- Classes & Schedule: classes, enrollment, teacher schedules, rooms, conflicts, and staff time off.
- People & Profiles: roster directory, profiles, data CRUD, and password reset.
- Data management: import/export, backup/restore, and purge.
- Reports: the catalog, role-scoped views, subscriptions, and scheduled reports.

The route-by-route table and the per-user features are in docs/sprint-733-master-execution-plan.md, to be published as docs/sub-apps.md.

Acceptance: existing paths, response shapes, middleware, templates, config, and schema are preserved. Maintain the atomic checkout and tracker sign-off transaction, profile-triggered task assignment, and the single scheduler. Repeat S1 and compare results; the route golden, including each route's owning app, must be identical. Keep security fixes and product behavior changes outside the partition diff.

Manager's gate (2026-11-27): the S1 golden e2e/golden/route-matrix.json is merged. Add an in-process Go test (no port) that builds the mux with the real RegisterRoutes, replays every golden entry for both venues (anonymous LAN, and anonymous with X-Forwarded-Prefix) through httptest, and asserts status, Location, Cache-Control and content type equal the golden; it also asserts each route is registered by the file of its golden app (A-H) and that the route set equals the golden set. Replace the hand-copied tables in lan_only_test.go and logout_cloud_test.go with RegisterRoutes. Run the S1 route-matrix Playwright spec once at the end while holding the port 9090 claim; it must pass unchanged. The golden file must not change. The optional handler file split (step 5) is skipped in this sprint.

claude-opus5.5-s733 rejected story 9b682cd0: Review round 1 (muse-ember, VERDICT APPROVE with findings). Fix in one new commit: F2 add explicit json tags (lan, forwarded, cacheControl, contentType, status, location, route, app) to the golden structs in route_matrix_test.go; F3 docs/sub-apps.md row G: restore/purge are superadmin-only (RequireSuperAdminAPI) and barred over the cloud by the SSO superadmin rule, NOT RequireLAN-gated - reword. F1 (scheduler RegisterRoutes signature widening) accepted as-is. No other changes; golden unchanged.

Rework round 1 (2026-11-27). The partition commit 8a6c1fe is already merged on sprint-733 (998c3a2); start from that tip and make ONE small commit: (F2) add explicit json struct tags (route, app, lan, forwarded, status, location, cacheControl, contentType) to the golden structs in route_matrix_test.go; (F3) docs/sub-apps.md row G: restore and purge are superadmin-only (RequireSuperAdminAPI) and barred over the cloud by the SSO superadmin rule; they are not RequireLAN-gated, so reword. No other changes; the golden must not change.
