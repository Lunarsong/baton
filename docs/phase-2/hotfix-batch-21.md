# Hotfix batch 21: an arc page shows its holder; arcs' approval details; two refusals' words (BAT-103, BAT-111, BAT-110)

Product-wide (R147): every operator's arc pages, board, Team, and claim.take and ticket.transition.

Premise recorded Sat 7 Nov 2026 23:11:27 GMT.

## Premise

Confirmed at dfe8982f, before any change.

- BAT-103 (R309). The arc page is the ticket page's own render with the arc's panels (`web/src/pages/Ticket.tsx:573-586`, `:650-705`). The claim line is `HoldLine`, handed to `TicketHeader` as `hold` (`Ticket.tsx:610-623`), and the header's arc branch draws no facts and no hold (`web/src/pages/ticket/TicketHeader.tsx:86-105`; the ticket branch draws `p.hold` at `:135`). The Progress panel is `ProgressPanel` (`Ticket.tsx:410`), placed only in the ticket branches (`:676-683`, `:701-705`). Both read `useClaim`, snapshot.get's claim block (`web/src/pages/ticket/HoldLine.tsx:34-36`). That block is built for every ticket whatever its type (`snapshotClaims`, `internal/ticket/snapshot.go:158`) and carries the live claim's lease (`ClaimBrief.expires_at`, `internal/api/claim.go:43`), the three newest notes, their count and the work pointer (`internal/api/resume.go:94-99`). `readHold` (`web/src/pages/arcs/data.ts:66-70`) keeps only the holder and the start, for the Arcs list and the Planner panel, which stay as built; the arc page reads the claim block itself through `useClaim`. So no server change: the arc page draws the two components it already has the read for.
- BAT-111. (1) In Plan review the side's What rev-1 said, Settled while shaping and Size are in `ArcSide` (`web/src/pages/arcs/ArcPage.tsx:823-826`), which one column draws after The plan, Waits, Decisions and the Brief (`Ticket.tsx:665-673`). (2) The arc page opens with the header's crumbs (`TicketHeader.tsx:78-85`); Needs me's arc Approve row links `/t/<key>` with nothing of where it came from (`web/src/lib/arcNeeds.ts:47-48`). (3) Team's body starts with alerts and the grid (`web/src/pages/Team.tsx:494-500`); no line says what the arcs permission is. (4) The column's name has `min-width: 0` and an ellipsis (`web/src/pages/board/Board.module.css:261-271`) while the paused words are `flex: none` (`:274-277`), so the name is cut first, as the comment there says. (5) The arc page's Decisions panel is the ticket's `DecisionsBlock` on the arc's own decisions (`Ticket.tsx:578-582`), whose empty line is "No decisions yet." (`web/src/pages/ticket/DecisionsBlock.tsx:92`), while the call above it reads the decisions holding the arc's tickets from the rollup (`useArcDecisions`, `ArcPage.tsx:68-74`).
- BAT-110. A move's summary edit that changes nothing counts as none (`internal/ticket/transition.go:210-224`), so the refusal's detail is the guard's, "needs a summary edit since …; send one with the move" (`internal/workflow/evaluate.go:353-355`, used at `transition.go:545-550`), though one was sent. claim.take refuses expected_version without move_to as validation_failed (`internal/claim/take.go:113-118`); the ticket's version is read at `take.go:61`, before the claim is taken, so a claim can be taken at a version the caller names, as a versioned write is: version_conflict when it differs.

Plan: the arc page draws `HoldLine` under the steps strip and `ProgressPanel` above the Brief while the arc has a live claim (desktop and one column); in one column, Plan review's review panels come before The plan; Needs me's arc Approve row carries where it came from, and the arc page at phone width shows "Needs me · n of N to approve" for its crumbs; Team draws the permission's paragraph; the column's name stays whole and the paused words give way; the arc's empty Decisions line names the open decisions under the arc; transition's detail says the text must change; claim.take takes expected_version alone. Verification: Go tests on both engines, Vitest, Playwright desktop and phone, the mutants below, and the pictures.

## The coordinator's rulings on the first lane's points

1. Any live holder gets the arc's claim line, a person included, as the ticket page does (R309's "as a ticket page does"). Ruled. `ArcHeld` draws its children only while `useClaim(key).data.active` (`web/src/pages/Ticket.tsx:83`), with no test of the holder's kind.
2. rollup.blocked holds only open waits: `rollupWaits` reads `wait` rows `WHERE ... w.state = open` (`internal/ticket/rollup.go:207-216`). An answer satisfies its decision's waits (`internal/decision/answer.go:922`) except while a kind whose ratification blocks keeps them (`answer.go:752-770`, satisfied on ratify at `:1119`), so a decision named there can be answered and still waited on. Not filtered: its ticket still waits on it, and hiding it would hide a real block. The arc's empty Decisions line says what it counts instead: "None on this arc itself; its tickets wait on PA-D2." (`web/src/pages/arcs/ArcPage.tsx`, `ArcDecisionsNone`). Ruled in the second round: these words stand in place of a filter.
3. The board's column head: a Playwright check at 1280 with the in-progress state labelled "awaiting-customer-approval" keeps the + inside the column and every letter of the name shown.
4. Suites ran in the foreground, each gated with waitload 16.

## The fixes

- BAT-110 (7ab7a01d). `internal/claim/take.go` `takeVersion`: claim.take with expected_version and no move_to checks the ticket's version (`ticket.CheckRefVersion`, `internal/ticket/refusal.go`); a summary edit that repeats the current text is refused summary_edit_required with a detail that says the text must change (`internal/ticket/transition.go`).
- BAT-103 (719a9d69). The arc page draws `HoldLine` under the steps strip and `ProgressPanel` after The plan, before the Brief, in two columns and in one, while the arc's claim is live. `HoldLine.tsx` and `ProgressPanel.tsx` are unchanged.
- BAT-111 (1) (719a9d69). In one column Plan review's account (`ArcPlanReview`: the reviewer's words, Settled, Size) comes before The plan, as plan-review-phone.html:164 and :205 draw it.
- BAT-111 (2) (350f2457, c327c306). Needs me's arc rows carry their place in their section in the link's state (`ArcRowSection` in `web/src/pages/needs/rows.tsx`, provided by `Needs.tsx`; `needsPlace` in `web/src/lib/arcNeeds.ts`). On a phone the arc page opens with "‹ Needs me" (to `/`) and "n of N to approve" in place of the crumbs (`TicketHeader`'s `back`), as plan-review-phone.html:188 draws it. Opened by its address, the crumbs stay; a reload keeps the place, as the history entry does.
- BAT-111 (3) (350f2457). Team draws team-arcs-permission.html:211's paragraph under its head (`data-testid="team-arcs-grant"`), naming the scoped workspace, or "a workspace" under All workspaces. In one workspace it ends with the admins by handle, "here, lead" (`web/src/pages/team/ArcsGrant.tsx`, 7f1e48ba).
- BAT-111 (4) (719a9d69, 350f2457). The column head's name asks for its whole width and wraps, every letter shown, only when it alone is wider than the head's room; the paused words ask for no room and take what is left (`web/src/pages/board/Board.module.css` `.colName`, `.colPaused`).
- BAT-111 (5) (719a9d69, 350f2457). An arc's empty Decisions panel names the decisions its tickets wait on, as links (ruling 2's words).

## Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Go `TestClaimTakeMoveTo` (internal/claim) | keep | red on sqlite before 7ab7a01d (400 validation_failed); mutant 4 |
| Go `TestAgentLeavingActiveNeedsSummaryEdit` (internal/ticket) | keep | red on sqlite before 7ab7a01d (the old detail) |
| Vitest `src/lib/arcNeeds.test.ts`, needsPlace | keep (its own file; the review's ruling 7) | new function: red as unexported |
| Vitest `src/pages/arcs/ArcDecisionsNone.test.tsx` (2) | keep | red on 719a9d69's ArcPage.tsx, both tests, restored and cmp identical |
| Playwright 163, held arc (desktop, phone) | keep | mutants 1 and 2 |
| Playwright 163, board at 1280 (desktop) | keep | mutant 3 (dfe8982f's CSS: "in-progress is not cut" failed) |
| Playwright 163, Plan review from Needs me (phone) | keep | before 350f2457 the page has no back bar; mutant 5 |
| Vitest `src/pages/team/ArcsGrant.test.tsx` (2) | keep | red before the admins were drawn: "names one workspace's admins by handle" failed, 1 of 2 |
| Playwright 163, the board at 390 (phone) | keep | none: a guard, no code changed (each state's tab names it whole, on one line, inside the strip) |

Go on both engines (BATON_REQUIRE_PG=1, sqlite and Postgres): `ok baton/internal/claim 59.474s`, `ok baton/internal/ticket 281.027s`, rc=0. Spec 163: 4 passed (desktop and phone, --workers=2) against a binary rebuilt with the UI.

## Mutants

Each applied by a script to a kept copy, rebuilt into the binary where it is web code, run, restored, and proved with cmp.

| Mutant | Killer | Result |
|---|---|---|
| 1. The arc page's claim line dropped (`Ticket.tsx`'s `ArcHeld` around `holdLine`) | Playwright 163 "an arc its planner holds", desktop and phone: `hold-line` toContainText | killed; cmp identical |
| 2. Progress after the Brief in one column | Playwright 163 "an arc its planner holds", phone: Progress's top toBeLessThan the Brief's | killed; cmp identical |
| 3. The head's name allowed to shrink (dfe8982f's Board.module.css) | Playwright 163 "the board at 1280", desktop: "in-progress is not cut" | killed; cmp identical |
| 4. claim.take ignoring expected_version (`takeVersion` returns at once) | Go `TestClaimTakeMoveTo/sqlite` (claim_test.go:149, 200 where a problem was wanted) | killed; cmp identical |
| 5. Plan review's account after The plan in one column (`Ticket.tsx`, `ArcPlanReview` below `ArcPlan`) | Playwright 163 "plan review from Needs me", phone: the account's top toBeLessThan The plan's | killed; cmp identical |

## The coordinator's rulings on the second lane's points

1. The spec is 163 (batch 20 has 160 to 162): `web/e2e/163-arc-hold-board-head.spec.ts`.
2. The Decisions line's words are accepted in place of filtering rollup.blocked. Ruled. A child held by an answered decision whose ratification blocks still waits on it (`internal/decision/answer.go:752-770`, satisfied on ratify at `:1119`; otherwise an answer satisfies its waits at `:922`), so "its tickets wait on PA-Dn" is true.
3. Team draws "here, lead". member.list is open to any member (`internal/api/register.go:236-238`, access viewer) and carries each member's access (`internal/workspace/member.go:30`), so every viewer of one workspace's Team reads its admins; no admin-only fallback was needed. Under All workspaces no one workspace's admins are meant, so none are named. Vitest `ArcsGrant.test.tsx`.
4. The "‹ Needs me" bar surviving a reload is accepted.
5. The column name at 390: a phone draws no column heads (`Board.module.css` `.headRow { display: none }` under 700 pixels); each state is a tab in a strip that scrolls, on one line, never cut. Spec 163's phone test checks the in-progress tab whole and inside the strip, beside the board's paused count.

## The design pages

- `docs/design/arcs/arc-shaping.html` draws option B (185a8097): the ticket page's claim line under the facts, "Held by plan-1 · box-p", the lease, Take over… and Break claim…; the Progress panel above the Brief, and before it in one column (`.o-progress`). From the chosen scratch page, bat103.html?v=b.
- `arc-building.html` is unchanged: its planner is parked in Building (the Planner panel's "Parked"), so no hold shows there.

## Checks

Each gated with waitload 16, in the foreground, at 185a8097 (the record's commit changes only this file).

| Check | Result |
|---|---|
| gofmt -l ./cmd ./internal | 0 files |
| go build ./... | rc=0 |
| go vet ./... | rc=0 |
| scripts/check-api-drift.sh | rc=0, "API drift: none" |
| go test -run TestImportGraph ./... | ok baton/internal/app |
| Go guard-check | not run: no guard case changed |
| Go, claim and ticket, both engines | ok (after 7ab7a01d; no server change since) |
| npm run typecheck | rc=0 |
| vitest run --maxWorkers=2 | 143 files, 1282 tests passed |
| npm run build | rc=0 |
| npm run guard-check (web) | 187 cases as expected |
| Playwright 31, 105, 154, 155, 156, 157, 163, p01, p33, desktop and phone, --workers=2, against a binary rebuilt with the UI | 42 passed |

## Captures

Made-up Project A, Slate light, lead's view (an admin and an operator, at arcs edit, like the owner), by a scratch screens pass against the binary above. Each was read beside its design page and its before (the arcs approval pictures).

| Picture | Before | Design page | Read |
|---|---|---|---|
| The arc page held by plan-1 at 1280: the claim line under the facts, Progress above the Brief, the Planner panel kept | arcs-50 (Shaping, no hold shown) | arc-shaping.html (option B) | matches the layout |
| The same at 390: the claim line, then the Summary and Progress, both before the Brief | arcs-50 at 390 | arc-shaping.html at 390 | matches; Take over… and Break claim… fill their row, as the ticket page's claim line does on a phone |
| Plan review at 390 opened from Needs me: "‹ Needs me", "2 of 2 to approve", Size above The plan | arcs-44 at 390 (crumbs; the account after the plan) | plan-review-phone.html | matches :188 and :205 |
| Team at 1280, scoped to PA: the paragraph ending "here, lead." | arcs-81 (no paragraph) | team-arcs-permission.html:211 | matches; the design's "Decided." box is a mock-up note |
| The board at 1280: "in-progress" whole beside "2/6" and its paused count | arcs-71 ("in-p…") | arc-steps-compare.html's board | the name whole |
| An arc in Building whose ticket waits on PA-D1: "None on this arc itself; its tickets wait on PA-D1" | arcs-42 ("No decisions yet") | arc-building.html | names what it counts |

## Review round 1

### Findings and the commits the review applied

The review reconciled the lane's evidence, ran three mutants of its own, and applied four small items:

| Commit | What |
|---|---|
| d88c8f4a | claim.take with expected_version alone checks the version where the move does, after the claim's own refusals, so a held ticket answers claim_held first (BAT-110) |
| b14cd66c | On a phone the board's state tabs name a state by its label, as the desktop head does (R31); spec 163 checks it and Team's admins |
| 10d3f9c1 | arc-shaping.html draws Progress's "All 4" as the built panel does, a muted count with its title, not a button |
| f3d3e32f | Spec 163's header names the phone tabs' labels and Team's paragraph |

Its findings, each ruled below: d88c8f4a is a behaviour change; "‹ Needs me · n of N" counted the rows on screen, not the section; the paused words were cut, "‖ 1 p…"; the arc's empty Decisions line was not pinned; on a phone Plan review put When you approve before the plan; at 390 Edit brief did not fill its row and the steps drew dashes; arcNeeds.test.ts's grade.

| Mutant (review) | Killer | Result |
|---|---|---|
| mut-110: an edit of nothing keeps the old detail (BAT-110) | Go `TestAgentLeavingActiveNeedsSummaryEdit/sqlite` (slice2a_test.go:159: wants the text must change) | killed; cmp identical |
| m103 held-ignores-active: the hold's Progress shown once the arc is released | Playwright 163 "an arc its planner holds", desktop and phone (`progress-block` count 1 where 0) | killed; cmp identical |
| m111 team-not-admins: Team's paragraph without the admins | Playwright 163 Team, desktop (`team-arcs-admins` without "lead") | killed; cmp identical |

### The coordinator's rulings on the review

1. d88c8f4a is accepted: claim.take with expected_version alone checks the version where the move does, so a held ticket answers claim_held first. Ruled, as a behaviour change.
2. "‹ Needs me · n of N" counts the section, not the rows on screen: N is the Approve section's count, as Needs me's head shows it; n is the row's place in the section's whole order, so Show more or a filter doesn't change it. Under a filter the page reads the whole Approve section (Team's read); the row's link carries its place (`data-place`). A click before that read returns is accepted: the page then shows the crumbs, never a wrong count.
3. The paused words, as ruled again: where they can't sit beside the name they wrap whole onto the head's second line, the line "1 for you" takes. The name stays on one line, and "‖ 1 paused" is never cut and never hidden; where it fits beside the name it stays there. A room beside the count that asks for no space holds the words whole; where it is too narrow they wrap onto a line it clips, and the head's note says them. At 1280 and 1440 in-progress's head leaves 39 pixels beside its name for the words' 66, so they are on the second line at both; they come up beside the name from about 1600 (tested at 1700). Ready's fit beside its name at 1280 and 1440. An earlier try, "‖ n" kept and only the word given way, wrapped in-progress onto two lines at 1280 and was left out.
4. The arc's Decisions empty line is pinned in spec 163 (`decisions-none`).
5. On a phone, Plan review's When you approve and Then put it in go after the plan and the no-gos (plan-review-phone.html:205-272). The no-gos are in the Brief, so they follow the Brief, and on a phone the Waits and Decisions panels too. Accepted as read.
6. At 390 Edit brief fills its row, and the steps strip draws no dashes between steps, as the chosen b-390 and the design page do. Done, with its check, in 495250f9.
7. arcNeeds.test.ts is graded keep: it is its own file.

### This fold's changes and their red runs

| Commit | Change | Red run |
|---|---|---|
| 495250f9 | Rulings 2, 4, 5, 6 | against the UI at f3d3e32f: "2 of 5" where "2 of 7" was wanted; When you approve's top 572 above the plan's 1269; Edit brief 190 pixels wide, more than 294 wanted; 6 dashes. Ruling 4 is a guard, green there |
| b2ad7c1b | Ruling 3 | against the UI at f3d3e32f: in-progress's paused words "cut inside" at 1280, at 1440, back at 1280 and beside the long name (4 soft failures); 1700 and ready green there |

Spec 163, six tests (desktop and phone), all keep:

| Test | Project | Checks |
|---|---|---|
| an arc its planner holds | desktop, phone | the claim line under the strip, Progress above the Brief, the Decisions empty line; at 390 Edit brief fills its row and no dashes; released, neither |
| the board at 1280 and 1440 | desktop | in-progress whole on one line; "‖ 1 paused" whole beside the name where it fits, else on the head's second line, at 1280, 1440 and 1700, and ready's; a long name wraps whole with the + inside its column |
| the board at 390 | phone | no column heads; each state named whole by its label on one line in its tab, inside the strip |
| Team | desktop | what the arcs permission is; one workspace's admins named |
| plan review from Needs me | phone | "‹ Needs me" and its place in the Approve section's order and count, through Show more and a filter; How it is going above the plan; When you approve after the plan and the no-gos |

### Checks

At b2ad7c1b (the record's commit changes only this file), each gated with waitload 16, in the foreground.

| Check | Result |
|---|---|
| npm run typecheck | rc=0 |
| vitest run --maxWorkers=2 | 143 files, 1282 tests passed (the fold added none) |
| npm run build | rc=0 |
| npm run guard-check (web) | 187 cases as expected |
| Playwright 31, 105, 154, 155, 156, 157, 163, p01, p33, desktop and phone, --workers=2, against a binary rebuilt with the UI | 43 passed |

### Captures

Lead's view (an admin and an operator, at arcs edit, like the owner), Slate light, made-up Project A, against the binary above.

| Picture | Read beside |
|---|---|
| The board's heads at 1280 and 1440: in-progress, 2/6 and + on one line, "‖ 1 paused" whole under them where ready's "1 for you" sits; ready's "‖ 1 paused" beside its name | the lane's 1280 board ("‖ 1", the words cut); arc-steps-compare.html's head |
| The arc page at 390: Edit brief fills its row beside "…"; the steps with no dashes; "None on this arc, and its tickets wait on none." | the chosen b-390; arc-shaping.html at 390 |
| Plan review at 390 from Needs me: "‹ Needs me", "2 of 2 to approve"; When you approve and Then put it in after the Brief | plan-review-phone.html (after Your no-gos) |

## Commits

| Commit | What |
|---|---|
| 98aaf40a | The premise |
| 7ab7a01d | BAT-110: claim.take takes expected_version alone; an edit of nothing says the text must change |
| 719a9d69 | BAT-103, BAT-111 (1, 4, 5) |
| 350f2457 | BAT-111 (2, 3), ruling 2's words, the head's CSS |
| c327c306 | The Playwright spec, now 163 |
| 65a52cd6 | This record: rulings, fixes, tests, mutants |
| 7f1e48ba | BAT-111 (3): Team names the admins; the spec renamed 163; the board's tabs at 390 |
| 185a8097 | arc-shaping.html draws option B |
| d88c8f4a, b14cd66c, 10d3f9c1, f3d3e32f | The review's applied items |
| 495250f9 | The fold: rulings 2, 4, 5, 6 |
| b2ad7c1b | The fold: ruling 3, the paused words; spec 163's header |
| (this commit) | This record: the review round |

Checks and captures recorded Sun 8 Nov 2026 00:25:09 GMT.

Review round 1 recorded Sun  8 Nov 2026 01:59:28 GMT.

## Fold check of review round 1

Recorded Sun  8 Nov 2026 02:16:01 GMT.

- **Every ruling lands as ruled.** The fold's evidence reconciles: 43 Playwright tests declared, 43 ran, none disabled. Each red run fails for its own reason.
- **The 1440 example is corrected and accepted.** In-progress's head at 1440 leaves 39 pixels beside its name, and "‖ 1 paused" needs 66. The words fit beside the name from about 1600, so at 1440 they sit on the head's second line, as at 1280. The tests at 1440 and 1700 stay clear of that edge.
- **Applied at 7a0889e1 (spec 163, test only):** the filter step now adds an approval in another workspace ahead of the arc, so the whole-section read is tested. The board test counts "1 paused" once in the head's accessibility tree. Each kills a mutant the fold's spec let through: Needs me's place taken from the rows on screen, and the room's copy no longer hidden from screen readers. Both graded keep.
- **Follow-up, not fixed here:** the board head's long-name check compares the state's key, not the label it shows (Board.tsx:847). With a long label the name wraps and the note shortens to "1 for you".

| Commit | What |
|---|---|
| 7a0889e1 | the fold check's two test additions |
| (this one) | the fold check's record |
