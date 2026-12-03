#!/usr/bin/env bash
# The slice 2b follow-up demo (follow-up plan, section 8): agents set up
# agents, and a human in a web session authorises every admin step. A new
# host asks to be let in as a connection and an admin approves it on the
# web, typing the code the host shows (RFC 8628); an enrolled agent proposes
# admin operations, which a human approves exactly as shown; an admin grants
# an agent a bounded right to add connections and agent members, and revokes
# it with what it made; and an admin turns others_may_answer off (ruling R50).
#
#   demo/slice-2b-followup.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres
#
# It needs bash, curl, jq, shasum and Go, and sqlite3 or psql for the
# engine's direct reads (the instance stream's events, and the security
# events once the server has flushed them). It builds baton, serves a fresh
# instance with --demo on a free loopback port, and drives it as
# demo/slice-2b.sh does: lead, who completes setup with the setup link, and
# pat, a second human lead invites, each through curl as a browser would (a
# cookie jar, the CSRF token, and the public URL as both the address and the
# Origin header); the agents through the baton command line, each host in
# its own configuration directory (box-k, box-a, box-m, ...). Each step
# checks the facts it claims with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it; when psql
# is on PATH it runs in a fresh database on that cluster, and otherwise in
# the database the URL names, which must hold no Baton instance yet.
#
# --keep leaves a pending enrolment request, a stale proposal and a live
# grant, leaves the server running after the checks, prints its URL and
# lead's and pat's handles and passwords (generated for this run), and waits
# for Ctrl-C.
#
# A trap stops the server and every background command, and removes the
# temporary directory, on any exit.
set -euo pipefail
cd "$(dirname "$0")/.."

engine=sqlite
keep=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --engine) engine="${2:-}"; shift 2 || { echo "demo: --engine needs sqlite or postgres" >&2; exit 2; } ;;
    --engine=*) engine="${1#--engine=}"; shift ;;
    --keep) keep=1; shift ;;
    -h | --help) sed -n '2,34p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go shasum "$db_tool"; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done

base="${TMPDIR:-/tmp}"
tmp="$(mktemp -d "${base%/}/baton-demo.XXXXXX")"
chmod 700 "$tmp"
server_pid=""
bg_pids=()
fresh_db=""
step=setup
reported=""
cleanup() {
  local status=$?
  trap - EXIT INT TERM
  # A command that failed outside a check still names its step.
  if [ "$status" -ne 0 ] && [ -z "$reported" ]; then
    echo "FAIL step $step: a command failed (exit $status)" >&2
  fi
  for p in ${bg_pids[@]+"${bg_pids[@]}"}; do
    kill -TERM "$p" 2>/dev/null || true
  done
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

# install_id prints a new install id: 26 characters of Crockford's base 32.
install_id() {
  local s=""
  while [ "${#s}" -lt 26 ]; do
    s="$s$(head -c 256 /dev/urandom | LC_ALL=C tr -dc '0-9A-HJKMNP-TV-Z')"
  done
  echo "${s:0:26}"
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

# as WHO METHOD PATH [BODY] [CURL ARGS...]: a human's browser, lead's or
# pat's, each with its own cookie jar and CSRF token (csrf_lead, csrf_pat).
# It sets status and body. Every request goes to the public URL with it as
# Origin.
csrf_lead=""
csrf_pat=""
as() {
  local who=$1 method=$2 path=$3 data=${4-}
  shift 3
  if [ "$#" -gt 0 ]; then
    shift
  fi
  local token_var="csrf_$who"
  local args=(-sS -o "$tmp/web.out" -w '%{http_code}' -b "$tmp/cookies-$who" -c "$tmp/cookies-$who"
    -H "Origin: $url" -H "Baton-Client: web" -H "Accept: application/json" -X "$method")
  if [ -n "${!token_var}" ]; then
    args+=(-H "X-CSRF-Token: ${!token_var}")
  fi
  if [ -n "$data" ]; then
    args+=(-H "Content-Type: application/json" --data-binary "$data")
  fi
  status=$(curl "${args[@]}" "$@" "$url$path") || fail "curl $method $path did not get an answer"
  body=$(cat "$tmp/web.out")
}
web() { as lead "$@"; }

# want_status STATUS WHAT: fail unless the last web call got STATUS.
want_status() {
  [ "$status" = "$1" ] || fail "$2: expected $1, got $status: $body"
}

# raw METHOD PATH TOKEN [BODY]: a request as a device sends it, with a
# bearer token or with none, and never an Origin header: the server accepts
# a device's enrolment.request without one (ruling R82f), as baton enroll
# --request sends it; sets status and body.
raw() {
  local method=$1 path=$2 token=$3 data=${4-}
  local args=(-sS -o "$tmp/raw.out" -w '%{http_code}' -H "Baton-Client: cli/demo" -H "Accept: application/json" -X "$method")
  if [ -n "$token" ]; then
    args+=(-H "Authorization: Bearer $token")
  fi
  if [ -n "$data" ]; then
    args+=(-H "Content-Type: application/json" --data-binary "$data")
  fi
  status=$(curl "${args[@]}" "$url$path") || fail "curl $method $path did not get an answer"
  body=$(cat "$tmp/raw.out")
}

# agent BOX ARGS...: the baton command line in BOX's configuration
# directory. It sets rc, out (standard output, JSON) and err.
agent() {
  local box=$1
  shift
  rc=0
  mkdir -p "$tmp/$box"
  chmod 700 "$tmp/$box"
  out=$("$baton" --config-dir "$tmp/$box" "$@" --json 2>"$tmp/agent.err") || rc=$?
  err=$(cat "$tmp/agent.err")
}

# want_rc CODE WHAT: fail unless the last agent command exited CODE.
want_rc() {
  [ "$rc" = "$1" ] || fail "$2: expected exit $1, got $rc: $out $err"
}

# call BOX OP [name=value]... [BODY]: baton call from BOX, with BODY (JSON)
# when the last argument starts with "{".
call() {
  local box=$1 op=$2
  shift 2
  local params=() b=""
  for a in "$@"; do
    case "$a" in
      '{'*) b=$a ;;
      *) params+=("$a") ;;
    esac
  done
  if [ -n "$b" ]; then
    agent "$box" call "$op" ${params[@]+"${params[@]}"} --body "$b"
  else
    agent "$box" call "$op" ${params[@]+"${params[@]}"}
  fi
}

# ask BOX ARGS...: baton enroll --request from BOX in the background, its
# output in BOX.out; waits for the first line, the user code and the
# approval page, and sets user_code and ask_pid.
ask() {
  local box=$1
  shift
  mkdir -p "$tmp/$box"
  chmod 700 "$tmp/$box"
  "$baton" --config-dir "$tmp/$box" enroll --request --server "$url" --host-label "$box" "$@" --json \
    >"$tmp/$box.out" 2>"$tmp/$box.err" &
  ask_pid=$!
  bg_pids+=("$ask_pid")
  for _ in $(seq 1 100); do
    [ -s "$tmp/$box.out" ] && break
    kill -0 "$ask_pid" 2>/dev/null || fail "baton enroll --request on $box exited at once: $(cat "$tmp/$box.out" "$tmp/$box.err")"
    sleep 0.1
  done
  first=$(head -n 1 "$tmp/$box.out")
  user_code=$(jq -r '.user_code' <<<"$first")
  [ -n "$user_code" ] && [ "$user_code" != null ] || fail "baton enroll --request on $box printed no user code: $first"
}

# finish PID BOX: waits up to 15 s for a background enroll to exit; sets rc
# and out (its output after the first line).
finish() {
  local pid=$1 box=$2
  for _ in $(seq 1 150); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.1
  done
  if kill -0 "$pid" 2>/dev/null; then
    fail "baton enroll --request on $box was still waiting 15 s later: $(cat "$tmp/$box.out" "$tmp/$box.err")"
  fi
  rc=0
  wait "$pid" || rc=$?
  out=$(tail -n +2 "$tmp/$box.out")
  err=$(cat "$tmp/$box.err")
}

# request_card CODE: lead finds the pending request by the code the device
# shows, and reads its card; sets req_id, req_version and card.
request_card() {
  web GET "/v1/enrolment-requests?user_code=$1"
  want_status 200 "enrolment.list?user_code=$1"
  req_id=$(jq -r '.requests[0].id' <<<"$body")
  [ -n "$req_id" ] && [ "$req_id" != null ] || fail "no pending request has the code $1: $body"
  web GET "/v1/enrolment-requests/$req_id"
  want_status 200 "enrolment.get $req_id"
  card=$body
  req_version=$(jq -r '.request.version' <<<"$card")
}

# connection_of LABEL: lead's read of the connection with that host label;
# sets conn_id, conn_version and conn.
connection_of() {
  web GET "/v1/connections?limit=200"
  want_status 200 "connection.list"
  conn=$(jq -c --arg l "$1" '[.connections[] | select(.host_label == $l and (.revoked_at // 0) == 0)][0]' <<<"$body")
  [ "$conn" != null ] || fail "no live connection is labelled $1: $body"
  conn_id=$(jq -r '.id' <<<"$conn")
  conn_version=$(jq -r '.version' <<<"$conn")
}

# proposal KEY: lead's read of a proposal, whole, into prop.
proposal() {
  web GET "/v1/proposals/$1?full=true"
  want_status 200 "proposal.get $1"
  prop=$body
}

# approval KEY [CHANGE]: the body an approval sends: the proposal's body as
# proposal.get shows it, with its key, and CHANGE (a jq filter) applied.
approval() {
  proposal "$1"
  jq -c --arg k "$1" "(.proposal.body + {proposal: \$k}) | ${2:-.}" <<<"$prop"
}

# pa_events AFTER TYPES: PA's events after a sequence number, with payloads.
pa_events() {
  web GET "/v1/workspaces/PA/events?after=$1&limit=200&full=true&types=$2"
  want_status 200 "event.read PA"
  events=$body
}

# head_seq: PA's head sequence number.
head_seq() {
  web GET "/v1/workspaces/PA/events?after=0&limit=1"
  want_status 200 "event.read PA"
  jq -r '.head_seq' <<<"$body"
}

# member_version HANDLE: a PA member's version.
member_version() {
  web GET "/v1/workspaces/PA/members/$1"
  want_status 200 "member.get $1"
  jq -r '.member.version' <<<"$body"
}

for d in cookies-lead cookies-pat; do : >"$tmp/$d"; done

# local_args: the flags every local command takes for this engine.
local_args=(--data "$tmp/data")

# ---------------------------------------------------------------------------
baton="$tmp/baton"
go build -o "$baton" ./cmd/baton || fail "go build failed"
port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
port=""
for _ in $(seq 1 50); do
  p=$((20000 + RANDOM % 40000))
  # The owner's own servers listen on 8080 and 8765; never those.
  if [ "$p" != 8080 ] && [ "$p" != 8765 ] && ! port_in_use "$p"; then
    port=$p
    break
  fi
done
[ -n "$port" ] || fail "no free loopback port"
url="http://127.0.0.1:$port"
db_url=""
if [ "$engine" = postgres ]; then
  db_url="$BATON_TEST_PG_URL"
  if command -v psql >/dev/null; then
    fresh_db="baton_demo_$(random 10 | tr 'A-Z' 'a-z')"
    psql -q "$BATON_TEST_PG_URL" -c "CREATE DATABASE \"$fresh_db\"" >/dev/null || fail "could not create a database"
    pg_base="${BATON_TEST_PG_URL%%\?*}"
    query=""
    case "$BATON_TEST_PG_URL" in *\?*) query="?${BATON_TEST_PG_URL#*\?}" ;; esac
    db_url="${pg_base%/*}/$fresh_db$query"
  fi
  local_args+=(--database-url "$db_url")
fi

# sql QUERY: one value read directly from the database. While the server
# runs, SQLite's database is opened read-only; once it has stopped, which
# removes the write-ahead log's shared memory, as any reader.
sql() {
  if [ "$engine" = postgres ]; then
    psql -X -A -t -q "$db_url" -c "$1"
  elif [ -n "$server_pid" ]; then
    sqlite3 -readonly "$tmp/data/baton.db" "$1"
  else
    sqlite3 "$tmp/data/baton.db" "$1"
  fi
}

# start_server: baton serve --demo on the port, until /readyz answers 200.
start_server() {
  "$baton" serve "${local_args[@]}" --listen "127.0.0.1:$port" --public-url "$url" --demo --write-rate 1000000 --request-rate 1000000 >>"$tmp/server.log" 2>&1 &
  server_pid=$!
  local ready=""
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
}

# stop_server: SIGTERM, then the server must exit 0 within 5 s; it flushes
# the security events as it stops.
stop_server() {
  kill -TERM "$server_pid"
  for _ in $(seq 1 50); do
    kill -0 "$server_pid" 2>/dev/null || break
    sleep 0.1
  done
  if kill -0 "$server_pid" 2>/dev/null; then
    fail "the server did not exit within 5 s of SIGTERM"
  fi
  local server_rc=0
  wait "$server_pid" || server_rc=$?
  server_pid=""
  [ "$server_rc" = 0 ] || fail "the server exited $server_rc on SIGTERM"
}

start_server
link=$("$baton" admin setup-link "${local_args[@]}" --json 2>"$tmp/agent.err" | jq -r '.setup_link') ||
  fail "baton admin setup-link: $(cat "$tmp/agent.err")"
setup_token="${link#*#}"
password="$(random 24)"
web POST /v1/setup "$(jq -nc --arg p "$password" '{handle:"lead",display_name:"Lead",password:$p,workspace_key:"BASIC",workspace_name:"Basic"}')" \
  -H "Authorization: Bearer $setup_token"
want_status 201 "setup.complete"
csrf_lead=$(jq -r '.csrf_token' <<<"$body")

# pat: a second human, invited by lead, a member of PA.
web POST /v1/people '{"idempotency_key":"demo:pat","handle":"pat","display_name":"Pat"}'
want_status 201 "person.create pat"
invite=$(jq -r '.invitation_link' <<<"$body")
pat_password="$(random 24)"
as pat POST /v1/password-links/accept "$(jq -nc --arg p "$pat_password" '{password:$p}')" \
  -H "Authorization: Bearer $(sed -E 's/^[^#]*#//; s/&.*$//' <<<"$invite")"
want_status 200 "pat accepting the invitation"
web POST /v1/workspaces/PA/members '{"idempotency_key":"demo:pat:PA","handle":"pat","access":"member","roles":["developer"]}'
want_status 201 "member.add pat"
as pat POST /v1/auth/login "$(jq -nc --arg p "$pat_password" '{handle:"pat",password:$p}')"
want_status 200 "pat signs in"
csrf_pat=$(jq -r '.csrf_token' <<<"$body")

# impl-1, implementer, on box-a, with read and write only (slice 2b's
# agents keep their scopes); rev-1, reviewer, a member with no connection.
for spec in "impl-1|Implementer 1|implementer" "rev-1|Reviewer 1|reviewer"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done
web POST /v1/agents/impl-1/connections '{"idempotency_key":"demo:connection:box-a","host_label":"box-a","workspaces":["PA"],"scopes":["read","write"],"responsible":"lead"}'
want_status 201 "connection.add box-a"
agent box-a enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label box-a
want_rc 0 "baton enroll on box-a"
agent box-a session start --role PA=implementer
want_rc 0 "impl-1's session on box-a"
say "baton serve --demo on $engine; lead set up; pat invited to PA; impl-1 on box-a (read and write) in session; rev-1 a member"

# ---------------------------------------------------------------------------
step=1
ask box-k --agent coord-1 --new-agent --workspace PA --role PA=coordinator --scope read,write,decide,propose,provision \
  --note "Coordinator for Project A"
coord_pid=$ask_pid
expect "$first" "a user code and the approval page, and no secret" \
  '(.user_code | test("^[B-DF-HJ-NP-TV-XZ]{4}-[B-DF-HJ-NP-TV-XZ]{4}$")) and .verification_uri == ($u + "/approve")
   and .verification_uri_complete == ($u + "/approve?code=" + .user_code) and (tostring | contains("bt_") | not)' --arg u "$url"
web GET /v1/agents/coord-1
want_status 404 "agent.get coord-1 before any approval"
web GET /v1/workspaces/PA/members/coord-1
want_status 404 "member.get coord-1 before any approval"
web GET "/v1/connections?limit=200"
want_status 200 "connection.list"
expect "$body" "no connection box-k" '[.connections[] | select(.host_label == "box-k")] | length == 0'
say "box-k asks to enrol coord-1 (new) as PA's coordinator: code $user_code at $(jq -r '.verification_uri' <<<"$first"); no coord-1 agent, member or connection"

# ---------------------------------------------------------------------------
step=2
request_card "$user_code"
expect "$card" "the card: the device's claims and the server's facts" \
  '.request.state == "pending" and .request.agent == "coord-1" and .request.new_agent == true and .request.agent_exists == false
   and .request.host_label == "box-k" and .request.label_in_use == false and (.request.client_address | length > 0)
   and .request.note == "Coordinator for Project A" and (.request.scopes | index("decide") != null) and (tostring | contains("bt_") | not)'
ticks='["new_agent"]'
if [ "$(jq -r '.request.address_seen' <<<"$card")" = false ]; then
  ticks='["new_agent","new_address"]'
fi
# Without the code the device shows.
web POST "/v1/enrolment-requests/$req_id/approve" "$(jq -nc --argjson v "$req_version" --argjson t "$ticks" \
  '{idempotency_key:"demo:approve:coord-1:nocode",expected_version:$v,confirm:$t,scopes:["read","write","propose","provision"]}')"
want_status 422 "approving without the code"
expect "$body" "confirmation_required" '.code == "confirmation_required"'
# Adding BASIC, which was not asked for.
web POST "/v1/enrolment-requests/$req_id/approve" "$(jq -nc --argjson v "$req_version" --argjson t "$ticks" --arg c "$user_code" \
  '{idempotency_key:"demo:approve:coord-1:wider",expected_version:$v,user_code:$c,confirm:$t,
    workspaces:[{workspace:"PA",role:"coordinator"},{workspace:"BASIC",role:"coordinator"}]}')"
want_status 422 "approving with BASIC added"
expect "$body" "not_narrowing" '.code == "not_narrowing"'
# Dropping decide, with the code; propose and provision each need their
# tick (ruling R82e).
web POST "/v1/enrolment-requests/$req_id/approve" "$(jq -nc --argjson v "$req_version" --argjson t "$ticks" --arg c "$(tr 'A-Z' 'a-z' <<<"$user_code")" \
  '{idempotency_key:"demo:approve:coord-1",expected_version:$v,user_code:$c,confirm:($t + ["propose","provision"]),scopes:["read","write","propose","provision"]}')"
want_status 200 "lead approving coord-1's request without decide"
expect "$body" "an approval naming the connection, no secret" \
  '.agent_created == true and .members_added == 1 and (.connection.id | startswith("c_")) and (tostring | contains("bt_") | not)'
approve_body=$body
start_wait=$(date +%s)
finish "$coord_pid" box-k
want_rc 0 "baton enroll --request on box-k"
expect "$out" "box-k enrolled as coord-1's connection" '.connection.host_label == "box-k" and .connection.agent == "coord-1"'
[ -f "$tmp/box-k/credentials.json" ] || fail "box-k holds no token"
if grep -rq 'bt_r_' "$tmp/box-k"; then
  fail "box-k's configuration directory holds the request's code"
fi
took=$(($(date +%s) - start_wait))
[ "$took" -le 15 ] || fail "box-k took $took s to pick its token up"
enrolled=$(sql "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'connection.enrolled' ORDER BY seq DESC LIMIT 1")
expect "$enrolled" "connection.enrolled names the request" '.request == $r and .host_label == "box-k"' --arg r "$req_id"
web GET "/v1/enrolment-requests/$req_id"
want_status 200 "enrolment.get $req_id"
expect "$body" "approved, picked up, without decide" \
  '.request.state == "approved" and (.request.collected_at > 0) and (.request.granted.scopes | index("decide") == null)
   and .request.decided.by.handle == "lead"'
connection_of box-k
expect "$conn" "box-k's scopes" '(.scopes | sort) == ["propose","provision","read","write"]'
agent box-k session start --role PA=coordinator
want_rc 0 "coord-1's session on box-k"
say "no code: confirmation_required; BASIC added: not_narrowing; with the code, decide dropped: 200, $(jq -c '{agent_created,members_added}' <<<"$approve_body"), no secret; box-k picked its token up in ${took} s; connection.enrolled names the request; coord-1 in session"

# ---------------------------------------------------------------------------
step=3
# A request lead denies: the device exits 2 with the reason.
ask box-x --agent impl-2 --new-agent --role PA=implementer
deny_pid=$ask_pid
request_card "$user_code"
web POST "/v1/enrolment-requests/$req_id/deny" '{"idempotency_key":"demo:deny:impl-2","reason":"Not one of ours"}'
want_status 200 "lead denying impl-2's request"
finish "$deny_pid" box-x
want_rc 2 "baton enroll --request on box-x after the denial"
expect "$out" "enrolment_denied with the reason" '.code == "enrolment_denied" and (tostring | contains("Not one of ours"))'
[ ! -f "$tmp/box-x/credentials.json" ] || fail "box-x holds a token after the denial"
# A request picked up from another install id: the code is void at once.
install_y=$(install_id)
raw POST /v1/enrolment-requests "" "$(jq -nc --arg i "$install_y" \
  '{install_id:$i,host_label:"box-y",client_version:"0.1.0",agent:"impl-3",new_agent:true,workspaces:[{workspace:"PA",role:"implementer"}],scopes:["read","write"]}')"
[ "$status" = 201 ] || fail "enrolment.request for box-y: $status $body"
code_y=$(jq -r '.request_code' <<<"$body")
user_y=$(jq -r '.user_code' <<<"$body")
request_card "$user_y"
ticks_y='["new_agent"]'
[ "$(jq -r '.request.address_seen' <<<"$card")" = true ] || ticks_y='["new_agent","new_address"]'
web POST "/v1/enrolment-requests/$req_id/approve" "$(jq -nc --argjson v "$req_version" --argjson t "$ticks_y" --arg c "$user_y" \
  '{idempotency_key:"demo:approve:impl-3",expected_version:$v,user_code:$c,confirm:$t}')"
want_status 200 "lead approving box-y's request"
other_install=$(install_id)
raw POST /v1/enroll "$code_y" "$(jq -nc --arg i "$other_install" '{install_id:$i,host_label:"box-y",client_version:"0.1.0"}')"
[ "$status" = 403 ] || [ "$status" = 409 ] || [ "$status" = 422 ] || fail "a pickup from another install id: $status $body"
expect "$body" "connection_mismatch" '.code == "connection_mismatch"'
raw POST /v1/enroll "$code_y" "$(jq -nc --arg i "$install_y" '{install_id:$i,host_label:"box-y",client_version:"0.1.0"}')"
[ "$status" = 401 ] || fail "the voided code from the right install id: $status $body"
say "impl-2's request denied: box-x exits 2, enrolment_denied, \"Not one of ours\"; box-y's picked up from another install id: connection_mismatch, and its code is void (401 from the right one)"

# ---------------------------------------------------------------------------
step=4
web GET /v1/workspaces/PA/config
want_status 200 "config.get PA"
cfg_version=$(jq -r '.config_version' <<<"$body")
cfg_proposed=$(jq -c '.config | .labels += ["design-review"]' <<<"$body")
call box-k proposal.create ws=PA "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg_proposed" \
  '{idempotency_key:"PA:propose:design-review",operation:"config.change",body:{expected_version:$v,config:$c},reason:"Reviews of designs need their own label."}')"
want_rc 0 "coord-1 proposing a config change"
p1=$(jq -r '.proposal.key' <<<"$out")
[ "$p1" = PA-P1 ] || fail "the first proposal is $p1, not PA-P1"
call box-k proposal.create ws=PA "$(jq -nc --argjson v "$(member_version impl-1)" \
  '{idempotency_key:"PA:propose:impl-1-admin",operation:"member.update",params:{handle:"impl-1"},body:{expected_version:$v,access:"admin"},reason:"Let impl-1 run the workspace."}')"
want_rc 2 "coord-1 proposing to make impl-1 an admin"
expect "$out" "not_proposable" '.code == "not_proposable"'
call box-a proposal.create ws=PA "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg_proposed" \
  '{idempotency_key:"PA:propose:impl-1",operation:"config.change",body:{expected_version:$v,config:$c},reason:"Me too."}')"
want_rc 2 "impl-1 proposing without the propose scope"
expect "$out" "scope_missing" '.code == "scope_missing"'
call box-k config.change ws=PA "$(approval "$p1" '. + {idempotency_key:"PA:approve:by-coord-1"}')"
want_rc 2 "coord-1 approving its own proposal"
expect "$out" "human_only" '.code == "human_only"'
web GET /v1/workspaces/PA/config
expect "$body" "PA's config unchanged" '.config_version == $v and (.config.labels | index("design-review") == null)' --argjson v "$cfg_version"
say "coord-1 proposed $p1 (a new label); making impl-1 admin: not_proposable; impl-1, no propose scope: scope_missing; coord-1 sending config.change with $p1: human_only; nothing changed"

# ---------------------------------------------------------------------------
step=5
before=$(head_seq)
web PUT /v1/workspaces/PA/config "$(approval "$p1" '.config.labels += ["sneaked-in"]')"
want_status 422 "lead approving a changed body"
expect "$body" "proposal_mismatch" '.code == "proposal_mismatch"'
web PUT /v1/workspaces/PA/config "$(approval "$p1")"
want_status 200 "lead approving $p1 as proposed"
pa_events "$before" "config.changed,proposal.approved"
expect "$events" "config.changed by lead, naming $p1 and its proposer (R82g), and proposal.approved naming $p1 and coord-1 only (R253)" \
  '([.events[] | select(.type == "config.changed")][0]) as $c | ([.events[] | select(.type == "proposal.approved")][0]) as $a
   | $c.actor.handle == "lead" and $c.actor.credential == "web_session"
   and $c.data.proposal == $k and ($c.data.proposed_by | startswith("a_"))
   and $a.data == {key: $k, operation: "config.change", state: "approved", proposer: "coord-1"}' --arg k "$p1"
changed_seq=$(jq -r '[.events[] | select(.type == "config.changed")][0].seq' <<<"$events")
web GET "/v1/proposals/$p1"
want_status 200 "proposal.get $p1"
expect "$body" "proposal.get reading $p1 approved, its result_seq that config.changed" \
  '.proposal.state == "approved" and .proposal.result_seq == ($s | tonumber)' --arg s "$changed_seq"
web PUT /v1/workspaces/PA/config "$(approval "$p1")"
want_status 409 "lead approving $p1 again"
expect "$body" "request_closed" '.code == "request_closed"'
say "a changed body: proposal_mismatch; as proposed: config.changed by lead naming $p1 and its proposer, proposal.approved naming only $p1 and coord-1, proposal.get its result; again: request_closed"

# ---------------------------------------------------------------------------
step=6
web POST /v1/workspaces/PA/decisions "$(jq -nc \
  '{idempotency_key:"PA:decision:retry",kind:"technical",question:"Retry a failed export once, or three times?",
    options:[{key:"A",label:"Once",trade_off:"Fails faster"},{key:"B",label:"Three times",trade_off:"Rides out blips"}],
    recommendation:{option:"B",reason:"Network blips are common."},addressee:"role:implementer"}')"
want_status 201 "lead raising a technical decision"
d1=$(jq -r '.decision.key' <<<"$body")
answer_body='{"expected_version":1,"idempotency_key":"PA:answer:impl-1","kind":"option","option":"B"}'
call box-a decision.answer "key=$d1" "$answer_body"
want_rc 2 "impl-1 answering without decide"
expect "$out" "scope_missing" '.code == "scope_missing"'
connection_of box-a
call box-k proposal.create ws=PA "$(jq -nc --arg id "$conn_id" --argjson v "$conn_version" \
  '{idempotency_key:"PA:propose:box-a-decide",operation:"connection.update",params:{handle:"impl-1",id:$id},body:{expected_version:$v,scopes:["read","write","decide"]},
    reason:"impl-1 answers technical decisions."}')"
want_rc 0 "coord-1 proposing decide for box-a"
p2=$(jq -r '.proposal.key' <<<"$out")
# The approver confirms the power the proposal adds (R95(a)).
web PATCH "/v1/agents/impl-1/connections/$conn_id" "$(approval "$p2")"
want_status 422 "lead approving $p2 without confirming decide"
expect "$body" "confirmation_required" '.code == "confirmation_required"'
web PATCH "/v1/agents/impl-1/connections/$conn_id" "$(approval "$p2" '. + {confirm:["decide"]}')"
want_status 200 "lead approving $p2"
connection_of box-a
expect "$conn" "box-a now has decide" '(.scopes | sort) == ["decide","read","write"]'
call box-a decision.answer "key=$d1" "$answer_body"
want_rc 2 "impl-1's live session, from before the change"
agent box-a session end
want_rc 0 "impl-1 ending its session"
agent box-a session start --role PA=implementer
want_rc 0 "impl-1 restarting"
call box-a decision.answer "key=$d1" "$answer_body"
want_rc 0 "impl-1 answering $d1 after the restart"
expect "$out" "$d1 answered" '.decision.state == "answered"'
say "impl-1 without decide: scope_missing; coord-1 proposed $p2 (box-a's scopes + decide); lead approving it without confirming decide: confirmation_required; confirmed: approved; the live session kept its scopes; after a restart impl-1 answered $d1 (slice 2b's open point closed)"

# ---------------------------------------------------------------------------
step=7
grant_body='{"idempotency_key":"demo:grant:coord-1","grantee":"coord-1","workspaces":["PA"],"scopes":["read","write"],"roles":["implementer"],"new_agents":true,"max_count":2,"expires_in_days":1}'
web POST /v1/grants "$grant_body"
want_status 403 "lead granting while PA's switch is off"
expect "$body" "grants_disabled" '.code == "grants_disabled"'
web GET /v1/workspaces/PA/config
want_status 200 "config.get PA"
web PUT /v1/workspaces/PA/config "$(jq -c '{idempotency_key:"PA:grants-on",expected_version:.config_version,config:(.config + {provisioning_grants:true})}' <<<"$body")"
want_status 200 "lead turning provisioning grants on"
web POST /v1/grants "$(jq -c '.idempotency_key = "demo:grant:coord-1:on"' <<<"$grant_body")"
want_status 201 "lead granting coord-1"
grant=$(jq -r '.grant.id' <<<"$body")
call box-k provision.member_add "$(jq -nc --arg g "$grant" '{idempotency_key:"PA:provision:impl-4",grant:$g,agent:"impl-4",new_agent:true,workspace:"PA",roles:["implementer"]}')"
want_rc 0 "coord-1 adding impl-4"
expect "$out" "impl-4 created, one use" '.agent_created == true and .grant.used_count == 1 and .grant.max_count == 2'
call box-k provision.connection_add "$(jq -nc --arg g "$grant" \
  '{idempotency_key:"PA:provision:rev-1",grant:$g,agent:"rev-1",host_label:"box-r",workspaces:["PA"],scopes:["read","write","decide"]}')"
want_rc 2 "coord-1 asking for decide and a connection for rev-1"
expect "$out" "grant_exceeded naming the scope and the agent" '.code == "grant_exceeded" and (tostring | contains("decide")) and (tostring | contains("rev-1"))'
call box-k provision.member_add "$(jq -nc --arg g "$grant" '{idempotency_key:"PA:provision:impl-5",grant:$g,agent:"impl-5",new_agent:true,workspace:"PA",roles:["reviewer"]}')"
want_rc 2 "coord-1 asking for the reviewer role"
expect "$out" "grant_exceeded naming the role" '.code == "grant_exceeded" and (tostring | contains("reviewer"))'
call box-k provision.connection_add "$(jq -nc --arg g "$grant" \
  '{idempotency_key:"PA:provision:box-m",grant:$g,agent:"impl-4",host_label:"box-m",workspaces:["PA"],scopes:["read","write"]}')"
want_rc 0 "coord-1 adding box-m for impl-4"
expect "$out" "box-m added, two uses" '.grant.used_count == 2 and (.enrolment_code | startswith("bt_"))'
code_m=$(jq -r '.enrolment_code' <<<"$out")
agent box-m enroll --server "$url" --code "$code_m" --host-label box-m
want_rc 0 "baton enroll on box-m"
agent box-m session start --role PA=implementer
want_rc 0 "impl-4's session on box-m"
call box-k provision.connection_add "$(jq -nc --arg g "$grant" \
  '{idempotency_key:"PA:provision:box-n",grant:$g,agent:"impl-4",host_label:"box-n",workspaces:["PA"],scopes:["read"]}')"
want_rc 2 "coord-1's third use"
expect "$out" "grant_exceeded naming the count" '.code == "grant_exceeded" and (tostring | test("count|uses"))'
say "granting with PA's switch off: grants_disabled; lead turned grants on and granted coord-1 (PA, read and write, implementer, new agents, 2 uses, 1 day); impl-4 added; decide, rev-1 and reviewer: grant_exceeded; box-m added for impl-4 and enrolled; a third use: grant_exceeded"

# ---------------------------------------------------------------------------
step=8
web POST "/v1/grants/$grant/revoke" '{"idempotency_key":"demo:grant:revoke","reason":"The setup is done","cascade":true}'
want_status 200 "lead revoking the grant with what it made"
expect "$body" "box-m revoked, impl-4 removed, its session ended" '.connections_revoked == 1 and .members_removed == 1 and .sessions_ended >= 1'
call box-m ticket.list ws=PA
want_rc 4 "box-m's session after the revocation"
expect "$out" "401 session_ended" '.status == 401 and .code == "session_ended"'
web GET /v1/workspaces/PA/members/impl-4
want_status 404 "member.get impl-4 after the cascade"
web GET "/v1/grants/$grant"
want_status 200 "grant.get"
expect "$body" "revoked, with its 2 uses listed" '(.grant.revoked != null) and (.grant.uses | length == 2) and .grant.used_count == 2'
say "lead revoked the grant with cascade: box-m's session 401 session_ended, impl-4 removed from PA; the grant lists its 2 uses"

# ---------------------------------------------------------------------------
step=9
raise_scope() { # raise_scope TAG: lead raises a scope decision addressed to lead; sets key
  web POST /v1/workspaces/PA/decisions "$(jq -nc --arg t "$1" \
    '{idempotency_key:("PA:decision:" + $t),kind:"scope",question:("Ship the " + $t + " now, or after the release?"),
      options:[{key:"A",label:"Now",trade_off:"Sooner"},{key:"B",label:"After",trade_off:"Safer"}],
      recommendation:{option:"B",reason:"The release is close."},addressee:"lead"}')"
  want_status 201 "lead raising a scope decision ($1)"
  key=$(jq -r '.decision.key' <<<"$body")
}
raise_scope export
as pat POST "/v1/decisions/$key/answers" '{"expected_version":1,"kind":"option","option":"B"}'
want_status 201 "pat answering a request to lead"
web GET /v1/workspaces/PA/config
want_status 200 "config.get PA"
web PUT /v1/workspaces/PA/config "$(jq -c '{idempotency_key:"PA:others-off",expected_version:.config_version,config:(.config + {others_may_answer:false})}' <<<"$body")"
want_status 200 "lead turning others_may_answer off"
raise_scope import
as pat POST "/v1/decisions/$key/answers" '{"expected_version":1,"kind":"option","option":"B"}'
want_status 403 "pat answering a request to lead with others_may_answer off"
expect "$body" "not_addressee naming lead" '.code == "not_addressee" and (.who_can.actors | index("lead") != null)'
say "others_may_answer on: pat answered a request to lead (201); off: not_addressee, who_can naming lead"

# ---------------------------------------------------------------------------
step=10
limited=""
for i in 1 2 3 4 5; do
  iid=$(install_id)
  raw POST /v1/enrolment-requests "" "$(jq -nc --arg i "$iid" --arg h "box-f$i" \
    '{install_id:$i,host_label:$h,client_version:"0.1.0",agent:"coord-1",workspaces:[{workspace:"PA",role:"coordinator"}],scopes:["read"]}')"
  case "$status" in
    201) ;;
    429)
      expect "$body" "rate_limited" '.code == "rate_limited" and .retryable == true'
      limited=$i
      break
      ;;
    *) fail "request $i of the flood: $status $body" ;;
  esac
done
[ -n "$limited" ] || fail "five more requests from box-k's address were all taken"
stop_server
for code in rate_limited connection_mismatch enrolment_denied confirmation_required not_narrowing proposal_mismatch grant_exceeded; do
  n=$(sql "SELECT COUNT(*) FROM security_event WHERE code = '$code'")
  [ "${n:-0}" -ge 1 ] || fail "no $code in the security-event stream"
done
rc=0
out=$("$baton" audit verify "${local_args[@]}" --json 2>"$tmp/agent.err") || rc=$?
err=$(cat "$tmp/agent.err")
want_rc 0 "baton audit verify"
expect "$out" "every chain and check verifies" '.ok == true and all(.streams[]; .error == null) and all(.checks[]; .error == null)'
say "the flood: 429 rate_limited at request $limited of 5; rate_limited, connection_mismatch, enrolment_denied, confirmation_required, not_narrowing, proposal_mismatch and grant_exceeded each recorded; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  : >"$tmp/cookies-lead"
  csrf_lead=""
  web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
  want_status 200 "lead signs in again"
  csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  # A stale proposal: coord-1 proposes a label, then lead changes the
  # config first.
  web GET /v1/workspaces/PA/config
  call box-k proposal.create ws=PA "$(jq -c '{idempotency_key:"PA:propose:stale",operation:"config.change",
    body:{expected_version:.config_version,config:(.config | .labels += ["stale-label"])},reason:"A label for the record."}' <<<"$body")"
  want_rc 0 "coord-1 proposing the stale label"
  stale=$(jq -r '.proposal.key' <<<"$out")
  web GET /v1/workspaces/PA/config
  web PUT /v1/workspaces/PA/config "$(jq -c '{idempotency_key:"PA:keep:move",expected_version:.config_version,config:(.config | .labels += ["moved-on"])}' <<<"$body")"
  want_status 200 "lead changing PA's config first"
  web GET "/v1/proposals/$stale"
  want_status 200 "proposal.get $stale"
  expect "$body" "$stale pending and stale" '.proposal.state == "pending" and .proposal.stale == true'
  # A live grant.
  web POST /v1/grants '{"idempotency_key":"demo:grant:keep","grantee":"coord-1","workspaces":["PA"],"scopes":["read"],"roles":["implementer"],"max_count":3,"expires_in_days":7}'
  want_status 201 "a live grant"
  # A pending request, from a device that keeps waiting.
  ask box-w --agent impl-9 --new-agent --role PA=implementer --note "Waiting for you"
  request_card "$user_code"
  expect "$card" "box-w's request pending" '.request.state == "pending" and .request.host_label == "box-w"'
  web GET /v1/grants
  want_status 200 "grant.list"
  expect "$body" "a live grant" '[.grants[] | select((.revoked_at // 0) == 0)] | length >= 1'
  say "a pending request (code $user_code), the stale proposal $stale and a live grant"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  handle:   lead"
  echo "  password: $password"
  echo "  handle:   pat"
  echo "  password: $pat_password"
  echo "Open $url/approve and type $user_code to approve box-w; $url/decide for the Approve tab; $url/w/PA/admin/grants for the grants. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
