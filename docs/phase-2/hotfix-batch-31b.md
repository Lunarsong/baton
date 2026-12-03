# Hotfix batch 31b: mentions in a step's detail and a comment

BAT-162, under R390 (and R376, which it extends). Product-wide: it works the same on any operator's server.

## Premise (at efafb7ac)

- `web/src/pages/arcs/StepDetail.tsx:34` drew a step's detail with Markdown but no `mentions` workspace, so an @handle stayed text.
- `web/src/pages/docs/Doc.tsx:1014` drew a comment's body as `<p>{c.body}</p>`, so an @handle stayed text.
- `internal/item/handlers.go:168` (`insertItem`) and `internal/item/item.go` (`changeAs`) addressed an item's event to its owner and its ticket's assignees only, and recorded no mention.
- `internal/ticket/summary.go:622` (summary.update) and `internal/item/handlers.go:159, 550` (item.add, item.update) carried ask and plain-writing warnings only; no `unknown_mention`.
- The `unknown_mention` words were written twice, in `internal/entry/mention.go:110` and `internal/doc/comments.go:139`.

## The change

- **A step's detail tells.** Migration `11502_item_mention.sql` adds `item_mention` (ids only: workspace, item, the item's version the change made, the member, the writer, the time and the change's event). item.add with a detail, and item.update that changes it, record the members the new detail mentions that the detail before it did not, and address the change's event to them (`internal/item/mention.go`). The writer's own handle tells no one. A step a settle moves to another ticket keeps its detail and tells no one.
- **Told as a summary's mention is.** `internal/needs/stepmention.go` lists FYI rows of source `mention`, entry type `step`, object the step, read `item.get`, its words the line of the detail that mentions the member, in a person's FYI and in an agent's FYI (link `/t/<arc>`) and digest (`item` and `item.get`). fyi.read and the fyi marker clear them, as they clear a summary's.
- **One warning for a handle naming no member.** `ticket.UnknownMentionWarning` holds the words once: "@x names no member of PA, so no one was told; the <entry, comment, summary or step> is kept and the handle stays text." Entries and comments now call it; summary.update warns under each changed field whose text names a handle naming no member, item.add under `detail` and item.update under `fields.detail`, each time a write names it, as an entry naming it does (the review's 23076186). The write is kept.
- **The web.** The step's detail passes its arc's workspace to Markdown, so a member's handle shows as their name, linking to them on Team. A document comment's text is drawn by `MentionText`: the words exactly as written, not Markdown, with only each member's @handle a link (`mentionParts` in `lib/mentions.ts`); the server reads a comment's mentions as plain text too (`mdref.PlainMentions`), so a handle between backticks that links also tells (the review's 97b737fb). Needs me's FYI row reads "lead in a step:" with the line, and Open goes to the arc.
- Guards: `item_mention`, `item_mention_new`, `item_mention_audience`, `item_mention_warning`, `summary_mention_warning`, each with its case in `internal/apitest/guardcases.txt` on both engines. The redaction register exempts `item_mention.*` (ids, never text); the store's unversioned list names it.

Not in this batch: ticket.create and ticket.transition return no warnings, so a summary written there that names an unknown handle is kept without the warning. Adding a warnings field to their answers is a separate card.

## Pictures

Lead's view, Graphite dark, at 1280, in the lane's shots folder:
- `step-detail-mention.png`: step 1's detail opened, @pat and @build-agent drawn as links.
- `comment-mention.png`: a comment, "Ask @pat about the \*footer\*, not @nobody.", with @pat a link and the rest as typed.

## Commits

| Commit | What |
|---|---|
| 17e38eec | Server: a step's detail's mentions recorded and told; unknown_mention in a summary and a step's detail from one builder; migration, guards, API text |
| 1b4808e5 | Web: the detail's and a comment's mentions as links; the FYI row and its Open; Vitest and the e2e spec |

## Checks

| Check | Result | Red run |
|---|---|---|
| `TestStepMentionTold`, SQLite | pass | red before the change: item.add carried no warning and pat's FYI was empty |
| Go, both engines (`scripts/with-postgres.sh go test`): ticket, item, entry, doc, needs, digest, api, store, store/migrations, redact, tools/namescan | 11 packages ok | |
| `scripts/guard-check.sh ./internal/apitest`, both engines | 120 tests pass with every guard on, 0 PostgreSQL skipped; 83 cases as expected, the 10 new among them | each new guard off fails `TestStepMentionTold` |
| `scripts/check-api-drift.sh` | no drift | |
| `npm run typecheck` | clean | |
| Vitest, `lib/mentions.test.ts` and `lib/needs.test.ts` | 91 pass | red before the change: 3 failed (`mentionParts` missing; a step's mention opened `#entry-<item>`) |
| Vitest, full (`--maxWorkers=2`) | 166 files, 1,505 tests pass | |
| `npm run build` and a binary with the UI | built; `baton version` runs | |
| Playwright `--workers=1`, desktop and phone: 129-mentions, 164-step-detail, 182-doc-comments, 205-step-mentions | 44 pass | 205 red on desktop with the detail's and the comment's web wiring taken out: 0 links where 2 and 1 were expected |

## Review (round 1)

Direction fit: the batch builds every point of R390: a step's detail records and tells the mentions it adds (FYI row, digest line, fyi.read clears), the detail and a document comment show @handles as links, and unknown_mention warns on a summary, a description and a step's detail. The batch matches the card and its brief. The brief's own words for the FYI row, "<who> mentioned you in a step of <arc>", fall short of R390's "and the step" (R1). The declared gap, warnings from ticket.create and ticket.transition, is a separate card (R5).

Verdict: install. R1 and R2 go to the coordinator; R3, R4 and R6 are applied here.

| # | Severity | Finding | Evidence | Fix, or what was done |
|---|---|---|---|---|
| R1 | should (the brief's words fall short of R390's) | The FYI row reads "lead in a step:" and the line, under the arc's title, as the lane's brief asked, and Open goes to the arc with every step's detail closed. R390 says the row names who mentioned the member and the step. On an arc with many steps, the reader can't tell which step. | `web/src/pages/needs/rows.tsx` ("in a step:"); `internal/needs/stepmention.go` sends no step words; `CheckRow` has no slot for them (`Section` is a comment's section or a summary's field) | Fold: carry the step's text, cut to about 60 bytes, in the row, and read "lead in “The receipt reads well”:". Or open the step itself: `/t/<arc>#step-<id>`, with its detail open. The row must stay within its 360 bytes (title 80, words 120; `TestNeedsGoldenSizes`). |
| R2 | should (needs a ruling) | An approved proposal's mention is recorded as the approver's: `author_id` is `c.Actor`, here and in batch 29's `summary_mention`. So the row names the approver for words the proposing agent wrote, and a proposer that names itself is told of its own words. R376's "recorded with the change that added it" settles the key (the change's event), not the author. Documents name the proposer as the author and the approver as approver (`TestDocCreateToApprovedUpdate`). | `internal/item/mention.go` `record`; `internal/ticket/summarymention.go` `recordMentions`; `core.Cmd.Proposal()` (`internal/core/proposal.go:130`) | Recommended: the author is `c.Proposal().ProposedBy` when the change is an approval, and the writer's-own-handle check uses that author, for steps and summaries alike. Test it through proposal.create and an approval. |
| R3 | should, applied at 23076186 | unknown_mention warned only when a write added the handle; a change that kept @ghost said nothing. R390: "a write that names an unknown handle warns ... as an entry does". The one rule now: a write warns of every handle naming no member in the text it writes (the new detail, each changed summary field), and an entry is that rule with all its text new. Telling stays limited to the handles a change adds. | red: TestStepMentionReach lines 91 and 136, both engines, on 2d3bc0ec | `mentionsAdded` and `newMentions` look up every handle and tell only the added ones (7 lines). The API text of item.add's and summary.update's warnings says the same, with no API drift (the following text commit). |
| R4 | should, applied at 97b737fb | A backticked @handle in a comment was linked on the web, while the server read the comment as Markdown, skipped the code and told no one. R390 says a comment is not Markdown, so the server now reads it as plain text, as the web draws it. | red: TestDocCommentMention (comments_test.go:131), both engines | `mdref.PlainMentions` (the scan without the Markdown walk) in `doc.mentioned`; `TestPlainMentions`. If the coordinator rules that code never tells, the alternative is for `mentionParts` to skip code. Either way the server and the web must agree. |
| R5 | should, card | ticket.create and ticket.transition answers have no `warnings` field, and `newMentions`'s warnings are dropped (`create.go:204`, `transition.go:351`). | read | A follow-up card: a type change (TicketCreateOut, TicketTransitionOut, openapi, schema.d.ts, drift). |
| R6 | should, applied at 23076186 | The lane's test left these untested: a member of another workspace, a step an agent writes, a settle that moves a step, a person's fyi marker, a redacted detail, the world's checks and the audit. | TestStepMentionReach passes on 2d3bc0ec apart from R3's two lines (rw-red2), so the lane's behaviour there is right. It kills mutant M2, which TestStepMentionTold lets live. | added `internal/apitest/stepmention_reach_test.go` |
| R7 | nit | The web's `mentionParts` counts its 20 handles over members only; the server counts every distinct handle. The two differ only past 20 handles. A member's link has `white-space: nowrap`, as Markdown's has. The lane's phone runs passed, but no long name was measured. `ticket/ask.go:55` still reads a comment's handles as Markdown. | read | Leave as is, or count the same way when next touched. |

Lens notes: `item_mention` holds ids only (migration read). The redaction register exempts it, and the store's unversioned list names it. It adds no text column and no payload field, so namescan has nothing new to cover. The lane's namescan suite passed (RELAYED from the lane's log). Read rights are workspace membership (`core` preauthorize, stage 2a), and `ticket.MemberIDs` resolves only members, so an outsider is neither told nor recorded (M2). The keyboard and screen readers reach a comment's mention as a link: a router `Link`, whose text is "@" and the name, with a title of @handle.

Mutants, each restored and identical to the head (cmp), run on both engines with `-run TestStepMention`:

| Mutant | Change | Killer |
|---|---|---|
| M1 | every handle in the new detail tells (`!before[h]` dropped in `mentionsAdded`) | TestStepMentionTold:81 (pat told again) |
| M2 | no read check: `MemberIDs` resolves a handle in any workspace | TestStepMentionReach:81 (quinn recorded, 1 event addressed); TestStepMentionTold lets it live |
| M3 | fyi.read does not clear a step's row (`Mentions` skips the marker for `step`) | TestStepMentionTold:110 |

Checks run by the review (both engines, through `scripts/with-postgres.sh`):
- The red runs on 2d3bc0ec: R3's two lines and R4's one line failed; nothing else did.
- After the applied items, `go test` passed whole on internal/mdref, doc, item, ticket and apitest: 5 packages ok.
- The three mutants above.

The lane's recorded checks reconcile:
- 11 Go packages ok.
- guard-check: 83 cases as expected, 120 apitest tests with 0 skipped on PostgreSQL.
- Vitest: 166 files, 1,505 tests.
- Playwright: 44 passed, 0 skipped.
- Red runs: red1, vitest-red (3 failed) and pwred (2 failed).

## Fold: R393

The coordinator's R393 settles the review's R1, R2 and R4, and R7's nits.

**Premise.** An approved proposal's mention recorded the approver as author (internal/item/mention.go and internal/ticket/summarymention.go read `c.Actor`). A step mention's FYI row named no step, and Open went to the arc with the detail closed (internal/needs/stepmention.go; web rows.tsx). internal/ticket/ask.go read a comment's handles as Markdown, so a backticked handle was skipped there. The web and the server counted the 20-handle cap differently.

**The change.**
- `ticket.MentionAuthor(c)` is the proposer on an approval and the actor otherwise. It is used for author_id and the self-skip in item_mention, and kept in summarymention.go, where no approved proposal reaches today: a move's proposal refuses a summary, and summary.update can't be proposed. An approver's edit leaves the proposer as author (core/proposal.go keeps the proposal on an edited approval).
- `CheckRow.step` carries the step's words, cut to 60 bytes. The row fit leaves out a step row's title before it cuts the step's words to 40 and 12 bytes. Open and an agent's link go to `/t/<arc>#step-<id>`, and the arc page opens that step's detail and scrolls to it. The web row reads `pat in "<step>":`; the digest line reads the same.
- The ask path reads a comment's handles as plain text (`mdref.Asks` plain mode), as doc.mentioned does.
- Both sides count a text's first 20 distinct handles, members or not.
- A long name in a mention wraps inside the line (it was `nowrap` and ran 131 px past a 390 px phone).

**Commits.** b37e0b31 (R2), f1bd01f2 (R1 server and API), 69439931 (R1 web and spec 205), c5a8590d (R7), 62612327 (the row fit leaves out a step row's title first), 75d1ce31 (the mention wraps), 5213a097 (spec 205 reads the digest line's start).

**Checks.**
- Red: TestStepMentionTold :67, TestDocCommentAskPlain :95 and 3 Vitest cases, both engines; TestProposedMentionAuthor :81 to :90, both engines; the size test's step row at 394 to 400 bytes; TestFitStepWords; on a phone the mention link's right edge at 521 px.
- Green: the API drift check; typecheck; apitest, doc, needs, mdref, ticket, item, digest and api whole on both engines; needs whole on both engines again after 62612327; full Vitest, 166 files and 1,507 tests; npm run build and the binary; Playwright --workers=1 on 129, 164, 182 and 205, desktop and phone, 43 passed before spec 205's digest-line edit, then spec 205 alone 5 passed.
- Picture: the FYI row with the step's words, lead's view, Graphite dark (fold/shots/fyi-step-mention.png in the lane's scratch).

**Found (follow-up).** At the write limits, an agent's mention row with its link is over 360 bytes for every mention kind; the size test has no linked kind.

**Merged into candidate-31** with batch 30, whose spec 202 is the board's Not moved line, so this batch's step-mentions spec is 205.
