#!/usr/bin/env bash
# Runs every check the slice has, the same as CI would (plan section 9),
# stops at the first failure, and prints a summary.
#
#   scripts/check-all.sh           every step
#   scripts/check-all.sh --quick   steps 1, 2 (SQLite only), 4 and 5
#
# .github/workflows/check-all.yml runs it on GitHub when started by hand
# (the owner's answer O2), with PG_BIN=/usr/lib/postgresql/17/bin.
#
# The steps:
#
#    1. gofmt -l is empty, and go vet ./... passes; scripts/with-postgres.sh
#       finds PostgreSQL as it should (its --self-test)
#    2. go test -race on both engines (BATON_REQUIRE_PG=1: a skipped
#       PostgreSQL subtest fails), the rename tool's tests and the tree and
#       residue name scans (tools/namescan) among them, then the API suite
#       again with BATON_APITEST_REAL=1, which builds every test world
#       through the real operations instead of inserting its rows; then
#       the fuzz targets of uploads' headers, metadata and archives and of
#       attachment references, 60 s each
#    3. the guard check: each guarded behaviour's test fails with its guard
#       switched off (scripts/guard-check.sh), on both engines, several test
#       binaries at a time (GUARD_CHECK_JOBS, default the number of CPUs
#       divided by 4; GUARD_CHECK_CASE_TIMEOUT, default 300s, limits a case)
#    4. the committed OpenAPI file and UI types match the registry
#    5. the UI: npm ci, type-check, unit tests, build, and the UI's own
#       guard cases
#    6. baton, built with the UI embedded; then the name scan of the built
#       bundle (tools/namescan's TestBundle), and the README's first steps
#       run as written with that binary (scripts/fresh-install.sh)
#    7. the Playwright tests against that binary, on SQLite, recording what
#       every page sent and showed, which tools/namescan's TestRecordedPages
#       then scans; then the on-demand screenshot pass (npm run e2e:screens),
#       on SQLite, as a step of its own (ruling R90), so a UI change that
#       leaves the screenshot spec stale fails here; then the Playwright
#       tests on PostgreSQL (the browsers are installed first; the download
#       is large). The pass's images go to BATON_SCREENS when it is set, and
#       otherwise to a temporary directory removed at the end
#    8. the demos (slice 1's, slice 2a's, slice 2b's, the slice 2b
#       follow-up's, slice 2c's, slice 4's, slice 2d's, slice 3's, the
#       arcs demo, the documents demo, then the find demo), on SQLite,
#       then on PostgreSQL; slice 4's also with the S3-compatible store
#    9. the soak, 1,000 rounds per engine
#   10. the find step's acceptance (find-step plan, appendix C): every
#       test of internal/similar with BATON_FIND_ACCEPT=1, which adds the
#       scale fixture's false refusals, on both engines
#   11. the names check, the built UI bundle included
#
# It needs Go, Node.js and npm, curl and jq, and PostgreSQL's initdb and
# pg_ctl: set PG_BIN to the directory holding them when they are not on
# PATH (each PostgreSQL step runs a throwaway cluster through
# scripts/with-postgres.sh). The names check exits 3 when no list of names
# is available (plan section 8), which is a warning here unless
# BATON_REQUIRE_NAMES=1, which the integrator and CI set.
set -uo pipefail
cd "$(dirname "$0")/.."

quick=0
for a in "$@"; do
  case "$a" in
    --quick) quick=1 ;;
    *) echo "usage: $0 [--quick]" >&2; exit 2 ;;
  esac
done

results=()
warnings=()
t_all=$(date +%s)

step() { # step NAME COMMAND...: runs it, records the result, stops on failure
  local name=$1
  shift
  local t0
  t0=$(date +%s)
  echo
  echo "== $name"
  if "$@"; then
    results+=("ok       $name ($(($(date +%s) - t0)) s)")
  else
    results+=("FAILED   $name ($(($(date +%s) - t0)) s)")
    summary
    exit 1
  fi
}

summary() {
  echo
  echo "Summary ($(($(date +%s) - t_all)) s):"
  printf '  %s\n' "${results[@]}"
  if [ "${#warnings[@]}" -gt 0 ]; then
    printf '  warning: %s\n' "${warnings[@]}"
  fi
}

fmt_and_vet() {
  local unformatted
  # Hidden directories (other worktrees, editor state) are skipped, as go
  # vet ./... skips them.
  unformatted=$(find . -name '*.go' -not -path './spike/*' -not -path '*/node_modules/*' -not -path './.*' -print0 | xargs -0 gofmt -l 2>&1)
  if [ -n "$unformatted" ]; then
    echo "gofmt -l lists:"
    echo "$unformatted"
    return 1
  fi
  go vet ./...
}

web_steps() {
  (cd web && npm ci --no-audit --no-fund && npm run typecheck && npm test && npm run build && npm run guard-check)
}

bin_dir=$(mktemp -d "${TMPDIR:-/tmp}/baton-check-all.XXXXXX")
trap 'rm -rf "$bin_dir"' EXIT
baton_bin="$bin_dir/baton"

soak() { # soak ENGINE: 1,000 rounds; the report's summary, or its failures
  local out="$bin_dir/soak-$1.json"
  if go run ./tools/soak -engine "$1" -rounds 1000 -out "$out" >/dev/null; then
    jq -c '{pass, engine, rounds, requests, commits, requests_per_s: (.requests_per_s_of_op_time | floor)}' "$out"
  else
    [ -s "$out" ] && jq '{violations, unexpected_errors}' "$out"
    return 1
  fi
}

names_check() {
  scripts/check-names --require-bundle
  local rc=$?
  if [ "$rc" -eq 3 ] && [ "${BATON_REQUIRE_NAMES:-}" != 1 ]; then
    warnings+=("the names check was skipped: no list is available (BATON_REQUIRE_NAMES=1 makes this a failure)")
    return 0
  fi
  return "$rc"
}

# 1. Formatting and vet, and how the PostgreSQL steps find PostgreSQL.
step "gofmt and go vet" fmt_and_vet
step "with-postgres.sh self-test" scripts/with-postgres.sh --self-test

# 2. Every Go test, on both engines (SQLite only with --quick). A
# package's tests may run longer than go test's default of 10 minutes:
# internal/ticket took 569 s under -race on both engines in one run, and
# timed out at 600 s in another, with other builds sharing the host.
go_timeout=120m
if [ "$quick" -eq 1 ]; then
  step "go test (SQLite)" env BATON_TEST_PG_URL= go test -count=1 -timeout "$go_timeout" ./...
else
  step "go test -race on both engines" env BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -race -count=1 -timeout "$go_timeout" ./...
  # The packages whose tests build worlds with apitest.New (plan section 9:
  # P11 re-runs the API suite on the real operations). Its cluster flushes
  # nothing (BATON_PG_FAST), as the guard check's: the same tests run above
  # on one whose commits last.
  step "API suite on the real operations, both engines" env BATON_APITEST_REAL=1 BATON_REQUIRE_PG=1 BATON_PG_FAST=1 scripts/with-postgres.sh \
    go test -count=1 -timeout "$go_timeout" ./internal/apitest ./internal/api ./internal/claim ./internal/decision ./internal/digest ./internal/entry ./internal/feed ./internal/identity ./internal/item ./internal/merge ./internal/needs ./internal/proposal ./internal/secevent \
    ./internal/ticket ./internal/wait ./internal/workspace
fi

# 2b. The fuzz targets: an upload's reading (decode) and the references in
# markdown (mdref), 60 s each, from their seeds. An input that reaches new
# code is kept as found (-fuzzminimizetime 1x): by default a worker spends up
# to 60 s shortening one, and tries nothing new meanwhile. One that fails is
# kept as found too; go test prints the -run that repeats it.
fuzz_targets() {
  go test -count=1 -run '^$' -fuzz '^FuzzRead$' -fuzztime 60s -fuzzminimizetime 1x ./internal/decode &&
    go test -count=1 -run '^$' -fuzz '^FuzzRefs$' -fuzztime 60s -fuzzminimizetime 1x ./internal/mdref
}
if [ "$quick" -eq 0 ]; then
  step "fuzz: uploads and references, 60 s each" fuzz_targets
fi

# 3. Each guard's test fails without it.
if [ "$quick" -eq 0 ]; then
  step "guard check" env BATON_PG_FAST=1 scripts/with-postgres.sh scripts/guard-check.sh
fi

# 4. The committed OpenAPI file and UI types match the registry.
step "API drift" scripts/check-api-drift.sh

# 5. The UI: install, type-check, unit tests, build, guard cases.
step "web: npm ci, type-check, unit tests, build, guard cases" web_steps

if [ "$quick" -eq 1 ]; then
  summary
  exit 0
fi

# 6. The binary, with the UI of step 5 embedded; and the bundle it embeds
# holds neither word the name scans look for.
step "build baton with the UI" go build -o "$baton_bin" ./cmd/baton
step "name scan of the built bundle" env BATON_REQUIRE_BUNDLE=1 go test -count=1 -run '^TestBundle$' ./tools/namescan
step "the README's first steps" scripts/fresh-install.sh --binary "$baton_bin"

# 7. Playwright, on SQLite, then on PostgreSQL.
step "Playwright: install the browsers" npm --prefix web run e2e:install
recorded="$bin_dir/recorded-pages.jsonl"
step "Playwright on SQLite" env BATON_BIN="$baton_bin" BATON_E2E_UI=direct BATON_E2E_ENGINE=sqlite BATON_RECORDED_PAGES="$recorded" npm --prefix web run e2e
step "name scan of the recorded pages" env BATON_RECORDED_PAGES="$recorded" go test -count=1 -run '^TestRecordedPages$' ./tools/namescan
# The screenshot pass, counted apart from the default run (ruling R90).
step "Playwright screens on SQLite" env BATON_BIN="$baton_bin" BATON_E2E_UI=direct BATON_E2E_ENGINE=sqlite BATON_SCREENS="${BATON_SCREENS:-$bin_dir/screens}" npm --prefix web run e2e:screens
step "Playwright on PostgreSQL" scripts/with-postgres.sh env BATON_BIN="$baton_bin" BATON_E2E_UI=direct BATON_E2E_ENGINE=postgres npm --prefix web run e2e

# 8. The demos, on each engine: slice 1's, slice 2a's, slice 2b's, the
# slice 2b follow-up's, slice 2c's, slice 4's on each store, slice 2d's,
# slice 3's, the arcs demo, the documents demo, then the find demo.
step "slice 1 demo on SQLite" demo/slice-1.sh --engine sqlite
step "slice 1 demo on PostgreSQL" scripts/with-postgres.sh demo/slice-1.sh --engine postgres
step "slice 2a demo on SQLite" demo/slice-2a.sh --engine sqlite
step "slice 2a demo on PostgreSQL" scripts/with-postgres.sh demo/slice-2a.sh --engine postgres
step "slice 2b demo on SQLite" demo/slice-2b.sh --engine sqlite
step "slice 2b demo on PostgreSQL" scripts/with-postgres.sh demo/slice-2b.sh --engine postgres
step "slice 2b follow-up demo on SQLite" demo/slice-2b-followup.sh --engine sqlite
step "slice 2b follow-up demo on PostgreSQL" scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres
step "slice 2c demo on SQLite" demo/slice-2c.sh --engine sqlite
step "slice 2c demo on PostgreSQL" scripts/with-postgres.sh demo/slice-2c.sh --engine postgres
step "slice 4 demo on SQLite" demo/slice-4.sh --engine sqlite
step "slice 4 demo on PostgreSQL" scripts/with-postgres.sh demo/slice-4.sh --engine postgres
step "slice 4 demo on SQLite with S3" demo/slice-4.sh --engine sqlite --storage s3
step "slice 2d demo on SQLite" demo/slice-2d.sh --engine sqlite
step "slice 2d demo on PostgreSQL" scripts/with-postgres.sh demo/slice-2d.sh --engine postgres
step "slice 3 demo on SQLite" demo/slice-3.sh --engine sqlite
step "slice 3 demo on PostgreSQL" scripts/with-postgres.sh demo/slice-3.sh --engine postgres
step "arcs demo on SQLite" demo/arcs.sh --engine sqlite
step "arcs demo on PostgreSQL" scripts/with-postgres.sh demo/arcs.sh --engine postgres
step "documents demo on SQLite" demo/docs.sh --engine sqlite
step "documents demo on PostgreSQL" scripts/with-postgres.sh demo/docs.sh --engine postgres
step "find demo on SQLite" demo/find.sh --engine sqlite
step "find demo on PostgreSQL" scripts/with-postgres.sh demo/find.sh --engine postgres

# 9. The soak, 1,000 rounds per engine.
step "soak on SQLite" soak sqlite
step "soak on PostgreSQL" scripts/with-postgres.sh bash -c "$(declare -f soak); bin_dir='$bin_dir' soak postgres"

# 10. The find step's acceptance, the scale fixture included, on both
# engines.
step "find acceptance on both engines" env BATON_FIND_ACCEPT=1 BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout "$go_timeout" ./internal/similar

# 11. The names check, the built bundle included.
step "names check" names_check

summary
exit 0
