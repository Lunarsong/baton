#!/usr/bin/env bash
# Runs a command against a throwaway PostgreSQL cluster, then removes it.
#
#   scripts/with-postgres.sh go test ./...
#   PG_BIN="$(brew --prefix postgresql@17)/bin" scripts/with-postgres.sh scripts/guard-check.sh
#
# It runs initdb into a new temporary directory, starts the server on a free
# port with its socket in that directory, exports BATON_TEST_PG_URL (the one
# variable the tests, the guard check and the demo read), runs the command,
# then stops the server and deletes the directory, also when the command fails
# or the script is interrupted. It exits with the command's status.
#
# It finds initdb and pg_ctl in PG_BIN when set; else on PATH; else in the
# directory pg_config --bindir names; else in the newest
# /usr/lib/postgresql/<major>/bin, where Debian and Ubuntu keep them off
# PATH (slice 2b follow-up plan, section 7). It names the version it uses,
# and refuses one older than PostgreSQL 15, the oldest the design supports
# (design 12). On macOS the server flushes commits with fsync_writethrough,
# the only setting there that makes a commit survive a power loss (design
# 1.3, G16); elsewhere it keeps PostgreSQL's default sync method.
# BATON_PG_NONDURABLE=1 keeps the default on macOS too, for comparison only.
# BATON_PG_FAST=1 flushes nothing to disk (fsync, synchronous_commit and
# full_page_writes off): the cluster is deleted at the end, so only a power
# loss, which ends the run anyway, could tell. It is for tests of what
# Baton does, which make and drop a database each and run about twice as
# fast; tests that measure time, and the soak, run without it.
# PG_OPTS passes further server options.
#
#   scripts/with-postgres.sh --self-test
#
# checks the search above against fake installations in a temporary
# directory, and exits non-zero if it picks the wrong one.
set -euo pipefail

# The oldest PostgreSQL major version Baton supports (design 12).
min_major=15

# pg_major DIR prints the major version of the initdb in DIR, or nothing.
pg_major() {
  "$1/initdb" --version 2>/dev/null | sed -nE '1s/^[^0-9]*([0-9]+).*$/\1/p'
}

# find_pg_bin prints the directory holding initdb and pg_ctl, and how it was
# found, as "DIR<TAB>HOW"; it fails, saying why, when there is none.
# BATON_PG_LIB_ROOT replaces /usr/lib/postgresql (the self-test's).
find_pg_bin() {
  local d best="" best_major=-1 major
  if [ -n "${PG_BIN:-}" ]; then
    printf '%s\tPG_BIN\n' "$PG_BIN"
    return 0
  fi
  if d=$(command -v initdb 2>/dev/null); then
    printf '%s\tPATH\n' "$(dirname "$d")"
    return 0
  fi
  if command -v pg_config >/dev/null 2>&1 && d=$(pg_config --bindir 2>/dev/null) && [ -x "$d/initdb" ]; then
    printf '%s\tpg_config --bindir\n' "$d"
    return 0
  fi
  for d in "${BATON_PG_LIB_ROOT:-/usr/lib/postgresql}"/*/bin; do
    major=${d%/bin}
    major=${major##*/}
    case "$major" in '' | *[!0-9]*) continue ;; esac
    if [ -x "$d/initdb" ] && [ "$major" -gt "$best_major" ]; then
      best=$d
      best_major=$major
    fi
  done
  if [ -n "$best" ]; then
    printf '%s\tthe newest of %s\n' "$best" "${BATON_PG_LIB_ROOT:-/usr/lib/postgresql}"
    return 0
  fi
  echo "initdb not found: not in PG_BIN, on PATH, in pg_config --bindir, or in ${BATON_PG_LIB_ROOT:-/usr/lib/postgresql}/*/bin; set PG_BIN to the directory that holds it" >&2
  return 1
}

# use_pg_bin finds the binaries, checks their version, and puts them first
# on PATH; it prints what it found as "MAJOR DIR (HOW)".
use_pg_bin() {
  local found dir how major
  found=$(find_pg_bin) || return 2
  dir=${found%%$'\t'*}
  how=${found#*$'\t'}
  for tool in initdb pg_ctl; do
    [ -x "$dir/$tool" ] || { echo "$tool not found in $dir ($how)" >&2; return 2; }
  done
  major=$(pg_major "$dir")
  if [ -z "$major" ]; then
    echo "$dir/initdb --version names no version" >&2
    return 2
  fi
  if [ "$major" -lt "$min_major" ]; then
    echo "PostgreSQL $major in $dir ($how) is older than $min_major, the oldest Baton supports; set PG_BIN to a newer one" >&2
    return 2
  fi
  PATH="$dir:$PATH"
  echo "PostgreSQL $major in $dir ($how)"
}

# self_test runs find_pg_bin and use_pg_bin against fake installations.
self_test() {
  local t fails=0 got real_sed real_dirname
  t="${TMPDIR:-/tmp}"
  t=$(mktemp -d "${t%/}/baton-pgfind.XXXXXX")
  trap 'rm -rf "$t"' RETURN
  real_sed=$(command -v sed)
  real_dirname=$(command -v dirname)
  mkdir -p "$t/tools" "$t/path"
  ln -s "$real_sed" "$t/tools/sed"
  ln -s "$real_dirname" "$t/tools/dirname"
  fake() { # fake DIR MAJOR: an initdb reporting MAJOR.1, and a pg_ctl
    mkdir -p "$1"
    printf '#!/bin/sh\necho "initdb (PostgreSQL) %s.1"\n' "$2" >"$1/initdb"
    printf '#!/bin/sh\nexit 0\n' >"$1/pg_ctl"
    chmod +x "$1/initdb" "$1/pg_ctl"
  }
  expect() { # expect NAME WANT COMMAND...: the command's output starts with WANT ("fail" for a refusal)
    local name=$1 want=$2
    shift 2
    if got=$("$@" 2>/dev/null); then :; else got=fail; fi
    case "$got" in
      "$want"*) echo "ok    $name: $got" ;;
      *) echo "FAIL  $name: got '$got', want '$want'"; fails=$((fails + 1)) ;;
    esac
  }
  fake "$t/lib/14/bin" 14
  fake "$t/lib/15/bin" 15
  fake "$t/lib/17/bin" 17
  mkdir -p "$t/lib/x17/bin" "$t/lib/9/bin"
  fake "$t/old/14/bin" 14
  fake "$t/pgc/bin" 16
  mkdir -p "$t/pgcfg"
  printf '#!/bin/sh\necho "%s"\n' "$t/pgc/bin" >"$t/pgcfg/pg_config"
  chmod +x "$t/pgcfg/pg_config"
  fake "$t/onpath" 17
  run() { # run PATH_DIRS LIB_ROOT PG_BIN FUNCTION
    env -i PATH="$1:$t/tools" BATON_PG_LIB_ROOT="$2" PG_BIN="$3" "$BASH" -c "$(declare -f pg_major find_pg_bin use_pg_bin); min_major=$min_major; $4"
  }
  expect "PG_BIN wins" "PostgreSQL 15 in $t/lib/15/bin (PG_BIN)" run "$t/onpath" "$t/lib" "$t/lib/15/bin" use_pg_bin
  expect "PATH before the rest" "PostgreSQL 17 in $t/onpath (PATH)" run "$t/onpath:$t/pgcfg" "$t/lib" "" use_pg_bin
  expect "pg_config --bindir" "PostgreSQL 16 in $t/pgc/bin (pg_config --bindir)" run "$t/pgcfg" "$t/lib" "" use_pg_bin
  expect "the newest of the library root" "PostgreSQL 17 in $t/lib/17/bin (the newest of $t/lib)" run "$t/path" "$t/lib" "" use_pg_bin
  expect "older than 15 refused" fail run "$t/path" "$t/old" "" use_pg_bin
  expect "none found" fail run "$t/path" "$t/none" "" use_pg_bin
  if [ "$fails" -gt 0 ]; then
    echo "with-postgres self-test: $fails failed"
    return 1
  fi
  echo "with-postgres self-test: every case as expected"
}

if [ "${1:-}" = --self-test ]; then
  self_test
  exit
fi

if [ "$#" -eq 0 ]; then
  echo "usage: $0 command [args...]" >&2
  echo "       $0 --self-test" >&2
  exit 2
fi

found=$(use_pg_bin) || { echo "$0: no usable PostgreSQL" >&2; exit 2; }
# use_pg_bin ran in a subshell: put its directory first on PATH here.
pg_dir=${found#PostgreSQL * in }
pg_dir=${pg_dir% (*}
PATH="$pg_dir:$PATH"

# Unix socket paths are limited to about 100 bytes, so use a short base when
# TMPDIR is long.
base="${TMPDIR:-/tmp}"
base="${base%/}"
if [ "${#base}" -gt 60 ]; then
  base=/tmp
fi
dir="$(mktemp -d "$base/baton-pg.XXXXXX")"

child=""
cleanup() {
  status=$?
  if [ -n "$child" ]; then
    kill -TERM "$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
  fi
  if [ -f "$dir/data/postmaster.pid" ]; then
    pg_ctl -D "$dir/data" -m immediate -w stop >/dev/null 2>&1 || true
  fi
  rm -rf "$dir"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

initdb -D "$dir/data" -U baton --auth=trust -E UTF8 --no-locale >"$dir/initdb.log" 2>&1 || {
  cat "$dir/initdb.log" >&2
  exit 1
}

durable=""
if [ "$(uname -s)" = Darwin ] && [ -z "${BATON_PG_NONDURABLE:-}" ]; then
  durable="-c wal_sync_method=fsync_writethrough"
fi
if [ "${BATON_PG_FAST:-}" = 1 ]; then
  durable="-c fsync=off -c synchronous_commit=off -c full_page_writes=off"
fi

# A free TCP port: try random ports until one is unused and the server starts.
port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
started=0
for _ in 1 2 3 4 5 6 7 8 9 10; do
  port=$(( 20000 + RANDOM % 40000 ))
  if port_in_use "$port"; then
    continue
  fi
  if pg_ctl -D "$dir/data" -l "$dir/server.log" -w -t 30 \
      -o "-p $port -k $dir -c listen_addresses=127.0.0.1 -c max_connections=300 $durable ${PG_OPTS:-}" start >/dev/null; then
    started=1
    break
  fi
done
if [ "$started" -ne 1 ]; then
  echo "$0: PostgreSQL did not start" >&2
  cat "$dir/server.log" >&2 || true
  exit 1
fi

export BATON_TEST_PG_URL="postgres://baton@/postgres?host=$dir&port=$port&sslmode=disable"
echo "with-postgres: $found, on port $port, socket in a temporary directory${durable:+, $durable}" >&2

# The command runs as a child that the script waits on, so a signal to the
# script stops it (and the cluster) at once rather than after the command.
set +e
"$@" &
child=$!
wait "$child"
status=$?
child=""
set -e
exit "$status"
