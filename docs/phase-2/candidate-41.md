# Candidate 41: hotfix batches 41a to 41d, merged and reconciled

Candidate-41 is candidate-40 (34edacfa) with the four hotfix batches of R408 and R409 merged, six reconciliations between them, and one test for an edge the merge raised. Each batch's own record says what it built and how it was checked: hotfix-batch-41a.md (R408 part 1: agent checks for arc steps and other trackers, the default agent rules, How arcs work), 41b (R408 part 2: an arc's plan names a step with no ticket, and approving can make it), 41c (R408 part 3: Check's line for a building arc whose steps have no ticket) and 41d (R409: a finished arc leaves the focus by itself, Finished recently).

## What's merged

| Batch | Merge | Conflicts |
|---|---|---|
| 41d | d10664e8 | none |
| 41c | 80531b38, then 038dc9b2 | none; 038dc9b2 renames 41c's spec to 216-check-arc-steps, as 41b's arc page spec keeps 215 (41c's record names 216; its logs keep their pw-215 names) |
| 41b | 8da48cf0 | internal/ticket/guardcases.txt: both batches' cases kept |
| 41a | 0a76619d, then 44e753d8 | guardcases.txt, both kept; internal/workflow/config.go, 41a's AgentChecks beside 41d's ArcFinished. 44e753d8 brings 41a's fold check (00a6c993, 6c9aae82, e8179e0e, b3dfc296), clean |

check-api-drift after each merge: none, 187 operations.

## Reconciliations

Each is its own commit, red without it and green with it on SQLite and PostgreSQL 17 unless it says otherwise; the logs are in the merge lane's work folder (merge41).

- **(a) e701c475: item.make_tickets and an agent's refused title.** create's Load reads the title's warnings and an agent's refusal into its target, as ticket.create reads them, and create's Apply refuses before any write. make_tickets names each title-refused step in its one refusal ("Step N: …", field title): the titles alone, or appended to a refusal for a field. Each ticket's warnings come back under its place in `tickets` (`tickets[1].title`). `outside_tracker` is in make_tickets' declared errors; before it, an agent's refused title was answered 422 `outside_tracker`, a code item.make_tickets did not declare, which the server counts as undeclared and a test build fails as an internal error (apitest words it "answered 1 requests with 500 internal"). Test: TestMakeTicketsTitleOutsideTracker (an agent refused; an agent refused with a field; a person warned). a-red.log, a-green.log.
- **(b) 3219086a: the goal of a ticket made from a step.** Where the workspace's first state requires summary.goal, make_tickets gives each ticket its step's text as its goal, as `baton step ticket` does; a refusal for other fields then says the ticket would have "its title and goal alone, both its step's text". The web's firstStateNeeds leaves summary.goal out. register.go's summary and the API reference row say so; gen-api. Tests: TestMakeTicketsRefusedOnce case goal_and_field, TestMakeTicketsGoalFromStep, arcPage.test.ts. b-red.log, b-green.log, b-vitest.log.
- **(c) no code: making a step's ticket "once".** item.make_tickets skips a step that has any ticket made from it, so a second call makes none. `baton step ticket` does not skip: it makes the ticket asked for, and the same command again returns the first ticket by its idempotency key (agent, type, title and goal, for 7 days); another type or title is a ticket of its own. Both are tested: TestMakeTicketsFromSteps and TestStepTicket.
- **(d) e82c0d40: a closed arc.** closedCategory() is shared by arcClosed and makeTarget.closed(); make_tickets refuses a done or dropped arc before any create Load, so fromItemCheck never adds a second refusal (it sees only open steps of open arcs). Test: TestMakeTicketsOnClosedArc pins one violation with no field. d-red.log (mutant closed() false), d-green.log.
- **(e) 3e3c578c: the move on an agent's Check line.** The agent's own steps_without_tickets row moves with `baton step ticket ARC <step> --title "…"` alone. With ticket.create's form beside it, the row passes its 360-byte budget and its `what` is cut (TestArcStepsRowSize red); the API form stays in the plan warning, arc_guide and the CLI's help. 41c's record says so. e-red.log, e-green.log.
- **(f) a46b9088: CheckRowView's hooks.** useConfig sits above its three early returns, read only for plain rows. Test: CheckRowHooks.test.tsx, a plain row drawn again as a group line; without the change the config read's effect leaked (live 1 after unmount). f-red.log, f-green.log.

## The longest step (7ef826bd)

A step's text is at most 200 characters (item.add and item.update), a ticket's title at most 200 and a goal at most 300, each counted in characters. So a goal filled from a step's text always fits: through `baton step ticket`, whose request the server checks against those limits, and through item.make_tickets, which builds each ticket.create request itself, so the request limits are not applied there. TestStepTicket makes a ticket from a step of 200 two-byte characters with no `--goal` and reads the step's text back as the goal. Red with the goal's limit set to 150 (`400 validation_failed: summary.goal: max length 150`, i3-red.log); green on both engines (i3-green.log).

## Checks (14 Nov 2026, at 7ef826bd)

- `npm run typecheck`: exit 0 (s1-typecheck.log).
- `go build ./...`, `go vet ./...`: ok; `gofmt -l`: none; check-api-drift: none, 187 operations (s1-go.log).
- `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4` of internal/ticket, item, needs, focus, workflow, workspace, identity, api, app and cli, SQLite and PostgreSQL 17: all ten ok (s2-gotest.log).
- `scripts/with-postgres.sh scripts/guard-check.sh ./internal/ticket ./internal/item ./internal/needs ./internal/focus`, PostgreSQL 17: every test with every guard on passed on both engines (ticket 580, needs 248, item 103, focus 39, none skipped); 432 cases in the four packages, every case as expected (s3-guard.log).
- Vitest, `--maxWorkers=2`: 196 files, 1,770 tests passed (s4-vitest.log).
- Playwright, one worker, the UI built fresh: SQLite, desktop and phone, 12, 143, 150, 152, 154, 155, 164, 201, 204, 214, 215, 216 and 217: 100 passed (s5-e2e-sqlite.log); PostgreSQL 17, desktop, 215, 216 and 217: 13 passed (s5-e2e-pg.log).
- Approval pictures, Today (candidate-40) beside Built (candidate-41), at 1280 and 390: merge41/shots, INDEX.md.

## Found

- The API reference's error codes (appendix B) had no row for `outside_tracker` or `done_when_pull_request`, and `ticket_closed`'s row named a claim, takeover or wait, not item.make_tickets. The merge's review added both rows and named item.make_tickets (d47fd23d, 468b8229).
- 41c's record's "Not built" says a person who plans an arc gets no Check line; its fold S3 (e7febb5e) changed that. Left as the batch's history.

## Install

Installed with hotfix-batches 41a, 41b, 41c and 41d (candidate-41) as 3c51a1b8 at 2026-11-15 03:27. The full check passed at 14097541, in candidate-41 runs 1 to 4: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,242 cases), 1,323 browser tests on SQLite and 1,323 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked item.make_tickets' key, which is stored as the idempotency row's target and each made ticket's parent (14097541). Three failures from the busy machine each passed alone: the panic-after-cancel count on PostgreSQL (10 of 10 with the race detector), one guard case (the redaction plan's occurrence needs, on PostgreSQL), and e2e 158's widest-bar test on WebKit (14 of 14).

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
