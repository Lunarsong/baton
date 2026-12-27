#!/usr/bin/env bash
# Runs the README's first steps as they are written, as someone who tries
# Baton for the first time would: from an empty folder and an empty home to
# an agent's first ticket.
#
#   scripts/fresh-install.sh                 from source, in a clone of HEAD
#   scripts/fresh-install.sh --binary FILE   with a build made beforehand, its
#                                            web UI built in: git clone, npm
#                                            and go build are left out
#   ... --readme FILE                        another README than this tree's
#
# The commands come out of the README's fenced blocks: both under its title,
# the one under "Quick start from source" (compared: the same commands), and
# the first four under "Enrolling an agent". A block that is not the one known
# by its place fails with its line. Only what a person fills in is filled in:
# the code, the port (with --listen, as the README says for another port) and
# this repository in place of its public address. What a person does on the web
# goes over HTTP: the setup link, Add agent, a request's approval. Words
# outside the blocks are not run, a release's download, its check against
# SHA256SUMS and chmod +x among them.
#
# It runs in a temporary folder with its own homes and port and an emptied
# environment (but for your npm and Go caches), so it reads no configuration
# and reaches no server of yours; it stops what it started and removes the
# folder on any end. It fails at the first command that fails, naming its
# README line, and past 10 minutes. It needs bash, curl, jq and git, and from
# source Go and Node.js with npm.
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
binary=""
readme="$root/README.md"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --binary | --readme)
      [ -f "${2:-}" ] || { echo "fresh-install: $1 needs a file" >&2; exit 2; }
      file="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
      if [ "$1" = --binary ]; then binary=$file; else readme=$file; fi
      shift 2
      ;;
    *) echo "usage: $0 [--binary FILE] [--readme FILE]" >&2; exit 2 ;;
  esac
done
cd "$root" || exit 1
tools="curl jq git"
[ -n "$binary" ] || tools="$tools go npm"
for t in $tools; do
  command -v "$t" >/dev/null || { echo "fresh-install: $t is not installed" >&2; exit 2; }
done

limit=600 # seconds, for the whole run
tmp="$(mktemp -d "${TMPDIR:-/tmp}/baton-fresh.XXXXXX")" || exit 1
chmod 700 "$tmp"
server="" running="" # the process groups of baton serve and of the command under way

stop() { # stop PID: ends that process group, by force after 5 s
  [ -n "$1" ] || return 0
  kill -TERM -- "-$1" 2>/dev/null
  for _ in $(seq 1 50); do
    kill -0 -- "-$1" 2>/dev/null || break
    sleep 0.1
  done
  kill -KILL -- "-$1" 2>/dev/null
  wait "$1" 2>/dev/null
}
cleanup() {
  local status=$?
  trap - EXIT INT TERM HUP
  stop "$running" 2>/dev/null
  stop "$server" 2>/dev/null
  chmod -R u+w "$tmp" 2>/dev/null
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'echo "fresh-install: interrupted" >&2; exit 130' INT
trap 'echo "fresh-install: stopped" >&2; exit 143' TERM HUP

redact() { sed -E 's/bt_[A-Za-z0-9_]+/bt_<redacted>/g'; }
fail() { # fail WORDS [OUTPUT FILE]
  echo "FAIL ($SECONDS s): $1" | redact >&2
  if [ -s "${2:-}" ]; then
    echo "--- its output, last 40 lines:" >&2
    tail -n 40 "$2" | redact >&2
  fi
  [ -z "$server" ] || kill -0 "$server" 2>/dev/null || { echo "--- the server has ended:" && tail -n 5 "$serving"; } | redact >&2
  exit 1
}
t0=0
ok() { # ok WORDS: one line for a step, with its seconds since the last
  printf '%4s s  %s\n' "$((SECONDS - t0))" "$1" | redact | cut -c1-150
  t0=$SECONDS
}

# The README's fenced blocks, one command a line: heading, the block's place
# under it, the README's line, the command (a line ended by \ joined to the
# next, the block's indentation taken off).
awk '
  { t = $0; sub(/^[ \t]+/, "", t) }
  t ~ /^```/ { fence = !fence; if (fence) { n[h]++; indent = length($0) - length(t) } next }
  !fence { if ($0 ~ /^#+ /) { h = $0; sub(/^#+ /, "", h) } next }
  t == "" { next }
  {
    if (buf == "") at = NR
    line = substr($0, indent + 1)
    if (line ~ /\\$/) { buf = buf substr(line, 1, length(line) - 1); next }
    print h "\t" n[h] "\t" at "\t" buf line
    buf = ""
  }' "$readme" >"$tmp/blocks"

# block HEADING PLACE START: prints the block's commands as LINE<tab>COMMAND.
# It fails unless the block begins with START and holds no comment.
block() {
  awk -F '\t' -v h="$1" -v n="$2" '$1 == h && $2 == n' "$tmp/blocks" | cut -f 3- >"$tmp/block"
  local first
  first=$(head -n 1 "$tmp/block")
  [ -n "$first" ] || fail "the README has no block $2 under \"$1\", where this script knows one that begins with: $3"
  case "${first#*	}" in
    "$3"*) ;;
    *) fail "README line ${first%%	*}: block $2 under \"$1\" is not the one this script knows, which begins with: $3
It begins with: ${first#*	}" ;;
  esac
  first=$(grep -E -m 1 '(	| )#' "$tmp/block") &&
    fail "README line ${first%%	*} holds a # comment: macOS's shell takes it as words when the line is pasted"
  cat "$tmp/block"
}
# last_block HEADING PLACE: fails when the heading holds a block after it.
last_block() {
  local more=$(awk -F '\t' -v h="$1" -v n="$2" '$1 == h && $2 > n { print $3; exit }' "$tmp/blocks")
  [ -z "$more" ] || fail "README line $more: a new block under \"$1\", which this script does not know"
}

port=""
for _ in $(seq 1 50); do
  p=$((20000 + RANDOM % 40000))
  case "$p" in *8080*) continue ;; esac
  (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null || { port=$p; break; }
done
[ -n "$port" ] || fail "no free port"
url="http://localhost:$port"
code="" # the enrolment code the next command needs

# A host is a home directory, and a terminal on it: its folder and PATH,
# which last from one command to the next.
host() { # host NAME [FOLDER PATH]
  host=$1
  mkdir -p "$tmp/home-$host" "$tmp/work" "$tmp/tmp"
  printf '%s\n%s\n' "${2:-$tmp/work}" "${3:-$PATH}" >"$tmp/terminal-$host"
}
clean=(LANG="${LANG:-C}" TMPDIR="$tmp/tmp" npm_config_update_notifier=false)
if [ -z "$binary" ]; then
  clean+=(GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)" npm_config_cache="$(npm config get cache)")
fi

# start LINE COMMAND: begins a README command on the host, its output in
# $out; filled in, with an emptied environment.
start() {
  cmd=$2
  cmd=${cmd//8080/$port}
  cmd=${cmd//"bt_e_…"/$code}
  case "$cmd" in
    "git clone https://"*) cmd="git clone '$tmp/baton.git'${cmd#*.git}" ;;
    *"baton serve "*) cmd="exec $cmd --listen 127.0.0.1:$port" ;;
  esac
  case "$cmd" in *…*) fail "README line $1 leaves something to fill in that this script does not know: $2" ;; esac
  out="$tmp/out-$1"
  local terminal="$tmp/terminal-$host"
  set -m # only here: a process group for cleanup to stop, and Ctrl-C stays this script's
  env -i HOME="$tmp/home-$host" PATH="$(sed -n 2p "$terminal")" "${clean[@]}" \
    bash -c 'cd "$1" || exit 1; eval "$2"; rc=$?; printf "%s\n%s\n" "$PWD" "$PATH" >"$3"; exit "$rc"' \
    baton-fresh "$(sed -n 1p "$terminal")" "$cmd" "$terminal" >"$out" 2>&1 </dev/null &
  running=$! && set +m
}
finish() { # finish LINE COMMAND: waits for it, and fails as it does
  while kill -0 "$running" 2>/dev/null; do
    [ "$SECONDS" -lt "$limit" ] || fail "past $limit s in README line $1: $2" "$out"
    sleep 0.1
  done
  wait "$running"
  local rc=$?
  running=""
  [ "$rc" -eq 0 ] || fail "README line $1 (exit $rc): $2" "$out"
  ok "README line $1: $2"
}
run_block() { # run_block HEADING PLACE START: runs a block's commands in turn
  local line command
  block "$@" >"$tmp/run" || exit 1
  while IFS='	' read -r line command <&3; do
    start "$line" "$command"
    finish "$line" "$command"
  done 3<"$tmp/run"
}

# web METHOD PATH [BODY] [CURL ARGS...]: a request as the web UI sends it.
csrf=""
web() {
  local method=$1 path=$2 data=${3:-} status
  shift $(($# > 2 ? 3 : 2))
  status=$(curl -sS -m 60 -o "$tmp/web" -w '%{http_code}' -b "$tmp/cookies" -c "$tmp/cookies" -X "$method" \
    -H "Origin: $url" -H 'Baton-Client: web' -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
    ${data:+--data-binary "$data"} "$@" "$url$path" 2>"$tmp/curl") || fail "$method $path got no answer: $(cat "$tmp/curl")" "$serving"
  case "$status" in 2??) ;; *) fail "$method $path answered $status" "$tmp/web" ;; esac
}
get() { jq -er "$1" "$tmp/web" || fail "the server's answer has no $1" "$tmp/web"; }
word_after() { grep -o -e "$1 [^ ]*" "$tmp/run" | head -n 1 | cut -d ' ' -f 2; } # a flag's value in the block to run

# add_agent HANDLE ROLE LABEL: Team's Add agent; sets code.
add_agent() {
  web POST /v1/agents "{\"idempotency_key\":\"fresh:$1\",\"handle\":\"$1\"}"
  web POST "/v1/workspaces/$key/members" "{\"idempotency_key\":\"fresh:$1:in\",\"handle\":\"$1\",\"access\":\"agent\",\"roles\":[\"$2\"]}"
  web POST "/v1/agents/$1/connections" "{\"idempotency_key\":\"fresh:$1:at\",\"host_label\":\"$3\",\"workspaces\":[\"$key\"],\"scopes\":[\"read\",\"write\",\"attach\"],\"responsible\":\"sam\"}"
  code=$(get .enrolment_code) || exit 1
  ok "web: Add agent $1 on $3"
}

# --- The quick start: build, serve.
title="Baton"
source="Quick start from source"
enrol="Enrolling an agent"
last_block "$title" 2
last_block "$source" 1
block "$title" 1 "git clone " >"$tmp/quick" || exit 1
block "$source" 1 "git clone " | cut -f 2 >"$tmp/again" || exit 1
cut -f 2 "$tmp/quick" | diff - "$tmp/again" >"$tmp/differ" || fail "the README's two quick starts give different commands" "$tmp/differ"
host person
if [ -n "$binary" ]; then
  cp "$binary" "$tmp/work/baton" && chmod +x "$tmp/work/baton" || fail "could not copy $binary"
else
  git clone -q --bare . "$tmp/baton.git" 2>"$tmp/differ" || fail "could not clone this repository" "$tmp/differ"
fi
serving="" # what baton serve prints
while IFS='	' read -r line command <&3; do
  case "$command" in
    "git clone "* | "cd web "* | "go build "*)
      [ -z "$binary" ] || { echo "   -    left out with --binary: README line $line: $command"; continue; }
      ;;
  esac
  start "$line" "$command"
  case "$command" in *"baton serve "*) ;; *) finish "$line" "$command"; continue ;; esac
  server=$running running="" serving=$out
  until curl -fs -m 5 -o "$tmp/page" "$url/"; do
    kill -0 "$server" 2>/dev/null || server="" fail "the server ended: README line $line: $command" "$out"
    [ $((SECONDS - t0)) -lt 60 ] || fail "no answer in 60 s from README line $line: $command" "$out"
    sleep 0.2
  done
  grep -q '<script' "$tmp/page" || fail "the server has no web UI: README line $line: $command" "$tmp/page"
  ok "README line $line: $command"
done 3<"$tmp/quick"
folder=$(sed -n 1p "$tmp/terminal-person")

# --- The setup link, as the page it opens sends it. The workspace's key is
# the one the README's commands use.
link=$(grep -o "$url/setup#bt_[A-Za-z0-9_]*" "$serving") || fail "baton serve printed no setup link" "$serving"
block "$enrol" 2 "baton session start " >"$tmp/run" || exit 1
role=$(word_after --role)
key=${role%%=*}
web POST /v1/setup "{\"handle\":\"sam\",\"display_name\":\"Sam\",\"password\":\"fresh-$RANDOM-$RANDOM-$RANDOM\",\"workspace_key\":\"$key\",\"workspace_name\":\"Project A\"}" \
  -H "Authorization: Bearer ${link#*#}"
csrf=$(get .csrf_token) || exit 1
ok "web: the setup link makes the operator and the workspace $key"

# --- The quick start's enrolment, in a second terminal in the same folder.
block "$title" 2 "./baton enroll --server " >"$tmp/run" || exit 1
label=$(word_after --host-label)
add_agent agent-1 "${role#*=}" "$label"
host first "$folder"
run_block "$title" 2 "./baton enroll --server "

# --- Enrolling an agent, steps 1 to 4, on a host of its own.
block "$enrol" 1 'export PATH=' >"$tmp/run" || exit 1
label=$(word_after --host-label)
add_agent agent-2 "${role#*=}" "$label"
host second "$folder"
run_block "$enrol" 1 'export PATH='
run_block "$enrol" 2 "baton session start "
run_block "$enrol" 3 "baton call ticket.create "
web GET "/v1/workspaces/$key/tickets"
[ "$(get '.tickets | map(.state) | join(" ")')" = ready ] || fail "step 4 left no ticket in ready" "$tmp/web"

# --- Or let the host ask: the request waits while the person approves it.
block "$enrol" 4 "baton enroll --request " >"$tmp/ask" || exit 1
IFS='	' read -r line command <"$tmp/ask"
host third "$folder" "$(sed -n 2p "$tmp/terminal-second")"
start "$line" "$command"
until asked=$(grep -E -o -m 1 '[A-Z]{4}-[A-Z]{4}' "$out" 2>/dev/null); do
  kill -0 "$running" 2>/dev/null && [ $((SECONDS - t0)) -lt 60 ] || fail "no code from README line $line: $command" "$out"
  sleep 0.2
done
asked=${asked%%[!A-Z-]*}
web GET "/v1/enrolment-requests?user_code=$asked"
id=$(get '.requests[0].id') || exit 1
web GET "/v1/enrolment-requests/$id"
approve=$(jq -c --arg c "$asked" '.request | {idempotency_key: "fresh:approve", expected_version: .version, user_code: $c, scopes,
  confirm: (["new_agent"] + (if .address_seen then [] else ["new_address"] end) + [.scopes[] | select(. != "read" and . != "write" and . != "attach")])}' "$tmp/web")
web POST "/v1/enrolment-requests/$id/approve" "$approve"
ok "web: the request is approved with the code its host shows"
finish "$line" "$command"

rest=$(awk -F '\t' -v h="$enrol" '$1 == h && $2 > 4 { last = $2 } END { print last - 4 }' "$tmp/blocks")
echo "ok: the README's first steps run as written ($SECONDS s in all; the $rest later blocks under \"$enrol\" are not run)"
