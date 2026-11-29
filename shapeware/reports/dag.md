---
name: reports
description: Resolve, build, run and certify the ClassGo Reports surface against disposable synthetic state.
type: dag
default: test
---

# Reports lifecycle

Run targets from this folder with bashy. The Go module cache must already
contain ClassGo's dependencies. All HTTP traffic in the checks is loopback.
Commands write beneath `.shapeware/` or a fresh temporary directory.

## Tasks

### source
Resolve the containing ClassGo checkout, or when standalone, clone at the reference commit.
Effects: read, write, net
Band: none

```bash
set -eu
mkdir -p .shapeware
if [ -n "${IMPL:-}" ]; then
  impl=$(cd "$IMPL" && pwd -P)
else
  top=$(git rev-parse --show-toplevel 2>/dev/null || true)
  if [ -n "$top" ] && [ "$top" != "$PWD" ] && [ -f "$top/main.go" ] && [ -d "$top/data/csv.example" ]; then
    impl=$top
  else
    impl=$PWD/.shapeware/src
    [ -d "$impl/.git" ] || git clone -q "${REPO:-https://github.com/qiangli/classgo.git}" "$impl"
    git -C "$impl" checkout -q --detach d9d5bb16d83583ae8ec0495fe8c98fb959222207
  fi
fi
test -f "$impl/main.go"
test -d "$impl/data/csv.example"
printf '%s\n' "$impl" > .shapeware/impl
```

### build
Build the sandbox app and write the `cg-reports` launcher alongside it.
Effects: read, write, exec, net, priv
Band: unmeasured

```bash
set -eu
impl=$(cat .shapeware/impl)
mkdir -p .shapeware/bin
bin=$(cd .shapeware/bin && pwd -P)
export GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-reports" .)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
printf '#!/bin/sh\nexport REPORTS_IMPL=%s REPORTS_BIN=%s\nexec python3 %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin")" "$(quote "$PWD/scripts/launcher.py")" > "$bin/cg-reports"
chmod +x "$bin/cg-reports"
```

### test
Run the contract in a fresh home and report its verdicts.
Effects: read, write, exec, net
Band: none

```bash
set -eu
export BASHY_HINTS=off
"$BASHY" conform run CONTRACT.md --path "$(cd .shapeware/bin && pwd -P)" --fresh-home
```

### install
Install this folder as a skill for agents.
Effects: read, write
Band: unmeasured

```bash
"$BASHY" skill add .
```

### run
Run one launcher command. Supply arguments as ARGS, split with shell quoting.
Effects: read, write, exec, net
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-status --json}" | xargs printf '%s\0')
.shapeware/bin/cg-reports "${argv[@]}"
```

### serve
Start the synthetic app on a random loopback port.
Effects: read, write, exec, net
Band: unmeasured

```bash
.shapeware/bin/cg-reports serve
```

### stop
Stop the synthetic app, retaining its state for a restart.
Effects: read, write, exec
Band: unmeasured

```bash
.shapeware/bin/cg-reports stop
```

### check
Lint the spec folder.
Effects: read
Band: none

```bash
"$BASHY" conform spec check .
```

### cert
Certify the reference across three fresh runs.
Effects: read, write, exec, net
Band: none

```bash
set -eu
export BASHY_HINTS=off
mkdir -p evidence
ref="$(cd .shapeware/bin && pwd -P)/cg-reports"
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin cg-reports --runs 3 --dir "$PWD" --fresh-home --out evidence/cert.json
```

### mutate
Run output and exit-status mutations. Set CONFORM to a standalone conform with shard support to run partitions using SHARDS and SHARD.
Effects: read, write, exec, net
Band: none

```bash
set -euo pipefail
export BASHY_HINTS=off
mkdir -p evidence
args=()
suffix=
if [ -n "${SHARDS:-}" ]; then
  args=(--shards "$SHARDS" --shard "${SHARD:?select a shard}")
  suffix=".$SHARD-of-$SHARDS"
fi
if [ -n "${CONFORM:-}" ]; then
  "$CONFORM" mutate CONTRACT.md --path "$(cd .shapeware/bin && pwd -P)" --dir "$PWD" --fresh-home --timeout 120s "${args[@]}" | tee "evidence/mutate$suffix.log"
else
  "$BASHY" conform mutate CONTRACT.md --path "$(cd .shapeware/bin && pwd -P)" --dir "$PWD" --fresh-home --timeout 120s "${args[@]}" | tee "evidence/mutate$suffix.log"
fi
```
