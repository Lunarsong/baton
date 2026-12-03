# Hotfix batch 29: the install candidate

Branch candidate-30, from phase-2-build at c7a060bf (the installed 3ebe0006 and rulings R374 to R387). Ten reviewed branches are merged onto it with `git merge --no-ff`: seven in part 1, three in part 2, with their fold items.

## Part 1

### The merges

| Branch | Merge | Conflicts and resolutions |
|---|---|---|
| hotfix-batch-29a (dd0b4e20) | 5e583ef1 | none |
| hotfix-batch-29b (daee7dc6) | 94689f23 | none |
| hotfix-batch-29c (6800ce30) | a6e0d56b | none |
| hotfix-batch-29d (5b76dec5) | c02051c9 | none |
| hotfix-batch-29e (430b6518) | b6f8fe27 | none; d538e490 after it: MoveFlow imports wsOfTicket once (29a and 29e each added the import; the typecheck's TS2300) |
| hotfix-batch-29f (aabcb2ec, on 29c) | d4c95af9 | docs/phase-1/api-reference.md: the `ticket.update` row taken from 29f, the `ticket.transition` row from 29d; each side changed one row, checked against 3ebe0006. The merge keeps 29c's review commits: FromPlan.tsx, FromPlan.test.tsx, Fold.tsx and hotfix-batch-29c.md equal 29c's tip |
| hotfix-batch-29g (f5cfeed1, on 29c) | 265be485 | none |

- api/openapi.json and web/src/api/schema.d.ts merged by themselves; scripts/gen-api.sh after 29c, 29d, 29e and 29f changed nothing, and check-api-drift found none (180, then 181 operations).
- The agent rules hold 29c's rewritten plan line, 29d's proposal line and 29f's pictures line (internal/workflow/config.go); go test ./internal/workflow passes.
- Migrations 11500 (item.detail, 29c) and 11501 (summary_mention, 29e); the release guard stays at 11400.

### Semantic clashes looked for

- 29a's trusted reads with 29f's pictures panel and 29c's detail reads: a ticket without pictures costs no more. `pictures_count` is left out at none, the panel mounts only at one or more, and `ticket.pictures` is read only on Show.
- 29e's mentions with 29c's step detail: an @handle in a step's detail is plain text. StepDetail renders the Markdown without mentions, item.add and item.update record no mention, and nobody is told; R376 covers a ticket's summary only. A follow-up if a step's detail should reach the person it names.
- 29b's held chip with 29f's panel on the arc page: the held chip is the board card's only; the arc page draws no CardView or LeaseMark. 29b and 29f share no files.
- 29d's agent rules with 29c's: all three lines kept, within 2,000 characters.

### Fold items

| Commit | Item | Red run |
|---|---|---|
| 0dc9e415 | 29f F4: the current view of ticket.get counts pictures from the space it loaded (no second loadSpace) | a refactor; TestArcPictures view=current covers it |
| 3ec17716 | 29f F2 and F5: one arcPictures read for pictures_count and ticket.pictures, keeping only pictures whose image resolves (guard arc_pictures_found); mdref.Fences reads a mermaid fence in any case, as `LOWER(detail) LIKE` does | guard off: count 6, want 4; mdref.go reverted: count 3, want 4 (both engines) |
| edd1d1f2 | R380: one rule for what a proposal may carry (core.Unproposable, read by proposal/target.go); a refusal offers a fix_call only for such a body (guard propose_way_proposable); proposal.create refuses a body holding a placeholder, 400 validation_failed naming the field (guard proposal_placeholder); fitProposal keeps the cut roles' clause (guard propose_fit_rest, TestFitProposalKeepsCutRoles) | each guard off |
| 5d2c4de5 | 29e: a summary mention's FYI row quotes the line holding the @handle | summarymention.go reverted: TestSummaryMentionReach |
| 523324b1 | R385: config, members and templates trusted a minute where the page's feed does not invalidate them; the board trusts config five minutes | queries.ts reverted: expected 1 to be 2 |
| 5104688e | R383 and 29f F1: the Pictures panel's read is trusted until an event names the arc's pictures or a step's detail; a picture opened from the panel shows Compare and its size ("1200 x 750 · 48 KB") | ArcPictures.tsx reverted: 3 failed |
| d5ec6581 | R379 (29c): Edit the step measures the detail as saved (trimmed); the hint sits above the editor | detailOver missing: TypeError |
| 2046414a | 29g G3: the walker test holds an @handle and a decision key inside a diagram | the diagram skip removed from mentions.ts (4 slots) and decisionKeys.ts (3 keys) |
| f253f996 | 29g G4 (R377): a diagram switched to top to bottom is drawn at full size; it shrinks only in its author's direction (drawScale) | drawScale missing: TypeError |
| 29f F6 | the full Vitest after 29g: ArcPictures.test.tsx passes with 29g's renderer | none needed |

### Checks after part 1's merges

go vet ./... clean; TestImportGraph passes; the typecheck is clean; the golden and size tests pass on SQLite and PostgreSQL (internal/ticket, internal/item, internal/proposal, internal/apitest); the full Vitest: 166 files, 1,482 tests passed.

## Part 2

### Part 1's last items

| Commit | Item | Red run |
|---|---|---|
| 22ef6018 | R379 (29b): where scroll bars take no room (overlay bars), the pinned bar keeps 10 px of transparent room for the thumb; the board's own bar stays hidden. measure() marks the bar `data-overlay` when it measures no thickness | spec 199's new case on the base UI: the bar 1 px high, want at least 10 |
| 4fec916b | docs/phase-1/api-reference.md: proposal.create refuses a body holding a fix_call placeholder (400 validation_failed, the field named) and a refusal offers a fix_call only for a body a proposal may carry; ticket.pictures and pictures_count count only pictures whose image resolves; a mermaid fence's info string in any case | text |
| 83db7ced | R383's invalidation: item.added and item.updated reach the ticket page's feed already (they name the step's ticket in ticket_ids, which the feed's ticket filter reads, and carry the detail, set or cleared, in full). TestItemDetail pins it as the page reads the feed (ticket=key, full) | the feed's filter without ticket_ids: "the ticket's feed hears [] of a step's detail", SQLite and PostgreSQL |

### The merges

| Branch | Merge | Conflicts and resolutions |
|---|---|---|
| hotfix-batch-29h (94965035) | 1fe0d8cb | web/src/pages/board/CardView.tsx, the imports: 29b's heldChip, leaseFill and LeaseMark kept, 29h's behindSaid added; the imports 29b's held chip replaced (agentTag, holderTitle, holderWhere, Avatar, LeaseRing) stay out |
| hotfix-batch-29i (7a201c2f) | a618404f | internal/digest/digest.go: 29i's Move with 29h's By and State, the state from 29i's ticket map; internal/cli/session_digest_test.go: PA-18 takes 29i's words, PA-20 29h's; internal/needs/get.go: an agent's Check is 29i's BehindRows, its FYI 29e's Mentions with the handle; internal/needs/guardcases.txt: every row; internal/workflow/config.go: the agent rules keep 29c's plan line, 29d's proposal line and 29f's pictures line, and add 29i's line on moving tickets |
| hotfix-batch-29j (95a7d013) | e6232d49 | none; web/node_modules was never tracked |

The merge items (91389526):
- 29i's ticket.BehindRows read working_unmoved's words from behindWords, which 29h emptied of it, so an agent's own row read "Not moved: working_unmoved". It now says WorkedWords with the newest mark's agent and the state's label, as Check does. TestAgentWorkedRowWords (internal/needs) is red on the merged tree with exactly those words, and checks the digest's row (By, State) too.
- NotMoved.test.tsx takes 29i's hand-off words ("handed off, nobody picked it up", "impl-1 handed it off and nobody picked it up"); the review measured it red on the merged tree.
- api/openapi.json and web/src/api/schema.d.ts merged by themselves; scripts/gen-api.sh changes nothing and check-api-drift finds none (181 operations).

### Fold items

| Commit | Item | Red run |
|---|---|---|
| 272a2b26 | R388: the card's badge reads "handed off · waiting"; its hover text begins "Handed off · waiting to be picked up" and its accessible name is the full words (Badge's label). Spec 161 fits a handed-off card at 1024 | spec 161's new case with the long words: "the badge cuts its words: 232 in 188" |
| c125c3ab | R388: the ticket's hold line reads a hand-off only when the release came after the ticket entered its state (handedOffWaiting takes state_entered_at) | holdLine.test.ts:47, released before the entry: expected true to be false |
| ad021be0 | 29h review: TestWorkingUnmovedClaimSinceEntry holds a claim whose session ended in backlog with its lease running; after the move to ready, the agent's note from a new session leaves the ticket unflagged | the review's mutant m5 (heldSince without the session's condition): workedbehind_test.go:159, PA-4 flagged working_unmoved, SQLite and PostgreSQL |
| e5e42e4f | 29h review: spec 25's questions go to an agent (plan-1), which holds nothing up, so the 200-entry ticket is Not moved in backlog and the top screen is measured with the notice (R183's FC4); after the move to ready it is not flagged | the notice is awaited before the measure |
| 29ba0802 | R387: the arc's strip reads "n waits on you" for the viewer's own waits and "n for anyone here" for approvals any person may give (waitsForAnyone); spec 201 reads "1 for anyone here" and no "waits on you" | waitsForAnyone missing: TypeError |
| 34b3c05d | R387: batch 29's specs numbered 198 renumbered apart, keeping their names: 199-board-bar, 200-diagrams, 201-arc-row-who; 198-request-bursts keeps 198 | a rename |
| d1ecb087 | 29j with 29b: the board card and a building arc's ticket row draw one held chip, ui/HeldChip (the card's CSS, moved out of Board.module.css; RowWho keeps only its placement and the plain "waits on any person" pill). The arc row's "not renewing" chip now has the card's look: the warning's tone on its words and ring, on the well's grey, where 29j drew an amber fill | a refactor; specs 161 and 201 cover both |

### Checks

- gofmt clean; go vet ./... clean; TestImportGraph passes; check-api-drift: none, 181 operations.
- Go on SQLite and PostgreSQL, each package whole: internal/ticket (415 s), internal/item (495 s), internal/claim (502 s), internal/cli (518 s), internal/needs, internal/digest, internal/feed, internal/workflow and internal/api pass.
- Web: the typecheck is clean; the full Vitest, 166 files and 1,502 tests, passes; npm run build passes check-bundle; a binary is built from the tree.
- Playwright, one worker, desktop and phone, on that binary: 199-board-bar, 161, 201-arc-row-who, 25, 72, 74, 100, 164 and 198-request-bursts (test 198's budgets, with R385's minute): 35 passed, 8 skipped by their project tags. WebKit: 201-arc-row-who passed; 199-board-bar's pinned-bar case passed; spec 161's two desktop cases, now tagged for WebKit, passed (2 of 2).

## Full check: run 2 and the arc pictures spec

- Run 1 failed on three Go tests: two timed out after a peer's quiet window froze the run for three minutes, and passed alone on both engines (TestResumeAfterSessionEnds, TestPollWaitCapped); the third was real (namescan's allowlist lacked a step's detail) and is fixed at efafb7ac, red first.
- Run 2 (efafb7ac, from the API suite on) passed every step through Playwright on SQLite (1,202 passed) and its screens; Playwright on PostgreSQL failed 3 of 1,202 under a host load of 30 to 55. All three passed alone on PostgreSQL (19 passed): p01 (a click on a moving element timed out) and 151 (a count read before the draft settled) were load; 165 was a race in the spec.
- Spec 165 read the step's picture caption with `step.locator('figcaption')`, which matches the diagram's caption too once the diagram (drawn lazily) appears; it passed only when it read before the diagram drew. The spec now waits for the diagram's figure and reads the picture's own caption. Red: with the wait and the old selector, phone, strict mode violation (2 elements); green: desktop, phone and WebKit on SQLite, 3 passed. PostgreSQL was not rerun for this spec-only change (the host's load held the gate).
- Run 3 (efafb7ac, the built binary on) passed every demo on both engines and the SQLite soak (1,000 rounds); the PostgreSQL soak could not start its set-up under a host load of about 90 (its server writes under a 500 ms time-out). Run 4 ran it alone: the first try met a 500 from event.read under load (a separate card: a read that runs out of time should answer busy), the next passed (1,000 rounds, 20,813 requests, no violation), and the names check passed.

## Installed

Installed on the owner's server as 4011dab0 (phase-2-build: candidate-30 with the rulings to R393) on 11 Nov at 01:06: the rehearsal on a copy applied 11500 and 11501 with events unchanged (13,122), audit ok and readyz; the install took a stopped backup, applied both migrations, verified the audit and came up ready. The release guard pins 11500 and 11501.
