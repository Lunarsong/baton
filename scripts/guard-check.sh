#!/usr/bin/env bash
# Shows that each behaviour's test fails when the guard that enforces it is
# switched off (plan section 9, in the spike's guard pattern).
#
#   PG_BIN=... scripts/with-postgres.sh scripts/guard-check.sh [-j N] [PACKAGE...]
#
# It discovers every guardcases.txt in the repository (outside spike/,
# node_modules/ and hidden directories, which go test ./... skips too, such
# as other checkouts' worktrees), one per package, whose lines read
#
#   EXPECT ENGINE GUARDS PACKAGE TEST
#
#   EXPECT  fail, pass (the guard is redundant there), or any (a failure that
#           is rare); or skip, with ENGINE postgres and GUARDS -, for a
#           PostgreSQL subtest the every-test run skips by design, which is
#           then not counted against it and runs no case; blank lines and
#           lines starting with # are ignored
#   ENGINE  sqlite, postgres, or none for a test with no engine subtests
#   GUARDS  comma-separated guard names, switched off together
#   PACKAGE the package, as ./internal/core
#   TEST    the test, and any subtest below the engine: TestX/sub runs
#           TestX/<engine>/sub (testenv.ForEach at the top of the test)
#
# It builds each package's tests with the guardtest tag, which reads
# BATON_GUARD_OFF (internal/guard), and runs every test of each package with
# every guard on, within check-all's go test timeout: all must pass, with no
# PostgreSQL subtest skipped, and a package that fails keeps its whole log
# beside the test binaries, its file named in its line. Then it
# runs each case with its guards off and prints one line per case: what was
# expected, what happened, and the first failure message. It exits non-zero
# if any case differs from its expectation, if a guard name is not declared
# in the package's test binary, or if a PostgreSQL case has no cluster
# (BATON_TEST_PG_URL, which scripts/with-postgres.sh sets). Naming packages
# limits the run to their cases.
#
# It runs N test binaries at a time: -j N, else GUARD_CHECK_JOBS, else the
# number of CPUs divided by 4, at least 1. The runs with every guard on start
# first, in package order, then the cases, in the order of the files and
# their lines, and the table prints in that order whichever finishes first.
# Each run is a process of its own, with its own environment and its own
# TMPDIR, removed after it; the cases of a package share its test binary, and
# PostgreSQL cases share the cluster (each test makes its own database, see
# internal/testenv). A case runs for at most GUARD_CHECK_CASE_TIMEOUT (a Go
# duration such as 300s or 10m, or a number of seconds; 900s when unset),
# after which its test binary stops with a panic.
#
# A case that fails as expected, but whose first failure is a 500 internal
# or a panic, is marked "ok*": the test may have failed on a server error
# rather than on the behaviour it checks. Such a case still counts as
# expected; review it (its guardcases.txt comment should say why).
set -uo pipefail
cd "$(dirname "$0")/.."

only=" "
njobs=${GUARD_CHECK_JOBS:-}
while [ $# -gt 0 ]; do
  case "$1" in
    -j)
      if [ $# -lt 2 ]; then echo "guard-check: -j needs a number of jobs" >&2; exit 2; fi
      njobs=$2
      shift 2
      ;;
    -j*) njobs=${1#-j}; shift ;;
    *) only="$only$1 "; shift ;;
  esac
done
if [ -z "$njobs" ]; then
  njobs=$(( $(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4) / 4 ))
  [ "$njobs" -ge 1 ] || njobs=1
fi
case "$njobs" in
  '' | *[!0-9]* | 0*) echo "guard-check: the number of jobs must be a whole number from 1: $njobs" >&2; exit 2 ;;
esac
case_timeout=${GUARD_CHECK_CASE_TIMEOUT:-900s}
case "$case_timeout" in
  *[!0-9]*) ;;
  ?*) case_timeout="${case_timeout}s" ;;
esac
duration='^([0-9]+(\.[0-9]+)?(h|m|s|ms))+$'
if ! [[ $case_timeout =~ $duration ]]; then
  echo "guard-check: GUARD_CHECK_CASE_TIMEOUT must be a duration such as 300s or 10m, or a number of seconds: $case_timeout" >&2
  exit 2
fi

go_timeout=${GUARD_CHECK_GO_TIMEOUT:-120m} # scripts/check-all.sh's, for the run with every guard on; a slow package's run may take longer
bin="$(mktemp -d "${TMPDIR:-/tmp}/baton-guardcheck.XXXXXX")"
mkdir "$bin/run" "$bin/res"
keep="" # set when a package's log is kept: the binaries go, the logs stay
trap 'if [ -n "$keep" ]; then rm -rf "$bin"/*.test "$bin/run" "$bin/res"; else rm -rf "$bin"; fi' EXIT

# The job slots: pids[k] is the process running in slot k, or empty, and
# slot_job[k] the index of its job.
pids=() slot_job=()
for ((k = 0; k < njobs; k++)); do pids[k]="" slot_job[k]=""; done

# stop stops the jobs running, and their test binaries; a job started in the
# background ignores SIGINT, so an interrupt reaches it only this way.
stop() {
  local k
  for ((k = 0; k < njobs; k++)); do
    if [ -n "${pids[k]}" ]; then kill -TERM "${pids[k]}" 2>/dev/null; fi
  done
  wait
}
trap 'stop; exit 130' INT
trap 'stop; exit 143' TERM

# Read every case, and the PostgreSQL subtests skipped by design.
cases=()
skips=()
while IFS= read -r file; do
  n=0
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    line="${line%%[[:space:]]#*}" # a trailing comment
    case "$line" in '' | '#'*) continue ;; esac
    read -r expect engine guards pkg test extra <<<"$line"
    if [ -z "${test:-}" ] || [ -n "${extra:-}" ]; then
      echo "$file:$n: want EXPECT ENGINE GUARDS PACKAGE TEST: $line" >&2
      exit 2
    fi
    case "$expect" in fail | pass | any | skip) ;; *) echo "$file:$n: EXPECT must be fail, pass, any or skip" >&2; exit 2 ;; esac
    case "$engine" in sqlite | postgres | none) ;; *) echo "$file:$n: ENGINE must be sqlite, postgres or none" >&2; exit 2 ;; esac
    if [ "$expect" = skip ] && { [ "$engine" != postgres ] || [ "$guards" != - ]; }; then
      echo "$file:$n: a skip line has ENGINE postgres and GUARDS -" >&2
      exit 2
    fi
    if [ "$only" != " " ] && [[ "$only" != *" $pkg "* ]]; then
      continue
    fi
    if [ "$expect" = skip ]; then
      # TestX/sub runs as TestX/postgres/sub.
      skips+=("$pkg ${test%%/*}/postgres${test#"${test%%/*}"}")
      continue
    fi
    cases+=("$expect $engine $guards $pkg $test")
  done <"$file"
done < <(find . -name guardcases.txt -not -path './spike/*' -not -path '*/node_modules/*' -not -path './.*' | sort)

if [ "${#cases[@]}" -eq 0 ]; then
  echo "guard-check: no cases found" >&2
  exit 2
fi

binname() { local p=${1#./}; echo "${p//\//_}"; }

# Build each package's test binary once.
pkgs=$(printf '%s\n' "${cases[@]}" | awk '{print $4}' | sort -u)
for pkg in $pkgs; do
  go test -c -tags guardtest -o "$bin/$(binname "$pkg").test" "$pkg" || exit 1
done

status=0
review=0
fmt='%-8s | %-8s | %-11s | %-8s | %-34s | %-58s | %s\n'
printf "$fmt" result engine expected got "guards off" test "first failure"

# The first failure of a -test.v log file, with temporary and home paths
# replaced, so the output holds no local paths: a panic first (a timeout's
# names the test running, another's the test that failed), then the first
# test that failed with no failing subtest and its first message line, else
# the first message line. Lines the tests log on success are skipped.
first_failure() {
  awk -v quiet='outcomes:|commands whose|writers that arrived|waiter [0-9]: "busy" after [0-9.]+m?s$|beside 40 queued|writers queued in|COMMIT under a 300 ms|reads ended cancelled|engine: |PASS [0-9]|SKIP [0-9]|[0-9]+ passed, [0-9]+ failed|tables compared' '
    /^=== (RUN|CONT|NAME|PAUSE) / { cur = $3; next }
    /^panic: / && pan == "" { pan = $0; pl = NR; if (nf) pin = "; in " fail[nf]; next }
    pan != "" && NR <= pl + 2 && /^\t\t[^\t ]/ && run == "" { run = "; running " $1; next }
    /^[[:space:]]*--- FAIL: / { fail[++nf] = $3; next }
    /_test\.go:[0-9]+:/ && $0 !~ quiet { mt[++nm] = cur; mm[nm] = $0; sub(/^[[:space:]]+/, "", mm[nm]) }
    END {
      if (pan != "") { print pan (run != "" ? run : pin); exit }
      for (i = 1; i <= nf; i++) {
        for (j = 1; j <= nf; j++) if (index(fail[j], fail[i] "/") == 1) break
        if (j <= nf) continue
        for (k = 1; k <= nm; k++) if (mt[k] == fail[i]) { print fail[i] ": " mm[k]; exit }
        print fail[i]; exit
      }
      if (nm) print mm[1]
    }' "$1" | sed -E 's#(/private)?(/var/folders|/tmp)/[^ :`)"]*#<tmp>#g; s#(/Users|/home)/[^ :`)"]*#<path>#g' | cut -c1-160
}

# The jobs, in the table's order: every package with every guard on, then
# each case with its guards off.
todo=()
for pkg in $pkgs; do
  todo+=("all $pkg")
done
for c in "${cases[@]}"; do
  todo+=("case $c")
done
total=${#todo[@]}

# result I GOT MESSAGE [SKIPPED] records job I's outcome, whole or not at all.
result() {
  printf '%s\n%s\n%s\n' "$2" "$3" "${4:-0}" >"$bin/res/$1.part" && mv "$bin/res/$1.part" "$bin/res/$1"
}

# stop_grace is how many seconds a test binary has to end after TERM before
# it gets KILL: a binary that catches TERM (one serving, under
# signal.NotifyContext) cannot hold a stop.
stop_grace=5

# stop_test stops the running test binary, tpid, and everything it started:
# its process group, whose id is its pid. TERM goes to the group; a watchdog
# sends KILL after stop_grace seconds while the binary has not ended; once it
# has, KILL goes to whatever of the group is left (a go or git it started).
stop_test() {
  [ -n "$tpid" ] || return 0
  local dog
  kill -TERM -- "-$tpid" 2>/dev/null
  (sleep "$stop_grace" && kill -KILL -- "-$tpid" 2>/dev/null) &
  dog=$!
  wait "$tpid" 2>/dev/null
  kill -KILL -- "-$tpid" 2>/dev/null
  kill -KILL -- "-$dog" 2>/dev/null
  wait "$dog" 2>/dev/null
  tpid=""
}

# reap_test kills what is left of the test binary's process group once the
# binary has ended on its own (a server or a go it started and left behind),
# as stop_test does after a stop.
reap_test() {
  [ -n "$tpid" ] || return 0
  kill -KILL -- "-$tpid" 2>/dev/null
  tpid=""
}

# run_job I runs job I, in the background: its test binary runs as a process
# of its own, in a process group of its own (job control), with its own
# TMPDIR and no standard input, and its log is read once it ends.
run_job() {
  local i=$1 tpid="" rc kind expect engine guards pkg test got first
  local log="$bin/run/$i.log" tmp="$bin/run/$i"
  set -m
  trap 'stop_test; exit 143' TERM
  mkdir "$tmp"
  read -r kind expect engine guards pkg test <<<"${todo[$i]}"
  if [ "$kind" = all ]; then
    pkg=$expect
    (cd "$pkg" && exec env TMPDIR="$tmp" BATON_REQUIRE_PG=1 "$bin/$(binname "$pkg").test" -test.count=1 -test.timeout="$go_timeout" -test.v) </dev/null >"$log" 2>&1 &
    tpid=$!
    wait "$tpid"
    rc=$?
    reap_test
    local passed skipped s expected=0
    passed=$(grep -c -- '--- PASS' "$log")
    skipped=$(grep -c -- '--- SKIP: .*/postgres' "$log")
    for s in ${skips[@]+"${skips[@]}"}; do
      if [ "${s%% *}" = "$pkg" ] && grep -F -q -- "--- SKIP: ${s#* } (" "$log"; then
        expected=$((expected + 1))
      fi
    done
    skipped=$((skipped - expected))
    got=pass
    first="$passed passed, $skipped PostgreSQL skipped"
    [ "$expected" -eq 0 ] || first="$first ($expected more, as its guardcases.txt expects)"
    if [ "$rc" -ne 0 ]; then
      got=fail
      first="$(first_failure "$log")"
      [ -n "$first" ] || first=$(grep -a -E 'panic:|FAIL|BATON_TEST_PG_URL' "$log" | head -1 | cut -c1-160)
      mv "$log" "$bin/$(binname "$pkg").log"
      first="$(binname "$pkg").log: $first"
    fi
    rm -rf "$tmp" "$log"
    result "$i" "$got" "$first" "$skipped"
    return
  fi

  local parts comps pattern="" leaf="" p esc
  IFS=/ read -r -a parts <<<"$test"
  comps=("${parts[0]}")
  if [ "$engine" != none ]; then
    comps+=("$engine")
  fi
  comps+=("${parts[@]:1}")
  for p in "${comps[@]}"; do
    esc=$(printf '%s' "$p" | sed 's/[][\.*^$+?(){}|]/\\&/g')
    pattern="${pattern:+$pattern/}^${esc}\$"
    leaf="${leaf:+$leaf/}$p"
  done
  first=""
  if [ "$engine" = postgres ] && [ -z "${BATON_TEST_PG_URL:-}" ]; then
    got="no cluster"
    first="BATON_TEST_PG_URL is not set; run under scripts/with-postgres.sh"
  else
    (cd "$pkg" && exec env TMPDIR="$tmp" BATON_GUARD_OFF="$guards" "$bin/$(binname "$pkg").test" -test.run "$pattern" -test.count=1 -test.timeout="$case_timeout" -test.v) </dev/null >"$log" 2>&1 &
    tpid=$!
    wait "$tpid"
    reap_test
    if grep -q -- 'names guards this binary does not declare' "$log"; then
      got="unknown guard"
      first=$(grep -a -- 'names guards this binary does not declare' "$log" | head -1)
    elif grep -F -q -- "--- SKIP: $leaf (" "$log"; then
      got=skip
    elif grep -F -q -- "--- FAIL: $leaf (" "$log"; then
      got=fail
      first=$(first_failure "$log")
      [ -n "$first" ] || first=$(grep -a -E 'panic:|FAIL' "$log" | head -1 | cut -c1-160)
    elif grep -F -q -- "--- PASS: $leaf (" "$log"; then
      got=pass
    else
      got=none
      first="no result for $leaf: $(grep -a -E 'panic:|FAIL|testing:' "$log" | head -1 | cut -c1-120)"
    fi
  fi
  rm -rf "$tmp" "$log"
  result "$i" "$got" "$first"
}

# print_line I prints job I's line and counts its outcome.
print_line() {
  local i=$1 kind expect engine guards pkg test got first skipped mark
  { IFS= read -r got; IFS= read -r first; IFS= read -r skipped; } <"$bin/res/$i"
  read -r kind expect engine guards pkg test <<<"${todo[$i]}"
  if [ "$kind" = all ]; then
    pkg=$expect
    mark=ok
    if [ "$got" != pass ] || [ "$skipped" != 0 ]; then
      mark=MISMATCH
      status=1
    fi
    if [ -e "$bin/$(binname "$pkg").log" ]; then
      keep=1
    fi
    printf "$fmt" "$mark" both "expect pass" "$got" "(none)" "every test in $pkg" "$first"
    return
  fi
  mark=ok
  if [ "$got" != "$expect" ] && ! { [ "$expect" = any ] && { [ "$got" = pass ] || [ "$got" = fail ]; }; }; then
    mark=MISMATCH
    status=1
  elif [ "$got" = fail ] && grep -q -E '500 internal|panic:' <<<"$first"; then
    mark='ok*'
    review=$((review + 1))
  fi
  printf "$fmt" "$mark" "$engine" "expect $expect" "$got" "$guards" "$test" "$first"
}

next=0 # the job whose line prints next
# print_ready prints the lines of the jobs done, in order, up to the first
# job not done.
print_ready() {
  while [ "$next" -lt "$total" ] && [ -e "$bin/res/$next" ]; do
    print_line "$next"
    next=$((next + 1))
  done
}

# reap frees the slots whose jobs have ended. A job that ended without a
# result (it was killed) gets one that says so, and counts as a mismatch.
reap() {
  local k j
  for ((k = 0; k < njobs; k++)); do
    [ -n "${pids[k]}" ] || continue
    j=${slot_job[k]}
    if [ ! -e "$bin/res/$j" ]; then
      if kill -0 "${pids[k]}" 2>/dev/null; then
        continue
      fi
      if [ ! -e "$bin/res/$j" ]; then
        result "$j" none "the run ended with no result"
      fi
    fi
    wait "${pids[k]}" 2>/dev/null
    pids[k]=""
  done
}

for ((i = 0; i < total; i++)); do
  while :; do
    reap
    print_ready
    free=""
    for ((k = 0; k < njobs; k++)); do
      if [ -z "${pids[k]}" ]; then free=$k; break; fi
    done
    [ -z "$free" ] || break
    sleep 0.1
  done
  run_job "$i" &
  pids[free]=$!
  slot_job[free]=$i
done
while [ "$next" -lt "$total" ]; do
  reap
  print_ready
  [ "$next" -ge "$total" ] || sleep 0.1
done
wait

printf '%d cases in %d packages; ' "${#cases[@]}" "$(wc -w <<<"$pkgs")"
if [ "$status" -eq 0 ]; then
  echo "every case as expected"
else
  echo "MISMATCH: see the lines above"
fi
if [ -n "$keep" ]; then
  echo "the whole log of each package that failed with every guard on is kept in ${bin##*/}, in the temporary directory"
fi
if [ "$review" -gt 0 ]; then
  echo "$review case(s) marked ok* failed first on a 500 internal or a panic: check that each shows its behaviour"
fi
exit "$status"
