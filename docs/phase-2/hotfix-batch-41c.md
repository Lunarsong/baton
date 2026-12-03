# Hotfix batch 41c: a Check line for a building arc whose open steps have no ticket

Branch `hotfix-batch-41c`, from 740c6573 (candidate-40). R408 part 3 (BAT-188): the spec is the design lane's Option B, its Check bullet and its check-B pictures.

## 41c

### Premise (checked at 740c6573)

1. **Check's sources.** A person's Check is read in `checkRows` (internal/needs/get.go:655): every source's rows in the person's workspaces and their agents' (`agentSpaces`, get.go:850), then R403's fold (`foldStale`, get.go:799), then one cursor, `read_marker` scope check (`markers`, get.go:872), compared by `afterCheck` (get.go:644: time, then id as a string). Not moved rows come from `ticket.Check` (internal/ticket/behind.go:396): the tickets an agent made behind, for the person its live connection answers to (`connection.responsible_human`), each with `Of` (ticket, agent, situation). Stale rows come from `claim.Check`. Rows older than 30 days (`api.CheckDays`) are not read. An agent's own Check is `ticket.BehindRows` (internal/ticket/behindmove.go:95): no cursor and no acknowledgement; a row goes when its ticket moves. Nothing reads an arc's steps for Check today.
2. **Grouping and Acknowledge.** `groupChecks` (internal/needs/group.go:79) makes a person's rows of one workspace, situation and agent one line (`groupOf`, group.go:68: `g<ws>.<situation>.<agent>`, Not moved and stale only). A line's Acknowledge is `read_marker.set` with `group`, its own marker by the line's at and id (internal/needs/marker.go:66); "Acknowledge these n" moves the cursor and marks every line it passes (marker.go:73-90, through `lineEnds`). The web's group line (web/src/pages/needs/rows.tsx:819) has Show and Acknowledge; a single row has neither, only the section's Acknowledge.
3. **An arc's planner and holder.** The arc page's planner is who holds the arc now, else who held it last (`usePlanner`, web/src/pages/arcs/ArcPage.tsx:81, from ticket.snapshot's claim: active, else the newest ended, internal/ticket/snapshotclaims.go:55). The holder is the live claim's actor (`liveClaimCond`, internal/ticket/holders.go:40).
4. **A step's tickets.** A step is an item on the arc (`item`, state open, done or dropped). `ticket.StepTickets` (internal/ticket/arcfields.go:353) lists, per step id, every ticket whose `fields.from_item` names it, whatever its state; item.list's `made_count` is its length (internal/item/handlers.go:791). A step with no ticket has `made_count` 0. A step settled on its own is done or dropped, not open (R394).
5. **Building.** The arc workflow's states are configurable (R257). `planHeld` (internal/focus/claimcheck.go:483) holds every state up to the first approvers state; past it, the seed's active state is Building and its review state is Checking.
6. **Where an agent reads its Check.** `needs.get section=check` (internal/needs/get.go:212); the CLI has no `needs` command: `baton call needs.get section=check` prints the reply as indented JSON on a terminal (`printBody`, internal/cli/exit.go:186). The design's terminal line is that row's words.

### Plan

- A new Check source, `steps_without_tickets`, in internal/ticket (new file): each arc in a state past its plan's approval and in the active category (Building, not Checking), with open steps no ticket is made from. One row per arc, its words "12 steps have no ticket · make tickets from them or settle them", its count the steps.
- For an agent: the arcs it planned (the arc's newest claim before a live one, else its newest) or holds (the live claim), in its own Check, with the move it needs. No acknowledgement, as its Not moved rows: the row goes when every open step has a ticket or is settled.
- For a person: the arcs one of the agents they answer for planned or holds, as Not moved rows reach them (live connection, `responsible_human`, every workspace the agent works in); one row per arc even when both are theirs.
- **Acknowledgement holds until the count rises.** The row's time is the arc's move into its state (stable), its id `a<ws>.<number>.<count, six digits>`, its line `g<ws>.steps_without_tickets.<arc id>`, set on the row as `group`. Its own line marker holds it while the count is at or below the one acknowledged (same time, a smaller or equal id); a rise sorts after the marker and the line comes back. Check's one cursor and its 30 days do not hide it (a weeks-old time would hide it from anyone who acknowledged since); "Acknowledge these n" marks it through `lineEnds`.
- **One line per arc, not grouped per agent.** A group's marker sits at its newest row: an older arc of the group whose count rises would never come back, which breaks the rule above. R403's grouping is of tickets' Not moved and stale rows; this line already stands for many steps.
- Only agents' arcs: a person who plans or holds an arc themselves gets no line (a person's Check is what a default or an agent they answer for did).
- Web: the line in the picture's words ("PA-2 · 12 steps have no ticket · make tickets from them or settle them"; "Gift cards at checkout · Building · plan-1, your agent, planned it"), with Show (the arc's page, its plan) and Acknowledge (its line marker), as the brief asks; the picture draws a chevron row.
- The agent's move is `baton step ticket ARC <step> --title "…"`, as the plan's steps_without_tickets warning words it. The row's 360 bytes hold the words whole beside one form, so the API it sends (ticket.create with the arc as parent and fields.from_item the step) is left to that warning, the arc guide and the command's help.

### Verification standard

Each behaviour has a test red without it: the person's line for the planner's and the holder's person; the agent's own row; a done or dropped step not counted; a step with a closed ticket not counted; Checking and shaping arcs left out; Acknowledge holding until the count rises and "Acknowledge these n" marking it; both engines. The web line has a Vitest for its words and a Playwright spec on desktop and phone.

### Commits

- a4069c4b: the premise and plan above.
- 8367d5cd: the server. `internal/ticket/arcsteps.go` (new) finds the arcs in a state past the plan's approval and in the active category that have open steps, with each arc's planner and holder, and counts the open steps no ticket is made from (`StepTickets`). `ArcCheck` gives the person's rows and `ArcRows` the agent's own; `ticket.Check` reads its agents through the shared `responsibleAgents`. `internal/needs` adds both sources to Check (get.go). `groupOf` gives the arc's line its own group, and `groupChecks` sets that group on the row; `ownLine` keeps Check's one cursor off the line (group.go). The API adds the source and its fields' docs, with openapi.json, schema.d.ts and the API reference's Check paragraph regenerated. Three guards, with their guard cases.
- bd80e13d: the web. Needs me's `ArcStepsView` (rows.tsx) shows the key and the words. Under them sit the arc's title, its state by the arc workflow's label and "plan-1, your agent, planned it" (or "holds it"). Show opens `/t/<arc>#plan` (`checkHref`) and Acknowledge moves the line's own marker. `groupWords` never reads the line as a Not moved group. Vitest cases, and e2e 216.
- e412d814: e2e 216 takes the record's pictures in Graphite dark, as the design's are.

### Checks

| Check | Result | Log (hotfix-87-work/logs) |
|---|---|---|
| go build ./..., go vet ./..., gofmt -l cmd internal | clean; gofmt printed nothing | go-test-both.log |
| go test -count=1 -timeout 45m internal/needs, internal/ticket, internal/api, internal/app, both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1) | all ok: needs 347.6 s, ticket 624.3 s, api 33.1 s, app 265.6 s; exit 0 | go-test-both.log |
| scripts/gen-api.sh, scripts/check-api-drift.sh | regenerated; no drift, 186 operations with their rows | gen-api.log, check-api-drift.log |
| scripts/guard-check.sh ./internal/needs (with-postgres) | 127 cases, every one as expected, the six new ones among them; exit 0 | guard-check.log |
| web typecheck (tsconfig.json and tsconfig.node.json) | clean, exit 0 | typecheck.log |
| Vitest --maxWorkers=2 | 194 files, 1,750 tests passed | vitest.log |
| Playwright 216, desktop and phone, SQLite, one worker | 2 passed | pw-215.log, pw-215b.log |
| Playwright Check specs 210-check-one-line, 105, 100, 123, 162, 58, 53 and 216, desktop and phone, SQLite, one worker | 25 passed | pw-check.log |

### Red runs

- Guards off, SQLite (red-guards-sqlite.log): `check_steps_without_tickets` turns both tests red, because lead's Check has no line. `check_steps_count` turns TestArcStepsAcknowledge red: the line never comes back at 3, since its id leaves out the count. `check_steps_own_line` turns it red at 4: Check's cursor, past the line's time, hides it. guard-check.sh shows the same on PostgreSQL.
- Hand mutants, SQLite (red-mutants-sqlite.log). With settled steps counted, lead's line reads 5 steps, not 3. With the review category counted as building, the Checking arc gets a second line.
- Vitest without the web words (red-vitest.log): the `checkHref` row for `steps_without_tickets` fails (`/t/PA-2`, not `#plan`), and so does `groupWords`, which read the line as a Not moved group.
- e2e 216 without the change (INFERRED): lead's Check holds no row, so `data-count` 1 fails first.

### Tests added

- `TestArcStepsWithoutTickets` (internal/needs, both engines), keep. It covers the person's line for the planner's agent: words, count, part, state, title, read and group. It also covers the agent's own row with its move, someone who answers for no such agent, and the holder's person and agent once another agent holds the arc. A step with a ticket, done or dropped is left uncounted; plan review and Checking get no line; the line goes once each open step has a ticket.
- `TestArcStepsAcknowledge` (internal/needs, both engines), keep. Acknowledged alone, the line holds at a lower count and at the same count, and comes back on a rise. "Acknowledge these n" an hour later marks it. A rise after that brings it back with the same time and a new id.
- needs.test.ts, keep: `arcStepsMeta` (planned it, holds it), `groupWords` on the line, and `checkHref`'s table row.
- e2e 216-check-arc-steps (desktop and phone), keep. It checks the line's words and meta, where Show and Acknowledge sit at 1280 and 390, the agent's own row through the API, that Show opens the plan, and that Acknowledge holds across a reload and comes back at 13 steps.

### Pictures

In hotfix-87-work/shots, listed with whose view each is in INDEX.md: pair-today-built-{1280,390} and pair-design-built-{1280,390}, both lead's Check, and pair-term-design-built, plan-1's `baton call needs.get section=check`. Built matches the design's words and meta. It adds Show and Acknowledge on the line, as the brief asks, where the design draws a chevron.

### Not built, and why

- **Per-agent grouping.** One agent's several arcs are not one line. A group's marker sits at its newest row, so an older arc of the group whose count rose would never come back. R403 groups tickets' Not moved and stale rows; this line already stands for many steps.
- **A person who plans or holds an arc themselves gets no line.** A person's Check is what a default or an agent they answer for did.
- **No `baton needs` command.** The design's terminal line is drawn. The agent reads the row through `baton call needs.get section=check`, which prints the reply as indented JSON.

## Fold

14 November 2026. The fold of review 41c round 1 (candidate-work/review41/c/VERDICT.md): B1, S1, S2 and S3 are fixed, and N1 and N2 are accepted with no change. Tree wt-hotfix-87, branch hotfix-batch-41c, on 99dfc8c1. Logs are in hotfix-87-work/logs, under fold-*.

### Commits

- b58f5a69 (B1): a person's arc line leaves out its words (`what`) and its read. The web says the words from the count (`arcStepsWords`), on the line and in its Acknowledged notice. fitCheck gives a steps row with no words its room by cutting only the title, to what the rest of the row leaves. The agent's own row leaves out its own handle (`actor`), so a 40-character handle leaves its words whole.
- 22c62e2f (S1): an arc's planner is the actor of its newest move into the arc workflow's first approvers state (Plan review in the seed). Its holder is the live claim's actor.
- dddbe1bd (S2): the reads are per workspace, not per arc. There is one loadSpace and one arcs read, with the holder as a subquery and the arcs filtered in SQL to those whose live claim or one of whose moves is by an actor asked about. Then there is one read of those arcs' moves for their planners, one of the matched arcs' open steps, and one scan of the tickets made from a step.
- e7febb5e (S3): ArcCheck takes the person. A person who planned or holds an arc has its line, naming them, and the web's meta says "you planned it" or "you hold it".
- 7bf3a7e6 (S3): the API reference's text.
- f0038dff: openapi.json and schema.d.ts regenerated, for the docs of actor, code, read and what.
- bab092c3: TestArcStepsRowSize also holds the agent's own row to its move whole, its code, and no actor.

### Checks

| Check | Result | Log |
|---|---|---|
| gofmt -l cmd internal; go vet of needs, ticket, api and apitest | clean | fold-go-test-both.log |
| go test -count=1 -timeout 45m of needs, ticket, api and app, both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1) | all ok: needs 893.1 s, ticket 1,620.8 s, api 43.2 s, app 750.7 s, run alongside the web checks; exit 0; no SKIP lines | fold-go-test-both.log |
| scripts/gen-api.sh, scripts/check-api-drift.sh | regenerated (f0038dff); no drift, 186 operations with their rows | fold-gen-api.log, fold-check-api-drift.log |
| scripts/guard-check.sh ./internal/needs ./internal/ticket (with-postgres) | 356 cases, every one as expected. With every guard on, needs passes 245 tests and ticket 514, with 0 PostgreSQL skipped. The review's case (99dfc8c1), TestStepsRowOrder under check_steps_count, fails as it expects. Exit 0 | fold-guard-check.log |
| web typecheck | exit 0 | fold-typecheck.log |
| Vitest --maxWorkers=2 | 194 files, 1,754 tests passed | fold-vitest.log |
| Playwright 216, desktop and phone, SQLite, one worker, UI rebuilt | 2 passed | fold-pw-215.log |
| Playwright Check specs 210-check-one-line, 105, 100, 123, 162, 58, 53 and 216, SQLite, one worker | 30 declared: 26 passed and 4 skipped, all four 123's "Needs me busy screens" | fold-pw-check.log |

### Red runs

Each mutant was applied with git apply and run under with-postgres with BATON_REQUIRE_PG=1, so both engines ran. Each was then restored with git checkout and proven with `cmp` against HEAD. The log is fold-red.log unless named.

- **B1** (row() gives every row with words its what and read again, and ArcRows passes the agent's own handle): TestArcStepsRowSize goes red on both engines. lead's line is 360 bytes, with title "Let suppo…" and what "12 steps have…". TestArcStepsWithoutTickets goes red because lead's line has a what, and TestArcStepsPlannerHolder because the agents' own rows name themselves.
- **B1, the handle alone** (fold-red-b1agent.log): TestArcStepsRowSize goes red. The agent's own row is 360 bytes, with what "12 steps have no ticket · make ticke…" and its actor.
- **S1** (the planner is the newest move's actor, into any state): TestArcStepsPlannerHolder goes red. lead's line reads "lead planner" where impl-1 planned, and impl-1 has no line. RowSize, WithoutTickets and PersonPlans also go red.
- **S2** (one steps read per matched arc): TestArcStepsReadCost goes red at 2, 3 and 4 arcs. impl-1 makes 7, 9 and 11 reads against 5, and lead 8, 10 and 12 against 6. At one arc the mutant makes as many reads as the fold, so that case stays green.
- **S3** (ArcCheck leaves the person out): TestArcStepsPersonPlans goes red, with no line for pat on the arc pat planned.
- **Web B1** (the line shows r.what): CheckGroup's "says its words from its count" goes red: "expected 'PA-2' to be 'PA-212 steps…'". Once restored, the two files pass all 94 tests.
- **Web S3** (fold-red-s3web.log; the meta without the viewer): CheckGroup's "says you planned it" goes red, reading "lead, your a…".

### The review's probe, before and after

TestReview41cCost from candidate-work/review41/c was copied into internal/needs as zz_review41c_probe_test.go, then deleted, and was never committed. Before is a `git archive` of 99dfc8c1 (hotfix-87-work/before); after is the fold's head. The world has 50 arcs of 10 steps, with 5 tickets made from each arc's steps. Logs: fold-probe-50.log, fold-probe-2000.log and fold-probe-pg.log. The last alternates after and before twice on PostgreSQL. The machine's load was 7 to 19.

| Read | Queries before | Queries after | Median before | Median after |
|---|---|---|---|---|
| ArcRows, impl-1, which planned them all; SQLite | 202 | 5 | 25.2 ms | 1.1 ms |
| ArcRows, coord-1, which planned none; SQLite | 52 | 2 | 1.0 ms | 3.5 ms |
| ArcCheck, lead; SQLite | 203 | 6 | 25.1 ms | 1.2 ms |
| ArcRows, impl-1; PostgreSQL, three runs each | 202 | 5 | 14.1 to 17.4 ms | 2.0 to 2.5 ms |
| ArcRows, coord-1; PostgreSQL | 52 | 2 | 1.4 to 2.5 ms | 1.2 to 1.4 ms |
| ArcCheck, lead; PostgreSQL | 203 | 6 | 13.6 to 17.4 ms | 2.3 to 2.6 ms |

At 2,000 tickets (1,700 loose) on SQLite:
- ArcRows for impl-1 goes from 94.7 ms to 1.8 ms, and ArcCheck for lead from 95.0 ms to 1.7 ms. The review measured 73.6 ms before, under less load.
- needs.get section=check as impl-1 goes from 112.5 ms to 21.3 ms, and as lead from 105.0 ms to 18.1 ms.
- The bystander, coord-1, makes 2 reads in place of 52, but its arcs read is slower on SQLite: ArcRows takes 1.4 ms before and 4.6 ms after. needs.get as coord-1 takes 11.8 ms before and 16.0 ms after.

needs.get on PostgreSQL as impl-1 takes 346 to 376 ms before and after, in every run but the first before run, which measured 30 ms. The review measured 329 to 369 ms with the guard both on and off. That time is not ArcRows's.

### Tests

- TestArcStepsRowSize (internal/needs, both engines), keep. It uses a 40-character title, workspace 123, arc PA-456 and an agent's 40-character handle. The person's row keeps its title whole, with no words. The agent's own row keeps its words and move whole, with no actor. Red under B1 and under the handle alone.
- TestArcStepsPlannerHolder (both engines), keep. impl-1 plans the arc, build-1 takes it and lets it go, and build-2 holds it. Red under S1. The fold's check (52b689f0) adds two cases: build-2 lets the arc go, so nobody holds it; and a second arc's plan, sent back, is submitted again by build-1, which planned it. They are red when the planner is the oldest move into plan review, and when the holder is a released claim's actor (candidate-work/review41/c/fold-check.log).
- TestArcStepsPersonPlans (both engines), keep. pat planned one arc and holds another. Red under S3. It also passes on PostgreSQL, which shows that event.actor_id and claim.actor_id are core.Actor.ID for both a person and an agent.
- TestArcStepsReadCost (both engines), keep. At 1 to 4 arcs, a bystander makes 2 reads, the planner 5 and its person 6. Red under S2.
- needs.test.ts "says you planned it or you hold it", keep: red, with CheckGroup's "says you planned it", when arcStepsMeta never names the viewer (fold-red-s3meta.log). CheckGroup "says its words from its count", keep: red under web B1. CheckGroup "says you planned it on the line", keep: red under web S3.
- apitest.WorkspaceIDsFrom: a test option, used by RowSize.

### Pictures

These are in hotfix-87-work/shots/fold, with INDEX.md. pair-today-built-1280 and pair-today-built-390 are lead's Check, Today beside Built. Built shows "PA-1 12 steps have no ticket · make tickets from them or settle them" over "Let shoppers pay with gift cards at checkout · Building · plan-1, your agent, planned it", with the title whole. term-needs-built is plan-1's `baton call needs.get section=check`, with what and move whole and no actor.

### Other renderers of the person's row

No Go code outside internal/needs prints a Check row's what. The CLI has no check or needs command, `baton call` prints the reply's body as JSON, and `baton wait` reads only counts. The digest reads owed waits, proposals, reviews and mentions, never Check rows. In the web, only ArcStepsView draws a steps row with its group and ticket. A row in a workspace the person is not in loses its key and words, and Check counts it as elsewhere.

### Nits

- N1, accepted: a line in a workspace the person is not in is counted as elsewhere, and Check's cursor hides it.
- N2, accepted: the 30-day exemption holds by code. ArcCheck takes no `since`.
- The lane's "Not built" bullet on a person's own arcs no longer applies: S3 built it.

### Deviations

- e2e 216's title is 44 characters, not 40. TestArcStepsRowSize holds the 40-character case.
- The agent's own row leaves out its own handle, which the Actor doc says.
- The first fold lane used one Python edit script, on arcsteps_test.go.

## Fold 2

14 November 2026. The fold of the fold check (candidate-work/review41/c/VERDICT-fold.md): S4 is fixed with no migration, and N3 is accepted with no change. Tree wt-hotfix-87, branch hotfix-batch-41c, on f1843767. Logs are in hotfix-87-work/logs, under fold2-*.

### Commits

- 830c688a (S4): the arcs read's moves EXISTS compares `m.type || '' = ?`, so SQLite finds an arc's moves by the arc, through event_object. With no statistics (Baton never runs ANALYZE), SQLite took event_type, which walks every move in the workspace for each arc being built. The rewrite is portable SQL, text concatenation on both engines, with no INDEXED BY and no unary plus. A one-line comment says why. TestArcStepsMovesByObject holds the plan. queryPlan, the plan reader that logWaitPlan used inline, is now a helper both use.

### The probe, before and after

TestFold2Probe (hotfix-87-work/probe, copied into internal/needs for each run, then deleted, and never committed) builds 50 arcs of 10 steps, 5 tickets made from each arc's steps, and 1,700 loose tickets moved once each: 1,900 moves in the workspace. Before is f1843767, after is 830c688a. Each time is a median of 9. The one-minute load was 6.8 as the before run started and 29.0 as the after run started, so single times are noisy, but a 200-fold gap is not. Logs: fold2-probe-before.log and fold2-probe-after.log.

| Read, at 1,900 moves | SQLite before | SQLite after | PostgreSQL before | PostgreSQL after |
|---|---|---|---|---|
| ArcRows, coord-1, which planned and holds none | 126.6 ms | 0.62 ms | 0.51 ms (0.39 ms after ANALYZE) | 0.55 ms (0.42 ms) |
| The arcs read alone, by type / by object (both shapes timed in each run) | 127.0 / 1.04 ms | 71.1 / 0.60 ms | 0.44 / 0.40 ms | 0.46 / 0.40 ms |
| The pre-fold arcs read, for comparison | 0.72 ms | 0.46 ms | 0.22 ms | 0.27 ms |
| ArcRows, impl-1, which planned all 50 | 10.6 ms | 3.9 ms | 1.27 ms | 1.38 ms |

The plans (EXPLAIN QUERY PLAN on SQLite, EXPLAIN on PostgreSQL):
- SQLite, by type: `SEARCH m USING INDEX event_type (workspace_id=? AND type=?)`. By object: `SEARCH m USING INDEX event_object (workspace_id=? AND object_id=?)`.
- PostgreSQL already chose event_object for both shapes, before and after ANALYZE. With the rewrite, `(type || ''::text) = 'ticket.transitioned'::text` moves into the index scan's Filter, beside actor_id.

The fold check's alternative, an index on event (workspace_id, object_id, type), was not needed: the rewrite is under 1 ms.

### Checks

| Check | Result | Log |
|---|---|---|
| gofmt -l internal; go vet of needs and ticket | clean | fold2-s4.log (gofmt again in fold2-go-test-both.log) |
| go test -count=1 -run ^TestArcSteps ./internal/needs, both engines | all 7 pass on both | fold2-s4.log |
| BATON_NEEDS_TIMES=1 TestNeedsPartTimes on SQLite, for logWaitPlan through queryPlan | passes, and logs You asked's wait plan | fold2-s4.log |
| go test -count=1 -timeout 45m of needs, ticket, api and app, both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1) | all ok: needs 666.6 s, ticket 1,147.3 s, api 45.4 s, app 560.1 s; exit 0; no SKIP lines | fold2-go-test-both.log |
| scripts/guard-check.sh ./internal/needs ./internal/ticket (with-postgres) | 356 cases, every one as expected. With every guard on, needs passes 248 tests (245 in round 1) and ticket 514, with 0 PostgreSQL skipped. The new test is under no guard. Exit 0 | fold2-guard-check.log |
| scripts/check-api-drift.sh | no drift, 186 operations | fold2-check-api-drift.log |

### Red runs

- Red first (fold2-red-first.log): TestArcStepsMovesByObject on f1843767, before the change, fails on SQLite: "0 object lookups and 1 other reads", with `SEARCH m USING INDEX event_type`. A world of one arc is enough, because SQLite's choice does not depend on row counts when it has no statistics.
- The mutant (hotfix-87-work/mutants/S4.patch, the old `m.type = ?`), under with-postgres with BATON_REQUIRE_PG=1 (fold2-s4.log): the same failure on SQLite. It was restored with `git apply -R` and proven with `cmp` against the committed file.

### Tests

- TestArcStepsMovesByObject (internal/needs), keep. It captures the arcs read through planReads, reads its plan with EXPLAIN QUERY PLAN on SQLite, and wants one search of `m` through event_object and no other step on `m`, so a scan of the whole index fails too. On PostgreSQL, which chooses by its statistics, it logs the plan and holds nothing. Red first, and red under the mutant. Its precedent for reading a plan is logWaitPlan in times_test.go. The fold 2 check (6edc2ffd) holds the planners read's plan the same way, read as impl-1, which planned the arc: one search of `event` through event_object. It is red first and red under `type = ?` on SQLite, with `SEARCH event USING INDEX event_type`; on PostgreSQL the mutant also takes event_type in this small world, and the fix takes event_object (candidate-work/review41/c/fold2check-red.log and fold2check-green.log).

### Nits

- N3, accepted. The agent's own row is 316 bytes in the terminal picture. With a 10-character workspace key, a 40-character state name, workspace 123 and arc 456, it is 372 bytes, and fitCheck cuts `what`, marked truncated, with `count` and `move` whole. Leaving out `workspace` would give 347 bytes, `read` 353, `state` 321 (python byte counts). Only `workspace` is repeated, in `ticket` and `move`, and needs.get filters, scopes and groups Check rows by it (filterChecks, the scope check in get.go, groupOf), so the row cannot leave it out. `read` and `state` are not repeated. `what` says the count again, as the person's row's did, but the agent reads its words (the terminal design, and fold/term-needs-built), so leaving them out would change the design.

### Found

- The planners read (arcsteps.go, planners) has the same shape, `type = ? AND object_id IN (...) ORDER BY seq DESC`. On SQLite it takes event_type and walks every move in the workspace once a read, for an actor with arcs: 3.2 ms and 1.8 ms at 1,900 moves in the two runs. It runs once a workspace, not once an arc, so it is outside S4's ruling. The coordinator ruled it in, and the fold 2 check applied the same one-line fix and comment at 6edc2ffd.

### Deviations

- 830c688a also moves the plan reader in times_test.go out of logWaitPlan into queryPlan, which the new test shares. TestNeedsPartTimes, which runs only with BATON_NEEDS_TIMES=1, ran once on SQLite to show logWaitPlan still logs its plan.
- The mutant was first restored with `git apply -R`, before 830c688a, and proven with `cmp` against a saved copy of the file, which is the same as 830c688a's. The run after the test was tightened restored it with git checkout and `cmp` against HEAD (fold2-s4b.log).
- Two of this section's sentences were corrected with a Python edit script, not an Edit.

## Install

Installed with hotfix-batches 41a, 41b, 41c and 41d (candidate-41) as 3c51a1b8 at 2026-11-15 03:27. The full check passed at 14097541, in candidate-41 runs 1 to 4: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,242 cases), 1,323 browser tests on SQLite and 1,323 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked item.make_tickets' key, which is stored as the idempotency row's target and each made ticket's parent (14097541). Three failures from the busy machine each passed alone: the panic-after-cancel count on PostgreSQL (10 of 10 with the race detector), one guard case (the redaction plan's occurrence needs, on PostgreSQL), and e2e 158's widest-bar test on WebKit (14 of 14).

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
