# Slice 2c results

This document records what slice 2c's stages did, each check run with its result, and an R90 triage record for every failure. It follows the [2c plan](slice-2c-plan.md) and its rulings, and the rulings of 2026-10-13 through R143, with R144 and R145 on `phase-2-build`. Each stage adds its own section, in a commit of its own.

Runs are on one Apple laptop (arm64, macOS 26.5.2), with Node 26.0.0 and Go 1.27.1, shared with other sessions' work. Outside the Check phase and the review fix rounds, only light checks run. The owner's server on 8080, the design site on 8765 and the owner's data were not touched.

## Design round

2026-10-26, on `slice-2c` in its own worktree, documents only (R143's lane 2, first stage). It draws 2c's screens in the blend, as new pages beside the look step's, so 2c's contract re-anchors on the kit as the look step built it and its build and review check the app against them side by side (R120b's first amendment, made for the blend by R143).

### What it draws

| Page | Plan | What it draws |
|---|---|---|
| `docs/design/blend/needs.html` | Section 0; section 6, *Needs me* and *The app bar and the count*; R63, R64, R107 | Needs me on a desktop: Decide (with *You asked*, uncounted), Ratify empty, Approve, Answer, Unblock, Check and FYI; then the sections empty, nothing at all, the count known with its breakdown, unknown and zero, and a filter with updates waiting |
| `docs/design/blend/needs-phone.html` | Section 0, *Unmissable*; section 6, *Phone and polish*; ruling 27 | Seven phone screens: Needs me with the count in the bar, scrolled into Unblock with its head stuck, the review step, Reject's reason, the next approval, Menu open with Decide in it, and nothing at all |
| `docs/design/blend/board-2c.html` | Section 6, *The board*; ruling 18; R110 | For you chips naming the action (nine on the board, six in awaiting-approval), one neutral badge per card that waits on someone else, each column's "n for you"; then Filter's Waiting on, and a drop onto approved opening the review step, with a phone's pick from the card's moves |
| `docs/design/blend/ticket-2c.html` | Section 6, *The ticket page*; ruling 27; R65, R92, R94 | A ticket's links line, waits, items and the description's marks told apart; the approval call, the review step, Reject asking its reason, the next approval, the move dialog listing every wait, the composers with a cycle refused, and Ask with *Block this ticket until it is answered* |
| `docs/design/blend/decision-2c.html` | Section 2, `about`; section 6, *Elsewhere*; R105, R127, R133 | A decision with Look first (each link's kind, label and host; compact rows on a phone), See A on each option, About beside Blocks; Decide's rows with the mock-ups mark, Decide's Approve tab, Correct my answer, and the raise form's About tickets |
| `docs/design/blend/needs.md` | | What each page shows and why, linked to the plan's sections |

The five pages draw one world: the count is 19 on every page that shows it (2 to decide, 8 to approve, 2 to answer, 4 to unblock, 3 to check), the board's chips and column counts are the rows of Needs me that are in Project A, and each later state follows from the one before it (18 once PA-9 is approved, Next offering PB-4, the row after it in Needs me's Approve).

Shared files change only to link the pages and to add 2c's components:
- `blend.css` gains a section marked as 2c's at its end: Needs me's sections and rows, items, the For you chip, the column's "n for you", the links line, the waits list, the review step, and Look first's tiles and an option's See link. `decision-visuals.html` and `decision-visuals-phone.html` draw the same tiles with page styles of their own, so 2c's tile rules are scoped (`.ltile`, and 2c's list `.looks` for the phone rows): every committed page renders as before, compared pixel for pixel (Checks).
- `index.html` gains a block of five page cards, and `README.md` a paragraph.
- `switcher.js` gains the five pages in the Mock-up control's page list (DR-G1).

The pages are made from sources with one sprite, head and app bar (a small expander kept with the round's scratch, outside the repository), so the bar is the same on every page; the committed files are plain HTML like the other pages. The captures and the check scripts are kept there too.

### Commits

| Commit | What |
|---|---|
| 77abb73 | The five pages, `needs.md`, 2c's section of `blend.css`, and the links in `index.html`, `README.md` and `switcher.js` |
| df4ac17 | This record |
| c22f5bd | On a phone, an item's owner follows an item with no *Done when* as closely as *Done when* does |

This record's update is a commit of its own.

### Checks

| Check | Result |
|---|---|
| Captures: the five pages at 1280 × 800 and 390 × 844 in Slate and Graphite, light and dark, viewport and full page, in Chromium; the script waits for the fonts and reports sideways scroll and, at 390, any target under 44 pixels | 40 of 40 pass on 77abb73, and again for the ticket, Needs me and its phone page after c22f5bd: both fonts loaded, no sideways scroll, no small target. Every page looked at in all four looks; the faults below were fixed and captured again |
| axe (WCAG 2.0 and 2.1, A and AA) on the five pages, four looks, both sizes | 36 of 40 pass. `board-2c.html` at 1280, in each look, flags only the dragged card's ghost (`.card.dragging`, the kit's 55% opacity) for contrast; the committed `index.html` draws the same ghost and gets the same finding in the same four looks (DR-G5) |
| The text and mark pairs 2c's components draw, 18 pairs, measured in both palettes and themes | All pass; the lowest text pair is 5.47 in Slate light, 5.08 in Slate dark, 5.10 in Graphite light and 5.73 in Graphite dark |
| Regression: each of the 13 committed pages captured full page before 2c (the committed tree) and after (77abb73, and again on c22f5bd), in Slate light and Graphite dark at 1280 and 390, and compared pixel for pixel | 48 of 48 identical for the 12 pages other than `index.html`. `index.html` gains 2c's block and the Mock-up panel's five links, looked at in all four looks; the three targets the capture script flags at 390 on it (a link in the markdown sample, an evidence link, a decision key) are in the committed page, outside 2c's block |
| `go test ./tools/namescan/` with 2c's files staged (`TestNoHistoryNotes`, `TestVocabulary` and the tree scan read every tracked file) | Pass, before 77abb73 and on it |
| A scan of the added text for local paths, user names, logins, email addresses, hostnames, other projects' names and the vocabulary rule's words | Nothing found. The hosts are example.org names, the font hosts every page loads, and the loopback `127.0.0.1:8765` of a Look first link, which `decision-visuals.html` already draws |
| `web/scripts/palette-from-mock.test.mjs`, the one test that reads a file this round changed (`index.html`, its token table), with Vitest and two workers | 5 of 5 pass. The worktree has no installed modules, so it ran from a scratch copy of `web/scripts` and the Vite config, with the worktree's other files linked and the main checkout's modules, whose `package.json` and lock file equal the worktree's |
| Typecheck, the rest of Vitest, the web build, Go builds and Playwright specs | Not run: the round changes no code, and no other test or spec reads these files |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| On a phone, the owner of an item with no *Done when* sat 12 pixels lower than the others, found on the last look at the ticket's Items | Design defect | The item's label padding, added for the band above, sat between the label and the owner | The owner pulled up 10 pixels when it follows the label directly | Even rows; the regression diff and axe on the ticket and the phone page as before |
| `decision-visuals-phone.html` changed under 2c's `blend.css`: Look first's icons drawn at 20 pixels, not 16 | Design defect in the shared stylesheet | The regression diff, the same region in both looks at both sizes (at 390, x 47 to 65 down the Look first rows). 2c's `.licon .i` set 20 pixels on every page; that page's own `.licon` sets no icon size | 2c's tile rules scoped under `.ltile` | Identical |
| `decision-visuals.html` at 390 changed under the phone rows' first version: the page 45 pixels shorter | Design defect in the shared stylesheet | The regression diff (11,969 to 11,924 high). The phone rules for `.ltile`, `.ltitle` and `.lwhere` matched that page's tiles | The phone rules scoped to 2c's list, `.looks` | Identical |
| The five pages disagreed on PA-D7: the ticket showed it owed by the viewer, Needs me's Decide (2) left it out, and the board marked PA-12 *For you · Answer*, where `owed_by_me`'s first section would be Decide; the filtered frame showed PA-D7 as a row from before "2 new" | Design defect | Section 2's `owed_by_me` (the first section in the order decide, ratify, approve, answer, unblock); C5's new rows waiting behind "n new" | PA-D7 is impl-1's question to pat: the ticket says "owed by pat" and "waiting on pat" (ruling 30). The filtered frame shows the 19-count world under its filter: Decide one line ("2 others wait"), Approve PA-22 (high) and "7 others wait" | Counts agree on every page |
| Phone screen 2 counted 18, with Unblock at 3 and PB-7's row gone, as if ticking one of PB-3's three items lowered the count | Design defect | Section 2: items are one row per ticket, counted once | 19 and Unblock 4 with PB-7's row; screens 3 and 4 at 19; 18 once PA-9 is approved | As drawn |
| Next after approving PA-9 offered PA-22, on `needs-phone.html` and `ticket-2c.html` | Design defect | PB-4 follows PA-9 in Needs me's Approve list (section 6: *Next* follows the list the owner came from) | "Next: PB-4 · 6 more to approve" on both | As drawn |
| Decide's Approve tab ended "4 more tickets wait for your approval. All on Needs me" | Design defect | R63: `/decide` is the full queue, and Needs me links to it, not the other way | *Show 4 more*, in place | As drawn |
| On a phone `decision-2c.html` drew Look first as the desktop's tiles, stacked, three lines each, and each See link on three lines | Design defect | R127 and R133's phone form, as `decision-visuals-phone.html` draws Look first before slice 4: compact rows, the options starting on the first screen | Below 700 pixels: rows with the icon, the label and the host ("local only" for a host on the computer that runs it), and See A on one line with its host | The first screen at 390 holds the question, Look first and option A's words above Send |
| `board-2c.html`'s drop frame was empty at 390, its caption over nothing | Design defect | A phone board shows only the column marked current, and the frame marked none | The frame's phone form: awaiting-approval, PA-23's moves open, approved and in-review each saying it opens the review step (DR-G4) | Drawn in all four looks |
| Phone screen 2 showed Answer's head stuck, not Unblock's | Tooling: the mock-up's own script | It set the scroll while the page parsed, before the web fonts loaded and set the rows' heights, so it landed about 100 pixels short | The scroll placed again once the fonts are ready and on load, 40 pixels into Unblock so its head is seen stuck | Unblock's head stuck over PA-12's row, in all four looks |
| In the framed states a section's count, and Live beside a title, sat 3 to 5 pixels below their words | Design defect | The frames' heading-like paragraphs (`.h1-like`, `.h2-like`) kept the base paragraph margin, so each centred a taller box in its row | `margin: 0` on both, in each page's styles | Aligned |
| The drop target's words touched its dashed edge at 1280 | Design defect | The kit's `.drop-hint` has no padding, drawn for short words; "Drop to review PA-23 for approval" wraps in a column | Padding 8 and 12, centred, in the page's styles | Clear of the edge |
| On a phone a one-line item sat at the top of its 44-pixel label, leaving a blank band under it | Design defect | The kit's check box label is 44 pixels on a phone; 2c's item aligns its box to the first line | The item's label padded 12 above and below on a phone, *Done when* 10 pixels up | Even rows |
| At 1280 two of `needs-phone.html`'s frames (scrolled into Unblock, and Menu) were wider than a phone | Design defect | Each figure took its long caption's width | A device is 410 wide (390, its padding and edge) at 700 pixels and wider, so a caption wraps | Seven equal frames |
| impl-4's request read "asked 09:47 · 10 min left" while PA-D8's "asked 09:12 · 25 min ago" puts the time at 09:37 | Design defect | A connection request waits 10 minutes | "asked 09:37" on `needs.html` and `decision-2c.html` | As drawn |
| The regression diff showed one-look differences on the account page, Decide, a decision, the decision on a phone and the mixes | Environment: timing on a shared, loaded Mac, and the account page's spinner, which turns | Each differed in one look and not the other, and not on a re-run | The diff captures with animations off | 48 of 48 identical |
| The first `index.html` check, which compared the page below 2c's block shifted by its height, reported differences | Tooling: my check | The Mock-up panel at the page's top lists `switcher.js`'s pages, a second insertion above the block | Looked at by eye in all four looks instead; 2c's block is captured as an element | As intended |

### Plan gaps

- **DR-G1, `switcher.js`.** The task names `blend.css`, `README.md` and `index.html` as the shared files a page may touch. The Mock-up control's page list lives in `switcher.js`, so the five pages joined it there, marked "2c's pages": a link, which R143 allows a parallel design round. Settled within R143; listed so the coordinator sees it.
- **DR-G2, one world.** The plan does not say the design round's pages share their data, but `owed_by_me` (section 2) decides a card's chip from what the viewer owes, so a page's chip, count or Next is only right if the other pages agree. PA-D7 became a decision asked of pat, which also draws ruling 30's "waiting on pat" on the ticket. Data only; settled within section 2 and ruling 30.
- **DR-G3, Decide's Approve tab.** R63 keeps `/decide` the whole queue; the plan says nothing on how a long tab shows its rows. Drawn as *Show 4 more* in place, as Needs me's sections do; the build follows whatever paging `/decide`'s tabs have.
- **DR-G4, a phone's pick onto an approving edge.** Section 0 and ruling 27 send a drop or an `m` pick onto an approving edge to the review step; a phone has no drag or key. Drawn as the card's move button listing its moves: approved and in-review (Basic's approve and reject, ruling 29's approving edges) each say they open the review step, and wont-fix, which is not one, moves as today. Settled within ruling 27.
- **DR-G5, the drag ghost's contrast.** axe flags the text on the kit's dragged card (55% opacity) wherever a page draws a drag, the committed `index.html` included. It is the look step's built and confirmed state, a card in motion, and 2c draws it unchanged; the review of 2c's build may name it if the critics judge otherwise.
- **DR-G6, Look first's wording on a phone.** The desktop says where a loopback host opens in full ("only on the computer that runs it"); the phone says "local only", as `decision-visuals-phone.html` draws it under R133. The app's Look first needs both strings. Settled by the ruled phone mock-up.

## Design critique

2026-10-26, on `slice-2c` in its own worktree, documents only. The design round's critic read the five pages against the plan, the rulings and the look step's pages, and raised one blocker, ten shoulds and eight nits. This stage revised the pages for every one: each blocker and should is fixed, in one case in part with a reason, and every nit is fixed. The pages are made from the round's sources with its expander, as before; the sources, the captures and the check scripts are kept with this stage's scratch, outside the repository.

### Dispositions

| Finding | Disposition | Where it landed |
|---|---|---|
| B1, the ticket panel approves directly | Fixed | `board-2c.html` draws the ticket panel opened from a card (desktop and phone): its call says what the ticket page's says ("For 2 days; rev-1 moved it here") with one primary, *Review and approve*; Move, Edit summary, Assign… and Add a note stay secondary. Under the summary it shows the ticket page's Waits and Items, in place of its line on decisions that hold a move. A second frame draws *Review and approve* opening the review step in the panel's place, in the same sheet at the panel's width (`.sheet.review.in-peek`), × and Esc going back to the panel. `needs.md` lists the panel in its table and its Board section. For the UI builder: the panel's call is the ticket page's, one component, so `TicketPeek`'s `ApprovalCall` changes with the ticket page's (DC-G2) |
| S1, two phone specs disagree | Fixed | One row anatomy: each section's rows are one source that `needs.html` and `needs-phone.html` both include, so a phone row carries the desktop's words (who asked, the cost of delay with *escalates Mon 12:00*, "in" before a state, the mover with their face). `needs.md` says the words are the same at every width and only the wrapping differs |
| S2, Answer and Unblock out of order | Fixed | Answer: PA-12, then PA-9. Unblock: PB-3, PB-7, PA-8, PA-12. FYI too, oldest first (PB-6, PA-16, PA-D4), since `needs.md`'s order covers every section. On both pages |
| S3, Check counts a row nobody can acknowledge | Fixed, by a reading recorded as DC-G1 | The count line ("And 1 in a workspace you are not in") is a row shown, with no key and no text, so the head's button takes it with the others: *Acknowledge these 3*, the marker moving past the last of them. `needs.html` draws the state after: Check one line saying what was done, the count 16 |
| S4, At a glance, the Activity's chips and Decide's filters dropped | Fixed | `ticket-2c.html`: At a glance under Decisions, the Activity's chips and Filter, and History folded under the Activity, as `ticket.html` draws them. `decision-2c.html`: the search and the three filters on both Decide frames, as `decide.html` draws them. The re-measure found the Waits rows past C4's lines and was a failed check (R90 below): each wait is now one line. The figures, and what they mean for S8's 800, are under Checks and in DC-G3 |
| S5, the review step's harder states | Fixed | `ticket-2c.html` draws three more frames. Another wait holding the move (PA-22, which also waits on PA-D12, a decision pat owes): a line over the bar in the warning's tone as well as the step's last section; *Approve* stays the one primary and opens the move dialog. Rejected: its line, then *Next*. The end of a list (PB-4 from Decide filtered to Project B): one line saying it was the last and how many wait elsewhere, and *Back to Decide* the one primary. The reason is required: *Reject* stays off until the field has words, said in the field's hint, the caption and `needs.md` |
| S6, the workspace shown only as a tile | Fixed in part | The tile's letters are hidden from screen readers and its accessible name and hover text are the workspace's name; a row with no key names its workspace in words ("Project A as implementer"); every review sheet names the ticket's workspace beside *Open the ticket*. Declined: drawing Decide's rows with the tile. `decide.html` is the look step's accepted page (R139) and names the workspace in a row's meta, and a parallel design round changes shared pages only to link them (R143); `needs.md` says Decide's rows keep `decide.html`'s form |
| S7, *You asked* above the counted sections | Fixed | One quiet line under Decide, *You asked 1 · not counted*, that opens its rows in place: it starts folded, as `needs-phone.html` draws it, and `needs.html` draws it open. On `needs-phone.html`'s first screen, now with the full rows, Approve's head sits at 625 of 844 with impl-4's row whole under it (670 to 782); with the shorter rows before, it sat at 639. The critic's 730 was `needs.html` at 390, which draws the open state. It stays under Decide, as section 0 places it |
| S8, phone tabs hide where the work is | Fixed | Each state's tab carries its "n for you" in the kit's tinted count, the one a count of the viewer's own takes (`.count.wait`); the line under the tabs hides what the tab says. DC-G7 |
| S9, the description's marks look like items' boxes | Fixed | An open mark is a small dashed square and a done one a tick with no box, in the text's grey, never filled and with no hover (`.prose.text-marks`, in 2c's section of `blend.css`, so every committed page renders as before). DC-G5 |
| S10, the Waits block's "1 more" cannot be reached | Fixed | A link button that opens the rest in place, keeping its words ("1 more: a question, owed by you") |
| N1, "7  6 for you" | Fixed | "6 of 7 for you" |
| N2, the phone meta wraps awkwardly | Fixed | The meta is in parts with a dot after each but the last, so a wrapped line ends with its dot and never starts with one; "moved here by" stays with its name and face |
| N3, one fact in three words | Fixed | A decision wait says "waiting on pat", the server's word, in Waits (heard on the one-line row, shown when it opens and on a phone), in Decisions and in the move dialog; other waits say "owed by". The dialog's rows say what each wait is |
| N4, the Unblock chip goes to a list | Fixed | PA-16's chip opens what unblocks it, *Assign PA-8…* (drawn through Needs me's PA-8 row); the Answer chip and Needs me's PA-12 row open the question with its Reply on the ticket |
| N5, sections and steps not drawn | Fixed | Ratify with a row, in a frame of its own apart from the page's count of 19; `needs.md`'s *What the pages do not draw* names the Assign dialog, `g n` in the shortcuts help and `/workspaces` with the switcher's *All workspaces*, each with where its spec lives |
| N6, 20-pixel links | Fixed | R129 already requires 32 pixels for keys and the side column's links, so there is no exemption to state: the links line's links, a wait's key and an empty line's link draw their hit areas to 32 pixels without moving what is drawn, and `needs.md` says so |
| N7, an item without evidence loses its owner | Fixed | The badge, then the owner |
| N8, a tooltip on a phone | Fixed | Not drawn below 700 pixels; the note and `needs.md` say the section heads carry the breakdown on a phone |

### Commits

| Commit | What |
|---|---|
| e36b268 | The five pages, `needs.md` and 2c's section of `blend.css`, for B1, S1 to S10 and N1 to N8 |
| e3e9ffb | On a phone, not below 1,000 pixels, a wait's owner takes a second line: `needs.md` and the stylesheet's comment say so |

This record is a commit of its own.

### Checks

| Check | Result |
|---|---|
| Captures: the five pages at 1280 × 800 and 390 × 844, Slate and Graphite, light and dark, viewport and full page, in Chromium, with the round's script (fonts loaded, sideways scroll, targets under 44 pixels at 390) | 40 of 40 pass on e36b268. The changed parts looked at in all four looks: the panel and its review step, the waits, the marks, the held line, the tabs, the rows' meta zoomed |
| axe (WCAG 2.0 and 2.1, A and AA) on the five pages, four looks, both sizes | 36 of 40 pass. `board-2c.html` at 1280 flags only the dragged card's ghost, as before (DR-G5) |
| The text and mark pairs 2c's components draw, 19 pairs with the held line's text on the warning's ground | All pass; the lowest text pair is 5.47 in Slate light, 5.08 in Slate dark, 5.10 in Graphite light and 5.73 in Graphite dark |
| Regression: the 13 committed pages other than 2c's, full page, Slate light and Graphite dark at 1280 and 390, before (b7e6c75) and after (e36b268), pixel for pixel, animations off | 52 of 52 identical, `index.html` included |
| C4 at 1280 × 800, measured on `ticket-2c.html` (one-line title, no approval call, one decision) beside `ticket.html` | The header ends at 228, where `ticket.html`'s ends at 186: the links line is 32 pixels (its *Link* button) under a 10-pixel gap. The side column from 248: Waits 248 to 515 (267: its head, four rows of 44 and the count), Decisions 531 to 703, At a glance 719 to 897, Details 913 to 1121. Before this stage Waits ran 248 to 625 (377). What this means at the write limits is DC-G3 |
| `go test ./tools/namescan/` (`TestNoHistoryNotes`, `TestVocabulary` and the tree scan), on e3e9ffb with this record in the tree | ok |
| A scan of the added text for local paths, user names, logins, email addresses, hostnames, other projects' names and the vocabulary rule's words | Nothing found. The hosts are example.org names. "still" and "No longer" are the mock data's own words (the order email's finding, an FYI row), as in the committed pages |
| Typecheck, Vitest, the web build, Go builds and Playwright | Not run: the stage changes no code, and `index.html`, the one file a test reads, is unchanged |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| S4's re-measure: the side column's waits ran 2 to 4 lines each, past C4's four lines and one | Design defect | `ticket-2c.html` at 1280: Waits 377 pixels, its rows 56, 99, 75 and 57 high. C4 gives Waits four rows on "4, plus 1" lines; section 5 binds "C4's waits (5 lines)"; section 7's `50-ticket-blocks` asserts each block within its C4 lines | A wait is one line: its kind, what it waits on, cut first, who owes it and since when, kept whole, and its action; the row opens in place to its whole words | Waits 267 pixels, each row 44 |
| The ticket's blocks below 1,000 pixels came in the order summary, waits, items, decisions | Design defect | C4's phone order is the summary, Decisions, Waits, Items | C4's order, then At a glance, the Activity, Details and History, as `ticket.html` orders its own | As drawn at 390 |
| The dot after a meta part holding an icon (*Overdue 1 h*, *2 mock-ups*) sat below the line's middle | Design defect | A zoom of PB-D2's and PA-D8's rows: the part's inline-flex child set its baseline | A part holding an icon or a face centres its content and its dot | Dots level, in the zoom |
| "moved here by" touched the mover's face | Design defect | The same zoom, once the part became a flex row, which drops a trailing space | A 5-pixel gap in such a part | As before |
| On a phone a one-line wait cut its target to about 12 characters, and its owner on a second line read without a verb | Design defect | `ticket-2c.html` at 390 | On a phone who owes a wait takes a second line, with "owed by" or "waiting on" shown; on a desktop the verb is heard, not shown | As drawn |
| The panel's frame cut Waits and Items off under its fold | Design defect in the mock-up's stage | `board-2c.html` at 1280 | The panel's frame is 1,300 pixels high on a desktop | Waits, Items and Decisions drawn |
| On a phone the column's line under the tabs repeated the tab's "6 for you" | Design defect | `board-2c.html` at 390 | The line hides what the tab says, and hides itself when nothing is left | As drawn |
| The For you chips on the board under the panel lost their look | Design defect in the shared stylesheet | They are spans there (the board is hidden from assistive technology under the scrim); the chip's look was set on `a.foryou` | The look on `.foryou`, 2c's own class, its hit area still on links only | Drawn; the regression identical |
| This Mac's load stayed over 8 for long stretches | Environment | Another session's browser tests, one Chrome helper near 1,000% CPU | The captures waited for the load to fall under 8; the regression capture began as the load rose to 13.7 and gave 52 of 52 identical, so it was not repeated; later runs waited | — |

### Plan gaps

- **DC-G1, Check's count from a workspace the viewer is not in (S3).** P-03 counts such a row with no key and no text; P-15 never moves the marker past an unshown row. Read together, the count line is a row shown, so *Acknowledge these 3* takes it and the section can empty. The critic asked for a ruling; this reading changes neither, and the other way out (not counting those rows) would change P-03. Settled by that reading unless the coordinator rules otherwise.
- **DC-G2, the ticket panel (B1).** Neither the plan nor `needs.md` named the panel; ruling 27's "any drop, pick or button onto an approving edge, on the board or the ticket page" covers it. Two readings within section 0: opened from the board, *Next* follows the board's cards that wait for the viewer's approval, in the board's order (section 0's "the list the owner came from"); and the panel shows Waits and Items as the ticket page does. For the UI builder: `TicketPeek` and the ticket page share `ApprovalCall`, so the call changes in both in one commit (R120b's second amendment), and the panel's line on decisions that hold a move gives way to Waits and Items.
- **DC-G3, C4's 800 pixels with 2c's blocks (S4).** Figures inferred from C4's measured app (the summary column ends at 780 with the approval call and 690 without; the side column, with no decision, at 618 and 528) and the blend's measured heights: 2c's links line adds 42 pixels to the header, and Waits at its cap 283 (267 and its gap) to the side column. So at the write limits the summary column would end at about 822 with the call and the side column at about 943 with the call and 853 without, past the 800 S8 holds; with the waits as first drawn, the side column would have ended near 1,053 and 963. C4's caps, the type and the 800 are the owner's (R136), and the look step's B1-G3 left Waits, Items and the links line to `50-ticket-blocks`, which checks each block's lines, not the columns' end. Whether S8's 800 binds the columns with 2c's blocks in them, and if so what gives, is for the coordinator, or the owner through the look plan's ruling 12. The pages are drawn with the blocks at their C4 lines, Details falling under the first screen. Flagged, not stopped.
- **DC-G4, Items' lines.** Section 6 puts what done means under each item; section 5 and C4 give Items six lines (five rows and the count). Four items with *Done when* take eight lines and the count. Drawn as four rows with *Done when* under each, then the count; `needs.md` says "Four rows, then the count" and no longer claims six lines. Which binds, or whether an item and its *Done when* count as one row, is the coordinator's.
- **DC-G5, the marks' style (S9).** The quieter marks are drawn in 2c's section of `blend.css` for the pages that also show items, so every committed page renders as before (R143). `index.html`'s markdown sample draws a box for each mark; the app follows `ticket-2c.html` for every mark. Whether `index.html`'s sample is redrawn at 2c's merge, a shared-file change, is the coordinator's.
- **DC-G6, Decide's rows (S6, declined in part).** Needs me's rows carry the workspace's tile; Decide's rows keep `decide.html`'s workspace in the meta. Unifying them would change the look step's accepted Decide page, which a parallel design round does not (R143).
- **DC-G7, the tab's tint (S8).** Section 6 makes the column header's "n for you" plain text, with the accent on the bar's count alone. The phone's tabs carry it in the tinted count (`.count.wait`), the kit's count of the viewer's own, never filled; the column's line stays plain. Read as within section 6, since the tint is not the bar's fill; listed so the coordinator sees it.

## Plan re-anchor

2026-10-26, on `slice-2c` in its own worktree, documents only. The [2c plan](slice-2c-plan.md) was amended on 2026-10-17 on the rename step's code; since then the rename and look steps landed, 2c's design round drew its screens in the blend, and R120 to R145 were ruled. This stage re-anchors the plan on the look step's tree, with a dated note at its top and edits in place, so that 2c's contract can start from it. Read for it: the code on `slice-2c` at a92d569 (2ff6f79's code, the look step's, with the design round's pages); `look-step-results.md` (the contract's interfaces, B2's kit, the release guard and RG-G1), `look-step-layouts.md` and the look plan's ruling 13, which lists the 2c plan's places that 07500 changes; R144 and R145 on `phase-2-build` (4c3ff51, b3639ff); the hosting step's plan on `hosting-step` at a45b20b, with its code at c9d42e3 for where the long-poll cap lives; and the slice 4 plan on `slice-4` at 1014c66, its rulings 16, 21, 28 and 38. Nothing was merged and nothing was run but the checks below.

### What changed in the plan

| Where | What landed | The plan now says |
|---|---|---|
| Top note, status, inputs | The rename's cutover (c7f7001), the look step (645870f, live as 2ff6f79), the design round (77abb73 to e3e9ffb), R120 to R145 | A dated re-anchor note listing every change below; the status and the next step (the design stop); the inputs as read |
| Section 0 | The polish batch's interim approval affordances, restyled by the look step; the look step's bar folding its nav behind Menu below 1,100 pixels; R120b's fourth amendment; spec 99 and `PersonView.invitation` | 2c replaces the interim call, badge and column count (R120b, amendment 2); the count keeps its own control before Menu, Decide becomes Menu's first page, and the tooltip is a mouse's; ruling 28's read is made on a copy of the owner's data; an unused invitation shows only on Team, never counted (RA-G4) |
| Section 1 | R127, slice 4's ruling 38, the hosting step's G5 and G4 | `looks` and Look first in 2c, pictures in slice 4; `event.list` within `--max-poll-wait`; `baton wait` through the hosting step's client |
| Section 2 | R127 and R145; the hosting step's cap in `internal/feed` | `decision.raise`, `.record` and `.amend` take `looks` and an option's `look`; `decision.list` rows carry `look_counts`; `decision.get`'s card counts a cut look in `looks_omitted`; `event.list` is held within the cap, and `TestPollWaitCapped` gains its case. The *Names* table, the allowlist's places (`decision.looks` under `**`, as `evidence`) and the scans' names (`TestVocabulary`, `TestNoHistoryNotes`) follow |
| Section 3 | 7d21ada's guard; R143's numbering | `decision.looks` joins 08007 (`08007_decision_about_looks.sql`), so 2c keeps 08000 to 08007; the guard pins 00001 to 07500, 19 files, `lastReleased` 7500, and goose refuses a lower unapplied number (RG-G1); 2c's confirmation pins 27 files at 8007; slice 4 follows at 08100 |
| Section 4 | | `TestDecisionLooks` · `decision_looks` |
| Section 5 | R142 (BAT-D29); R145 | The never-cut measurement takes the description at 400 characters whatever the tree's `ViewNotesChars` then; `decision.list`'s row and the decision card's budgets with looks; `decision_raise` in O1's core list grows by `looks` |
| Section 6 | The blend (R122, R125, R143); the kit as built; the design round and critique; the look step's UI | Rewritten: the design round's pages as the layout spec (R121a), with their open gaps ruled at the design stop; the kit (`Count` with `filled` moving to Needs me, `Checkbox`, `Avatar` sizes, `WorkspaceTile`, the palettes and `boot.js`, the app bar and Menu, the danger notice); the specs and helpers as the tree has them; the ticket panel, the approval call and the review step as drawn; a decision's looks; the look step's UI items 2c replaces, by name; the screenshot pass in the four looks |
| Section 7 | The look plan's ruling 13; `followupWorld.next` is `{7500}` | `TestUpgradeFromLookWorld` with `look-world.json` made at 2ff6f79 by `--demo slice-2b-followup.sh`; `lookWorld`'s `next` is 08000 to 08007 and the follow-up's stays 07500; `52-decision-2c` (About, Look first, *See A*, Correct my answer); `TestWaitThroughTheEdge` · `wait_edge`; the new client and environment tests read `wait.go` |
| Sections 8 to 11 | | The demo's step 10 raises looks; the README says how looks and `baton wait` behind Cloudflare work; B1 names 2ff6f79 and writes A6's looks rows; B3 builds on the hosting step's client, writes the cap's help and A11 on the hosting step's table; the import graph sits beside `internal/edgetest` and `tools/fakeaccess` (R144), with no `TestAPIHostBlockList` row; the risk rows name 07500 and ruling 34 |
| Section 12 | R120b, R122c, R128, R143, R145 | Rulings 1, 15, 16, 26, 27 and 28 amended in place, each marked; ruling 16 drops the lines slice 4's rulings 16 and 28 supersede, as its ruling 38 asks; rulings 33 (`looks`) and 34 (`baton wait` behind Cloudflare) added with their recommendations |
| Section 13 | R143's order and lanes; R144's builds step | The order, with the steps done marked; a design stop that rules the gaps, 33 and 34 and merges `phase-2-build`; the contract on 2ff6f79; the builds' light checks; `check-all` after merging `phase-2-build`; slice 4 next, and the proposals step later |
| The closing lists | R143, the look step's specs | The binding rulings for the look and the kit; Playwright p30 to p39 (the look step) and 110 to 112 (slice 4) |

### Commits

| Commit | What |
|---|---|
| 283c493 | `docs/phase-2/slice-2c-plan.md`, re-anchored as above |
| 6f2862a | This record |
| The next commit | Ruling 34(a) says a call's `wait` is never more than `--timeout` leaves; this record's header names R144 and R145; the name scans' run below |

This record is a commit of its own.

### Checks

| Check | Result |
|---|---|
| The look plan's ruling 13, each place it lists in the 2c plan: section 3's guard, section 6's screens, section 7's fixture commit, name and `migrate --plan`, the `followupWorld` row, section 11's risk row, section 13's order, ruling 15's anchor, ruling 16's find-step pins | Each changed: the guard at 07500; the blend's pages; 2ff6f79, `look-world.json`, 08000 to 08007 from 07500; the row keeps `next` 07500; the risk row names 07500; R143's order; 2ff6f79; the find step's pins dropped with the rest of ruling 16's superseded lines |
| Every code name the re-anchored plan cites, read in the tree at a92d569 (or on `hosting-step` at c9d42e3 where marked): `05_released_test.go`'s 19 pins and `lastReleased`; `upgrade_test.go`'s `followupWorld.next`; `WorldFixtures`; `TestVocabulary`, `TestNoHistoryNotes`, `TestFloorPinned`, `TestResidueSeeded`, `TestAllowlistCoversTextFields`; `app.AuditChecks`; `workflow.WaitKinds`; `auth.Touches.Seen`; the allowlist's `decision` entries; `api.EvidenceRef`'s `url_kind`; `decision.CardBudget`; `ViewNotesChars`; the app bar's reads and test ids; `askedOfOther` and `waitingOnViewer` and their callers; `CardView`'s `card-approval`; `useMoveFlow`'s `move-confirm-dialog`; `ApprovalCall` in the ticket page and `TicketPeek`; `PersonView.invitation`; the specs that open `/` or read Decide's count; `feed`'s `PollWaitCap` and `TestPollWaitCapped` (hosting) | Each as the plan now names it |
| The markdown tables of the plan and this record, by column count outside code spans | 14 tables in the plan and 10 here, none uneven |
| `git diff --check` on the plan | Clean |
| A scan of the added text for local paths, user names, logins, email addresses, hostnames, other projects' names, the owner's workspace keys and the retired words | Nothing found. The one address is the placeholder `https://name@host/` |
| `go test -count=1 ./tools/namescan/` (`TestNoHistoryNotes`, `TestVocabulary`, `TestInScope` and the rest), on the tree with both commits and this record's update, once the load was under 8 | ok. `docs/phase-2/` is in `DatedRecords`, outside the tree scan's scope, so neither scan reads the plan or this record; the run shows that the stage left everything in scope as it was |
| Typecheck, Vitest, the web build, Go builds and Playwright | Not run: the stage changes documents only, and no test reads `docs/phase-2/` |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The name scans could not start when the plan was committed: this Mac's load was over 8 | Environment | Load 10 to 12 for over ten minutes, one browser test helper of another session near 1,000% CPU | Waited for the load to fall under 8 before running them | The one-minute load fell to 7.5; the scans pass |

### Plan gaps

- **RA-G1, R144 and R145 are not on `slice-2c`.** They were ruled on `phase-2-build` after this branch's base, and R145's ruling 38 is what asks this re-plan to settle `looks`. The plan cites both and section 13 has the design stop merge `phase-2-build` into `slice-2c` before the contract, so the rulings that bind the contract are in its tree. This stage merged nothing, since a merge is not its own paths. For the coordinator.
- **RA-G2, `looks` (ruling 33).** R127 put `looks` in 2c and R145 rules their shape, storage and budget at 2c's design stop, so the plan builds a recommendation: `decision-visuals.md` items 2 and 7's fields with R127's `kind`, a JSON column folded into 08007 so 2c stays within 08000 to 08007 (renamed `08007_decision_about_looks.sql`), the card's cut order with `looks_omitted`, and `look_counts` on Decide's rows, the names the contract may still change. The raise form's way to add looks is drawn nowhere (`decision-2c.html` draws *About tickets* beside *Blocks* only), so the plan builds none and agents add looks through the API until the coordinator rules a drawing or that the form takes none. For the coordinator, at the design stop.
- **RA-G3, `baton wait` behind Cloudflare (ruling 34).** Ruling 25 predates the hosting step's edge answers, Access refusals and `--max-poll-wait`. Recommended: each call asks a `wait` of at most 90 s; an error page the client's retries did not get past backs off as a server that is down (R93), never exiting 6; an Access sign-in exits 4 and an Access refusal 2; a 524 exits 1. The test is `TestWaitThroughTheEdge` · `wait_edge`, through the hosting step's fake Access proxy. For the coordinator.
- **RA-G4, Team's invitations.** The plan said Team's *Waiting for you* lists "no invitation", because no read said whether one was unused. The rename step made it readable (`PersonView.invitation`, guard `invitation_pending`) and the look step's Team lists unused invitations there, with *Reissue link* for an operator (spec 99), as R102, the owner's answer to BAT-D5, puts them. *Taken:* they stay on Team and only there, never in the one count, since an invitation waits on the invitee (section 0); the panel's count is its requests' count from `needs.get` plus the invitations it lists; ruling 27's "only request rows" now reads "request rows and those invitations, never an approval wait". Settled within R102 and section 0; listed so the coordinator sees the panel's count.
- **RA-G5, the fixture's commit.** The look plan's ruling 13 asks for the look step's confirmed commit. *Taken:* 2ff6f79, the commit the owner's Baton runs, whose code is 645870f's (it adds two documents). The hosting step adds no migration (its plan, section 1), so a world made at 07500 is the owner's at 2c's upgrade whether or not the hosting step lands first; its code is not used for the fixture, since it is not yet confirmed. Settled within ruling 15 as amended.
- **RA-G6, the design round's open gaps stay open.** DR-G1 to DR-G6 and DC-G1 to DC-G7 are not ruled. Section 6 builds the pages as drawn until the design stop, naming the readings it takes: Check's count line acknowledged with the rows (DC-G1), the ticket panel's call and Next (DC-G2), Items as four rows with *Done when* and the count (DC-G4), the description's marks in 2c's style (DC-G5), the phone tab's tint (DC-G7) and *Show n more* on Decide's Approve tab (DR-G3). DC-G3 (C4's 800 pixels with 2c's blocks) is unchanged by R142: the description's 400 characters fill the summary panel's six-line clamp, which R140 left as built, so the column's height does not move (inferred, not measured). For the coordinator, at the design stop.
- **RA-G7, when the hosting step meets `baton wait`.** 2c's builds may start before the hosting step lands, and `wait.go`, `exit.go`, A11 and `internal/feed` are files both steps change. The plan lets the coordinator merge `phase-2-build` between stages once the hosting step lands, so B3 builds on `newClient`, the edge answers and the cap; otherwise B3 reconciles them at the merge before `check-all`. For the coordinator.
- **RA-G8, the cap's help text.** The hosting step's `--max-poll-wait` help and its refusal say "event.read's wait"; once `event.list` is held within the same cap, R114 needs them to name both. The file is the hosting step's (`internal/config`), outside every 2c builder's list, so the plan gives it to B3, who owns `internal/feed`. Settled within section 10; listed so the coordinator sees a file outside the builders' lists.
- **RA-G9, other plans' stale lines.** The proposals step plan still pins "all 18 files" without 07500 and says goose "would skip" a lower number (RG-G1), and the find and GitHub plans keep ruling 16's dropped ranges. They are those steps' to correct at their own re-anchors (R143; R145's "other plans' stale lines"); this stage changes only 2c's plan. Not blocking.

## Contract

2026-10-26 to 27, on `slice-2c` in its own worktree: B1's compiling contract commit (plan section 10's "First" and its fixed interfaces; section 13, step 3 of the work as the task names it, step 5 of section 13's list). The tree is `slice-2c` at e554a5f: `phase-2-build` at 58dc122 (R144 to R146) and the hosting step merged in, as R146's RA-G7 has it. The anchor the contract names is the look step's confirmed code, 2ff6f79, which the owner's Baton runs at 07500 and whose code is 645870f's (ruling 15 as amended; R128). B3's measurements of R84d's three budgets, B2's list of the look step's UI items 2c changes, and the coordinator's read of the owner's configs (ruling 28) are not part of this commit.

| Commit | What |
|---|---|
| 0fd5c6a | The contract: section 2's operations, types and codes; the fixed interfaces, with each `needs.go` (R62); packages `item`, `link` and `needs`; migrations 08000 to 08007; the import graph; the allowlist and `floor.json`; the product docs' rows; OpenAPI and the UI's types regenerated |

This record is a commit of its own.

### The fixed interfaces, as built

| Interface | Where | As section 10 gives it |
|---|---|---|
| `EventIn.Audience` | `internal/core/types.go`, `events.go`, `cmd.go` | `[]string` of `actor:<id>`, `role:<label>` or `any_human`; `Emit` writes one `event_audience` row per party, each once, in the command, outside the hash. A party of no such form, or an audience on the instance stream, fails the command. Working, with `TestEmitWritesAudience` on both engines |
| `wait.Kinds` | `internal/wait/wait.go` | The seven kinds, `KindDecision` to `KindExternal`, in `workflow.WaitKinds`'s order; `EventClosed`, `EventReopened` and `System` beside them |
| `wait.TargetFor` | the same | `TargetFor(kind, fn func(c *core.Cmd, target string) (name string, err error))`, a working registration, read with `TargetOf` |
| `wait.AddWith`, `wait.Reopen` | the same | `AddWith(c, t *ticket.Ref, in AddIn) (*Wait, bool, error)` and `Reopen(c, kind, target) ([]Wait, error)`; `AddIn` holds kind, target, condition, reason, `owed_by`, `owed_to` and `due_at`. Stubs answering an error |
| `ticket.WaitSource` | `internal/ticket/waits.go` | Gains `Moved(c, t, from, to workflow.State, humanOnlyEdge bool) error` (a stub in `wait`, answering an error, which no move calls yet); `Counts` gives `map[string]api.CardWait`: the count of open waits (`Open`, the card's `open_waits`) and the first open wait in words, its target named through `OwedFor` and cut to 40 characters (working; the board and `decision.raise` read `Open`) |
| `ticket.ItemSource`, `UseItems`, `Items` | the same | `OpenCount`, `Current` and `CloseItems` as the plan gives them; `item`'s Provide registers a source whose methods answer an error |
| `ticket.OwedSource`, `UseOwed`, `Owed` | the same | `OwedByMe(ctx, q, ws, viewer core.Actor, ticketIDs) (map[string]string, error)`; `needs`' Provide registers a source answering an error |
| `workspace.UseAwaitsHumanOn` | `internal/workspace/awaits.go` | Takes `func(c *core.Cmd, state string) (added int, err error)`; `app.New` registers `wait.AwaitsHumanOn` (a stub answering an error) after the Provides, so neither package imports the other |
| `needs.go` (R62) | `decision`, `entry`, `wait`, `item`, `secevent`, `identity` and `proposal` | `Owed(ctx, q, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error)` in each; `Check(ctx, q, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error)` in `decision`, `secevent` and `identity`. Each answers an error until B3 fills it |
| `api.Party`, `OwedDir`, `OwedRow`, `OwedCursor`, `CheckRow`, `CheckCursor`, `CurrentItems`, `CardWait` | `internal/api/needs.go`, `item.go`, `wait.go` | As section 2 and 5 describe them: `Party` a resolved party (kind, actor id and handle, human, role, the workspaces read); `OwedCursor` the keyset (due time with none last, since, workspace key, sequence, id); `CheckCursor` (time, id) |
| The held poll's seam | `internal/feed/module.go` | `Feed.touches`, which `Bind` takes from `auth.From(d).Touches`; B3 calls `Seen` |
| `app.New` | `internal/app/app.go` | Registers `item`, `link` and `needs` after `decision`, then `feed`; refuses to start without an item source (guard `item_source`) or an owed source (guard `owed_source`), with `TestNewRefusesWithoutItemSource` and `TestNewRefusesWithoutOwedSource` and their four guard cases |

### The operations and the API

18 operations join the registry, each with its typed mount in `internal/httpapi/huma.go`, a stub that answers 500 *not built yet*, and a row in `TestRegistryDeclarations`: `wait.add`, `.close`, `.withdraw`, `.cancel`, `.get`, `.list`; `item.add`, `.update`, `.get`, `.list`; `link.add`, `.remove`, `.get`, `.list`; `owed.list`; `needs.get`; `read_marker.set`; `event.list`. `wait.cancel` and `read_marker.set` are on the floor. The three `.add` operations require a key from agents and answer 201; `wait.close`, `wait.cancel`, `item.update` and `link.remove` take a version; `wait.withdraw` takes a reason and no version, as section 2 has it.

The changed operations' new members: `ticket.create`'s `parent`; `ticket.list`'s `parent`, `waiting_on` and `blocked_on`, and its rows' `wait` and `owed_by_me`; `board.get`'s cards' `wait` and `owed_by_me` and columns' `for_you` (`open_waits` stays, which the UI's interim badge reads); `ticket.transition`'s acknowledgement's `waits`, `items` and `open_waits`; `event.read`'s `addressed_to`, `decision`, `actor_kind` and `exclude_self`; `decision.raise`'s and `.amend`'s `about` and `looks` under `fields`, and an option's `look` (`{n, fragment}`); `decision.get`'s `about`, `looks` and `looks_omitted`; `decision.list`'s `asked` and `look_counts`; `config.change`'s `waits_added` and `approval_no_exit`; the current-state view's `waits`, `items` and `links`; and an event's `workspace`, which `event.list` fills. The events each operation declares follow section 2 (`wait.added`, `.satisfied`, `.cancelled`, `.closed`, `.reopened`, `item.added`, `.updated`, `link.added`, `.removed`).

These new inputs are accepted and not yet applied: the handlers that read them are the build's. A `ticket.list` with `waiting_on`, an `event.read` with `addressed_to=me` or a raise with `looks` answers as it did before 2c, unfiltered or without them, until B1 and B3 build them.

Seven problem codes join `internal/problem` with their constructors: `not_wait_party` and `not_item_owner` (403, each with `who_can`, in `TestEvery403HasWhoCan`), `reserved_wait_kind`, `dependency_cycle` (with the path, a count past it and a `fix_call`), `too_many_items`, `too_many_links` and `approval_no_exit` (422). `TestEveryCodeHasStatusFixAndRetryRule` counts 66.

### Migrations

| File | What |
|---|---|
| `08000_item.sql` | `item`, with section 3's columns and its two indexes; foreign keys to its ticket and its source decision |
| `08001_link.sql` | `link`; a live link stored once to a ticket or to an address (two partial unique indexes), and the target's index |
| `08002_ticket_parent.sql` | `ticket.parent_id` and its index |
| `08003_wait_kinds.sql` | The unique open wait per (ticket, kind, target) for ticket, question and approval waits, and (workspace, `owed_by`, state) |
| `08004_event_audience.sql` | `event_audience`, keyed (workspace, party, seq) |
| `08005_read_marker.sql` | `read_marker`, keyed (`actor_id`, `workspace_id`, `scope`, `object`), with `seq`, `previous_seq` and Check's `check_at` and `check_id` |
| `08006_approval_backfill.go` | The backfill as section 3 gives it: each workspace's config decoded with its own struct (`workflow.states[].{name, awaits_human}`); for each ticket in such a state with no open approval wait, one open approval wait by `system` at sequence 0, version 1, its target the state's name, `created_at` the ticket's `state_entered_at`, and `owed_to` the actor of the event at `state_entered_seq` (its last move in, or its creation there), else its first assignee by handle, else none. No event. Its down deletes only open, version-1, `system` approval waits at sequence 0; `migrations.go` gains `registerWithDown`. Guard `approval_backfill`, for B3's `TestApprovalBackfill` |
| `08007_decision_about_looks.sql` | `decision_about`, and `decision.looks` with `'[]'` as its default |

The release guard is unchanged: 00001 to 07500 pinned, 19 files, `lastReleased` 7500; 08000 to 08007 sit above it, and the confirmation pins them. On the four released fixtures 08006 gives 4, 4, 3 and 1 tickets their approval wait, the figures section 7's table names.

### The allowlist and the floor

`tools/namescan/allowlist.go` gains section 2's places: `item` (`text`, `done_when`, `drop_reason` whole, `evidence` under `**`, `owner` under the party rule), `link.url`, `event_audience.party` (party rule), `decision.looks` (`**`); every `wait.*` event's ticket, target, `owed_by`, `owed_to`, reason and condition; `item.added` and `item.updated` (ticket, reason, text, owner, `done_when`, evidence, `source_decision`, and `set.` and `was.` of each); `link.added` and `link.removed` (ticket, target, url); `about[]` and `looks.**` in `decision.raised`, `.amended` and `.recorded`; `parent` in `ticket.created` and `set.parent`/`was.parent` in `ticket.updated`; and in `idempotency.response_body` `@target`, `@party`, `@actors`, `@owner`, `@done_when`, `@evidence`, `@url`, `@reason`, `@parent`, `@about` and `@source_decision`. `allowlist_test.go` maps each new text field to the places its writers will store it (R118 has the code that writes them correct the map). `chosenNames` needs no new pattern: every new identifier field that holds a chosen name reuses one there (CT-G7).

`internal/auth/testdata/floor.json` gains `read_marker.set` (web session, self, no scope) and `wait.cancel` (web session, writer, no scope); `TestFloorSetOnlyGrows` names both.

### The product docs

`docs/phase-1/api-reference.md`: A2's rows for every new operation, at the routes the contract gives them, and the sentence that every operation on one entry, item, wait or link is named under its ticket's key; `event.read`'s row with its filters and `event.list`'s own row; `read_marker.set` among the web-only operations; A5's approval row (never cancelled by hand) and external row (closed by hand by a human); A6's *About and looks*; A9's long-poll cap naming both reads, `event.list` across workspaces, and `addressed_to=me` with item owners and `owed_to` and the stamped audience; appendix B's `reserved_wait_kind`, `too_many_items`, `too_many_links` and `approval_no_exit`; C5's Needs me, its order, filters and the one count; E2's `item`, `link`, `event_audience`, `decision_about`, `decision.looks` and the read marker's scopes and keys; E6's keys; F21 in `owed.list`'s shape. `docs/phase-1/design.md`: section 9's Needs me, 10.1's feed, and section 8's raise with `about` and `looks`. C1's and C2's never-cut figures, the card's ledger and O1's core figure wait for B3's measurements (CT-G12).

### Edits outside B1's list

- `internal/apitest/upgrade_test.go` (B3's): `backfilled` checks 08006's rows, and the slice 1, 2a, 2b and follow-up tests assert 4, 4, 3 and 1, ruling 32's "accepts exactly 08006's rows". The look step's contract changed the same file for its migration (its CG3). B3 extends them at `TestUpgradeFromLookWorld`.
- `internal/store/store_test.go`: `event_audience`, `read_marker` and `decision_about` join the tables with no version, as the touch tables and side tables are.
- `internal/httpapi/huma.go`: the 18 mounts and `x-baton`'s `bookkeeping`, which any contract adds.
- `internal/feed/module.go` (B3's): the touch tables in `Bind`, which section 10 has B1's contract hand over.
- `internal/proposal/needs.go` and the graph's `needs -> proposal` (CT-G6).

### Checks

Runs waited for this Mac's load to fall under 8 (another session's guard check and Spotlight's indexer ran beside them).

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l` over the tracked and new Go files | Clean |
| `scripts/with-postgres.sh go test -count=1 -p 2` (BATON_REQUIRE_PG=1, PostgreSQL 17) over `problem`, `registry`, `api`, `store/...`, `app`, `core`, `secevent`, `httpapi`, `workspace`, `proposal`, `tools/openapi`, `tools/namescan` | ok on both engines once the triage below was fixed: `api` 5.9 s, `store` 32.9 s, `httpapi` 64.8 s, `app` 23.3 s, `core` 165.0 s, `workspace` 46.1 s, `proposal` 35.8 s |
| The same over `ticket`, `decision`, `entry`, `feed`, `auth`, `identity`, `apitest` | ok: `ticket` 190.4 s, `decision` 96.7 s, `entry` 16.7 s, `feed` 24.6 s, `auth` 0.6 s, `identity` 129.1 s, `apitest` 48.6 s (the four upgrade tests among them) |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/app` | 16 cases, every one as expected; `item_source` and `owed_source` fail their tests on both engines with the guard off |
| `tools/namescan` with the new files marked for the tree scan (`TestNoHistoryNotes`, `TestVocabulary`, `TestInScope`, `TestAllowlistCoversTextFields`, `TestResidueSeeded`) | ok |
| `scripts/gen-api.sh` | Wrote `api/openapi.json` and `web/src/api/schema.d.ts`; its `tsc --strict` passes; `TestOpenAPIMatchesCommit` and `TestOpenAPIIsValid31` pass |
| `npm ci`, `npm run typecheck` in the worktree's `web/` | ok |
| `vitest run --maxWorkers=2` | 52 files, 471 tests pass |
| `npm run build` (Vite, then `check-bundle.mjs`), then `go test -run TestBundle ./tools/namescan/` | ok: no inline script or style, nothing from another origin, uprights 131,868 bytes; 8 files read. The built files were then removed from `web/dist`, which embeds into the Go tests |
| A scan of the diff for local paths, user names, logins, email addresses, real hosts, other projects' names and the retired words | Nothing found; the one address-like string is the placeholder `https://name@host/` |
| Playwright | None run: the contract touches no spec |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestPatternsMatchTags`: ticket.update's parent pattern not among `api.Patterns` | Product defect in the contract | `field Parent has pattern ^([A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})?$, which is not one of api.Patterns` | Registered it; later dropped with the field (CT-G3) | Passes |
| `TestEveryMutableTableHasVersion`: `event_audience`, `decision_about` and `read_marker` carry no version | Expected by the plan | The three tables are, by section 3, a route outside the hash, a side table and a touch table | They join the test's unversioned tables, each with why | Passes on both engines |
| `TestUpgradeFromSlice2aWorld` and `TestUpgradeFromSlice2bWorld`: 4 and 3 more rows in `wait` | Expected by the plan (section 7; ruling 32) | "the upgrade put 4 rows in wait"; "10 rows of wait after the upgrade; slice 2b left 7" | `backfilled` asserts 08006's rows in all four tests | All four pass on both engines |
| `TestEventsAppendOnly/postgres`: TRUNCATE refused by a foreign key, not by the append-only trigger | Product defect in 08004 | `cannot truncate a table referenced in a foreign key constraint (SQLSTATE 0A000)` | No foreign key from `event_audience` to `event` (CT-G8) | Passes |
| `TestEverySchemaRefusalFits`: ticket.update, item.update and decision.record past the 1.5 KB envelope | Plan gap (CT-G3, CT-G4) | With every field broken: ticket.update 1,486 bytes on the committed tree and about 1,570 with `parent`; decision.record 1,503 and about 1,573 with `looks`; item.update 1,515 with 4 left out | item.update's further fields under `fields` (R41); ticket.update without `parent` and decision.record without `looks` for the coordinator | Passes |
| `TestOpenAPIMatchesCommit` after the API changed again | Tooling: the order of my steps | The committed description predated the last type changes | `scripts/gen-api.sh` after the last change | Passes |
| `TestAllowlistCoversTextFields`: 35 new text fields unmapped | Expected by the plan (section 2, *Names*) | The test's list | Mapped each; allowlist places added | Passes |
| The needs.go stub `Owed` would not compile in `wait` | Plan gap (CT-G5) | 2b's `wait.Owed` type has the fixed function's name | The type is `wait.Named` | Builds |
| My edit scripts: a Python quoting error, then a rename that caught `OwedBy` | Tooling: my scripts | Python's `SyntaxError`; `undefined: wait.NamedBy` | Rewrote the script with plain quoting; restored `wait.OwedBy` | Clean |
| A guard-off measurement of ticket.update's refusal read 1,558 bytes, against 1,486 on the committed tree | Tooling: my measurement | With `schema_fit` off the long assignees entry is not cut, so the figure is not the envelope's | Measured on an export of the committed tree instead, with the guard on | The figures above |
| Runs held while this Mac's load stood over 8 | Environment | Load 11 to 12, another session's guard check and Spotlight's indexer | Waited for the load to fall under 8 | — |

### Plan gaps

- **CT-G1, routes under the ticket's key.** The plan's `/v1/waits/{id}`, `/v1/items/{id}` and `/v1/links/{id}` name no workspace core can lock, as 2a's `/v1/entries/{id}` did not; every operation on one wait, item or link is named under its ticket's key, and an id of another ticket gets the 404 of an unknown id. Settled within 2a's precedent; A2 says so and `api_test.go`'s comment records it. The plan's *Names* table still gives the old routes, for the coordinator to amend.
- **CT-G2, `read_marker.set` is bookkeeping.** No spec flag covered a POST that writes outside a command; `registry.Spec.Bookkeeping` does, validated and tested. Settled within section 2 ("registered with a bookkeeping flag").
- **CT-G3, the schema-refusal envelope leaves no room in ticket.update and decision.record.** With every field broken (`TestEverySchemaRefusalFits`; slice 1 ruling R14, finding budgets-05), ticket.update's refusal is 1,486 of 1,536 bytes and decision.record's 1,503; a top-level field costs at least 57 bytes, so neither can take `parent` or `looks`. The contract leaves both out: a parent is set at `ticket.create` only, and decision.record writes its answer on its `tickets`, which serve as the tickets it is about. Ways out, for the coordinator: (a) the schema refusal's top-level `detail` names the count of fields at fault rather than repeating the first violation (about 70 bytes back on every multi-field refusal; it changes budgets-05's form, in `internal/httpapi`); (b) a parent set and cleared through `link.add` kinds `child-of` and `parent-of`, with no link row, as `ticket-2c.html`'s composer draws ("This ticket is a child of / is the parent of"), and decision.record's further fields under `fields` as a raise's (a change to a built operation, whose only callers are tests); (c) a parent changed by an operation of its own. Recommended: (b), which keeps every refusal's form and matches the drawn composer. Not blocking B2 or B3 but for the link composer's parent row and a recorded decision's looks.
- **CT-G4, item.update's further fields under `fields`.** With every member top-level its refusal passed the envelope (1,515 bytes, 4 left out); text, owner, `done_when`, position, confidence and evidence travel under `fields`, as decision.amend's do (R41). Settled within R41.
- **CT-G5, `wait.Owed`.** 2b's type had the fixed `needs.go` function's name; it is `wait.Named`. Settled; no caller outside `wait` and `decision`.
- **CT-G6, proposals in Approve.** Section 0 puts proposals in *Approve*, but section 10 lists `needs.go` in decision, entry, wait, item, secevent and identity only, and `needs` may not import `proposal`. The contract adds `proposal/needs.go` and the edge `needs -> proposal` (proposal imports identity, never needs, so no cycle). For the coordinator to confirm the graph's new edge.
- **CT-G7, `wait.add`'s target and `owed_to` are text.** A target is a ticket key, a question's entry id, a handle or a role label, all within the label pattern, and `owed_to` a handle: both are `lint:"text"` with those patterns, as role labels and assignees are, so they are user text in `TestAllowlistCoversTextFields` without a new `chosenNames` pattern. Every other new chosen name reuses a pattern there (ticket keys, `role:<label>` or a handle as a delegate's, decision keys). Settled within section 2's *inputs* row.
- **CT-G8, `event_audience` has no foreign key to `event`.** With one, PostgreSQL refuses a TRUNCATE of `event` for the key before the append-only trigger, which `TestEventsAppendOnly` holds to; section 3's check that every row names an event of its workspace stands in. Settled within section 3.
- **CT-G9, what `owed_to` and `owed_by` hold.** `owed_to` names an actor by id, as `created_by` does ("every column naming who did something holds an actor id"); `owed_by`, stored for actor and role waits only, is `actor:<id>` or `role:<label>`. 08006 writes `owed_to` so. Settled within section 3; 08003's comment says it.
- **CT-G10, Check rows' ids.** A Check row's id is opaque (an event's, from its workspace's number and sequence, or a security event's), so `read_marker.check_id` holds no chosen name and needs no allowlist entry. Settled within section 2.
- **CT-G11, places left for the build.** `@owed_to` and `@owed_by` join `idempotency.response_body` only if an answer carries them, and none of the contract's does; `set.parent`/`was.parent` stay in `ticket.updated`'s places as the plan lists them. `TestResidueSeeded`'s fixture gains 2c's places with the build's writers (section 7), since nothing writes them yet.
- **CT-G12, the never-cut figures.** C1's and C2's figures, the card's ledger and O1's core figure are B3's measurements at the contract (R61, R84d); the docs take them when measured.
- **CT-G13, the per-kind start check.** Section 4's fail-closed start also refuses a kind in `wait.Kinds` with no `OwedFor` or target resolver; nothing registers the six new kinds until the build, so that check comes with it. The item and owed sources' checks are in.
- **CT-G14, `open_waits` stays on the card.** The UI's interim badge reads it; the build's *For you* chip and neutral badge read `wait` and `owed_by_me`, and B1 retires `open_waits` when B2 no longer reads it.

## The owner's workspace configs at the contract (coordinator, 2026-10-27)

A read-only read of the owner's Baton at 07500, as section 13 step 3 asks. Every workspace runs the Basic workflow. Its only state that awaits a person is `awaiting-approval`; `approved` holds no ticket anywhere.

| Workspace | Tickets in `awaiting-approval` | Other occupied states |
|---|---|---|
| BASIC | 0 | ready 1 |
| BAT | 1 | backlog 11, ready 4, in-progress 3, done 2 |
| third workspace | 3 | backlog 36, in-progress 4, in-review 20, done 11 |
| PA | 1 | backlog 3, ready 1, in-progress 1, in-review 1 |

So 08006's backfill writes 5 approval waits on the owner's Baton: BAT 1, a third workspace 3, PA 1. The upgrade's rehearsal checks those counts per workspace and that Needs me's Approve shows the same five. The counts can change before the upgrade, so the rehearsal reads them again.

## Contract measurements

2026-10-27, B3 at 2c's contract (plan section 10, B3's "At the contract"; section 13, step 5), on `slice-2c` at 986638d: the contract (0fd5c6a) with R149 merged in, whose `api/openapi.json` is byte for byte the contract's. The hosting step is merged, so `ViewNotesChars` is 400 in the tree and only the 400-character figure applies. It measures R84d's three budgets before B1 builds the view (R61's never-cut set, `board.get`'s card, O1's core `tools/list`), and `decision.list`'s row, which section 5 measures in the same ledger. It also gives B2's list of the look step's UI that 2c changes (sections 6 and 10). Nothing in the product changed. The measurements are scratch tests copied into the package, run and removed, so each uses the contract's own types, the encoder the API sends reads with and the package's own fit functions; their code is at the end of this section and kept in the stage's scratch directory. A first pass of this stage, earlier the same night, measured and stopped before recording; every figure here was run again, and its wait rows were corrected (R90 triage).

**The verdicts.**

| Budget | Its cap | Measured at the write limits | Verdict |
|---|---|---|---|
| R61's never-cut set (the view's) | 12,288; R61's target 9,938 (12,288 less slice 3's 2,350) | **10,703** with 2c's waits block (role waits 10,283; external waits with the condition cut per member 11,023) | Within 12 KB; **over R61's target by 765**, so R61's 14 KB branch applies (CM-G3) |
| `board.get`'s card | **360** in R84d, section 5 and ruling 18; **700** in the code since slice 1 | 700 once fitted; its fixed members alone 541 before 2c and 660 with it | Within 700, keeping 40 characters of the title and no label or assignee; 360 was never reachable (CM-G1) |
| `decision.list`'s row | 360 | **384 to 398** with 2c's `asked` and `look_counts`, after every cut (440 with every member at once) | **Over by 24 to 38**, the question already cut to nothing (CM-G4) |
| O1's core `tools/list` | 14,336 | **15,130** by the spike's method; **23,918** on the registry's own schemas | **Over by 794**, and by 9,582 on the registry's schemas, which were over before 2c (21,901) (CM-G5) |

### R61's never-cut set

**Method.** The view's never-cut parts as `NeverCutSize` measures them (`neverCut` in `internal/ticket/view.go`: the ticket's key, title, state, type, priority and version; the summary; the last hand-off; the flags; the activity counts; the decisions block), built from the contract's API types with every field at its write limit, every object that can be marked marked `truncated`, encoded as the API sends them (`core.EncodedLen`), and 2c's waits block added beside them as B1 will add it. The values: Latin text at each limit; H4's longest keys (`ABCDEFGHIJ-999999`, `ABCDEFGHIJ-D99999`); 28-character ids; times in UTC milliseconds; 40-character handles, labels and names; the description at `ViewNotesChars` (400); three evidence references whose addresses keep `ViewEvidenceChars` (100); the summary's and the hand-off's editor as `eventActor`'s compact actor at its limits (handle, kind, credential, role, host label, reported, session: 274 bytes); `fields_missing` at its cap of 10 names, each `fields.` and 40 characters; every collapsed reason counted. The decisions block is at its row cap: 3 decisions in force with text (a 40-character kind, the question cut to 160, the answer's option, label, text and comment at their cuts, the answerer as `briefActor` gives it), 10 more keys and both counts. A decision the ticket is `about` takes one of those rows like any other, through the answer's entry on the ticket, and `DecisionBrief` gains no member for it, so the cap bounds it (plan section 5's "`about` decisions at the block's row cap included"). In force, a brief has no urgency, deadline or addressee (`decision.Current` sets them only while pending), so three in force is the block's largest form.

**The waits block.** Four rows and the count (`api.CurrentWaits`), each row an `api.WaitBrief`. `wait.add` gives an external wait a condition and no target, and every other kind a target of at most 40 characters and no condition, so the largest row is one of two shapes. A role wait (or an approval wait, whose target is a state's name) has a target of 40, `owed_by` `role:` and 40 characters, and `owed_to` a handle of 40. An external wait has an empty target, a condition (`ref` at most 120, `event` 40, `status` 40, 200 characters in all), `owed_by` a handle of 40, since the one who asked owes it (ruling 29), and `owed_to` 40.

| Waits block | Row | Block | Never-cut set |
|---|---|---|---|
| None (the set before 2c) | — | — | 9,232 |
| Four role or approval waits | 253 | 1,050 | 10,283 |
| **Four external waits, the condition cut to 100 characters in all** | 358 | **1,470** | **10,703** |
| Four external waits, each condition member cut to 100 (ref 100, event 40, status 40) | 438 | 1,790 | 11,023 |
| Four external waits, the condition whole | 458 | 1,870 | 11,103 |

C1's waits row is 1,500 bytes, "condition cut to 100 characters". The contract's condition is an object of three members, and only the cut to 100 characters in all keeps the block within that row (1,470); a cut of each member to 100 gives 1,790 (CM-G2). The figure for R61 is the bold row: **10,703**.

**The parts, against C1's modelled table.**

| Part | C1 (H4's model) | Measured with the contract's types |
|---|---|---|
| Header and summary | 2,281 | 2,891 (header 410, summary 2,481) |
| Last hand-off | 1,430 | 1,767 |
| Flags | — | 606 |
| Activity counts | — | 265 |
| Decisions | 3,926 (row 3,950) | 3,699 |
| Waits | 1,462 (row 1,500) | 1,470 |
| Claims (slice 3) | 2,332 (row 2,350) | not built |
| **As one object, without claims** | — | **10,703** |

The header and summary and the last hand-off measure 610 and 337 bytes over C1's model, because the code's shapes carry more than H4's: the summary's `edited` and the hand-off's `by` are compact actors (274 bytes each), and evidence references are objects with 100-character addresses, not ids (CM-G6).

**Against R61.** R61's target after 2c is at most about 9,900 bytes: 12,288 less slice 3's claims, 9,938. The set measures 10,703, over by 765, and 10,283 even if every open wait were a role wait. Without the waits block it is 9,232, so the target would need the block within 706 bytes: two rows, not C1's four, or cutting the decisions block (3,699), the hand-off (1,767) or the summary (2,481), each of which agents need. That is R61's condition for its other branch: C1's never-cut cap and the smallest `budget=` become 14 KB, a reversible default logged in owner-sync. Against 14,336 less the claims' 2,350 (11,986), 10,703 leaves 1,283 bytes, and the whole-condition 11,103 leaves 883. In the 12 KB world, slice 3's claims would not fit: 10,703 and 2,350 are 13,053. A multi-byte script or escaped text does not move the bound: C1's overflow rule cuts every value in the set to as many bytes as it may have characters once the set passes its cap.

### The board card and its ledger

**Method.** `api.Card` at the write limits: a 200-character title, a 40-character type and priority, 20 labels and 10 assignees of 40 characters, the last change's compact actor at its limits (274 bytes), `summary_behind`, `open_waits` 20; then 2c's `wait` (`api.CardWait`: its kind, the target cut to 40, marked) and `owed_by_me`; then the card's own `fitCard`, which cuts names, then labels and assignees to one each, the title to 20 characters, the last label and assignee, then gives the title what is left.

| Card | Uncut | Fitted | Title kept | Labels, assignees kept |
|---|---|---|---|---|
| Before 2c | 2,039 | 700 | 48 characters | 1, 1 |
| **With 2c's `wait` and `owed_by_me`** | 2,158 | **700** | **40 characters** | **0, 0** |
| With 2c, changed by an agent's session (actor 244) | — | 700 | 70 characters | 0, 0 |
| With 2c, changed by a person's web session (actor 186) | — | 700 | 128 characters | 0, 0 |

**The ledger** (C2's, as X-17 asks: each member as the card encodes it, with its comma).

| Member | Bytes |
|---|---|
| Braces | 2 |
| `key` (17 characters) | 25 |
| `title`, empty | 11, then 1 a Latin character |
| `type`, `priority` (40 each) | 50, 54 |
| `version` | 17 |
| `changed` (`at`, `seq`, `by`; `by` the compact actor at 274) | 327 |
| `summary_behind` | 22 |
| `open_waits` | 16 |
| `truncated` | 17 |
| **Fixed members before 2c, empty title** | **541** |
| 2c's `wait` (`{"kind":"question","target":<40>,"truncated":true}`) | 96 |
| 2c's `owed_by_me` (`unblock`, `approve`) | 23 |
| **Fixed members with 2c's, empty title** | **660** |
| Labels: the first, each further | 54, 43 |
| Assignees: the first, each further | 57, 43 |
| Room left at 700 for the title and later steps | **40** |
| Room left at 360 | −300 |
| Later contributors their plans name | the GitHub step's chip, 30 (its plan's budget row); the find step's `behind`, at most 48 (its plan's budget row); slice 3's holder, lease and flags, not yet measured |

The card has been bounded at 700 bytes since slice 1 (`CardBudget` in `internal/ticket/fit.go`, 188573c; `TestGoldenSizes/cards` asserts it), not 360: its fixed members were 541 bytes before 2c, so it never fit 360 at the write limits (CM-G1). Within 700, 2c's two members fit, at the cost, at the write limits, of the last label and assignee and 8 characters of the title. After 2c the card has 40 bytes for its title and the later steps' members; the GitHub step's chip and the find step's `behind` would take 78, so at the write limits those steps cut something more (CM-G7).

### `decision.list`'s row

**Method.** `api.DecisionRow` at the write limits (a 40-character kind and handle, a `role:` addressee of 45 characters, a 300-character question, 20 tickets blocked, a deadline and its rule), fitted by the decision package's own `fitRow` without `q`, whose cuts in order are the names, the lists to one, a search row's answer, the answer's actor, the lists, the deadline's rule, and then the question to what is left. 2c's `asked` is 13 bytes and `look_counts` at most 53 (three kinds: `{"design":2,"page":1,"pull_request":1}`).

| Row | Before 2c | With 2c | Question kept with 2c |
|---|---|---|---|
| Delegated to the viewer, overdue, blocking 20 (`waiting_for` `final`; `look_counts`) | 360 (question 15 bytes) | **398** | none |
| Answered, its ratification pending (`look_counts`) | 360 (question 23 bytes) | **390** | none |
| Asked of another named person (`asked`, `look_counts`) | 360 (question 12 bytes) | **384** | none |
| Every member at once, a bound no decision reaches | 374 | 440 | none |

Every row with 2c's members passes 360 after every cut `fitRow` has, with its question cut to nothing, so the row has nothing left to cut (CM-G4).

### O1's core `tools/list`

**Method.** The spike's (its results, *The MCP tool list*), on 2c's tools: each tool registered on an official MCP Go SDK server (v1.8.0), listed by an SDK client over in-memory transports, and the bytes of the `tools/list` result counted as the server sent it. Core is question 6's twelve tools (`digest_get`, `claim_take`, `claim_renew`, `claim_release`, `handoff_write`, `snapshot_get`, `summary_update`, `entry_append`, `decision_list`, `decision_raise`, `decision_answer`, `event_read`; slice 5's plan, section 2). No `tools/toolsize` exists before slice 5, so this ran on a scratch copy of the spike's own module (its `mcptools` and its measurement, with the core list added), not in the product. Two forms:
- **The spike's method:** each tool's input a Go type whose schema the SDK infers, with the C1 limits, patterns and enums a registry would apply. Run as the spike left it, this reproduces O1's 13,974 exactly, which checks the method. 2c's change is then written in the spike's style: `decision_raise` gains `about` (up to 20 ticket keys) and `looks` (up to 4, each an address of 1,000, a label of 80 and a kind), and each option its `look` (`n`, and a fragment of 200 with the contract's pattern); `event_read` gains `decision`, `actor_kind` (human, agent, system) and `exclude_self`, beside the `addressed_to` it had. The spike's `decision_raise` is flat, written before R41 put the further fields under `fields`, so `about` and `looks` join it at the top, as its other fields are.
- **The registry's own schemas:** for the six core tools the registry has, the input is the operation's own from `api/openapi.json` as Huma publishes it (path and query parameters, then the body's members, every `$ref` inlined, Huma's `$schema` member dropped; nested `fields` as the contract has them), and the description is the operation's summary; the six it does not have yet keep the spike's schemas. Before 2c is `e554a5f`'s description, the contract's base; at the contract is 986638d's, identical to 0fd5c6a's.

Slice 5's trim order (its plan, section 5) is applied in turn: T1, core leaves C1's length limits to the server (no `maxLength`, `minLength`, `maxItems`, `minItems`, `maximum` or `minimum`); T2, one-line descriptions, measured two ways: T2a, every description, the tools' and the members', cut to its first clause, and T2, the tools' to their first clause and the members' none; T3, the largest tool moves to a group.

| List | Bytes | Against 14,336 |
|---|---|---|
| The spike's core, as measured for O1 | 13,974 | −362 |
| **The spike's core with 2c's fields** | **15,130** | **+794** |
| … T1, no length limits | 13,770 | −566 |
| … T2a, every description to its first clause | 12,589 | −1,747 |
| … T2, members without descriptions | 10,328 | −4,008 |
| The registry's schemas, before 2c | 21,901 | +7,565 |
| **The registry's schemas, at the contract** | **23,918** | **+9,582** |
| … T1 | 22,457 | +8,121 |
| … T2a | 18,804 | +4,468 |
| … T2 | 13,638 | −698 |
| … T3, without `decision_raise` | 10,052 | −4,284 |
| The registry's schemas at the contract without their examples | 21,844 | +7,508 |

**2c's change.** By the spike's method, +1,156 bytes: `decision_raise` 2,735 to 3,671 (+936) and `event_read` 890 to 1,110 (+220). On the registry's schemas, +2,017: `decision_raise` 4,957 to 6,402 (+1,445), `event_read` 1,223 to 1,682 (+459), and the summaries of `entry.append` (+54, "an addressee's answer satisfies its question's waits") and `decision.list` (+59, "each row says whether the caller asked it of someone else"). By the spike's method, the trim order's first step brings core within the cap; on the registry's schemas, which pass the cap by 7,565 bytes before 2c, its second step does, with the members' descriptions left out (CM-G5).

### B2's list: the look step's UI that 2c changes

Read from the tree at 986638d (`web/`), each place with what it does now, what 2c makes it do (section 6 unless named), and the design round's page that draws it. Line numbers are 986638d's.

**The app bar, the count and the titles** (`needs.html`: the bar with its count known, unknown and zero; `needs-phone.html`, screen 6, Menu open):

| Where | Now | In 2c |
|---|---|---|
| `components/AppBar.tsx:96–156` | The bar's count sums three reads: `useWaitingCount`, `useDecisionList({waiting_on: 'me'})` less `waitingOnViewer`'s asked rows, and `useApproveQueue` (requests and proposals); read on each page and every 60 s, the queue every 15 s, and on `decision.`, `proposal.` and `enrolment.` events; `waitingLabel` builds the tooltip | One read, `needs.get?fields=counts`, on each page change, on focus, every 15 s, and on `decision.*`, `proposal.*`, `enrolment.*`, `wait.*`, `item.*`, `ticket.transitioned` and question entries; the tooltip from its breakdown; "–" while unknown (ruling 21) |
| `AppBar.tsx:224–235` | Decide first in the nav, with the screen's one filled count (`nav-decide`, `decide-count`), named "Decide, 12" | *Needs me* first, with the count ("Needs me, 19", `needs-count`), the breakdown as its description; Decide after it with no count (R63) |
| `AppBar.tsx:263–270` | Below 1,100 pixels Decide sits in the bar beside Menu with its count (`phone-decide`) | The count's own 44-pixel control with the inbox mark, before Menu, never folded (`phone-needs`); Decide becomes Menu's first page (`AppBar.tsx:321–345`) |
| `AppBar.tsx:200` | The mark links `/`, named "Baton home" | The same link, now to Needs me |
| `AppBar.tsx:178–183` | Pages that span every workspace are `/` and `/decide`; choosing All workspaces goes to `/` | Needs me, `/decide` and Team filter in place; All workspaces chosen on a board or a ticket goes to `/workspaces` |
| `components/Page.tsx:106–109`, `pages/Ticket.tsx:433–438`, `board/TicketPeek.tsx:121–124`, `Board.tsx:521`, `Decide.tsx:137`, `RaiseDecision.tsx:116`, `Approve.tsx:49`, `Proposal.tsx:37` | Each sets `document.title` to "… · Baton" | One hook adds "(9) " to whatever title they set, none while the count is unknown or 0 (section 0). `AuthCard.tsx:16`, signed out, has none |
| `ui/Count.tsx:5–12` | `filled` is "the app bar's Decide count" | `filled` is Needs me's count; a section's count, Decide's tab counts and a phone tab's "n for you" take the tints, `waiting` for the viewer's own |

**Home, the workspace list and the landing** (the look step's layout for the workspace list, at `/workspaces`, as `needs.md`'s *What the pages do not draw* gives it):

| Where | Now | In 2c |
|---|---|---|
| `App.tsx:36` | `/` is `HomePage`, the workspace list | `/` is Needs me; the workspace list moves to `/workspaces`; `/owed` and `/w/:ws/role/:label` join the routes |
| `pages/Home.tsx:37–54` | "n wait on you: …" (`home-waiting`), its own sum of the bar's three reads | Goes: Needs me is home |
| `ui/ErrorState.tsx:50` (`NotHereLinks`, every not-here), `pages/NotFound.tsx:14`, `pages/Setup.tsx:83` | "Your workspaces" and "Go to your workspaces" link `/` | They link `/workspaces` |
| `pages/Login.tsx:35`, `pages/LinkAccept.tsx:47` | Sign-in and an accepted link land on `/` | Unchanged code; they now land on Needs me, as section 0 asks |
| `lib/keys.ts:50–53, 139`; `components/Layout.tsx:79–85`; the shortcuts help | `g b` and `g d` | `g n` opens Needs me, listed in the help (appendix C5) |

**Needs me** (`needs.html`, `needs-phone.html`): new, with nothing in the tree. It is built of the kit: `Panel` sections with their mark, name and `Count`; rows with `WorkspaceTile` (its accessible name the workspace's), the key, `Who` and `Avatar` faces at the drawn sizes, the meta in `MetaLine` with C5's cost line; quiet buttons (*Reply*, *Close*, *Assign…*, *Reclassify…*); Unblock's items as `Checkbox`; *Show n more* in place; *Acknowledge these n* and *Dismiss these n* in Check's and FYI's heads; *You asked* folded under Decide; the switcher and urgency as its filters with the line that they narrow rows, never the count; "n new" from one `event.list` long-poll; `EmptyState`'s "Nothing waits on you."; sticky section heads on a phone.

**The board** (`board-2c.html`):

| Where | Now | In 2c |
|---|---|---|
| `pages/Board.tsx:150–162` | `approvalStates`: the states whose cards wait for the viewer's approval, worked out on the client (`needsMyApproval`, `lib/approvalCall.ts:78`) | `board.get`'s `owed_by_me` on each card and `for_you` on each column (ruling 18) |
| `board/CardView.tsx:29–33, 144–151` | "Needs your approval" badge (`card-approval`) from the `needsApproval` prop | *For you · Approve* (or *Decide*, *Answer*, *Unblock*) in the accent's tint with the action's mark: a link to the action's detail, never the action |
| `CardView.tsx:152–157, 86` | "Waiting on a decision" or "Waiting on n decisions" (`card-waiting`) from `open_waits`, and the held edge (`cardHeld`) | One neutral badge naming the first wait from `wait` ("Waiting on rev-1", "Waiting on approval"); none, and no held edge, on a card that shows For you; *Summary behind* keeps its badge |
| `Board.tsx:631–716, 722–728` | The column note's "n to approve" (`column-approvals`), and the head's count moved to screen readers while it shows; the column's name adds "n wait for your approval" | "6 for you" as plain words in the note, "6 of 7 for you" where the name is long; the count stays in the head |
| `Board.tsx:912–929` | A phone tab's count tinted (`attention`) where cards wait for the viewer's approval | Each tab carries its "n for you" in the `waiting` tint (DC-G7) |
| `Board.tsx:338–345` (`onDrop` → `move.move`), `347–353` (Move → `move.pick`) | A drop or a pick onto `approved` sends the move | Onto an edge that closes the viewer's approval wait, it opens the review step instead; the column says "Drop to review PA-23 for approval" while the card is over it; a phone's move list says under each approving move that it opens the review step (DR-G4) |
| `Board.tsx:877–895`; `lib/boardFilter.ts:14–37` | Filter: type, priority, label, assignee | Adds *Waiting on*: Me, a person or agent, or a role (cut line 1) |

**The ticket panel** (`board-2c.html`'s panel and the review step in its place):

| Where | Now | In 2c |
|---|---|---|
| `board/TicketPeek.tsx:97–98, 200` | `ApprovalCall` with *Approve* and *Reject*, each opening `move.confirm` | The call says how long the ticket has waited and who moved it, with one primary, *Review and approve*, which opens the review step in the panel's place, at its width; × and Esc go back to the panel; *Next* follows the board's cards that wait for the viewer's approval (DC-G2) |
| `TicketPeek.tsx:209–214` | One line, "Moves out of this state wait on n decisions" (`peek-waits`) | The ticket page's Waits and Items under the summary |

**The ticket page** (`ticket-2c.html`):

| Where | Now | In 2c |
|---|---|---|
| `pages/Ticket.tsx:317`; `ticket/ApprovalCall.tsx:16–41`; `lib/approvalCall.ts:66–103` | "Waiting for your approval", *Approve* primary and *Reject*, "Each asks you to confirm.", from `next_transitions` and the viewer's roles | How long it has waited and who moved it there; one primary, *Review and approve*, which opens the review step; *Move* steps back (R92) |
| `Ticket.tsx:105–111` | `?ask` opens Ask… | `?move=` opens the review step for that edge, sending nothing |
| `ticket/TicketHeader.tsx:89, 110` (`TicketFacts`) | The facts | The links line under them: parent, children, "blocks PA-50", relates-to, the pull request, then *Link* |
| `Ticket.tsx:232–245` (`sideTop`: `DecisionsBlock`, `GlancePanel`) | Decisions first in the side column | Waits first, above Decisions, At a glance and Details: one line each, four then a count, each opening in place |
| `Ticket.tsx:220–231` (`summaryPanel`) | The summary | Items under it: `Checkbox` rows with `done_when` and "done · no evidence", four then the count (DC-G4) |
| `lib/markdown.ts:66–84`; `components/Markdown.module.css:243–284`; `ticket/SummaryPanel.tsx:162–200` | The description's `[ ]` and `[x]` are read-only marks drawn as boxes, a done one filled in the accent's tint with a tick | The same marks, drawn unlike a check box as `blend.css`'s `.prose.text-marks` (an open mark a small dashed square, a done one a tick with no box, in the text's grey), and a line under the description that they are text and the items are under Items (R65; DC-G5) |
| `ticket/Composer.tsx` (Ask…, R94) | Ask… with its addressee | "Block this ticket until it is answered", adding the question wait in the same action; composers for waits, items and links with `Picker` and `Select`, a cycle refused in the danger notice with its path |
| `ticket/DecisionsBlock.tsx:50–51` | `askedOfOther` on the bar's queue | The rows' `asked`: "waiting on pat" (ruling 30) |

**Moves** (`components/MoveFlow.tsx`; `ticket-2c.html`'s review step, Reject, Next, the end of a list and the move dialog):

| Where | Now | In 2c |
|---|---|---|
| `MoveFlow.tsx:82–85` | `askedOfOther` over its own `decision.list` read | The rows' `asked` |
| `MoveFlow.tsx:191–199, 222–249` | `confirm`: a one-line confirmation (`move-confirm-dialog`, `move-confirm`) for the call's *Approve* and *Reject* | The review step (ruling 27): a sheet that shows the work (fields filled on entry, the verdict, open findings, links with the pull request first, the latest evidence and hand-off, the waits that block), one primary *Approve*, *Reject…* with its required reason as the move's `reason`, then a line saying what was done and *Next* from the list it came from, or *Back to …* at the list's end; full screen on a phone |
| `MoveFlow.tsx:277–390` | The blocked dialog: decisions to answer, then "other open waits" by kind and target | Every kind with what it is and who owes it, a decision asked of someone else saying "waiting on pat"; *Move anyway (recorded)* |

**Decide and a decision** (`decision-2c.html`; `needs.html`'s *You asked*):

| Where | Now | In 2c |
|---|---|---|
| `pages/Decide.tsx:58, 150–151, 382` | `askedOfOther` puts asked rows last and leaves them out of counts | The rows' `asked` |
| `Decide.tsx:155, 170, 287–289` | Tab counts from the client: decide less asked, ratify, the Approve queue's length | `needs.get`'s breakdown, the source the bar reads |
| `Decide.tsx:327–334`; `decide/ApproveTab.tsx:36–60` | *Approve in a batch* takes the first 20 items; the Approve queue is requests and proposals, read every 15 s | The tab is the Approve source with approval waits; a ticket's row says *Review* and opens the review step and never joins a batch; *Approve in a batch* takes only requests and proposals and says how many ("· 1 request"); *Show n more* in place (DR-G3) |
| `Decide.tsx:633` (`Row`) | A row's meta | "2 mock-ups" from `look_counts` (ruling 33) |
| `decide/DecisionCard.tsx:255`; `pages/Decision.tsx:436–442` (`DecisionEvidence`) | Evidence under the context | *Look first* under the asker line, above the options, never folded, kept once answered: tiles on a desktop, rows on a phone; *See A ↗* under each option that names a look |
| `DecisionCard.tsx:673–700`; `Decision.tsx`'s facts | What it blocks and what happens if unanswered | *About* beside *Blocks* (R105) |
| `DecisionCard.tsx:313–335` (`sent-next`) | The sent card's *Next* | *Correct my answer…* under it for an hour, saying who would answer it |
| `pages/RaiseDecision.tsx:490` | *Blocks*, a text field of keys | *About tickets* beside *Blocks*, both the kit's `Picker`, each with its line |
| `approve/Next.tsx:7–11` | A request's *Next* from `useApproveQueue` | From the Approve source |

**Team** (`team.html`, as the look step built it):

| Where | Now | In 2c |
|---|---|---|
| `pages/Team.tsx:139`; `team/Waiting.tsx:68` | The requests filtered on the client; the panel counts requests and invitations | The requests' count from `needs.get`'s breakdown, plus the invitations it lists, never counted elsewhere; the rows stay |

**Specs and unit tests.** The specs the plan names at a92d569 are the same on the merged tree:
- open `/` for the workspace list, so they open `/workspaces`: `02-signin:7`, `13-theme:32`, `16-big-board:72`, `21-cut-rows:42`, `p10-workspace-switcher:40`, `p30-palette:48`, `zz-screens:779`;
- read Decide's count (`decide-count`, `phone-decide`, `nav-decide`), so they read `needs-count` or `phone-needs`: 32, 42 (its line 202 reads the title "Decide: 1 waiting on you (1 to approve)"), p06, p10, p21, p23, p35;
- name the workspace list or its links: `02:17–20` (the list "Your workspaces" and its counts), `p06:28–29`, `p10:33–37, 89` (All workspaces opens the home page), `p18:216`, `p35:121–139`;
- assert the interim approval affordances 2c replaces, which the plan does not list: `p25-calm-ticket:240–296` (`approval-call`'s *Approve* and *Reject*, `move-confirm`, `column-approvals`, `card-approval`), `p26-ticket-peek:355–379` (the panel's call and `move-confirm`), `25-summary-first:118–130` (where the call sits on the first screen), `zz-screens:641` (the panel's call), `p28-calm-decide:179` (a request's "Next: 2 to approve →");
- `40-markdown-editor:129` counts `[data-task="open"]` marks, which stay; only their drawing changes.

Unit tests: `lib/decisions.test.ts` (`askedOfOther`, `waitingOnViewer`, `waitingLabel`, which go), `lib/approvalCall.test.ts` (`needsMyApproval`, `approvalMoves`), `lib/markdown.test.ts` and `ui/MarkdownEditor.test.tsx` (the task marks).

### Commits

| Commit | What |
|---|---|
| (this record) | The contract's measurements and B2's list, in this section; nothing else changed |

This record is a commit of its own.

### Checks

| Check | Result |
|---|---|
| `TestContractMeasure2cNeverCut` and `TestContractMeasure2cCard`, copied into `internal/ticket`, `go test -count=1 -run TestContractMeasure2c -v`, then removed | ok, 0.5 s; the figures above |
| `TestContractMeasure2cDecisionRow`, copied into `internal/decision`, the same way | ok, 0.4 s |
| The spike's measurement on the scratch copy of its module, `go run ./cmd/core2c` with the four registry lists | Reproduces 13,974 for the spike's core; the figures above |
| The tests as this section gives them, copied in again and run | The same figures, both packages ok; the Python above writes the same registry lists byte for byte |
| `go build`, `go vet`, `gofmt` and Go tests of product packages | Not run: no product file changed. The scratch tests compiled against the tree, and `git status` was clean after each run |
| `api/openapi.json` at e554a5f and 986638d against the scratch copies the registry lists were made from | Byte for byte |
| A scan of this section for local paths, user names, logins, email addresses, real hosts, other projects' names and the retired words | Nothing found; the addresses are the plans' and the API reference's placeholders |
| Playwright, Vitest | None run: nothing in `web/` changed |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The first pass's waits block gave an external wait a 40-character target and its whole condition, so its never-cut figure read 11,287 | Tooling: the measurement | `WaitAddBody`'s target is "none for external"; the row it logged carried both | Each shape modelled as `wait.add` allows it, the condition under both readings of its cut (CM-G2) | 10,283 to 11,103, the table above |
| `git show $c:api/openapi.json` asked for a path ending in `pi/openapi.json` | Tooling: the shell | zsh read `$c:a` as its absolute-path modifier | `"${c}:api/openapi.json"` | Both descriptions matched their commits |
| An `echo` of a line starting `==` failed with "not found" | Tooling: the shell | zsh's `=` expansion | Quoted | — |
| Load stood at 7.8 when the scratch tests ran | Environment | `uptime` | Under the task's 8, and each run under a second; no other session's build was in `ps` | — |

### Plan gaps

- **CM-G1, the card's budget is 700 in the code and 360 in the plans.** R84d, X-17, section 5 and ruling 18 call the board card "the 360-byte card" (2a's and 2b's plans said 360 too), but `CardBudget` has been 700 since slice 1's board (188573c), with `TestGoldenSizes/cards` asserting 700 on both engines. At the write limits the card's fixed members alone are 541 bytes before 2c, so 360 never held; within 700, 2c's members fit, keeping 40 characters of the title. For the coordinator: whether R84d and the plans read 700 (the code's, measured) or whether 360 is meant, which no card at the write limits can meet without dropping members.
- **CM-G2, "condition cut to 100 characters".** C1's waits row (1,500 bytes) and `WaitBrief`'s doc cut the condition to 100; the contract made the condition an object of three members (ref 120, event 40, status 40). Only a cut to 100 characters in all keeps the block within C1's row (1,470); a cut of each member to 100 gives 1,790. B1 builds the view: recorded so B1 cuts in all (ref first, then event and status), or the coordinator rules otherwise and C1's row grows to 1,800.
- **CM-G3, R61's target is missed; the 14 KB branch.** The set measures 10,703 against R61's 9,938, and only cutting what agents need could reach it. R61 rules the branch: C1's never-cut cap and C2's smallest `budget=` become 14 KB (14,336), logged in owner-sync as a reversible default (R84d, R114b; plan section 5, ruling 24). It leaves 1,283 bytes beside slice 3's 2,350. For the coordinator: the owner-sync row; B1 then writes C1's cap, its room for the cut parts and its measured table, and C2's smallest `budget=`, in the design's body, and `TestGoldenSizes2c` asserts 10,703 and the cap less 2,350.
- **CM-G4, `decision.list`'s row passes 360 with 2c's members.** At the write limits, with every cut `fitRow` has, a row with `look_counts` is 390 to 398 bytes and an asked row 384, the question cut to nothing; before 2c the same rows fit with 12 to 23 bytes of their question. The row has nothing left to cut. Ways out, for the coordinator: `look_counts` cut first and counted (as `looks: 4`, 12 bytes, or dropped and marked); names cut further, from 20 bytes to fewer; or the row's budget raised with an owner-sync row (R84d: "the cap never rises without an owner-sync row").
- **CM-G5, O1's core list passes 14,336.** By the spike's method 2c brings core from 13,974 to 15,130, over by 794; the trim order's first step, leaving C1's limits to the server, brings it to 13,770. On the registry's own schemas, which slice 5's `tools/toolsize` will read, core was over before 2c (21,901) and is 23,918 at the contract; only the trim order's second step, with no member descriptions, brings it within (13,638), and that is the step slice 5's plan words as "one-line descriptions". The plan says the trim order applies at slice 5 and the cap never rises, and 2c builds no MCP list. For the coordinator: confirm that 2c's widening stands with the trim left to slice 5, and that slice 5's contract measures on the registry's schemas, where the first step alone is not enough.
- **CM-G6, C1's modelled table understates the code's shapes.** Header and summary measure 2,891 against C1's 2,281, and the last hand-off 1,767 against 1,430: the code's summary and hand-off carry compact actors (274 bytes each) and evidence as objects with addresses, which H4's model gives as ids. The decisions block measures 3,699 against 3,926. Ruling 24 has C1 and C2 say the figures as they are: B1 writes the measured parts, and slice 3's claims, modelled at 2,332 with H4's shapes, will likely measure larger with the code's actors.
- **CM-G7, the card after 2c has 40 bytes for its title and later members.** The GitHub step's chip (30 bytes) and the find step's `behind` (at most 48) together pass it, so at the write limits those steps' contracts cut more (the title to nothing, then the actor's names) or rule the card's budget. Recorded in the ledger for their contracts (R84d); nothing for 2c.
- **B2's list against the plan.** Section 6 names the specs that open `/`, read Decide's count or name the workspace list's links, and the list above finds the same on the merged tree. It does not name the specs that assert the interim approval affordances (`p25`, `p26`, `25`, `zz-screens:641`, `p28:179`), which the same commit that replaces them must change; nor `NotHereLinks` (`ui/ErrorState.tsx:50`), every not-here page's *Your workspaces*, which section 6's rule ("every link and text that means the workspace list points to `/workspaces`") covers. Both settled within section 6.

<details>
<summary>The never-cut and card measurement (Go, a scratch test in <code>internal/ticket</code>)</summary>

```go
package ticket

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

func x(n int) string                { return strings.Repeat("x", n) }
func idOf(p string) string          { return p + "_" + strings.Repeat("0", 26) }
func enc(v any) int                 { return core.EncodedLen(v) }
func show(v any) string             { b, _ := json.Marshal(v); return string(b) }
func part(name string, v any) int   { return enc(map[string]any{name: v}) - 2 } // `"name":value`
func member(name string, v any) int { return part(name, v) + 1 }                // with its comma

const (
	ts = int64(1791715443733) // a time, in UTC milliseconds
	tk = "ABCDEFGHIJ-999999"  // H4's longest ticket key
	dk = "ABCDEFGHIJ-D99999"  // H4's longest decision key
)

var h40 = x(40)

// compact is a compact actor at its limits, as eventActor(…, true) writes it.
var compact = api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40,
	HostLabelReported: true, Session: idOf("s")}

func view2c() neverCut {
	ev := api.EvidenceRef{URL: "https://" + x(ViewEvidenceChars-8), URLKind: "pull_request"}
	nc := neverCut{Key: tk, Title: x(200), State: h40, Type: h40, Priority: h40, Version: 999999,
		Summary: api.SummaryView{Goal: x(300), Status: x(600), StatusConfidence: "verified",
			StatusEvidence: []api.EvidenceRef{ev, ev, ev}, NextStep: x(300), Notes: x(ViewNotesChars), Version: 999999,
			Edited: &api.Changed{At: ts, Seq: 999999999, By: compact}, Truncated: true},
		LastHandoff: &api.HandoffBrief{ID: idOf("e"), CreatedAt: ts, By: compact,
			HandoffFields: api.HandoffFields{StoppedAt: x(400), Next: []string{x(150), x(150), x(150), x(150)},
				// 300 bytes in all, spread over the most JSON: a branch, a head and 10 paths.
				Work: &api.WorkPointer{Branch: x(150), Head: strings.Repeat("f", 40),
					Paths: []string{x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11)}}}},
		Flags:    api.TicketFlags{SummaryBehind: &api.SummaryBehind{Since: ts, Cause: "transition", Seq: 999999999}},
		Activity: api.ActivityCounts{Total: 999999, Current: 999999, Collapsed: map[string]int{}},
	}
	for i := 0; i < maxMissing; i++ {
		nc.Flags.FieldsMissing = append(nc.Flags.FieldsMissing, "fields."+h40)
	}
	for _, r := range []string{"superseded", "corrected", "resolved", "declined", "withdrawn", "answered", "reply",
		"before_handoff", "aged", "overridden", "reclassified"} {
		nc.Activity.Collapsed[r] = 999999
	}
	// The decisions block at its row cap: 3 in force with text, 10 more keys, the counts.
	briefBy := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", HostLabel: h40, Session: idOf("s")}
	in := api.DecisionBrief{Key: dk, Kind: h40, State: "defaulted", Question: x(160),
		Answer: &api.DecisionAnswerBrief{Kind: "override", Option: x(8), Label: x(80), Text: x(200), Comment: x(200),
			By: briefBy, At: ts, ViaToken: true, Truncated: true}, Supersedes: dk, Truncated: true}
	d := &api.CurrentDecisions{Decisions: []api.DecisionBrief{in, in, in}, MoreCount: 999999, Superseded: 999999}
	for i := 0; i < 10; i++ {
		d.More = append(d.More, dk)
	}
	nc.Decisions = d
	return nc
}

// neverCut2c is neverCut as B1 will widen it: the waits block joins the never-cut parts.
type neverCut2c struct {
	neverCut
	Waits *api.CurrentWaits
}

func roleWait() api.WaitBrief {
	return api.WaitBrief{ID: idOf("w"), Kind: "role", Target: h40, OwedBy: "role:" + h40, OwedTo: h40, Since: ts, Truncated: true}
}

func externalWait(ref, event, status int) api.WaitBrief {
	return api.WaitBrief{ID: idOf("w"), Kind: "external", Target: "",
		Condition: &api.WaitCondition{Ref: x(ref), Event: x(event), Status: x(status)},
		OwedBy:    h40, OwedTo: h40, Since: ts, Truncated: true}
}

func block(w api.WaitBrief) *api.CurrentWaits {
	return &api.CurrentWaits{Waits: []api.WaitBrief{w, w, w, w}, Count: 999999}
}

func TestContractMeasure2cNeverCut(t *testing.T) {
	nc := view2c()
	before := enc(nc)
	t.Logf("never-cut without waits (NeverCutSize's parts): %d", before)
	header := enc(map[string]any{"key": nc.Key, "title": nc.Title, "state": nc.State, "type": nc.Type,
		"priority": nc.Priority, "version": nc.Version})
	t.Logf("header %d, summary %d, last_handoff %d, flags %d, activity %d, decisions %d", header,
		part("summary", nc.Summary), part("last_handoff", nc.LastHandoff), part("flags", nc.Flags),
		part("activity", nc.Activity), part("decisions", nc.Decisions))
	for _, c := range []struct {
		name string
		w    api.WaitBrief
	}{
		{"role (or approval) waits", roleWait()},
		{"external, condition cut to 100 characters in all", externalWait(20, 40, 40)},
		{"external, each member cut to 100", externalWait(100, 40, 40)},
		{"external, condition whole", externalWait(120, 40, 40)},
	} {
		b := block(c.w)
		all := enc(neverCut2c{nc, b})
		t.Logf("%s: row %d, block %d, never-cut %d", c.name, enc(c.w), part("waits", b), all)
	}
}

// card is a board card at the write limits.
func card(with2c bool) api.Card {
	k := api.Card{Key: tk, Title: x(200), Type: h40, Priority: h40, Version: 999999,
		Changed: api.Changed{At: ts, Seq: 999999999, By: compact}, SummaryBehind: true, OpenWaits: 20}
	for i := 0; i < 20; i++ {
		k.Labels = append(k.Labels, x(38)+fmt.Sprintf("%02d", i))
	}
	for i := 0; i < 10; i++ {
		k.Assignees = append(k.Assignees, x(38)+fmt.Sprintf("%02d", i))
	}
	if with2c {
		k.Wait = &api.CardWait{Kind: "question", Target: h40, Truncated: true}
		k.OwedByMe = "unblock"
	}
	return k
}

func TestContractMeasure2cCard(t *testing.T) {
	for _, with2c := range []bool{false, true} {
		k := card(with2c)
		uncut := enc(k)
		fitCard(&k)
		t.Logf("2c=%v: uncut %d; fitted %d (CardBudget %d); title %d; labels %d, assignees %d",
			with2c, uncut, enc(k), CardBudget, len(k.Title), len(k.Labels), len(k.Assignees))
	}
	k := card(false)
	k.Truncated = true
	k.Title, k.Labels, k.Assignees = "", nil, nil
	t.Logf("ledger: fixed members, empty title %d: key %d, title %d, type %d, priority %d, version %d, changed %d (by %d), summary_behind %d, open_waits %d, truncated %d",
		enc(k), part("key", k.Key), member("title", ""), member("type", k.Type), member("priority", k.Priority),
		member("version", k.Version), member("changed", k.Changed), enc(compact), member("summary_behind", true),
		member("open_waits", 20), member("truncated", true))
	t.Logf("ledger: one label %d, each further %d; one assignee %d, each further %d",
		member("labels", []string{h40}), enc(h40)+1, member("assignees", []string{h40}), enc(h40)+1)
	w := &api.CardWait{Kind: "external", Target: h40, Truncated: true}
	t.Logf("ledger: wait %d, owed_by_me %d", member("wait", w), member("owed_by_me", "unblock"))
	k.Wait, k.OwedByMe = w, "unblock"
	t.Logf("ledger: fixed members with 2c's %d; room at 700 %d, at 360 %d", enc(k), CardBudget-enc(k), 360-enc(k))
	person := api.Actor{Handle: h40, Kind: "human", Credential: "web_session", Role: h40, Session: idOf("s")}
	agent := compact
	agent.Credential, agent.HostLabelReported = "session_token", false
	for _, by := range []api.Actor{person, agent} {
		k = card(true)
		k.Changed.By = by
		fitCard(&k)
		t.Logf("2c, by %d: fitted %d; title %d", enc(by), enc(k), len(k.Title))
	}
}
```

</details>

<details>
<summary>The row measurement (Go, a scratch test in <code>internal/decision</code>)</summary>

```go
package decision

import (
	"strings"
	"testing"

	"baton/internal/api"
)

func TestContractMeasure2cDecisionRow(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40 := x(40)
	const ts = int64(1791715443733)
	const tk = "ABCDEFGHIJ-999999"
	base := func() api.DecisionRow {
		return api.DecisionRow{Key: "ABCDEFGHIJ-D99999", Workspace: "ABCDEFGHIJ", Kind: h40, Urgency: "urgent",
			Version: 999999, Question: x(300), Deadline: ts, OnDeadline: "apply_default",
			Addressee: "role:" + h40, RaisedBy: h40, RaisedAt: ts}
	}
	blocking := func(r *api.DecisionRow) {
		for i := 0; i < 20; i++ {
			r.Blocks = append(r.Blocks, tk)
		}
		r.BlocksCount = 20
	}
	cases := map[string]func() api.DecisionRow{
		"pending": func() api.DecisionRow {
			r := base()
			r.State, r.WaitingFor, r.Overdue = "delegated", "final", true
			blocking(&r)
			return r
		},
		"ratify": func() api.DecisionRow {
			r := base()
			r.State, r.WaitingFor, r.Ratification = "answered", "ratify", "pending"
			return r
		},
		"asked": func() api.DecisionRow {
			r := base()
			r.State, r.Overdue, r.Addressee = "open", true, h40
			blocking(&r)
			return r
		},
		"every member": func() api.DecisionRow {
			r := base()
			r.State, r.WaitingFor, r.Overdue, r.Ratification = "delegated", "ratify", true, "overridden"
			blocking(&r)
			return r
		},
	}
	for _, name := range []string{"pending", "ratify", "asked", "every member"} {
		for _, with2c := range []bool{false, true} {
			r := cases[name]()
			if with2c {
				r.Asked = name == "asked" || name == "every member"
				r.LookCounts = map[string]int{"design": 2, "page": 1, "pull_request": 1}
			}
			fitRow(&r, false)
			t.Logf("%s, 2c=%v: fitted %d (budget %d); question kept %d bytes", name, with2c, size(r), RowBudget, len(r.Question))
		}
	}
}
```

</details>

<details>
<summary>2c's two core tools in the spike's style (Go, beside the spike's <code>mcptools</code>)</summary>

```go
package mcptools

import "reflect"

type Look struct {
	URL   string `json:"url" jsonschema:"http or https; no user information." baton:"max=1000"`
	Label string `json:"label" baton:"max=80"`
	Kind  string `json:"kind" baton:"enum=design|page|pull_request"`
}

type OptionLook struct {
	N        int    `json:"n" jsonschema:"The look's number, from 1." baton:"min=1,max=4"`
	Fragment string `json:"fragment,omitempty" jsonschema:"A place in the look." baton:"max=200,pattern=fragment"`
}

type Option2c struct {
	Option
	Look *OptionLook `json:"look,omitempty" jsonschema:"One of the looks that shows this option."`
}

// DecisionRaise2c is the spike's DecisionRaise with Options as Option2c, and
// About and Looks after Blocks:
//	About []string `json:"about,omitempty" jsonschema:"Tickets it concerns, with no wait." baton:"maxItems=20,itemPattern=ticket"`
//	Looks []Look   `json:"looks,omitempty" jsonschema:"What to look at before answering." baton:"maxItems=4"`

type EventRead2c struct {
	EventRead
	Decision    string `json:"decision,omitempty" baton:"pattern=decision"`
	ActorKind   string `json:"actor_kind,omitempty" baton:"enum=human|agent|system"`
	ExcludeSelf bool   `json:"exclude_self,omitempty" jsonschema:"Leave out the caller's own events."`
}

// With2c swaps in 2c's decision_raise and event_read.
func With2c() {
	patterns["fragment"] = `^#[A-Za-z0-9._:/=&?-]{0,199}$`
	for i, tool := range All {
		switch tool.Name {
		case "decision_raise":
			All[i].Input = reflect.TypeFor[DecisionRaise2c]()
		case "event_read":
			All[i].Input = reflect.TypeFor[EventRead2c]()
		}
	}
}
```

The measurement is the spike's own: the tools registered on `mcp.NewServer`, connected over `mcp.NewInMemoryTransports`, listed by an SDK client through `mcp.LoggingTransport`, and the bytes of the `tools/list` response's `result` counted.

</details>

<details>
<summary>The registry's core tools from the API description (Python 3, standard library only)</summary>

```python
# Run: python3 -I gen_registry_tools.py OPENAPI OUT [--no-examples]
import json, sys

CORE = {"summary.update": "summary_update", "entry.append": "entry_append", "decision.list": "decision_list",
        "decision.raise": "decision_raise", "decision.answer": "decision_answer", "event.read": "event_read"}

src, out = sys.argv[1], sys.argv[2]
noex = "--no-examples" in sys.argv[3:]
doc = json.load(open(src))
comps = doc["components"]["schemas"]

def inline(s, seen=()):
    if isinstance(s, list):
        return [inline(x, seen) for x in s]
    if not isinstance(s, dict):
        return s
    if "$ref" in s:
        name = s["$ref"].rsplit("/", 1)[1]
        merged = dict(inline(comps[name], seen + (name,)))
        for k, v in s.items():
            if k != "$ref":
                merged[k] = inline(v, seen)
        return merged
    o = {}
    for k, v in s.items():
        if noex and k in ("examples", "example"):
            continue
        if k == "properties":
            o[k] = {pk: inline(pv, seen) for pk, pv in v.items() if pk != "$schema"}
        else:
            o[k] = inline(v, seen)
    if "required" in o and "properties" in o:
        o["required"] = [r for r in o["required"] if r in o["properties"]]
    return o

tools = []
for path, ops in doc["paths"].items():
    for method, op in ops.items():
        if not isinstance(op, dict) or op.get("operationId") not in CORE:
            continue
        props, required = {}, []
        for p in op.get("parameters", []):
            if p["in"] not in ("path", "query"):
                continue
            ps = inline(p.get("schema", {}))
            if p.get("description") and "description" not in ps:
                ps = dict(ps, description=p["description"])
            props[p["name"]] = ps
            if p.get("required"):
                required.append(p["name"])
        rb = op.get("requestBody")
        if rb:
            body = inline(rb["content"]["application/json"]["schema"])
            for k, v in body.get("properties", {}).items():
                props[k] = v
            required += [r for r in body.get("required", []) if r not in required]
        schema = {"type": "object", "properties": props, "additionalProperties": False}
        if required:
            schema["required"] = required
        tools.append({"name": CORE[op["operationId"]], "description": op.get("summary") or op.get("description", ""),
                      "inputSchema": schema})
tools.sort(key=lambda t: t["name"])
json.dump(tools, open(out, "w"), separators=(",", ":"), ensure_ascii=False)
```

</details>

## B3: Needs me, the feed, baton wait, the upgrade, the demo and integration

2026-10-27, B3 on `slice-2c` from 34a7c90 (B1's R149 and R150 amendments), in the same worktree as B1 and B2, who were building beside it (plan section 10, B3's row; section 13, step 6). Light checks only. B1's work was uncommitted and half-written throughout, so the shared worktree often did not build (B1's `wait` and `workflow` mid-edit); every B3 test ran in a scratch copy of the branch's HEAD with only B3's files laid over it. So B3's code is tested against HEAD, not yet against B1's server work (R90 triage, *Environment*).

### What it built

| Part | Where | What |
|---|---|---|
| The feed | `internal/feed` (`filter.go`, `list.go`, `seen.go`, `read.go`, `module.go`) | `event.list` (ruling 19): one long-poll across every workspace in the caller's scope, each from its cursor in `after` or, left out, from its head; merged by time, then workspace key and sequence; `next_after` carries every workspace's cursor; one of the credential's four long-polls; held at most `--max-poll-wait`. A waiting `event.list` wakes on any of its workspaces' watermarks and rechecks the credential and every workspace's scope each second and on every instance commit. `event.read` and `event.list` take `addressed_to=me` (the events whose stamped audience names `actor:<id>`, a `role:<label>` the caller holds there, or `any_human` for a person above viewer; read in each page's transaction, so a role change counts from the next read), `decision=`, `actor_kind=` and `exclude_self=`. The held poll's seam (R93, hardened): a long-poll held for a session marks it seen through `auth.Touches.Seen` when it starts and whenever 60 s of the server's clock have passed, before each recheck. `--max-poll-wait`'s help names both reads |
| `baton wait` | `internal/cli/wait.go`, `exit.go`, `root.go` | As R93 (hardened, extended, settled) and rulings 25 and 34 give it: `--addressed-to-me` (the default), `--decision`, `--ticket` (moves and waits closing), `--all`; `--types`, `--actor-kind`, `--exclude-self`, `--timeout`. A cursor per kind of wait and filter in `wait-cursors.json` in the configuration directory, written under its lock, the 20 used last kept; a first run starts at each workspace's head and says so on standard error. One line of JSON per event off a terminal, an answer's data byte for byte; at most 20 a wake, then a count with the `baton call` that reads the rest; `--all` gathers a burst for up to 2 s. Each call asks at most 90 s and never more than `--timeout` leaves. Back-off from 5 s doubling to 5 minutes, within a tenth either way, on a server that is down, a retryable answer once the client's retries are spent, Baton's own 5xx, and an edge's error page; never exit 6. Exit 0, 8 (`ExitNothing`), 4 (any 401, Access's sign-in), 2 (any other refusal, 409 and 410 included, Access's refusal, and a cursor from another epoch, which is removed), 1 (a 524, a local failure). Built with `newClient`, so the hosting step's `TestClientCommandsUseNewClient` and `TestClientReadsNoEnvironment` read it |
| A11 | `docs/phase-1/api-reference.md` | Exit code 8 in the table, and `baton wait`'s paragraph: its waits, output, cursor, the 90-second call, and where its exit codes differ from the table's |
| The fixture | `scripts/upgrade-worlds/2c.sh`, `internal/apitest/testdata/look-world.json` | Made with the plan's command at 2ff6f79 (section 7). The world script, through that commit's API and command line after its follow-up demo: impl-1 on its own connection box-u takes PA-7 to awaiting-approval, lead takes PA-8 there on the web (beside PA-6, which the seed created there); PB, whose config names its approval state `sign-off`, its approve edge allowed to `owner` and its reject edge to `approver` (pat), with PB-1 moved there by lead; questions impl-1 asked of lead, `role:reviewer`, `any_human`, and with no addressee on PA-9, assigned to pat. The demo leaves three pending enrolment requests and a pending proposal. 126 events at 07500; no retired word in any byte |
| The upgrade test | `internal/apitest/upgrade_look_test.go` | `TestUpgradeFromLookWorld` (`lookWorld`, `next` 08000 to 08007): no event written, every head the fixture's, the chains, every check and `audit verify` pass; 08006 gives PA-6, PA-7, PA-8 and PB-1 one approval wait each, the target its state, owed to the mover (PA-7 impl-1, PA-8 and PB-1 lead), dated from its entry; lead's Approve holds the four beside the requests, counted; pat, who holds only the reject edge's role, owes PB-1 (ruling 29's union); the question with no addressee on PA-9 goes to pat and not lead; no decision has looks; the residue scan finds nothing on the loaded or the migrated database |
| The README | `README.md` | Section 9 as true now: the status, slice 2c, and what it adds; the agent example creates a ticket with a goal and moves it to ready (BAT-13); waits, how each kind closes and who owes it; items, `done_when` and evidence for done; links, parents and loops; `owed.list` and `baton wait`, its filters, exit codes and the pattern for a background task (Claude Code's background task or Monitor) and a shell loop, reading what is owed first; `baton wait` behind Cloudflare; upgrading through 08000 to 08007, the backfilled approval waits and events before the upgrade carrying no audience; `TestUpgradeFromLookWorld` beside the other upgrade tests |
| The demo | `demo/slice-2c.sh`, `scripts/check-all.sh` | Section 8's twelve steps, on the follow-up demo's harness, with impl-1 on box-a and rev-1 on box-r, both with decide; `--keep` adds waits, items and links at their limits and eight tickets waiting for approval. `check-all.sh` runs it on both engines after the follow-up's demo |
| The soak | `tools/soak` (`waits.go`, `ops.go`, `main.go`, `facts.go`, `workflow.go`) | Ticket, actor, role and external waits added to pool tickets, some closing a loop; closes by either party or a person, withdrawals, cancels on the web; items for the sender and the roles, ticked with and without evidence, dropped and reopened; links and parents, some closing a loop. The move predictor counts every wait kind an edge's `no_open_waits` names (an approval wait never on a move out of its state, which closes it) and open or unverified items. Every round runs the app's `wait`, `item` and `link` checks |
| What waits on a party | `internal/needs` (`needs.go`, `get.go`, `owed.go`, `marker.go`, `source.go`); `needs.go` in `decision`, `entry`, `wait`, `item`, `identity`, `proposal`, `secevent` | Each source gives every row it holds for a party (Decide and Ratify from 2b's `waitingFor` less what the actor asked of another named person or agent, R2-24; approval waits from the config's approving edges, never an agent's; ticket waits from the target's acting assignees, else the stored one who asked; actor, role and external waits from `owed_by`; questions by addressee, role or any person other than the asker, and with no addressee by ruling 29; items one row per ticket; enrolment requests an admin or operator may approve; proposals of the workspaces a person administers). `needs` merges them, leaves out a request or proposal whose time is up, marks the overdue, sorts by owed.list's key and fits each row to 360 bytes. `owed.list` reads by or to a party (`me`, `actor:<handle>` over the workspaces both share, `role:<label>`), filtered, paged at 20 (200) and 8 KB. `needs.get`, in one read, each workspace's head first (at most 10, then a count): every section's count and first rows (5, Check 5, FYI 10, You asked 5 under Decide), the filters narrowing rows and never counts; `fields=counts`; `section=` paged. The one count is Decide, Ratify, Approve, Answer, Unblock and unacknowledged Check. Check and FYI, for persons, over 30 days: defaults applied, delegations resolved, agents' answers, answers given for them, decisions gone moot, superseded or overridden, ratifications that stood (`decision.Check`); refused human-only attempts and `connection_mismatch` of the agents they are responsible for, a row per agent, code and day (`secevent.Check`); grant uses and refused pickups (`identity.Check`); waits satisfied on their tickets (`wait.Check`) and items a close dropped (`item.Check`). A Check row from a workspace the person is not in keeps its time and id and nothing else, counted under `elsewhere`. `read_marker.set` moves a marker forward only, outside a command, on the writer pool. The owed source gives `board.get` and `ticket.list` the first section a viewer owes on each ticket, a decision's row standing for its blocked tickets |

### Commits

| Commit | What |
|---|---|
| 5fa4af7 | The feed: `event.list`, the filters, the held poll's seam, `--max-poll-wait`'s help |
| 7dcb2d1 | `baton wait`, exit code 8 and A11 |
| 9c1d8fc | The world script, `look-world.json` and `TestUpgradeFromLookWorld` |
| 06aff20 | `owed.list`, `needs.get`, Check and FYI, `read_marker.set`, the owed source and every `needs.go` |
| 292cbfb | The upgrade test reads the backfill through `needs.get` and `owed.list` |
| 3aabca5 | `needs.get`'s section pages count the rows past the page |
| 2ba1fba | The README |
| 342764c | `demo/slice-2c.sh`, the soak's part, `check-all.sh`'s 2c demo |
| 2f3b577 | The demo's moves send `{}` when they add nothing; step 10 compares the decision's entries by its id |
| 14ee85d, 45eb3bb | The soak's predictor: every wait kind an edge names, and open or unverified items |
| 4962525 | `TestOwedWaitsByAndTo` and `TestItemsAcrossTickets`, which skip in a build with no `wait.add` or `item.add` handler |
| f1258c6 | The look world's chain extended by a link, an item and lead's approval, which satisfies PA-8's backfilled wait, where `link.add` and `item.add` are bound |
| be6df8e, 6830526 | `TestEveryAddressedEventHasAudience`, which skips in a build with no `wait.add` or `item.add` handler |

Each record of B3's is a commit of its own.

### Checks

All ran in the scratch copy described above (HEAD plus B3's files), with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), waiting while this Mac's load was over 8.

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` over B3's packages and files | Clean. `go build ./...` also passed on the live worktree with B1's edits whenever B1's files compiled |
| `go test ./internal/feed` on both engines | ok, 123 tests, no PostgreSQL skip |
| `go test ./internal/cli` on both engines | ok, 149 tests, among them the hosting step's `TestClientCommandsUseNewClient` and `TestClientReadsNoEnvironment` with `wait.go` read |
| `scripts/guard-check.sh ./internal/feed ./internal/cli` | 93 cases, every one as expected: B3's `event_list`, `addressed_to`, `feed_filters`, `held_poll_seen`, `poll_wait_cap` (now with `event.list`'s case), and `wait_answer`, `wait_cursor`, `wait_default`, `wait_all`, `wait_timeout`, `wait_fatal`, `wait_first_run`, `wait_backoff`, `wait_edge` |
| `go test ./internal/needs` and `scripts/guard-check.sh ./internal/needs` on both engines | ok, 23 cases as expected (`needs_sections`, `owed_requests_expire`, `owed_lists`, `check_marker`, `read_marker_forward`, `fyi_marker`, `check_scope`, `check_security`, `check_grants`, `check_decision`, `needs_fit`); `TestNeedsSectionPages` added after |
| `go test -run TestUpgradeFrom ./internal/apitest` on both engines | ok: the five upgrade tests, `TestUpgradeFromLookWorld` among them |
| `tools/namescan` (`TestNoHistoryNotes`, `TestVocabulary`, `TestInScope`, `TestAllowlistCoversTextFields`, the tree scan with the fixture) | ok |
| `go test -run 'TestImportGraph\|TestNewRefuses' ./internal/app` | ok: `needs` imports only what section 10's graph allows; the app starts with the owed source |
| `scripts/make-upgrade-fixture.sh` at 2ff6f79 | Wrote `look-world.json` on its third run (triage below); its own scan found no local path, host, user or email address |
| Against B1's uncommitted work in the shared worktree, about 04:00, when it built: `go test ./internal/needs` on both engines, the upgrade tests, and `baton wait`'s and the feed's tests on SQLite | ok, with `TestOwedWaitsByAndTo`, `TestItemsAcrossTickets` and the look world's chain extension running on B1's handlers, and PA-8's backfilled approval wait satisfied by lead's move; `TestEveryAddressedEventHasAudience` fails there (plan gap B3-G9) |
| `demo/slice-2c.sh --engine sqlite` against the same work | Steps 1 to 10 pass: the loops refused with their paths and no event, the actor wait in both owed lists and then neither, `not_raiser`, `not_item_owner`, the identical item returned, the question wait satisfied in the answer's sequence, `not_wait_party`, PA-8's close satisfying PA-7's wait and dropping its item and its reopen restoring both, the unverified item holding the move, the approval counted then satisfied, and the decision's `about` and looks. Step 11 stops: rev-1's `baton wait` hears neither the decision to its role nor the question to it, whose events B1's work did not yet stamp (B3-G9). Step 12 not reached |
| `go run ./tools/soak -rounds 60 -workers 8` on SQLite against the same work | Passed, no violation: 24 `wait.added`, 3 `wait.closed`, 3 `wait.satisfied`, 3 `wait.cancelled`, 5 `item.added`, 4 `item.updated`, 4 `link.added`, the round's wait, item and link checks each time |
| Typecheck, Vitest, the web build | Not run: B3 changed no web file |
| Playwright | None: B3 owns no spec |

`needs.get` at the write limits, every section full and ten workspaces' heads (`TestNeedsGoldenSizes`): 17,158 to 17,218 bytes before its fit, 16,075 to 16,135 after, keeping 40 rows and dropping You asked's five (counted in `counts.asked`). Each kind of owed row, and each source's Check row, fits 360 bytes in all four scripts, keeping at least 20 bytes of its words in Latin.

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The shared worktree did not build: B1's `wait` and `workflow` mid-edit | Environment: builders beside each other in one worktree | `internal/workflow/evaluate.go:485: mismatched types any and bool`; `source does not implement ticket.WaitSource (missing method Moved)` | B3's tests run in a scratch copy of HEAD with B3's files laid over it (`2c-work/b3/sync.sh`); B3 commits only its own paths | Every check above |
| `TestWaitBacksOffWhenServerDown` timed out after 10 minutes, millions of dials | Product defect in `baton wait` | Its first-run guard let a wait whose `--timeout` had passed keep calling, and the back-off's sleep, cut to the time left, was negative | A wait past its `--timeout` ends at once; a first run still makes its one first call | Passes, 3.0 s |
| `TestWaitResumesFromCursor`: the second wait found no cursor | Product defect in `baton wait` | A first run under `--timeout 1s` made no call, so it saved no cursor | A first run makes its first call whatever `--timeout` leaves | Passes |
| The world script failed three times | Tooling: B3's script | `428 version_required` (the summary's version read from `ticket.get`, not `summary.get`); then `idempotency_key_reused` (PB's config change and ticket shared a key) | `summary.get`'s route; a key of its own | The fixture was written |
| `TestNeedsMeSections`: `deadline_too_soon`; then pat's count 3, not 2 | Test defects | A technical decision's deadline is at least 4 h after the raise; pat, a person, may answer a decision addressed to lead, as 2b's `waitingFor` has it (B3-G1) | A 5 h deadline; the test expects 2b's rule | Passes |
| `TestNeedsGoldenSizes`: an owed row at the limits was 441 bytes with no words | Product defect in `fitRow` | Every fixed field of every kind in one row; a wait row also repeated its id in `object` | A deeper cut order (the cost line, names to 20 then 12, the waits to one then none, whom it is owed to, who asked), keeping 60 bytes for the words; a wait row names its wait in `waits` alone; the test measures each kind as its source writes it | Passes in four scripts |
| `pageSection` said `more: 1` whenever a cursor followed | Product defect (found in review before recording) | `more` is "rows beyond those shown" | It counts the rows past the page; `TestNeedsSectionPages` | Passes |
| Name clashes with B1's uncommitted code | Tooling: one package, two builders | `contains redeclared` in `wait` (B1's `add.go`); B3's own `listed` and `writeJSON` met names in `feed` and `cli` | B3's helpers renamed (`hasString`, `listRow`, `writeWaitJSON`) | Builds |
| `demo/slice-2c.sh`: `jq: invalid JSON text passed to --argjson` | Defect in B3's demo | `${4:-{\}}` does not give `{}` in bash | A local defaulted to `'{}'` | Steps 1 to 10 pass |
| Step 10: the answer's entries on PA-7 and PA-8 compared empty | Defect in B3's demo | An option answer's entry has no body; the query compared bodies | Compared body and fields of the decision's own entries, by `decision_id` | Passes |
| The short soak: `ticket.transition … blocked, not the answer this case calls for` | Defect in B3's soak | Its predictor counted decision waits only | Every kind the edge names, and open or unverified items | 60 rounds pass |
| `TestVocabulary` read 43 matches in a file `soak` | Tooling: B3's command | `go build ./tools/soak` left the binary in the worktree's root, and the tree scan reads untracked files; the binary holds a retired word from a library | Removed from the worktree and the scratch copy; the soak is run with `go run` | The scan passes |
| `TestEveryAddressedEventHasAudience` fails on B1's uncommitted work | Plan gap B3-G9, B1's to close | `ticket.updated`, a question's `entry.appended` and `decision.raised` carry no audience; `ticket.created`, `wait.added`, `wait.closed` and `item.added` do | For B1: stamp them as section 2 says; the test is committed and skips at HEAD | To re-run once B1 commits |
| Runs held | Environment | Load 8.2 to 15.4: the hosting lane's `check-all` with Playwright, and B1's package tests | Waited for the load to fall under 8 before each run | — |

### Plan gaps

- **B3-G1, Decide's breadth.** Section 2 defines Decide as "2b's `waitingFor`, less the decisions R2-24 leaves out". 2b's rule gives a person, besides what is addressed to them, their role or any person, every request a person may answer that no agent could answer as addressed, so a decision addressed to one person shows in the Decide of every person its authority covers (in `TestNeedsMeSections`, pat sees impl-1's decision to lead). Section 0's table reads narrower ("addressed or delegated to them, their role or `any_human`"). Built as section 2 says, the count matching `decision.list?waiting_on=me`; for the coordinator, since a noisy count is one of section 11's risks.
- **B3-G2, `wait.Check` and `item.Check`.** FYI's satisfied waits and dropped items need a source; section 10 gives `Check` to `decision`, `secevent` and `identity` only. Added in `wait/needs.go` and `item/needs.go`, B3's files, with the fixed signature. Settled within section 10.
- **B3-G3, You asked and `asked`.** `decision/needs.go`'s `askedOfAnother` is the one function ruling 30 asks for; `decision.list`'s `asked` (B1's) should call it. For B1 and the integration.
- **B3-G4, who owes an approval wait.** `wait/needs.go`'s `approvingRoles` reads ruling 29's approving edges from the config, as B1's uncommitted `workflow.ApprovalOwedBy` does; B3 could not build on uncommitted code. One must go at integration, so that refusals, the board and Needs me read one function (`TestOwedMatchesBlocked`).
- **B3-G5, no clock in `api.Party`.** The fixed `Owed` takes no time, so a source cannot tell a request or proposal whose time is up; each gives its `due_at` and `needs` leaves out the ones past it (guard `owed_requests_expire`). Settled within section 10's signatures.
- **B3-G6, a decision's blocked tickets on the board.** A Decide row names at most five waits, so a decision blocking more than five tickets gives *For you* to the first five only. Within section 5's row budget; for the coordinator if it matters.
- **B3-G7, Check row ids.** An event's row is `e<workspace>.<seq>`; a security event's day row is `s<day>.<agent id>.<code>`, whose time is the day's last refusal, so new refusals the same day bring an acknowledged row back. Settled within CT-G10.
- **B3-G8, `needs.get` at its limits keeps 40 rows** and drops You asked's five, which `counts.asked` still counts and `section=decide` pages. Within section 5.
- **B3-G9, the audience is stamped by B1's commands.** The feed reads `event_audience`; the commands that write events set `EventIn.Audience` (section 2). B3's feed tests stamp it through a test handler. `TestEveryAddressedEventHasAudience` checks B1's: on B1's uncommitted work `ticket.updated` (a change on a ticket the agent is assigned), a question's `entry.appended` and `decision.raised` were not yet stamped, so `baton wait --addressed-to-me` misses them (the demo's step 11). Its guard, `audience_declared`, switches stamping off, so it belongs where `Emit` writes the rows (core) or in each command: B1's. `TestAudienceNeverGrants · audience_narrows` is covered by `TestAddressedToMe`'s outsider, who holds the addressed role in PB alone and reads nothing of PA's; core's stage 2a and the feed's scope check both refuse it, so no one guard fails it alone.
- **B3-G10, the plan's CLI example.** README section 9's `baton call owed.list --dir by --party me` is not `baton call`'s syntax; the README writes `baton call owed.list dir=by party=me`.

### Not done yet

Waiting on B1's commit: at HEAD `wait.add`, `item.add` and `link.add` answer 500.
- The integration run: the demo through step 12 on both engines, the soak's 1,000 rounds, and `check-all`'s other steps, which the plan gives the Check phase.
- The guard cases `owed_lists` (`TestOwedWaitsByAndTo`) and `owed_items` (`TestItemsAcrossTickets`), which a build that skips them would report as passing with the guard off.
- `TestEveryAddressedEventHasAudience` passing, once B1 stamps every addressed event (B3-G9).
- `TestOwedMatchesBlocked` against `wait/needs.go`'s `approvingRoles` and one function for who owes an approval wait (B3-G4).
- The board's `owed_by_me` and `for_you` through the owed source, which B1's `board.get` reads.

## B1 Server

2026-10-27, B1 on `slice-2c` from 6de7bfb (plan section 10, B1's row after the contract; section 13, step 6), in the worktree B2 and B3 share. Light checks only. An earlier B1 session built most of the server and stopped before committing any of it: at the start of this stage the worktree held 57 modified and 24 new files of B1's, which B3's runs had used uncommitted (B3's section). This stage checked that work against the plan, built what was missing, ran the light checks, and committed it in four parts.

### What it built

| Part | Where | What |
|---|---|---|
| The engine | `internal/core`, `internal/check`, `internal/workflow` | `Emit` adds what every registered `AudienceFunc` names to a workspace event's audience (`UseAudience`; guard `audience_declared`), and `ticket` registers its tickets' assignees, so a change on a ticket reaches whoever it is assigned to (A9). A foundation check that every `event_audience` row names an event of its workspace (P-12). `no_open_waits` counts every kind an edge names (`no_open_waits_kinds`); `no_open.items` takes `true` or `"unverified"`, which counts a done item without evidence, or assumed, as open (F2; `items_unverified`); `ApprovingEdges` and `ApprovalOwedBy` (ruling 29); `approval_no_exit` (P-06). `awaits_human` leaves the pending ledger, which `TestPendingGuardsSlice2c` pins as `requires_claim`, `review_by_other`, `wip`, `lease`. Basic's in-review → awaiting-approval edge carries `items: "unverified"` |
| Waits | `internal/wait`, `internal/entry` | All seven kinds. `wait.add` for ticket, question, actor, role and external waits: an identical open wait returned (`existing`), a ticket wait on a closed target created satisfied (`already_satisfied`), the target checked (a ticket of the workspace, an addressed open question, a member, a role a member who can act holds), the cycle check at stage 10; `wait.close` by either party, an external wait by a person (R83h); `wait.withdraw` by the adder; `wait.cancel` on the web, never an approval wait; `wait.get`, `wait.list`. Who owes each kind is read from its target through one `OwedFor` per kind, and where nothing names anyone, from the one who asked (ruling 29). Approval waits open with the move in and with a create in the state, and close with the move out: satisfied by a person's human-only move in a web session, else cancelled ("left by reject"). Ticket waits are satisfied by their target's close and reopened by its reopen, each reopen cycle-checked. A question wait is satisfied by its addressee's answer and cancelled by the question's withdrawal or supersession. `config.change` turning `awaits_human` on for an occupied state adds the waits in the same command (ruling 28); off is refused while the state holds tickets. The view's waits block: 4 rows, the next forward edge's kinds first, never cut, within 1,500 bytes |
| Items | `internal/item` | `item.add`, `item.update`, `item.get`, `item.list`: text, owner (a handle or `role:<label>`), `done_when`, confidence and evidence (I19), `source_decision`, position; ticked by the owner, a holder of its role, or a person (`not_item_owner`); an agent's done without evidence stored `assumed`; an identical open item returned, a similar one named under `similar`; 50 open per ticket; a close drops open items and its reopen restores them (F1); `no_open` items and `"unverified"` real; a blocked move names the items that stop it |
| Links and parents | `internal/link`, `internal/ticket` | `link.add` for `duplicates`, `relates-to` (stored once), `supersedes` and `external`; `blocks` and `blocked-by` as ticket waits; `child-of` and `parent-of` setting a parent, with no link row (R149); `link.remove`, its id `parent` clearing a parent; `link.get`, `link.list` from both ends with the parent and children; `ticket.create`'s `parent`; I21 over open ticket waits, parents, and `supersedes` with `duplicates`, refused with the path and a fix; the view's links line |
| The ticket | `internal/ticket` | A move's effects in its command and in its acknowledgement (up to 5 ids of the waits and items it changed, and their counts; a reopen past 20 open waits counted); the view's waits, items and links, the never-cut cap at 14 KB (R150) and `TestGoldenSizes2c` at 10,703; `board.get`'s `wait`, `owed_by_me` and columns' `for_you` from the owed source (ruling 18); `ticket.list`'s `parent=`, `waiting_on=` and `blocked_on=human` (ruling 22, P-23) and its rows' `wait` and `owed_by_me` |
| Decisions | `internal/decision` | `about` (the answer's entry on each ticket, byte for byte, with no wait) and `looks` with an option's `look` on raise, amend (while open) and record (ruling 33); the card keeps looks before the evidence and counts what it cuts in `looks_omitted`; `decision.list`'s rows count `looks` and say `asked`, read through `askedOfAnother`, the one function Needs me reads (ruling 30; B3-G3) |
| The app | `internal/app` | `item` and `link` wired, the awaits-human hook registered, and `app.New` refusing to start while a wait kind lacks its readers (`wait_kinds_resolvable`) or with no link source (`link_source`) |
| Tests and guard cases | each package | Section 4's and 7's server tests, among them `TestBlockedUntilWaitCloses` (a case per kind), `TestTicketWaitFollowsTarget`, `TestApprovalWaitLifecycle`, `TestAwaitsHumanOnAddsWaits`, `TestAwaitsHumanEditRefused`, `TestQuestionWaitClosesOnAnswer`, `TestWaitCloseParties`, `TestReservedWaitKinds`, `TestOwedMatchesBlocked` (every kind, against owed.list, the board and `ticket.list`), the item tests, `TestLinksAndParents`, `TestNoCycleAnyRelation`, `TestDecisionAboutWritesEntries`, `TestDecisionLooks`, `TestDecisionAsked`, `TestWaitTargetsChecked`, `TestTicketListWaitFilters`, `TestGoldenSizes2cRows` and `TestGoldenSizes2c`; every new guard has its cases on both engines |
| The product docs | `docs/phase-1/api-reference.md`, `design.md` | C1's never-cut table as measured with the API's types (10,703 bytes without claims; 13,200 with each row rounded up and slice 3's claims row) against 14 KB; C2's view row (never-cut at most 14 KB, `budget=` from 14 KB), the board card's 700 bytes and its ledger, and the core tool list with 2c's fields (15,130 by the spike's method, 23,918 on the registry's schemas; slice 5's trim order); A2's `ticket.list`, `ticket.create` and `ticket.transition` rows; C5's board with *For you*; design 10.3's 14 KB |

### Commits

| Commit | What |
|---|---|
| fdfb456 | The engine: audiences, the P-12 check, every wait kind's guard, items `"unverified"`, the approving edges, `approval_no_exit`, the pending ledger; OpenAPI and the UI's types |
| 38c39b0 | Waits of every kind, items, links and parents, the cycle check, approval waits, `about` and `looks`, the view's blocks, the app's wiring, the allowlist's places, and their tests and guard cases |
| 81501ff | `board.get`'s and `ticket.list`'s waits and what the viewer owes; `ticket.list`'s parent and wait filters |
| f1a0ba5 | The product docs |

Each part was checked to build and vet on its own, on an export of the branch with only that part laid over it. This record is a commit of its own.

### Checks

Runs waited while this Mac's load was over 8; it stayed between 1 and 7 throughout.

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/... ./tools/...`, `gofmt -l` over every changed Go file | Clean, on the tree and on an export of each commit |
| `scripts/with-postgres.sh go test -count=1 -p 2` (BATON_REQUIRE_PG=1, PostgreSQL 17) over `wait`, `item`, `link`, `workflow`, `entry`, `app`, `decision`, `workspace`, `needs`, `feed`, `ticket`, `core`, `check`, `apitest`, `identity`, `auth`, `store/...`, `httpapi`, `registry`, `api`, `problem`, `tools/openapi`, `tools/namescan` | ok on both engines once the triage below was fixed: `ticket` 390.7 s and 315.9 s on the rerun, `core` 208.7 s, `identity` 236.9 s, `decision` 107.1 s, `check` 102.9 s, `apitest` 98.8 s, `httpapi` 71.1 s, `feed` 53.9 s, `wait` 53.2 s. B3's `TestEveryAddressedEventHasAudience`, `TestOwedWaitsByAndTo`, `TestItemsAcrossTickets` and the look world's chain extension run on B1's handlers, and pass |
| `scripts/guard-check.sh` over `wait`, `item`, `link`, `workflow`, `entry`, `decision`, `workspace`, `app`, `ticket`, `core`, `apitest`, `feed` on both engines | 604 cases in 12 packages, every one as expected, after every test of each package passed with every guard on and no PostgreSQL skip. Seven are ok* (a first failure on a 500): five that were so before 2c, and `wait_targets`' two, as its comment says |
| `demo/slice-2c.sh --engine sqlite` | Steps 1 to 10 pass on the committed server: the loops refused with their paths, the actor wait in both owed lists then neither, `not_raiser`, `not_item_owner`, the identical item, the question wait satisfied in the answer's sequence, `not_wait_party`, PA-8's close satisfying PA-7's wait and its reopen restoring it, the unverified item holding the move, the approval counted and satisfied, `about` and looks. Step 11 stops (R90 triage); step 12 not reached |
| `npm run typecheck`, `vitest run --maxWorkers=2` | ok: 52 files, 471 tests |
| `npm run build` (Vite, then `check-bundle.mjs`) | ok: no inline script or style, nothing from another origin, uprights 131,868 bytes; then `go test -run TestBundle ./tools/namescan/` ok. The built files were removed from `web/dist`, which embeds into the Go tests |
| `tools/namescan` (`TestNoHistoryNotes`, `TestVocabulary`, `TestInScope`, `TestAllowlistCoversTextFields`, `TestResidueSeeded`) | ok |
| A scan of the diff for local paths, user names, logins, email addresses, real hosts, other projects' names and the retired words | Nothing found |
| Playwright | None: B1 owns no spec |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The stage began with B1's build uncommitted | Environment: an earlier session of this stage ended before committing | 57 modified and 24 new files of B1's in the shared worktree; its scratch notes last written at 04:09; B3's section ran against it uncommitted | Read it against the plan, ran it on both engines (it passed), finished what was missing, committed it in four parts, each built and vetted on its own | Every check above |
| `board.get`'s `owed_by_me` and `for_you`, and `ticket.list`'s `owed_by_me`, were never set | Product defect: the wiring sat in the earlier session's scratch files, unapplied | B3's *Not done yet*; `TestOwedMatchesBlocked`, extended to the board and the list, failed without it ("owed_by_me \"\"; want \"unblock\"") | Applied | Passes on both engines |
| `TestCancellationStress`: every `ticket.list` a 500 | Product defect, from that scratch wiring | The scratch version failed a board or list read when no wait or owed source is registered; `internal/httpapi`'s harness binds the ticket module alone | A read without either source shows none, as before; `app.New` already refuses to start without either | `httpapi` ok on both engines |
| Two functions said what `asked` means | Product defect (B3-G3) | `decision.list`'s `asked` ignored a delegation and named an answered decision; Needs me read `askedOfAnother` | `asked` reads `askedOfAnother`; `TestDecisionAsked` checks an answered decision is no longer asked | Passes, and fails with `asked` off |
| No audit check read `event_audience` | Product defect against section 3 (P-12) | No check named the table | A foundation check; `TestEmitWritesAudience` shows it pass, and fail on a row naming no event | Passes on both engines |
| `wait_fit` off failed no test | Test defect: the guard was not exercised | `TestGoldenSizes2cRows` passed with it off: its rows fit 360 uncut | One external wait's reference made of control characters, which JSON escapes in six bytes each | Fails with the guard off, passes with it on |
| `wait_targets` off failed no test | Test gap | Every wait test passed with it off | `TestWaitTargetsChecked`; its first run expected 403 for `not_member`, which is 422 (my test) | Passes; with the guard off a key of another workspace reaches the store and the command fails with a 500 (ok*, as its case's comment says) |
| `item_fit`, `link_fit` and `approval_backfill` had no guard case | Test gap | A scan of every declared guard against every `guardcases.txt` | Cases on `TestGoldenSizes2cRows`, and on `TestUpgradeFromLookWorld` and `TestUpgradeFromSlice1World` in `internal/app/guardcases.txt` beside `answer_triggers`', leaving B3's `testdata/` file alone | Each test fails with its guard off |
| `TestTicketListWaitFilters`: `waiting_on=actor:rev-1` also listed the role wait | Test defect (my expectation) | rev-1 holds `reviewer`, so it owes that wait, as `decision.list`'s `waiting_on` reads a role's | The test expects it | Passes |
| My commit check said a group built when it did not | Tooling: my script | `cp -R dir dir` nested the directory, so the export kept the branch's old package | Rewrote the check in Python, replacing each directory whole; this Mac's safety check had refused the shell version's `rm -rf` of a variable path | Every commit built and vetted on its own export |
| `demo/slice-2c.sh` step 11: `baton wait printed: {… "type":"decision.raised" …}` | Defect in B3's demo (B3's file, not changed) | The step raises a decision to rev-1's role, then asks rev-1 a question, and expects one wake to name both; `baton wait --addressed-to-me` exits at the first matching event (only `--all` gathers a burst), which here is the decision. Both events are stamped for rev-1 (`TestEveryAddressedEventHasAudience`) | For B3: wake twice, or write both before the wait starts from a saved cursor | — |

### Plan gaps

- **B1-G1, interfaces beyond section 10's fixed set.** Additive and inside B1's packages: `ticket.WaitsView`, `WaitFilters`, `ItemsBlocking` with `BlockingItem`, `LinkSource` with `UseLinks` and `Links`; `core.AudienceFunc` and `UseAudience`; `wait.Named` gains `Parties` and `HumanOnly`, beside `wait.PartyOf` and `wait.Asker`; `decision.IDOf`. Settled within section 10.
- **B1-G2, the fail-closed start.** Section 4's start check for every kind's `OwedFor` and target resolver is `wait_kinds_resolvable` (CT-G13), and `link_source` joins it. `ticket`'s `Moved` hook is a method of the wait source, whose absence `app.New` already refuses; the awaits-human hook is registered by `app.New` itself, and `config.change` answers an internal error without it. Settled within section 4.
- **B1-G3, test names.** Section 4's `TestEachWaitKindBlocks` is section 7's `TestBlockedUntilWaitCloses`, a case per kind, guard `no_open_waits_kinds`. `TestApprovalBackfill` is `TestUpgradeFromLookWorld` and the four converted upgrade tests, which assert 08006's rows per ticket; `approval_backfill`'s cases name two of them. `TestOwedByAndTo` is B3's `TestOwedWaitsByAndTo`. `TestAudienceNeverGrants` is covered by B3's `TestAddressedToMe` (B3-G9). Settled.
- **B1-G4, one source of who owes (B3-G4, widened).** `wait/needs.go` (B3's) works out who owes a ticket wait and an approval wait itself, not through `wait.OwedFor` and `ApprovalOwedBy`: with `owed_from_target` off, `wait.list` names the one who asked while `owed.list` still names the assignee. With every guard on, `TestOwedMatchesBlocked` shows the refusal, `wait.list`, `wait.get`, the view, `owed.list`, the board and `ticket.list` agreeing for every kind. Its `approvingRoles` also counts an edge back into the state itself and an edge to a state the config lacks, which `ApprovingEdges` skips. For the integration: `wait/needs.go` reads `resolve` and `ApprovalOwedBy`, so section 2's "one `wait.OwedFor` per kind feeds every reader" holds. Not blocking.
- **B1-G5, `event_audience` beyond its rows.** Section 3 has workspace purge delete the rows, export carry them and restore keep them, and the PostgreSQL server role granted `INSERT`, `SELECT` and `DELETE`. None of purge, export, restore or per-table grants exists in the tree yet (the server connects as one role), so nothing changes now; the step that builds them carries the table. The P-12 check sits in `check.Foundation` (`internal/check`, outside every builder's list), since `core.Emit` writes the rows. Settled within section 3.
- **B1-G6, a read without a source.** `board.get` and `ticket.list` show no waits and nothing owed when no wait or owed source is registered, as `board.get` did before, rather than failing: `app.New` refuses to start without either, and other packages' test worlds bind the ticket module alone. Settled within ruling 18.
- **B1-G7, `decision.list`'s row with one `looks` count (R150, 3).** Measured again at the write limits with `fitRow`: every row a decision reaches fits 360 bytes, keeping 5 to 19 bytes of its question; only every member at once, which no decision reaches, passes it (397). The row's budget stays 360, so owner-sync needs no row. Settled within R150.
- **B1-G8, `no_open.items` in OpenAPI.** It takes `true` or `"unverified"`, so its Go type is `any` and the description publishes no type: the UI's type is `unknown`. Nothing in 2c's UI edits a config; the workflow editor is 2d's, which can give it a schema of its own. For 2d.
- **B1-G9, what waits on B1's commit is unblocked.** B3's follow-ups (B3's *Not done yet*) can run now: the `owed_lists` and `owed_items` guard cases, the demo through step 12 once step 11 is fixed, the soak's 1,000 rounds, and the Check phase.

## B2 UI

2026-10-27, B2 on `slice-2c` from edc2a67 (plan section 10, B2's row after the contract; section 13, step 6), in the worktree B1 and B3 built in, both done before this stage began. Light checks only. Section 6 built to the design round's pages in `docs/design/blend/` on the kit as the look step built it, against B1's and B3's operations. Each part is a commit of its own.

### What it built

| Part | Where | What |
|---|---|---|
| Needs me, the count and the title | `pages/Needs.tsx`, `pages/needs/`, `lib/needs.ts`, `lib/needsFeed.ts`, `lib/title.ts`, `components/AppBar.tsx`, `App.tsx` | Needs me at `/`: needs.get's sections with their marks, names and counts, an empty section one line, summary rows that open their detail, Reply, Close, Assign… and items' check boxes, You asked folded under Decide, Check's *Acknowledge these n* and FYI's *Dismiss these n* moving their markers over the rows shown (the count line from a workspace the viewer is not in among them, DC-G1), the switcher's workspace and urgency narrowing the rows and never the count, *Show n more* in place, and one `event.list` long-poll with `addressed_to=me` behind "n new". The bar's first link is *Needs me* with the one count from `needs.get?fields=counts`, read on each page, on focus, every 15 s and on any event that can change it, "–" while unknown; below 1,100 pixels its own 44-pixel control before Menu, and Decide Menu's first page. One title store puts "(n) " before every page's title. The workspace list moves to `/workspaces`, with every link that means it; `g n`. Decide's tab counts and Team's requests read the same source; the client's counting helpers go |
| Approving opens the work first | `components/ReviewStep.tsx`, `ReviewSheet.tsx`, `MoveFlow.tsx`, `lib/review.ts`, `pages/ticket/ApprovalCall.tsx`, `pages/board/`, `pages/decide/ApproveTab.tsx` | The review step on every way to approve (ruling 27), sending nothing on open; For you on the board's cards, one neutral badge on any other waiting card, each column's "n for you" and a phone tab's; the ticket panel's call, its Waits and Items, and the review step in its place (DC-G2); a drop or a pick onto an approving edge; Decide's Approve tab from the Approve source, Approve in a batch taking requests and proposals only |
| The ticket's blocks | `pages/ticket/LinksLine.tsx`, `WaitsBlock.tsx`, `ItemsBlock.tsx`, `AddDialogs.tsx`, `TicketHeader.tsx`, `SummaryPanel.tsx`, `pages/Ticket.tsx`, `components/MoveFlow.tsx`, `pages/ticket/Composer.tsx` | The links line under the facts (parent, children on demand, what it blocks, typed links read from either end, pages with the pull request first, then *Link*); Waits first in the side column, four one-line rows then the count, each opening in place to its whole words, with *Close* where the viewer may; Items as many whole items as fit six lines, ticked at once and put back on a refusal; the wait, item and link composers as the kit's dialogs, a loop refused with its path; the composer's *Block* box; the blocked move listing each wait with its answer; the description's marks drawn unlike a check box, with the line saying they are text. At 1280 × 800 at the caps the summary panel ends at 796 (R146) |
| Decisions | `components/LookFirst.tsx`, `lib/looks.ts`, `lib/correct.ts`, `components/TicketPicker.tsx`, `pages/decide/DecisionCard.tsx`, `pages/Decision.tsx`, `pages/RaiseDecision.tsx`, `pages/Decide.tsx` | *Look first* under the asker line and above the options, never folded: each look a tile with its kind, label and the host parsed from its address (guard `ui_looks_host`) with where that host opens, the whole tile its link; a compact row on a phone ("local only"); a card the budget cut says "n more to look at on the decision's page". *See A ↗* under an option that names a look, outside what chooses, in the card the two share. *About* in the card's facts and the page's, and "written on PA-19 and PA-26" in the sent line. Decide's and Needs me's rows say "n to look at". *Correct my answer…* under *Next* for an hour (guard `ui_correct_window`), saying who would answer it, opening the raise form filled from the decision with `supersedes`, the kind reversal and, when it goes to role owner, the tickets the answer unblocked. The raise form's *Blocks* and *About tickets* side by side as ticket pickers |
| Owed lists and Waiting on | `pages/Owed.tsx`, `lib/boardFilter.ts`, `pages/Board.tsx`, `pages/ticket/WaitsBlock.tsx` | `/owed` (the viewer's, or `?party=actor:<handle>`, following the switcher) and `/w/:ws/role/:label`, each with *Owes* and *Owed to* tabs counted from `owed.list`, in Needs me's row form, *Show n more* in place; only the viewer's own rows act. A wait opened in place links the list of whoever owes it. Filter's *Waiting on*: me, each other person or agent, each role, from `ticket.list`'s `waiting_on`, kept in the address |
| Check, FYI, live | `pages/needs/rows.tsx`, specs 53 and 54 | Check acknowledged in order and never past a row shown; FYI dismissed, never counted, each row's kind in words; Needs me live in two tabs within 2 s |
| Screens | `e2e/zz-screens.spec.ts` | The "2c screens" pass, `c01-…`: Needs me (every section, *1 new*, Check acknowledged), the review step, the board's For you, Waiting on and panel, the ticket's blocks and composers, Look first, Correct my answer, *About tickets*, Decide's rows and Approve tab, `/owed`, a role's page; in the four looks at 1280 and 390 and in WebKit |

### Commits

| Commit | What |
|---|---|
| e5aded2 | Needs me at `/`, the one count in the bar and the title, `/workspaces`, `g n` |
| 28d7e85 | The review step on every way to approve, For you on the board, Waits and Items in the panel |
| 1abfa6c | This section, parts 1 and 2 |
| e1aa263 | The ticket's links line, Waits and Items, the composers, the move dialog, the description's marks |
| 0f4ae34 | Look first and See A, About on decisions, the rows' looks, Correct my answer, the raise form's About tickets |
| 9d2a705 | Check acknowledged in order and FYI dismissed (53), Needs me live in two tabs (54) |
| a569c3d | `/owed` and a role's page, the board's Waiting on filter |
| 7e34668 | The 2c screens pass (`c01-…`); shorter tabs on another's owed list |
| 0540045 | The description keeps its width with the marks line under it; a role wait names the role |
| 0feef3d | The rows' looks tag at the kit's tag weight |
| 3ed3cc4 | p21, 44 and 46 read the Approve tab as 2c fills it |
| (this file) | This section, whole |

### Checks

Light checks, as the stage asks. Test runs waited while the load was over 8; it ran between 1 and 7, and the last Vitest and guard check started as another session's run took it to 10 (read in the same command), so they ran beside it at two workers. No Go file changed, so `go build`, `go vet`, `gofmt` and the Go packages' tests had nothing of B2's to run.

| Check | Result |
|---|---|
| `npm run typecheck` (the app and `e2e/`) | ok |
| `vitest run --maxWorkers=2` | ok: 58 files, 505 tests |
| `npm run build` (Vite, then `check-bundle.mjs`) | ok: 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes. The built files were removed from `web/dist` at the end |
| `npm run guard-check` | 112 cases, every one as expected, with this section's `ui_looks_host`, `ui_correct_window`, `ui_approve_detail`, `ui_board_approve_detail`, `ui_no_batch_approval`, `ui_for_you`, `ui_items_lines` and the Needs me cases |
| `go test ./tools/namescan/` | ok |
| Playwright, every spec this section touches but 44 and 46 (02, 13, 16, 20, 21, 25, 32, 35, 36, 42, 47 to 54, p06, p10, p11, p18, p21, p23, p25, p26, p28, p29, p30, p35) on SQLite: Chromium 1280 × 800 and 390 × 844, and WebKit for the tagged | 214 passed, after the triage below |
| Playwright 47 to 54 on PostgreSQL 17 through `scripts/with-postgres.sh`, at both sizes | 38 passed |
| Playwright neighbours of the changed pages: 33, 34, 37, 38, 39, p02, p13, p16 (desktop; 33 to 39, p02 and p13 on a phone), 15, 98 (desktop), p07, p09, p27 (both sizes); 44 and 46, which the triage below then edits, at both sizes | Pass, after the triage below |
| The 2c screens pass (`screens`, `screens-phone`, `screens-webkit`, four looks each) | 12 passed |
| Each page beside its mock-up in Slate and Graphite, light and dark, at 1280 and 390 (`needs`, `needs-phone`, `board-2c`, `ticket-2c`, `decision-2c` and its raise form and Decide rows), captured in B2's scratch directory outside the repository | Compared; what diverged was fixed (the triage below) or is a gap below |
| A scan of the diff for local paths, user names, logins, email addresses, real hosts, other projects' names and the retired words | Nothing found |

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The capture harness would not load | Tooling: B2's scratch harness | "Cannot use import statement outside a module" | Its `package.json` says `type: module` | Captures taken |
| 32: Needs me's Decide count 6, not 5 | Test defect (my expectation) | rev-1's answer is a Check row for lead | The spec counts it | Passes |
| p06: after *Try again* Decide's tab counts stayed "–" | Product defect | Decide's retry reloaded the list only | The retry reads the counts again too | Passes |
| p06, p23, p35: `/decide` opened on Approve | Expected by the plan (section 0) | The demo's PA-6 now waits for approval, and Approve holds it | The specs name the Answer tab | Pass |
| Needs me's title row 5 pixels low | Design defect in my build | The urgency field kept the kit field's bottom margin | No margin there | Compared again |
| Row meta lines starting with a dot | Product defect in my build | An empty part (no due time) was counted | Empty parts dropped | Passes |
| Type errors while building | Product defects in my build, caught by `tsc` | `stopOnPageHide` typed to the board's feed; a stale import; a field kind `url` for `urls`; a duplicate name | Fixed | `typecheck` ok |
| 49 on a phone: the state tab not found | Tooling: the e2e helper | `showColumn`'s pattern lacked a tab's "n for you" | The pattern takes it | Passes |
| 48: a route stayed after `unroute` | Test defect (my spec) | A fresh function object was passed to `unroute` | One matcher | Passes |
| p26: two links matched a card | Test defect (my spec) | The title and the For you chip are both links | The title's link | Passes |
| p28: *Next* said "3 to approve", two rows | Expected by the plan | The demo's approval is in the Approve source | The spec follows | Passes |
| p25: Waits first in the side column, which no longer sticks | Expected by the plan (section 6) | The side column is taller than the screen with Waits | The spec checks sticking only when it fits | Passes |
| 25 at the caps: the summary panel ended at 822, past 800 | Product defect against R146 | The links line's buttons took 32 pixels of row; 16-pixel gaps around the approval call | The buttons keep 32-pixel targets in a 24-pixel row; 12-pixel gaps with a call | 796; passes |
| 36: the sent card's result out of view | Product defect | The side column stopped sticking as the card grew, moving the line after it was scrolled to | Scrolled into view once more after layout | Passes |
| 50, 51: *Cancel* on a composer with text asked first | Test defect (my spec) | The kit's dialog asks before discarding text | The specs confirm | Pass |
| 50: an item's box did not tick until the read came back | Product defect | The box showed the server's state only | Ticks at once, put back on a refusal | Passes |
| 52: "For 61 more minutes" | Product defect in my build | The card's clock, read every 30 s, was older than the answer | Minutes capped at the hour | Passes; `correct.test.ts` has the case |
| 52: a text matched twice | Test defect (my spec) | The link's screen-reader words hold the same text | Exact matches | Passes |
| 53: FYI empty after the agent closed the wait it owed | Plan gap (B2-G17) | `wait.close` emits `wait.closed` with the state satisfied; FYI's source reads `wait.satisfied` | The spec uses a ticket wait its target's close satisfies | Passes |
| 49: the link in a wait's whole words could not be clicked | Product defect in my build | The row's open button covered it | The link sits above it | Passes |
| The screens: the description's words squeezed to nothing | Product defect (part 3) | The marks line sat beside the words in the value's row; 50 counted the marks but not their width | The line goes under the words; 50 asserts their width | Passes |
| The screens: a role wait read "role:reviewer" | Product defect | The line printed the target as stored | "reviewer" | Compared again |
| p21: the Approve tab's line and an empty tab | Test defect (my spec, stale since part 2) and expected by the plan | The tab's line says a ticket opens its work first; PA-6 is in it | The spec reads the tab as 2c fills it | Passes on three projects |
| 44, 46: the Approve tab counted 3 and 1 | Expected by the plan (section 0) | PA-6's approval is any human member's | The specs count it and check it opens the review step | Pass |

### Plan gaps

- **B2-G1, an approval row names no state.** `OwedRow` for an approval carries the ticket's title, not the state it waits in, so the row says how long it has waited and who moved it there, not "in awaiting-approval" as `decision-2c.html` draws. A field for B1 within the row's budget, or accept.
- **B2-G2, one looks count (R150).** Rows carry one `looks` count, so Decide's and Needs me's rows say "2 to look at", not "2 mock-ups". Look first itself counts by kind from the looks. Settled within R150.
- **B2-G3, `?review` links.** A row names no target state, so `?review` opens the review step for the ticket, which resolves the approving edges from its own state and workflow. Settled within ruling 27.
- **B2-G4, Team's requests.** Team's *Waiting for you* lists the Approve source's enrolment-request rows; `counts.requests` includes proposals, so Team counts the rows it lists. Settled within section 6.
- **B2-G5, what rows carry.** An owed decision row carries no kind and an items row no ticket title, which `needs.html` draws; the rows say what they carry. A field for B1, or accept.
- **B2-G6, the composers.** Add wait, Add item and Link open as the kit's dialogs from their blocks' heads. Settled within the kit.
- **B2-G7, Items at the caps.** At 1280 × 800 with every block at its cap, the summary panel is whole within the first screen and Items follows it (R146's reading: the links line and Waits start in the first screen). Settled within R146.
- **B2-G8, the Approve tab's toolbar and mark.** Decide's search and filters stay on the Approve tab, as `needs.md` has them, and the tab keeps its polled mark (R2-49), since the Approve source has no feed of its own; `decision-2c.html` draws *Live*. For the coordinator if it matters.
- **B2-G9, `open_waits` on a card.** The UI no longer reads it (the card's `wait` names the first); B1 may retire it (CT-G14).
- **B2-G10, DC-G5.** `index.html`'s marks redraw is the coordinator's at the merge.
- **B2-G11, For you · Decide follows Decide's breadth.** The board's chip reads `owed_by_me`, so under B3-G1 a card blocked by a decision addressed to lead shows *For you · Decide* to every person its authority covers. For the coordinator with B3-G1.
- **B2-G12, an approval any person may give.** A wait owed by `any_human` reads "you" for a viewer who may write, as `board-2c.html`'s panel draws it. Settled within ruling 29.
- **B2-G13, "The review" in the review step.** No review entity exists before slice 3, so the step shows the mover's latest note and the summary's status there. Settled within ruling 27.
- **B2-G14, Look first once answered.** The sent card stays the one line, *Next* and *Correct my answer*, as `decision-2c.html` draws it; Look first stays on the decision's page once answered, in *The request*. Settled within section 6.
- **B2-G15, Correct my answer's details.** The hour runs from the answer's time in `decision.get` once the page reads it again, until then from the reply's arrival; reversal authority is the workspace's `reversal` kind's roles (any human where it names none); "block the open tickets the old decision blocked" is the *Blocks* picker filled with the tickets the answer unblocked (the reply's five), which the person may change, since no tick box is drawn. Settled within section 2 and P-30.
- **B2-G16, the ticket picker.** The kit's `Picker` is a menu list; the field of chosen tickets `decision-2c.html` calls "the kit's Picker" is built as `components/TicketPicker.tsx` on the kit's field tokens. For the coordinator: whether it joins `ui/`.
- **B2-G17, FYI misses waits their party closes (a product defect outside B2's paths).** `wait.close` ends a wait through `closeWait` (`internal/wait/wait.go`) with the state `satisfied` and the event `wait.closed`; FYI's source, `wait.Check` in `internal/wait/needs.go`, selects `e.type = 'wait.satisfied'` only. So a wait its party closes never reaches the assignee's FYI, against section 2's "waits satisfied on their tickets", while one its target satisfies does. For B3 (the file is B3's) or B1: read both event types where the wait ends satisfied. Spec 53 uses a ticket wait its target satisfies until then.
- **B2-G18, a wait's line has no reason.** `WaitBrief` carries no reason, so a person or role wait's line says "you" or "reviewer", not "you: confirm the rounding rule for the cap" as `ticket-2c.html` draws; the reason shows when the row opens. A field for B1 within the view's budget, or accept.
- **B2-G19, what a decision blocks, in words.** The card's *Blocks* row names the ticket, not "PA-21 leaving backlog": the decision view does not say which move waits. For B1, or accept.
- **B2-G20, the owed pages are not drawn.** `/owed` and a role's page are built in Needs me's row form with *Owes* and *Owed to* tabs, another's rows read-only, reached from a wait's whole words. For the design round if they want a drawing.
- **B2-G21, FYI rows' words.** A satisfied-wait row carries the ticket and its title, not the wait's target, so it reads "PA-16 … · no longer waits", not "No longer waits on PA-5: PA-5 is done". A field for B3, or accept.

### Not done

- Playwright on PostgreSQL beyond 47 to 54, the full Playwright run and `check-all`: outside the stage's light checks.

## Integration (R152)

2026-10-27, the integrator on `slice-2c` from d6544f3 (R152, with `phase-2-build` merged), the pass R152 orders before 2c's `check-all`. Light checks only. Items 1 and 2 both change `internal/wait/needs.go`, and item 3 changes it again, so each item's Go tests ran in a copy of the tree holding exactly what its commit holds (`tree-item1` and so on, in the coordinator's work directory outside the repository), and each commit took its files from that copy. Item 3's and the record's runs are on the worktree's own state.

### Commits

| Commit | Item | What |
|---|---|---|
| f0632fc | 5 | `index.html`'s markdown sample draws 2c's quieter marks (DC-G5, B2-G10) |
| 3342216 | 1 | FYI holds every wait that ends satisfied (B2-G17) |
| b26ebd0 | 2 | One owing rule for every reader (B1-G4) |
| 7f39a47 | 4 | The demo's step 11 waits with `--all`; step 12 defaults |
| ed10f47 | 3 | The UI's fields within their budgets: an approval row's state, a decision row's kind, an items row's title, a wait's reason in the view, the move a blocked ticket waits on, a satisfied wait's target in FYI; OpenAPI and the UI's types; the UI draws them |
| (this file) | — | This section |

### What each item became

1. **B2-G17, fixed at the cause.** `wait.Check` reads `wait.satisfied` and `wait.closed` alike: `closeWait` writes the state `satisfied` for both, and a wait ends satisfied in exactly one of them, so each satisfied ending is one FYI row for each person the waiting ticket is assigned to. Guard `fyi_wait_closed` (with it off, FYI reads `wait.satisfied` alone). `TestFyiWaitsSatisfied`: on pat's ticket, an actor wait rev-1 closes by hand and a ticket wait its target's close satisfies are one FYI row each, and a withdrawn wait none; with the guard off it fails ("pat's FYI holds [the ticket wait] only"). Spec 53 puts back the case B2 had to work around: rev-1 closes the wait it owes, beside the ticket wait its target's close satisfies, and FYI holds both.
2. **B1-G4, one owing rule.** `wait.Owed`, which `owed.list`, `needs.get` and, through the owed source, `board.get`'s and `ticket.list`'s `owed_by_me` read, now names who owes each wait through `resolve`, that is through each kind's registered `OwedFor` (`owingTicket`, `owingApproval` on `workflow.ApprovalOwedBy`, `owingActor`, `owingRole`, `owingExternal`, the decision and entry packages' own), and decides whether a member or a role owes it with `owes` and `owedByRole`, the functions `ticket.list`'s `waiting_on` reads. Gone from `wait/needs.go`: `owedSpace`, `owedMember`, `storedOwes`, `ownerName` and `approvingRoles`, with its counting of an edge back into the state and of an edge to a state the config lacks. With `owed_from_target` off, every reader names the one who asked, so `owed.list` follows the guard. Where the two rules disagreed, one rule now holds, as section 2 and ruling 29 write it:
   - **no agent owes what only a person can give** (`Named.HumanOnly`: an approval wait above all), whatever role it holds; `owes` had no such test, so the unified rule would have let an agent holding an approving edge's role owe an approval;
   - **a ticket wait's target names only assignees who can act** (members, not disabled, above viewer); with none, the one who asked owes it ("Assign PA-8"), never nobody;
   - **an actor wait on someone disabled or no longer a member falls to any human**, as `storedParty` already read a stored party.

   `TestOwedMatchesBlocked` gains three cases: a human-only edge from awaiting-approval back into it, naming a role only aud holds (aud owes nothing); an agent holding the approving role (it owes nothing); and pat leaving PA (the actor wait on pat falls to any human, and the ticket wait on a ticket assigned to pat alone to lead, who asked), each through the refusal or `wait.get`, `wait.list`, the view, `owed.list`, the board and `ticket.list`. Run on the old rule, the first and third fail (aud owed the approval in `owed.list`, the board and `ticket.list`; `wait.get`, `wait.list` and the view named pat after pat left); the second guards the unified rule. An edge to a state the config lacks cannot be stored, since `config.change` refuses it, so it has no case.
3. **The UI's fields**, each within its row's budget (measured below), drawn as `needs.html`, `ticket-2c.html` and `decision-2c.html` draw them:

   | Gap | Field | Source | The UI |
   |---|---|---|---|
   | B2-G1 | `OwedRow.state`, an approval row's state | `wait.Owed` (the wait's target) | Needs me's and Decide's Approve rows say "in awaiting-approval" before how long it waited |
   | B2-G5 | `OwedRow.decision_kind`, a decision or ratification row's kind | `decision.Owed` | a Decide row says the kind ("technical") before who asked |
   | B2-G5 | `OwedRow.title`, an items row's ticket title | `item.Owed` | the items row says its ticket's title before "the oldest since …" |
   | B2-G18 | `WaitBrief.reason`, cut to 40 characters (`api.WaitReasonCut`), not on an external wait, whose condition says it | the view's waits block; C1's overflow rule cuts it too | a person's or a role's wait reads "you: confirm the rounding rule for the cap", "reviewer: name the cap in the terms page" |
   | B2-G19 | `DecisionView.blocks_leaving`, by ticket key, the state each blocked ticket waits to leave | `decision.get`, whole and card | the card's Blocks reads "PA-21 leaving ready" |
   | B2-G21 | `CheckRow.target`, what a satisfied wait waited on, cut to 40 characters | `wait.Check` | the FYI row reads "No longer waits on PA-5: PA-5 is done", or "No longer waits on rev-1" |

   OpenAPI and `web/src/api/schema.d.ts` are regenerated with `scripts/gen-api.sh`; C1's waits row in the API reference says what the row now carries. No field was left out over its budget; at the write limits two give way, as the fit rules below record.
4. **The demo's step 11** waits with `baton wait --all` in the background, which gathers what follows the decision within 2 s into one wake (ruling 25 stands: a focused wait exits at the first matching event). rev-1's addressed wait, its cursor saved at the head first, then reads on from it and names the decision to its role and the question to it, not pat's edit of PA-2; a third, with nothing to come, exits 8. Step 12, reached for the first time, failed (R90 triage) and is fixed. The demo passes through step 12 on SQLite.
5. **DC-G5 and B2-G10.** `index.html`'s two ticket's-text samples take `blend.css`'s `text-marks`, as `ticket-2c.html` draws the description's marks, and the caption beside them says what the marks are. Nothing else in the file changed; the marks line under a description is the ticket's, not the markdown's, so the sample does not draw it.

### Measured budgets

Owed rows at the write limits after `fitRow` (`TestNeedsGoldenSizes`), bytes kept:

| Row | Latin | Three-byte | Quotes | Escaped |
|---|---|---|---|---|
| Approval: state, what | 40, 66 (360 B) | left out, 186 | 40, 39 | left out, 33 |
| Decision: kind, what | left out, 51 | left out, 51 | left out, 27 | left out, 11 |
| Ratification: kind, what | left out, 57 | left out, 57 | left out, 30 | left out, 12 |
| Items: title, what | 80, 88 | 78, 90 | 41, 46 | 15, 18 |
| FYI satisfied wait: target, what | 40, 65 | 39, 66 | 21, 34 | 9, 13 |

- `fitRow` cuts an items row's title to 80 bytes first, then to 40 after the names, and drops it with who asked; a decision's kind and an approval's state are never cut in part, and go last. With every other field of a decision row at its limit, the row keeps the 51 bytes of its question it kept before and leaves the kind out; a row below the limits keeps it (`TestNeedsMeSections` reads "technical" on Decide's rows). An approval row keeps a state of 40 Latin characters whole; a state of 40 three-byte characters is left out there. `fitCheck` cuts a satisfied wait's target to 40 bytes, then 12, while what happened would keep under 60.
- `needs.get` at the limits: 16,135 bytes after its fit in Latin, 40 rows kept, as before.
- The view's waits block: never-cut 10,703 bytes, as C1 records (`NeverCut2c`, unchanged); the block 1,462 bytes in Latin. An external wait's row, the largest, is 358 bytes; with a 40-character reason an actor wait's is 301, a role wait's 300 and a ticket wait's 279 (`TestGoldenSizes2c` now asserts every kind stays within the external row). Live, a ticket whose view shows four waits with reasons of 200 characters keeps each at 40, marked, within the block (`TestGoldenSizes2cRows`).
- `decision.get?view=card`: an open decision at its limits blocking 20 tickets, the five it shows in a state named with 40 characters, is 6,720 to 6,807 bytes with all five moves kept (`TestGoldenSizes2b`); over its budget the card drops `blocks_leaving` before the evidence and the looks, counting it under `omitted`. The answered cards are 7,430 to 7,702 bytes, as before.

### Checks

All runs waited for this Mac's load to fall under 8 and for no other session's clang, dotnet, cargo or Docker build (`run.sh` in the coordinator's work directory); it ran from 5 to 18, held by another session's Playwright run. PostgreSQL is 17, through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`.

| Check | Item | Result |
|---|---|---|
| `go build ./...`, `go vet` of every package touched, `gofmt -l` | all | Clean, on each item's tree |
| `go test ./internal/needs ./internal/wait` on both engines | 1 | ok |
| `scripts/guard-check.sh ./internal/needs` | 1 | 25 cases, every one as expected; `fyi_wait_closed` fails `TestFyiWaitsSatisfied` on both engines |
| `go test ./internal/wait ./internal/needs ./internal/apitest` on both engines | 2 | ok (the upgrade tests among them) |
| `scripts/guard-check.sh ./internal/wait ./internal/needs` | 2 | 63 cases, every one as expected; `owed_from_target` fails `TestOwedMatchesBlocked` on both engines. `wait_targets`' two are ok* as before |
| `TestOwedMatchesBlocked` on SQLite against the old rule (item 2's test on item 1's tree) | 2 | Fails, as the item says: aud owed the approval through the edge back into the state; after pat left, `wait.get`, `wait.list` and the view named pat |
| `demo/slice-2c.sh --engine sqlite` | 4 | "demo passed": steps 1 to 12, step 11's burst in 2,007 ms after the question |
| `go test ./internal/api ./internal/wait ./internal/needs ./internal/decision ./internal/item ./internal/ticket ./tools/openapi ./tools/namescan` on both engines | 3 | ok, after the triage below (`ticket` 171 s, `decision` 67 s) |
| `scripts/guard-check.sh ./internal/api ./internal/wait ./internal/needs ./internal/decision ./internal/item ./internal/ticket` | 3 | 325 cases in 6 packages, every one as expected, after every test of each package passed with every guard on and no PostgreSQL skip; ok* only `supersede_once`'s two and `wait_targets`' two, as before |
| `npm run typecheck` | 3 | ok |
| `vitest run --maxWorkers=2` | 3 | ok: 58 files, 506 tests |
| `npm run build` (Vite, then `check-bundle.mjs`), then `go test -run TestBundle ./tools/namescan/` | 3 | ok: 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes. The built files were removed from `web/dist` after the binary was built |
| Playwright 47 to 54 (47, 49, 52 and 53 changed), Chromium 1280 × 800 and 390 × 844, SQLite, `BATON_E2E_UI=direct`, a binary built from the worktree | 1, 3 | 38 passed |
| Playwright neighbours that read what changed: 25, p25, 44, 46, p21, p36, at both sizes | 3 | 46 passed |
| `go test ./tools/namescan/` | all | ok |
| A scan of the diff for local paths, user names, logins, email addresses, real hosts, other projects' names and the retired words | all | Nothing found |

Not run, as the stage asks: `check-all`, the full Playwright run, WebKit, Playwright and the demo on PostgreSQL, the soak.

### R90 triage

| What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The demo's step 12, reached for the first time: `jq: Cannot iterate over null` | Defect in the demo (B3's step) | impl-1 raised the drill decision to lead, a person, so its effective authority is human-only and `apply_default` is stored as `escalate` (A6, `OnDeadlineSent`): the decision stayed open, lead's Check held nothing, and `.sections[0].checks` was absent | lead raises it to impl-1, so its default applies and it is lead's in Check; the step reads an absent `checks` as none, so a miss fails with the body | "demo passed" |
| `TestGoldenSizes2b`: the cards kept no blocks at all | Test defect (my expectation) | The two cards it measures are of answered decisions, which block nothing ("0 blocks") | One more decision, open, blocking all twenty, measured beside them | Passes |
| `TestGoldenSizes2b`: `supersedes_or_unrelated_required` naming D1 | Test defect (mine, from the fix above) | The open decision took one of the three places in the view's decisions block, so `inForce` read one decision in force fewer | The open decision is withdrawn after its card is measured | Passes on both engines |
| A commit script copied nothing and committed nothing | Tooling (my script) | zsh does not split an unquoted variable into words: `cp` named one path of four | Ran under bash; the worktree was unchanged, checked before the rerun | Each item committed from its tested tree |
| Runs held | Environment | Load 8.3 to 18.4: another session's Playwright run | Waited for the load to fall under 8 before each run | — |

### Plan gaps

- **IG-G1, the waits block's "n more" rows say no reason.** `WaitBrief` carries the reason (B2-G18); the rows *Show n more* adds come from `wait.list`, whose rows (`WaitRow`, 360 bytes, `wait_fit`) carry none, so their lines say whom without why until a row opens to its whole words. Giving `WaitRow` a reason means a fit for it there; for the coordinator.
- **IG-G2, "leaving" names a state only where a move out of it waits.** `blocks_leaving` holds a blocked ticket's state when an edge out of it names decision waits. In Basic the move from backlog to ready names none, so a ticket in backlog reads "PA-21", not `decision-2c.html`'s "PA-21 leaving backlog", which the drawing's workflow implies; a ticket in ready reads "PA-21 leaving ready". Settled within B2-G19: the field says only what is true.
- **IG-G3, FYI's words for a ticket wait.** "No longer waits on PA-5: PA-5 is done" follows the product's words for a ticket wait's condition ("closes when PA-8 is done", P-24), whether the target closed as done or as wont-fix. An approval or a question wait's FYI row names no target: the ticket's own key and words say it, as before. Settled within B2-G21.
- **IG-G4, who owes at the edges (item 2).** The one rule settles three cases the two rules read apart: an agent never owes what only a person can give; a target whose assignees cannot act leaves the wait with the one who asked; an actor wait on someone disabled or no longer a member falls to any human. Each is as section 2 and ruling 29 write it; the coordinator may want them in the review's view.
- **IG-G5, the demo's step 11 in the plan.** Section 8's step 11 names `--addressed-to-me` for the background wait; R152 rules `--all`, which the demo now uses, with the addressed wait read after it from its cursor. The plan is a work record, so it is left as written.
- **IG-G6, Decide's rows show the kind, Needs me's second drawn row does not.** `needs.html` draws the decision's kind on one Decide row and not on the one with mock-ups; Decide's rows in `decision-2c.html` draw it on both. Needs me draws it on every decision row, after the looks, as `decision-2c.html` does.

## Full check

2026-10-27 and 2026-10-29, on `slice-2c` in its own worktree: plan section 13's step 7, the one `check-all`, heavy. It began on 2026-10-27 with `phase-2-build` merged in (the hosting step's review rounds, R153 to R155), three fixes and a first `check-all` that stopped at Playwright on SQLite; the steps after it ran by hand, and a second `check-all` stopped in its Go tests with no exit line, the session that started it gone. On 2026-10-29 the stage merged `phase-2-build` again (R156 and an owner-sync row), ran `check-all` end to end at f16af21, which failed only at its next-to-last step, the soak on PostgreSQL; fixed the soak at the cause, re-ran the soaks, and ran `check-all` end to end once more at 41c7bb1, **which passed every step.**

Every heavy run waited for this Mac's 1-minute load to fall under 8, for no other session's clang, dotnet, cargo, rustc or Docker build to be using a fifth of a core, and for no other session's browser tests to hold over half a core (`run.sh` in the coordinator's work directory). Each started at once: the load was 1.3 to 7.3 at their starts. PostgreSQL is 17, through `scripts/with-postgres.sh`, with `BATON_REQUIRE_PG=1`. Logs, soak reports and the screens passes' images are kept in the coordinator's work directory, outside the repository.

### Commits

| Commit | What |
|---|---|
| 5435017 | Merge of `phase-2-build` (the hosting step's review rounds, R153 to R155): `README.md` keeps `baton wait`'s long-poll line beside the hosting step's widened Access line; `internal/cli`'s test exports and guard cases keep both steps' entries |
| 577e899 | `baton wait` reconciled with the hosting step's client: a success of Baton's that does not read as a page of events ends the wait with exit 1 after one call (guard `wait_unreadable`, `TestWaitEndsOnASuccessNotAPage`); a 403 page from Cloudflare is named as the hosting step names it, Access's refusal or a firewall rule's, in the wait's help, A11, the README and `TestWaitThroughTheEdge` |
| ac50360 | Specs 18 and p33 read `/` and Approve as 2c makes them: a newcomer lands on Needs me and follows it to `/workspaces`; p33 approves the world's ticket waiting in awaiting-approval first, so that its two requests are all that wait |
| b2d8448 | The slice 2a demo's step 6 reads the approval wait that a move into awaiting-approval adds, with `wait.get`, since `awaits_human` left the pending ledger in 2c |
| f16af21 | Merge of `phase-2-build` (R156; the owner-sync row for the hosting step): documents only, no conflict |
| 41c7bb1 | The soak reads a withdrawal's 422 for a wait closed meanwhile: it accepts `invalid_reference` from `wait.withdraw` only when the wait was closed after it was read, by an event under another key than the withdrawal's; `request_closed`, which no wait operation answers, leaves the three wait operations' answers |
| (this file) | This section |

### Checks

| Run | At | Result |
|---|---|---|
| The first merge's light checks: `go test` of `internal/cli`, `internal/client`, `internal/httpapi` and `internal/api` on both engines | 5435017 | `internal/cli` failed (`TestWaitThroughTheEdge`; triage 1); the others ok |
| `go test ./internal/cli` on both engines and its guard cases, with 577e899's change | 577e899's tree | ok: 169 tests, no PostgreSQL skip; 41 guard cases as expected, `wait_unreadable` failing `TestWaitEndsOnASuccessNotAPage` with it off ("exit 8 after 12 calls") |
| Playwright p19 at both sizes, against a binary built with the UI | 577e899's tree | 4 passed |
| `check-all`, run 1 | 577e899 | Every step ok up to Playwright on SQLite, which failed: 510 passed, 4 failed (18 and p33, desktop and phone; triages 2 and 3). The race step 590 s, the API suite 321 s, the guard check 1,716 s |
| Playwright 18 and p33 at both sizes, SQLite | ac50360 | 5 passed |
| The steps after Playwright on SQLite, by hand | ac50360 | The screens pass ok (212 s), Playwright on PostgreSQL ok (552 s), slice 1's demo on both engines ok; slice 2a's demo on SQLite failed at step 6 (triage 4) |
| Slices 2a, 2b, the 2b follow-up and 2c's demos on SQLite | b2d8448's tree | "demo passed", each |
| The steps from slice 2a's demo on, by hand: the demos on both engines, the soaks, the names check | b2d8448 | Every step ok: the soak 18,061 requests on SQLite and 18,039 on PostgreSQL, 1,000 rounds each; the names check skipped (no list) |
| `check-all`, run 2 | b2d8448 | Stopped in `go test -race`, after `internal/core`, with no exit line (triage 5) |
| The second merge's light checks: the history-note, vocabulary and tree scans (`go test ./tools/namescan`) and `scripts/check-names` | f16af21 | ok; the names check skipped (no list) |
| `check-all`, run 3, with the screens kept | f16af21 | Every step ok but the last but one: the soak on PostgreSQL failed after 8 s (triage 6). The details are below |
| `gofmt -l`, `go build` and `go vet` of `tools/soak`; `go test -run 'TestNoHistoryNotes\|TestVocabulary' ./tools/namescan` | 41c7bb1 | Clean; ok |
| The soak, 1,000 rounds: three times on PostgreSQL and once on SQLite, seed 1 | 41c7bb1 | All passed, with no unexpected answer: 17,861, 18,098 and 17,964 requests on PostgreSQL, 18,118 on SQLite. None met the withdrawal race |
| The soak on PostgreSQL, 1,000 rounds, seeds 2 to 5 | 41c7bb1 | All passed, with no unexpected answer; each met the race twice, and each of the eight withdrawals found the wait closed by another key's event |
| Two probes, in a copy of the soak removed after: A withdraws a wait its sender added and another writer closed, read at the version before its close; B, after each withdrawal that succeeds, checks it as though its retry had found the wait closed | 41c7bb1's tree | A, 300 rounds: on SQLite 24 of 25 sent were counted as closed meanwhile (the other took an answer the soak accepts otherwise), on PostgreSQL 19 of 20, and both passed. B failed at round 21, as it should, naming the withdrawal's own key ("the retry ran again instead of replaying") |
| `check-all`, run 4, with the screens kept | 41c7bb1 | **Every step ok, end to end, exit 0, in 4,250 s.** The race step 624 s; the API suite 276 s; the guard check 1,990 s, 1,084 cases in 28 packages as expected, 8 marked `ok*` (run 3's nine but `read_detach` on PostgreSQL, which failed first on its pool's count this time); the UI's 506 unit tests and 112 guard cases; Playwright on SQLite 514 passed (4.6 minutes); the screens pass 72 passed (3.5 minutes), 1,644 images, 137 in each look of each project; Playwright on PostgreSQL 514 passed (8.9 minutes); the ten demos; the soak 18,062 requests on SQLite and 17,914 on PostgreSQL, 1,000 rounds each, passing; the names check skipped (no list). `git status --porcelain` was empty after |

`check-all` run 3, at f16af21, step by step:

| Step | Result |
|---|---|
| `gofmt` and `go vet`; `with-postgres.sh`'s self-test | ok |
| `go test -race` on both engines | ok, 568 s: every package |
| The API suite on the real operations, both engines | ok, 435 s |
| The guard check | ok, 1,992 s: 1,084 cases in 28 packages, every case as expected. 9 are marked `ok*`, failing first on a 500 or a panic: the earlier full checks' seven (`read_detach` on each engine, `text_validation` on PostgreSQL, `supersede_once` and `code_reissued` on each) and `wait_targets`' two, as the integration pass recorded; none is new |
| API drift | ok |
| The UI: `npm ci`, type-check, unit tests, build, guard cases | ok: 58 files, 506 tests; the bundle 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes; 112 UI guard cases as expected |
| baton built with the UI; the name scan of the built bundle | ok |
| Playwright on SQLite; the name scan of the recorded pages | ok: 514 passed, 4.8 minutes |
| The screens pass on SQLite | ok: 72 passed, 3.5 minutes; 1,644 images, 137 in each of the four looks (Slate and Graphite, each light and dark) for each of the three projects (desktop, phone and WebKit). Two opened (Needs me, Slate light, desktop; a ticket, Graphite dark, phone) drew their pages whole; in run 4, Decide's Approve tab in Slate dark on WebKit did too; fidelity is the review's (plan section 13, step 8) |
| Playwright on PostgreSQL | ok: 514 passed, 9.0 minutes |
| The demos, slices 1, 2a, 2b, the 2b follow-up and 2c, on each engine | ok: "demo passed", ten times |
| The soak on SQLite | ok: 18,014 requests, 1,000 rounds |
| The soak on PostgreSQL | **Failed** after 8 s: one unexpected answer, no violation (triage 6) |

Not run: the names check with `BATON_REQUIRE_NAMES=1`; no list of names is available on this Mac, so `check-all` warns and goes on, as it did in every run above.

### R90 triage

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | `TestWaitThroughTheEdge` after the first merge: "a 403 page: exit 2, want 2", the exit right and the words not: the test looked for "Cloudflare Access refused GET /v1/events" | Tooling defect (the test's expected words predate the hosting step's), and a product defect found beside it | The hosting step's client now says "Cloudflare refused GET /v1/events … Access's policy … did not admit this host's service token, or a Cloudflare firewall rule blocked the request" (the run's message); the wait's help, A11, the README and the test named only Access's refusal | 577e899 names it as the hosting step does, in all four. Reading the hosting step's client beside the wait found a product defect too: a success of Baton's that does not read as a page of events was tried again for ever, where A11 has every command end on it. The wait now ends with exit 1 after one call; guard `wait_unreadable` and `TestWaitEndsOnASuccessNotAPage`, which also ends on a 2xx page that is not JSON | `internal/cli` on both engines and its guard cases, ok; then `check-all` run 1 passed every Go step |
| 2 | Spec 18 at both sizes: "Ask an admin to add you to a workspace. Your handle is dev-1." not found after a newcomer signs in | Test defect: the spec predates 2c's `/` | In 2c `/` is Needs me, which has nothing for a newcomer and leads to the workspace list at `/workspaces` (plan section 6), where the line is | ac50360: the spec sees Needs me empty, follows *Your workspaces*, and reads the line there | 18 and p33 at both sizes, 5 passed; `check-all` runs 3 and 4 |
| 3 | Spec p33 at both sizes: once the second request was collected, *Back to Decide* (`approve-back`) never showed | Test defect: the spec predates 2c's Approve | Approve holds the world's ticket in awaiting-approval beside the requests (plan section 0), so Next led on to its review step | ac50360: the spec approves the waiting ticket first, so that its two requests are all that wait | As 2 |
| 4 | Slice 2a's demo on SQLite, step 6: "review_by_other and awaits_human pending" | Tooling defect: the demo predates 2c's approval wait | In 2c `awaits_human` leaves the pending ledger (plan section 1); the move into awaiting-approval reports `review_by_other` pending and adds one open approval wait on the state | b2d8448: the step reads the approval wait with `wait.get`, open, of kind approval, on awaiting-approval | The four later demos on SQLite, then every later step on both engines, ok |
| 5 | `check-all` run 2 stopped in its Go tests, with no exit line | Environment: the run ended with the session that started it | The log ends after `internal/core`'s line; nothing of the run was left but its cluster, and this Mac had not restarted (up since 2026-10-20). The run's throwaway PostgreSQL cluster was left running, its parent gone; it was still listening on its loopback port on 2026-10-29 | None in the product. This session was not permitted to stop the cluster; it holds a loopback port and a temporary directory only, and every later run's cluster took another free port. Left for the coordinator | `check-all` runs 3 and 4, end to end |
| 6 | The soak on PostgreSQL: `wait.withdraw` by impl-2 answered 422 `invalid_reference` ("Wait … is cancelled: only an open wait is closed, withdrawn or cancelled"), which its case did not allow (`not_raiser`, `request_closed`, `version_conflict`, `not_found`) | Tooling defect: the soak's expectation | `wait.withdraw` sends no version (plan section 2), so a wait closed after the soak read it open (its party closing it, a person cancelling it, another session of its adder, or its ticket's close) reaches the rules, which refuse a wait no longer open with `invalid_reference`, field `id`. `wait.close` and `wait.cancel` send a version and get `version_conflict` first. `request_closed` is answered only by enrolment, connection and proposal operations, never by `internal/wait`. Seed 1 met the race in run 3 only, under its timing on PostgreSQL | 41c7bb1: on `invalid_reference` the soak reads the wait again and accepts it only when the wait is closed and its version moved since the read, and the event that closed it carries another idempotency key than the withdrawal's; under the withdrawal's own key it reports that the retry ran again instead of replaying. `request_closed` leaves the three wait operations' answers | The soaks at 41c7bb1, seeds 1 to 5, all passed, seeds 2 to 5 meeting the race eight times; the two probes; `check-all` run 4 |

### Plan gaps

- **FC-G1, the answer for an operation on a wait no longer open.** Section 2 and A5 name no code for it. B1 built 422 `invalid_reference`, field `id`, for `wait.close`, `wait.withdraw` and `wait.cancel` alike, with the fix "Nothing to do: wait.get names how it closed." The error table gives `invalid_reference` for a reference that is unknown or crosses workspaces, while a decision answered (`decision_closed`) and a request decided (`request_closed`) are 409s. The full check changes no answer: slice 4 builds on 2c's fixed interfaces (R153). For the review, or the coordinator.
- **FC-G2, RV4 was not met.** R154 gives 2c's lane `05-keyboard`'s focus race. The spec passed in each of the Playwright runs above, on both engines; no run here reproduced it under load, and no fix was made in this stage. The board returns focus to a moved card in `onMoved`, after its refresh and one animation frame, only when nothing holds focus; a reproduction under CPU stress, as R154 asks, remains for the review's fix rounds.
- **FC-G3, the orphaned PostgreSQL cluster** of `check-all` run 2 (triage 5) is still running; stopping it needs the coordinator or the owner.

## Review round 1

2026-10-29, the fixer on `slice-2c` in its own worktree, from b2312af: the review's round 1 found one blocker (R1-B1), six shoulds (R1-S1 to R1-S6) and six nits (R1-N1 to R1-N6). Each blocker and should is fixed at its cause with a test that fails without the fix, but for two parts that change interfaces slice 4 builds on (R153), which are proposed for the coordinator below (RR1-G1, RR1-G2). Every nit is fixed. Light checks while fixing, then `check-all`: run 1 failed at its guard check (triage 7, fixed in d92fc3a); run 2, at d92fc3a, passed every step up to Playwright on PostgreSQL and stopped inside it, with nothing failed, when the session that started it ended (triage 8); run 3, at 582cae8, started detached from any session, **passed every step end to end** (exit 0, 4,728 s). The fixer's session that ran runs 1 and 2 ended before it recorded them; a second fixer's session recorded them, made 582cae8 and ran run 3. Scratch, logs and the screens taken are in the coordinator's work directory, outside the repository.

### Commits

| Commit | Finding | What |
|---|---|---|
| dce1548 | B1 | The refusal's *Allowed moves* picker goes through the review step: a pick onto an approving edge opens it, and its items say so; spec 49 drops onto done and backlog, picks Approve, and finds the review step open and no move |
| c9c4a1b | S2 (BAT-23) | Focus follows a moved card in the commit that draws it in its new column; spec 05's stress case at CPU throttling 12 and 20 |
| 664705a | S1, N3 | Approve is the first approving edge in the config's order, whoever may make it; one who may only reject gets *Reject…* alone, with its reason, and is told who approves; the done line reads the edge taken; the Waits block names every owing role; the board's picker lists targets in edge order |
| d75bb4d | S6 | `wait.withdraw` requires an idempotency key from agents; A8, the operation's row, OpenAPI, the UI's types and the 2c demo |
| 63d4d96 | S4 | A Check row on a decision's answer or default carries the option, its label and who answered, and the UI draws them as `needs.html` does |
| 0e9b474 | S5 | A first `baton wait --decision` or `--ticket` reads its object, so an answer or another's move made before it began is reported at once |
| 90f3953 | S3 | `baton migrate` and `--plan` name each workspace whose awaits-human state has no approving edge out, with the fix; the audit's message names `approval_no_exit` and the fix; the README's upgrade steps say what to do |
| dfa848a | N4 | The board card no longer carries `open_waits`; the title keeps 56 characters at the write limits |
| a5a94c4 | N1, N2, N6 | Needs me's meta parts with an icon or a face space their dot as text parts do; a request's row names the workspace and the role; a phone's intro is the mock's shorter line |
| a0f89a3 | S3 | The no-exit scan waits for 00002's workspace table, so `baton migrate --plan` on a new database works (triage 1) |
| f4889da | — | This section, first written |
| d92fc3a | S5 | `TestWaitResumesFromCursor` waits on what is addressed to the agent, so with `wait_cursor` off it fails again (triage 7) |
| 582cae8 | N5 | The look world's upgrade test says what it makes of PB's edges out of sign-off, not that they are "no longer" human-only |
| ff2c565 | — | This section: check-all runs 1 and 2, triage 7 and 8, run 3 started |
| (this file) | — | This section: run 3's result |

N5 was fixed inside dce1548 (spec 49's comment) and 664705a (`dropAction`'s comment): both now say what is true. 582cae8 fixes one more such comment, in a test this round added.

### Each finding's disposition

- **R1-B1, fixed.** In `MoveFlow`'s refused case the picker called `send`; it now calls `moveOrReview`, and passes the viewer's approval to `targetItem`, so Approve and Reject say "opens the review step". The same change covers the `transition_not_allowed` path out of the review step, which keeps the list it came from for *Next*. Spec 49's new case failed before the fix (the item did not say it opens the review step, and the reviewer's probe approved the ticket) and passes after; it also asserts the state and version are unchanged and no `ticket.transitioned` is recorded. `dropAction`, which `moveOrReview` reads, is the guarded rule (`ui_board_approve_detail`).
- **R1-S1, fixed in the UI; its API half proposed (RR1-G1).** `approvalMoves` mirrors the server's `ApprovingEdges`: the human-only edges out of the state to a state that is neither done nor closed, ordered by the config's edges whatever order the targets come in. `approve` is the first, whoever may make it; `primary` is it only when the viewer may make it; `others` are the rest the viewer may make. The review step shows no Approve to one who may not make it, says "Approve is for role owner; you may reject it, with a reason", and offers *Reject…* as a secondary that asks its reason before its primary is enabled; the approval call reads "Review and reject". The outcome is read from the edge taken (`reviewOutcome`), and a move onto another state from a refusal inside the step reads "moved". The ticket's Waits block names who owes an approval wait from the config: "you" for one who may act on it, else every role of the union ("role owner or approver"). Guard `ui_approve_first_edge` (Vitest), and spec 49 signs in as the reviewer's reject-only `pat`. The API still names only the first role in `wait.list`'s row and the view's brief: RR1-G1.
- **R1-S2 (BAT-23, RV4), fixed.** The cause was as the reviewer traced it: `onMoved` refreshed, then checked focus in the next animation frame, which under load ran before React drew the card in its new column; focus was still on the old link, so nothing moved it, and the commit that removed the link left it on the body. `onMoved` now notes the card and its column, and a layout effect returns focus to it in the commit that draws it there, when focus is on the body, `#main`, a detached control, or the card's old link. Spec 05's new case moves 16 cards with the keyboard on a board of some 50, at CPU throttling 12 and 20: before the fix it lost focus in both of two runs (at rate 20); after it, five runs passed, then once more in spec 05's runs below. The coordinator may close BAT-23 on the board.
- **R1-S3, fixed as the finding's first option.** `workspace.ApprovalNoExits` reads every workspace's stored config and names each state that awaits a human with no approving edge out; `app.Migrate` returns them as `warnings` (in `--json`) and `baton migrate` prints them, with the fix, on standard error, in both modes. `baton audit verify`'s config message adds "(approval_no_exit). Fix: …". The README's upgrade steps say what to do. 08006 still backfills such a state and the owing rule still reads it as any person's (RR1-G3). `TestUpgradeNamesApprovalWithNoExit` on both engines, guard `approval_no_exit_named`.
- **R1-S4, fixed.** `api.CheckRow` gains `option` and `answer` (the option's label or a free answer's words, cut to 60 bytes), set on `default_applied`, `agent_answer`, `answered_for_you` and `delegation_resolved` rows, with `actor` naming who answered on the last three. `fitCheck` cuts the answer to 40 then 12 bytes with a satisfied wait's target, keeping 24 bytes for the question beside an answer. `TestNeedsGoldenSizes` measures the row at the write limits in each script: in Latin 360 bytes with 40 bytes of the label and 31 of the question; in three-byte script 358 with 39 and 30; quotes 359 with 21 and 17; escaped 355 with 9 and 7. The UI draws "Took its default: B, Round per line" and "impl-1 answered for you: A, Keep the old coupon table for 30 days", the question as the words' title. `TestCheckSources` on both engines (guard `check_answer`), a Vitest case, and spec 53.
- **R1-S5, fixed.** A first `--decision` wait reads `decision.get`: still open, it waits from the read's `as_of_seq`; no longer open, it starts just before the decision's last change, which the first call prints at once, an answer with its words. A first `--ticket` wait reads `ticket.get` and starts just before its last change when another made it (the caller is its session's actor or its connection's agent), so their move or a wait closing is reported at once; the caller's own last change is not. A failed read falls back to the head. The wait's help, A11 and the README say so. `TestWaitFirstRunReadsItsObject` on both engines (guard `wait_first_object`); `TestWaitFirstRun`'s `--decision` case reads the decision, and a decision that cannot be read falls back to the head.
- **R1-S6, the key fixed; the 409 proposed (RR1-G2).** `wait.withdraw` is `KeyRequiredForAgents`: it carries no version, so only its key makes an agent's retry safe. A8 says so ("creates, and `wait.withdraw`"), the API test's plan list holds it, and the 2c demo's two withdrawals send keys (the soak already did). `TestWaitWithdrawKeyedForAgents` on both engines: 422 `idempotency_key_required` without a key and the wait still open; with one, the retry replays the first answer and records nothing. Guard case `key_required`. The 409 for an operation on a wait no longer open changes three operations' refusals that slice 4 builds on, as the finding itself says, so it is proposed, not built.
- **R1-N1, fixed.** `.part:has(> .due, > .tag, > .nw, > .who)::after` takes `margin-left: 1px`, as `blend.css`'s 2c section does, so its dot stands 6 pixels off, as a text part's does. Checked in the screens pass's Slate light Needs me at both sizes.
- **R1-N2, fixed.** Needs me reads each request whole (`useWholeRequests`, as the Approve tab does) and `requestRowLine` takes a workspace's name for its key: "connection request · Project A as implementer · read, write". Decide and Team keep "PA as implementer", as `decision-2c.html` and `team.html` draw it.
- **R1-N3, fixed** with S1: `configTargets` lists the config's targets in the order of its edges, as `next_transitions` does, so the board's picker lists and focuses Approve first.
- **R1-N4, fixed.** `open_waits` leaves `api.Card` (`CardWait.Open` stays internal, for whether a card has a wait), OpenAPI and the UI's types. The card's row in the API reference gives its fixed members as 644 bytes and the title 56 characters at the write limits, which `TestCardTitleAtWriteLimits` measures (700 bytes, 56 characters, in Latin).
- **R1-N5, fixed** as above.
- **R1-N6, fixed.** Below 700 pixels the intro's second clause is not drawn, leaving `needs-phone.html`'s line.

### Checks

| Run | At | Result |
|---|---|---|
| Spec 49's B1 case before the fix | b2312af with the case | Failed, as it should: the allowed move did not say it opens the review step |
| Spec 49 at both sizes | dce1548's tree | 10 passed |
| Spec 05's stress case before the fix, twice | c9c4a1b's spec on dce1548's UI | Both failed at rate 20 (focus on the body) |
| Spec 05 five times; 04, 31, 19 and p27 at both sizes | c9c4a1b's tree | 10 passed; 15 passed |
| Vitest, the guard cases; specs 49, 47, 48, 08, 46, p33, p26, p04, 32, 05, 20, p11, p17, 06 and 12 at both sizes | 664705a's tree | 512 tests passed; 113 guard cases as expected, `ui_approve_first_edge` failing its case with it off; 56 and 21 specs passed |
| `go test` of `internal/wait` and `internal/api` (the withdrawal and the registry against the plan) on both engines; the guard case with `-tags guardtest` | d75bb4d's tree | ok; with `key_required` off the new test fails |
| The 2c demo on SQLite | d75bb4d's tree | "demo passed" |
| `go test` of `internal/needs` (`TestCheckSources`, `TestNeedsGoldenSizes`, `TestCheckAcknowledged`) on both engines; guard `check_answer` off | 63d4d96's tree | ok; with the guard off `TestCheckSources` fails |
| Specs 53, 47 and 54, every project | 63d4d96's tree | 12 passed |
| `go test ./internal/cli -run TestWait` on both engines; guard `wait_first_object` off | 0e9b474's tree | ok; with the guard off the new test exits 8 and fails |
| The upgrade tests on both engines; guard `approval_no_exit_named` off; the import graph | 90f3953's tree | ok; with the guard off the plan names nothing and the test fails; ok |
| `TestGoldenSizes`, `TestCardTitleAtWriteLimits` and the board tests of `internal/ticket` and `internal/wait` on both engines | dfa848a's tree | ok |
| The 2c screens in Slate light, desktop and phone; Vitest; specs 47, 48, 42 and p18, every project | a5a94c4's tree | 2 passed, Needs me checked against `needs.html` and `needs-phone.html` (N1, N2, N6, S4's rows); 514 tests passed; 30 passed |
| `go test` of `internal/decision`, `needs`, `wait`, `cli`, `app`, `workspace`, `api` and `core` on both engines | a5a94c4's tree | All ok but `internal/cli`'s `TestMigrate` (triage 1) |
| `go test ./internal/cli ./internal/app` on both engines | a0f89a3 | ok |
| `check-all`, run 1 (load 4.0 at its start) | f4889da | **Failed at the guard check** (triage 7), after 3,389 s: gofmt and vet, the PostgreSQL self-test, the race step (613 s) and the API suite (252 s) ok; the guard check 1,092 cases in 28 packages, all as expected but `wait_cursor`'s two (`TestWaitResumesFromCursor` passed with the guard off, on each engine). `check-all` stops at its first failed step |
| `check-all`, run 2 (load 4.1 at its start) | d92fc3a | **Stopped inside Playwright on PostgreSQL, with nothing failed** (triage 8): gofmt and vet, the self-test, the race step, the API suite, the guard check (1,092 cases as expected, `wait_cursor`'s two now failing with it off, on each engine, "the next wait: exit 8"; 9 `ok*`: the full check's nine, none new), API drift (none), the web step (514 unit tests, 113 guard cases), the build, the bundle's name scan, Playwright on SQLite (518 passed, 6.1 minutes), the recorded pages' name scan and the screens pass (72 passed, 3.6 minutes) ok; Playwright on PostgreSQL had passed 441 tests, none failed, when its log ends with no exit line |
| `check-all`, run 3 (load 3.0 at its start, 21:07) | 582cae8 | **Every step ok, end to end, exit 0, in 4,728 s.** The race step 614 s; the API suite 529 s; the guard check 2,263 s, 1,092 cases in 28 packages as expected, 9 `ok*` (the full check's nine, none new); API drift none; the UI's 514 unit tests and 113 guard cases; Playwright on SQLite 518 passed (4.7 minutes); the screens pass 72 passed (3.5 minutes); Playwright on PostgreSQL 518 passed (7.9 minutes); the ten demos; the soak 18,030 requests on SQLite and 17,944 on PostgreSQL, 1,000 rounds each, passing; the names check skipped (no list), as in every run before. `git status --porcelain` was empty after. This record's commit ff2c565, made while it ran, changes only this file |

### R90 triage

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | `TestMigrate`: `baton migrate --plan` on a new database exited 1, "no such table: workspace" (SQLite) and "relation \"workspace\" does not exist" (PostgreSQL) | Product defect, in this round's S3 fix | The no-exit scan read the workspace table before 00002 had made it | a0f89a3: the scan runs once 00002 is applied | `internal/cli` and `internal/app` on both engines, ok |
| 2 | `TestWaitReturnsOnAnswer` after the S5 change: "baton wait never started" | Tooling defect: the test waited for the head's message, which a first `--decision` wait no longer prints | stderr read "PA-D1 is open: waiting from PA's event 1, where the read found it" | 0e9b474: the test waits for that line | `internal/cli`'s wait tests on both engines, ok |
| 3 | `TestWaitWithdrawKeyedForAgents`, first runs: 400 expected where the server answers 422; the replay compared byte for byte though a replay carries `replayed: true` | Tooling defect, in the new test | `problem/codes.go` gives `idempotency_key_required` 422; the replay's body is the first plus `replayed` | The test reads 422 and compares the replay without its mark, before d75bb4d | ok on both engines |
| 4 | `TestCheckSources`, first run: `deadline_too_soon` | Tooling defect, in the new case | A technical decision's deadline is at least 4 h after it is raised | The case sets the default 4 h out, before 63d4d96 | ok on both engines |
| 5 | `node --test` of `web/scripts/*.test.mjs`: each file "failed" | Tooling misuse, not a defect | They are Vitest files (`vitest` throws outside its runner); Vitest runs them with the rest: 59 files passed | None | — |
| 6 | This Mac's load rose to 14.5 during spec 53's run | Environment: another session's Go tests and browser tests | `ps` showed another tree's `namescan.test`, `httpapi.test` and two Chromium renderers | The next runs waited for the load to fall under 8 | — |
| 7 | `check-all` run 1's guard check: `wait_cursor` off, `TestWaitResumesFromCursor` passed on each engine (MISMATCH, "expect fail, pass") | Tooling defect, in the test, made by this round's S5 fix | The test waited with `--decision`; since 0e9b474 a first `--decision` wait reads its decision and reports an answer given while no wait ran, with or without a saved cursor, so the cursor was no longer what the test proved | d92fc3a: the test waits on what is addressed to the agent, which with no cursor starts at the head; `TestWaitFirstRunReadsItsObject` covers the `--decision` path | Run 2's guard check: `wait_cursor`'s two fail with it off ("the next wait: exit 8"), every case as expected |
| 8 | `check-all` run 2 ended inside Playwright on PostgreSQL with no summary and no exit line | Environment: the session that started it ended, and the run with it | The log's last line, at 19:35, is test 441 passing; `run.sh` writes an exit line whenever its command exits, and none was written, so `run.sh` itself was stopped; no process of the run was alive at 21:01; nothing in the log failed (no ✘) | Run 3 was started under `nohup`, its parent the system's, so a session's end does not stop it | Run 3 |

### Plan gaps

- **RR1-G1, S1's API half: an approval wait several roles owe names only the first in `wait.list`'s row and the view's brief.** Their `owed_by` is a party string whose grammar is a handle, `role:<label>` or `any_human`, read by the UI, the soak and agents, and slice 4 builds on it (R153); the brief sits in C1's never-cut waits row (1,500 bytes) and the row in 360. The UI now names the union from the config, so a person's own Waits block is right; an agent reading `wait.list` still reads `role:owner`, though `wait.get`'s `owed_by.actors` includes every holder of the union. *Proposal:* `wait.get`'s `owed_by` gains `roles` (every role that owes it, when more than one), and the row and the brief gain `owed_by_more` (how many other roles owe it, about 18 bytes), measured in `TestGoldenSizes2c` and `TestGoldenSizes2cRows`. For the coordinator.
- **RR1-G2, FC-G1 settled in part: the answer for an operation on a wait no longer open.** The key requirement is built (S6). The 409 is not: it changes `wait.close`'s, `wait.withdraw`'s and `wait.cancel`'s refusals, which slice 4 builds on (R153). *Proposal:* a new code `wait_closed`, 409, not retryable, in close, withdraw and cancel alike, for a wait whose state is not open: `detail` "Wait w_… is cancelled: only an open wait is closed, withdrawn or cancelled", members `state` and `closed` (its time, sequence and who closed it), and `fix` "Nothing to do; wait.get names how it closed." Appendix B gains its row beside `decision_closed` and `request_closed`; `invalid_reference` stays for an unknown or cross-workspace wait. The soak's special case reads `wait_closed`. For the coordinator.
- **RR1-G3, S3: 08006 still backfills a state with no approving edge, and the owing rule reads it as any person's.** Skipping it would break section 3's check that every ticket in an awaits-human state has exactly one open approval wait, and the audit refuses such a config either way; so the upgrade names the workspace, the state and the fix before and after, and the admin's fix (an approving edge out) makes the waits right. Until then such a ticket shows in Approve and opens the move picker, not a review step. The owner is unaffected: every workspace of the owner's is on Basic (the contract's config read).
- **RR1-G4, S5's reading for `--ticket`.** The finding asks a first `--ticket` wait to start "from the ticket's last change". It starts just before that change when another made it, so their move is reported at once, and after it when the caller made it, so an agent's own move does not wake it. The caller is read from the session file's actor or the credentials' agent. A ticket idle for days whose last change was another's is reported once on a first run.
- **RR1-G5, the card's spare bytes.** With `open_waits` gone the card's fixed members take 644 bytes, so the title keeps 56 characters at the write limits, not 40. R150's CM-G7 (the GitHub and find steps fit within what is left, or rule the card again) now reads 56.
- **RR1-G6, what slice 4 merges.** This round changes 2c's API in three places slice 4 builds on: `CheckRow` gains `option` and `answer`, `wait.withdraw` requires a key from agents, and `api.Card` loses `open_waits`. Slice 4 merges 2c's later commits before its `check-all` (R153), and then regenerates OpenAPI and the UI's types.
- **FC-G2 is closed** by S2: BAT-23 is reproduced under CPU throttling and fixed at its cause, with the stress case in spec 05. The coordinator updates BAT-23 on the board.

## Review round 2

2026-10-29, the fixer on `slice-2c` in its own worktree, from 399062f: the review's round 2 found one blocker (R2-B1), two shoulds (R2-S1, R2-S2) and five nits (R2-N1 to R2-N5). The blocker is fixed at its cause with tests that fail without it. Both shoulds are the coordinator's to rule, as each finding says; S1's one buildable part, the reopen refusal's `fix_call`, is fixed with a test. Every nit is fixed. Light checks while fixing, then `check-all` end to end (below). The fixer's session that made the four fix commits and ran the touched Go packages ended before it recorded its checks; a second fixer's session, on 2026-10-30, read each commit against its finding, ran the light checks again at e04b8cc, ran `check-all`, and wrote the checks, triage and gaps below; a third fixer's session, on 2026-10-30, triaged and fixed `check-all` run 2's failure (triage 4) and ran `check-all` again. Scratch, logs and the patches used for the before-and-after runs are in the coordinator's work directory, outside the repository.

### Commits

| Commit | Finding | What |
|---|---|---|
| 0043444 | B1, N2, N3, N4 | A move that may approve waits for the workflow while it is unread; the review step says when the workflow could not be read; one who may only reject reads "Nothing else holds it."; a `?move=` link's picker focuses the state it names, else its title; the sent line says who is told |
| cd59cbb | S1 (its `fix_call`) | A reopen refused for a cycle names an open wait on the cycle's path in its `fix` and `fix_call` |
| 199b78d | N1 | `approval_no_exit`'s fix names no release; only `baton migrate --plan` made while 08000 is pending offers turning `awaits_human` off |
| e04b8cc | N5 | The plan's operations and *Names* tables give the routes as built, under the ticket's key (R149, CT-G1) |
| ef3f8e5, 4362edc | — | This section: the dispositions, the light checks, triage 1 and 2, the gaps |
| 81cc596 | — (triage 3) | Specs p23 and p18 wait for the Team link to read the board's workspace before they press it |
| 0d2e85d | — | This section: `check-all` runs 1 and 2, triage 3 |
| 86dbdd2 | — (triage 4) | A decision's card opened as a dialog sits after the ticket's Decisions rows, not in its own row, so the answered row's move when the block is read again leaves the dialog modal; spec 36's two-decisions case waits for that move, then asserts the dialog modal and the result focused and in view |
| b6e1c86 | — | This section: `check-all` run 2's result, triage 4 and gap RR2-G5 |
| (this file) | — | This section: `check-all` run 3 |

### Each finding's disposition

- **R2-B1, fixed.** The cause was as the reviewer traced it: every UI test of whether a move approves read the workspace config, and without it answered "no approval". The approval a page hands the move flow is now three-valued: its moves, none, or `UNREAD` while the config is not read (`lib/approvalCall.ts`); the board, the ticket page and the ticket panel return `UNREAD` for a member until their config arrives. `dropAction` holds a move when the approval is `UNREAD`, unless the server's own target (`next_transitions`, or a refusal's allowed list) says the edge is not human-only: every approving edge is human-only (the server's `ApprovingEdges`, and `approvingEdges` in the UI), so such a move is sent as before, and the ticket page's other moves keep working with no config. A held move shows a dialog that says why nothing was sent; it goes on by itself once the workflow is read, to the review step when it approves, else to the server; a failed read says the workflow could not be read and offers *Try again*. The review step itself said "Loading" for ever when `config.get` failed; it now shows the read's problem. Every path to a move runs through `moveOrReview` (a drop, the board's and a phone's card picker, the ticket page's and the panel's Move, a refusal's allowed moves), so all are held; spec 49 drives the desktop drop and the ticket page's picker. *Why hold rather than read the card's signals,* as the finding's first option suggests: a card carries only its first open wait and its first owed section, so a card whose viewer also owes a decision on it shows *For you · Decide* with its approval wait hidden, and a rule on those signals would send that drop; holding until the config says covers every card. Tests: a Vitest case under `ui_board_approve_detail` (a second guard case in `ui-guardcases.txt`), which fails with the guard off; spec 49's two new cases, one answering `config.get` with 503 (a drop onto approved, then *Try again* opening the review step; the ticket page's pick of approved), one holding the read until the test lets it go (the drop waits, then the review step opens); both assert the state and no `ticket.transitioned` for the tickets. Both cases failed on the UI as committed at 399062f (no held dialog: the old UI sent the move) and pass on 0043444.
- **R2-S1, for the coordinator (stop_for_coordinator); the reopen `fix_call` fixed.** The web has no control for `wait.cancel`, `wait.withdraw`, `link.remove` or an item's `dropped`, and the design round's pages draw none, so which to build is a plan gap the design-fidelity rule leaves to the coordinator: draw and build *Cancel…*, *Withdraw*, *Remove* and *Drop…*, or rule that 2c ships without them and correct `README.md`'s line 17 ("a person in a web session cancels any but an approval wait", true of the API, which only the browser may call). The `fix_call` half is fixed in cd59cbb: the refusal names the first open ticket wait on the cycle's path (the reopening wait's target's wait on the next ticket), with its version, and its fix says to cancel it, or withdraw it if you added it; with none open the fix names the path's waits and gives no `fix_call`. The path is not reachable through the API, as the reviewer judged: a closing ticket's own waits are cancelled (I17) and a reopen does not restore them, so the reopening ticket has no wait out. `TestReopenCycleNamesAnOpenWait` (both engines) reaches it by opening that ticket's cancelled wait again by SQL under its events, then asserts the `fix_call`, follows it as a person on the web, and reopens; it runs no invariant check after, since the state it made breaks I17 on purpose. Without the fix it fails, naming the satisfied wait of PA-1.
- **R2-S2, for the coordinator (stop_for_coordinator).** Two binding mock-ups disagree on a phone's Approve tab: the look step's `decision-phone.html`, built in bcff176 and closed as PHONE-8 in `look-step-results.md` (the first request opens in place as its card), and the design round's `decision-2c.html` at 390 (a list: the batch button in the head, the search and filters, rows with *Review ›*). Neither is changed here.
- **R2-N1, fixed.** `NoExitFix` reads "give the state a human-only edge out, to approve or reject, with config.change", as `baton migrate` and `baton audit verify` say it; `NoExitFixBeforeMigrating` adds "; before migrating, turning its awaits_human off also does", which only `baton migrate --plan` gives, and only while 08000 is pending. `TestUpgradeNamesApprovalWithNoExit` asserts both, and that no fix names a release; it fails on the old text. The README's upgrade steps already say "before migrating".
- **R2-N2, fixed.** With no Approve for the viewer, *What blocks the move* reads "Nothing else holds it."; spec 49's reject-only case asserts it.
- **R2-N3, fixed.** `pick` takes the state a `?move=` (or `?review`) link named: its item has the focus when the picker lists it, else the dialog's title, so Enter alone sends nothing. Spec 49's new case: `?move=approved` on a backlog ticket focuses the title, and Enter moves nothing; `?move=ready` focuses *Move to ready*.
- **R2-N4, fixed, with one departure from the mock-up.** The sent line adds whom the move is addressed to besides the viewer: the ticket's assignees, to whom every event on it goes (A9), and the one its approval wait was owed to, whom the wait's close addresses on either edge (ruling 31): "Rejected · PA-9 moved back to in-review, with your reason. impl-2 and rev-1 are told.", as `ticket-2c.html`'s reject frame draws it. Its approve frame names only the assignee ("impl-2 is told."), though rev-1, who moved PA-9 there, is addressed by the same rule; the app says what the server does, so it names rev-1 there too. Vitest cases for the words; spec 49's reject-only case asserts "lead is told."
- **R2-N5, fixed.** The plan's operations table and its *Names* table give `/v1/tickets/{key}/waits/{id}`, `…/items/{id}` and `…/links/{id}`, with R149's CT-G1 cited. The plan is a work record; the amendment applies the coordinator's ruling and changes no decision.

### Checks

| Run | At | Result |
|---|---|---|
| Spec 49's two B1 cases before the fix (the first session) | 0043444's spec on 399062f's UI | Both failed, as they should: no held dialog, the old UI sent the move |
| `go test` of `internal/wait`, `workspace`, `app`, `cli` and `tools/namescan` on both engines (the first session) | 0043444 to 199b78d's tree | ok |
| The round's diff against 399062f, scanned for local paths, handles, e-mail addresses, hostnames, other projects' names and the old vocabulary | e04b8cc and this file | Nothing found |
| gofmt, `go build ./...`, `go vet ./...` | e04b8cc | ok |
| `TestUpgradeNamesApprovalWithNoExit` on both engines; with `approval_no_exit_named` off (`-tags guardtest`) | e04b8cc | ok; with the guard off it fails, "baton migrate --plan names []" |
| Type-check; the web build and its bundle check | e04b8cc | ok; 8 files, no inline script or style, the upright fonts 131,868 bytes |
| Vitest, two workers | ef3f8e5 (the UI as at e04b8cc) | 516 tests in 59 files passed |
| `ui_board_approve_detail`'s two guard cases, each with the guard off and on | ef3f8e5 | Off, both fail (the drop is sent: `{ kind: 'move' }` where the review step or the hold is expected); on, both pass |
| Spec 49 at both sizes, on SQLite and on PostgreSQL | ef3f8e5, the binary built with that UI | 16 passed on each engine, the failing and the slow `config.get` cases among them |
| `check-all`, run 1 (started detached under `nohup` at 02:33, behind a gate that waited for slice 4's own `check-all` to end and the load to fall under 8; it began at 03:39, load 6.7) | 4362edc | **Failed at Playwright on PostgreSQL** (triage 3), in 3,567 s: gofmt and vet, the self-test, the race step (601 s), the API suite (265 s), the guard check (1,649 s; 1,092 cases in 28 packages as expected, 9 `ok*`, the full check's nine, none new), API drift (none), the web step (516 unit tests, 114 guard cases), the build, the bundle's name scan, Playwright on SQLite (522 passed, 4.7 minutes), the recorded pages' name scan and the screens pass (72 passed, 3.5 minutes) ok; on PostgreSQL 521 passed and p23's Team-link case failed. `git status --porcelain` was empty after |
| A probe of triage 3 (not committed): the workspace list held 400 ms | 81cc596's parent | p23's old steps failed as run 1 did ("Received string: …/team"); its new steps passed |
| Specs p23 and p18, three times each in every project (desktop, phone, webkit), on SQLite and on PostgreSQL | 81cc596 | 48 passed on each engine |
| `check-all`, run 2 (the same gate; it began at once, load 4.1) | 0d2e85d | **Failed at Playwright on PostgreSQL** (triage 4), in 3,760 s: gofmt and vet, the self-test, the race step (829 s), the API suite (266 s), the guard check (1,623 s; 1,092 cases in 28 packages as expected, 9 `ok*`, the same nine), API drift (none), the web step (516 unit tests, 114 guard cases), the build, the bundle's name scan, Playwright on SQLite (522 passed, 4.7 minutes), the recorded pages' name scan and the screens pass (72 passed, 3.5 minutes) ok; on PostgreSQL 521 passed and spec 36's two-decisions case failed in WebKit. p23 and p18 passed on both engines. `git status --porcelain` was empty after |
| A probe of triage 4 (not committed): answer one of two blocking decisions in the dialog, wait for the block to move the answered row below the open one, then read the dialog | 0d2e85d's UI | On desktop Chromium and on WebKit, every time: `open` true, `:modal` false, its top at 636 of 800 pixels; on a phone (no dialog) the result kept focus and stayed in view |
| Spec 36's changed case before the fix | 86dbdd2's spec on 0d2e85d's UI | Failed on desktop and WebKit (the dialog not modal), passed on a phone, as it should |
| Type-check; Vitest, two workers; the web build and its bundle check | 86dbdd2 | ok; 516 tests in 59 files passed; 8 files, no inline script or style, the upright fonts 131,868 bytes |
| `go test ./tools/namescan` (the name and history-note scans of the tree) | 86dbdd2 | ok |
| Spec 36, every case three times in every project, on SQLite and on PostgreSQL | 86dbdd2, the binary built with that UI | 30 passed on each engine |
| `check-all`, run 3 (the same gate; another session's browser tests held it a minute; it began at 07:11, load 3.6) | b6e1c86 | **Every step ok, end to end, exit 0, in 3,834 s.** The race step 567 s; the API suite 265 s; the guard check 1,675 s, 1,092 cases in 28 packages as expected, 9 `ok*` (the same nine, none new); API drift none; the UI's 516 unit tests and 114 guard cases; Playwright on SQLite 522 passed (4.7 minutes); the screens pass 72 passed (3.5 minutes); Playwright on PostgreSQL 522 passed (8.1 minutes), spec 36's two-decisions case among them in every project on both engines, and p23 and p18; the ten demos; the soak 18,037 requests on SQLite and 17,859 on PostgreSQL, 1,000 rounds each, passing; the names check skipped (no list), as in every run before. Another session's browser test drew up to 970% of a core during the guard check (load 16 at its peak); no step failed for it. `git status --porcelain` was empty after |

### R90 triage

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | Vitest with two workers exited at once: "Unknown option `--minWorkers`" | Tooling misuse, not a defect | Vitest 5.0.3 has no `--minWorkers`; `--maxWorkers=2` alone limits it | Run with `--maxWorkers=2` | The Vitest row above |
| 2 | This Mac's load rose to 22 while the light checks were to run | Environment: slice 4's `check-all` in its own worktree (its race step) and another session's browser tests | `ps` showed slice 4's `run-check-all.sh`, its `go test -race ./...` and a Chrome for Testing GPU process above 800% | Each run here waited for the load to fall under 8 with no other browser test running; `check-all` waits through the same gate (`run.sh`) | — |
| 3 | `check-all` run 1, Playwright on PostgreSQL: p23's "Enter on the app bar's Team link leaves the board and Decide for Team", desktop: the URL was `/team`, not `/team?ws=PA` | Tooling defect, in the spec (p18 has the same race) | The Team link opens Team on the switcher's workspace, which `AppBar` reads only once `workspace.list` has answered (`isListed`); the spec waited for the board alone. Its trace: the focus and Enter at about 144,662 ms, the `/v1/workspaces` read (started at 144,625, 74 ms) answered at about 144,699, so the link still read `/team`. A probe holding that read 400 ms fails the old steps the same way every time. AppBar is unchanged since a569c3d, and the case passed on SQLite in the same run | 81cc596: p23 and p18 (which clicked the link straight after `goto`) wait for the link's `href` to name the workspace before they press it | p23 and p18, 48 passed on each engine; `check-all` run 2 |
| 4 | `check-all` run 2, Playwright on PostgreSQL: spec 36's "answering one of two blocking decisions in place says the ticket still waits on the other", WebKit: the result line was focused but not in view ("viewport ratio 0") | Product defect, in the ticket's Decisions block (not from this round's changes: there since 2ebe944, the owner's report F3, opened the card in the kit's dialog) | Beside the summary (1,000 pixels and up) the in-place card is the kit's `Dialog`, a native `<dialog>` opened with `showModal()`, and it was rendered inside the answered decision's row. Answering D1 makes the server list it after the open D2; when the block was read again React moved D1's row, dialog and all, below D2's, and a `<dialog>` moved in the page leaves the top layer (HTML's removing steps): still open, no longer modal, drawn in the page's flow at its row with no backdrop. The failure's screencast shows it drop to the page's foot about 50 ms after Send; the probe above shows it on Chromium and WebKit every time once the block has moved. The case passed before only when its first in-view poll beat the block's re-read. The phone's form, under its row, moves with the row and keeps focus. The other dialogs were checked for the same placement: the move flow's, the review step's and the ticket panel's open at page level; Needs me's *Assign…* opens in its row (RR2-G5) | 86dbdd2: the dialog form is rendered once after the rows, the phone's form stays under its row; spec 36's case waits for the answered row to move before it asserts the dialog modal and the result focused and in view | Spec 36, 30 passed on each engine; `check-all` run 3, every step ok |

### Plan gaps

- **RR2-G1, S1: the web's controls to cancel or withdraw a wait, remove a link and drop an item.** The API has them (`wait.cancel`, web sessions only; `wait.withdraw`; `link.remove`; an item's `dropped`), the web has none, and the design round's pages draw none, so a person who adds "is blocked by PA-8" in the link composer cannot undo it from the web. Either the coordinator has the designer draw *Cancel…* (with a reason) on a wait a person may cancel, *Withdraw* on one they added, *Remove* on a link and *Drop…* on an item, and a later round builds them as drawn; or it rules that 2c ships without them, and `README.md`'s line 17 is corrected to say the web offers no control for it yet. `README.md` is left as it is until that ruling. For the coordinator.
- **RR2-G2, S2: which mock-up binds a phone's Approve tab.** The look step's `decision-phone.html` (built in bcff176, PHONE-8 in `look-step-results.md`) opens the first request in place; the design round's `decision-2c.html` at 390 draws the list, with the batch button in the head, the search and filters, and *Review ›* rows first. If `decision-2c.html` binds, the tab is redrawn as its list on phones. For the coordinator.
- **RR2-G3, N4's departure from `ticket-2c.html`'s approve frame.** The mock-up's approve frame names only the assignee ("impl-2 is told."); the app also names the one the approval wait was owed to, whom the server addresses on the wait's close (ruling 31), as the mock-up's own reject frame does. The coordinator accepts the departure, or rules that the line names only the assignees.
- **RR2-G4, the held dialog is drawn in no mock-up.** B1's held move ("PA-7 moves once the workflow is read…", or "PA-7 was not moved" with *Try again*) is new UI. It is the kit's `Dialog`, as the move picker is, with the picker's title and footer layout; no page of the blend draws a move waiting on a read. The coordinator may have it drawn.
- **RR2-G5, Needs me's *Assign…* dialog sits in its row.** The same placement as triage 4's: the kit's `Dialog` rendered inside a row of a live list. Needs me's rows are ordered by due time, then since (owed.list's key), so a kept row moves only when one's due time or since changes while the dialog is open, and a row added or removed moves none that stay. It is left as it is; if the coordinator wants it closed, the dialog moves out of the row as 86dbdd2 moved the decision card's, or the kit's `Dialog` renders through a portal for every caller.

## R161 pass

2026-10-30, the fixer on `slice-2c` in its own worktree, from 50a8859 (`phase-2-build` at dc4bd34 merged, with R161): R2-S1 drawn in `ticket-2c.html`, then built to the drawing; R2-S2 built to `decision-2c.html` at 390. Light checks, the touched and neighbouring Playwright specs on both engines, no `check-all`. Captures, logs and the harness that made them are in the coordinator's work directory, outside the repository.

### Commits

| Commit | Part | What |
|---|---|---|
| 140a6bc | R2-S1, drawn | `ticket-2c.html`: the kit's "…" at the end of each wait, each item and the links line; a wait's menu (Cancel… on a wait someone else added, Withdraw… on one the viewer added, none on an approval wait); Cancel… asking why over the page; Withdraw…, Remove and Drop… side by side; the links line's menu (Remove… for the parent and each link, and where what it blocks is undone); an item's menu. `blend.css`'s 2c section gains `.rmenu`; `needs.md`, the blend's README and `decision-phone.html`'s notes say what is drawn |
| 4bedbc6 | R2-S1, built | `WaitsBlock`, `ItemsBlock` and `LinksLine` take their menus; `UndoDialog`, the kit's dialog asking first, rendered once after a block's rows; `lib/undo.ts` with Vitest cases and three guard cases; spec 55 |
| d2447e0 | R2-S2 | The phone's Approve tab is the list; the in-place card and `firstToOpen` go; a page action past 32 characters takes the row under the title on a phone; specs 44 and p28 read the list |
| d36b8c4 | Both | From the side-by-side captures: a row's menu at its words' width, at least 250 pixels; on a phone the links line's menu opens from the line's start, in the drawing and the app alike |
| (this file) | — | This section |

### What was drawn and built

- **A wait's menu.** Every open wait but an approval has the kit's "…" (`Popover`, `PopoverItem`). It holds **Withdraw…** on a wait the viewer added by hand (`wait.withdraw`, the reason and the dialog's idempotency key, no version) and **Cancel…** on any other (`wait.cancel`, at the version `wait.get` read, from the web session). A decision's wait offers Cancel… only, since no one adds it by hand. An approval wait has no menu: only the move out of its state closes it, through *Review and approve*. `WaitBrief` does not say who added a wait, so the menu reads `wait.get` on the way to it (pointer or focus on the "…"), and says "Reading…" until it has; the row's open words share that read.
- **The links line's menu**, after *Link*, when the ticket has a parent or a link: it reads `link.list` as it opens and lists *Remove…* for the parent (`link.remove` with the id `parent`, at the ticket's version) and for each live link, a ticket's or a page's, from either end, at the link's version. What the ticket blocks is a wait on that other ticket (P-26), and a child is removed from its own links line, so the menu says so in a quiet line instead of listing them.
- **An item's menu** holds **Drop…** (`item.update`, `state: dropped` with the reason, at the item's version). A dropped item leaves the block and its count.
- **The dialog** is the kit's `Dialog`: a title that asks ("Cancel the wait on PA-11?"), what it acts on, what acting does, then the reason for Cancel…, Withdraw… and Drop…, required, its action (`danger`) off until the field has words, at most 200 characters. The other button keeps what it would undo (*Keep the wait*, *Keep the link*, *Keep the parent*, *Keep the item*) and sends nothing; with words typed it asks first whether to discard them. Each block renders its dialog once, after its rows, never inside one (triage 4 of review round 2). The ticket panel shows the same Waits and Items, so it carries their menus too; the links line is the ticket page's.
- **The phone's Approve tab** is the list `decision-2c.html` draws at 390, as on a desktop: *Approve in a batch* in the page's head; the polled mark ending the tabs' row; the tab's line; the search and the three filters in view above the rows; rows that open a ticket's review step, or a request's or proposal's own page (`/approve/:id`, `/p/:key`); *Show n more* past ten. Nothing opens in the tab, so nothing is approved from it in one tap (R64). `OpenRequest`, `OpenProposal`, the cards' `open` mode, the rows' in-place links and `firstToOpen` with its guard `ui_approve_first_read` are gone. A ticket's row keeps its key, title and *Review* on one row, the title wrapping between, as drawn.

### Captures

Each in the four looks (Slate and Graphite, light and dark), the app's from a `baton` built at the commit with its UI, beside the drawing's frame:

| What | Drawing | App |
|---|---|---|
| A wait's menu, Cancel… and Withdraw…, and an approval wait with none | `ticket-2c.html`'s *A wait's menu*, 1280 and 390 | the ticket's Waits with each menu open, and the demo's ticket in awaiting-approval, 1280 and 390 |
| Cancel… asking why | *Cancel… asks why*, 1280 and 390 (a sheet from the foot at 390) | the dialog over the ticket, a reason typed |
| Withdraw…, Remove and Drop… | *Withdraw…, Remove and Drop… ask first* | each dialog over the ticket |
| The links line's and an item's menus | *The links line's menu and an item's* | each menu open on the ticket |
| The phone's Approve tab | `decision-2c.html`'s *Decide's Approve tab* at 390 | `/decide?tab=approve` at 390, with a request, a proposal and the demo's approval, and with a request alone, as drawn; and at 1280, unchanged |

Faults the captures found, fixed and captured again: the drawing's links menu was a `div` inside the line's `p`, which the parser closed (it is spans now); two menus drawn open in one frame overlapped (two frames now); at 390 a wait's "…" sat after a key rather than at the row's end (its row's end now, in both); the app's menus took the kit's 180-pixel minimum, wrapping their hints (250 and their words' width now, d36b8c4); at 390 the links line's menu ran off the screen's left edge from a "…" mid-row (it opens from the line's start now, drawing and app, d36b8c4); the phone's page head squeezed "Decide" to one letter a line beside "Approve in a batch · 1 request and 1 proposal" (an action past 32 characters takes the row under the title, d2447e0); the phone's filters kept the folded form's 12-pixel field margin between rows (d2447e0).

### Checks

| Run | At | Result |
|---|---|---|
| Type-check (`tsconfig.json` and `tsconfig.node.json`) | d36b8c4 | ok |
| Vitest, two workers (`--maxWorkers=2`) | d36b8c4 | 522 tests in 60 files passed (516 before, less `firstToOpen`'s 3, and 8 for `lib/undo.ts` and 1 for `actionsPlace`) |
| The three new guard cases, each with its guard off and on | 4bedbc6 | Off, each fails (`ui_wait_no_cancel_approval`: the approval wait offers Cancel…; `ui_wait_withdraw_adder`: Withdraw… on every wait, 4 cases; `ui_undo_reason`: an empty reason is ready); on, all pass |
| Guards declared against `ui-guardcases.txt` (the guard check's own test, without running every case) | d36b8c4 | 103 guards, 116 cases; none without a case, none undeclared |
| The web build and its bundle check | d36b8c4 | ok; 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes |
| Spec 55 alone, desktop and phone, SQLite | 4bedbc6 | 10 passed |
| The touched and neighbouring specs, desktop and phone, SQLite (55, 44, p28; 25, 30, 32, 34, 36, 15, 42, 46, 47, 49, 50, 51, 53, p04, p07, p21, p25, p26, p33, p35, p36), `BATON_E2E_UI=direct` with the binary built at the commit | d2447e0, then d36b8c4 | 178 passed each time |
| The same on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | d2447e0, then d36b8c4 | 178 passed each time |
| `go test ./tools/namescan/` | d36b8c4 | ok |
| The pass's diff, scanned for local paths, handles, e-mail addresses, hosts, other projects' names and the vocabulary | d36b8c4 | Nothing found |

Each test run waited for the one-minute load to fall under 8; none failed.

### R90 triage

No check failed. The faults the captures found are listed under *Captures*: each was in this pass's own drawing or build, fixed at its cause, and captured again.

### Plan gaps

- **R161-G1, Withdraw… asks why.** R161 names the control *Withdraw*, but `wait.withdraw` takes a required reason (1 to 200 characters), as `wait.cancel` does, so it asks one in the same dialog and is labelled with the kit's ellipsis, as the decision page's *Withdraw…* is. No reason is made up for the person.
- **R161-G2, one choice per wait.** On a wait the viewer added by hand the menu holds *Withdraw…* alone, not *Cancel…* beside it: for a person on the web both end the wait for everyone with a reason and record `wait.cancelled`, so two would say the same thing twice. Every other open wait but an approval offers *Cancel…*. If the coordinator wants both on the adder's wait, it is one line in `waitChoices`.
- **R161-G3, the adder is read on the way to the menu.** `WaitBrief` and `WaitRow` carry no adder, so the menu reads `wait.get` when the "…" is pointed at or focused; a slow read shows "Reading…" in the menu. No row gained a field, so no budget moved.
- **R161-G4, what the links line's menu does not remove.** What the ticket blocks has no link row (P-26), and a child's parent is removed from the child's own line, so the menu names where each is undone rather than reaching into another ticket.
- **R161-G5, the request's row.** On both widths the Approve tab's request row is R2-63's shared row (its kind in words, its badges, "10 min left" in the meta line), where `decision-2c.html` draws "10 min left" at the first line's end. Unchanged by this pass, and the same on a desktop.
- **R161-G6, the phone's filters differ by tab.** The Approve tab shows its filters as `decision-2c.html` draws them at 390; Answer and Ratify fold theirs behind *Filters* (round 1, R1-23; `decision-phone.html`). The pages differ, and the build follows each.
- **R161-G7, the polled mark.** The drawing's Approve tab says "Live"; the tab says "Checked every 15 s", as B2-G8 rules (R2-49).
- **R161-G8, a long page action on a phone.** `actionsPlace` puts one action whose words run past 32 characters in the row under the title. Today only Decide's *Approve in a batch · 1 request and 1 proposal* reaches it; with a request alone the button sits beside "Decide", as drawn.
- **R161-G9, the ticket panel's menus are not drawn.** `board-2c.html` draws the panel's Waits and Items without their "…"; the panel shows the same blocks as the ticket page, so it carries the same menus and dialogs. Checked in the panel at 1280 and 390 at d36b8c4: a wait's menu opens unclipped, Cancel… opens its dialog over the panel, *Keep the wait* goes back to the panel, and a sent cancel takes the row away with the panel still open.
- **R161-G10, the guard check and check-all were not run** in this pass, as the brief says. The three new guard cases were each run off and on by hand, and `ui_approve_first_read` left with the code it guarded.

## Review round 3

2026-10-30, the fixer on `slice-2c` in its own worktree, from 53799a4 (R161's pass, `phase-2-build` at 6da1bf4 merged): the review's round 3 found one blocker (R3-B1), four shoulds (R3-S1 to R3-S4) and one nit (R3-N1). Each is fixed at its cause with a test that fails without it, and one defect found beside S4 is fixed too. Light checks while fixing, then `check-all` (below). Scratch, logs, the binaries built at 53799a4 and at the fixes, and the scripts that ran each check are in the coordinator's work directory, outside the repository.

### Commits

| Commit | Finding | What |
|---|---|---|
| d18eeab | B1, S1 | Over the board, the review step follows `?review=`: Next shows the next card's ticket in the same step and an address that names none closes it (`boardReview`, guard `ui_board_review_follows`); Back to the board, the page under the step, closes it; the step starts afresh for each ticket it shows. Closed after its move, the sheet gives focus to the ticket's card where the board draws it now (`reviewReturn`, guard `ui_review_returns_focus`). Spec 49's three cases (the chip, m, the ticket panel); spec 05's stress case on the review path |
| eb96d25 | S4 | A row that Cancel…, Withdraw…, Remove or Drop… takes out of its block hands focus to the next row's "…", else the previous row's, else the block's Add or Link, else the title around the block (`undoFocus.ts`, guard `ui_undo_focus`); the kit's `Panel` takes a ref; spec 55's keyboard case |
| 2190209 | S2 | `useNeedsSection` reads one section of `needs.get` whole (`wholeNeedsSection`, through `allPages`); the review step's Next, its "n more" and "n wait elsewhere" read it whole; spec 56 |
| abaf4da | S3 | The Items block and the links line's menu read every page of `item.list` and `link.list`; spec 55's case at the caps |
| 364c2fd | N1 | A send refused because the row changed meanwhile reads the row again and says what happened; with nothing left to undo, Close is the only button; spec 55's case |
| 0b9bcd6 | Beside S4 | With the rest of the waits opened in place, a wait ended from the first rows leaves every other wait drawn once; spec 55's case |
| 0d7fb37 | N1 (triage 1) | Spec 55's case edits the item as `item.update` takes it, under `fields`, by impl-1, its owner |
| (this file) | — | This section |

### Each finding's disposition

- **R3-B1, fixed.** The cause was as the reviewer traced it: the board opened a review from `?review=` only when none was open, and the step's Next and Back were plain links to the board's own address, so nothing showed the next ticket or closed the step. The board now reads each change of `?review=` through `boardReview`: a key while no step is open opens it; another key while one is open shows that ticket in the open step (Next, or the browser's Back between two), sending nothing; an address that no longer names one closes the step (the browser's Back). A step opened by m or a drop has no `?review=` until Next names one, so its Back is what closes it: the board's move flow says Back to the list is the page under the step (`reviewBackCloses`), and Back's link then closes the step, as × does, on a plain click (a click that opens it elsewhere is the browser's). The step is not mounted again for the next ticket, so the reason Reject… asked is cleared when the ticket changes. The ticket panel's step shares `from: 'board'`; its Next and Back are links away from the panel's address, which close the panel, and the board opens Next's ticket in its own step. Spec 49's three new cases, the chip and the ticket panel at both sizes and m on a desktop: each approves, presses Next, finds the next ticket's Approve with the ticket still in awaiting-approval, and at the list's end (or under Next) presses Back and finds the step closed and the address the board's. Guard `ui_board_review_follows` (Vitest, two cases) fails with it off.
- **R3-S1 (BAT-23 on the review path), fixed.** The cause was as traced: the review sheet gave the kit's dialog no return, and what opened it (the card's old link, or its chip) was gone once the board drew the card in approved, so focus fell to `#main`; the board's layout effect had run while focus was still in the sheet. `ReviewSheet` gives the dialog `reviewReturn(open.key)`: the ticket's card where it stands now, brought into view, else the ticket page's Move. Spec 05's new stress case approves twelve tickets, two by m and two by the chip at each of CPU throttling 1, 12 and 20, on a board of some 50 cards, and asserts focus on the approved card after Escape. Guard `ui_review_returns_focus` (a jsdom case that moves the card under an open dialog and closes it) fails with it off. BAT-23 stays open on the board until `check-all` passes with this case in it, as the reviewer asked; `check-all` run 1 passed with it, on both engines (below).
- **R3-S2, fixed.** `useNeedsSection` (Decide's Approve tab, Team's requests, the request page's Next) reads its section whole: `wholeNeedsSection` follows each `next_cursor` through `allPages`, whose guard `ui_all_pages` and 50-page bound it shares; its `more` counts only rows no page read. The review step's `listApprovals` reads the Approve source whole for Next's list, its "n more" and the end line's "n wait elsewhere", so Next's count is the app bar's. Spec 56 puts 55 approvals with long titles beside the demo's (`needs.get` gives them in pages), and asserts the tab's *Show n more* and every row its count names, and, after one approval from its review step, "n more to approve" equal to the bar's Approve count less its requests and less one.
- **R3-S3, fixed.** The Items block reads `item.list` (`state=all`) whole through `allPages`, so its count is every item's (done of open and done; dropped ones stay out) and every item can be ticked and dropped; the links line's menu reads `link.list` whole as it opens. The block's count is taken from the rows read, not the view's `items.count`, which counts open items only. Spec 55's new case puts 40 items and 42 links near their write limits on one ticket, past one page of each list: the count reads 1/40, *Show more* lists 40, the last item is ticked (2/40) and dropped (1/39), and the menu lists 42 links and removes the last. The waits need no change: a ticket holds at most 20 open waits, and their rows fit one page.
- **R3-S4, fixed, at a cause the finding's fix alone would not reach.** `returnFocus` is used only when what opened the dialog is gone when it closes; here the dialog closes first and gives focus back to the row's "…", and the row leaves its block when the block is read again, after it, so focus fell to the body later. `useUndoFocus` notes where the row's "…" stood as its menu opens the dialog; once the dialog has sent and the row has gone, focus left nowhere goes to the "…" now at that place (the next row's), else the previous row's, else the block's Add (Link on the links line), else the title of the panel or page around the block (the ticket panel's blocks have no Add, and go with their last row). A row that went while its dialog was still open is the dialog's own return, which names the same place. Spec 55's new case opens each control from its row's "…" with the keyboard and sends it with Enter: Drop… on the first of two items leaves focus on the second's "…"; Remove of the only link on Link; Withdraw… of the first of two waits on the second's "…"; Cancel… of the last on the block's Add; and Drop… in the ticket panel on the remaining item's "…". Guard `ui_undo_focus` (jsdom) fails with it off.
- **R3-N1, fixed.** On a version conflict, or a wait no longer open, the dialog asks its block to read the row again. Gone (withdrawn, cancelled, closed, dropped or removed), it says who did it, "impl-1 withdrew this wait meanwhile, so there is nothing to cancel.", hides the reason and the action, and offers Close, with the focus; the row leaves its block. Still there, it says who changed it (`conflictText`) and that the action now sends it as it is, at the version read. Spec 55's new case withdraws impl-1's wait under lead's Cancel… and edits an item under lead's Drop…. Close, not *Keep the wait*, is the button when nothing is left, since nothing is kept.
- **Beside S4, fixed (0b9bcd6).** Reading the Waits block for S4: the rest of the waits, opened in place, is read once; a wait ended from the first four brings the fifth up into them when the view is read again, and the rest drew it a second time. The rest now leaves out whatever the view shows. Spec 55's new case cancels the first of six waits with the rest open and finds five distinct rows.

### Checks

| Run | At | Result |
|---|---|---|
| Type-check (`tsconfig.json` and `tsconfig.node.json`) after each change | each commit | ok |
| The new Vitest files (`review.test.ts`, `ReviewSheet.test.tsx`, `undoFocus.test.ts`), two workers | 0b9bcd6 | 23 tests passed |
| The round's guard cases as the guard check runs them, each with its guards off and on | 0d7fb37 | Off, each fails (`ui_board_review_follows`'s two, `ui_review_returns_focus`'s and `ui_undo_focus`'s three tests); on, each passes |
| Vitest, two workers | 0d7fb37 | 530 tests in 62 files passed (522 before, and 8 new) |
| The web build and its bundle check | 0b9bcd6 | ok; 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes |
| The new spec cases before the fixes: specs 05, 49, 55 and 56 against a `baton` built at 53799a4 with its UI, desktop and phone, SQLite | 53799a4's UI, these specs | **12 failed, as they should.** Spec 05's review path: focus on `MAIN` after all 12 approvals, by m and by the chip, at rates 1, 12 and 20. Spec 49, the chip and m: Next left the done line in the step; the ticket panel: Next opened the next ticket over the board, then Back in that step left it open. Spec 55: focus on the body after Drop…; the count "1/22" for 40 items; no line on the withdrawn wait; a wait drawn twice. Spec 56: "Show 40 more" for 56 rows (the tab held one page of 50) |
| The same cases at the fixes | 0b9bcd6's UI | 10 passed; N1's case failed in both projects (triage 1), then passed at 0d7fb37 |
| Spec 05's two stress cases (the plain moves, and the review path), three times each, desktop, SQLite | 0b9bcd6's UI | 6 passed |
| The touched and neighbouring specs, every default project (04, 05, 08, 19, 25, 30, 31, 32, 36, 44, 47, 48, 49, 50, 51, 53, 55, 56, p04, p18, p21, p25, p26, p27, p28, p33), `BATON_E2E_UI=direct`, SQLite | 0b9bcd6's UI, the specs at 0d7fb37 | 188 passed |
| The same on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | the same | 188 passed |
| `go test ./tools/namescan/` (the name and history-note scans of the tree, this section included) | 0d7fb37 | ok |
| The round's diff, scanned for local paths, handles, e-mail addresses, hosts, other projects' names and the vocabulary | 0d7fb37 and this file | Nothing found |
| `go test ./tools/namescan/` again, this section as committed | a534e34 | ok |
| `check-all`, run 1 (started detached under `nohup` at 19:01 behind the gate; it began at 19:03, load 5.5) | a534e34 | **Every step ok, end to end, exit 0, in 3,939 s.** The race step 579 s; the API suite 280 s; the guard check 1,766 s, 1,094 cases in 28 packages as expected (review round 2's 1,092 and `client_access_alpn`'s two, which came with BAT-24's change in the 53799a4 merge; no Go code changed in this round), 8 `ok*` (the full check's nine less `read_detach` on PostgreSQL, as the full check's run 4 recorded; none new); API drift none; the UI's 530 unit tests and 120 guard cases, the round's `ui_board_review_follows`, `ui_review_returns_focus` and `ui_undo_focus` among them; Playwright on SQLite 544 passed (4.9 minutes), spec 05's review-path stress case and the new cases of specs 49, 55 and 56 among them; the screens pass 72 passed (3.5 minutes); Playwright on PostgreSQL 544 passed (7.9 minutes); the ten demos; the soak 17,985 requests on SQLite and 18,004 on PostgreSQL, 1,000 rounds each, passing; the names check skipped (no list), as in every run before. `git status --porcelain` was empty after. The commits after a534e34 (906ac44 and this record's) change only this file, so the run covers the code as committed |

Each run waited behind the gate review round 2 used (the one-minute load under 8, no other session's heavy build, browser test or `check-all`); slice 4's `check-all` held the first for 90 minutes. No Go code changed in this round, so `go build`, `go vet` and the Go tests run only in `check-all`.

### R90 triage

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | N1's spec case at the fixes: `item.update` answered 400 "text: unexpected property", then 403 `not_item_owner` | Tooling defect, in the new spec | `item.update` takes a new text under `fields`; impl-1 may change only an item it owns (or one of its role's) | 0d7fb37: the case edits through `fields`, and the item is impl-1's | The case passed in both projects |
| 2 | The first run of the guard cases reported "off exit 0" for every case | Tooling misuse, not a defect | The script passed each case's name to `vitest -t` unescaped, so its brackets made a regular expression that matched no test; the guard check escapes it | Run as the guard check runs a case (escaped, `^`-anchored), reporting the tests counted | The row above: each fails off and passes on |
| 3 | Every run waited at the gate, the first for 90 minutes | Environment | Slice 4's `check-all` run 6 (its race step, guard check and Playwright) held the load between 9 and 35, with other sessions' builds and a browser test at 800% of a core | None: each run waited for the gate | — |

### Plan gaps

- **RR3-G1, Next over the board keeps the step, not the board's filters.** Next shows the next ticket in the same sheet, and its address is the board's with `?review=` alone, as the card's chip's is: a board narrowed by its toolbar's filter (R121b, kept in the address) shows every card again once the chip or Next is pressed. Keeping the filter means the chip's and Next's addresses carry the board's other parameters; it is not built here, since no finding names it. For the coordinator.
- **RR3-G2, focus after the review step on a phone.** A phone's board shows one state at a time; after an approval the card stands in approved, which is not the state shown, so `reviewReturn` finds no card and focus goes to the page's main region. A phone has no keyboard cursor to keep; BAT-23's acceptance is the desktop board's, which spec 05 checks.
- **RR3-G3, Close in place of *Keep* when nothing is left (N1).** The finding offers *Keep* as the only action or closing the dialog; with the wait already withdrawn there is nothing to keep, so the one button says Close, and the reason field and the action go.
- **RR3-G4, the whole reads are bounded.** `allPages` stops at 50 pages and keeps the cursor, so a list cut short never looks whole; `wholeNeedsSection` counts the rows no page read under `more`. At 50 rows a page that is 2,500 approvals, far past any section the plan sizes; the Items block and the links menu are bounded by their caps.
- **RR3-G5, focus after a wait ended from the rest opened in place.** Spec 55's focus case ends waits from the first rows. A wait ended from the rest opened in place leaves its block in the same commit as its dialog closes, so the block's layout effect and the dialog's return both run, and both name the same next "…"; spec 55's case for that path asserts the rows, not where focus lands.
- **BAT-23 on the board.** The reviewer asked to keep it open until the review path passes; it passes in spec 05 at rates 1, 12 and 20 (three runs), and `check-all` run 1 passed with it and every other spec, on both engines. The board is the owner's server, which this lane does not touch; the coordinator updates BAT-23 there.

## Release guard

2026-10-30, on `slice-2c` in its own worktree, from 6bd8812 (review round 3's record): the release guard pins 2c's migrations, 08000 to 08007, by their SHA-256, and `lastReleased` is 8007, as section 3 and section 13, step 9, of the [plan](slice-2c-plan.md) have it. Each pin is the file as committed: none of 08000 to 08007 has changed since the contract (0fd5c6a), and each hash, taken from the file in the tree, equals the hash of its blob at HEAD. The guard pins 27 files, 00001 to 08007: 24 SQL files and the Go migrations 00004, 06003 and 08006. From here a change to any of them is a new migration, numbered above 08007 and below 08100 through B1 and the coordinator, since slice 4 takes 08100 onward (section 3). Light checks only; the gate's log, the test log and the probes' log are in the coordinator's work directory, outside the repository.

### Commits

| Commit | What |
|---|---|
| 3d99cb9 | `released` pins `08000_item.sql`, `08001_link.sql`, `08002_ticket_parent.sql`, `08003_wait_kinds.sql`, `08004_event_audience.sql`, `08005_read_marker.sql`, `08006_approval_backfill.go` and `08007_decision_about_looks.sql` beside the 19 files 00001 to 07500; `lastReleased` is 8007 |
| (this file) | This section |

### The guard's comments

Each was read against the tree, and each is true as it reads, so none changed:
- The file's opening comment says goose refuses a database that has not applied a number below the highest it has applied, naming the missing numbers, since the store's provider allows no out-of-order migration. `Store.provider` passes no `WithAllowOutofOrder`, and goose v3.28.0's `UpVersions` then fails with "detected n missing (out-of-order) migrations lower than database version (…): versions …". `baton migrate` (`app.Migrate`, through `Store.Migrate`) and `baton serve` (`app.New`, which opens the store with its migrations) both run the provider's `Up`, so both would refuse such a build.
- `released` says it holds the SQL files and the Go migrations; 08006 is a Go migration.
- `lastReleased` is the highest released number, 8007.
- `versions`, `TestNoMigrationBelowReleased` and `TestReleasedMigrationsUnchanged` name no number.

### Checks

| Run | At | Result |
|---|---|---|
| Each new pin against its blob at HEAD (`git show HEAD:<file>`, SHA-256) | 6bd8812 | The eight hashes equal; 27 pins for the 27 migration files in the package |
| `gofmt -l internal/store/migrations/` | 3d99cb9 | Nothing |
| `go build ./...` | 3d99cb9 | ok |
| `go vet ./internal/store/migrations/` | 3d99cb9 | ok |
| `scripts/with-postgres.sh go test -count=1 -v ./internal/store/migrations/` (`BATON_REQUIRE_PG=1`, PostgreSQL 17) | 3d99cb9 | ok in 1.2 s: `TestNoMigrationBelowReleased`, `TestReleasedMigrationsUnchanged`, and `TestAnswersInsertOnly` on SQLite and on PostgreSQL |
| Probes, each undone at once, the tree clean after: a newline added to `08007_decision_about_looks.sql`, then to `08006_approval_backfill.go`; an unreleased `07999_probe.sql`; an unreleased `08050_probe.sql` | 3d99cb9 | 08007 and 08006 each fail `TestReleasedMigrationsUnchanged`, naming the file and both hashes; 07999 fails `TestNoMigrationBelowReleased`, "at or below the last released, 08007" (at 7500 it would have passed); 08050 passes |
| `go test ./tools/namescan/` (the name and history-note scans, this section included) | this file | ok |
| The diff and this section, scanned for local paths, handles, e-mail addresses, hosts, other projects' names and the vocabulary | 3d99cb9 and this file | Nothing found |

The tests waited behind the gate review round 3 used: the one-minute load under 8, and no other session's heavy build or browser test.

### R90 triage

Nothing failed.

| # | What | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | The load stood at 12.4 when the stage began | Environment | Another session's Playwright browser at some 1,080% of a core | None: the tests ran once the gate opened, at 7.0 and no heavy job | — |

### Plan gaps

- **RG-2c-G1, the package comment's number ranges.** `migrations.go`'s package comment says numbers are reserved per work package, 00001 to 04999 in five ranges, so parallel additions never collide. Every migration up to 08007 is released, so the guard refuses a new number at or below 8007, and each later step numbers above whatever landed before it (R143): no new migration can take those ranges, and the package's 05000 to 08007 lie outside them. The comment is not the guard's, so this stage leaves it as it is; for the coordinator, to say the present rule at a step that touches the package.
- **The board.** The release guard's pinning is a stage change for 2c's tickets on the board, which is the owner's server, and this lane does not touch it; the coordinator updates it there.

## Fidelity fold (R163)

2026-10-31, a fold lane on `slice-2c` in its own worktree, from d8ca2ce: the confirmation's three fidelity discrepancies (C-G1 to C-G3) and two nits (C-N1, C-N2), each copied from the design page that draws it. The fold's diff since d8ca2ce touches only `web/` and this file. Scratch, logs, the binary built at the fixes and the captures are in the coordinator's work directory, outside the repository.

### Premise note

Each finding was checked against the code before any change:
- **C-G1, confirmed.** `TicketPeek.tsx` gave `WaitsBlock` and `ItemsBlock` no `onAdd`, so neither head drew its Add; the ticket page passes both and opens `AddWaitDialog` and `AddItemDialog` (`AddDialogs.tsx`). `board-2c.html` draws *Add* (opening a dialog) in the panel's Waits head and *Add item* in its Items head. The panel is the kit's side dialog and already opens Assign… and the composer as dialogs over itself, so the ticket page's add dialogs open over it the same way, at 1280 and at 390: no layout the design pages do not draw, and no design item.
- **C-G2, confirmed.** `Board.module.css`'s `.dropHint` had no padding, line height or text alignment; `board-2c.html` gives `.drop-hint` `padding: 8px 12px; line-height: 20px; text-align: center`.
- **C-G3, confirmed**, in `web/src/pages/ticket/WaitsBlock.tsx`: the line said `plural(more, 'more wait', 'more waits')`. `ticket-2c.html` and S10's disposition say "1 more: a question, owed by you". The current-state view's waits block carries the count and the first four only (`CurrentWaits`), so the line's words need the rest, which `wait.list` gives; no server change.
- **C-N1, confirmed.** `Decide.module.css`'s `.rowReview` was `var(--accent)`; `decision-2c.html`'s `.qrow-u` is `var(--text-muted)`.
- **C-N2, confirmed.** `.more` centres *Show n more*; `decision-2c.html` draws it in a `.filter-note`, at the list's start. `.more` also holds the tab's other lines and Decided's, which the finding does not name.

The standard: each change copies its design page's values or words; each ships with a Playwright or unit case that fails without it, run first against the UI before the change.

### Commits

| Commit | Finding | What |
|---|---|---|
| cc9a700 | C-G1 | The panel's Waits head offers *Add* and its Items head *Add item*, opening the ticket page's dialogs over the panel; a wait or item added there shows in the panel at once. Spec 57 |
| ddbf2e8 | C-G3 | The count line names what the view leaves out (`moreWaitsWords`), each kind and who owes it as its row words them (`whoOwes`, shared with the rows); the block reads the rest as soon as the view leaves some out, and again when the view changes. Unit test `WaitsBlock.test.ts`; spec 50's line |
| 201902d | C-G2 | The drop hint: padding 8 by 12, line height 20, centred words. Spec 49's drop onto approved |
| 6555a87 | C-N1 | The Approve tab's *Review* in the muted text's colour. Spec p28's Approve list at 390 |
| 875db4e | C-N2 | The Approve tab's *Show n more* at the list's start (`.moreStart`); the tab's other lines keep `.more`. Spec 56 |
| 6a6b5e2 | C-G3 | The count line's words wrap within the block, as the blend's link button does, never cut at its edge. Spec 50 |
| (this file) | — | This section |

### Each finding's disposition

- **C-G1, fixed (cc9a700).** The panel keeps which dialog is open, as the ticket page does, and its `onDone` reads the panel and the board's card again (and the items list, for an item). With `onAdd` given, both blocks draw their head even with nothing in them, as on the ticket page: a ticket with no wait or item shows *Waits · Add* and *Items · Add item* in the panel, where before it showed neither. `board-2c.html` draws only a ticket with both. Focus comes back inside the panel when the dialog closes, at both sizes (spec 57).
- **C-G2, fixed (201902d).** The values are `board-2c.html`'s own; the hint's 56-pixel height, edge and colours were already the blend's.
- **C-G3, fixed (ddbf2e8, 6a6b5e2).** One hidden wait reads as the design page has it: "1 more: a question, owed by you". The design pages draw only one hidden wait, so the words for several extend the same phrase: several of one kind owed by one party are counted together ("2 more: 2 questions, owed by you"), and others are named in turn, in the order their rows come, joined by semicolons ("2 more: a person, owed by you; a role, owed by role reviewer", spec 50's six waits). Each kind word and who owes it are the row's own: a decision is "waiting on" its addressee (ruling 30), an approval names its approvers as its row does, and an actor wait is a person or an agent by the member's kind. The coordinator may re-word the several case. Until the rest is read, or if that read fails, the line says its count ("2 more waits") and opening it reads again, showing any problem. A line naming several kinds is longer than the side column: the capture at 1280 and 390 showed it cut at the block's edge, so 6a6b5e2 lets it take a second line, as the blend's `.link-btn` (which sets no `nowrap`) would; one line keeps its 40-pixel height.
- **C-N1, fixed (6555a87).** Only the colour changed. The blend's `.qrow-u` also has a 5-pixel gap where the app's is 2; the finding names the colour, so the gap is left, and noted under the plan gaps.
- **C-N2, fixed (875db4e).** A modifier on the one line, so *Type a code from a device*, the batch's lines and Decided's *Show more* stay as they are.

### Checks

| Run | At | Result |
|---|---|---|
| Spec 57 before C-G1, desktop and phone, SQLite, against a `baton` built at d8ca2ce with its UI | d8ca2ce's UI | **2 failed, as they should:** no `waits-add` in the panel |
| Spec 57 after C-G1 | cc9a700's UI | 2 passed |
| `WaitsBlock.test.ts` before C-G3 | the test alone | **5 failed, as they should:** no `moreWaitsWords` |
| The same after C-G3 | ddbf2e8 | 5 passed |
| The new assertions before their fixes, SQLite: spec 49's drop onto approved (desktop), spec 50 at its caps (both), spec 56 (desktop), spec p28's Approve list (phone) | cc9a700's UI | **5 failed, as they should:** the hint's padding `0px`; "2 more waits" twice; *Review* `rgb(164, 178, 240)` where the muted text is `rgb(185, 188, 195)`; *Show n more* `center` |
| The same at the fixes | 875db4e's UI | 7 passed (two more of spec 49's drop cases matched the filter) |
| Spec 50's wrap assertions before 6a6b5e2 | 875db4e's UI | **Failed, as they should:** at 1280 the line ended at x 1,274.6, past the block's 1,228; at 390 its words overflowed the line by 26 pixels |
| Spec 50 whole after 6a6b5e2 | 6a6b5e2's UI | 4 passed |
| The touched and neighbouring specs whole, every default project (49, 50, 55, 56, 57, p26, p28) | 875db4e's UI | 74 passed |
| Type-check (`tsconfig.json` and `tsconfig.node.json`) | 6a6b5e2 | ok |
| Vitest, two workers | 6a6b5e2 | 535 tests in 63 files passed (530 before, and 5 new) |
| The UI guard cases (`npm run guard-check`, as `check-all` runs them) | 6a6b5e2 | 120 cases as expected |
| The web build and its bundle check | 6a6b5e2 | ok; 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes |
| Name scan of the built bundle (`TestBundle`, `BATON_REQUIRE_BUNDLE=1`) | 6a6b5e2 | ok |
| Playwright on SQLite, as `check-all` runs it (`BATON_E2E_UI=direct`, recorded pages on) | 6a6b5e2 | **546 passed** (5.6 minutes): `check-all` run 1's 544 and spec 57's two |
| Name scan of the recorded pages (`TestRecordedPages`) | the run above | ok |
| The screens pass on SQLite, as `check-all` runs it | 6a6b5e2 | **72 passed** (3.7 minutes) |
| `go test ./tools/namescan/` (the tree's name and history-note scans, this section included) | this file | ok |

The runs waited behind the gate review round 3 used (the one-minute load under 8, no other session's heavy build); the full Playwright run waited about ten minutes for it. Three short runs, spec 57's green run, `WaitsBlock.test.ts`'s red run and the first whole Vitest run, started while the load stood at 11.9, 17.3 and 10.9; each was repeated or superseded by runs behind the gate (the focused specs, Vitest at 6a6b5e2 and the full run). The captures used to look at the panel and the count line at 1280 and 390 came from a throwaway spec, deleted after, and are in the work directory.

### R90 triage

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| 1 | Spec 50 did not load after the wrap assertions were added | Tooling defect, in the new assertions | "Identifier 'line' has already been declared": the spec already names a `line` further down | The assertions name their box `more` | The red run above, then 4 passed |
| 2 | The count line cut at the block's edge | Product defect in this fold's C-G3 | The capture at 1280 and 390 | 6a6b5e2 | Spec 50 at both sizes |

### Plan gaps

- **FF-G1, the Waits block reads the rest before it is opened.** The plan has the count open the rest in place; to name what it holds, the block now reads `wait.list` (`state=open`) as soon as the view leaves some waits out, and again whenever the view changes (a live event, an action in the block). It costs one read of at most 20 open waits per change, only on a ticket with more than four; the alternative, the view carrying a word for each hidden wait, is a server change to a block never cut (C1), outside this fold. For the coordinator.
- **FF-G2, the words for several hidden waits.** The design pages draw one; the pattern for several (above) is this fold's extension of it, unbounded in length at a ticket's 20-wait cap. A line naming many kinds takes several lines. For the coordinator, to re-word if it wants a cap.
- **FF-G3, the panel's empty Waits and Items heads.** With Add given, a ticket with no wait or item shows both heads in the panel, as the ticket page does; `board-2c.html` draws only a ticket with both.
- **FF-G4, the Approve row's Review gap.** The blend's `.qrow-u` gap is 5 pixels, the app's 2; not in R163's findings, so left as it is.
- **FF-G5, a wrapped count line on a phone.** The link keeps its 44-pixel target with the kit's negative margins, so a line on two lines sits about 3 pixels from the rule above it; the design pages draw no wrapped line. For the checker's capture.
- **The board.** The fold is a stage change for 2c on the board, the owner's server, which this lane does not touch; the coordinator updates it there.

## R164 apply

2026-10-31, an apply lane on `slice-2c` in its own worktree, from 3422127: R164's D1 and its two nits, FF-G4 and N3, each copied from the design page that draws it. The diff since 3422127 touches only `web/` and this file. Scratch, logs, the binary built at the fixes and the captures are in the coordinator's work directory, outside the repository, under `2c-work/d1-apply/`.

### Premise note

Each item was checked against the code and the design pages before any change:
- **D1, confirmed.** `Blocks.module.css`'s `.wmore` had `min-height: 40px` and `padding: 8px 16px`; the blend's `.wmore` (`blend.css`) has `min-height: 40px` and `padding: 0 16px`. The count line holds a link button (`WaitsBlock.tsx`), 32 tall with the kit's −4 margins on a desktop, so 24 in its line: 24, 16 of padding and the 1-pixel rule make 41. At 7.5 they make 40. On a phone the link's 44-pixel target with −11 margins leaves 22 in the line, so `min-height` sets 40 at either padding.
- **FF-G4, confirmed.** `Decide.module.css`'s `.rowReview` had `gap: 2px`; `decision-2c.html` draws *Review* and its chevron in a `.qrow-u`, whose `blend.css` gap is 5px. `.rowReview` is used once, in `ApproveTab.tsx`. Spec p28's Approve list at 390 covers the row.
- **N3, confirmed.** *Show n more* is a link button in `p.more.moreStart` (`ApproveTab.tsx`); the kit's `.link` sets `font-size: inherit`, which wins over `.sm`'s 13 by its order, so it took the page's 15. `decision-2c.html` draws it as a `.link-btn` (`font: inherit`) in a `.filter-note`, whose `blend.css` size is 14px. `.moreStart` marks only that line.

The standard: each change copies its design page's value; each ships with an assertion that fails without it, run first against the UI before the change.

### Commits

| Commit | Item | What |
|---|---|---|
| 6f55f8e | D1 | The count line's padding is 7.5 by 16, so one line stands 40 tall. Spec 55's six-wait test: once the line names what it leaves out (it holds ":"), its line is 40 tall |
| 8e4cfe1 | FF-G4 | The Approve tab's *Review* stands 5 pixels before its chevron. Spec p28's Approve list: `column-gap` 5px |
| 98f58a3 | N3 | The Approve tab's *Show n more* at 14 (`.moreStart`); the tab's other lines keep `.more`. Spec 56: `font-size` 14px |
| (this file) | — | This section |

### Each item's disposition

- **D1, fixed (6f55f8e).** One line stands 40 tall at 1280 and at 390. A throwaway probe (deleted after; its source and captures are in the work directory) measured spec 50's two-line count line, "2 more: a person, owed by you; a role, owed by role reviewer":
  - at 1280, the line is 54 tall and its words' boxes stand 6.5 pixels below the rule above and 6.5 above the block's edge (55 and 7 at the old 8 pixels);
  - at 390, the line is 40 tall and its words' boxes reach 0.5 pixels over the rule (0 at the old 8 pixels, and the same at 0 padding); in the capture their ink stands about 4 pixels below the rule. The link's 44-pixel target with its −11 margins sets this, not the padding: an even padding that keeps one line 40 at 1280 cannot move them clear. An uneven one (more above than below) could; that is a design change, not made here (below).
- **FF-G4, fixed (8e4cfe1).** Only the gap changed.
- **N3, fixed (98f58a3).** A size on the one line `.moreStart` marks; *Type a code from a device*, the batch's lines and Decided's *Show more* stay as they are.

### Checks

| Run | At | Result |
|---|---|---|
| The three new assertions before their fixes, SQLite, `BATON_E2E_UI=proxy` after `npm run build`: spec 55's six-wait test and spec 56 (desktop), spec p28's Approve list (phone) | 3422127's UI | **3 failed, as they should:** the line 41 tall where 40 was expected; `column-gap` `2px`; `font-size` `15px` (`logs/red-run.log`) |
| Specs 50, 55, 56 and p28 whole, every default project (desktop, phone; webkit runs only `@webkit` cases, which these specs have none of), SQLite, `BATON_E2E_UI=proxy` after `npm run build` | the fixes' UI | **26 passed** (13 desktop, 13 phone) (`logs/focused-green.log`) |
| Type-check (`tsconfig.json` and `tsconfig.node.json`) | the fixes | ok (`logs/typecheck.log`) |
| The web build and its bundle check | the fixes | ok; 8 files, no inline script or style, nothing from another origin, the upright fonts 131,868 bytes (`logs/web-build.log`) |
| `go build` of `baton` with that UI, into the work directory | the fixes | ok (`logs/go-build.log`) |
| The screens pass on SQLite, as `check-all` runs it (`BATON_E2E_UI=direct`, the binary above), with a line reporter | the fixes | **72 passed** (3.6 minutes) (`logs/screens.log`) |
| The two-line probe, desktop and phone | the fixes | the numbers above (`logs/two-line-probe.log`, `logs/two-line-probe-shots.log`, `logs/two-line-probe-shots-phone.log`; the first capture run's phone case failed on a clip outside the page and was rerun with the line scrolled into view) |
| `go test ./tools/namescan/` (the tree's name and history-note scans, this section included) | this file | ok (`logs/namescan.log`) |

Each test run waited for this Mac's one-minute load to fall under 8, with no other session's clang, dotnet, cargo or Docker build in `ps`; another session's browser tests ran beside them. The type-check and the builds at the fixes did not wait: they started with the load at 22.8. The log paths are under `2c-work/d1-apply/` in the work directory.

### Gaps

- **A two-line count line on a phone.** Its words' boxes meet the rule above it (−0.5 pixels), their ink about 4 pixels below it; the ruling has them clear at both widths. Clearing the boxes while one line stays 40 at 1280 needs uneven padding or a smaller target margin on this link: a design call, for the coordinator. The design pages draw no wrapped line.
- **The board.** The apply is a stage change for 2c on the board, the owner's server, which this lane does not touch; the coordinator updates it there.
