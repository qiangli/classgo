#!/bin/sh
# backup-restore launcher: drives ClassGo's backup export and restore (the
# reference, or a candidate) for the checks of this folder (shapeware spec
# §4.3b, §6). The dag.md build step compiles this folder's harness against
# the implementation into the bin folder and writes a wrapper
# `backup-restore` that sets LAUNCHER_IMPL (the implementation it built) and
# LAUNCHER_HARNESS (the compiled harness) and execs this file.
#
# Verbs (CONTRACT.md, "Commands", is the specification):
#   roundtrip FIXTURE   back up a synthetic temp database made from FIXTURE,
#                       restore it into a fresh one, print what came back
#   gotest PKG NAME     run one pinned go test; "PASS NAME" or "FAIL NAME"
#
# Every database, backup file and folder the harness makes lives under a
# fresh temporary folder that it removes on exit. The launcher never opens
# ~/.classgo, a repository config.json, a real data folder or a credential,
# never starts ClassGo, and needs no network.
set -u
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}

usage() {
  echo "usage: backup-restore roundtrip FIXTURE | gotest PKG NAME" >&2
  exit 2
}

case ${1:-} in
roundtrip)
  [ $# -eq 2 ] || usage
  harness=${LAUNCHER_HARNESS:?LAUNCHER_HARNESS is not set (run the build step)}
  exec "$harness" roundtrip "$2"
  ;;
gotest)
  [ $# -eq 3 ] || { echo "usage: gotest PKG NAME" >&2; exit 2; }
  pkg=$2 name=$3
  # NAME is one top-level test: Test and then letters, digits or "_", so
  # it can never be a regular expression that matches other tests.
  case $name in
    Test*) ;;
    *) echo "FAIL $name"; exit 1 ;;
  esac
  case ${name#Test} in
    "" | *[!A-Za-z0-9_]*) echo "FAIL $name"; exit 1 ;;
  esac
  # One package inside the implementation: "." or "./" and a clean path,
  # with no empty, "." or ".." segment and no "..." pattern.
  case $pkg in
    .) ;;
    ./*)
      case /${pkg#./}/ in
        *//* | */./* | */../* | *...*) echo "FAIL $name"; exit 1 ;;
      esac
      ;;
    *) echo "FAIL $name"; exit 1 ;;
  esac
  # -v so a run that matched no test ("no tests to run", exit 0) is a FAIL:
  # the named test itself must report "--- PASS: NAME", exactly once.
  log=$(cd "$impl" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  passes=$(printf '%s\n' "$log" | grep -c -- "^--- PASS: ${name} ")
  others=$(printf '%s\n' "$log" | grep -c -- "^--- ")
  if [ $rc -eq 0 ] && [ "$passes" -eq 1 ] && [ "$others" -eq 1 ]; then
    echo "PASS $name"
    exit 0
  fi
  # The go test log is not printed: the judge reads stdout and stderr
  # together. Rerun the go test command by hand to see why it failed.
  echo "FAIL $name"
  exit 1
  ;;
*)
  usage
  ;;
esac
