#!/usr/bin/env bash
# The world slice 4's upgrade test loads (slice 4 plan, section 7), added by
# scripts/make-upgrade-fixture.sh --world against a slice 2c commit, after
# its demo/slice-2c.sh --keep, through that commit's own API and command
# line:
#
#   scripts/make-upgrade-fixture.sh --commit <2c commit> --demo slice-2c.sh \
#     --world scripts/upgrade-worlds/4.sh --out internal/apitest/testdata/2c-world.json \
#     --note "..."
#
# Beside what 2c's demo leaves (decisions with looks, one answered; items
# with done_when; links and waits of every kind), it adds in PA, on a ticket
# impl-1 creates on its own connection box-p:
#   - a note holding an external markdown image, and a note quoting an
#     attachment: image in a code span;
#   - a summary whose notes hold an external image, a bare attachment:at_…
#     in prose and, further down, an attachment: image, as text quoting
#     slice 4's plan might, before any attachment exists;
#   - an item with done_when;
#   - a decision about the ticket with a look, and lead's answer with a
#     comment;
#   - a pending config proposal, a label added.
#
# It runs with URL, LEAD_PASSWORD, BATON and DEMO_DIR in its environment, as
# the fixture script gives them, keeps its files under DEMO_DIR, and exits
# non-zero on any step that does not answer as it expects.
set -euo pipefail
: "${URL:?}" "${LEAD_PASSWORD:?}" "${BATON:?}" "${DEMO_DIR:?}"

work="$DEMO_DIR/world-4"
mkdir -p "$work"
chmod 700 "$work"
jar="$work/cookies"
: >"$jar"
csrf=""
status=""
body=""

# The attachment id the texts quote: no attachment has it.
quoted=at_01JBAAAAAAAAAAAAAAAAAAAAAA

fail() {
  echo "upgrade world 4: $*" | sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g' >&2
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

# agent ARGS...: the command line in box-p's configuration directory; sets
# out, and fails on a non-zero exit.
agent() {
  local rc=0
  out=$("$BATON" --config-dir "$work/box-p" "$@" --json 2>"$work/agent.err") || rc=$?
  [ "$rc" = 0 ] || fail "baton $*: exit $rc: $out $(cat "$work/agent.err")"
}

web POST /v1/auth/login "$(jq -nc --arg p "$LEAD_PASSWORD" '{handle:"lead",password:$p}')"
want 200 "lead signs in"
csrf=$(jq -r '.csrf_token' <<<"$body")

# impl-1 on its own connection, box-p, which decides and proposes.
web POST /v1/agents/impl-1/connections '{"idempotency_key":"world4:connection:box-p","host_label":"box-p","workspaces":["PA"],"scopes":["read","write","decide","propose"],"responsible":"lead","confirm":["decide","propose"]}'
want 201 "connection.add box-p"
mkdir -p "$work/box-p"
chmod 700 "$work/box-p"
agent enroll --server "$URL" --code "$(jq -r '.enrolment_code' <<<"$body")" --host-label box-p
agent session start --role PA=implementer

agent call ticket.create ws=PA --body '{"idempotency_key":"PA:world4:arcs","title":"The arcs page shows every arc in one list","type":"task","summary":{"goal":"Every arc in one list, Now first."}}'
arcs=$(jq -r '.ticket.key' <<<"$out")

# Notes: an external image; an attachment: image quoted in a code span.
agent call entry.append "key=$arcs" --body '{"idempotency_key":"PA:world4:note-external","type":"note","body":"The chart from the dashboard: ![weekly arcs](https://example.org/charts/arcs.png)"}'
agent call entry.append "key=$arcs" --body "$(jq -nc --arg q "$quoted" '{idempotency_key:"PA:world4:note-quoted",type:"note",
  body:("Once slice 4 lands, a picture is written as `![x](attachment:" + $q + ")` in a note.")}')"

# The summary's notes: an external image, a bare reference in prose and,
# further down, an attachment: image.
web GET "/v1/tickets/$arcs/summary"
want 200 "summary.get $arcs"
sv=$(jq -r '.summary.version' <<<"$body")
notes=$(printf 'The chart: ![weekly arcs](https://example.org/charts/arcs.png)\n\nA picture is named as attachment:%s in prose, which is no picture.\n\nThe layout, once attached: ![x](attachment:%s)' "$quoted" "$quoted")
agent call summary.update "key=$arcs" --body "$(jq -nc --argjson v "$sv" --arg n "$notes" '{idempotency_key:"PA:world4:summary",expected_version:$v,notes:$n}')"

# An item with done_when.
agent call item.add "key=$arcs" --body '{"idempotency_key":"PA:world4:item","text":"Order the arcs by their last move","done_when":"The newest arc is first on a phone and a desktop"}'

# A decision about the ticket with a look, and lead's answer with a comment.
agent call decision.raise ws=PA --body "$(jq -nc --arg t "$arcs" '{idempotency_key:"PA:world4:decision",kind:"technical",
  question:"Which layout does the arcs page use?",
  options:[{key:"A",label:"One page",explanation:"Every arc in one list.",trade_off:"Long on a phone"},
           {key:"B",label:"Steps",explanation:"One step per screen.",trade_off:"More taps"}],
  recommendation:{option:"A",reason:"Matches the mock-up."},addressee:"lead",
  fields:{about:[$t],looks:[{url:"https://previews.example.org/arcs.html",label:"Arcs page (mock-up)",kind:"design"}]}}')"
decision=$(jq -r '.decision.key' <<<"$out")
web GET "/v1/decisions/$decision"
want 200 "decision.get $decision"
web POST "/v1/decisions/$decision/answers" "$(jq -nc --argjson v "$(jq -r '.decision.version' <<<"$body")" \
  '{expected_version:$v,kind:"option",option:"A",comment:"A, but keep the step titles as anchors on a phone."}')"
want 201 "lead answers $decision with a comment"

# A pending config proposal: a label added.
web GET /v1/workspaces/PA/config
want 200 "config.get PA"
cfg=$(jq -c '.config | .labels += ["arcs"]' <<<"$body")
cv=$(jq -r '.config_version' <<<"$body")
agent call proposal.create ws=PA --body "$(jq -nc --argjson c "$cfg" --argjson v "$cv" '{idempotency_key:"PA:world4:propose-label",
  operation:"config.change",params:{ws:"PA"},body:{expected_version:$v,config:$c},reason:"Arcs work needs its own label."}')"
proposal=$(jq -r '.proposal.key' <<<"$out")

echo "upgrade world 4: $arcs with notes and a summary holding images; its item; $decision answered with a comment; $proposal pending"
