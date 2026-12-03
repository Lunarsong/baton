#!/usr/bin/env bash
# The slice 1 demo (plan section 10): one agent enrolled on two hosts as two
# connections, each connection's writes attributed to it, and the agent
# refused a human-only move with who_can.
#
#   demo/slice-1.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-1.sh --engine postgres
#
# It needs bash, curl, jq and Go. It builds baton, serves a fresh instance
# with --demo on a free loopback port, and drives it: the human (lead)
# through curl as a browser would (a cookie jar, the CSRF token, and the
# public URL as both the address and the Origin header), and the agent
# (impl-1, on box-a and box-b) through the baton command line. Each step
# checks its status and the facts it claims with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it; when psql
# is on PATH it runs in a fresh database on that cluster, and otherwise in
# the database the URL names, which must hold no Baton instance yet.
#
# --keep leaves the server running after the checks, prints its URL and
# lead's handle and password (generated for this run), and waits for Ctrl-C.
#
# A trap stops the server and removes the temporary directory on any exit.
set -euo pipefail
cd "$(dirname "$0")/.."

engine=sqlite
keep=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --engine) engine="${2:-}"; shift 2 || { echo "demo: --engine needs sqlite or postgres" >&2; exit 2; } ;;
    --engine=*) engine="${1#--engine=}"; shift ;;
    --keep) keep=1; shift ;;
    -h | --help) sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) ;;
  postgres)
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-1.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done

tmp="$(mktemp -d "${TMPDIR:-/tmp}/baton-demo.XXXXXX")"
chmod 700 "$tmp"
server_pid=""
fresh_db=""
step=0
reported=""
cleanup() {
  local status=$?
  trap - EXIT INT TERM
  # A command that failed outside a check still names its step.
  if [ "$status" -ne 0 ] && [ -z "$reported" ]; then
    echo "FAIL step $step: a command failed (exit $status)" >&2
  fi
  if [ -n "$server_pid" ] && kill -0 "$server_pid" 2>/dev/null; then
    kill -TERM "$server_pid" 2>/dev/null || true
    for _ in $(seq 1 50); do
      kill -0 "$server_pid" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  if [ -n "$fresh_db" ]; then
    psql -q "$BATON_TEST_PG_URL" -c "DROP DATABASE IF EXISTS \"$fresh_db\" WITH (FORCE)" >/dev/null 2>&1 || true
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# random N prints N random letters and digits.
random() {
  local s=""
  while [ "${#s}" -lt "$1" ]; do
    s="$s$(head -c 256 /dev/urandom | LC_ALL=C tr -dc 'A-Za-z0-9')"
  done
  echo "${s:0:$1}"
}

# redact hides every Baton secret (bt_ tokens, codes and links) in text it
# prints on a failure.
redact() { sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g'; }

fail() {
  reported=1
  echo "FAIL step $step: $*" | redact >&2
  if [ -f "$tmp/server.log" ]; then
    echo "--- the server's log, last 30 lines:" >&2
    tail -n 30 "$tmp/server.log" | redact >&2
  fi
  exit 1
}
say() { echo "[$step] $*"; }

# expect JSON WHAT FILTER [JQ ARGS...]: fail unless the jq filter holds.
expect() {
  local json=$1 what=$2 filter=$3
  shift 3
  if ! jq -e "$@" "$filter" >/dev/null 2>&1 <<<"$json"; then
    fail "$what: expected $filter, got: $json"
  fi
}

# short shows an id as the UI does: its prefix and last four characters.
short() { local id=$1; echo "${id%%_*}_…${id: -4}"; }

# web METHOD PATH [BODY] [CURL ARGS...]: lead's browser. It sets status and
# body. Every request goes to the public URL with it as Origin, keeps the
# cookie in a jar, and sends the CSRF token once there is one.
csrf=""
web() {
  local method=$1 path=$2 data=${3-}
  shift 2
  if [ "$#" -gt 0 ]; then
    shift
  fi
  local args=(-sS -o "$tmp/web.out" -w '%{http_code}' -b "$tmp/cookies" -c "$tmp/cookies"
    -H "Origin: $url" -H "Baton-Client: web" -H "Accept: application/json" -X "$method")
  if [ -n "$csrf" ]; then
    args+=(-H "X-CSRF-Token: $csrf")
  fi
  if [ -n "$data" ]; then
    args+=(-H "Content-Type: application/json" --data-binary "$data")
  fi
  status=$(curl "${args[@]}" "$@" "$url$path") || fail "curl $method $path did not get an answer"
  body=$(cat "$tmp/web.out")
}

# want_status STATUS WHAT: fail unless the last web call got STATUS.
want_status() {
  [ "$status" = "$1" ] || fail "$2: expected $1, got $status: $body"
}

# agent BOX ARGS...: the baton command line in BOX's configuration
# directory. It sets rc, out (standard output, JSON) and err.
agent() {
  local box=$1
  shift
  rc=0
  out=$("$baton" --config-dir "$tmp/$box" "$@" --json 2>"$tmp/agent.err") || rc=$?
  err=$(cat "$tmp/agent.err")
}

# want_rc CODE WHAT: fail unless the last agent command exited CODE.
want_rc() {
  [ "$rc" = "$1" ] || fail "$2: expected exit $1, got $rc: $out $err"
}

# owner_only FILE: fail unless only its owner may read or write it.
owner_only() {
  local perms
  perms=$(ls -l "$1" | cut -c1-10)
  [ "$perms" = "-rw-------" ] || fail "$1 is $perms, not owner-only"
}

: >"$tmp/cookies"

# local_args: the flags every local command takes for this engine.
local_args=(--data "$tmp/data")

# ---------------------------------------------------------------------------
step=1
baton="$tmp/baton"
go build -o "$baton" ./cmd/baton || fail "go build failed"
port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
port=""
for _ in $(seq 1 50); do
  p=$((20000 + RANDOM % 40000))
  if ! port_in_use "$p"; then
    port=$p
    break
  fi
done
[ -n "$port" ] || fail "no free loopback port"
url="http://127.0.0.1:$port"
if [ "$engine" = postgres ]; then
  db_url="$BATON_TEST_PG_URL"
  if command -v psql >/dev/null; then
    fresh_db="baton_demo_$(random 10 | tr 'A-Z' 'a-z')"
    psql -q "$BATON_TEST_PG_URL" -c "CREATE DATABASE \"$fresh_db\"" >/dev/null || fail "could not create a database"
    base="${BATON_TEST_PG_URL%%\?*}"
    query=""
    case "$BATON_TEST_PG_URL" in *\?*) query="?${BATON_TEST_PG_URL#*\?}" ;; esac
    db_url="${base%/*}/$fresh_db$query"
  fi
  local_args+=(--database-url "$db_url")
fi
say "built baton; the server will listen on $url"

# ---------------------------------------------------------------------------
step=2
"$baton" serve "${local_args[@]}" --listen "127.0.0.1:$port" --public-url "$url" --demo --write-rate 1000000 --request-rate 1000000 >"$tmp/server.log" 2>&1 &
server_pid=$!
ready=""
for _ in $(seq 1 300); do
  if ! kill -0 "$server_pid" 2>/dev/null; then
    fail "the server exited before it was ready"
  fi
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "$url/readyz" 2>/dev/null)" = 200 ]; then
    ready=1
    break
  fi
  sleep 0.1
done
[ -n "$ready" ] || fail "/readyz did not answer 200 within 30 s"
say "baton serve --demo is ready ($engine)"

# ---------------------------------------------------------------------------
step=3
link=$("$baton" admin setup-link "${local_args[@]}" --json 2>"$tmp/agent.err" | jq -r '.setup_link') ||
  fail "baton admin setup-link: $(cat "$tmp/agent.err")"
case "$link" in "$url/setup#"*) ;; *) fail "the setup link does not start with $url/setup#" ;; esac
setup_token="${link#*#}"
password="$(random 24)"
web POST /v1/setup "$(jq -nc --arg p "$password" '{handle:"lead",display_name:"Lead",password:$p,workspace_key:"BASIC",workspace_name:"Basic"}')" \
  -H "Authorization: Bearer $setup_token"
want_status 201 "setup.complete"
expect "$body" "setup.complete" '.person.handle == "lead" and .person.operator == true and (.csrf_token | length > 0)'
csrf=$(jq -r '.csrf_token' <<<"$body")
web GET /v1/auth/session
want_status 200 "auth.session"
expect "$body" "auth.session" '.person.handle == "lead" and .person.operator == true'
expect "$body" "auth.session: lead is admin with role owner of BASIC and PA" \
  '(["BASIC","PA"] - [.memberships[] | select(.access == "admin" and (.roles | index("owner"))) | .workspace]) == []'
expect "$body" "auth.session returns the CSRF token sign-in gave" '.csrf_token == $c' --arg c "$csrf"
say "lead completed setup with the link: operator, and admin with role owner of BASIC and PA"

# ---------------------------------------------------------------------------
step=4
web POST /v1/agents '{"idempotency_key":"demo:impl-1","handle":"impl-1","display_name":"Implementer 1"}'
want_status 201 "agent.create"
expect "$body" "agent.create" '.agent.handle == "impl-1" and (has("invitation_link") | not)'
web POST /v1/workspaces/PA/members '{"idempotency_key":"demo:impl-1:PA","handle":"impl-1","access":"agent","roles":["implementer"]}'
want_status 201 "member.add"
expect "$body" "member.add" '.member.workspace == "PA" and .member.handle == "impl-1"'
say "lead created the agent impl-1 and added it to PA as agent, role implementer"

# ---------------------------------------------------------------------------
step=5
add_connection() {
  local box=$1
  web POST /v1/agents/impl-1/connections "$(jq -nc --arg h "$box" \
    '{idempotency_key:("demo:connection:" + $h),host_label:$h,workspaces:["PA"],scopes:["read","write"],responsible:"lead"}')"
  want_status 201 "connection.add $box"
  expect "$body" "connection.add $box" '(.connection.id | startswith("c_")) and (.enrolment_code | startswith("bt_e_")) and .code_expires_at > 0'
  expect "$body" "connection.add $box: the command enrols this host label with this server and code" \
    '(.enroll_command | contains("baton enroll") and contains("--server " + $u) and contains("--host-label " + $h)) and (.enroll_command | contains($code))' \
    --arg u "$url" --arg h "$box" --arg code "$(jq -r '.enrolment_code' <<<"$body")"
}
add_connection box-a
conn_a=$(jq -r '.connection.id' <<<"$body")
code_a=$(jq -r '.enrolment_code' <<<"$body")
add_connection box-b
conn_b=$(jq -r '.connection.id' <<<"$body")
code_b=$(jq -r '.enrolment_code' <<<"$body")
[ "$conn_a" != "$conn_b" ] || fail "both connections have the id $conn_a"
say "lead added box-a ($(short "$conn_a")) and box-b ($(short "$conn_b")) for impl-1: two codes and their enrol commands"

# ---------------------------------------------------------------------------
step=6
enroll() {
  local box=$1 code=$2 conn=$3 token
  agent "$box" enroll --server "$url" --code "$code" --host-label "$box"
  want_rc 0 "baton enroll on $box"
  expect "$out" "enroll $box" '.connection.host_label == $h and .connection.agent == "impl-1" and .connection.id == $m' --arg h "$box" --arg m "$conn"
  owner_only "$tmp/$box/credentials.json"
  # The token issued, and any other secret, is never printed.
  token=$(jq -r '.connection_token // empty' "$tmp/$box/credentials.json")
  [ -n "$token" ] || fail "credentials.json on $box holds no connection token"
  if grep -qF -- "$token" <<<"$out$err" || grep -qE 'bt_[a-z]+_' <<<"$out$err"; then
    fail "baton enroll printed a token"
  fi
}
enroll box-a "$code_a" "$conn_a"
install_a=$(jq -r '.install_id' <<<"$out")
enroll box-b "$code_b" "$conn_b"
install_b=$(jq -r '.install_id' <<<"$out")
[ "$install_a" != "$install_b" ] || fail "box-a and box-b share the install id"
say "baton enroll stored a connection token owner-only on box-a and on box-b (two install ids on one host)"

# ---------------------------------------------------------------------------
step=7
agent box-a session start --role PA=implementer
want_rc 0 "baton session start on box-a"
expect "$out" "session start box-a" '.session.kind == "agent_run" and .session.host_label == "box-a" and .session.acting_roles.PA == "implementer"'
session_a=$(jq -r '.session.id' <<<"$out")
agent box-b session start --role PA=implementer
want_rc 0 "baton session start on box-b"
expect "$out" "session start box-b" '.session.kind == "agent_run" and .session.host_label == "box-b" and .session.acting_roles.PA == "implementer"'
session_b=$(jq -r '.session.id' <<<"$out")
[ "$session_a" != "$session_b" ] || fail "both sessions have the id $session_a"
owner_only "$tmp/box-a/session.json"
owner_only "$tmp/box-b/session.json"
say "impl-1 started session $(short "$session_a") on box-a and $(short "$session_b") on box-b"

# ---------------------------------------------------------------------------
step=8
title="Checkout flow: wrong total when a discount code and a gift card are combined"
agent box-a call ticket.create ws=PA --body "$(jq -nc --arg t "$title" '{idempotency_key:"PA:demo:checkout",title:$t}')"
want_rc 0 "ticket.create from box-a"
expect "$out" "ticket.create" '.ticket.key == "PA-7" and .ticket.version == 1'
created_seq=$(jq -r '.event_seq' <<<"$out")
say "box-a created PA-7 at version 1 (after the six --demo tickets)"

# ---------------------------------------------------------------------------
step=9
agent box-b call ticket.update key=PA-7 --body '{"expected_version":1,"labels":["checkout"]}'
want_rc 0 "ticket.update from box-b"
expect "$out" "ticket.update" '.ticket.key == "PA-7" and .ticket.version == 2'
say "box-b labelled PA-7 checkout: version 2"

# ---------------------------------------------------------------------------
step=10
agent box-a call ticket.update key=PA-7 --body '{"expected_version":1,"labels":["docs"]}'
want_rc 3 "a stale ticket.update from box-a"
expect "$out" "version_conflict" '.status == 409 and .code == "version_conflict"'
expect "$out" "version_conflict names box-b's change" \
  '.events_since[0].actor.host_label == "box-b" and .events_since[0].actor.session == $s and .events_since[0].actor.handle == "impl-1"' \
  --arg s "$session_b"
expect "$out" "version_conflict: box-b's change is not box-a's own" \
  '(.events_since[0].yours // false) == false and (.detail | startswith("PA-7 ")) and (.fix | startswith("Another session of impl-1"))'
say "box-a's update from version 1 got 409 version_conflict, naming the change by impl-1 on box-b, session $(short "$session_b"), as another session's"

# ---------------------------------------------------------------------------
step=11
agent box-a call event.read ws=PA "after=$((created_seq - 1))" ticket=PA-7
want_rc 0 "event.read"
expect "$out" "event.read: PA-7 was created on box-a" \
  'any(.events[]; .type == "ticket.created" and .object == "PA-7" and .actor.handle == "impl-1" and .actor.host_label == "box-a" and .actor.session == $s and .actor.role == "implementer")' \
  --arg s "$session_a"
expect "$out" "event.read: PA-7 was updated on box-b" \
  'any(.events[]; .type == "ticket.updated" and .object == "PA-7" and .actor.handle == "impl-1" and .actor.host_label == "box-b" and .actor.session == $s and .actor.role == "implementer")' \
  --arg s "$session_b"
expect "$out" "event.read: epoch and head_seq" '(.epoch | length > 0) and .head_seq >= .next_after'
jq -r '.events[] | select(.object == "PA-7" and (.type == "ticket.created" or .type == "ticket.updated")) |
  "      " + (.type | sub("^ticket\\."; "")) + " by " + .actor.handle + " (" + .actor.role + ") on " + .actor.host_label +
  ", session " + (.actor.session | (split("_")[0]) + "_…" + .[-4:])' <<<"$out"
say "event.read attributes each write to its connection and session"

# ---------------------------------------------------------------------------
step=12
move='{"expected_version":2,"to":"wont-fix","fields":{"wont_fix_reason":"Duplicate of PA-3"}}'
agent box-b call ticket.transition key=PA-7 --body "$move"
want_rc 2 "box-b moving PA-7 to wont-fix"
expect "$out" "human_only" '.status == 403 and .code == "human_only"'
expect "$out" "who_can names a web session and lead" '.who_can.credential == "web_session" and (.who_can.actors | index("lead") != null)'
say "box-b's move to wont-fix got 403 human_only: who_can is a web session, and names lead"

# ---------------------------------------------------------------------------
step=13
web POST /v1/tickets/PA-7/transition "$move"
want_status 200 "lead's move to wont-fix"
expect "$body" "ticket.transition by lead" '.ticket.key == "PA-7" and .ticket.version == 3'
moved_seq=$(jq -r '.event_seq' <<<"$body")
web GET "/v1/workspaces/PA/events?after=$((moved_seq - 1))&ticket=PA-7"
want_status 200 "event.read by lead"
expect "$body" "the move's actor is lead, a human in a web session" \
  'any(.events[]; .type == "ticket.transitioned" and .seq == $q and .actor.handle == "lead" and .actor.kind == "human" and .actor.credential == "web_session")' \
  --argjson q "$moved_seq"
say "lead made the same move in a web session: 200, recorded as lead (human, web_session)"

# ---------------------------------------------------------------------------
step=14
web POST "/v1/agents/impl-1/connections/$conn_b/revoke" '{"reason":"Host retired"}'
want_status 200 "connection.revoke box-b"
expect "$body" "connection.revoke" '.connection.id == $m and .connection.revoked == true and .sessions_ended >= 1' --arg m "$conn_b"
agent box-b call ticket.get key=PA-7
want_rc 4 "box-b reading after the revocation"
expect "$out" "box-b's session ended" '.status == 401 and .code == "session_ended" and .end_reason == "connection_revoked"'
agent box-b session start --role PA=implementer
want_rc 4 "box-b starting a session after the revocation"
expect "$out" "box-b's connection token revoked" '.status == 401 and .code == "token_revoked"'
agent box-a call ticket.get key=PA-7
want_rc 0 "box-a reading after box-b's revocation"
expect "$out" "box-a still reads PA-7" '.ticket.key == "PA-7" and .ticket.state == "wont-fix" and .ticket.version == 3'
say "lead revoked box-b: its session got 401 session_ended (connection_revoked), its token 401 token_revoked; box-a still reads PA-7"

# ---------------------------------------------------------------------------
step=15
agent box-a session end
want_rc 0 "baton session end on box-a"
[ ! -e "$tmp/box-a/session.json" ] || fail "box-a still holds its ended session"
if [ "$keep" = 1 ]; then
  say "box-a ended its session; the server keeps running (--keep)"
else
  kill -TERM "$server_pid"
  for _ in $(seq 1 50); do
    kill -0 "$server_pid" 2>/dev/null || break
    sleep 0.1
  done
  if kill -0 "$server_pid" 2>/dev/null; then
    fail "the server did not exit within 5 s of SIGTERM"
  fi
  server_rc=0
  wait "$server_pid" || server_rc=$?
  server_pid=""
  [ "$server_rc" = 0 ] || fail "the server exited $server_rc on SIGTERM"
  say "box-a ended its session; the server exited 0 on SIGTERM"
fi

# ---------------------------------------------------------------------------
step=16
rc=0
out=$("$baton" audit verify "${local_args[@]}" --json 2>"$tmp/agent.err") || rc=$?
err=$(cat "$tmp/agent.err")
want_rc 0 "baton audit verify"
expect "$out" "every chain and every check verifies" \
  '.ok == true and (["instance","BASIC","PA"] - [.streams[].stream]) == [] and all(.streams[]; .error == null and (.head_hash | length) == 64) and (.checks | length) > 0 and all(.checks[]; .error == null)'
say "baton audit verify: every chain verifies ($(jq -r '[.streams[] | .stream + " " + (.events | tostring)] | join(", ")' <<<"$out") events), and every one of its $(jq '.checks | length' <<<"$out") checks finds nothing"

echo "demo passed"

if [ "$keep" = 1 ]; then
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  handle:   lead"
  echo "  password: $password"
  echo "Open $url/t/PA-7 to see its attribution lines and the refused move. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
