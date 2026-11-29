---
name: reports
description: Specify, run and check ClassGo Reports (app H — /reports page, role-scoped catalog, 14 report builders, and report subscriptions CRUD) against disposable synthetic state.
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

# Reports

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route, role-scoping,
builder and subscription contract is in [CONTRACT.md](CONTRACT.md). The
standalone presentation module contract for the student weekly summary view lives
in [reports-weekly-summary](../reports-weekly-summary/SKILL.md).

## How to run this shapeware app

From this folder, run the `source`, `build` and `test` targets of `dag.md` with
`bashy dag -f dag.md <target>`. The build uses the containing checkout and
cached Go dependencies (or clones the reference commit when standalone). For
interactive use, run `serve`, issue launcher commands through `run` with
`ARGS`, and run `stop` when done. The launcher uses only disposable
configuration, synthetic fixture data and an e2efake process with a random
sandbox password.

## Known issues

- KI-1 [open] feature:subscriptions-ownership-update security finding, see manager
  retry: 0
  expires: 2027-02-28
- KI-2 [open] feature:subscriptions-role-gate security finding, see manager
  retry: 0
  expires: 2027-02-28
- KI-3 [open] feature:report-unknown-type GET /api/v1/reports/data with an unknown report type returns 403 Not authorized for this report instead of 400 Unknown report type because the role-catalog loop runs before the switch default -> treat 403 as unrecognized or unauthorized for the caller's role.
  retry: 1
  cause: proven by real run on the sandbox server and handler inspection.
  expires: 2027-02-28
- KI-4 [open] feature:report-biweekly-default-range GET /api/v1/reports/data?type=teacher-biweekly-summary with omitted from/to computes WeekRange (7 days) before the biweekly branch, so it returns 7 days instead of BiweeklyRange (14 days) -> pass explicit from and to query parameters for a 14-day biweekly report.
  retry: 1
  cause: proven by UTC default-range check and handler inspection.
  expires: 2027-02-28
- KI-5 [open] feature:subscriptions-validation POST /api/v1/reports/subscriptions with an invalid frequency or channel hits SQLite CHECK constraints and returns 500 instead of 400; DELETE with a nonexistent or non-owned id returns 200 {"ok":true} instead of 404; unsupported HTTP methods fall through with 200 empty body -> validate inputs before sending and verify state via GET.
  retry: 1
  cause: proven by real runs against SQLite constraints and handler switch.
  expires: 2027-02-28
- KI-6 [open] feature:subscriptions-empty-list GET /api/v1/reports/subscriptions returns JSON null instead of [] when the caller has no subscriptions -> treat null as an empty list.
  retry: 1
  cause: proven by real run with nil Go slice serialization.
  expires: 2027-02-28
- KI-7 [open] feature:audit-date-filter admin-audit-compliance and fraud flag counters call GetFlaggedAudits whose SQL WHERE clause returns all flagged rows across all dates regardless of from and to -> treat flagged_events and fraud flag counts as all-time flagged totals.
  retry: 1
  cause: proven by real run with a historical January flagged row appearing in a February query.
  expires: 2027-02-28

## Venue

- macOS on arm64, Go, bashy, Python 3 standard library HTTP client, HTML parser,
  CSV parser and SQLite client.
- The launcher connects to IPv4 loopback. The app itself binds a wildcard
  listener. On macOS the launcher applies a sandbox profile restricting
  inbound network connections to localhost. Serving currently requires this
  macOS profile. Other operating systems and a spec-to-source rebuild drill
  remain unmeasured.
