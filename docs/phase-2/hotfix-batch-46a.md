# Hotfix batch 46a: menus near the window's foot open above their button (BAT-193), Every arc walks past a task (review c43), and the web's lint

Product-wide, no setting. Recorded 2026-11-16 04:47 GMT, on phase-2-build (161e82eb, installed as 89225ec8). The menus BAT-193 lists opened under their button at the window's foot, so the page grew and you scrolled to see them. Now each opens just above its button there, whole inside the window, as Change focus's Move menu and a document history's version menu do (45a). On the Arcs page, an arc under a task under a paused arc now reads Paused in Every arc, the holders line and New arc's Inside line, as the Paused lane already showed it. The web has no linter to run.

## Premise (at 161e82eb)
- Popover's `fixed` places the panel from its button, under it or above it at the window's foot (`web/src/ui/Popover.tsx`, `place()` and `panelTop`). None of BAT-193's menus passed it: the arc page's step menu (`web/src/pages/arcs/ArcPage.tsx:895`), a ticket's item menu (`web/src/pages/ticket/ItemsBlock.tsx:319`) and wait menu (`WaitsBlock.tsx:428`), Team's level panel (`web/src/pages/team/Grid.tsx:715`, at the cell's left edge on a phone by `Grid.module.css:129`), the workflow's Add (`web/src/pages/workflow/LimitsTab.tsx:131`, one per scope) and Add a role (`:279`), and the composer's Use a template… (`web/src/pages/ticket/Composer.tsx:821`) and Cite an attachment… (`CiteAttachment.tsx:15`). Cite's list is read once its panel opens.
- The six sites 45a names as anchoring their panel elsewhere (the board's Filter, the not-moved line, Docs' chips, the links line's two menus, the floating +) are left as they are.
- Every arc (`web/src/pages/Arcs.tsx:749`), the holders line (`:653`) and New arc's Inside line (`web/src/pages/arcs/NewArc.tsx:225`) walked `parent` only; the Paused lane (`focusLanes`, `web/src/lib/arcs.ts`) walked `above ?? parent`. True: an arc under a task under a paused arc read Later in its Every arc row (red run below).
- Lint: false. `web/package.json` and `package-lock.json` have no ESLint dependency, and the web has no ESLint config of any kind, so there is nothing to port; `npx eslint` fetches the latest ESLint, finds no flat config and prints the migration guide. The project already records this (`hotfix-batch-38b.md:168`; coordinator rulings of 2026-10-13, "No ESLint step exists": typecheck and the unit tests stand in for it). No linter was added.

## What changed
1. **The menus at the window's foot** (114bbba9). Each listed menu passes `fixed`. Team's level panel lines up with the button's end on a desktop and with its start on a phone (`usePhone`), as its phone rule did; the rule itself goes, since a fixed panel is placed by script. A fixed panel is also placed again when its size changes (a ResizeObserver), so Cite's list, read once the panel opens, stays above its button instead of growing over it. The menus look as they did: the same panel, items and shadow.
2. **The walk up past a task** (def039bb). `arcUp` in `web/src/lib/arcs.ts` goes from an arc to its nearest arc above (`ArcInfo.above`, from 44a), else its parent. focusLanes, Every arc, the holders line and New arc's Inside line all use it.
3. **Lint**: nothing to change (the premise above).

## The other menus
Not changed, as BAT-193 doesn't list them, and not probed at the foot: the ticket's "…" and the document's More (at the top of their page), the arc page's state panel, Workflow's Allow a move…, and the board's column "…" (45a: its short menu has room under it).

## Verification standard
Red first: e2e 221's four new tests and 150's new test against the build of 161e82eb, desktop and phone. A mutant for each item (the fixed placement undone; arcUp by parent alone; the panel's size not observed), restored and proven with cmp. typecheck (both configs) and vitest whole under pipefail. Playwright with BATON_E2E_BUILD=1, one worker, desktop and phone, SQLite: 221 and the specs of each page touched.

## Commits
- def039bb web: Every arc, the holders line and New arc's Inside walk past a task to the arc above (arcUp); arcs.test, e2e 150's test.
- 114bbba9 web: the listed menus open above their button at the window's foot (BAT-193); a fixed panel placed again as its size changes; Popover.test, e2e 221 tests 3 to 6 and support/menus.ts's foot check.

## Checks
- `npm run typecheck` (tsconfig.json and tsconfig.node.json): clean.
- `npx vitest run` under pipefail: 208 files, 1849 tests passed.
- Playwright, BATON_E2E_BUILD=1, `--workers=1`, desktop and phone, SQLite, at 114bbba9's tree: 221, 150, 151, 152, 153, 154, 155, 163, 164, 186, 209-role-picker, 214, 215, 217, 218, 220 (Arcs, New arc and the arc page), 28, 41, 49, 50, 55, 72, 76, 79, 115, 121 (the ticket's items, waits and composer), 10, 157, 159, p37 (Team), 101 and 204 (the workflow): 269 passed and 20 skipped, with the pictures' throwaway spec (2) besides.

## Red runs
- e2e 150's new test against the build of 161e82eb: failed on desktop and phone, the Every arc row reading "Focus: Later" for an arc the Paused lane held inside its pause.
- e2e 221 tests 3, 5 and 6 against the build of 161e82eb: failed on desktop and phone; test 4 (the step) failed on desktop, and passes on a phone, short of the foot (below). At the window's foot each listed menu opened under its button: the last item's Drop…, the last wait's Cancel…, Use a template…'s two templates, Cite's attachment, the last step's Edit the step… (desktop), each of Team's four levels, Add a role's roles, and the agents' Add (phone) lay partly or wholly under the window's foot.
- Short of the foot, noted on the test rather than failed: on a phone the floating + covers the foot's right end, so the last step's "…" stands over it and its one option fits under it; Claim limits' Adds sit in the tab's first screen (the roles' on both, the agents' on a desktop). Their options are still checked whole, and their red runs are their siblings': the same Popover prop on the same page.
- Mutant, the fixed placement undone (Popover.tsx's `if (fixed)` and `fixed && s.fixed` to `false`): e2e 221's four new tests, 7 of 8 failed (all but the phone's step test, short of the foot); restored, cmp equal.
- Mutant, the panel's size not observed (`sized?.observe(el)` removed): Popover.test.tsx 1 of 9 failed (the new test); restored, cmp equal.
- Mutant, arcUp by parent alone: arcs.test.ts 2 failed (the new test and 44a's Paused one); restored, cmp equal.

## Tests
- `web/e2e/221-menu-whole.spec.ts` tests 3 to 6 (a ticket's last item and wait menus and its composer's two menus; the arc page's last step; Team's last level panel; the workflow's three Adds), each opened at the window's foot: keep.
- `web/e2e/support/menus.ts` (`footOptions`, `expectAtFoot`): the button at the foot, above anything drawn over it; the panel just above its button; every option, a button or a level's label, whole; soft, so a test reports every menu: keep.
- `web/e2e/150-arcs.spec.ts`, an arc under a task under a paused arc in Paused, its Every arc row and New arc's Inside line: keep.
- `web/src/ui/Popover.test.tsx`, a fixed panel placed again as its size changes: keep.
- `web/src/lib/arcs.test.ts`, arcUp and placeOf past a task: keep.
- The review's (review-46a): Popover.test.tsx's same test, closed, the panel no longer watched (67fdb5f2; red with `sized?.disconnect()` removed); e2e 221 test 5, Team's level panel lined up with its button's end on a desktop and its start on a phone (6ab1809a; red on a phone, 55 pixels off, with `align` at the end): keep.

## Pictures
Today | Built at 1280 and 390, in the work folder's shots/ with INDEX.md: a ticket's last item menu and Team's last arcs level panel, each opened at the window's foot, the menu's place outlined with a plain label.

## Found
- A first press on a button in the ticket's composer bar while the box is at rest seems lost: the press opens the box, whose toolbar comes in over the bar and moves the button from under the pointer (a probe: Use a template… stayed closed on the first click and opened on the second). Present before this batch; e2e 221 puts the box in use first.
- On a phone, menus near the foot's right end open over the floating +, and in plan review over the approval's pinned buttons; they show whole.
- The web's code carries 48 `eslint-disable-next-line react-hooks/exhaustive-deps` comments for a linter it doesn't run. Adding ESLint with the React hooks rules, or dropping the comments, is the owner's choice.

## Fold (review-46a F1 to F4, 2026-11-16)
The review passed the batch at 7fd8b0d4 with four design findings. The fold makes each change at that head.
- **F1, the composer at rest takes the first press on its bar.** The composer is in use from the end of a press (pointerup or pointercancel), not its start. A focus that a press gives waits for the press to end, and a focus from the keyboard counts at once. The toolbar comes in only after the press has landed on the button where it stood. One window listener for the press's end is added on pointerdown and removed when the press ends or the composer unmounts. The hand-off card shares this code. Composer.tsx.
- **F2, an open fixed menu follows its button.** While a fixed panel is open, Popover reads its button's box once a frame and places the panel again only when that box has moved. The frame is cancelled when the panel closes. Popover.tsx.
- **F3, the arc page walks up as Every arc does.** `arcWalk` (lib/arcs.ts) is arcUp over the arcs list, stepping from the arc to its parent when the list is not read. `useArcWalk` (pages/arcs/data.ts) reads the list only when the walk goes past the parent, that is, when the focus places neither the arc nor its parent. The place line, How it is going's Held, the side's Position, the Then put it in facts and a smaller arc's row all walk with it. useCountsIn uses it too. While the list loads, the walk stops at the parent.
- **F4, placeOf stops where the server does.** The walk up stops at the first arc that the focus lists (internal/focus Listed). The arc is held only when that arc is the paused one. An arc inside a pause's exception, or inside an arc in Now or Next, reads as its own place, Later, and its tickets count in that arc's lane (countsIn).

### Fold commits
- c641ccfb F4: placeOf and arcs.test's server cases.
- 135a74e1 F3: arcWalk, useArcWalk, the five arc page sites, arcs.test and e2e 150.
- abaeb1cc F2: Popover's frame read, Popover.test and e2e 221's new test.
- 99dfbfdb F1: the composer's press, e2e 28's new test, and 221 test 3's comment.

### Fold checks
- `npm run typecheck` (both configs): clean.
- `npx vitest run` under pipefail: 208 files, 1852 tests passed.
- Playwright, BATON_E2E_BUILD=1, `--workers=1`, SQLite, at 99dfbfdb's tree, on desktop and phone: 221, 150, 154, 163, 218, 219 and 220. The composer specs 28, 41, 72, 76, 79 and 121 ran on desktop, phone and WebKit. Each file's other @webkit tests ran on WebKit too. Result: 114 passed and 20 skipped (screens tests), none failed.

### Fold red runs and mutants
- The three new e2e tests ran against the build of c641ccfb, with F1 to F3 not in the tree. All 7 runs failed:
  - F3 (150), desktop and phone: the arc page's place read "Later".
  - F2 (221): the panel stood 80 px (desktop) and 76 px (phone) from its button's foot.
  - F1 (28): the button moved 650 to 687 (desktop) and 432 to 526 (phone) during the press. On WebKit the press landed, but the composer stayed at rest with no toolbar.
- Unit tests ran red first. The F4 test failed with the walk unchanged: an arc inside the exception, and an arc inside an arc in Next, each read "Paused · with PA-30". The F3 test was red because `arcWalk` was not yet written.
- Mutant F4, the stop at a listed arc removed: arcs.test 1 of 34 failed. Restored, cmp equal.
- Mutant F2a, the frame read never started: Popover.test 1 of 10 failed, and e2e 221's new test failed on desktop and phone. Restored, cmp equal.
- Mutant F2b, the frame not cancelled on close: Popover.test 1 of 10 failed. Restored, cmp equal.
- Mutant F1, a focus not waiting for the press's end: e2e 28's new test failed on desktop and phone, where Chromium focuses a pressed button. It passed on WebKit, which gives a pressed button no focus. Restored, cmp equal.

### Fold tests
- `web/e2e/28-entries.spec.ts`, one press held 90 ms on Use a template… with the composer at rest. The press opens the menu, the button stays put during the press, and the tools come in after it (desktop, phone, WebKit): keep.
- `web/e2e/221-menu-whole.spec.ts`, an open item menu with 60 px added above the items: the panel stays 6 px under its button: keep.
- `web/e2e/150-arcs.spec.ts`, the c43 test extended to the arc's own page: its place line and Position read "Paused · with" the pause: keep (merged into the c43 test).
- `web/src/ui/Popover.test.tsx`, the panel follows its moved button a frame later, and no frame is left once closed: keep.
- `web/src/lib/arcs.test.ts`, placeOf and countsIn over TestPauseKeepsException's tree with an arc in Next added; arcWalk with and without the list: keep.

### Fold notes
- An arc inside a pause's exception reads Later rather than "Running · inside" the pause. This keeps it out of the pause's own rows on the Arcs page, where its choices list what the pause holds and what it excepts.
- On a touch screen a pointercancel (a scroll that starts on the box) also puts the composer in use, as the ruling says.

## Fold 2 (R412, the fold check's F5, 2026-11-16)
The fold check found that F4's walk matched the server but its words did not: an arc inside an arc the focus lists read Later while the claim check offers its tickets with that arc. Ruling R412 settles the words. The fold makes each change at 9bea3569.
- **placeOf, its words and countsIn agree with the claim check's walk.** An arc with no place of its own goes with the first arc above it that the focus lists. Its place is a new kind, `with`, which names that arc and its lane: "Now · with PA-26" (inside a pause's exception or a Now arc), "Next · with PA-28" (inside a Next arc). It reads "Paused · with PA-14" only when the pause holds it. `goesWith` gives the arc a place goes with. Each place now reads the lane countsIn gives (arcs.test, over TestPauseKeepsException's tree). lib/arcs.ts.
- **The Arcs page lists it with that arc.** `focusLanes` groups these arcs by the arc they go with (`goWith`), out of Later and out of a pause's rows. The page draws each as the design's smaller arc, right under that arc in its lane: "part of PA-x" and "Runs with PA-x" (Now, or a pause's exception) or "Waits with PA-x" (Next). Every arc lists it after its arc, with "part of" the arc it goes with. Change focus's pause dialog builds `except` from the pause's rows, so it never picks these arcs up. Change focus keeps them in its Later lane, so a person can still rank one on its own. Arcs.tsx, FocusChange.tsx.
- **Then put it in.** The default is "Leave with PA-x". The approve dialog says "It stays with PA-x.", the phone's pinned line says "then with PA-x", and the offered line names the arc it goes with ("only while PA-x is in Now"). The offered line named the arc itself every time before. A held arc reads the same way with its pause. lib/arcActions.ts, ArcActions.tsx.
- **The words agree everywhere.** Every arc, the arc page's place line and Position, a smaller arc's row on its arc's page, New arc's Inside line and Agents now's holders line all call `placeWords(placeOf(…))`, so this needed no code of its own.
- R412 replaces R411's default for an arc inside a Next arc. e2e 220's nested test now expects "Leave with" that arc, chosen, where it expected "Leave out of the focus" with Next chosen.

### Fold 2 commits
- da780434 item 1: placeOf's `with` place, goesWith, focusLanes' goWith, everyArcOrder, and arcs.test.
- 2495bc27 item 2: the Arcs page's rows, Every arc's "part of", Change focus's Later lane, and e2e 150's R412 test.
- aed10598 item 3: Then put it in, placeLine, arcActions.test, and e2e 220's nested test.

### Fold 2 checks
- `npm run typecheck` (both configs): clean (f2-tc2.log).
- `npx vitest run` under pipefail: 208 files, 1855 tests passed (f2-vitest.log).
- Playwright, BATON_E2E_BUILD=1, one worker, SQLite, at aed10598, desktop and phone: 150, 154, 163, 217, 218, 220 and 221. 82 tests ran and 82 passed (f2-green.log).

### Fold 2 red runs and mutant
- Unit tests ran red first at 9bea3569: 4 failed. The F4 case read "Later" for the arcs inside the exception and the Next arc. The R412 case and the lanes case failed, and so did placeLine's "It stays with" (f2-red-unit.log).
- e2e 150's R412 test and 220's nested test ran red against the build of 9bea3569, on desktop and phone: 4 failed (f2-red-e2e.log). With the checks soft, each of cases A (PA-27), B (PA-29), C (PA-30) and D (PA-32) failed on its own: the lane row, Later, Every arc, the place line, Position and Then put it in (f2-red-e2e2.log).
- The mutant puts back the stop at a Now or Next arc, so placeOf returns Later there. arcs.test had 3 failures (f2-mut-unit.log). On the desktop, e2e 150 failed for each of A to D and 220 failed too (f2-mut-e2e.log). Restored, and cmp equal.

### Fold 2 tests
- `web/src/lib/arcs.test.ts`: placeOf, goesWith and countsIn over TestPauseKeepsException's tree, with an arc inside the held arc, a Now arc and a Next arc (keep). focusLanes' goWith and everyArcOrder (keep). The F4 case's words were updated (merged).
- `web/src/lib/arcActions.test.ts`: placeLine's "It stays with" (keep).
- `web/e2e/150-arcs.spec.ts`: the fold check's probe world plus a Next arc with no pause, for cases A to D. It checks the lane row under the arc, that the arc is not in Later or a pause's rows, Every arc, Change focus's pause rows, the place line, Position and Then put it in (keep).
- `web/e2e/220-arc-place-default.spec.ts`: the nested test reads R412's default for case D (merged).

### Fold 2 pictures
The work folder's shots/ holds fold2-arcs and fold2-arc at 1280 and 390 wide, Today (161e82eb) beside Built (aed10598), for case A, each outlined and labelled (INDEX.md).

## Install

Installed with hotfix-batches 46a and 46b (candidate-44) as 0a550364 at 2026-11-16 15:55, applying migration 11702. The full check passed at 78023d84, in candidate-44 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,368 browser tests on SQLite and 1,367 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One PostgreSQL browser test failed to start its test server within 20 seconds; spec 221 then passed 28 of 28 alone on PostgreSQL.

It was rehearsed on a copy of live data (migration 11702 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
