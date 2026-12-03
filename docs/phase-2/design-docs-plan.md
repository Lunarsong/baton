# Design documents build plan

**Summary.** The design-documents step puts designs in Baton. A **document** is a text in sections, with pictures, linked to the arcs, tickets and decisions it is about. Anyone in the workspace reads it and comments on a section; comments sit beside each section, or under it, folded, as each person chooses, and an All comments panel lists every thread. A person who may write saves an edit, and every save is a **version**. An agent **proposes an edit**, reviewed side by side or in the text, and a person who may write, or an agent at the arcs permission's Edit and approve, approves it; no session of the agent that proposed it may. A document is never on the board, in a ready list or claimed. When something a section names changes, the section **needs updating**, and Baton asks the document's agent to propose the fix. A markdown file moves in from a repository as version 1, with its history as versions to tick.

- **Status:** proposed, built on arcs and hotfix-batch-22. Every byte, count and time figure is **inferred, not run**, unless it names its measurement; the package that builds each response measures it.
- **Inputs:** BAT-19; the owner's request BAT-D15 (R132), the order BAT-D37 (R187) and the answers BAT-D47 to BAT-D53 (R199), listed in the [exploration](../explorations/design-docs.md)'s section 10, with its plan questions P1 to P4. R201's rulings on this plan, and R316's on the plan against the code as built. The pages in `docs/design/blend/` (`docs.html`, `doc.html`, `doc-proposal.html`, `doc-history.html`, `doc-refs.html`, `design-docs-phone.html`) and their record, [design-docs.md](../design/blend/design-docs.md). The [arcs plan](arcs-plan.md), the [slice 3](slice-3-plan.md) and [slice 4](slice-4-plan.md) plans. R143's migration rule, R113's names, R114's present state, R147's any operator, R221's one reading of workflows and R300's format names. The detail sits in the [appendix](design-docs-plan-appendix.md).
- **Premises,** each with its file and line in [appendix A1](design-docs-plan-appendix.md#a1-premises), on the tree with hotfix-batch-22, and checked in the [refresh](design-docs-refresh.md). Beside arcs' pieces in the next table, the build turns on these: an operation's proposal is approved by sending the operation with `proposal` (`internal/proposal/proposal.go:1-15`); the floor admits a person's web session (`internal/proposal/hook.go:61`); the highest migration is `11200_agent_check.sql`, with `lastReleased` 11200 (`internal/store/migrations/05_released_test.go:77`); Playwright specs are numbered in blocks of ten, the highest 171.

## Order and what documents take from arcs

**Order (R187).** The queue is 2d, slice 3, arcs, design documents, the find step, the proposals step, slice 5, the acceptance run, then the GitHub step. Documents build on arcs (BAT-D37) and on hotfix-batch-22, whose BAT-113 reads Needs me's Review rows through `ForType` (`internal/ticket/reviewneeds.go:110, 167`).

| Documents use | Arcs' piece | Where documents use it |
|---|---|---|
| An agent approving another agent's edit (BAT-D52) | The arcs permission's Edit and approve, `arcs_approve` (BAT-D44; `internal/core/stages.go:653-664`), admitted today for `focus.change` alone (`internal/proposal/hook.go:245-254`) | The approval table (section 4): `doc.save` with `proposal` from an agent's session |
| The arc page's Design row | The row the arc pages draw (`docs/design/arcs/arc-shaping.html:306`, `arc-building.html:309`, `arc-checking.html:399`, `plan-review.html:326`) | The arc page in `web/src/pages/arcs/`, from `doc.list arc=` |
| Never on the board, in a ready list or claimed (P1's A) | The board's and `arc_off_board`'s exclusion of the arc type (`internal/ticket/board.go:39-44`, `internal/check/arcs.go:37`) | `OffBoard(type)` for both; `claim.take`, `claim.takeover` and `ready_for=me` refuse or leave out the design type |
| A workflow of one state | `ForType` (`internal/workflow/arcs.go:40-50`), through which every judge of states and moves reads (R221) | `ForType(design_type)`: one state, no moves |
| An agent's approval recorded with its session | Every event's `actor_session_id` (`internal/store/migrations/00003_events.sql:16`) | `doc.saved`'s approver and session |
| A type's name in the config, and its upgrade | `arc_type` (`internal/workflow/arcs.go:16, 33`), its pair `arc_type_taken` and `arc_type_in_use` (`internal/workspace/arcconfig.go:18-50, 84-88`), and `11102_arc_type_upgrade.go` with `arc_type.upgrade` at start (`internal/focus/upgrade.go:43, 74`) | `design_type`, its pair, `11304_design_type_upgrade.go` and `design_type.upgrade` |

From slice 3, documents take the **notice**'s mark, `notice_seq` on `session_seq` (`11002_session_notice.sql:7`). Slice 3's notices come from events and reach a claim holder (`internal/notice/notice.go:5-8, 120-128`), and a document's agent holds no claim, so the docs notice has a source of its own (R316 G): in each workspace where the session's agent is a document's agent, the line "docs: Baton asks you to update 2 sections (doc.stale)" once for each new change its sections name.

## 1. Scope

| In the design-documents step | Left for later |
|---|---|
| Documents with sections, markdown and pictures (slice 4's attachments); Docs, one list, newest change first, filtered by arc, author or needs updating (BAT-D51) | Several people editing one section at the same time |
| Every save a version, a person's save or an approved agent edit, named by who made it (BAT-D49); the diff between any two, by section and by word; Restore…, a person's | Suggestions from people, as proposals beside agents' |
| Comments per section, threads, resolve and reopen; beside each section by default, under each section, folded, as a person's remembered choice, the All comments panel with open and resolved; under each section on a phone (BAT-D47); an `@handle` in a comment reaches FYI | A comment anchored to one sentence that survives any edit |
| An agent's proposed edit, reviewed side by side on a wide screen and in the text on a phone by default, with a toggle (BAT-D48) | |
| Approval by a person who may write or an agent at Edit and approve, never by a session of the agent that proposed it, recorded with its approver and session (BAT-D52) | |
| An agent's comments and proposal reasons checked as its entries are | Checks on a document's text |
| References read from the text on every save; Needs updating, naming who changed each thing and when; Baton asks the document's agent; Ask for an update…, a person's own way (BAT-D50); Mark as still right | File references checked against the repository (the GitHub step) |
| `doc.read` by section, `doc.refs`, `doc.stale`, the digest's line and the notice | Search across documents (the find step) |
| Import from a markdown file as version 1, linked to its history, with Bring its history as versions to tick (BAT-D53); export as markdown | Embedding a live board or a decision card |
| The arc page's Design row; a decision's Look first naming a section; links from tickets | Editing long text on a phone |
| Phone: read, comment, review and approve | |

## 2. Operations

Every operation, with its route, rules, refusals and events, is in [appendix A2](design-docs-plan-appendix.md#a2-operations). Eighteen are new, and one runs only at start:

- **Reading:** `doc.list`, `doc.read` (the outline, or one section with its comments and names), `doc.history` (and the diff of two versions), `doc.refs`, `doc.stale`, `doc.export`.
- **Writing:** `doc.create`, `doc.save` (Proposable), `doc.propose`, `doc.restore`, `doc.comment`, `doc.comment.resolve`, `doc.comment.reopen`, `doc.ask`, `doc.still_right` (Mark as still right), `doc.agent.set`, `doc.import`, `doc.prefs`.
- **At start:** `design_type.upgrade`, system only, as `arc_type.upgrade` is (`internal/api/register.go:66`).
- **Changed:** `proposal.withdraw` and `proposal.deny` take `doc.save`'s proposals; `digest.get` and `session.start` carry the docs line; `ticket.list` and `board.get` leave out the design type, `ticket.create`, `claim.take` and `claim.takeover` refuse it, and `ticket.transition` finds no move for it; `decision.create` and `decision.update` take a section's address as a look.

**Approval is `doc.save` with `proposal`,** as every proposal in Baton is approved by sending its operation (`internal/proposal/proposal.go:1-15`; the pages draw `baton call doc.save proposal=PA-P14`). The approval table admits who may send it (section 4).

**A proposal of `doc.save` is a write's.** `doc.propose` needs write, not `propose`. `proposal.withdraw` takes write for it, where today it takes `arcs_propose` for `focus.change` and `propose` for the rest (`register.go:581-585`). It closes as "proposer gone" once the proposing agent holds no live connection with write (`internal/proposal/what.go:429`). Needs me's Approve rows, read from `proposal.Owed` (`internal/proposal/needs.go:15-50`), list it for people with write and for agents whose live connection holds `arcs_approve`, never for the agent that proposed it. It lives 7 days, as every proposal does (`internal/proposal/create.go:21`).

**Agent checks (R316 E).** An agent's comment body, proposal reason and save note are checked for `ask_as_question` as an entry is (`internal/ticket/ask.go:46`), recorded in `agent_check` with the document's ticket (`internal/ticket/ask.go:227`, `11200_agent_check.sql`), and refused where the workspace sets `agent_checks: refuse` (`ask.go:206`). A document's text is not checked (section 12, item 3).

**A decision's look** names a section by its absolute address on this server, `…/w/:ws/docs/:key#section`, kind `design`, which the look's `url` pattern already takes (`internal/api/decision.go:157-163`); the card shows the document's title and section, with no schema change (R316 I).

**The API reference and names.** Every new operation has its row in section A2 of `docs/phase-1/api-reference.md`, in the commit that adds its spec, beside `api/openapi.json` and `web/src/api/schema.d.ts`; `scripts/check-api-drift.sh` holds the three together. Each new pattern (a section id, a comment id, an ask id) gets its format's name in `internal/httpapi/errors.go:114-128` (R300); a document's key is a ticket key.

**New codes** (`internal/problem/codes.go`): `422 doc_invalid` (a section over its limit, a heading missing, an attachment unknown) and `422 doc_section_unknown`; `409 doc_changed`; `409 doc_not_claimable` ("A document is never claimed: propose an edit with doc.propose."); `403 own_proposal` ("Leave it to a person who may write, or another agent at Edit and approve: no agent approves its own edit."); `403 not_an_agent`; `409 doc_not_marked` (Mark as still right on a section that does not need updating). Reused: `arcs_permission_required` with `needed: approve`, `proposal_mismatch`, `human_only`, `request_closed`, `transition_not_allowed`.

## 3. Data model and migrations

| Change | Where |
|---|---|
| A document is a ticket of type `design` (P1's A), named by `design_type`, `design` when absent, never the same as `arc_type` | Config, beside `arc_type` (`internal/workflow/arcs.go:16, 33`); `design_type_taken` and `design_type_in_use` beside arcs' pair (`internal/workspace/arcconfig.go:18-50, 84-88`); the ticket holds the key, title, attachments, links and redaction as any ticket. A document is made by `doc.create` or `doc.import`: `ticket.create` refuses the design type `invalid_reference`, naming `doc.create`, since its type check takes any type when the config lists none (`internal/ticket/create.go:356-366`) |
| A document's workflow: one state, no moves (R316 B) | `ForType(design_type)`, so no review, approval wait, WIP count or rollup reads a document, Needs me's Review rows included |
| Off the board, ready lists and claims (R316 A) | `OffBoard(type)`, true for the arc type and the design type, read by the board and `arc_off_board`; `claim.take`, `claim.takeover` and `ready_for=me` leave out or refuse the design type |
| `document` (`workspace_id`, `ticket_id`, `current_version`, `agent_actor_id`, `repo_path`, `repo_commit`) | A table, one row per document |
| `document_version` (`workspace_id`, `ticket_id`, `number`, `text`, `sections`, `body_hash`, `note`, `saved_by`, `approved_by`, `approver_session_id`, `edited`, `proposal_id`, `restore_of`, `import_commit`, `created_seq`) | Insert-only, as `template_version`; `sections` holds each heading's hidden id, so the text stays plain markdown (P2's A) |
| `document_comment` (`id`, `workspace_id`, `ticket_id`, `section_id`, `reply_to`, `on_version`, `quote`, `body`, `actor_id`, `created_seq`, `resolved_seq`, `resolved_by`) | A table |
| `document_ref` (`workspace_id`, `ticket_id`, `section_id`, `kind`, `name`, `seen_seq`) | Rebuilt for the current version on every save (P3's A); indexed by kind and name |
| `document_ask` (`id`, `workspace_id`, `ticket_id`, `section_ids`, `agent_actor_id`, `asked_by`, `note`, `created_seq`, `closed_seq`) | A person's asks; Baton's are computed on read |
| `document_comment_mention` (`workspace_id`, `comment_id`, `actor_id`) | As `entry_mention` (`08203_entry_mention.sql`); FYI reads it beside entries' mentions (`internal/needs/get.go:602`), and redaction registers it (`internal/redact/register.go`) (R316 F) |
| `agent_check` rows | The existing table (`11200_agent_check.sql`): object `doc_comment`, `doc_proposal` or `doc_save`, with the document's ticket (R316 E) |
| `membership.doc_comments` (`beside`, `under`, or `''` never chosen) | A column; the per-person choice (BAT-D47), which `doc.read`'s head carries as `comment_layout` (R335) |
| Limits: 64 sections, 16 KB a section, 256 KB a version, 4 KB a comment, 200 commits an import | `doc.Validate` |

**Needs updating is computed on read.** A section needs updating when a thing it names changed after the section's `seen_seq`: a ticket closed or merged, an arc's plan approved or sent back, a decision answered again, a workflow state renamed or removed, an operation gone from the registry. Nothing in those commands writes for documents. Each change names who made it and when, and an answer given again names the answer it replaced. **Baton's ask** is the same reading for the document's agent: no row and no event; the notice and the digest read it. **Mark as still right** (`doc.still_right`, a person who may write) moves the section's changed names' `seen_seq` to the changes it names, those at or below the `through` its read of the section gave (R356), so the mark and Baton's ask clear, closes the open asks to update the section, and records `doc.marked_still_right`; a change after the read keeps the section marked, named in a `changed_since` warning, and a later change to a name marks the section again. An operation gone is seen at a value no change passes: no event dates its going, so if it comes back and goes again the section is marked again only after a save changes the section's text.

**Migrations** take the block above batch 19's `11200_agent_check.sql` (R316 H): `11300_document.go` (`document`, `document_version`, `document_ref`, `document_ask`, with triggers in 08104's style that make `document_version` insert-only, R321; a Go migration for their dialects), `11301_document_comment.sql`, `11302_membership_doc_comments.sql`, `11303_document_comment_mention.sql` and `11304_design_type_upgrade.go`, which marks a workspace whose tickets already have the type `design`, as `11102_arc_type_upgrade.go` does; `design_type.upgrade` then sets its `design_type` at the first start. Each is pinned at the contract by R143's rule, and the step's confirmation sets `lastReleased` to 11304 (`internal/store/migrations/05_released_test.go:77`). `11303` is written at the contract even if mentions are cut; the cut drops only the code that fills and reads it. None writes an event (I1). Every stored text (version text and note, comment body and quote, ask note) registers with textstore (`internal/textstore`, `Register`), or the app refuses to start.

**Checks.** `doc_versions_chain` (numbers 1 to current, no gap; each text the one saved or redaction's marker, R335); `doc_section_ids` (unique within a version, kept across a rename); `doc_refs_match` (the index equals the current text's names); `doc_off_board` (no design ticket in `board.get`, a ready list or a claim; `arc_off_board` reads `OffBoard` too, `internal/check/arcs.go:37`); `doc_approval_not_own` (no version's approver is the agent that proposed it, by any session).

## 4. Permissions and guards

| Who may | A person | An agent |
|---|---|---|
| Read, export | read | read |
| Comment, resolve, reopen | write | write |
| Create a document or import one | write | write; it becomes the document's agent |
| Save an edit | write, on the web | Never directly; it proposes with write |
| Approve an agent's edit | write, on the web | `arcs_approve` (Edit and approve), through its session; never an edit it proposed, from any of its sessions (BAT-D52, R316 D) |
| Withdraw a proposal | — | write, its own |
| Deny | write, on the web | Never (R201 ruling 6) |
| Restore, Ask for an update…, set the document's agent | write, on the web | Never |
| Claim a document, or find it in a ready list | Never | Never |

**The approval table (R316 C).** `internal/proposal` keeps one row for each operation whose proposal an agent may approve, and its approval path, withdraw, "proposer gone", proposal reads and `Owed` read the row. It replaces the hard-coded `focusChange` exception (`internal/proposal/hook.go:245-254`) and the cases that share its rules; `focus.change`'s own rules stay named cases (section 12, item 2). [Appendix A5](design-docs-plan-appendix.md#a5-fixed-interfaces) gives the row's type.

| Operation | Propose and withdraw | An agent's session approves with | Approve rows owed to | The proposing agent |
|---|---|---|---|---|
| `focus.change` | `arcs_propose`, as built | `arcs_approve`, as built | As built | No refusal (R316): its Edit and approve already changes the focus directly (`internal/core/stages.go:661`) |
| `doc.save` | write | `arcs_approve` | People with write; agents whose live connection holds `arcs_approve` | `403 own_proposal`, from every session of the agent, one started with `--name` included |

`focus.change` behaves exactly as built under the table: its tests (`internal/proposal/focus_test.go`, `agentapprove_internal_test.go`) pass unchanged.

**Rules and guards.** Each rule in this section and in sections 2 and 3 has its test and its guard, and each test fails with its guard off; [appendix A6](design-docs-plan-appendix.md#a6-rules-and-guards) lists the twenty, and section 10 names the package that builds each.

**Fail closed (R33).** `doc` asks the named things' last change through a hook `app` wires (`app.New`, `internal/app/app.go:252`); `app.New` refuses to start without it, and `doc.stale` refuses rather than read nothing (`TestDocRefHookRequired` · `doc_ref_hook`).

**Races.** A save and an approval meet under the document's version. Two saves: the second gets `version_conflict`. An approval after a save applies the proposal's sections onto the saved version, by section id, when no section it changes, adds next to or removes was saved since; the version names the one it was applied onto, and the proposal's stored body and its hash check are unchanged (R350). When one was, the approval gets `doc_changed`. A person's edited approval of an older version gets `doc_changed` or `version_conflict`, since its text is the person's (R338).

## 5. Budgets

Every figure is inferred, not run; the package that builds each response measures it, and [appendix A3](design-docs-plan-appendix.md#a3-budgets) gives each budget: 4 KB for the outline, 24 KB for one section, 16 KB a page of `doc.list`, 3 KB for `doc.stale` and `doc.refs`, 2 KB for `doc.saved`, 1.5 KB a refusal, and 256 KB at most for a stored version, measured at 50 versions of a 20 KB document (section 11).

**Documents add no never-cut part.** The docs line is on the digest's cut side (`internal/digest/digest.go:272`), wired as a hook as arcs' focus line is (`internal/digest/focus.go:14-48`), at 80 bytes at most. `session.start` carries the same line beside the agent rules (`internal/identity/agentrules.go:12-18`), within its budget, and the notice carries it at the notice's size.

## 6. UI

The pages in `docs/design/blend/` are the layout spec: the build follows them side by side, with `blend.css`'s tokens and `design-docs.css`'s components moved into the kit.

| Screen | Route | Pages | What it holds |
|---|---|---|---|
| Docs | `/w/:ws/docs` | `docs.html` | One list, newest change first; search; Arc, Author and Needs updating filters; New document the primary, Import… beside it; no documents yet |
| Import | A dialog on Docs | `docs.html`, views 2 and 3 | Version 1 with its history link; Bring its history as versions, unticked; the primary says how many versions |
| A document | `/w/:ws/docs/:key`, `#section` | `doc.html`, `design-docs-phone.html` | The head with All comments and Comments: Beside, Under, folded (from `membership.doc_comments`; the toggle hides below 1,100 pixels); About; the outline; sections with pictures and Needs updating marks, each with Mark as still right; comments beside, under, or in the All comments panel with Open and Resolved; on a phone, under each section, and All comments as a sheet |
| A proposed edit | `/w/:ws/docs/:key?proposal=PA-P14` | `doc-proposal.html`, `design-docs-phone.html` | Show the edit: Side by side (the default from 700 pixels) or In the text (the default below), kept in the browser; what approving does; Approve, Edit before approving, Deny… asking why; approving with Undo for 7 seconds; a version saved meanwhile; who may approve |
| History | `/w/:ws/docs/:key/history` | `doc-history.html` | Every version with who made it, the approver and session, restores; two compared by section and word; Restore… asking first |
| Needs updating | `/w/:ws/docs/needs-updating` | `doc-refs.html` | Grouped by change, each naming who changed it, when and, for an answer given again, the answer it replaced, and saying Baton asked the document's agent; Ask for an update… with its dialog |
| The arc page | Arcs' (`web/src/pages/arcs/`) | `docs/design/arcs/arc-shaping.html:306`, `arc-building.html:309`, `arc-checking.html:399` | The Design row: title, author, sections, open comments, Show its sections |
| The app bar | `web/src/components/AppBar.tsx:33, 223` | Every page's bar | Decide, Arcs, Board, *Docs*, Team, Config: a workspace page as *Board* is |

Every page uses 44-pixel targets and theme tokens; focus returns after each dialog; axe checks each page. **Acceptance includes the screenshot pass:** each screen and dialog full, empty and refused, at 1280×800 and 390×844 in Chromium and at 1280×800 in WebKit, in both themes, then the critic loop, at most 3 rounds.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`).

| Acceptance fact | Test · guard |
|---|---|
| **A document from creation to an approved update.** plan-1 creates "Guest checkout: the design" about PA-40; pat comments on section 3, naming `@plan-1`; lead answers PA-D7 again; section 3 needs updating and plan-1, holding no claim, hears it; plan-1 proposes PA-P14; plan-1's approval is refused from its first session and from a second started with `--name`; review-1, at Edit and approve, approves; the history names review-1 and its session | `TestDocCreateToApprovedUpdate` · `doc_agent_ask`, `doc_notice`, `own_proposal`, `doc_approval_session` |
| **A person's review.** lead reviews PA-P14 side by side, approves, and Undo within 7 seconds sends nothing | `TestPersonApprovesProposal` · `proposal_mismatch` |
| **Restore.** lead restores version 4 as version 8; versions 5 to 7 stay | `TestRestoreKeepsVersions` · `doc_versions_chain` |
| **Import.** write-2 imports a file with 9 commits, history unticked, then another ticked; a commit naming a local path is refused with the commit and line | `TestImportVersionOneAndHistory` · `doc_import_lint` |

**Golden sizes** cover appendix A3's budgets. **The soak** races saves, proposals, approvals and comments on one document, running section 3's checks each round.

**Upgrade** (`TestUpgradeFromArcsWorld`, both engines), from a fixture made by `scripts/make-upgrade-fixture.sh` at the release whose last migration is 11200, as arcs' upgrade test covers 11102: the migrations apply with no event; no document is invented; members read `beside`; a workspace that already has tickets of type `design` gets `design_type` set by `design_type.upgrade` to the first free of `design-2`, `design-3` and so on, and its tickets stay as they are (R147).

**Playwright** (R316 H: the repo numbers specs in blocks of ten, one block a step, and a letter prefix would collide with the screenshot pass's names): `180-docs`, `181-import`, `182-doc-comments`, `183-all-comments`, `184-doc-proposal`, `185-approve-undo-deny`, `186-history-restore`, `187-needs-updating`, `188-docs-phone`, `189-arc-design-row`; B2d (R344) takes the next block: `190-section-edit`, `191-new-document`, `192-whole-text`.

## 8. The demo

`demo/docs.sh [--engine sqlite|postgres] [--keep]`, set up as `demo/arcs.sh` is, with `lead`, `pat` (a member), `reader` (read only), `plan-1`, `review-1` (`arcs_approve`) and `write-2`, each agent on a connection of its own (a connection holds 8 live sessions at most, `internal/api/connection.go:336`). Its eight steps, each asserted with `jq`, are in [appendix A4](design-docs-plan-appendix.md#a4-the-demo): a document from creation through a comment, a needs-updating notice, a refused own approval from two sessions, an agent's approval, a restore and an import with its history, to the refusals of a reader's comment and a claim. `--keep` leaves a waiting proposal and a section that needs updating.

## 9. README

The README's status names the design-documents step. New sections cover documents in plain words: sections, versions and comments; proposing and approving an edit, and who may approve; Needs updating and the document's agent; importing and exporting; `baton call doc.read`, `doc.refs`, `doc.stale` and `baton doc import`; and upgrading: back up, `migrate --plan`, `migrate`, `audit verify`.

## 10. Work packages

Thirteen packages in five waves. Each fits one lane of 80 tool calls and 180k context; a lane that nears either hands back from its STATUS.md. **Packages in one wave share no file and build in parallel**, at most three lanes at once; a wave starts when the one before it has merged. Each package runs its own suites on both engines and adds its guards to its packages' `guardcases.txt`. **Only B1a touches** `internal/api/register.go`, `internal/problem/codes.go`, `internal/httpapi/errors.go`, the migrations, `api/openapi.json`, `web/src/api/schema.d.ts` and the API reference. It leaves each later package a stub file in `internal/doc`, and every later package fills its own; where one calls another's function, the stub sits in the callee's file. The fixed interfaces, changed only through the coordinator, and the new import edges are in [appendix A5](design-docs-plan-appendix.md#a5-fixed-interfaces).

| Package | Owns | Tests · guards | Playwright | Never touches |
|---|---|---|---|---|
| **B1a Contract** (wave 1, alone) | Every spec, in `register.go` and a new `internal/api/doc.go`, `claim.take`'s and `claim.takeover`'s new refusal among them; the new codes and names; section A2 of the API reference, `api/openapi.json`, `schema.d.ts`; migrations 11300 to 11304; `internal/doc`'s `doc.go`, `handlers.go` and the stub files `core.go`, `proposed.go`, `comments.go`, `stale.go`, `transfer.go`, `upgrade.go`; `internal/workflow/design.go` (`design_type`); `internal/app`'s wiring, the ref hook's fail-closed stub, `importgraph_test.go:86, 100`; an `internal/apitest` helper that makes a design ticket | The drift check; the migrations on both engines; `TestDocRefHookRequired` · `doc_ref_hook`; the import graph | — | Every reader of tickets; `internal/proposal`; `web/` but `schema.d.ts` |
| **B1b Documents** (wave 2) | `core.go` and new files beside it: `Split`, `Diff`, `Names`, the store, the references rebuilt on each save; `doc.create`, a person's `doc.save`, `doc.read`, `doc.list`, `doc.history`, `doc.restore` | `TestSectionIdsKept` · `doc_section_ids`; `TestRestoreKeepsVersions` · `doc_versions_chain`, section 7's restore fact; `TestAgentSaveRefused` · `doc_human_save`; the sizes of a stored version, the outline, a section and a list page | — | `internal/proposal`; the other stub files |
| **B1a2 Approval table** (wave 2) | `internal/proposal`: the table, read by `hook.go`, `create.go`, `life.go`, `needs.go`, `read.go` and `what.go` | `TestApprovalTable` · `approval_table`, with `focus_test.go` and `agentapprove_internal_test.go` unchanged; `TestOwnProposalRefused` · `own_proposal`; `TestDocProposalWithdraw` · `doc_proposal_write`; `doc.save`'s Approve rows | — | `internal/doc`; `internal/needs` |
| **B1a3 Off the board** (wave 2) | `internal/workflow/arcs.go` (`ForType`'s one-state workflow, `OffBoard`); `internal/ticket/board.go`, `ready_for=me`'s reading and `create.go`'s type check; `internal/focus/ready.go`, `claimcheck.go`; `internal/check/arcs.go` with `doc_off_board` | `TestDocOffBoard` · `doc_off_board`; `TestDocNotClaimable` · `doc_not_claimable`; `TestDesignOneState` · `design_one_state`; `TestDocTypeNotCreatable` · `doc_type_create`; arcs' tests unchanged | — | `internal/doc`; `internal/proposal`; `internal/ticket/reviewneeds.go`, which `ForType` serves as it is |
| **B1b2 Proposed edits** (wave 3) | `proposed.go`: `doc.propose`; the approval through `doc.save` with `proposal`, `edited`, `proposal_mismatch` and `doc_changed`; agent checks on proposal reasons | `TestAgentApprovesDocEdit` · `approval_table`, `proposal_floor`; `TestApprovalRecordsSession` · `doc_approval_session`; `TestDocProposalMismatch`, `TestDocEditedApproval` · `proposal_mismatch`; `TestDocAgentChecks` · `doc_agent_check` | — | `internal/proposal` but the hook's `edited` (R330); `core.go`'s files but `store.go`'s version writer (R330) |
| **B1f Applied onto a later save** (R350) | `apply.go`: an approval on a version saved since applies the proposal's sections onto it; `applied_onto` on `document_version` and `doc.history`'s row | `TestApprovalAppliedOnto`, `TestApplyOnto`, `TestDocChangedRefused` · `doc_approval_merge` | none | `web/` but the generated schema |
| **B1c1 Comments** (wave 3) | `comments.go`: `doc.comment`, resolve, reopen, `doc.prefs`, `doc.agent.set`, agent checks on comments, mentions; FYI's reading of them in `internal/needs`; their redaction in `internal/redact/register.go` | `TestDocCommentChecked` · `doc_comment_agent_check`; `TestDocCommentMention` · `doc_mention`; a section's size with 10 comments | — | `proposed.go`, `stale.go` |
| **B1c2 Needs updating** (wave 3) | `stale.go`: `doc.refs`, `doc.stale`, `doc.ask` and the asks a proposal closes, Baton's ask; the ref hook's wiring in `internal/app`; the docs notice's source in `internal/notice`; the docs line in `internal/digest` | `TestRefsMarkSections` · `doc_refs_match`; `TestBatonAsksDocAgent` · `doc_agent_ask`; `TestDocNoticeWithoutClaim` · `doc_notice`; the docs line's and `doc.stale`'s sizes | — | `proposed.go`, `comments.go`; `internal/needs` |
| **B1d Import and export** (wave 3) | `transfer.go`: `doc.import` with its history linted, `doc.export`; `baton doc import` in `internal/cli`; `internal/client` | `TestImportVersionOneAndHistory`, section 7's import fact; `TestImportHistoryLinted` · `doc_import_lint` | — | `internal/app`; the other stub files |
| **B3a Checks and upgrade** (wave 3) | `internal/check`: `doc_versions_chain`, `doc_section_ids`, `doc_refs_match`, `doc_approval_not_own`; `design_type`'s pair in `internal/workspace`; `upgrade.go` (`design_type.upgrade`); `TestUpgradeFromArcsWorld` with its fixture in `testdata/` and `scripts/make-upgrade-fixture.sh` | Each check refuses its corrupted case; the upgrade on both engines | — | `internal/check/arcs.go`; every operation's file |
| **B3b Acceptance** (wave 4) | Section 7's first two facts in `internal/apitest` (B1b and B1d own the other two); `tools/soak`; `demo/docs.sh`; `README.md` | `TestDocCreateToApprovedUpdate`, `TestPersonApprovesProposal`; the soak with section 3's checks each round; the demo on both engines | — | `web/`; every operation's file |
| **B2a Docs and a document** (wave 4) | `web/`: the routes, `AppBar.tsx`, the kit's components from `design-docs.css`, the docs client in `web/src/lib/`, Docs, a document with its comments beside, under and in All comments, each with its phone layout | Its lib's unit tests; axe; its screens' screenshot pass | `180-docs`, `182-doc-comments`, `183-all-comments` | `schema.d.ts`; the arc pages |
| **B2b Review and history** (wave 5) | `web/`: a proposed edit (Side by side, In the text, Approve with Undo, Edit before approving, Deny…) and History with Restore…, each with its phone layout | As B2a | `184-doc-proposal`, `185-approve-undo-deny`, `186-history-restore` | B2c's files |
| **B2c Needs updating, import, the arc row** (wave 5) | `web/`: Needs updating with Ask for an update…, the Import dialog and its button on Docs, the arc page's Design row in `web/src/pages/arcs/`, the phone run across the pages | As B2a | `181-import`, `187-needs-updating`, `188-docs-phone`, `189-arc-design-row` | B2b's files |

**Merge order:** B1a; B1a2, B1a3, B1b; B1b2, B1c1, B1c2, B1d, B3a; B2a, B3b; B2b, B2c. Wave 3 waits for B1b because its packages make documents through `doc.create` and `doc.save`, and B1b2 waits for B1a2's table too; putting the store in the contract instead would take B1a past one lane. B1a is the tightest package: if it nears its cap, it hands back after the specs, codes and API reference, and a second lane lands the migrations and stubs from its STATUS.md before wave 2 starts.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| Whole texts per version grow a long document's history | Measured in B1b; sections stored by hash if a version is over budget |
| Needs updating computed on read slows `doc.list` | `document_ref` indexed by kind and name; measured at 200 documents |
| An agent's approval of `doc.save` runs through a path that admits an agent for `focus.change` alone, in hard-coded cases across six files | The approval table (section 4) in its own package, B1a2, with `focus.change`'s tests unchanged as its pin |
| A new reader of workflows forgets the design type | `ForType` gives the design type one state, so every reader that goes through it, as R221 requires, treats a document correctly; B1a3 changes no reader |
| A workspace already uses the type `design` | `design_type` and `design_type.upgrade`, as arcs' type; the upgrade test covers it |
| A document's agent never hears it is asked | The docs notice has its own source, tested with no claim held (`TestDocNoticeWithoutClaim`) |

B1a, the contract, is the critical path. **Cut lines, in order:**

1. The staged import on the web (the CLI imports directly).
2. Mentions in comments (R316 F): `11303` stays, and the code that fills and reads it waits.
3. `doc.export`'s pictures (the text first, pictures as links).
4. The arc page's Design row's Show its sections.
5. WebKit runs of the new specs.

## 12. Rulings needed

The owner's answers (BAT-D15, BAT-D44, BAT-D47 to BAT-D53), R201's rulings on this plan and R316's are settled; [appendix A7](design-docs-plan-appendix.md#a7-the-decisions-the-plan-builds) lists each with the section that builds it. Three questions remain open. Each has the default this plan builds.

1. **The claim refusal's code.** R316 A has claims refuse the design type, without naming the refusal.
   - A: a new `409 doc_not_claimable`: "A document is never claimed: propose an edit with doc.propose."
   - B: reuse `transition_not_allowed`, since a document's workflow has no moves.
   - *Recommended: A.* A claim without a move makes no transition, so B's words would mislead, and R113's names say what to do next.
2. **How far the approval table reaches.** R316 C replaces `focus.change`'s hard-coded case, and its cases sit in six files (appendix A1).
   - A: the table holds what `doc.save` and `focus.change` share: the scopes to propose and withdraw, the agent's approval level, who may read and approve, whose Approve rows it fills, and the own-proposal refusal. `focus.change`'s own rules stay named cases: a person's own web focus change (R262; `internal/proposal/create.go:81`, `life.go:82`, `read.go:199`) and its words (`what.go:84, 443`).
   - B: every `focusChange` case moves into the table, with a column for each.
   - *Recommended: A.* The table carries what two operations share; B adds columns only one operation reads, and touches more of `focus.change` than its tests pin.
3. **A document's text and agent checks.** R316 E checks an agent's proposal reasons, comments and its own notes; it says nothing of a document's text, in `doc.create`, a proposed edit or an import.
   - A: the text is not checked. A design asks its readers questions by nature, in an Open questions section, and `agent_checks: refuse` would refuse it.
   - B: the text is checked as a comment is.
   - *Recommended: A.* The person-facing text an agent writes in a document is its comments, reasons and notes, which are checked.
