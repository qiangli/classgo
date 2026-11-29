---
name: tasks
description: Specify, run and check ClassGo's Tasks (tracker) surface (personal and student task items, task completion and undo, dashboard task views, personal library templates, bulk assignment, center library items, superadmin center deletion, field criteria values, tracker responses, admin task overrides, user-task fan-out, and cached progress summaries) on disposable synthetic state.
compatibility: bashy, Git, Go, Python 3.10 or later, macOS sandbox-exec on the measured venue.
metadata:
  type: shapeware
  shapeware: "0.1"
  version: "0.1.0"
  implementation: "https://github.com/qiangli/classgo.git"
  reference-commit: "d9d5bb16d83583ae8ec0495fe8c98fb959222207"
  candidate-files: "internal/handlers/tracker.go internal/handlers/dashboard.go internal/database/tracker.go tracker_test.go tracker_override_test.go lan_only_test.go internal/database/due_recurrence_test.go"
  build-outputs: "bin dist classgo.db tailwindcss static/css/tailwind.css e2e/node_modules e2e/test-results e2e/playwright-report test-results"
  regression: "go test -count=1 ./internal/... ."
  check-tests: "bashy dag -f dag.md test"
---

# Tasks (tracker)

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route and state
contract is in [CONTRACT.md](CONTRACT.md). Checkout sign-off routes
(`/api/tracker/due`, `/api/tracker/respond`, `/api/tracker/late-signoff`) belong
to [checkin](../checkin/SKILL.md), and profile-save task auto-assignment
(`AutoAssignProfileTasks`) belongs to People & Profiles (`shapeware/people/`).

## How to run this shapeware app

This folder specifies the `tasks` surface (app D in `docs/sub-apps.md`, 15
routes in `internal/handlers/routes_tasks.go`) of
`https://github.com/qiangli/classgo.git` at reference commit
`d9d5bb16d83583ae8ec0495fe8c98fb959222207`. Its implementation is outside this
folder: the containing checkout, or a standalone clone resolved by `source`.
Build work changes a work copy of the implementation, never this folder.

From this folder, run the `source`, `build` and `test` targets of `dag.md` with
`bashy dag -f dag.md <target>`. A standalone copy accepts `IMPL` pointing to a
local checkout or clones the reference commit. For interactive inspection, run
`serve`, issue a launcher command through `run` with `ARGS`, and run `stop`
when done. Use a fresh `TMPDIR` for a clean fixture. The launcher uses only
disposable configuration, synthetic fixture data and an `e2efake` sandbox build
with a random per-run admin password; never deploy the `e2efake` binary.

## Known issues

- KI-1 [open] feature:dashboard-all-tasks security finding, see manager
  retry: 0
  cause: proven (run 2026-11-28; the details are with the manager)
  expires: 2027-02-28
  todo: 28017f00
- KI-2 [open] feature:dashboard-progress security finding, see manager
  retry: 0
  cause: proven (run 2026-11-28; the details are with the manager)
  expires: 2027-02-28
  todo: 28017f00
- KI-3 [open] feature:bulk-assign security finding, see manager
  retry: 0
  cause: proven (run 2026-11-28; the details are with the manager)
  expires: 2027-02-28
  todo: 28017f00
- KI-4 [open] feature:assign-library-item security finding, see manager
  retry: 0
  cause: proven (run 2026-11-28; the details are with the manager)
  expires: 2027-02-28
  todo: 28017f00
- KI-5 [open] feature:center-items security finding, see manager
  retry: 0
  cause: proven (run 2026-11-28; the details are with the manager)
  expires: 2027-02-28
  todo: 28017f00
- KI-6 [open] feature:center-items POST /api/v1/tracker/items answers 500 Database error for a negative id instead of 400 Invalid id, and answers 200 {"id":ID,"ok":true} while writing nothing when given a positive id that matches no live center item -> check GET /api/v1/tracker/items before updating by id, and omit id (or send 0) to insert a new item.
  retry: 1
  cause: proven by synthetic sandbox requests (T-057, T-058, T-059): SaveTaskItem returns ErrInvalidItemID on negative ids which HandleTrackerItems maps to 500, and SaveTaskItem ignores RowsAffected on UPDATE.
  forbidden: editing task_items rows by hand in SQLite
  expires: 2027-02-28
  todo: none
- KI-7 [open] feature:task-override POST /api/v1/tracker/override answers 500 when task_id matches no row or names an item with no assigned student (a center item or unassigned library template) instead of 404 Item not found and 400 Item is not assigned to a student -> verify the target is a live student-assigned personal item before calling override.
  retry: 1
  cause: proven by synthetic sandbox requests (T-142, T-143): AdminSetTaskStatus scans nullable student_id directly into a Go string and returns lookup/unassigned errors that HandleAdminTaskOverride writes as 500.
  forbidden: inserting placeholder student_id values on center items
  expires: 2027-02-28
  todo: none
- KI-8 [open] feature:admin-progress-summary GET /api/v1/admin/progress-summary includes inactive students (S011 Karen Davis, S012 Leo Martinez, active=no) because GetAllActiveStudentIDs filters deleted = 0 without active = 1 -> cross-check active roster status when reading the summary until filtered.
  retry: 1
  cause: proven by synthetic sandbox request (T-048) and GetAllActiveStudentIDs query inspection.
  forbidden: deleting inactive students solely to hide them from progress summaries
  expires: 2027-02-28
  todo: none

## Venue

- macOS on arm64, Go 1.26.1, bashy 5.3.0(1)-bashy-dev (345f01d), Python 3
  standard library HTTP and SQLite clients.
- The launcher connects only to `127.0.0.1` on an OS-assigned ephemeral port.
  On macOS the launcher runs the server under `sandbox-exec` restricting inbound
  TCP connections to `localhost`. Other operating systems and a spec-to-source
  rebuild drill remain unmeasured.

## Reference operation

Not required of other implementations; this describes how the reference build is
driven:

- `build` compiles ClassGo with `-tags e2efake` into `.shapeware/bin/classgo-tasks`,
  precompiles the `.` and `./internal/database` test binaries, and writes the
  `cg-tasks` wrapper around `scripts/launcher.py`.
- On first `serve`, `cg-tasks` creates a private temp state folder (`0700`) with
  disposable CSV copies, synthetic `@<hex>.invalid` addresses, a temporary
  `config.json` with Outpost SSO enabled on a random per-state secret, and
  `scripts/seed/state.sql`. LAN roster accounts authenticate lazily via
  `/api/login` (`setup` on first boot, `login` after restart), and the sandbox
  owner authenticates via `/admin/api/login` using `CLASSGO_E2E_FAKE_ADMIN_PASS`.
