# Hotfix batch 30, Not moved as one line

BAT-163, the owner's choice C on BAT-D3: cards carry no Not moved badge, and the board's head says it in one line. Web only; no server field was needed. Product-wide (R147).

## Premise

Confirmed at base 29f9b04b:
- Each Not moved card carried a warning-toned badge, "Not moved · <reason>" (web/src/pages/board/CardView.tsx:211-217, its CSS at web/src/pages/board/Board.module.css:1089-1107). The flag row's condition counted c.behind (CardView.tsx:168), so a card with no other flag drew a row for the badge alone.
- The board's title row is the h1, Live, a live region and the note (web/src/pages/Board.tsx:1107-1120). On a phone the note sits under the tools (Board.module.css, the phone's .note order 6), where the design's 390 picture draws the line.
- Board cards already carry behind and behind_by, the agent behind the newest reason (web/src/api/schema.d.ts:3287, 3292, R386).
- The move each reason needs is said only by the server, by state keys, for an agent's own rows (internal/ticket/behindmove.go:46-86, MovesToWork and NotMovedMove). The board leaves arcs and documents out (internal/ticket/board.go:43), so the workspace's workflow, which the web already reads, covers every card: the web says the same moves by the states' names, with no new server field.
- The cards drawn are narrow(shown, hidden columns and the filter) (Board.tsx:491), then buildLanes; narrow keeps every card in cards and filters only the layout.

## The change

| Commit | Change |
|---|---|
| 51550770 | The board's head reads "7 tickets haven't moved · Show" (on a phone "7 haven't moved"), only when there are any, in the title row after Live; on a phone under View and Lanes. Show opens a list under the line: each ticket's key and title, why it is Not moved, naming the agent, and the move it needs; a row opens its ticket in place, as its card does, and the list closes. The count is the Not moved tickets among the cards drawn (the lanes' cells, each ticket once), so the filter and a hidden column apply to it as to the cards, and lanes change nothing. The card's Not moved badge, its CSS and behind.ts's short words are gone; the claim flags ("handed off · waiting", "unheld") stay. New: web/src/lib/notMoved.ts, web/src/pages/board/NotMovedLine.tsx. |
| 1aab88f0 | Spec 202 reads Show and Hide as drawn, the button's sr-only words aside. |
| 35a817dc | With the line in the title row, the search is 140 wide at 960 and wider, as the design draws it, so New ticket stays on the row at 1280. |

The words:

| Where | Words |
|---|---|
| The line | "7 tickets haven't moved · Show" (one: "1 ticket hasn't moved"); on a phone "7 haven't moved" |
| Its hover text | "Not moved: 7 tickets an agent worked on, held or handed off, that nobody has moved since. Show lists each with the move it needs." |
| Show's name | "Show the 7 tickets that haven't moved", "Hide …" while open (aria-expanded says it too) |
| The list's name and head | "7 tickets haven't moved" |
| Why, working_unmoved | "plan-1 worked on this but hasn't moved it out of ready" (R381, R386; the state by its label) |
| Why, handoff_unmoved | "impl-2 handed it off a day ago and nobody picked it up" |
| Why, the other three | the agent, then behind.ts's did: "impl-1 holds it but has not moved it" |
| The move | as an agent's own rows say it (internal/ticket/behindmove.go), by the states' labels: "Move it to in-progress"; from Basic's backlog "Move it to ready, then in-progress"; claimed_unmoved "…, or release it"; items_settled_unmoved "Move it to in-review"; handoff_unmoved "Pick it up, or ask a person who should" (the ticket notice's words); items_untouched "Settle its items, or release it"; no move found "Move it on" |

The design drew two rows' words that this build says otherwise, on purpose: the reasons follow R381 and R386 ("worked on this but hasn't moved it out of ready" for "worked on it; nobody claimed it"), and the moves follow the agent rows (batch 29) and the ticket notice ("Move it to in-progress" for "Move it to In progress once work starts"; "Pick it up, or ask a person who should" for "Pick it up and move it on"). Basic's states have no labels, so they read by their keys, as the board's columns do.

## Side by side

Pictures of the built board beside the design's, at the design's crops, lead's view (an admin) in Graphite dark, the same world as the design (Project A, 18 tickets, 7 served Not moved): 1280-pair.png (the board), 1280-pair-open.png (after Show), 390-pair.png (phone), 390-built-open.png (the phone's list). They are in the lane's shots folder, outside the repository, drawn by a copy of the design's spec that draws nothing and crops the same.

Verdict: the build matches option C's layout. The line sits after Live in the title row, in the design's size and colours: the mark in the warning's colour, muted words, a faint dot and Show as an underlined accent link. The search narrows to 140, as drawn, and New ticket stays on the row. The list opens under the line, 560 wide, starting 20 to the left of it, with the head, hairlined rows, the key in mono, the title over the reason, and the move at the right in the accent. On a phone the line sits under View and Lanes, and its list spans the screen with each move under its reason. Cards carry no badge.

Differences:
- The 5 handed-off cards read "unheld", where the design drew "handed off · waiting". The server never sends handed_off beside a Not moved flag (batch 29i): past the day the card is unheld and Not moved. The design drew R384's pill on cards it also counted as Not moved, which the server does not send together. This is unchanged here.
- The rows' words, as above.
- On a phone, Show has the link's 44-pixel target, so it sits a few pixels further from the dot than drawn.

## Checks

Red runs, at base behaviour (web/src/pages/Board.tsx and the two new modules set aside, CardView as at 29f9b04b):
- Vitest: 3 files failed: CardView.test.tsx's new case (the badge drawn, "Not moved: plan-1 worked on this but hasn't moved it"), and notMoved.test.ts and NotMovedLine.test.tsx (no such modules). Green with the change.
- Spec 202 on desktop, with a binary built from that base: failed at line 54, 3 cards carrying the badge. Green with the change.
- Spec 202's New ticket assertion: failed on the 51550770 binary (New ticket 48 px off the title row), green on 35a817dc.

At the change:
- Typecheck: clean.
- Vitest, the five focused files: 56 passed. The full suite (--maxWorkers=2) at 51550770: 168 files, 1,534 tests passed. 35a817dc changes CSS and a spec only.
- npm run build (check-bundle clean) and a binary at 35a817dc.
- Playwright --workers=1, desktop, phone and webkit, at 51550770: specs 202, 161, 162, 199, 74, 100, 108 and 72: 36 passed, 12 skipped (tagged for another project or for BATON_SCREENS), 2 failed: 202's desktop and webkit case read Show's text with the sr-only words; fixed in 1aab88f0, then 202 passed on all three. At 35a817dc: 202, 161 and 199, 13 passed; 162, 74, 100, 108 and 72, 25 passed and 12 skipped. Spec 72's screens case, whose board assertion moved to the line, with BATON_SCREENS on the 51550770 binary: 4 passed.

Tests graded:
- web/src/lib/notMoved.test.ts: keep (the moves by workflow, the reasons naming the agent, every server code in words, the rows' order and the line's words).
- web/src/pages/board/NotMovedLine.test.tsx: keep (nothing at zero, the hover text, Show's name, the list and a row opening its ticket).
- CardView.test.tsx's new case: keep (no badge, no empty flag row, the claim flag stays).
- e2e 202: keep (the board, Show, a row, the filter and the lanes, the title row, the phone).
- e2e 161: keep; it now checks that a held card served Not moved carries no badge. e2e 72: keep; its board assertion reads the line.
