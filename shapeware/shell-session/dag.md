---
name: shell-session
description: Lifecycle of the shell-session surface (source, build, test, install, run, serve, stop, and the gate targets). Use when asked to fetch, build, test, run or certify the session and access-control half of ClassGo's Shell (logins, sessions, account switcher, admin login, Outpost SSO, middleware) on a synthetic temp data folder.
type: dag
default: test
---

# shell-session: lifecycle

Every step is exact and non-interactive. Run one from this folder with
`bashy dag -f dag.md <step>`; without bashy, read the step's code block.
`$BASHY` is the running bashy, set by `bashy dag`.

Needs bashy, Git, Go, curl, jq and openssl. Only `source` (and `alone`, which runs it)
may reach beyond loopback, and only when this folder stands alone: it then
clones the public repository. `build` compiles with the host's Go module
cache; nothing downloads modules after it. The app runs only through the
`session` launcher, on a fresh state folder under `${TMPDIR:-/tmp}` (or
`SESSION_STATE`), seeded with the synthetic sample `data/csv.example` and
the synthetic additions in `scripts/seed/`; nothing here opens
`~/.classgo`, a repository `config.json`, a real data folder or a
credential. The app is the e2efake test build: its admin login accepts only
the process owner with a random per-state-folder password, and never asks
the operating system. The judge is `bashy conform`; set `CONFORM=/path/to/conform` to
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
  git -C "$impl" checkout -q --detach 81f7d23240773fc4687e0e90551b9802b574a75e
fi
printf '%s\n' "$impl" > .shapeware/impl
printf 'implementation: %s\n' "$impl"
```

### build
Compile ClassGo from the resolved implementation (or the work copy named by `IMPL`) into the bin folder with `-tags e2efake` (the sandbox admin authenticator; such a binary never leaves the bin folder), snapshot the implementation into the bin folder (`src/`, without `.git` and `.shapeware`; the pinned go tests run there, so nothing they write lands in the implementation), compile the snapshot's root and `internal/handlers` test packages once (outside any Go workspace, `GOWORK=off`) into the bin folder's Go build cache (so the pinned go tests need no network and no first-run compile), and write the `session` launcher beside the binary.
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
modcache=$(cd "$impl" && go env GOMODCACHE)
(cd "$impl" && go build -tags e2efake -o "$bin/classgo-session" .)
rm -rf "$bin/src" && mkdir -p "$bin/src"
(cd "$impl" && tar -cf - --exclude=.git --exclude=.shapeware .) | (cd "$bin/src" && tar -xf -)
(cd "$bin/src" && GOCACHE="$bin/gocache" GOFLAGS=-mod=readonly GOPROXY=off GOMODCACHE="$modcache" go test -count=1 -run '^$' . ./internal/handlers >/dev/null)
printf '#!/bin/sh\nLAUNCHER_IMPL=%s LAUNCHER_APP=%s LAUNCHER_TESTSRC=%s GOCACHE=%s GOMODCACHE=%s GOFLAGS=-mod=readonly GOPROXY=off GOWORK=off exec /bin/sh %s "$@"\n' \
  "$(quote "$impl")" "$(quote "$bin/classgo-session")" "$(quote "$bin/src")" "$(quote "$bin/gocache")" "$(quote "$modcache")" "$(quote "$PWD/scripts/launcher.sh")" > "$bin/session"
chmod +x "$bin/session"
printf 'build: ok (%s)\n' "$(go version | cut -d' ' -f3)"
```

### test
Run the acceptance checks against the built implementation, then the launcher's refusal cases (`checks/gotest-refusals.bsh`). Only PASS, FAIL and TBD lines count; exit 1 on any FAIL. The checks start and stop their own app in a scratch HOME, on loopback.
Effects: read, write, exec, net
Band: none

```bash
"$BASHY" --bashsharp ./checks/acceptance.bsh && "$BASHY" --bashsharp ./checks/gotest-refusals.bsh
```

### install
Install this folder as a skill for agents. ClassGo itself is not installed, started or changed by this step.
Effects: read, write
Band: unmeasured

```bash
"$BASHY" skill add .
```

### run
Run the `session` launcher with `ARGS`, split with shell quoting and never evaluated. Example: `ARGS='request GET /api/account/list --jar a'`. Default: the launcher's status.
Effects: read, write, exec, net
Band: unmeasured

```bash
mapfile -d '' -t argv < <(printf '%s' "${ARGS:-status --json}" | xargs printf '%s\0')
"${SHAPEWARE_BIN:-.shapeware/bin}/session" "${argv[@]}"
```

### serve
Start the app on a fresh state folder of this user and print its address, `http://127.0.0.1:PORT/`. Starting it again prints the same address.
Effects: read, write, exec, net
Band: unmeasured

```bash
"${SHAPEWARE_BIN:-.shapeware/bin}/session" serve
```

### stop
Stop this user's app. Exits 0 when none is running. The state folder is kept.
Effects: read, write, exec
Band: unmeasured

```bash
"${SHAPEWARE_BIN:-.shapeware/bin}/session" stop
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
Certify the built reference: 3 runs, a fresh HOME per run, loopback only. `CANDIDATE=<session launcher>` evaluates another implementation against the reference.
Effects: read, write, exec, net
Band: none

```bash
set -eu
ref="$(cd "${SHAPEWARE_BIN:-.shapeware/bin}" && pwd -P)/session"
mkdir -p evidence
${CONFORM:-"$BASHY" conform} cert --contract CONTRACT.md --reference-cmd "$ref" --candidate-cmd "${CANDIDATE:-$ref}" --bin session --runs 3 --dir "$(pwd -P)" --fresh-home --timeout 120s --out evidence/cert.json
```

### mutate
Mutation-test the contract against the built reference, a fresh HOME per run, loopback only. Size: one contract run per mutant (141 assertions; each run starts the app twice and runs 5 pinned go tests); `SHARDS=N SHARD=K` runs one shard, and four shards run side by side; the measured count and time are in `evidence/README.md`.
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
cp -R "$(pwd -P)" "$tmp/shell-session"
rm -rf "$tmp/shell-session/.shapeware" "$tmp/shell-session/evidence"
cd "$tmp/shell-session"
"$BASHY" dag -f dag.md source && "$BASHY" dag -f dag.md build && "$BASHY" dag -f dag.md test
```
