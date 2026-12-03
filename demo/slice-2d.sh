#!/usr/bin/env bash
# The slice 2d demo (slice 2d plan, section 8): an agent stops at any moment
# and another session resumes from one bounded read, and admins edit the
# workflow with every occupied state remapped. impl-1 works PA-7 on box-a,
# gets lead's answer, adds an item and a wait, and hands off with a summary
# edit in one command; on box-b its next session's digest lists PA-7 and the
# answer, and from the snapshot alone it closes the wait, ticks the item,
# edits the summary and moves PA-7; impl-2 resumes PA-8, which impl-1 handed
# off; lead takes the people-only marks off in-review's moves (R395);
# coord-1 dry-runs removing the occupied in-review state, proposes it
# with a state map and is refused saving it; lead approves the proposal from
# its body, and each ticket is remapped with an event of its own; a label is
# never a remap; awaits_human turned on where tickets sit adds their
# approval waits; a map into done is refused; baton audit verify passes.
#
#   demo/slice-2d.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-2d.sh --engine postgres
#
# It needs bash, curl, jq, perl and Go, and sqlite3 or psql for the
# engine's direct reads. It builds baton, serves a fresh instance with
# --demo on a free loopback port (PA-1 to PA-6 from the seed), and drives
# it as demo/slice-2c.sh does: lead, who completes setup with the setup
# link, and pat, a second person lead invites, each through curl as a
# browser would; the agents through the baton command line, each host in
# its own configuration directory: impl-1, implementer, on box-a and box-b;
# impl-2, implementer, on box-c; coord-1, coordinator, on box-k with
# propose. Each step checks the facts it claims with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep leaves a pending workflow proposal and a ticket flagged "fields
# missing", leaves the server running after the checks, prints its URL and
# lead's and pat's passwords (generated for this run), and waits for Ctrl-C.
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
    -h | --help) sed -n '2,36p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-2d.sh --engine postgres" >&2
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


# The agents: impl-1 and impl-2, implementers, and coord-1, coordinator.
for spec in "impl-1|Implementer 1|implementer" "impl-2|Implementer 2|implementer" "coord-1|Coordinator 1|coordinator"; do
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
connect box-k coord-1 '["read","write","propose"]' '["propose"]'
for spec in "box-a|implementer" "box-c|implementer" "box-k|coordinator"; do
  IFS='|' read -r box role <<<"$spec"
  agent "$box" session start --role "PA=$role"
  want_rc 0 "the session on $box"
done
say "baton serve --demo on $engine; lead set up; pat invited to PA; impl-1 on box-a and box-b, impl-2 on box-c, coord-1 on box-k with propose; box-a, box-c and box-k in session"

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

# new_ticket BOX KEY TITLE: BOX's agent creates a ticket with a goal; it
# must be KEY.
new_ticket() {
  call "$1" ticket.create ws=PA "$(jq -nc --arg k "$2" --arg t "$3" '{idempotency_key:("PA:2d:" + $k),title:$t,summary:{goal:("Done when " + $t + " works.")}}')"
  want_rc 0 "$1 creates $2"
  [ "$(jq -r '.ticket.key' <<<"$out")" = "$2" ] || fail "the new ticket is $(jq -r '.ticket.key' <<<"$out"), not $2"
}

# in_state STATE: how many of PA's tickets are in STATE.
in_state() {
  sql "SELECT COUNT(*) FROM ticket t JOIN workspace w ON w.id = t.workspace_id WHERE w.key = 'PA' AND t.state = '$1'" | tr -d ' '
}

# config: PA's config and its version, as lead reads them, into cfg and cfg_version.
config() {
  web GET /v1/workspaces/PA/config
  want_status 200 "config.get PA"
  cfg=$(jq -c '.config' <<<"$body")
  cfg_version=$(jq -r '.config_version' <<<"$body")
}

# pa_events AFTER: PA's events after a sequence number, with payloads.
pa_events() {
  web GET "/v1/workspaces/PA/events?after=$1&limit=200&full=true"
  want_status 200 "event.read PA"
  events=$body
}

# approval KEY [CHANGE]: the body an approval sends: the proposal's body as
# proposal.get shows it, with its key, and CHANGE (a jq filter) applied.
approval() {
  web GET "/v1/proposals/$1?full=true"
  want_status 200 "proposal.get $1"
  jq -c --arg k "$1" "(.proposal.body + {proposal: \$k}) | ${2:-.}" <<<"$body"
}

# ---------------------------------------------------------------------------
step=1
call box-a ticket.create ws=PA '{"idempotency_key":"PA:2d:checkout","title":"Checkout flow: a discount code and a gift card together","assignees":["impl-1"],"summary":{"goal":"The total is right when a discount code and a gift card are combined."}}'
want_rc 0 "impl-1 creates PA-7"
[ "$(jq -r '.ticket.key' <<<"$out")" = PA-7 ] || fail "the first new ticket is $(jq -r '.ticket.key' <<<"$out"), not PA-7"
move box-a PA-7 ready
want_rc 0 "PA-7 to ready"
claim_move box-a PA-7 in-progress
want_rc 0 "PA-7 claimed into in-progress"
call box-a decision.raise ws=PA '{"idempotency_key":"PA:2d:order","kind":"process","question":"Apply the discount before the gift card, or after?","options":[{"key":"A","label":"Before","trade_off":"Matches the receipt"},{"key":"B","label":"After","trade_off":"Simpler"}],"recommendation":{"option":"A","reason":"Matches the receipt."},"addressee":"lead","fields":{"blocks":["PA-7"]}}'
want_rc 0 "impl-1 asks lead, blocking PA-7"
d7=$(jq -r '.decision.key' <<<"$out")
answer="Discount first, then the gift card: the receipt shows it that way."
web POST "/v1/decisions/$d7/answers" "$(jq -nc --arg c "$answer" '{expected_version:1,idempotency_key:"demo:2d:answer",kind:"option",option:"A",comment:$c}')"
want_status 201 "lead answers $d7"
call box-a item.add key=PA-7 '{"idempotency_key":"PA-7:2d:item","text":"The receipt lists the discount before the gift card","owner":"impl-1"}'
want_rc 0 "impl-1's item on PA-7"
i7=$(jq -r '.item.id' <<<"$out")
call box-a wait.add key=PA-7 '{"idempotency_key":"PA-7:2d:ci","kind":"external","condition":{"ref":"9c41e7a","event":"run.completed","status":"success"},"reason":"CI on the fix."}'
want_rc 0 "PA-7 waits on CI"
w7=$(jq -r '.wait.id' <<<"$out")
before=$(head_seq)
call box-a handoff.write key=PA-7 "$(jq -nc --argjson s "$(summary_version PA-7)" --arg d "$d7" \
  '{idempotency_key:"PA-7:2d:handoff",stopped_at:"Discount applied before the gift card at 9c41e7a; CI is running.",
    next:["Close the CI wait once it passes","Tick the receipt item","Move PA-7 to in-review"],
    work:{branch:"fix/checkout-total",head:"9c41e7a",paths:["checkout/total.go"]},
    summary:{expected_version:$s,status:("Discount first, as " + $d + " decided; CI is running."),next_step:"Review once CI passes."}}')"
want_rc 0 "impl-1's hand-off of PA-7"
ack=$out
expect "$ack" "the hand-off and the summary edit in one command" '.handoff != null and .summary.version != null'
pa_events "$before"
expect "$events" "handoff.written, then the summary edit, both at or before the acknowledgement" \
  '[.events[] | select(.seq <= $s)] as $e | ($e | length) >= 2 and $e[0].type == "handoff.written" and ($e[1].type | startswith("summary."))' \
  --argjson s "$(jq '.event_seq' <<<"$ack")"
say "PA-7 in progress; lead answered $d7; item $i7, wait $w7 on CI; handoff.write: $(jq -r '[.events[] | select(.seq <= '"$(jq '.event_seq' <<<"$ack")"') | .type] | join(", ")' <<<"$events") in one command"

# ---------------------------------------------------------------------------
step=2
agent box-a session end
want_rc 0 "impl-1 ends its session on box-a"
agent box-b session start --role PA=implementer
want_rc 0 "impl-1's session on box-b"
# The digest session.start answered: the window from box-a's session to now.
digest=$(jq -c '.digest' <<<"$out")
expect "$digest" "the digest within 6 KB" '.used_bytes <= 6144 and (tostring | length) <= 6144'
expect "$digest" "PA-7's open item" '.my_open_items | tostring | contains("PA-7") and contains($i)' --arg i "$i7"
expect "$digest" "lead's answer to $d7" '.answers.answered | tostring | contains($d)' --arg d "$d7"
call box-b digest.get
want_rc 0 "digest.get on box-b"
expect "$out" "a second digest starts where the first ended" '.header.workspaces[0].since == ($d | .header.workspaces[0].as_of_seq)' --argjson d "$digest"
say "box-b's session-start digest: $(jq '.used_bytes' <<<"$digest") bytes, since $(jq '.header.workspaces[0].since' <<<"$digest"); PA-7's item and lead's answer to $d7; digest.get then starts at $(jq '.header.workspaces[0].since' <<<"$out")"

# ---------------------------------------------------------------------------
step=3
call box-b snapshot.get key=PA-7
want_rc 0 "PA-7's snapshot"
snap=$out
expect "$snap" "within 16 KB, holding the hand-off and lead's answer word for word" \
  '.budget == 16384 and .used_bytes <= 16384 and .last_handoff != null and (.decisions | tostring | contains($a))' --arg a "$answer"
call box-b snapshot.get key=PA-7 budget=14336
want_rc 0 "PA-7's snapshot at the floor"
floor=$(jq ".used_bytes" <<<"$out")
expect "$out" "at the floor the never-cut set is kept" \
  '.used_bytes <= 14336 and .last_handoff != null and (.waits | tostring | contains($w)) and (.items | tostring | contains($i)) and (.decisions | tostring | contains($d))' \
  --arg w "$w7" --arg i "$i7" --arg d "$d7"
call box-b snapshot.get key=PA-7 budget=100
[ "$rc" != 0 ] || fail "budget=100 was not refused: $out"
expect "$out" "budget=100 refused by the schema" '.code == "validation_failed" and (tostring | contains("budget"))'
say "PA-7's snapshot: $(jq '.used_bytes' <<<"$snap") of 16,384 bytes with the hand-off and the answer; at the floor $floor bytes with the never-cut set; budget=100: validation_failed"

# ---------------------------------------------------------------------------
step=4
# CI passed: pat, a person, closes the external wait, which only a person
# closes by hand until its event arrives.
as pat GET "/v1/tickets/PA-7/waits/$w7"
want_status 200 "pat reads the CI wait"
as pat POST "/v1/tickets/PA-7/waits/$w7/close" "$(jq -c '{expected_version:.wait.version,reason:"CI passed."}' <<<"$body")"
want_status 200 "pat closes the CI wait"
expect "$snap" "the snapshot names the item" '.items | tostring | contains($i)' --arg i "$i7"
# box-a's session ended, so its claim did too; box-b claims PA-7 before it
# writes there.
call box-b claim.take key=PA-7 '{"idempotency_key":"PA-7:2d:claim:box-b"}'
want_rc 0 "box-b claims PA-7"
call box-b item.settle key=PA-7 "$(jq -nc --arg i "$i7" '{idempotency_key:"PA-7:2d:settle",items:[{id:$i,to:"done"}]}')"
want_rc 0 "box-b ticks the item the snapshot names"
call box-b summary.update key=PA-7 "$(jq -nc --argjson v "$(jq '.summary.version' <<<"$snap")" '{expected_version:$v,status:"CI passed; the receipt lists the discount first.",next_step:"Review."}')"
want_rc 0 "box-b edits the summary at the snapshot's version"
call box-b snapshot.get key=PA-7
want_rc 0 "PA-7's snapshot again"
expect "$out" "the snapshot offers in-review" '[.next_transitions[] | .to] | index("in-review") != null'
call box-b ticket.transition key=PA-7 "$(jq -nc --argjson v "$(jq '.ticket.version' <<<"$out")" --argjson f "$review_fields" '{expected_version:$v,to:"in-review",fields:$f}')"
want_rc 0 "box-b moves PA-7 to in-review from the snapshot"
say "pat closed $w7 (CI passed); box-b claimed PA-7 and, from the snapshot alone, ticked $i7, edited the summary and moved PA-7 to in-review, each the first time"

# ---------------------------------------------------------------------------
step=5
new_ticket box-b PA-8 "the gift card balance after a refund"
move box-b PA-8 ready
want_rc 0 "PA-8 to ready"
claim_move box-b PA-8 in-progress
want_rc 0 "PA-8 claimed into in-progress"
call box-b handoff.write key=PA-8 '{"idempotency_key":"PA-8:2d:handoff","stopped_at":"The refund path is found; nothing changed yet.","next":["Fix the refund path"]}'
want_rc 0 "impl-1 hands PA-8 off"
call box-b claim.release key=PA-8 '{"idempotency_key":"PA-8:2d:release"}'
want_rc 0 "impl-1 releases PA-8"
call box-c ticket.list ws=PA ready_for=me
want_rc 0 "impl-2's ready_for=me"
expect "$out" "PA-8 ready for impl-2" '[.. | objects | .key? // empty] | index("PA-8") != null'
call box-c claim.take key=PA-8 '{"idempotency_key":"PA-8:2d:claim:impl-2"}'
want_rc 0 "impl-2 claims PA-8"
call box-c snapshot.get key=PA-8
want_rc 0 "PA-8's snapshot for impl-2"
s8=$out
call box-c summary.update key=PA-8 "$(jq -nc --argjson v "$(jq '.summary.version' <<<"$s8")" '{expected_version:$v,status:"The refund path is fixed.",next_step:"Review."}')"
want_rc 0 "impl-2 edits PA-8's summary"
call box-c ticket.transition key=PA-8 "$(jq -nc --argjson v "$(jq '.ticket.version' <<<"$s8")" --argjson f "$review_fields" '{expected_version:$v,to:"in-review",fields:$f}')"
want_rc 0 "impl-2 moves PA-8 to in-review"
say "impl-2's ready_for=me lists PA-8, handed off and released by impl-1; impl-2 claimed it and resumed it to in-review from its snapshot"

# ---------------------------------------------------------------------------
step=6
new_ticket box-b PA-9 "the discount on a zero total"
move box-b PA-9 ready
want_rc 0 "PA-9 to ready"
to_review box-b PA-9
new_ticket box-b PA-10 "the gift card on a split shipment"
move box-b PA-10 ready
want_rc 0 "PA-10 to ready"
to_review box-b PA-10
occupied=$(in_state in-review)
# An agent may not propose removing what only people may do (R395): lead
# first takes the people-only marks off in-review and its moves, as a person
# may (R82b), so coord-1 can propose removing the state.
config
open=$(jq -c '.workflow.states |= map(if .name == "in-review" then del(.awaits_human) else . end)
  | .workflow.transitions |= map(if (.to == "in-review" or ((.from | index("in-review")) != null)) then (.guards |= ((. // {}) | del(.human_only))) else . end)' <<<"$cfg")
web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$open" '{expected_version:$v,config:$c}')"
want_status 200 "lead takes the people-only marks off in-review's moves"
config
next=$(jq -c '.workflow.states |= map(select(.name != "in-review"))
  | .workflow.transitions |= (map(select(.to != "in-review") | .from |= map(select(. != "in-review"))) | map(select((.from | length) > 0)))
  | .workflow.transitions += [{from:["in-progress"],to:"awaiting-approval"}]
  | if (.columns | type) == "object" then .columns |= del(.["in-review"]) else . end' <<<"$cfg")
call box-k config.validate ws=PA "$(jq -nc --argjson c "$next" '{config:$c}')"
want_rc 0 "coord-1's dry run"
expect "$out" "state_in_use on in-review with its count" \
  '.valid == false and ([.violations[] | select(.code == "state_in_use" and .field == "workflow.states.in-review" and (.detail | tostring | contains($n)))] | length) == 1' \
  --arg n "$occupied"
web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$next" '{expected_version:$v,config:$c}')"
want_status 422 "lead saving it without a map"
expect "$body" "state_in_use with a fix_call" '(tostring | contains("state_in_use")) and .fix_call != null'
[ "$(in_state in-review)" = "$occupied" ] || fail "in-review holds $(in_state in-review) tickets, not $occupied"
say "in-review holds $occupied, PA-7 to PA-10 among them; coord-1's dry run: state_in_use, count $occupied; lead without a map: 422 with a fix_call; nothing changed"

# ---------------------------------------------------------------------------
step=7
change=$(jq -nc --argjson v "$cfg_version" --argjson c "$next" '{expected_version:$v,config:$c,state_map:{"in-review":"in-progress"}}')
call box-k config.validate ws=PA "$(jq -c '{config,state_map}' <<<"$change")"
want_rc 0 "coord-1's dry run with the map"
expect "$out" "valid, remapping every ticket" '.valid and ([.effects[] | select(.state == "in-review" and .remap_to == "in-progress") | .remapped][0] == ($n | tonumber))' --arg n "$occupied"
call box-k proposal.create ws=PA "$(jq -nc --argjson b "$change" '{idempotency_key:"PA:2d:propose",operation:"config.change",body:$b,reason:"Reviews happen in the pull request now."}')"
want_rc 0 "coord-1 proposes it"
p1=$(jq -r '.proposal.key' <<<"$out")
[ "$p1" = PA-P1 ] || fail "the proposal is $p1, not PA-P1"
call box-k config.change ws=PA "$(jq -c '. + {idempotency_key:"PA:2d:direct"}' <<<"$change")"
[ "$rc" != 0 ] || fail "coord-1 saved the config directly: $out"
expect "$out" "human_only" '.code == "human_only"'
say "coord-1's dry run with in-review mapped to in-progress: valid, $occupied remapped; proposed $p1; saving it directly: human_only"

# ---------------------------------------------------------------------------
step=8
before=$(head_seq)
web PUT /v1/workspaces/PA/config "$(approval "$p1" '. + {idempotency_key:"demo:2d:approve"}')"
want_status 200 "lead approves $p1 from its body"
pa_events "$before"
expect "$events" "config.changed by lead naming $p1 and its proposer" \
  '[.events[] | select(.type == "config.changed")][0] | .actor.handle == "lead" and .data.proposal == $p and (.data.proposed_by | startswith("a_"))' --arg p "$p1"
expect "$events" "one ticket.state_remapped by lead a ticket" \
  '[.events[] | select(.type == "ticket.state_remapped")] | length == ($n | tonumber) and all(.actor.handle == "lead" and .data.from == "in-review" and .data.to == "in-progress")' --arg n "$occupied"
[ "$(in_state in-review)" = 0 ] || fail "tickets are still in in-review"
unknown=$(sql "SELECT COUNT(*) FROM ticket t JOIN workspace w ON w.id = t.workspace_id WHERE w.key = 'PA' AND t.state NOT IN ($(jq -r '[.workflow.states[].name | "'"'"'" + . + "'"'"'"] | join(",")' <<<"$next"))" | tr -d ' ')
[ "$unknown" = 0 ] || fail "$unknown tickets are in a state PA's config does not have"
say "lead approved $p1: config.changed names $p1 and coord-1; $occupied ticket.state_remapped by lead; every ticket in a known state"

# ---------------------------------------------------------------------------
step=9
config
before=$(head_seq)
web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" '{expected_version:$v,config:($c | .workflow.states |= map(if .name == "in-progress" then .label = "Doing" else . end))}')"
want_status 200 "lead relabels in-progress Doing"
pa_events "$before"
expect "$events" "no remap" '[.events[] | select(.type == "ticket.state_remapped")] | length == 0'
# PA-10 moves on to awaiting-approval, then PA-11 comes in under a claim.
move box-b PA-10 awaiting-approval
want_rc 0 "PA-10 to awaiting-approval"
new_ticket box-b PA-11 "the discount on a gift card purchase"
move box-b PA-11 ready
want_rc 0 "PA-11 to ready"
claim_move box-b PA-11 in-progress
want_rc 0 "impl-1 moves PA-11 by the key in-progress"
new_ticket box-b PA-12 "the gift card on a reorder"
move box-b PA-12 ready
want_rc 0 "PA-12 to ready"
waiting=$(in_state ready)
config
before=$(head_seq)
web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" '{expected_version:$v,config:($c
  | .workflow.states |= map(if .name == "ready" then .awaits_human = true else . end)
  | .workflow.transitions += [{from:["ready"],to:"backlog",label:"send back",guards:{human_only:true}}])}')"
want_status 200 "lead sets awaits_human on ready, where $waiting tickets sit"
pa_events "$before"
expect "$events" "an approval wait added by lead for each ticket in ready" \
  '[.events[] | select(.type == "wait.added")] | length == ($n | tonumber) and all(.actor.handle == "lead")' --arg n "$waiting"
say "relabelled in-progress Doing: no remap; impl-1 moved PA-11 by its key; awaits_human on ready: $waiting wait.added by lead"

# ---------------------------------------------------------------------------
step=10
config
web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" '{expected_version:$v,
  config:($c | .workflow.states |= map(select(.name != "ready"))
    | .workflow.transitions |= (map(select(.to != "ready") | .from |= map(select(. != "ready"))) | map(select((.from | length) > 0)))
    | if (.columns | type) == "object" then .columns |= del(.ready) else . end),
  state_map:{ready:"done"}}')"
want_status 422 "lead mapping ready to done"
expect "$body" "remap_terminal" 'tostring | contains("remap_terminal")'
web GET /v1/workspaces/PA/config
expect "$body" "PA's config unchanged" '.config_version == ($v | tonumber)' --arg v "$cfg_version"
stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "mapping ready to done: 422 remap_terminal, nothing changed; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  : >"$tmp/cookies-lead"
  csrf_lead=""
  web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
  want_status 200 "lead signs in again"
  csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  # A ticket flagged "fields missing": in-progress (Doing) now requires a
  # head revision, which PA-11 lacks.
  config
  web PUT /v1/workspaces/PA/config "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" '{expected_version:$v,
    config:($c | .workflow.states |= map(if .name == "in-progress" then .required_fields = ((.required_fields // []) + ["head_revision"]) else . end))}')"
  want_status 200 "lead requires a head revision in Doing"
  web GET "/v1/tickets/PA-11?view=current"
  expect "$body" "PA-11 flagged fields missing" '[.. | objects | .fields_missing? // empty] | tostring | contains("head_revision")'
  # A pending workflow proposal: coord-1 proposes a description for Doing.
  config
  call box-k proposal.create ws=PA "$(jq -nc --argjson v "$cfg_version" --argjson c "$cfg" '{idempotency_key:"PA:2d:keep:propose",operation:"config.change",
    body:{expected_version:$v,config:($c | .workflow.states |= map(if .name == "in-progress" then .description = "Someone is working on it now." else . end))},
    reason:"Say what Doing means."}')"
  want_rc 0 "coord-1 proposes a description"
  say "PA-11 is flagged fields missing; $(jq -r '.proposal.key' <<<"$out") is pending"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $pat_password"
  echo "Open $url/w/PA/admin/config for the workspace's config, $url/w/PA/board for the board. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
