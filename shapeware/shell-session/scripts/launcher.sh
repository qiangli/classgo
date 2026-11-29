#!/bin/sh
# session launcher: runs ClassGo (the reference, or a candidate) for the
# checks of the shell-session surface (shapeware spec §4.3b, §6): logins,
# sessions, the account switcher, admin role resolution, Outpost
# trusted-header SSO and the access-control middleware.
# The dag.md build step compiles the app with -tags e2efake (the sandbox
# admin authenticator, internal/auth/fake_e2e.go) into the bin folder and
# writes a wrapper `session` that sets LAUNCHER_IMPL (the implementation it
# built) and LAUNCHER_APP (the compiled binary) and execs this file.
#
# Verbs (CONTRACT.md, "Commands", is the specification):
#   serve                           start the app when none runs; print its address
#   status --json                   whether it runs and its address
#   request METHOD PATH [BODY] [options]
#                                   send one request; print "STATUS TYPE", then
#                                   the redirect target, the cookies set, the
#                                   asked-for headers and the JSON body
#   stop                            stop it; print "stopped" or "not running"
#   gotest PKG NAME                 run one pinned go test; "PASS NAME" or "FAIL NAME"
#
# Everything the app reads or writes lives in one state folder,
# $SESSION_STATE, by default session-shapeware-UID under ${TMPDIR:-/tmp} (a
# temp folder, never the user's HOME): a HOME of its own, a working
# directory holding the only config.json the app sees (synthetic
# administrators and a random synthetic sso_secret made here), the data
# folder seeded with a copy of the implementation's synthetic sample
# (data/csv.example) plus this folder's synthetic additions (scripts/seed/),
# the SQLite file, cookie jars, and the backup, export and report folders.
# The admin password is a random value made per state folder and handed to
# the sandbox authenticator through CLASSGO_E2E_FAKE_ADMIN_PASS; the
# operating system is never asked. The launcher never reads ~/.classgo, a
# repository config.json, a real data folder or a credential.
set -u
impl=${LAUNCHER_IMPL:?LAUNCHER_IMPL is not set (run the build step)}
tmpdir=${TMPDIR:-/tmp}
state=${SESSION_STATE:-${tmpdir%/}/session-shapeware-$(id -u)}
seed=$(cd "$(dirname "$0")/seed" && pwd -P) || { echo "error: no seed folder beside the launcher" >&2; exit 1; }
owner=$(id -un)
owner_uc=$(printf '%s' "$owner" | tr '[:lower:]' '[:upper:]')

running() {
  [ -f "$state/pid" ] && kill -0 "$(cat "$state/pid")" 2>/dev/null
}

usage() {
  echo "usage: session serve | status --json | request METHOD PATH [JSON-BODY] [--jar NAME] [--cookie TEXT] [--cloud] [--sso EMAIL | --sso-bad EMAIL | --sso-stale EMAIL | --sso-unsigned EMAIL] [--groups G] [--headers] [--has TEXT]... | stop | gotest PKG NAME" >&2
  exit 2
}

randhex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

# sub_out: the owner's account name, as the app echoes it, becomes {OWNER}
# (and its upper-case spelling {OWNER_UC}); committed outputs name no account.
sub_out() {
  awk -v o="$owner" -v u="$owner_uc" '
    function rep(s, f, t,   out, i) {
      out = ""
      while ((i = index(s, f)) > 0) { out = out substr(s, 1, i - 1) t; s = substr(s, i + length(f)) }
      return out s
    }
    { line = $0; if (u != o) line = rep(line, u, "{OWNER_UC}"); print rep(line, o, "{OWNER}") }'
}

case ${1:-} in
serve)
  [ $# -eq 1 ] || usage
  if running; then
    echo "http://127.0.0.1:$(cat "$state/port")/"
    exit 0
  fi
  case $owner in *[!A-Za-z0-9._-]*)
    echo "error: the process owner's name has characters the synthetic config cannot hold: run as a plain account" >&2
    exit 1
    ;;
  esac
  app=${LAUNCHER_APP:?LAUNCHER_APP is not set (run the build step)}
  mkdir -p "$state/home" "$state/run" "$state/data/csv" "$state/backups" "$state/exports" "$state/reports" "$state/jars"
  chmod 700 "$state"
  # Seed once: a stop keeps the data folder, the database and the secrets.
  if [ ! -f "$state/seeded" ]; then
    cp "$impl"/data/csv.example/*.csv "$state/data/csv/" || exit 1
    cat "$seed/students.csv" >>"$state/data/csv/students.csv" || exit 1
    randhex 16 >"$state/adminpass"
    randhex 32 >"$state/sso_secret"
    chmod 600 "$state/adminpass" "$state/sso_secret"
    : >"$state/seeded"
  fi
  # The only config the app sees: in its working directory. Synthetic
  # administrators (the process owner with an email alias; a plain admin and
  # a superadmin who are not the process owner) and the synthetic secret.
  cat >"$state/run/config.json" <<EOF
{
  "app_name": "ClassGo",
  "pin_mode": "off",
  "administrators": [
    { "username": "$owner", "email": "Owner.Admin@Example.test", "role": "superadmin" },
    { "username": "pat", "email": "pat.admin@example.test", "role": "admin" },
    { "username": "sasha", "email": "smith@example.com", "role": "superadmin" }
  ],
  "outpost": { "sso": true, "sso_secret": "$(cat "$state/sso_secret")" }
}
EOF
  chmod 600 "$state/run/config.json"
  tries=0
  while [ $tries -lt 5 ]; do
    tries=$((tries + 1))
    port=$(( 20000 + $(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 40000 ))
    curl -s -o /dev/null --max-time 1 "http://127.0.0.1:$port/" && continue # taken
    : >"$state/log"
    rm -f "$state/pid.new"
    HOME="$state/home" CLASSGO_E2E_FAKE_ADMIN_PASS="$(cat "$state/adminpass")" \
      /bin/sh -c 'unset CLASSGO_DISABLE_LOGIN_LIMITER APP_NAME; cd "$1" && echo $$ >"$2" && shift 2 && exec "$@"' sh \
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
    printf '{"running":true,"schema_version":"classgo-session-launcher-v1","url":"http://127.0.0.1:%s/"}\n' "$(cat "$state/port")"
  else
    printf '{"running":false,"schema_version":"classgo-session-launcher-v1"}\n'
  fi
  ;;
request)
  shift
  cloud=false jar="" cookie="" sso="" ssomode="" groups="" headers=false
  hasfile=$(mktemp "${TMPDIR:-/tmp}/session-has.XXXXXX")
  method="" path="" body="" n=0
  while [ $# -gt 0 ]; do
    case $1 in
    --cloud) cloud=true ;;
    --headers) headers=true ;;
    --jar | --cookie | --sso | --sso-bad | --sso-stale | --sso-unsigned | --groups | --has)
      [ $# -ge 2 ] || { rm -f "$hasfile"; usage; }
      case $1 in
      --jar)
        case $2 in *[!A-Za-z0-9_-]* | "") rm -f "$hasfile"; usage ;; esac
        jar=$2
        ;;
      --groups) groups=$2 ;;
      --cookie) cookie=$2 ;;
      --has) printf '%s\n' "$2" >>"$hasfile" ;;
      *) sso=$2 ssomode=${1#--} ;;
      esac
      shift
      ;;
    --*) rm -f "$hasfile"; usage ;;
    *)
      n=$((n + 1))
      case $n in 1) method=$1 ;; 2) path=$1 ;; 3) body=$1 ;; *) rm -f "$hasfile"; usage ;; esac
      ;;
    esac
    shift
  done
  [ $n -ge 2 ] || { rm -f "$hasfile"; usage; }
  case $path in /*) ;; *) rm -f "$hasfile"; usage ;; esac
  running || {
    rm -f "$hasfile"
    echo "error: the app is not running (start it with: session serve)" >&2
    exit 1
  }
  port=$(cat "$state/port")
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/session-req.XXXXXX")
  mv "$hasfile" "$tmp/has"
  # Body placeholders: {PASS} is this state folder's sandbox admin password,
  # {OWNER} the process owner's account name, {OWNER_UC} its upper case.
  if [ -n "$body" ]; then
    pass=$(cat "$state/adminpass")
    printf '%s' "$body" | awk -v p="$pass" -v o="$owner" -v u="$owner_uc" '
      function rep(s, f, t,   out, i) {
        out = ""
        while ((i = index(s, f)) > 0) { out = out substr(s, 1, i - 1) t; s = substr(s, i + length(f)) }
        return out s
      }
      { s = rep($0, "{PASS}", p); s = rep(s, "{OWNER_UC}", u); s = rep(s, "{OWNER}", o); printf "%s", s }' >"$tmp/req"
  fi
  : >"$tmp/hdrs"
  if [ "$method" = HEAD ]; then
    set -- -s -o "$tmp/body" -D "$tmp/head" --max-time 10 --head
  else
    set -- -s -o "$tmp/body" -D "$tmp/head" --max-time 10 -X "$method"
  fi
  [ -n "$cookie" ] && echo "Cookie: $cookie" >>"$tmp/hdrs"
  [ -n "$jar" ] && set -- "$@" -b "$state/jars/$jar" -c "$state/jars/$jar"
  [ -n "$jar" ] && [ ! -f "$state/jars/$jar" ] && : >"$state/jars/$jar"
  prefix=/cloud
  if [ $cloud = true ] || [ -n "$sso" ]; then
    echo "X-Forwarded-Prefix: $prefix" >>"$tmp/hdrs"
  fi
  if [ -n "$sso" ]; then
    # The identity headers outpost stamps, signed as outpost signs them:
    # HMAC-SHA256 over user, role, prefix and timestamp, one per line.
    ts=$(date +%s)
    [ "$ssomode" = sso-stale ] && ts=$((ts - 300))
    secret=$(cat "$state/sso_secret")
    [ "$ssomode" = sso-bad ] && secret=$(randhex 32)
    {
      echo "Remote-User: $sso"
      echo "Remote-Email: $sso"
      echo "X-Periscope-User: $sso"
      echo "X-Periscope-Role: user"
      [ -n "$groups" ] && echo "Remote-Groups: $groups"
      if [ "$ssomode" != sso-unsigned ]; then
        sig=$(printf '%s\n%s\n%s\n%s' "$sso" user "$prefix" "$ts" | openssl dgst -sha256 -hmac "$secret" -r | cut -d' ' -f1)
        echo "X-Outpost-Identity-Ts: $ts"
        echo "X-Outpost-Identity-Sig: $sig"
      fi
    } >>"$tmp/hdrs"
  fi
  while IFS= read -r h; do set -- "$@" -H "$h"; done <"$tmp/hdrs"
  [ -n "$body" ] && set -- "$@" -H 'Content-Type: application/json' --data-binary "@$tmp/req"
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
  # Cookies set, in the order sent; a session token is {TOKEN}.
  awk 'tolower($1) == "set-cookie:" {
      sub(/^[^:]*:[ ]*/, ""); gsub(/\r/, "")
      if (match($0, /^classgo_session=[0-9a-f]+;/)) $0 = "classgo_session={TOKEN};" substr($0, RLENGTH + 1)
      print "set-cookie " $0
    }' "$tmp/head"
  ra=$(awk 'tolower($1) == "retry-after:" { gsub(/\r/, "", $2); print $2 }' "$tmp/head" | tail -n 1)
  [ -n "$ra" ] && echo "retry-after $(( (ra + 59) / 60 ))m"
  if [ $headers = true ]; then
    for h in cache-control pragma expires; do
      v=$(awk -v h="$h" 'tolower($1) == h ":" { sub(/^[^:]*:[ ]*/, ""); gsub(/\r/, ""); print }' "$tmp/head" | tail -n 1)
      echo "$h ${v:--}"
    done
  fi
  if [ "$type" = application/json ] && [ "$method" != HEAD ]; then
    jq -cS . "$tmp/body" 2>/dev/null | sub_out || echo "error: the reply is not JSON"
  fi
  while IFS= read -r t; do
    if grep -qF -- "$t" "$tmp/body"; then echo "has $t"; else echo "lacks $t"; fi
  done <"$tmp/has"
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
  src=${LAUNCHER_TESTSRC:?LAUNCHER_TESTSRC is not set (run the build step)}
  log=$(cd "$src" && go test -count=1 -v -run "^${name}\$" "$pkg" 2>&1)
  rc=$?
  passes=$(printf '%s\n' "$log" | grep -c "^--- PASS: ${name} ")
  others=$(printf '%s\n' "$log" | grep -E '^--- (PASS|FAIL|SKIP): ' | grep -vc "^--- PASS: ${name} ")
  if [ $rc -eq 0 ] && [ "$passes" -eq 1 ] && [ "$others" -eq 0 ]; then
    echo "PASS $name"
    exit 0
  fi
  echo "FAIL $name"
  exit 1
  ;;
*)
  usage
  ;;
esac
