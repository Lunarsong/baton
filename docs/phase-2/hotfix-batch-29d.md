# Hotfix batch 29, agent guidance

An agent refused a move only a person may make is handed a ready proposal instead of being told to ask (BAT-155), a review is not offered to an agent assignee that can't submit it (BAT-151), and two wordings (BAT-153). Every part is product-wide (R147). Built on 3ebe0006.

## Premise

- `internal/ticket/propose.go:151` (proposeFix) gave an agent's human_only a text fix that led with "A person makes this move on the web", named the propose scope only as a need, and carried no `fix_call`.
- `internal/core/cmd.go:221` (RequireHumanOr) took the fix as a string and rebuilt the refusal in its role-fit loop, with no way to carry a call.
- `internal/core/stages.go:282` (floorRefusal) answered an agent's proposable workspace operation (member.update, config.change and the rest) with "A human does this in the web UI; ask lead.", the line that sends an agent to chat.
- `internal/ticket/reviewneeds.go:200` offered the review row to any assignee, and `:434` (assignedBeyond) counted any assignee outside the writers, so an agent assignee without write held the row where no one could review it.
- `internal/ticket/transition.go:496` kept the general "Move KEY to one of the allowed states." fix on the moment-ago refusal.
- `web/src/pages/arcs/FocusChange.tsx:614` had no branch for an arc in To shape; `web/src/pages/Arcs.tsx:463` says "Ready to shape".

## Changes

| Commit | Change |
|---|---|
| f73d67c1 | **The refusal (BAT-155).** `core.ProposeWay` builds the way: with the propose scope, the fix "File it as a proposal with fix_call (proposal.create), replacing each <placeholder>: a person approves it under Approve, so don't ask for it in chat." and a `fix_call` of proposal.create with the operation, its params, its body as proposed and a reason placeholder; without it, the fix says the connection lacks the propose scope and how an admin adds it (Team, then the agent, then its connections, propose), and no call. ticket.transition's human_only uses it for every proposable human-only edge (Won't fix, an arc's Shape this, send back to shaping from Building, drop), with a placeholder for each required field or reason the body lacks, from the move's own verdict (`<text: at most 200 characters>` for wont_fix_reason). floorRefusal uses it for every proposable workspace operation: config.change, member.add, member.update, member.remove, template.edit and lint_allow.add. RequireHumanOr carries a `Way` (fix and call). Over RefusalBudget, the proposed body becomes a placeholder for the request's own; past that, at the write limits, the fix names the call in words and leaves it out. The golden-size world's agent with propose fits at 20 roles of 40 characters (TestGoldenSizes). Guard `propose_way`. |
| 09d2182b | **The rule (BAT-155).** New workspaces' agent rules gain "Propose a move or change only a person may make (Won't fix, say) with proposal.create, never ask for it in chat: a person approves it under Approve." ticket.transition's and proposal.create's summaries say it; the API reference's rows follow; api/openapi.json and web/src/api/schema.d.ts regenerated. |
| ddc84813 | **Review and an assignee that can't submit it (BAT-151).** An agent assignee that is not among the reviewing agents (no live connection in the workspace that holds write, disabled, a viewer) is not offered the row, and assignedBeyond passes over it, so the row goes where it goes without that assignee. Needs me, ready_for=me and the digest read the same rows. Guard `review_assignee_able`. |
| 6a1f24de | **Wordings (BAT-153).** Change focus's Later row reads "Ready to shape" for an arc in To shape no planner holds (`shapeWords` in web/src/lib/arcs.ts). The moment-ago refusal's fix reads "Nothing to move: ticket.get (GET /v1/tickets/KEY) reads KEY as it is now." |

Not covered: agent.create and connection.add, connection.update and connection.revoke, instance operations that name no workspace to propose in; item.update and focus.change, whose refusals are not human_only; human-only fields set by ticket.update and ticket.transition, a separate refusal.

Enrolment's default ticks are unchanged.

## The refusal, before and after

An agent's `ticket.transition` of PA-1 to Won't fix with no fields:

- Before, with or without propose: fix "A person makes this move on the web; or propose it: proposal.create (POST /v1/workspaces/PA/proposals) with "operation": "ticket.transition", "params": {"key": "PA-1"}, this body less idempotency_key as "body", and a reason; it needs the propose scope, and a person approves it under Approve.", no fix_call.
- After, with propose (862 bytes): the fix above, and fix_call `POST /v1/workspaces/PA/proposals` with `{"idempotency_key": "PA-1:propose:wont-fix:1", "operation": "ticket.transition", "params": {"key": "PA-1"}, "body": {"expected_version": 1, "to": "wont-fix", "fields": {"wont_fix_reason": "<text: at most 200 characters>"}}, "reason": "<why, for the person who approves it>"}`.
- After, without propose (557 bytes): "A person makes this; you propose it with proposal.create, which needs the propose scope, and your connection c_…HV4W lacks it: an admin adds it on the web (Team, then impl-1, then its connections, propose), from your next session.", no fix_call. The review rewords it at 56026a08 (Review, finding 3).

## Tests

| Test | Grade | Red run |
|---|---|---|
| TestHumanOnlyMoveNamesProposal (internal/proposal): the fix, the call, Won't fix's and an arc drop's placeholders, the call filled in files the proposal, no propose, a body over the budget, a move that is not proposable | keep (rewritten) | `propose_way` off, both engines: the fix read "A human does this in the web UI; ask lead.", no fix_call |
| TestFloorRefusalNamesProposal (internal/proposal): member.update's call, filled in, files the proposal; config.change's fits with its body as a placeholder | keep | `propose_way` off, both engines |
| TestNeedsReviewClaimAssigned (internal/needs): impl-1, assignee by its claim, without write; coord-1, assigned, without write; Needs me and ready_for=me | keep (extended) | before ddc84813, both engines: under true coord-1 kept its row and impl-1 got none; under "session" impl-1 kept solo without write |
| TestMoveRefusalNamesLabels (internal/ticket): the moment-ago fix offers no other state | keep (extended) | before 6a1f24de, both engines: "Move PA-1 to one of the allowed states." |
| arcs.test.ts, shapeWords | keep | before the 'ready' branch: "Not sent to shape" |

## Checks

- gofmt clean; go vet ./... clean; TestImportGraph passes; scripts/gen-api.sh regenerated api/openapi.json and web/src/api/schema.d.ts, and scripts/check-api-drift.sh reports no drift over 180 operations.
- guard-check on internal/proposal, internal/needs, internal/ticket and internal/core: 497 cases. One mismatch, awaits_human_leaves_docs on PostgreSQL, a 5-minute case timeout under load; TestAwaitsHumanLeavesDocs passes on both engines when run again. With every guard on, internal/ticket failed TestGoldenSizes, which pinned the old fix text: it now checks both agents' fixes, and an agent with propose at 20 roles first went over the budget by 12 bytes, which the last fitting step fixes. TestGoldenSizes passes on both engines.
- Package suites on both engines: internal/workflow, internal/workspace and internal/api pass. internal/identity, internal/decision and internal/cli failed when the run's PostgreSQL cluster shut down mid-run (connection refused, "the database system is shutting down"); they are to be run again.
- Web: typecheck passes; src/lib/arcs.test.ts 17 of 17; e2e/151-focus-change.spec.ts on desktop, one worker, 5 of 5, with the new Ready to shape check.

## Review

Round 1, adversarial review of 5c8d6871 (base 3ebe0006).

**Direction fit.** The work does what the cards ask. The owner's report (agents ask in chat for Won't fix) is answered where the agent is refused: the fix says to file a proposal and never ask in chat, with proposal.create ready in fix_call, and the seed's agent rules and both operations' summaries say the same. BAT-151 is R370's missing check, and BAT-153's words match Arcs. Enrolment's default scopes are unchanged, as the brief required. Every part is product-wide.

**Verdict: merge.** Finding 1 goes to a fold; it doesn't block, because the shapes it covers are bodies no proposal may carry, and proposal.create's own refusal names the way.

### Findings

1. **should, design: a floor refusal offers a call that proposal.create refuses.** An agent's member.add of a person (access member, viewer or admin) and member.update to admin get a fix_call; filled in and sent, it is refused 422 not_proposable ("adds an agent member only", "No proposal may give admin access"). The probe showed this on both engines. The rules live in internal/proposal (notProposable), which core can't import. Fix: in a fold, give the proposable inputs a method naming a body no proposal may carry (beside ProposalBody), used by notProposable and by floorRefusal, which then keeps human_only's own fix for such a body.
2. **should, applied at 3f6b40ef: a move sent with a summary edit got a call that failed.** ProposalBody keeps summary and confirm_review, and proposal.create refuses both (R246), so the call was refused 422 not_proposable. proposeWay now leaves both out, and the proposal carries the move alone. TestHumanOnlyMoveNamesProposal gains the step. Red on both engines before the change: the proposed move carried "summary", and proposal.create answered 422.
3. **should, applied at 56026a08: a session started before its connection gained propose was told to have an admin add it.** A session holds the scopes it started with, and an added scope waits for the next session. The fix said "your connection c_… lacks it: an admin adds it", which is false once the scope has been added. It now reads "…and this session lacks it: a session holds the scopes your connection c_… had when it started, so start a new one if an admin has added propose since; otherwise an admin adds it on the web (Team, then impl-1, then its connections, propose)." TestHumanOnlyMoveNamesProposal gains the step: connection.update adds propose, and the same session is refused again. Red on both engines before the change. A new session gets the call (probe).
4. **nit: a call sent verbatim files its placeholders.** fix_call's contract is a request the caller may send as it is. A call sent without its placeholders filled files a proposal whose reason reads "<why, for the person who approves it>", and Won't fix's "<text: at most 200 characters>" passes as a reason. The placeholders also differ from required_fields_missing's "…". Fix, for the coordinator to decide: proposal.create refuses a reason or field that is still a placeholder.
5. **nit: fitProposal's last step (leave the call out, name it in words) is reached by no test.** TestGoldenSizes and the big-body case both keep the call. Reached after the role loop, it would also overwrite the fix that names config.get for the cut roles. Fix: keep that clause when the loop cut roles, or show that the branch can't be reached.
6. **follow-up, not this card: an agent without write that holds a review state's named role still gets the row by role** (reviewSpace's role path; INFERRED from the code, not probed). R358 and R370 leave out an agent that can't submit; the role path doesn't check write.

### Lenses checked

- **The call, filled in, files the proposal** on both engines for Shape this, send back to shaping (from Building and from Plan review), send back from Checking, drop, Won't fix, config.change (its body a placeholder at the seed's size), member.add of an agent (and at 20 roles of 40 characters with a 40-character handle, its body a placeholder, 756 bytes), member.update, member.remove, template.edit (1,412 bytes, its body whole) and lint_allow.add. The exceptions are finding 1, and finding 2 before its fix.
- **No leak:** a config.change named for a workspace the agent isn't in (PB) and for an unknown key (ZZ) get the same refusal, apart from the key and the key's hash in the call's idempotency key.
- **Rules text:** the seed's agent rules are 1,098 characters (at most 2,000). The two summaries and the API reference rows describe the present state.
- **BAT-151:** Needs me (ticket.Review), ready_for=me and the digest (ticket.ReviewsMine) all read reviewSpace, so they agree.

### Mutants (both engines, each restored and checked with cmp and git diff)

| Mutant | Killer |
|---|---|
| ProposeWay offers the call without the propose scope | TestHumanOnlyMoveNamesProposal (internal/proposal) |
| floorRefusal leaves "A human does this in the web UI; ask lead." | TestFloorRefusalNamesProposal (internal/proposal) |
| Review offered to an agent assignee without write (assigned = r.assigned) | TestNeedsReviewClaimAssigned (internal/needs), 6 subtests |

### Checks

- The lane's reruns, at 5c8d6871, from test binaries built there, both engines (PostgreSQL required): internal/identity (151 tests), internal/decision (76), internal/cli (110), internal/template (8), internal/secevent (8), internal/ticket (158), internal/proposal (62) and internal/needs (46) pass. In internal/core (65), only TestBusyAfterLockTimeout/postgres failed, "busy after 1.67s", with nine packages running at once; run alone, it passes 3 of 3 on both engines.
- Applied commits: TestHumanOnlyMoveNamesProposal, TestFloorRefusalNamesProposal and TestGoldenSizes pass on both engines; gofmt and go vet are clean on core, ticket and proposal. The package suites above ran before these commits.
- guard-check on internal/proposal and internal/needs at 3f6b40ef, whole log kept: 195 cases. With every guard on, 210 and 191 tests pass, with no PostgreSQL subtest skipped. 194 cases are as expected, among them propose_way (TestHumanOnlyMoveNamesProposal, TestFloorRefusalNamesProposal) and review_assignee_able (TestNeedsReviewClaimAssigned) on both engines; code_reissued's two ok* cases predate this batch. The one mismatch, needs_review on PostgreSQL, timed out at 5 minutes while a quiet window had stopped the run; run alone, it fails as expected ("pat's Review: [], want PA-1 then PA-3").
