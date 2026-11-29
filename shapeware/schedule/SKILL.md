---
name: schedule
description: Specify and check ClassGo Classes & Schedule routes (admin schedule views, dashboard classes, rooms, enrollment, and teacher schedule CRUD) on synthetic state.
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

# Classes & Schedule

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route and state
contract is in [CONTRACT.md](CONTRACT.md). The four staff time-off routes of
app E live in [schedule-timeoff](../schedule-timeoff/SKILL.md).

## How to run this shapeware app

This folder specifies the `schedule` surface of
`https://github.com/qiangli/classgo.git` (the 11 non-time-off routes of app E in
`docs/sub-apps.md`). Its implementation sits outside this folder: the
containing repository, or a checkout at `metadata.reference-commit` when this
folder stands alone. Build and test targets change or build from a work copy of
that repository, never this folder.

From this folder, run the `source`, `build` and `test` targets of `dag.md` with
`bashy dag -f dag.md <target>`. For interactive use, run `serve`, issue a
launcher command through `run` with `ARGS`, and run `stop` when done. Use a
fresh `TMPDIR` for a new fixture. The launcher uses only disposable
configuration, fixture data and an `e2efake` process with a random sandbox
password.

## Known issues

- KI-1 [open] feature:enroll-gate security finding, see manager
  retry: 0
  cause: proven
  expires: 2027-02-28
  todo: none
- KI-2 [open] feature:schedule-conflicts `/api/v1/schedule/conflicts` returns conflict records in non-deterministic date order across identical requests because `DetectConflicts` iterates a Go map keyed by `date_str` -> sort conflict results deterministically by `date_str`, `type` and `schedule_id` before comparing; never assert raw array order
  retry: 1
  cause: proven (`internal/scheduling/conflicts.go` iterates `byDate` map without sorting keys)
  expires: 2027-02-28
  todo: none

## Venue

- macOS 26.5.1 on arm64, Go 1.26.1, bashy 5.3.0(1)-bashy-dev (345f01d).
- Python 3.15.2 standard library HTTP client, CSV parser and SQLite client.
- The launcher connects to IPv4 loopback. The app itself binds a wildcard
  listener. On macOS the launcher applies a sandbox profile restricting
  inbound network connections to localhost. Serving currently requires this
  macOS profile. Other operating systems and a spec-to-source rebuild drill
  remain unmeasured.

## Reference operation

Not required of other implementations; this is how this build is operated.

- `source` resolves the containing checkout (or clones `metadata.reference-commit`
  into `.shapeware/src` when standalone) and records it in `.shapeware/impl`.
- `build` compiles `classgo-schedule` with `-tags e2efake`, compiles `test-root`
  and `test-scheduling`, and writes the `cg-schedule` wrapper into
  `.shapeware/bin/`.
- `serve` copies `data/csv.example`, appends `scripts/seed/rooms.csv`, replaces
  test emails with random per-run `@<hex>.invalid` addresses, starts the app in
  `sandbox-exec`, applies `scripts/seed/state.sql` and a synthetic `timeoff`
  row for `T01` on the current UTC Monday, and logs in `owner` (via
  `/admin/api/login`) and `student-lan` (via `/api/login` `setup`).
