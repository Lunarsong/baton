# Hotfix batch 29, agents move tickets as they work

BAT-164, under R384 (which revises R382). Server and web. Product-wide.

## Premise

R382 asked for a hand-off warning whose fix moved the ticket back to Ready. The first lane found that premise false at base 3ebe0006, and R384 replaced it:
- No seeded workflow moves an active ticket back to its ready state: Basic's in-progress leaves only to in-review and, human only, wont-fix (internal/workflow/basic.go:52-70); the arc seed's building leaves to checking or, human only, back (internal/workflow/arcs.go:114-123); a move along no edge is refused (internal/workflow/evaluate.go:275-285).
- No hand-off ends a session: handoff.write has release and park only (internal/api/resume.go:183-205).
- A hand-off in an active state was Not moved · handed off 8 hours after it was written (internal/ticket/behind.go, handoffUnmoved, HandoffUnmovedAfter), whoever had taken the ticket since.
- claim.take's reply had no warnings (internal/api/claim.go:42-50). The digest's behind part listed an agent's Not moved tickets by reason code only (internal/digest/digest.go:333-346). An agent's needs.get Check was empty (internal/needs/get.go:616-619).

## Changes

| Commit | Change |
|---|---|
| b2b3fff8 | claim.take without move_to, by an agent, on a ticket in a backlog or ready state answers with a warning, claimed_unmoved, on move_to. ClaimOut gains warnings, outside ClaimAckBudget as every reply's warnings are. The move comes from the ticket's own workflow: the first move into an active state from its state, or, from Basic's backlog, the move into ready and then into the active state (ticket.MovesToWork). A workflow with no such move gives no warning. |
| f5b2d0e9 | A ticket handed off in an active state, with no claim taken on it since, carries the claim flag handed_off beside unheld for BehindCheckAfter (a day). Only after that is it Not moved · handed off, on the card and in the Check rows of the people responsible, which now fall due at the same time. A claim taken after the hand-off ends both. |
| 0ffcca2b | An agent's digest behind rows and its needs.get Check list its own Not moved tickets (the digest's BehindMine rows), each with move: the move it needs, in a few words. The Check rows come at once, not after Check's day, oldest first. A moved ticket's row is gone. |
| bea5d367 | New workspaces' agent rules gain one line (1,132 of 2,000 characters). The texts of claim.take and handoff.write say it in a sentence each. api/openapi.json and web/src/api/schema.d.ts are regenerated for the whole batch. |
| 5fd678d7 | Web: the card shows handed_off as "handed off · waiting to be picked up" in unheld's place and outline. The ticket's hold line reads "Handed off · waiting to be picked up: in the ready lists of …". Past the day, the card shows "Not moved · not picked up" in the warning tone. |

How the card tells the two apart: while it waits, the card has claim_flags with handed_off and no behind. Once the day is up, it has behind handoff_unmoved and claim_flags with unheld. The server never sends both. handed_off appears only beside unheld and stale, and those three flags are shorter than the five that TestCardTitleAtWriteLimits measures, so CardBudget (1,128 bytes) holds. The test asserts this.

## The words as an agent and a person see them

claim.take on PA-7 in Ready without move_to (ticket version 3):

> PA-7 is claimed but still in Ready, so it reads Not moved. Move it into In progress now: claim.take again with move_to "in-progress" and expected_version 3. Next time, claim with move_to.

From Basic's Backlog:

> PA-8 is claimed but still in Backlog, so it reads Not moved. Move it into In progress now: ticket.transition to "ready" with expected_version 2, then claim.take again with move_to "in-progress". Next time, claim with move_to.

The move on an agent's own Not moved rows (digest and needs.get):
- working_unmoved: "move it to in-progress" (from backlog: "move it to ready, then in-progress")
- claimed_unmoved: "move it to in-progress, or release it"
- items_settled_unmoved: "move it to in-review"
- handoff_unmoved: "nobody picked it up: take it, or tell a person"
- items_untouched: "settle its items, or release it"

The seed rules' new line:

> - Move tickets as you work: claim with move_to into In progress; when you stop unfinished, write a hand-off and release it so the next agent picks it up; move it into review when done.

Operation texts, the sentence each gains:
- claim.take: "From a backlog or ready state, claim with move_to into the active state, or the ticket reads Not moved and the reply warns claimed_unmoved"
- handoff.write: "Stopping unfinished, release with it so the next agent picks the ticket up; done, move it into review"

handoff_unmoved's words, before and after:

| Where | Before | After |
|---|---|---|
| Check row's what (API) | Not moved: handed off but not moved | Not moved: handed off a day ago and nobody picked it up |
| CLI digest | handed off but not moved | handed off a day ago, nobody picked it up |
| Card, Not moved | Not moved · handed off (after 8 hours) | handed off · waiting to be picked up (outline, first day); Not moved · not picked up (after a day) |
| Ticket notice | Not moved: handed off but not moved. Pick it up and move it on. It clears when the ticket moves. | Not moved: handed off, nobody picked it up. Pick it up, or ask a person who should. It clears when someone claims it or the ticket moves. |
| Needs me Check title | impl-1 handed PA-2 off but did not move it | impl-1 handed PA-2 off and nobody picked it up |

## Tests and guards

| Test | Package | Grade | Red run |
|---|---|---|---|
| TestClaimTakeWarnsUnmoved | internal/claim | keep | guard claim_unmoved_warning off: no warnings |
| TestHandedOffWaits | internal/claim | keep | before the change: card behind handoff_unmoved at 9 hours; guard claim_flag_handed_off off: no handed_off; guard handoff_unmoved_untaken off: a ticket taken after its hand-off is Not moved |
| TestAgentNotMovedRows | internal/needs | keep | guard needs_agent_behind off: needs.get empty; guard behind_move off: no move |
| TestSeedRulesMoveTickets | internal/workflow | keep | against the previous rules: the line is missing |
| TestCardTitleAtWriteLimits (a line added) | internal/ticket | keep | none (a measure) |
| claims.test.ts, handed_off in unheld's place | web | keep | the previous claims.ts: unheld shown |
| holdLine.test.ts, handedOffWaiting and the hold line | web | keep | the previous holdLine.ts: no export |

The guard cases are in internal/claim/guardcases.txt and internal/needs/guardcases.txt, on both engines.

## Checks

- Go, both engines (with-postgres): internal/claim, ticket, item, digest, needs, api, cli, workflow, identity, workspace, entry all pass.
- Guard checks, one package at a time on both engines: internal/claim 92 cases, internal/needs 99, internal/digest 9, internal/ticket 204, every case as expected.
- gofmt clean, go vet ./... clean, TestImportGraph passes.
- gen-api regenerated; check-api-drift: none, 180 operations.
- Web: typecheck clean. Vitest over src/lib and the ticket and board pages: 99 files, 1,111 tests pass. npm run build passes check-bundle.
- Playwright, with the bundle and binary rebuilt (BATON_E2E_BUILD=1), desktop and phone: 74-not-moved-live, 161-card-badge-fits and 100-claims, 6 of 6 pass. The first run caught a fault: the ticket's hold line said "Handed off · waiting to be picked up" for a release three days old. handedOffWaiting now also requires the release to be less than a day old, and holdLine.test.ts covers that case.

## Review (round 1)

Direction: the work does what R384 asks: no new edge and no hand-off warning; a handed-off ticket reads "handed off · waiting to be picked up" in an outline for a day, then Not moved · not picked up with the responsible person's Check row; a claim taken after the hand-off clears it; claim.take warns claimed_unmoved with a fix that works when sent; an agent's digest and needs.get list its own Not moved tickets with their moves; the seed rules carry R384's line.

Findings:
- blocker: the card's "handed off · waiting to be picked up" cuts its words at every desktop board width. A probe served a card with claim_flags [handed_off] and measured it as spec 161 does: the words need 232 px; the card's content is 188 px at 1024 and 1280 and 205 px at 1440 (the card shows "handed off · waiting to be pic"); at 390 it fits (326 px). Spec 161 has no handed_off card. Fix: words that fit, or a badge that wraps, chosen against the board's design, and a handed_off case in 161.
- nit: the ticket's hold line (handedOffWaiting) reads any release under a day old in an active state as handed off. A ticket released in backlog or ready, then moved into an active state by a person, reads "Handed off · waiting to be picked up" on its page while its card reads unheld. Fix: also require the release to come after the state's entry.

Mutants, by the review, each on SQLite and PostgreSQL, restored and compared with cmp:
- handoff_unmoved flagged at once (the day's test dropped): killed by TestHandedOffWaits at handedoff_test.go:80 (the card reads handoff_unmoved at 9 hours).
- the claimed_unmoved warning's move_to into a non-active state (the first step, ready, in place of the last): killed by TestClaimTakeWarnsUnmoved at unmoved_test.go:47.

The merge with hotfix-batch-29h has two conflicts and two auto-merged faults; they are listed in that branch's record, under its Review.

Verdict: not yet; merge after a fold for the card's words.
