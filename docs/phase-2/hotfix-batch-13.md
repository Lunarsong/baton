# Hotfix batch 13: the quick-action button follows the content column, and the Ask box's text starts at the top (BAT-76, BAT-62, R261)

**Summary.** Two web layout fixes, for every operator (R147). On a page whose content is narrower than the window, the quick-action button's right edge lines up with the right edge of the page's cards (R265), and keeps 16 pixels from the window where the cards come closer; where the content fills the window (the board, a phone) nothing moves. On a desktop, an editor whose toolbar holds the Image button alone keeps that button inside the box at its top right, so the Ask dialog's question starts on the box's first line.

## Premise

Confirmed at 69312946, only what the parts change.

**The button (BAT-76).**
- `.quick` is `position: fixed` with `right: var(--space-4)` (16 pixels) and a bottom lifted by `--quick-lift` (`web/src/components/QuickActions.module.css:6-11`); a phone's rule keeps `right: var(--space-3)` (`:32-37`). `QuickActions` measures the bars pinned at the foot on scroll, resize and every DOM change and sets `--quick-lift` on the root (`web/src/components/QuickActions.tsx:28-52`). `Layout` mounts it after `main` (`web/src/components/Layout.tsx:136`), and `main` keeps 88 pixels under its last row (`web/src/components/Layout.module.css:12-16`).
- The pages bound their content in a centred frame: `Page`'s frame div (`web/src/components/Page.tsx:141`) has `max-width: var(--page-w, 1240px)`, `margin: 0 auto` and 32-pixel gutters (`web/src/components/Page.module.css:4-8`), none when `wide` (`:11-14`), 1,180 when `roomy` (`:18-20`). Needs me is a `Page` 1,000 wide (`web/src/pages/Needs.tsx:244`). The ticket page draws its own frame at 1,240 (`web/src/pages/Ticket.tsx:515`, `web/src/pages/Ticket.module.css:7-11`). The board's frame has no maximum (`web/src/pages/Board.tsx:905`, `web/src/pages/board/Board.module.css:10-12`).
- So at 1280 the button's right edge is 20 pixels past the ticket's frame and 140 past Needs me's; at 3440, 1,100 and 1,220.
- The column's edge is the frame's outer edge: it is the window's edge wherever the frame fills the window (the board, a phone, any window up to the frame's width), so measuring from it leaves those places where they are, as R261 asks. The frame's inner edge would move the board's button 24 pixels.
- The toasts (`web/src/ui/Toast.module.css:1-11`) stay at the window's edge above the button's height; R261 does not name them.

**The Ask box (BAT-62).**
- The Ask dialog's question is a `MarkdownEditor` with `actions={[]}`, `preview={false}` and an uploader (`web/src/components/AskDialog.tsx:205-219`), so its toolbar holds the Image button alone: `image` is a block editor with an uploader (`web/src/ui/MarkdownEditor.tsx:489`), no other tool is shown and none is folded (`:185-187`, `:228-229`).
- The editor's root carries `data-variant` and `data-tabs` (`web/src/ui/MarkdownEditor.tsx:633`); the bar renders before the text (`:473`, `:644`). With no tabs the bar is a row of its own at the box's top, its tools at the right (`web/src/ui/MarkdownEditor.module.css:70-74`), so the text starts under it.
- On a desktop the inline variant with no tabs takes its bar out of the flow, at the top right, and pads the text clear of it (`web/src/ui/MarkdownEditor.module.css:265-279`). The phone's rules for an editor with no tabs put the bar in the label's row (`:281-327`).
- The other editors with no tabs: the summary editor's goal, status and next step (inline, `web/src/pages/ticket/SummaryEditor.tsx:226-240`) and its notes (block, the whole toolbar). The composer has tabs (`web/src/pages/ticket/Composer.tsx:557`).

**Plan.**
1. BAT-76: `Page`'s frame and the ticket's mark themselves as the page's frame; `QuickActions`' measure also sets `--quick-inset`, the window's width less the frame's right edge (never below 0), and the desktop `.quick` adds it to its 16 pixels. The phone's rule is untouched. A Playwright spec at 1280, 1920 and 3440 (Needs me, a ticket, the board) and at 390, with the scroll and a pinned bar.
2. BAT-62: the editor's root says when its toolbar holds the Image button alone (`data-tools="image"`); on a desktop that bar sits inside the box at the top right, out of the text's flow, and the text keeps clear of it. A Playwright spec at 1280 and 390, and a Vitest for the attribute.

**Verification standard.** Each new assertion red at the base and green with the change; three mutants each killed by a named test; before and after pictures; the typecheck, Vitest, the build, guard-check, the focused Playwright specs on both projects and namescan.

### Part 3 (BAT-77, R263)

Confirmed at c814c401, only what part 3 changes.
- A You asked row's answer is `AnswerLine` (`web/src/pages/needs/rows.tsx:278-292`): one line, cut by an ellipsis (`web/src/pages/needs/Needs.module.css:336-341`), and when the row's 160 bytes were cut, Read all links away to the ticket (`rows.tsx:284-288`). The row's title links to the ticket on its own (`rows.tsx:240`). `OwedAnswer` names who answered and when, with no entry id (`web/src/api/schema.d.ts`, `OwedAnswer`); the server takes the words from the entry the question's resolution names (`internal/entry/needs.go:311-330`).
- The quick view's More (`PeekText`, `web/src/pages/board/TicketPeek.tsx:370-405`, marked BAT-63) shows an entry whole in place, read with entry.get, and Less cuts it again.
- `AskedActions` (`web/src/pages/needs/asked.tsx:89-161`) holds Accept, Reply and Reopen for an `OwedRow`: Accept's marker and question-ticket close, Reply as a link to `/t/KEY?reply=Q`, Reopen's move to open, their toasts and `invalidate(needsKeys.all)`. Reopen carries no title or description (`asked.tsx:153-155`). Needs me shows it where a question of the viewer's is answered and has its answer (`rows.tsx:234`, `:247`).
- On the ticket, `?reply=Q` opens the composer on the question (`web/src/pages/Ticket.tsx:148-171`). The stream calls `afterEntry` under each entry card (`Ticket.tsx:432`, `web/src/pages/ticket/Stream.tsx:283`, `:686`) and hands the page its rows (`onRows`); an answered question names its answer in `why.by` (`web/src/lib/entries.ts:267-271`), and each row names its `author`. needs.get's `asked` section lists only the viewer's own questions (`web/src/api/queries.ts:248-251`).

**Plan.**
3. On a You asked row, More opens the answer whole inside the row, read with entry.get (the question, then the entry its resolution names), drawn as the ticket draws it, and Less closes it; More shows where the line is cut or the row's text was. Read all goes; the row's title stays the link to the ticket. On the ticket, under an answer to a question the viewer asked, the page shows `AskedActions` with the viewer's own You asked row for it, read from needs.get's asked section only when the stream holds such an answer; so the same calls, toasts and count follow, and nobody else's view changes. Reopen gets a title and an accessible description naming who answered. Vitest for the row and the ticket's choice; a Playwright spec, desktop and phone.

### Part 4 (found in this batch)

Confirmed at 3f88b0d3, only what part 4 changes.
- Needs me's Reply links to `/t/KEY?reply=Q`: the question row's (`web/src/pages/needs/rows.tsx:359`) and You asked's (`web/src/pages/needs/asked.tsx:190`), both by `rowHref` (`web/src/lib/needs.ts:198`). The board's question wait (`web/src/pages/Board.tsx:1133`) and a blocked move's Reply (`web/src/components/MoveFlow.tsx:500`) link there too.
- The ticket's `?reply` effect (`web/src/pages/Ticket.tsx:157-178`) reads the question with `getEntry`, takes `reply` out of the address, and returns a cleanup that sets `live = false`. Taking `reply` out changes `replyParam`, so the cleanup runs before `getEntry` answers, and the composer never opens. The `?answered` effect below it (`:180-202`) is not cancelled, for that reason, as its comment says.
- The page is keyed by the ticket (`Ticket.tsx:76`), so leaving for another ticket mounts a new page; the cleanup guarded nothing else.

**Plan.**
4. The `?reply` effect is not cancelled, as `?answered`'s is not. A Playwright spec, desktop and phone: from Needs me, Reply on a question to lead and on You asked's row opens the composer on the question, on the ticket, with `reply` out of the address.

## Parts

**Part 1 (BAT-76).** Cause: `.quick` was fixed 16 pixels from the window's right edge, whatever the page's frame. Fix: `Page`'s frame and the ticket's carry `data-page-frame`; `QuickActions`' measure sets `--quick-inset` to the window's width less the frame's right edge (`insetOf`, never below 0; 0 with no frame), and the desktop `.quick` adds it to its 16 pixels. The board marks no frame and the phone's rule ignores the inset, so neither moves. Tests: spec 130 (Needs me, a ticket and the board at 1280, 1920 and 3440; 390; the scroll and a pinned bar), red 4 of 5 at the base; Vitest `insetOf`, red 1 of 4.

**Part 2 (BAT-62).** Cause: with no tabs, the editor's toolbar is a row of its own above the text, so the Ask dialog's question started under the Image button's row. Fix: the editor's root says `data-tools="image"` when its toolbar holds the Image button alone; on a desktop that bar sits inside the box at the top right, out of the text's flow, and the text keeps 44 pixels clear of it. The phone's rules and the editors with tabs or a fuller toolbar are untouched. Tests: spec 131 (1280 and 390), red 1 of 2 at the base (the desktop case); Vitest for the attribute, red 1 of 19.

**Part 3 (BAT-77, R263).** Cause: You asked's row cut the answer to one line, and Read all left Needs me for the ticket, which offered none of Accept, Reply or Reopen; Reopen said nothing of what it does. Fix: More opens the answer whole inside the row, read with entry.get as the quick view's More does, and Less closes it; the title stays the link to the ticket. On the ticket, `AskedActions`, shared with Needs me, shows under an answer to a question the viewer asked, with the viewer's own You asked row from needs.get's asked section, read only when the stream holds such an answer; Reply there opens the composer on the same page. Reopen has a title and an accessible description naming who answered. Tests: Vitest `AskedRows` and `AskedOnTicket`, red 4; spec 132, desktop and phone, red 4 of 4 on desktop at the base. Spec 132's Reopen test lost an unused binding the typecheck caught (f1101f62).

**Part 4 (found in this batch).** Cause: the ticket's `?reply` effect cancelled its own entry read when it took `reply` out of the address, so Needs me's Reply opened the ticket without the composer. Fix: the effect is not cancelled, as `?answered`'s is not; the page is keyed by the ticket, so the cleanup guarded nothing else. The same fix serves the board's question wait and a blocked move's Reply, which link there too. Test: spec 133, desktop and phone: Reply on a question to lead and on You asked's row opens the composer on the question, with `reply` out of the address; red 4 of 4 against part 3's binary, each waiting for the dialog.

**Part 5 (BAT-76, R265).** Cause: part 1 measured the frame's outer edge, so the button stood 16 pixels outside the cards' right edge, the edge a reader sees. Fix: `cardsEdge` takes the frame's right edge less its right padding, and `--quick-inset` is the window's width less that edge; the desktop `.quick` sits at `max(--quick-inset, 16px)`, so its right edge meets the cards' and keeps 16 pixels where the cards come closer. A `Page` with the wide frame, which fills the window, carries no `data-page-frame`, so the board's own loading and error frames keep the button at the window's edge as the board does. Between 700 pixels and a frame's full width the frame fills the window and its cards stand 32 pixels in, so the button now stands 32 pixels in there too, lined up with them. Tests: spec 130 measures the cards (Needs me's first section, the ticket's side column) with no gap, and adds a case at 900 wide, where the button lines up with the cards and keeps 16 pixels once the gutter is narrowed to 4; red 5 of 6 against part 4's binary, each 16 pixels off (the phone case passes, unchanged). Vitest `cardsEdge`, and `Page`'s frame mark, red 1 of 7 against the old `Page`.

**Spec 126 (a race in the test, fixed in review round 1).** Its last step fails now and then on desktop at the base as at this batch's head, so part 1 is not its cause: 3 of 60 failed at the base, 0 of 60 and 1 of 15 at part 4, and 1 of 15 at part 5; in five runs on each project, none failed at part 1 or at the base. On the phone, 5 of 5 passed at part 5. Every failure ends on PB's New ticket page instead of the workspace select. Cause: after Continue, the URL turns to `/w/PB/new` at once, but the router renders the new page in a transition, and Layout remembers the workspace in an effect after that render. A probe read storage right after the URL changed: in 28 of 30 runs the page still showed Needs me and nothing was remembered; PB was remembered once the New ticket page was drawn, 30 of 30. The test clears storage as soon as the URL changes, so when the render lands between the clear and the next page load, PB is remembered again, and the button's New ticket goes straight to PB. The quick-action menu does not move: in the trace the click lands on New ticket and the page goes to PB. Nobody sees this in use, since the workspace is remembered a frame later. The test now waits for New ticket's heading before it clears storage, a state and not a timer (the coordinator's call; a975dfc2): 30 of 30 on desktop.

## Captures

The owner's view, signed in as lead, in the made-up Project A; before at the base, after at a5b36508, and BAT-76's after pictures again at d1fc31b4 (R265). BAT-76: Needs me, a ticket and the board at 1280, 1920 and 3440 in Slate light, before and after, and Needs me at 1920 in Graphite dark; at R265 the button's right edge meets the cards' at every width, and the board's is unmoved. BAT-62: the Ask dialog with a question typed at 1280 in Slate light, before and after, and after in Graphite dark and at 390. Unchanged: the composer, the summary editor's fields and its notes at 1280, before and after. BAT-77: You asked's row closed (before and after) and opened, the ticket's three actions, and Reopen's title, at 1280 and 390 in Slate light and Graphite dark. Part 4: after Needs me's Reply at 1280 and 390, before and after. The pictures stay with the batch's working files; the coordinator attaches them to the cards.

## Mutants

Each was applied, built into the binary with its UI, run against its killer, and restored; `git show HEAD:<file> | cmp - <file>` was equal after each. They ran at a5b36508, before part 5 renamed spec 130's tests. Part 5's own mutant, the button at the frame's outer edge as part 1 had it, is its red run: part 4's binary fails 5 of spec 130's 6 tests.

| Mutant | Killed by |
|---|---|
| The button back at the window's edge (`.quick` without `--quick-inset`) | spec 130, "at 1280/1920/3440 wide the button keeps to the column on Needs me and a ticket, and to the window on the board" and "stays fixed in the column as a ticket scrolls": 4 failed |
| The image-only bar back in a row above the text (not `position: absolute`) | spec 131, "the question's first line starts at the top of its box, and the Image button sits inside it at the top right": 1 failed |
| The board's button off the window's edge (no frame gives an inset of 24) | spec 130, the board's step at 1280, 1920 and 3440: 3 failed |
| The ticket's actions for every viewer (any answered question's answer shows them) | spec 132, "someone else viewing the ticket sees none of them" (and the Accept test, whose actions stay): 2 failed |
| Part 4's old effect (the `live` cleanup restored) | spec 133, both tests: 2 failed on desktop |

## Checks

At d1fc31b4's source (part 5), each gated on the machine's load; Playwright against a binary built with that UI, `--workers=2`, desktop and phone.
- The web typecheck: clean. Vitest `--maxWorkers=2`: 110 files, 988 tests passed. `npm run build`: clean. guard-check: 163 cases as expected.
- Playwright 124 to 133, p01-ask-question and p33-approve-next: 63 passed.
- Spec 126 repeated: 29 of 30 on desktop in 15 runs (the one failure is the storage race above, line 73), and 10 of 10 on the phone in 5 runs.
- namescan: ok.

**Open.** None from the lane; review round 1's findings are below.

## Commits

| Commit | What |
|---|---|
| db0e6865 | The premise |
| 5fb45df6 | Part 1: the quick-action button keeps to the content column (BAT-76) |
| a5089594 | Part 2: the Ask box's text starts at the top (BAT-62) |
| b85822c9 | Merge of phase-2-build (R262, R263) |
| 3f88b0d3 | Part 3: You asked's answer opens in place; the ticket offers Accept, Reply and Reopen to the asker (BAT-77) |
| f1101f62 | Part 3: spec 132 drops an unused binding |
| a5b36508 | Part 4: Needs me's Reply opens the composer on the question |
| 32d88508 | The record: parts, captures, mutants, checks and commits |
| e08a6fc2 | Merge of phase-2-build (R264, R265) |
| d1fc31b4 | Part 5: the button's right edge meets the cards' right edge (BAT-76, R265) |
| 44db07f5 | The record: part 5, spec 126's race, checks, captures and commits |
| a975dfc2 | Review round 1: spec 126 clears storage once New ticket's page shows |
| 21aa1727 | Review round 1: the record's checks, mutants and probes; spec 126's race fixed |
| 0f9b0578 | Review round 1: the record says what the reply probe saw |
| a1775312 | Fold: merge of phase-2-build (R266, R267) |
| ea5c7316 | Fold: the premise; item 1 needs the server, item 4 is not there |
| 4b374c77 | Fold, item 2: the ticket reads You asked again when a composer posts |
| 6f128250 | Fold, item 3: the ResizeObserver, `pageFrame`, and the Vitest that a viewer who asked nothing never reads You asked |
| 6ad7d7b5 | Fold: the record's items, mutants, checks and captures |
| 94471629 | Fold: merge of phase-2-build (R268) |
| 09dbba0a | Fold, item 1 (R268): the asker's Reply opens a note naming the answerer, the cursor after the mention |
| e08eb4e7 | Fold (R268): a page tall enough to scroll keeps room under its last control (spec 125) |
| 41353f36 | Fold: the record for R268 |

## Review round 1

At a975dfc2 (the lane's head and spec 126's fix; the UI is d1fc31b4's, so the binary the lane built from it serves), each run gated on the machine's load.
- The web typecheck: clean. Vitest `--maxWorkers=2`: 110 files, 988 tests passed, none skipped. `npm run build`: clean. guard-check: 163 cases as expected.
- Playwright 124 to 133, p01-ask-question and p33-approve-next, desktop and phone, `--workers=2`: 63 declared, 63 passed, none skipped.
- Spec 126, desktop, `--repeat-each=30`: 60 of 60; the racing test 30 of 30.
- Mutants, each restored and `git show HEAD:<file> | cmp - <file>` equal:

| Mutant | Killed by |
|---|---|
| `cardsEdge` without its padding (the frame's outer edge) | Vitest `cardsEdge`; spec 130 also fails 5 of 6 on it (the lane's red run, part 4's binary) |
| The ticket's actions without the asker check (`myAnswered` takes anyone's question) | Vitest `myAnswered`, "the viewer's own answered questions only". Spec 132 does not kill it: needs.get's asked section holds only the viewer's rows, so nobody else sees the actions anyway |
| More reading the question in place of the answer | Vitest `AskedRows`, "More opens the answer whole in the row" |

- Probes (a probe spec kept with the batch's working files, run against the head's binary and the base's):
  - Needs me, a ticket, Decide, Team, Config and the Approve page at 900, 1280, 1920 and 3440: the button's right edge on the cards' right edge, 0 pixels off; the board 16 pixels from the window; at 390 every page 12 pixels from the window, as before. At the page's foot no control lies under the button at those widths; at 390 the Approve page's expiry field does, at the base as at the head.
  - The button refits on a route change without a reload and on a resize; it does not refit when the frame changes width with no node added or removed.
  - `?reply`: leaving for another ticket before the question is read opens no composer there.
  - The ticket's Accept and Reopen: You asked's count and the bar's count drop by one. After Reply and a posted reply, the count drops, but the three were still under the answer 3 seconds after the post.


## Fold

### Premise

Confirmed at a1775312 (the merge of phase-2-build, R266 and R267), only what the fold changes or stops on.
- **Item 1 needs the server.** You asked's Reply links to `/t/KEY?reply=Q` (`web/src/lib/needs.ts:197`), and the ticket's `?reply` effect opens the composer as an answer whose target is the question (`web/src/pages/Ticket.tsx:164`); the ticket's Reply under the answer does the same (`Ticket.tsx:449-452`). A note carries no target: the composer sends only a type's own fields (`web/src/lib/entries.ts:144-153`, `note: []`), and the server takes none on a note (`internal/entry/append.go:33`, `:340-345`). A probe on the sqlite engine (a test kept out of the tree; its output is `fold/probe-note-target.txt`) posted both shapes: a note with `fields.target` naming the answer is refused 422 `required_fields_missing`, "fields.target is not a field of a note entry."; an answer whose target is the answer is refused 422 `invalid_reference`, "an answer answers a question." No reply to an entry other than a question exists anywhere. R267's reply, a note whose target is the answer entry, needs a server change, so item 1 stops here for the coordinator.
  - What else holds, for that call: You asked's count ends on any entry the asker writes on the ticket after the answer, not withdrawn (`internal/entry/needs.go:300-309`, `repliedSince`), so any reply type ends it. An entry's audience is its ticket's assignees, plus a question's addressee and an answer's asker (`internal/entry/wait.go:123-133`), plus each member it mentions (`internal/entry/mention.go:80-89`); `baton wait --addressed-to-me` wakes on that audience, and `internal/feed/why.go` names the reason ("an answer", "a mention", "your ticket"). An answerer who is neither assigned nor mentioned is not told of a reply today. The stream already reads a later answer to a closed question as "a reply to a question already closed" (`web/src/lib/entries.ts:231-232`).
- **Item 2.** The two composers' `onAdded` reload the stream and the ticket (`Ticket.tsx:468-472`, `:630-635`) but not needs.get's asked section the page reads for the three actions (`Ticket.tsx:107`), so Accept, Reply and Reopen stay under the answer after a reply posts (review round 1's probe).
- **Item 3.** QuickActions measures on a body MutationObserver, scroll and the window's resize (`web/src/components/QuickActions.tsx:47-70`): a frame that changes width with no node added or removed is not measured again, so spec 130's 900 case dispatches a resize by hand (`web/e2e/130-quick-column.spec.ts:96-99`). The rAF handle `frame` (`QuickActions.tsx:49`) is shadowed by the page's frame inside `measure` (`:55`). The ticket reads You asked only while its stream holds an answer to one of the viewer's questions (`Ticket.tsx:106-107`); no test reads that choice through the page's request.
- **Item 4 is not there.** The page's foot already keeps 88 pixels under its last row (`web/src/components/Layout.module.css:12-16`). A probe on the batch's binary (lane/baton-final, the head's UI) at 390 (`fold/probe-approve-before.txt`): the expiry field round 1 counted under the button is inside "Role, address and token" while it is closed, laid out but not drawn (`checkVisibility()` false); opened, at the page's foot, no control lies under the button, and the last one ("Type a code instead") ends 60 pixels above it. At 1280, nothing either way. Round 1's probe filtered by `visibility` only. No change is made; the pictures show both.

**Plan.** 2: the ticket reads the asked section again when either composer posts; spec 132 gains Reply, post, and the three actions gone (on today's Reply path, which tests the read again, not the reply's type). 3: a ResizeObserver on the page's frame and the document, where the browser has one; `frame` becomes `pageFrame`; spec 130's 900 case drops its resize; a Vitest that a viewer who asked nothing on the ticket never reads You asked. Each with a run that is red without it.

**R268** (at 94471629, the merge of phase-2-build) settles item 1 as the web-only shape below, and item 4 as not a fault, with a foot-room test. Confirmed, only what the fold changes:
- You asked's Reply links to `/t/KEY?reply=Q` as Answer's Reply does (`web/src/lib/needs.ts:198`); the ticket's `?reply` effect opens an answer on whatever question it reads (`web/src/pages/Ticket.tsx:156-175`), and the Reply under the answer opens an answer on the question (`:448-451`). A question asked of the viewer is never the viewer's own, so the effect can tell You asked's Reply by the entry it reads: the viewer's own question, answered.
- `ComposerStart` has no text to open with (`web/src/pages/ticket/Composer.tsx:58-65`); the dialog focuses the type's select unless it answers or corrects (`:344`); its closing asks while any text is typed (`:121`), so a written mention would ask on Cancel.
- A mention waking a wait is already covered: `TestWaitSaysWhy` (`internal/cli/wait_why_test.go:88-89`), a note "@impl-1, …" wakes impl-1's `baton wait` with "a mention"; `internal/feed/why.go:58-60` puts a mention before "your ticket". The fold adds only the Reply-path step, in the browser specs.
- The foot room: spec 125's foot test reads Needs me on a fresh server, too short to scroll. A ticket of 24 notes scrolls; at 390 its last control, the history's summary, ends 40 pixels above the window's foot without `.main`'s room, under the button; at 1280 the ticket keeps 96 pixels of its own below its columns, so the button clears its last control either way (a probe on lane/baton-fold and fold/baton-mut-footroom). Needs me with 16 questions to lead is the same: its own room clears the button at 1280.

### Items

1. **The asker's Reply opens a note naming the answerer (R268).** Cause: both Reply paths opened an answer on the question. Fix: `ComposerStart.body`, the text the composer opens holding; the dialog then focuses the text and puts the cursor after it, past the mention's space so no member list opens, and closes without asking while it holds only that (`Composer.tsx`). `replyStart(answerer)` is a note holding "@<answerer> " (`web/src/pages/needs/asked.tsx`). Under the answer, Reply opens it for the answer's author; `?reply` on the viewer's own answered question reads its answer and opens it for that answer's author, and on any other question opens the answer as before (`Ticket.tsx`). Tests, through `web/e2e/support/reply.ts`'s `opensAsNote` and `postsReply`: the composer is a Note holding "@impl-2 ", focused, the cursor at 8, no member list; typed and posted, impl-2's `addressed_to=me` read from its cursor (as `baton wait` reads) holds lead's note with why "a mention"; the note is "@impl-2 …" and shows on the ticket with the mention's link to impl-2; the question stays answered, its resolution impl-2's answer; You asked's count drops by one. Spec 132, from the ticket: "Reply opens a note naming impl-2 there" (Cancel closes it at once) and "Reply's note to impl-2 posts, …" (the three actions then gone); spec 133, from Needs me's You asked row: "Reply opens a note naming impl-2 on the ticket; posted, …" (the row then gone). Red on fold/baton-pre-r268 (lane/baton-fold as 6f128250 built it), desktop and phone: 6 failed, the composer's type not "note" (`fold/red-r268.txt`); green on lane/baton-fold rebuilt at 09dbba0a, with spec 125: 21 passed (`fold/green-r268.txt`). Grades: 132's two and 133's You asked test: keep (each the spec's own test, changed); `support/reply.ts`: keep.
   - What it was, before R268: a note with a target, which the server refuses; the two shapes offered were:
   - The server lets a note name an entry: `typeFields` takes `target` on a note (`internal/entry/append.go:33`); the target check (`:373+`) requires an entry of the ticket; `appendAudience` (`internal/entry/wait.go:126-133`) addresses a note with a target to the target's author, so `baton wait --addressed-to-me` wakes them; `internal/feed/why.go` names the reason. The web sends `target` on a note (`web/src/lib/entries.ts:144-153`), the composer's start takes a note with a target, and the stream draws its line to the answer.
   - The web alone: a note with no target that @mentions whoever answered. A mention is already an audience, so `baton wait` wakes them ("a mention"), and any entry of the asker's ends You asked's count; but the note sits in the stream's order, with no line to the answer.
2. **The ticket's actions leave once the reply posts.** Cause: the composers' `onAdded` read the stream and the ticket again but not needs.get's asked section, whose rows the three actions come from. Fix: both `onAdded` read it again (`web/src/pages/Ticket.tsx:467-473`, `:631-637`). Test: spec 132, "once lead's reply posts, Accept, Reply and Reopen leave with You asked's count", through today's Reply path (it tests the read again, not the reply's type): red on lane/baton-final, desktop and phone, `ticket-asked` still 1 after 5 seconds (`fold/red-132-refetch.txt`); green on lane/baton-fold. Grade: keep.
3. **The review's nits.**
   - The button refits through a ResizeObserver on the page's frame and the document, made only where the browser has one (jsdom has none); measure moves it to each new frame (`web/src/components/QuickActions.tsx:47-83`). Spec 130's 900 case no longer dispatches a resize: red on lane/baton-final, the button 16 pixels off where it should be after the frame's gutter narrows (`fold/red-130-ro.txt`); green on lane/baton-fold. Grade: keep (the spec's own case, changed).
   - The rAF handle keeps `frame`; the page's frame is `pageFrame`. No test: a rename.
   - `useAskedHere` (`web/src/pages/needs/asked.tsx`) holds the ticket's choice to read You asked, and the page uses it. Vitest `AskedHere.test.tsx`, through the real client against a recording fetch: ana, impl-2, rev-1 and nobody make no needs.get read; lead makes one, for the asked section of PA. Red with the hook reading the section for everyone: "is never made for a viewer who asked nothing" failed (`fold/red-vitest-asked-here.txt`). Grade: keep.
4. **Not a fault (R268)** (the premise above). The page's foot already keeps 88 pixels; at 390 nothing lies under the button at the Approve page's foot, the disclosure closed or open (`fold/probe-approve-before.txt`).
5. **The foot-room test (R268).** Spec 125, "a page tall enough to scroll keeps room under its last control: nothing is under the button at its foot": a ticket of 24 notes, scrolled to its foot; the page scrolls, no drawn control (links, buttons, fields, summaries) meets the button's box, and the last one ends above it; desktop (1280) and phone (390). Green on lane/baton-fold, both (`fold/green-r268.txt`); red on fold/baton-mut-footroom at 390, "summary History · 1 change" under the button, and green there at 1280 (`fold/mut-footroom-2.txt`). Grade: keep.

### Mutants

Each applied, built into its own binary with its UI, run, and restored; `git show HEAD:<file> | cmp - <file>` equal after each.

| Mutant | Killed by |
|---|---|
| The Reply path back to an answer (both paths in `Ticket.tsx`: under the answer, an answer on the question; `?reply`'s note branch never taken), built as fold/baton-mut-reply | Specs 132, "Reply opens a note naming impl-2 there" and "Reply's note to impl-2 posts, …", and 133, "You asked's row: Reply opens a note naming impl-2 …", desktop and phone: 6 failed, 8 passed (`fold/mut-reply.txt`) |
| No read of You asked after a post (both `askedHere.reload()` out of `Ticket.tsx`) | Spec 132, "once lead's reply posts, ...", desktop and phone: 2 failed, 8 passed (`fold/mut-refetch.txt`) |
| The foot room removed (`Layout.module.css`'s `.main` padding-bottom 0; the Approve page has none of its own) | Spec 125, "a page tall enough to scroll keeps room …", at 390: 1 failed, 1 passed (`fold/mut-footroom-2.txt`). It survives at 1280, where the ticket's own room clears the button. Before the test, it survived specs 125, 56 and p33, 10 of 10 (`fold/mut-footroom.txt`) |

The ResizeObserver's red run is spec 130 on lane/baton-final, and the Vitest's is the hook reading for everyone, above.

### Checks

At e08eb4e7's source, each gated on the machine's load (`waitload.sh 16`).
- The web typecheck: clean. Vitest `--maxWorkers=2`: 111 files, 990 tests passed. `npm run build`: clean. guard-check: 163 cases as expected.
- Playwright 124 to 133, p01-ask-question, p33-approve-next, 42-approve-request, 43-approve-phishing and 56-approve-pages, desktop and phone, `--workers=2`, against lane/baton-fold rebuilt at 09dbba0a (the UI is unchanged since): 92 declared, 88 passed, 4 skipped (spec 42's captures, which run only with `BATON_SCREENS`), none failed (`fold/chk-pw.txt`).
- At 6f128250's source, before R268: the same checks, Vitest 111 files and 990 tests, Playwright 91 declared, 87 passed, 4 skipped.

### Captures

In lane/shots/fold/, the owner's view as lead in the made-up Project A, Slate light, each read; INDEX.md's fold section says what each shows. The ticket after lead's reply posted, at 1280 and 390, on lane/baton-fold: the three actions gone, the question still answered by impl-2, the count 1 to 0, and the reply still an Answer (before R268). After R268, on lane/baton-fold rebuilt at 09dbba0a, lead's Reply from You asked on Needs me: the composer it opens on the ticket, at 1280 and 390 (a Note holding "@impl-2 "); and the note posted under impl-2's answer, at 1280 and 390 ("@impl-2 thanks. …", the mention drawn as impl-2's chip, the three actions gone, the count 1 to 0; `fold/capture2.txt`). The Approve page's foot at 390 on lane/baton-final, the disclosure closed and open: nothing under the button; no after picture, as nothing changed.

**Open.** None for the fold. Seen in the pictures, for the coordinator: the reply's dialog is titled "Add an entry to PA-7", not naming whom it replies to; after the post the focus goes to the ticket's own composer.

## Fold check

At 41353f36 (the fold's head), then the two commits below; each run gated on the machine's load (`waitload.sh 16`).

**Verdict: fold confirmed.** The check's item 1 (the quick-action button above a modal's backdrop) is not a fault; item 2 is applied, and so is a test that kills the check's mutant.

- **Reconciled.** The fold's checks: the typecheck clean; Vitest 111 files, 990 tests; the build clean; guard-check 163 cases; Playwright 92 declared, 88 passed and 4 skipped (spec 42's captures), the per-spec counts summing to 92. The R268 red run (`fold/red-r268.txt`, 6 failed on fold/baton-pre-r268) and the Reply mutant's run (`fold/mut-reply.txt`) are separate runs, differing from line 41 (the servers' start times). The foot-room log holds three runs: green, the mutant's red at 390, green.
- **Round 1's should and nits.** The ticket reads You asked again when either composer posts (`Ticket.tsx`'s two `askedHere.reload()`), and spec 132's posting test reads the three actions gone. The ResizeObserver, `pageFrame` and the `AskedHere` Vitest are in.
- **R268.** Reply opens a Note holding "@<answerer> ", the cursor after it. `support/reply.ts`'s `postsReply` checks the four claims: the answerer's `addressed_to=me` read wakes with why "a mention"; the posted entry is a note, "@impl-2 …"; the question stays answered, its resolution impl-2's answer; You asked's count drops by one. Specs 132 and 133 pass on lane/baton-final2, desktop and phone.

### Mutant

| Mutant | Killed by |
|---|---|
| `?reply`'s note branch fires for any answered question, not only the viewer's own (`Ticket.tsx`, the `e.created?.by?.handle === meHandle` check dropped), built as foldcheck/baton-mut-author | It survived specs 128, 132 and 133, 22 of 22 (`foldcheck/mut-author.txt`): each opens `?reply` on an open question or on lead's own. Killed by spec 133's new test, "?reply on impl-2's question to lead, answered already, still opens an answer to it, never a note", desktop and phone: the mutant opened a note holding "@lead " (`foldcheck/mut-author-killer.txt`); green on lane/baton-fold (`foldcheck/green-killer-fold.txt`). Applied at f8acc969. Grade: keep. |

Restored; `git show HEAD:web/src/pages/Ticket.tsx | cmp - web/src/pages/Ticket.tsx` equal.

### Items

1. **The quick-action button above a modal's backdrop: not a fault.** The dialogs are native `<dialog>` elements opened with `showModal()` (`web/src/ui/Dialog.tsx:113`), so a dialog and its backdrop draw in the top layer, above any z-index. A probe on lane/baton-fold with the composer, Ask and Move open (`foldcheck/probe-quick-under-modal.txt`): at the button's centre `elementFromPoint` returns the dialog (its backdrop) in Chromium and WebKit at 1280, and the dialog's own button on a phone, where the dialog fills the window; never the quick button. In the fold's picture and the probe's, the button's fill is (55, 63, 110), the same as the page's dimmed Move button, where the dialog's undimmed primary is (76, 89, 164): it is dimmed with the page, and reads bright only as a dark, saturated circle. No change, so no test is red without one.
2. **The reply dialog's title names whom it replies to.** `ComposerStart.replyTo`, which `replyStart` sets, titles the dialog "Reply to impl-2 on PA-7"; opened any other way, it keeps its own title. Tests: `support/reply.ts`'s `opensAsNote` reads the title (specs 132 and 133): red on lane/baton-fold, desktop and phone, 6 failed on "Add an entry to PA-7" (`foldcheck/red-pw-title.txt`). Vitest `ComposerTitle.test.tsx`: Reply's start reads "Reply to impl-2 on PA-7"; Reply with no answerer, a hand-off and a note read "Add an entry to PA-7", and an answer "Reply to the question"; red without the source change (`foldcheck/red-vitest-title.txt`). Grades: the title check in `opensAsNote`, keep; `ComposerTitle.test.tsx`, keep (no spec opens the hand-off composer, so it alone covers the other ways). Applied at ff27b984.

### Checks

At f8acc969, with lane/baton-final2 built from it (`npm run build`, then `go build`).
- The web typecheck: clean. Vitest `--maxWorkers=2`: 112 files, 991 tests passed. `npm run build`: clean. guard-check: 163 cases as expected.
- Playwright 124 to 133, p01-ask-question, p33-approve-next, 42-approve-request, 43-approve-phishing and 56-approve-pages, desktop and phone, `--workers=2`, on lane/baton-final2: 94 declared, 90 passed, 4 skipped (spec 42's captures), none failed (`foldcheck/chk-pw.txt`).

### Captures

lane/shots/foldcheck/reply-composer-from-you-asked-{1280,390}-slate-light.png, on lane/baton-final2, each read: the composer titled "Reply to impl-2 on PA-7" (PA-8 at 390), a Note holding "@impl-2 "; at 1280 the quick-action button dimmed under the scrim. INDEX.md's fold check section says what each shows.

### Commits

| Commit | What |
|---|---|
| ff27b984 | Fold check, item 2: the reply dialog's title names whom it replies to |
| f8acc969 | Fold check: `?reply` on a question the viewer did not ask still opens an answer (the mutant's killer) |
| (the next) | Fold check: the record |
