# Hotfix batch 45a: a "…" menu inside a box that clips shows every option (BAT-192)

Product-wide, no setting. Recorded 2026-11-15 18:40 GMT, on candidate-43 (4664ca8f). The owner opened the "…" menu on the bottom arc of Change focus (the Arcs page's focus editor, /w/PA/arcs/focus) and its options were cut off. Now that menu, and a document history's version menu built the same way, show every option whole: the panel is fixed to the window under its button, as a Tip is, and opens above the button when the window's foot leaves no room under it.

## Premise (at 4664ca8f)
- The "…" is Change focus's Move menu, `moveMenu` (`web/src/pages/arcs/FocusChange.tsx:311-327`), a house Popover on every arc row: Now (`:415`), Next (`:594`), Paused (`:622`), Later (`:697`) and an agent's idea (`:715`). The Arcs page itself (`web/src/pages/Arcs.tsx`) draws no Popover; R410's tips are Tips, and R411's Not in Now line has no menu, so neither changed a menu's row.
- Each lane's rows sit in `.lbody` (`web/src/pages/arcs/FocusChange.module.css:25`), a rounded box with `overflow: hidden`.
- The Popover's panel was absolute under its button (`web/src/ui/Popover.module.css:8-14`, `top: calc(100% + 6px)`), placed only sideways (`panelShift`, BAT-179). So a lane's bottom arc had its menu cut at the lane's edge, and with its button at the window's foot the panel opened under the window.
- The house already escapes a clipped edge one way: a Tip is fixed under its words, placed from them, and placed again as the page scrolls (`web/src/ui/Tip.tsx:38-58`).

## What changed
1. **A fixed Popover** (`web/src/ui/Popover.tsx`, `fixed`, `panelTop`; `Popover.module.css` `.fixed`). With `fixed` the panel is fixed to the window and placed from its button: its end (or start) edge on the button's, kept 8 pixels inside the window sideways (panelShift); 6 pixels under the button, or above it when the window's foot leaves no room under it and there is room above, else on the roomier side kept inside the window; and placed again as the page scrolls or the window resizes. It stays in the button's box in the page, so a press elsewhere, focus leaving and Esc close it as before. Without `fixed` a Popover is unchanged: a page that anchors its panel elsewhere (the board's Filter, the not-moved line, Docs' chips, the links line on a phone, the floating +) keeps its own place.
2. **Change focus's Move menu** passes `fixed` (`FocusChange.tsx:312`).
3. **A document history's version menu** passes `fixed` (`web/src/pages/docs/DocHistory.tsx:205`): it sits in the version list's rounded box (`DocHistory.module.css:6`, `.vlist`, overflow hidden), and on a phone the last version's Restore… was cut off.

The menus look as they did: the same panel, items and shadow.

## The other menus
Every house Popover (21 uses) was checked for a box around it that clips, by the overflow rules in its page's style sheets:
- Clipped, fixed here: Change focus's Move menu, a document history's version menu.
- No overflow rule on a box around the menu in its page's style sheets (only on text that ellipses, or inside the panel): the ticket page's menus (ticket, plan item, wait, Use a template, Cite an attachment), the arc page's step menu and state panel, Docs' chips, the document's More, Team's level panel, Workflow's Add a role and Add, the floating +.
- Workflow's Allow a move… sits under the map, outside its scrolling box (`Map.tsx:137-205`, the popover at `:269`).
- The links line's menus sit in the facts row, clipped sideways only (`TicketHeader.module.css:41-48`); a probe opened Remove and the children list on desktop and phone, both whole.
- The board's column "…" sits in the board's sideways-scrolling box (`Board.module.css:307-312`), which reaches the window's foot (`--reach`), so its short menu has room under it; not probed.

## Verification standard
Red first: e2e 221 against the Today build (desktop and phone), the history test red on the phone before its change; Popover unit tests. A mutant (the fixed placement undone), restored and proven with cmp. typecheck (both configs) and vitest whole under pipefail. Playwright with BATON_E2E_BUILD=1, one worker, desktop and phone, SQLite: 221 and the Arcs pages' specs 150, 151, 152, 155, 163, 217, 218, 220, and 186 (document history).

## Commits
- 24733deb web: a fixed Popover, and Change focus's Move menu uses it; e2e 221 test 1, Popover unit tests.
- f7ae9671 web: a document history's version menu uses it; e2e 221 test 2.

## Checks
- `npm run typecheck` (tsconfig.json and tsconfig.node.json): clean.
- `npx vitest run` under pipefail: 208 files, 1846 tests passed.
- Playwright, BATON_E2E_BUILD=1, `--workers=1`, desktop and phone, SQLite: 221, 150, 151, 152, 155, 163, 186, 217, 218 and 220, 84 passed. 151 (Change focus) and 186 (document history) are the changed menus' own specs.

## Red runs
- e2e 221 test 1 against the Today build (4664ca8f): failed on desktop and phone. Desktop, mid-window: Next's bottom arc lost Pause… and Move to Later, and the page's last menu (an agent's idea in Later) all three options, under the lane's edge; at the window's foot every lane's bottom menu opened under the window (811 to 955 of 800). Phone: the page's last menu cut mid-window, and under the window at its foot.
- e2e 221 test 2 against the build with item 2 only: failed on the phone, Restore… under the version list's edge.
- Popover.test.tsx's fixed tests were written with the change; the mutant below is their red run.
- Mutant, the fixed placement undone (Popover.tsx's `if (fixed)` and `fixed && s.fixed` to `false`): Popover.test.tsx 3 of 7 failed (each fixed test), e2e 221 3 of 4 failed (test 1 on desktop and phone, test 2 on the phone); restored, cmp equal to HEAD.

## Tests
- `web/e2e/221-menu-whole.spec.ts`, two tests (Change focus's bottom Move menus and the page's last; a document history's last version menu), each opened mid-window and at the window's foot: keep.
- `web/e2e/support/menus.ts` (`cutOptions`, `expectWhole`): an option is whole when it is inside the window and the topmost thing at the middle of each edge and its centre: keep, for the next menu.
- `web/src/ui/Popover.test.tsx`, a fixed Popover (under, above at the foot, sideways and on scroll) and `panelTop`: keep.
- `web/src/ui/Popover.test.tsx`, a fixed Popover follows its button as a box around it scrolls (the review's): keep. Red with the scroll listener added without capture, which the page-scroll test let through.

## Pictures
Today | Built at 1280 and 390, in the work folder's shots/ with INDEX.md: Change focus scrolled to its end, the bottom arc's "…" menu open, the menu's place outlined with a plain label.

## Found
- A Popover without `fixed` still opens under its button at the window's foot; the page grows and scrolls to it. Only the two menus here place themselves above.

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
