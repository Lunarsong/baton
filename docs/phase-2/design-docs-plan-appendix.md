# Design documents build plan: appendix

The detail behind the [design-documents plan](design-docs-plan.md): the premises it relies on, every operation, the budgets, the demo, the fixed interfaces, the rules with their guards, and the decisions it builds. Every line number is the code's on the tree with hotfix-batch-22. The [refresh](design-docs-refresh.md) records the check of each of the plan's claims.

## A1. Premises

| The plan relies on | Where |
|---|---|
| An operation's proposal is approved by sending the operation with `proposal` | `internal/proposal/proposal.go:1-15` |
| `proposal.create`, `proposal.withdraw`, and `proposal.deny` (web only, floor) | `internal/api/register.go:565, 581, 587` |
| `template.edit` and `template.propose` follow that pattern | `register.go:894, 911` |
| `Proposable` makes an operation a floor write, and the floor admits a person's web session | `internal/registry/spec.go:87-94`, `internal/proposal/hook.go:61` |
| One hard-coded exception: an agent at Edit and approve approves `focus.change` | `hook.go:245-254`; further `focusChange` cases at `hook.go:65, 275`, `create.go:68, 81, 133`, `needs.go:64`, `read.go:113, 134, 199, 210, 229, 373`, `what.go:84, 443, 494` |
| `focus.change` is Proposable with write credentials and no floor | `register.go:1038` |
| Edit and approve's scope covers the levels below it, `focus.change`'s among them | `internal/core/stages.go:653-664` |
| A proposal is pending, approved, denied or withdrawn, and lives 7 days | `internal/store/migrations/07001_proposal.sql:17`, `internal/proposal/create.go:21` |
| Withdraw takes the scope its create needed; "proposer gone" reads the proposer's live connections | `register.go:581-585`, `internal/proposal/life.go:36`, `what.go:429` |
| Needs me's Approve rows come from `proposal.Owed`, per operation | `internal/proposal/needs.go:15-50` |
| `self_answer` exists; `own_proposal` and `not_an_agent` do not | `internal/problem/codes.go:63` |
| Codes reused | `codes.go`: `human_only` :23, `version_conflict` :27, `request_closed` :79, `proposal_mismatch` :84, `arcs_permission_required` :148-153 |
| `arc_type`, `arc` when absent; `ForType` gives the arc type its workflow and every other type the config's | `internal/workflow/arcs.go:16, 33, 40-50` |
| Needs me's Review rows read workflows through `ForType` (BAT-113) | `internal/ticket/reviewneeds.go:110, 167` |
| The board and `arc_off_board` exclude the arc type only | `internal/ticket/board.go:39-44`, `internal/check/arcs.go:37` |
| Arcs are offered in ready lists and claimed as planner work; `claim.take` and `claim.takeover` refuse no type | `internal/focus/ready.go:19-33`, `internal/focus/claimcheck.go:46-60`, `register.go:957, 979` |
| `ticket.create` refuses a type the config does not list, takes any type when it lists none, and always takes the arc type | `internal/ticket/create.go:356-366` |
| The arc type's config pair and its upgrade | `internal/workspace/arcconfig.go:18-50, 84-88`; `internal/store/migrations/11102_arc_type_upgrade.go`; `arc_type.upgrade`, system only, run at start (`register.go:66`, `internal/focus/handlers.go:45`, `internal/focus/upgrade.go:43, 74`) |
| An attachment's `ticket_id` is NOT NULL | `internal/store/migrations/08100_attachment.sql:50` |
| Names are read from the text, as `attachment:` references are | `internal/mdref/mdref.go:1, 104` |
| Every stored text registers with textstore, or the app refuses to start | `internal/textstore` (`Register` :88, refusal :102) |
| Versions are insert-only, as `template_version` | `internal/store/migrations/08102_template.sql:31` |
| Every event carries `actor_session_id` | `internal/store/migrations/00003_events.sql:16` |
| Notices: the mark on `session_seq`; derived from events; read only where the session holds a claim | `internal/store/migrations/11002_session_notice.sql:7`, `internal/notice/notice.go:5-8, 120-128` |
| The digest's focus line is a hook the app wires; parts are cut to the digest's budget | `internal/digest/focus.go:14-48`, `internal/digest/digest.go:272` |
| Agent checks: the ask warning, `agent_checks: refuse`, the record | `internal/ticket/ask.go:46, 206, 227`; `internal/store/migrations/11200_agent_check.sql` |
| The agent rules at session start | `internal/identity/agentrules.go:12-18` |
| `@handle` in an entry reaches FYI; redaction registers mentions | `internal/store/migrations/08203_entry_mention.sql`, `internal/entry/mention.go`, `internal/needs/get.go:602`, `internal/redact/register.go` |
| 8 live sessions a connection; `baton session start --name` | `internal/api/connection.go:336`, `internal/cli/session.go:99` |
| A refusal names a pattern's format (R300) | `internal/httpapi/errors.go:114-128` |
| A decision's look: `url` matching `^https?://[!-~]+$`, kind `design`, `page` or `pull_request` | `internal/api/decision.go:157-163` |
| The app bar: Decide, Arcs, Board, Team, Config | `web/src/components/AppBar.tsx:33, 223` |
| The arc pages' Design row | `docs/design/arcs/arc-shaping.html:306`, `arc-building.html:309`, `arc-checking.html:399`, `plan-review.html:326`; the web's arc pages in `web/src/pages/arcs/` |
| The fixed import graph | `internal/app/importgraph_test.go:86` (features), `:100` (edges) |
| The highest migration and the release guard | `11200_agent_check.sql`; `const lastReleased = 11200` (`internal/store/migrations/05_released_test.go:77`) |
| The API reference's operations, held by the drift check | `docs/phase-1/api-reference.md:24` (A2), `scripts/check-api-drift.sh` |
| Playwright specs numbered in blocks of ten, one block a step; the highest is 171 | `web/e2e/171-route-answer-gone.spec.ts` |
| Guards, the fixture script, the soak, a demo to follow | each package's `guardcases.txt`, `scripts/make-upgrade-fixture.sh`, `tools/soak`, `demo/arcs.sh` |

## A2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428, `rate_limited`) are not repeated; every 403 carries `who_can`. `{doc}` takes a document's key only (R320): a title in a path segment would break the name patterns and the absolute-path lint, so `doc.list` finds a document by its title, and the CLI may turn a title into a key before it calls.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `doc.list` | `GET /v1/workspaces/{ws}/docs` | read. Newest change first; `arc`, `author`, `needs=updating`, `q` (titles and the text, headings included; R324); each row: key, title, first line, arcs, author, open comments, sections needing an update; paged | — | — |
| `doc.read` | `GET /v1/workspaces/{ws}/docs/{doc}` | read. The head: title, version, who saved the version read and when, agent, arcs with their titles, tickets, decisions, and About's states by key (R343). Without `section`: the head, the decisions whose looks name the document or a section of it (`linked`, R316 I), each naming the section its look points to when the version read has that section, and the outline. With `section` (number or id): its text, its Needs updating (what changed, in `doc.stale`'s words from the same reading, with who made each change, when and its seq, and for a decision answered, the answer and, answered again, the answer it replaced (R351), and `through`, the highest seq of the section's changes (R356); the document's agent Baton asked, and that agent's edit of the section waiting for review), its open threads' comments (never a resolved thread's replies) and names with their states. `version` reads an older one | — | — |
| `doc.create` | `POST /v1/workspaces/{ws}/docs` | write; a person or an agent. Title, text, `about` (arcs, tickets); version 1 is its creator's, with no approval. An agent that creates a document is its agent. Its ticket and `about` links rebuild from their events, as the ticket operations' do (R324) | `doc_invalid` | `ticket.created` (type design), a `link.added` per `about` entry, `doc.created`, `doc.saved` |
| `doc.save` | `PUT /v1/workspaces/{ws}/docs/{doc}` | Proposable. A person with write on the web saves the next version with `expected_version` and a note. With `proposal`, it approves an agent's proposed edit with the body as proposed (or a person's edit of it, with `edited`): a person with write on the web, or an agent's session whose connection holds `arcs_approve`, as the approval table admits; never a session of the agent that proposed it. An approval without a note takes the proposal's reason, which `doc.propose` checks. On a document saved since the proposal's version, it applies the proposal's sections onto the current version, by section id, and the version names the one it was applied onto (R350) | `doc_invalid` (a merged text past 64 sections or 256 KB is over the limit: deny the proposal and ask its proposer for a smaller edit, R357), `human_only` (an agent without `proposal`), `arcs_permission_required` (`needed: approve`), `own_proposal`, `proposal_mismatch`, `doc_changed` (a section the proposal changes, adds next to or removes changed meanwhile), `request_closed` (an approval of a closed proposal, as `focus.change` refuses one) | `doc.saved` (version, sections changed, note, `proposal`, approver), `proposal.approved` |
| `doc.propose` | `POST /v1/workspaces/{ws}/docs/{doc}/proposals` | write; an agent. A proposal of `doc.save`: the version read, the sections changed, the new text, a reason, which is checked. It lives 7 days. It closes the asks it answers | `doc_invalid`, `doc_changed`, `human_only` (a person's session: a person saves on the web) | `proposal.created` |
| `proposal.withdraw`, `proposal.deny` | As now | `doc.save` joins. Withdraw takes write for `doc.save`; deny stays a person's on the web | As now | As now |
| `doc.restore` | `POST /v1/workspaces/{ws}/docs/{doc}/restore` | write; a person on the web. Saves the next version equal to the one named, as a restore by who made it | — | `doc.saved` (`restore_of`) |
| `doc.history` | `GET /v1/workspaces/{ws}/docs/{doc}/versions` | read. Newest first: number, who, approver and session, note, proposal, the version an approval was applied onto, restore, and an imported version's commit. With `from` and `to`: the diff by section and by word, cut at 32 KB; with `section` too, that section's diff alone | — | — |
| `doc.approval` | `GET /v1/workspaces/{ws}/docs/{doc}/proposals/{proposal}` | read; whoever reads the proposal with `proposal.get`. What approving a proposed edit saves now, worked out by the approval's own code (`applyOnto`), so the web's review and the approval agree on a section renamed or moved (R354): the version read, the version it applies onto, the text whole, and each section it changes (id, heading, change). When approving is refused: its `doc_changed`, `doc_invalid` or `version_conflict` word for word (the merged text over the limit, as the approval says it, R357), and each section blocking it with the version that changed it, who saved that and who approved it. The versions saved since, with who saved each, who approved it where approving a proposal saved it (as `doc.history` names them, R357), and the sections it changed; the sections empty when the edit's own text does not split against the version read. Its own operation, not `doc.read` with a proposal: it takes `proposal.get`'s rule and sessions, not a document reader's, and its text is a whole version, not a section | `not_found` (as `proposal.get`), `request_closed` | — |
| `doc.comment` | `POST /v1/workspaces/{ws}/docs/{doc}/comments` | write; a person or an agent. A section, a quote of its words, a body; `reply_to` makes a thread. An agent's body is checked; an `@handle` reaches FYI | `doc_section_unknown` | `doc.commented` |
| `doc.comment.resolve`, `doc.comment.reopen` | `POST …/comments/{id}/resolve`, `/reopen` | write | `request_closed` | `doc.comment_resolved`, `doc.comment_reopened` |
| `doc.comments` | `GET /v1/workspaces/{ws}/docs/{doc}/comments` | read; a viewer too (R343). The threads, oldest first, `open` or `resolved` (`state`), on one section (`section`), each with its replies under it and who resolved it and when (`resolved_by`, `resolved_at`); paged; `thread` reads one thread by any of its comments, `cursor` paging its replies | — | — |
| `doc.refs` | `GET /v1/workspaces/{ws}/doc-refs` | read. A ticket, arc, decision, operation, workflow state or file: the sections that name it, in each document's current version | — | — |
| `doc.stale` | `GET /v1/workspaces/{ws}/docs/stale` | read. For an agent: the sections it is asked to update, by Baton in the documents it is the agent of and by a person's ask, each with what changed. For a person: every section needing an update | — | — |
| `doc.ask` | `POST /v1/workspaces/{ws}/docs/{doc}/asks` | write; a person on the web. Ask for an update…: the agent, the sections, a note | `doc_section_unknown`, `not_an_agent` | `doc.update_asked` |
| `doc.still_right` | `POST /v1/workspaces/{ws}/docs/{doc}/still-right` | write; a person on the web; the version read, and `through` as the section's read gave it (required, and at most the workspace's last event). Mark as still right, for a section that needs updating: the mark clears for the changes at or below `through`, and an operation gone, which has no seq, at any, so Baton no longer asks the document's agent about them, and every open ask to update the section closes; a change after the read keeps the section marked, and the 200 answer's `changed_since` warning names each such change (R356); a pending proposal of the section stays pending; a later change to a name it holds marks it again (R351) | `doc_section_unknown`, `doc_not_marked` | `doc.marked_still_right` (the section, `through` and the names cleared, 20 then a count, each with its seq, an operation gone without one) |
| `doc.agent.set` | `PUT /v1/workspaces/{ws}/docs/{doc}/agent` | write; a person. The document's agent, or none | `not_an_agent` | `doc.agent_set` |
| `doc.import` | `POST /v1/workspaces/{ws}/docs/import` | write; a person or an agent. The text, the repository path and commit; `history` (each commit's text, date, handle and message, and the SHA-256 of each picture it cites) when ticked; the pictures the text cites, in the same request as a multipart form, each stored as the document's attachment and every version's links rewritten to it (R340). A cited picture not sent keeps its link, with a `picture_missing` warning | `doc_invalid` (also a picture no version cites, and a repository path that leaves the repository: a `..` segment, a leading `/`, a backslash or a colon, R362), `redaction_lint` naming the commit and line; a picture's `too_large` naming the limit and `unsupported_media_type` | `attachment.uploaded` per picture, `doc.created`, `doc.saved` per version |
| `doc.export` | `GET /v1/workspaces/{ws}/docs/{doc}/export` | read. Markdown, with its pictures as files | — | — |
| `doc.prefs` | `POST /v1/doc-prefs` | A person on the web, for themselves, with the workspace in the body: comments `beside` or `under`, kept on the membership. Bookkeeping, with no event (R320): one person's view of comments, not the workspace's record | — | — |
| `design_type.upgrade` | System only, at start | As `arc_type.upgrade`: in a workspace the migration marked, sets `design_type` to the first free of `design-2`, `design-3` and so on, and clears its mark | — | `config.changed` |
| `digest.get`, `session.start` (changed) | As now | One docs line on the cut side: "docs: Baton asks you to update 2 sections (doc.stale)"; in `session.start`, beside the agent rules | — | — |
| `ticket.list`, `board.get` (changed) | As now | A document's ticket is never on the board or in `ready_for=me` | — | — |
| `claim.take`, `claim.takeover` (changed) | As now | A document's ticket is never claimed | `doc_not_claimable` | — |
| `ticket.create` (changed) | As now | A document is made by `doc.create` or `doc.import`, even where the config lists no types | `invalid_reference`, naming `doc.create` | — |
| `ticket.transition` (changed) | As now | A document's workflow has one state and no moves | `transition_not_allowed` | — |
| `decision.create`, `decision.update` (changed) | As now | A look names a document's section by its absolute address on this server, kind `design` | — | — |

## A3. Budgets

Every figure is inferred, not run; the package that builds each response measures it.

| Response | Budget | How it holds |
|---|---|---|
| `doc.read`, the outline | 4 KB | 64 sections at about 60 bytes. The head's arc titles (cut to 80 bytes) go first, then About's states, then `linked` (10 decisions, questions cut to 80 bytes), counted in `names_more` (R343) |
| `doc.read`, one section | 24 KB | The text always whole, up to the 16 KB a save accepts; then Needs updating, 5 changed names, each with who, when and its seq and a decision's two answers of 80 bytes at most, then a count and `through` (at a 16 KB section, these parts come to about 19 KB with 10-character workspace keys, 18-digit decision numbers and 19-digit seqs); the rest goes to open comments, 10 then a count, and names with states, then `names_more`. JSON escaping can carry the reply past 24 KB, and that is accepted (R326) |
| `doc.comments` | 24 KB a page | Whole threads, at most 100; a first thread too long alone has its replies cut and counted in `replies_more`, and `thread` pages them, one reply at least a page, which may carry the page past 24 KB (R343) |
| `doc.history`, a diff | 32 KB | Cut at a section, keeping at least one, which may be larger: `truncated`, `sections_more` and a fix to read the diff a section at a time with `section` (R326) |
| `doc.approval` | 256 KB and 10 versions | The text whole, never cut: at most a version's 256 KB, since a longer one does not split and approving it is refused `doc_invalid`, whose words say the merged text is over the limit (R357). Sections without words, 64 at most; the versions since, 10, each with who saved and who approved it, then `since_more` (R354, R357) |
| `doc.list` | 16 KB a page | 50 rows at about 300 bytes |
| `doc.stale`, `doc.refs` | 3 KB | 20 sections, then a count |
| The digest's and `session.start`'s docs line | 80 bytes, cut side | "docs: Baton asks you to update 2 sections (doc.stale)" is 54 bytes |
| The notice | The notice's size | The same line |
| `doc.saved` | 2 KB | Section ids changed, 20 then a count; the approver and session |
| A version stored | 256 KB at most | Measured at 50 versions of a 20 KB document; sections stored by hash only if over budget |
| `doc.import`'s request | 1 MB, the server's body limit | 256 KB a version and 200 commits, as section 3's limits row; the 1 MB body binds first, at about 48 versions of a 20 KB document, and past it `baton doc import` offers the file without `--history`. As a multipart form, the 1 MB holds the JSON part, and the pictures come beside it |
| `doc.import`'s pictures | 100 at most; 25 MB each, and 25 MB together | An attachment's limit for each picture, and the same for all of a request's pictures together, outside the JSON's 1 MB; 100 pictures in one import, counted before any is stored (R352). Past any of them, the request is refused `413 too_large`, naming the picture and the limit, and nothing is stored; `baton doc import` refuses before it sends. It reads the pictures inside the file's repository, or its folder outside one, and names each it does not send |
| Refusals | 1.5 KB | `doc_invalid` one violation per section |

## A4. The demo

`demo/docs.sh [--engine sqlite|postgres] [--keep]`, set up as `demo/arcs.sh` is, with `lead`, `pat` (a member), `reader` (read only), `plan-1`, `review-1` (`arcs_approve`) and `write-2`, each agent on a connection of its own. In its setup lead files the arc, `plan-1` raises two decisions and `review-1` answers each. It reads every key and version number from the replies. Each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `plan-1` brings the design about the arc in with `baton doc import`, from a file citing a PNG (`doc.create` takes no picture) | Version 1 by plan-1, with its picture; plan-1 is its agent; the arc's Design row |
| 2 | pat comments on section 3, naming `@plan-1`; `plan-1` marks its FYI read with `fyi.read` and replies; pat resolves | A thread; plan-1's FYI row and its digest's mention, both cleared by `fyi.read`; resolved in All comments |
| 3 | lead answers again the decision section 3 names, which review-1 answered | Section 3 needs updating; plan-1's notice on its next reply, its digest line and `doc.stale`, with no claim held |
| 4 | `plan-1` proposes the fix, then sends `doc.save` with it, from its first session and from a second started with `--name` | One proposal; `own_proposal` twice |
| 5 | `review-1` approves the proposal | Version 2 by plan-1, approved by review-1 with its session |
| 6 | lead restores version 1 | Version 3, a restore by lead; no version removed |
| 7 | `write-2` imports a file with `--history`; then one naming a local path | 9 versions; the CLI's lint refuses the second before sending anything (exit 5), naming the commit and line (`home-path`) |
| 8 | `reader` tries to comment; `plan-1` tries to claim the document; `audit verify` | `access_required`; `doc_not_claimable`; "demo passed" |

`--keep` leaves a waiting proposal and a section that needs updating.

## A5. Fixed interfaces

B1a lands these, with every operation's handler a stub that refuses until its package fills it. Its `handlers.go` binds every operation and runs `design_type.upgrade` at start, as `internal/focus/handlers.go:37, 45` do for arcs; B3a fills `upgrade.go`. Each package edits only the files it owns in section 10; where one package calls another's function, the contract stubs it in the callee's file, one of section 10's list (R320): `closeAsks` and the ref hook in `stale.go`, which holds asks and references, and `approve` in `proposed.go`, which holds approval.

```go
// doc (B1a): pure, beside its commands.
type Section struct { ID, Heading string; Level, Start, End int }
func Split(text string, prev []Section, prevText string) ([]Section, []problem.Violation) // keeps ids across a move, and a rename keeping half its body's words (R326)
func Diff(a, b string, as, bs []Section) []SectionChange                 // by word inside a section (P4's A)
func Names(text string, s []Section) []Ref                               // keys, operations, workflow states, files in code spans (P3's A)
type Ref struct { SectionID, Kind, Name string }
// wired by app; fail closed.
func UseRefChanges(last func(c *core.Cmd, refs []Ref) (map[Ref]int64, error))

// workflow (B1a)
func (c *Config) DesignType() string  // design_type, "design" when absent
// workflow (B1a3)
func (c *Config) OffBoard(typ string) bool // the arc type and the design type

// proposal (B1a2): one row per operation an agent's proposal may name.
type OpRule struct {
	ProposeScope, WithdrawScope string // focus.change: arcs_propose; doc.save: write
	AgentApproves                string // the connection permission an agent's session needs: arcs_approve
	RefuseOwn                    bool   // doc.save: every session of the proposing agent is refused own_proposal
	// Who may read a proposal and whose Approve rows it fills follow from
	// AgentApproves and the operation's own access: write for doc.save.
}
```

**New edges:** `doc → ticket, attach, mdref, lint, proposal`; the named things reach `doc` only through `app`'s hook.

## A6. Rules and guards

Every database test runs on both engines and fails with its guard off (`guardcases.txt`).

| Rule | Test · guard |
|---|---|
| An agent never saves without `proposal` | `TestAgentSaveRefused` · `doc_human_save` |
| An agent approves only at Edit and approve; at Edit it is refused `arcs_permission_required` with `needed: approve` (the proposal hook's floor, R330) | `TestAgentApprovesDocEdit` · `approval_table` and `proposal_floor` |
| No session of the proposing agent approves its proposal, a second session started with `--name` included | `TestOwnProposalRefused` · `own_proposal` |
| The table admits `doc.save` at `arcs_approve`, and `focus.change` exactly as before | `TestApprovalTable`, with `focus_test.go` unchanged · `approval_table` |
| Withdraw and "proposer gone" read write for `doc.save` | `TestDocProposalWithdraw` · `doc_proposal_write` |
| An approval records its approver, and an agent approver's session (a person's records none, R330); the history shows them once | `TestApprovalRecordsSession` · `doc_approval_session` |
| An approval never drops a later save: on a version saved since, it applies the proposal's sections onto it, or answers `doc_changed` when they changed (R350) | `TestApprovalAppliedOnto` · `doc_approval_merge` |
| Approval sends the body as proposed, unless a person approves with `edited` (R201 ruling 10); an agent's approval is always exact | `TestDocProposalMismatch`, `TestDocEditedApproval` · `proposal_mismatch` |
| A section's id survives a rename and a move; a split keeps it on the first part | `TestSectionIdsKept` · `doc_section_ids` |
| Every save is a version; Restore makes a new one and removes none | `TestRestoreKeepsVersions` · `doc_versions_chain` |
| A changed name marks the sections that name it, and only those | `TestRefsMarkSections` · `doc_refs_marks_sections` |
| Baton asks the document's agent; with no agent, nothing is asked | `TestBatonAsksDocAgent` · `doc_agent_ask` |
| Mark as still right clears the marks its read reported, through its seq; a change after the read keeps the section marked, with `changed_since`, and a later change marks it again | `TestDocStillRight`, `TestDocStillRightRace` · `doc_still_right` |
| A document never reaches the board or a ready list | `TestDocOffBoard` · `doc_off_board` |
| `claim.take` and `claim.takeover` refuse a document `doc_not_claimable` | `TestDocNotClaimable` · `doc_not_claimable` |
| A document's workflow has one state; `ticket.transition` finds no move | `TestDesignOneState` · `design_one_state` |
| `ticket.create` refuses the design type, even where the config lists no types | `TestDocTypeNotCreatable` · `doc_type_create` |
| An agent's comment and proposal reason are checked; a person's are not | `TestDocAgentChecks` · `doc_agent_check`; `TestDocCommentChecked` · `doc_comment_agent_check` |
| A comment's `@handle` reaches FYI | `TestDocCommentMention` · `doc_mention` |
| The document's agent hears the docs notice with no claim | `TestDocNoticeWithoutClaim` · `doc_notice` |
| Every version an import brings is linted, naming the commit and line | `TestImportHistoryLinted` · `doc_import_lint` |

## A7. The decisions the plan builds

**The owner's answers (R199),** each as the pages draw it; [the record](../design/blend/design-docs.md) names each one's pictures:

1. **BAT-D47:** comments beside each section by default; under each section, folded, a person's remembered choice; All comments from the head, open or resolved; under each section on a phone. *Section 6.*
2. **BAT-D48:** side by side on a wide screen and in the text on a phone, each by default, with a toggle. *Section 6.*
3. **BAT-D49:** every save is a version, named by who made it. *Sections 2 and 3.*
4. **BAT-D50:** Baton asks the document's agent; Ask for an update… stays a person's way. *Sections 2 and 3.*
5. **BAT-D51:** one list, newest change first, with filters. *Section 6.*
6. **BAT-D52:** a person who may write, or an agent at Edit and approve, approves; never the proposer; recorded with its session; a person restores any version. *Section 4.*
7. **BAT-D53:** version 1 linked to its history; Bring its history as versions to tick. *Sections 2 and 6.*

BAT-D15 asks for designs in Baton; BAT-D44 sets the arcs permission's levels, Edit and approve among them.

**R201's rulings on the plan:**

1. **A document is a ticket** of type `design`, named by `design_type` as arcs name theirs, never on the board, in a ready list or claimed. Attachments, links, keys and redaction work as they are; a document outside tickets would rebuild `attachment` to drop its NOT NULL `ticket_id`.
2. **Sections:** one text per version, each heading's hidden id in the version's `sections`, so the text exports as plain markdown.
3. **Names** are read from the text on every save, as `attachment:` references are; the index can always be rebuilt from the text.
4. **The diff** is by word inside a section, as the pages draw it.
5. **Approval is `doc.save` with `proposal`;** the proposing agent's sessions are refused `403 own_proposal`.
6. **Deny stays a person's** on the web; an agent at Edit and approve approves or leaves a proposal waiting, as arcs keep Send back a person's (BAT-D41).
7. **`doc.propose` needs write, not `propose`:** a planner writing designs needs only write, as commenting does.
8. **An agent creates a document directly;** version 1 is its creator's, and every later change by an agent is proposed. The creator is the document's agent until a person sets another or none.
9. **The import's history:** `baton doc import` reads the file, the pictures it cites and its commits, and sends the pictures in the same request, stored as the document's attachments (R340); it imports directly, history only with `--history`. A file chosen on the web alone comes in as version 1.
10. **Edit before approving** is Copy into my draft: the person's save names the proposal with `edited: true` and closes it as approved with edits. It is the one case `proposal_mismatch` does not apply to, sent only by a person's web session; the version names the proposer and the person who edited it.
11. **The per-person comments choice** is `membership.doc_comments`, set through `doc.prefs`; the diff toggle is kept in the browser only.

**R316, the plan against the code as built:**

- **A.** Documents stay off the board, ready lists and claims through an off-board reading of the config; claims and ready lists refuse the design type. *Sections 2 and 4.*
- **B.** A document's workflow is one state with no moves, through `ForType`. *Section 3.*
- **C.** An agent's approval is admitted by a per-operation table in `internal/proposal`, `doc.save` and `focus.change` each with its floor; `focus.change`'s behaviour stays as built. *Section 4.*
- **D.** The proposer is the agent: no session of it may approve, a named second session included; `own_proposal` is a new 403. *Section 4.*
- **E.** Agent checks reach a document's proposal reasons, its comments and an agent's own notes. *Section 2.*
- **F.** `@handles` in a document's comments notify through FYI, the cut line if the step runs long. *Sections 3 and 11.*
- **G.** The docs notice has a source of its own, so the document's agent hears it without a claim. *Section 2.*
- **H.** Migrations 11300 to 11304; Playwright specs 180 to 189, each keeping its name. *Sections 3 and 7.*
- **I.** A decision names a section by its absolute address on this server, with no schema change. *Section 2.*
- The proposal rules treat `doc.save` as a write's: withdraw, "proposer gone" and Needs me's Approve rows. Every new operation has its row in the API reference's section A2. `focus.change` keeps no own-proposal refusal. *Sections 2 and 4.*

**R351:** Mark as still right is a person's, as `doc.still_right`: it clears a section's mark for the changes it names and closes the asks to update the section, and a later change marks it again. Needs updating names who made each change and when, and the answer an answer given again replaced; Linked here names the section a decision's look points to. *Sections 2, 3 and 6.*
