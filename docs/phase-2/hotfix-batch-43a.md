# Hotfix batch 43a: the server part of R410 (BAT-D99 C)

Branch `hotfix-batch-43a`, from 002b310e (candidate-42). R410: an arc's state says what it waits on, and what changed since you looked. This batch is the server's part, product-wide, with no setting and no migration; the web lane, 43b, builds against its names: `ArcRollup.last_at`, and `since_seen.{count, keys, since_seq}` and `read_seq` on ticket.get. The design is Option C of the arc-hill decision ("What C reads and writes on the server").

## Premise (checked at 002b310e)

1. **last_at needs no new query.** `lastEventAt` (internal/ticket/rollup.go:150-167) already reads the newest event's time over the arc and its direct children, a claim's events and ticket.unblocked included; `arcRollup` used it only for Quiet. The API's times are int64 UTC milliseconds (`api.Changed.At`, internal/api/common.go:238). The rollup's budget is 800 bytes (`RollupMaxBytes`), measured at its largest by TestRollupBudget and `largestRollup` (arccut_internal_test.go). Holds.
2. **updated_seq is the change.** A ticket's updated_seq moves with its moves, entries and waits, never with a claim's events or ticket.unblocked (rollup.go:145-148); internal/claim writes no updated_seq. `ticket_parent` indexes (workspace_id, parent_id) (migration 08002). Holds.
3. **The marker exists.** read_marker's primary key is (actor_id, workspace_id, scope, object) (migration 08005). read_marker.set with scope ticket stores the ticket's id as object (internal/needs/marker.go:149-160), moves only forward under the guard read_marker_forward, and records no event (marker.go:42-48). Nothing set or read it before this batch. Holds.
4. **Both views of ticket.get carry the rollup.** The Arcs page calls the plain read (web/src/pages/arcs/data.ts:89, six at a time); the arc page reads its arc through `useTicket`, full with view=current (web/src/api/queries.ts:178). `buildCurrent` is shared with snapshot.get (internal/ticket/snapshot.go:123), so the viewer's own fields go in `getTicket`, not the builder. `as_of_seq` is the space's event sequence (read.go:221). Holds.
5. **Guards.** A read that tells its reader what changed carries a guard (snapshot_since, internal/ticket/guards.go:87, with cases in guardcases.txt). So since_seen gets one.

## Item 1: the rollup's last_at

`ArcRollup.last_at` is `lastEventAt`'s time, in UTC milliseconds, left out when the arc and its children have no event. It is the same on ticket.get and snapshot.get, which share `arcRollup`. At its largest, with last_at at 13 digits, the rollup is 768 bytes of its 800 (TestRollupBudget's log); `largestRollup` now sets last_at and offered, as TestRollupBudget does.

## Items 2 and 3: since_seen and read_seq

`sinceSeen` (internal/ticket/sinceseen.go) runs on both views of ticket.get, for a person (`core.KindHuman`) on an arc:
- `read_seq` is the space's event sequence at the read, the same number as `as_of_seq`, for the web to pass to read_marker.set with scope ticket.
- With a marker on the arc, `since_seen` is `{count, keys, since_seq}`: the arc and its direct children whose updated_seq is past the marker, their keys the newest change first (ties by number, newest first), at most `SinceSeenKeys` (20), and the marker itself. `keys` is always an array, `[]` at count 0.
- Neither for an agent, nor on a ticket that is no arc. With no marker on the arc, no since_seen.
- On view=current both are counted in the view's budget, before `fitView` cuts. snapshot.get carries neither.

The guard `arc_since_seen` (off: the marker is not read, so no since_seen) has a case on each engine against TestArcSinceSeen.

What counts: a move, an entry (a question among them) and a wait on the arc or a direct child. A claim's renewal does not. Neither does a grandchild's change or another ticket's. A new claim on a child with no assignee assigns the claimer, unless the workspace's assign_on_claim is false (internal/claim/take.go:173-183), and that assignment moves the child's updated_seq, so it counts, as "PA-8 was started by impl-3" counts in the design's world. TestArcSinceSeen takes its claim before the marker for that reason.

The marker's own rules are pinned by TestArcMarkerIsOwn: one marker per person and ticket, never moved back, and no event (the workspace's sequence is the same before and after read_marker.set).

Items 2 and 3 are one commit: one function returns both, and the test sets the marker from read_seq.

## Item 4: the cost

For a person on an arc, `sinceSeen` reads the marker by its primary key, and with one makes a single statement that counts and lists (`COUNT(*) OVER ()`, `ORDER BY updated_seq DESC, number DESC LIMIT 20`) over `(id = ? OR parent_id = ?)`, the shape `lastEventAt` reads. TestArcSinceSeenReadCost pins it through `ticket.SinceSeen` (export_test.go), which loads the space and the ticket through one queryer and counts sinceSeen's statements through another: 1 with no marker, 2 with one at 1 child changed and at 13, 0 for an agent and 0 on a ticket that is no arc.

## Commits

- c9ba993d: item 1, with its hunks of api/openapi.json and web/src/api/schema.d.ts.
- bf98eee4: items 2 and 3, with the rest of the generated files and the guard's cases.
- 516d7272: item 4.
- This record.

## Checks

Logs in hotfix-91-work. Each is VERIFIED. The peer's quiet window held every run from 12:04 to 14:00; the runs after it are at HEAD 516d7272.

| Check | Result | Log |
|---|---|---|
| go build ./...; go vet of ticket and api (and needs, before the window); gofmt -l internal | clean | (run in the lane) |
| the new tests and TestRollup*, TestArcQuiet*, both engines (before the commits' test-file split) | 34 passed | pg-new.log |
| scripts/gen-api.sh, then scripts/check-api-drift.sh at HEAD | regenerated; no drift, 187 operations | genapi.log, drift-head.log |
| go test -count=1 -timeout 40m -p 4 of ticket, needs, item, api, app and httpapi, both engines (BATON_REQUIRE_PG=1, with-postgres) | all ok: ticket 1482.2 s, needs 651.2, item 311.2, api 12.7, app 438.2, httpapi 307.5 | suites.log |
| scripts/guard-check.sh ./internal/ticket ./internal/api | 254 cases in 2 packages, every case as expected; ticket 601 and api 28 passed with every guard on, 0 PostgreSQL skipped; arc_since_seen red on both engines | guard.log |
| web | not changed; the generated schema.d.ts type-checks in gen-api | |

## Red runs

Logs in hotfix-91-work.
- Every new test red first on SQLite, with the API fields in and `sinceSeen` a stub returning nothing (red1.log): TestArcRollupLastAt (last_at 0), TestArcSinceSeen (read_seq 0), TestArcMarkerIsOwn (no since_seen), TestArcSinceSeenReadCost (0 reads, want 1 and 2).
- Item 2's mutant: the children's arm dropped, `(id = ? OR id = ?)`. TestArcSinceSeen red, count 1 with only the arc's key (mutant2.log). Restored, cmp equal.
- Item 4's mutant: one more read per key listed. TestArcSinceSeenReadCost red, 3 reads at 1 child and 15 at 13, want 2 (mutant4.log). Restored, cmp equal.
- The guard arc_since_seen: TestArcSinceSeen red with it off, on both engines (guard.log).
- Item 3: TestArcMarkerIsOwn pins read_marker.set's rules, which hold already; red only against the stub, for want of since_seen.

## Tests

- `TestArcRollupLastAt` (internal/ticket/rollup_test.go), keep.
- `TestRollupBudget` and `largestRollup`, last_at added, keep.
- `TestArcSinceSeen` (internal/ticket/sinceseen_test.go), keep: the guard's case.
- `TestArcMarkerIsOwn` (sinceseen_test.go), keep: read_marker.set's rules for scope ticket, which no test held before.
- `TestArcSinceSeenReadCost` (internal/ticket/sinceseencost_test.go), keep.

## Found

- `read_seq` equals `as_of_seq` on every read that has it; it is kept as the contract names it.
- The design's tip lists each changed ticket with its state ("PA-6 done · PA-8 waits on you"); since_seen gives keys only, as the contract says. The Arcs page reads no children, so the tip's states need a read of their own, or a later field.
- A new claim on an unassigned child counts as a change, through its assignment (Items 2 and 3). TestArcQuietReadsEveryEvent's comment says a claim's events leave the child's updated_seq; the claim's own events do, and with assign_on_claim (R367) the assignment that ends a claim on an unassigned ticket moves it. Not checked further.
- The OpenAPI generator types `keys` as `string[] | null`, as every Go slice without omitempty; the server always sends an array.

## Fold (review 43 round 1)
Written 2026-11-15 16:15 GMT. Review 43 (candidate-work/review43/VERDICT.md) found one should and one nit on the server; the web's items are in hotfix-batch-43b.md. The coordinator's rulings, each its own commit:
- **S1, a person's own changes are not "changed since you looked" (7d756a81).** `since_seen` leaves out a ticket whose newest change is the viewer's own: its statement joins the event at the ticket's updated_seq by its primary key (workspace, seq) and keeps only another actor's. It stays 2 statements (TestArcSinceSeenReadCost), and it counts a write from anywhere: the arc page, a child's page, Needs me, Decide, the board or the CLI. A ticket someone else changed and the viewer changed after is not counted. TestArcSinceSeen adds lead's own entry (not counted) and impl-1's (counted), which also shows that a person's event.actor_id is the id the marker's reader carries; the read-cost test's children are filed by dev-1, so lead's look counts them.
- **N5, the API doc (d4494048).** since_seen counts a move, an entry, an edit, a summary update, a parent change, an assignment (a first claim's among them), a question or a wait, never a claim's renewal, and leaves out a ticket whose last change is the viewer's own. `scripts/gen-api.sh` regenerated api/openapi.json and web/src/api/schema.d.ts.

Checks, at hotfix-batch-43b 59b44021 (the fold's head; the server has no change after d4494048):
- `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4` of ticket, api, app and httpapi, both engines: all ok; ticket 732.9 s, api 26.9, app 233.4, httpapi 181.9 (fold2-go.log).
- `scripts/guard-check.sh ./internal/ticket ./internal/api`: 254 cases in 2 packages, every case as expected; ticket 601 and api 28 passed with every guard on, 0 PostgreSQL skipped; arc_since_seen red on both engines (fold2-guard.log).
- `scripts/check-api-drift.sh`: no drift, 187 operations (fold2-drift.log).
- e2e 218 test 2 on SQLite (desktop and phone) and PostgreSQL (desktop): "2 changed since you looked", with lead's own change to a child left out (hotfix-batch-43b.md's checks).

| Test | Grade | Red run |
| --- | --- | --- |
| TestArcSinceSeen, lead's own entry and impl-1's | keep (changed) | fold-s1-mutant.log: the statement with no actor filter, red on both engines; green in fold-s1-green.log |
| TestArcSinceSeenReadCost, children filed by dev-1 | keep (changed) | none of its own: with lead filing them they were lead's own and left out, so the test changed with the rule |
| e2e 218 test 2's count | keep (changed) | fold-218-red.log, on the pre-fold server: "3 changed since you looked", lead's own change counted |

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
