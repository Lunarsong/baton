#!/usr/bin/env bash
# The slice 3 demo (slice 3 plan, section 8): claims with 60-second leases.
# box-a and box-b race for PA-7, one winner a round, whose claim takes it
# into in-progress and whose hand-off with release sends it back to ready
# (the Basic workflow's claim_moves and release_moves_back); box-b can neither
# renew box-a's claim nor take it over while box-a is healthy; box-a
# records progress and a checkpoint, and its renewal loop is killed; past
# the lease the reaper expires the claim once, at expires_at, which sends
# PA-7 back to ready, as PA's quiet hours are 0; box-b claims it back into
# in-progress and works it from the snapshot alone, then hands off parked on a
# wait rev-1 closes, which unblocks PA-7 to the head of ready_for=me;
# impl-2 claims PA-8 from its ready list after impl-1 releases it; at an
# agent limit of 2 a third claim is refused, and lead breaks one, which
# impl-2 learns from its next reply; impl-1's own review of PA-9 does not
# count, rev-1's does; a stream and a long-poll see lead's answer with the
# same bytes within 2 s; six failed sign-ins from a new address tell lead;
# a 60 s server stop keeps a live claim; baton audit verify passes.
#
#   demo/slice-3.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-3.sh --engine postgres
#
# It needs bash, curl, jq, perl and Go, and sqlite3 or psql for the
# engine's direct reads. It builds baton, serves a fresh instance with
# --demo on a free loopback port (PA-1 to PA-6 from the seed), and drives
# it as demo/slice-2d.sh does: lead, who completes setup with the setup
# link, and pat, a second person lead invites, each through curl as a
# browser would; the agents through the baton command line, each host in
# its own configuration directory: impl-1, implementer, on box-a and box-b;
# impl-2, implementer, on box-c; rev-1, reviewer, on box-r. PA's lease is
# 60 seconds, and lead ticks review_by_other on its move from in-review
# to awaiting-approval, as an admin who wants the rule does (the Basic
# workflow ships with it off). Each step checks the facts it claims with jq, and prints one
# line. It takes about four minutes: a lease and the reaper's tick to
# wait out, and the server's 60 s stop.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep then starts the server again and leaves a stranded ticket (PA-8,
# in progress with no live claim), a parked one (PA-10, on an open wait)
# and one held by a session that renews without progress (PA-11, idle
# once PA's idle limit of 600 s passes), prints the URL and lead's and
# pat's passwords (generated for this run), and waits for Ctrl-C.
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
    -h | --help) sed -n '2,41p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-3.sh --engine postgres" >&2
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

# The agents: impl-1 and impl-2, implementers, and rev-1, reviewer.
for spec in "impl-1|Implementer 1|implementer" "impl-2|Implementer 2|implementer" "rev-1|Reviewer 1|reviewer"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done

# connect BOX HANDLE SCOPES CONFIRM: a connection for HANDLE on BOX with
# SCOPES (JSON), confirming CONFIRM (JSON), enrolled from BOX.
connect() {
  web POST "/v1/agents/$2/connections" "$(jq -nc --arg b "$1" --argjson s "$3" --argjson c "$4" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:$s,responsible:"lead"}
     + (if ($c | length) > 0 then {confirm:$c} else {} end)')"
  want_status 201 "connection.add $1"
  agent "$1" enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label "$1"
  want_rc 0 "baton enroll on $1"
}
connect box-a impl-1 '["read","write","decide"]' '["decide"]'
connect box-b impl-1 '["read","write","decide"]' '["decide"]'
connect box-c impl-2 '["read","write"]' '[]'
connect box-r rev-1 '["read","write"]' '[]'
for spec in "box-a|implementer" "box-b|implementer" "box-c|implementer" "box-r|reviewer"; do
  IFS='|' read -r box role <<<"$spec"
  agent "$box" session start --role "PA=$role"
  want_rc 0 "the session on $box"
done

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

review_fields='{"head_revision":"4f2a9c1e","verification":[{"check":"unit tests","result":"pass","evidence":"50 of 50 passed"}]}'

# to_review BOX KEY: takes a ready ticket to in-review as BOX's agent.
to_review() {
  claim_move "$1" "$2" in-progress
  want_rc 0 "$2 to in-progress"
  move "$1" "$2" in-review "$(jq -nc --argjson s "$(summary_version "$2")" --argjson f "$review_fields" \
    '{fields:$f,summary:{expected_version:$s,status:"Done; 50 of 50 runs pass.",next_step:"Review."}}')"
  want_rc 0 "$2 to in-review"
}

# review BOX KEY: BOX's agent submits a READY review of KEY.
review() {
  call "$1" review.submit "key=$2" "$(jq -nc --arg k "$2:3:review:$1" '{idempotency_key:$k,verdict:"READY",body:"Read the diff and ran the tests: 50 of 50 pass."}')"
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

# pa_events AFTER: PA's events after a sequence number, with payloads.
pa_events() {
  web GET "/v1/workspaces/PA/events?after=$1&limit=200&full=true"
  want_status 200 "event.read PA"
  events=$body
}

# events_of TYPE AFTER: how many of PA's events after AFTER are TYPE, read
# directly (a page of event.read stops at 16 KB).
events_of() {
  sql "SELECT COUNT(*) FROM event e JOIN workspace w ON w.id = e.workspace_id WHERE w.key = 'PA' AND e.seq > $2 AND e.type = '$1'" | tr -d ' '
}

# claim_row ID: a claim's state, expires_at and ended_at, read directly.
claim_row() {
  sql "SELECT state || ' ' || COALESCE(expires_at, 0) || ' ' || COALESCE(ended_at, 0) FROM claim WHERE id = '$1'"
}

set_config '.timings = ((.timings // {}) + {lease_s: 60, quiet_hours: 0})'
set_config '.workflow.transitions |= map(if .to == "awaiting-approval" and (.from | index("in-review")) then .guards = ((.guards // {}) + {review_by_other: true}) else . end)'
stored=$(sql "SELECT config FROM workspace WHERE key = 'PA'")
expect "$stored" "PA's stored config names a 60 s lease and no quiet hours" '.timings.lease_s == 60 and .timings.quiet_hours == 0'
titles=("PA-7|Checkout flow: a discount code and a gift card together|impl-1"
  "PA-8|The gift card balance after a refund|"
  "PA-9|Rounding on the receipt|"
  "PA-10|A voucher past its date|"
  "PA-11|The tax line on a split order|")
for spec in "${titles[@]}"; do
  IFS='|' read -r key title who <<<"$spec"
  call box-a ticket.create ws=PA "$(jq -nc --arg k "$key" --arg t "$title" --arg w "$who" \
    '{idempotency_key:("PA:3:" + $k),title:$t,summary:{goal:("Done when " + $t + " is right.")}} + (if $w != "" then {assignees:[$w]} else {} end)')"
  want_rc 0 "impl-1 creates $key"
  [ "$(jq -r '.ticket.key' <<<"$out")" = "$key" ] || fail "the new ticket is $(jq -r '.ticket.key' <<<"$out"), not $key"
  move box-a "$key" ready
  want_rc 0 "$key to ready"
done
say "baton serve --demo on $engine; lead set up; pat invited to PA; PA's lease 60 s, its quiet hours 0 and its review rule ticked; impl-1 on box-a and box-b, impl-2 on box-c, rev-1 on box-r, each in session; PA-7 to PA-11 ready"

# ---------------------------------------------------------------------------
step=1
# race BOX ROUND: BOX's claim.take of PA-7, its reply and exit code in files.
race() {
  local r=0
  "$baton" --config-dir "$tmp/$1" call claim.take key=PA-7 --body "{\"idempotency_key\":\"PA-7:3:race:$2:$1\"}" --json \
    >"$tmp/race-$1.out" 2>"$tmp/race-$1.err" || r=$?
  echo "$r" >"$tmp/race-$1.rc"
}
before=$(head_seq)
wins_a=0
wins_b=0
for round in $(seq 1 20); do
  race box-a "$round" &
  pid_a=$!
  race box-b "$round" &
  pid_b=$!
  wait "$pid_a" "$pid_b"
  winner=""
  for box in box-a box-b; do
    if [ "$(cat "$tmp/race-$box.rc")" = 0 ]; then
      [ -z "$winner" ] || fail "round $round: both box-a and box-b claimed PA-7"
      winner=$box
    elif ! jq -e '.code == "claim_held"' "$tmp/race-$box.out" >/dev/null 2>&1; then
      fail "round $round: $box was refused with something other than claim_held: $(cat "$tmp/race-$box.out" "$tmp/race-$box.err")"
    fi
  done
  [ -n "$winner" ] || fail "round $round: neither box claimed PA-7"
  if [ "$winner" = box-a ]; then wins_a=$((wins_a + 1)); else wins_b=$((wins_b + 1)); fi
  # The claim took PA-7 into in-progress, an active state, so the winner
  # releases it with a hand-off, which sends PA-7 back to ready.
  [ "$(jq -r '.moved_to' "$tmp/race-$winner.out")" = in-progress ] || fail "round $round: $winner's claim did not move PA-7 into in-progress: $(cat "$tmp/race-$winner.out")"
  call "$winner" handoff.write key=PA-7 "{\"idempotency_key\":\"PA-7:3:race:$round:release\",\"stopped_at\":\"Round $round of the race: nothing changed.\",\"release\":true}"
  want_rc 0 "round $round: $winner hands off PA-7 with release"
done
taken=$(events_of claim.taken "$before")
released=$(events_of claim.released "$before")
[ "$taken" = 20 ] && [ "$released" = 20 ] || fail "$taken claim.taken and $released claim.released in 20 rounds, not 20 of each"
held=$(sql "SELECT COUNT(*) FROM claim WHERE state = 'active'" | tr -d ' ')
[ "$held" = 0 ] || fail "$held active claims after the race, not 0"
leases=$(sql "SELECT DISTINCT ttl_s FROM claim" | tr -d ' ')
[ "$leases" = 60 ] || fail "the race's claims have leases of $leases s, not PA's 60"
call box-b ticket.get key=PA-7
want_rc 0 "PA-7 after the race"
expect "$out" "PA-7 back in ready" '.ticket.state == "ready"'
say "20 rounds: one winner each (box-a $wins_a, box-b $wins_b), the loser claim_held; each claim took PA-7 into in-progress and each hand-off with release sent it back to ready; 20 claim.taken, 20 claim.released"

# ---------------------------------------------------------------------------
step=2
claim_move box-a PA-7 in-progress
want_rc 0 "box-a claims PA-7 into in-progress"
c7=$(jq -r '.claim' <<<"$out")
c7v=$(jq -r '.version' <<<"$out")
expect "$out" "the claim's acknowledgement within 200 bytes" '(del(.notices, .notices_more) | tojson | length) <= 200'
call box-b claim.renew '{"tickets":["PA-7"]}'
expect "$out" "box-b renewing box-a's claim" '(.renewed | length) == 0 and .failed[0].key == "PA-7" and .failed[0].code == "not_holder"'
call box-b claim.takeover key=PA-7 "$(jq -nc --arg c "$c7" --argjson v "$c7v" \
  '{idempotency_key:"PA-7:3:takeover",expected_claim_id:$c,expected_claim_version:$v,reason:"box-a looks stuck."}')"
refused claim_held "box-b taking over box-a's healthy claim"
[ "$(claim_row "$c7" | cut -d' ' -f1)" = active ] || fail "box-a's claim is not active: $(claim_row "$c7")"
say "box-a holds PA-7 ($c7); box-b's renewal: not_holder; box-b's takeover: claim_held; the claim unchanged"

# ---------------------------------------------------------------------------
step=3
call box-a item.add key=PA-7 '{"idempotency_key":"PA-7:3:item","text":"The receipt lists the discount before the gift card","owner":"impl-1"}'
want_rc 0 "impl-1's item on PA-7"
i7=$(jq -r '.item.id' <<<"$out")
note="Discount applied before the gift card at 9c41e7a; CI started."
call box-a claim.renew "$(jq -nc --arg n "$note" '{tickets:["PA-7"],progress:{note:$n,work:{branch:"fix/checkout-total",head:"9c41e7a"}}}')"
want_rc 0 "box-a's renewal with progress"
expect "$out" "PA-7 renewed" '.renewed == ["PA-7"]'
call box-a handoff.write key=PA-7 '{"idempotency_key":"PA-7:3:checkpoint","stopped_at":"Discount applied before the gift card at 9c41e7a; CI is running.","next":["Tick the receipt item","Edit the summary","Move PA-7 to in-review"]}'
want_rc 0 "box-a's checkpoint"
# box-a's renewal loop: a plain renewal every 5 s, killed as a crash kills it.
(
  while :; do
    "$baton" --config-dir "$tmp/box-a" call claim.renew --body '{"tickets":["PA-7"]}' --json >/dev/null 2>&1 || true
    sleep 5
  done
) &
loop=$!
bg_pids+=("$loop")
sleep 7
kill -9 "$loop"
wait "$loop" 2>/dev/null || true
call box-b snapshot.get key=PA-7
want_rc 0 "PA-7's snapshot"
expect "$out" "box-a's progress and checkpoint in the snapshot" \
  '.claim.active.id == $c and .claim.progress[0].note == $n and .claim.handoff_since_claim == true and .claim.work.head == "9c41e7a"' \
  --arg c "$c7" --arg n "$note"
say "box-a's progress (\"$note\") and its checkpoint are in PA-7's snapshot; its renewal loop is killed"

# ---------------------------------------------------------------------------
step=4
sleep 2 # a renewal in flight at the kill has landed
before=$(head_seq)
expires=$(claim_row "$c7" | cut -d' ' -f2)
for _ in $(seq 1 150); do
  [ "$(claim_row "$c7" | cut -d' ' -f1)" = active ] || break
  sleep 1
done
row=$(claim_row "$c7")
[ "$row" = "expired $expires $expires" ] || fail "box-a's claim after its lease: $row, want expired, ended at $expires"
pa_events "$before"
expect "$events" "one claim.expired, with its holder, last progress and the hand-off" \
  '[.events[] | select(.type == "claim.expired")] | length == 1 and (.[0].data | .claim == $c and .ticket == "PA-7" and .handoff_exists == true and .last_progress_at > 0)' \
  --arg c "$c7"
waited=$(( ($(now_ms) - expires) / 1000 ))
say "box-a's claim expired once, ended at its expires_at ($expires), $waited s before the check; claim.expired names the hand-off and the last progress"
expect "$events" "the lapse sent PA-7 back to ready" '[.events[] | select(.type == "claim.expired")][0].data.moved_to == "ready"'
call box-b ticket.get key=PA-7
want_rc 0 "PA-7 after the lapse"
expect "$out" "PA-7 is back in ready" '.ticket.state == "ready"'
say "with no quiet hours the lapse was a release: PA-7 went back to ready, and box-a's listener was told"

# ---------------------------------------------------------------------------
step=5
claim_move box-b PA-7 in-progress
want_rc 0 "box-b claims PA-7 back into in-progress"
call box-b snapshot.get key=PA-7
want_rc 0 "PA-7's snapshot for box-b"
snap=$out
expect "$snap" "the snapshot names box-b's claim and box-a's, expired" '.claim.active.host_label == "box-b" and .claim.last.id == $c and .claim.last.state == "expired"' --arg c "$c7"
item=$(jq -r 'first(.. | objects | select((.text? | type) == "string" and (.text | contains("discount before the gift card"))) | .id)' <<<"$snap")
[ "$item" = "$i7" ] || fail "the snapshot's item is $item, not $i7"
call box-b item.settle key=PA-7 "$(jq -nc --arg i "$item" '{idempotency_key:"PA-7:3:settle",items:[{id:$i,to:"done"}]}')"
want_rc 0 "box-b ticks the item the snapshot names"
call box-b summary.update key=PA-7 "$(jq -nc --argjson v "$(jq '.summary.version' <<<"$snap")" '{expected_version:$v,status:"CI passed; the receipt lists the discount first.",next_step:"Review."}')"
want_rc 0 "box-b edits the summary at the snapshot's version"
say "box-b claimed PA-7 and, from the snapshot alone, ticked $i7 and edited the summary, each the first time"

# ---------------------------------------------------------------------------
step=6
call box-b wait.add key=PA-7 '{"idempotency_key":"PA-7:3:wait:rev-1","kind":"actor","target":"rev-1","reason":"Needs rev-1 to read the receipt change."}'
want_rc 0 "box-b's wait on rev-1"
w7=$(jq -r '.wait.id' <<<"$out")
call box-b handoff.write key=PA-7 '{"idempotency_key":"PA-7:3:park","stopped_at":"CI passed; rev-1 reads the receipt change before review.","next":["Answer rev-1 once the wait closes"],"park":true}'
want_rc 0 "box-b hands off PA-7, parked"
call box-b snapshot.get key=PA-7
expect "$out" "PA-7 unheld, box-b's claim released" '.claim.active == null and .claim.last.host_label == "box-b" and .claim.last.state == "released"'
before=$(head_seq)
call box-r wait.get key=PA-7 "id=$w7"
want_rc 0 "rev-1 reads the wait"
call box-r wait.close key=PA-7 "id=$w7" "$(jq -c '{expected_version:.wait.version,reason:"Read; the receipt is right."}' <<<"$out")"
want_rc 0 "rev-1 closes the wait"
pa_events "$before"
expect "$events" "ticket.unblocked for PA-7" '[.events[] | select(.type == "ticket.unblocked" and .data.ticket == "PA-7")] | length == 1'
call box-b ticket.list ws=PA ready_for=me
want_rc 0 "impl-1's ready_for=me"
expect "$out" "PA-7 first in impl-1's ready list" '.tickets[0].key == "PA-7"'
# Only an active ticket is ready again once its wait closes (ruling 20), so
# the move that step 5's resume makes comes here, after the park.
call box-b claim.take key=PA-7 '{"idempotency_key":"PA-7:3:resume"}'
want_rc 0 "box-b claims PA-7 from its ready list"
call box-b snapshot.get key=PA-7
want_rc 0 "PA-7's snapshot after the resume"
expect "$out" "the snapshot offers in-review" '[.next_transitions[] | .to] | index("in-review") != null'
call box-b ticket.transition key=PA-7 "$(jq -nc --argjson v "$(jq '.ticket.version' <<<"$out")" --argjson f "$review_fields" '{expected_version:$v,to:"in-review",fields:$f}')"
want_rc 0 "box-b moves PA-7 to in-review from the snapshot"
say "box-b handed off PA-7 with release and park on $w7; rev-1 closed it: ticket.unblocked, PA-7 first in ready_for=me; box-b claimed it and moved it to in-review, the first time"

# ---------------------------------------------------------------------------
step=7
claim_move box-b PA-8 in-progress
want_rc 0 "box-b claims PA-8 into in-progress"
call box-b handoff.write key=PA-8 '{"idempotency_key":"PA-8:3:handoff","stopped_at":"The refund path is found; nothing changed yet.","next":["Fix the refund path"]}'
want_rc 0 "box-b's hand-off of PA-8"
call box-b claim.release key=PA-8 '{"idempotency_key":"PA-8:3:release"}'
want_rc 0 "box-b releases PA-8, unparked"
expect "$out" "the release sent PA-8 back to ready" '.moved_to == "ready"'
call box-c ticket.get key=PA-8
want_rc 0 "PA-8 after the release"
expect "$out" "PA-8 in ready, impl-1 no longer its assignee" '.ticket.state == "ready" and ((.ticket.assignees // []) | index("impl-1") == null)'
call box-c ticket.list ws=PA ready_for=me
want_rc 0 "impl-2's ready_for=me"
expect "$out" "PA-8 ready for impl-2" '[.tickets[] | .key] | index("PA-8") != null'
call box-c claim.take key=PA-8 '{"idempotency_key":"PA-8:3:claim:impl-2"}'
want_rc 0 "impl-2 claims PA-8"
say "impl-1 released PA-8 unparked, which sent it back to ready and dropped impl-1, assigned by its own claim; impl-2 found it in ready_for=me and claimed it"

# ---------------------------------------------------------------------------
step=8
set_config '.limits = ((.limits // {}) + {agents: {"impl-2": 2}})'
call box-c claim.take key=PA-10 '{"idempotency_key":"PA-10:3:claim:impl-2"}'
want_rc 0 "impl-2 claims PA-10, its second"
c10=$(jq -r '.claim' <<<"$out")
c10v=$(jq -r '.version' <<<"$out")
call box-c claim.take key=PA-11 '{"idempotency_key":"PA-11:3:claim:impl-2"}'
refused wip_limit_reached "impl-2's third claim"
web POST /v1/tickets/PA-10/claim/break "$(jq -nc --arg c "$c10" --argjson v "$c10v" \
  '{idempotency_key:"PA-10:3:break",expected_claim_id:$c,expected_claim_version:$v,reason:"PA-10 waits for the voucher rules."}')"
want_status 200 "lead breaks impl-2's claim on PA-10"
call box-c claim.renew '{"tickets":["PA-8","PA-10"]}'
expect "$out" "impl-2's renewal: PA-8 renewed, PA-10 claim_lost" '.renewed == ["PA-8"] and .failed == [{key:"PA-10",code:"claim_lost"}]'
expect "$out" "impl-2's notice of the break" '.notices | tostring | contains("PA-10: your claim was broken") and contains("by lead")'
say "impl-2 at its limit of 2: a third claim wip_limit_reached; lead broke PA-10's; impl-2's renewal: claim_lost, and the notice \"$(jq -r '.notices[0]' <<<"$out")\""

# ---------------------------------------------------------------------------
step=9
to_review box-b PA-9
review box-b PA-9
want_rc 0 "impl-1 reviews its own PA-9"
move box-b PA-9 awaiting-approval
refused review_required "impl-1's move after its own review"
review box-r PA-9
want_rc 0 "rev-1 reviews PA-9"
move box-b PA-9 awaiting-approval
want_rc 0 "impl-1 moves PA-9 after rev-1's review"
web GET /v1/tickets/PA-9
expect "$body" "PA-9 awaiting approval" '.ticket.state == "awaiting-approval"'
say "impl-1's own review of PA-9: the move review_required; after rev-1's review it moved"

# ---------------------------------------------------------------------------
step=10
call box-b decision.raise ws=PA '{"idempotency_key":"PA:3:rounding","kind":"process","question":"Round the receipt total once, or each line?","options":[{"key":"A","label":"Once","trade_off":"Matches the till"},{"key":"B","label":"Each line","trade_off":"Simpler"}],"recommendation":{"option":"A","reason":"Matches the till."},"addressee":"lead"}'
want_rc 0 "impl-1 asks lead"
d9=$(jq -r '.decision.key' <<<"$out")
head=$(head_seq)
feed=(-sS -H "Origin: $url" -H "Baton-Client: web")
curl "${feed[@]}" -N -b "$tmp/cookies-pat" -H "Accept: text/event-stream" \
  "$url/v1/events/stream?after=PA:$head&types=decision.answered" >"$tmp/sse.out" 2>"$tmp/sse.err" &
sse_pid=$!
bg_pids+=("$sse_pid")
curl "${feed[@]}" -b "$tmp/cookies-lead" -H "Accept: application/json" \
  "$url/v1/events?after=PA:$head&types=decision.answered&wait=30" >"$tmp/poll.out" 2>"$tmp/poll.err" &
poll_pid=$!
bg_pids+=("$poll_pid")
sleep 1
answer="Once, at the end: the till rounds the total & never a line <half up>."
t0=$(now_ms)
web POST "/v1/decisions/$d9/answers" "$(jq -nc --arg c "$answer" '{expected_version:1,idempotency_key:"demo:3:answer",kind:"option",option:"A",comment:$c}')"
want_status 201 "lead answers $d9"
wait "$poll_pid" || fail "the long-poll failed: $(cat "$tmp/poll.err")"
t_poll=$(now_ms)
for _ in $(seq 1 40); do
  grep -q '^data: ' "$tmp/sse.out" && break
  sleep 0.05
done
t_sse=$(now_ms)
kill "$sse_pid" 2>/dev/null || true
data=$(grep -m1 '^data: ' "$tmp/sse.out" | sed 's/^data: //') || fail "the stream sent no event: $(cat "$tmp/sse.out" "$tmp/sse.err")"
expect "$data" "the stream's event is lead's answer" '.type == "decision.answered" and (tostring | contains($d))' --arg d "$d9"
expect "$(cat "$tmp/poll.out")" "the long-poll's event is lead's answer" '.events | length == 1 and .[0].type == "decision.answered"'
grep -qF -- "$data" "$tmp/poll.out" || fail "the stream's bytes are not the long-poll's: $data vs $(cat "$tmp/poll.out")"
[ $((t_poll - t0)) -le 2000 ] && [ $((t_sse - t0)) -le 2000 ] ||
  fail "the answer arrived after $((t_poll - t0)) ms (long-poll) and $((t_sse - t0)) ms (stream), over 2 s"
say "the stream and the long-poll carried lead's answer to $d9 with the same bytes, $((t_sse - t0)) and $((t_poll - t0)) ms after it"

for i in 1 2 3 4 5 6; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' -H "Origin: $url" -H "Baton-Client: web" -H "Content-Type: application/json" \
    -H "X-Forwarded-For: 198.51.100.7" -X POST --data-binary '{"handle":"lead","password":"not the password"}' "$url/v1/auth/login")
  case "$code" in 401 | 429) ;; *) fail "failed sign-in $i answered $code, not 401 or 429" ;; esac
done
call box-c claim.take key=PA-11 '{"idempotency_key":"PA-11:3:claim:kept"}'
want_rc 0 "impl-2 claims PA-11 before the stop"
c11=$(jq -r '.claim' <<<"$out")
stop_server
stopped=$(now_ms)
sleep 60
start_server
row=$(claim_row "$c11")
now=$(now_ms)
[ "$(cut -d' ' -f1 <<<"$row")" = active ] && [ "$(cut -d' ' -f2 <<<"$row")" -gt "$now" ] ||
  fail "after a $(( (now - stopped) / 1000 )) s stop impl-2's claim on PA-11 is $row; want active, expiring after $now"
web GET /v1/notifications
if [ "$status" = 401 ]; then
  web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
  want_status 200 "lead signs in again"
  csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  web GET /v1/notifications
fi
want_status 200 "notification.list"
expect "$body" "lead told of the failed sign-ins" '[.notifications[] | select(.kind == "sign_in_failed")] | length == 1'
say "six failed sign-ins: lead's notification \"$(jq -r '[.notifications[] | select(.kind == "sign_in_failed")][0].text' <<<"$body")\"; after a $(( (now - stopped) / 1000 )) s stop impl-2 still holds PA-11"

stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  web GET /v1/notifications
  if [ "$status" = 401 ]; then
    web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
    want_status 200 "lead signs in again"
    csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  fi
  set_config '.timings = ((.timings // {}) + {idle_limit_s: 600})'
  # Parked: box-b takes PA-10 into in-progress, waits on rev-1 and parks it.
  claim_move box-b PA-10 in-progress
  want_rc 0 "box-b claims PA-10 into in-progress"
  call box-b wait.add key=PA-10 '{"idempotency_key":"PA-10:3:keep:wait","kind":"actor","target":"rev-1","reason":"Needs rev-1 on the voucher rules."}'
  want_rc 0 "box-b's wait on rev-1"
  call box-b handoff.write key=PA-10 '{"idempotency_key":"PA-10:3:keep:park","stopped_at":"Waiting for the voucher rules.","next":["Apply the rules"],"park":true}'
  want_rc 0 "box-b parks PA-10"
  # Idle-held: box-c renews PA-11 with no progress until the idle limit.
  (
    while :; do
      "$baton" --config-dir "$tmp/box-c" call claim.renew --body '{"tickets":["PA-11"]}' --json >/dev/null 2>&1 || true
      sleep 15
    done
  ) &
  bg_pids+=("$!")
  say "PA-8 is stranded once impl-2's lease runs out; PA-10 is parked on rev-1; impl-2 renews PA-11 with no progress, idle after 600 s"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $pat_password"
  echo "Open $url/w/PA/board for the board. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
