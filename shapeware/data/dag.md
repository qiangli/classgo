---
name: data
description: Resolve, build, run and certify the ClassGo Data management surface against disposable synthetic state.
type: dag
default: test
---

# Data management lifecycle

Run targets from this folder with bashy. The Go module cache must already
contain ClassGo's dependencies. All HTTP traffic in the checks is loopback.
Commands write beneath the surface or a fresh temporary directory.

## Tasks

### source
Resolve the containing ClassGo checkout. For a standalone copy, set IMPL to an existing local checkout of the reference commit.
Effects: read, write
Band: none

```bash
set -eu
impl=$(cd "${IMPL:-../..}" && pwd -P)
test -f "$impl/main.go"
test -d "$impl/data/csv.example"
mkdir -p .shapeware
printf '%s\n' "$impl" > .shapeware/impl
```

### build
Build the sandbox app and compile the cited Go test packages. Write the launcher alongside them.
Effects: read, write, exec, net, priv
Band: unmeasured

```bash
set -eu
impl=$(cat .shapeware/impl)
mkdir -p .shapeware/bin
bin=$(cd .shapeware/bin && pwd -P)
export GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-data" .)
(cd "$impl" && go test -c -o "$bin/test-root" .)
(cd "$impl" && go test -c -o "$bin/test-datastore" ./internal/datastore)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
printf '#!/bin/sh\nexport DATA_IMPL=%s DATA_BIN=%s\nexec python3 %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin")" "$(quote "$PWD/scripts/launcher.py")" > "$bin/cg-data"
chmod +x "$bin/cg-data"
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
.shapeware/bin/cg-data "${argv[@]}"
```

### serve
Start the synthetic app on a random port. After stopping, supply ARGS=--rebuild-db to rebuild the index on restart.
Effects: read, write, exec, net
Band: unmeasured

```bash
set -eu
case "${ARGS:-}" in
  "") .shapeware/bin/cg-data serve ;;
  --rebuild-db) .shapeware/bin/cg-data serve --rebuild-db ;;
  *) exit 2 ;;
esac
```

### stop
Stop the synthetic app, retaining its state for a restart.
Effects: read, write, exec
Band: unmeasured

```bash
.shapeware/bin/cg-data stop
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
ref="$(cd .shapeware/bin && pwd -P)/cg-data"
"$BASHY" conform cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin cg-data --runs 3 --dir "$PWD" --fresh-home --out evidence/cert.json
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
