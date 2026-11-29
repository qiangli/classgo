---
name: people
description: Resolve, build, run and certify the ClassGo People & Profiles surface against disposable synthetic state.
type: dag
default: test
---

# People & Profiles lifecycle

Run targets from this folder with bashy. The Go module cache must already
contain ClassGo's dependencies. All HTTP traffic in the checks is loopback.
Commands write beneath the surface or a fresh temporary directory.

## Tasks

### source
Resolve the containing ClassGo checkout, or clone the reference commit when this folder stands alone.
Effects: read, write, net
Band: none

```bash
set -eu
mkdir -p .shapeware
if [ -n "${IMPL:-}" ]; then
  impl=$(cd "$IMPL" && pwd -P)
elif [ -f ../../main.go ] && [ -d ../../data/csv.example ]; then
  impl=$(cd ../.. && pwd -P)
else
  impl=$PWD/.shapeware/src
  [ -d "$impl/.git" ] || git clone -q "${REPO:-https://github.com/qiangli/classgo.git}" "$impl"
  git -C "$impl" checkout -q --detach d9d5bb16d83583ae8ec0495fe8c98fb959222207
fi
test -f "$impl/main.go"
test -d "$impl/data/csv.example"
printf '%s\n' "$impl" > .shapeware/impl
```

### build
Build the sandbox app and compile the cited root Go test package. Write the launcher alongside them.
Effects: read, write, exec, net, priv
Band: unmeasured

```bash
set -eu
impl=$(cat .shapeware/impl)
mkdir -p .shapeware/bin
bin=$(cd .shapeware/bin && pwd -P)
export GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-people" .)
(cd "$impl" && go test -c -o "$bin/test-root" .)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
printf '#!/bin/sh\nexport PEOPLE_IMPL=%s PEOPLE_BIN=%s\nexec python3 %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin")" "$(quote "$PWD/scripts/launcher.py")" > "$bin/cg-people"
chmod +x "$bin/cg-people"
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
"${judge[@]}" run CONTRACT.md --path "$(cd .shapeware/bin && pwd -P)" --fresh-home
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
.shapeware/bin/cg-people "${argv[@]}"
```

### serve
Start the synthetic app on a random loopback port.
Effects: read, write, exec, net
Band: unmeasured

```bash
set -eu
.shapeware/bin/cg-people serve
```

### stop
Stop the synthetic app, retaining its state for a restart.
Effects: read, write, exec
Band: unmeasured

```bash
.shapeware/bin/cg-people stop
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
ref="$(cd .shapeware/bin && pwd -P)/cg-people"
judge=("$BASHY" conform)
if [ -n "${CONFORM:-}" ]; then judge=("$CONFORM"); fi
"${judge[@]}" cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin cg-people --runs 3 --dir "$PWD" --fresh-home --out evidence/cert.json
```

### mutate
Run output and exit-status mutations. Set CONFORM to a standalone conform with shard support to run partitions using SHARDS and SHARD. The bundled judge can run the full suite in one process.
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
"${judge[@]}" mutate CONTRACT.md --path "$(cd .shapeware/bin && pwd -P)" --dir "$PWD" --fresh-home "${args[@]}" | tee "evidence/mutate$suffix.log"
```
