#!/usr/bin/env bash
# Shows that each invariant guard's test fails when the guard is switched off.
#
#   PG_BIN=... scripts/with-postgres.sh scripts/guard-check.sh
#
# It builds the test binaries with the guardtest tag, which reads
# SPIKE_GUARD_OFF (internal/guard), then runs each guard's test on each engine
# with that guard off and prints one line per case: what was expected, what
# happened, and the first failure message. A case expecting "pass" documents a
# guard that is redundant on that engine, or (S1, appendix G14) that either of
# two guards alone suffices; "any" records a case whose failure is rare. The script exits non-zero if any case differs
# from its expectation, or if a PostgreSQL case had no cluster to run on.
set -uo pipefail
cd "$(dirname "$0")/.."

bin=out/guardtest
mkdir -p "$bin"
go test -c -tags guardtest -o "$bin/core.test" ./internal/core || exit 1
go test -c -tags guardtest -o "$bin/httpapi.test" ./internal/httpapi || exit 1
go test -c -tags guardtest -o "$bin/store.test" ./internal/store || exit 1

status=0
# case EXPECT ENGINE GUARDS BINARY TEST[/SUBTEST]
case_() {
  local expect=$1 engine=$2 guards=$3 binary=$4 test=$5
  local pattern="^${test//\//\$/^}\$/^${engine}\$"
  local log got first
  log=$(SPIKE_GUARD_OFF="$guards" "$bin/$binary.test" -test.run "$pattern" -test.count=1 -test.timeout=300s -test.v 2>&1)
  if grep -q -- "--- SKIP: .*/${engine} " <<<"$log"; then
    got=skip
  elif grep -q -- "--- FAIL: .*/${engine} " <<<"$log"; then
    got=fail
  elif grep -q -- "--- PASS: .*/${engine} " <<<"$log"; then
    got=pass
  else
    got=none
  fi
  # Temporary directories (sockets, database files) are replaced by <tmp>, so
  # the output holds no local paths.
  first=$(grep -E '_test\.go:[0-9]+:' <<<"$log" | grep -v -E 'outcomes:|commands whose|end waited|woke |engine:|ended cancelled|the poll ended|took the lock in the order|waiter [0-9]: "[a-z]*" after [0-9.]+m?s$|beside 40 queued|COMMIT under a 300 ms' | head -1 |
    sed -E 's/^[[:space:]]+//; s#(/private)?(/var/folders|/tmp)/[^ :`)]*#<tmp>#g; s#(/Users|/home)/[^ :`)]*#<path>#g' | cut -c1-160)
  if [ "$got" = fail ] && [ -z "$first" ]; then
    first=$(grep -E 'panic:|FAIL' <<<"$log" | head -1 | cut -c1-160)
  fi
  local mark=ok
  if [ "$got" != "$expect" ] && ! { [ "$expect" = any ] && { [ "$got" = pass ] || [ "$got" = fail ]; }; }; then
    mark=MISMATCH
    status=1
  fi
  printf '%-8s | %-8s | expect %-4s | got %-4s | %-31s | %-50s | %s\n' "$mark" "$engine" "$expect" "$got" "$guards" "$test" "$first"
}

printf '%-8s | %-8s | %-11s | %-8s | %-31s | %-50s | %s\n' result engine expected got "guards off" test "first failure"

# Every guard on, under the test build: every test passes on both engines,
# and none is skipped.
baseline() {
  local binary=$1 log mark=ok
  log=$("$bin/$binary.test" -test.count=1 -test.timeout=600s -test.v 2>&1)
  local rc=$? passed skipped
  passed=$(grep -c -- '--- PASS' <<<"$log")
  skipped=$(grep -c -- '--- SKIP' <<<"$log")
  if [ "$rc" -ne 0 ] || [ "$skipped" -ne 0 ]; then
    mark=MISMATCH
    status=1
  fi
  printf '%-8s | %-8s | expect %-4s | got %-4s | %-31s | %-50s | %s\n' "$mark" both pass "$([ "$rc" -eq 0 ] && echo pass || echo fail)" "(none)" "all tests in $binary" "$passed passed, $skipped skipped"
}
baseline core
baseline httpapi
baseline store

# I3 and I9: the workspace lock. On SQLite the one writer connection and its
# gate also serialise writes, so the lock statement alone is redundant there;
# all three are switched off together.
case_ fail postgres lock core TestWIPUnderConcurrentClaims
case_ fail sqlite lock,single_writer,writer_fifo core TestWIPUnderConcurrentClaims
case_ pass sqlite lock core TestWIPUnderConcurrentClaims

# I5, S1 (G14): the lock and the unique index are each sufficient alone.
for e in sqlite postgres; do
  case_ pass "$e" lock core TestS1TwoSessionsRace
  case_ pass "$e" claim_index core TestS1TwoSessionsRace
done
case_ fail postgres lock,claim_index core TestS1TwoSessionsRace
case_ fail sqlite lock,single_writer,writer_fifo,claim_index core TestS1TwoSessionsRace

# SQLite's single writer: one connection under BEGIN IMMEDIATE, and the gate
# that queues writers in arrival order. Without the gate the writers are
# still serialised (correctness holds) but start in random order (latency).
case_ fail sqlite single_writer core TestSQLiteSettingsThroughGoDriver
case_ fail sqlite writer_fifo core TestWritersStartInArrivalOrder

for e in sqlite postgres; do
  case_ fail "$e" expire_once core TestExpiryRecordedOnce                      # I7
  case_ fail "$e" revoke_once core TestRevokedOnce                             # I7, A4: revocation recorded once
  case_ fail "$e" holder_session core TestRenewFromAnotherSessionRefused       # I6
  case_ fail "$e" holder_expiry core TestRenewAfterLeaseRefused                # I7: a dead claim stays dead
  case_ fail "$e" claim_version core TestTakeoverStaleVersion                  # I10 (claims)
  case_ fail "$e" claim_id core TestTakeoverStaleClaimID                       # I10 (claims): the id half
  case_ fail "$e" takeover_authority core TestTakeoverAuthorityBeforeVersion   # A4: who may take over
  case_ fail "$e" retry_result core TestTakeoverRetriedBySameSession          # A4: a retried takeover returns its result
  case_ fail "$e" retry_result core TestReleaseRetriedBySameSession           # A4: a retried release returns its result
  case_ fail "$e" row_version core TestVersionConflict                         # I10 (rows)
  case_ fail "$e" idem_lookup core TestIdempotentReplayAndKeyReuse             # I11
  case_ fail "$e" idem_hash core TestIdempotentReplayAndKeyReuse               # I11
  case_ fail "$e" idem_replay core TestIdempotentReplayAndKeyReuse             # I11: a committed retry replays
  case_ fail "$e" idem_recheck core TestInFlightDuplicate                      # I11, in flight
  case_ fail "$e" wip core TestWIPUnderConcurrentClaims                        # I9, at claim
  case_ fail "$e" wip core TestWIPAtTakeover                                   # I9, at takeover
  case_ fail "$e" session_recheck core TestSessionEndRace/ClaimRechecksSession # A4
  for op in claim.take claim.renew claim.release claim.takeover ticket.create summary.update; do
    case_ fail "$e" session_recheck core "TestEveryWriteRechecksSession/$op"   # step 5, at each write
  done
  case_ fail "$e" detach httpapi TestCancellationStress                        # client disconnects
  case_ fail "$e" panic_recover httpapi TestPanicAfterCancelIsCounted          # a panic is counted, client gone or not
  case_ fail "$e" commit_detach core TestWriteTimeout                         # the time-out never cancels COMMIT
  case_ fail "$e" timeout_busy core TestClassifyAfterTimeOut                   # after the time-out: 503, not 500
  case_ fail "$e" monotonic_now core TestNowAfterLockAndMonotonic              # G1
  case_ fail "$e" busy_timeout core TestBusyAfterLockTimeout                   # 1.3, 503 busy
  case_ fail "$e" busy_timeout core TestBusyBudgetQueuedWaiters               # 1.3, with writers queued
  case_ fail "$e" text_validation core TestNULAndInvalidUTF8Refused          # step 2: NUL, UTF-8, identifiers
  case_ fail "$e" feed_wake core TestLongPollCommitBetweenReadAndWait          # A9
  case_ fail "$e" feed_auth core TestLongPollEndsWithSession                  # A3: polls close with their session
  case_ fail "$e" feed_head core TestHeadSeqNeverBehindCursor                 # A9: head_seq never behind the cursor
  case_ fail "$e" chain_links core TestHashChainDetectsTampering              # I2: what the hash covers
  case_ fail "$e" chain_links core TestChainHashGoldenVector                  # I2, E7: the encoding
done

# Feed reads run detached from the caller. On PostgreSQL a cancelled query
# costs a connection; SQLite interrupts the query and keeps the connection,
# and only rarely surfaces the interrupt as a raw error (2 in 4,800 reads in
# the review), so the guard seldom shows there.
case_ fail postgres read_detach core TestCancelledReadsKeepConnections
case_ any sqlite read_detach core TestCancelledReadsKeepConnections # a raw SQLITE_INTERRUPT is rare

# 1.3: the budget bounds the whole wait. On PostgreSQL lock_timeout bounds
# each lock attempt only; SQLite waits in one place (the gate), so the guard
# cannot show there.
case_ fail postgres whole_budget core TestBusyBudgetQueuedWaiters
case_ pass sqlite whole_budget core TestBusyBudgetQueuedWaiters

# 1.3: reads take no locks and do not wait for writers. SQLite's readers
# always had their own pool, so the guard cannot show there.
case_ fail postgres read_pool core TestReadsDoNotQueueBehindWriters
case_ pass sqlite read_pool core TestReadsDoNotQueueBehindWriters

# The stress test also catches a COMMIT cancelled by the time-out on
# PostgreSQL (outcome unknown); on SQLite database/sql rolls back before
# COMMIT instead, which leaves nothing committed, so it passes there.
case_ fail postgres commit_detach httpapi TestCancellationStress
case_ pass sqlite commit_detach httpapi TestCancellationStress

# I22, G2: one server per database; the lock comes before migrating.
for e in sqlite postgres; do
  case_ fail "$e" instance_lock store TestSecondServerRefused
done

# A4: the session end's lock order matters on PostgreSQL. On SQLite every
# write transaction is serialised, so the order cannot be observed.
case_ fail postgres end_lock_order core TestSessionEndRace/EndWaitsForClaim
case_ fail postgres end_lock_order core TestSessionEndRace/MachineRevokedWhileClaiming
case_ pass sqlite end_lock_order core TestSessionEndRace/EndWaitsForClaim

exit "$status"
