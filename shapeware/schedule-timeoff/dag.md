---
name: schedule-timeoff
description: Lifecycle of the schedule-timeoff surface (source, build, test, install, run, and the gate targets). Use when asked to fetch, build, test, run or certify ClassGo's staff time-off routes on a synthetic temporary database.
type: dag
default: test
---

# schedule-timeoff: lifecycle

Every step is exact and non-interactive. Run one from this folder with
`bashy dag -f dag.md <step>`; without bashy, read the step's code block.
`$BASHY` is the running bashy, set by `bashy dag`.

Needs bashy, Git and Go, with ClassGo's modules already in the host's Go
module cache (Go runs with `GOPROXY=off` and never downloads). Only `source`
(and `alone`, which runs it) may reach the network, and only when this
folder stands alone: it then clones the public repository. Nothing listens
on a port: the harness sends every request in-process. Every database is a
new SQLite file in a new temporary directory; nothing here opens
`~/.classgo`, a repository `config.json`, a real data folder or a
credential. The judge is `bashy conform`; set `CONFORM=/path/to/conform` to
use a standalone build of the same judge.

`SHAPEWARE_BIN` names the bin folder (default `.shapeware/bin` in this
folder); `checks/candidate.bsh` sets it to a scratch folder so grading never
overwrites the installed build.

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
Compile this folder's harness (the Go files of `harness/`, copied to a scratch folder) against the resolved implementation (or the work copy named by `IMPL`) into the bin folder, outside any Go workspace (`GOWORK=off`), offline. A Go overlay places only those files inside the implementation's module, in a package directory with a random name that must not exist there, so nothing is written to the checkout and no file of the checkout compiles into the harness. Snapshot the implementation into the bin folder (`src/`, without `.git` and `.shapeware`; the pinned go tests run there, so nothing they write lands in the implementation), compile the snapshot's root test package once into the bin folder's Go build cache, and write the `timeoff` launcher beside the harness. The `go version` that ran in the implementation is written to `go-version` in the bin folder.
Effects: read, write, exec
Band: unmeasured

```bash
set -eu
impl=$(cd "${IMPL:-$(cat .shapeware/impl)}" && pwd -P)
bin=${SHAPEWARE_BIN:-$PWD/.shapeware/bin}
mkdir -p "$bin"
bin=$(cd "$bin" && pwd -P)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
export GOWORK=off GOFLAGS=-mod=readonly GOPROXY=off GOCACHE="$bin/gocache"
modcache=$(cd "$impl" && go env GOMODCACHE)
export GOMODCACHE="$modcache"
# The harness comes only from this folder's harness/ (never from the
# implementation): its Go files are copied to a scratch folder and mapped by
# the overlay into a package directory that does not exist in the
# implementation, so no other file can compile into the harness.
rm -rf "$bin/harness-src" && mkdir -p "$bin/harness-src" && cp harness/*.go "$bin/harness-src/"
pkg=zz_shapeware_timeoff_harness_$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
[ ! -e "$impl/$pkg" ] || { echo "build: $impl/$pkg exists" >&2; exit 1; }
{ printf '{"Replace":{'; sep=''
  for f in "$bin"/harness-src/*.go; do printf '%s"%s/%s/%s":"%s"' "$sep" "$impl" "$pkg" "${f##*/}" "$f"; sep=,; done
  printf '}}\n'; } > "$bin/overlay.json"
(cd "$impl" && go build -overlay "$bin/overlay.json" -o "$bin/timeoff-harness" "./$pkg")
rm -rf "$bin/src" && mkdir -p "$bin/src"
(cd "$impl" && tar -cf - --exclude .git --exclude .shapeware .) | (cd "$bin/src" && tar -xf -)
(cd "$bin/src" && go test -count=1 -run '^$' . >/dev/null)
printf '#!/bin/sh\nLAUNCHER_IMPL=%s LAUNCHER_HARNESS=%s LAUNCHER_TESTSRC=%s GOCACHE=%s GOMODCACHE=%s GOFLAGS=-mod=readonly GOPROXY=off GOWORK=off exec /bin/sh %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin/timeoff-harness")" "$(quote "$bin/src")" "$(quote "$bin/gocache")" "$(quote "$modcache")" "$(quote "$PWD/scripts/launcher.sh")" > "$bin/timeoff"
chmod +x "$bin/timeoff"
gv=$(cd "$impl" && go version)
printf '%s\n' "$gv" > "$bin/go-version"
printf 'build: ok (%s)\n' "$(printf '%s' "$gv" | cut -d' ' -f3)"
```

### test
Run the acceptance checks against the built harness, then the surface's self-test. Only PASS, FAIL and TBD lines count; exit 1 on any FAIL. Each example makes and removes its own temporary SQLite file.
Effects: read, write, exec
Band: none

```bash
"$BASHY" --bashsharp ./checks/acceptance.bsh
```

### install
Install this folder as a skill for agents. ClassGo itself is not installed, started or changed by this step.
Effects: read, write
Band: unmeasured

```bash
"$BASHY" skill add .
```

### run
Run the `timeoff` launcher with `ARGS`, split with shell quoting and never evaluated. Example: `ARGS='run examples/crud.txt'` (the default).
Effects: read, write, exec
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-run examples/crud.txt}" | xargs printf '%s\0')
"${SHAPEWARE_BIN:-.shapeware/bin}/timeoff" "${argv[@]}"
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
Certify the built reference: 3 runs, a fresh HOME per run, no network. The build's `go version` is copied to `evidence/go-version.txt`. `CANDIDATE=<timeoff launcher>` evaluates another implementation against the reference.
Effects: read, write, exec
Band: none

```bash
set -eu
ref="$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)/timeoff"
mkdir -p evidence
cp "$(dirname "$ref")/go-version" evidence/go-version.txt
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin timeoff --runs 3 --dir "$(pwd -P)" --fresh-home --timeout 120s --out evidence/cert.json
```

### mutate
Mutation-test the contract against the built reference, a fresh HOME per run, no network. Size: two mutants per assertion at one contract run each (each run holds the pinned go tests); `SHARDS=N SHARD=K` runs one shard, and shards run side by side (every harness run makes its own temporary directory, and nothing listens on a port).
Effects: read, write, exec
Band: none

```bash
set -euo pipefail
mkdir -p evidence
shard=""
if [ -n "${SHARDS:-}" ]; then shard="--shards $SHARDS --shard ${SHARD:-0}"; fi
${CONFORM:-"$BASHY" conform} mutate CONTRACT.md --path "$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)" --dir "$(pwd -P)" --fresh-home --timeout 120s $shard | tee "evidence/mutate${SHARDS:+.$SHARD-of-$SHARDS}.log"
```

### alone
The mechanical half of the folder-alone check: copy this folder outside any checkout and run its own source, build and test there. `REPO` is passed on to `source`.
Effects: read, write, exec, net
Band: none

```bash
set -eu
tmp=$(mktemp -d)
cp -R "$(pwd -P)" "$tmp/schedule-timeoff"
rm -rf "$tmp/schedule-timeoff/.shapeware" "$tmp/schedule-timeoff/evidence"
cd "$tmp/schedule-timeoff"
"$BASHY" dag -f dag.md source && "$BASHY" dag -f dag.md build && "$BASHY" dag -f dag.md test
```
