#!/usr/bin/env bash
# The world slice 2d's upgrade test loads (slice 2d plan, section 7), added
# by scripts/make-upgrade-fixture.sh --world against slice 4's confirmed
# commit, after its demo/slice-4.sh --keep, through that commit's own API:
#
#   scripts/make-upgrade-fixture.sh --commit <slice 4 commit> --demo slice-4.sh \
#     --world scripts/upgrade-worlds/2d.sh --out internal/apitest/testdata/4-world.json \
#     --note "..."
#
# Beside what slice 4's demo leaves (PA's tickets, items, decisions,
# attachments, templates, lint rules and a redaction), it adds PC, a
# workspace shaped as an owner shapes one: its own states in every
# category (inbox, next, doing, checking, sign-off awaiting a human,
# shipped, parked), its own moves (approve and reject out of sign-off,
# reopen with a reason), a WIP limit of 3 on doing, an enum field that
# checking requires beside a revision and summary.goal, a third type and
# two labels. Lead takes a ticket into each state, so sign-off holds one
# with its approval wait open. No state has a label: slice 4 has none.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-2d"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world 2d: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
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

# create N TITLE: lead creates PC's ticket N with a goal; prints its key.
create() {
  web POST /v1/workspaces/PC/tickets "$(jq -nc --arg n "$1" --arg t "$2" \
    '{idempotency_key:("PC:world2d:" + $n),title:$t,type:"task",summary:{goal:("Done when " + ($t | ascii_downcase) + ".")}}')"
  want 201 "lead creates PC's ticket $1"
  jq -r '.ticket.key' <<<"$body"
}

# move KEY TO [FIELDS]: lead moves a ticket on the web.
move() {
  local fields=${3-null}
  web GET "/v1/tickets/$1"
  want 200 "ticket.get $1"
  web POST "/v1/tickets/$1/transition" "$(jq -nc --argjson v "$(jq -r '.ticket.version' <<<"$body")" --arg to "$2" --argjson f "$fields" \
    '{expected_version:$v,to:$to} + (if $f == null then {} else {fields:$f} end)')"
  want 200 "lead moving $1 to $2"
}

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

web POST /v1/workspaces '{"idempotency_key":"world2d:PC","key":"PC","name":"Project C","admin":"lead"}'
want 201 "workspace.create PC"
web GET /v1/workspaces/PC/config
want 200 "config.get PC"
web PUT /v1/workspaces/PC/config "$(jq -c '{idempotency_key:"PC:world2d:workflow",expected_version:.config_version,config:(.config
  | .workflow = {initial:"inbox",
      states:[{name:"inbox",category:"backlog"},
              {name:"next",category:"ready",required_fields:["summary.goal"]},
              {name:"doing",category:"active"},
              {name:"checking",category:"review",required_fields:["head_revision","area"]},
              {name:"sign-off",category:"review",awaits_human:true},
              {name:"shipped",category:"done",required_fields:["merged_revision"]},
              {name:"parked",category:"closed",required_fields:["wont_fix_reason"]}],
      transitions:[{from:["inbox"],to:"next"},
                   {from:["next"],to:"doing"},
                   {from:["doing"],to:"checking"},
                   {from:["checking"],to:"doing"},
                   {from:["checking"],to:"sign-off"},
                   {from:["sign-off"],to:"shipped",label:"approve",guards:{human_only:true}},
                   {from:["sign-off"],to:"checking",label:"reject",guards:{human_only:true}},
                   {from:["inbox","next","doing","checking","sign-off"],to:"parked",guards:{human_only:true}},
                   {from:["shipped","parked"],to:"next",label:"reopen",guards:{human_only:true,requires_reason:true}}]}
  | .fields.area = {type:"enum",values:["web","api","docs"]}
  | .columns = {doing:{wip:3}}
  | .types = ["task","bug","chore"]
  | .labels = ["customer","internal"])}' <<<"$body")"
want 200 "config.change PC: the owner's workflow"

checking='{"head_revision":"4f2a9c1e","area":"web"}'
inbox=$(create inbox "The monthly report exports as a spreadsheet")
next=$(create next "Search keeps the last query after a reload")
move "$next" next
doing=$(create doing "Upload progress shows the file name")
move "$doing" next
move "$doing" doing
check=$(create checking "The sign-in page names the workspace")
move "$check" next
move "$check" doing
move "$check" checking "$checking"
signoff=$(create sign-off "Invoices carry the tax number")
move "$signoff" next
move "$signoff" doing
move "$signoff" checking "$checking"
move "$signoff" sign-off
shipped=$(create shipped "Dark mode keeps the chart colours")
move "$shipped" next
move "$shipped" doing
move "$shipped" checking "$checking"
move "$shipped" sign-off
move "$shipped" shipped '{"merged_revision":"9c41e7a"}'
parked=$(create parked "A second footer on the invoice")
move "$parked" parked '{"wont_fix_reason":"One footer is enough."}'

web GET "/v1/tickets/$signoff/waits"
want 200 "wait.list $signoff"
jq -e '[.waits[] | select(.kind == "approval" and .state == "open")] | length == 1' <<<"$body" >/dev/null ||
  fail "$signoff in sign-off has no open approval wait: $body"

echo "upgrade world 2d: PC with its own workflow; $inbox in inbox, $next in next, $doing in doing, $check in checking, $signoff in sign-off awaiting lead, $shipped shipped, $parked parked"
