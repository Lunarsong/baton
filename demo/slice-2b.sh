#!/usr/bin/env bash
# The slice 2b demo (slice 2b plan, section 8): decision requests that block
# tickets, answered by humans on the web and by agents where the authority
# allows, the words kept byte for byte; delegation, ratification, override,
# supersession and reclassification; deadlines applied by the server, once,
# across a restart; batches; and a closed ticket's lone request made moot.
#
#   demo/slice-2b.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-2b.sh --engine postgres
#
# It needs bash, curl, jq, shasum and Go, and sqlite3 or psql for the
# engine's one direct read (step 7). It builds baton, serves a fresh
# instance with --demo on a free loopback port, and drives it as
# demo/slice-2a.sh does: lead, who completes setup with the setup link,
# through curl as a browser would (a cookie jar, the CSRF token, and the
# public URL as both the address and the Origin header); the agents impl-1
# (implementer, on box-a) and rev-1 (reviewer, on box-c) through the baton
# command line, their connections enrolled with the decide scope (ruling 5).
# Each step checks the facts it claims with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it; when psql
# is on PATH it runs in a fresh database on that cluster, and otherwise in
# the database the URL names, which must hold no Baton instance yet.
#
# --keep also raises 30 more decisions, of every kind and urgency, one with
# every field at its limit, leaves the server running after the checks,
# prints its URL and lead's handle and password (generated for this run),
# and waits for Ctrl-C.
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
    -h | --help) sed -n '2,32p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-2b.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go shasum "$db_tool"; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done

tmp="$(mktemp -d "${TMPDIR:-/tmp}/baton-demo.XXXXXX")"
chmod 700 "$tmp"
server_pid=""
poll_pid=""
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
  if [ -n "$poll_pid" ] && kill -0 "$poll_pid" 2>/dev/null; then
    kill -TERM "$poll_pid" 2>/dev/null || true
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

# sha prints the SHA-256 of its argument's bytes, as sent.
sha() { printf '%s' "$1" | shasum -a 256 | cut -d' ' -f1; }
# jsha JSON FILTER prints the SHA-256 of the string the filter picks, as
# its bytes (jq -j adds no newline).
jsha() { jq -j "$2" <<<"$1" | shasum -a 256 | cut -d' ' -f1; }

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

# version KEY: the ticket's version, as lead reads it.
version() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# decision KEY: lead's read of a decision, whole, into dec.
decision() {
  web GET "/v1/decisions/$1"
  want_status 200 "decision.get $1"
  dec=$body
}

# dversion KEY: a decision's version, as lead reads it.
dversion() {
  decision "$1"
  jq -r '.decision.version' <<<"$dec"
}

# head_seq: PA's head sequence number.
head_seq() {
  web GET "/v1/workspaces/PA/events?after=0&limit=1"
  want_status 200 "event.read PA"
  jq -r '.head_seq' <<<"$body"
}

# now_ms: the time in UTC milliseconds, on this host, which serves.
now_ms() { perl -MTime::HiRes=time -e 'printf "%d", time * 1000'; }
# now_s: the time in seconds, to the millisecond.
now_s() { perl -MTime::HiRes=time -e 'printf "%.3f", time'; }

# move BOX KEY TO [EXTRA]: an agent's move at the ticket's version; sets rc
# and out.
move() {
  local extra=${4:-}
  [ -n "$extra" ] || extra='{}'
  call "$1" ticket.transition "key=$2" "$(jq -nc --argjson v "$(version "$2")" --arg to "$3" --argjson x "$extra" \
    '{expected_version:$v,to:$to} + $x')"
}

# claim_move BOX KEY TO: an agent claims a ticket and moves it in the same
# command (claim.take with move_to), as an agent starts work; sets rc and out.
claim_move() {
  call "$1" claim.take "key=$2" "$(jq -nc --argjson v "$(version "$2")" --arg to "$3" '{expected_version:$v,move_to:$to}')"
}

# raise BOX BODY: an agent raises a decision in PA; sets key.
raise() {
  call "$1" decision.raise ws=PA "$2"
  want_rc 0 "decision.raise from $1: $2"
  key=$(jq -r '.decision.key' <<<"$out")
}

# options A B: two options.
two_options() {
  jq -nc --arg a "$1" --arg b "$2" '[{key:"A",label:$a,trade_off:"The smaller change"},{key:"B",label:$b,trade_off:"The larger change"}]'
}

: >"$tmp/cookies"

# local_args: the flags every local command takes for this engine.
local_args=(--data "$tmp/data")

# ---------------------------------------------------------------------------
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
db_url=""
if [ "$engine" = postgres ]; then
  db_url="$BATON_TEST_PG_URL"
  fresh_db="baton_demo_$(random 10 | tr 'A-Z' 'a-z')"
  psql -q "$BATON_TEST_PG_URL" -c "CREATE DATABASE \"$fresh_db\"" >/dev/null || fail "could not create a database"
  base="${BATON_TEST_PG_URL%%\?*}"
  query=""
  case "$BATON_TEST_PG_URL" in *\?*) query="?${BATON_TEST_PG_URL#*\?}" ;; esac
  db_url="${base%/*}/$fresh_db$query"
  local_args+=(--database-url "$db_url")
fi

# sql QUERY: one value read directly from the database (step 7 reads the
# answer row a default wrote, and when the request escalated).
sql() {
  if [ "$engine" = postgres ]; then
    psql -X -A -t -q "$db_url" -c "$1"
  else
    sqlite3 -readonly "$tmp/data/baton.db" "$1"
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

# stop_server: SIGTERM, then the server must exit 0 within 5 s.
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
csrf=$(jq -r '.csrf_token' <<<"$body")

# The agents: impl-1, implementer, on box-a; rev-1, reviewer, on box-c;
# each connection with the decide scope, which write does not imply, and
# which the admin confirms.
add_agent() { # add_agent HANDLE NAME ROLE BOX
  local handle=$1 name=$2 role=$3 box=$4
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
  web POST "/v1/agents/$handle/connections" "$(jq -nc --arg b "$box" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:["read","write","decide"],confirm:["decide"],responsible:"lead"}')"
  want_status 201 "connection.add $box"
  local code
  code=$(jq -r '.enrolment_code' <<<"$body")
  mkdir -p "$tmp/$box"
  chmod 700 "$tmp/$box"
  agent "$box" enroll --server "$url" --code "$code" --host-label "$box"
  want_rc 0 "baton enroll on $box"
  agent "$box" session start --role "PA=$role"
  want_rc 0 "baton session start on $box"
}
add_agent impl-1 "Implementer 1" implementer box-a
add_agent rev-1 "Reviewer 1" reviewer box-c

# The demo's tickets: PA-7 to PA-10, each with a goal, in ready.
for spec in "7|Checkout flow: wrong total with a discount code and a gift card|Order totals are right when a discount code and a gift card are combined." \
  "8|Icons: blurry at 150 percent zoom|Icons are sharp at every zoom level." \
  "9|Export: write the board as a CSV file|The board exports as a CSV file a spreadsheet opens." \
  "10|Search: match tickets by a word in the title|Search finds a ticket by any word of its title."; do
  n=${spec%%|*}
  rest=${spec#*|}
  call box-a ticket.create ws=PA "$(jq -nc --arg k "PA:demo:$n" --arg t "${rest%%|*}" --arg g "${rest#*|}" \
    '{idempotency_key:$k,title:$t,summary:{goal:$g}}')"
  want_rc 0 "ticket.create PA-$n"
  expect "$out" "PA-$n is created" '.ticket.key == $k' --arg k "PA-$n"
  move box-a "PA-$n" ready
  want_rc 0 "PA-$n to ready"
done
say "baton serve --demo on $engine; lead set up; impl-1 on box-a (implementer) and rev-1 on box-c (reviewer) enrolled with read, write and decide, in session; PA-7 to PA-10 in ready"

# ---------------------------------------------------------------------------
step=1
raise box-a "$(jq -nc --argjson o "$(two_options "Discount first" "Gift card first")" \
  '{idempotency_key:"PA-7:decision:order",kind:"scope",question:"With a discount code and a gift card, which applies first?",
    options:$o,recommendation:{option:"A",reason:"Matches the terms page."},addressee:"role:owner",
    fields:{urgency:"high",blocks:["PA-7"],context:"The receipt and the terms page disagree today."}}')"
d1=$key
expect "$out" "PA-D1 is open, blocking PA-7" '.decision.key == "PA-D1" and .decision.state == "open" and .waits_created[0].ticket == "PA-7"'
claim_move box-a PA-7 in-progress
want_rc 3 "PA-7 to in-progress while PA-D1 is open"
expect "$out" "409 blocked naming PA-D1, owed by lead" '.status == 409 and .code == "blocked" and (tostring | contains("PA-D1")) and (tostring | contains("lead"))'
say "impl-1 raised $d1 (scope, to role:owner) blocking PA-7; its move to in-progress: 409 blocked, naming $d1, owed by lead"

# ---------------------------------------------------------------------------
step=2
call box-c decision.answer "key=$d1" '{"expected_version":1,"idempotency_key":"PA-D1:answer:rev-1","kind":"option","option":"A"}'
want_rc 2 "rev-1 answering PA-D1"
expect "$out" "human_only_decision naming lead" '.status == 403 and .code == "human_only_decision" and (.who_can.actors | index("lead") != null)'
deadline=$(($(now_ms) + 5 * 3600 * 1000))
raise box-a "$(jq -nc --argjson o "$(two_options "Snap to whole pixels" "Render vectors per zoom")" --argjson d "$deadline" \
  '{idempotency_key:"PA-8:decision:icons",kind:"technical",question:"Snap icons to whole pixels, or render vectors at each zoom level?",
    options:$o,recommendation:{option:"B",reason:"Sharp at every zoom."},addressee:"lead",
    fields:{default:{option:"B",deadline:$d,on_deadline:"apply_default"}}}')"
d2=$key
expect "$out" "PA-D2's apply_default is stored as escalate" \
  'any(.changed[]?; .field == "on_deadline" and .sent == "apply_default" and .stored == "escalate")'
call box-c decision.answer "key=$d2" '{"expected_version":1,"idempotency_key":"PA-D2:answer:rev-1","kind":"option","option":"B"}'
want_rc 2 "rev-1 answering PA-D2"
expect "$out" "human_only_decision naming lead, a technical request to lead" '.status == 403 and .code == "human_only_decision" and (.who_can.actors | index("lead") != null)'
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:decision:entry","type":"decision","body":"Discount first."}'
want_rc 2 "impl-1 appending a decision entry"
expect "$out" "reserved_entry_type" '.status == 422 and .code == "reserved_entry_type"'
call box-a decision.record ws=PA '{"idempotency_key":"PA:record:impl-1","kind":"scope","question":"Discount first?","answer":{"text":"Discount first."},"source":"A call"}'
want_rc 2 "impl-1 recording a decision"
expect "$out" "human_only" '.status == 403 and .code == "human_only"'
say "rev-1's answers to $d1 and to $d2 (technical, to lead): 403 human_only_decision naming lead, twice; $d2's apply_default stored as escalate; impl-1's decision entry: reserved_entry_type; its decision.record: 403 human_only"

# ---------------------------------------------------------------------------
step=3
# impl-1 long-polls PA's decision events; lead answers PA-D1 on the web.
text=$(jq -rn '"A, but list the discount above the gift card on the receipt.\r\nKeep the é as typed,​not composed 🧾."')
comment=$(jq -rn '"Check the email receipt too.\r\nCafé and café differ 👍🏽."')
after=$(head_seq)
"$baton" --config-dir "$tmp/box-a" call event.read ws=PA "after=$after" wait=30 "types=decision.*" --json >"$tmp/poll.out" 2>"$tmp/poll.err" &
poll_pid=$!
sleep 0.5
web POST "/v1/decisions/$d1/answers" "$(jq -nc --arg t "$text" --arg c "$comment" \
  '{expected_version:1,idempotency_key:"ui-d1",kind:"change",option:"A",text:$t,comment:$c}')"
want_status 201 "lead answers $d1"
sent_at=$(now_s)
answered=$body
expect "$answered" "PA-D1 answered, PA-7 unblocked, one entry" '.decision.state == "answered" and .unblocked == ["PA-7"] and .entries_created_count == 1'
for _ in $(seq 1 40); do
  kill -0 "$poll_pid" 2>/dev/null || break
  sleep 0.05
done
kill -0 "$poll_pid" 2>/dev/null && fail "impl-1's long-poll did not return within 2 s of the answer"
got_at=$(now_s)
wait "$poll_pid" || fail "impl-1's long-poll: $(cat "$tmp/poll.err")"
poll_pid=""
poll=$(cat "$tmp/poll.out")
ev=$(jq -c '[.events[] | select(.type == "decision.answered")][0]' <<<"$poll")
expect "$ev" "the compact event carries the answer" '.object == "PA-D1" and .data.kind == "change" and .data.option == "A"'
[ "$(jsha "$ev" '.data.text')" = "$(sha "$text")" ] || fail "the feed's text differs from what lead sent"
[ "$(jsha "$ev" '.data.comment')" = "$(sha "$comment")" ] || fail "the feed's comment differs from what lead sent"
entry_id=$(jq -r '.entries_created[0].entry' <<<"$answered")
call box-a entry.get key=PA-7 "id=$entry_id"
want_rc 0 "entry.get the decision entry"
expect "$out" "a decision entry by lead" '.entry.type == "decision" and .entry.state == "current"'
[ "$(jsha "$out" '.entry.body')" = "$(sha "$text")" ] || fail "the decision entry's body differs from what lead sent: $out"
[ "$(jsha "$out" '.entry.decision.comment')" = "$(sha "$comment")" ] || fail "the decision entry's comment differs from what lead sent: $out"
claim_move box-a PA-7 in-progress
want_rc 0 "PA-7 to in-progress once PA-D1 is answered"
lag=$(awk -v a="$sent_at" -v b="$got_at" 'BEGIN { printf "%.2f", b - a }')
say "lead answered $d1 (change, with a comment) on the web; impl-1's long-poll on decision.* returned within $lag s of the reply, text and comment hashing as sent (sha256 $(sha "$text" | cut -c1-12)…, $(sha "$comment" | cut -c1-12)…); the entry on PA-7 matches; PA-7 moved"

# ---------------------------------------------------------------------------
step=4
raise box-a "$(jq -nc --argjson o "$(two_options "Snap to whole pixels" "Render vectors per zoom")" \
  '{idempotency_key:"PA-8:decision:render",kind:"technical",question:"How should icons render at fractional zoom?",
    options:$o,recommendation:{option:"B",reason:"Sharp at every zoom; memory cost measured at 2 percent."},addressee:"role:reviewer",
    fields:{blocks:["PA-8"],requires_ratification:true}}')"
d3=$key
call box-a decision.answer "key=$d3" '{"expected_version":1,"idempotency_key":"PA-D3:answer:impl-1","kind":"option","option":"B"}'
want_rc 2 "impl-1 answering its own request"
expect "$out" "self_answer" '.status == 403 and .code == "self_answer"'
call box-c decision.answer "key=$d3" '{"expected_version":1,"idempotency_key":"PA-D3:answer:rev-1","kind":"option","option":"B","comment":"Agree; cap the cache at three zoom levels."}'
want_rc 0 "rev-1 answering PA-D3"
expect "$out" "answered by rev-1, PA-8 unblocked, ratification pending by lead" \
  '.decision.state == "answered" and .unblocked == ["PA-8"] and .decision.ratification == "pending" and .decision.ratified_by == "lead"'
claim_move box-a PA-8 in-progress
want_rc 0 "PA-8 to in-progress, unblocked before the ratification"
web POST "/v1/decisions/$d3/answers" "$(jq -nc --argjson v "$(dversion "$d3")" '{expected_version:$v,idempotency_key:"ui-d3",kind:"ratify",comment:"Agreed."}')"
want_status 201 "lead ratifies $d3"
expect "$body" "ratified" '.decision.ratification == "ratified"'
say "impl-1 asked role:reviewer $d3 (technical, ratification asked); impl-1's own answer: 403 self_answer; rev-1's answer unblocked PA-8, which moved; lead ratified it"

# ---------------------------------------------------------------------------
step=5
raise box-a "$(jq -nc --argjson o "$(two_options "Keep the old export" "Add a header row")" \
  '{idempotency_key:"PA-9:decision:export",kind:"scope",question:"Should the export carry a header row?",
    options:$o,recommendation:{option:"B",reason:"Spreadsheets expect one."},addressee:"lead"}')"
d4=$key
web POST "/v1/decisions/$d4/answers" '{"expected_version":1,"idempotency_key":"ui-d4","kind":"delegate","delegate_to":"role:reviewer","comment":"Decide on the export tests."}'
want_status 201 "lead delegates $d4"
expect "$body" "delegated" '.decision.state == "delegated"'
v=$(dversion "$d4")
call box-c decision.answer "key=$d4" "$(jq -nc --argjson v "$v" '{expected_version:$v,idempotency_key:"PA-D4:final:1",kind:"final",option:"B"}')"
want_rc 2 "rev-1's final without reasoning"
expect "$out" "reasoning_required" '.status == 422 and .code == "reasoning_required"'
call box-c decision.answer "key=$d4" "$(jq -nc --argjson v "$v" '{expected_version:$v,idempotency_key:"PA-D4:final:2",kind:"final",option:"B",
  reasoning:"Every export test opens the file in a spreadsheet, which reads the first row as the header.",
  evidence:[{url:"https://ci.example.org/runs/8812",url_kind:"ci_run"}]}')"
want_rc 0 "rev-1's final with reasoning and evidence"
expect "$out" "a resolved delegation" '.resolved_delegation == true and .decision.state == "answered"'
final_answer=$(jq -r '.answer' <<<"$out")
web POST "/v1/decisions/$d4/answers" "$(jq -nc --argjson v "$(dversion "$d4")" \
  '{expected_version:$v,idempotency_key:"ui-d4-override",kind:"override",option:"A",text:"Keep the old export this release; headers next."}')"
want_status 201 "lead overrides $d4"
expect "$body" "overridden" '.overridden == [$a]' --arg a "$final_answer"
decision "$d4"
expect "$dec" "the override is the effective answer" '.decision.effective_answer.kind == "override" and .decision.human_backed == true'
say "lead delegated $d4 to role:reviewer; rev-1's final without reasoning: 422 reasoning_required; with reasoning and evidence: a resolved delegation; lead overrode it"

# ---------------------------------------------------------------------------
step=6
raise box-a "$(jq -nc --argjson o "$(two_options "Gift card first" "Discount first, as decided")" \
  '{idempotency_key:"PA-7:decision:reverse",kind:"technical",question:"Apply the gift card before the discount after all?",
    options:$o,recommendation:{option:"A",reason:"The payment provider requires it."},addressee:"role:owner",
    fields:{supersedes:"PA-D1"}}')"
d5=$key
expect "$out" "stored as reversal, superseding a human-backed answer" '.decision.kind == "reversal" or any(.changed[]?; .field == "kind" and .stored == "reversal")'
raise box-a "$(jq -nc --argjson o "$(two_options "Round before" "Round after")" \
  '{idempotency_key:"PA-7:decision:rival",kind:"technical",question:"Round the total before or after the gift card?",
    options:$o,recommendation:{option:"A",reason:"Matches the receipt."},addressee:"role:owner",
    fields:{supersedes:"PA-D1"}}')"
rival=$key
web POST "/v1/decisions/$d5/answers" "$(jq -nc --argjson v "$(dversion "$d5")" '{expected_version:$v,idempotency_key:"ui-d5",kind:"option",option:"A"}')"
want_status 201 "lead answers $d5"
expect "$body" "PA-D1 superseded" '.superseded == ["PA-D1"]'
call box-a entry.get key=PA-7 "id=$entry_id"
expect "$out" "PA-D1's entry on PA-7 collapsed as superseded" '.entry.state == "superseded"'
web POST "/v1/decisions/$rival/answers" "$(jq -nc --argjson v "$(dversion "$rival")" '{expected_version:$v,idempotency_key:"ui-rival",kind:"option",option:"A"}')"
want_status 409 "lead answers the rival successor"
expect "$body" "supersession_conflict naming PA-D5" '.code == "supersession_conflict" and (tostring | contains($k))' --arg k "$d5"
say "$d5 supersedes PA-D1 (stored as reversal) and lead answered it: PA-D1 superseded, its entry on PA-7 collapsed; the rival successor $rival: 409 supersession_conflict naming $d5"

# ---------------------------------------------------------------------------
step=7
# A drill kind lets a deadline fall due in seconds: agent-answerable,
# applying its default, with a 2 s min_deadline; agents may raise it.
# PA stores no decision kinds, so it reads design 8's seed; the change
# stores the seed's six, as they read, and the drill kind after them.
web GET /v1/workspaces/PA/config
want_status 200 "config.get PA"
cfg=$body
seed='[{"name":"reversal","answerable_by":["human"],"roles":["owner"]},
  {"name":"product-direction","answerable_by":["human"],"roles":["owner"],"delegable":true},
  {"name":"merge","answerable_by":["human"]},
  {"name":"scope","answerable_by":["human"],"delegable":true},
  {"name":"process","answerable_by":["human","role:coordinator"],"ratification":"required","auto_default":true,"min_deadline":86400},
  {"name":"technical","answerable_by":["any"],"delegable":true,"auto_default":true,"min_deadline":14400,"ratification":"on_request"}]'
web PUT /v1/workspaces/PA/config "$(jq -c --argjson seed "$seed" '{expected_version:.config_version,idempotency_key:"demo:drill",
  config:(.config + {decision_kinds:((if (.config.decision_kinds // []) == [] then $seed else .config.decision_kinds end)
      + [{name:"drill",answerable_by:["any"],auto_default:true,min_deadline:2}]),
    raise_rules:{agent_default_kind:"scope",agent_kinds:["technical","process","drill"]}})}' <<<"$cfg")"
want_status 200 "config.change adding the drill kind"
due=$(($(now_ms) + 4000))
raise box-a "$(jq -nc --argjson o "$(two_options "Vacuum nightly" "Vacuum weekly")" --argjson d "$due" \
  '{idempotency_key:"PA-9:decision:drill-default",kind:"drill",question:"Vacuum the database nightly or weekly?",
    options:$o,recommendation:{option:"B",reason:"Weekly is enough at this size."},addressee:"role:reviewer",
    fields:{blocks:["PA-9"],default:{option:"B",deadline:$d,on_deadline:"apply_default"}}}')"
d6=$key
raise box-a "$(jq -nc --argjson o "$(two_options "Keep the logs 30 days" "Keep the logs 90 days")" --argjson d "$due" \
  '{idempotency_key:"PA-10:decision:drill-escalate",kind:"drill",question:"Keep the server logs 30 days or 90?",
    options:$o,recommendation:{option:"A",reason:"Enough for an incident."},addressee:"lead",
    fields:{blocks:["PA-10"],default:{option:"A",deadline:$d,on_deadline:"apply_default"}}}')"
d7=$key
expect "$out" "PA-D7's apply_default is stored as escalate (to a human)" 'any(.changed[]?; .field == "on_deadline" and .stored == "escalate")'
stop_server
# Both deadlines pass while the server is stopped.
while [ "$(now_ms)" -le $((due + 1000)) ]; do
  sleep 0.2
done
start_server
# The first tick after the restart applies both, at most 5 s on.
for _ in $(seq 1 150); do
  decision "$d6"
  s6=$(jq -r '.decision.state' <<<"$dec")
  decision "$d7"
  e7=$(jq -r '.decision.escalated_at // 0' <<<"$dec")
  [ "$s6" = defaulted ] && [ "$e7" != 0 ] && break
  sleep 0.1
done
[ "$s6" = defaulted ] || fail "$d6 was not defaulted after the restart: $s6"
[ "$e7" != 0 ] || fail "$d7 was not escalated after the restart"
sleep 6 # one more tick, which must change nothing
decision "$d6"
expect "$dec" "PA-D6 defaulted once, by the system, with no words" \
  '.decision.state == "defaulted" and ([.decision.answers[] | select(.kind == "default")] | length) == 1 and
   (.decision.answers[] | select(.kind == "default") | .by.kind == "system" and (.text // "") == "" and (.comment // "") == "")'
decision "$d7"
expect "$dec" "PA-D7 escalated and still blocking PA-10" '.decision.state == "open" and .decision.escalated_at > 0 and .decision.blocks == ["PA-10"]'
defaults=$(sql "SELECT COUNT(*) FROM decision_answer WHERE kind = 'default'")
[ "$defaults" = 1 ] || fail "$defaults default answers in the database, want 1"
web GET "/v1/workspaces/PA/events?after=0&limit=500&types=decision.defaulted,decision.escalated"
want_status 200 "event.read the deadline events"
expect "$body" "one decision.defaulted and one decision.escalated" \
  '([.events[] | select(.type == "decision.defaulted")] | length) == 1 and ([.events[] | select(.type == "decision.escalated")] | length) == 1'
say "a drill kind (2 s min_deadline); $d6 (apply_default, to role:reviewer) and $d7 (to lead, stored as escalate) fell due while the server was stopped; after the restart $d6 was defaulted once, by the system, with no words, and $d7 escalated, still blocking PA-10"

# ---------------------------------------------------------------------------
step=8
# lead batches three: one as read, one amended since read, and one whose
# words name a home path.
for n in 1 2 3; do
  raise box-a "$(jq -nc --argjson o "$(two_options "Yes" "No")" --arg n "$n" \
    '{idempotency_key:("PA:decision:batch:" + $n),kind:"scope",question:("Batch question " + $n + ": ship it this week?"),
      options:$o,recommendation:{option:"A",reason:"It is ready."},addressee:"lead"}')"
  eval "b$n=\$key"
done
call box-a decision.amend "key=$b2" '{"expected_version":1,"idempotency_key":"PA:decision:batch:2:amend","question":"Batch question 2: ship it this week, or next?"}'
want_rc 0 "impl-1 amends $b2"
home_path="/home/sample"
trace="See the trace at $home_path/traces/run3, step 4."
web POST /v1/decisions/answers "$(jq -nc --arg b1 "$b1" --arg b2 "$b2" --arg b3 "$b3" --arg t "$trace" \
  '{idempotency_key:"ui-batch-1",answers:[
     {decision:$b1,expected_version:1,kind:"option",option:"A"},
     {decision:$b2,expected_version:1,kind:"change",option:"A",text:"Yes, but only the new carts."},
     {decision:$b3,expected_version:1,kind:"other",text:$t}]}')"
want_status 200 "lead's batch"
batch=$body
expect "$batch" "items 201, 409 version_conflict, 422 redaction_lint, in order" \
  '[.results[] | [.index, .key, .status, (.problem.code // "")]] == [[0,$b1,201,""],[1,$b2,409,"version_conflict"],[2,$b3,422,"redaction_lint"]]' \
  --arg b1 "$b1" --arg b2 "$b2" --arg b3 "$b3"
decision "$b3"
expect "$dec" "nothing stored for the refused item" '.decision.state == "open" and (.decision.answers | length) == 0'
edited="See the trace of run 3, step 4, attached to PA-10."
web POST "/v1/decisions/$b3/answers" "$(jq -nc --arg t "$edited" '{expected_version:1,idempotency_key:"ui-batch-1-edit",kind:"other",text:$t}')"
want_status 201 "lead's edited answer to $b3"
decision "$b3"
[ "$(jsha "$dec" '.decision.effective_answer.text')" = "$(sha "$edited")" ] || fail "the edited answer was not stored byte for byte"
say "lead's batch of three: 200, with $b1 201, $b2 409 version_conflict (amended since read) and $b3 422 redaction_lint storing nothing; lead's edited words for $b3 stored byte for byte"

# ---------------------------------------------------------------------------
step=9
web POST "/v1/decisions/$d3/reclassify" "$(jq -nc --argjson v "$(dversion "$d3")" '{expected_version:$v,idempotency_key:"ui-reclassify-d3",kind:"scope"}')"
[ "$status" -ge 400 ] || fail "reclassifying $d3, human-backed once lead ratified it, was allowed: $body"
refused="$status $(jq -r '.code' <<<"$body")"
web POST "/v1/decisions/$d6/reclassify" "$(jq -nc --argjson v "$(dversion "$d6")" '{expected_version:$v,idempotency_key:"ui-reclassify-d6",kind:"scope"}')"
want_status 200 "lead reclassifies $d6"
expect "$body" "a successor in lead's name" '.successor.key != null'
succ=$(jq -r '.successor.key' <<<"$body")
decision "$succ"
expect "$dec" "the successor: scope, raised by lead, superseding PA-D6, blocking PA-9" \
  '.decision.kind == "scope" and .decision.raised.by.handle == "lead" and .decision.supersedes == $d and .decision.blocks == ["PA-9"]' --arg d "$d6"
decision "$d6"
expect "$dec" "PA-D6 out of force, reclassified" '.decision.reclassified_to == $s and .decision.in_force == false' --arg s "$succ"
raise box-a "$(jq -nc --argjson o "$(two_options "Cache three zoom levels" "Cache every zoom level")" \
  '{idempotency_key:"PA-8:decision:cache",kind:"technical",question:"How many zoom levels should the icon cache keep?",
    options:$o,recommendation:{option:"A",reason:"Memory stays flat."},addressee:"role:reviewer"}')"
for_rev=$key
web GET "/v1/decisions?waiting_on=me&workspace=PA"
want_status 200 "lead's queue"
expect "$body" "lead's queue holds the successor and the escalated PA-D7" '([.decisions[].key] | index($s) != null and index($d7) != null)' --arg s "$succ" --arg d7 "$d7"
lead_queue=$(jq -r '.total' <<<"$body")
call box-c decision.list waiting_on=me
want_rc 0 "rev-1's queue"
expect "$out" "rev-1's queue holds the request to role:reviewer and none of the human-only ones" \
  '([.decisions[].key] | index($r) != null and index($s) == null and index($d7) == null)' --arg r "$for_rev" --arg s "$succ" --arg d7 "$d7"
rev_queue=$(jq -r '.total' <<<"$out")
web GET "/v1/decisions?q=gift+card&workspace=PA"
want_status 200 "the search"
expect "$body" "PA-D1's words verbatim, superseded by PA-D5" \
  'any(.decisions[]; .key == "PA-D1" and .superseded_by == $d5 and .answer.kind == "change") and any(.decisions[]; .key == $d5)' --arg d5 "$d5"
row=$(jq -c '.decisions[] | select(.key == "PA-D1")' <<<"$body")
[ "$(jsha "$row" '.answer.text')" = "$(sha "$text")" ] || fail "the search's answer for PA-D1 differs from what lead sent"
say "reclassifying $d3, human-backed once ratified: $refused; lead reclassified $d6 (defaulted) to scope: successor $succ in lead's name, blocking PA-9 again; queues: lead $lead_queue, rev-1 $rev_queue ($for_rev, to role:reviewer; no human-only request); q=gift card finds PA-D1's words verbatim, superseded by $d5"

# ---------------------------------------------------------------------------
step=10
raise box-a "$(jq -nc --argjson o "$(two_options "Index titles" "Index titles and summaries")" \
  '{idempotency_key:"PA-10:decision:index",kind:"scope",question:"Index summaries as well as titles?",
    options:$o,recommendation:{option:"A",reason:"Titles first."},addressee:"lead",fields:{blocks:["PA-10"]}}')"
lone=$key
web POST /v1/tickets/PA-10/transition "$(jq -nc --argjson v "$(version PA-10)" \
  '{expected_version:$v,to:"wont-fix",fields:{wont_fix_reason:"Search moves to the next release"}}')"
want_status 200 "lead closes PA-10"
decision "$lone"
expect "$dec" "the lone request is moot, blocking nothing" '.decision.state == "moot" and .decision.blocks == []'
decision "$d7"
expect "$dec" "PA-D7, which blocked only PA-10 too, is moot" '.decision.state == "moot"'
web GET "/v1/tickets/PA-7?view=current"
want_status 200 "ticket.get PA-7 view=current"
size=$(printf '%s' "$body" | wc -c | tr -d ' ')
[ "$size" -le 16384 ] || fail "view=current is $size bytes, over 16 KB"
expect "$body" "PA-7's decisions block" '.current.decisions != null and (.current.decisions.superseded >= 1 or any(.current.decisions.decisions[]; .key == $d5))' --arg d5 "$d5"
answers=$(sql "SELECT COUNT(*) FROM decision_answer")
if [ "$keep" = 1 ]; then
  say "PA-10 closed: $lone and $d7, which blocked only it, are moot; PA-7's view=current is $size bytes; the server keeps running (--keep)"
else
  stop_server
  say "PA-10 closed: $lone and $d7, which blocked only it, are moot; PA-7's view=current is $size bytes; the server exited 0 on SIGTERM"
fi
rc=0
out=$("$baton" audit verify "${local_args[@]}" --json 2>"$tmp/agent.err") || rc=$?
err=$(cat "$tmp/agent.err")
want_rc 0 "baton audit verify"
expect "$out" "every chain and every check verifies, the insert-only ones included" \
  '.ok == true and all(.streams[]; .error == null) and ([.checks[].check | select(startswith("a decision answer whose words differ") or startswith("a decision entry that no answer wrote"))] | length) == 2 and all(.checks[]; .error == null)'
say "baton audit verify: every chain verifies ($(jq -r '[.streams[] | .stream + " " + (.events | tostring)] | join(", ")' <<<"$out") events), and $answers answers and their entries match their events"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  # 30 more decisions, of every kind and urgency, the first at every limit.
  kinds=(reversal product-direction merge scope process technical)
  urgencies=(low normal high urgent)
  long_q=$(printf 'Q%.0s' $(seq 1 300))
  long_label=$(printf 'L%.0s' $(seq 1 80))
  long_expl=$(printf 'E%.0s' $(seq 1 300))
  long_trade=$(printf 'T%.0s' $(seq 1 200))
  long_ctx=$(printf 'C%.0s' $(seq 1 4096))
  for i in $(seq 1 30); do
    k=${kinds[$((i % 6))]}
    u=${urgencies[$((i % 4))]}
    if [ "$i" = 1 ]; then
      b=$(jq -nc --arg q "$long_q" --arg l "$long_label" --arg e "$long_expl" --arg t "$long_trade" --arg c "$long_ctx" --arg k "$k" --arg u "$u" \
        '{idempotency_key:"PA:keep:1",kind:$k,question:$q,
          options:[range(6) as $n | {key:("O" + ($n|tostring) + "ABCDE"),label:$l,explanation:$e,trade_off:$t}],
          recommendation:{option:"O0ABCDE",reason:($e)},addressee:"lead",
          fields:{context:$c,urgency:$u,blocks:["PA-9"],evidence:[range(10) as $n | {url:("https://ci.example.org/runs/" + ($n|tostring))}]}}')
    else
      b=$(jq -nc --arg i "$i" --arg k "$k" --arg u "$u" --argjson o "$(two_options "Option one" "Option two")" \
        '{idempotency_key:("PA:keep:" + $i),kind:$k,question:("Question " + $i + ": which way?"),options:$o,
          recommendation:{option:"A",reason:"The smaller change."},addressee:(if $k == "technical" then "role:reviewer" else "lead" end),
          fields:{urgency:$u}}')
    fi
    raise box-a "$b"
  done
  web GET "/v1/decisions?waiting_on=me&workspace=PA&limit=200"
  say "30 more decisions raised, of every kind and urgency, one at every limit; lead's queue holds $(jq -r '.total' <<<"$body")"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  handle:   lead"
  echo "  password: $password"
  echo "Open $url/decide for the Decide queue, $url/d/PA-D1 for a decision, and $url/t/PA-7 for its ticket. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
