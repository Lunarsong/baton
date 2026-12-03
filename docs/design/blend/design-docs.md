# Design documents in the blend: the record

The design-documents step (BAT-19; BAT-D15 in R132, BAT-D37 in R187) drawn in the blend. The exploration is [docs/explorations/design-docs.md](../../explorations/design-docs.md); this file is the record of what was found, drawn and captured.

## Premise note

What a design document can build on, as the code on `phase-2-build` holds it at 1611fd16, and what nothing gives yet.

**What exists to build on:**

| Piece | Where | What it gives a document |
|---|---|---|
| Slice 4's attachments | `internal/attach/attach.go:1-15`; `internal/store/migrations/08100_attachment.sql:47-54` | Files in the blob store, checked and linted before a row exists, with thumbnails (`internal/thumb`). But an attachment's `ticket_id` is NOT NULL (`08100_attachment.sql:50`) and `entry_id` is optional (`:51`): a picture belongs to a ticket today. |
| Pictures in markdown | `internal/mdref/mdref.go:1-13` | `![alt](attachment:at_…)` is the one way text names a picture, parsed alike by the server (goldmark) and the web (markdown-it). Document text in the same markdown embeds pictures with nothing new to parse. |
| Entries on tickets | `internal/entry/module.go:1-11`; `internal/entry/append.go:29-38`; `internal/store/migrations/05000_summary_entry.sql:40-58` | Typed entries on a ticket (note, status, evidence, hand-off, correction, question, answer, finding). Their body never changes and a later entry supersedes (`05000_summary_entry.sql:33-36`, `:55`). There is no comment type and nothing anchors an entry to a part of a text. |
| Templates' versions and sections | `internal/template/template.go:1-10`; `internal/store/migrations/08102_template.sql:31-44`; `docs/design/blend/templates.md:6-7`, `:30`, `:38` | The nearest thing to a document: a key with versions kept insert-only, each with `sections` and a `body_hash`, a `proposal_id` when an agent proposed it (`template.propose`, `internal/api/register.go:849`), a Versions panel and a Diff of a draft against the active version. One primary per view; nothing approved from a row. |
| 2d's proposals and diffs | `internal/workflow/diff.go:22-33`, `:79`; `internal/proposal/read.go:52-86`; `internal/proposal/proposal.go:54`; `docs/design/blend/workflow-editor.html:553-608` | A proposal is reviewed from a keyed diff (`Change`: path, before, after), with what approving does, Approve as the one primary, Deny asking why and Copy into my draft. The workflow's own version is a counter on the workspace (`00002_workspace.sql:11-12`), not a history table. |
| Decision pages with Look first | `internal/decision/about.go:16-28`; `internal/store/migrations/08007_decision_about_looks.sql`; `docs/design/blend/decision-2c.html` | A decision names up to 4 things to look at first, each an address with a label. A document section is a natural look. |
| The digest | `internal/digest/digest.go:1-6` | The session-start digest an agent reads (6,144 bytes at most): answers, Not moved, owed, items, ready. Documents an agent must update could join it. |
| Team's permissions | `internal/registry/spec.go:320-347`; `internal/store/migrations/00002_workspace.sql:29-30`; `web/src/pages/team/Grid.tsx`; `docs/phase-2/arcs-plan.md:6` | Scopes read, write, decide, propose, provision and attach; membership's access and role labels; Team's grid, where arcs add a cell with levels (R187: None, Propose only, Edit, and Edit and approve for an agent). |
| The arcs pages' Design row | `docs/design/arcs/arc-shaping.html:272`; `docs/design/arcs/plan-review.html:326`; `docs/phase-2/arcs-plan.md:30`, `:160`, `:276` | The arc page names its design: "Guest checkout: the design, a design document in Baton, by plan-1, 5 sections, 2 comments". The arcs plan leaves the row out until this step. These pages use the same document. |
| The redaction lint | `internal/lint/lint.go:1-10`; `internal/textstore/textstore.go:1-11`; `internal/redact/register.go` (49 registered objects) | Every string a write carries is linted (absolute local paths, user names, emails, tokens) and refused with 422 `redaction_lint`. Every stored text column registers with textstore so a redaction reaches it, or the app refuses to start. Document text, sections and comments must register too. |
| Links | `internal/store/migrations/08001_link.sql:12-24` | A ticket's links to another ticket or a web address. `ticket_id` is required. |

**What a design document needs that nothing gives yet:**
1. **An owner for text that is not a ticket.** Attachments, entries and links all need a `ticket_id`. Either a document is a ticket of a new type (as an arc is a ticket of type `arc`, `docs/phase-2/arcs-plan.md:3`), or these tables gain a document owner. The exploration puts this as a plan-level question.
2. **Sections** with a stable id that survives a rename and a move, so comments and references stay attached. Templates' `sections` are a list in one version; nothing gives a section an id across versions.
3. **Versions of free text** with a diff by section and by word. Templates keep versions, but their diff is of fields; 2d's `workflow.Diff` is of a config. Neither diffs prose.
4. **Comments per section,** in threads, resolved or open, kept across versions. No entry type is a comment, and nothing anchors to a part of a text.
5. **References:** what a document names (a ticket, an arc, a decision, an operation, a workflow state, a file in a repository), found when the named thing changes. Nothing indexes names in text; the find step's signals (`docs/phase-2/find-step-plan.md:1-3`) are for tickets.
6. **Agents proposing edits** to a section. `template.propose` is the pattern; a document needs a proposal kind of its own, reviewed from a prose diff.

**Plan.** The exploration first; then the pages in the blend's markup, in batches, each captured and read before its commit; then the phone page; then the record's tables.

**Verification standard.** Every page and state captured in Slate light and Graphite dark at 1280 and 390, with 0 errors and scrollWidth 390 at 390; every shot read; `go test ./tools/namescan/` passes.

## The pages

Each page loads `blend.css`, `slice-4.css` (pictures in the text) and `design-docs.css`, and has the Mock-up switcher. The HTML and `design-docs.css` are edited directly. Each page has one head, one app bar (with Docs in the nav, as the owner asked for one place to find designs) and only the icons it uses. One primary per view (R92); the warning tone marks a section that needs updating, always with the words beside it.

| Page | Views |
|---|---|
| `docs.html` | One list, newest change first, filtered by arc, author or needs updating; the import as version 1, its history an option; the import with its history ticked; no documents yet |
| `doc.html` | The document with its head, About (the arc, tickets and decision with their states), outline, a picture in the text and a section that needs updating, with comments beside each section by default; under each section, folded, a person's choice; the All comments panel from the head, open and resolved; a comment on an older version, a new comment and the resolved threads |
| `doc-proposal.html` | An agent's proposed edit, side by side on a wide screen and in the text on a phone, with the toggle and what approving does; the toggle switched; a version saved meanwhile and an edit that no longer applies; approving with Undo, and Deny asking why; who may approve, and an agent's own edit refused |
| `doc-history.html` | Every save a version, with an agent's approval and its session, a person's restore, and two compared; Restore… asking first |
| `doc-refs.html` | Needs updating, grouped by change, with Baton asking each document's agent; Ask for an update…, a person's own way; what an agent sees (`doc.refs`, the digest's line, `doc.stale`, `doc.read`) |
| `design-docs-phone.html` | Reading and commenting: the document, the outline as a sheet, comments under each section, All comments as a sheet; a proposed edit in the text, with the toggle, and the history |

## Decided (BAT-D47 to BAT-D53, R199)

The exploration's section 10 lists each answer. The pictures are the captures' names (in the coordinator's shots folder), Slate light at 1280 unless named. Nothing is left open for the owner; the plan's own questions, P1 to P4, change nothing the owner sees and are not drawn.

| Answer | What the pages draw | Pictures |
|---|---|---|
| BAT-D47, comments | Beside each section by default; under each section, folded, a person's choice that Baton remembers; the All comments panel from the head, open or resolved; under each section on a phone | `doc--01-comments-beside-each-section-by-default`, `doc--02-under-each-section-folded-a-person-s-choice`, `doc--03-the-All-comments-panel-from-the-head`, `doc--04-a-comment-on-an-older-version-a-new-comment-and-the-resolved`, `design-docs-phone--01-reading-and-commenting-on-a-phone` at 390 |
| BAT-D48, reviewing an edit | Side by side on a wide screen and in the text on a phone, each by default, with a toggle between them | `doc-proposal--01-the-proposed-edit-side-by-side-on-a-wide-screen-and-in-the-t`, `doc-proposal--02-the-toggle-switched-in-the-text-on-a-wide-screen-and-side-by`, `design-docs-phone--02-a-proposed-edit-and-the-history-on-a-phone` at 390 |
| BAT-D49, versions | Every save a version, a person's save or an approved agent edit, named by who made it | `doc-history--01-every-save-is-a-version` |
| BAT-D50, updates | Baton asks the document's agent, and the mark says so; Ask for an update… stays a person's own way | `doc-refs--01-needs-updating-and-Baton-asks-the-document-s-agent`, `doc-refs--02-Ask-for-an-update-the-dialog`, `doc-refs--03-what-an-agent-sees-doc-refs-and-doc-stale`, and the mark in `doc--01-comments-beside-each-section-by-default` |
| BAT-D51, the list | One list, newest change first, with the Arc, Author and Needs updating filters | `docs--01-one-list-newest-change-first`, `docs--04-no-documents-yet` |
| BAT-D52, who approves | A person who may write, or an agent at Edit and approve; an agent's own edit refused; an agent's approval shown once, with its session; a person's restore | `doc-proposal--05-who-may-approve-and-an-agent-s-own-edit`, `doc-history--01-every-save-is-a-version`, `doc-history--02-Restore-asks-first` |
| BAT-D53, importing | Version 1, linked to its history in the repository; Bring its history as versions, unticked, and ticked | `docs--02-import-as-version-1-its-history-an-option`, `docs--03-import-with-its-history-ticked` |

## The fold (R199)

- `doc.html`: comments sit beside each section by default, with **All comments** and **Comments: Beside | Under, folded** in the head's line (the toggle hides below 1,100 pixels, where comments are under each section). One panel beside the whole document is no longer a separate option: it is the All comments panel, with Open and Resolved, and Reopen on a resolved thread. The stale mark says Baton asked plan-1 and PA-P14 waits for review.
- `doc-proposal.html`: one view per width instead of options A and B, with **Show the edit: Side by side | In the text**; side by side shows from 700 pixels, in the text below. Who may approve: a read-only member's bar, plan-1's approval of its own PA-P14 refused with 403 `own_proposal`, and review-1, at Edit and approve, approving PA-P9, recorded with its session.
- `doc-history.html`: the draft-and-publish option is gone. Version 5 says it was approved by review-1, an agent at Edit and approve, in its session; version 3 is lead's restore of version 1.
- `doc-refs.html`: the person-asks option is gone. Each change says Baton asked the document's agent; a change whose document has no agent keeps **Ask for an update…**, a person's own way, with its dialog.
- `docs.html`: grouped by arc is gone. The import makes version 1 with its history link and offers **Bring its history as versions**, unticked; a second view shows it ticked, 9 commits as versions 1 to 9.
- `design-docs-phone.html`: comments under each section, All comments as a sheet, the proposed edit in the text with the toggle, and version 5 approved by review-1.
- `design-docs.css`: the comments' mode row and panel, the diff's per-width views, the import's version 1 and the approver's session. The Docs list's needs-updating line is `.dc.upd`, clear of the kit's `.warn`.

## Captures

`capture3b.mjs`, copied, with its `node_modules` linked, each view in Slate light and Graphite dark at 1280 × 800 and 390 × 844. Every shot was read on contact sheets.

| Run | Pages | Views | Shots | Errors | scrollWidth |
|---|---|---|---|---|---|
| The pages, with the owner's choices drawn | 6 | 23 | 92 | 0 | 1280 at 1280, 390 at 390 |
| The fold (R199), at eea51fb3; `docs.html` again at c3212db5 | 6 | 20 | 80 | 0 | 1280 at 1280, 390 at 390 |

Three class names first clashed with the kit's (`.cell` and `.sheet`, and `.state` on the references page) and, in the fold, `.warn` on the Docs list; each was renamed and the pages captured again.

## Commits

| Commit | What |
|---|---|
| 7a458a30 | The premise note |
| 28c3d6e1 | The exploration |
| 2f5a6c3f | The six pages and `design-docs.css` |
| 8002a130 | The phone's sheets and the references' states clear of the kit's classes |
| 3fb95970 | This record's tables, the README's paragraph and the switcher's entries |
| b6eadeb0 | The README says the pages are edited directly; the pages drop their provenance comment |
| eea51fb3 | The fold (R199): the six pages and `design-docs.css` |
| c3212db5 | The Docs list's needs-updating line clear of the kit's `.warn` |
| f035bdab | The fold (R199): the exploration, this record and the README's paragraph |
| this commit | The build plan, `docs/phase-2/design-docs-plan.md`, with P1 to P4 answered under its rulings needed |
