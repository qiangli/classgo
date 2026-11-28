#!/bin/sh
# Launcher of the platform-upgrade-migration surface (shapeware spec §4.3b, §6).
# The dag.md build step writes a wrapper, `migration`, into the bin folder; it
# sets LAUNCHER_IMPL (the implementation it built), LAUNCHER_HARNESS (the
# harness binary it compiled) and the Go cache variables, then execs this file.
#
# Verbs (CONTRACT.md, "Commands"):
#   upgrade FIXTURE     the production boot order on a temp SQLite loaded from FIXTURE
#   remigrate FIXTURE   the same, then MigrateDB again (the next start)
#   fresh               an empty database through the same boot order
#   gotest PKG NAME     run one pinned go test; "PASS NAME" or "FAIL NAME"
#
# The harness makes its own temporary directory (under TMPDIR) for the SQLite
# file and removes it on exit. Nothing here reads ~/.classgo, a repository
# config.json, a real data folder or a credential, or reaches the network.
set -u
export BASHY_HINTS=off
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}

case ${1:-} in
gotest)
  [ $# -eq 3 ] || { echo "usage: gotest PKG NAME" >&2; exit 2; }
  pkg=$2 name=$3
  # Shapeware spec §6: NAME is one top-level test, ^Test[A-Za-z0-9_]+$, so it
  # is also a literal regular expression; PKG is "." or "./" and a clean
  # relative path (no empty, "." or ".." segment, no "..." pattern), so it
  # names exactly one package inside the implementation. Anything else is
  # refused before go runs.
  if ! printf '%s\n' "$name" | grep -Eq '^Test[A-Za-z0-9_]+$' || [ "$(printf '%s\n' "$name" | wc -l)" -ne 1 ]; then
    echo "FAIL $name"; exit 1
  fi
  case $pkg in
    .) ;;
    ./*)
      rest=${pkg#./}
      if [ -z "$rest" ] || [ "$(printf '%s\n' "$pkg" | wc -l)" -ne 1 ] || ! printf '%s\n' "$rest" | grep -Eq '^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$'; then
        echo "FAIL $name"; exit 1
      fi
      ;;
    *) echo "FAIL $name"; exit 1 ;;
  esac
  # -v so a run that matched no test ("no tests to run", exit 0) is a FAIL:
  # exactly one top-level "--- PASS: NAME (" line, and no "--- FAIL".
  log=$(cd "$impl" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  passes=$(printf '%s\n' "$log" | grep -c "^--- PASS: ${name} (")
  if [ $rc -eq 0 ] && [ "$passes" -eq 1 ] && ! printf '%s\n' "$log" | grep -q -- '--- FAIL'; then
    echo "PASS $name"
    exit 0
  fi
  # The go test log is not printed: the judge reads stdout and stderr
  # together. Rerun the go test command by hand to see why it failed.
  echo "FAIL $name"
  exit 1
  ;;
*)
  harness=${LAUNCHER_HARNESS:?LAUNCHER_HARNESS is not set (run the build step)}
  exec "$harness" "$@"
  ;;
esac
