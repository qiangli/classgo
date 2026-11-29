#!/bin/sh
# shellframe launcher: runs the frame half of ClassGo's Shell (app A) for the
# checks of this folder (shapeware spec §4.3b, §6). The dag.md build step
# compiles the app with the e2efake sandbox admin (-tags e2efake) into the
# bin folder and writes a wrapper `shellframe` that sets LAUNCHER_IMPL (the
# implementation it built) and LAUNCHER_APP (the compiled binary) and execs
# this file.
#
# Verbs (CONTRACT.md, "Commands", is the specification):
#   serve                      start the app when none runs; print its address
#   status --json              whether it runs, and its address
#   login superadmin|student|teacher|parent
#                              sign in through the app's own login route and
#                              keep the session cookie in the state folder
#   request METHOD PATH [JSON-BODY] [--as NAME] [--cloud] [--sso EMAIL]
#           [--jq FILTER] [--raw]
#                              send one request; print "STATUS TYPE", "-> LOCATION"
#                              for a redirect, and the JSON body (jq -cS FILTER)
#   page PATH [--as NAME] [--cloud] [--sso EMAIL]
#                              GET an HTML page; print "STATUS TYPE" and the
#                              title, navigation entries and home tiles it shows
#   ws [--as NAME] [--cloud] [--sso EMAIL]
#                              WebSocket handshake on /api/v1/scheduler/ws
#   stop                       stop it; print "stopped" or "not running"
#
# Everything the app reads or writes lives in one state folder,
# $SHELLFRAME_STATE, by default shellframe-shapeware-UID under ${TMPDIR:-/tmp}
# (a temp folder, never the user's HOME): a HOME of its own, a working
# directory holding the only config.json the app sees, the data folder seeded
# with a copy of the implementation's synthetic sample (data/csv.example)
# plus this folder's synthetic additions (scripts/seed/), the SQLite file, the
# backup, export and report folders, and the per-state random secrets: the
# sandbox admin password (CLASSGO_E2E_FAKE_ADMIN_PASS), the synthetic users'
# password and the synthetic Outpost sso_secret. The launcher never reads
# ~/.classgo, a repository config.json, a real data folder or a credential;
# the only OS fact it uses is the name of the account running it (the e2efake
# sandbox admin is that account, with the random password above).
set -u
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}
tmpdir=${TMPDIR:-/tmp}
state=${SHELLFRAME_STATE:-${tmpdir%/}/shellframe-shapeware-$(id -u)}
seed=$(cd "$(dirname "$0")/seed" && pwd -P) || { echo "error: no seed folder beside the launcher" >&2; exit 1; }

# The synthetic people the launcher signs in (scripts/seed/ and data/csv.example).
student_email=nora.quinn@example.test
teacher_email=smith@example.com
parent_email=wei@example.com
admin_email=frame.admin@example.test
super_email=frame.super@example.test

running() {
  [ -f "$state/pid" ] && kill -0 "$(cat "$state/pid")" 2>/dev/null
}

usage() {
  echo "usage: shellframe serve | status --json | login superadmin|student|teacher|parent | request METHOD PATH [JSON-BODY] [--as NAME] [--cloud] [--sso EMAIL] [--jq FILTER] [--raw] | page PATH [--as NAME] [--cloud] [--sso EMAIL] | ws [--as NAME] [--cloud] [--sso EMAIL] | stop" >&2
  exit 2
}

randhex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

need_running() {
  running || {
    echo "error: the app is not running (start it with: shellframe serve)" >&2
    exit 1
  }
}

# send OUTDIR METHOD PATH BODY CLOUD SSO AS JAROUT RAW UPGRADE
# One curl call; leaves OUTDIR/head and OUTDIR/body. Returns 1 when no reply.
send() {
  out=$1 s_method=$2 s_path=$3 s_body=$4 s_cloud=$5 s_sso=$6 s_as=$7 s_jar=$8 s_raw=$9
  shift 9
  s_upgrade=$1
  port=$(cat "$state/port")
  set -- -s -o "$out/body" -D "$out/head" --max-time 10
  if [ "$s_method" = HEAD ]; then set -- "$@" --head; else set -- "$@" -X "$s_method"; fi
  [ "$s_raw" = true ] && set -- "$@" --path-as-is
  if [ -n "$s_sso" ]; then
    ts=$(date +%s)
    secret=$(cat "$state/sso_secret")
    sig=$(printf '%s\n%s\n%s\n%s' "$s_sso" "" "/cloud" "$ts" | openssl dgst -sha256 -hmac "$secret" -r | cut -d' ' -f1)
    set -- "$@" -H 'X-Forwarded-Prefix: /cloud' -H "Remote-User: $s_sso" -H "X-Periscope-User: $s_sso" \
      -H "X-Outpost-Identity-Ts: $ts" -H "X-Outpost-Identity-Sig: $sig"
  elif [ "$s_cloud" = true ]; then
    set -- "$@" -H 'X-Forwarded-Prefix: /cloud'
  fi
  if [ -n "$s_as" ]; then
    [ -f "$state/jar.$s_as" ] || {
      echo "error: not signed in as $s_as (run: shellframe login $s_as)" >&2
      return 2
    }
    set -- "$@" -b "$state/jar.$s_as"
  fi
  [ -n "$s_jar" ] && set -- "$@" -c "$s_jar"
  [ -n "$s_body" ] && set -- "$@" -H 'Content-Type: application/json' --data-binary "$s_body"
  if [ "$s_upgrade" = true ]; then
    set -- "$@" --http1.1 -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
      -H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' --max-time 2
  fi
  curl "$@" "http://127.0.0.1:$port$s_path"
  rc=$?
  # A WebSocket that upgraded keeps the connection open: curl ends on its
  # time limit (28) with the head already written.
  if [ $rc -ne 0 ] && ! { [ "$s_upgrade" = true ] && [ $rc -eq 28 ] && [ -s "$out/head" ]; }; then
    return 1
  fi
  return 0
}

head_status() { awk 'NR == 1 { print $2 }' "$1/head"; }
head_type() { awk 'tolower($1) == "content-type:" { sub(/;.*/, "", $2); gsub(/\r/, "", $2); print tolower($2) }' "$1/head" | tail -n 1; }
head_field() { awk -v f="$2" 'tolower($1) == f ":" { $1 = ""; sub(/^ /, ""); gsub(/\r/, ""); print }' "$1/head" | tail -n 1; }

# print_reply OUTDIR METHOD FILTER: the request verb's output.
print_reply() {
  status=$(head_status "$1")
  type=$(head_type "$1")
  echo "$status ${type:--}"
  case $status in 3??)
    loc=$(head_field "$1" location)
    echo "-> ${loc:--}"
    ;;
  esac
  if [ "$type" = application/json ] && [ "$2" != HEAD ]; then
    jq -cS "$3" "$1/body" 2>/dev/null || echo "error: the reply is not JSON"
  fi
}

# parse_opts: shared option parsing for request, page and ws. Positional
# arguments are left in pos1..pos3 (count in npos).
parse_opts() {
  o_cloud=false o_sso="" o_as="" o_jq=. o_raw=false npos=0 pos1="" pos2="" pos3=""
  while [ $# -gt 0 ]; do
    case $1 in
    --cloud) o_cloud=true ;;
    --raw) o_raw=true ;;
    --as)
      [ $# -ge 2 ] || usage
      o_as=$2
      shift
      case $o_as in superadmin | student | teacher | parent) ;; *) echo "error: unknown user: $o_as (use superadmin, student, teacher or parent)" >&2; exit 1 ;; esac
      ;;
    --sso)
      [ $# -ge 2 ] || usage
      o_sso=$2
      shift
      ;;
    --jq)
      [ $# -ge 2 ] || usage
      o_jq=$2
      shift
      ;;
    --*) usage ;;
    *)
      npos=$((npos + 1))
      case $npos in 1) pos1=$1 ;; 2) pos2=$1 ;; 3) pos3=$1 ;; *) usage ;; esac
      ;;
    esac
    shift
  done
}

case ${1:-} in
serve)
  [ $# -eq 1 ] || usage
  if running; then
    echo "http://127.0.0.1:$(cat "$state/port")/"
    exit 0
  fi
  app=${LAUNCHER_APP:?LAUNCHER_APP is not set (run the build step)}
  mkdir -p "$state/home" "$state/run" "$state/data/csv" "$state/backups" "$state/exports" "$state/reports"
  chmod 700 "$state"
  # Seed once: a stop keeps the data folder, the database and the secrets.
  if [ ! -f "$state/seeded" ]; then
    cp "$impl"/data/csv.example/*.csv "$state/data/csv/" || exit 1
    cat "$seed/students.csv" >>"$state/data/csv/students.csv" || exit 1
    (umask 077 && randhex 24 >"$state/admin_pass" && randhex 12 >"$state/user_pass" && randhex 32 >"$state/sso_secret") || exit 1
    : >"$state/seeded"
  fi
  # The only config the app sees: in its working directory. PIN mode off;
  # two synthetic administrators known by email, a plain admin and a
  # superadmin (neither is an OS account here: they can only arrive through
  # the cloud sign-in); the Outpost trusted-header SSO on with this state
  # folder's random secret. The process owner is superadmin by rule.
  printf '{\n  "app_name": "ClassGo",\n  "pin_mode": "off",\n  "administrators": [\n    {"username": "frameadmin", "email": "%s", "role": "admin"},\n    {"username": "framesuper", "email": "%s", "role": "superadmin"}\n  ],\n  "outpost": {"sso": true, "sso_secret": "%s"}\n}\n' \
    "$admin_email" "$super_email" "$(cat "$state/sso_secret")" >"$state/run/config.json"
  tries=0
  while [ $tries -lt 5 ]; do
    tries=$((tries + 1))
    port=$(( 20000 + $(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 40000 ))
    curl -s -o /dev/null --max-time 1 "http://127.0.0.1:$port/" && continue # taken
    : >"$state/log"
    rm -f "$state/pid.new"
    HOME="$state/home" CLASSGO_E2E_FAKE_ADMIN_PASS="$(cat "$state/admin_pass")" /bin/sh -c 'cd "$1" && echo $$ >"$2" && shift 2 && exec "$@"' sh \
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
    while [ $n -lt 600 ]; do
      kill -0 "$pid" 2>/dev/null || break
      code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 1 "http://127.0.0.1:$port/api/version")
      if [ "$code" = 200 ]; then
        echo "$pid" >"$state/pid"
        echo "$port" >"$state/port"
        rm -f "$state"/jar.*
        # The synthetic users get a password once, through the app's own
        # first-time setup (POST /api/login, action "setup").
        if [ ! -f "$state/seeded-users" ]; then
          pass=$(cat "$state/user_pass")
          for email in "$student_email" "$teacher_email" "$parent_email"; do
            ok=$(curl -s --max-time 10 -H 'Content-Type: application/json' \
              --data-binary "{\"action\":\"setup\",\"email\":\"$email\",\"password\":\"$pass\"}" \
              "http://127.0.0.1:$port/api/login" | jq -r .ok 2>/dev/null)
            [ "$ok" = true ] || {
              echo "error: setting up the synthetic user $email failed" >&2
              exit 1
            }
          done
          : >"$state/seeded-users"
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
    printf '{"running":true,"schema_version":"classgo-shellframe-launcher-v1","url":"http://127.0.0.1:%s/"}\n' "$(cat "$state/port")"
  else
    printf '{"running":false,"schema_version":"classgo-shellframe-launcher-v1"}\n'
  fi
  ;;
login)
  [ $# -eq 2 ] || usage
  case $2 in
  superadmin)
    lpath=/admin/api/login
    body=$(jq -cn --arg u "$(id -un)" --arg p "$(cat "$state/admin_pass" 2>/dev/null)" '{username: $u, password: $p}')
    ;;
  student | teacher | parent)
    lpath=/api/login
    eval "email=\$${2}_email"
    body=$(jq -cn --arg e "$email" --arg p "$(cat "$state/user_pass" 2>/dev/null)" '{action: "login", email: $e, password: $p}')
    ;;
  *) echo "error: unknown user: $2 (use superadmin, student, teacher or parent)" >&2; exit 1 ;;
  esac
  need_running
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/shellframe-req.XXXXXX")
  rm -f "$state/jar.$2"
  if ! send "$tmp" POST "$lpath" "$body" false "" "" "$state/jar.$2" false false; then
    rm -rf "$tmp"
    echo "error: no reply from the app" >&2
    exit 1
  fi
  print_reply "$tmp" POST .
  rm -rf "$tmp"
  ;;
request)
  shift
  parse_opts "$@"
  [ $npos -ge 2 ] || usage
  case $pos2 in /*) ;; *) usage ;; esac
  need_running
  case $pos2 in *@job:*)
    # @job:NAME stands for the id of the scheduler job NAME (ids are random
    # per start); looked up with the superadmin session, whoever asks.
    jname=${pos2#*@job:}
    jname=${jname%%/*}
    [ -f "$state/jar.superadmin" ] || { echo "error: @job:NAME needs a superadmin session (run: shellframe login superadmin)" >&2; exit 1; }
    jid=$(curl -s --max-time 10 -b "$state/jar.superadmin" "http://127.0.0.1:$(cat "$state/port")/api/v1/scheduler/jobs" |
      jq -r --arg n "$jname" '.[] | select(.name == $n) | .id' 2>/dev/null | head -n 1)
    [ -n "$jid" ] || { echo "error: no scheduler job named $jname" >&2; exit 1; }
    pos2=$(printf '%s' "$pos2" | sed "s|@job:$jname|$jid|")
    ;;
  esac
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/shellframe-req.XXXXXX")
  send "$tmp" "$pos1" "$pos2" "$pos3" "$o_cloud" "$o_sso" "$o_as" "" "$o_raw" false
  rc=$?
  if [ $rc -ne 0 ]; then
    rm -rf "$tmp"
    [ $rc -eq 2 ] && exit 1
    echo "error: no reply from the app" >&2
    exit 1
  fi
  print_reply "$tmp" "$pos1" "$o_jq"
  rm -rf "$tmp"
  ;;
page)
  shift
  parse_opts "$@"
  [ $npos -eq 1 ] || usage
  case $pos1 in /*) ;; *) usage ;; esac
  need_running
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/shellframe-req.XXXXXX")
  send "$tmp" GET "$pos1" "" "$o_cloud" "$o_sso" "$o_as" "" false false
  rc=$?
  if [ $rc -ne 0 ]; then
    rm -rf "$tmp"
    [ $rc -eq 2 ] && exit 1
    echo "error: no reply from the app" >&2
    exit 1
  fi
  print_reply "$tmp" GET .
  if [ "$(head_type "$tmp")" = text/html ]; then
    b="$tmp/body"
    title=$(tr '\n' ' ' <"$b" | sed -n 's:.*<title>\([^<]*\)</title>.*:\1:p' | sed 's/^ *//; s/ *$//')
    [ -n "$title" ] && echo "title: $title"
    nav=$(grep -o 'id="nav-[^"]*"[^>]*title="[^"]*"' "$b" | sed 's/.*title="//; s/"$//' | paste -sd, - | sed 's/,/, /g')
    [ -n "$nav" ] && echo "nav: $nav"
    # A directory listing of the file server: its entries.
    if grep -q '^<pre>$' "$b"; then
      echo "listing: $(grep -o '<a href="[^"]*">' "$b" | sed 's/<a href="//; s/">$//' | paste -sd, - | sed 's/,/, /g')"
    fi
    # The home page's app registry (templates/home.html, const APPS), as the
    # page's own script evaluates it: the Profile tile needs an entity, the
    # admin tiles need isAdmin, and a lanOnly tile is greyed out ("local
    # network only") when the page's BASE is not "/" (a cloud-tunnel request).
    if grep -q 'const APPS = \[' "$b"; then
      awk '
        /const entityID = / { s = $0; sub(/.*const entityID = \x27/, "", s); sub(/\x27.*/, "", s); entity = s }
        /const isAdmin = / { admin = ($0 ~ /= true/) }
        /const BASE = / { s = $0; sub(/.*const BASE = "/, "", s); sub(/".*/, "", s); gsub(/\\/, "", s); cloud = (s != "/") }
        /const APPS = \[/ { inapps = 1; cond = ""; next }
        inapps && /^[ \t]*\];/ { inapps = 0 }
        inapps {
          line = $0
          c = cond
          if (line ~ /\.\.\.\(entityID \?/) { c = "entity"; if (line !~ /\] : \[\]\)/) cond = "entity" }
          if (line ~ /\.\.\.\(isAdmin \?/) { c = "admin"; if (line !~ /\] : \[\]\)/) cond = "admin" }
          if (line ~ /^[ \t]*\] : \[\]\),/) { cond = ""; next }
          if (line !~ /label: \x27/) next
          if (c == "entity" && entity == "") next
          if (c == "admin" && !admin) next
          l = line; sub(/.*label: \x27/, "", l); sub(/\x27.*/, "", l)
          if (line ~ /lanOnly: true/ && cloud) l = l " (local network only)"
          out = out (out == "" ? "" : ", ") l
        }
        END { print "tiles: " out }
      ' "$b"
    fi
  fi
  rm -rf "$tmp"
  ;;
ws)
  shift
  parse_opts "$@"
  [ $npos -eq 0 ] || usage
  need_running
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/shellframe-req.XXXXXX")
  send "$tmp" GET /api/v1/scheduler/ws "" "$o_cloud" "$o_sso" "$o_as" "" false true
  rc=$?
  if [ $rc -ne 0 ]; then
    rm -rf "$tmp"
    [ $rc -eq 2 ] && exit 1
    echo "error: no reply from the app" >&2
    exit 1
  fi
  status=$(head_status "$tmp")
  if [ "$status" = 101 ]; then
    echo "101 upgrade: $(head_field "$tmp" upgrade | tr 'A-Z' 'a-z')"
  else
    print_reply "$tmp" GET .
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
    rm -f "$state/pid" "$state"/jar.*
    echo stopped
  else
    rm -f "$state/pid"
    echo "not running"
  fi
  ;;
*)
  usage
  ;;
esac
