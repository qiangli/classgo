---
name: data
description: Specify and check ClassGo Data management exports, imports, record restore, purge and spreadsheet indexing on synthetic state.
compatibility: bashy, Git, Go, Python 3.10 or later, macOS sandbox-exec on the measured venue.
metadata:
  type: shapeware
  shapeware: "0.1"
  version: "0.1.0"
  implementation: "https://github.com/qiangli/classgo.git"
  reference-commit: "81f7d23240773fc4687e0e90551b9802b574a75e"
  regression: "go test -count=1 ./internal/... ."
  check-tests: "bashy dag -f dag.md test"
---

# Data management

Type: shapeware (v0.1)

The feature list is in [features.yaml](features.yaml). The route and state
contract is in [CONTRACT.md](CONTRACT.md). The backup ZIP engine contract lives
in [data-backup-restore](../data-backup-restore/SKILL.md).

## How to run this shapeware app

From this folder, run the source, build and test targets of dag.md with
bashy dag -f dag.md <target>. The build uses the containing checkout and
cached dependencies. A standalone copy accepts IMPL pointing to a local
checkout. For interactive use, run serve, issue a launcher command through
run with ARGS, and run stop when done. Use a fresh TMPDIR for a new fixture.
The launcher uses only disposable configuration, fixture data and an e2efake
process with a random sandbox password.

## Known issues

- KI-1 [open] feature:watcher an in-place edit under data/csv does not reach the file watcher. A qualifying event in the parent data directory triggers the nested CSV reimport. The contract records the bounded wait and subsequent visible export.
  retry: 1
  cause: proven by synthetic edit and parent event, and by the watcher registration.
- KI-2 [open] feature:data-import executing an entity CSV clears the four entity indexes absent from the upload, although the import UI describes replacement for the listed types. The contract records both the room replacement and the emptied indexes.
  retry: 1
  cause: proven by post-import SQLite queries. An absent entity slice is passed to an importer that interprets it as an empty replacement.
- KI-3 [fixed] feature:destructive-gate the destructive routes were not LAN-only -> fixed: restore, purge preview, purge and bulk purge answer 404 to every cloud-tunnel request, whatever the session (D-033, D-034); on the LAN the owner's superadmin session works as before
  retry: 0
  cause: proven (the superadmin API gate did not check the request origin; it now answers 404 when IsCloudRequest is true)
  fixed-by: destructive-lan-only
- KI-4 [open] feature:export-workbook the exported XLSX has an empty Sheet1 first and the upload checks that sheet for data, so uploading the exported file returns 400 File has no data rows.
  retry: 1
  cause: proven by downloading and uploading the workbook in the sandbox.

## Venue

- macOS 26.5.1 on arm64, Go 1.26.1, bashy 5.3.0(1)-bashy-dev (345f01d).
- Python 3.15.2 standard library HTTP client, CSV parser, SQLite client, ZIP
  reader and XML parser. ZIP and XLSX assertions unzip and inspect actual
  downloads, comparing headers and data-row counts.
- The launcher connects to IPv4 loopback. The app itself binds a wildcard
  listener. On macOS the launcher applies a sandbox profile restricting
  inbound network connections to localhost. Serving currently requires this
  macOS profile. Other operating systems and a spec-to-source rebuild drill
  remain unmeasured.
