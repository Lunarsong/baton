# Hotfix batch 41b: the arc page nudges a ticket per step (R408 part 2)

## 41b

Branch `hotfix-batch-41b`, from 740c6573 (candidate-40). R408 part 2, BAT-188: Option B of the arc-step-tickets design, its pictures the layout spec.

### Premise (checked at 740c6573)

1. **Plan panels.** In Shaping and Plan review ArcPlan (web/src/pages/arcs/ArcPage.tsx:820-895) lists each live step with the tickets made from it; a step with none shows nothing, and the plan note says "Tickets under this plan wait until you approve it" (:868). In Building, StepState (:571-628) shows a step with no ticket as an "Open" badge (stepMark, web/src/lib/arcPage.ts:306), which reads as settled, not missing. Nothing in Building says an arc's steps have no ticket.
2. **Counts.** 39b's planTally (arcPage.ts:173) counts every ticket under the arc (on a live step, added, on a dropped step), the live steps, and the steps with none by item.list's made_count; planWordParts and noneWords (:179-190) give "3 tickets under PA-3, 1 of 2 steps has none". The call (ArcActions.tsx:226-232), the approve dialog (:246-258), When you approve (:427) and the Later lane and Needs me (plannedWords) say them.
3. **Approve.** ArcCall's Approve plan opens MoveDialog (ArcActions.tsx:348), which sends one ticket.transition into Building, with the place riding on it (place, :335). The place is chosen on the page and the dialog states it as a line (placeLine); nothing makes tickets.
4. **A ticket from a step.** ticket.create (internal/api/register.go:384) with `parent` the arc and `fields.from_item` the step's id; fromItemCheck (internal/ticket/arcfields.go:131) refuses a step of any other arc. The create's Load, Rules and Apply are funcs on createHandler (internal/ticket/create.go:103), callable in turn inside another command. StepTickets (arcfields.go:351) reads the tickets made from each step in one query.
5. **Who may make one.** ticket.create is Access Writer, Scope Write (register.go:386): any member who is no viewer, and an agent with write, whatever its arcs level. No arcs check applies to a ticket under an arc (create.go has none). So the page offers Make one to anyone who may write in the workspace, as Add a smaller arc does (ArcPage.tsx:641), not only to the planner or a person at the arcs permission's edit level. Approve itself stays at edit level.
6. **Idempotency.** A key is scoped by workspace and actor (internal/core/idempotency.go:166), so a key per step stops one person's retry making a ticket twice, but not two people. The write lock, held from Load to commit, does: a command that reads which steps have no ticket and makes them under the lock makes each once.

### Plan

- **Server: item.make_tickets** (POST /v1/tickets/{key}/items/tickets). For an arc, under the lock, it makes a ticket from each open step no ticket is made from, titled from the step, the arc its parent and fields.from_item the step, through ticket.create's own Load, Rules and Apply: all or none, and a second call makes none. Writer, like ticket.create; agents send a key. A small op beats the web calling ticket.create per step: it is atomic, holds across people and agents (the lock, not a key), and an agent's CLI can call it.
- **Plan review.** A step with none shows "No ticket yet · {planner} hasn't opened one · Make one from the step" (Make one for whoever may write). The call says "10 tickets under 6 steps, step 6 has none" when every ticket is on a live step, else 39b's "under PA-3" form, naming steps up to three.
- **Approving.** The call carries the tick "When I approve, make a ticket from each step that has none (n)", ticked by default when a step has none, as 1280-plan-B draws it (the place choice is chosen on the page the same way); the dialog states it as its first line. Confirm calls item.make_tickets, then the transition.
- **Building.** An open step with no ticket shows "No ticket · Make one" in place of Open. An arc whose open steps all have none (1280-flag-B; 1280-arc-B, one of six, has no banner) says so at the top of Plan and tickets, with "Make a ticket for each step…".
- **Make one** opens a small dialog, the title prefilled from the step and editable, and calls ticket.create with the parent and from_item.

Verification: Go tests for the op on SQLite and PostgreSQL (made once, all or none, a second call makes none, refusals); Vitest for the words; a new Playwright spec (216) on desktop and phone, red on a build at 740c6573; 214, 154, 150 and 155 green.

### Commits
- ac1ee6c6 item.make_tickets: a ticket from each open step of an arc that has none, in one command.
- 9a5ab802 arc page: a step with no ticket says so with Make one, and approving makes a ticket from each step that has none. With 215 (new), and 214's and 154's lines that said the old words.
- 53e933f8 api reference: item.make_tickets's row.

### The server op, and why
item.make_tickets (POST /v1/tickets/{key}/items/tickets) runs ticket.create's own Load, Authorize, Rules and Apply once for each open step that no ticket is made from, in one command, so the tickets are all made or none is. It reads the steps under the write lock, so a step that has a ticket is left and a second call makes none, whoever sends it: two people, or a person and an agent. A key per step from the web would stop one person's retry only (keys are per actor). It is about 110 lines with no change to ticket.create, Writer like ticket.create, and agents send a key, so an agent can use it as the web does. It takes no list of steps: Make one, with its own title, is ticket.create.

Approving with the tick calls item.make_tickets, then the move. The tickets come first: if the move is then refused, the tickets exist under a plan still in review, which is allowed, and a retry makes none twice. Making a child does not change the arc's version, so the move's expected_version still holds (215 approves after making them).

### Deviations
- The tick is in the call, not the approve dialog: 1280-plan-B and 390-plan-B draw it there, as the place is chosen on the page; the dialog's first line says what it makes.
- Make one and Make a ticket for each step… are offered to anyone who may write in the workspace (premise 5), not only at the arcs permission's edit level.
- The banner shows when every open step has no ticket (1280-flag-B, twelve of twelve); 1280-arc-B, one of six, has none.
- Plan review's mark and Make one show in Shaping too (the same branch draws both); the design draws Plan review only. Building's marks and banner are for Building alone, not a closed arc.
- 154's focus test unticks before approving: with the tick (on by default) its step's ticket is open, and children_open holds the arc in Building.

### Checks
- Go: go build ./... and go vet on internal/ticket, internal/api and internal/httpapi, clean; gofmt -l, nothing; scripts/gen-api.sh, then scripts/check-api-drift.sh: no drift, a reference row for each of 187 operations.
- go test -count=1, SQLite: internal/ticket ok (195 s), internal/api ok, internal/httpapi ok.
- go test -count=1, PostgreSQL (with-postgres.sh, BATON_REQUIRE_PG=1): internal/api ok, internal/httpapi ok; TestMakeTicketsFromSteps ok on both engines. internal/ticket whole hit go test's default 10-minute timeout in TestGoldenSizes/postgres (check-all.sh passes a longer -timeout). The review reran it at 0fdac9d5: `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 30m ./internal/ticket`, ok in 1,542.6 s.
- The review's two tests: TestMakeTicketsFromSteps's second call is a member's who made none of the tickets (0fdac9d5); 215's first test has a refused make on Approve leave the plan in review, with nothing made (3d8688b5).
- Web: npm run typecheck, clean; Vitest --maxWorkers=2: 194 files, 1,748 tests passed.
- Playwright, SQLite, desktop and phone, BATON_E2E_WORKERS=1, at 9a5ab802: 214, 154, 150, 155 and 215, 40 passed. 215 on PostgreSQL: 6 passed.

### Red runs
- 215 on a build at 740c6573 (spec copied into a scratch worktree there): 6 of 6 failed, desktop and phone. Test 1 at the call's words ("3 tickets under PA-26, 2 of 4 steps have none" for "3 tickets under 4 steps, steps 3 and 4 have none"); test 2 at the tick, which is not there; test 3 at the banner, which is not there.
- TestMakeTicketsFromSteps: item.make_tickets does not exist at 740c6573 (inferred, not run). The Vitest cases call functions 740c6573 does not have (inferred). 214's and 154's changed lines assert words 740c6573 does not draw ("step 2 has none", the dialog's tick line, "No ticketMake one" for "Open").

### Tests
- TestMakeTicketsFromSteps (internal/ticket): keep. Made in the plan's order with title, parent, from_item and version 1; a step with a ticket, a done step and a dropped one left; a second call makes none; a retry with the key replays; no arc refused on key; a viewer refused.
- 215-arc-step-tickets (three tests): keep. Plan review's mark, the call's words and Make one with an edited title; the tick's default and approving with it; unticked makes none; Building's marks, the banner only while every open step has none, Make one in Building; Make a ticket for each step….
- arcPage.test.ts, two cases (stepsWithNone, stepNames, callWordParts, makeWords): keep.
- 214's three lines and 154's four lines and its untick: keep, merged into their tests.

### Pictures
In the lane's scratch shots/, with INDEX.md: Today | Built | Design B rows for plan review, the approve dialog, Building with step 6's No ticket · Make one, and the twelve-step arc's banner, at 1280 and 390, in lead's view, Graphite dark, the change boxed and labelled.

### Fidelity
As drawn: the call's head and tick, step 6's row in Plan review, Building's No ticket · Make one, and the banner's words and button. Apart: the Plan review row is full width where the design insets it; under the banner each step also carries Make one, where flag-B draws the chip alone (the brief's Make one on every step); the dialog is not drawn.

## Fold (review round 1)

The coordinator's rulings on the review's S1 to S3 and N1 to N3, on hotfix-batch-41b from 82e94b8f. N4 (the phone under the banner) and agents calling item.make_tickets are accepted as they are: no change.

### Commits
- bddfaa0d N3: item.make_tickets on a done or dropped arc is refused, `422 ticket_closed`, as item.add refuses an item on a closed ticket; nothing is made. Its errors list, api/openapi.json, schema.d.ts and its reference row say so.
- aa4be633 S3, the server: item.make_tickets refuses once. Each step's create is judged on its own; the steps refused alike give one problem, the first step's, whose detail names the steps by their number in the plan (counted past five) and the fields a ticket made from a step lacks ("No ticket is made from steps 2 and 3 of PA-5: a ticket starts in backlog, which needs fields.severity, and one made from a step has its title alone."), with a fix line (make each with ticket.create and the field, or take the field off the first state); the create's fix_call, for one ticket, is dropped. The live steps (open and done) are read in order, so the numbers are the page's.
- eac9679d N2: guard make_tickets_once gates "a step that has a ticket is left"; guardcases.txt lists TestMakeTicketsFromSteps on both engines.
- 0d9cccd5 S1: the "No ticket yet · Make one" row is Plan review's alone. Shaping lists each step's tickets and marks nothing. The Shaping deviation above no longer holds.
- f8b12d07 S2: a step has none when it is open and no ticket is made from it (hasNone). stepsWithNone, planTally and readPlanTally count only those, so the call, the tick's (n), the approve dialog, the row, When you approve, the focus's Later lane and Needs me agree; a step settled done keeps its number and never says No ticket.
- e6b7f591 and 66eb4006 S3, the page: the tick starts off when the first state of the workflow new tickets start in requires a field, a summary field or a set of fields (firstStateNeeds; the config gives no field a default); its words are the same. The tick is in the call, as plan-B draws it, so it is off there and the dialog follows it. 66eb4006 reads the config on every render: e6b7f591 called useConfig behind `??`, so unticking changed the hooks' order and threw; 154's keyboard test and 215's unticked test failed on it.
- 23a3acc9 N1: the phone's pinned foot counts the tickets under the plan and those the tick makes ("2 tickets, then Later"); 214's two foot lines and 154's one say the new count.

### Checks (at 66eb4006; Go at eac9679d, the last Go change)
- go test -count=1, SQLite: internal/ticket ok (397 s), internal/item ok, internal/api ok.
- go test -count=1 -timeout 40m, PostgreSQL (with-postgres.sh, BATON_REQUIRE_PG=1): internal/ticket ok (1,281 s), internal/item ok, internal/api ok.
- scripts/with-postgres.sh scripts/guard-check.sh ./internal/ticket: every test with every guard on passed on both engines, and 230 cases, every case as expected; make_tickets_once fails TestMakeTicketsFromSteps on SQLite and PostgreSQL, as declared.
- scripts/gen-api.sh, then scripts/check-api-drift.sh: no drift, 187 operations. npm run typecheck: clean. Vitest --maxWorkers=2: 194 files, 1,750 tests passed.
- Playwright, one worker, a fresh UI build: 215, 214 and 154 on SQLite desktop and phone, 34 passed; on PostgreSQL desktop, 18 passed.

### Red runs and mutants
- Red, before each fix: TestMakeTicketsOnClosedArc (a done arc made a ticket, 200); TestMakeTicketsRefusedOnce (two violations for two steps); Vitest (stepsWithNone [2, 3] for [3]; firstStateNeeds missing); Playwright on the pre-fold UI, 9 of 9 at the intended line: 215's Shaping test (arc-step-none 1 for 0), done-step test (the call named steps 2 and 3) and tick test (checked), desktop and phone; 214's two foot lines and 154's one on the phone (3 tickets for 4, 1 for 2, 3 steps for 3 tickets).
- Mutants, each restored and checked with cmp against HEAD: S1 (the row in Shaping too) red in 215's Shaping test, desktop and phone; S2 (hasNone without the state) red in Vitest; S3 (each step's create reports into the command's violations) red in TestMakeTicketsRefusedOnce on SQLite and PostgreSQL.

### Tests
- TestMakeTicketsOnClosedArc, TestMakeTicketsRefusedOnce (internal/ticket): keep.
- arcPage.test.ts: a done step with none, and firstStateNeeds: keep.
- 215: Shaping lists tickets with no mark; a done step with no ticket (the call, the tick, the row, the phone's foot, the Later lane, Needs me, the dialog and what approving makes); a first state that needs a field (the tick off, ticked refused once through the page, unticked makes none): keep. 214's and 154's foot lines: keep, merged.

### Pictures
In the lane's scratch shots/, with INDEX.md's Fold section: fold-plan and fold-approve at 1280 and 390, Today (a build at 82e94b8f) | Built (e751792b), lead's view, a step settled done with no ticket. Option B's layout is unchanged; only the counts and the done step's row differ. The approve pictures, these and the lane's, show the box above the dialog.

## Fold check
- 7fe918c7: TestRefusedOnceOtherProblem pins item.make_tickets's refusal for a reason other than a missing field (the steps, then the create's detail; its code and fix; no fix_call). Red with that branch keeping the create's detail.
- 6578ed5b: 215's first-state test says the phone's pinned foot counts no ticket from a step while unticked. Red with the foot counting the steps with none, ticked or not.
- e751792b: in Plan review a step settled done with no ticket shows Building's Done mark; 215's done-step test asserts it, red before on desktop and phone.
- Checks at e751792b: typecheck clean; Vitest (arcPage and pages/arcs) 54 passed; Playwright 215, 214 and 154 on SQLite desktop and phone, one worker, 34 passed. Go: the make_tickets tests on SQLite and PostgreSQL, ok.

## Fold 2

The coordinator's rulings on the fold check's S4 (should) and N5 (nit), on hotfix-batch-41b from 3c36d8d7.

### Commits
- d00ec16b S4: item.make_tickets's one refusal words a first state's required_one_of as ticket.create does. withSets, the join ticket.create's needsWords now calls, adds the sets in workflow.OneOfText's words after the plain fields: each set's fields joined by "and", the sets by "or", and "; and" between the two kinds. The plain fields keep their names, joined by "and"; each set is its violations' one_of, the fields a step's ticket misses, named as the violations name them. With a set, the needs words end both sentences: "No ticket is made from steps 2 and 3 of PA-5: one made from a step has its title alone, and a ticket starts in backlog, which needs fields.severity; and fields.area, or fields.component." and "Take them off what backlog requires in the config, or make each ticket with ticket.create, its parent PA-5 and fields.from_item its step, filling fields.severity; and fields.area, or fields.component." A first state with required_fields alone is worded as before, so 215's assertion holds and no web code changed. TestMakeTicketsRefusedOnce gains a required_one_of config and a mixed one, on both engines.
- 7205bf35 N5: the refusal test's arc has a dropped step before the refused ones, which stay steps 2 and 3, as the page numbers them (stepsWithNone drops the dropped steps, then numbers). The server already read the live steps alone, so it is unchanged.
- 59cbefd7: item.make_tickets's reference row says the refusal names the fields, its required_one_of sets worded as ticket.create words them.
- firstStateNeeds already counts a required_one_of as needed. arcPage.test.ts:123 (from e6b7f591) checks it, so no case was added.

### Checks (at 59cbefd7)
- go test -count=1 -timeout 40m, SQLite: internal/ticket ok (291 s), internal/item ok (47 s).
- go test -count=1 -timeout 40m, PostgreSQL (with-postgres.sh, BATON_REQUIRE_PG=1): internal/ticket ok (1,817 s), internal/item ok (433 s).
- scripts/with-postgres.sh scripts/guard-check.sh ./internal/ticket: 230 cases, every case as expected (make_tickets_once fails TestMakeTicketsFromSteps on SQLite and PostgreSQL, as declared). Its run of every test with every guard on was stopped by a SIGTERM from outside the lane at 17:25, when a peer's quiet window began, after 424 passes and no failure. The two go test runs above are that same run, every guard on, and they passed on both engines.
- scripts/check-api-drift.sh: no drift, 187 operations, a reference row for each. npm run typecheck: clean. Vitest --maxWorkers=2: 194 files, 1,750 tests passed.
- No Playwright: no web code changed.

### Red runs and mutants
- Red at 3c36d8d7 with the new cases, SQLite: the required_one_of config's detail and fix said "fields.severity and fields.area", and the mixed config's "fields.severity, fields.area and fields.component". The required_fields case passed.
- Mutants, each restored and checked with cmp against HEAD and a copy: S4 (the sets named as plain fields, `andList(names)`) red in TestMakeTicketsRefusedOnce on SQLite and PostgreSQL, in the required_one_of and mixed detail and fix; N5 (the steps read with the dropped ones) red on both engines, "steps 3 and 4" for "steps 2 and 3"; firstStateNeeds without its required_one_of check red at arcPage.test.ts:123.

### Tests
- TestMakeTicketsRefusedOnce: keep. It now runs three first-state configs over the same two arcs and has a dropped step.

## Install

Installed with hotfix-batches 41a, 41b, 41c and 41d (candidate-41) as 3c51a1b8 at 2026-11-15 03:27. The full check passed at 14097541, in candidate-41 runs 1 to 4: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,242 cases), 1,323 browser tests on SQLite and 1,323 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked item.make_tickets' key, which is stored as the idempotency row's target and each made ticket's parent (14097541). Three failures from the busy machine each passed alone: the panic-after-cancel count on PostgreSQL (10 of 10 with the race detector), one guard case (the redaction plan's occurrence needs, on PostgreSQL), and e2e 158's widest-bar test on WebKit (14 of 14).

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
