#!/usr/bin/env bash
# The slice 4 demo (slice 4 plan, section 8): evidence and hygiene. An agent
# attaches logs and pictures from the command line, which the lint reads
# first, so a home-directory path on line 3 of a log, of its gzip or in
# UTF-16 is refused with its line, a picture's metadata with its field, and
# a photo's location under its own rule, and nothing is stored; identical
# bytes are stored once; a wrong upload is withdrawn. A status is verified
# by an attachment. A template proposed by an agent is approved on the web,
# and a ticket created from it gets its checklist with what done means. A
# workspace rule, kept confidential, finds old text by its id alone; an
# allow entry under the rule it meets lets a container's path pass. An
# admin redacts a note the scan found, a file, a decision's comment and a
# title, each field whole, and the word is in no table. An agent
# raises a decision with pictures inside each option; the card shows each
# option's strip, and a picture redacted after the raise keeps its place.
# baton audit verify passes at the end.
#
#   demo/slice-4.sh [--engine sqlite|postgres] [--storage disk|s3] [--keep]
#   scripts/with-postgres.sh demo/slice-4.sh --engine postgres
#
# It needs bash, curl, jq, perl and Go, and sqlite3 or psql (with pg_dump)
# for the engine's direct reads. It builds baton, serves a fresh instance
# with --demo on a free loopback port (PA-1 to PA-6 from the seed), and
# drives it as demo/slice-2c.sh does: lead, who completes setup with the
# setup link, and pat, whom lead invites, through curl as a browser would;
# the agents through the baton command line, each host in its own
# configuration directory: impl-1, implementer, on box-a with decide and
# attach; rev-1, reviewer, on box-r; coord-1, coordinator, on box-c with
# propose. Each step checks the facts it claims with jq, and prints one
# line.
#
# --storage s3 runs tools/fakes3's S3-compatible store on another loopback
# port and serves with it: the endpoint joins the outbound client's host
# allow-list, and 127.0.0.0/8 is listed in --outbound-allow-range, since a
# loopback address is refused without its range.
#
# --keep leaves the server running after the checks, prints its URL and
# lead's and pat's passwords (generated for this run), and waits for
# Ctrl-C.
#
# A trap stops the server and every background command, and removes the
# temporary directory, on any exit.

set -euo pipefail
cd "$(dirname "$0")/.."

engine=sqlite
storage=disk
keep=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --engine) engine="${2:-}"; shift 2 || { echo "demo: --engine needs sqlite or postgres" >&2; exit 2; } ;;
    --engine=*) engine="${1#--engine=}"; shift ;;
    --storage) storage="${2:-}"; shift 2 || { echo "demo: --storage needs disk or s3" >&2; exit 2; } ;;
    --storage=*) storage="${1#--storage=}"; shift ;;
    --keep) keep=1; shift ;;
    -h | --help) sed -n '2,42p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine; storage: $storage"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/slice-4.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
case "$storage" in
  disk | s3) ;;
  *) echo "demo: --storage must be disk or s3, not $storage" >&2; exit 2 ;;
esac
for tool in curl jq go perl "$db_tool"; do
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
  if [ "$status" -ne 0 ] && [ -z "$reported" ]; then
    echo "FAIL step $step: a command failed (exit $status)" >&2
  fi
  for p in ${bg_pids[@]+"${bg_pids[@]}"}; do
    kill -TERM "$p" 2>/dev/null || true
    wait "$p" 2>/dev/null || true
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
# pat's, each with its own cookie jar and CSRF token. It sets status and
# body.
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
# directory, run from the agent's working tree, $tmp/work, which holds the
# files it attaches. It sets rc, out (standard output, JSON) and err.
agent() {
  local box=$1
  shift
  rc=0
  mkdir -p "$tmp/$box"
  chmod 700 "$tmp/$box"
  out=$(cd "$tmp/work" && "$baton" --config-dir "$tmp/$box" "$@" --json 2>"$tmp/agent.err") || rc=$?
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

# upload_raw BOX KEY FILE NAME [META]: an upload sent as the server takes
# it, with BOX's session token and a key, past baton attach's own lint, so
# the server's refusal is seen. It sets status and body.
upload_raw() {
  local box=$1 key=$2 file=$3 name=$4 meta=${5-}
  local token
  token=$(jq -r '.session_token' "$tmp/$box/session.json")
  local args=(-sS -o "$tmp/upload.out" -w '%{http_code}' -H "Authorization: Bearer $token" -H "Baton-Client: cli/demo"
    -F "idempotency_key=demo:$(random 12)")
  if [ -n "$meta" ]; then
    args+=(-F "meta=$meta")
  fi
  args+=(-F "file=@$tmp/work/$file;filename=$name;type=application/octet-stream")
  status=$(curl "${args[@]}" "$url/v1/tickets/$key/attachments") || fail "curl upload to $key did not get an answer"
  body=$(cat "$tmp/upload.out")
}

# head_seq: PA's head sequence number.
head_seq() {
  web GET "/v1/workspaces/PA/events?after=0&limit=1"
  want_status 200 "event.read PA"
  jq -r '.head_seq' <<<"$body"
}

for d in cookies-lead cookies-pat; do : >"$tmp/$d"; done
mkdir -p "$tmp/work"
chmod 700 "$tmp/work"

# local_args: the flags every local command takes for this engine and
# store.
local_args=(--data "$tmp/data")
# storage_args: where the attachments' files are, when not in the data
# directory: the server's flags, which baton audit verify takes too.
storage_args=()

# ---------------------------------------------------------------------------
baton="$tmp/baton"
go build -o "$baton" ./cmd/baton || fail "go build failed"
go run ./tools/demofiles --out "$tmp/work" || fail "the demo's files could not be written"
port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
free_port() {
  local p
  for _ in $(seq 1 50); do
    p=$((20000 + RANDOM % 40000))
    # The owner's own servers listen on 8080 and 8765; never those.
    if [ "$p" != 8080 ] && [ "$p" != 8765 ] && ! port_in_use "$p"; then
      echo "$p"
      return
    fi
  done
  fail "no free loopback port"
}
port=$(free_port)
url="http://127.0.0.1:$port"
db_url=""
if [ "$engine" = postgres ]; then
  db_url="$BATON_TEST_PG_URL"
  fresh_db="baton_demo_$(random 10 | tr 'A-Z' 'a-z')"
  psql -q "$BATON_TEST_PG_URL" -c "CREATE DATABASE \"$fresh_db\"" >/dev/null || fail "could not create a database"
  pg_base="${BATON_TEST_PG_URL%%\?*}"
  query=""
  case "$BATON_TEST_PG_URL" in *\?*) query="?${BATON_TEST_PG_URL#*\?}" ;; esac
  db_url="${pg_base%/*}/$fresh_db$query"
  local_args+=(--database-url "$db_url")
fi
serve_args=()
s3_url=""
if [ "$storage" = s3 ]; then
  export BATON_DEMO_S3_ACCESS="AKIDDEMO$(random 12 | tr 'a-z' 'A-Z')"
  export BATON_DEMO_S3_SECRET="$(random 40)"
  go build -o "$tmp/fakes3" ./tools/fakes3/cmd || fail "building the fake S3 failed"
  s3_port=$(free_port)
  "$tmp/fakes3" --listen "127.0.0.1:$s3_port" --bucket baton --access-key-env BATON_DEMO_S3_ACCESS --secret-key-env BATON_DEMO_S3_SECRET \
    >"$tmp/fakes3.out" 2>&1 &
  bg_pids+=($!)
  s3_url="http://127.0.0.1:$s3_port"
  for _ in $(seq 1 100); do
    [ "$(curl -s -o /dev/null -w '%{http_code}' "$s3_url/_keys" 2>/dev/null)" = 200 ] && break
    sleep 0.1
  done
  storage_args=(--storage s3 --storage-endpoint "$s3_url" --storage-bucket baton --storage-path-style
    --storage-access-key-env BATON_DEMO_S3_ACCESS --storage-secret-key-env BATON_DEMO_S3_SECRET --outbound-allow-range 127.0.0.0/8)
  serve_args+=("${storage_args[@]}")
fi

# sql QUERY: one value read directly from the database.
sql() {
  if [ "$engine" = postgres ]; then
    psql -X -A -t -q "$db_url" -c "$1"
  elif [ -n "$server_pid" ]; then
    sqlite3 -readonly "$tmp/data/baton.db" "$1"
  else
    sqlite3 "$tmp/data/baton.db" "$1"
  fi
}

# stored KEY: whether the store holds an object.
stored() {
  if [ "$storage" = s3 ]; then
    curl -s "$s3_url/_keys" | jq -e --arg k "$1" 'index($k) != null' >/dev/null
  else
    [ -f "$tmp/data/blobs/$1" ]
  fi
}

# start_server: baton serve --demo on the port, until /readyz answers 200.
start_server() {
  "$baton" serve "${local_args[@]}" ${serve_args[@]+"${serve_args[@]}"} --listen "127.0.0.1:$port" --public-url "$url" --demo \
    --write-rate 1000000 --request-rate 1000000 >>"$tmp/server.log" 2>&1 &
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

# pat: a second person, invited by lead, a member of PA.
web POST /v1/people '{"idempotency_key":"demo:pat","handle":"pat","display_name":"Pat"}'
want_status 201 "person.create pat"
invite=$(jq -r '.invitation_link' <<<"$body")
pat_password="$(random 24)"
as pat POST /v1/password-links/accept "$(jq -nc --arg p "$pat_password" '{password:$p}')" \
  -H "Authorization: Bearer $(sed -E 's/^[^#]*#//; s/&.*$//' <<<"$invite")"
want_status 200 "pat accepting the invitation"
web POST /v1/workspaces/PA/members '{"idempotency_key":"demo:pat:PA","handle":"pat","access":"member","roles":["developer"]}'
want_status 201 "member.add pat"

# The agents: impl-1 on box-a with decide and attach; rev-1 on box-r;
# coord-1 on box-c with propose.
for spec in "impl-1|Implementer 1|implementer" "rev-1|Reviewer 1|reviewer" "coord-1|Coordinator 1|coordinator"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done
for spec in "impl-1|box-a|implementer|[\"read\",\"write\",\"decide\",\"attach\"]|[\"decide\"]" \
  "rev-1|box-r|reviewer|[\"read\",\"write\"]|[]" "coord-1|box-c|coordinator|[\"read\",\"write\",\"propose\"]|[\"propose\"]"; do
  IFS='|' read -r handle box role scopes confirm <<<"$spec"
  web POST "/v1/agents/$handle/connections" "$(jq -nc --arg b "$box" --argjson s "$scopes" --argjson c "$confirm" \
    '{idempotency_key:("demo:connection:" + $b),host_label:$b,workspaces:["PA"],scopes:$s,responsible:"lead"} + (if $c == [] then {} else {confirm:$c} end)')"
  want_status 201 "connection.add $box"
  agent "$box" enroll --server "$url" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label "$box"
  want_rc 0 "baton enroll on $box"
  agent "$box" session start --role "PA=$role"
  want_rc 0 "$handle's session on $box"
done
web POST /v1/workspaces/PA/tickets '{"idempotency_key":"demo:4:pa7","title":"Checkout flow: the receipt shows the wrong total","type":"bug","summary":{"goal":"The receipt shows the total after the gift card."}}'
want_status 201 "lead creates PA-7"
[ "$(jq -r '.ticket.key' <<<"$body")" = PA-7 ] || fail "the first new ticket is not PA-7: $body"
web POST /v1/workspaces/PA/tickets '{"idempotency_key":"demo:4:pa8","title":"The arcs page layout","summary":{"goal":"Every arc in one list."}}'
want_status 201 "lead creates PA-8"
web POST /v1/workspaces/PA/tickets '{"idempotency_key":"demo:4:pa9","title":"Unrelated: the footer","summary":{"goal":"The footer names the office."}}'
want_status 201 "lead creates PA-9"
ws_id=$(sql "SELECT id FROM workspace WHERE key = 'PA'")
say "baton serve --demo on $engine with the $storage store; lead set up; pat invited; impl-1 (attach), rev-1 and coord-1 (propose) in session; PA-7 to PA-9"

blobs() { sql "SELECT COUNT(*) FROM blob"; }

# ---------------------------------------------------------------------------
step=1
agent box-a attach PA-7 checkout/build.log --meta revision=9c41e7a
want_rc 0 "baton attach PA-7 checkout/build.log"
log_id=$(jq -r '.attachment.id' <<<"$out")
web GET "/v1/tickets/PA-7/attachments/$log_id"
want_status 200 "attachment.get $log_id"
expect "$body" "linted, its revision kept, by impl-1" '.attachment.linted and .attachment.meta.revision == "9c41e7a" and .attachment.filename == "build.log" and .attachment.uploaded.by.handle == "impl-1"'
say "baton attach PA-7 checkout/build.log --meta revision=9c41e7a: 201, linted ($log_id)"

# ---------------------------------------------------------------------------
step=2
before=$(blobs)
agent box-a attach PA-7 home.log
want_rc 5 "baton attach of a log holding a home path"
grep -q 'home.log:3:' <<<"$err" || fail "baton attach names no line 3: $err"
for f in "home.log|home.log" "home.log.gz|home.log.gz" "home-utf16.log|home-utf16.log"; do
  IFS='|' read -r file name <<<"$f"
  upload_raw box-a PA-7 "$file" "$name"
  want_status 422 "the server's lint of $name"
  expect "$body" "$name: line 3, home-path" '.code == "redaction_lint" and .matches[0].line == 3 and .matches[0].rule == "home-path"'
done
[ "$(blobs)" = "$before" ] || fail "a refused upload stored a blob"
say "a log with a home path on line 3, gzipped, in UTF-16: 422 at line 3 under home-path each; baton attach refused it before sending; blobs unchanged"

# ---------------------------------------------------------------------------
step=3
agent box-a attach PA-7 receipt-before.png
want_rc 0 "the before receipt"
before_id=$(jq -r '.attachment.id' <<<"$out")
agent box-a attach PA-7 receipt-after.png
want_rc 0 "the after receipt"
after_id=$(jq -r '.attachment.id' <<<"$out")
expect "$out" "the after receipt's thumbnail on its way" '.attachment.state == "pending" and (.attachment.deduplicated | not)'
call box-a entry.append key=PA-7 "$(jq -nc --arg b "$before_id" --arg a "$after_id" '{idempotency_key:"PA-7:4:receipts",type:"note",
  body:("Before: ![before](attachment:" + $b + ")\n\nAfter: ![after](attachment:" + $a + ")")}')"
want_rc 0 "a note embedding both receipts"
note_id=$(jq -r '.entry.id' <<<"$out")
agent box-a attach PA-7 receipt-copy.png
want_rc 0 "the after receipt's bytes again"
expect "$out" "the same bytes reused" '.attachment.deduplicated'
upload_raw box-a PA-7 chunk.png chunk.png
want_status 422 "a picture's text chunk"
expect "$body" "the metadata fix" '.code == "redaction_lint" and (.matches[0].field | contains("metadata")) and (.fix | test("metadata"))'
upload_raw box-a PA-7 located.jpg located.jpg
want_status 422 "a photo recording where it was taken"
expect "$body" "image-location" '.matches[0].rule == "image-location" and (.fix | test("location"))'
agent box-a attach PA-7 wrong.log
want_rc 0 "a wrong log"
wrong_id=$(jq -r '.attachment.id' <<<"$out")
agent box-a attach withdraw PA-7 "$wrong_id"
want_rc 0 "withdrawing the wrong log"
expect "$out" "withdrawn" '.attachment.state == "withdrawn"'
web GET "/v1/tickets/PA-7/attachments/$wrong_id/content"
want_status 410 "the withdrawn log's content"
ready=""
for _ in $(seq 1 100); do
  web GET "/v1/tickets/PA-7/attachments/$after_id"
  if [ "$(jq -r '.attachment.state' <<<"$body")" = ready ]; then
    ready=1
    break
  fi
  sleep 0.1
done
[ -n "$ready" ] || fail "the after receipt's thumbnails were not made within 10 s"
web GET "/v1/tickets/PA-7/attachments/$after_id/thumbnail?size=800"
want_status 200 "the after receipt's 800-pixel thumbnail"
say "receipts attached, their thumbnails made; a note embedding both ($note_id); the copy deduplicated; a text chunk: the metadata fix; a located photo: image-location; a wrong log withdrawn, 410"

# ---------------------------------------------------------------------------
step=4
sv=$(web GET /v1/tickets/PA-7/summary && jq -r '.summary.version' <<<"$body")
call box-a summary.update key=PA-7 "$(jq -nc --argjson v "$sv" --arg a "$after_id" '{idempotency_key:"PA-7:4:verified",expected_version:$v,
  status:"The receipt shows the total after the gift card.",status_confidence:"verified",status_evidence:[{attachment:$a}]}')"
want_rc 0 "a verified status citing the after receipt"
sv=$(web GET /v1/tickets/PA-7/summary && jq -r '.summary.version' <<<"$body")
call box-a summary.update key=PA-7 "$(jq -nc --argjson v "$sv" '{idempotency_key:"PA-7:4:verified-bare",expected_version:$v,
  status:"Verified again, citing nothing.",status_confidence:"verified",status_evidence:[]}')"
want_rc 2 "a verified status citing nothing"
expect "$out" "evidence_required" '.code == "evidence_required"'
say "a verified status citing the after receipt: 200; citing nothing: evidence_required"

# ---------------------------------------------------------------------------
step=5
web GET /v1/workspaces/PA/templates/bug-report
want_status 200 "template.get bug-report"
v2=$(jq -c '{target_kind:"ticket",target:"bug",fields:(.template.fields | map(if .name == "environment" then .required = true else . end)),
  sections:.template.sections,activate:true}' <<<"$body")
call box-c template.propose ws=PA key=bug-report "$(jq -c '. + {idempotency_key:"PA:4:bug-report",reason:"Every bug names where it happens."}' <<<"$v2")"
want_rc 0 "coord-1 proposes the bug report's next version"
proposal=$(jq -r '.proposal.key' <<<"$out")
call box-c template.edit ws=PA key=bug-report "$v2"
want_rc 2 "coord-1 editing the template itself"
expect "$out" "human_only" '.code == "human_only"'
web POST /v1/workspaces/PA/templates/bug-report "$(jq -c --arg p "$proposal" '. + {proposal:$p}' <<<"$v2")"
want_status 200 "lead approves $proposal"
version=$(jq -r '.template.version' <<<"$body")
call box-a ticket.create ws=PA '{"idempotency_key":"PA:4:from-template-bare","title":"Totals wrong with two codes","template":"bug-report","summary":{"notes":"## Steps to reproduce\n1. Add two codes."}}'
want_rc 2 "a create without the environment"
expect "$out" "required_fields_missing" '.code == "required_fields_missing" and (tostring | contains("environment"))'
call box-a ticket.create ws=PA '{"idempotency_key":"PA:4:from-template","title":"Totals wrong with two codes","template":"bug-report","fields":{"environment":"checkout, staging"},"summary":{"notes":"## Steps to reproduce\n1. Add two codes.\n2. Pay."}}'
want_rc 0 "impl-1 creates from the template"
bug=$(jq -r '.ticket.key' <<<"$out")
web GET "/v1/tickets/$bug/items"
want_status 200 "item.list $bug"
expect "$body" "its checklist's items with what done means" '(.items | length) >= 2 and all(.items[]; (.done_when // "") != "")'
say "$proposal: coord-1's proposal of bug report version $version; template.edit by coord-1: human_only; lead approves; $bug from it with its items and their done_when; without environment: required_fields_missing"

# ---------------------------------------------------------------------------
step=6
host="build-17.example.org"
call box-a entry.append key=PA-7 "$(jq -nc --arg h "$host" '{idempotency_key:"PA-7:4:host",type:"note",body:("The build ran on " + $h + " and failed once.")}')"
want_rc 0 "impl-1 notes the build host"
host_note=$(jq -r '.entry.id' <<<"$out")
web POST /v1/workspaces/PA/lint/rules "$(jq -nc --arg h "$host" '{idempotency_key:"PA:4:rule",rule:"build-host",kind:"literal",pattern:$h,confidential:true,reason:"Build hosts stay out of tickets."}')"
want_status 201 "lead adds a confidential rule"
call box-a lint.scan ws=PA scope=rows
want_rc 0 "impl-1 scans"
expect "$out" "a hit by rule id only" '[.hits[] | select(.rule == "build-host")] | length >= 1 and (tostring | contains("build-17") | not)'
hit=$(jq -c '[.hits[] | select(.rule == "build-host")][0]' <<<"$out")
call box-a entry.append key=PA-7 "$(jq -nc --arg h "$host" '{idempotency_key:"PA-7:4:host-again",type:"note",body:("Again on " + $h + ".")}')"
want_rc 5 "impl-1 writing the host again"
expect "$out" "422 citing the rule's id, not its pattern" '.code == "redaction_lint" and .matches[0].rule == "build-host" and (tostring | contains("build-17") | not)'
say "a note naming the build host ($host_note); lead's confidential rule; impl-1's scan: a hit by rule id only; writing it again: 422 citing build-host"

# ---------------------------------------------------------------------------
step=7
# An allow entry lets its pattern pass one rule: the container's home is a
# home path, whose one match covers its account name too.
container='{"idempotency_key":"PA-7:4:container","type":"note","body":"The service reads /home/app/config.yml at start."}'
call box-a entry.append key=PA-7 "$container"
want_rc 5 "impl-1 writes the container's path before it is allowed"
expect "$out" "one home-path match, its fix naming the account name" '[.matches[].rule] == ["home-path"] and (.matches[0].fix | contains("$HOME"))'
web POST /v1/workspaces/PA/lint/allow '{"idempotency_key":"PA:4:allow:home-path","rule":"home-path","kind":"literal","pattern":"/home/app/",
  "reason":"The container home is the same on every host."}'
want_status 201 "lead allow-lists the container's path under home-path"
call box-a entry.append key=PA-7 "$container"
want_rc 0 "impl-1 writes the container's path"
[ "$(sql "SELECT COUNT(*) FROM event WHERE type = 'lint_allow.added'")" = 1 ] || fail "lint_allow.added was not recorded"
say "the container's path: 422 under home-path alone; allow-listed under it; impl-1 writes it: 201; lint_allow.added recorded"

# ---------------------------------------------------------------------------
step=8
after_sha=$(sql "SELECT blob_sha256 FROM attachment WHERE id = '$after_id'")
targets=$(jq -nc --argjson h "$hit" --arg a "$after_id" '[{object:$h.object,id:$h.id,field:$h.field},
  {object:"attachment",id:$a,field:"content"}]')
web POST /v1/workspaces/PA/redactions/plan "$(jq -nc --argjson t "$targets" '{targets:$t}')"
want_status 200 "redaction.plan"
as_of=$(jq -r '.as_of_seq' <<<"$body")
web POST /v1/workspaces/PA/redactions "$(jq -nc --argjson t "$targets" --argjson s "$as_of" '{idempotency_key:"PA:4:redact-1",targets:$t,reason:"Internal host and a receipt with card details.",as_of_seq:$s}')"
want_status 201 "redaction.apply"
marker=$(jq -r '.redaction.marker' <<<"$body")
web GET "/v1/tickets/PA-7/entries/$host_note"
expect "$body" "the note's body the marker" '.entry.body | startswith("redacted by lead") and (contains("build-17") | not)'
web GET "/v1/tickets/PA-7/attachments/$after_id/content"
want_status 410 "the redacted receipt's content"
agent box-a attach PA-7 receipt-after.png --key "PA-7:4:again"
want_rc 2 "the redacted receipt's bytes uploaded again"
expect "$out" "content_redacted" '.code == "content_redacted"'
gone=""
for _ in $(seq 1 100); do
  if ! stored "$ws_id/$after_sha"; then
    gone=1
    break
  fi
  sleep 0.1
done
[ -n "$gone" ] || fail "the redacted receipt's bytes are still stored"
web GET "/v1/tickets/PA-7/attachments?state=redacted"
expect "$body" "its name the marker" '[.attachments[] | select(.id == $a) | .filename | startswith("redacted by lead")] == [true]' --arg a "$after_id"
web GET "/v1/tickets/PA-7/entries/$note_id"
expect "$body" "the note citing it unchanged, its reference redacted" '(.entry.body | contains("attachment:" + $a)) and any(.entry.refs[]; .id == $a and .state == "redacted")' --arg a "$after_id"
say "lead redacts the host's note and the after receipt: $marker; 410; content_redacted; its bytes gone; its name the marker; the note citing it unchanged"

# ---------------------------------------------------------------------------
step=9
call box-a decision.raise ws=PA '{"idempotency_key":"PA:4:comment","kind":"technical","question":"Round before or after the gift card?","options":[{"key":"A","label":"Before","trade_off":"Matches the terms"},{"key":"B","label":"After","trade_off":"Simpler"}],"recommendation":{"option":"A","reason":"Terms."},"addressee":"lead","fields":{"about":["PA-7"]}}'
want_rc 0 "a decision about PA-7"
dc=$(jq -r '.decision.key' <<<"$out")
web GET "/v1/decisions/$dc"
web POST "/v1/decisions/$dc/answers" "$(jq -nc --argjson v "$(jq -r '.decision.version' <<<"$body")" '{expected_version:$v,kind:"option",option:"A",comment:"A, as the zephyrine terms say."}')"
want_status 201 "lead answers $dc with a comment"
answer_id=$(sql "SELECT id FROM decision_answer WHERE decision_id = (SELECT id FROM decision WHERE workspace_id = $ws_id AND number = ${dc##*-D})")
pa7_id=$(sql "SELECT id FROM ticket WHERE workspace_id = $ws_id AND number = 7")
targets=$(jq -nc --arg a "$answer_id" --arg t "$pa7_id" '[{object:"decision_answer",id:$a,field:"comment"},{object:"ticket",id:$t,field:"title"}]')
web POST /v1/workspaces/PA/redactions/plan "$(jq -nc --argjson t "$targets" '{targets:$t}')"
want_status 200 "redaction.plan"
as_of=$(jq -r '.as_of_seq' <<<"$body")
web POST /v1/workspaces/PA/redactions "$(jq -nc --argjson t "$targets" --argjson s "$as_of" '{idempotency_key:"PA:4:redact-2",targets:$t,reason:"A code name and a customer.",as_of_seq:$s}')"
want_status 201 "redaction.apply"
web GET /v1/tickets/PA-7
expect "$body" "the title's marker" '.ticket.title | startswith("redacted by lead")'
if [ "$engine" = postgres ]; then
  # The answer table's keys are circular, which pg_dump warns of for a
  # data-only dump; the warning goes to a file, and a failure stops here.
  dump=$(pg_dump --data-only "$db_url" 2>"$tmp/dump.err") || fail "pg_dump: $(cat "$tmp/dump.err")"
else
  dump=$(sqlite3 -readonly "$tmp/data/baton.db" .dump) || fail "sqlite3 .dump failed"
fi
[ -n "$dump" ] || fail "the dump is empty"
if grep -q zephyrine <<<"$dump"; then
  fail "the redacted word is still in a table"
fi
say "lead redacts $dc's comment and PA-7's title: the word in no table; the title's marker"

# ---------------------------------------------------------------------------
step=10
# shot NAME: attach NAME.png to PA-8 and print its id.
shot() {
  agent box-a attach PA-8 "$1.png"
  want_rc 0 "attaching $1.png to PA-8"
  jq -r '.attachment.id' <<<"$out"
}
shot_ad=$(shot a-desktop)
shot_ap=$(shot a-phone)
shot_bd=$(shot b-desktop)
shot_bp=$(shot b-phone)
shot_look=$(shot look)
agent box-a attach PA-9 elsewhere.png
want_rc 0 "attaching a picture to PA-9"
elsewhere=$(jq -r '.attachment.id' <<<"$out")
raise() {
  jq -nc --arg ad "$shot_ad" --arg ap "$shot_ap" --arg bd "$1" --arg bp "$shot_bp" --arg l "$shot_look" \
    --arg k "$2" '{idempotency_key:$k,kind:"technical",question:"Which layout does the arcs page use?",
  options:[{key:"A",label:"One page",explanation:"Every arc in one list, Now first.",trade_off:"Long on a phone",
      images:[{image:("attachment:" + $ad),caption:"On a desktop",alt:"The arcs page as one list."},{image:("attachment:" + $ap),caption:"On a phone"}]},
    {key:"B",label:"Steps",explanation:"One step per screen.",trade_off:"More taps",
      images:[{image:("attachment:" + $bd),caption:"On a desktop"},{image:("attachment:" + $bp),caption:"On a phone"}]}],
  recommendation:{option:"A",reason:"Matches the mock-up."},addressee:"lead",
  fields:{about:["PA-8"],looks:[{url:"https://previews.example.org/arcs.html",label:"Arcs page (mock-up)",kind:"design",image:("attachment:" + $l)}]}}'
}
call box-a decision.raise ws=PA "$(raise "$elsewhere" PA:4:pictures-elsewhere)"
want_rc 0 "a picture from PA-9"
expect "$out" "PA-9 joins about, with pictures_linked naming it" '.warnings[0].code == "pictures_linked" and (.warnings[0].detail | contains("PA-9"))'
call box-a decision.raise ws=PA "$(raise "$shot_bd" PA:4:pictures)"
want_rc 0 "impl-1 raises a decision with pictures"
dp=$(jq -r '.decision.key' <<<"$out")
web GET "/v1/decisions/$dp?view=card"
want_status 200 "lead reads $dp's card"
expect "$body" "each option's strip, in order, no alt text" '[.decision.options[] | [.images[].caption]] == [["On a desktop","On a phone"],["On a desktop","On a phone"]]
  and ([.decision.options[].images[] | has("alt")] | any | not)'
[ "${#body}" -le 8192 ] || fail "the card is ${#body} bytes"
web GET "/v1/decisions/$dp"
expect "$body" "the look's picture" '.decision.looks[0].image == ("attachment:" + $l)' --arg l "$shot_look"
targets=$(jq -nc --arg a "$shot_bp" '[{object:"attachment",id:$a,field:"content"}]')
web POST /v1/workspaces/PA/redactions/plan "$(jq -nc --argjson t "$targets" '{targets:$t}')"
as_of=$(jq -r '.as_of_seq' <<<"$body")
web POST /v1/workspaces/PA/redactions "$(jq -nc --argjson t "$targets" --argjson s "$as_of" '{idempotency_key:"PA:4:redact-3",targets:$t,reason:"Shows a customer.",as_of_seq:$s}')"
want_status 201 "lead redacts one picture"
web GET "/v1/decisions/$dp?view=card"
expect "$body" "the picture redacted in place, the strip unshifted" '[.decision.options[1].images[] | .image] == [("attachment:" + $bd), ("attachment:" + $bp)]
  and any(.decision.refs[]; .id == $bp and .state == "redacted")' --arg bd "$shot_bd" --arg bp "$shot_bp"
web GET "/v1/tickets/PA-8/attachments/$shot_bp/content"
want_status 410 "the redacted picture's content"
say "four screenshots and a look's picture on PA-8; a picture from PA-9 links PA-9 into about; $dp raised; the card shows each strip without alt text; a picture redacted in place, 410 on its content"

# ---------------------------------------------------------------------------
step=11
stop_server
"$baton" audit verify "${local_args[@]}" ${storage_args[@]+"${storage_args[@]}"} --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  echo
  echo "The server is still running on $engine with the $storage store:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $pat_password"
  echo "Press Ctrl-C to stop it."
  wait "$server_pid"
fi
