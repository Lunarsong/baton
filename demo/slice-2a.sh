#!/usr/bin/env bash
# The slice 2a demo (slice 2a plan, section 8): the living summary as the
# ticket's description, typed entries that collapse to one line saying why,
# and the guards slice 1 left pending refusing for real, each with who can
# fix it.
#
#   demo/slice-2a.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/slice-2a.sh --engine postgres
#
# It needs bash, curl, jq and Go, and sqlite3 or psql for the engine's one
# direct read (step 9). It builds baton, serves a fresh instance with --demo
# on a free loopback port, and drives it as demo/slice-1.sh does: lead, who
# completes setup with the setup link, through curl as a browser would (a
# cookie jar, the CSRF token, and the public URL as both the address and the
# Origin header); the agents impl-1 (implementer, on box-a) and rev-1
# (reviewer, on box-c) through the baton command line. Each step checks the
# facts it claims with jq, and prints one line.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it; when psql
# is on PATH it runs in a fresh database on that cluster, and otherwise in
# the database the URL names, which must hold no Baton instance yet.
#
# --keep also fills PA-9 with 200 mixed entries, so that collapse shows at
# scale, leaves the server running after the checks, prints its URL and
# lead's handle and password (generated for this run), and waits for
# Ctrl-C.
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
    -h | --help) sed -n '2,29p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-2a.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go "$db_tool"; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done

tmp="$(mktemp -d "${TMPDIR:-/tmp}/baton-demo.XXXXXX")"
chmod 700 "$tmp"
server_pid=""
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
    agent "$box" call "$op" "${params[@]}" --body "$b"
  else
    agent "$box" call "$op" "${params[@]}"
  fi
}

# version KEY: the ticket's version, as lead reads it.
version() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# summary_version KEY: the summary's own version.
summary_version() {
  web GET "/v1/tickets/$1/summary"
  want_status 200 "summary.get $1"
  jq -r '.summary.version' <<<"$body"
}

# events_since KEY SEQ: the types of the ticket's events after SEQ, as lead
# reads the feed.
events_since() {
  web GET "/v1/workspaces/PA/events?after=$2&ticket=$1"
  want_status 200 "event.read $1"
  jq -c '[.events[] | .type]' <<<"$body"
}

# head: PA's head sequence number.
head_seq() {
  web GET "/v1/workspaces/PA/events?after=0&limit=1"
  want_status 200 "event.read PA"
  jq -r '.head_seq' <<<"$body"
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

# sql QUERY: one value read directly from the database (step 9 reads a
# column no operation shows before the summary is 30 minutes behind).
sql() {
  if [ "$engine" = postgres ]; then
    psql -X -A -t -q "$db_url" -c "$1"
  else
    sqlite3 -readonly "$tmp/data/baton.db" "$1"
  fi
}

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

link=$("$baton" admin setup-link "${local_args[@]}" --json 2>"$tmp/agent.err" | jq -r '.setup_link') ||
  fail "baton admin setup-link: $(cat "$tmp/agent.err")"
setup_token="${link#*#}"
password="$(random 24)"
web POST /v1/setup "$(jq -nc --arg p "$password" '{handle:"lead",display_name:"Lead",password:$p,workspace_key:"BASIC",workspace_name:"Basic"}')" \
  -H "Authorization: Bearer $setup_token"
want_status 201 "setup.complete"
csrf=$(jq -r '.csrf_token' <<<"$body")

# The agents: impl-1, implementer, on box-a; rev-1, reviewer, on box-c.
add_agent() { # add_agent HANDLE NAME ROLE BOX
  local handle=$1 name=$2 role=$3 box=$4
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
  web POST "/v1/agents/$handle/connections" "$(jq -nc --arg b "$box" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:["read","write"],responsible:"lead"}')"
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
say "baton serve --demo on $engine; lead set up; impl-1 on box-a (implementer) and rev-1 on box-c (reviewer) enrolled, in session"

# ---------------------------------------------------------------------------
step=1
goal="Order totals are right when a discount code and a gift card are combined."
call box-a ticket.create ws=PA "$(jq -nc --arg g "$goal" \
  '{idempotency_key:"PA:demo:totals",title:"Checkout flow: wrong total with a discount code and a gift card",summary:{goal:$g}}')"
want_rc 0 "ticket.create PA-7 with a goal"
expect "$out" "PA-7 is created" '.ticket.key == "PA-7"'
call box-a ticket.create ws=PA '{"idempotency_key":"PA:demo:receipt","title":"Receipts: show the gift card that paid"}'
want_rc 0 "ticket.create PA-8 without a goal"
expect "$out" "PA-8 is created" '.ticket.key == "PA-8"'
call box-a ticket.transition key=PA-8 "$(jq -nc --argjson v "$(version PA-8)" '{expected_version:$v,to:"ready"}')"
want_rc 2 "PA-8 to ready without a goal"
expect "$out" "required_fields_missing names summary.goal" \
  '.status == 422 and .code == "required_fields_missing" and (.field == "summary.goal" or any(.violations[]?; .field == "summary.goal"))'
expect "$out" "who_can and fix_call" '(.who_can != null) and (.fix_call.body.summary != null) and (.fix_call.path | endswith("/v1/tickets/PA-8/transition"))'
fix=$(jq -c --arg g "Receipts name each gift card and the amount it paid." '.fix_call.body | .summary.goal = $g' <<<"$out")
before=$(head_seq)
call box-a ticket.transition key=PA-8 "$fix"
want_rc 0 "the fix_call, with a goal"
expect "$out" "PA-8 moved, its summary at version 2" '.summary.version == 2'
types=$(events_since PA-8 "$before")
expect "$types" "the move recorded ticket.transitioned and summary.updated" '(. | sort) == ["summary.updated","ticket.transitioned"]'
say "PA-7 created with a goal; PA-8 refused ready (422 required_fields_missing on summary.goal, with who_can and fix_call); the fix_call with a goal moved it, recording $(jq -r 'join(" and ")' <<<"$types")"

# ---------------------------------------------------------------------------
step=2
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,to:"ready"}')"
want_rc 0 "PA-7 to ready"
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,to:"in-progress"}')"
want_rc 3 "PA-7 to in-progress unclaimed"
expect "$out" "409 claim_required, with claim.take as its fix_call" '.status == 409 and .code == "claim_required" and .fix_call.path == "/v1/tickets/PA-7/claim"'
# An agent claims a ticket before it works it; claim.take moves it in the
# same command.
call box-a claim.take key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,move_to:"in-progress"}')"
want_rc 0 "PA-7 claimed into in-progress"
expect "$out" "a claim" '.claim | startswith("c_")'
[ "$(sql "SELECT t.state FROM ticket t JOIN workspace w ON w.id = t.workspace_id WHERE w.key = 'PA' AND t.number = 7")" = in-progress ] ||
  fail "PA-7 is not in in-progress after claim.take"
say "PA-7 moved to ready (it has a goal); to in-progress unclaimed: 409 claim_required; claim.take with move_to claimed it and moved it in one command"

# ---------------------------------------------------------------------------
step=3
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:status:repro","type":"status","body":"Reproduced: the gift card is applied before the discount, so the total is too high."}'
want_rc 0 "status e1"
e1=$(jq -r '.entry.id' <<<"$out")
call box-a entry.append key=PA-7 "$(jq -nc --arg t "$e1" \
  '{idempotency_key:"PA-7:correction:repro",type:"correction",body:"Correction: the discount is applied twice; the gift card order is right.",fields:{target:$t}}')"
want_rc 0 "correction e2 of e1"
e2=$(jq -r '.entry.id' <<<"$out")
expect "$out" "e2 supersedes e1" '.entry.supersedes == $e1' --arg e1 "$e1"
call box-a entry.get key=PA-7 "id=$e2"
want_rc 0 "entry.get e2"
expect "$out" "e2's target is e1" '.entry.fields.target == $e1' --arg e1 "$e1"
call box-a entry.get key=PA-7 "id=$e1"
want_rc 0 "entry.get e1"
expect "$out" "e1 is superseded, why.by e2" '.entry.state == "superseded" and .entry.why.by == $e2' --arg e2 "$e2"
call box-a entry.list key=PA-7
want_rc 0 "entry.list"
expect "$out" "e1 is hidden by default" '([.entries[].id] | index($e1)) == null and ([.entries[].id] | index($e2)) != null' --arg e1 "$e1" --arg e2 "$e2"
call box-a entry.list key=PA-7 state=all
want_rc 0 "entry.list state=all"
expect "$out" "e1 is one line under state=all, why.by e2" 'any(.entries[]; .id == $e1 and .why.by == $e2)' --arg e1 "$e1" --arg e2 "$e2"
why=$(jq -r --arg e1 "$e1" '.entries[] | select(.id == $e1) | .why.reason' <<<"$out")
say "status $(short "$e1"), then correction $(short "$e2") of it: $(short "$e1") is superseded ($why, by $(short "$e2")), hidden by default and one line under state=all"

# ---------------------------------------------------------------------------
step=4
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:evidence:none","type":"evidence","body":"50 of 50 combined-code checkout runs total correctly.","confidence":"verified","fields":{"evidence_key":"checkout-runs"}}'
want_rc 2 "verified evidence without evidence"
expect "$out" "evidence_required" '.status == 422 and .code == "evidence_required"'
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:evidence:8812","type":"evidence","body":"50 of 50 combined-code checkout runs total correctly.","confidence":"verified","evidence":[{"url":"https://ci.example.org/runs/8812","url_kind":"ci_run"}],"fields":{"evidence_key":"checkout-runs"}}'
want_rc 0 "evidence e3"
e3=$(jq -r '.entry.id' <<<"$out")
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:evidence:8815","type":"evidence","body":"50 of 50 runs again after the rebase.","confidence":"verified","evidence":[{"url":"https://ci.example.org/runs/8815","url_kind":"ci_run"}],"fields":{"evidence_key":"checkout-runs"}}'
want_rc 0 "evidence e4"
e4=$(jq -r '.entry.id' <<<"$out")
expect "$out" "e4 supersedes e3" '.entry.supersedes == $e3' --arg e3 "$e3"
call box-a entry.get key=PA-7 "id=$e3"
want_rc 0 "entry.get e3"
expect "$out" "e3 names e4" '.entry.state == "superseded" and .entry.superseded_by == $e4' --arg e4 "$e4"
say "verified evidence without evidence: 422 evidence_required; with a CI link, $(short "$e3"); again under the same key, $(short "$e4"), which supersedes it"

# ---------------------------------------------------------------------------
step=5
call box-c entry.append key=PA-7 '{"idempotency_key":"PA-7:finding:double-discount","type":"finding","body":"The discount is still applied twice when the gift card covers the whole order.","fields":{"severity":"blocker","at":"checkout/totals.go:88"}}'
want_rc 0 "rev-1's finding"
f1=$(jq -r '.entry.id' <<<"$out")
expect "$out" "the finding is F1" '.entry.number == "F1" and .entry.state == "open"'
review_fields='{"head_revision":"4f2a9c1e","verification":[{"check":"unit tests","result":"pass","evidence":"50 of 50 passed"}]}'
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" --argjson f "$review_fields" '{expected_version:$v,to:"in-review",fields:$f}')"
want_rc 2 "PA-7 to in-review without a summary edit"
expect "$out" "summary_edit_required, with who_can" '.status == 422 and .code == "summary_edit_required" and .who_can != null'
before=$(head_seq)
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" --argjson s "$(summary_version PA-7)" --argjson f "$review_fields" \
  '{expected_version:$v,to:"in-review",fields:$f,summary:{expected_version:$s,status:"The discount is applied once; 50 of 50 runs pass.",next_step:"Review, then F1."}}')"
want_rc 0 "PA-7 to in-review with a summary edit"
types=$(events_since PA-7 "$before")
expect "$types" "two events" '(. | sort) == ["summary.updated","ticket.transitioned"]'
say "rev-1 found F1 (blocker); PA-7 to in-review without a summary edit: 422 summary_edit_required; with one: moved, recording $(jq -r 'join(" and ")' <<<"$types")"

# ---------------------------------------------------------------------------
step=6
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,to:"awaiting-approval"}')"
want_rc 3 "PA-7 to awaiting-approval with F1 open"
expect "$out" "409 blocked naming F1" '.status == 409 and .code == "blocked" and (tostring | contains("F1"))'
expect "$out" "who_can names rev-1" '.who_can.actors | index("rev-1") != null'
call box-a entry.get key=PA-7 "id=$f1"
f1_version=$(jq -r '.entry.version' <<<"$out")
call box-a entry.set_state key=PA-7 "id=$f1" "$(jq -nc --argjson v "$f1_version" '{expected_version:$v,state:"declined",reason:"Not a defect"}')"
want_rc 2 "impl-1 declining rev-1's F1"
expect "$out" "403 not_author" '.status == 403 and .code == "not_author" and .who_can != null'
call box-a entry.set_state key=PA-7 "id=$f1" "$(jq -nc --argjson v "$f1_version" '{expected_version:$v,state:"resolved",resolution:{revision:"9c41e7a"}}')"
want_rc 0 "impl-1 resolving F1 with a revision"
call box-a entry.list key=PA-7 type=finding
want_rc 0 "entry.list findings"
expect "$out" "F1 has collapsed" '([.entries[].id] | index($f)) == null' --arg f "$f1"
# lead ticks review_by_other on the move into awaiting-approval: it then
# needs a READY review from someone who has not worked PA-7.
web GET /v1/workspaces/PA/config
want_status 200 "config.get"
web PUT /v1/workspaces/PA/config "$(jq -c '{expected_version:.config_version,idempotency_key:"demo:2a:review-by-other",
  config:(.config | .workflow.transitions |= map(if .to == "awaiting-approval" and (.from | index("in-review")) != null
    then .guards.review_by_other = true else . end))}' <<<"$body")"
want_status 200 "config.change ticking review_by_other"
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,to:"awaiting-approval"}')"
want_rc 2 "PA-7 to awaiting-approval unreviewed"
expect "$out" "422 review_required" '.status == 422 and .code == "review_required"'
# Someone who has not worked PA-7 reviews it, and the move goes through.
call box-c review.submit key=PA-7 '{"idempotency_key":"PA-7:review:rev-1","verdict":"READY","body":"The discount is applied once; F1 is resolved."}'
want_rc 0 "rev-1 reviews PA-7"
call box-a ticket.transition key=PA-7 "$(jq -nc --argjson v "$(version PA-7)" '{expected_version:$v,to:"awaiting-approval"}')"
want_rc 0 "PA-7 to awaiting-approval"
# The state awaits a person, so the move adds one approval wait, which only
# a person's move out of it closes (slice 2c plan, section 0).
expect "$out" "one wait added" '.waits.count == 1'
approval=$(jq -r '.waits.ids[0]' <<<"$out")
call box-a wait.get key=PA-7 "id=$approval"
want_rc 0 "wait.get the approval wait"
expect "$out" "an open approval wait on awaiting-approval" '.wait.kind == "approval" and .wait.state == "open" and .wait.target == "awaiting-approval"'
say "to awaiting-approval with F1 open: 409 blocked, who_can names rev-1; impl-1 declining F1: 403 not_author; resolving it with 9c41e7a collapsed it; unreviewed: 422 review_required; after rev-1's READY review, moved, with an open approval wait"

# ---------------------------------------------------------------------------
step=7
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:question:rounding","type":"question","body":"Round the discounted total before or after the gift card?","fields":{"addressee":"lead"}}'
want_rc 0 "impl-1 asks lead"
q=$(jq -r '.entry.id' <<<"$out")
call box-c entry.append key=PA-7 "$(jq -nc --arg q "$q" '{idempotency_key:"PA-7:answer:rev-1",type:"answer",body:"Before, I think, as the receipts do.",fields:{target:$q}}')"
want_rc 0 "rev-1 replies"
expect "$out" "the question stays open after rev-1's reply" '.entry.question_state == "open"'
web POST /v1/tickets/PA-7/entries "$(jq -nc --arg q "$q" '{type:"answer",body:"Before the gift card, to the cent.",fields:{target:$q}}')"
want_status 201 "lead answers on the web"
expect "$body" "the question is answered by lead's answer" '.entry.question_state == "answered"'
lead_answer=$(jq -r '.entry.id' <<<"$body")
# An answer after the question closed is a reply, collapsed, naming the
# answer that closed it; the question stays answered by lead's.
call box-c entry.append key=PA-7 "$(jq -nc --arg q "$q" '{idempotency_key:"PA-7:answer:rev-1:late",type:"answer",body:"Agreed: before the gift card.",fields:{target:$q}}')"
want_rc 0 "rev-1 answers after the question closed"
expect "$out" "the late answer leaves the question answered" '.entry.question_state == "answered"'
late=$(jq -r '.entry.id' <<<"$out")
call box-a entry.get key=PA-7 "id=$late"
expect "$out" "the late answer collapsed as a reply naming lead's answer" '.entry.why.reason == "reply" and .entry.why.by == $a' --arg a "$lead_answer"
call box-a entry.get key=PA-7 "id=$q"
expect "$out" "the question's state" '.entry.state == "answered" and .entry.resolution.entry == $a and (.entry.answers | length) == 3' --arg a "$lead_answer"
say "impl-1 asked lead; rev-1's reply left it open; lead's answer on the web answered it; rev-1's later answer is a reply, collapsed, naming lead's"

# ---------------------------------------------------------------------------
step=8
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:handoff:1","type":"handoff","fields":{"stopped_at":"Discount applied once at 9c41e7a; awaiting approval.","next":["Lead approves"],"work":{"branch":"fix/checkout-totals","head":"9c41e7a","paths":["checkout/totals.go"]}}}'
want_rc 0 "hand-off h1"
h1=$(jq -r '.entry.id' <<<"$out")
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:handoff:2","type":"handoff","fields":{"stopped_at":"Rounding before the gift card, as lead answered; tests added.","next":["Lead approves","Merge"],"work":{"branch":"fix/checkout-totals","head":"b81d2f0","paths":["checkout/totals.go","checkout/totals_test.go"]}}}'
want_rc 0 "hand-off h2"
h2=$(jq -r '.entry.id' <<<"$out")
expect "$out" "h2 supersedes h1" '.entry.supersedes == $h1' --arg h1 "$h1"
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:decision:rounding","type":"decision","body":"Round before the gift card."}'
want_rc 2 "a decision entry from impl-1"
expect "$out" "reserved_entry_type for the agent" '.status == 422 and .code == "reserved_entry_type"'
web POST /v1/tickets/PA-7/entries '{"type":"decision","body":"Round before the gift card."}'
want_status 422 "a decision entry from lead"
expect "$body" "reserved_entry_type for lead too" '.code == "reserved_entry_type"'
say "hand-off $(short "$h2") supersedes $(short "$h1"); a decision entry is reserved_entry_type from impl-1 and from lead alike (decisions arrive in slice 2b)"

# ---------------------------------------------------------------------------
step=9
call box-a entry.append key=PA-7 '{"idempotency_key":"PA-7:status:approval","type":"status","body":"Waiting for lead to approve."}'
want_rc 0 "a status entry"
since=$(sql "SELECT unsummarised_since FROM ticket WHERE id = (SELECT id FROM ticket WHERE workspace_id = (SELECT id FROM workspace WHERE key = 'PA') AND number = 7)")
[ -n "$since" ] && [ "$since" != "NULL" ] || fail "PA-7's unsummarised_since is not set"
web GET "/v1/tickets/PA-7?view=current"
want_status 200 "ticket.get view=current"
size=$(printf '%s' "$body" | wc -c | tr -d ' ')
[ "$size" -le 16384 ] || fail "view=current is $size bytes, over 16 KB"
expect "$body" "the view: summary, last hand-off, counts by reason" \
  '.current.summary.goal == $g and .current.last_handoff.id == $h2 and (.current.activity.collapsed | length > 0) and .current.used_bytes <= 16384' \
  --arg g "$goal" --arg h2 "$h2"
counts=$(jq -r '.current.activity | "\(.total) entries, \(.current) current, collapsed: " + ([.collapsed | to_entries[] | "\(.value) \(.key)"] | join(", "))' <<<"$body")
if [ "$keep" = 1 ]; then
  say "unsummarised_since is set; view=current is $size bytes ($counts); the server keeps running (--keep)"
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
  say "unsummarised_since is set; view=current is $size bytes ($counts); the server exited 0 on SIGTERM"
fi
rc=0
out=$("$baton" audit verify "${local_args[@]}" --json 2>"$tmp/agent.err") || rc=$?
err=$(cat "$tmp/agent.err")
want_rc 0 "baton audit verify"
expect "$out" "every chain and every check verifies" \
  '.ok == true and (["instance","BASIC","PA"] - [.streams[].stream]) == [] and all(.streams[]; .error == null and (.head_hash | length) == 64) and (.checks | length) > 0 and all(.checks[]; .error == null)'
say "baton audit verify: every chain verifies ($(jq -r '[.streams[] | .stream + " " + (.events | tostring)] | join(", ")' <<<"$out") events), and every one of its $(jq '.checks | length' <<<"$out") checks finds nothing"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  # PA-9: 200 mixed entries, so that collapse shows at scale.
  call box-a ticket.create ws=PA '{"idempotency_key":"PA:demo:many","title":"Search: 200 entries to show collapse at scale","summary":{"goal":"The stream stays readable with 200 entries."}}'
  want_rc 0 "ticket.create PA-9"
  prev_status="" prev_note=""
  for i in $(seq 1 200); do
    case $((i % 10)) in
      0 | 5) b=$(jq -nc --arg k "PA-9:status:$i" --arg t "Status $i: the search index is $((i / 2)) percent built." '{idempotency_key:$k,type:"status",body:$t}') ;;
      1 | 6) b=$(jq -nc --arg k "PA-9:evidence:$i" --arg t "Run $i: $((i % 7 + 40)) of 47 queries match." --arg u "https://ci.example.org/runs/$((9000 + i))" \
        --arg key "search-runs-$((i % 3))" '{idempotency_key:$k,type:"evidence",body:$t,evidence:[{url:$u,url_kind:"ci_run"}],confidence:"verified",fields:{evidence_key:$key}}') ;;
      2) b=$(jq -nc --arg k "PA-9:finding:$i" --arg t "Finding $i: a query with a hyphen matches nothing." '{idempotency_key:$k,type:"finding",body:$t,fields:{severity:"minor",at:"search/query.go:12"}}') ;;
      3) [ -n "$prev_note" ] &&
        b=$(jq -nc --arg k "PA-9:correction:$i" --arg t "Correction $i: that was the old index." --arg tg "$prev_note" '{idempotency_key:$k,type:"correction",body:$t,fields:{target:$tg}}') ||
        b=$(jq -nc --arg k "PA-9:note:$i" --arg t "Note $i." '{idempotency_key:$k,type:"note",body:$t}') ;;
      4) b=$(jq -nc --arg k "PA-9:handoff:$i" --arg t "Stopped at query $i." '{idempotency_key:$k,type:"handoff",fields:{stopped_at:$t,next:["Re-run the queries"]}}') ;;
      *) b=$(jq -nc --arg k "PA-9:note:$i" --arg t "Note $i: tried a smaller batch size." '{idempotency_key:$k,type:"note",body:$t}') ;;
    esac
    call box-a entry.append key=PA-9 "$b"
    want_rc 0 "PA-9 entry $i"
    if [ "$(jq -r '.entry.type' <<<"$out")" = note ]; then
      prev_note=$(jq -r '.entry.id' <<<"$out")
    fi
  done
  web GET "/v1/tickets/PA-9?view=current"
  say "PA-9 holds 200 entries: $(jq -r '.current.activity | "\(.current) current, collapsed: " + ([.collapsed | to_entries[] | "\(.value) \(.key)"] | join(", "))' <<<"$body")"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  handle:   lead"
  echo "  password: $password"
  echo "Open $url/t/PA-7 for the summary-first ticket page, and $url/t/PA-9 for 200 entries. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
