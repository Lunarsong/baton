# Hotfix batch 30: Not moved as one line, capacity where the focus is set

Branch candidate-31, from hotfix-batch-30a (da32fcff: BAT-163, the board's one "haven't moved" line, built on batch 29's candidate 29f9b04b). BAT-165 (hotfix-batch-29k, capacity where the focus is set, built on the installed 3ebe0006) is merged in, then the fold items, rulings R388 and R389, and candidate-30's namescan fix.

## The merges

| Branch | Merge | Conflicts and resolutions |
|---|---|---|
| hotfix-batch-29k (ebce5609) | 48526d5f | none. FocusChange.tsx merged on its own: batch 29's shapeWords beside 29k's Agents at once select. Spec 151 had the same change on both sides. Spec 203 keeps its number: batch 30 adds no other 203. |
| candidate-30's efafb7ac (namescan: a step's detail is user text) | 55d7cfc0 | none; tools/namescan only. |

## Fold items

| Commit | Item and premise | Red run |
|---|---|---|
| c64792fb | R389, server. Premise: claimflags.go dropped handed_off a day after the hand-off, so a day-old hand-off's card read "unheld" while Not moved counted it; Check rows said "Not moved: handed off a day ago and nobody picked it up" without the agent. Now handed_off lasts until a claim after the hand-off; Check rows (behind.go), an agent's own rows (behindmove.go), the digest's By and the CLI's words say "<agent> handed it off a day ago and nobody picked it up" (ticket.HandoffWords). API docs and the generated openapi.json and schema.d.ts follow. | TestHandedOffWaits on SQLite and PostgreSQL: the card read `[stale unheld]` at a day, and the Check row the words without the agent; the digest's By empty (digest.go as before); TestDigestText on the old CLI words. Guard rows claim_flag_handed_off and handoff_unmoved_untaken (internal/claim), each off: TestHandedOffWaits fails on both engines. |
| 9ce1cac3 | R389, web. The ticket's hold line reads "Handed off · waiting to be picked up" until someone takes the ticket (holdLine.handedOffWaiting, no day window); the ticket's Not moved notice and the Check row say the one wording. | Vitest, behind.ts, holdLine.ts, needs.ts and HoldLine.tsx as before: holdLine.test.ts, needs.test.ts (handoff_unmoved) and NotMoved.test.tsx (4 cases) failed. |
| 22d9c158 | 30a: the board's search keeps its width while typing. Premise: the toolbar's data-not-moved came from the filtered cards, so a filter that left no Not moved card widened the search from 140 to 220 under the cursor. It now comes from the unfiltered board (`Object.values(shown.cards).some(c => c.behind)`), and the 140 rule is `.toolbar[data-not-moved] .search` inside the 960 block. Spec 202 checks the width after typing "order page", and that a day-old hand-off's card shows the one pill "handed off · waiting" and no "unheld". | Spec 202 desktop, on a binary built with Board.tsx and Board.module.css as at 9ce1cac3: failed at line 108, width 220, wanted at most 141. The check measures board-search, the input. The input fills its .search wrapper (width 100%; the clear button is placed absolutely), so it reads the wrapper's width and the check needs no change. |
| 180f28fd | 30a: spec 161's HF20_SHOTS design crop is a held card without the Not moved badge, which cards no longer carry. | test only; the crop is drawn (see Pictures) |
| 976c7135 | 29k: Arcs' Agents now foot said "Capacity stops new work past its limit" with no capacity set. It now says capacityWhy's line, true for No limit. Spec 203 reads it after No limit is saved. | Spec 203's first case on a binary built with Arcs.tsx as at 180f28fd: failed; Agents now read "… Capacity stops new work past its limit. It cannot end an agent's session." |
| b88c1883 | 29k: while Agents at once is drafted, Change focus reads the dry run's capacity_below_held against the drafted value (capacity.ts heldAgainst, withDraftedCapacity), from the agents' claims held now, a capacity drafted alone too. Premise: the warning was hidden while a capacity was drafted. | Vitest, capacity.ts as before: capacity.test.ts's new case failed. |
| 658eb6b0 | Coordinator's ruling: an agent's own Not moved row assigns its words once (HandoffWords for a hand-off, WorkedWords otherwise), not WorkedWords then HandoffWords over it. | a refactor; internal/ticket, internal/claim and internal/cli pass on both engines |

Spec 203 keeping its number needs no commit.

## The coordinator's rulings

- The ticket page's hold line reads "Handed off · waiting to be picked up" past a day, until someone takes the ticket: accepted. It follows R389's flag; R388's rule on when the hold line reads a hand-off stands.
- The web's Check row puts the ticket's key where the words say "it" ("impl-1 handed PA-2 off a day ago and nobody picked it up", as working_unmoved's row names it): accepted. Otherwise the words are R389's one wording.
- behindmove.go's two assignments: tidied (658eb6b0).

## Checks

At b88c1883:
- gofmt clean; go vet ./... clean; TestImportGraph passes; check-api-drift: none, 181 operations.
- internal/ticket, internal/claim, internal/digest, internal/cli and internal/api pass on SQLite and PostgreSQL.
- guard-check ./internal/claim: 92 cases, each as expected. No other changed package has guard cases.
- Typecheck clean. The full Vitest (--maxWorkers=2): 170 files, 1,545 tests passed. npm run build, with check-bundle clean.

At 55d7cfc0, the coordinator: tools/namescan passes.

At 658eb6b0, with the UI built from it:
- gofmt and go vet clean on internal/ticket; internal/ticket, internal/claim and internal/cli pass on SQLite and PostgreSQL.
- npm run build, check-bundle clean; a binary embedding it.
- Playwright --workers=1 on SQLite, desktop and phone, specs 151, 152, 161 (with HF20_SHOTS), 162, 199, 202, 203, 74, 100, 108 and 72: 65 passed, 8 skipped (spec 72's screens cases, which need BATON_SCREENS). WebKit, specs 202 and 161: 3 passed.
- BATON_REQUIRE_BUNDLE=1 go test -run '^TestBundle$' ./tools/namescan on the built UI: passes.

Red runs on a binary built with Board.tsx and Board.module.css as at 9ce1cac3 and Arcs.tsx as at 180f28fd: spec 202 desktop failed at the search width (220), and spec 203's first case at the Arcs line; spec 203's other four cases passed.

## Pictures

In the merge lane's shots folder (candidate-work/merge31/shots, outside the repository), with INDEX.md. Lead's view (an admin), Graphite dark, at 1280 and a 390 phone. Before is the installed 3ebe0006; after is 658eb6b0.
- The board's line, closed and open: board-1280-closed, board-1280-open, board-390-closed, board-390-open (open after only: the installed build has no line).
- A handed-off card a day after the hand-off: card-handoff-1280 and card-handoff-390. Before shows "Not moved · handed off" and "unheld"; after shows the one pill "handed off · waiting".
- Change focus's Agents at once drafted at No limit: focus-limits-1280 and focus-limits-390.
- Config's Capacity panel: config-capacity-1280 and config-capacity-390. Before has no panel; that picture is centred on Claims.
- Spec 161's HF20_SHOTS crops beside the design's: hf20/.

Noticed in the pictures and not changed here: at 140 wide the search's placeholder reads "Filter card", with its last letter cut. Config's panels sit edge to edge, as Agent rules and Claims did before.

## Known limits

- Change focus counts the claims held now as the board's holders that are not people, plus the arcs held by planners. This approximates the server's count; a claim the board leaves out, such as a document's, would make them differ.

## Review

Round 1, of 5c007d6f against batch 29's candidate (efafb7ac). Verdict: install. One question for the coordinator stands (finding 1), and one on how the line counts (finding 2); neither blocks.

Direction fit: the work does what BAT-163 (the owner's choice C on BAT-D3), BAT-165 and R388 and R389 ask. Side by side with option C's pictures (1280-c-open, 390-c) and the merge's after pictures: the line sits after Live in the title row; the list is 560 wide and starts 20 to the left of the line; each row is the key and title over the reason naming the agent, with the move at the right in the accent; on a phone the line sits under View and Lanes; no card carries a badge. The rows' words follow R381, R386 and R389, not the design's draft words, as 30a records. On the server, handed_off lasts until a claim after the hand-off, on both engines, and Check rows, an agent's own rows, the digest's By and the CLI say the one wording. Capacity: the select (No limit, 1 to 30) sits beside Arcs in Now and is saved with the focus, the config first; a member reads it with no select; Config has its Capacity panel; capacity_below_held is read against the drafted value.

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | should | A day-old hand-off's card shows "stale · …" beside "handed off · waiting". At a day the server sends stale with unheld and handed_off: stale_active_s (86,400 when absent) counts from the hand-off, so stale starts when handoff_unmoved does. Under mutant A, TestHandedOffWaits's card at a day reads [stale unheld]: stale does not depend on handed_off. claims.ts draws stale apart from handed_off. Spec 202 and the merge's pictures serve claim_flags [unheld, handed_off], edited in flight, so neither shows it. R389 and option C's pictures draw the one pill. | For the coordinator: whether a handed-off card folds stale under its pill, with the span in its hover text. If it does, spec 202 serves stale too. |
| 2 | question | The line counts the cards drawn, so a filter or a hidden column changes it (spec 202 pins "gift" to 2), as 30a records. The design's label calls it "one line for the whole board". The only whole-board count in the code is the search's room (data-not-moved). | For the coordinator: keep the filtered count, or count the whole board. |
| 3 | nit | The merge's pictures put the handed-off PA-9 in backlog, with "Pick it up, or ask a person who should". The server raises handed_off only on a ticket in an active state. This is evidence only. | none |
| 4 | should | At 140 wide the board search's placeholder read "Filter card": the field keeps 34 at its end for the clear button, which shows only with a filter. | applied at 9b84fda8 |
| 5 | nit | Config's panels (Agent rules, Capacity, Claims) sat edge to edge. | applied at 5c56623f |

Both applied items were red on the merge's binary (658eb6b0): spec 202 desktop failed at the new placeholder check (4.4 short), and spec 203's Config case at the new gap check (0). Both are green on a binary built with them.

| Mutant | Killer |
|---|---|
| A: handed_off ends a day after the hand-off again (claimflags.go) | TestHandedOffWaits on SQLite and PostgreSQL, line 88: the card at a day reads [stale unheld] |
| B: the search's room is reckoned from the filtered board (data-not-moved from the line's rows) | spec 202 desktop, line 108: width 220, where at most 141 is wanted |
| C: Change focus saves the focus before the config | spec 203's config-refusal case, line 87: the focus at version 4, where 3 is wanted; also the focus-refusal case, line 106 |

Each mutant was restored and checked with cmp against HEAD. B and C were built into one binary; their killers are different specs.

Checks:
- TestHandedOffWaits under scripts/with-postgres.sh, with mutant A in place: failed on both engines, as wanted.
- Playwright --workers=1 on a binary built at 5c56623f's code, specs 202 and 203, desktop, phone and webkit: 13 passed.
- Typecheck (src and e2e): clean.
- The merge's results, reconciled: Playwright declared 73, of which 65 passed and 8 were skipped; the red run declared 6, of which 2 failed and 4 passed; WebKit, 3 passed. Vitest: 1,545 of 1,545 passed, in 170 files. internal/ticket, claim, digest, cli and api passed on both engines. guard-check: 92 cases, each as expected.

## Fold: one pill for a stale hand-off (R392)

R392's first point, applied at a960388c. Its second point (the line counts the cards the board shows) is what the candidate already does: no change.

Premise, at 8faf474f: web/src/lib/claims.ts drew the hand-off pill at lines 144-151 and the stale pill at 177-185 with no check for handed_off, so a day after a hand-off, when the server sends stale beside unheld and handed_off (internal/ticket/claimflags.go:111-112, stale_since being when it went stale), the card showed "stale · …" beside "handed off · waiting". claims.test.ts:57-65 asserted the two pills, and spec 202 served [unheld, handed_off] only. The ticket page's hold line (web/src/lib/holdLine.ts:117-136, pages/ticket/HoldLine.tsx:114) draws no stale, so it needs no change. CardView is the only caller of claimBadges.

The change: on a handed-off card, stale draws no pill of its own; the hand-off pill's accessible name adds "· stale · 2 days" and its hover text "Stale for 2 days: no substantive change past its stale limit". Its words and outline stay. A card stale and not handed off keeps its stale pill. The API's flags are unchanged.

Tests:
- claims.test.ts, "folds stale into the hand-off pill": [stale, unheld, handed_off] draws one pill with the span in its name and hover text; [stale, handed_off] with no stale_since says "stale" with no span; [stale] alone keeps its stale pill. Keep. The hand-off case before it now serves [unheld, handed_off] only. Keep.
- Spec 202 serves stale and stale_since (two days back) beside the hand-off and checks the one pill, no "stale" on the card, and the pill's name and hover text. Keep.

Red runs: Vitest on claims.test.ts before the change failed at line 69 (two pills), 1 failed and 15 passed. Spec 202 desktop on the review's binary built at 5c56623f failed at line 64: card-stale counted 1 where 0 is wanted.

Checks, at a960388c with the UI built from it:
- Typecheck (src and e2e): clean.
- Vitest on claims.test.ts: 16 passed. The full Vitest (--maxWorkers=2): 170 files, 1,546 tests passed.
- npm run build, with check-bundle clean; go build ./cmd/baton embedding it.
- Playwright --workers=1, specs 202 and 161, desktop, phone and webkit: 8 passed (desktop 3, phone 2, webkit 3).

## Installed

Batches 30 and 31 were checked together on candidate-31 (05c3c512): run 2 (race on both engines: one deterministic failure, the cancelled-write test's query match, fixed at 05c3c512 and its package rerun whole), run 3 (the API suite, fuzzing and the guard check; its one mismatch was a test frozen by a peer's quiet window, which passed alone), run 4 (API drift, the web, Playwright on SQLite 1,634 s, the screens, Playwright on PostgreSQL 2,126 s, every demo on both engines, both soaks, names): rc 0.

Installed on the owner's server as bfcc9095 (phase-2-build: candidate-31 with the rulings to R395) on 11 Nov at 11:27: the rehearsal on a copy applied 11502 with events unchanged (13,696), audit ok and readyz; the install took a stopped backup, applied 11502, verified the audit and came up ready. The release guard pins 11502.
