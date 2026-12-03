# Hotfix batch 14: the quick-action button sits beside the content, never over it (BAT-76, R269)

**Summary.** Two web fixes to the quick-action button, for every operator (R147). Where the space between the right edge of the page's cards and the window's edge fits the button with 16 pixels on each side (88 pixels), the button's left edge sits 16 pixels right of the cards' right edge, so it never covers a row's controls. Where the space is narrower (the board, a phone, a window just wider than the content) the button keeps 16 pixels from the window's edge, as before batch 13. And the button floats on its own elevation, `--elev-float`: a deeper, softer shadow in light themes, a light 1-pixel ring and a dark shadow in dark ones (part 2, the owner's note on BAT-76, added by the coordinator during the batch).

## Premise

Confirmed at 6ff5ac44, only what this batch changes.

- `.quick` is `position: fixed` with `right: max(var(--quick-inset, 0px), var(--space-4))` (`web/src/components/QuickActions.module.css:9-14`); the phone's rule keeps `right: var(--space-3)` (`:35-40`). The button is 56 pixels wide (`.button`, `:16-23`), and `--space-4` is 16 pixels (`web/src/theme.css:61`).
- `QuickActions`' measure sets `--quick-inset` to `insetOf(cardsEdge(frame), clientWidth)`, the window's width less the cards' right edge (`web/src/components/QuickActions.tsx:33-40`, `:60`), on scroll, resize, every DOM change and a ResizeObserver on the frame and the document (`:49-83`). `cardsEdge` is the frame's right edge less its right padding (`:33-35`).
- So on any page with a frame narrower than the window, the button's right edge is the cards' right edge, and its 56 pixels lie over the cards' last 56. Needs me is a `Page` 1,000 wide (`web/src/pages/Needs.tsx:244`) with 32-pixel gutters (`web/src/components/Page.module.css:4-8`); a row's actions (You asked's Accept, Reply and Reopen) end at its right, so as the page scrolls each row's last control passes under the button. At 5120 wide the cards end at 3,028 and the button spans 2,972 to 3,028. The ticket's frame is 1,240 (`web/src/pages/Ticket.module.css:7-11`, marked at `web/src/pages/Ticket.tsx:547`); the board marks no frame, so its button keeps 16 pixels from the window.
- `main` keeps 88 pixels under its last row (`web/src/components/Layout.module.css:14-16`); this batch leaves it.

**Cause.** R265 lined the button's right edge up with the cards' right edge, which puts the button inside the cards' column.

**Plan.** `QuickActions` computes the button's right offset by R269's rule in one pure function: the gap is the window's width less the cards' right edge (0 with no frame); where it is at least 88 pixels (the button's 56 and 16 on each side), the offset is the gap less 72, so the button's left edge is the cards' edge plus 16; elsewhere it is 16. The measure sets it as `--quick-right`, and the desktop `.quick` uses it, 16 pixels before the first measure. The phone's rule, the lift and the ResizeObserver stay. Spec 130 is rewritten to R269 (1920, 3440 and 5120 beside the cards on Needs me and a ticket; 1280 by the rule; 900 and the board at the window's edge; 390 unchanged; the scroll and a pinned bar) and gains a check that at 5120, with a You asked row's controls at the button's height, nothing under the button is a control. A Vitest covers the rule's two branches.

**Verification standard.** Each new assertion red against the base binary and green with the change; two mutants (the button inside the cards' edge, as R265 had it; the threshold dropped) each killed by a named test, restored and proved with `cmp`; before and after pictures; the typecheck, Vitest, the build, guard-check, and Playwright 124 to 133, p01 and p33 on both projects against a binary built with the UI.

**Part 2's premise (the owner's note on BAT-76: "do we have a shadow on the button to make it look obviously on top?").** `.button` used `--elev-2` (`web/src/components/QuickActions.module.css:22` at 6ff5ac44): 0 6px 16px -4px at 0.12 of the ink in Slate light, and in the dark themes a 0.04 white inset line and a black shadow on a near-black page, so the button barely lifts off it. The app's palettes are made from the blend's files by `web/scripts/palette-from-mock.mjs` (`web/src/palettes/palettes.json`: Slate from `docs/design/blend/palettes/c.css`, Graphite from `b.css`), and `palette-from-mock.test.mjs` checks every token the blend overview's table lists is in both themes of each shipped palette.

## Parts

**Part 1 (BAT-76, R269).** Cause: R265 lined the button's right edge up with the cards' right edge, so the button's 56 pixels lay over the cards' last 56, where each row's last control ends (the owner's picture: the last row's Reopen at 5120). Fix: `quickRight(edge, width)` in `web/src/components/QuickActions.tsx` holds the rule: the gap is the window's width (less a scrollbar) less the cards' right edge, 0 with no frame; where it is at least 88 (`QUICK_SIZE` 56 plus `QUICK_MARGIN` 16 on each side), the button's right offset is the gap less 72, so its left edge is the cards' edge plus 16; elsewhere it is 16. The measure sets it as `--quick-right` (in place of `--quick-inset`), and the desktop `.quick` sits at `right: var(--quick-right, var(--space-4))`. The phone's rule (12 pixels), the lift over a pinned bar, the scroll and the ResizeObserver are unchanged.
- Where the branches fall: Needs me (1,000 wide) has a gap of about 172 at 1280, so the button is beside its cards from 1,112 wide up (a frame's width plus 112). The ticket (1,240) has about 52 at 1280, so there the button keeps 16 pixels from the window and stands 20 pixels over the side column's right edge, as before batch 13; it is beside the ticket's cards from 1,352 up. Where a frame fills the window (up to its own width) its cards stand 32 pixels in, so the button keeps to the window there too. In this branch the button stands over the cards' last 72 pixels less the gap (none from a gap of 72, 40 where a frame fills the window), and controls at the cards' right pass under it as the page scrolls (the ticket's Details Edit at 1280, You asked's Reopen at 1024), as before batch 13; R269 keeps this. The board marks no frame, so its button stays at 16.
- The page's foot keeps its 88 pixels under the last row (`Layout.module.css`), so where the button keeps to the window it still never covers the last row once the page is scrolled to its end.

**Part 2 (R269, the owner's note).** Fix: `--elev-float`, a token of its own in Slate's and Graphite's blend files and so, regenerated, in `web/src/palettes/slate.css` and `graphite.css`: in light, `0 10px 24px -6px` at 0.30 and `0 3px 6px` at 0.14 of the palette's ink (20 24 34 in Slate, 17 17 17 in Graphite); in dark, a `0 0 0 1px` ring at 0.14 of the palette's light (236 240 250 in Slate, white in Graphite) and `0 10px 24px -6px` black at 0.70. The blend overview's Elevation row lists it. `.button` uses it; `--elev-2` and everything else on it are unchanged. The blend's five other palettes (a, d, f, g, warm), which the build does not ship, do not carry it.

## Tests

| Test | Grade | Red run |
|---|---|---|
| Spec 130, "at 1920/3440/5120 wide the button sits beside the cards on Needs me and a ticket, never over them, and keeps 16 pixels from the window on the board": the button's left edge is the cards' right edge plus 16 (within 2) and its box meets none of the cards' column (their left to right edges, the window's whole height) | keep (rewritten to R269) | lane/baton-before: 3 of 3 failed, each 72 pixels off (`red-130.txt`) |
| Spec 130, "at 1280 wide the rule picks the branch": Needs me's gap is at least 88 and the button is beside; the ticket's is under 88 and the button keeps 16 from the window | keep (new) | failed on the base, the button 72 pixels off beside |
| Spec 130, "at 900 wide ... keeps 16 pixels from the window on Needs me, a ticket and the board" | keep (replaces the 900 case, whose gutter step no longer tells anything) | failed on the base, the button 16 pixels off, lined up with the cards 32 in |
| Spec 130, the phone at 390: 12 pixels from the window | keep (unchanged) | passes on the base, as it should |
| Spec 130, "at 1920 the button stays fixed beside the cards as a ticket scrolls, and rises over a bar pinned at the foot" | keep (beside, in place of lined up) | failed on the base |
| Spec 130, "at 1920 the button refits as the content's width changes, with no resize of the window": Needs me's frame set to 1,880 (gap about 52: to the window) and 1,700 (about 142: beside), each polled with no resize event | keep (new; carries the ResizeObserver's cover the 900 case had) | failed on the base at its first step |
| Spec 130, "at 5120 wide, with a You asked row's controls at the button's height, nothing under the button is a control": four answered questions, 5120 by 480, scrolled so the last row's last control (Reopen) is at the button's height; `elementsFromPoint` at the button's centre, the button's own nodes set aside, holds no button or link | keep (new) | lane/baton-before: Reopen's button and the row's title link under it (`red-130-under.txt`) |
| Spec 130, "the button floats on its own elevation": in Slate and Graphite, light, a layer at 0.25 or more with a blur of 20 or more, 8 or more down; dark, a 1-pixel ring of a light colour at 0.1 or more, and a black layer at 0.6 or more | keep (new, part 2) | lane/baton-p1 (part 1's binary, `--elev-2`): failed at "slate light: a deep shadow" (`red-130-shadow.txt`); the dark half's red is mutant M3 below |
| Vitest `quickRight (R269)`: the beside branch (1920, the ticket at 1920, 5120; 88 exactly and 89) and the window's branch (87, the ticket at 1280, a frame filling 900, cards at or past the window, no frame) | keep; merges `insetOf`'s test | 2 of 2 failed against the base component (`quickRight is not a function`) |
| Vitest, "is what the measure sets as --quick-right, and refits when the frame changes": QuickActions mounted over a frame in `#main`, 420px, then 16px after the frame widens and the window's resize | keep (new) | failed against the base component: `expected '' to be '420px'` (`red-vitest-quickRight.txt`) |
| Vitest `cardsEdge` | keep (unchanged) | |

Spec 130 runs 10 tests (9 on desktop, 1 on the phone): green on lane/baton-final.

## Mutants

Each applied to `quickRight` at b3159b2e (before part 2 added the shadow test), built into the binary with its UI, run against spec 130 on both projects and the QuickActions Vitest, and restored; `git show HEAD:web/src/components/QuickActions.tsx | cmp - web/src/components/QuickActions.tsx` was equal after each.

| Mutant | Killed by |
|---|---|
| M1, the button inside the cards' edge, as R265 had it (`Math.max(gap, 16)`) | spec 130: all 8 desktop tests failed (the phone's passed, as it should), among them "at 5120 ... nothing under the button is a control" with Reopen's button under it; Vitest `quickRight`: 3 of 3 |
| M2, the threshold dropped, the button always beside the cards (`gap - 72`) | spec 130: "at 900 wide" (the button 40 pixels past the window's edge), "at 1280 wide" (the ticket's gap of 52), the 1920/3440/5120 tests and the refit at the board's or the narrow frame's step (the board's gap of 0 puts the button 72 pixels off the window): 6 failed; Vitest: the window's branch and the measure's refit, 2 failed |
| M3, Graphite dark's `--elev-float` without its ring (in `b.css`, regenerated), at 15cedea4 | spec 130, "the button floats on its own elevation": failed at "graphite dark: a light ring"; `b.css`, `graphite.css` and `slate.css` each `cmp` equal after |

## Checks

At 15cedea4's source, each gated on the machine's load; Playwright against lane/baton-final built with that UI, `--workers=2`, desktop and phone.
- The web typecheck: clean (exit 0). Vitest `--maxWorkers=2`: 112 files, 993 tests passed. `npm run build`: clean. guard-check: 163 cases as expected.
- Playwright 124 to 133, p01-ask-question and p33-approve-next: 73 passed (39 desktop, 34 phone), none failed or flaky.

## Captures

The owner's view, signed in as lead, in the made-up Project A, with five answered You asked rows on Needs me; before on the base binary, after on lane/baton-final. Lead: at 5120, scrolled so the button is beside the You asked rows (5120 by 700, so the page scrolls): before, it covers the last row's Reopen, as in the owner's picture; after, it stands 16 pixels right of the cards and Reopen is whole. Needs me at 1280, 1920, 3440 and 5120 in Slate light, before and after (at 1280 the button covered a row's Reopen even unscrolled), and after in Graphite dark at 5120; a ticket and the board at 1920, after (the board's button unmoved). Part 2: the button close up at 1920 over Needs me in Slate light and Graphite dark, before and after. All 19 read. The pictures stay with the batch's working files; the coordinator attaches them to the card.

## Commits

| Commit | What |
|---|---|
| 574f7eb5 | The premise |
| b3159b2e | Part 1: `quickRight` and `--quick-right`; spec 130 rewritten to R269; the Vitest |
| 15cedea4 | Part 2: `--elev-float` in the blend's and the app's Slate and Graphite, on the button; spec 130's shadow test |
| (this commit) | The record |
