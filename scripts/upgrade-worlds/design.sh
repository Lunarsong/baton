#!/usr/bin/env bash
# The world the design-docs step's upgrade test loads (design-docs plan,
# section 3; R316 H, R322), added by scripts/make-upgrade-fixture.sh
# --world against the arcs step's commit, after its demo/arcs.sh --keep,
# through that commit's own API:
#
#   scripts/make-upgrade-fixture.sh --commit <arcs commit> --demo arcs.sh \
#     --world scripts/upgrade-worlds/design.sh --out internal/apitest/testdata/arcs-world.json \
#     --note "..."
#
# Beside what the arcs demo leaves, it adds two workspaces with tickets of
# the type design, which migration 11304 marks:
#   - DT, whose config names the types design and design-2, with two
#     tickets of the type design, one of design-2 and a task: the first
#     start gives DT the design type design-3;
#   - DU, whose config named design for one ticket and then dropped it: a
#     config that dropped the type keeps the ticket, so DU is marked too and
#     gets design-2.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-design"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world design: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
  exit 1
}

# web METHOD PATH [BODY]: lead's browser, as scripts/upgrade-worlds/arcs.sh's.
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

# types WS STEP TYPES: sets WS's config's types to the JSON list TYPES.
types() {
  web GET "/v1/workspaces/$1/config"
  want 200 "config.get $1"
  web PUT "/v1/workspaces/$1/config" "$(jq -c --arg k "$1:worlddesign:$2" --argjson t "$3" \
    '{idempotency_key:$k,expected_version:.config_version,config:(.config | .types = $t)}' <<<"$body")"
  want 200 "config.change $1: the types $3"
}

# file WS TYPE TITLE: lead files a ticket; prints its key.
file() {
  web POST "/v1/workspaces/$1/tickets" "$(jq -nc --arg k "$1:worlddesign:$2:" --arg ty "$2" --arg ti "$3" \
    '{idempotency_key:($k + ($ti | gsub("[^A-Za-z0-9]"; "-"))),title:$ti,type:$ty,summary:{goal:("Done when " + ($ti | ascii_downcase) + ".")}}')"
  want 201 "lead files $1's $2 $3"
  jq -r '.ticket.key' <<<"$body"
}

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

dt=()
web POST /v1/workspaces '{"idempotency_key":"worlddesign:DT","key":"DT","name":"Design types","admin":"lead"}'
want 201 "workspace.create DT"
types DT types '["task","bug","design","design-2"]'
for t in "design:Checkout flow sketches" "design:Guest basket layout" "design-2:Second design kind" "task:Ship the checkout flow"; do
  dt+=("$(file DT "${t%%:*}" "${t#*:}")")
done

web POST /v1/workspaces '{"idempotency_key":"worlddesign:DU","key":"DU","name":"Dropped design","admin":"lead"}'
want 201 "workspace.create DU"
types DU named '["task","bug","design"]'
du=$(file DU design "Old storefront design")
types DU dropped '["task","bug"]'

echo "upgrade world design: DT with ${dt[*]}, of the types design, design-2 and task; DU with $du, of the type design its config dropped"
