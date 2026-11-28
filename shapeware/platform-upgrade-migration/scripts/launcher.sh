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
  case $name in
    Test*) ;;
    *) echo "FAIL $name"; exit 1 ;;
  esac
  # -v so a run that matched no test ("no tests to run", exit 0) is a FAIL:
  # the named test itself must report "--- PASS: NAME".
  log=$(cd "$impl" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  if [ $rc -eq 0 ] && printf '%s\n' "$log" | grep -q "^--- PASS: ${name} "; then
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
