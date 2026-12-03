#!/usr/bin/env bash
# The world slice 3's upgrade test loads at 08203, the level the hotfix
# batches leave a Baton at before slice 3 is installed, added by
# scripts/make-upgrade-fixture.sh --world against that commit, after its
# demo/slice-2d.sh --keep, through that commit's own API:
#
#   scripts/make-upgrade-fixture.sh --commit <commit at 08203> --demo slice-2d.sh \
#     --world scripts/upgrade-worlds/08203.sh --out internal/apitest/testdata/08203-world.json \
#     --note "..."
#
# Beside what the demo leaves, lead writes a note on PA-7 that mentions
# impl-1, so entry_mention (08203) holds a row the upgrade carries.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# make-upgrade-fixture.sh documents, and needs curl and jq.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-08203"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world 08203: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
  exit 1
}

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

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

web POST /v1/tickets/PA-7/entries \
  '{"type":"note","body":"@impl-1, the export runs from the summary rows first.","idempotency_key":"world-08203-mention"}'
want 201 "lead's note on PA-7 that mentions impl-1"
