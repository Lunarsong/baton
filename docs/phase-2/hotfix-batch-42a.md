# Hotfix batch 42a: server and test follow-ups

Branch `hotfix-batch-42a`, from 17415a8c (candidate-41, installed as 3c51a1b8). Six items from the coordinator, each product-wide, and three follow-ups (F1 to F3) the coordinator ruled on. The first lane did items 5, 6a and 6c, found item 1's premise false and could not reproduce item 6b's at light load. The second lane did items 2 and 3 and F1 to F3. The third lane did item 4 and the coordinator's rulings on the second lane's work: F2 analyzes only a database that holds events, F1's batched move read errors on a missing ticket, item 3's version is checked by the focus's checks; it reran the probe and ran the whole-package checks. Item 6b is left, by the coordinator's ruling.

## Premise (checked at 17415a8c)

1. **needs.get on PostgreSQL for an agent.** review41/c's probe (probe2.log) built 50 arcs of 10 steps, 5 tickets made each, all planned and held by impl-1, and timed needs.get at 329–369 ms as impl-1 on PostgreSQL, against 67–89 ms as coord-1 or lead. SQLite: 36–38 ms as impl-1 (probe1.log). Its parts are timed by `PartStarts` (internal/needs/export_test.go:47); the last part's time runs to the end of the HTTP reply.
2. **"1 ready ticket still offered".** `finishedExceptWords` (web/src/lib/arcs.ts:216) counts the rollup's `states.ready`. The rollup counts each direct child by state category (internal/ticket/rollup.go:100-110). Both offer queries skip a ticket with an open wait: `readyArcs` (internal/focus/claimcheck.go:414-417, and an active claim) and `readyMoves` (internal/focus/handlers.go:736-738, and a live claim). A ready child that waits is counted "still offered" and is not. Holds.
3. **Reopen with a full focus.** A reopen out of a done state places the arc at the top of Next (`arcPlace`, internal/ticket/place.go:94-95); `PlaceArc` (internal/focus/place.go:28-55) refuses any place that leaves the focus with problems, MaxArcs among them (internal/focus/validate.go:27, 52-54): 422 focus_invalid. Holds.
4. **The Lint page and the arc agent checks.** Only `ticket.AgentChecked` (internal/ticket/ask.go:232-257) inserts into `agent_check`. The arc checks of 41a reach agents through `AgentRefused` (internal/ticket/arcplan.go:154), which records nothing; `PlanWarnings` (transition.go:475) and `StepWarnings` (internal/item/steps.go:32) warn only. `countAgentChecks` files every code it does not know under Asks (internal/workspace/agentchecks.go:56-63), and the Lint page names three checks (web/src/pages/AdminLint.tsx:240-273). Holds.
5. **andList.** Three identical copies: internal/item/handlers.go:896, internal/ticket/maketickets.go:169, internal/decision/authority.go:71. internal/core/fit.go holds the text joiners and cutters (`KeyList`, `CutText`); all three packages import core. Holds.
6. (a) TestPanicAfterCancelIsCounted (internal/httpapi/panic_test.go:22) cancels the client after 10 ms while the hook sleeps 50 ms: under load the request can end before the handler reaches the write. Holds. (b) TestOccurrenceEventGoesWithItsRow (internal/redact/occurrence_test.go:33) builds a world (`apitest.New`) in each of its 12 subtests. Not reproduced: see Item 6b. (c) scripts/guard-check.sh kills a test binary's process group only in `stop_test` (:190-205); after a normal end `run_job` clears `tpid` and moves on. Holds.

## Item 1: the cost is the planner without statistics, not needs.get

**Premise false, so no fix.** The probe (hotfix-89-work/zz_probe42a_test.go.txt, out of the tree) rebuilt review 41c's world and timed each of needs.get's parts directly with a statement log, notice.For with a statement log, and needs.get over HTTP, on both engines.

- **Where the time goes.** On PostgreSQL, needs.get as impl-1 took 363–368 ms (medians of 7). Its parts took about 75 ms; the other ~290 ms came after them. That is `notice.For` (internal/notice/notice.go:158), which every reply to a session token holding claims carries (internal/httpapi/notices.go:50): 113 statements, 273–277 ms, for impl-1; 3 statements, 0.1 ms, for coord-1. VERIFIED (probe-before2.log).
- **Which statements.** Two of the behind reasons notice.For reads for the 50 held arcs: `itemsSettledUnmoved` (internal/ticket/behind.go:326), 158–161 ms, and `workingUnmoved`'s summary read (behind.go:283), 79–81 ms. The same reads in needs.get's own Check part, without the held list, took 10–23 ms. VERIFIED (probe-before2.log, probe-plan.log).
- **Why.** EXPLAIN ANALYZE of the item read (probe-plan.log:92-110) shows the planner's estimates at 1 row where the tables hold 500 items and 300 tickets: a nested loop over item_owner_state and ticket_parent, 25,000 rows removed by the join filter. The test world's tables were never analyzed. VERIFIED. The plan took 15.7 ms under EXPLAIN ANALYZE and 158 ms in notice.For; a generic plan of the prepared statement is the likely difference. INFERRED.
- **After ANALYZE, the same world, PostgreSQL only** (probe-analyze.log; SQLite was not rerun): needs.get on PostgreSQL as impl-1 12.7–13.5 ms, coord-1 5.4–5.5 ms, lead 10.6–10.9 ms; notice.For as impl-1 4.0–8.9 ms with no statement over 5 ms. VERIFIED.
- **Before, both engines, same world:** SQLite needs.get 16.4–16.6 ms as impl-1, 6.7–7.5 ms as coord-1, 11.9–13.1 ms as lead; notice.For 4.8–5.1 ms (probe-before2.log). PostgreSQL as above. VERIFIED.
- review 41c's probes built their worlds in about 40 s and measured at once, so their 346–376 ms came from the same unanalyzed tables. INFERRED. Nothing in Baton turns autovacuum off (grep of scripts, internal/testenv, hosting and docs), so a running server's autovacuum analyzes these tables within its one-minute naptime of a large change. ASSUMED for an installed server: not measured on one.

The fix is F2 (3787e6fb): a migration applied on PostgreSQL ends with ANALYZE, so a migrated server's planner has its tables' sizes at once; the timing probes analyze their worlds first (F3). The numbers before and after ANALYZE are above.

## F2: analyze after migrating

`Store.MigrateWithBackup` (internal/store/migrate.go) runs ANALYZE on PostgreSQL once `goose` has applied any migration (current version below target) to a database whose event table has rows. A database with no events (a new server's, and the test template) is not analyzed: statistics of empty tables (reltuples 0) tell the planner the tables stay empty as rows arrive, where a table never analyzed (reltuples −1) is sized by its pages, and autovacuum analyzes it once rows arrive (the coordinator's ruling: the second lane's unconditional ANALYZE made the test worlds slower). It covers `baton migrate` (internal/app/local.go) and a server's migrate on start (`store.Open`, internal/store/store.go:153), which both call it. Baton has no restore or bulk-import path that loads a database (`baton doc import` makes one document), so nothing else runs it.

SQLite does not: it has no autovacuum to refresh what ANALYZE stores, and its planner trusts sqlite_stat1's row counts whatever the tables grow to, so statistics taken at one migration would go stale until the next; without them SQLite's defaults favour index lookups, and the probe measured SQLite at 16 ms for needs.get on the unanalyzed world against PostgreSQL's 363 ms. The coordinator accepted this for that reason.

`TestMigrateAnalyzes` (internal/store/analyze_test.go), both engines: *empty*, a new database's migration leaves actor, ticket, event and item at `pg_class.reltuples` −1; *events*, a database migrated to the migration before the last, given one event and then migrated, has them all at 0 or more. SQLite has no sqlite_stat1 in either.

The test template is migrated with no events, so it is not analyzed, and a test world cloned from it starts never analyzed: the probe's PostgreSQL world read reltuples −1 for item, ticket and event after its build (probe-c.log, at the lane's tree). VERIFIED. A server's autovacuum analyzes a table after 50 rows and 10% change, so a new server is not left there. ASSUMED.

## F3: timing probes analyze first

`testenv.Analyze` (internal/testenv/testenv.go) runs ANALYZE on a PostgreSQL store, and nothing on SQLite, as F2. TestNeedsPartTimes (internal/needs/times_test.go) and the ready_for=me scale probe (internal/ticket/arcscale_test.go, BATON_MEASURE) call it once their world is built, before they time. Both are on demand; neither was run.

## F1: notice.For reads a fixed number of statements

The ~100 statements were `itemsUntouched` (internal/item/behind.go), a behind reason, reading per live hold its items' `MAX(touched_seq)` and then `changedSince`'s events and entries. It now reads the holds with each one's newest touch in one statement (a subquery per row) and every hold's changes in one more (`changedSince` over all holds after the oldest touch, each row kept for its own hold in Go). `mostBehind` (internal/notice/notice.go) read each flagged ticket's state move one by one; `stateMoves` reads them in one statement, and a flagged ticket the read does not find is an error wrapping sql.ErrNoRows, as each ticket's own read gave (`TestStateMovesMissing`, internal/notice, an internal test).

Probe 42a's world (50 arcs, impl-1 holding 50 tickets), third lane: before the batch (17415a8c, an exported copy of the tree) and now (cbbdc790), each built twice per run, unanalyzed and then with PROBE_ANALYZE (ANALYZE on both engines, SQLite's for comparison only), in two runs: probe-c.log, and probe-f.log with autovacuum off on the PostgreSQL world. notice.For as impl-1 is its third call; needs.get is the median of 7, impl-1, no section. VERIFIED (the logs):

| | before | now |
|---|---|---|
| notice.For statements | 113 | 14 |
| notice.For, SQLite | 6.4–17.8 ms | 1.7–3.7 ms |
| notice.For, SQLite after ANALYZE | 10.6–20.4 ms | 3.8–7.5 ms |
| notice.For, PostgreSQL unanalyzed | 281.8, 300.6, 303.6 ms | 273.9, 279.6, 784.0, 1402.6 ms |
| notice.For, PostgreSQL after ANALYZE | 4.1–4.4 ms | 2.5, 8.2 ms |
| needs.get, SQLite | 32.5, 42.7 ms | 8.2, 22.4 ms |
| needs.get, SQLite after ANALYZE | 66.2, 75.3 ms | 13.1, 29.2 ms |
| needs.get, PostgreSQL unanalyzed | 422.8 ms | 481.3, 1632.4 ms |
| needs.get, PostgreSQL after ANALYZE | 11.5, 12.5 ms | 8.0, 29.7 ms |

probe-c's first run before the batch is left out of the PostgreSQL unanalyzed rows: autovacuum analyzed that world while it was built (reltuples 368 for item; notice.For 20.6 ms, needs.get 56.8 ms). Every other PostgreSQL world read reltuples −1 before its own ANALYZE.

- **F1 alone.** Now, the test template is not analyzed (F2's ruling), so the unanalyzed world now differs from the one before only by the batch's code, F1 the part that reads here. The "now" columns are F1 alone for that world. INFERRED from the reltuples −1.
- **The unanalyzed PostgreSQL world is noisy, and not from F1.** Its notice.For is two behind reads that F1 does not change: `workingUnmoved`'s summary read took 79–313 ms and `itemsSettledUnmoved`'s item read 160–886 ms in the "now" runs (per-statement lines in both logs), against about 80 and 160 ms in probe-before2.log. Each is a nested loop that filters about 25,000 rows (Item 1), CPU-bound, so its time follows the machine's load (10–25 during these runs). INFERRED. The 784 and 1,403 ms runs are those two reads; the totals cannot separate F1's effect there. needs.get as coord-1 and as lead, which carries no notice.For and reads the same behind reasons in its Check part, took 88.4 and 91.8 ms before and 78.6 and 83.5 ms now on probe-f's unanalyzed worlds: no slower. VERIFIED.
- **F1's own statements**, PostgreSQL: the holds with each one's newest touch (the correlated subquery) 16.2–16.6 ms in probe-c's unanalyzed worlds and 38.4 and 111.8 ms in probe-f's, 0.28 and 0.92 ms after ANALYZE; the changes of every hold 0.4–2.4 ms, and 0.26 ms after ANALYZE. SQLite 0.10–0.18 ms and 0.37–0.69 ms. VERIFIED.
- The round trips saved show on a remote database, which these numbers do not measure. The read count no longer grows with the tickets held: `TestNoticeReadsFixed` (internal/notice) reads 17 statements for 2 held tickets and for 6.

## Item 2: the rollup counts what agents are offered

`ArcRollup.offered` (internal/api/focus.go): an arc's direct children in a ready or active state, of no arc type, with no open wait and no active claim, as the focus's claim check judges ready work (`readyArcs`, internal/focus/claimcheck.go:410-417). Two choices: an active claim, not readyMoves' live session and lease (handlers.go:736), as the claim check reads it; and direct children only, as the rollup's states count, where readyArcs walks down to the nearest listed arc. `arcRollup` (internal/ticket/rollup.go) reads it with the children, one EXISTS column, no new statement. TestRollupBudget's largest rollup carries it at 5 digits and stays within 800 bytes.

The Arcs page and Change focus word a finished exception by it: "1 ticket still offered", "Not offered" (`finishedExceptWords`, web/src/lib/arcs.ts). "ready ticket" became "ticket", since an active ticket nobody holds is offered too. e2e 217 and arcs.test.ts follow.

## Item 3: a reopen into a full focus

`arcPlace` sends a reopen as `ticket.PlaceReopened`; `PlaceArc` (internal/focus/place.go) places it at the top of Next as before, and when that leaves the focus naming more than 50 arcs (`ProblemTooManyArcs`) it keeps the reopen and places nothing (`notPlaced`): the reply's warnings carry `focus_full` ("The focus is full, so PA-51 is not placed; place it by hand."), and the move's command writes a focus version that changes nothing, its focus.changed payload naming the arc in `not_placed`, which `ChangeLine` words as a record, "PA-51 reopened while the focus was full, so it was not placed." (`NotPlacedLine`; the fold, N3). The web shows the warning's words in a toast (the fold, S1). `focus_after_approval` skips that event, as it names no `arc` or `place`. Any other problem still refuses the reopen, as before.

Checked after the reopen (the coordinator's self-attack 2): TestReopenIntoFullFocus runs every check of the focus group (focus replay, focus_valid, arc_state_known, focus_after_approval) on its world, and they pass on both engines. The whole `baton audit verify` (`World.Audit`) cannot run there: `arcIn` puts an arc in a state without its events, so the ticket replay check fails on the fixture, before and after this item. The only placer is `focus.PlaceArc` (`ticket.UsePlacer`, internal/app/app.go:92); no test registers one of its own, and the Placer's doc names the reopened and finished sections.

## Item 4: the arc checks are counted on the Lint page

`ticket.AgentWarned` (internal/ticket/ask.go) records an agent's kept write that the arc checks warned on in `agent_check`, once for each code, as `AgentChecked` records a kept warning (the insert is one helper, `recordAgentChecks`). It records only for an agent; a refused write never reaches it, since `AgentRefused` refuses first; it refuses nothing itself, so step_measure and the plan codes stay warnings where the checks say refuse. Where:

| Write | Codes | object | ticket_id |
|---|---|---|---|
| item.add, item.update (internal/item/handlers.go) | step_measure, done_when_pull_request, outside_tracker | item (the step) | the arc |
| ticket.create (and so item.make_tickets), ticket.update | outside_tracker | ticket | the ticket |
| an arc's move into plan review (transition.go) | plan_long, steps_alike, steps_without_tickets | plan | the arc |

An item.add that finds the same open step returns it and records nothing. `agent_check.counts` (internal/workspace/agentchecks.go) counts the step and plan codes under `plans` and outside_tracker under `trackers` (api.AgentCheckCount), both in the sort's total; a place of a step carries its `item` id. The Lint page's Agent checks panel (web/src/pages/AdminLint.tsx) has two more columns, "Steps and plans as tasks" and "Other trackers’ issues", whose places read "PA-3 · step" (to /t/PA-3#step-…), "PA-9 · title" and "PA-3 · plan"; its empty state and foot say so. The Plans column links its newest ten places, as every other count does: its five codes' places, up to ten each, were joined into up to 50 links, fixed at 5605e826 (review42/a). gen-api regenerated api/openapi.json and web/src/api/schema.d.ts.

`TestArcChecksCounted` (internal/ticket/arcplan_test.go), both engines: an agent's measured pull-request step, its step edit naming an issue, its ticket created and renamed with an issue in the title and its arc moved into plan review, with a plan_long and a steps_alike row written beside its steps_without_tickets (the fold, N1), count plans 5 and trackers 3, with their eight places; a person's warned step and the agent's refused create count nothing. AdminLintChecks.test.tsx covers the columns and the three new places.

## Item 5: one AndList

`core.AndList` (internal/core/fit.go, beside `KeyList`) replaces the three copies; its 14 callers in item, ticket and decision call it. The body is the same, so the words are byte-identical. `TestAndList` (internal/core/fit_test.go) pins its outputs; the packages' own tests that read these words pass unchanged.

## Item 6a: the panic test cancels after the handler starts

The hook closes `started` when ticket.create reaches its commit, then waits on `left`. The test sends the create in a goroutine, waits for `started`, cancels the client, waits for the client's reply (context.Canceled) and only then closes `left`, so the handler panics after the client has gone, every run. What it proves is unchanged: the panic is counted as an internal error, the write rolls back, and the server goes on serving.

## Item 6c: guard-check reaps a test binary's leftovers

`reap_test` sends KILL to the binary's process group once it has ended on its own, at both normal ends in `run_job`, as `stop_test` does after a stop.

Checked by hand: a throwaway package whose test starts `sleep 3141` in its own process group and returns, with one guard case. The script as it was left 2 sleeps (the all-guards-on run and the case); the new one left 0. Both printed "ok" for both lines and "every case as expected". The package and the old script copy were removed. VERIFIED (the run's output, in this lane's transcript; commands in Checks).

## Item 6b: the redact test is not slow

**Not reproduced at light load; left for the next lane.** On PostgreSQL the test took 6.85 s with every guard on (12 subtests, 0.45–0.82 s each; SQLite 2.25 s) at a load of about 18, and 6.39 s with `redact_occurrence_needs` off (every subtest failing as expected, 0.38–0.42 s each) at a load of about 7. VERIFIED (checks-a.log, redact-guardoff2.log). The 130 s came from a run this lane does not have, under load. Its 12 world builds (`apitest.New`, each a new PostgreSQL database, with commits flushed by fsync_writethrough) are the cost that grows under load, and the plausible source of it. INFERRED. A shared world needs each subtest's idempotency keys (`o:target`, `o:t`, `o:s`, …) and the target ticket made per subtest, since they repeat today. The coordinator ruled to leave it.

## Commits

- 0e2381fc: item 6c.
- 394e65e3: item 5.
- 5bd9ffc2: item 6a.
- 3787e6fb: F2. cc3af494: F3.
- e7a6fad8: item 3 (its API doc's generated files are in 863603b3).
- 863603b3: item 2, with api/openapi.json and web/src/api/schema.d.ts for items 2 and 3.
- bc78e4e7: F1.
- d2efcf27: F2 analyzes only a database that holds events (ruling).
- 7fd29d24: F1's move read errors on a missing ticket (ruling).
- 2d5e3732: item 3's checks after the reopen; the Placer's doc (ruling).
- 7b134a12: item 4, with api/openapi.json and web/src/api/schema.d.ts. cbbdc790: workspace names the arc codes itself, as it may not import ticket (TestImportGraph).
- This record (8504d3e9, d3400c11, 6c9f15c4, 0b815d32, 7b1e8866, 85198496).
- Review 42a's applied items: 46235a81, TestItemsUntouched's second hold (F1); 5605e826, the Lint page's Plans count links its newest ten places (item 4).
- The fold: d078be1d, N1; 22906bf2, N2; 43238e71, N3; f55facbe, S1; and its record.

## Checks

Third lane's checks (logs in hotfix-89-work), each VERIFIED:

| Check | Result | Log |
|---|---|---|
| go build ./...; go vet of store, notice, ticket, item, workspace, api; gofmt -l internal | clean | (run in the lane) |
| red runs and mutants of rulings 1 and 6 and item 4, then their tests with TestNoticeReadsFixed, TestReopenIntoFullFocus, TestReopenTopOfNext, TestArcPlanChecks, TestAgentStepRefused, TestAgentCheckCounts; both engines | red as under Red runs; green ok | red-c.log, green-d.log |
| scripts/gen-api.sh, scripts/check-api-drift.sh | regenerated; no drift, 187 operations | green-d.log |
| go test -count=1 -timeout 40m -p 4 of store, testenv, ticket, focus, api, needs, item, notice, app, identity, workspace; both engines (with-postgres, BATON_REQUIRE_PG=1) | all ok but app: TestImportGraph, workspace imported ticket; fixed in cbbdc790, then app, workspace and TestArcChecksCounted ok. store 63.7 s, testenv 18.3, ticket 741.8, focus 24.0, api 13.7, needs 383.4, item 169.4, notice 42.6, identity 396.9, workspace 127.4; after the fix app 140.6, workspace 147.1 | pkg-e.log, pkg-e2.log |
| internal/ticket against test-5-6a.log's 583.5 s | 741.8 s, run beside 10 packages at -p 4 where test-5-6a ran 5, at a load of 10–30: not F2's effect, which no longer reaches a test world (its template is not analyzed). INFERRED | |
| scripts/guard-check.sh of store, ticket, focus, api, needs, item, notice, app, identity, workspace (testenv has no guard cases) | 831 cases in 10 packages, every case as expected; 2 ok* (request_single_use), which fail first on a 500 by design; exit 0 | guard-f.log |
| web typecheck; vitest run --maxWorkers=2 under pipefail | typecheck exit 0; 196 files, 1,771 tests passed; vitest exit 0 | web-f.log |
| Playwright 217-arc-finished and 142-lint-agent-checks, one worker, desktop and phone, SQLite | 14 passed, 4 skipped (142's screens, BATON_SCREENS unset); exit 0 | pw-f.log |
| probe 42a before the batch and now, both engines, both worlds | as under F1 | probe-c.log, probe-f.log |

Second lane's checks (logs in hotfix-89-work), each VERIFIED:

| Check | Result | Log |
|---|---|---|
| go build ./...; go vet of store, testenv, ticket, focus, api, needs, item, notice; gofmt -l cmd internal | clean | (run in the lane) |
| TestRollupOffered, TestRollupBudget, TestReopenIntoFullFocus, TestReopenTopOfNext; TestMigrateAnalyzes; both engines (PostgreSQL 17) | ok | new-2-3-f2.log |
| TestNoticeReadsFixed; item's behind and untouched tests; both engines | ok | f1-check.log |
| scripts/gen-api.sh, scripts/check-api-drift.sh | regenerated; no drift, 187 operations | genapi-web.log |
| web typecheck; vitest | typecheck ok; arcs.test.ts 23 passed. The whole run's summary and exit are unknown: its output went through `tail` without pipefail, so the job's exit was tail's. Owed again | web-b.log |

Red runs (mutants-a.log, f1-check.log), each restored and proven with cmp: item 2 without `!k.withheld`, TestRollupOffered red (offered 4, want 2); item 3 without the full-focus branch, TestReopenIntoFullFocus red (422 focus_invalid); F2 without the ANALYZE, TestMigrateAnalyzes red (reltuples −1); F1 with `changedSince` per hold, TestNoticeReadsFixed red (17 and 21 statements). The web words: arcs.test.ts's new cases fail against the old function by reading (it counts states.ready). INFERRED, not run.

Tests added, all keep: TestRollupOffered, TestReopenIntoFullFocus (ticket), TestMigrateAnalyzes (store), TestNoticeReadsFixed (notice); arcs.test.ts's two cases changed.

First lane's checks:

| Check | Result | Log (hotfix-89-work) |
|---|---|---|
| go build ./..., go vet of core, item, ticket, decision, httpapi; gofmt -l cmd internal | clean; gofmt printed nothing (after gofmt -w on item/handlers.go) | build-vet-gofmt.log |
| go test -count=1 -timeout 40m core, item, ticket, decision, httpapi, both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1) | all ok: core 290.9 s, item 171.6 s, ticket 583.5 s, decision 384.3 s, httpapi 161.4 s | test-5-6a.log |
| TestPanicAfterCancelIsCounted -count=20, both engines | ok, 13.0 s | checks-a.log |
| scripts/guard-check.sh core, item, ticket, decision, httpapi (with-postgres) | 667 cases in 5 packages, every case as expected (panic_recover's two among them; the log keeps only the non-ok rows); 6 ok* that fail first on a 500 by design, as before; exit 0 | checks-a.log |
| guard-check hand check, old script against new | old left 2 `sleep 3141`, new left 0; both runs ok | guard-reap-check.log |
| gen-api, check-api-drift | not run: no API type or doc changed | |
| redact test, every guard on and with its guard off, both engines | 9.1 s and 7.8 s in all; PostgreSQL 6.85 s and 6.39 s | checks-a.log, redact-guardoff2.log |
| web | not changed | |

## Red runs

- 6c: the script as it was leaves the child alive (above).
- 6a: guard-check's `panic_recover` cases turn the test red on both engines with the new cancel (checks-a.log, every case as expected). The flake itself is a race under load and has no deterministic red run.
- 5: a refactor; the packages' own tests pass unchanged.
- F2's ruling: TestMigrateAnalyzes red against migrate.go as committed before (the empty case: reltuples 0, want −1); with the ruling, red under a mutant that skips the ANALYZE (the events case: −1). red-c.log.
- F1's missing ticket: TestStateMovesMissing red against notice.go as committed before (map[], nil error). red-c.log.
- 4: TestArcChecksCounted red with AgentWarned recording nothing (no agent counted), and red with the plan codes counted under asks (asks 1, plans 0). Each mutant restored and proven with cmp. AdminLintChecks.test.tsx's new cases fail against the old checkPlace by reading (it words every other place as a summary). INFERRED, not run.
- Item 3's checks after the reopen: a check, with no red run; they pass.

## Tests

- `TestAndList` (internal/core), keep: pins AndList's words; a refactor, so no red run (a missing helper does not compile).
- `TestPanicAfterCancelIsCounted` (internal/httpapi), changed, keep.
- `TestMigrateAnalyzes` (internal/store), rewritten with an empty and an events case, keep.
- `TestStateMovesMissing` (internal/notice, internal test), keep.
- `TestReopenIntoFullFocus` (internal/ticket), the focus's checks added, keep.
- `TestArcChecksCounted` (internal/ticket), keep.
- AdminLintChecks.test.tsx: a checkPlace case added and the panel case extended to the two new columns, keep.

## Not built, and why

- Item 6b, by the coordinator's ruling.
- A same-time comparison of the unanalyzed PostgreSQL world, before and now interleaved at a quiet load: its two unchanged behind reads vary 3 to 5 times between runs (F1), so the third lane's sequential runs cannot settle needs.get's total there. The analyzed worlds and SQLite settle it.

## Found

- F1 to F3 under Item 1.
- F4: needs.get's Check part for any agent (coord-1, with no claims) took about 72 ms on the unanalyzed world, 5 ms after ANALYZE; the same planner issue, nothing of its own.
- F5: a probe's PostgreSQL world built for longer than autovacuum's naptime can be analyzed while it is built (probe-c's first run before the batch: reltuples 368 for item), so an "unanalyzed" timing needs autovacuum off on the world's tables; the probe does so with PROBE_NO_AUTOVACUUM (hotfix-89-work/zz_probe42a_test.go.txt).
- F6: `doc/comments.go` records agent_check rows with object doc_comment, and `doc/proposed.go` with its own object, outside AgentCheckPlace's object enum; the Lint page words such a place as a summary. Not checked further.

## Fold

Review 42a (candidate-work/review42/a/VERDICT.md) passed the batch with 2 should and 6 nit findings, and applied 46235a81 and 5605e826. The coordinator ruled S1 and N1 to N3 into this fold, accepted N4, and left N5 and N6 as follow-ups. Each item is its own commit, red first (hotfix-89-work/fold-red.log), green after (fold-green.log, fold-green-pw.log).

- **S1, f55facbe: the web shows focus_full.** The arc page's Reopen… sends its move from `MoveDialog` (web/src/pages/arcs/ArcActions.tsx), not through MoveFlow, and read nothing of the reply; MoveFlow, the ticket page's, board's and peek's moves, toasted "moved" and dropped the warnings. Both now route the reply through `noteFocusFull` (web/src/lib/arcActions.ts), which shows the focus_full warning's words in an info toast, as `noteUnknownMentions` shows unknown_mention's beside the move's news. Vitest: arcActions.test.ts, three cases. Playwright 217's last test fills the focus to 50 arcs, reopens a done arc on its page, and wants the toast, the focus unchanged and the history line. Red: the toast missing (fold-red.log). Mutant: the `noteFocusFull` call taken out of `MoveDialog`, red on desktop on a fresh UI build at the toast; restored, cmp equal with HEAD (fold-mutants.log).
- **N1, d078be1d: TestArcChecksCounted counts plan_long and steps_alike.** It writes the arc's steps_without_tickets row again coded `ticket.WarnPlanLong` and `ticket.WarnStepsAlike` and wants plans 5 with their two places. Red with workspace's `"plan_long"` literal renamed (plans 4, asks 1); restored, cmp equal (fold-red.log).
- **N2, 22906bf2: an ANALYZE that fails is a warning.** `store.Options.Logger` (nil means `slog.Default`; app passes the server's log) takes a warning when the ANALYZE after a migrate fails, or the read of whether events are held; Migrate then goes on to the epoch, and the start with it. The `analyze_fails` subtest of TestMigrateAnalyzes (PostgreSQL) sends `ANALYZE no_such_table` through `SetAnalyzeSQL` (export_test.go) and wants Migrate done, the epoch set and the warning in the log. Red: Migrate failed with the error (fold-red.log). Mutant: the warning not logged, red on the log; restored, cmp equal (fold-mutants.log).
- **N3, 43238e71: the history records an unplaced reopen.** `ChangeLine` words it `NotPlacedLine`, "PA-51 reopened while the focus was full, so it was not placed."; the reply's focus_full warning keeps `NotPlacedWords`, the only one that says to place it by hand. TestReopenIntoFullFocus wants each. Red: the history's old words (fold-red.log).
- **Accepted (N4):** the rollup counts direct children only, and active claims rather than ready_for=me's live claims, up to the reaper's 15 s apart.
- **Follow-ups (N5, N6):** doc_comment and doc_proposal places on the Lint page need the comment's own link, a fold lane's work; the reaper's group kill after wait shares stop_test's window, no fix owed.

Checks after the fold's commits (hotfix-89-work), each VERIFIED:

| Check | Result | Log |
|---|---|---|
| go test -count=1 -p 4 of store, focus, ticket, workspace, needs, notice, entry, doc, decision, httpapi and app, both engines (with-postgres, BATON_REQUIRE_PG=1); app because N2 touches app.go | all ok: store 45.7 s, focus 21.8, ticket 719.8, workspace 106.2, needs 175.7, notice 30.1, entry 95.7, doc 197.5, decision 467.5, httpapi 104.9, app 213.6 | fold-gotest.log |
| scripts/guard-check.sh of the same 11 packages | 898 cases in 11 packages, every case as expected; 2 ok* (supersede_once, both engines), which fail first on a 500 by design; exit 0 | fold-guard.log |
| web typecheck; vitest run --maxWorkers=2 under pipefail | typecheck exit 0; 196 files, 1,774 tests passed; vitest exit 0 | fold-web.log |
| Playwright 217 and 142, one worker, desktop and phone, SQLite, fresh UI build | 16 passed, 4 skipped (142's screen captures, without BATON_SCREENS); exit 0 | fold-pw.log |

This closes review 42a's S2: entry, doc, decision and httpapi ran whole, with their guard cases, after every commit that reaches them.

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
