---
name: data-backup-restore
description: Lifecycle of the data-backup-restore surface (source, build, test, install, run, and the gate targets). Use when asked to fetch, build, test, run or certify ClassGo's backup export and restore on synthetic temporary databases.
type: dag
default: test
---

# data-backup-restore: lifecycle

Every step is exact and non-interactive. Run one from this folder with
`bashy dag -f dag.md <step>`; without bashy, read the step's code block.
`$BASHY` is the running bashy, set by `bashy dag`.

Needs bashy, Git and Go, with ClassGo's modules already in the host's Go
module cache (Go runs with `GOPROXY=off` and never downloads). Only `source`
(and `alone`, which runs it) may reach the network, and only when this
folder stands alone: it then clones the public repository. Nothing listens
on a port. The harness opens only the SQLite files it makes under a fresh
temporary folder; nothing here opens `~/.classgo`, a repository
`config.json`, a real data folder or a credential. The judge is
`bashy conform`; set `CONFORM=/path/to/conform` to use a standalone build of
the same judge.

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
  git -C "$impl" checkout -q --detach 1dd60641b46b27c3f2defeb2208873aee65da0b0
fi
printf '%s\n' "$impl" > .shapeware/impl
printf 'implementation: %s\n' "$impl"
```

### build
Compile this folder's harness, `harness/main.go` and nothing else, against the resolved implementation (or the work copy named by `IMPL`) into the bin folder, compile the backup test package once into the bin folder's Go build cache (outside any Go workspace, offline), and write the `backup-restore` launcher beside the harness. The harness is laid over the implementation with `go build -overlay` as the only file of a package directory that does not exist there (a fresh random name, checked absent), so no file of the implementation, its copy of this folder included, joins the harness package.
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
pkg=zz_shapeware_harness_$(od -An -N4 -tx4 /dev/urandom | tr -d ' ')
[ ! -e "$impl/$pkg" ] || { echo "build: $impl/$pkg exists; run build again" >&2; exit 1; }
printf '{"Replace":{"%s/%s/main.go":"%s/harness/main.go"}}\n' "$impl" "$pkg" "$(pwd -P)" > "$bin/overlay.json"
(cd "$impl" && go build -overlay "$bin/overlay.json" -o "$bin/backup-harness" "./$pkg")
(cd "$impl" && go test -count=1 -run '^$' ./internal/backup >/dev/null)
printf '#!/bin/sh\nLAUNCHER_IMPL=%s LAUNCHER_HARNESS=%s GOCACHE=%s GOMODCACHE=%s GOFLAGS=-mod=readonly GOPROXY=off GOWORK=off exec /bin/sh %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin/backup-harness")" "$(quote "$bin/gocache")" "$(quote "$modcache")" "$(quote "$PWD/scripts/launcher.sh")" > "$bin/backup-restore"
chmod +x "$bin/backup-restore"
printf 'build: ok (%s)\n' "$(go version | cut -d' ' -f3)"
```

### test
Run the acceptance checks against the built implementation. Only PASS, FAIL and TBD lines count; exit 1 on any FAIL.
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
Run the `backup-restore` launcher with `ARGS`, split with shell quoting and never evaluated. Example: `ARGS='roundtrip examples/empty-not-null.sql'` (the default).
Effects: read, write, exec
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-roundtrip examples/empty-not-null.sql}" | xargs printf '%s\0')
"${SHAPEWARE_BIN:-.shapeware/bin}/backup-restore" "${argv[@]}"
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
Certify the built reference: 3 runs, a fresh HOME per run, no network. `CANDIDATE=<backup-restore launcher>` evaluates another implementation against the reference.
Effects: read, write, exec
Band: none

```bash
set -eu
ref="$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)/backup-restore"
mkdir -p evidence
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin backup-restore --runs 3 --dir "$(pwd -P)" --fresh-home --timeout 120s --out evidence/cert.json
```

### mutate
Mutation-test the contract against the built reference, a fresh HOME per run, no network. Size: two mutants per assertion at one contract run each (each run makes five round trips and three pinned go tests); `SHARDS=N SHARD=K` runs one shard.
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
cp -R "$(pwd -P)" "$tmp/data-backup-restore"
rm -rf "$tmp/data-backup-restore/.shapeware" "$tmp/data-backup-restore/evidence"
cd "$tmp/data-backup-restore"
"$BASHY" dag -f dag.md source && "$BASHY" dag -f dag.md build && "$BASHY" dag -f dag.md test
```
