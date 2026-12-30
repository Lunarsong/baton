#!/usr/bin/env bash
# The slice 2c demo (slice 2c plan, section 8): everything that blocks a
# ticket is a wait, and everything a person owes is in one place. An agent
# makes tickets wait on tickets, actors, questions and outside events, keeps
# checklists, links tickets and sets parents, and is refused every loop;
# waits close with their targets and reopen with them; a person approves
# from Needs me through the review's move; a decision is about tickets and
# has things to look at first; baton wait wakes an agent on what concerns
# it; and Check counts what a person acknowledges.
#
#   demo/slice-2c.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-2c.sh --engine postgres
#
# It needs bash, curl, jq, perl and Go, and sqlite3 or psql for the
# engine's direct reads. It builds baton, serves a fresh instance with
# --demo on a free loopback port (PA-1 to PA-6 from the seed), and drives
# it as demo/slice-2b-followup.sh does: lead, who completes setup with the
# setup link, and pat, a second person lead invites, each through curl as a
# browser would; the agents through the baton command line, each host in
# its own configuration directory: impl-1, implementer, on box-a, and rev-1,
# reviewer, on box-r, both with decide. Each step checks the facts it claims
# with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep adds 40 waits, items and links at their limits and eight tickets
# waiting for approval, leaves the server running after the checks, prints
# its URL and lead's and pat's passwords (generated for this run), and
# waits for Ctrl-C, so Needs me, the board's chips and the review step can be
# looked at.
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

# head_seq: PA's head sequence number.
head_seq() {
  web GET "/v1/workspaces/PA/events?after=0&limit=1"
  want_status 200 "event.read PA"
  jq -r '.head_seq' <<<"$body"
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

# impl-1, implementer, on box-a, and rev-1, reviewer, on box-r, each with
# decide, which its connection confirms.
for spec in "impl-1|Implementer 1|implementer" "rev-1|Reviewer 1|reviewer"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done
web POST /v1/agents/impl-1/connections '{"idempotency_key":"demo:connection:box-a","host_label":"box-a","workspaces":["PA"],"scopes":["read","write","decide"],"responsible":"lead","confirm":["decide"]}'
want_status 201 "connection.add box-a"
agent box-a enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label box-a
want_rc 0 "baton enroll on box-a"
agent box-a session start --role PA=implementer
want_rc 0 "impl-1's session on box-a"
web POST /v1/agents/rev-1/connections '{"idempotency_key":"demo:connection:box-r","host_label":"box-r","workspaces":["PA"],"scopes":["read","write","decide"],"responsible":"lead","confirm":["decide"]}'
want_status 201 "connection.add box-r"
agent box-r enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label box-r
want_rc 0 "baton enroll on box-r"
agent box-r session start --role PA=reviewer
want_rc 0 "rev-1's session on box-r"
say "baton serve --demo on $engine; lead set up; pat invited to PA; impl-1 on box-a and rev-1 on box-r, each with decide, in session"

# version KEY: a ticket's version, as lead reads it.
version() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# summary_version KEY: a ticket's summary's version.
summary_version() {
  web GET "/v1/tickets/$1/summary"
  want_status 200 "summary.get $1"
  jq -r '.summary.version' <<<"$body"
}

# move BOX KEY TO [JSON]: an agent moves a ticket at its version, with
# JSON's members added to the body; sets rc and out.
move() {
  local extra=${4:-}
  [ -n "$extra" ] || extra='{}'
  call "$1" ticket.transition "key=$2" "$(jq -nc --argjson v "$(version "$2")" --arg to "$3" --argjson x "$extra" '{expected_version:$v,to:$to} + $x')"
}

# claim_move BOX KEY TO: an agent claims a ticket and moves it in the same
# command (claim.take with move_to), as an agent starts work; sets rc and out.
claim_move() {
  call "$1" claim.take "key=$2" "$(jq -nc --argjson v "$(version "$2")" --arg to "$3" '{expected_version:$v,move_to:$to}')"
}

# review BOX KEY: BOX's agent, which has not worked KEY, submits a READY
# review before the move into awaiting-approval.
review() {
  call "$1" review.submit "key=$2" "$(jq -nc --arg k "$2:2c:review:$1" '{idempotency_key:$k,verdict:"READY",body:"Reviewed: ready for approval."}')"
  want_rc 0 "$1 reviews $2"
}

# move_web KEY TO [JSON]: lead moves a ticket on the web.
move_web() {
  local extra=${3:-}
  [ -n "$extra" ] || extra='{}'
  web POST "/v1/tickets/$1/transition" "$(jq -nc --argjson v "$(version "$1")" --arg to "$2" --argjson x "$extra" '{expected_version:$v,to:$to} + $x')"
}

# wait_version KEY ID: a wait's version.
wait_version() {
  web GET "/v1/tickets/$1/waits/$2"
  want_status 200 "wait.get $2"
  jq -r '.wait.version' <<<"$body"
}

# item_version KEY ID: an item's version.
item_version() {
  web GET "/v1/tickets/$1/items/$2"
  want_status 200 "item.get $2"
  jq -r '.item.version' <<<"$body"
}

# owes BOX DIR ID: whether the owed list of BOX's session, by or to it,
# holds wait ID.
owes() {
  call "$1" owed.list "dir=$2" party=me limit=200
  want_rc 0 "owed.list dir=$2 from $1"
  jq -e --arg w "$3" '[.rows[] | select((.waits // []) | index($w))] | length > 0' <<<"$out" >/dev/null
}

# count: lead's one count, from the counts read.
count() {
  web GET "/v1/needs?fields=counts"
  want_status 200 "needs.get fields=counts"
  jq -r '.counts.total' <<<"$body"
}

now_ms() { perl -MTime::HiRes=time -e 'printf "%d", time * 1000'; }

review_fields='{"head_revision":"4f2a9c1e","verification":[{"check":"unit tests","result":"pass","evidence":"50 of 50 passed"}]}'

# to_review BOX KEY [ITEM]: takes a ready ticket to in-review as BOX's
# agent. Leaving in-progress for in-review asks an agent to settle its own
# open items first (settle_items), so the agent keeps ITEM, its open item
# there, open for the review.
to_review() {
  claim_move "$1" "$2" in-progress
  want_rc 0 "$2 to in-progress"
  if [ -n "${3:-}" ]; then
    call "$1" item.settle key="$2" "$(jq -nc --arg k "$2:2c:keep" --arg i "$3" '{idempotency_key:$k,items:[{id:$i,to:"keep"}]}')"
    want_rc 0 "$2's item kept open for the review"
  fi
  move "$1" "$2" in-review "$(jq -nc --argjson s "$(summary_version "$2")" --argjson f "$review_fields" \
    '{fields:$f,summary:{expected_version:$s,status:"Done; 50 of 50 runs pass.",next_step:"Review."}}')"
  want_rc 0 "$2 to in-review"
}

# ---------------------------------------------------------------------------
step=1
call box-a ticket.create ws=PA '{"idempotency_key":"PA:2c:receipt","title":"Receipt shows the gift card total","parent":"PA-3","summary":{"goal":"The receipt shows the total after the gift card, as the checkout does."}}'
want_rc 0 "impl-1 creates the receipt ticket under PA-3"
t7=$(jq -r '.ticket.key' <<<"$out")
[ "$t7" = PA-7 ] || fail "the first new ticket is $t7, not PA-7"
move box-a PA-7 ready
want_rc 0 "PA-7 to ready"
call box-a ticket.create ws=PA '{"idempotency_key":"PA:2c:tax","title":"Tax rule for gift cards","assignees":["rev-1"],"summary":{"goal":"The tax is computed after the gift card."}}'
want_rc 0 "impl-1 creates PA-8 for rev-1"
call box-a link.add key=PA-7 '{"idempotency_key":"PA-7:2c:blocked-by","kind":"blocked-by","target":"PA-8","reason":"The tax rule decides the total."}'
want_rc 0 "PA-7 blocked by PA-8"
blocked_wait=$(jq -r '.wait.id' <<<"$out")
claim_move box-a PA-7 in-progress
want_rc 3 "PA-7 to in-progress while it waits on PA-8"
expect "$out" "409 blocked naming PA-8, owed by rev-1" '.status == 409 and .code == "blocked" and (tostring | contains("PA-8")) and (tostring | contains("rev-1"))'
web GET /v1/tickets/PA-7
expect "$body" "PA-7 in ready under PA-3" '.ticket.state == "ready" and .ticket.parent == "PA-3"'
say "PA-7 under PA-3, ready; PA-8 for rev-1; PA-7 blocked by PA-8 ($blocked_wait); moving PA-7: 409 blocked naming PA-8, owed by rev-1"

# ---------------------------------------------------------------------------
step=2
before=$(head_seq)
call box-a link.add key=PA-8 '{"idempotency_key":"PA-8:2c:loop","kind":"blocked-by","target":"PA-7"}'
want_rc 2 "PA-8 blocked by PA-7"
expect "$out" "dependency_cycle with the path" '.code == "dependency_cycle" and (tostring | contains("PA-7")) and (tostring | contains("PA-8"))'
call box-a link.add key=PA-3 '{"idempotency_key":"PA-3:2c:loop","kind":"child-of","target":"PA-7"}'
want_rc 2 "PA-3 under PA-7"
expect "$out" "dependency_cycle with the path" '.code == "dependency_cycle" and (tostring | contains("PA-3")) and (tostring | contains("PA-7"))'
call box-a link.add key=PA-7 '{"idempotency_key":"PA-7:2c:supersedes","kind":"supersedes","target":"PA-8"}'
want_rc 0 "PA-7 supersedes PA-8"
mid=$(head_seq)
call box-a link.add key=PA-8 '{"idempotency_key":"PA-8:2c:supersedes","kind":"supersedes","target":"PA-7"}'
want_rc 2 "PA-8 supersedes PA-7"
expect "$out" "dependency_cycle with the path" '.code == "dependency_cycle" and (tostring | contains("PA-8"))'
[ "$(head_seq)" = "$mid" ] && [ "$mid" = $((before + 1)) ] || fail "a refused loop wrote an event: PA's head went $before, $mid, $(head_seq)"
say "three loops (a wait, a parent, supersedes) refused 422 dependency_cycle, each naming its path; no event"

# ---------------------------------------------------------------------------
step=3
call box-a wait.add key=PA-7 '{"idempotency_key":"PA-7:2c:actor","kind":"actor","target":"rev-1","reason":"rev-1 confirms the rounding."}'
want_rc 0 "impl-1 waits on rev-1"
w1=$(jq -r '.wait.id' <<<"$out")
owes box-r by "$w1" || fail "rev-1's owed list (by) does not hold $w1"
owes box-a to "$w1" || fail "impl-1's owed list (to) does not hold $w1"
call box-r wait.close key=PA-7 "id=$w1" "$(jq -nc --argjson v "$(wait_version PA-7 "$w1")" '{expected_version:$v,reason:"Rounding confirmed."}')"
want_rc 0 "rev-1 closes $w1"
owes box-r by "$w1" && fail "rev-1 still owes $w1"
owes box-a to "$w1" && fail "$w1 is still owed to impl-1"
call box-a wait.add key=PA-7 '{"idempotency_key":"PA-7:2c:actor-2","kind":"actor","target":"rev-1","reason":"rev-1 checks the receipt layout."}'
want_rc 0 "impl-1 waits on rev-1 again"
w2=$(jq -r '.wait.id' <<<"$out")
call box-r wait.withdraw key=PA-7 "id=$w2" '{"idempotency_key":"PA-7:2c:withdraw-r","reason":"Not mine to withdraw."}'
want_rc 2 "rev-1 withdrawing impl-1's wait"
expect "$out" "403 not_raiser" '.status == 403 and .code == "not_raiser"'
call box-a wait.withdraw key=PA-7 "id=$w2" '{"idempotency_key":"PA-7:2c:withdraw","reason":"Added on the wrong ticket."}'
want_rc 0 "impl-1 withdraws $w2"
expect "$out" "withdrawn" '.wait.state == "cancelled"'
say "an actor wait ($w1) in rev-1's owed list and impl-1's, then in neither once rev-1 closed it; rev-1 withdrawing impl-1's: 403 not_raiser; impl-1 withdrew it"

# ---------------------------------------------------------------------------
step=4
call box-a decision.raise ws=PA '{"idempotency_key":"PA:2c:rounding","kind":"technical","question":"Round the gift card total per line or once?","options":[{"key":"A","label":"Per line","trade_off":"Matches the receipt"},{"key":"B","label":"Once","trade_off":"Simpler"}],"recommendation":{"option":"A","reason":"Matches the receipt."},"addressee":"role:reviewer"}'
want_rc 0 "impl-1 raises the rounding decision"
dr=$(jq -r '.decision.key' <<<"$out")
call box-a item.add key=PA-7 '{"idempotency_key":"PA-7:2c:item-mine","text":"Receipt shows the gift card line","owner":"impl-1","done_when":"The printed receipt lists the gift card and the new total."}'
want_rc 0 "impl-1's item"
i1=$(jq -r '.item.id' <<<"$out")
call box-a item.add key=PA-7 "$(jq -nc --arg d "$dr" '{idempotency_key:"PA-7:2c:item-review",text:"Review the rounding",owner:"role:reviewer",source_decision:$d}')"
want_rc 0 "the reviewer role's item, from $dr"
i2=$(jq -r '.item.id' <<<"$out")
call box-r item.update key=PA-7 "id=$i1" "$(jq -nc --argjson v "$(item_version PA-7 "$i1")" '{expected_version:$v,state:"done"}')"
want_rc 2 "rev-1 ticking impl-1's item"
expect "$out" "403 not_item_owner" '.status == 403 and .code == "not_item_owner"'
call box-r item.update key=PA-7 "id=$i2" "$(jq -nc --argjson v "$(item_version PA-7 "$i2")" \
  '{expected_version:$v,state:"done",fields:{confidence:"verified",evidence:[{url:"https://ci.example.org/runs/8812",url_kind:"ci_run"}]}}')"
want_rc 0 "rev-1 ticks the reviewer item"
expect "$out" "done" '.item.state == "done"'
before=$(head_seq)
call box-a item.add key=PA-7 '{"idempotency_key":"PA-7:2c:item-again","text":"receipt  shows the GIFT card line","owner":"impl-1"}'
want_rc 0 "impl-1 adds the same item again"
expect "$out" "existing: true, the same item" '.existing == true and .item.id == $i' --arg i "$i1"
[ "$(head_seq)" = "$before" ] || fail "an identical item wrote an event"
say "items for impl-1 ($i1, with done_when) and role reviewer ($i2, from $dr); rev-1 ticking impl-1's: 403 not_item_owner; rev-1 ticked its role's, done; an identical item returned existing, with no event"

# ---------------------------------------------------------------------------
step=5
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:2c:question","type":"question","body":"Does the receipt show the gift card before or after tax?","fields":{"addressee":"lead"}}'
want_rc 0 "impl-1 asks lead"
q=$(jq -r '.entry.id' <<<"$out")
call box-a wait.add key=PA-7 "$(jq -nc --arg q "$q" '{idempotency_key:"PA-7:2c:question-wait",kind:"question",target:$q,reason:"The answer decides the layout."}')"
want_rc 0 "impl-1 waits on its question"
wq=$(jq -r '.wait.id' <<<"$out")
web GET "/v1/needs?section=answer"
want_status 200 "lead's Needs me, Answer"
expect "$body" "the question in lead's Answer" '[.sections[0].rows[] | select(.object == $q)] | length == 1' --arg q "$q"
web POST /v1/tickets/PA-7/entries "$(jq -nc --arg q "$q" '{type:"answer",body:"After tax: the gift card pays the taxed total.",fields:{target:$q}}')"
want_status 201 "lead answers on the web"
answered=$(jq -r '.event_seq' <<<"$body")
call box-a wait.get key=PA-7 "id=$wq"
expect "$out" "satisfied in the answer's sequence" '.wait.state == "satisfied" and .wait.satisfied_by_seq == ($s | tonumber)' --arg s "$answered"
say "impl-1 asked lead and waited ($wq); the question was in lead's Answer; lead's answer satisfied the wait in its own sequence ($answered)"

# ---------------------------------------------------------------------------
step=6
call box-a wait.add key=PA-7 '{"idempotency_key":"PA-7:2c:ci","kind":"external","condition":{"ref":"9c41e7a","event":"run.completed","status":"success"},"reason":"CI on the fix."}'
want_rc 0 "impl-1 waits on CI for 9c41e7a"
we=$(jq -r '.wait.id' <<<"$out")
call box-a wait.close key=PA-7 "id=$we" "$(jq -nc --argjson v "$(wait_version PA-7 "$we")" '{expected_version:$v}')"
want_rc 2 "impl-1 closing an external wait"
expect "$out" "403 not_wait_party" '.status == 403 and .code == "not_wait_party"'
web POST "/v1/tickets/PA-7/waits/$we/close" "$(jq -nc --argjson v "$(wait_version PA-7 "$we")" '{expected_version:$v,reason:"CI is green on 9c41e7a."}')"
want_status 200 "lead closes it"
expect "$body" "closed" '.wait.state == "satisfied"'
say "an external wait on 9c41e7a ($we): impl-1 closing it 403 not_wait_party; lead closed it"

# ---------------------------------------------------------------------------
step=7
move box-r PA-8 ready
want_rc 0 "PA-8 to ready"
to_review box-r PA-8
review box-a PA-8
move box-r PA-8 awaiting-approval
want_rc 0 "PA-8 to awaiting-approval"
move_web PA-8 approved '{"asks":[{"text":"Write the tax rule down"}]}'
want_status 200 "lead approves PA-8, with one thing still to do"
call box-r item.list key=PA-8 state=open
want_rc 0 "PA-8's open items"
expect "$out" "the ask as rev-1's item" '[.items[] | [.text, .owner]] == [["Write the tax rule down", "rev-1"]]'
i8=$(jq -r '.items[0].id' <<<"$out")
move_web PA-8 done '{"fields":{"merged_revision":"9c41e7a"}}'
want_status 409 "PA-8 to done with it open"
expect "$body" "409 blocked naming the item" '.code == "blocked" and (tostring | contains($i))' --arg i "$i8"
call box-r item.update key=PA-8 "id=$i8" "$(jq -nc --argjson v "$(item_version PA-8 "$i8")" \
  '{expected_version:$v,state:"done",fields:{confidence:"verified",evidence:[{url:"https://ci.example.org/runs/8812",url_kind:"ci_run"}]}}')"
want_rc 0 "rev-1 does it"
move_web PA-8 done '{"fields":{"merged_revision":"9c41e7a"}}'
want_status 200 "PA-8 to done"
done_seq=$(jq -r '.event_seq' <<<"$body")
call box-a wait.get key=PA-7 "id=$blocked_wait"
expect "$out" "PA-7's wait satisfied in PA-8's move" '.wait.state == "satisfied" and .wait.satisfied_by_seq == ($s | tonumber)' --arg s "$done_seq"
claim_move box-a PA-7 in-progress
want_rc 0 "PA-7 moves"
move_web PA-8 ready '{"reason":"The tax rule changed again."}'
want_status 200 "lead reopens PA-8"
web GET "/v1/workspaces/PA/events?after=$done_seq&limit=200&types=wait.reopened"
expect "$body" "wait.reopened" '[.events[] | select(.type == "wait.reopened")] | length == 1'
call box-a item.add key=PA-8 '{"idempotency_key":"PA-8:2c:item","text":"Name the new rule in the receipt","owner":"rev-1"}'
want_rc 0 "an item on PA-8"
i8=$(jq -r '.item.id' <<<"$out")
move_web PA-8 wont-fix '{"fields":{"wont_fix_reason":"The rule stays as it was."}}'
want_status 200 "PA-8 to wont-fix"
call box-a item.get key=PA-8 "id=$i8"
expect "$out" "PA-8's open item dropped by its close" '.item.state == "dropped"'
move_web PA-8 ready '{"reason":"It changed after all."}'
want_status 200 "lead reopens PA-8 again"
call box-a item.get key=PA-8 "id=$i8"
expect "$out" "the dropped item restored" '.item.state == "open"'
say "lead approved PA-8 with one thing still to do, rev-1's item; done before it: 409 blocked; done after it satisfied PA-7's wait in its own move ($done_seq); PA-7 moved; lead reopened PA-8: wait.reopened; closed as wont-fix it dropped its open item, reopened it restored it"

# ---------------------------------------------------------------------------
step=8
call box-a ticket.create ws=PA '{"idempotency_key":"PA:2c:nine","title":"Refund line on the order page","summary":{"goal":"A refunded order shows the refund line and the new total."}}'
want_rc 0 "impl-1 creates PA-9"
call box-a item.add key=PA-9 '{"idempotency_key":"PA-9:2c:item","text":"Refund line shows the right total","owner":"impl-1","done_when":"50 refund runs total correctly."}'
want_rc 0 "an item on PA-9"
i9=$(jq -r '.item.id' <<<"$out")
move box-a PA-9 ready
want_rc 0 "PA-9 to ready"
to_review box-a PA-9 "$i9"
review box-r PA-9
call box-a item.update key=PA-9 "id=$i9" "$(jq -nc --argjson v "$(item_version PA-9 "$i9")" '{expected_version:$v,state:"done"}')"
want_rc 0 "impl-1 ticks it done without evidence"
move box-a PA-9 awaiting-approval
want_rc 3 "PA-9 to awaiting-approval with an unverified item"
expect "$out" "409 blocked naming the item, unverified" '.code == "blocked" and (tostring | contains($i)) and (tostring | contains("unverified"))' --arg i "$i9"
call box-a item.update key=PA-9 "id=$i9" "$(jq -nc --argjson v "$(item_version PA-9 "$i9")" \
  '{expected_version:$v,fields:{confidence:"verified",evidence:[{url:"https://ci.example.org/runs/8813",url_kind:"ci_run"}]}}')"
want_rc 0 "impl-1 adds the evidence"
move box-a PA-9 awaiting-approval
want_rc 0 "PA-9 to awaiting-approval"
say "PA-9's item ticked done without evidence held the move (409 blocked, unverified); with evidence it moved to awaiting-approval"

# ---------------------------------------------------------------------------
step=9
web GET "/v1/needs?section=approve"
want_status 200 "lead's Approve"
expect "$body" "PA-9 in lead's Approve" '[.sections[0].rows[] | select(.kind == "approval" and .ticket == "PA-9")] | length == 1'
with_wait=$(count)
move box-r PA-9 approved
want_rc 2 "rev-1 approving PA-9"
expect "$out" "403 human_only" '.status == 403 and .code == "human_only"'
move_web PA-9 approved
want_status 200 "lead approves PA-9 on the web"
web GET "/v1/workspaces/PA/events?after=0&limit=500&types=wait.satisfied"
expect "$body" "PA-9's approval wait satisfied" '[.events[] | select((.tickets // []) | index("PA-9"))] | length == 1'
after=$(count)
[ "$after" = $((with_wait - 1)) ] || fail "lead's count went from $with_wait to $after after approving, want one less"
say "PA-9 in lead's Approve, counted ($with_wait); rev-1 approving: 403 human_only; lead approved, satisfying its approval wait; the count fell to $after"

# ---------------------------------------------------------------------------
step=10
looks='[{"url":"https://design.example.org/receipt#v2","label":"Receipt, version 2","kind":"design"},{"url":"https://git.example.org/shop/pull/42","label":"The fix","kind":"pull_request"}]'
call box-a decision.raise ws=PA "$(jq -nc --argjson l "$looks" '{idempotency_key:"PA:2c:about",kind:"technical",question:"Show the gift card above or below the tax line?",
  options:[{key:"A",label:"Above",trade_off:"Matches the checkout",look:{n:1,fragment:"#above"}},{key:"B",label:"Below",trade_off:"Matches the invoice"}],
  recommendation:{option:"A",reason:"Matches the checkout."},addressee:"lead",fields:{about:["PA-7","PA-8"],looks:$l}}')"
want_rc 0 "impl-1 raises a decision about PA-7 and PA-8 with two looks"
da=$(jq -r '.decision.key' <<<"$out")
web GET "/v1/tickets/PA-7/waits?state=open"
expect "$body" "no wait on PA-7 for it" '[.waits[] | select(.kind == "decision")] | length == 0'
call box-a decision.raise ws=PA '{"idempotency_key":"PA:2c:userinfo","kind":"technical","question":"Which receipt?","options":[{"key":"A","label":"One","trade_off":"x"},{"key":"B","label":"Two","trade_off":"y"}],"recommendation":{"option":"A","reason":"z"},"addressee":"lead","fields":{"looks":[{"url":"https://name@design.example.org/receipt","label":"Receipt","kind":"design"}]}}'
want_rc 2 "a look whose address has user information"
expect "$out" "422 invalid_reference" '.code == "invalid_reference"'
web GET "/v1/decisions/$da"
want_status 200 "decision.get $da"
web POST "/v1/decisions/$da/answers" "$(jq -nc --argjson v "$(jq -r '.decision.version' <<<"$body")" '{expected_version:$v,kind:"option",option:"A"}')"
want_status 201 "lead answers $da"
web GET "/v1/decisions/$da"
expect "$body" "both looks kept once answered" '(.decision.looks | length) == 2 and .decision.state == "answered"'
web GET "/v1/decisions?q=gift+card+above"
expect "$body" "the row counts two looks" '[.decisions[] | select(.key == $k) | .looks] == [2]' --arg k "$da"
did=$(sql "SELECT id FROM decision WHERE number = ${da#PA-D} AND workspace_id = (SELECT id FROM workspace WHERE key = 'PA')")
entry_on() {
  sql "SELECT e.body || '|' || e.fields FROM entry e JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id
    WHERE e.type = 'decision' AND e.decision_id = '$did' AND t.number = $1"
}
e7=$(entry_on 7)
e8=$(entry_on 8)
[ -n "$e7" ] && [ "$e7" = "$e8" ] || fail "the answer's entries on PA-7 and PA-8 differ: PA-7's: $e7; PA-8's: $e8"
say "$da about PA-7 and PA-8, with a mock-up and a pull request: no wait; lead's answer written on both, byte for byte; both looks kept once answered; its row counts 2; a look with user information in its address: 422"

# ---------------------------------------------------------------------------
step=11
# rev-1 keeps a cursor for each kind of wait: its addressed-to-me wait,
# run first, starts at each workspace's head and saves its cursor there.
rc=0
"$baton" --config-dir "$tmp/box-r" wait --addressed-to-me --timeout 1s --json >"$tmp/wait.out" 2>"$tmp/wait.err" || rc=$?
[ "$rc" = 8 ] || fail "rev-1's first addressed wait exited $rc, want 8: $(cat "$tmp/wait.err")"
# baton wait exits at the first event its filter matches; --all gathers
# what follows within 2 s into the same wake, so it waits for the burst.
"$baton" --config-dir "$tmp/box-r" wait --all --timeout 30s --json >"$tmp/burst.out" 2>"$tmp/burst.err" &
wait_pid=$!
bg_pids+=("$wait_pid")
for _ in $(seq 1 100); do
  grep -q "starting at" "$tmp/burst.err" 2>/dev/null && break
  sleep 0.1
done
sleep 0.5
call box-a decision.raise ws=PA '{"idempotency_key":"PA:2c:to-reviewers","kind":"technical","question":"Keep the receipt font?","options":[{"key":"A","label":"Keep","trade_off":"Known"},{"key":"B","label":"Change","trade_off":"Fresh"}],"recommendation":{"option":"A","reason":"Known."},"addressee":"role:reviewer"}'
want_rc 0 "impl-1 raises to role reviewer"
dw=$(jq -r '.decision.key' <<<"$out")
as pat PATCH /v1/tickets/PA-2 "$(jq -nc --argjson v "$(version PA-2)" '{expected_version:$v,title:"Docs: list every keyboard shortcut"}')"
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:2c:ask-rev","type":"question","body":"Is the rounding final?","fields":{"addressee":"rev-1"}}'
want_rc 0 "impl-1 asks rev-1"
t0=$(now_ms)
rc=0
wait "$wait_pid" || rc=$?
took=$(($(now_ms) - t0))
[ "$rc" = 0 ] || fail "baton wait --all exited $rc: $(cat "$tmp/burst.err")"
# The burst closes 2 s after the decision woke it, and its last read
# may hold a second more.
[ "$took" -le 3000 ] || fail "baton wait --all exited ${took} ms after the question"
burst=$(cat "$tmp/burst.out")
jq -s -e --arg d "$dw" 'any(.[]; .object == $d) and any(.[]; .type == "entry.appended")' <<<"$burst" >/dev/null ||
  fail "baton wait --all printed: $burst"
# What of it concerns rev-1: its addressed wait reads on from its cursor,
# naming the decision to its role and the question to it, not pat's edit.
rc=0
"$baton" --config-dir "$tmp/box-r" wait --addressed-to-me --timeout 10s --json >"$tmp/wait.out" 2>"$tmp/wait.err" || rc=$?
[ "$rc" = 0 ] || fail "rev-1's addressed wait exited $rc: $(cat "$tmp/wait.err")"
woke=$(cat "$tmp/wait.out")
jq -s -e --arg d "$dw" 'any(.[]; .object == $d) and any(.[]; .type == "entry.appended") and all(.[]; (.tickets // []) | index("PA-2") | not)' <<<"$woke" >/dev/null ||
  fail "rev-1's addressed wait printed: $woke"
rc=0
"$baton" --config-dir "$tmp/box-r" wait --addressed-to-me --timeout 3s --json >"$tmp/wait.out" 2>"$tmp/wait.err" || rc=$?
[ "$rc" = 8 ] || fail "the quiet wait exited $rc, want 8: $(cat "$tmp/wait.err")"
say "rev-1's baton wait --all exited 0 within ${took} ms of the question, with the burst: $dw (to its role) and impl-1's question; its addressed wait, from its cursor, named both and not pat's edit of PA-2; with nothing to come, --timeout 3s exited 8"

# ---------------------------------------------------------------------------
step=12
web GET /v1/workspaces/PA/config
cfg=$body
seed='[{"name":"reversal","answerable_by":["human"],"roles":["owner"]},
  {"name":"product-direction","answerable_by":["human"],"roles":["owner"],"delegable":true},
  {"name":"merge","answerable_by":["human"]},
  {"name":"scope","answerable_by":["human"],"delegable":true},
  {"name":"process","answerable_by":["human","role:coordinator"],"ratification":"required","auto_default":true,"min_deadline":86400},
  {"name":"technical","answerable_by":["any"],"delegable":true,"auto_default":true,"min_deadline":14400,"ratification":"on_request"}]'
web PUT /v1/workspaces/PA/config "$(jq -c --argjson seed "$seed" '{expected_version:.config_version,idempotency_key:"demo:2c:drill",
  config:(.config + {decision_kinds:((if (.config.decision_kinds // []) == [] then $seed else .config.decision_kinds end)
      + [{name:"drill",answerable_by:["any"],auto_default:true,min_deadline:2}]),
    raise_rules:{agent_default_kind:"scope",agent_kinds:["technical","process","drill"]}})}' <<<"$cfg")"
want_status 200 "config.change adding the drill kind"
# lead asks impl-1: a decision addressed to a person is a person's to
# answer, so its default would escalate rather than apply (A6).
due=$(($(now_ms) + 3000))
web POST /v1/workspaces/PA/decisions "$(jq -nc --argjson d "$due" '{idempotency_key:"PA:2c:drill",kind:"drill",question:"Vacuum nightly or weekly?",
  options:[{key:"A",label:"Nightly",trade_off:"Busy"},{key:"B",label:"Weekly",trade_off:"Enough"}],recommendation:{option:"B",reason:"Enough."},
  addressee:"impl-1",fields:{default:{option:"B",deadline:$d,on_deadline:"apply_default"}}}')"
want_status 201 "lead raises a drill decision to impl-1"
dd=$(jq -r '.decision.key' <<<"$body")
for _ in $(seq 1 150); do
  web GET "/v1/decisions/$dd"
  [ "$(jq -r '.decision.state' <<<"$body")" != open ] && break
  sleep 0.1
done
web GET "/v1/needs?section=check"
want_status 200 "lead's Check"
row=$(jq -c --arg d "$dd" '[(.sections[0].checks // [])[] | select(.object == $d)][0]' <<<"$body")
[ "$row" != null ] || fail "$dd is not in lead's Check: $body"
checks=$(jq -r '.counts.check' <<<"$body")
web POST /v1/read-markers "$(jq -c '{scope:"check",at:.at,id:.id}' <<<"$row")"
want_status 200 "lead acknowledges through $dd"
web GET "/v1/needs?fields=counts"
expect "$body" "Check acknowledged" '.counts.check == 0'
web GET "/v1/tickets/PA-7?view=current"
want_status 200 "PA-7's current state"
[ "${#body}" -le 16384 ] || fail "PA-7's current-state view is ${#body} bytes"
web GET "/v1/decisions/$dd"
state=$(jq -r '.decision.state' <<<"$body")
stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" || fail "baton audit verify: $(cat "$tmp/agent.err")"
say "$dd fell due and was $state; it was in lead's Check ($checks), then 0 once acknowledged; PA-7's current state within 16 KB; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  : >"$tmp/cookies-lead"
  csrf_lead=""
  web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
  want_status 200 "lead signs in again"
  csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  # Waits, items and links at their limits on one ticket.
  long=$(printf 'w%.0s' $(seq 1 200))
  call box-a ticket.create ws=PA '{"idempotency_key":"PA:2c:limits","title":"Every wait, item and link at its limit","summary":{"goal":"A ticket to look at."}}'
  want_rc 0 "the limits ticket"
  tl=$(jq -r '.ticket.key' <<<"$out")
  for n in $(seq 1 14); do
    call box-a wait.add "key=$tl" "$(jq -nc --arg n "$n" --arg r "$long" '{idempotency_key:("PA:2c:limits:wait:" + $n),kind:"external",
      condition:{ref:("run-" + $n),event:"run.completed",status:"success"},reason:$r}')"
    call box-a item.add "key=$tl" "$(jq -nc --arg n "$n" --arg r "$long" '{idempotency_key:("PA:2c:limits:item:" + $n),text:($r | .[0:190] + $n),
      owner:"impl-1",done_when:$r}')"
    call box-a link.add "key=$tl" "$(jq -nc --arg n "$n" '{idempotency_key:("PA:2c:limits:link:" + $n),kind:"external",
      url:("https://git.example.org/shop/pull/" + $n),url_kind:"pull_request"}')"
  done
  # Eight tickets waiting for approval, each about its own change, so the
  # find check sees eight different tickets.
  changes=("the refund email" "the tax line" "the receipt footer" "the coupon field"
    "the wishlist page" "the stock badge" "the invoice layout" "the address form")
  for n in $(seq 1 8); do
    call box-a ticket.create ws=PA "$(jq -nc --arg n "$n" --arg c "${changes[$((n - 1))]}" \
      '{idempotency_key:("PA:2c:approve:" + $n),title:("Ready for approval: " + $c),summary:{goal:"Approve me."}}')"
    k=$(jq -r '.ticket.key' <<<"$out")
    move box-a "$k" ready
    to_review box-a "$k"
    review box-r "$k"
    move box-a "$k" awaiting-approval
  done
  say "$tl holds waits, items and links at their limits; eight more tickets wait for approval"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  handle:   lead"
  echo "  password: $password"
  echo "  handle:   pat"
  echo "  password: $pat_password"
  echo "Open $url/ for Needs me, $url/w/PA/board for the For you chips. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
