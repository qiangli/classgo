# reports-weekly-summary: the student weekly summary as shapeware

Lift #1 of ClassGo's feature apps: the read-only **My Weekly Summary** view of
the Reports app (report type `student-weekly-summary`), specified so that an
agent can show, check and reshape how it looks without touching anything else.

The view has **one source**: `static/js/reports-weekly-summary.js`, a small
module that turns a report object into the view. ClassGo embeds it and
`templates/reports.html` calls it; the standalone preview in this folder loads
the very same file and feeds it synthetic fixtures. Building the report
(queries), role checks, subscriptions and scheduled jobs stay in Go and are
not part of this folder.

Read `SKILL.md` first if you are an agent. This page is the quickstart.

## Local quickstart

You need a checkout of this repository, bashy,
Git, Node.js and jq (the acceptance checks read `--json` output with it). You do not need Go, a ClassGo database, a sign-in, a browser,
AWS or any private deployment: everything below runs on your machine, on
loopback, with synthetic data.

```sh
cd shapeware/reports-weekly-summary

bashy dag -f dag.md source   # find the implementation (this checkout)
bashy dag -f dag.md build    # parse-check the module, write the launcher
bashy dag -f dag.md test     # acceptance checks: PASS / FAIL / TBD lines

bashy dag -f dag.md run      # the worked example, as text
bashy dag -f dag.md serve    # prints http://127.0.0.1:PORT/ (a free port)
#   open that address in a browser; try ?fixture=sparse or ?fixture=no-data
bashy dag -f dag.md stop
```

To run the behaviour contract itself with the judge:

```sh
bashy dag -f dag.md check    # static lint of the spec
bashy dag -f dag.md cert     # 3 clean reference runs, fresh HOME each
bashy dag -f dag.md mutate   # every seeded mutant must be killed (minutes)
bashy dag -f dag.md parity   # same markup as before the lift but the date line, which shows the dates
```

The judge is conform, which bashy ships as `bashy conform`. To use a
standalone build of the same judge instead, set `CONFORM=/path/to/conform`;
the evidence here was made with a build of conform commit
`51481167c86cea3f8ac0030504ebe55034c16b96`, kept outside the repository.

After `build`, the launcher is `.shapeware/bin/weekly-summary`
(`.shapeware/` is git-ignored):

```sh
.shapeware/bin/weekly-summary render examples/sparse.json
.shapeware/bin/weekly-summary serve
.shapeware/bin/weekly-summary view --fixture single-day
.shapeware/bin/weekly-summary request POST /fixtures/week.json   # 405
.shapeware/bin/weekly-summary stop
```

## Worked example

`examples/week.json` is a synthetic week for a synthetic student. It is the
payload ClassGo's Go builder really emits: a copy of the builder's golden
output, `internal/reports/testdata/student-weekly-summary.golden.json`.

```json
{
  "date_range": {
    "From": "2026-02-09",
    "To": "2026-02-15"
  },
  "student_id": "S001",
  "student_name": "Student One",
  "days_attended": 4,
  "total_hours": 7.5,
  "tasks_completed": 2,
  "tasks_total": 2,
  "completion_pct": 100,
  "late_count": 1,
  "streak": 2
}
```

Its view, as text, is `examples/week.txt`:

```text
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

Reading it against the rules in `CONTRACT.md`: the date line comes first, and
it shows the report's dates, `From`, the word `to`, then `To`, the keys the
builder sends (rule 1); when the two dates are equal it is that one date.
Until sprint 741 the view read only `from` and `to`, so this line was the
word `undefined` for every builder payload (known issue KI-3 in `SKILL.md`);
the owner-approved fix B3 made the view read `From` and `To`, falling back to
`from` and `to`, and closed KI-3. Then come
the seven cards in their fixed order, value above label; `7.5` prints with
one decimal while whole numbers print as they are; the student's id and name
are in the data and are not shown. `weekly-summary render examples/week.json --expect examples/week.txt`
prints `match`.

The other fixtures each show one rule. `single-day.json` is builder-shaped
too (`2.04` prints as `2.0`, `66.666...` as `66.7`). The rest are objects the
builder does not send, kept to pin what the view does with them:
`sparse.json` (a `null` value and an absent key give no card, a zero does),
`no-data.json` (nothing to show), `lowercase-range.json` (with lowercase
`from` and `to` the date line shows both dates) and `not-an-object.json`
(refused).

## A starter wish

A wish is a change to the view, said in the user's words. A generic first one:

> show the date range above the totals

It was the first wish because the line then read `undefined` (KI-3); the
owner-approved fix B3 has since carried it out, and the line now shows the
dates. It stays the generic example. `shaped.json` carries it first, and two more as examples. To carry one out, an
agent follows **Build** in `SKILL.md`:

1. make a fresh work copy of the repository under `.shapeware/work/`;
2. change only `static/js/reports-weekly-summary.js` in that copy;
3. grade it from this folder: `bashy --bashsharp checks/candidate.bsh <work copy>`;
4. offer the copy with its PASS/FAIL lines and its `VARIANT` id. The owner
   decides; an agent never merges or deploys it.

The grader refuses a copy that touches ClassGo's Go code, a template, another
static file, or this folder's contract, checks, fixtures or effect cap. If a
wish changes what the contract's text shows, the grader's FAIL lines say so:
that is then a spec change, which is offered to the owner separately.

The starter wish was such a case, and it was meant to be. While the contract
pinned the date line as `undefined`, a copy that showed the dates got FAIL on
the three acceptance lines that expected that word (measured in sprint 733).
Carrying the wish out therefore came with a spec change for the owner: new
expected text for rule 1, and KI-3 closed. That is what B3 did in sprint 741,
as one owner-approved change of the module, the contract and the features.

## What is in this folder

| File | What it is |
|---|---|
| `SKILL.md` | where an agent starts: how to use, show, check and build; known issues; venue |
| `CONTRACT.md` | the behaviour: rules first, then 35 assertions pasted from real runs |
| `features.yaml` | the feature list with acceptance lines |
| `dag.md` | the lifecycle: `source`, `build`, `test`, `install`, `run`, `serve`, `stop`, and the gate targets |
| `contract.bsh` | the effect cap |
| `shaped.json` | starter wishes |
| `examples/` | synthetic fixtures and the worked example |
| `checks/acceptance.bsh` | runs the acceptance lines against an implementation |
| `checks/candidate.bsh` | grades a work copy from this installed folder |
| `preview/` | the standalone preview: the page, its loopback server and command line, and the lift check |
| `evidence/` | the certification summary (synthetic) |

## Limits

- The preview is read-only and loopback-only by construction: it answers GET
  and HEAD on `127.0.0.1` and nothing else. It is a way to look at the view,
  not a deployment of ClassGo.
- No check opens the page in a browser yet (`page-in-browser` is `tbd`); the
  checks run the served module on the served fixture with Node.js.
- The preview page's styles approximate ClassGo's; they are not its
  stylesheet.
- All measurements are from one machine. See "Measured, and not yet measured"
  in `SKILL.md`.
