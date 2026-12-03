# Arcs: the revision for every answer (R126, R132, R135, R187)

This record checks every answer in R126, R132 and R135 against the arcs pages and `docs/explorations/goals-and-arcs.md`, says what each fix drew, lists the owner's answers of 2 Nov (R187) with the commit that folds each, and names every commit. The build plan is `docs/phase-2/arcs-plan.md`.

## Premise note (2026-11-02, at 33b23a4)

Every answer in R126, R132 and R135, against the pages and the exploration. No later ruling names arcs (R136 to R183 checked). Line numbers are at 33b23a4.

| Answer | Status before this revision | Where (file:line) |
|---|---|---|
| D9 A: an Arc, on a page called Arcs | Drawn | `index.html:196`; every page's app bar |
| D10 A: one level that may nest; areas stay labels | Drawn | `arc-parent.html:247-262`; `arcs.html:430` |
| D12: an arcs permission apart from access; agents at propose only or edit; every focus change versioned | Drawn | `team-arcs-permission.html`; `focus-change.html:245`; `arcs.html:389-391` |
| D13: after slice 4, before slice 5; no slice tags | Partly. The Later-tag box says everything from slices 3 and 4 exists at launch, which holds only if arcs land after slice 3 (R143 puts slice 3 after slice 4) | `index.html:438-441` |
| D18 B (replacing D11): a workflow of its own, on its own tab; never on the board | Drawn as the recommendation, but every status still says open | `arc-steps-compare.html:16, 364-371, 1249`; `index.html:196, 381` |
| D14 A: anyone files ideas; agents' ideas wait in a quiet list | Drawn | `arcs.html:356` |
| D15 B: design documents live in Baton, with comments on each section | **Contradicted**: a repository file attached to the arc | `arc-shaping.html:206, 270, 305`; `arc-building.html:306`; `plan-review.html:323`; `plan-review-phone.html:280`; `arc-checking.html:396`; `index.html` (Long designs row); exploration section 8 and question 12 |
| D16 A: tickets before plan approval allowed, but flagged | Drawn | `new-arc.html:240`; `arc-shaping.html:364` |
| D17 A: the owner accepts, after another agent's review | Drawn | `arc-checking.html:208, 362` |
| D19 A: nothing outside Now but shaping, counted in Capacity, pausable | Drawn, with one reading open (below) | `arcs.html:316`; `focus-change.html:262-264`; `index.html` (Work outside Now row) |
| D20 B: at least N agents per arc in Now, 1 unless changed; rank decides the rest | **Partly**: the minimum is drawn per arc; the rule that rank decides the rest is said only inside one effect line, and no arc shows a minimum it cannot meet | `arcs.html:220, 237`; `focus-change.html:277, 288, 303, 457` |
| D21 A: Hold; agents finish their step, then hand off | Drawn (Hold by default, Pull back on request) | `focus-change.html:383-386`; `arc-parent.html:224` |
| D22 A: paused tickets leave the column's count; the header shows "n paused" | **Missing**: the board's column heads count paused cards and say nothing | `arc-steps-compare.html:397, 413, 550-551`; `index.html` (row says "None here") |
| D23 A: read-only across workspaces now; a shared limit later | Partly: the read-only view is drawn; the later shared limit is not marked | `arcs.html:404-408` |
| D24 A: a pause holds the smaller arcs, with a tick list; unticking keeps one running, recorded by the focus | **Missing, and contradicted**: no dialog; the pages say a pause holds every smaller arc, "even one the focus ranks on its own" | `focus-change.html:370-377`; `arc-parent.html:228, 262`; `index.html` (Pausing a parent row, line 530) |
| D25 A: the release is the arcs in Now, loose work kept apart | Drawn on the pages; missing from the exploration | `arcs.html:195-200, 241-246`; `focus-change.html:258, 269-273, 311` |
| D26 A: one line of facts per arc against the date, no forecast | Drawn | `arcs.html:219, 236` |
| D27 A: agents at once now; agent-hours per arc later | Drawn | `focus-change.html:262`; `needs-me-phone.html:268` (Later) |
| D28 A: no token figures at first | Drawn, by showing none | `index.html` (Token figures row) |

**The brief's known gaps, checked.** D24's dialog is missing, as the brief says. D20 and D25 are not missing on the pages: the per-arc minimum and the release with loose work apart are drawn on Arcs and Change focus. What D20 lacks is the rule said plainly and an arc whose minimum waits for a free agent; what D25 lacks is the exploration's text. D22 and D15 are gaps the brief did not list.

**Status wording.** `index.html:187, 196, 373` and `README.md:5` say the set is a proposal pending review with 15 cards open. Every card is answered.

**The plan.** Fix the pages in place, keeping the blend's tokens and components: the pause dialog on Change focus and the exception on the parent arc (D24); the design document in Baton on the five arc pages (D15); "n paused" on the board's column heads (D22); the minimum rule and an unmet minimum (D20); the later shared limit (D23); the statuses (D18, every card answered). Then the exploration, then captures, then the plan. **Verification:** every changed page captured in Slate light and Graphite dark at 1280 and 390, 0 errors, `scrollWidth` 390 at 390, each shot read.

## Each answer's fix

| Answer | Fix |
|---|---|
| D24 | Change focus gains the pause dialog (`?s=pause`, `?s=pause-except`): Hold in words, then the smaller arcs the pause holds, each ticked by default; unticked, one keeps running where its parent was, recorded by the focus as an exception. Smaller arcs… under the paused arc opens it. The parent arc, the Arcs page's version 12 and the overview say PA-38 was ticked. |
| D15 | Every Design row names the arc's design document in Baton, with its sections and comments, in place of a repository file: shaping, plan review on both sizes, building, checking. The document's title is a link in the body font, not a file path's monospace. |
| D22 | The board on Arc steps: Ready reads 16 with "4 paused", In progress 2 with "1 paused". On a phone the state tabs count the same way: Ready 16, In progress 2, each paused card keeping its Paused badge. |
| D20 | The Now head on Arcs and Change focus says each arc gets its at least first and rank decides the rest. The proposal already shows an unmet minimum (`focus-proposal.html:165, 231`). |
| D23 | Arcs' Other workspaces panel adds a Later line: a limit on agents shared across workspaces. |
| D18 | Arc steps reads as decided (B), with A beside it for comparison; the title, status and "Decided" section say so. |
| D13 | The overview says arcs are built after slice 4 and, by the plan, after slice 3, which is why claims exist at launch. |
| All | The overview and README say every card is answered; each card row names its BAT-D number; the screen cards' tags read as answers. |

## Open for the owner

None. The owner answered every item in R187; "Owner's answers, 2 Nov" lists them.

## Owner's answers, 2 Nov

R187 records the owner's answers to the items this record listed as open. Each was checked against the pages, the exploration and the plan before its fold; the places are at 47b8b84 unless the row says otherwise. D42 and D43 are slice 3's look, not the arcs pages, and are folded with slice 3's design.

| Answer | What the fold did | Checked at | Commit |
|---|---|---|---|
| D35 A: a smaller arc kept running sits where its parent was in Now | Drawn already; stated as decided on the overview, the README, the exploration and the plan | `focus-change.html:518`; the overview's Pausing a parent row | e4d3eb7 |
| D36 A: making an approved plan's tickets is planner work wherever the arc sits | Drawn already; stated as decided, and the plan's ready list and guard name it | `focus-change.html:450`; `plan-review.html:198` | e4d3eb7 |
| D37 A: design documents are built right after arcs | The plan's and the exploration's order and the queue they cite (R187's); the overview's Long designs row; the design document moves to the Later box's note, drawn as built | `arcs-plan.md:6, 10, 77, 248`; `goals-and-arcs.md:191-195, 225`; `index.html:400, 418, 459` | ad0a4e5 |
| D38 A: at least is set on each arc only, 1 when it enters Now | Drawn already; stated as decided | `focus-change.html:290-338`; `arcs.html:204-254` | e4d3eb7 |
| D39 A: a pause is Hold only | Pull back leaves Change focus, the overview, the critique, the exploration and the plan; the pause dialog points an emergency to *Take over* and *Break claim* | `focus-change.html:16, 78, 374, 406, 408`; `index.html:245, 406, 427, 457`; `critique.md:36`; `arcs-plan.md:34, 269`; `goals-and-arcs.md:38, 84, 109, 131, 255, 271, 283` | a0812ea |
| D40 A: a workspace admin gives and removes the arcs permission, and holds it at edit | Team's note and the overview's row; the plan's guard | `team-arcs-permission.html:16`; `index.html:396, 426` | 1681c01 |
| D41 and D44 A: a person's three levels, an agent's four with Edit and approve | Team: each level's words for people and for agents, Edit and approve offered for agents only, steward's last approval with its session. Plan review, Checking and Arc steps say who approves and that a person can still send back. The plan's section 4, `arcs_permission_required` with the level needed, ruling 6 and the connection row's budget | `team-arcs-permission.html:205, 206, 250-262, 323-337`; `plan-review.html:379`; `plan-review-phone.html:360`; `arc-checking.html:452`; `arc-steps-compare.html:876, 914, 966, 1046, 1068, 1103, 1186`; `arcs-plan.md:36, 52-56, 62-63, 75-76, 89-100, 156, 255` | 1681c01 |
| D44, an agent's approval on the arc's page | Checking draws PA-10's plan as approved by steward, an agent, with its session, and the Send back a person can still use; steward's level is given before that approval | `arc-checking.html:16, 400`; `team-arcs-permission.html:374` at e4d3eb7 | 08e483e |
| D44, approvals by an agent | Plan review and Checking open an approval wait owed by the arcs permission's approvers, people at edit and agents at edit and approve, in place of `awaits_human`: Needs me for people, the digest's owed counts for those agents. Arc steps' rules pane says nothing of a person only, so it is unchanged | `arcs-plan.md:3, 38, 60, 83`; `goals-and-arcs.md:29, 52, 54, 167` | 08e483e |
| D44, a person sends back an agent's approval | The coordinator's ruling on the gap: two person-only moves, each with a reason. *Send back to shaping* (Building to Shaping) keeps the plan's open tickets and holds the ready ones, as a pause does, until a plan is approved again. *Reopen* (Done to Building) keeps the tickets as they are and the arc's place in the focus, or Next if that place is taken. Arc steps draws both in the arc workflow (A and B) and among the day-to-day buttons; Checking's Plan row names Send back to shaping, and its Accepts row and accept dialog Reopen. The plan's seed, `ticket.transition` and its refusals, the ready list, the claim refusal (`sent_back`), section 4, the arc page's row and the demo; the exploration's steps 5 and 7 | `arc-steps-compare.html:627, 892, 930, 979, 1054, 1076, 1107, 1184, 1188`; `arc-checking.html:400, 401, 453`; `arcs-plan.md:38, 56, 57, 61, 84, 95, 121-123, 160, 199-204`; `goals-and-arcs.md:51, 53, 64, 66, 139, 252` at f05e59c | d2d18e0, f05e59c |

**The Team page predates BAT-38's grid.** `team-arcs-permission.html` draws the arcs permission as an Arcs column in Team's earlier list, with a control in each row's panel: None, Propose only and Edit for a person, and a fourth, Edit and approve, for an agent. BAT-38 has since built Team as a permissions grid (`web/src/pages/team/Grid.tsx`, to part D of `docs/design/blend/team-permissions.html`, which is on BAT-38's design branch, `design-bulk-perms`, and not yet on phase-2-build). Slice 3 adds `claim` as the grid's seventh column, so the plan builds the arcs permission as its eighth, with the level choice of this page's per-row control (the plan's section 4 and ruling 6); this page stays as the record of what each level means, and is not the layout spec for where it sits.

## Captures

64 shots: 16 page states, each in Slate light and Graphite dark at 1280 and 390, from one run after the app bar was made to match the product's. Every run: 0 errors (console, page, request, HTTP); `scrollWidth` 390 at 390 on all 32 narrow shots. Each shot was read, through contact sheets that cut a page into column strips (light at half size or more, dark smaller, for colour and layout). The reading found three things, fixed and retaken: the phone's state tabs on Arc steps still counted paused cards (D22); the design document's title was set as a file path (D15); and the overview's open list lacked Pull back on request. Each retaken shot was read again: Arc steps and Building whole, Shaping and the overview at the changed rows. The pause dialog's excepted state first rendered its text one word to a line; fixed, and its 12 shots retaken.

**The app bar matches the product's** (`web/src/components/AppBar.tsx`): Needs me with the one count, Decide with none, then Arcs, Board, Team and Config, a rule, and Grants, Lint and Server admin; below 1,100 pixels, Needs me's short control with its count, as on the blend's Needs me pages. Every page's bar was regenerated in one pass, so all 16 page states were retaken, Focus proposal, New arc and Needs me on a phone among them. Each retaken bar was read in strips of the top 64 pixels, every width and look; the two phone pages, whose bars sit inside the phone frames, were read whole.

## Commits

| Commit | What |
|---|---|
| fadcd2e | The premise note |
| 425ee26 | D24's dialog, D15's design document, D20's rule, D23's later limit |
| 451a6ba | Every card answered on the overview and README; D18 decided; D22 on the board; the dialog's screen card; Open for the owner |
| 12393ee | The excepted smaller arc's text as a line; the overview's last stale titles; this record's fixes, open items, captures and commits |
| d7d6f8c | Every shot read; the phone's state tabs (D22); the design document's title (D15); Pull back on request listed as open; open items 6 and 7; the Team page against BAT-38's grid |
| 77da568 | The exploration revised to every answer |
| 2b7af34 | This table's rows for the shots' reading and the exploration |
| 51e0717 | The exploration: the focus is the arcs permission's (D12); what is new names the rows built outside the arcs step |
| 01b5c34 | The exploration's sections 2, 5 and 6 reread against every answer: D12, D15, D20, D21, D22, D24, D25 |
| 3c2a5d1 | The app bar matches the product's; every page retaken (64 shots); the captures above |
| 95e835b | The old copies of the mock-ups in `docs/explorations/goals-and-arcs/` removed |
| c247c73 | The exploration: the focus as a document beside the config, shaping's design document, paused as a place |
| ad5b891 | The build plan, `docs/phase-2/arcs-plan.md` |
| de33186 | This table brought up to date; the old copies' removal; the eighth column |
| 2ce9720 | The plan's ruling 8 worded the right way round |
| a0812ea | A pause is Hold only (D39) |
| 1681c01 | The arcs permission's levels (D40, D41, D44) |
| e4d3eb7 | D35, D36 and D38 stated as decided |
| ad0a4e5 | Design documents right after arcs (D37) |
| 08e483e | Plan review and Checking await an approver; PA-10's plan approved by an agent (D44) |
| 73eafe6 | Owner's answers, 2 Nov |
| d9eb647 | Checking's plan row: the approval on one line, the session whole |
| c23ae60 | The overview's sample data and its arcs permission piece name steward at edit and approve |
| d2d18e0 | A person sends back an agent's approval: Send back to shaping and Reopen (D44) |
| c47eb39 | The D44 rows: the send-back moves |
| f05e59c | Checking's accept dialog names Reopen |
| 14d63e3 | This table brought up to date |
| The commit adding this row | The demo's reopen asserts the place as the ruling gives it |

**The old copies are removed.** `docs/explorations/goals-and-arcs/` held copies of the mock-ups from before the blend; nothing linked to them, and the pages live in `docs/design/arcs/`. Two dated records still name the folder as it was: the owner-sync entry of 2026-10-19 and the rename step's results.
