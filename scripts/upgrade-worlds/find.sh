#!/usr/bin/env bash
# The world the find step's upgrade test loads (find-step plan, section 10
# and appendix D), added by scripts/make-upgrade-fixture.sh --world against
# the installed commit, after its demo/docs.sh --keep, through that
# commit's own API:
#
#   scripts/make-upgrade-fixture.sh --commit 0a550364 --demo docs.sh \
#     --world scripts/upgrade-worlds/find.sh --out internal/apitest/testdata/design-world.json \
#     --note "..."
#
# Beside what the documents demo leaves, it adds FD, a workspace whose
# config, like every one the commit wrote, has no duplicate state, with
# four of lead's tickets:
#   - FD-1, the ticket a merge goes into, with a wait on FD-4 and an item:
#     rows written before the upgrade, which carry no mark;
#   - FD-2, a paraphrase of FD-1, with a wait on FD-3 and an item, which a
#     merge into FD-1 moves and its unmerge moves back;
#   - FD-3 and FD-4, unrelated tickets the waits name;
#   - and in PA, PA's receipt ticket, whose title an agent repeats after the
#     upgrade and is refused.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-find"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world find: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
  exit 1
}

# web METHOD PATH [BODY]: lead's browser, as scripts/upgrade-worlds/design.sh's.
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

want() {
  [ "$status" = "$1" ] || fail "$2: expected $1, got $status: $body"
}

# file WS TITLE GOAL: lead files a task; prints its key.
file() {
  web POST "/v1/workspaces/$1/tickets" "$(jq -nc --arg k "$1:worldfind:$2" --arg ti "$2" --arg g "$3" \
    '{idempotency_key:($k | gsub("[^A-Za-z0-9:]"; "-") | .[0:120]),title:$ti,type:"task",summary:{goal:$g}}')"
  want 201 "lead files $1's $2"
  jq -r '.ticket.key' <<<"$body"
}

# wait KEY TARGET: KEY waits on ticket TARGET.
wait_on() {
  web POST "/v1/tickets/$1/waits" "$(jq -nc --arg k "worldfind:$1:wait" --arg t "$2" \
    '{idempotency_key:$k,kind:"ticket",target:$t,reason:"Needs the other ticket first"}')"
  want 201 "$1 waits on $2"
}

# item KEY TEXT: adds an item to KEY.
item() {
  web POST "/v1/tickets/$1/items" "$(jq -nc --arg k "worldfind:$1:item" --arg t "$2" '{idempotency_key:$k,text:$t}')"
  want 201 "an item on $1"
}

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

web POST /v1/workspaces '{"idempotency_key":"worldfind:FD","key":"FD","name":"Find upgrade","admin":"lead"}'
want 201 "workspace.create FD"
into=$(file FD "Coupon removal leaves the basket total stale" "The basket total updates as soon as a coupon is removed.")
dup=$(file FD "Removing a coupon does not refresh the basket total" "Removing a coupon refreshes the basket total at once.")
third=$(file FD "Spring price list import" "The spring price list is loaded before the sale starts.")
fourth=$(file FD "Gift card balance page" "A customer can read a gift card's balance on its own page.")
wait_on "$into" "$fourth"
item "$into" "Totals match the price list after a coupon is removed"
wait_on "$dup" "$third"
item "$dup" "The basket refreshes after a removal"
receipt=$(file PA "Receipt email shows the wrong currency symbol" "Receipt emails show the shop's own currency symbol.")

echo "upgrade world find: FD with $into, $dup (its paraphrase), $third and $fourth, each with no duplicate state; $into waits on $fourth and $dup on $third, each with an item; $receipt in PA"
