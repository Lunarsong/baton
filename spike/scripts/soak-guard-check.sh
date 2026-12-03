#!/usr/bin/env bash
# Shows which missing guards the soak's own assertions detect: it builds the
# soak with the guardtest tag and runs up to 1,000 rounds (full checks every
# 100) with one guard (or a set) switched off, printing whether the soak
# failed, after how many rounds, its throughput and lock-wait p99, and its
# first complaint.
#
#   PG_BIN=... scripts/with-postgres.sh scripts/soak-guard-check.sh
#
# Each case states what is expected: "fail" (the soak catches it), "pass"
# (it cannot: the case says why) or "any" (it may or may not within 1,000
# rounds; recorded, not required). The script exits non-zero if a case
# differs from its expectation.
set -uo pipefail
cd "$(dirname "$0")/.."
mkdir -p out
go build -tags guardtest -o out/soak-guardtest ./cmd/soak || exit 1

status=0
run() { # expect engine guards [soak flags...]
  local expect=$1 engine=$2 guards=$3
  shift 3
  SPIKE_GUARD_OFF="$guards" out/soak-guardtest -engine "$engine" -rounds 1000 -full-check-every 100 -out out/soak-guard.json "$@" >/dev/null 2>&1
  local rc=$?
  python3 - "$expect" "$engine" "$guards${*:+ $*}" "$rc" <<'EOF' || status=1
import json, re, sys
expect, engine, guards, rc = sys.argv[1:]
r = json.load(open("out/soak-guard.json"))
got = "pass" if r["pass"] else "fail"
first = (r.get("violations") or r.get("unexpected_errors") or r.get("internal_error_samples") or [""])[0].strip()
first = re.sub(r"[tcs]_[0-9a-f]{20,}", "<id>", first)[:130]
mark = "ok" if expect in ("any", got) else "MISMATCH"
rate = f"{r['requests_per_s_of_op_time']:,.0f}/s p99 {r['lock_wait_p99_ms']:.1f} ms"
print(f"{mark:<8} | {engine:<8} | off={guards:<35} | expect {expect:<4} | got {got} | exit={rc} | rounds={r['rounds']:<5} | {rate:<22} | {first}")
sys.exit(0 if mark == "ok" else 1)
EOF
}

printf '%-8s | %-8s | %-39s | %-11s | %-8s | %-6s | %-12s | %-22s | %s\n' result engine "guards off" expected got exit rounds "requests, lock p99" "first complaint"
for e in sqlite postgres; do
  run fail "$e" wip
  run fail "$e" session_recheck
  run fail "$e" expire_once
  run fail "$e" revoke_once
  run fail "$e" idem_lookup
  run fail "$e" idem_recheck
  run fail "$e" idem_hash
  run fail "$e" idem_replay
  run fail "$e" row_version
  run fail "$e" claim_version
  run fail "$e" claim_id
  run fail "$e" takeover_authority
  run fail "$e" retry_result
  run fail "$e" holder_session
  run any "$e" holder_expiry   # only through WIP: a dead claim renewed back to life
  run pass "$e" monotonic_now  # the soak's clock only moves forward
done
run fail postgres lock
run fail postgres lock,claim_index
run fail postgres end_lock_order
# SQLite's own write lock still serialises writes without the spike's: it
# refuses a contended write at once (SQLITE_BUSY), a busy appendix B does not
# give, since no lock wait passed its budget.
run fail sqlite lock,single_writer,writer_fifo,claim_index
# Without the arrival-order gate, database/sql hands the one writer connection
# to a random waiter: correctness holds, latency does not. Durable commits on
# macOS (fullfsync) dominate the latency, so the pair runs without them.
run pass sqlite "" -non-durable           # every guard on: the baseline
run pass sqlite writer_fifo -non-durable
exit "$status"
