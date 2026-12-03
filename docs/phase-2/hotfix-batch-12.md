# Hotfix batch 12: an agent proposes a human-only move, and a person approves it (BAT-42, R244)

**Summary.** ticket.transition becomes proposable for a move refused only because its edge is human-only, on batch 7a's item.update pattern (BAT-65). An agent's human_only refusal names the proposal.create line for that move; a person approves on the web, and the move runs under the person's authority with the proposed fields. Needs me's Approve row and the proposal's card say the move in words. For every operator (R147).

## Premise

Confirmed at 121caa20, only what the parts change.

**The operation and the proposal set.**
- ticket.transition (`internal/api/register.go:350-359`) is not `Proposable`; its Errors lack proposal_mismatch, request_closed and not_proposable, and its Events lack proposal.approved, which `validateProposable` (`internal/registry/registry.go:339-363`) asks of a proposable operation. `TicketTransitionBody` (`internal/api/ticket.go:204-219`) has no `proposal` member and its input no `ProposalKey`/`ProposalBody` (item.update's: `internal/api/item.go:111-117`).
- `ProposableOperations` and proposal.create's enum (`internal/api/proposal.go:14`, `:41`) end at item.update; `decodeStored` (`internal/proposal/what.go:44-87`) refuses any other operation; `whatLine` (`:91`) and `stale` (`:216`) have no move; `versionOf` and `placeTarget` (`internal/proposal/target.go:238`, `:261`) name no ticket.
- An operation's own rules over a proposed input run at proposal.create through `core.UseProposedCheck` (`internal/core/proposed.go:28`; run at `internal/proposal/create.go:111`), as template.edit and lint_allow.add register theirs.
- A member, not only an admin, approves an item.update (BAT-65): four places name item.update alone, the hook's `who_can` (`internal/proposal/hook.go:60-63`), `canApprove` and `whoCanApprove` (`internal/proposal/read.go:105-122`), and Needs me's rows for a member (`internal/proposal/needs.go:39-42`).

**The move and its refusal.**
- The edge's `human_only` guard (`internal/workflow/config.go:363-364`) is checked at stage 7 by ticket's `Authorize` (`internal/ticket/transition.go:218-247`) through `Cmd.RequireHuman` (`internal/core/cmd.go:212-239`), whose fix is `HumanOnly`'s "A human does this in the web UI; ask …" (`internal/problem/constructors.go:79-83`): an agent is told of no proposal. The refusal is fitted to `RefusalBudget` (1,536 bytes) by cutting `who_can`'s roles.
- Basic's human-only edges (`internal/workflow/basic.go:62-68`): approve and reject out of awaiting-approval (a state that awaits a human, `AwaitsHuman`, `internal/workflow/approval.go:54`), any open state to wont-fix (awaiting-approval included), and reopen (with `requires_reason`). wont-fix requires `wont_fix_reason`, a field only a person writes (`basic.go:78`; `humanOnlyField`, `internal/ticket/fields.go:288`).
- An approval consumes its proposal at stage 7, after `Authorize` and before `Version` (`internal/core/bind.go:110-121`); `Cmd.CheckVersion`'s conflict fix is "Merge your change into 'current' and resend" (`internal/core/cmd.go:371`), which an approver, who must send the body as proposed, cannot do.
- Every event of an approved command names the proposal and its proposer (`stampProposal`, `internal/core/proposal.go:58-73`), and proposal.approved names the result event (`internal/proposal/hook.go:180-230`).

**The words.**
- Needs me's Approve row is an `OwedRow` whose `What` is `op + ": " + reason` (`internal/proposal/needs.go:59-60`): "ticket.transition: …". Decide's Approve tab lists proposal.list's rows (`ProposalRowLink`, `web/src/pages/decide/ApproveTab.tsx:225-250`): the server's `what`, the proposer and the time left; `ProposalRow` (`internal/api/proposal.go:83-99`) carries no reason and no ticket title.
- The web's approval routes and labels are `PROPOSAL_ROUTES` and `OPERATION_LABELS` (`web/src/lib/approvals.ts:417-429`, `:507-519`); `proposalApproveProblem` (`:791-805`) takes a member for item.update only. A state's display name is its `label`, else its key (`stateLabel`, `web/src/lib/workflow.ts:29`).
- `baton wait --ticket KEY` (`internal/cli/wait.go:176`) wakes on a ticket's events, a move included.

**Plan.**
1. ticket.transition is `Proposable`: `proposal` on its body, `ProposalKey`/`ProposalBody`, the set and the enum, its Errors and Events. A proposal names `key` and a body of `to`, `fields`, `reason` and `expected_version` (required); `summary`, `confirm_open_waits` and `confirm_wip` are a person's own and not proposable. ticket registers a proposed check: the edge must exist and be human-only (else not_proposable, with the fix to make the move itself), neither end may await a human (else not_proposable: Approve holds it), and the target's required fields and the edge's reason are checked as the approval will. The proposal reads "Move PA-19 from backlog to Won't fix" (labels, else keys), and is stale once the ticket's version moves.
2. A person approves by sending ticket.transition with the proposal on the web; the move runs as that person. A member approves as an admin does (the set of member-approvable operations: item.update, ticket.transition). A version conflict on an approval says to deny it and propose again.
3. An agent's human_only for a proposable move names proposal.create of ticket.transition with the ticket, within the refusal budget.
4. The web: the route and label; the move's card; Needs me's and the Approve tab's rows say the move, the reason, the proposer and the ticket's title (the rows gain `reason` and the ticket's `title`).
5. The README's agent walkthrough.

**Verification.** Each behaviour with a test red without it; the proposal, ticket, core, api and registry packages and internal/app on SQLite and PostgreSQL; gen-api and drift; namescan; the web's typecheck, Vitest, build and guard-check; a new Playwright spec, desktop and phone. Mutants: the human-only gate, the approval-state exclusion, the stale-version refusal, the move running as the proposer.

## Parts 1 to 3: the proposal, the approval, and human_only's way (the server)

The three parts share their files (`internal/proposal/move.go`, `internal/ticket/propose.go`, `internal/core/cmd.go`, the API's types), so they are one commit, 9ca0d126.

**Cause.** ticket.transition was not proposable, so an agent refused a move along a human-only edge (to wont-fix, say) could only raise a decision, which moves nothing; its human_only said "A human does this in the web UI" and named no way. An approval's version conflict told the approver to merge and resend, which an approval, sent as proposed, cannot do.

**Fix.**
- ticket.transition is `Proposable`: `TicketTransitionBody.proposal`, `ProposalKey`/`ProposalBody`, `ProposableOperations` and proposal.create's enum, proposal.approved among its events, proposal_mismatch and request_closed among its errors. A proposal names `params.key` and a body of `to`, `fields`, `reason` and `expected_version` (required, 400 without it); the hash covers the path and that body, the version with it. `summary`, `confirm_open_waits` and `confirm_wip` are a person's own and 422 `not_proposable` in a proposal (`notProposable`).
- ticket registers ticket.transition's proposed check (`checkProposedMove`, `internal/ticket/propose.go`): a move along no edge, or along one that is not human-only, is 422 `not_proposable` (the latter's fix: send ticket.transition yourself, with the path); a move into or out of a state that awaits a person is 422 `not_proposable` ("Approve already holds" its approval); then the target's required fields and the edge's reason are checked as a person's move would be (422 `required_fields_missing`, which proposal.create now declares). A ticket the workspace does not hold is 422 `invalid_reference` on `params.key` (`placeTarget`).
- The proposal reads "Move PA-19 from backlog to Won't fix", each state by its label, else its key, read when it is read (`moveLine`, `internal/proposal/move.go`); it is stale once the ticket's version moves (`stale`).
- A member approves a move as an admin does, as for item.update (`memberApproved`, `approverAccess`: the hook's `who_can`, `canApprove`, `whoCanApprove`, Needs me's rows). The approval is the person's own ticket.transition with the proposal, so the move runs under their authority (the edge's human-only guard and the human-only `wont_fix_reason` pass for them, never for the proposer), and its events name the proposal and its proposer (`stampProposal`), which `w.Check` (audit verify) holds.
- An approval's version conflict says "PA-P2 was proposed against version 1: deny it, and coord-1 proposes again against version 2." (`Cmd.CheckVersion`, any proposable operation); the command rolls back and the proposal stays pending.
- Needs me's row for a move's proposal says "Move PA-1 from backlog to Won't fix: <reason>" and carries the ticket's title (`OwedRow.title`); proposal.list's rows carry `reason` and, for a move, `title`, each cut before `what` (`fitRow`); the card carries `title`.
- An agent's human_only for a proposable move gives the proposal.create line as its fix (`proposeFix`, through the new `Cmd.RequireHumanOr`, which fits the refusal to 1,536 bytes with that fix): `A person makes this move on the web; or propose it: proposal.create (POST /v1/workspaces/PA/proposals) with "operation": "ticket.transition", "params": {"key": "PA-1"}, this body less idempotency_key as "body", and a reason; it needs the propose scope, and a person approves it under Approve.` An approval sent by an agent, and a move into or out of a state that awaits a person, keep human_only's own fix.
- gen-api; the API reference's ticket.transition row; namescan maps `TicketTransitionBody.proposal` and the proposed reason.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `TestTicketMoveProposal` (`internal/proposal/move_test.go`): the proposal and its line; own move, into and out of an approval state, no edge, no reason, a confirmation, no version, no ticket refused | keep | red at 121caa20: proposal.create 400 `validation_failed`, the operation not in the enum (`lane/go-part1-red.log`) |
| `TestTicketMoveApproval` (same file): Needs me's row and proposal.list's row in words with reason and title, the card's title; an agent's approval human_only with no proposal fix; another body `proposal_mismatch`; pat's approval moves the ticket with the reason, its event pat's naming the proposal and coord-1; a changed ticket stale, 409 with "deny it, and coord-1 proposes again", still pending; audit check | keep | at 121caa20 it does not build (`ProposalRow` has no `reason` or `title`, `lane/go-part23-red.log`); its parts red under mutants M3 and M4 |
| `TestTicketMoveProposal`, the PB-1 case (at the second commit): another workspace's key is refused by its place alone | keep | red with the prefix guard cut from `checkProposedMove`: PA-1's move judged too, `not_proposable` beside `invalid_reference` (`lane/mut-prefix.log`) |
| `TestHumanOnlyMoveNamesProposal` (same file): the fix names proposal.create of the move with the key; none into a state that awaits a person | keep | red under M2 (the proposal named into awaiting-approval) |
| `TestGoldenSizes` (`internal/ticket/size_test.go`), extended: the agent's human_only on the edge allowed to 20 roles of 40 characters names the proposal and fits 1,536 bytes | keep | red at 121caa20: `size_test.go:367` "names no proposal of the move" for each of latin, three-byte, escaped |
| `TestFloorSetOnlyGrows`, `TestRegistryDeclarations` (api): ticket.transition listed | keep | red until listed |

**Mutants** (each applied by exact replacement, run, restored and proved with `cmp`; logs `lane/mut-*.log`):
| Mutant | Killed by |
|---|---|
| M1, the human-only gate: any edge proposable (`case false && !edge.Guards.HumanOnly`) | `TestTicketMoveProposal` (`move_test.go:83`, the own move proposed) |
| M2, the approval-state exclusion off (`case false`) | `TestTicketMoveProposal` (`:86`, a move into awaiting-approval stored), `TestHumanOnlyMoveNamesProposal` (`:202`) |
| M3, the stale-version refusal: an approval skips the version (`… && in.Body.Proposal == ""`) | `TestTicketMoveApproval` (`:173`, the stale approval answered 200) |
| M3b, staleness unmarked (`expected = nil` for a move) | `TestTicketMoveProposal` (`:71`) |
| M4, the move recorded as the proposer's (Emit's actor the proposer on an approval) | `TestTicketMoveApproval` (`:158`, no event by pat; `:180`, the audit check) |

**Checks (parts 1 to 3, at 9ca0d126).** The machine's load stayed between 110 and 240 (other sessions), so `waitload.sh 16` never passed; the coordinator allowed single-package Go runs meanwhile.
| Check | Result |
|---|---|
| `go build ./...`; `go vet` proposal, ticket, core, api; `gofmt -l internal tools` | ok; ok; none |
| `go test` proposal, ticket, api, core, registry (SQLite) | ok, all five |
| `go test ./internal/app` (SQLite) | ok |
| `go test ./tools/namescan/` | ok (271 text fields: 263 mapped, 8 never stored) |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | written; none |
| PostgreSQL through `scripts/with-postgres.sh` | ok: proposal, ticket, api, core, registry and internal/app (`lane/go-pg-1.log`) |

## R246 and R247: confirms at approval, who sees a move's proposal, a decision's wake, a key's prefix (the server)

Commits 2cca264f (a key's prefix, in a move's proposal) and 190da90f.

**Cause.**
- A move's proposal could carry `confirm_open_waits` and `confirm_wip`, which are the person's to give when the move is made.
- A move's proposal listed to every member, though a member without its edge's role would be refused `role_not_held` on approving it.
- A denial was addressed to no one, so the proposer's default `baton wait` did not return with it; nor with an approval.
- `loadByKey` found a ticket by the key's number in the resolved workspace and ignored its prefix, so PB-1 sent in PA loaded PA-1.

**Fix.**
- A move's proposal carries no confirm and no summary (422 `not_proposable`). When an approval is refused for a confirm (open waits, a WIP limit), the web asks the person for it, as the move dialog does, and sends it with the approval (part 4).
- `canApprove`, Needs me's rows (`proposal.Owed`) and a denial's `who_can` show a move's proposal only to holders of its edge's `allowed_roles` when the edge names any (`moveRoles`, `mayMakeMove`, `internal/proposal/move.go`). An operator reads every proposal through proposal.list and proposal.get (R88, accepted in R247); approving or denying still needs the edge's role.
- proposal.denied and proposal.approved are addressed to the proposer, for every proposable operation (`proposerAudience`, `internal/proposal/life.go` and `hook.go`), so one default `baton wait` returns on either outcome (R247).
- `loadByKey`, `loadByNumber` and `ReadRef` (`internal/ticket`) check that the key's prefix is the resolved workspace's: another prefix answers `not_found`, as an unknown key does. Every other operation that takes a key (the first three checks predate this batch): decision reads narrow the spaces to the key's (`internal/decision/read.go`); ticket.get and ticket.create check the workspace (`internal/ticket/read.go`, `create.go`); the feed validates the key first (`internal/feed/read.go`); items, links, waits, entries and files read a ticket's key through `ReadRef`.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `TestMoveApprovalConfirms` (`internal/proposal/move_test.go`): no confirm in a move's proposal; the approver gives the one the move needs, and the approval still matches | keep | red before 190da90f (`lane/go-r246-red.log`) |
| `TestMoveProposalSeenByEdgeRoles` (same file): an edge naming roles: a member holding none finds the proposal neither in Needs me nor in proposal.list and cannot read or deny it; a holder approves it | keep | red before 190da90f |
| `TestMoveDecisionWakesProposer` (same file): denied or approved, the proposal's event is addressed to its proposer (`addressed_to=me`), not to another member | keep | red before 190da90f |
| `TestKeyNamesItsWorkspace` (`internal/ticket/prefix_test.go`): in PA, PB-1 is not found through `loadByKey` and `ReadRef`, and a move or a read with it leaves PA-1 as it was | keep | red before 190da90f |
| `TestTicketMoveProposal`, the PB-1 case | keep | see parts 1 to 3 |

Green on SQLite in the 15 packages that read a ticket's key or a proposal's audience (`lane/go-sqlite-2.log`); PostgreSQL under the final checks below.

## Part 4: the web

Commits 67fbb591, d3ecfbbb and 31a16e84.

**Cause.** The web had no route or label for a ticket.transition proposal, so a person could not approve one there; its card and Approve's row named no ticket in words, and an approval refused for a confirm left the person nowhere to give it. A ticket's history showed the approver's move with no word of the proposal it approved.

**Fix.**
- `web/src/lib/approvals.ts`: ticket.transition's route (`POST /v1/tickets/{key}/transition`) and label ("Ticket move"); `moveChange` (the move's fields in words); `moveConfirms` and `confirmWords`, the confirms a refused approval asks for, as the move dialog offers them; `approvalRequest` adds the person's confirms.
- The card (`MoveProposal`, `web/src/pages/approve/MoveProposal.tsx`): the ticket by key and title, each field in words, the version; after a refusal for a confirm, its checkbox on `/p/:key` and in the batch.
- Approve's row (`ApproveTab.tsx`) and Needs me's row (`needs/rows.tsx`) name the move's ticket by title, and why; the server's line says the move ("Move PA-7 from backlog to wont-fix: <reason>").
- A history row whose event names a proposal (R82g) adds ", approving coord-1's proposal PA-P1", linked (`ProposedBy`, `web/src/pages/ticket/ProposedBy.tsx`); the handle comes from the proposal for a reader who may read it, and any other reader sees the proposal linked by its key. The row's identity line stays the approver's.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `approvals.test.ts`: every proposable operation routed by its own path; a move approved by the move itself, a confirm added only when the person gives it; a confirm asked only where a move past it may go | keep | 4 failed before 67fbb591 (`lane/vitest-red.log`) |
| `MoveProposal.test.tsx`: the move, the ticket by key and title, its fields in words; the confirm offered after a refusal, ticked into the draft | keep | 2 failed before 67fbb591 (`lane/vitest-card-red.log`) |
| `ProposedBy.test.tsx`: the event's proposal key; the proposer by handle, host left out, and the link; a reader who may not read the proposal still gets the link | keep | 1 failed with the handle dropped (`lane/vitest-history-red.log`) |
| `web/e2e/140-move-proposal.spec.ts`, desktop and phone: the agent refused human_only with the proposal named; Needs me, Approve's row and the card in words with title, why and proposer; Approve on the card moves the ticket under the person; the history row names the proposal and its proposer; three moves approved in Approve's batch, each under the person | keep | the history assertion failed with the row's `ProposedBy` unwired (`lane/e2e-124-red.log`) |

**Captures** (`lane/shots/`, with `INDEX.md`; Slate light and Graphite dark at 1280 and 390, all the person's view): Needs me with three move proposals under Approve; one proposal's card; the batch approved ("3 items done."); the ticket moved, its history row "moved from backlog to wont-fix, setting won't fix reason, approving coord-1's proposal PA-P1" by "lead (human, web)". Read: desktop Slate light, all four; phone Graphite dark, Needs me and the history.

## Part 5: the README

Commit 1dc4a9cf. The Proposals paragraph lists ticket.transition, the fix human_only names, approved by a person who may make the move. *Proposing a move it may not make*, after *Setting up agents with an agent*: the refused move, proposal.create, one `baton wait` that returns on the approval or the denial, and proposal.get reading which (`state`, `result_seq`, `deny_reason`); what the proposal names, what is not proposable, who sees it, the batch, the confirms at approval, the stale refusal and the ticket's history. Present state only.

## Final checks (190da90f onward, at 1dc4a9cf)

| Check | Result |
|---|---|
| `go build ./...`; `go vet` internal, cmd, tools; `gofmt -l` | ok; ok; none |
| PostgreSQL (`BATON_REQUIRE_PG=1`, `-timeout 30m`): ticket; core, proposal, api, registry; app, wait, entry, attach, link, item, feed, needs; apitest | ok, all 14 (`lane/go-pg-2a.log` to `go-pg-2d.log`) |
| SQLite, the same packages and namescan | ok, 15 (`lane/go-sqlite-2.log`; no Go change since 190da90f) |
| `scripts/check-api-drift.sh`; `scripts/gen-api.sh` | none; the tree unchanged |
| `go test ./tools/namescan/` | ok (271 text fields: 263 mapped, 8 never stored) |
| web: typecheck; Vitest `--maxWorkers=2`; build (`check-bundle`); guard-check | ok; 104 files, 920 tests; ok; 160 cases as expected |
| Playwright `e2e/124-move-proposal.spec.ts` (renamed 140 in review round 1), desktop and phone, `--workers=2`, with captures | 8 passed |
| `scripts/guard-check.sh` on both engines: api and proposal | 61 cases, every one as expected (`code_reissued`'s two marked ok*, a 500 with its guard off, in identity, which this batch does not touch) |
| `scripts/guard-check.sh` on both engines: ticket; core | 120 cases, every one as expected; 94, every one as expected (`read_detach` and `text_validation` marked ok*, a 500 with the guard off; this batch touches neither) |
| `scripts/guard-check.sh` for the web | the web's guard-check above |

## Commits

| Commit | What |
|---|---|
| 9ca0d126 | Parts 1 to 3: ticket.transition proposable for a human-only edge, approved under the person, human_only's fix naming the proposal |
| e6c6aa7c | The record of parts 1 to 3 |
| 2cca264f | A move proposed with another workspace's key is refused by its place alone |
| 190da90f | R246's server items: confirms at approval, who sees a move's proposal, a decision wakes its proposer, a key's prefix names its workspace |
| 67fbb591 | Part 4, first half: a move's proposal in words, its confirms at approval |
| d3ecfbbb | Part 4: a ticket's history names whose proposal a move approved |
| 31a16e84 | Part 4: e2e/124, the card and the batch; the history by handle |
| 1dc4a9cf | Part 5: the README's walkthrough |
| (this commit) | The record of R246, R247, parts 4 and 5, the checks and the commits |

## Review round 1

Adversarial review, round 1 (2026-11-05). Probes, logs and pictures are in the coordinator's `hotfix-21-work/review/`.

**Merge and rename.** phase-2-build (rulings R245 to R249 only, at c31aaa33) merged at 7a303af5: `scripts/check-api-drift.sh` none; `TestImportGraph` ok. `e2e/124-move-proposal.spec.ts` became 128 (b3e12a1e), then 140 at the coordinator's correction (552a39d7): batch 7b takes 124 to 128.

**Checks at the merged head.**
| Check | Result |
|---|---|
| Go, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 30m`) | at b3e12a1e: core, ticket, item, proposal ok (ticket alone 727 s, so this group took 12 minutes); entry, feed, attach ok; wait, app, needs, apitest ok (no test outside proposal reads a move proposal's line, which b7dc7600 changes); the other 47 packages, proposal again after b7dc7600 among them: 35 ok, 12 with no test files, none failing (identity, the longest, under 10 minutes) |
| web: typecheck; Vitest `--maxWorkers=2`; build (`check-bundle`); guard-check | ok; 104 files, 920 tests; ok; 160 cases as expected (the same after the applied items) |
| Playwright 128 (now 140), 42, 43, 44, 47, 56, p21, p33, desktop and phone, `--workers=2`, `BATON_E2E_BUILD=1` | 53 declared: 45 passed, 8 skipped (captures off). At the review head with `BATON_SCREENS`: 51 passed, 2 skipped. No spec 59 exists. |

**Mutants** (each one exact replacement, the package run on SQLite, restored and proved with `cmp`):
| Mutant | Killed by |
|---|---|
| The edge-role visibility: `mayMakeMove` true for anyone | `TestMoveProposalSeenByEdgeRoles` (`move_test.go:271`, `:273`) |
| The confirm stripping cut from `ProposalBody` | `TestMoveApprovalConfirms` (`move_test.go:236`, `proposal_mismatch`) |
| The key-prefix check in `loadByKey` (`AND (w.key = ? OR 1 = 1)`) | `TestKeyNamesItsWorkspace` (`prefix_test.go:35`) |
| The proposer audience cut from proposal.approved | `TestMoveDecisionWakesProposer` (`move_test.go:316`) |

**Applied.**
- b7dc7600: an approved move's proposal read "Move PA-7 from wont-fix to wont-fix" (proposal.get, the list, the agent's read after `baton wait`): `moveLine` named the ticket's current state as the one left. It names the state left only while the ticket is at the version the move expects, else "Move PA-7 to wont-fix". `TestTicketMoveApproval` asserts it, red before.
- e9e216d6: after Approve's batch, each card kept "pending" and its Approve and Deny, and the bar's Needs me count stayed until the next page. This was older than this batch: the batch has kept its own copies of the proposals since the Approve tab was built, and no approval refreshed Needs me. A done proposal now reads approved or denied, and an approval or a denial refreshes Needs me's reads. e2e/140's batch test asserts both, red before on desktop and phone.
- The record's R246 paragraph says which key checks predate this batch.

**The walk** (a test server on a free loopback port; the agent through the real `baton` CLI): `ticket.transition` to wont-fix refused 403 `human_only`, its fix the `proposal.create` line; the proposal made; one `baton wait` returned with `proposal.approved` after the person approved from Needs me, and another with `proposal.denied` after a denial; `proposal.get` read `approved` with `result_seq`, or `denied` with the reason; the history row "approving coord-w's proposal PA-P1" by "lead (human, web)". A ticket changed while the card was open: 409 with "deny it, and coord-1 proposes again against version 2", still pending. An open wait: the card asked "Move anyway, past its open waits (recorded as yours)", and the approval then went through. An edge naming a role only ann holds: ann's Needs me listed it, pat's and the operator's did not; proposal.list listed it to the operator and to ann, not pat; the operator's approval 403 `role_not_held`.

**Left for a fold** (the review's findings): a move proposal's visibility follows the ticket's current state, so once approved any member reads it; a denial by a member without the role answers 403 naming the role's holders where proposal.get answers 404; the approval floor's `who_can` ignores the edge's roles; the feed and the needs marker answer 400, not 404, for another workspace's prefix.

## Review round 1 fold

The fold of round 1's findings, under R251 and R253, from a93627dd. Red and green logs are in the coordinator's `hotfix-21-work/fold/`. Each test below fails without its change; the run named is the red one.

**R251.**
- **A move proposal keeps its edge** (440b973a). Migration 08202 adds `proposal.move_from` and `move_roles`, outside the hash. proposal.create stores the state the ticket leaves and the roles its edge names; `canApprove`, `mayMakeMove`, Needs me, proposal.list, proposal.get, deny, `who_can` and the history row judge by them, never by where the ticket is now. `TestMoveProposalSeenByEdgeRoles`: pat, without the role, gets 404 before and after approval (`item1-go-red.log`: proposal.get 200 to pat once approved, `move_test.go:292`). e2e/140's "stays its holders' once approved": pat's history shows only the key (cc5b13e7; `item1-e2e-red.log`, desktop, with each item-1 file and 08202 taken from a93627dd; green on desktop and phone).
- **Deny answers not_found to whoever may not read the proposal,** for every kind of proposal (bc5fd5cf). `item2-red.log`: 403 `access_required` at `move_test.go:285` and `proposal_test.go:480`.
- **An agent's refused approval names the edge's role holders in `who_can`** (36dab763; `TestAgentApprovalNamesEdgeRoles`, `item3-red.log`).
- **Another workspace's prefix answers not_found** in event.read's `ticket=` and the ticket marker (e932cab8; `item4-feed-red.log`: 400 `validation_failed` at `feed_test.go:335`; `item4-marker-red.log`: `TestTicketMarkerKeyNamesItsWorkspace`).
- **A stale approval reads** "PA-P1 was made against version 1; PA-7 is at version 2.", its fix "Deny it, and coord-1 proposes again against version 2." (a92c73d0; `TestTicketMoveApproval`, `item5-red.log`).

**R253.**
- **Approval through the API checks the stored edge** (55097be4). Consume checks `mayMakeMove` against the stored roles, so a member without the role cannot approve by sending ticket.transition with the proposal. `TestApprovalChecksStoredEdge` (`r253-consume-red.log`: 200 at `move_test.go:392`).
- **A proposal's events carry no body** (a709db13), for every kind of proposal; this is older than the batch. event.read and event.list, the only servers of event payloads, serve proposal.created, approved, denied, collected and withdrawn as `{key, operation, state, proposer}`; what it proposes and why are read through proposal.get. The events as stored keep the proposal whole, because audit verify's replay rebuilds each proposal row from proposal.created and reads approved's `result_seq`. `TestProposalEventsCarryNoBody`, guard `feed_proposal_body` (`r253-feed-red.log`: pat's events carry the move's fields and reason). No web reader reads a proposal event's payload (the live mark, the bell and Needs me read the compact feed or proposal.get). The follow-up demo's step 5 and e2e 44 read the approval's event as those four fields and its result through proposal.get (fc16c2b7); both fail with the strip cut (`demo-2b-followup-red.log`, `e2e44-red.log`).
- The README and the API reference say both (5d9c7b74).

**Checks.**
| Check | Result |
|---|---|
| `go build ./...`; `go vet` internal, cmd, tools; `gofmt -l` | ok; ok; none (at fc16c2b7) |
| Go, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 30m`): ticket, proposal, core, feed; needs, api, app, store, store/migrations, apitest, redact | ok, all 11, at f0d50978 (`go-both3-1.log`, `go-both3-2.log`, `go-both3.head`) |
| `scripts/guard-check.sh` on both engines: feed; proposal | 59 cases, every one as expected; 59, every one as expected, `feed_proposal_body` failing on both engines among them (`code_reissued`'s two marked ok*, a 500 with its guard off, in identity, as at the batch's final checks) (at fc16c2b7; `guard-feed.log`, `guard-proposal.log`) |
| 08202 up on both engines | `TestUpgradeFromSlice4World` (slice 4's world migrated up through 08202, then audit verify), and `TestMoveProposalSeenByEdgeRoles`, `TestApprovalChecksStoredEdge` and `TestProposalEventsCarryNoBody` on fresh databases: each passed on SQLite and PostgreSQL (`pg-08202-upgrade.log`, `pg-08202.log`) |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | the tree unchanged; none |
| `go test ./tools/namescan/` | ok (271 text fields: 263 mapped, 8 never stored) |
| web: typecheck; Vitest `--maxWorkers=2`; build (`check-bundle`); guard-check | ok; 104 files, 920 tests; ok; 160 cases as expected |
| Playwright 140, 42, 43, 56, desktop and phone, `--workers=2`, `BATON_E2E_BUILD=1` | 35 declared: 27 passed, 8 skipped (the captures, `BATON_SCREENS` unset) |
| Playwright 44, desktop and phone | 7 passed |
| `demo/slice-2b-followup.sh` on SQLite and PostgreSQL | passed, both |

**Commits.**
| Commit | What |
|---|---|
| e932cab8 | event.read's `ticket=` and the ticket marker answer not_found for another workspace's prefix |
| a92c73d0 | A stale approval's words |
| bc5fd5cf | Deny answers not_found to whoever may not read the proposal |
| 440b973a | A move proposal keeps its edge: migration 08202, and every reader judging by it |
| 36dab763 | An agent's refused approval names the edge's role holders |
| 55097be4 | An approval through the API checks the stored edge |
| a709db13 | A proposal's events carry no body in the feed |
| cc5b13e7 | e2e/140: once approved, pat's history shows only the key |
| 5d9c7b74 | The README and the API reference |
| fc16c2b7 | The follow-up demo and e2e 44 read proposal.approved as its four fields |
| (this commit) | The record of the fold |
