---
name: reports-weekly-summary
description: Lifecycle of the reports-weekly-summary surface (source, build, test, install, run, serve, stop, and the gate targets). Use when asked to fetch, build, test, run, preview or certify the student weekly summary view.
type: dag
default: test
---

# reports-weekly-summary: lifecycle

Every step is exact and non-interactive. Run one from this folder with
`bashy dag -f dag.md <step>`; without bashy, read the step's code block.
`$BASHY` is the running bashy, set by `bashy dag`.

Needs bashy, Git, Node.js and jq. Only `source` (and `alone`, which runs it)
may reach beyond loopback, and only when this folder stands alone: it then
clones the public repository. Nothing here starts ClassGo, opens its
database, or uses a credential. The judge is `bashy conform`; set
`CONFORM=/path/to/conform` to use a standalone build of the same judge.

## Tasks

### source
Resolve the implementation: the ClassGo checkout that contains this folder, or, when the folder stands alone, a clone at the reference commit. `REPO` may name a mirror of the same repository.
Effects: read, write, net
Band: none

```bash
set -eu
mkdir -p .shapeware
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ "$top" != "$PWD" ] && [ -f "$top/shapeware/index.bsh" ]; then
  impl=$top
else
  impl=$PWD/.shapeware/src
  [ -d "$impl/.git" ] || git clone -q "${REPO:-https://github.com/qiangli/classgo.git}" "$impl"
  git -C "$impl" checkout -q --detach 6faaea5421699df49ae8b524465d2f649c460794
fi
printf '%s\n' "$impl" > .shapeware/impl
printf 'implementation: %s\n' "$impl"
```

### build
Nothing to compile. Parse-check the presentation module of the resolved implementation (or of the work copy named by `IMPL`) and this folder's preview, then write the `weekly-summary` launcher into `.shapeware/bin/`.
Effects: read, write, exec
Band: unmeasured

```bash
set -eu
impl=${IMPL:-$(cat .shapeware/impl)}
impl=$(cd "$impl" && pwd -P)
here=$(pwd -P)
node --check "$impl/static/js/reports-weekly-summary.js"
node --check preview/weekly-summary.mjs
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
mkdir -p .shapeware/bin
printf '#!/bin/sh\nWEEKLY_SUMMARY_IMPL=%s exec node %s "$@"\n' "$(quote "$impl")" "$(quote "$here/preview/weekly-summary.mjs")" > .shapeware/bin/weekly-summary
chmod +x .shapeware/bin/weekly-summary
printf 'build: ok (node %s; module static/js/reports-weekly-summary.js)\n' "$(node --version)"
```

### test
Run the acceptance checks against the resolved implementation (or `IMPL`). Only PASS, FAIL and TBD lines count; exit 1 on any FAIL. The checks start and stop their own loopback preview in a scratch HOME.
Effects: read, write, exec, net
Band: none

```bash
"$BASHY" --bashsharp ./checks/acceptance.bsh
```

### install
Install this folder as a skill for agents. ClassGo itself is not installed, started or changed by this step; registering the preview as a shaped app is a later story.
Effects: read, write
Band: unmeasured

```bash
"$BASHY" skill add .
```

### run
Run `weekly-summary` with `ARGS`, split with shell quoting and never evaluated. Example: `ARGS='render examples/sparse.json'`. Default: render the worked example.
Effects: read, exec
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-render examples/week.json}" | xargs printf '%s\0')
.shapeware/bin/weekly-summary "${argv[@]}"
```

### serve
Start the loopback preview in the background and print its address (`http://127.0.0.1:PORT/`, a port the system chooses). Starting it again prints the same address. Open that address in a browser; add `?fixture=NAME` for another fixture.
Effects: read, write, exec, net
Band: unmeasured

```bash
.shapeware/bin/weekly-summary serve
```

### stop
Stop this user's preview, whatever started it. Exits 0 when none is running.
Effects: read, write, exec
Band: unmeasured

```bash
.shapeware/bin/weekly-summary stop
```

### check
Static lint of this folder and, inside the repository, of every surface.
Effects: read
Band: none

```bash
set -eu
${CONFORM:-"$BASHY" conform} spec check .
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ -f "$top/shapeware/index.bsh" ]; then (cd "$top" && "$BASHY" --bashsharp shapeware/index.bsh check); fi
```

### cert
Certify the built reference: 3 runs, a fresh HOME per run, loopback only. `CANDIDATE=<weekly-summary launcher>` evaluates another implementation against the reference.
Effects: read, write, exec, net
Band: none

```bash
set -eu
ref="$(pwd -P)/.shapeware/bin/weekly-summary"
mkdir -p evidence
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin weekly-summary --runs 3 --dir "$(pwd -P)" --fresh-home --timeout 60s --out evidence/cert.json
```

### mutate
Mutation-test the contract against the built reference: 35 assertions, 81 mutants at one contract run each (a few minutes), a fresh HOME per run, loopback only.
Effects: read, write, exec, net
Band: none

```bash
set -eu
mkdir -p evidence
${CONFORM:-"$BASHY" conform} mutate CONTRACT.md --path "$(pwd -P)/.shapeware/bin" --dir "$(pwd -P)" --fresh-home --timeout 60s | tee evidence/mutate.log
```

### parity
The lift check: the report page as it was before the lift (`BASE`) and as it is now put byte-identical markup into the page for every payload the Go builder emits, except the leading date line `<div class="text-xs text-gray-400 mb-4">…</div>`, whose text the owner-approved fix of KI-3 changed. That line is stripped on both sides and the rest compared byte for byte; the date text is then checked on its own: for every payload carrying `date_range` it must read `From`, or `From to To` when they differ (a renderer that draws no date line on either side, as the parent reports' does, is compared whole). `DIFF` is other markup that differs, `FAIL` a wrong date line. It is checked on the builder's golden payloads (`internal/reports/testdata`, when the implementation has them), on builder-shaped synthetic samples of the other reports, and on this folder's fixtures. Needs the implementation's git history.
Effects: read, exec
Band: none

```bash
set -eu
impl=${IMPL:-$(cat .shapeware/impl)}
node preview/parity.mjs "$impl" "${BASE:-d9b73f559a58bfac93ed5c7dc7cf25424e894bcb}"
```

### alone
The mechanical half of the folder-alone check: copy this folder outside any checkout and run its own source, build and test there. `REPO` is passed on to `source`.
Effects: read, write, exec, net
Band: none

```bash
set -eu
tmp=$(mktemp -d)
cp -R "$(pwd -P)" "$tmp/reports-weekly-summary"
rm -rf "$tmp/reports-weekly-summary/.shapeware" "$tmp/reports-weekly-summary/evidence"
cd "$tmp/reports-weekly-summary"
"$BASHY" dag -f dag.md source && "$BASHY" dag -f dag.md build && "$BASHY" dag -f dag.md test
```
