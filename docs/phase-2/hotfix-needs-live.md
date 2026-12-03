# Hotfix: Needs me shows new rows when nothing would move under the pointer (BAT-34)

**Summary.** Needs me held every new row behind "n new", even when it showed no rows, so the page kept saying nothing waits on the viewer while the bar's count rose, and "n new" was a plain small button that was easy to miss. Under R175, new rows now appear at once when nothing would move under the pointer, are marked new for a moment in the accent's tint, and otherwise wait behind "n new", drawn as needs.html's accent pill.

## Premise

The report (BAT-34): Needs me was left open; the bar's count rose while the page still said nothing waits on you, and "n new" was easy to miss.

Confirmed at 6a06a11:
- `web/src/pages/Needs.tsx:126-135`: the live feed's `onEvents` sets `holdNext` before it reads again.
- `web/src/pages/Needs.tsx:90-104`: the next read, with `holdNext` set and a list already shown, keeps the shown list and sets `fresh` to the number of new rows. It does so even when the shown list has no rows, so an empty page stays empty ("Nothing waits on you.", `Needs.tsx:220-221`) while the bar's count rises.
- `web/src/pages/Needs.tsx:179-183`: "n new" is a plain `Button size="sm"` (`data-testid="needs-new"`). `docs/design/blend/needs.html:613` draws `.feed-btn.new`, the accent pill (`docs/design/blend/blend.css:1235-1236`: the pill radius, `--accent-edge`, `--accent-bg`, `--accent-strong`, no shadow). needs-phone.html draws no held rows; its title row is the same title and Live.
- The kit has no pill of that look. The ticket stream draws its own (`web/src/pages/ticket/Stream.module.css:425-466`, `.feedButton` and `.newEntries`).

Other lists that hold new rows behind a count:
- Decide (`web/src/pages/Decide.tsx:234-266`, `:548-554`): news waits behind "n updates: show", except that an empty queue reads again at once (`emptyRef`, `:241-243`). The pointer, focus and hidden-tab parts of R175 are missing.
- The ticket's stream (`web/src/pages/ticket/Stream.tsx:224-230`, `:358-372`): new entries wait behind "n new entries: show", except that a stream showing nothing loads them at once. The same parts are missing.
- The board (`web/src/pages/Board.tsx:207-229`, `web/src/lib/board.ts:53-82`): changes in place at once, and holds what would reorder, add or remove cards behind "n updates" (board-states.html draws `btn sm`).

## Plan

- One rule in `web/src/lib/`, under a guard: new rows show at once when the list shows no rows, when the tab was hidden since the last read, or when neither the pointer nor the focus is in the list and no row's action is in flight (a busy button in the list, or an open dialog); otherwise they wait.
- Needs me: the rule decides each read the feed brings; rows that arrive at once are marked new (the accent's tint, faded; under reduced motion a still tint) and removed after a few seconds; a polite live region says how many arrived. "n new" becomes a kit pill equal to `.feed-btn.new`.
- Decide and the ticket's stream take the same rule.

## Verification standard

- A unit test of the rule under its own guard case, red with the guard off.
- Playwright 54 extended, red before the change: an empty page that gains a row from another actor shows it without a click; with the pointer over the list the new row waits behind the pill; the pill has the accent's colours; the same at the phone width.
- The typecheck, Vitest, the build with its bundle check, the guard cases, and every spec touching Needs me's and Decide's live updates, whole.
- Captures in Slate light and Graphite dark at 1280 and 390, beside needs.html.

## The change

- `web/src/lib/atOnce.ts`: the rule. `showAtOnce` (under the guard `ui_news_at_once`) shows new rows at once when the list shows no rows, the tab was hidden since the last read, or neither the pointer nor the focus is in the list and no row's action is in flight. `stillnessOf` reads the list's elements: the pointer by `:hover`, the focus by `activeElement`, an action in flight by a busy button (`aria-busy`, which the kit's `Button busy` sets) in the list or any open modal dialog. `useAtOnce` counts the tab as hidden from `visibilitychange` until the next read the feed brings. `useFresh` keeps the rows that appeared at once, and how many, for 4 seconds.
- `web/src/theme.css`: `[data-fresh]`, the accent's tint (`--accent-bg`) held, then faded to the row's own over 4 seconds. Under reduced motion it does not animate; the tint stays still until the mark is removed.
- `web/src/ui/FeedButton.tsx`: the kit's feed pill, equal to blend.css's `.feed-btn`, and with `news` to `.feed-btn.new`. Only tokens: `--radius-pill`, `--accent-edge`, `--accent-bg`, `--accent-strong`, `--control-h-sm` (44 pixels on a phone or a touch screen).
- Needs me: the read the feed brings shows at once or waits by the rule; the list is the sections (`data-testid="needs-list"`), not the head, so the pill and the urgency filter do not hold rows back. "n new" is the kit's pill. A polite live region says "n new rows shown".
- The header comments of Needs.tsx, Decide.tsx and Stream.tsx state the rule as it now is.

## Every list that holds new rows behind a count

| List | Before | Now |
|---|---|---|
| Needs me (`pages/Needs.tsx`) | every new row behind "n new", even on an empty page | R175's rule; new rows marked new; "n new" the accent pill (needs.html) |
| Decide's queue, Answer and Ratify tabs (`pages/Decide.tsx`) | behind "n updates: show", except on an empty queue | R175's rule over the rows and, on a phone, the card open above them; new rows marked new and counted in a polite live region. "n updates: show" keeps `Button size="sm"`, as the kit's "Updates waiting" (index.html) draws it. Batch mode, a search and the Decided tab keep news behind the count, as before |
| A ticket's stream (`pages/ticket/Stream.tsx`) | behind "n new entries: show", except on an empty stream | R175's rule over the timeline, its composer among it, so a person writing holds news; new entries marked new and counted in a polite live region. Both its pills ("Show older entries", "n new entries: show") are the kit's FeedButton |
| The board (`pages/Board.tsx`, `lib/board.ts`) | changes cards in place at once; holds what would reorder, add or remove cards behind "n updates", and freezes while a card is dragged | unchanged: it holds moves of cards already shown in columns, not new rows in a list, and board-states.html draws its control as `btn sm`. Named for the coordinator in the hand-back |

Decide decides when the news arrives (the feed's `onEvents`), before the queue reads again; Needs me and the stream decide when the read that brings the rows comes in.

## Commits

| Commit | What |
|---|---|
| `d64c4d0` | Playwright 54: the pointer on Needs me's rows holds "1 new", the pill has the accent's colours, and an empty page shows a new row at once, marked new. Committed first, red against the UI as it was |
| `8956b14` | The fix: `lib/atOnce.ts` and its unit test and guard case, `ui/FeedButton`, the tint in `theme.css`, Needs me, Decide and the ticket's stream; Playwright 28, p01, p23 and the screens pass hold the pointer on the list where they want news held, and 28 and p23 check news at once |
| `0ce8f5e` | This record |
| `78b5537` | Decide's queue, read again at once, clears the feed's "since read" marks, as "n updates: show" does: the read is news to no row. p23 checks that an amendment read at once shows no mark |
| the record's last commit | The checks after `78b5537` |

## Checks

All on SQLite. Playwright with `BATON_E2E_UI=proxy`: a baton built from this tree with the UI embedded as it was at 6a06a11, and the proxy serving `web/dist` built from the tree under test.

| Check | Result |
|---|---|
| `npm run typecheck` (the app, and every Playwright spec) | clean |
| `npx vitest run --maxWorkers=2` | 73 files, 659 tests passed |
| `npm run build`, with its bundle check | built; 8 files, nothing inline, nothing from another origin |
| `npm run guard-check` | 125 cases as expected, `ui_news_at_once` among them |
| Playwright 54, p23, 28, p01, 47, 48, 53 and 58 (Needs me live, Decide live, the stream's news, an agent's answer in the stream, Needs me, its phone layout, Check and FYI, Check's links), `--workers=2` | 39 passed: desktop, phone and webkit |
| The screenshot pass, `zz-screens.spec.ts`, on screens, screens-phone and screens-webkit | 84 passed |

**Red runs:**
- The unit tests `showAtOnce (ui_news_at_once)` with `BATON_GUARD_OFF=ui_news_at_once`: 3 failed of 3.
- Playwright 54 (`d64c4d0`) against the UI as it was at 6a06a11: 6 failed of 6. The held case failed at the pill's colours (the plain button's surface, hairline and text, not `--accent-bg`, `--accent-edge` and `--accent-strong`); the empty page's case failed at the row, which stayed behind the count.
- The new Decide test in p23 and the new part of 28 against the UI as it was at 6a06a11: 3 failed of 3. Decide's row did not show at once; the stream showed 3 entries, not 4.
- p23's mark check against Decide.tsx as it was at `8956b14`: 1 failed of 1, the amended row read "amended since read".

After `78b5537`: Vitest 73 files, 659 tests passed; the typecheck clean; p23 whole, 6 passed.

**Captures** (not committed; in the lane's scratch folder, `shots/`): the head with "1 new" and a new row's tint, in Slate light and Graphite dark at 1280 and 390, each beside needs.html's head with "2 new" at the same width. The pill sits beside Live in the accent's tint, edge and strong words, as needs.html draws it; at 390 it is the kit's 44-pixel target, and the urgency filter wraps under it. The tinted row is the accent's tint over the row, held still under reduced motion.

**What the tests cover:**
- The unit test covers each part of the rule, and `stillnessOf`'s focus, busy button, open dialog and several elements. jsdom matches no `:hover`, so the pointer is covered by Playwright only.
- Playwright 54 covers Needs me on desktop, phone and webkit: held behind the pill with the pointer on a row, at once on an empty page, the tint under reduced motion, its removal after 4 s, and the live region.
- p23 (desktop) covers Decide's queue: at once, marked new, with the pointer away; behind "n updates" with the pointer on a row. 28 covers the stream both ways on desktop and phone.
- Not covered by a test: the hidden tab (a headless page is always visible), and the tint's fade with motion allowed.

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| Decide's queue, read again at once, kept the feed's "amended since read" mark on a row the read had brought up to date (found in review of `8956b14`, before any check failed) | product defect | the at-once path set the marks as the held path does, and nothing cleared them | `78b5537` | p23 whole, 6 passed |
| The capture spec, a temporary spec not committed, failed the fixture's check that a page makes no request off its origin | tooling, of the capture only | it opened needs.html from a file to draw it beside the app; every capture was written | none needed: the spec is deleted | none |

No other check failed.
