# Hotfix batch 29, @ mentions on tickets

BAT-157, filed by the owner on 2026-11-10: "Tagging with @ in tickets doesn't work", with no description. Product-wide (R147): every server's web behaves the same.

## Premise note (2026-11-10)

Reproduced on two builds, b7e03b4f (the build the report came from) and 3ebe0006 (this branch's base), each serving its own web, with a probe that drives the browser as lead, an admin, in a workspace with a person, pat, and three enrolled agents: build-agent (a hyphen), qa.bot (a dot) and nightly-release-coordination-agent-0001 (39 characters). In each field the probe types "@", then the start of a handle, chooses with Enter, saves where it can, and reads pat's and build-agent's needs.get. The two builds gave the same rows.

| Where a person writes on a ticket | The list opens | Agents in it | Choosing inserts "@handle " | The saved text shows the mention linked | The mentioned is told |
|---|---|---|---|---|---|
| The composer: a note | yes | yes | yes, the hyphen, the dot and the long handle too | yes | pat: an FYI row, "mentioned you". build-agent: no needs.get row (below), though its wait wakes |
| The composer: a question | yes | yes | yes | (as a note) | (as a note) |
| The composer: a reply to a question | yes | yes | yes | (as a note) | (as a note) |
| Edit summary: the description | **no** | no | no | **no**: "@pat" stays plain text | **no**: no FYI row, no warning |
| Edit summary: goal, status, next step | **no** | no | no | **no** | **no** |
| New ticket: goal and description | **no** | no | no | **no** (the summary, as above) | **no** |
| Ask… (a question from anywhere) | **no** | no | no | yes once posted (an entry) | yes once posted (an entry) |
| A move's missing summary fields | **no** (read in the code: FieldInputs passes no members) | | | **no** | **no** |
| The board's quick add | the board has no quick add that takes text (read in the code) | | | | |
| A document comment, for comparison | **no** (read in the code: a plain textarea) | | | yes | yes (R365) |

What fails: @ offers members only in the composer's text. Every summary field (the description, goal, status and next step, in Edit summary, New ticket and a move's dialog) and the Ask dialog offer no one; the summary shows a mention as plain text; and the server records no mention from summary text, so no one is told. The owner's report most likely came from the description: it is the ticket's first text, and the field the word "tagging" fits.

Read in the code: the offer is MarkdownEditor's, given `members`; only the composer's Body passes them (web/src/pages/ticket/Composer.tsx, Body). The summary's Markdown is drawn without `mentions` (web/src/pages/ticket/SummaryPanel.tsx), so no handle becomes a link. The server reads mentions in entries (internal/entry/mention.go, mentionsOf, called from append and review) and in document comments, never in summary text (internal/ticket/summary.go).

Also found: an agent's needs.get lists, under FYI, only the document comments that mention it (internal/needs/get.go, checkRows, R365); an entry that mentions an agent wakes its wait (the event is addressed to it) but adds no FYI row.

Plan: first the offer in every summary field and the Ask dialog, from one hook that reads the workspace's members and leaves the writer out, as the composer does; then the summary drawn with its mentions linked; then the server telling the mentioned of a summary mention, scoped after the two web fixes.

Verification standard: each change red first (Vitest for the editors and the summary's drawing, e2e for the flow, Go on both engines for a server change), then the checks the brief owes.

### The server's half (R376)

The coordinator ruled the server's half (R376). Confirmed in the code before the change: a summary is written at three places, summary.update and a move both through `emitSummary` (internal/ticket/summary.go, called from summary.go's handler and internal/ticket/transition.go), and a new ticket's through `insertSummary` after ticket.created (internal/ticket/create.go); none read the text's mentions. A person's FYI is assembled in `checkRows` (internal/needs/get.go), an agent's and its digest's in `Mentions` (internal/needs/docmention.go, read by internal/digest/digest.go), from document comments alone. internal/ticket cannot import internal/entry (entry imports ticket), so the summary reads its handles against the members in SQL, as entry's `mentionsOf` does.

**Where the record lives: `summary_mention`** (migration 11501), beside entry_mention and document_comment_mention: the workspace, the ticket, the summary's version the change made, the field, the member, the writer, when, and the change's event seq. entry_mention is keyed by an entry, and a summary's change is no entry. A general mention table would have to take over the two tables' rows and their readers (FYI, replies, redaction's register, the store's checks), a migration of live data for no behaviour gained. Keyed by version and field, a row says where the member was mentioned; its event seq names the FYI row (e<workspace>.<seq>), so the fyi marker and fyi.read clear it as they clear an entry's.

**Only a handle a change adds tells, field by field:** a handle already in the same field's text before the change tells no one again; one moved from the goal to the description tells, since the row names the field. Taking a handle out clears nothing.

## Fixes

1. **The offer and the link in the summary** (53c3798b). Typing "@" offers the workspace's members, people and agents, the writer left out, in Edit summary's four fields, New ticket's goal and description, a move's and a hand-off's summary fields, and Ask's question; one rule (`mentionable` in web/src/lib/mentions.ts, read through `useMentionable`) serves them and the composer. The summary, and Edit summary's preview, show a mention of a member as the member's name, linking to them on Team. Red: web/src/pages/ticket/SummaryMentions.test.tsx failed 3 of 3 before the change (no option offered; no link drawn), and its link test failed alone with the summary panel's change taken back; green with it.

2. **A mention in a summary, recorded and told** (69c963a1, R376). A change to a summary, on create, summary.update or a move, records in summary_mention each member its text mentions that the field's text before did not, the writer and a handle naming no member left out, and addresses its event to them, so their wait wakes. The member's FYI shows it, a person's in needs.get and Needs me, an agent's in needs.get with the ticket's link and in its digest: source mention, entry_type summary, section the field, actor the writer, read summary.get. Needs me says "lead in the description:" (web/src/pages/needs/rows.tsx). Red: internal/apitest TestSummaryMentionTold fails with each of the guards summary_mention (no row), summary_mention_new (pat told again by a change that keeps @pat), summary_mention_audience (no event addressed to build-agent) switched off (lane log go-guards-red.log); the row's words Vitest failed before rows.tsx's change.
3. **An agent hears an entry's mention** (69c963a1, R376). An entry that mentions an agent is in its needs.get FYI (read entry.get, its link the entry on the ticket) and its digest (the row's `entry`, a field the digest gains); fyi.read clears it as it clears a comment's. Red: TestSummaryMentionTold fails with guard fyi_agent_entry_mention off.
4. **A document comment offers members on @** (R376): the new comment's box is the Markdown editor, plain (no tools, no preview), given the workspace's members as the composer is. Red: e2e 182-doc-comments, "Typing @ in a new comment…", on the base build.
5. **Ticket's details form** passes the workspace to its fields, so a summary field there offers members too (web/src/pages/Ticket.tsx).

## Checks so far

- Typecheck: clean. Vitest, full (--maxWorkers=2): 161 files, 1440 tests passed. npm run build and a binary: ok.
- Go, both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1): internal/apitest, needs, digest, entry, redact, ticket, store, store/migrations, app (TestImportGraph), api, doc and cli ok. Red on the way: store's TestEveryMutableTableHasVersion until summary_mention joined its append-only tables; api's TestOpenAPIMatchesCommit until the description was generated again. gofmt and go vet clean; gen-api and the drift check: none.
- Guard-check on ./internal/apitest, both engines: 73 cases, every case as expected; the eight new ones (four guards, two engines) fail with their guard off.
- Playwright, desktop and phone (--workers=1): 129-mentions, 182-doc-comments, 121-composer-answer, 72-handoff-composer, 25-summary-first, 27-summary-edit, 29-ticket-keys, 30-ticket-phone, p03-described-ticket, p25-calm-ticket and p26-ticket-peek: 115 passed, 16 skipped (the other screen's), none failed. The two new cases (R376) failed on the base build 3ebe0006, 4 of 4, desktop and phone: no members offered.

## The table after (the probe again, on this branch's build)

| Where a person writes on a ticket | The list opens | Agents in it | Choosing inserts "@handle " | The saved text shows the mention linked | The mentioned is told |
|---|---|---|---|---|---|
| The composer: a note, a question, a reply | yes | yes | yes, the hyphen, the dot and the long handle too | yes | pat: an FYI row. build-agent: an FYI row in needs.get (was none) |
| Edit summary: the description, goal, status, next step | yes | yes | yes | yes | pat and build-agent: an FYI row each, "lead in the description" |
| New ticket: goal and description | yes | yes | yes | yes (the summary) | yes (TestSummaryMentionTold: pat's row from ticket.create) |
| Ask… | yes | yes | yes | yes once posted | yes once posted |
| A move's summary fields | not probed: FieldInputs is given the workspace (Vitest) | | | yes (the summary) | read in the code: a move's summary goes through the same emitSummary |
| A document comment | yes (e2e 182-doc-comments) | yes | yes | no: the comment shows the handle as typed (R376 asks for the offer) | yes (R365) |

## Follow-ups

- A summary's handle that names no member carries no unknown_mention warning, as an entry's does; R376 does not ask for one.
- internal/ticket's handle lookup repeats internal/entry's `mentionsOf` query (the import graph keeps them apart); a shared home would serve both.
- A document comment draws its text plain, so a mention in it shows as typed, not linked to the member.
- A summary's FYI row quotes the field's text as it is now, not as it was when the mention was made.

## Review (round 1)

Reviewed `git diff 3ebe0006..7cb5366c`, with the lane's logs and records.

**Direction fit.** The branch does what BAT-157 and R376 ask. Typing @ offers the workspace's members, people and agents, in every field a person writes on a ticket (Edit summary, New ticket, a move's and a hand-off's fields, the details form, Ask) and in a document comment's box. The summary shows a mention linked. A change to a summary, on create, summary.update or a move, by a person or an agent, records and tells only the handles it adds. An agent hears an entry's mention in its FYI and its digest, and fyi.read and the fyi marker clear both kinds. The offer reads members through the shared members read, which is cached and read once while in flight, so it adds no read per field (R374, R375). Nothing here touches what R377 or R378 rule. Verdict: merge.

**Findings**
1. Should (a design item, for a fold): a summary's FYI row quotes the first 120 characters of the field as it reads now (internal/needs/summarymention.go, the row's `what`). In a description the mention often lies past the cut, or has since been taken out, so the row can quote text that holds no mention, and every older row for that field quotes the same text (the probe's two rows quote one description). Quoting the field as it reads now is right: a redaction reaches it (the probe's redacted row quotes the redaction), while a copy kept with the mention would put text in a table the redaction register exempts as ids only. Fix: quote the line of the current text that holds the @handle, or the start of the field when no line does.
2. Nit (a judgment): "only a handle the change adds" is read field by field. So a handle moved from the goal to the description tells again, and so does one added to the status while the goal names it. R376's "the previous text" can be read either way, and since the row names the field, the field-by-field reading tells the member something new. Left as built.
3. Nit (a follow-up, agreed): a handle that names no member gets no unknown_mention warning in a summary, as it does in an entry. R376 does not ask for one.
4. Nit (a follow-up, agreed, not fixed here): a document comment shows its text plain, so a mention in it is not linked. R376 asks only for the offer. Comments are plain text, and linking would need a plain-text linker that reads the members (mentionsIn and memberHref), more than this review's ten lines.
5. Nit (the record): "Go, both engines ... api ... ok" has no run behind it. The last api run on disk failed TestOpenAPIMatchesCommit before ea382ea8 generated the description again, and no api run followed. At head, the review ran TestOpenAPIMatchesCommit (pass) and scripts/check-api-drift.sh (no drift). The guard-check below runs every test of ticket, needs, digest, store and redact at head with every guard on, so it serves as their whole run at head.

**Reconciled** (declared = ran + disabled): Vitest, 161 files, 1440 tests, all passed. Playwright, 131 declared = 115 passed + 16 skipped (each test's other screen). Guard-check on apitest: 73 cases, all as expected, and every apitest test passed with every guard on (114). Go, both engines: ticket, store, app, doc and cli ran again green after the server change. Needs, digest, redact, entry, apitest and store/migrations ran green in the first run.

**Probes** (TestSummaryMentionReach, kept, applied at f3dba80e; green on both engines):
- A move's summary goal tells pat (section goal, actor lead).
- quinn, a person in PB alone, and a handle that names no one get no summary_mention row, no event addressed to them and no FYI row.
- @pat taken out and put back tells pat again: two rows.
- build-agent's change to the status tells pat.
- pat's fyi marker (read_marker.set) clears the rows.
- A redacted description's row quotes the redaction, and after the next change neither row quotes the secret. World.Check and the audit pass.

On the web, by a move: a drag to ready asks for the summary's goal, @pa offers @pat (aria-autocomplete list, with aria-activedescendant set), Enter inserts it, and the move tells pat. This is Playwright on desktop, on the lane's binary; the probe stays out of the tree. An archived workspace takes no write (R364), and needs (scopeOf) and the digest read only live workspaces (core.LiveWorkspace), so it records no row and shows no FYI. The release guard is untouched: 11501 is not released, and 05_released_test.go is not in the diff.

**Mutants** (both engines; each restored and shown equal with cmp and git diff):
- Every handle tells (`if !before[h]` made `if true`): killed by TestSummaryMentionTold, because pat is told again by a change that keeps @pat. TestSummaryMentionReach does not kill it.
- A member who cannot read the ticket is told (memberIDs reads an actor with the handle in any workspace): survived the lane's tests, and TestSummaryMentionReach kills it (one summary_mention row and one event addressed to the person in PB). That person's needs.get alone would not show it, because needs reads only the reader's workspaces; what leaks is the event, which wakes their wait.
- fyi.read leaves a summary mention unread (the row's id made s<ws>.<seq>, which the markers cannot parse): killed by TestSummaryMentionReach (the person's fyi marker). TestSummaryMentionTold also fails, but on its row order, before it reaches its fyi.read check.

**Checks** (the review's own):
- TestSummaryMentionReach and TestSummaryMentionTold, both engines: pass.
- TestOpenAPIMatchesCommit: pass. check-api-drift: no drift, 180 operations.
- Guard-check, each package alone, both engines: ticket 204 cases (475 tests passed with every guard on), needs 95 (191), digest 9 (19), store 8 (20), redact 42 (162); every case as expected, no PostgreSQL subtest skipped.
- Playwright probe of a move's goal, desktop: 1 passed.

Tests graded: TestSummaryMentionReach, keep (red under the non-member and fyi-unread mutants).
