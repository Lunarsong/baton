# Hotfix batch 29, the board's card and scroll bar

Two board fixes from the owner's reports, built as the owner chose them: the card's held chip (BAT-138, the owner's BAT-D81: option C) and the pinned scroll bar (BAT-139, the owner's BAT-D82: option B). Web only. Product-wide (R147): they work the same on any operator's server. The design is design-work/board-card (options.md, shots/INDEX.md and its drawing spec), kept with the coordinator's work.

## Premise note

Checked on this branch's base, 3ebe0006:
- **The agent twice.** A held card draws its holder line (web/src/pages/board/CardView.tsx:229-243: face, "name · host", the lease ring and minutes) and then its foot (:244-258: each assignee's face and handle, or No assignee, and the age). Assign on claim (R367) makes a claimer its ticket's assignee, so the holder is usually in the foot too. The hover text comes from holderTitle (web/src/lib/claims.ts:31), which carries the responsible human (R367, R369); the line says it to a screen reader in a visually hidden span (CardView.tsx:240).
- **The flag row** (CardView.tsx:169-227) shows only when the card has a flag; the claim badges come from claimBadges (lib/claims.ts:106) in board-3.html's order.
- **The lease** is LeaseRing (web/src/ui/LeaseRing.tsx): the ring empties as the lease runs down and the words and ring take the warning's tone when renewals stop (BAT-D43). Its own title says "Lease: 15 min left".
- **The board** (web/src/pages/board/Board.module.css:165-174) is a flex row, `align-items: flex-start`, `overflow-x: auto`, 12 pixels of foot padding and no height of its own, so its sideways bar sits under its tallest column. The page has 48 pixels of foot padding (:10-12), and Layout's main adds the quick-action button's room under the last row (web/src/components/Layout.module.css:12-16, D68). The edges' fades are measured in Board.tsx:641-660; the board region is Board.tsx:1238-1250.
- **The phone** shows one column at a time and its board never scrolls sideways (Board.module.css, the 699-pixel block: `display: block; overflow: visible`); usePhone is the same 699-pixel query (web/src/lib/hooks.ts:25).

The plan: the chip's words in lib/claims.ts, the chip in the card's flag row with the ring LeaseRing draws, the holder line and its styles removed; then a bar after the board, kept in step with it, pinned to the window's foot, the board's own bar hidden, and the columns' least height measured to the window's foot. Each behaviour is pinned red first: Vitest for the chip's words and accessible name, e2e for the chip, the foot, the bar's place on the three boards and its sync.

## The changes

| Commit | Change |
|---|---|
| 224bf15e | **BAT-138, the held chip.** A held card has no holder line. The first flag in its flag row is a chip: the lease's ring (LeaseMark, the ring LeaseRing draws, now exported alone) and "held · 15 min", or "held by impl-2 · 15 min" when the holder is not an assignee. heldChip (web/src/lib/claims.ts) says the words; the chip's title and accessible name (role img) carry the host, the responsible human (R367, R369) and the lease: "Held by plan-1 on box-a, lead’s agent; lease 15 min left", with "; renewals have stopped" and the warning's tone when renewals stop. The ring empties as the lease runs down, as before. The foot shows the assignees only, or No assignee, and the age. A line is 22 pixels; a long holder's words wrap inside the chip, so the busiest flag row stays inside the card. The holder line's styles are removed. Specs: 100, 108 and 197 read the chip; 161 checks the chip beside Not moved, and a long-handled holder that is not an assignee beside idle holder, Not moved, For you and Paused, at 1024, 1280, 1440 and 390. e2e/support/claims.ts's heldTicket can assign the ticket before the claim, since a claim never replaces an assignee (R367). |
| 38f74beb | **BAT-139, the pinned bar.** After the board, a bar of its own (aria-hidden, not a stop for Tab) is sticky at the window's foot while the board is in view, as wide a scroll as the board, kept in step with it both ways; the board's own bar is hidden. Board.tsx measures --reach, the room from the board's top to the window's foot less the bar, as the board, the page above it or the window change size; the board and its columns are at least that tall, so the wells reach the bar on any board. The page's 48-pixel foot padding is gone on a desktop. The quick-action button's room under the last row (D68) moves inside the wells and the lanes on a desktop board (Layout's main takes none there), so the board and its bar still reach the window's foot. The root's scroll padding keeps a card scrolled into view above the bar. The phone is unchanged. Specs: 198 (new) and p27 (a well reaches the window's foot, where it ended with its content). |
| 615914a4 | **BAT-139, the echo.** Each scroll hears the other a frame late, so a key that moved the board on before the bar's echo arrived was pulled back to the old place (p29 at 1440 found it). Each side remembers the place it gave the other and passes over it when it is heard. 198 pins it. |

## Side by side

Every picture is the owner's view: signed in as lead (a workspace admin) in a made-up Project A, on a scratch server running this branch's build, Slate light, with the design's classic scroll bars injected as its drawing spec did (a Mac with a mouse attached, or "Show scroll bars: Always"). The worlds, framing and windows are the design's. Each pair is one picture, the design's drawing at the left and the build at the right, in the coordinator's lane folder (lane/shots, side-*.png).

| Pair | Verdict |
|---|---|
| 1280 card (lanes by holder) | Matches option C: no holder line; "held by impl-2 · 15 min" on PA-2, "held · 15 min" on PA-1 and PA-3, first in the flag row with the ring; each foot shows the assignees only. Card heights and places are the drawing's. |
| 1280 card's hover text | Matches, with the responsible human R367 adds: "Held by plan-1 on box-a, lead’s agent; lease 15 min left" (every e2e agent's connection names lead; the drawing's world had none). |
| 390 card (in-progress tab) | Matches option C at the phone's column width. |
| 1280 empty, one-ticket and large boards | Match option B: the wells reach the window's foot, the bar is pinned there, the first screen of the large board included. The app bar's Docs link is the installed build's, newer than the drawing's. |
| 1280 large board's foot | One difference: the backlog well ends about 72 pixels below its last row where the drawing shows about 26, since the brief keeps the quick-action button's room (D68) under the last row and the drawing had removed it. The bar is at the window's foot as drawn. |

## Checks

| Check | Result | Red run |
|---|---|---|
| Vitest, the chip's words and accessible name (claims.test.ts heldChip; CardView.test.tsx, new) | 17 passed | Before the change: 4 failed (heldChip missing; the holder line drawn, no chip). |
| e2e, the chip, the foot, the busiest row, the bar's place on the three boards, lanes, and the two scrolls in step (100, 108, 161, 197, 198, p27) | Green in the run below | The new specs against the base build's UI (3ebe0006, served by the e2e UI server in front of this branch's binary; the server code is the same): 11 failed, each for the missing chip, the missing bar or a well that ended with its content; the phone's 198 case (no bar, as before) and the specs' other cases passed. |
| e2e, the echo (198) | Green | Against 38f74beb's build: 3 failed, "the board stays where it moved: expected 500, received 200" on desktop (two boards) and WebKit. p29 at 1440 had failed the same way (3 runs). |
| Typecheck | Passes | |
| Full Vitest (--maxWorkers=2) | 161 files, 1441 tests passed | |
| npm run build and a binary | Built; check-bundle passes | |
| Playwright, board, card, claim, lane and drag specs and 04, 05, 06, 16, p27, p29 (22 files) on desktop, phone and WebKit, one worker | 77 passed | |

## Review

Round 1, 2026-11-10, an adversarial review of 62ae19a3 against its base 3ebe0006.

**Direction fit.** The card is the owner's option C and the board option B, side by side with the design's drawings (the 1280 card in lanes by holder and the large board's foot): no holder line, "held · 15 min" or "held by impl-2 · 15 min" first in the flag row with the ring, the assignees alone in the foot; the wells reach the window's foot and the bar is pinned there. R374 to R378 do not touch the board's card or its scroll. The one difference is the one this record names: the quick-action button's room (D68) under a long column's last row, about 72 pixels where the drawing has about 26, which the lane's brief kept; it is the coordinator's call.

**Findings.**

| Severity | Finding | Evidence | Fix |
|---|---|---|---|
| should (design, for the coordinator) | Scroll bars that take no room (a Mac with only a trackpad) leave no visible sideways bar. The pinned bar is a 1-pixel box and the board's own bar is hidden while the pinned one shows, so an overlay thumb has no room to draw: the edge fades, a swipe and the keys are the only way to find and do the sideways scroll. | The review's probe with Chromium's hidden bars: the bar 1 pixel high (offsetHeight 1, clientHeight 1) at 1280x800, 1024x700 and 1280x500, the board's own bar hidden (data-bar). That an overlay thumb is clipped to its 1-pixel box is inferred, not seen on a trackpad-only Mac. | When the bar measures no thickness (offsetHeight less clientHeight is 0), give it room for the overlay thumb (about 10 pixels, transparent), which keeps option B's one place for the bar; or leave the board's own bar there. Not a blocker: classic bars work, and a swipe and the keys still scroll. |

Checked and sound: every holder state in the chip's words, hover text and accessible name (fresh, running down, not renewing, expired "held · ending", a person's claim "on web", a holder who is not an assignee, an unassigned ticket, the responsible human), pinned by claims.test.ts and CardView.test.tsx; the chip beside For you, Not moved and Paused at 1024, 1280, 1440 and 390 (161); a board that fits has no bar; the bar and the board stay in step both ways, through the keys and across window sizes.

**Mutants** (each restored and proved with cmp against HEAD):

| Mutant | Killed by |
|---|---|
| The chip ignores not renewing (heldChip treats not_renewing as false) | claims.test.ts "says the responsible human, a person's claim on the web, and a lease that ends or stops renewing" and CardView.test.tsx "names a holder that is not an assignee, and a lease that runs down empties the ring": 2 failed of 17 |
| The pinned bar does not follow the board (ends() leaves the bar's scrollLeft) | 198-board-bar on the desktop, "the bar follows the board" on the empty board and in lanes: 2 failed |
| The board does not follow the pinned bar (barScrolled leaves the board's scrollLeft) | 198-board-bar on the desktop, "the board follows the bar": 2 failed |

web/dist was built again from HEAD after the bar's mutants.

**Probe.** A scratch Playwright spec (not committed) on the lane's binary, a one-ticket board, hidden and classic bars, at 1280x800, 2560x900, 1024x700, 1280x500 and back: the bar's foot at the window's foot, the page as tall as the window, no sideways page scroll, the bar's scroll range equal to the board's; at 2560 the board fits, with no bar and no data-bar; ArrowRight on the board moved it 80 pixels and the bar followed. 2 passed.

**The lane's checks, reconciled.** The final Playwright run planned 77 and passed 77, none skipped (the one skip in that log is the scratch picture spec's phone case); the full Vitest 161 files and 1,441 tests; the red runs as recorded (11 failed on the base UI, 3 for the echo). Nothing rerun but the mutants and the probe.

**Verdict.** Merge. Open for the coordinator: the overlay bar's room, and the D68 room at a long column's foot.
