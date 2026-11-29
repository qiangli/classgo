---
name: tasks
description: Resolve, build, run and certify the ClassGo Tasks (tracker) surface against disposable synthetic state.
type: dag
default: test
---

# Tasks lifecycle

Run targets from this folder with bashy. Only `source` may reach beyond
loopback, and only when this folder stands alone outside a ClassGo checkout.
The Go module cache must contain ClassGo's dependencies for `build`. All HTTP
traffic in the checks is loopback against disposable synthetic state.

## Tasks

### source
Resolve the containing ClassGo checkout, or clone the reference commit when this folder stands alone. Set IMPL to use an existing local checkout.
Effects: read, write, net
Band: none

```bash
set -eu
mkdir -p .shapeware
if [ -n "${IMPL:-}" ]; then
  impl=$(cd "$IMPL" && pwd -P)
else
  top=$(git rev-parse --show-toplevel 2>/dev/null || true)
  if [ -n "$top" ] && [ "$top" != "$PWD" ] && [ -f "$top/main.go" ]; then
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
Build the sandbox app and compile the cited Go test packages. Write the launcher alongside them.
Effects: read, write, exec, net, priv
Band: unmeasured

```bash
set -eu
impl=$(cd "${IMPL:-$(cat .shapeware/impl)}" && pwd -P)
bin=${SHAPEWARE_BIN:-.shapeware/bin}
mkdir -p "$bin"
bin=$(cd "$bin" && pwd -P)
export GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-tasks" .)
(cd "$impl" && go test -c -o "$bin/test-root" .)
(cd "$impl" && go test -c -o "$bin/test-database" ./internal/database)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
printf '#!/bin/sh\nexport TASKS_IMPL=%s TASKS_BIN=%s\nexec python3 %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin")" "$(quote "$PWD/scripts/launcher.py")" > "$bin/cg-tasks"
chmod +x "$bin/cg-tasks"
```

### test
Run the contract in a fresh home and report its verdicts.
Effects: read, write, exec, net
Band: none

```bash
set -eu
export BASHY_HINTS=off
judge=("$BASHY" conform)
if [ -n "${CONFORM:-}" ]; then judge=("$CONFORM"); fi
"${judge[@]}" run CONTRACT.md --path "$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)" --dir "$PWD" --fresh-home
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
"${SHAPEWARE_BIN:-.shapeware/bin}/cg-tasks" "${argv[@]}"
```

### serve
Start the synthetic app on a random loopback port.
Effects: read, write, exec, net
Band: unmeasured

```bash
set -eu
"${SHAPEWARE_BIN:-.shapeware/bin}/cg-tasks" serve
```

### stop
Stop the synthetic app, retaining its state for a restart.
Effects: read, write, exec
Band: unmeasured

```bash
"${SHAPEWARE_BIN:-.shapeware/bin}/cg-tasks" stop
```

### check
Lint the spec folder.
Effects: read
Band: none

```bash
set -eu
judge=("$BASHY" conform)
if [ -n "${CONFORM:-}" ]; then judge=("$CONFORM"); fi
"${judge[@]}" spec check .
```

### cert
Certify the reference across three fresh runs.
Effects: read, write, exec, net
Band: none

```bash
set -eu
export BASHY_HINTS=off
mkdir -p evidence
ref="$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)/cg-tasks"
judge=("$BASHY" conform)
if [ -n "${CONFORM:-}" ]; then judge=("$CONFORM"); fi
"${judge[@]}" cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin cg-tasks --runs 3 --dir "$PWD" --fresh-home --out evidence/cert.json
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
judge=("$BASHY" conform)
if [ -n "${CONFORM:-}" ]; then judge=("$CONFORM"); fi
"${judge[@]}" mutate CONTRACT.md --path "$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)" --dir "$PWD" --fresh-home "${args[@]}" | tee "evidence/mutate$suffix.log"
```
