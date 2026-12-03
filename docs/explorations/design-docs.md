# Design documents: designs in Baton, with comments on each section

**Summary.** A design today is a file in a repository: hard to find, impossible to comment on beside the words, and copied around as pictures and links. This exploration puts design documents in Baton. A **document** is a text in sections, with pictures in it, linked to the arcs, tickets and decisions it is about. Anyone in the workspace reads it and comments on a section. A person edits it; an agent **proposes an edit**, and a person who may write, or another agent allowed to approve, approves it from its diff, as 2d's workflow proposals are approved. Every save makes a **version**, and any two versions can be compared. When something a document names changes (a ticket closes, a decision is answered again, a workflow state is removed), Baton marks the sections that name it as **needing an update** and asks the document's agent to propose the fix. Designs move out of repositories by importing the file, and the repository keeps a pointer.

- **Status:** written 2026-11-02 for the owner's request BAT-D15 (R132) and the order BAT-D37 (R187): design documents are built right after arcs. This is an exploration, not the plan. It holds the owner's answers, BAT-D47 to BAT-D53 (R199), listed in section 10. The build plan is [design-docs-plan.md](../phase-2/design-docs-plan.md), proposed, built after arcs; it answers P1 to P4. The pages are in `docs/design/blend/`, and their record, with the premise note, is [design-docs.md](../design/blend/design-docs.md). Nothing was built or run; every size is inferred.
- **Inputs:** the owner's words in R132; the arcs pages' Design row and the [arcs plan](../phase-2/arcs-plan.md); slice 4's attachments, pictures and templates; 2d's proposals and diffs; decisions' Look first; the digest; Team's permissions; the redaction lint. The premise note names each at its file and line.

## 1. In short

- **Why.** The owner asked for designs in Baton, "centralized and easy to find", with comments on each section, pictures and other work embedded, tools for agents to keep them up to date and find references that need updating, and less in the repositories.
- **One new thing: the document.** A document has a title, sections, versions, comments on sections, and links to arcs, tickets and decisions. Its text is the markdown Baton already reads, so pictures embed as slice 4's attachments do in a ticket.
- **People edit, agents propose.** A person who may edit saves a change, and it becomes the next version. An agent proposes an edit to one or more sections, with a reason; a person who may write reviews the diff and approves or denies, as with 2d's workflow proposals and slice 4's template proposals. An agent at Edit and approve may approve another agent's edit, never its own.
- **Nothing is lost.** Every save is a version, a person's save or an approved agent edit. Versions are kept, never rewritten. Restoring an old version makes a new one. Comments stay with their section across versions.
- **References are found, not remembered.** When a version is saved, Baton reads which tickets, arcs, decisions, operations, workflow states and files it names. When one of them changes, the sections that name it are marked, with what changed, and Baton asks the document's agent to propose the update. An agent asks Baton which sections name a thing before it changes it.
- **Mostly reuse.** Attachments, the markdown reader, proposals with their review, the lint, Team's grid, the digest and Needs me do much of the work. The new parts are the document itself, its sections and versions, comments on sections, the references index and the pages.

## 2. The words

- **Document:** a design in Baton. It has a title, an owner, sections and versions.
- **Section:** one part of a document under a heading. A section keeps its identity when it is renamed or moved, so its comments and references follow it.
- **Version:** the document as it was saved, numbered 1, 2, 3 and so on. Each says who saved it, when, and why, and for an agent's edit, who approved it.
- **Comment:** a thread on one section, by a person or an agent. It is open until someone resolves it.
- **Proposed edit:** an agent's change to one or more sections, waiting for review by a person who may write or an agent at Edit and approve. It is a proposal like any other in Baton, under Approve in Needs me.
- **The document's agent:** the agent Baton asks to keep a document up to date: the agent that wrote it, or the one a person who may write sets. A document with no agent is updated when a person asks one, or edits it.
- **Reference:** a thing a section names: a ticket, an arc, a decision, an operation such as `ticket.list`, a workflow state, or a file in a repository.
- **Needs updating:** a mark on a section whose reference changed since the section was last saved.

## 3. What a document is, and who does what

A document belongs to a workspace, as a ticket does. It is about something: usually an arc (the arc page's Design row opens it), sometimes a ticket or an area of the product with no arc.

| Who | Reads | Comments | Edits | Approves an agent's edit |
|---|---|---|---|---|
| A person who is a member | Yes | Yes | With write | With write |
| An agent with read | Yes, by section | With write | Never directly; it proposes | At Edit and approve, never its own edit |
| A person or agent without access to the workspace | No | No | No | No |

An agent's comment is marked as an agent's, as everywhere in Baton. An agent never edits a document directly: it proposes, and a person who may write approves (BAT-D52). An agent at **Edit and approve**, the arcs permission's agent level (BAT-D44), may approve another agent's edit too, for the plans and reviews agents write; this needs no new permission. An agent never approves an edit it proposed. Every approval is recorded with its approver and session, and a person can restore any earlier version.

## 4. Sections, versions and comments

**Sections.** Each heading starts a section. The document's outline lists them, and a link can open one (the address ends with the section's name). A section has a hidden id, so renaming "Finding an order later" to "Finding an order" keeps its comments and references. Splitting a section in two keeps the id on the first part; the second part is new.

**Versions.** Every save is a version (BAT-D49): a person's save, or an agent's edit when it is approved, named by who made it, with a short note ("Adds the receipt email"). The history lists versions newest first: who, when, the note, and the proposal it came from, with who approved it. Choosing two versions shows their diff, section by section: sections added or removed, and within a changed section, the words taken out and put in. Restore… is a person's: it makes a new version equal to an old one, named as a restore by who made it, and never removes the versions between.

**Comments.** A comment sits on a section and may quote a few words of it. Replies make a thread. Resolve closes a thread; it stays readable in All comments under Resolved, and Reopen brings it back. If the section changed after a comment was written, the comment says "on version 4" and shows the words it quoted, struck through if they are gone.

**Where comments show** (BAT-D47). Beside each section, in the margin, by default. A person may switch to under each section, folded to a count, and Baton remembers that choice for them on every document. An **All comments** panel opens from the document's head and lists every thread with its section, filtered open or resolved. On a phone, comments are always under each section.

## 5. What agents see and do

Agents use the same operations as everyone, through the CLI or the API:

- **Read by section.** `doc.read` returns the outline, then one section at a time, so an agent never reads a whole document to change one part. Each section comes with its open comments and its references.
- **Propose an edit.** `doc.propose` names the version it read, the sections it changes, the new text and a reason. Baton checks the text as it checks any write (the lint refuses local paths, emails and tokens), and the proposal waits under Approve. If the document gained a version meanwhile, the proposal says so and the diff is against the current version, as 2d's workflow proposals do. The person reviewing it chooses side by side or in the text (BAT-D48): side by side is a wide screen's default, in the text a phone's.
- **Approve another agent's edit.** An agent at Edit and approve approves a proposed edit through its session, by sending the save with the proposal's key, as a person's approval does on the web. Baton refuses an agent's approval of an edit it proposed (403 `own_proposal`), and records the approving agent with its session.
- **Find what names a thing.** `doc.refs` takes a ticket, arc, decision, operation, workflow state or file, and returns the sections that name it, newest version only. An agent about to rename a state or close a ticket asks first, and its hand-off can say "PA-40's design, section 3, names this".
- **See what needs updating.** `doc.stale` lists the sections the agent is asked to update: by Baton, in the documents it is the agent of, or by a person's Ask for an update…. The session-start digest says how many, in one line, so an agent knows at the start.
- **Answer a comment.** An agent may reply in a thread. A comment that asks for a change can become a proposed edit: the agent proposes, and the thread links to the proposal.

**How references are found.** When a version is saved, Baton reads its text for names it knows: keys such as `PA-23` and `PA-D7`, operation names, workflow state keys in code spans, and file paths in code spans. It keeps an index of which section names what. When a named thing changes, the sections that name it are marked:

| Named thing | Changes that mark a section |
|---|---|
| A ticket | Closed, moved to a terminal state, merged into another |
| An arc | A plan approved or sent back, the outcome accepted, the arc dropped |
| A decision | Answered, answered again, superseded |
| A workflow state or move | Renamed or removed in the workflow editor |
| An operation | Removed or renamed in a Baton release |
| A file in a repository | Renamed or removed, as an agent reports it; Baton cannot see a repository until the GitHub step |

The mark says what changed and when, and links to it. Baton then asks the document's agent to propose the update (BAT-D50): the agent is told on its next call and in its session-start digest, and its proposal waits under Approve, for a person who may write or an agent at Edit and approve. When a document has no agent, or a person wants another one, **Ask for an update…** is a person's own way to ask, naming the agent, the sections and anything to say.

## 6. Links to arcs, tickets and decisions

- **Arcs.** An arc's page shows its Design row, as the arcs pages draw it: the document's title, its author, sections and open comments, and Show its sections. A document lists the arcs it is about in its header.
- **Tickets.** A ticket can link to a document or one of its sections, as it links to a web address today, and the document lists the tickets that link to it.
- **Decisions.** A decision's Look first can name a document's section, so the owner reads the part of the design a question is about before answering. An answer that changes the design marks the sections that name the decision.
- **Names in the text.** A key in the text shows as a chip with its live state, for example "PA-D7 · answered".

## 7. Pictures and other work

Pictures embed as slice 4's attachments do in a ticket's description: paste or drop an image, and it uploads, is checked, and appears in the text as `![caption](attachment:at_…)`. The same viewer, Compare and gallery apply. Other files (a PDF, a recording) attach to the document and show as files.

Two things to know:
- **Interactive mock-ups do not run in Baton.** Attachments are served from Baton's own address and never executed, for safety. A clickable HTML mock-up stays where it is; its pictures go in the document.
- **Pictures belong to a ticket today.** An attachment needs a ticket. The plan either makes a document a kind of ticket or lets attachments belong to a document (plan question P1).

## 8. Moving designs out of repositories

- **Import.** A markdown file from a repository becomes a document: its headings become sections, its pictures become attachments, and links between imported files become links between documents. The lint checks every word, so a design that names a local path or an email is refused until it is fixed, with the line named.
- **History** (BAT-D53). The file becomes version 1, and the document links to the file's history in the repository. The import offers **Bring its history as versions**, unticked; ticked, every commit that changed the file becomes a version, with its date, its author's handle as the note and its message, and the lint checks every version, naming the commit and the line it refuses.
- **What the repository keeps.** The file is replaced by a few lines naming the document and where it lives, so a reader of the repository can still find it. Removing that pointer is the repository owner's choice.
- **Export.** A document exports as markdown, with its pictures, so nothing is locked in Baton.
- **Backups.** Documents, versions and comments are in Baton's database and attachments in its blob store, so the backups that cover tickets cover them.

## 9. In the first step, and later

| In the first step | Later |
|---|---|
| Documents with sections, markdown and pictures; the documents list, newest change first, with filters | Several people editing one section at the same time |
| Every save a version, the diff between any two, Restore… | Suggestions from people, as proposals beside agents' |
| Comments per section, threads, resolve; beside, under or in All comments | A comment anchored to one sentence that survives any edit |
| Agents: read by section, propose an edit, approve another's at Edit and approve, find references, see what needs updating; Baton asks the document's agent for each update | File references checked against the repository (with the GitHub step) |
| References to tickets, arcs, decisions, operations and workflow states | Search across documents (with the find step) |
| Import from a markdown file, its history as versions to tick; export as markdown | Embedding a live board or a decision card in a document |
| The arc page's Design row; Look first naming a section | Editing long text on a phone |
| Phone: read, comment, review and approve a proposed edit | |

## 10. Questions

### Decided (BAT-D47 to BAT-D53, R199)

The owner answered the seven questions the pages drew; nothing is left open for the owner. The record lists each answer's pictures.

1. **Where a section's comments show (BAT-D47).** Beside the section, in the margin, by default. A per-person toggle shows them under each section, folded to a count, and Baton remembers each person's choice. An **All comments** panel opens from the document's head and lists every thread with its section, filtered open or resolved. On a phone, comments are always under each section.
2. **How an agent's proposed edit is reviewed (BAT-D48).** Before and after side by side, section by section, by default on a wide screen; in the text, struck through and underlined, by default on a phone. A toggle switches between the two, as split and unified views do.
3. **When a version is made (BAT-D49).** Every save is a version, a person's save or an approved agent edit, named by who made it.
4. **Who starts an update (BAT-D50).** Baton marks the section and asks the document's agent, which proposes the update; a person or an approving agent approves it. **Ask for an update…** is a person's own way to ask.
5. **How the documents list is organised (BAT-D51).** One list, newest change first, filtered by arc, author or needs updating.
6. **Who approves an agent's proposed edit (BAT-D52).** Any person who may write in the workspace, and an agent at **Edit and approve**, the arcs permission's agent level (BAT-D44), with no new permission. An agent never approves an edit it proposed. Every approval is recorded with its approver and session, and a person can restore any earlier version.
7. **What history an import brings (BAT-D53).** The file becomes version 1 and links to its history in the repository. The import offers **Bring its history as versions**, unticked, which makes every commit that changed the file a version.

### For the plan

Questions the plan answers; none changes what the owner sees.

- **P1. Is a document a ticket?** A: a ticket of type `design`, as an arc is a ticket of type `arc`, so attachments, links and entries work as they are; documents never show on the board. B: an object of its own, and attachments, links and the lint's register gain a document owner.
- **P2. How are sections kept?** A: one text per version, with hidden ids on the headings. B: a row per section per version.
- **P3. How are names found?** A: read from the text on every save, as `attachment:` references are read today. B: declared by the writer. C: both, with the declared ones kept when the text no longer names them.
- **P4. How fine is the diff?** A: by word inside a section. B: by line, as a repository shows it.

## 11. Screens for the mock-ups

The pages in `docs/design/blend/`, each with its phone at 390 pixels:
- `docs.html`: the documents list, one list with filters and what needs updating, and the import as version 1, its history an option.
- `doc.html`: a document, its outline, a picture in the text, its links to arcs, tickets and decisions, and its comments beside each section, under each section, folded, and in the All comments panel.
- `doc-proposal.html`: an agent's proposed edit, reviewed from its diff side by side or in the text, and who may approve it.
- `doc-history.html`: every save a version, the diff between two, and Restore….
- `doc-refs.html`: the references that need updating after a change, Baton asking the document's agent, and an agent asking what names a thing.
- `design-docs-phone.html`: the phone's own layouts: the outline, a section's comments, a proposed edit and the history.
