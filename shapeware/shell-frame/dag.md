---
name: shell-frame
description: Lifecycle of the shell-frame surface (source, build, test, install, run, serve, stop, and the gate targets). Use when asked to fetch, build, test, run or certify the frame half of ClassGo's Shell (home tiles, dashboard and admin frames, version, settings, preferences, search, static files, scheduler monitor) on a synthetic temp data folder.
type: dag
default: test
---

# shell-frame: lifecycle

Every step is exact and non-interactive. Run one from this folder with
`bashy dag -f dag.md <step>`; without bashy, read the step's code block.
`$BASHY` is the running bashy, set by `bashy dag`.

Needs bashy, Git, Go, curl, jq and openssl. Only `source` (and `alone`, which
runs it) may reach beyond loopback, and only when this folder stands alone:
it then clones the public repository. `build` compiles with the host's Go
module cache. The app runs only through the `shellframe` launcher, on a fresh
state folder under `${TMPDIR:-/tmp}` (or `SHELLFRAME_STATE`), seeded with the
synthetic sample `data/csv.example` and the synthetic additions in
`scripts/seed/`; nothing here opens `~/.classgo`, a repository `config.json`,
a real data folder or a credential. The build is the e2efake sandbox build
(`-tags e2efake`): its admin login accepts only the account running it, with
a random password the launcher makes per state folder; it must never be
deployed. The judge is `bashy conform`; set `CONFORM=/path/to/conform` to use
a standalone build of the same judge.

`SHAPEWARE_BIN` names the bin folder (default `.shapeware/bin` in this
folder).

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
  git -C "$impl" checkout -q --detach 81f7d23240773fc4687e0e90551b9802b574a75e
fi
printf '%s\n' "$impl" > .shapeware/impl
printf 'implementation: %s\n' "$impl"
```

### build
Compile ClassGo from the resolved implementation (or the work copy named by `IMPL`) with the e2efake sandbox admin (`go build -tags e2efake`, outside any Go workspace, `GOWORK=off`) into the bin folder, and write the `shellframe` launcher beside the binary.
Effects: read, write, exec
Band: unmeasured

```bash
set -eu
impl=$(cd "${IMPL:-$(cat .shapeware/impl)}" && pwd -P)
bin=${SHAPEWARE_BIN:-$PWD/.shapeware/bin}
mkdir -p "$bin"
bin=$(cd "$bin" && pwd -P)
quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
export GOWORK=off
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-shellframe" .)
printf '#!/bin/sh\nLAUNCHER_IMPL=%s LAUNCHER_APP=%s exec /bin/sh %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin/classgo-shellframe")" "$(quote "$PWD/scripts/launcher.sh")" > "$bin/shellframe"
chmod +x "$bin/shellframe"
printf 'build: ok (%s)\n' "$(go version | cut -d' ' -f3)"
```

### test
Run the acceptance checks against the built implementation. Only PASS, FAIL and TBD lines count; exit 1 on any FAIL. The checks start and stop their own app in a scratch HOME, on loopback.
Effects: read, write, exec, net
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
Run the `shellframe` launcher with `ARGS`, split with shell quoting and never evaluated. Example: `ARGS='page /home --as student'`. Default: the launcher's status.
Effects: read, write, exec, net
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-status --json}" | xargs printf '%s\0')
"${SHAPEWARE_BIN:-.shapeware/bin}/shellframe" "${argv[@]}"
```

### serve
Start the app on a fresh state folder of this user and print its address, `http://127.0.0.1:PORT/`. Starting it again prints the same address.
Effects: read, write, exec, net
Band: unmeasured

```bash
"${SHAPEWARE_BIN:-.shapeware/bin}/shellframe" serve
```

### stop
Stop this user's app. Exits 0 when none is running. The state folder is kept.
Effects: read, write, exec
Band: unmeasured

```bash
"${SHAPEWARE_BIN:-.shapeware/bin}/shellframe" stop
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
Certify the built reference: 3 runs, a fresh HOME per run, loopback only. `CANDIDATE=<shellframe launcher>` evaluates another implementation against the reference.
Effects: read, write, exec, net
Band: none

```bash
set -eu
ref="$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)/shellframe"
mkdir -p evidence
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin shellframe --runs 3 --dir "$(pwd -P)" --fresh-home --timeout 120s --out evidence/cert.json
```

### mutate
Mutation-test the contract against the built reference, a fresh HOME per run, loopback only. Each mutant is one contract run (the app starts twice per run, about 10 seconds). `SHARDS=N SHARD=K` runs one shard, with a judge that knows `--shards` (a standalone conform build passed as `CONFORM`; the conform 0.1.1 inside the host's bashy does not, so the recorded run is one process).
Effects: read, write, exec, net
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
cp -R "$(pwd -P)" "$tmp/shell-frame"
rm -rf "$tmp/shell-frame/.shapeware" "$tmp/shell-frame/evidence"
cd "$tmp/shell-frame"
"$BASHY" dag -f dag.md source && "$BASHY" dag -f dag.md build && "$BASHY" dag -f dag.md test
```
