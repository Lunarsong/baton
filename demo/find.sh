#!/usr/bin/env bash
# The find demo (find-step plan, appendix E), end to end in eight steps:
# five agents hit one failing test within 10 s, each sending the same
# trace with --error-file, and the find check files one ticket and
# refuses four, which add their reports to it; impl-2 files a paraphrase
# of a ticket of lead's, is refused possible_duplicate, resends
# not_duplicate_of without because and is refused again, then with
# because, and files it, and lead hears it in FYI; rev-1 reads
# ticket.similar for it, with its whys, and dismisses the pair; impl-1
# claims the burst's ticket, which the claim takes into in-progress, and
# hands it off back to ready, touching checkout/totals.go, and its
# related_open lists the ticket filed on that path, which impl-1 links
# fixed-by the burst's; the burst's ticket reaches done and lead closes
# the fixed one from Check; impl-1 merges a ticket holding waits, a
# decision, an item, an open question and impl-1's claim into another,
# and lead undoes the merge, which returns the waits and the item and
# leaves the question closed; a merge in PB, whose workflow has no
# duplicate state, is refused duplicate_state_missing, and lead applies
# the prepared change and merges; an arc named as of is refused
# merge_kind; similar.stats holds the run's counts, which the refusals'
# agent_check rows match, and baton audit verify passes.
#
#   demo/find.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/find.sh --engine postgres
#
# It needs bash, curl, jq, Go, sha256sum or shasum, and sqlite3 or psql.
# It builds baton, serves a fresh instance with --demo on a free loopback
# port (PA-1 to PA-6 from the seed), and drives it as demo/docs.sh does:
# lead, who completes setup with the setup link, and pat, a member, each
# through curl as a browser would; the agents through the baton command
# line, each on a connection of its own in its own configuration
# directory: impl-1 to impl-5 (implementers) on box-1 to box-5 and rev-1
# (reviewer) on box-r. Each step checks the facts it claims with jq, and
# prints one line. Keys are read from the server's replies, never
# assumed.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep then starts the server again, loads the find corpus's 300
# tickets (internal/similar/testdata/corpus.json: titles, goals, paths
# and tests) into PA as lead, prints the URL and the people's passwords
# (generated for this run), and waits for Ctrl-C.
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
    -h | --help) sed -n '2,/^$/p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/find.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go "$db_tool"; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done
command -v sha256sum >/dev/null || command -v shasum >/dev/null || { echo "demo: sha256sum or shasum is not installed" >&2; exit 2; }

base="${TMPDIR:-/tmp}"
tmp="$(mktemp -d "${base%/}/baton-demo.XXXXXX")"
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
  jobs -p | xargs kill 2>/dev/null || true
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

# sha16 TEXT: the first 16 hex characters of TEXT's SHA-256, an error
# signature's fingerprint.
sha16() {
  if command -v sha256sum >/dev/null; then printf '%s' "$1" | sha256sum; else printf '%s' "$1" | shasum -a 256; fi | cut -c1-16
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

# as WHO METHOD PATH [BODY] [CURL ARGS...]: a person's browser, lead's or
# pat's, each with its own cookie jar and CSRF token (csrf_lead,
# csrf_pat). It sets status and body. Every request goes to the public
# URL with it as Origin.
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
# runs, SQLite's database is opened read-only.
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
csrf_lead=$(jq -r '.csrf_token' <<<"$body")

# person HANDLE NAME ACCESS: a person lead invites to PA at ACCESS, who
# accepts and signs in; keeps the password in password_HANDLE.
person() {
  web POST /v1/people "$(jq -nc --arg h "$1" --arg n "$2" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "person.create $1"
  local invite pw
  invite=$(jq -r '.invitation_link' <<<"$body")
  pw="$(random 24)"
  as "$1" POST /v1/password-links/accept "$(jq -nc --arg p "$pw" '{password:$p}')" \
    -H "Authorization: Bearer $(sed -E 's/^[^#]*#//; s/&.*$//' <<<"$invite")"
  want_status 200 "$1 accepting the invitation"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$1" --arg a "$3" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:$a,roles:["developer"]}')"
  want_status 201 "member.add $1"
  as "$1" POST /v1/auth/login "$(jq -nc --arg h "$1" --arg p "$pw" '{handle:$h,password:$p}')"
  want_status 200 "$1 signs in"
  printf -v "csrf_$1" '%s' "$(jq -r '.csrf_token' <<<"$body")"
  printf -v "password_$1" '%s' "$pw"
}
person pat Pat member

# The agents, each an agent member of PA with its role.
for spec in "impl-1|Implementer 1|implementer" "impl-2|Implementer 2|implementer" "impl-3|Implementer 3|implementer" \
  "impl-4|Implementer 4|implementer" "impl-5|Implementer 5|implementer" "rev-1|Reviewer 1|reviewer"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done

# connect BOX HANDLE ROLE: a connection for HANDLE on BOX that reads and
# writes PA, enrolled from BOX, and a session in PA as ROLE.
connect() {
  web POST "/v1/agents/$2/connections" "$(jq -nc --arg b "$1" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:["read","write"],responsible:"lead"}')"
  want_status 201 "connection.add $1"
  agent "$1" enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label "$1"
  want_rc 0 "baton enroll on $1"
  agent "$1" session start --role "PA=$3"
  want_rc 0 "the session on $1"
}
for i in 1 2 3 4 5; do connect "box-$i" "impl-$i" implementer; done
connect box-r rev-1 reviewer

ikey() { echo "demo:$1:$(random 12)"; }

# file WS TITLE [JSON]: lead files a bug in WS with a goal and JSON's
# members; prints its key.
file() {
  local ws=$1 title=$2 extra=${3:-}
  [ -n "$extra" ] || extra='{}'
  web POST "/v1/workspaces/$ws/tickets" "$(jq -nc --arg k "$(ikey file)" --arg t "$title" --argjson x "$extra" \
    '{idempotency_key:$k,title:$t,type:"bug",summary:{goal:($t + " is put right, with a test.")}} + $x')"
  want_status 201 "lead files $title in $ws"
  jq -r '.ticket.key' <<<"$body"
}

# version KEY: the ticket's version.
version() {
  web GET "/v1/tickets/$1"
  want_status 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# move KEY TO [FIELDS]: lead moves KEY to TO, with FIELDS (JSON).
move() {
  local fields=${3:-}
  [ -n "$fields" ] || fields='{}'
  web POST "/v1/tickets/$1/transition" "$(jq -nc --arg k "$(ikey move)" --argjson v "$(version "$1")" --arg to "$2" --argjson f "$fields" \
    '{idempotency_key:$k,expected_version:$v,to:$to} + (if $f == {} then {} else {fields:$f} end)')"
  want_status 200 "lead moves $1 to $2"
}

# waits KEY STATE: KEY's waits in STATE (wait.list), as JSON.
waits() {
  web GET "/v1/tickets/$1/waits?state=$2"
  want_status 200 "wait.list $1 $2"
  echo "$body"
}

# items KEY: KEY's open items' texts, as a JSON array.
items() {
  web GET "/v1/tickets/$1/items"
  want_status 200 "item.list $1"
  jq -c '[.items[].text]' <<<"$body"
}

# rows WHO SECTION SOURCE: WHO's needs.get rows of SOURCE in SECTION, in
# PA, with each group opened; prints a JSON array.
rows() {
  local who=$1 section=$2 source=$3 all g
  as "$who" GET "/v1/needs?workspace=PA&section=$section"
  want_status 200 "$who's needs, $section"
  all=$(jq -c --arg s "$source" '[.sections[] | ((.checks // []) + (.rows // []))[] | objects | select(.source == $s)]' <<<"$body")
  for g in $(jq -r '.[] | select((.group // "") != "") | .group' <<<"$all"); do
    as "$who" GET "/v1/needs?workspace=PA&section=$section" "" -G --data-urlencode "group=$g"
    want_status 200 "$who's needs, $section, group $g"
    all=$(jq -c --arg s "$source" --argjson a "$all" '[$a[] | select((.group // "") == "")] + [.sections[] | ((.checks // []) + (.rows // []))[] | objects | select(.source == $s)]' <<<"$body")
  done
  echo "$all"
}

# ---------------------------------------------------------------------------
step=1
# One failing test, as each agent's run printed it.
cat >"$tmp/trace.txt" <<'EOF'
--- FAIL: TestCheckoutTotals (0.02s)
    totals_test.go:41: AssertionError: total 4210 != 3710
        applyGiftCard	checkout/totals.go:88
FAIL
FAIL	shop/checkout	0.311s
EOF
titles=("Checkout total wrong with a gift card" "Gift card total assertion fails in checkout" "TestCheckoutTotals fails: total mismatch"
  "Order total off after applying a gift card" "Gift card checkout sums the wrong total")
burst_body() {
  jq -nc --arg k "demo:burst:$1" --arg t "${titles[$1]}" \
    '{idempotency_key:$k,title:$t,type:"bug",summary:{goal:"The checkout total counts a gift card once."},signals:{tests:["TestCheckoutTotals"]}}'
}
began=$(date +%s)
burst=()
for i in 0 1 2 3 4; do
  (
    r=0
    "$baton" --config-dir "$tmp/box-$((i + 1))" call ticket.create ws=PA --body "$(burst_body "$i")" --error-file "$tmp/trace.txt" --json \
      >"$tmp/burst-$i.json" 2>"$tmp/burst-$i.err" || r=$?
    echo "$r" >"$tmp/burst-$i.rc"
  ) &
  burst+=($!)
done
for p in "${burst[@]}"; do wait "$p"; done
took=$(($(date +%s) - began))
[ "$took" -le 10 ] || fail "the burst took $took s; want within 10 s"
burst_key=""
refused_by=()
for i in 0 1 2 3 4; do
  out=$(cat "$tmp/burst-$i.json")
  if [ "$(cat "$tmp/burst-$i.rc")" = 0 ]; then
    [ -z "$burst_key" ] || fail "$burst_key and $(jq -r '.ticket.key' <<<"$out") were both filed; want one ticket"
    burst_key=$(jq -r '.ticket.key' <<<"$out")
  else
    expect "$out" "impl-$((i + 1))'s create" '.code == "possible_duplicate"'
    refused_by+=("$i")
  fi
done
[ -n "$burst_key" ] && [ "${#refused_by[@]}" = 4 ] || fail "filed '$burst_key', refused ${#refused_by[@]}; want one filed and four refused"
web GET "/v1/tickets/$burst_key?full=true"
want_status 200 "ticket.get $burst_key"
expect "$body" "$burst_key carries the trace's fingerprint, and not the trace" \
  '(.ticket.signals.error.fingerprint | test("^[0-9a-f]{16}$")) and (tostring | contains("4210") | not)'
for i in "${refused_by[@]}"; do
  expect "$(cat "$tmp/burst-$i.json")" "impl-$((i + 1))'s refusal lists $burst_key" '[.candidates[].key] == [$k]' --arg k "$burst_key"
  # The resend reuses the refused command's idempotency key.
  agent "box-$((i + 1))" call ticket.create ws=PA --body "$(burst_body "$i" | jq -c --arg k "$burst_key" '. + {duplicate_of:$k}')" --error-file "$tmp/trace.txt"
  want_rc 0 "impl-$((i + 1)) adds its report to $burst_key"
  expect "$out" "impl-$((i + 1))'s report" '.added_to == $k' --arg k "$burst_key"
done
reports=$(sql "SELECT COUNT(*) FROM event e JOIN workspace w ON w.id = e.workspace_id WHERE w.key = 'PA' AND e.type = 'ticket.report_added'")
[ "$reports" = 4 ] || fail "$reports ticket.report_added events; want four"
agent_refused=4
say "impl-1 to impl-5 hit TestCheckoutTotals within $took s with one trace (--error-file): $burst_key filed, four refused possible_duplicate listing it, and four reports added to it"

# ---------------------------------------------------------------------------
step=2
sig="AssertionError: order total off by one cent | applyDiscounts round.go"
fp=$(sha16 "$sig")
signals=$(jq -nc --arg s "$sig" --arg f "$fp" '{paths:["checkout/totals.go","checkout/round.go"],error:{signature:$s,fingerprint:$f},tests:["TestTwoDiscountCodes"]}')
fixed=$(file PA "Order total off by a cent with two discount codes" "$(jq -nc --argjson s "$signals" '{assignees:["lead"],signals:$s}')")
para=$(jq -nc --arg k "$(ikey paraphrase)" --argjson s "$signals" \
  '{idempotency_key:$k,title:"Two discount codes leave the order total a cent out",type:"bug",
    summary:{goal:"With two discount codes the order total is right to the cent."},signals:$s}')
call box-2 ticket.create ws=PA "$para"
refused possible_duplicate "impl-2's paraphrase of $fixed"
expect "$out" "the refusal lists $fixed" '[.candidates[].key] | index($k) != null' --arg k "$fixed"
listed=$(jq -c '[.candidates[].key]' <<<"$out")
call box-2 ticket.create ws=PA "$(jq -c --argjson l "$listed" '. + {not_duplicate_of:{keys:$l}}' <<<"$para")"
refused possible_duplicate "impl-2's resend naming $listed without because"
expect "$out" "the refusal asks for because" '.detail | test("because")'
because="Two codes round twice in applyDiscounts; the gift card is not involved."
call box-2 ticket.create ws=PA "$(jq -c --argjson l "$listed" --arg b "$because" '. + {not_duplicate_of:{keys:$l,because:$b}}' <<<"$para")"
want_rc 0 "impl-2's resend with because"
distinct=$(jq -r '.ticket.key' <<<"$out")
agent_refused=$((agent_refused + 2))
web GET /v1/workspaces/PA/lint/agent-checks
want_status 200 "agent_check.counts"
expect "$body" "impl-2's agent_check rows" '[.agents[] | select(.agent == "impl-2") | .duplicates] | add >= 2'
fyi=$(rows lead fyi not_duplicate)
expect "$fyi" "lead's FYI" 'length == 1 and (tostring | contains($b))' --arg b "$because"
say "impl-2's paraphrase of $fixed: refused possible_duplicate (agent_check counts it), refused again without because, then filed as $distinct; lead's FYI quotes the because"

# ---------------------------------------------------------------------------
step=3
call box-r ticket.similar ws=PA "$(jq -nc --arg k "$distinct" '{"for":$k}')"
want_rc 0 "rev-1's ticket.similar for $distinct"
expect "$out" "$fixed listed with its whys" '[.rows[] | select(.key == $k and (.why | length) > 0)] | length == 1' --arg k "$fixed"
whys=$(jq -c --arg k "$fixed" '[.rows[] | select(.key == $k)][0].why' <<<"$out")
call box-r similar.dismiss "key=$distinct" "$(jq -nc --arg k "$(ikey dismiss)" --arg o "$fixed" '{idempotency_key:$k,other:$o,reason:"impl-2 said why they differ, and the code agrees."}')"
want_rc 0 "rev-1 dismisses $fixed for $distinct"
dismissed=$(sql "SELECT COUNT(*) FROM event e JOIN workspace w ON w.id = e.workspace_id WHERE w.key = 'PA' AND e.type = 'similar.dismissed'")
[ "$dismissed" = 1 ] || fail "$dismissed similar.dismissed events; want one"
say "rev-1's ticket.similar for $distinct lists $fixed, why $whys; rev-1 dismissed the pair (similar.dismissed)"

# ---------------------------------------------------------------------------
step=4
call box-1 claim.take "key=$burst_key" "$(jq -nc --arg k "$(ikey claim)" '{idempotency_key:$k}')"
want_rc 0 "impl-1 claims $burst_key"
expect "$out" "the claim took $burst_key into in-progress" '.moved_to == "in-progress"'
call box-1 handoff.write "key=$burst_key" "$(jq -nc --arg k "$(ikey handoff)" \
  '{idempotency_key:$k,stopped_at:"The gift card applies once; each line rounds before the discount codes.",
    work:{head:"9C41E7A0",paths:["checkout/totals.go","checkout/round.go"]},release:true}')"
want_rc 0 "impl-1's hand-off of $burst_key"
expect "$out" "the hand-off's related_open lists $fixed" '[.related_open.rows[].key] | index($k) != null' --arg k "$fixed"
call box-1 link.add "key=$fixed" "$(jq -nc --arg k "$(ikey link)" --arg t "$burst_key" \
  '{idempotency_key:$k,kind:"fixed-by",target:$t,reason:"Rounding each line before the discount also fixes the cent on two codes."}')"
want_rc 0 "impl-1 links $fixed fixed-by $burst_key"
# The hand-off's release sent the ticket back to ready, so lead's moves
# start there.
call box-1 ticket.get "key=$burst_key"
want_rc 0 "impl-1 reads $burst_key"
expect "$out" "$burst_key back in ready after the release" '.ticket.state == "ready"'
for to in in-progress in-review awaiting-approval approved done; do
  case "$to" in
    in-review) f='{"head_revision":"9c41e7a0","verification":[{"check":"unit tests","result":"pass","evidence":"run 12"}]}' ;;
    done) f='{"merged_revision":"d4e5f6a7"}' ;;
    *) f='' ;;
  esac
  move "$burst_key" "$to" "$f"
done
check=$(rows lead check fixed_by)
expect "$check" "lead's Check" 'length == 1 and .[0].ticket == $f and .[0].what == ($x + " is done and may have fixed " + $f)' \
  --arg f "$fixed" --arg x "$burst_key"
move "$fixed" wont-fix "$(jq -nc --arg x "$burst_key" '{wont_fix_reason:("Fixed by " + $x)}')"
expect "$(rows lead check fixed_by)" "lead's Check after the close" 'length == 0'
say "impl-1's claim took $burst_key into in-progress and its hand-off on checkout/totals.go released it back to ready: related_open lists $fixed, linked fixed-by; $burst_key done, lead's Check row \"$(jq -r '.[0].what' <<<"$check")\", then cleared by the close"

# ---------------------------------------------------------------------------
step=5
web GET /v1/workspaces/PA/config
want_status 200 "config.get PA"
web PUT /v1/workspaces/PA/config "$(jq -c --arg k "$(ikey config)" \
  '{idempotency_key:$k,expected_version:.config_version,config:(.config | .similar = ((.similar // {}) + {agents_may_merge:true}))}' <<<"$body")"
want_status 200 "lead lets agents merge in PA"
of=$(file PA "Cart total ignores the second discount code")
dup=$(file PA "Second discount code dropped from the cart total")
waiter=$(file PA "Show both discount codes on the receipt")
call box-1 claim.take "key=$dup" "$(jq -nc --arg k "$(ikey claim)" '{idempotency_key:$k}')"
want_rc 0 "impl-1 claims $dup"
for pair in "$dup $of" "$waiter $dup"; do
  read -r from to <<<"$pair"
  web POST "/v1/tickets/$from/waits" "$(jq -nc --arg k "$(ikey wait)" --arg t "$to" '{idempotency_key:$k,kind:"ticket",target:$t}')"
  want_status 201 "$from waits on $to"
done
web POST /v1/workspaces/PA/decisions "$(jq -nc --arg k "$(ikey raise)" --arg d "$dup" \
  '{idempotency_key:$k,kind:"technical",addressee:"pat",question:"With two discount codes, which applies first?",fields:{blocks:[$d]},
    options:[{key:"A",label:"The larger first",explanation:"The larger code, then the smaller.",trade_off:"Matches the terms page"},
      {key:"B",label:"As entered",explanation:"In the order the shopper entered them.",trade_off:"Simpler"}],
    recommendation:{option:"A",reason:"It matches the terms page."}}')"
want_status 201 "lead raises a decision blocking $dup"
decision=$(jq -r '.decision.key' <<<"$body")
item="Both codes apply in the decided order"
web POST "/v1/tickets/$dup/items" "$(jq -nc --arg k "$(ikey item)" --arg t "$item" '{idempotency_key:$k,text:$t}')"
want_status 201 "item.add on $dup"
call box-1 entry.append "key=$dup" "$(jq -nc --arg k "$(ikey question)" \
  '{idempotency_key:$k,type:"question",body:"Which total is right: the cart or the receipt?",fields:{addressee:"rev-1"}}')"
want_rc 0 "impl-1 asks rev-1 on $dup"
question=$(jq -r '.entry.id' <<<"$out")
call box-1 ticket.mark_duplicate "key=$dup" "$(jq -nc --arg k "$(ikey merge)" --argjson v "$(version "$dup")" --arg o "$of" \
  '{idempotency_key:$k,expected_version:$v,of:$o,reason:"The same dropped discount code"}')"
want_rc 0 "impl-1 merges $dup into $of"
expect "$(waits "$dup" cancelled)" "$dup's wait on $of dropped" '[.waits[] | select(.kind == "ticket" and .target == $o)] | length == 1' --arg o "$of"
expect "$(waits "$waiter" open)" "$waiter's wait, now on $of" '[.waits[] | select(.kind == "ticket") | .target] == [$o]' --arg o "$of"
expect "$(waits "$waiter" satisfied)" "$waiter's wait, never satisfied" '.waits | length == 0'
expect "$(waits "$of" open)" "the decision's wait, now on $of" '[.waits[] | select(.kind == "decision")] | length == 1'
expect "$(items "$of")" "the item, now on $of" 'index($t) != null' --arg t "$item"
web GET "/v1/decisions/$decision"
want_status 200 "decision.get $decision"
expect "$body" "$decision, now on $of" '((.decision.blocks // []) + (.decision.about // [])) | index($o) != null' --arg o "$of"
web GET "/v1/tickets/$dup/entries/$question"
want_status 200 "entry.get the question"
expect "$body" "the question, closed" '.entry.state != "open"'
web GET "/v1/tickets/$of/entries?type=note"
want_status 200 "$of's notes"
web GET "/v1/tickets/$of/entries/$(jq -r '.entries[-1].id' <<<"$body")"
want_status 200 "$of's merge note"
expect "$body" "the merge note lists the question and its addressee" '.entry.body | contains($q) and contains("to rev-1")' --arg q "$question"
claims=$(sql "SELECT COUNT(*) FROM claim c JOIN ticket t ON t.id = c.ticket_id AND t.workspace_id = c.workspace_id
  JOIN workspace w ON w.id = t.workspace_id WHERE w.key = 'PA' AND t.number = ${dup#PA-} AND c.state = 'active'")
[ "$claims" = 0 ] || fail "$claims active claims on $dup after the merge; want none"
web POST "/v1/tickets/$dup/transition" "$(jq -nc --arg k "$(ikey unmerge)" --argjson v "$(version "$dup")" \
  '{idempotency_key:$k,expected_version:$v,to:"ready",reason:"Not the same failure after all"}')"
want_status 200 "lead undoes the merge"
expect "$(waits "$waiter" open)" "$waiter's wait, back on $dup" '[.waits[] | select(.kind == "ticket") | .target] == [$d]' --arg d "$dup"
expect "$(waits "$dup" open)" "$dup's own waits, back" \
  '([.waits[] | select(.kind == "ticket" and .target == $o)] | length == 1) and ([.waits[] | select(.kind == "decision")] | length == 1)' --arg o "$of"
expect "$(items "$dup")" "the item, back on $dup" 'index($t) != null' --arg t "$item"
web GET "/v1/tickets/$dup/entries/$question"
want_status 200 "entry.get the question"
expect "$body" "the question, still closed" '.entry.state != "open"'
say "impl-1 merged $dup into $of: its wait on $of dropped; $waiter waits on $of, unsatisfied; the decision wait, the item and $decision on $of; the question closed and in $of's note; the claim ended. lead undid it: the waits and the item are back, the question stays closed"

# ---------------------------------------------------------------------------
step=6
# PB's workflow has no duplicate state, as a workspace's from before the
# find step has.
web POST /v1/workspaces "$(jq -nc --arg k "$(ikey pb)" '{idempotency_key:$k,key:"PB",name:"Project B",admin:"lead"}')"
want_status 201 "lead creates PB"
web GET /v1/workspaces/PB/config
want_status 200 "config.get PB"
web PUT /v1/workspaces/PB/config "$(jq -c --arg k "$(ikey older)" \
  '{idempotency_key:$k,expected_version:.config_version,config:(.config
    | .workflow.states |= map(select(.name != "duplicate"))
    | .workflow.transitions |= map(select(((.from | index("duplicate")) == null) and .to != "duplicate")))}' <<<"$body")"
want_status 200 "PB's workflow without duplicate"
pb_of=$(file PB "Import stops at the first bad row")
pb_dup=$(file PB "Product import halts on one bad row")
pb_merge() {
  web POST "/v1/tickets/$pb_dup/duplicate" "$(jq -nc --arg k "$(ikey merge)" --argjson v "$(version "$pb_dup")" --arg o "$pb_of" \
    '{idempotency_key:$k,expected_version:$v,of:$o,reason:"The same import failure"}')"
}
pb_merge
want_status 422 "the merge in PB"
expect "$body" "duplicate_state_missing and the prepared change" '.code == "duplicate_state_missing" and .fix_call.path == "/v1/workspaces/PB/config"'
fix=$body
web "$(jq -r '.fix_call.method' <<<"$fix")" "$(jq -r '.fix_call.path' <<<"$fix")" "$(jq -c --arg k "$(ikey prepared)" '.fix_call.body + {idempotency_key:$k}' <<<"$fix")"
want_status 200 "lead applies the prepared change"
pb_merge
want_status 200 "the merge in PB, again"
expect "$(version "$pb_dup" >/dev/null; echo "$body")" "$pb_dup" '.ticket.state == "duplicate" and .ticket.duplicate_of == $o' --arg o "$pb_of"
say "lead's merge of $pb_dup into $pb_of: duplicate_state_missing with the prepared change; lead applied it, and the merge went through"

# ---------------------------------------------------------------------------
step=7
web POST /v1/workspaces/PA/tickets "$(jq -nc --arg k "$(ikey arc)" '{idempotency_key:$k,type:"arc",title:"Discount codes"}')"
want_status 201 "lead files an arc"
arc=$(jq -r '.ticket.key' <<<"$body")
web POST "/v1/tickets/$waiter/duplicate" "$(jq -nc --arg k "$(ikey merge)" --argjson v "$(version "$waiter")" --arg o "$arc" \
  '{idempotency_key:$k,expected_version:$v,of:$o,reason:"Part of the arc"}')"
want_status 422 "a merge into the arc $arc"
expect "$body" "merge_kind" '.code == "merge_kind"'
say "a merge of $waiter into the arc $arc: merge_kind"

# ---------------------------------------------------------------------------
step=8
web GET /v1/workspaces/PA/similar/stats
want_status 200 "similar.stats"
stats=$body
expect "$stats" "the agents' counts" \
  '[.weeks[] | select(.creator == "agent")] | (map(.created) | add) == 2 and (map(.refused) | add) == $r and (map(.reports_added) | add) == 4 and (map(.distinct) | add) == 1' \
  --argjson r "$agent_refused"
web GET /v1/workspaces/PA/lint/agent-checks
want_status 200 "agent_check.counts"
dups=$(jq '[.agents[].duplicates] | add' <<<"$body")
expect "$stats" "the refusals' agent_check rows" '([.weeks[] | .refused + .warned] | add) == $n' --argjson n "$dups"
stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "similar.stats: the agents filed 2, added 4 reports, were refused $agent_refused times and filed 1 as distinct; refusals and warnings match agent_check's $dups; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  web GET /v1/workspaces/PA/board
  if [ "$status" = 401 ]; then
    web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
    want_status 200 "lead signs in again"
    csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  fi
  n=0
  while IFS= read -r t; do
    web POST /v1/workspaces/PA/tickets "$(jq -c --arg k "demo:corpus:$n" \
      '{idempotency_key:$k,title:.title,type:.type,summary:{goal:.goal}}
       + ({paths:.paths,tests:.tests} | with_entries(select(.value != null)) | if . == {} then {} else {signals:.} end)' <<<"$t")"
    want_status 201 "the corpus's $(jq -r '.id' <<<"$t")"
    n=$((n + 1))
  done < <(jq -c '.tickets[]' internal/similar/testdata/corpus.json)
  say "the corpus's $n tickets are in PA"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $password_pat"
  echo "Open $url/w/PA for the board. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
