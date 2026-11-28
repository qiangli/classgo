# Student weekly summary contract (`CONTRACT.md`)

Behaviour of the read-only student weekly summary view of ClassGo's Reports app (report type `student-weekly-summary`, "My Weekly Summary"), and of the standalone preview that shows that view on synthetic fixtures. Spec v0.1 (2026-11-27), lifted from the running app.

The contract covers presentation only: how a report object becomes the view. Building that object (the queries), who may ask for it (role checks), subscriptions and scheduled jobs stay in ClassGo's Go code and are outside this contract. Nothing here reads a ClassGo database, session, configuration or credential.

## How assertions are judged

- Commands run from this folder, so `examples/` paths are relative to it. `weekly-summary` is the launcher the lifecycle's `build` step writes.
- **State model: ordered assertions against one preview server and one state directory.** A run starts with a fresh HOME and no server. W-12 starts the server, W-29 stops it, W-32 starts it again and W-34 stops it. Assertions W-01 to W-09 and W-35 need no server.
- `{PORT}` binds on first match and applies in later steps. The judge rewrites loopback addresses to `localhost` before comparing. In plain text, `...` matches any text.
- `--json` outputs are compared structurally. An object without `"...": "..."` is **closed**: exactly the keys shown.
- Plain text is compared exactly where a console block gives it. Standard output and standard error are judged together.

## The view

The input is one report object: the JSON object ClassGo's Go builder returns for this report type (`StudentWeeklyReport` in `internal/reports`). The builder always sends all ten keys, and its `date_range` has the keys `From` and `To`, capitalised:

| Key | Value | Shown |
|---|---|---|
| `date_range` | object with `From` and `To`, each a `YYYY-MM-DD` string | the date line |
| `total_hours` | number | card "Total Hours" |
| `days_attended` | number | card "Days Attended" |
| `tasks_completed` | number | card "Tasks Done" |
| `tasks_total` | number | card "Tasks Total" |
| `completion_pct` | number | card "Completion %" |
| `late_count` | number | card "Late" |
| `streak` | number | card "Streak" |
| `student_id`, `student_name` | string | never shown |

`examples/week.json` is such a payload: it is the builder's own golden output on synthetic data. `examples/single-day.json` has the same shape. The other fixtures are not builder payloads; each pins what the view does with an object the builder does not send today (see "Fixtures").

Rules:

1. **The date line comes first, and for every builder payload it shows the dates** (W-01, W-03). The view reads the keys `From` and `To` of `date_range`, the keys the builder sends. When they differ, the line is `From`, the word `to`, then `To` (W-01); when they are equal, the line is that one date (W-03). The line appears whenever `date_range` is present; without `date_range` there is no date line (W-05). Before this was fixed the view read only `from` and `to`, so the line was the word `undefined` for every builder payload (known issue KI-3 in `SKILL.md`, now fixed).
2. **With lowercase keys the date line shows the dates.** When `date_range` carries `from` and `to` and not `From` and `To`, the view falls back to the lowercase keys: when they differ, the line is `from`, the word `to`, then `to` (W-35). The builder does not send these keys; the rule keeps the view's older reading working.
3. **The cards are the seven rows of the table, in that order, and nothing else.** Each card shows its value, then its label. This table is the whole set: a key that is not in it is never shown, whatever its name or value (W-01 carries `student_id` and `student_name`).
4. **A card is shown when its key is present and its value is not `null`.** Zero is a value and is shown. Boundary pair, both in `examples/sparse.json` (W-04): `late_count` is `null` and `tasks_total` is absent, so neither card appears, while the cards whose value is `0` do appear.
5. **Numbers.** A whole number prints as it is (`4`, `100`, `0`). Any other number prints with exactly one decimal, rounded: `7.5` is `7.5` (W-01), `66.66666666666667` is `66.7` and `2.04` is `2.0` (W-03).
6. **Nothing to show.** With no date line and no card, the view is the single line `No data for selected period` (W-05).
7. **Markup and styling are implementation freedoms.** What is judged is the visible text, defined under "Commands". The reference keeps the markup of the page as it was before the lift, except the text of the date line, which the fix of KI-3 changed; the lifecycle's `parity` step checks that, and it is not part of this contract.

## Fixtures

All fixtures are synthetic.

| File | Builder payload | What it pins |
|---|---|---|
| `examples/week.json` | yes: the builder's golden output | the worked example (W-01, W-02) |
| `examples/single-day.json` | yes, in shape | one-decimal rounding; the date line is one date when `From` equals `To` (W-03) |
| `examples/sparse.json` | no: the builder never sends `null` or leaves a key out | rule 4 (W-04) |
| `examples/no-data.json` | no: the builder always sends `date_range` and the seven numbers | rule 6 (W-05) |
| `examples/lowercase-range.json` | no: the builder sends `From` and `To` | rule 2 (W-35) |
| `examples/not-an-object.json` | no | the input rule (W-07) |

## The module

- The presentation has one source: the file `static/js/reports-weekly-summary.js` of the implementation. It is a classic script that defines the global `ReportsWeeklySummary`; `ReportsWeeklySummary.render(element, data)` sets `element.innerHTML` to the view of `data`.
- `templates/reports.html` loads that file with a `script` element and calls `ReportsWeeklySummary.render(` for this report type. The preview page loads the same file, served from the implementation and never from a copy (W-28).
- The module gets no page and no network. The judge's commands run it with no `document`, no `fetch` and no storage, so a module that needs one of them fails every `render` and `view` assertion.

## Commands

- **`weekly-summary render FILE`** runs the module on the report object in `FILE` and prints the view's **visible text**: tags removed, each run of text between tags trimmed with inner whitespace collapsed to one space, empty runs dropped, one run per line, in document order (W-01, W-03 to W-05, W-35).
- **`--expect FILE`** on `render` compares that text with the text file `FILE` instead of printing it. It prints `match` and exits 0, or prints `mismatch` followed by both texts and exits 1 (W-02, W-06). `examples/week.txt` is the expected text of `examples/week.json`: together they are the worked example.
- **`weekly-summary serve`** starts this user's preview server in the background when none is running, and prints its address, `http://127.0.0.1:PORT/`. The port is chosen by the system; there is no fixed port. Run again, it prints the same address (W-12, W-13). After a stop it starts again (W-32).
- **`weekly-summary status --json`** reports whether the server runs (W-10, W-14, W-31).
- **`weekly-summary request METHOD PATH`** sends one request to the running preview and prints the status code and the media type, as `STATUS TYPE` (W-15 to W-24).
- **`weekly-summary view [--fixture NAME]`** prints the visible text of the view as the preview serves it: it fetches the module and the fixture from the running server and runs one on the other. `NAME` defaults to `week` (W-25, W-26, W-33).
- **`weekly-summary source --json`** checks the single source against the running preview and the implementation (W-28).
- **`weekly-summary stop`** stops this user's preview server, whatever started it. It prints `stopped`, or `not running` when there was none, and exits 0 either way (W-29, W-30, W-34).

## Output rules

- **Envelope.** Every `--json` output is one JSON object on one line, and it always includes `"schema_version": "classgo-weekly-summary-preview-v1"`.
- **Closed.** Both `--json` outputs are closed. They describe the fixed preview, not the implementation, so an implementation has nothing to add.
- **`status --json`** carries `running`. When the server runs it also carries `url` and `loopback`, which is `true` when the server's listening address is a loopback address.
- **`source --json`** carries `module` and `template` (the two paths named under "The module"), and four checks that must all be `true`: `served_matches_source` (the bytes the preview serves are the bytes of the implementation's file), `page_loads_module`, `template_loads_module` and `template_delegates`.
- **Errors** go to standard error as `error: <message>` with exit 1 (W-07, W-08, W-11, W-27). A command line that names no known form prints the usage text, starting `usage:`, with exit 2 (W-09).

## Input rules

- **A report file holds one JSON object.** Any other JSON value is refused. Boundary pair: `examples/not-an-object.json` holds an array and is refused (W-07); `examples/no-data.json` holds an object with none of the keys of the view and is accepted (W-05). A file that cannot be read is refused (W-08).
- **A fixture is a file `examples/NAME.json`** whose `NAME` is lowercase letters, digits and hyphens, starting with a letter or a digit. A name with no such file is refused (W-27).

## Preview rules

- **Loopback only.** The server listens on `127.0.0.1` and on nothing else (W-14).
- **Read only: GET and HEAD are answered, and every other method is refused with 405, whatever the path.** Boundary pair: `HEAD /` is answered (W-16); `POST`, `PUT` and `DELETE` are refused, also on a path that exists (W-22 to W-24). The preview has no write endpoint.
- **Three paths exist, and every other path is 404:** `/` is the preview page (`text/html`, W-15), `/reports-weekly-summary.js` is the module (`text/javascript`, W-17), and `/fixtures/NAME.json` is the fixture of that name (`application/json`, W-18). Boundary: `/fixtures/week.json` exists, while `/fixtures/absent.json`, `/fixtures/../CONTRACT.md` and `/examples/week.json` do not (W-19 to W-21).
- **The page takes its fixture from the query:** `/?fixture=NAME`, default `week`.
- **Nothing is stored.** A stop leaves nothing to keep; a later start serves the same files (W-32, W-33).

## Not covered

- The preview page in a real browser. `view` runs the served module on the served fixture outside a browser; the feature `page-in-browser` is `tbd`.
- Values of other types than the table gives (a string where a number is expected, a date in another form). ClassGo does not produce them for this report.
- Lowercase `from` and `to` that are equal. The view then shows the one date, as it does for equal `From` and `To` (W-03); no assertion pins the lowercase case, because no builder payload reaches it.
- A `date_range` that mixes the two spellings (say `From` with `to`). The view reads each of `From` and `To` on its own, falling back to its lowercase key; no assertion pins a mixed range, because the builder never sends one.
- Script safety of the values. The view puts values into the page's markup as they are. That is safe only because the builder sends nothing but dates and numbers for the keys that are shown; a builder that sent free text there would need the view to escape it.

## Assertions from real runs

Captured on 2026-11-27 from the reference: the launcher built by this folder's lifecycle, with the module of the certified commit, on the venue recorded in `SKILL.md`.

### W-01
The worked example, a builder payload: the date line shows `From` to `To` (rule 1), then the seven cards in order; the student's id and name are not shown.
```console
$ weekly-summary render examples/week.json
2026-02-09 to 2026-02-15
7.5
Total Hours
4
Days Attended
2
Tasks Done
2
Tasks Total
100
Completion %
1
Late
2
Streak
```
exit: 0

### W-02
The same view compared with its expected text file.
```console
$ weekly-summary render examples/week.json --expect examples/week.txt
match
```
exit: 0

### W-03
A builder-shaped payload whose `From` equals `To`: the date line is the one date; `2.04` prints as `2.0` and `66.66666666666667` as `66.7`.
```console
$ weekly-summary render examples/single-day.json
2026-11-18
2.0
Total Hours
1
Days Attended
2
Tasks Done
3
Tasks Total
66.7
Completion %
0
Late
1
Streak
```
exit: 0

### W-04
A `null` value and an absent key give no card; a zero gives a card.
```console
$ weekly-summary render examples/sparse.json
2026-11-23 to 2026-11-29
0
Total Hours
0
Days Attended
0
Tasks Done
0
Completion %
0
Streak
```
exit: 0

### W-05
An object with no date range and no card value is the "no data" view.
```console
$ weekly-summary render examples/no-data.json
No data for selected period
```
exit: 0

### W-06
A view that differs from the expected text is a mismatch.
```console
$ weekly-summary render examples/single-day.json --expect examples/week.txt
mismatch...
```
exit: 1

### W-07
A report file that is not a JSON object is refused.
```console
$ weekly-summary render examples/not-an-object.json
error: examples/not-an-object.json is not a JSON object
```
exit: 1

### W-08
A report file that cannot be read is refused.
```console
$ weekly-summary render examples/absent.json
error: cannot read examples/absent.json
```
exit: 1

### W-09
A command line that names no known form prints the usage text.
```console
$ weekly-summary render
usage: weekly-summary render FILE [--expect FILE]...
```
exit: 2

### W-10
Before anything is started, no server runs.
```console
$ weekly-summary status --json
{"running":false,"schema_version":"classgo-weekly-summary-preview-v1"}
```
exit: 0

### W-11
The served view needs a running preview.
```console
$ weekly-summary view
error: the preview is not running (start it with: weekly-summary serve)
```
exit: 1

### W-12
Start the preview on a port the system chooses.
```console
$ weekly-summary serve
http://localhost:{PORT}/
```
exit: 0

### W-13
Starting again keeps the running preview and prints the same address.
```console
$ weekly-summary serve
http://localhost:{PORT}/
```
exit: 0

### W-14
The server runs, at that address, on a loopback address only.
```console
$ weekly-summary status --json
{"loopback":true,"running":true,"schema_version":"classgo-weekly-summary-preview-v1","url":"http://localhost:{PORT}/"}
```
exit: 0

### W-15
The preview page.
```console
$ weekly-summary request GET /
200 text/html
```
exit: 0

### W-16
HEAD is answered like GET.
```console
$ weekly-summary request HEAD /
200 text/html
```
exit: 0

### W-17
The presentation module.
```console
$ weekly-summary request GET /reports-weekly-summary.js
200 text/javascript
```
exit: 0

### W-18
A fixture.
```console
$ weekly-summary request GET /fixtures/week.json
200 application/json
```
exit: 0

### W-19
A fixture name with no file does not exist.
```console
$ weekly-summary request GET /fixtures/absent.json
404 text/plain
```
exit: 0

### W-20
A path that climbs out of the fixtures does not exist.
```console
$ weekly-summary request GET /fixtures/../CONTRACT.md
404 text/plain
```
exit: 0

### W-21
The folder's files are not served under their own paths.
```console
$ weekly-summary request GET /examples/week.json
404 text/plain
```
exit: 0

### W-22
POST is refused, also on a path that exists.
```console
$ weekly-summary request POST /fixtures/week.json
405 text/plain
```
exit: 0

### W-23
PUT is refused.
```console
$ weekly-summary request PUT /fixtures/week.json
405 text/plain
```
exit: 0

### W-24
DELETE is refused.
```console
$ weekly-summary request DELETE /
405 text/plain
```
exit: 0

### W-25
The served view of the default fixture is the worked example.
```console
$ weekly-summary view
2026-02-09 to 2026-02-15
7.5
Total Hours
4
Days Attended
2
Tasks Done
2
Tasks Total
100
Completion %
1
Late
2
Streak
```
exit: 0

### W-26
The served view of another fixture.
```console
$ weekly-summary view --fixture sparse
2026-11-23 to 2026-11-29
0
Total Hours
0
Days Attended
0
Tasks Done
0
Completion %
0
Streak
```
exit: 0

### W-27
A fixture name with no file is refused.
```console
$ weekly-summary view --fixture absent
error: no fixture named absent
```
exit: 1

### W-28
One source: the preview serves the implementation's own module file, and both pages load it.
```console
$ weekly-summary source --json
{"module":"static/js/reports-weekly-summary.js","page_loads_module":true,"schema_version":"classgo-weekly-summary-preview-v1","served_matches_source":true,"template":"templates/reports.html","template_delegates":true,"template_loads_module":true}
```
exit: 0

### W-29
Stop the preview.
```console
$ weekly-summary stop
stopped
```
exit: 0

### W-30
Stop again with nothing running: still exit 0.
```console
$ weekly-summary stop
not running
```
exit: 0

### W-31
After the stop no server runs.
```console
$ weekly-summary status --json
{"running":false,"schema_version":"classgo-weekly-summary-preview-v1"}
```
exit: 0

### W-32
The preview starts again after a stop.
```console
$ weekly-summary serve
http://localhost:.../
```
exit: 0

### W-33
The restarted preview serves the same fixtures.
```console
$ weekly-summary view --fixture single-day
2026-11-18
2.0
Total Hours
1
Days Attended
2
Tasks Done
3
Tasks Total
66.7
Completion %
0
Late
1
Streak
```
exit: 0

### W-34
Stop the preview at the end of the run.
```console
$ weekly-summary stop
stopped
```
exit: 0

### W-35
Lowercase `from` and `to`, which the builder does not send: the date line shows both dates. Needs no server.
```console
$ weekly-summary render examples/lowercase-range.json
2026-11-16 to 2026-11-22
6
Total Hours
3
Days Attended
1
Tasks Done
4
Tasks Total
25
Completion %
0
Late
3
Streak
```
exit: 0
