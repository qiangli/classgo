---
name: attendance
description: Specify and check ClassGo Attendance records endpoints for attendee listing, metrics and attendance editing on synthetic state.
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

# Attendance records

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route and state
contract is in [CONTRACT.md](CONTRACT.md). Front-desk check-in and checkout are
specified in [checkin](../checkin/SKILL.md). Role-scoped attendance reports for
students, parents and teachers are specified in [reports](../reports/SKILL.md).

## How to run this shapeware app

From this folder, run the lifecycle targets of dag.md with
`bashy dag -f dag.md <target>`. The build uses the containing checkout and
cached dependencies. A standalone copy accepts IMPL pointing to a local
checkout at reference commit `d9d5bb16d83583ae8ec0495fe8c98fb959222207`.
For interactive use, run serve, issue launcher commands through
run with ARGS, and run stop when done. The launcher operates only against
disposable synthetic state and an e2efake sandbox process with a per-run
generated admin password.

## Known issues

None observed during characterization of the Attendance records surface.

## Venue

- macOS 26.5.1 on arm64, Go 1.26.1, bashy 5.3.0(1)-bashy-dev.
- Python 3 standard library HTTP client, CSV parser, and SQLite client.
- The launcher connects to IPv4 loopback. On macOS the launcher applies a
  sandbox profile restricting inbound network connections to localhost.
  Other operating systems and a spec-to-source rebuild drill remain unmeasured.
