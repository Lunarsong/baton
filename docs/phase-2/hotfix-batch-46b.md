# Hotfix batch 46b: needs.get, notification.list and the digest find a workspace's rows by index on SQLite

Product-wide, no setting. Recorded 2026-11-16 05:27 GMT, on candidate-43 (89225ec8). The owner's needs.get was slow on the live instance: the server's slow-request lines put its median at about 2 s. A SQLite instance keeps no statistics (a copy of the live database has no `sqlite_stat1`), and without them SQLite's planner, given `ORDER BY seq` or an `OR` it cannot split, walked a workspace's every event, or every entry, to answer for a few rows. Now those reads find their rows by the indexes on an event's type or object, or on a ticket's entries. On a copy of the live data a person's needs.get takes 60 ms where it took 135, an agent's 29 where it took 67, and notification.list 2 where it took 17. Answers are unchanged.

## Premise (at 89225ec8)
- Check's event reads, `wait.Check`, decision's `checkEvents`, the claims' `stranded` and the arcs' `planners`, ordered by `e.seq`: SQLite read them as `SEARCH e USING INDEX sqlite_autoindex_event_1 (workspace_id=?)`, every event of each workspace in its scope, to skip a sort; the stranded claims' `OR` of two types did the same. On the copy the largest workspace has 12,844 events, 12,702 of them within Check's 30 days, so the `at` filter bounds nothing.
- Not moved (`internal/ticket/behind.go`): `heldSince`'s one `EXISTS` over a claim's own acts and its takeovers walked `sqlite_autoindex_event_1 (workspace_id=? AND seq>?)`, every event since the ticket entered its state, for each candidate entry and summary edit; the worked-on and hand-off reads walked `entry_decision (workspace_id=?)`, the workspace's every entry (3,369 in the largest); the claim flags (`claimflags.go`) grouped the workspace's every evidence and hand-off entry (`entry_ticket_seq (workspace_id=?)`).
- notification.list (`internal/needs/notify.go`, `ORDER BY seq DESC LIMIT`) walked a workspace's events by seq; the digest's lost claims (`internal/digest/digest.go`, `ORDER BY seq DESC`) walked its window by seq, a first digest's being every event.

## What changed
1. **Check's event reads** (28ac654e): `ORDER BY +e.seq` (`+seq` in `planners`), and the stranded claims' types as an `IN` list. They plan on `event_type` or `event_object`.
2. **Not moved** (e052c18c): `heldSince` reads a claim's acts by the claim, on `event_object`, in two `EXISTS`, its own acts and the takeovers that ended it; the takeovers' type is compared joined to an empty string, which keeps SQLite off `event_type`. The worked-on and hand-off reads take the tickets first (`ticket t CROSS JOIN entry e`; PostgreSQL reads a `CROSS JOIN` with its conditions in `WHERE` as a plain join) and each ticket's entries since it entered its state by `entry_ticket_seq`. The claim flags read each ticket's newest evidence and hand-off by the ticket (`entry_ticket_type_state`).
3. **notification.list and the digest** (b9cef249): `ORDER BY +seq DESC`; both plan on `event_type`.
4. **identity's refused pickups** (e487d7f5, from the review): Check's read of the refused pickups of the requests a person approved read the approved requests by `enrolment_request_state` and scanned `security_event` whole for each one. Now `enrolment_request CROSS JOIN security_event`, with `r.state || ''`, finds each request's security events by an automatic index on their credential, built only when the person approved a request. On the copy (3,088 security events, 15 approved requests), in Python's sqlite3 module, the statement takes 0.68 ms where it took 2.4 for the person who approved them, and 0.004 where it took 0.010 for a person who approved none, with the same rows; PostgreSQL reads it as a hash join on the credential.

No schema change, no migration, no API change.

## Numbers
HTTP, medians of 9 after 2 warm-ups, on a fresh copy of the 02:20 stopped backup; the 89225ec8 binary and this branch's build (b9cef249) in two interleaved rounds, load 7 to 8:

| Read | Before | After |
|---|---|---|
| A person's needs.get, all workspaces | 135.1, 133.3 ms | 59.9, 61.0 ms |
| The same, `fields=counts` | 130.6, 132.1 ms | 57.4, 63.2 ms |
| An agent's needs.get (3 workspaces, 65 counted) | 66.5, 79.5 ms | 29.0, 31.9 ms |
| The same, `fields=counts` | 63.4, 64.9 ms | 26.8, 29.1 ms |
| The person's notification.list | 16.6, 17.1 ms | 2.2, 2.7 ms |
| ticket.get, a ticket of 232 entries | 1.4, 1.4 ms | 1.7, 2.3 ms |

ticket.get's difference is within the noise of a 2 ms read: an earlier pair of rounds on another fresh copy gave 1.4 and 1.8 ms before, 1.8 and 1.7 after.

Both builds answered the same needs.get, the person's and the agent's, every field, and the same notification.list, in both rounds.

Statement by statement on the same copy, the largest workspace: the worked-on read 8.1 to 1.2 ms, the summary edits 4.1 to 0.8, the hand-offs 0.32 to 0.18, the claim flags 1.58 to 0.24, notification.list's read 6.1 to 0.03, a first digest's 5.6 to 0.01. In process, the person's Check part's statements summed 84.7 ms after item 1 and 33.7 after item 2. The first lane measured item 1 alone under load 16 to 20: the person's needs.get 307.7 and 287.6 ms before, 227.8 and 150.1 after.

## Verification standard
Each fix is pinned by a plan test, red before it and green after, on SQLite, whose plans follow the statement and not the data while it keeps no statistics. Both engines' go test of every package changed, and the guard check of them. The answers compared before and after on the copy.

## Commits
- 28ac654e needs: Check's event reads find events by their type or object; TestCheckEventsByIndex, TestArcStepsMovesByObject's second arc.
- e052c18c ticket: Not moved's reads by the ticket and the claim; TestNotMovedReadsByTicket.
- b9cef249 needs, digest: notification.list's and the digest's event reads by type; TestNotifyDigestEventsByType.
- e487d7f5 identity: Check's refused pickups find a request's security events by its credential; TestCheckSecurityEventsByCredential (red at 21e17cc3: the approved requests by state, then security_event scanned).

## Checks
- `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4`, PostgreSQL 17: at 28ac654e needs, claim, decision, wait and ticket; at b9cef249 the same and digest: all passed.
- `scripts/guard-check.sh` on needs, claim, decision, wait, ticket and digest, both engines: every test passed with every guard on (needs 257, claim 118, decision 305, wait 87, ticket 601, digest 19, no PostgreSQL test skipped), and all 767 cases were as expected. Four, supersede_once and wait_targets on each engine, fail first on a 500 internal with their guard off, in decision.answer and wait.add, writes this batch does not touch.
- The review, `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1`: item at 21e17cc3 (35 tests, every one passed); needs and identity at e487d7f5 (220 tests: 219 passed, TestNeedsPartTimes skipped on demand, no PostgreSQL test skipped).

## PostgreSQL
`+e.seq` runs there and sorts the few rows read (`Sort Key: ((+ e.seq))`); in the test world every Check event read, the Not moved reads (the `CROSS JOIN`, `type || ''` and the claim flags' subqueries) and notification.list's and the digest's reads find their events, entries and summaries by index scans: `event_object`, `event_type`, `entry_ticket_type_state`, `summary_pkey`; the claim flags' subqueries, on tables of a few rows, by `entry_decision` on the workspace, filtering the ticket and type. The tests log those plans and assert none: PostgreSQL chooses by its statistics, which autovacuum can gather on a test table mid-run, so an index choice on tables of a few rows could flip to a sequential scan, and the shapes take no index from it. On PostgreSQL the tests assert that every read runs and plans (CheckReads, NotifyReads and the EXPLAIN fail otherwise).

## Red runs
- TestCheckEventsByIndex before item 1: 6 Check reads walked the workspace's events; TestArcStepsMovesByObject: the planners read found an arc's moves by 0 object lookups.
- TestNotMovedReadsByTicket before item 2: 10 walks, 2 each: the worked-on read (its entries and heldSince's events), the summary edits (heldSince's events), the hand-offs (entries) and the claim flags (entries).
- TestNotifyDigestEventsByType before item 3: notification.list's read and the digest's, each on both workspaces, by `sqlite_autoindex_event_1`.

## Tests
- `internal/needs/eventplan_test.go`: TestCheckEventsByIndex, TestNotMovedReadsByTicket, TestNotifyDigestEventsByType, TestCheckSecurityEventsByCredential: keep. Each also fails when the read it pins is no longer made.
- `internal/needs/arcsteps_test.go`, TestArcStepsMovesByObject's second arc: keep.
- `internal/needs/export_test.go`, CheckReads and NotifyReads: keep, the tests' hooks.

## Found
- **`fields=counts` costs what the whole read does.** It already reads the Check rows without their words; the rest is needed for the count: every source's rows, folded to one a ticket, filtered by the person's marker at each line's end and grouped by agent and situation. A cheaper poll would take a count-only read for each of a person's 13 Check sources that keeps those rules, or a count kept per person and recomputed when a workspace's events move on or the clock ages a row (stale, hand-off and deadline rows age by time). Not small; not done.
- **The live log's slowness beyond the copy's is queueing, not a writer** (inferred). No request writes inside a read: when a session was last seen and a credential last used are kept in memory and written every 30 s (`internal/auth/touch.go`); in identifying a caller, only a wrong enrolment code's attempt is written at once. The log's 212 "read ran past the read limit" lines all carry `code=deadline`, no SQLite busy code; 166 fell in two hours of one night, 124 of them ticket.get, and its busiest minute has 214 slow lines, 120 of them ticket.get at a median of 2.7 s. ticket.get answers in about 2 ms on the copy, and the read pool holds 8 connections (`internal/store/store.go`), each of which a person's needs.get held for over 130 ms before this batch. What sent those bursts isn't in the log: slow lines name no caller. A follow-up could name the caller's kind on a slow line.
- **The refused pickups still scan `security_event` once a Check** (item 4), to build the automatic index, for a person who approved any request, as secevent's Check read scans it for every person: no index holds a security event's credential. An index on `security_event (credential_id, last_at)` would bound both reads to the person's credentials' rows; it is a migration. Not done.
- **Not moved's claim is not pinned by its answers:** `heldSince` counting any claim's acts on the ticket, not its own, passes every test in item, and the Not moved, Behind and Unmoved tests of needs, notice and claim, failing only TestNotMovedReadsByTicket's plan check; none of the Not moved tests ends a claim by a takeover. Not done.
- **Not hoisted:** `InStates`' `OR` of two types' states keeps SQLite off `ticket_state`; naming the states' union on its own would read a workspace's tickets in those states, about 0.1 ms a read on this data, across eight callers. Not done.

## Fold (the review's F1 and F2 and the live gap's evidence, 2026-11-16 10:53 UTC)
- **Whose claim counts for Not moved** (b91ad12a, the review's F1). TestWorkingUnmovedClaimSinceEntry (item) gains three cases, on both engines:
  - impl-1's claim, given up in backlog, while impl-2's claim takes and releases in ready: impl-1's note is not flagged;
  - impl-1's claim, taken over by the lead in backlog, whose claim is released in ready: not flagged;
  - impl-1's claim held into ready and taken over there: flagged, by impl-1.
  - Red: M2, heldSince's own acts matching any claim's on the ticket (`v.object_id IN (SELECT x.id FROM claim x WHERE x.workspace_id = c.workspace_id AND x.ticket_id = c.ticket_id)`), fails the first two cases on both engines. M3, the takeover's `EXISTS` dropped, fails the third.
- **`security_event` by credential** (19d466a5, the review's F2). Migration 11702 adds `security_event_credential` on `security_event (credential_id, last_at)`.
  - identity's refused pickups find each request's events in Check's window by it. On SQLite the plan is `SEARCH s USING INDEX security_event_credential (credential_id=? AND last_at>?)`, where it was `AUTOMATIC PARTIAL COVERING INDEX (credential_id=?)`. On PostgreSQL it is an index scan on the new index.
  - TestCheckSecurityEventsByCredential requires the index for that read; without the migration it is red. It logs both engines' plans for both reads.
  - The migration's SHA-256 is pinned in `released` now; `lastReleased` stays 11701 until the install. Earlier batches pinned theirs at the install.
  - On a `cp -Rp` copy of the 02:20 backup: `baton migrate --plan` listed 11702 alone, `baton migrate` applied it after copying the database, and `baton audit verify` verified every chain and every check.
- **secevent's Check read still reads `security_event` first on SQLite** (`SCAN s`): credential has no index on its connection. Its PostgreSQL plan uses the new index.
  - On the copy (3,084 security events, 570 credentials, 16 connections, all with one responsible person), timed in Python's sqlite3, with medians of 21:
    - the read as it is: 0.17 ms;
    - starting at the person: 0.68 ms;
    - the same statement, with an index on `credential (connection_id)` as well: 0.34 ms for the person responsible for every agent, and 0.003 ms for a person responsible for none.
  - So the read stays as it is. The second index is a schema choice; not done.
- **A slow request's line names its caller** (57220737; README 98c03ebf): `msg="slow request" op=… status=… ms=… workspace=… caller=… pool_ms=…`.
  - `caller` is one of:
    - person: a web session;
    - agent: an agent's session or connection token;
    - cli: a person's CLI session or personal token;
    - anonymous: no credential, one that identified nobody, a link, or an enrolment code or request.
  - `pool_ms` is how long the request's read transactions took to begin, which is the wait for a reader connection (on PostgreSQL, with `BEGIN`'s round trip). It does not count the reads that identify the caller, and a write's is 0.
  - core keeps both on a `core.RequestNote` that httpapi puts on the request's context.
  - Tests:
    - TestSlowRequestLine (httpapi) is red with the old line, and red with every caller a person (M4).
    - TestReadNotesPoolWait (core) is red when the wait is not noted (M5). It holds a one-connection pool for 200 ms.
- **Checks.** `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4`, on PostgreSQL 17 at 57220737: store, store/migrations, identity, secevent, needs, ticket, item, httpapi, app and core all passed. `scripts/guard-check.sh` on the same packages with guard cases: every test passed with every guard on (app 58, core 194, httpapi 83, identity 480, item 103, needs 260, secevent 24, store 29, ticket 601, with no PostgreSQL test skipped), and all 911 cases were as expected. Six are marked ok*, failing first on a 500 internal or a panic: read_time_out_busy (two), read_conn_lost_busy, text_validation and request_single_use (two), in core and identity. Their guardcases.txt comments say the 500 is the behaviour their guard keeps away.
- **Tests:**
  - TestWorkingUnmovedClaimSinceEntry's three cases: keep (merged into the test).
  - TestCheckSecurityEventsByCredential: keep.
  - TestSlowRequestLine's caller cases: keep.
  - TestReadNotesPoolWait: keep.

## Install

Installed with hotfix-batches 46a and 46b (candidate-44) as 0a550364 at 2026-11-16 15:55, applying migration 11702. The full check passed at 78023d84, in candidate-44 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,368 browser tests on SQLite and 1,367 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One PostgreSQL browser test failed to start its test server within 20 seconds; spec 221 then passed 28 of 28 alone on PostgreSQL.

It was rehearsed on a copy of live data (migration 11702 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
