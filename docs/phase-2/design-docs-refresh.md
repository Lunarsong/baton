# Design documents plan: the premise refresh

**What this is.** The [design-documents plan](design-docs-plan.md) names code on `phase-2-build`. This record checks each of its claims against the tree at b0a2f46b (the installed af72d1cb with its records and release guard), and against hotfix-batch-22 where it says so. Each row says whether the claim holds, changed or is missing, with the file and line. Section 2 lists the rulings the code now needs. Checked by reading and grepping only; nothing was built or run. Checked on 2026-11-08.

R316 accepts section 2's rulings at their recommendations. The plan builds them, on the tree with hotfix-batch-22, with its detail in the [appendix](design-docs-plan-appendix.md); section 3 says what changed in it.

## 1. Premises

**Holds** means the plan's claim is true as written. **Changed** means the claim's substance holds but its place or shape moved, or the code now works differently. **Missing** means the plan relies on something the code lacks, or ignores something the code now has.

### Proposals and approval

| # | The plan's claim | State | Where, now |
|---|---|---|---|
| 1 | An admin operation is proposed and approved by sending the operation with `proposal` | holds | `internal/proposal/proposal.go:1-15` |
| 2 | `proposal.create`, `proposal.deny` (web, floor), `template.edit`, `template.propose` at `register.go:509-539, 832-850` | changed: lines moved | `internal/api/register.go:565-571` (create), `:586-591` (deny: `web`, `Floor: true`), `:893-898` (template.edit), `:910-915` (template.propose) |
| 3 | `Proposable` makes an operation a floor write, sent only by a person's web session | changed | The comment stands at `internal/registry/spec.go:87-94`, but `focus.change` is Proposable with `writeCred` and no floor (`register.go:1037-1043`), and the proposal hook lets an agent approve it (`internal/proposal/hook.go:61`) |
| 4 | Section 11: "one registry rule, `AgentApproves: arcs_approve`" | missing | No registry field. The one exception is hard-coded: `const focusChange` and `agentApproves` (`hook.go:245-261`), with further `focusChange` cases at `hook.go:65, 275`, `create.go:66-68, 81, 133`, `life.go:39`, `needs.go:64`, `read.go:113, 134, 199, 210, 229` |
| 5 | `own_proposal`, a new 403 beside `self_answer` | missing, as planned | No approval path compares the approver with the proposer; only withdraw (`life.go:88`) and collect (`collect.go:61`) read `ProposedBy`. `self_answer` is at `internal/problem/codes.go:63`, raised at `internal/decision/authority.go:463` |
| 6 | A proposal is pending, approved, denied or withdrawn | holds | `internal/store/migrations/07001_proposal.sql:17`. Not in the plan: a proposal lives 7 days (`internal/proposal/create.go:21`) |
| 7 | `doc.propose` needs write, not `propose` (ruling 7) | changed: the proposal rules assume `propose` | `proposal.withdraw` takes "the token scope its create needed: arcs_propose for focus.change, else propose" (`register.go:580-585`, `life.go:39`). An approval is closed once the proposer "holds no live connection that may propose it" (`what.go:429`). Both must learn write for `doc.save` |
| 8 | Approval rows | missing | Needs me's Approve rows come from `proposal.Owed`, per operation (`internal/proposal/needs.go:15-50`, `:64`). The plan never adds `doc.save` proposals: owed to people with write, and to agents whose live connection holds `arcs_approve`, never to the proposer |
| 9 | Codes reused: `proposal_mismatch`, `arcs_permission_required` with `needed: approve`, `human_only`, `request_closed`, `version_conflict`, `busy`, `redaction_lint` | holds | `codes.go:84, 148-153, 23, 79, 27, 47, 35`. `not_an_agent` and `own_proposal` are new |

### Arcs' pieces

| # | The plan's claim | State | Where, now |
|---|---|---|---|
| 10 | `arcs_approve`, the connection permission at Edit and approve | holds | `registry.ArcsApprove`; levels include those below (`internal/core/stages.go:653-664`); an agent's arc approval (`internal/ticket/arcs.go:22-45`) |
| 11 | Arcs' migrations `11100_focus.sql`, `11101_membership_arcs.sql` | holds, and one more | Also `11102_arc_type_upgrade.go`, a Go migration that marks workspaces already using the type; the first start renames through `arc_type.upgrade` (`internal/focus/upgrade.go:17-23`, `internal/focus/handlers.go:37, 45`) |
| 12 | `arc_type`, absent means `arc` | holds | `internal/workflow/arcs.go:24-31`; the type is accepted outside `types` (`internal/ticket/create.go:360`); `arc_type_taken` and `arc_type_in_use` (`internal/workspace/arcconfig.go:18-50, 84-88`). `design_type` needs the same pair, and must differ from `arc_type` |
| 13 | The board skips arcs (`arc_off_board`) | holds, for one type | `internal/ticket/board.go:39-44` and `internal/check/arcs.go:37` compare with `cfg.ArcType()` only |
| 14 | Ready lists and claims skip arcs, so a document is skipped "as an arc's" | changed | Arcs are offered to planners in ready lists (`internal/focus/ready.go:19-33`) and claimed as planner work (`internal/focus/claimcheck.go:46-60, 194`). `claim.take` has no type refusal (`register.go:956-964`). A document needs an exclusion of its own (ruling A) |
| 15 | An agent's approval is recorded with its session | holds | Every event carries `actor_session_id` (`internal/store/migrations/00003_events.sql:16`) |
| 16 | The arc page's Design row at `arc-shaping.html:272` and `plan-review.html:326` | changed | `docs/design/arcs/arc-shaping.html:306`, `arc-building.html:309`, `arc-checking.html:399`; `plan-review.html:326` holds. The web's arc pages are in `web/src/pages/arcs/` |
| 17 | The digest's docs line on the cut side, as arcs' focus line | holds, as a pattern | The focus line is a hook the app wires (`internal/digest/focus.go:14-48`); parts are cut to the digest's budget (`internal/digest/digest.go:272`) |

### Slice 3, slice 4 and the shared pieces

| # | The plan's claim | State | Where, now |
|---|---|---|---|
| 18 | An attachment's `ticket_id` is NOT NULL | holds | `internal/store/migrations/08100_attachment.sql:50` |
| 19 | Names are read from the text as `attachment:` references are (`internal/mdref`) | holds, and more | `internal/mdref/mdref.go:1, 104`. mdref also reads asks (`ask.go:94`) and mentions (`mention.go`) |
| 20 | Every stored text registers with textstore, or the app refuses to start | holds | `internal/textstore` `Register` (`:88`, refusal `:102`) |
| 21 | Versions insert-only, as `template_version` | holds | `internal/store/migrations/08102_template.sql:31` |
| 22 | The notice from `notice_seq` on `session_seq` | changed | The mark holds (`11002_session_notice.sql:7`), but notices derive from events and are read only in workspaces where the session holds a claim (`internal/notice/notice.go:5-8, 120-128`). A document's agent holds no claim, and Baton's ask writes no event, so the docs notice needs a source of its own (ruling G) |
| 23 | A decision's look may name a document's section by address | changed | A look's `url` is `^https?://[!-~]+$`, kind `design`, `page` or `pull_request` (`internal/api/decision.go:157-163`). A section is named only by its absolute address on this server (ruling I) |
| 24 | The app bar puts Docs after Board | holds | The bar is Decide, Arcs, Board, Team, Config (`web/src/components/AppBar.tsx:33, 223`) |
| 25 | New edges `doc → ticket, attach, mdref, lint` | holds, with a place to say it | The fixed graph is `internal/app/importgraph_test.go:85-88`; `doc` joins its features and edges |
| 26 | `guardcases.txt`, `scripts/make-upgrade-fixture.sh`, `tools/soak`, `demo/arcs.sh` | holds | Each exists |
| 27 | The highest migration is `08201_item_source.sql` | changed | The highest is `11200_agent_check.sql` (batch 19's release). Documents take 11300 upward |
| 28 | Playwright specs use plain numbers, `p` and, planned, `a` | changed | Arcs' `a01` to `a10` were built as 150 to 159, since a letter prefix collides with slice 4's screenshot names (`docs/phase-2/arcs-results.md:1538`, B2-G7). Batches took 140 to 145, 160 to 163 and, on hotfix-batch-22, 170 and 171 |

### What landed since, which the plan must meet

| # | What | Where | What the plan must say |
|---|---|---|---|
| 29 | `ForType`: every type but the arc type reads the ticket workflow (BAT-113 reads Needs me's Review rows through it) | `internal/workflow/arcs.go:40-50`; on hotfix-batch-22, `internal/ticket/reviewneeds.go` (BAT-113) | A `design` ticket would sit in the ticket workflow and take moves; the plan says nothing (ruling B) |
| 30 | `review_by_other`: `true` or `"session"` (R302, R305) | `internal/apitest/reviewfirst.go:23-28`, `internal/httpapi/huma.go:553` | It judges workflow moves. A document makes none (ruling B), and BAT-D52's "never the proposer" is the agent, not the session (ruling D) |
| 31 | Agent checks: `ask_as_question`, `pictures_not_in_decision`, `agent_rules` (R297 to R301) | `internal/ticket/ask.go:18-33, 46, 227`; `11200_agent_check.sql` (object, object id, ticket id); `internal/decision/missing.go:16-21`; `internal/identity/agentrules.go:12-18` | Whether an agent's comment, proposal reason and save note are checked (ruling E). session.start's docs line fits beside the agent rules |
| 32 | The session bound: 8 live sessions a connection; `baton session start --name` | `internal/api/connection.go:336`, `internal/identity/session.go:132`, `codes.go:145`, `internal/cli/session.go:87-91` | A second session of the proposer is still the proposer (ruling D). The demo's agents each have their own connection |
| 33 | R300: a refusal names a format, not its pattern | `internal/httpapi/errors.go:114-128` | Each new pattern (a section id, a comment id, an ask id) gets its name there; a document's key is a ticket key |
| 34 | The API reference's drift check (BAT-100) | `scripts/check-api-drift.sh` | Every new operation has its row in section A2 of `docs/phase-1/api-reference.md`, in the commit that adds its spec, beside `api/openapi.json` and `web/src/api/schema.d.ts` |
| 35 | Mentions: `@handle` in an entry reaches FYI (BAT-67; reviews in batch 22) | `internal/store/migrations/08203_entry_mention.sql`, `internal/entry/mention.go` | Whether a comment's `@handle` notifies (ruling F) |

**Count:** 35 rows: 16 hold, 9 changed, 3 missing, and 7 landed since.

## 2. Rulings needed

None reverses an owner decision. Each keeps R199's answers (BAT-D47 to BAT-D53) and BAT-D15 and BAT-D44 as they stand.

**A. How a document stays off the board, ready lists and claims.** R201's P1 says "through arcs' off-board machinery", but that machinery serves one type, and arcs are offered and claimed as planner work.
- A: a config reading `OffBoard(type)` names both types where the board and `arc_off_board` exclude; `claim.take`, `claim.takeover` and `ticket.list ready_for=me` refuse or leave out the design type outright, with a new refusal for a claim.
- B: documents become claimable, as a lease while an agent edits.
- *Recommended: A.* It keeps P1's outcome (never on the board, ready or claimable) and changes only the means. B adds a meaning no one asked for.

**B. A document's workflow.**
- A: `ForType` gives the design type a fixed workflow of one state, with no moves; `ticket.transition` refuses it, so no review, approval wait, WIP count or rollup reads a document.
- B: a document sits in the ticket workflow's first state, and each reader excludes the type.
- *Recommended: A,* through the one reading R221 names; B leaves every new reader to remember the type.

**C. How an agent's approval is admitted.**
- A: a per-operation table in `internal/proposal` (the scope to propose, the scope to withdraw, whether an agent at `arcs_approve` approves, and whose Approve rows it fills) replaces the `focusChange` cases. focus.change's behaviour stays exactly as built, pinned by its tests.
- B: `doc.save` becomes a second hard-coded case beside `focusChange`.
- *Recommended: A,* in the contract commit. A follow-up card: focus.change has no own-proposal refusal either.

**D. Who counts as the proposer (BAT-D52 and R305).**
- A: the agent. Every session of the proposing agent is refused `own_proposal`, including one started with `--name`.
- B: the session, as `review_by_other: "session"` lets a second session review.
- *Recommended: A.* BAT-D52 says an agent never approves an edit it proposed; B would change an owner decision, so only the owner could choose it.

**E. Agent checks on documents.**
- A: an agent's comment body, proposal reason and save note get `ask_as_question` as an entry does, recorded in `agent_check` with the document's ticket, and `agent_checks: refuse` refuses them.
- B: documents are not checked.
- *Recommended: A.* An agent asking a person in a comment is the case R297 exists for.

**F. Mentions in comments.**
- A: a comment's `@handle` reaches FYI as an entry's does, with a mention table of its own.
- B: no mentions in this step.
- *Recommended: A, as a cut line.* People will type `@handle` in a comment and expect it to notify.

**G. The docs notice.**
- A: a notice source of its own, read in the workspaces where the session's agent is a document's agent, carrying the docs line once for each new change its sections name.
- B: the digest line only, with no notice.
- *Recommended: A.* BAT-D50 needs the agent to hear it on its next call, and slice 3's notices reach only claim holders.

**H. Numbers (R201 named migrations 11200 to 11202 and specs `d01` to `d10`).**
- Migrations: 11200 is batch 19's, and batch 22 adds none. Documents take **11300** upward: `11300_document.sql`, `11301_document_comment.sql`, `11302_membership_doc_comments.sql`, `11303_document_comment_mention.sql` (ruling F) and `11304_design_type_upgrade.go` (arcs' `11102` pattern). Each is pinned at the contract by R143's rule.
- Playwright: the repo numbers specs in blocks of ten, one per step, and a letter prefix collides with the screenshot pass's names, as arcs found. Documents take **180 to 189**, each keeping the plan's name (`180-docs` to `189-arc-design-row`).
- *Recommended:* both as stated.

**I. A decision's look naming a section.**
- A: the look's url is the section's absolute address on this server (`…/w/:ws/docs/:key#section`), kind `design`, and the card shows the document's title and section; no schema change.
- B: a new `doc:` address form, with its own pattern and name (R300).
- *Recommended: A.*

## 3. What changed in the plan

The plan describes the tree with hotfix-batch-22, where batch 22 moved a few lines of `internal/api/register.go` (`proposal.deny` :587, `template.edit` :894, `template.propose` :911, `claim.take` :957, `focus.change` :1038) and `baton session start --name` (`internal/cli/session.go:99`); the plan cites those lines. It builds R316's rulings A to I. Section by section:

- **The head:** each premise names its line on that tree; the full list is appendix A1.
- **Order and arcs' pieces:** the off-board row names the board's exclusion of the arc type alone, with documents' own reading for ready lists and claims (A); rows for `ForType`'s one state (B), the approval table (C) and the type's upgrade; the docs notice has a source of its own (G).
- **Section 1:** mentions in comments and agent checks on comments, reasons and notes join the scope.
- **Section 2:** the operations table is appendix A2. The section lists the operations, adds `design_type.upgrade`, and states the rules across them: approval through the table; a proposal of `doc.save` as a write's (withdraw, "proposer gone", Approve rows, 7 days); agent checks (E); a decision's look by address (I); A2 rows and R300 names. The new codes add `doc_not_claimable`.
- **Section 3:** migrations 11300 to 11304 (H), with the mention table (F) and the design type's Go upgrade; `ForType` and `OffBoard`; `agent_check` rows (E); `doc_off_board` covers ready lists and claims. `ticket.create` refuses the design type, since its type check takes any type where the config lists none (`internal/ticket/create.go:356-366`).
- **Section 4:** the approval table (C), with `focus.change`'s row as built and no own-proposal refusal for it; `own_proposal` refuses every session of the proposing agent (D). The rules' tests and guards are appendix A6, with rows for A, B, E, F and G.
- **Sections 5 and 8:** the budgets and the demo's steps are appendices A3 and A4; `session.start`'s docs line sits beside the agent rules; the demo refuses a second session's approval and a claim.
- **Section 7:** Playwright 180 to 189 (H); the upgrade test runs from the release whose last migration is 11200.
- **Section 10:** thirteen packages in five waves, each with its files, tests, specs, what it never touches and its place in the merge order.
- **Section 11:** the approval-path risk names the table; mentions join the cut lines.
- **Section 12:** three open questions: the claim refusal's code, how far the approval table reaches, and whether a document's text is checked. R199's answers, R201's rulings and R316's are appendix A7.
