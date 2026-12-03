#!/usr/bin/env bash
# The world the arcs step's upgrade test loads (arcs plan, section 7),
# added by scripts/make-upgrade-fixture.sh --world against a slice 3
# commit, after its demo/slice-3.sh --keep, through that commit's own API
# and command line:
#
#   scripts/make-upgrade-fixture.sh --commit <slice 3 commit> --demo slice-3.sh \
#     --world scripts/upgrade-worlds/arcs.sh --out internal/apitest/testdata/3-world.json \
#     --note "..."
#
# Beside what slice 3's demo leaves (claims live, stranded, parked and
# idle; reviews; pat a member of PA), it adds:
#   - AT, a workspace whose config names the types arc and arc-2, with a
#     ticket of each and a task (ruling 9; R258's B3-G2): the arcs step
#     makes AT's arc type the first free name, arc-3;
#   - fresh sessions for impl-1 (box-u, implementer) and rev-1 (box-v,
#     reviewer) in PA, whose ready_for=me it prints last, in order, as
#     "ready ROLE: KEY ...", for the test to pin: a fresh session of the
#     same role reads the same list after the upgrade.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-arcs"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

fail() {
  echo "upgrade world arcs: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
  exit 1
}

# web METHOD PATH [BODY]: lead's browser, as scripts/upgrade-worlds/4.sh's.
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

# agent BOX ARGS...: the command line in BOX's configuration directory;
# sets out, and fails on a non-zero exit.
agent() {
  local box=$1 rc=0
  shift
  out=$("$BATON" --config-dir "$work/$box" "$@" --json 2>"$work/agent.err") || rc=$?
  [ "$rc" = 0 ] || fail "baton $*: exit $rc: $out $(cat "$work/agent.err")"
}

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

# AT: its config names arc and arc-2 among its types.
web POST /v1/workspaces '{"idempotency_key":"worldarcs:AT","key":"AT","name":"Arc types","admin":"lead"}'
want 201 "workspace.create AT"
web GET /v1/workspaces/AT/config
want 200 "config.get AT"
web PUT /v1/workspaces/AT/config "$(jq -c '{idempotency_key:"AT:worldarcs:types",expected_version:.config_version,
  config:(.config | .types = ["task","bug","arc","arc-2"])}' <<<"$body")"
want 200 "config.change AT: the types arc and arc-2"
at=()
for t in "arc:Story arcs for the spring catalogue" "arc-2:A second arc kind" "task:Ship the spring catalogue"; do
  web POST /v1/workspaces/AT/tickets "$(jq -nc --arg ty "${t%%:*}" --arg ti "${t#*:}" \
    '{idempotency_key:("AT:worldarcs:" + $ty),title:$ti,type:$ty,summary:{goal:("Done when " + ($ti | ascii_downcase) + ".")}}')"
  want 201 "lead files AT's ${t%%:*}"
  at+=("$(jq -r '.ticket.key' <<<"$body")")
done

# Fresh sessions for impl-1 and rev-1 in PA, each on a connection of its own.
for spec in "box-u:impl-1:implementer" "box-v:rev-1:reviewer"; do
  IFS=: read -r box handle role <<<"$spec"
  web POST "/v1/agents/$handle/connections" "$(jq -nc --arg b "$box" '{idempotency_key:("worldarcs:connection:" + $b),host_label:$b,
    workspaces:["PA"],scopes:["read","write"],responsible:"lead"}')"
  want 201 "connection.add $box for $handle"
  mkdir -p "$work/$box"
  chmod 700 "$work/$box"
  agent "$box" enroll --server "$URL" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label "$box"
  agent "$box" session start --role "PA=$role"
done

echo "upgrade world arcs: AT with ${at[*]}, of the types arc, arc-2 and task"
for spec in "box-u:implementer" "box-v:reviewer"; do
  agent "${spec%%:*}" call ticket.list ws=PA ready_for=me
  echo "ready ${spec#*:}: $(jq -r '[.tickets[].key] | join(" ")' <<<"$out")"
done
