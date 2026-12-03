#!/usr/bin/env bash
# Runs a command against a throwaway PostgreSQL cluster, then removes it.
#
#   scripts/with-postgres.sh go test ./...
#
# It runs initdb into a new temporary directory, starts the server on a free
# port with its socket in that directory, exports BATON_SPIKE_PG_URL, runs the
# command, and then stops the server and deletes the directory, even when the
# command fails or the script is interrupted. It exits with the command's
# status. Set PG_BIN to the directory holding initdb and pg_ctl if they are not
# on PATH (for example a Homebrew postgresql@17 keg's bin directory). On macOS
# the server flushes commits with fsync_writethrough (see below).
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: $0 command [args...]" >&2
  exit 2
fi

if [ -n "${PG_BIN:-}" ]; then
  PATH="$PG_BIN:$PATH"
fi
for tool in initdb pg_ctl; do
  command -v "$tool" >/dev/null || { echo "$0: $tool not found; set PG_BIN" >&2; exit 2; }
done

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

# Durable commits. On macOS fsync does not flush the drive's cache, and
# PostgreSQL's default there (open_datasync) does not either; only
# fsync_writethrough (F_FULLFSYNC) makes a commit survive a power loss.
# BATON_SPIKE_NONDURABLE=1 keeps the default, for comparison. PG_OPTS adds
# further server options.
durable=""
if [ "$(uname -s)" = Darwin ] && [ -z "${BATON_SPIKE_NONDURABLE:-}" ]; then
  durable="-c wal_sync_method=fsync_writethrough"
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
      -o "-p $port -k $dir -c listen_addresses=127.0.0.1 -c max_connections=200 $durable ${PG_OPTS:-}" start >/dev/null; then
    started=1
    break
  fi
done
if [ "$started" -ne 1 ]; then
  echo "$0: PostgreSQL did not start" >&2
  cat "$dir/server.log" >&2 || true
  exit 1
fi

export BATON_SPIKE_PG_URL="postgres://baton@/postgres?host=$dir&port=$port&sslmode=disable"
echo "with-postgres: $(postgres --version 2>/dev/null || echo PostgreSQL) on port $port, socket in a temporary directory${durable:+, $durable}" >&2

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
