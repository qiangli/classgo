#!/bin/sh
# Launcher of the schedule-timeoff surface (shapeware spec §4.3b, §6).
# The dag.md build step writes a wrapper, `timeoff`, into the bin folder; it
# sets LAUNCHER_IMPL (the implementation it built), LAUNCHER_HARNESS (the
# harness binary it compiled), LAUNCHER_TESTSRC (the snapshot of the
# implementation the pinned go tests run in) and the Go cache variables, then
# execs this file.
#
# Verbs (CONTRACT.md, "Commands", is the specification):
#   run SCENARIO                        the scenario's requests, in order, on one fresh temp database
#   request CALLER METHOD PATH [BODY]   one request on a fresh, empty temp database
#   gotest PKG NAME                     run one pinned go test; "PASS NAME" or "FAIL NAME"
#
# The harness makes its own temporary directory (under TMPDIR) for the SQLite
# file and removes it on exit. It serves no port: every request is sent
# in-process. Nothing here reads ~/.classgo, a repository config.json, a real
# data folder or a credential, or reaches the network.
set -u
export BASHY_HINTS=off
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}

case ${1:-} in
gotest)
  [ $# -eq 3 ] || { echo "usage: timeoff run SCENARIO | request CALLER METHOD PATH [BODY] | gotest PKG NAME" >&2; exit 2; }
  pkg=$2 name=$3
  # Shapeware spec §6: NAME is one top-level test, ^Test[A-Za-z0-9_]+$, so it
  # is also a literal regular expression; PKG is "." or "./" and a clean
  # relative path (no empty, "." or ".." segment, no "..." pattern), so it
  # names exactly one package inside the implementation. Anything else is
  # "FAIL NAME" with exit 1, before go runs.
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
  # The tests run in the snapshot of the implementation that the build step
  # made (LAUNCHER_TESTSRC), so a file they write (ClassGo's root tests write
  # a config.json) never lands in the implementation.
  src=${LAUNCHER_TESTSRC:?LAUNCHER_TESTSRC is not set (run the build step)}
  # The package directory must resolve inside the snapshot: a symlink out of
  # it is a FAIL.
  root=$(cd "$src" && pwd -P) && dir=$(cd "$src/$pkg" 2>/dev/null && pwd -P) || { echo "FAIL $name"; exit 1; }
  case $dir/ in "$root"/*) ;; *) echo "FAIL $name"; exit 1 ;; esac
  mods_before=$(cd "$src" && cat go.mod go.sum 2>/dev/null | cksum)
  # -v so a run that matched no test ("no tests to run", exit 0) is a FAIL:
  # exactly one top-level result line, "--- PASS: NAME (", and no other
  # top-level result line (subtests are indented).
  log=$(cd "$src" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  mods_after=$(cd "$src" && cat go.mod go.sum 2>/dev/null | cksum)
  passes=$(printf '%s\n' "$log" | grep -c "^--- PASS: ${name} (")
  others=$(printf '%s\n' "$log" | grep -E '^--- (PASS|FAIL|SKIP): ' | grep -vc "^--- PASS: ${name} (")
  if [ $rc -eq 0 ] && [ "$passes" -eq 1 ] && [ "$others" -eq 0 ] && [ "$mods_before" = "$mods_after" ]; then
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
