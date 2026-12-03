# Hotfix batch 28, server lane: proposals, plain steps, refusals and the transition schema

BAT-137, BAT-143 parts 2 and 3, BAT-128 and BAT-125, under R367. Product-wide (R147).

## Premise note

Confirmed against the code at 8c95fc86 before any change:

1. BAT-137: `checkProposedMove` (internal/ticket/propose.go:64-83) loads the space and adds the template, but never calls `withArc(tk.Type)`, which `loadTarget` (internal/ticket/update.go:235) does; so `proposableMove` judged an arc's move by the ticket workflow. Red: TestArcMoveProposal answered 422 not_proposable "No move leads from idea to to-shape". The proposal's line (internal/proposal/move.go `moveLine`) read the workspace workflow's labels too.
2. BAT-143: item.add and item.update (internal/item/handlers.go) answer `item`, `existing`, `similar`, `hint` and `event_seq`, with no warnings. The pattern followed is decision.raise's context_missing (internal/decision/contextmissing.go): a `problem.Violation` under `warnings`, its fix in the detail, never passed through the agent-checks refuse setting.
3. BAT-128: the refusals name state ids: internal/workflow/evaluate.go `notAllowedDetail` and the guards' details, internal/ticket/transition.go:471, internal/ticket/propose.go:29-39. Red: an arc moved to where it stands read "PA-1 cannot move from to-shape to to-shape."
4. BAT-125: `TicketTransitionBody.ExpectedVersion` carried `omitempty`, so api/openapi.json listed only `to` as required, while core answers 428 version_required without it.

Plan: the five steps in the brief's order. Verification standard: every behavioural change has a test that was red without it (run against a scratch worktree of 8c95fc86 with the new tests copied in), green with it, on SQLite and PostgreSQL.

## Each card's change

- **BAT-137.** `checkProposedMove` reads the ticket's own type's workflow (`sp.withArc(tk.Type)` before the template), so an agent's proposal of an arc's Shape this (idea to to-shape, a human-only edge) is filed and a person approves it. The proposal's line names the states by the ticket's own type's labels ("Move PA-1 from Idea to To shape").
- **BAT-143 part 2.** item.add and item.update return `warnings`, never refusals, on `text` and `done_when` (`fields.text` and `fields.done_when` on update, when the change sets them), for every writer. Guard `item_plain_steps`.
  - `item_numbered`: the text starts with its own number or label, then a space: Step, Phase, Stage or Part and a number (with or without a mark), S and a number with a mark (S2., S2:, S2 -), or S and a number before a capital (S1 Add); a number with a mark (1., 1), 1:, 12 -); #1; (a), (1), (iv); a). The detail gives the text without it, its first letter a capital. "S3 holds the backups" and "2 players can share a seat" are not numbered.
  - `item_code_words`: three or more code words, and at least a third of the text's words. Code words: a backticked span (one word), a --flag or -f (with =value), NAME=value, an operator (<= >= == != && ||), a path (starting /, ./, ../ or ~/, or with two slashes, or a slash and a file extension), a file name with a known extension, snake_case, camelCase with two lower-case letters before the capital and one after (macOS and iPhone are names), PascalCase of three humps or more (GitHub and JavaScript are names), a call (a.b(), run()), and a dotted name whose first part is two lower-case letters or more (item.add; e.g. is a word). The detail says to write the outcome a person outside the work understands and put the code words in the ticket made from the step.
- **BAT-143 part 3.** The writing rule, in R367's words: a new workspace's agent rules (`workflow.SeedAgentRules`) gain one bullet; item.add's summary and its text and done_when descriptions say it. No other planner instructions exist in the product to carry it.
- **BAT-128.** Transition refusals name states by the ticket's own type's labels, a state with no label by its name: transition_not_allowed, summary_edit_required, handoff_required, claim_required, items_unsettled, blocked, review_required, wip_limit_reached and not_proposable. A target the workflow does not hold is named as sent. A move to the state the ticket stands in reads "PA-1 is in To shape already."; when it entered that state in the last five minutes, "Someone moved PA-1 to To shape a moment ago, so it is there already." The web and the CLI show the server's words; the arcs' Shape this toast now carries them.
- **BAT-125.** `ticket.transition`'s `expected_version` is required in the schema (api/openapi.json, web/src/api/schema.d.ts). A body whose one schema fault is that missing field still answers 428 version_required, as core does (internal/httpapi/errors.go). The web's transition calls all send it (typecheck, with the field required). The CLI sends the body its caller writes, and its operation help reads the field as required from the description. TestTransitionVersionRequired pins the description and the committed file.

## R368

The coordinator's rulings on this lane's open points, as built:
- "A moment ago" is the last five minutes in the state; older, the refusal says the ticket is there already.
- A missing required `expected_version` answers 428 version_required. Only two bodies list it as required in api/openapi.json: `TicketTransitionBody` and `ViewDeleteBody`. Both reach the one mapping in internal/httpapi/errors.go (a schema refusal whose one violation is that field). TestTransitionVersionAndAck (internal/ticket) and TestViews (internal/view) pin each; both answered 400 validation_failed without the mapping.
- `ticket.transition`'s `expected_version` is an integer, not nullable (`nullable:"false"`). Without `omitempty` the pointer read `[integer, null]`, which let null past the schema and pushed the all-wrong-body refusal 3 bytes past its envelope (TestEverySchemaRefusalFits). Null is refused 400, as before the change; TestTransitionVersionRequired pins the type. `ViewDeleteBody`'s `expected_version` stays `[integer, null]`, as it was.
- No plan-step warnings on the web in this batch: agents get them through the API and the CLI.

## Commits

| Commit | Card | Change |
|---|---|---|
| 57898f0d | BAT-137, BAT-128 | A proposed move is judged by the ticket's own type's workflow; refusals name states by their labels; "a moment ago" |
| 3e1b2634 | BAT-143 parts 2, 3 | item.add and item.update warn on a numbered or code-word step; the writing rule in the agent rules and item.add's description |
| f6ad49a4 | BAT-125 | `expected_version` required in ticket.transition's schema; a lone missing one maps to 428 |
| fb33122b | R368 | view.delete without `expected_version` answers 428, pinned in TestViews |
| 3654aeaf | BAT-125 | `expected_version` a required integer, not nullable |

This record is committed after them.

## Checks

Counts are the runs' own. Both engines means one run under scripts/with-postgres.sh with BATON_REQUIRE_PG=1, SQLite and PostgreSQL subtests together.

### Checks run

- Red runs (scratch worktree at 8c95fc86 with the new tests): TestArcMoveProposal, TestRefusalsNameLabels, TestMoveRefusalNamesLabels, TestItemPlainWarnings failed; TestTransitionVersionRequired failed on the committed api/openapi.json before scripts/gen-api.sh.
- Red run for the 428 mapping (scratch worktree at f6ad49a4 with internal/httpapi/errors.go from 3e1b2634 and the new TestViews): TestViews/sqlite and TestTransitionVersionAndAck/sqlite both answered 400 validation_failed, want 428.
- Red run for the type: TestTransitionVersionRequired failed on the committed api/openapi.json ("[integer null]; want integer") before scripts/gen-api.sh; green after.
- Final code, both engines, -timeout 40m: internal/proposal (197s), internal/item (81s), internal/ticket (484s), internal/workflow, internal/api, internal/identity (295s), internal/workspace (123s), internal/view all ok at 3654aeaf's code less the type fix; then internal/httpapi (116s), internal/api, internal/view, internal/cli (134s) and internal/ticket's TestTransition tests ok with it.
- go vet ./... clean; TestImportGraph (internal/app) ok; scripts/check-api-drift.sh: no drift, 180 operations; gofmt clean; web typecheck clean after the regenerated schema.d.ts.
- guard-check, each package alone, both engines: internal/proposal 90 cases, every case as expected (201 tests pass with every guard on); internal/item 49 cases, every case as expected (81 tests), item_plain_steps red on TestItemPlainWarnings (both engines) and TestPlainStepRule; internal/ticket 204 cases, every case as expected (472 tests pass with every guard on). Also the other packages whose code changed, each alone: internal/httpapi 43 cases (79 tests), internal/workflow 35 cases (86 tests), internal/api 4 cases (26 tests), every case as expected.
- Web build (npm --prefix web run build) and a binary from it (go build ./cmd/baton); Playwright on SQLite, --workers=1, desktop and phone: 04-drag, 151-focus-change, 49-waits, p27-calm-board, 140-move-proposal, 152-focus-proposal, 187-needs-updating and 47-needs-me, 78 passed and 4 skipped by the specs' own conditions (140's captures run only with BATON_SCREENS; p27 line 60 skips without a ticket in ready), none failed. The binary predates the type fix, which changes no page and only how the server takes a null version.
- R90 triage:
  - internal/ticket on both engines hit go test's default 10-minute timeout (TestGoldenSizes/postgres running at the cut, machine load near 16 from the other lanes); rerun with -timeout 40m, as check-all passes its own timeout.
  - TestEverySchemaRefusalFits (internal/httpapi) failed on ticket.transition: a 1,385-byte refusal against the 1,382-byte bound. Cause: the required pointer had become nullable, so the test's body sent a string for it and the refusal grew. Fixed in the schema (not nullable), not in the test; a first try that taught the test type lists broke six other operations' bounds and was dropped.
  - guard-check's two ok* cases in internal/proposal (code_reissued, TestCollectAfterReissue, a 500 with the guard off) predate this lane and are as expected.

## Review (round 1)

**Direction fit.** The branch does what R367 and R368 ask of its cards. BAT-137 judges a proposed move by the ticket's own type's workflow. BAT-143 parts 2 and 3 warn and never refuse, and add the writing rule. BAT-128 names states by their labels and says "a moment ago" within five minutes. BAT-125 makes the transition's `expected_version` required, and the 428 mapping covers view.delete. Finding 1 below is one more read of the ticket's workflow that BAT-137's rule (R221) reaches.

**Verdict.** Merge, with the two applied items. Finding 3 goes to a fold.

**Findings.**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | should | `moveEdge` (internal/proposal/move.go) read a proposed move's edge from the ticket workflow, never `ForType`. An arc's Shape this stored none of the arc edge's roles (R251), so a person without them could approve it once the edge changed. | Applied in `60c2844e`. Red: `TestArcMoveProposalKeepsArcEdge` on both engines, where pat's approval answered 200. Green with the edge read through `ForType`. Keep. |
| 2 | nit | Plain-step false positives. Three dates written 3/11/2026 warned `item_code_words`; "12 - 15 players can join a table" warned `item_numbered`. | Applied in `b5acec60`: a word with two slashes is a path only if it has a letter, and a number followed by a number is a range. Red: both new rows of `TestPlainStepRule`. A third new row, three code words in thirteen words, stays plain and kills M3. Keep. |
| 3 | should | Refusals still naming state ids (BAT-128): human_only on a move (ticket/transition.go:270, "Moving PA-1 to to-shape is human-only"); the move's confirmations (:295, :298); required_fields_missing on a move and its proposal (:544, ticket/propose.go:138); one open wait (:601); arcs_permission_required (ticket/arcs.go:38); the update and summary refusals that name the state a ticket is in (update.go:213, summary.go:572). | For a fold: wrap each in `cfg.StateLabel`, with the tests that assert their words. |
| 4 | nit | "A moment ago" is wrong for a ticket created in its state: create sets `StateEnteredAt` to now (ticket/create.go:184). A move to a ticket's initial state within five minutes of its creation reads "Someone moved PA-1 to Backlog a moment ago", though nobody moved it. Read, not probed. | For a fold: say it only when the state was entered by a move. |
| 5 | nit | Heuristic limits: "Part 2 of the tour shows the seats", "3. Dezember ist der Start" and "S3 Glacier holds the backups" each warn `item_numbered`. A probe showed this; the rows are not committed. | None: a warning only. |
| 6 | nit | `ViewDeleteBody`'s `expected_version` is still `[integer, null]`. A null passes the schema into core, while ticket.transition refuses one 400. The 428 mapping keys on the validator's literal detail "expected_version is required" (httpapi/errors.go), so any later operation that requires the field also answers 428, as R368 asks. A change to that wording would turn them back to 400; `TestTransitionVersionAndAck` and `TestViews` catch that today. | For a fold: `nullable:"false"` on view.delete, then gen-api, drift, `TestViews` and `TestEverySchemaRefusalFits`. |

**The human-only floor (lens 1).** Only a person approves an arc's human-only move. Three things refuse an agent:
- The transition's own check, which runs before the proposal is consumed (core/bind.go, Authorize then `consumeProposal`). `RequireHumanOr` (ticket/transition.go:269) refuses an agent on a human-only edge. `arcMove` (ticket/arcs.go:39-43) refuses an agent on a human-only arc edge even when it holds arcs approve.
- The proposal's floor (proposal/hook.go `Consume`), which refuses an agent for any operation outside the approval table (focus.change and doc.save).
- Once the edge is no longer human-only, the floor is what refuses the agent. `TestArcMoveProposalKeepsArcEdge` pins this.

The approved move runs as the person who approves it, and `proposal.approved` names the proposer (hook.go `Approved`): read, not probed. No batch operation can approve a proposal.

**Mutants** (each restored and compared with `git show HEAD:<file> | cmp`):

| Mutant | Result |
|---|---|
| M1a: `agentApproves` passes any agent holding arcs approve | Killed by `TestAgentApprovesOnlyTableOperations`. `TestArcMoveProposal`, `TestAgentApprovalNamesEdgeRoles` and `TestMayApprove` stayed green, because the transition's own check refuses first. |
| M1b: `Consume`'s floor passes an agent holding arcs approve | Killed by `TestArcMoveProposalKeepsArcEdge` on both engines (422 invalid_reference, want 403 human_only). |
| M3: the code-words threshold halved, a sixth of the words instead of a third | Killed by `TestPlainStepRule`'s new row. The lane's table had no plain row with three code words. |

**Checks.** The lane's results are reconciled with its logs. final-go.log has eight packages ok. Its one failure, httpapi's `TestEverySchemaRefusalFits`, was triaged and fixed in `3654aeaf`, and final2.log has httpapi, api, view, cli and ticket's transition tests ok. No test skip is added on the branch. This review's runs, all on both engines:
- `TestPlainStepRule` and `TestItemPlainWarnings`;
- `TestArcMoveProposal` and `TestArcMoveProposalKeepsArcEdge`;
- internal/proposal whole (204 tests and subtests pass) and internal/item whole (81 pass), at `60c2844e`'s code;
- each mutant against its killer;
- guard-check on internal/proposal, run alone, with the two new rows (`proposal_floor` off fails `TestArcMoveProposalKeepsArcEdge` on both engines): 92 cases, every case as expected. The two `ok*` rows are `code_reissued`'s, as before.
