# Hotfix batch 28, web lane: an arc's plan whole, and focus after arcs' dialogs and calls

BAT-142, BAT-127 and BAT-126 (R367). Product-wide (R147). Web only: the server already gives every read the page needs.

## Premise

Checked on the base, 8c95fc86:

- **BAT-142.** The arc page's plan draws item.list rows: `ArcPlan` (web/src/pages/arcs/ArcPage.tsx:513-533 for Shaping and Plan review, :557-576 for Building, Checking and Done) reads them through `useArcItems` (ArcPage.tsx:55-57). `Row` (internal/item/handlers.go:617-640) cuts a row to `RowBudget`, which is `api.ItemRowMax`, 360 bytes (internal/api/item.go:27): the owner, then done_when, then the text, and marks it `truncated`. `item.get` gives an item whole (`viewOf`, handlers.go:548). Two readings beside the brief's:
  - Checking and Done already read every item whole for its evidence and drop reason (ArcPage.tsx:475-481), but merge it after the rows have drawn, so the cut text shows first. Shaping, Plan review and Building never read a row whole.
  - Needs me's arc rows (web/src/pages/needs/rows.tsx:354, :378) only count an arc's open items; they draw no step. The peek of an arc draws its steps through the ticket's items block (web/src/pages/board/TicketPeek.tsx:249, web/src/pages/ticket/ItemsBlock.tsx:74), under the same cache key as the arc page (`itemsKey`) and the same fetcher; it marks a cut text with "…" and a cut Done when with nothing.
  - The cache keeps one fetcher per key, the last one mounted (web/src/api/useApi.ts:135), so the arc page and the items block must read through one fetcher.
- **BAT-127.** Shape this calls `onMove` with no focus (web/src/pages/arcs/ArcActions.tsx:117). Every other call's dialog closes and reloads (ArcActions.tsx:129-135, :322-327). The house dialog returns focus to its opener only while the opener is in the document, else to `returnFocus` or the main region (web/src/ui/Dialog.tsx:128-138); the reload then draws the arc's next phase, whose call no longer holds the opener, so focus is on the page.
- **BAT-126.** The house dialog takes its opener from `document.activeElement` when it opens (Dialog.tsx:109-112). WebKit does not focus a button on a click, so the opener is the page, and focus goes back to the main region. The failure being WebKit's alone rules out the other reading (the opener re-rendering): that would fail in Chromium too.

## Plan

1. One fetcher for a ticket's items (`readItems`, ItemsBlock.tsx): every page, then `item.get` for each row marked truncated, six at a time, merged into the row before the cache holds it. The arc page and the items block both read through it, so no cut text is ever drawn.
2. BAT-127: after an arc call's action lands, focus goes to the arc's current step in its steps strip, the status line that says where the arc is now. It is there after every call (Shape this, Drop, Approve plan, Accept outcome, Send back, Reopen); the next action is not (none follows Send back to Shaping, or Shape this). The call asks for the landing with the state it moves to; the strip takes it when it draws that state, so a live reload neither steals nor drops it.
3. BAT-126: the house dialog records the control a pointer pressed last, cleared by any key, and takes it as the opener when focus was on the page when the dialog opened. Chromium's path, where the click focused the button, is unchanged.

Verification: a Vitest red without each change (the fetcher, the dialog's opener); e2e in 154 with a 190-character step and a 190-character Done when, asserting the Done when whole in Shaping, Plan review, Building and Checking; a keyboard e2e for the landing; 150 to 159 and 155 on desktop, phone and WebKit against a rebuilt binary.

## BAT-142: an arc's plan reads whole

- `readItems` (web/src/pages/ticket/ItemsBlock.tsx) reads a ticket's items, every page, then `item.get` for each row marked truncated, six at a time (`inBatches`, now in web/src/lib/pages.ts beside `allPages`), and merges the text, Done when and owner into the row before the cache holds it. A row whose read fails stays as the list gave it, its "…" kept. The arc page (`useArcItems`) and the items block both read through it under `itemsKey`, so the shared cache only ever holds whole rows: the arc page in every phase, the peek of an arc and a ticket's items block draw no cut text, and no cut text shows first. Guard `ui_items_whole`.
- Checking and Done keep their own read of each item for its evidence and drop reason; its comment now says the rows are whole already.
- Done drops a step still open when the arc is accepted (internal/item/item.go:289-300, `ReasonTicketDone`); it then shows under Leftovers, settled, its text whole and its drop reason, with no Done when, as arc-checking.html draws a leftover. A step met before acceptance stays in the outcome with its Done when.
- Needs me's arc rows count a plan's open items through `useArcItems`; they draw no step, and now read a cut row whole too, since the key's fetcher is shared.

## BAT-127: focus after an arc call's action

- web/src/pages/arcs/landing.ts: the call asks, before it sends, for focus on the arc's current step once the arc reads the state its move names (`landOnStep`); a refusal drops the ask. The steps strip's current step is focusable (`tabIndex={-1}`) and takes the ask when it draws that state (`landWhenFree`), whichever reload draws it first, the call's own or the live feed's; if the feed draws it while the call's dialog is still open, focus lands when the dialog closes, after the dialog has given focus back. Guard `ui_arc_call_lands`.
- Every call takes the same rule: Shape this and Drop… on an idea, Send back… and Approve plan in Plan review, Send back to shaping… in Building, Accept outcome and Send back… in Checking, Reopen… in Done (`MoveDialog` and Shape this in web/src/pages/arcs/ArcActions.tsx).
- The landing is the current step, not the next action: it is there after every call, and no next action follows Shape this or Send back to Shaping.

## BAT-126: focus back to the opener in WebKit

- WebKit focuses no button a click presses, so the house dialog, which took its opener from `document.activeElement`, found the page and gave focus to the main region on close. web/src/ui/Dialog.tsx now records the control a pointer pressed last (a capture listener on the document), forgets it when a key is pressed, and takes it as the opener when focus was on the page as the dialog opened. Where the click focused its control (Chromium), nothing changes. Guard `ui_dialog_pressed_opener`. One fix, in the house dialog: every dialog on Arcs, Change focus and an arc's page gets it.
- The three tests that caught it, 151's "smaller arcs: unticking one in the pause…" and 154's "plan review: the call…" and "checking and done…", are tagged @webkit, so the WebKit project runs them from now on.

## Tests and their red runs

- Vitest `readItems` (web/src/pages/ticket/ItemsBlock.test.ts, keep): a 190-character step with a 190-character Done when cut to 60 is read whole with one `item.get`, an uncut row is not read; a failed read keeps the row as the list gave it. Red with `ui_items_whole` off.
- Vitest landing (web/src/pages/arcs/landing.test.ts, keep): lands once, on the state the move named; waits for an open dialog to close; a refusal drops the ask. Red with `ui_arc_call_lands` off (two of three).
- Vitest web/src/ui/Dialog.test.tsx (keep): a click that focused nothing gives focus back to the control clicked; a key pressed since forgets it, and focus goes to the main region. The first is red with `ui_dialog_pressed_opener` off.
- e2e 154 "a step and its Done when read whole in every phase… (BAT-142)" (keep), desktop and phone: the row item.list gives is marked truncated with a Done when under 150 characters; the page draws the step and its Done when whole in Shaping, Plan review, Building, Checking and Done, and the cut Done when nowhere. Red on the base UI, desktop and phone, at the Done when in Shaping (154:438).
- e2e 154 "after each arc call's action, focus lands on the step the arc is now at, by keyboard (BAT-127)" (keep), desktop and WebKit: Shape this, Drop…, Send back…, Approve plan, Accept outcome and Reopen…, each by Enter, each landing on the step it moved to. Red on the base UI, desktop and WebKit, after Shape this (154:475).
- The @webkit tags on 151 and 154's two tests: red on the base UI in WebKit at 151:116, 154:33 and 154:298, each toBeFocused on the opener.

The base UI is the fold28 candidate's binary (its code is 8c95fc86's: only web/e2e/p35-app-bar.spec.ts changed since it was built). The installed b7e03b4f binary could not serve as the base: its setup refuses batch 27's workspace_key, so every test failed at setup.

## Checks

On 8c95fc86 plus this lane's commit, SQLite, `--workers=1`, against a binary built with the UI (`npm --prefix web run build`, then `CGO_ENABLED=0 go build`):
- Web typecheck clean; full Vitest `--maxWorkers=2`, 159 files, 1427 tests passed; `npm run build` (check-bundle clean); web guard-check, 191 cases as expected (188 and the three new ones).
- Playwright 150 to 159 (155 among them), desktop and phone: 89 passed. The same files on WebKit at 1280, every test (a scratch config, deleted, as the webkit project runs only @webkit): 45 passed.
- No Go changed: gofmt, go vet, TestImportGraph, the Go guard-check and the API drift checks do not apply.

R90 triage: one failure, in this lane's own new test. Its first green run failed at Done: accepting an arc drops a step still open (item.go:289-300), so the step left the outcome for Leftovers. The test now marks the step met before accepting, as an accepted outcome's steps are; Done then draws it whole with its Done when.

## Commits

| Commit | What |
| --- | --- |
| `dcbcf8ce` | BAT-142, BAT-127 and BAT-126 in the web, with their Vitest, e2e and guard cases |
| this record's commit | This record |

## Lane 2: When you approve, and the app bar at 1,100

BAT-147 and BAT-144, two layout fixes. Product-wide (R147). Web only.

### Premise

Checked on 0fbeabd0:

- **BAT-147.** `ArcWhenApproved` (web/src/pages/arcs/ArcActions.tsx:399-449) draws When you approve as a Panel: its head, the steps, then Then put it in. In three columns (ArcActions.module.css:29-35, from 1,200 and from 700 to 999) the head was centred on the row (`align-self: center`), keeping the Panel head's 48-pixel height and its bottom line (web/src/ui/Panel.module.css, `.head`); Then put it in kept its top line (`.place`) and took a 40-pixel drop (`margin-top: 40px`). The Now chip's label was `Now ${now.length + 1}` (ArcActions.tsx:411), so it read "Now 2" with its sub. Measured at 1280: the label's top at 550 and Then put it in's at 466, against step 1's at 425.
- **The design page.** plan-review.html never laid the panel out in three columns on purpose: its `section.effect` takes blend.css's `.effect` (blend.css:2250, a required field's inline-flex line), so the head, the steps and Then put it in sat in a row at every width. plan-review-phone.html draws its chips in its own frame; only their "Now 3" was off.
- **BAT-144.** At 1,100 to 1,199 the bar's `.switcher` (AppBar.module.css, `min-width: 0`) shrinks to its button's padding while the tile and arrow, which never shrink, draw on past it. Measured as lead, an operator and PA's admin, on PA's board: at 1,100 the switcher's box is 14 pixels wide and its tile and arrow draw 46 past it, 32 over Needs me's words; they fit inside it from 1,178 and the name starts at 1,180. With ATLAS's five-letter key the tile is wider and the bar fits from 1,199. Spec 158 read only each item's box, so it passed.

### The change

- **BAT-147** (ArcActions.tsx, ArcActions.module.css). In three columns the head starts at the top, padded as the steps are so the title sits level with step 1's first line, with no line under it and its icon on the title's first line. Then put it in has no top line and no drop: it starts level with step 1, behind a hairline on its left that runs the panel's height, padded like the steps, its chips stacked. The Now chip reads "Now", with "after <arc>" when Now has arcs, as Next's does; its accessible name is "Now after PA-7". The one-column layouts change only in that label; the approve dialog still names the place with its rank ("It goes into Now 2").
- **The design pages.** plan-review.html scopes its own rules to `.panel.effect`: one column by default, and the product's three columns, with the same corrections, at the product's two breakpoints. So the page now draws one column from 1,000 to 1,199 and below 700, as the product does, where it drew the accidental row. Both pages' Now chips read "Now".
- **BAT-144** (AppBar.module.css, WorkspaceSwitcher.module.css). From 1,100 to 1,199 the switcher no longer shrinks: its tile and arrow are whole, its name is hidden but stays in the button's name, and the nav's links take 8 pixels a side instead of 12, the least on the 4-pixel grid that fits (at 1,100 the bar was 78 pixels short; the hidden name gives 8 and the links 80). From 1,200 nothing changes. The fold point stays 1,100.

### Tests and their red runs

- e2e 154 "plan review: the call…" (keep): the Now chip's accessible name is exactly "Now after <the arc last in Now>", desktop, phone and WebKit. Red on the base UI, desktop and phone: received "Now 2 after PA-7".
- e2e 154, the same test's three-column check (keep), desktop and WebKit at 1280: the label's, step 1's and Then put it in's tops are equal, the head has no bottom line, Then put it in has no top line and a 1-pixel left one. Red on the base UI, desktop, in a scratch copy whose Now chip is found by `/^Now/` (deleted): label 550, place 466, step 1 425, the lines 1px, 1px and 0px.
- e2e 158 "No item of the app bar wraps or draws over another…" (keep): each item's extent is its box joined with what it draws (its words' ranges, cut where a box inside it clips them, its icons, the switcher's tile), at 37 widths from 1,100 to 1,400 on five pages; below 1,200 the switcher's tile is at least 24 wide, its arrow 14 and its name not drawn (soft checks). Red on the base UI, desktop: "/w/PA/board at 1100: Switch workspace: PA · Project A: 1 lines, 36 high, 46 drawn past its box, 44 over".
- Triage of the lane's own first green run: 158 failed at 1,180 for two reasons. An ellipsized name's text range runs past the box that clips it, so the check now cuts a range to its clipping boxes. ATLAS's bar at 1,180 drew its tile 11 pixels past the switcher, so the range now ends at 1,199, not 1,179.

### Checks

On 0fbeabd0 plus this lane's two commits, SQLite, `--workers=1`, against a binary built with the UI (`npm --prefix web run build`, then `CGO_ENABLED=0 go build`):
- Web typecheck clean; `npm run build` (check-bundle clean). Vitest `--maxWorkers=2` on Layout.test.tsx, which renders the app bar: 9 passed. No Vitest file covers ArcActions.tsx or WorkspaceSwitcher.tsx.
- Playwright 158, p35, p10, 154 and 163, desktop and phone: 38 passed. WebKit: 154's @webkit tests, 3 passed; 158 whole (a scratch config, deleted, as the webkit project runs only @webkit), 5 passed.
- zz-screens's Now chip is found by "Now after"; screens run on demand and were not run.
- No Go changed.

### Pictures

In the coordinator's hotfix-40-work/lane2/shots/, before (the base UI) and after (this lane's), as lead in the made-up Project A; INDEX.md says whose view each is. When you approve at 1280 in Graphite dark and Slate light and on a 390 phone; the app bar at 1,100, 1,110, 1,140 and 1,280; the design page at 1280 before and after.

### Left open

- The range is measured for 158's bars: lead's four-letter handle, a one-digit Needs me count, and keys of two and five letters. A key of up to ten letters, a longer handle or a wider count needs more room, so such a bar can still draw its switcher's tile over Needs me above 1,200.
- plan-review.html's Now chip says "after PA-20, before loose work"; the product says only "after <arc>".

| Commit | What |
| --- | --- |
| `55e0e483` | BAT-147 in the web and the design pages, with 154's checks |
| `0de46a84` | BAT-144 in the web, with 158's drawn-children sweep |
| this record's commit | This section |

## Review

Round 1, on f92596ba (both lanes), against R367 to R370, the cards, the coordinator's calls for lane 2 and the corrected design pages.

### Direction fit

- **BAT-142, BAT-127, BAT-126** do what R367 asks: the arc page reads every cut row whole before it draws, in every phase; after each call's action focus lands on the arc's current step, on desktop, phone and WebKit; and focus returns to the opener in WebKit, fixed once in the house dialog. One reader of the shared items key was missed (finding 1, applied).
- **BAT-147** matches the calls and the corrected plan-review.html side by side at 1,280: the label and Then put it in level with step 1, no line under the label, the hairline, the chips stacked, "Now after PA-7" as the chip's words and accessible name. One column at 1,000 and 1,199 and on a 390 phone is unchanged but the Now label, in Graphite dark and Slate light; three columns from 1,200.
- **BAT-144** meets the call for the bars 158 measures (keys of two and five letters, a one-digit count, lead's handle), not for longer keys (finding 3).

### Findings

| # | Severity | Finding | Evidence | Fix |
| --- | --- | --- | --- | --- |
| 1 | should | Choosing Hand off on a ticket (or an arc's peek) redrew every cut row cut: web/src/pages/ticket/Handoff.tsx read `itemsKey` with a plain item.list fetcher, and the key keeps the last fetcher mounted, so the items block drew cut rows until it remounted. | Probe: the whole Done when on the page before, none after Hand off was chosen. | Applied at e013852b: the hand-off reads through `readItems`. |
| 2 | should | The landing takes focus the person has moved: Shape this by Enter, focus moved to Needs me before the arc redrew (its reads held 2.5 s), and focus went to the step "To shape" once it drew. | Probe log: "moved focus to: A Needs me, 3", then "focus is on: SPAN To shape". | Fold: land only while focus is on the page (body or main), inside the arc's call, or on a control the redraw removed; else drop the ask. |
| 3 | should | The bar with a ten-letter key (QUARTERMAS, an operator's nav): at 1,100 (of 1,100, 1,150 and 1,199 measured) the bar is wider than the window, so the page scrolls sideways and the account's handle is cut at the edge; at 1,200 the tile and arrow draw 34 pixels past the switcher and 18 over Needs me, past it to 1,231. With a three-digit count and a 20-letter handle as well, the page scrolls sideways from 1,100 to 1,201, and the tile draws over Needs me to 1,331 (108 pixels at 1,200) and past the switcher to 1,351. The record's Left open names the overlap above 1,200, not the sideways scroll. | Probe at 1,100 to 1,400; pictures bar-real-1100, bar-real-1200, bar-long-1250 (the count and handle set in the page, a layout probe). | Fold or card: the switcher never shrinks below its tile and arrow at any width, its name yielding first (min-width 0, cut with an ellipsis), and the nav folds behind Menu where the bar does not fit, by measurement, not one width. |
| 4 | should | Read cost: a plan of 49 items, 20 cut, costs 2 item.list pages and 20 item.get on every load of the arc page and again on every live change of its items; Needs me pays the same 20 item.get for one Plan review row, which only counts open items; Checking and Done read each cut row twice (readItems, then the outcome's own whole read). | Probe log: "arc page load: item.list 2, item.get 20", the same after one item.add, "Needs me load: item.list 3, item.get 20". | Fold: keep whole reads by item id and version, so a reload reads only the rows whose version moved, and the outcome's read reuses them. |
| 5 | nit | A member's bar from 1,100 to 1,199 hides the workspace name with 345 to 444 pixels free: the rule assumes an operator's nav. | Probe; picture bar-member-1150. | With finding 3's fix the name shows where it fits. |
| 6 | nit | The approve dialog says "It goes into Now 2" beside the chip's "Now after PA-7". It is right (PA-7 is Now's first) but asks the reader to count. | Probe; picture approve-dialog-now. | Coordinator's wording call: "It goes into Now after PA-7". |
| 7 | nit | The step focus lands on is a span with no role: a screen reader reads its label ("To shape"), and not that the arc moved. | The strip's aria snapshot lists the steps as plain list items. | Optional: an accessible name such as "Now at To shape". |
| 8 | nit | Mutant 4's killer is narrow: 158 caught the rule's removal only on ATLAS at 1,100, by 3 pixels; PA's bars pass without it. | Mutant run below. | A longer key in 158 once finding 3 is fixed. |

WebKit's pressed opener (lens 3): a dialog opened by a key takes the focused control (a key forgets the press); a dialog a timer or the feed opens after a click on another control returns focus to that control, as Chromium does, where the click focused it; an opener gone from the page falls back to returnFocus or the main region. No finding.

### Applied

- e013852b: Handoff.tsx reads a ticket's items through `readItems`. Spec 72 "the items block keeps a cut row whole once the hand-off reads the same items" (keep), desktop: red on the lane's UI at its last check (72:184, the whole Done when not found after Hand off), green on the review's UI.

### Mutants

| Mutant | Killer | Restored |
| --- | --- | --- |
| `readItems` reads no cut row whole (its cut filter always false) | ItemsBlock.test.ts "reads each row the list cut whole with item.get, and no other" | cmp equal to HEAD |
| The landing lands while a dialog is still open | landing.test.ts "waits for a dialog still open to close, after it gives focus back" | cmp equal to HEAD |
| Dialog ignores the pressed opener | Dialog.test.tsx "goes back to the control a click pressed, where the click focused nothing" | cmp equal to HEAD |
| The 1,100 to 1,199 rule's `.switcher { flex: none }` removed (a binary built for it) | 158 "No item of the app bar wraps or draws over another…", desktop: "/team?ws=ATLAS at 1100: Switch workspace: ATLAS · Atlas: 1 lines, 36 high, 3 drawn past its box" | cmp equal to HEAD; the UI build restored, diff -r equal |

### Checks

- Reconciled, not rerun: lane 1's 150 to 159, desktop and phone, 89 declared and 89 passed, none disabled; lane 2's 158, p35, p10, 154 and 163, desktop and phone, 38 declared and 38 passed; 154 on WebKit 3 and 3; 158 on WebKit 5 and 5 (a scratch config).
- The review's: typecheck clean; Vitest Handoff.test.ts and ItemsBlock.test.ts, 8 passed; spec 72, desktop and phone, 19 declared, 11 passed and 8 disabled (the screens, on demand), against a binary with e013852b and mutant 4's CSS, which touches only the bar from 1,100 to 1,199.
- Probes, a scratch spec never committed, on the lane's UI: the read counts, the hand-off, When you approve at 1,000, 1,199, 1,200 and 1,280 in both looks and on a 390 phone, the approve dialog, the landing on a phone (focus on the step, in view) and with focus moved, the bar from 1,100 to 1,400 with a ten-letter key, and a member's bar. Pictures in the coordinator's candidate-work/review28/web/probe-out/.

### Verdict

Merge, with e013852b. Findings 2 to 4 go to a fold lane or cards; none is against a ruling for the cases 158 measures. Of finding 3, the overlap from 1,200 is as before this batch (the lane's rule stops at 1,199); the sideways scroll at 1,100 is new with the rule, where the base drew the tile over Needs me instead.

## Fold: the review's findings

Findings 2, 3 with 5, 4 and 6, as R372 rules. Web only.

### Premise

Checked on f429c65e:
- **F2.** `landWhenFree` (web/src/pages/arcs/landing.ts:34-48) focused the step once the arc read the move's state (ArcPage.tsx:130), wherever focus was.
- **F3.** The nav folded only under `@media (max-width: 1099px)` (web/src/components/AppBar.module.css); from 1,100 to 1,199 a fixed step (the switcher `flex: none`, the links tight) and web/src/components/WorkspaceSwitcher.module.css:154-163 hid the name, whatever the bar held; from 1,200 `.switcher { min-width: 0 }` let the switcher's box shrink under its tile and arrow. Nothing measured.
- **F4.** `readItems` (web/src/pages/ticket/ItemsBlock.tsx:81-96) read every cut row with item.get on every fetch; the outcome in Checking and Done read every item again (ArcPage.tsx:481-487); Needs me's plan-review row (web/src/pages/needs/rows.tsx:354) read the arc's items whole only to count the open ones. item.list answers carry `total`, the items matching the filters.
- **F6.** `placeLine` (web/src/lib/arcActions.ts:84-89) said "It goes into Now ${rank}"; 154:117 pinned "It goes into Now 2".

### The changes

| Finding | Change | Commit |
| --- | --- | --- |
| F6 | The approve dialog names Now in the chip's words: "It goes into Now after PA-7", or "It goes into Now" while Now is empty. 154 pins "Now after" Checkout. | `04e17151` |
| F2 | The landing lands only while focus is on the page itself (body or the main region, where focus goes when the redraw removes its control) or inside one of the arc's calls (every call's container is marked `data-arc-call`, Send back to shaping… and Reopen… among them, whose button the redraw reuses); else the ask is dropped and focus stays. A landing is said in a polite live region in the steps strip, "PA-1 moved to To shape". Guard `ui_arc_landing_free`. | `747234f0`, `ece1ad54` |
| F4 | `wholeItem` keeps each item.get by ticket, item and the version the list gave, so a reload of the key, or a live change, reads only rows whose version moved; a failed read is not kept. `readItems` and the outcome's read both go through it, so Checking and Done read each cut row once. Needs me's plan-review row reads item.list `state=open&limit=1` under its own key and counts `total`, reading no row whole. Guard `ui_items_whole_kept`. | `4298c2c8` |
| F3 | From 1,100 the bar measures what fits as it lays out (`useFit` in AppBar.tsx: a ResizeObserver on the header, a MutationObserver on its words, the fonts' load): the whole bar with the switcher's name (whole, or at least 48 pixels of it before its ellipsis); else BAT-144's step, the tile and arrow whole, no name, the links tightened; else the nav folds behind Menu, as below 1,100. The steps are `data-fit` on the header, tried in that order, at any width from 1,100. Below 1,100 nothing changes. | `b13346f9` |

"Reload" above is a refetch of the items key (a live change, or the page's own reload after a call); a browser reload starts with nothing kept.

Decisions within the brief: the landing is said only when focus lands (where the person moved focus, nothing is said); BAT-144's step applies wherever it is what fits, above 1,199 too (an operator's bar with QUARTERMAS shows the tile, not the name, at 1,200 and 1,280); the name's floor is 48 pixels, about four letters. Left as it was: the phone's pinned approval line still says "then Now 3" (`approveFootLine`), outside finding 6.

### Read counts

The review's 49-item world (20 rows cut), its probe rerun on the lane's UI and on this fold's:

| Read | Before | After |
| --- | --- | --- |
| The arc page's first load, Plan review | item.list 2, item.get 20 | item.list 2, item.get 20 |
| One live item.add while the page is open | item.list 2, item.get 20 | item.list 2, item.get 0 |
| Needs me's load, the arc's Plan review row on it | item.list 3, item.get 20 | item.list 2, item.get 0 |

Checking and Done: each cut row read once (Vitest below), where it was read twice.

### Tests and their red runs

- Vitest arcActions.test.ts "names Now in the chip's words…" (keep): red with the old `placeLine`.
- Vitest landing.test.ts "leaves focus where the person moved it…" (keep): red with `ui_arc_landing_free` off. "lands from inside the call, from the page, and where the redraw removed the control…" (keep): green both ways; it pins the three places the landing may take focus from.
- Vitest ItemsBlock.test.ts "keeps each whole read by item and version…" (keep): red with `ui_items_whole_kept` off (2 reads where 1).
- e2e 154 "focus the person moves while the arc redraws stays where they moved it" (keep), desktop and WebKit: the review's held-read probe as a test; red on the lane's UI, desktop and WebKit (toBeFocused on Needs me).
- e2e 154 "after each arc call's action…" now also reads the live region at each landing (merged into the test): red on the lane's UI (no region).
- e2e 154 "plan review: the call…" pins "It goes into Now after" Checkout: red on the lane's UI ("Now 2").
- e2e 158 "A ten-letter key, a 20-letter handle and a three-digit count…" (keep), desktop and WebKit: QUARTERMAS, a real workspace; the operator's bar as it is, then with the count at 128 and the handle at 20 letters (their reads rewritten); a member whose handle is 20 letters, the count at 128, whose bar must show the workspace's name at every width. Red on the lane's UI, desktop and WebKit: the operator's bar scrolls the page sideways at 1,100.
- e2e 158 "No item of the app bar wraps…" (keep): the switcher's check is now its tile and arrow whole and its name readable where it shows, at every width; it waits two frames after each resize, as the bar measures after layout. Red on the lane's UI at 1,200 to 1,230 (the name cut under 48 pixels). Its widths are shared with the new test.

### Checks

On b13346f9, SQLite, `--workers=1`, against a binary built with the UI:
- Web typecheck clean; Vitest of the touched files, 5 files, 34 passed; full Vitest `--maxWorkers=2`, 159 files, 1431 passed; `npm run build` (check-bundle clean); web guard-check, 193 cases as expected (191 and the two new ones).
- Playwright 150 to 159, p35, p10 and 72, desktop and phone: 111 passed, 8 skipped (72's screens, on demand). 154 on WebKit: 4 passed. 158 on WebKit, every test (a scratch config, deleted): 6 passed.
- No Go changed.

R90 triage: one failure, in the fold's own change. The first green run of 154's "after each arc call" failed at Reopen…: its button sat outside the call's section, and the redraw reused it as Send back to shaping…, so focus was on a live control outside the call and the landing was dropped. Every call's container is now marked as the call (`ece1ad54`); green after.

### Pictures

In the coordinator's hotfix-40-work/fold/shots/, before (the lane's UI) and after, each the bar alone at 1,100, 1,200 and 1,280 with QUARTERMAS: `operator-view-at-*.png`, lead's view as the operator (Docs, Grants, Lint and Server admin in the nav); `member-view-at-*.png`, a member's view, handle alexandra-whitfield2. After: the operator's bar folds at 1,100 and shows the tile at 1,200 and 1,280; the member's shows the name at all three. Before: the operator's page scrolled sideways at 1,100 and the name was cut to nothing at 1,200; the member's showed no name at 1,100.

| Commit | What |
| --- | --- |
| `04e17151` | F6 |
| `747234f0`, `ece1ad54` | F2 |
| `4298c2c8` | F4 |
| `b13346f9` | F3 |
| this record's commit | This record |

## Fold check

An independent check of the fold (`04e17151` to `7a611228`, on the reviewed `f429c65e`), against R372 and the review's findings 2 to 6.

### Direction fit

The fold does what R372 and the review's fixes ask: the landing takes focus only from the page or the call, and says so; the bar measures what fits from 1,100, whatever the key, handle or count, with BAT-144's step between the whole bar and the fold; whole reads are kept by item and version, and Needs me counts without reading rows whole; the approve dialog names Now as the chip does. Below 1,100 nothing changed.

### Reconciled, not rerun

- Playwright 150 to 159, p35, p10 and 72, desktop and phone: 119 declared (`--list`), 111 passed and 8 skipped (72's screens, on demand). 154 on WebKit: 4 declared, 4 passed. 158 on WebKit (the scratch config): 6 declared, 6 passed. The run's exit 0; the binary built at `b13346f9` with a clean tree; `7a611228` changes only this record.
- Red runs on the lane's UI: 154's three changed or new tests, desktop and WebKit, and 158's two, desktop, and the ten-letter test on WebKit, all failing as the fold's record says.
- Relayed: typecheck, full Vitest (159 files, 1,431 passed), the build and guard-check (193 cases).

### Probes

A scratch spec, never committed, against the fold's binary, desktop and WebKit; pictures and logs in the coordinator's hotfix-40-work/check/.
- **The bar, QUARTERMAS**, lead's view as the operator and a member's whose handle is 20 letters, at 1,100, 1,150, 1,200, 1,280 and 1,400, both engines: nothing past the bar's end or over another item, no sideways scroll, the switcher's tile and arrow inside its box at every one. The operator's bar folds at 1,100 and 1,150, shows the tile at 1,200 and 1,280, and the whole bar at 1,400; the member's shows the whole bar at all five, the name 68 pixels wide at 1,100 and 128 from 1,200. Looked at side by side in the pictures: nothing drawn over anything.
- **Layout passes**: 62 resizes, 1,100 to 1,400 and back by 10s. A measure sets data-fit one to three times: the most in one resize was 6 for the operator (two or three measures; what started the extra ones is not isolated) and 2 for the member, 123 and 64 over the 62 in Chromium, 119 and 61 in WebKit; the fit changes at the same widths both ways (fold to 1,150, the tile 1,160 to 1,280, whole from 1,290), so nothing flips back and forth; no data-fit change in a quiet 1.5 seconds after; no ResizeObserver error.
- **Menu open while the count changes**: the operator's bar at 1,100, Menu's list open, focus on Decide in it, the count's words changed: one measure, the list stays open, focus stays on Decide, the bar stays folded. Both engines. The change kept the fit; a change that unfolds the bar while the list is open was not tried.
- **A font that loads late**, the operator at 1,160, the fonts held 2.5 seconds: in Chromium the bar measures again when they load and shows the tile, as a fresh measure does. In WebKit no `loadingdone` fires, and the bar stays folded where a fresh measure shows the tile (finding 1).
- **Below 1,100**: no data-fit at 390, 800 and 1,099, and the bar's pictures at those widths are byte for byte the lane's (cmp).
- **The landing**, Shape this by Enter with the arc's reads held: focus moved to Needs me in the bar, to Board in the bar, or to the comment box stays there, and the live region says nothing; focus on the page, or left inside the call, lands on To shape, and the region says "PA-29 moved to To shape".
- **Kept whole reads**, an arc of six items, two cut, in Plan review: the first load reads item.list once and item.get twice; an item.update elsewhere while the page is open moves the item's version, and the page shows the new Done when whole, the old one gone, reading item.get once (the moved row only). Needs me's Plan review row says "plan-1 will create 6 tickets" where item.list's open total is 6.
- **A viewer who can't read the ticket** gets nothing from the kept reads (read from the code, not run): they live in the open page's memory only, so a reload or another tab starts empty, and every use follows an item.list of the ticket that succeeded and named the row's id and version.

### Mutants

All three in one UI build (their code paths are apart; each killer runs only its own). Each restored, cmp equal to HEAD; the UI build put back, diff -r equal to the head's.

| Mutant | Killer |
| --- | --- |
| `useFit` never folds (its last step is the tile, not the fold) | 158 "A ten-letter key, a 20-letter handle and a three-digit count…", desktop: "the operator at 1100" to 1105 |
| The landing ignores where focus is (`free()` not asked) | Vitest landing.test.ts "leaves focus where the person moved it…"; 154 "focus the person moves while the arc redraws…", desktop (toBeFocused) |
| The kept read's key without the version | Vitest ItemsBlock.test.ts "keeps each whole read by item and version…"; the check's probe: after the edit elsewhere the old Done when stays, item.get 0 |

### Applied

- `780a622f`: the phone's pinned approval line names Now in the chip's words, "then Now after PA-7", or "then Now" while Now is empty (`approveFootLine` takes the arc last in Now, as `placeLine` does). Vitest arcActions.test.ts "names Now in the chip's words…" (keep): red before the change ("then Now PA-7").
- `21240c7c`: the steps strip's live region says two landings in a row on the same state: `useSaid` (landing.ts) clears the words, then says them 100 ms later. Vitest said.test.tsx, a component test (keep): red with the words set at once (the second saying changed nothing in the region).
- Checks on them: typecheck clean; Vitest arcActions, said, landing and ArcDecisionsNone, 20 passed; on a binary built at `21240c7c`, 154 desktop and phone, 14 declared, 14 passed, and on WebKit 4 and 4.

### Findings

| # | Severity | Finding | Fix |
| --- | --- | --- | --- |
| 1 | should | In WebKit a font that loads after the first measure leaves the bar as measured with the fallback font: at 1,160 the operator's bar stays folded where it fits with the tile. WebKit fired `loading` but no `loadingdone` on the page's fonts. Here the fallback is wider, so the bar errs toward the fold; a narrower fallback would leave the whole bar where it no longer fits (inferred). | Card or fold: measure again on `document.fonts.ready` after each `loading`, with the probe's held-font case on WebKit as its test. |
| 2 | nit | Sign-out in a tab leaves the kept whole reads in memory (the cache's clear doesn't reach them). Harmless, as each use follows a successful item.list. | Optional: forget them on sign-out. |

### Verdict

Merge, with `780a622f` and `21240c7c`. Finding 1 goes to a card; it is WebKit only and, with these fonts, errs toward the fold.
