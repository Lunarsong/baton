#!/usr/bin/env bash
# The arcs demo (arcs plan, section 8): arcs and the focus, end to end.
# pat, a member without the arcs permission, is refused a focus change
# (arcs_permission_required); lead gives pat the arcs permission at edit
# and coord-1 arcs_propose; lead files an arc and presses Shape this,
# while impl-1's idea waits on nobody; plan-1 shapes the arc outside
# Now, counted in the capacity; pat approves it at Now #2 in one command;
# plan-1 makes seven children and parks the arc on them; the
# implementers' ready lists follow Now's ranks and leave Next out; a send
# back to shaping is a person's and needs a reason, and takes the arc's
# tickets out of the ready lists until it is approved again; coord-1
# proposes at least 2 on an arc and may not change the focus itself (its
# connection lacks the arcs scope); once lead approves, impl-3's claim
# elsewhere is refused as reserved for that arc; lead pauses an arc with
# a smaller arc excepted, its holder is told, its work is refused and the
# smaller arc's is still offered; the arc is refused Checking while its
# children are open, then is checked, accepted, reopened to the top of
# Next and accepted again; baton audit verify passes.
#
#   demo/arcs.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/arcs.sh --engine postgres
#
# It needs bash, curl, jq, perl and Go, and sqlite3 or psql. It builds
# baton, serves a fresh instance with --demo on a free loopback port (PA-1
# to PA-6 from the seed), and drives it as demo/slice-3.sh does: lead,
# who completes setup with the setup link, and pat, a member lead
# invites, each through curl as a browser would; the agents through the
# baton command line, each host in its own configuration directory:
# plan-1 (planner) on box-p, rev-1 (reviewer) on box-r, impl-1, impl-2
# and impl-3 (implementers) on box-a, box-b and box-c, and coord-1
# (coordinator) on box-k. PA's capacity is 5 claims. Each step checks
# the facts it claims with jq, and prints one line. Ticket keys are read
# from the server's replies, never assumed.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep then starts the server again and leaves coord-1's focus proposal
# waiting and the paused arc with its exception, prints the URL and
# lead's and pat's passwords (generated for this run), and waits for
# Ctrl-C.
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
    -h | --help) sed -n '2,42p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/arcs.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go perl shasum "$db_tool"; do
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
    kill -KILL "$p" 2>/dev/null || true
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

# now_ms prints the time in milliseconds.
now_ms() { perl -MTime::HiRes=time -e 'printf("%d\n", time() * 1000)'; }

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

# refused CODE WHAT: fail unless the last agent command was refused with
# the problem CODE.
refused() {
  [ "$rc" != 0 ] || fail "$2: expected $1, but it succeeded: $out"
  expect "$out" "$2" '.code == $c' --arg c "$1"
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

# The agents, each an agent member of PA with its role.
for spec in "plan-1|Planner 1|planner" "rev-1|Reviewer 1|reviewer" "impl-1|Implementer 1|implementer" \
  "impl-2|Implementer 2|implementer" "impl-3|Implementer 3|implementer" "coord-1|Coordinator 1|coordinator"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done

# connect BOX HANDLE ROLE SCOPES: a connection for HANDLE on BOX with
# SCOPES (JSON), confirming each power among them, enrolled from BOX, and
# a session in PA as ROLE.
connect() {
  web POST "/v1/agents/$2/connections" "$(jq -nc --arg b "$1" --argjson s "$4" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:$s,responsible:"lead"}
     + ([$s[] | select(. == "decide" or . == "propose" or . == "provision" or startswith("arcs"))] as $c
        | if ($c | length) > 0 then {confirm:$c} else {} end)')"
  want_status 201 "connection.add $1"
  agent "$1" enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label "$1"
  want_rc 0 "baton enroll on $1"
  agent "$1" session start --role "PA=$3"
  want_rc 0 "the session on $1"
}
connect box-p plan-1 planner '["read","write","arcs_propose"]'
connect box-r rev-1 reviewer '["read","write"]'
connect box-a impl-1 implementer '["read","write"]'
connect box-b impl-2 implementer '["read","write"]'
connect box-c impl-3 implementer '["read","write"]'

# ikey WHAT: a fresh idempotency key; random, since the helpers that take
# one run in command substitutions.
ikey() { echo "demo:$1:$(random 12)"; }

# version KEY: a ticket's version, as lead reads it.
version() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# state KEY: a ticket's state, as lead reads it.
state() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.state' <<<"$body"
}

# hmove WHO KEY TO [JSON]: lead or pat moves a ticket at its version, with
# JSON's members added to the body; sets status and body.
hmove() {
  local extra=${4:-}
  [ -n "$extra" ] || extra='{}'
  local v
  v=$(version "$2")
  as "$1" POST "/v1/tickets/$2/transition" "$(jq -nc --argjson v "$v" --arg to "$3" --argjson x "$extra" '{expected_version:$v,to:$to} + $x')"
}

# move BOX KEY TO [JSON]: an agent moves a ticket at its version; sets rc
# and out.
move() {
  local extra=${4:-}
  [ -n "$extra" ] || extra='{}'
  call "$1" ticket.transition "key=$2" "$(jq -nc --argjson v "$(version "$2")" --arg to "$3" --argjson x "$extra" '{expected_version:$v,to:$to} + $x')"
}

# claim BOX KEY [TO]: an agent's claim.take, moving the ticket to TO when
# it is given; sets rc and out.
claim() {
  if [ -n "${3:-}" ]; then
    call "$1" claim.take "key=$2" "$(jq -nc --arg k "$(ikey claim)" --argjson v "$(version "$2")" --arg to "$3" '{idempotency_key:$k,expected_version:$v,move_to:$to}')"
  else
    call "$1" claim.take "key=$2" "$(jq -nc --arg k "$(ikey claim)" '{idempotency_key:$k}')"
  fi
}

# review BOX KEY: BOX's agent submits a READY review of KEY.
review() {
  call "$1" review.submit "key=$2" "$(jq -nc --arg k "$(ikey review)" '{idempotency_key:$k,verdict:"READY",body:"Read it through and ran the checks: all pass."}')"
  want_rc 0 "$1's review of $2"
}

# file TITLE [JSON]: lead files a ticket in PA with a goal and JSON's
# members; prints its key.
file() {
  local extra=${2:-}
  [ -n "$extra" ] || extra='{}'
  web POST /v1/workspaces/PA/tickets "$(jq -nc --arg k "$(ikey file)" --arg t "$1" --argjson x "$extra" \
    '{idempotency_key:$k,title:$t,summary:{goal:($t + " ships with every check green.")}} + $x')"
  want_status 201 "ticket.create $1"
  jq -r '.ticket.key' <<<"$body"
}

# child TITLE ARC: lead files a ticket under ARC and moves it to ready;
# prints its key.
child() {
  local k
  k=$(file "$1" "$(jq -nc --arg p "$2" '{parent:$p}')")
  hmove lead "$k" ready
  want_status 200 "$k to ready"
  echo "$k"
}

# arc TITLE PLACE [PARENT]: lead files an arc, presses Shape this, claims
# it into shaping, writes one plan item, submits the plan and approves it
# at PLACE (now:N, next, later, or "" for none), as the soak's arcs are
# made; prints its key.
arc() {
  local extra='{"type":"arc"}' k
  [ -z "${3:-}" ] || extra=$(jq -nc --arg p "$3" '{type:"arc",parent:$p}')
  k=$(file "$1" "$extra")
  hmove lead "$k" to-shape
  want_status 200 "$k: shape this"
  web POST "/v1/tickets/$k/claim" "$(jq -nc --arg i "$(ikey claim)" --argjson v "$(version "$k")" '{idempotency_key:$i,expected_version:$v,move_to:"shaping"}')"
  want_status 200 "lead claims $k into shaping"
  web POST "/v1/tickets/$k/items" "$(jq -nc --arg i "$(ikey item)" --arg t "$1: the first step" '{idempotency_key:$i,text:$t,done_when:"Its tests pass"}')"
  want_status 201 "item.add on $k"
  hmove lead "$k" plan-review
  want_status 200 "$k to plan-review"
  if [ -n "$2" ]; then
    hmove lead "$k" building "$(jq -nc --arg p "$2" '{place:$p}')"
  else
    hmove lead "$k" building
  fi
  want_status 200 "$k approved at ${2:-no place}"
  echo "$k"
}

# focus: PA's focus as lead reads it, into body.
focus() {
  web GET /v1/workspaces/PA/focus
  want_status 200 "focus.get PA"
}

# ready_list BOX: BOX's agent's ready_for=me in PA, as a JSON array of keys.
ready_list() {
  call "$1" ticket.list ws=PA ready_for=me
  want_rc 0 "$1's ready_for=me"
  jq -c '[.tickets[].key]' <<<"$out"
}

# needs WHO: WHO's Needs me, into body.
needs() {
  as "$1" GET /v1/needs
  want_status 200 "needs.get as $1"
}

# config: PA's config and its version, as lead reads them, into cfg and cfg_version.
config() {
  web GET /v1/workspaces/PA/config
  want_status 200 "config.get PA"
  cfg=$(jq -c '.config' <<<"$body")
  cfg_version=$(jq -r '.config_version' <<<"$body")
}

# set_config FILTER: lead applies a jq FILTER to PA's config.
set_config() {
  config
  local prog="{expected_version: \$v, config: (\$c | $1)}" put
  put=$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" "$prog")
  web PUT /v1/workspaces/PA/config "$put"
  want_status 200 "lead edits PA's config: $1"
}

# The world the steps start from: PA's capacity of 5 claims; PA-10's
# place in the plan (Search revamp) building at Now #1, PA-30's (Checkout
# redesign) at Now #2 with PA-38's (Checkout receipts) inside it, PA-20's
# (Gift cards) in Next; ready work under each; impl-2 at work under the
# checkout arc.
set_config '.limits = ((.limits // {}) + {workspace: 5})'
search=$(arc "Search revamp" now:1)
w1=$(child "Search index" "$search")
w2=$(child "Search suggestions" "$search")
search_work=("$w1" "$w2")
gift=$(arc "Gift cards" next)
w1=$(child "Gift card balance" "$gift")
w2=$(child "Gift card codes" "$gift")
gift_work=("$w1" "$w2")
checkout=$(arc "Checkout redesign" now:2)
totals=$(child "Gift card totals" "$checkout")
refunds=$(child "Gift card refunds" "$checkout")
receipts=$(arc "Checkout receipts" "" "$checkout")
on_receipt=$(child "Gift card on the receipt" "$receipts")
claim box-b "$totals" in-progress
want_rc 0 "impl-2 claims $totals"
focus
expect "$body" "the starting focus" '[.now[].arc] == [$a, $b] and [.next[].arc] == [$c] and .capacity == 5' \
  --arg a "$search" --arg b "$checkout" --arg c "$gift"
say "Now: $search, $checkout; Next: $gift; $receipts inside $checkout; impl-2 works $totals; capacity 5"

# ---------------------------------------------------------------------------
step=1
# A person's arcs level is their membership's, checked by the handler:
# pat, at none, is refused even the focus as it stands.
focus
unchanged=$(jq -c '{expected_version: .version, now_max: .now_max,
  now: [.now[] | {arc} + (if .at_least > 0 then {at_least} else {} end) + (if (.at_most // 0) > 0 then {at_most} else {} end)],
  next: [.next[] | {arc}], loose_at: .loose_at}' <<<"$body")
as pat PUT /v1/workspaces/PA/focus "$unchanged"
want_status 403 "pat's focus change without the arcs permission"
expect "$body" "pat's refusal" '.code == "arcs_permission_required" and .needed == "edit"'
web GET /v1/workspaces/PA/members/pat
want_status 200 "member.get pat"
web PATCH /v1/workspaces/PA/members/pat "$(jq -nc --argjson v "$(jq '.member.version' <<<"$body")" '{expected_version:$v,arcs:"edit"}')"
want_status 200 "member.update pat arcs edit"
seq=$(jq -r '.event_seq' <<<"$body")
web GET /v1/workspaces/PA/members/pat
want_status 200 "member.get pat"
expect "$body" "pat's arcs permission" 'any(.. | objects | select(.handle? == "pat"); .arcs == "edit")'
web GET "/v1/workspaces/PA/events?after=$((seq - 1))&limit=1"
want_status 200 "event.read PA"
expect "$body" "the member.updated event" '.events[0].type == "member.updated" and .events[0].object_type == "member"'
coord_scopes='["read","write","arcs_propose"]'
web POST /v1/agents/coord-1/connections "$(jq -nc --argjson s "$coord_scopes" \
  '{idempotency_key:"demo:connection:box-k:unconfirmed",host_label:"box-k",workspaces:["PA"],scopes:$s,responsible:"lead"}')"
want_status 422 "coord-1's connection with arcs_propose unconfirmed"
expect "$body" "the confirmation asked for" '.code == "confirmation_required" and (tostring | contains("arcs_propose"))'
connect box-k coord-1 coordinator "$coord_scopes"
say "pat, refused a focus change at none (arcs_permission_required, edit), holds arcs at edit (member.updated); coord-1's connection confirmed arcs_propose after confirmation_required named it"

# ---------------------------------------------------------------------------
step=2
baskets=$(file "Saved baskets" '{"type":"arc"}')
hmove lead "$baskets" to-shape
want_status 200 "lead presses Shape this on $baskets"
call box-a ticket.create ws=PA "$(jq -nc --arg k "$(ikey idea)" \
  '{idempotency_key:$k,type:"arc",title:"Search by photo",summary:{goal:"A photo finds the products in it."}}')"
want_rc 0 "impl-1 files an idea"
idea=$(jq -r '.ticket.key' <<<"$out")
[ "$(state "$idea")" = idea ] || fail "impl-1's idea $idea is in $(state "$idea"); want idea"
list=$(ready_list box-p)
expect "$list" "plan-1's ready list" 'index($k) != null' --arg k "$baskets"
for who in lead pat; do
  needs "$who"
  expect "$body" "$who's Needs me" '[.sections[]?.rows[]?.ticket] | index($k) == null' --arg k "$idea"
done
say "$baskets is in plan-1's ready list; impl-1's idea $idea is in nobody's Needs me"

# ---------------------------------------------------------------------------
step=3
focus
free=$(jq -r '.places_free // 0' <<<"$body")
claim box-p "$baskets" shaping
want_rc 0 "plan-1 claims $baskets into shaping"
focus
expect "$body" "the capacity after plan-1's claim" '(.places_free // 0) == ($f - 1) and ([.now[].arc] | index($k) == null)' \
  --argjson f "$free" --arg k "$baskets"
items=()
for i in 1 2 3 4 5 6 7; do
  call box-p item.add "key=$baskets" "$(jq -nc --arg k "$(ikey item)" --arg t "Saved baskets step $i" --arg d "Step $i passes its tests" \
    '{idempotency_key:$k,text:$t,done_when:$d}')"
  want_rc 0 "plan-1's item $i"
  items+=("$(jq -r '.item.id' <<<"$out")")
done
move box-p "$baskets" plan-review
want_rc 0 "plan-1 submits the plan"
review box-r "$baskets"
needs lead
expect "$body" "lead's Approve rows, who asked for the plan" '[.sections[] | select(.section == "approve") | .rows[] | select(.ticket == $k)] | length == 1' --arg k "$baskets"
needs pat
expect "$body" "pat's Approve rows: none, and one plan that waits on lead" '.sections[] | select(.section == "approve")
  | ([.rows[]? | select(.ticket == $k)] | length == 0) and .others == 1 and .others_of == ["lead"]' --arg k "$baskets"
say "plan-1 shapes $baskets outside Now, counted in Capacity ($free places free, then $((free - 1))); rev-1 reviews; lead, who asked for the plan, has one Approve row, and pat reads that one waits on lead"

# ---------------------------------------------------------------------------
step=4
before=$(head_seq)
hmove pat "$baskets" building '{"place":"now:2"}'
want_status 200 "pat approves $baskets at Now #2"
web GET "/v1/workspaces/PA/events?after=$before&limit=20"
want_status 200 "event.read PA"
expect "$body" "the approval's events" '[.events[].type] as $t | ($t | index("ticket.transitioned")) != null and ($t | index("focus.changed")) != null'
types=$(jq -r '[.events[].type] | join(", ")' <<<"$body")
focus
expect "$body" "Now after the approval" '[.now[].arc] == [$a, $k, $b]' --arg a "$search" --arg k "$baskets" --arg b "$checkout"
say "pat approves $baskets at Now #2 in one command: $types"

# ---------------------------------------------------------------------------
step=5
children=()
for i in 1 2 3 4 5 6 7; do
  call box-p ticket.create ws=PA "$(jq -nc --arg k "$(ikey child)" --arg t "Saved baskets step $i" --arg p "$baskets" --arg it "${items[$((i - 1))]}" \
    '{idempotency_key:$k,title:$t,parent:$p,summary:{goal:($t + " works end to end.")},fields:{from_item:$it}}')"
  want_rc 0 "plan-1's child $i"
  c=$(jq -r '.ticket.key' <<<"$out")
  move box-p "$c" ready
  want_rc 0 "$c to ready"
  children+=("$c")
done
for c in "${children[@]}"; do
  web GET "/v1/tickets/$c"
  want_status 200 "ticket.get $c"
  expect "$body" "$c's parent" '.ticket.parent == $p' --arg p "$baskets"
  call box-p wait.add "key=$baskets" "$(jq -nc --arg k "$(ikey wait)" --arg c "$c" \
    '{idempotency_key:$k,kind:"ticket",target:$c,reason:"The arc is checked once its children are done."}')"
  want_rc 0 "plan-1's wait on $c"
done
call box-p handoff.write "key=$baskets" "$(jq -nc --arg k "$(ikey park)" \
  '{idempotency_key:$k,park:true,stopped_at:"Seven children made from the plan.",next:["Move to Checking once they are done"]}')"
want_rc 0 "plan-1 parks $baskets"
list=$(ready_list box-p)
expect "$list" "plan-1's ready list while the arc is parked" 'index($k) == null' --arg k "$baskets"
say "plan-1 makes ${children[0]} to ${children[6]} under $baskets and parks it on them"

# ---------------------------------------------------------------------------
step=6
# rank: each ticket under an arc in Now by the arc's rank, and Next's
# work, which no ready list offers.
rank=$(jq -nc --argjson s "$(printf '%s\n' "${search_work[@]}" | jq -R . | jq -sc .)" \
  --argjson b "$(printf '%s\n' "${children[@]}" | jq -R . | jq -sc .)" \
  --arg t "$totals" --arg r "$refunds" --arg o "$on_receipt" \
  '([$s[] | {(.): 1}] + [$b[] | {(.): 2}] + [{($t): 3}, {($r): 3}, {($o): 3}]) | add')
next_work=$(printf '%s\n' "${gift_work[@]}" | jq -R . | jq -sc .)
for box in box-b box-a; do
  list=$(ready_list "$box")
  expect "$list" "$box's ready list" '[.[] | select(. != $held) | $r[.] // empty] as $n | $n == ($n | sort) and $n[0] == 1 and ($n | index(2)) != null
    and ([.[] | select(. as $k | $next | index($k))] | length == 0)' \
    --argjson r "$rank" --argjson next "$next_work" --arg held "$totals"
done
say "impl-1 and impl-2 read Now's work in rank order: $(jq -r 'join(" ")' <<<"$list"); $gift's is absent"

# ---------------------------------------------------------------------------
step=7
move box-p "$baskets" shaping '{"reason":"The plan misses saved baskets on a second device."}'
refused human_only "plan-1's send back to shaping"
hmove lead "$baskets" shaping
want_status 422 "lead's send back with no reason"
expect "$body" "the reason asked for" '.code == "required_fields_missing" and (tostring | contains("reason"))'
hmove lead "$baskets" shaping '{"reason":"The plan misses saved baskets on a second device."}'
want_status 200 "lead sends $baskets back to shaping"
list=$(ready_list box-a)
expect "$list" "impl-1's ready list while $baskets is in shaping" '[.[] | select(. as $k | $b | index($k))] | length == 0' \
  --argjson b "$(printf '%s\n' "${children[@]}" | jq -R . | jq -sc .)"
claim box-p "$baskets"
want_rc 0 "plan-1 claims $baskets again"
call box-p item.add "key=$baskets" "$(jq -nc --arg k "$(ikey item)" '{idempotency_key:$k,text:"Saved baskets on a second device",done_when:"A basket saved on one device opens on another"}')"
want_rc 0 "plan-1's item for the second device"
move box-p "$baskets" plan-review
want_rc 0 "plan-1 resubmits"
hmove pat "$baskets" building
want_status 200 "pat approves $baskets again"
focus
expect "$body" "Now after the second approval" '.now[1].arc == $k' --arg k "$baskets"
list=$(ready_list box-a)
expect "$list" "impl-1's ready list after the second approval" 'index($c) != null' --arg c "${children[0]}"
claim box-a "${children[0]}" in-progress
want_rc 0 "impl-1 claims ${children[0]}"
say "plan-1 is refused human_only; lead is refused required_fields_missing (reason), then sends it back; its tickets leave the ready lists and return at Now #2, where impl-1 takes ${children[0]}"

# ---------------------------------------------------------------------------
step=8
call box-k focus.get ws=PA
want_rc 0 "coord-1 reads the focus"
proposed=$(jq -c --arg g "$gift" '{expected_version: .version, now_max: 4,
  now: ([.now[] | {arc} + (if .at_least > 0 then {at_least} else {} end) + (if (.at_most // 0) > 0 then {at_most} else {} end)] + [{arc: $g, at_least: 2}]),
  next: [.next[] | select(.arc != $g) | {arc}], loose_at: .loose_at}' <<<"$out")
call box-k proposal.create ws=PA "$(jq -nc --arg k "$(ikey propose)" --argjson b "$proposed" \
  '{idempotency_key:$k,operation:"focus.change",params:{ws:"PA"},body:$b,reason:"Gift cards ship with the release: keep two agents on them."}')"
want_rc 0 "coord-1 proposes the focus change"
proposal=$(jq -r '.proposal.key' <<<"$out")
call box-k focus.change ws=PA "$(jq -c --arg k "$(ikey direct)" '. + {idempotency_key:$k}' <<<"$proposed")"
# An agent's arcs level is its connection's scope, checked before the
# handler: arcs_propose lacks focus.change's arcs scope.
refused scope_missing "coord-1's direct focus change"
expect "$out" "the scope named" '.scope == "arcs"'
say "coord-1 proposes $proposal (at least 2 on $gift, into Now); its direct focus.change is refused scope_missing (arcs)"

# ---------------------------------------------------------------------------
step=9
web PUT /v1/workspaces/PA/focus "$(jq -c --arg p "$proposal" '. + {proposal:$p}' <<<"$proposed")"
want_status 200 "lead approves $proposal"
focus
expect "$body" "Now after the approval" '.now[3].arc == $g and .now[3].at_least == 2' --arg g "$gift"
claim box-c "${search_work[0]}" in-progress
refused wip_limit_reached "impl-3's claim under $search"
expect "$out" "the refusal" '.scope == "arc" and .reason == "reserved" and .arc == $g' --arg g "$gift"
say "lead approves $proposal; impl-3's claim of ${search_work[0]} is refused wip_limit_reached, reserved for $gift"

# ---------------------------------------------------------------------------
step=10
focus
paused=$(jq -c --arg a "$checkout" --arg x "$receipts" '{expected_version: .version, now_max: .now_max,
  now: [.now[] | select(.arc != $a) | {arc} + (if .at_least > 0 then {at_least} else {} end) + (if (.at_most // 0) > 0 then {at_most} else {} end)],
  next: [.next[] | {arc}], loose_at: .loose_at, paused: [{arc: $a, except: [$x]}]}' <<<"$body")
web PUT /v1/workspaces/PA/focus "$paused"
want_status 200 "lead pauses $checkout"
call box-b ticket.get "key=$totals"
want_rc 0 "impl-2 reads $totals"
expect "$out" "impl-2's notice" '.notices | index($n) != null' --arg n "$checkout paused: finish this step, then hand off."
call box-b handoff.write "key=$totals" "$(jq -nc --arg k "$(ikey handoff)" \
  '{idempotency_key:$k,release:true,stopped_at:"Totals done for one gift card; paused.",next:["Totals for two gift cards"]}')"
want_rc 0 "impl-2 hands off $totals"
claim box-c "$refunds" in-progress
refused wip_limit_reached "impl-3's claim under the paused $checkout"
expect "$out" "the refusal" '.reason == "paused" and .arc == $a' --arg a "$checkout"
list=$(ready_list box-c)
expect "$list" "impl-3's ready list" 'index($o) != null and index($r) == null' --arg o "$on_receipt" --arg r "$refunds"
web GET /v1/workspaces/PA/board
want_status 200 "board.get PA"
# impl-2's release sent $totals back to ready, beside $refunds: both paused.
expect "$body" "the ready column" '(.columns[] | select(.state == "ready")) as $c | $c.paused == 2 and ([$c.cards[] | select(.paused) | .key] | sort) == ([$t, $r] | sort)' \
  --arg t "$totals" --arg r "$refunds"
say "lead pauses $checkout except $receipts: impl-2 is told and hands off, its release sending $totals back to ready; $refunds is refused paused; $on_receipt is still offered; ready shows 2 paused ($totals, $refunds)"

# ---------------------------------------------------------------------------
step=11
move box-p "$baskets" checking
refused children_open "plan-1's early move to Checking"
i=0
for c in "${children[@]}"; do
  box=box-a
  [ $((i % 2)) = 0 ] || box=box-b
  i=$((i + 1))
  if [ "$c" != "${children[0]}" ]; then
    claim "$box" "$c" in-progress
    want_rc 0 "$box claims $c"
  fi
  web GET "/v1/tickets/$c/summary"
  want_status 200 "summary.get $c"
  move "$box" "$c" in-review "$(jq -nc --argjson s "$(jq '.summary.version' <<<"$body")" \
    '{fields:{head_revision:"a1b2c3d",verification:[{check:"unit tests",result:"pass",evidence:"run 12"}]},
      summary:{expected_version:$s,status:"Done; the tests pass.",next_step:"Review."}}')"
  want_rc 0 "$c to in-review"
  review box-r "$c"
  move "$box" "$c" awaiting-approval
  want_rc 0 "$c to awaiting-approval"
  hmove lead "$c" approved
  want_status 200 "lead approves $c"
  move "$box" "$c" done '{"fields":{"merged_revision":"d4e5f6a7"}}'
  want_rc 0 "$c to done"
done
move box-p "$baskets" checking
want_rc 0 "plan-1 moves $baskets to Checking"
review box-r "$baskets"
hmove lead "$baskets" done
want_status 200 "lead accepts $baskets"
hmove lead "$baskets" building '{"reason":"Saved baskets lose their gift card on a second device."}'
want_status 200 "lead reopens $baskets"
[ "$(state "$baskets")" = building ] || fail "$baskets after the reopen: $(state "$baskets")"
for c in "${children[@]}"; do
  [ "$(state "$c")" = done ] || fail "$c after the reopen: $(state "$c"); want done"
done
focus
expect "$body" "Next after the reopen" '.next[0].arc == $k' --arg k "$baskets"
claim box-p "$baskets"
want_rc 0 "plan-1 claims $baskets"
move box-p "$baskets" checking
want_rc 0 "plan-1 moves $baskets to Checking again"
review box-r "$baskets"
hmove lead "$baskets" done
want_status 200 "lead accepts $baskets again"
stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "Checking is refused children_open; the children done, $baskets is checked and accepted; reopened, it is Building at the top of Next with its tickets done, then Done; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  focus
  if [ "$status" = 401 ]; then
    web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
    want_status 200 "lead signs in again"
    csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  fi
  call box-k focus.get ws=PA
  want_rc 0 "coord-1 reads the focus"
  proposed=$(jq -c --arg a "$checkout" '{expected_version: .version, now_max: .now_max,
    now: [.now[] | {arc} + (if .at_least > 0 then {at_least} else {} end) + (if (.at_most // 0) > 0 then {at_most} else {} end)],
    next: ([{arc: $a}] + [.next[] | {arc}]), loose_at: .loose_at}' <<<"$out")
  call box-k proposal.create ws=PA "$(jq -nc --arg k "$(ikey propose)" --argjson b "$proposed" \
    '{idempotency_key:$k,operation:"focus.change",params:{ws:"PA"},body:$b,reason:"Resume the checkout redesign at the top of Next."}')"
  want_rc 0 "coord-1 proposes resuming $checkout"
  say "coord-1's proposal $(jq -r '.proposal.key' <<<"$out") waits; $checkout is paused with $receipts excepted"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $pat_password"
  echo "Open $url/w/PA/arcs for the arcs. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
