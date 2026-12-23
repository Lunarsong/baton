#!/usr/bin/env bash
# The design documents demo (design-docs plan, appendix A4), end to end in
# eight steps: plan-1 brings the design of an arc in with a picture and is
# its agent, and the arc's Design row lists it; pat comments on section 3
# naming @plan-1, who hears it in its FYI and its digest, marks it read
# with fyi.read and replies, and pat resolves the thread; review-1
# answered a decision the section names and lead answers it again, so
# section 3 needs updating and plan-1, holding no claim, hears it in its
# notices, its digest and doc.stale; plan-1 proposes the fix, and its own
# approval is refused from its first session and from a second started
# with --name; review-1 approves it, from its session; lead restores
# version 1 and no version is removed; write-2 imports a file with its
# nine commits, and a file whose history names a local path is refused by
# the lint at its commit and line; reader may not comment, plan-1 may not
# claim the document, and baton audit verify passes.
#
#   demo/docs.sh [--engine sqlite|postgres] [--keep]
#   scripts/with-postgres.sh demo/docs.sh --engine postgres
#
# It needs bash, curl, jq, perl, git and Go, and sqlite3 or psql. It
# builds baton, serves a fresh instance with --demo on a free loopback
# port, and drives it as demo/arcs.sh does: lead, who completes setup with
# the setup link, pat, a member, and reader, a viewer, each through curl
# as a browser would; the agents through the baton command line, each on
# a connection of its own in its own configuration directory: plan-1
# (planner) on box-p, review-1 (reviewer, with decide and arcs_approve) on
# box-r and write-2 (implementer) on box-w. Each step checks the facts it
# claims with jq, and prints one line. Keys and version numbers are read
# from the server's replies, never assumed.
#
# --engine postgres reads BATON_TEST_PG_URL, the one variable
# scripts/with-postgres.sh exports, and fails at once without it.
#
# --keep then starts the server again and leaves a proposal waiting and a
# section that needs updating, prints the URL and the people's passwords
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
    -h | --help) sed -n '2,39p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "demo: unknown argument $1" >&2; exit 2 ;;
  esac
done
echo "engine: $engine"
case "$engine" in
  sqlite) db_tool=sqlite3 ;;
  postgres)
    db_tool=psql
    if [ -z "${BATON_TEST_PG_URL:-}" ]; then
      echo "demo: --engine postgres needs BATON_TEST_PG_URL; run it as scripts/with-postgres.sh demo/docs.sh --engine postgres" >&2
      exit 2
    fi
    ;;
  *) echo "demo: --engine must be sqlite or postgres, not $engine" >&2; exit 2 ;;
esac
for tool in curl jq go perl git "$db_tool"; do
  command -v "$tool" >/dev/null || { echo "demo: $tool is not installed" >&2; exit 2; }
done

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

# as WHO METHOD PATH [BODY] [CURL ARGS...]: a person's browser, lead's,
# pat's or reader's, each with its own cookie jar and CSRF token
# (csrf_lead, csrf_pat, csrf_reader). It sets status and body. Every
# request goes to the public URL with it as Origin.
csrf_lead=""
csrf_pat=""
csrf_reader=""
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
# when the last argument starts with "{". BOX may be BOX@NAME: the session
# started there with --name NAME.
call() {
  local box=$1 op=$2
  shift 2
  local params=() b="" named=()
  case "$box" in
    *@*) named=(--session "${box#*@}"); box=${box%@*} ;;
  esac
  for a in "$@"; do
    case "$a" in
      '{'*) b=$a ;;
      *) params+=("$a") ;;
    esac
  done
  if [ -n "$b" ]; then
    agent "$box" ${named[@]+"${named[@]}"} call "$op" ${params[@]+"${params[@]}"} --body "$b"
  else
    agent "$box" ${named[@]+"${named[@]}"} call "$op" ${params[@]+"${params[@]}"}
  fi
}

for d in cookies-lead cookies-pat cookies-reader; do : >"$tmp/$d"; done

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
# accepts and signs in; prints the password.
person() {
  web POST /v1/people "$(jq -nc --arg h "$1" --arg n "$2" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "person.create $1"
  local invite pw
  invite=$(jq -r '.invitation_link' <<<"$body")
  pw="$(random 24)"
  as "$1" POST /v1/password-links/accept "$(jq -nc --arg p "$pw" '{password:$p}')" \
    -H "Authorization: Bearer $(sed -E 's/^[^#]*#//; s/&.*$//' <<<"$invite")"
  want_status 200 "$1 accepting the invitation"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$1" --arg a "$3" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:$a,roles:(if $a == "viewer" then [] else ["developer"] end)}')"
  want_status 201 "member.add $1"
  as "$1" POST /v1/auth/login "$(jq -nc --arg h "$1" --arg p "$pw" '{handle:$h,password:$p}')"
  want_status 200 "$1 signs in"
  printf -v "csrf_$1" '%s' "$(jq -r '.csrf_token' <<<"$body")"
  printf -v "password_$1" '%s' "$pw"
}
person pat Pat member
person reader Reader viewer

# The agents, each an agent member of PA with its role.
for spec in "plan-1|Planner 1|planner" "review-1|Reviewer 1|reviewer" "write-2|Writer 2|implementer"; do
  IFS='|' read -r handle name role <<<"$spec"
  web POST /v1/agents "$(jq -nc --arg h "$handle" --arg n "$name" '{idempotency_key:("demo:" + $h),handle:$h,display_name:$n}')"
  want_status 201 "agent.create $handle"
  web POST /v1/workspaces/PA/members "$(jq -nc --arg h "$handle" --arg r "$role" '{idempotency_key:("demo:" + $h + ":PA"),handle:$h,access:"agent",roles:[$r]}')"
  want_status 201 "member.add $handle"
done

# connect BOX HANDLE ROLE SCOPES: a connection for HANDLE on BOX with
# SCOPES (JSON), confirming each power among them, enrolled from BOX, and
# a session in PA as ROLE, whose id it keeps in sid_BOX (box-p: sid_p).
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
  printf -v "sid_${1#box-}" '%s' "$(jq -r '.session.id' <<<"$out")"
}
connect box-p plan-1 planner '["read","write","attach"]'
connect box-r review-1 reviewer '["read","write","decide","arcs_approve"]'
connect box-w write-2 implementer '["read","write"]'

# ikey WHAT: a fresh idempotency key.
ikey() { echo "demo:$1:$(random 12)"; }

# dversion KEY: a decision's version, as lead reads it.
dversion() {
  web GET "/v1/decisions/$1"
  want_status 200 "decision.get $1"
  jq -r '.decision.version' <<<"$body"
}

# raise QUESTION A B: plan-1 raises a technical decision for the
# reviewers, with options A and B, recommending A; review-1 answers A.
# Prints its key.
raise() {
  call box-p decision.raise ws=PA "$(jq -nc --arg k "$(ikey raise)" --arg q "$1" --arg a "$2" --arg b "$3" \
    '{idempotency_key:$k,kind:"technical",addressee:"role:reviewer",question:$q,
      options:[{key:"A",label:$a,explanation:($a + "."),trade_off:"Takes a day"},{key:"B",label:$b,explanation:($b + "."),trade_off:"Takes a week"}],
      recommendation:{option:"A",reason:"It is the smaller change."}}')"
  want_rc 0 "plan-1 raises: $1"
  local key
  key=$(jq -r '.decision.key' <<<"$out")
  call box-r decision.answer "key=$key" "$(jq -nc --arg k "$(ikey answer)" --argjson v "$(dversion "$key")" \
    '{idempotency_key:$k,expected_version:$v,kind:"option",option:"A"}')"
  want_rc 0 "review-1 answers $key"
  echo "$key"
}

# again KEY OPTION TEXT: lead answers KEY again, overriding the answer.
again() {
  web POST "/v1/decisions/$1/answers" "$(jq -nc --arg k "$(ikey again)" --argjson v "$(dversion "$1")" --arg o "$2" --arg t "$3" \
    '{idempotency_key:$k,expected_version:$v,kind:"override",option:$o,text:$t}')"
  want_status 201 "lead answers $1 again"
}

# history DOC: the document's versions, newest first, as lead reads them.
history() {
  web GET "/v1/workspaces/PA/docs/$1/versions"
  want_status 200 "doc.history $1"
}

# commit DIR MESSAGE: a commit of everything in DIR, by write-2.
commit() {
  git -C "$1" add -A
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=write-2 GIT_AUTHOR_EMAIL=dev \
    GIT_COMMITTER_NAME=write-2 GIT_COMMITTER_EMAIL=dev git -C "$1" commit -q -m "$2"
}

# design RECEIPT [PICTURE]: the design's text; section 2 names d8 and
# shows the picture, section 3 names d7 and says how the receipt goes.
design() {
  printf '# Guest checkout: the design\n\nOrders without an account.\n\n## Flow\n\nPay as a guest. As %s says, a guest is offered an account after paying.\n\n![The receipt page](%s)\n\n## Receipt\n\nAs %s says, %s\n' \
    "$d8" "$2" "$d7" "$1"
}

# The arc the design is about, and the two decisions it names, each
# answered by review-1 first.
web POST /v1/workspaces/PA/tickets "$(jq -nc --arg k "$(ikey arc)" '{idempotency_key:$k,type:"arc",title:"Guest checkout"}')"
want_status 201 "lead files the arc"
arc=$(jq -r '.ticket.key' <<<"$body")
d7=$(raise "Which receipt does a guest get?" "Email" "Page")
d8=$(raise "Is a guest offered an account?" "After paying" "Never")
say "lead filed $arc; plan-1 raised $d7 and $d8, and review-1 answered each"

# ---------------------------------------------------------------------------
step=1
mkdir -p "$tmp/design"
git -C "$tmp/design" init -q
perl -MMIME::Base64 -e 'print decode_base64("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")' >"$tmp/design/receipt.png"
design "the receipt is sent by email." receipt.png >"$tmp/design/design.md"
commit "$tmp/design" "The design"
agent box-p doc import "$tmp/design/design.md" --workspace PA --about "$arc" --key "$(ikey import)"
want_rc 0 "plan-1 brings the design in"
doc=$(jq -r '.doc' <<<"$out")
expect "$out" "the import's acknowledgement" '.version == 1'
web GET "/v1/workspaces/PA/docs/$doc"
want_status 200 "doc.read $doc"
expect "$body" "$doc's head" '.version == 1 and .agent == "plan-1"'
history "$doc"
expect "$body" "$doc's history" '[.versions[] | {number, by}] == [{number: 1, by: "plan-1"}]'
web GET "/v1/tickets/$doc/attachments"
want_status 200 "attachment.list $doc"
expect "$body" "the picture" '.attachments | length == 1'
picture=$(jq -r '.attachments[0].id' <<<"$body")
web GET "/v1/workspaces/PA/docs/$doc?section=h2&version=1"
want_status 200 "doc.read $doc section 2"
expect "$body" "section 2 shows the picture" '.text | contains("(attachment:" + $p + ")")' --arg p "$picture"
web GET "/v1/workspaces/PA/docs?arc=$arc"
want_status 200 "doc.list arc=$arc"
expect "$body" "$arc's Design row" '[.docs[] | {key, author}] == [{key: $d, author: "plan-1"}]' --arg d "$doc"
say "plan-1 brought $doc in, version 1 with its picture; plan-1 is its agent; $arc's Design row lists it"

# ---------------------------------------------------------------------------
step=2
as pat POST "/v1/workspaces/PA/docs/$doc/comments" '{"section":"h3","body":"@plan-1, does a guest keep the receipt?"}'
want_status 201 "pat comments on section 3"
said=$(jq -r '.id' <<<"$body")
call box-p needs.get section=fyi
want_rc 0 "plan-1's FYI"
expect "$out" "plan-1's FYI row" '[.sections[0].checks[] | {source, entry_type, ticket, object, section, actor, read, link}]
  == [{source: "mention", entry_type: "doc_comment", ticket: $d, object: $c, section: "h3", actor: "pat", read: "doc.read",
       link: ("/w/PA/docs/" + $d + "#comment-" + $c)}]' --arg d "$doc" --arg c "$said"
head=$(jq -r '.heads.PA' <<<"$out")
call box-p digest.get
want_rc 0 "plan-1's digest"
expect "$out" "plan-1's digest's mentions" '.mentions.count == 1 and .mentions.rows[0].comment == $c and .mentions.rows[0].section == "h3"' --arg c "$said"
call box-p fyi.read ws=PA "$(jq -nc --argjson s "$head" '{seq:$s}')"
want_rc 0 "plan-1 marks its FYI read"
expect "$out" "fyi.read's answer" '.moved == true and .seq == $s' --argjson s "$head"
call box-p needs.get section=fyi
expect "$out" "plan-1's FYI once read" '(.sections[0].checks // []) | length == 0'
call box-p digest.get
expect "$out" "plan-1's digest once read" '.mentions.count == 0'
call box-p doc.comment ws=PA "doc=$doc" "$(jq -nc --arg c "$said" '{section:"h3",reply_to:$c,body:"Yes: the email holds it, with a link to the order."}')"
want_rc 0 "plan-1 replies"
as pat POST "/v1/workspaces/PA/docs/$doc/comments/$said/resolve" '{}'
want_status 200 "pat resolves the thread"
web GET "/v1/workspaces/PA/docs/$doc/comments?state=resolved"
want_status 200 "All comments, resolved"
expect "$body" "the resolved thread" '[.threads[] | {id, section, by, resolved_by, replies: [.replies[].by]}]
  == [{id: $c, section: "h3", by: "pat", resolved_by: "pat", replies: ["plan-1"]}]' --arg c "$said"
say "pat's comment $said reached plan-1's FYI and digest; fyi.read cleared both; plan-1 replied and pat resolved the thread"

# ---------------------------------------------------------------------------
step=3
call box-p doc.stale ws=PA
want_rc 0 "plan-1's doc.stale"
expect "$out" "nothing to update yet" '(.sections // []) | length == 0'
again "$d7" B "A link in the receipt email."
web GET "/v1/workspaces/PA/docs/$doc?section=h3&version=1"
want_status 200 "doc.read $doc section 3"
expect "$body" "section 3 needs updating" '.needs_updating | (.changed | length == 1) and .changed[0].name == $k
  and .changed[0].change == "answered_again" and .changed[0].by == "lead" and .asked == "plan-1"' --arg k "$d7"
line="docs: Baton asks you to update 1 section in PA (doc.stale)"
call box-p doc.stale ws=PA
expect "$out" "plan-1's doc.stale" '[.sections[] | .doc + "/" + .section] == [$d + "/h3"]' --arg d "$doc"
call box-p doc.list ws=PA
want_rc 0 "plan-1's next call"
expect "$out" "plan-1's notice, on its next reply" '.notices | index($l) != null' --arg l "$line"
call box-p digest.get
expect "$out" "plan-1's digest's docs line" '.docs == $l' --arg l "$line"
held=$(sql "SELECT COUNT(*) FROM claim c JOIN actor a ON a.id = c.actor_id WHERE a.handle = 'plan-1'")
[ "$held" = 0 ] || fail "plan-1 has held $held claims; want none"
say "review-1 answered $d7, lead answered it again: section 3 needs updating; plan-1, holding no claim, has the notice, the digest's line and doc.stale"

# ---------------------------------------------------------------------------
step=4
fixed=$(design "a guest gets a link in the receipt email." "attachment:$picture")
call box-p doc.propose ws=PA "doc=$doc" "$(jq -nc --arg k "$(ikey propose)" --arg t "$fixed" \
  '{idempotency_key:$k,read:1,sections:["h3"],text:$t,reason:"The receipt follows the answer given again."}')"
want_rc 0 "plan-1 proposes"
proposal=$(jq -r '.proposal' <<<"$out")
approval() { jq -nc --arg k "$(ikey approve)" --arg p "$proposal" --arg t "$fixed" '{idempotency_key:$k,proposal:$p,expected_version:1,text:$t}'; }
call box-p doc.save ws=PA "doc=$doc" "$(approval)"
refused own_proposal "plan-1's approval from its first session"
agent box-p session start --role PA=planner --name second
want_rc 0 "plan-1's second session"
second=$(jq -r '.session.id' <<<"$out")
[ -n "$second" ] && [ "$second" != "$sid_p" ] || fail "plan-1's second session $second, its first $sid_p: want two"
call box-p@second doc.save ws=PA "doc=$doc" "$(approval)"
refused own_proposal "plan-1's approval from its second session"
web GET "/v1/proposals/$proposal"
want_status 200 "proposal.get $proposal"
expect "$body" "$proposal" '.proposal.state == "pending"'
web GET "/v1/workspaces/PA/docs?arc=$arc"
expect "$body" "one proposal, nothing saved" '.docs[0].version == 1'
say "plan-1 proposed $proposal; its approval was refused own_proposal from its first session and from the second, started with --name"

# ---------------------------------------------------------------------------
step=5
call box-r doc.save ws=PA "doc=$doc" "$(approval)"
want_rc 0 "review-1 approves $proposal"
expect "$out" "the approval's version" '.version == 2'
history "$doc"
expect "$body" "version 2" '.versions[0] | .number == 2 and .by == "plan-1" and .approved_by == "review-1"
  and .approver_session_id == $s and .proposal == $p' --arg s "$sid_r" --arg p "$proposal"
web GET "/v1/proposals/$proposal"
expect "$body" "$proposal" '.proposal.state == "approved"'
say "review-1 approved $proposal: version 2 by plan-1, approved by review-1 from its session"

# ---------------------------------------------------------------------------
step=6
web POST "/v1/workspaces/PA/docs/$doc/restore" "$(jq -nc --arg k "$(ikey restore)" '{idempotency_key:$k,expected_version:2,of:1}')"
want_status 200 "lead restores version 1"
history "$doc"
expect "$body" "the restore" '[.versions[].number] == [3, 2, 1] and .versions[0].by == "lead" and .versions[0].restore_of == 1'
say "lead restored version 1 as version 3; versions 1 and 2 stay"

# ---------------------------------------------------------------------------
step=7
mkdir -p "$tmp/repo/notes"
git -C "$tmp/repo" init -q
for i in $(seq 1 9); do
  { printf '# Checkout notes\n\nWhat the checkout does, step by step.\n\n## Steps\n\n'; seq -f 'Step %g is checked.' 1 "$i"; } >"$tmp/repo/notes/checkout.md"
  commit "$tmp/repo" "Checkout notes: step $i"
done
agent box-w doc import "$tmp/repo/notes/checkout.md" --workspace PA --history --key "$(ikey history)"
want_rc 0 "write-2 imports with --history"
notes=$(jq -r '.doc' <<<"$out")
history "$notes"
expect "$body" "9 versions" '[.versions[].number] == [9, 8, 7, 6, 5, 4, 3, 2, 1] and ([.versions[] | select(.import_commit != null and .import_commit != "")] | length == 9)'
printf '# Logs\n\nWhere the checkout writes.\n' >"$tmp/repo/notes/logs.md"
commit "$tmp/repo" "Logs: where"
printf '# Logs\n\nWhere the checkout writes.\n\nIt writes to /home/sample/logs/checkout.log.\n' >"$tmp/repo/notes/logs.md"
commit "$tmp/repo" "Logs: the file"
bad=$(git -C "$tmp/repo" rev-parse HEAD)
web GET /v1/workspaces/PA/docs
docs_before=$(jq '.docs | length' <<<"$body")
agent box-w doc import "$tmp/repo/notes/logs.md" --workspace PA --history --key "$(ikey lint)"
want_rc 5 "write-2's import naming a local path"
[[ "$err" == *"logs.md at commit ${bad:0:7}, line 5: home-path"* ]] || fail "the lint's report: want commit ${bad:0:7}, line 5, home-path; got: $err"
web GET /v1/workspaces/PA/docs
expect "$body" "nothing imported" '.docs | length == $n' --argjson n "$docs_before"
say "write-2 imported $notes with its 9 commits as 9 versions; the file naming a local path was refused by the lint (exit 5) at commit ${bad:0:7}, line 5, home-path, and nothing was sent"

# ---------------------------------------------------------------------------
step=8
as reader POST "/v1/workspaces/PA/docs/$doc/comments" '{"section":"h3","body":"Looks right to me."}'
want_status 403 "reader's comment"
expect "$body" "reader's refusal" '.code == "access_required"'
call box-p claim.take "key=$doc" "$(jq -nc --arg k "$(ikey claim)" '{idempotency_key:$k}')"
refused doc_not_claimable "plan-1's claim on $doc"
stop_server
"$baton" audit verify "${local_args[@]}" --json >"$tmp/audit.json" 2>"$tmp/agent.err" ||
  fail "baton audit verify: $(cat "$tmp/agent.err") $(jq -c '[(.streams + .checks)[] | select(has("error"))]' "$tmp/audit.json" 2>/dev/null || cat "$tmp/audit.json")"
say "reader's comment: access_required; plan-1's claim on $doc: doc_not_claimable; baton audit verify passes"

echo "demo passed"

if [ "$keep" = 1 ]; then
  step=keep
  start_server
  web GET /v1/workspaces/PA/docs
  if [ "$status" = 401 ]; then
    web POST /v1/auth/login "$(jq -nc --arg p "$password" '{handle:"lead",password:$p}')"
    want_status 200 "lead signs in again"
    csrf_lead=$(jq -r '.csrf_token' <<<"$body")
  fi
  again "$d8" B "Never: a guest who wants an account signs up later."
  web GET "/v1/workspaces/PA/docs/$doc?section=h2&version=3"
  want_status 200 "doc.read $doc section 2"
  expect "$body" "section 2 needs updating" '.needs_updating.changed[0].name == $k' --arg k "$d8"
  call box-p doc.propose ws=PA "doc=$doc" "$(jq -nc --arg k "$(ikey keep)" --arg t "$(design "a guest gets a link in the receipt email, kept for 30 days." "attachment:$picture")" \
    '{idempotency_key:$k,read:3,sections:["h3"],text:$t,reason:"Say how long the link lasts."}')"
  want_rc 0 "plan-1 proposes again"
  say "$(jq -r '.proposal' <<<"$out") waits; section 2 of $doc needs updating after lead answered $d8 again"
  echo
  echo "The server is still running on $engine:"
  echo "  URL:      $url"
  echo "  lead:     $password"
  echo "  pat:      $password_pat"
  echo "  reader:   $password_reader"
  echo "Open $url/w/PA/docs/$doc for the design. Ctrl-C stops the server and removes everything."
  reported=1
  while kill -0 "$server_pid" 2>/dev/null; do
    sleep 1
  done
  fail "the server stopped"
fi
