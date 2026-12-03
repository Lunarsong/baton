#!/usr/bin/env bash
# The world slice 2c's upgrade test loads (slice 2c plan, section 7), added
# by scripts/make-upgrade-fixture.sh --world against the look step's
# confirmed commit, after its demo/slice-2b-followup.sh --keep, through that
# commit's own API and command line:
#
#   scripts/make-upgrade-fixture.sh --commit 2ff6f79 --demo slice-2b-followup.sh \
#     --world scripts/upgrade-worlds/2c.sh --out internal/apitest/testdata/look-world.json \
#     --note "..."
#
# It adds, beside the ticket the demo's seed created in awaiting-approval
# and the pending enrolment request and proposal the demo leaves:
#   - in PA, two tickets moved into awaiting-approval, one by an agent
#     (impl-1, on its own connection box-u) and one by a person (lead);
#   - PB, a second workspace whose config names its approval state
#     sign-off, the approve edge out of it allowed to role owner and the
#     reject edge to role approver, which pat holds, with a ticket lead moved
#     into sign-off;
#   - in PA, open questions impl-1 asked of a person (lead), a role
#     (reviewer) and any_human, and one with no addressee on a ticket
#     assigned to pat.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-2c"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world 2c: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
  exit 1
}

# web METHOD PATH [BODY]: lead's browser: a cookie jar, the CSRF token and
# the server's URL as Origin. It sets status and body.
web() {
  local method=$1 path=$2 data=${3-}
  local args=(-sS -o "$work/web.out" -w '%{http_code}' -b "$jar" -c "$jar" -H "Origin: $URL" -H "Baton-Client: web"
    -H "Accept: application/json" -X "$method")
  if [ -n "$csrf" ]; then
    args+=(-H "X-CSRF-Token: $csrf")
  fi
  if [ -n "$data" ]; then
    args+=(-H "Content-Type: application/json" --data-binary "$data")
  fi
  status=$(curl "${args[@]}" "$URL$path") || fail "curl $method $path did not get an answer"
  body=$(cat "$work/web.out")
}

# want STATUS WHAT: fail unless the last web call got STATUS.
want() {
  [ "$status" = "$1" ] || fail "$2: expected $1, got $status: $body"
}

# agent ARGS...: the command line in box-u's configuration directory; sets
# out, and fails on a non-zero exit.
agent() {
  local rc=0
  out=$("$BATON" --config-dir "$work/box-u" "$@" --json 2>"$work/agent.err") || rc=$?
  [ "$rc" = 0 ] || fail "baton $*: exit $rc: $out $(cat "$work/agent.err")"
}

# version KEY: a ticket's version, as lead reads it.
version() {
  web GET "/v1/tickets/$1"
  want 200 "ticket.get $1"
  jq -r '.ticket.version' <<<"$body"
}

# summary_version KEY: a ticket's summary's version.
summary_version() {
  web GET "/v1/tickets/$1/summary"
  want 200 "summary.get $1"
  jq -r '.summary.version' <<<"$body"
}

# move_web KEY TO [FIELDS]: lead moves a ticket.
move_web() {
  local fields=${3-null}
  web POST "/v1/tickets/$1/transition" "$(jq -nc --argjson v "$(version "$1")" --arg to "$2" --argjson f "$fields" \
    '{expected_version:$v,to:$to} + (if $f == null then {} else {fields:$f} end)')"
  want 200 "lead moving $1 to $2"
}

review_fields='{"head_revision":"4f2a9c1e","verification":[{"check":"unit tests","result":"pass","evidence":"50 of 50 passed"}]}'

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

# --- PA: impl-1 on its own connection, box-u -------------------------------
web POST /v1/agents/impl-1/connections '{"idempotency_key":"world:connection:box-u","host_label":"box-u","workspaces":["PA"],"scopes":["read","write"],"responsible":"lead"}'
want 201 "connection.add box-u"
mkdir -p "$work/box-u"
chmod 700 "$work/box-u"
agent enroll --server "$URL" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label box-u
agent session start --role PA=implementer

# Ticket one: impl-1 takes it from backlog to awaiting-approval.
agent call ticket.create ws=PA --body '{"idempotency_key":"PA:world:agent-approval","title":"Receipt shows the gift card total","type":"task","summary":{"goal":"The receipt shows the total after the gift card, as the checkout does."}}'
by_agent=$(jq -r '.ticket.key' <<<"$out")
for to in ready in-progress; do
  agent call ticket.transition "key=$by_agent" --body "$(jq -nc --argjson v "$(version "$by_agent")" --arg to "$to" '{expected_version:$v,to:$to}')"
done
agent call ticket.transition "key=$by_agent" --body "$(jq -nc --argjson v "$(version "$by_agent")" --argjson s "$(summary_version "$by_agent")" \
  --argjson f "$review_fields" '{expected_version:$v,to:"in-review",fields:$f,summary:{expected_version:$s,status:"The receipt reads the checkout total; 50 of 50 runs pass.",next_step:"Review."}}')"
agent call ticket.transition "key=$by_agent" --body "$(jq -nc --argjson v "$(version "$by_agent")" '{expected_version:$v,to:"awaiting-approval"}')"

# Ticket two: lead takes it there on the web.
web POST /v1/workspaces/PA/tickets '{"idempotency_key":"PA:world:lead-approval","title":"Refund line on the order page","type":"task","summary":{"goal":"A refunded order shows the refund line and the new total."}}'
want 201 "lead creates the second ticket"
by_lead=$(jq -r '.ticket.key' <<<"$body")
move_web "$by_lead" ready
move_web "$by_lead" in-progress
move_web "$by_lead" in-review "$review_fields"
move_web "$by_lead" awaiting-approval

# --- PA: open questions -----------------------------------------------------
# A ticket assigned to pat, for the question with no addressee.
web POST /v1/workspaces/PA/tickets '{"idempotency_key":"PA:world:pat-ticket","title":"Coupon field keeps its value after an error","type":"bug","assignees":["pat"]}'
want 201 "lead creates pat's ticket"
pats=$(jq -r '.ticket.key' <<<"$body")
n=0
for to in lead role:reviewer any_human ""; do
  n=$((n + 1))
  key=$by_agent
  [ -n "$to" ] || key=$pats
  agent call entry.append "key=$key" --body "$(jq -nc --arg k "PA:world:question:$n" --arg to "$to" \
    '{idempotency_key:$k,type:"question",body:"Should the total round before or after the gift card?"} + (if $to == "" then {} else {fields:{addressee:$to}} end)')"
done

# --- PB: an approval state of another name, its edges for different roles ---
web POST /v1/workspaces '{"idempotency_key":"world:PB","key":"PB","name":"Project B","admin":"lead"}'
want 201 "workspace.create PB"
web POST /v1/workspaces/PB/members '{"idempotency_key":"world:pat:PB","handle":"pat","access":"member","roles":["approver"]}'
want 201 "member.add pat to PB"
web GET /v1/workspaces/PB/config
want 200 "config.get PB"
web PUT /v1/workspaces/PB/config "$(jq -c '{idempotency_key:"PB:world:sign-off",expected_version:.config_version,config:(.config
  | .workflow.states |= map(if .name == "awaiting-approval" then .name = "sign-off" else . end)
  | .workflow.transitions |= map(
      .from |= map(if . == "awaiting-approval" then "sign-off" else . end)
      | if .to == "awaiting-approval" then .to = "sign-off" else . end
      | if .label == "approve" then .guards.allowed_roles = ["owner"] else . end
      | if .label == "reject" then .guards.allowed_roles = ["approver"] else . end))}' <<<"$body")"
want 200 "config.change PB: sign-off"
web POST /v1/workspaces/PB/tickets '{"idempotency_key":"PB:world:ticket","title":"Invoice footer names the right office","type":"task","summary":{"goal":"Each invoice names the office that issued it."}}'
want 201 "lead creates PB's ticket"
pb=$(jq -r '.ticket.key' <<<"$body")
move_web "$pb" ready
move_web "$pb" in-progress
move_web "$pb" in-review "$review_fields"
move_web "$pb" sign-off

echo "upgrade world 2c: $by_agent (by impl-1) and $by_lead (by lead) in awaiting-approval; $pb in PB's sign-off; questions to lead, role:reviewer, any_human and none (on $pats)"
