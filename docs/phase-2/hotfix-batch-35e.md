# Hotfix batch 35e: an archived workspace says so

BAT-150, the owner's BAT-D90 choice C (R397). Product-wide (R147): it shows to any operator of any server, the only people who read an archived workspace (R364).

## Premise (checked at 23ad9b3b)
- The switcher names only live workspaces: `web/src/components/AppBar.tsx` (the list is workspace.list; with the page's workspace not in it the switcher reads the muted "Workspace"), `WorkspaceSwitcher.tsx`.
- The + shows to anyone with a workspace to file in: `Layout.tsx` (canStart, QuickActions; c and q).
- The board's mark reads "Not live · as of" once its feed stops: `web/src/ui/LiveMark.tsx`, `Board.tsx`.
- Config offers "Edit the workflow" and the Workflow card's "Open the editor" whatever the workspace: `AdminConfig.tsx`, `ConfigCards.tsx`.
- The archived list and Restore live only on Server admin: `ServerAdmin.tsx` (GET /v1/workspaces?archived=true; POST /v1/workspaces/{ws}/restore).
- Only an operator in a web session reads an archived workspace: `internal/core/archived.go` (ReadsArchived).

## The change (web only; no server change)
- `web/src/api/queries.ts`: useArchivedWorkspaces, the archived list Server admin reads, under the same key; useArchived(ws), read only for an operator and only when the live list does not hold ws.
- `web/src/components/Archived.tsx`: the board's banner ("Project B is archived: read-only since 11 Nov." with Restore), the muted Archived chip (the kit's outline badge), Restore on Config, and one restore flow shared with Server admin's Archived list: the toast "<KEY> is restored.", the workspace lists and Team read again, then the session, whose memberships name only live workspaces.
- `Layout.tsx` reads the archived workspace of the page's path and hands it down (ArchivedContext); in one, + and the c and q keys are gone.
- The switcher names it, its tile and name with the chip, never as a choice; the chip sits in the name, so a phone and a tight bar show the tile alone, as drawn.
- The board: the banner under the bar; the mark reads "Archived" where it read "Not live"; Restore reads the board again, which is then live.
- Each other page's title carries the chip (`Page.tsx`), after the crumbs where the page has them (`Crumbs.tsx`, the ticket's `TicketHeader.tsx`).
- Config: Restore Project B in place of "Edit the workflow"; the Workflow card's "Open the editor" is gone too.

## The pictures
Graphite dark, an operator's view, at 1280 and on a 390 phone: the built board, a ticket and Config of an archived workspace, beside option C's drawings (`e2e/173-archive-workspace.spec.ts`, "archived workspace pages screens", with BATON_SCREENS). Where they differ from the drawing:
- The board's mark reads "Archived", which R397 allows; the drawing kept "Not live · as of".
- Config has no "Edit the workflow" (the design lane's finding) and no "Open the editor".
- The tile is the kit's own, the key on a filled tile; the drawing wrote the key into the grid tile.
- On a phone Restore is the kit's 44-pixel target, so the banner is taller than drawn.
- The test world archives Project A, with its own tickets; the drawing's world archived Project B.

## Commits
- b3608eeb web: the banner, the chip, no +, the mark, Config; Vitest and the e2e case.
- c6d403b2 e2e: the phone's switcher check.

## Checks
- Red first: `src/components/Archived.test.tsx` failed to load (no Archived.tsx); Layout's new case failed (the + still showed; 1 failed, 9 passed). The new e2e case failed on a binary built at 23ad9b3b with the new spec, at the banner (not found).
- Typecheck clean. Vitest, the five files touched: 52 passed. Full Vitest (--maxWorkers=2): 175 files, 1,619 tests passed.
- npm run build passed (check-bundle: 10 files); a baton binary built with the UI.
- Playwright --workers=1, desktop and phone, 173-archive-workspace, 158-app-bar-arcs, 125-quick-actions and 07-live: 25 passed, 1 failed (the phone's chip check: a clipped name still has a box, so the check now measures the name); 173 again on both: 6 passed, 8 skipped (the screens and the other project's tagged tests). Screens: 2 passed.

## Found (not in this batch)
- The board's Workflow link still opens the workflow editor in an archived workspace: read-only, its title with the chip, its words naming admins ("Only admins change it").
- Tab titles do not say archived.
- A ticket's mark reads Live in an archived workspace, as the drawing shows it.
- Config's cards of an archived workspace are read-only to everyone, admins too: the session names only live workspaces (`internal/identity/rows.go`, membershipsOf), so in a session read after the archive no one is an admin there and no card offers Edit. Their words, and the JSON's hint, still say "Only an admin of PA may change it"; they would say the workspace is archived.

## Review (round 1)
Verdict: install, with the findings below for a fold. No blocker.

Direction: the work does what R397 and option C ask. The banner is on the board only, with Restore; the chip sits in the switcher, after the ticket's crumbs and by Config's title; the + and the c and q keys are gone; the mark reads "Archived" (R397 allows it). Side by side with the drawing, the board, the ticket and Config match at 1280, and the board on a 390 phone; the phone's ticket and Config were not drawn. Departures: Config has no "Edit the workflow" (the design lane's finding) and no "Open the editor" (the lane's own, beyond the drawing); the phone's Restore is the kit's 44-pixel target; the tile is the kit's. A member who is not an operator never sees the page: the read is refused with its fix (173's second case), and useArchived reads only for an operator.

Findings, each probed on the lane's binary (an operator, desktop):
- should: Restore leaves the focus on nothing. After Enter on the banner's Restore, and on Config's, the button goes and the focus is on the page's body. When a control goes, the house pattern sends focus to the page's main region (as Dialog.tsx's close does). Fix: when Restore's button goes with the focus on the body, focus #main.
- should: a second tab stays archived. With the board open in two tabs, Restore in one leaves the other with the banner, the mark "Archived" and no +; its Restore then shows "The workspace PA is not archived." under a banner that stays. The web hears no workspace.restored. Fix: on that answer, read the workspace lists and the board again, as after a restore.
- should: the read-only words in an archived workspace name admins (Config's cards and JSON hint, the editor's "Only admins change it"). The fix is in the Found item above; the lane's last commit (15f57177) changes nothing in a session read after the archive, where no one is an admin of it; in a session read before (a tab open when another operator archives), the cards offer Edit and the server refuses the save.
- should: tab titles do not say archived ("PA board · Baton", "PA config · Baton", "PA workflow · Baton"). Option C takes option B's tab titles (docTitle) in the design lane's costs. Sites: Board.tsx (its setTitle), Page.tsx, Ticket.tsx.
- should: useArchived has no unit test; Layout's test mocks it, so mutant 1 below passes Vitest and only e2e 173 catches it. Fix: a Vitest for useArchived (an operator only; never a workspace the live list holds).
- nit: the board's Workflow link opens the read-only editor while Config's "Open the editor" is gone; keep both, as drawn, or drop both.
- nit: until the live list and then the archived list answer, an operator on an archived workspace's page sees the + and has c and q (from useArchived's two reads; not probed).
- nit, from before this batch: an archived board's cards still offer "For you · Approve", which the server refuses.
- Keyboard and screen reader: the banner reads as its text, then the button "Restore"; Tab reaches Restore after the bar and before the board's tools. axe found nothing on the archived board and Config (173's checks, in the lane's runs and in the review's mutant run).

Applied: 53ab8750, the Found items above say what the probes show (text).

Mutants, each restored and compared with cmp against 15f57177:
- 1, the banner on a live workspace (useArchived returns the live list's match): killed by e2e 173 "an archived workspace says so" at its check that the banner is gone after Restore, desktop (the lane's binary, the mutant's web build served through the e2e proxy; web/dist put back after). Vitest's Archived and Layout files pass it (15 passed).
- 2, Restore not reading the session again (Archived.tsx): killed by Archived.test "restores on Restore, as Server admin does, then reads the session again" (expected 0 to be 1).
- 3, the + in an archived workspace (Layout.tsx, without `&& !archived`): killed by Layout.test "don't show in an archived workspace, nor do c and q (R397)".

Checks, the lane's reconciled (declared = ran + disabled): focused Vitest 52 of 52 in 5 files; full Vitest 1,619 in 175 files; Playwright's first run 34 = 25 passed + 1 failed (the phone check's own fault, fixed in c6d403b2) + 8 skipped; 173 again 14 = 6 passed + 8 skipped, the 8 being the four screen captures on each project; screens 2 passed. The lane built and ran c6d403b2, not 15f57177, whose one change shows only in a session read before the archive. The review's: typecheck at 15f57177 clean; Vitest's Archived and Layout files with mutants 2 and 3 in place, 13 passed and 2 failed (the killers); the probes, 2 passed; mutant 1's e2e run on desktop, 2 passed, 1 failed (the killer), 4 skipped.

## Fold (round 1)
Premise (checked at eb9caa03): each finding held at its site. Restore's buttons (`Archived.tsx`) go when Layout's useArchived turns undefined, and nothing moved the focus. A restore of a live workspace is refused as validation_failed on ws ("The workspace PA is not archived."), which the banner showed, and nothing was read again. The read-only words named admins in Config's switch rows, the Agents card's rules, the Decisions card, the JSON's hint and the editor. The board's, Page's and the ticket's tab titles did not say archived. useArchived had no test of its own.

Dispositions:
- should, the focus: when the page's workspace turns live with the focus lost (on the body), Layout sends it to the main region, as a dialog's close does; one path serves the banner's Restore and Config's. df0c9e25.
- should, a second tab: Restore's "not archived" answer reads the workspace lists, Team, the session and the board again, as a restore does, with no toast and no error; the banner, the mark and the + catch up as the lists answer. Server admin's Archived list shares the flow. df0c9e25.
- should, the words: in an archived workspace the read-only words are the banner's, "PA is archived: read-only since 11 Nov.": Config's switch rows, the Agents card's rules, the Decisions card and the JSON's hint. The editor reads "How tickets move on PA’s board. PA is archived: read-only since 11 Nov.", with Restore in its actions, as Config has it. df0c9e25, 592c81a5.
- should, the tab titles: "PA board (archived) · Baton", "PA config (archived) · Baton", "PA workflow (archived) · Baton", every other page's title, the ticket's (its key and title, then "(archived) · Baton") and the board's ticket peek. df0c9e25.
- should, useArchived's test: `src/api/useArchived.test.tsx`: an operator's live workspace gives nothing and reads no archived list; an archived one gives it; a person who is not an operator reads neither. df0c9e25.
- nit, the board's Workflow link: kept, as drawn. It opens the editor read-only, with the chip, the archived words and Restore.
- The other two nits stay as they are.

Departures: the editor's Restore is beyond the drawing (option C drew no editor). The editor names an archived workspace by its key, as the rest of its sentence does: its label reads the live list.

Grants' switch, in an archived workspace, says it is archived as Config's rows do (1943c747, with its Vitest; the fold's check applied it).

Found (not in this fold): Team scoped to an archived workspace (`/team?ws=PA`, where `/w/PA/admin/members` leads) keeps no scope once the live list answers: it shows every workspace under "You are not in a workspace called PA, or it does not exist" (`Team.tsx`, the scope and team-unknown-ws). Its members line, "Only an admin of PA can add, change or remove members", shows only while the list loads, or in a session read before the archive. Team is not under `/w/`, so the archived words would need Team to read the archived workspace itself.

### Commits
- df0c9e25 web: the focus, the second tab, the words, the titles; the Vitest cases and the e2e checks.
- 592c81a5 e2e: the editor's words as the editor names the workspace.

### Checks
- Red first, Vitest (the four files, before the change): 4 failed, 40 passed: the focus (on the body, not the main region), the second tab (nothing read again), the tab's title, the words.
- Red, mutant 1 (useArchived gives the live list's match) applied by hand: `useArchived.test` 1 failed, 2 passed; put back, git diff clean.
- Red, e2e 173 on desktop against the build before the change (the lane's binary, the UI through the e2e proxy): the case failed with 14 soft failures: the board's, the ticket's and Config's titles; the editor's words, Restore and title; the JSON's words; the focus after Config's Restore and after the banner's; the second tab's banner, mark, +, error and title.
- Green: Vitest's five files, 51 passed; typecheck clean; npm run build passed (check-bundle: 10 files); e2e 173 on desktop and phone (--workers=1, the same binary and proxy): 6 passed, 8 skipped (the screens). One run before that failed only on the test's own words for the editor (Project A for PA), fixed in 592c81a5.
- Full Vitest (--maxWorkers=2): 176 files, 1,626 tests passed.

## Install

Installed with hotfix-batches 35a with 35f (35af), 35d and 35e as 1b1a6839 at 2026-11-12 18:55: the full check passed at 94c7f73c (candidate-36 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check with 2,096 cases, 1,269 browser tests on SQLite and 1,265 on PostgreSQL whose five failures each passed alone, the screens, 21 demos, the soak on each engine and the names check); rehearsed on a copy of live data and installed with no migration, events unchanged.
