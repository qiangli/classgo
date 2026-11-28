#!/bin/sh
# checkin launcher: runs the ClassGo Check-in app (the reference, or a
# candidate) for the checks of this folder (shapeware spec §4.3b, §6).
# The dag.md build step compiles the app into the bin folder and writes a
# wrapper `checkin` that sets LAUNCHER_IMPL (the implementation it built)
# and LAUNCHER_APP (the compiled binary) and execs this file.
#
# Verbs (CONTRACT.md, "Commands", is the specification):
#   serve [--pin-mode off|center]   start the app when none runs; print its address
#   status --json                   whether it runs, its address and PIN mode
#   request METHOD PATH [JSON-BODY] [--cloud]
#                                   send one request; print "STATUS TYPE", and
#                                   for a JSON reply a second line: the body,
#                                   compact, keys sorted (jq -cS)
#   stop                            stop it; print "stopped" or "not running"
#   gotest PKG NAME                 run one pinned go test; "PASS NAME" or "FAIL NAME"
#
# Everything the app reads or writes lives in one state folder,
# $CHECKIN_STATE, by default checkin-shapeware-UID under ${TMPDIR:-/tmp} (a
# temp folder, never the user's HOME): a HOME of its own, a working directory
# holding the only config.json the app sees, the data folder seeded with a
# copy of the implementation's synthetic sample (data/csv.example) plus this
# folder's synthetic additions (scripts/seed/), the SQLite file, and the
# backup, export and report folders. The launcher never reads ~/.classgo, a repository config.json, a
# real data folder or a credential, and it never logs in.
set -u
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}
tmpdir=${TMPDIR:-/tmp}
state=${CHECKIN_STATE:-${tmpdir%/}/checkin-shapeware-$(id -u)}
seed=$(cd "$(dirname "$0")/seed" && pwd -P) || { echo "error: no seed folder beside the launcher" >&2; exit 1; }

running() {
  [ -f "$state/pid" ] && kill -0 "$(cat "$state/pid")" 2>/dev/null
}

usage() {
  echo "usage: checkin serve [--pin-mode off|center] | status --json | request METHOD PATH [JSON-BODY] [--cloud] | stop | gotest PKG NAME" >&2
  exit 2
}

case ${1:-} in
serve)
  mode=off
  if [ $# -eq 3 ] && [ "$2" = --pin-mode ]; then
    mode=$3
  elif [ $# -ne 1 ]; then
    usage
  fi
  case $mode in off | center) ;; *)
    echo "error: unknown PIN mode: $mode (use off or center)" >&2
    exit 1
    ;;
  esac
  if running; then
    echo "http://127.0.0.1:$(cat "$state/port")/"
    exit 0
  fi
  app=${LAUNCHER_APP:?LAUNCHER_APP is not set (run the build step)}
  mkdir -p "$state/home" "$state/run" "$state/data/csv" "$state/backups" "$state/exports" "$state/reports"
  # Seed once: a stop keeps the data folder and the database.
  if [ ! -f "$state/seeded" ]; then
    cp "$impl"/data/csv.example/*.csv "$state/data/csv/" || exit 1
    cat "$seed/students.csv" >>"$state/data/csv/students.csv" || exit 1
    : >"$state/seeded"
  fi
  # The only config the app sees: in its working directory, PIN mode explicit,
  # no administrators, no outpost block.
  printf '{\n  "app_name": "ClassGo",\n  "pin_mode": "%s",\n  "administrators": []\n}\n' "$mode" >"$state/run/config.json"
  tries=0
  while [ $tries -lt 5 ]; do
    tries=$((tries + 1))
    # A random port from /dev/urandom: two launchers started in the same second
    # must not pick the same one (awk's srand() seeds with the time in seconds).
    port=$(( 20000 + $(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 40000 ))
    curl -s -o /dev/null --max-time 1 "http://127.0.0.1:$port/" && continue # taken
    : >"$state/log"
    rm -f "$state/pid.new"
    # The child records its own process id, then becomes the app. /bin/sh by
    # path: a shell found on PATH may run exec as a child process, and the
    # recorded id would then not be the app's (the stops below also end any
    # child of the recorded process, for the same reason).
    HOME="$state/home" /bin/sh -c 'cd "$1" && echo $$ >"$2" && shift 2 && exec "$@"' sh \
      "$state/run" "$state/pid.new" "$app" --data-dir "$state/data" --db "$state/classgo.db" \
      --backup-dir "$state/backups" --export-dir "$state/exports" --report-dir "$state/reports" \
      --port "$port" </dev/null >>"$state/log" 2>&1 &
    n=0
    while [ ! -s "$state/pid.new" ] && [ $n -lt 300 ]; do
      sleep 0.1
      n=$((n + 1))
    done
    pid=$(cat "$state/pid.new" 2>/dev/null)
    rm -f "$state/pid.new"
    [ -n "$pid" ] || break
    n=0
    while [ $n -lt 600 ]; do  # up to about a minute on a loaded host
      kill -0 "$pid" 2>/dev/null || break
      code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 1 "http://127.0.0.1:$port/api/version")
      if [ "$code" = 200 ]; then
        echo "$pid" >"$state/pid"
        echo "$port" >"$state/port"
        echo "$mode" >"$state/mode"
        # The synthetic task items of scripts/seed/, once, into the database
        # the app has just created and seeded with its own sample items.
        if [ ! -f "$state/seeded-db" ]; then
          sqlite3 -cmd ".timeout 5000" "$state/classgo.db" <"$seed/task_items.sql" || {
            echo "error: seeding the task items failed" >&2
            exit 1
          }
          : >"$state/seeded-db"
        fi
        # Watchdog: stop the app when its state folder goes away, or after
        # 30 minutes, so a run that never calls stop leaves nothing behind.
        (
          t=0
          while [ $t -lt 900 ] && [ -f "$state/pid" ] && kill -0 "$pid" 2>/dev/null; do
            sleep 2
            t=$((t + 1))
          done
          pkill -P "$pid" 2>/dev/null; kill "$pid" 2>/dev/null
        ) >/dev/null 2>&1 &
        echo "http://127.0.0.1:$port/"
        exit 0
      fi
      sleep 0.1
      n=$((n + 1))
    done
    pkill -P "$pid" 2>/dev/null; kill "$pid" 2>/dev/null
    wait "$pid" 2>/dev/null
    grep -q 'address already in use' "$state/log" || break
  done
  echo "error: the app did not start (log: $state/log)" >&2
  exit 1
  ;;
status)
  [ $# -eq 2 ] && [ "$2" = --json ] || usage
  if running; then
    printf '{"pin_mode":"%s","running":true,"schema_version":"classgo-checkin-launcher-v1","url":"http://127.0.0.1:%s/"}\n' "$(cat "$state/mode")" "$(cat "$state/port")"
  else
    printf '{"running":false,"schema_version":"classgo-checkin-launcher-v1"}\n'
  fi
  ;;
request)
  shift
  cloud=false
  set -- "$@" end
  method="" path="" body="" n=0
  while [ "$1" != end ]; do
    case $1 in
    --cloud) cloud=true ;;
    *)
      n=$((n + 1))
      case $n in 1) method=$1 ;; 2) path=$1 ;; 3) body=$1 ;; *) usage ;; esac
      ;;
    esac
    shift
  done
  [ $n -ge 2 ] || usage
  case $path in /*) ;; *) usage ;; esac
  running || {
    echo "error: the app is not running (start it with: checkin serve)" >&2
    exit 1
  }
  port=$(cat "$state/port")
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/checkin-req.XXXXXX")
  if [ "$method" = HEAD ]; then
    set -- -s -o "$tmp/body" -D "$tmp/head" --max-time 10 --head
  else
    set -- -s -o "$tmp/body" -D "$tmp/head" --max-time 10 -X "$method"
  fi
  [ $cloud = true ] && set -- "$@" -H 'X-Forwarded-Prefix: /cloud'
  [ -n "$body" ] && set -- "$@" -H 'Content-Type: application/json' --data-binary "$body"
  if ! curl "$@" "http://127.0.0.1:$port$path"; then
    rm -rf "$tmp"
    echo "error: no reply from the app" >&2
    exit 1
  fi
  status=$(awk 'NR == 1 { print $2 }' "$tmp/head")
  type=$(awk 'tolower($1) == "content-type:" { sub(/;.*/, "", $2); gsub(/\r/, "", $2); print tolower($2) }' "$tmp/head" | tail -n 1)
  echo "$status ${type:--}"
  case $status in 3??)
    loc=$(awk 'tolower($1) == "location:" { gsub(/\r/, "", $2); print $2 }' "$tmp/head" | tail -n 1)
    echo "-> ${loc:--}"
    ;;
  esac
  if [ "$type" = application/json ] && [ "$method" != HEAD ]; then
    jq -cS . "$tmp/body" 2>/dev/null || echo "error: the reply is not JSON"
  fi
  rm -rf "$tmp"
  ;;
stop)
  [ $# -eq 1 ] || usage
  if running; then
    pid=$(cat "$state/pid")
    pkill -P "$pid" 2>/dev/null; kill "$pid" 2>/dev/null
    n=0
    while kill -0 "$pid" 2>/dev/null && [ $n -lt 100 ]; do
      sleep 0.1
      n=$((n + 1))
    done
    pkill -9 -P "$pid" 2>/dev/null; kill -9 "$pid" 2>/dev/null
    rm -f "$state/pid"
    echo stopped
  else
    rm -f "$state/pid"
    echo "not running"
  fi
  ;;
gotest)
  [ $# -eq 3 ] || { echo "usage: gotest PKG NAME" >&2; exit 2; }
  pkg=$2 name=$3
  # PKG: "." or a clean ./path of the implementation (letters, digits, "_",
  # "-", "." inside names); never a pattern ("..."), never "..", no empty or
  # "." segment after the first. NAME: one top-level test, ^Test[A-Za-z0-9_]+$.
  # Anything else is refused with exit 2 and runs nothing.
  ok_pkg=false
  case $pkg in
    .) ok_pkg=true ;;
    ./*)
      rest=${pkg#./}
      if printf '%s\n' "$rest" | grep -Eq '^[A-Za-z0-9_-][A-Za-z0-9_.-]*(/[A-Za-z0-9_-][A-Za-z0-9_.-]*)*$'; then
        case /$rest/ in */../* | *...* | */./*) ;; *) ok_pkg=true ;; esac
      fi
      ;;
  esac
  [ $ok_pkg = true ] || { echo "error: gotest takes one package, . or ./path (got: $pkg)" >&2; exit 2; }
  printf '%s\n' "$name" | grep -Eq '^Test[A-Za-z0-9_]+$' || { echo "error: gotest takes one top-level test name, Test[A-Za-z0-9_]+ (got: $name)" >&2; exit 2; }
  # The tests run in the snapshot of the implementation the build step made
  # (LAUNCHER_TESTSRC), so files they write (ClassGo's tests write a
  # config.json) never land in the implementation. -v so a run that matched
  # no test is a FAIL: exactly one "--- PASS: NAME" line must be reported.
  src=${LAUNCHER_TESTSRC:?LAUNCHER_TESTSRC is not set (run the build step)}
  log=$(cd "$src" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  passes=$(printf '%s\n' "$log" | grep -c "^--- PASS: ${name} ")
  others=$(printf '%s\n' "$log" | grep -E '^--- (PASS|FAIL|SKIP): ' | grep -vc "^--- PASS: ${name} ")
  if [ $rc -eq 0 ] && [ "$passes" -eq 1 ] && [ "$others" -eq 0 ]; then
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
