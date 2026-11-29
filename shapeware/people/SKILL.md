---
name: people
description: Specify and check ClassGo People & Profiles (user profiles, F-to-D tracker auto-assignment, dashboard roster, admin directory, admin profile, password reset and entity CRUD) on synthetic state.
compatibility: bashy, Git, Go, Python 3.10 or later, macOS sandbox-exec on the measured venue.
metadata:
  type: shapeware
  shapeware: "0.1"
  version: "0.1.0"
  implementation: "https://github.com/qiangli/classgo.git"
  reference-commit: "d9d5bb16d83583ae8ec0495fe8c98fb959222207"
  regression: "go test -count=1 ./internal/... ."
  check-tests: "bashy dag -f dag.md test"
---

# People & Profiles

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route, access-gate,
auto-assignment and entity CRUD contract is in [CONTRACT.md](CONTRACT.md).
Restore and purge routes belong to [data](../data/SKILL.md); people search
endpoints belong to [shell-frame](../shell-frame/SKILL.md).

## How to run this shapeware app

From this folder, run the source, build and test targets of dag.md with
bashy dag -f dag.md <target>. The build uses the containing checkout and
cached Go dependencies, or clones the reference commit when this folder stands
alone (or uses IMPL pointing to a local checkout). For interactive use, run
serve, issue a launcher command through run with ARGS, and run stop when done.
Use a fresh TMPDIR for a new fixture. The launcher uses only disposable
configuration, synthetic fixture data and an e2efake process with a random
per-run sandbox password.

## Known issues

- KI-1 [open] feature:user-profile security finding, see manager
  retry: 0
  cause: proven
- KI-2 [open] feature:my-students GET /api/dashboard/my-students filters students by active = 1 without checking deleted = 0, so a soft-deleted student whose active flag remains 1 still appears in a teacher's roster (P-117); teacher student order is also non-deterministic because GetTeacherStudentIDs iterates a Go map.
  retry: 1
  cause: proven by soft-deleting S004 and querying /api/dashboard/my-students as T02 in the sandbox.
- KI-3 [open] feature:user-profile POST /api/v1/user/profile writes all 16 student columns from the request payload via updateStudentFields, so a partial student object overwrites omitted fields with empty strings (P-058, P-059).
  retry: 1
  cause: proven by posting a partial student object for S017 and inspecting the SQLite row.

## Venue

- macOS 26.5.1 on arm64, Go 1.26.1, bashy 5.3.0(1)-bashy-dev (345f01d).
- Python 3.15.2 standard library HTTP client, CSV parser, HTML parser and
  SQLite client.
- The launcher connects to IPv4 loopback. The app binds a wildcard listener;
  on macOS the launcher applies a sandbox-exec profile restricting inbound
  network connections to localhost. Serving currently requires this macOS
  profile. Other operating systems and a spec-to-source rebuild drill remain
  unmeasured.
