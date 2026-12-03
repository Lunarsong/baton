# Candidate 42: hotfix batches 42a and 42b, merged

Candidate-42 is phase-2-build at 403aea24 (candidate-41, installed as 3c51a1b8, with its records and ruling R410) with the two hotfix batches merged, 42b first. Each batch's own record says what it built and how it was checked: hotfix-batch-42b.md (web follow-ups from reviews 40a, 40b and 41d: a closed exception is listed, never running; the Config page's Decisions line fits by width; the peek, the ticket stream and a proposal's head read again when they should) and hotfix-batch-42a.md (server and test follow-ups: ANALYZE after migrating, notice.For's fixed reads, the rollup's counts, a reopen into a full focus, the Lint page's arc checks, the guard check's reaping).

## What's merged

| Batch | Head | Merge | Conflicts |
|---|---|---|---|
| 42b | 1ee2727d (reviewed, folded, fold-checked) | 06391325 | none |
| 42a | 3e62cd8a (reviewed and folded; its fold is checked by this merge's review) | 002b310e | internal/focus/history.go, ChangeLine |

992a341d adds the fold check's test (1ee2727d) to 42b's Fold table.

gen-api after both merges: no change to api/openapi.json or web/src/api/schema.d.ts. check-api-drift: none, 187 operations.

## The conflict: ChangeLine

Both batches changed the head of `ChangeLine` (internal/focus/history.go):
- 42b (df359619) gave it a fourth argument, `closed`, the arcs closed now, which `history` reads once it has read the versions: an arc moved into a pause's exceptions that is closed "is listed inside" the paused arc, never running on.
- 42a (43238e71) made a version that names a reopen kept out of a full focus (`NotPlaced`) read `NotPlacedLine` alone: "PA-51 reopened while the focus was full, so it was not placed."

The merge keeps 42b's signature and puts 42a's early return first. Every caller already passed four arguments, so nothing else changed. A not-placed version lists no changes and names no arc, so `listedInside` reads nothing from it and the closed read is not made for it.

Both behaviours are pinned (h-history.log): TestReopenIntoFullFocus (internal/ticket, 42a) and TestHistoryListsClosedExceptions (internal/focus, 42b), each on SQLite and PostgreSQL 17, and TestChangeLine (internal/focus, 42b), which reads no database. Two mutants of the resolution, each restored from a copy before the next:
- the early return taken out: TestReopenIntoFullFocus red, the history's newest version had no words (m1-notplaced-red.log);
- `history` passing nil for `closed`: TestHistoryListsClosedExceptions red (m2-closed-red.log).

Playwright 217's last test (42a's fold, S1) reopens a done arc into a full focus and reads the toast and the history line; it passed on a fresh build, desktop and phone. No browser test reads a history line with a closed exception; 42b's words are pinned by the Go tests above.

## Checks (15 Nov 2026, at 002b310e)

992a341d, after it, changes 42b's record alone. The logs are in the merge lane's work folder (merge42). A peer's quiet window ran from 12:04 to 14:00; the runs marked "after the quiet window" started after it, and none ran during it.
- `go build ./...` and `go vet ./...`: ok (s1-vet.log, empty); `gofmt -l` of every tracked Go file: none; check-api-drift: none, 187 operations (s1-drift.log).
- `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4`, SQLite and PostgreSQL 17:
  - store, focus, workspace, needs, notice, item, entry, doc, decision and core: all ten ok (s2a-gotest.log);
  - ticket, httpapi and app, after the quiet window: all three ok (s2b-gotest.log).
- `scripts/with-postgres.sh scripts/guard-check.sh -j 4` of the same 13 packages, after the quiet window: every test with every guard on passed on both engines, no PostgreSQL subtest skipped (ticket 589, decision 305, doc 257, needs 248, core 191, workspace 147, entry 144, item 103, httpapi 83, app 58, focus 42, notice 42, store 29); 1,057 cases in 13 packages, every case as expected (s3-guard.log). Six cases are ok*, each a 500 its guardcases.txt comment names as the behaviour the guard prevents: core's read_time_out_busy (TestReadTimeOutIsBusy on PostgreSQL, TestReadErrLocks), text_validation on PostgreSQL and read_conn_lost_busy on SQLite, and decision's supersede_once on both engines. The batches' only changes in core and decision are 42a's item 5 (one `core.AndList`), away from those guards.
- `npm run typecheck` (tsconfig.json and tsconfig.node.json): exit 0. Vitest whole, `--maxWorkers=2`, under pipefail: 200 files, 1,798 tests passed (s4-web.log): candidate-41's 1,770 with 42a's 4 and 42b's 24.
- Playwright, one worker, the UI built fresh (BATON_E2E_BUILD=1), SQLite, desktop and phone, 142, 150, 151, 152, 157, 159, 204, 212 and 217: 86 passed, 4 skipped (142's screen captures, which run only with BATON_SCREENS) (s5-e2e-sqlite.log).

42a's fold commits and the runs here that reach them: f55facbe (S1, the web's focus_full toast): arcActions.test.ts in the vitest run and 217's last test; d078be1d (N1): TestArcChecksCounted in internal/ticket; 22906bf2 (N2, a failed ANALYZE is a warning): TestMigrateAnalyzes in internal/store, and internal/app; 43238e71 (N3): TestReopenIntoFullFocus, above.

## Found

- No browser test reads a focus history line with a closed exception, so 42b's "is listed inside" words in the history are pinned by the Go tests alone (TestHistoryListsClosedExceptions, TestChangeLine).
- Nothing else: the merge needed no fix beyond the conflict.

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
