# Hotfix batch 44a: R411, approving an arc places it, and an arc outside Now says why its tickets wait (BAT-191)

Product-wide, no setting. Recorded 2026-11-15 15:51 GMT, on hotfix-batch-43b (641abd40). An agent's claim on an approved arc's first ticket was refused 409 wip_limit_reached, not_in_now: the arc was in no lane, and the person who approved it thought approval was the last step. Now Then put it in starts at Now for an arc in no lane (Next while Now is full), a building arc outside Now says so in its head with a way to place it, and the agent's refusal names the focus-change proposal as the way to ask.

## Premise (at 641abd40)
- Then put it in's choice started at Leave for every arc (`web/src/pages/arcs/ArcActions.tsx:45-56`, usePlaceChoice); the leave chip read `Leave in ${placeWords(place)}`, "Leave in Later" for an arc in no lane (`:454-458`).
- The approval sends the choice as the transition's `place`: `now:<arcs in Now + 1>` or `next`, at edit level and only when the choice is not Leave (`ArcActions.tsx:365`; MoveDialog puts it in the body, `:400`). The server writes the place in the same command (`internal/ticket/place.go:80-112`, arcPlace and the focus's Placer; guard approve_place_atomic); a place that makes the focus invalid is refused 422 focus_invalid.
- focus.get's `now_max` is the effective value, 3 when unset (`internal/focus/handlers.go:545`, NowMaxOf).
- The claim check counts a ticket under its nearest arc walked up to the first arc the focus lists (Now, Next, Paused, or a pause's exception, which runs in Now), refusing not_in_now when that arc is in Next or listed nowhere; before any focus is saved (version 0) nothing is refused (`internal/focus/claimcheck.go:161-165`, `:301-330`; `validate.go:222-287`, Where and Listed).
- The refusal's fix was one sentence for every reason, naming no operation: "Take the next ready ticket, or ask a person at the arcs permission's edit level to change the focus." (`claimcheck.go:180`). The brief placed it in internal/claim; it is written in internal/focus/claimcheck.go.
- Change focus saves at edit level with focus.change, the whole focus at the version read (`FocusChange.tsx:279`, bodyOf(draftOf(focus))); at propose level it files proposal.create of focus.change (`:284`); at none it offers nothing (`:105`).

## What changed
1. **Then put it in** (`ArcActions.tsx`, `lib/arcActions.ts` firstPlace, `lib/arcs.ts` listedLane and countsIn). The choice, shared by the panel and the approval's confirmation, starts at the arc's first place until a person picks: an arc in no lane whose tickets no arc above it offers starts at Now while Now holds fewer arcs than Arcs in Now, else at Next; its leave chip reads "Leave out of the focus" with the sub "its tickets aren't offered". An arc in a lane, held with a paused arc, or offered with an arc above it in Now keeps "Leave in <lane>" as its default. Before any focus is saved (version 0) every ticket is offered, so nothing changes there. The approval sends `now:<n>` or `next` as before, and the server places the arc in the same command. A sub too long for its chip's line goes whole under the chip's words.
2. **A building arc outside Now** (`ArcOutsideNow` in `ArcActions.tsx`, drawn under the steps strip in `Ticket.tsx`). When the arc's tickets count in Next or in no lane (the claim check's walk, countsIn), one line says "Not in Now: agents aren't offered its tickets until it is.", drawn as the claim's line is. At the arcs permission's edit level: Put it in Now, or Put it in Next while Now is full, which saves focus.change as Change focus does (the whole focus, expected_version the version read) with no new operation, then reads the focus again; a refusal shows its problem. An arc already in Next while Now is full gets Change focus…, since placing it means choosing what leaves Now. At propose level: Change focus…, as the Arcs page offers it. At none: the words alone. A paused arc's own panel already says how it comes back, so the line is not drawn for it.
3. **The agent's refusal** (`internal/focus/claimcheck.go`, fixText). not_in_now's fix now reads: "Take the next ready ticket, or ask for <arc> in Now: file proposal.create of focus.change (POST /v1/workspaces/<ws>/proposals) with an idempotency_key, a reason and a focus.change body as its body: release, now_max, loose_at, now (each row's arc, at_least and at_most), next (arc) and paused (arc, except) as focus.get shows them, <arc> added to now and taken out of next if it is there, and focus.get's version as expected_version. That needs the arcs permission at propose only or above; a person at the arcs permission's edit level approves it under Approve, so don't ask for it in chat." Every other reason keeps its fix word for word; fix_call is still the next ready ticket.

## Verification standard
Each item red first: unit tests for firstPlace and countsIn, a Go assertion on not_in_now's fix (both engines), and e2e 220 against the Today build. A mutant each for items 1 and 2, restored and proven with cmp. typecheck (both configs) and vitest whole under pipefail; go test of internal/focus and internal/ticket on SQLite and PostgreSQL, and guard-check of both; Playwright with BATON_E2E_BUILD=1, one worker, desktop and phone, SQLite.

## Commits
- f38264db web: Then put it in starts at Now (Next while Now is full) for an arc in no lane; the leave chip's words (item 1).
- ae0a4f01 web: the Not in Now line and its action (item 2).
- ba45ad41 focus: not_in_now's fix names the focus.change proposal (item 3).
- f5ac00c4 e2e 220, and 154, 214 and 215 read the new default.
- 555f5907 web: a place chip's sub goes whole under its words in the narrow column (found in the pictures).
- 8446ef3f focus: not_in_now's fix names focus.change's body fields rather than focus.get's answer whole (TestClaimOutsideNow and the claim tests rerun on both engines: ok).

## Checks
- `npm run typecheck` (tsconfig.json and tsconfig.node.json): clean.
- `npx vitest run` under pipefail: 203 files, 1827 tests passed.
- `scripts/with-postgres.sh go test ./internal/focus/ ./internal/ticket/ -count=1` with BATON_REQUIRE_PG=1: ok on both engines.
- `scripts/with-postgres.sh scripts/guard-check.sh -j 2 ./internal/focus ./internal/ticket`: 253 cases in 2 packages, every case as expected.
- Playwright, BATON_E2E_BUILD=1, `--workers=1`, desktop and phone: 154, 163, 214, 215, 220 and the pictures spec, 48 passed (after the chip fix, again 48 passed). zz-screens runs only in the screens projects and was not run.

## Red runs
- Unit (before lib code): arcActions.test.ts and arcs.test.ts, 10 failed (firstPlace and countsIn not there).
- Go (before fixText): TestClaimOutsideNow failed on SQLite and PostgreSQL, the fix lacking each of the five phrases.
- e2e 220 against the Today build (web/src at 641abd40): all three tests failed on desktop and phone (Now not chosen; Next not chosen with Now full; no arc-outside-now line).
- Mutant 1, firstPlace's room test `<` to `<=`: 2 unit tests failed; restored, cmp equal to HEAD.
- Mutant 2, ArcOutsideNow's room test `<` to `<=`: e2e 220 test 3 failed at "Put it in Next"; restored, cmp equal to HEAD.

## Tests
- `lib/arcActions.test.ts` firstPlace (3 cases): keep.
- `lib/arcs.test.ts` countsIn (7 cases: own lane, a pause's exception, the walk up, Later, a listed arc stops the walk, version 0, a loop): keep.
- `internal/ticket/arcclaim_test.go` TestClaimOutsideNow, the fix's phrases: keep (merged into the existing test).
- e2e 220, three tests (default Now, default Next with Now full, the line and its action by level): keep.
- e2e 154, 214, 215: assertions moved to the new default; keep.

## Pictures
Today | Built at 1280 and 390, in the work folder's shots/ with INDEX.md: the approve panel and the arc head, each change outlined with a plain label. No design page draws R411; the line is drawn as the claim's line, and the chip as Then put it in's other chips.

## Found
- With Now full, Then put it in offered the Now chip, and an approval with it was refused 422 focus_invalid (present before this batch). Review 44 applied: while Now holds Arcs in Now, the Now chip reads "Now is full (n of m)" and can't be picked (e2e 220 test 2).
- The approval's confirmation and the phone's pinned foot still name the place "Later" when Leave is chosen for an arc in no lane ("It stays in Later. Its tickets wait until you rank it in Now."), while the chip says "Leave out of the focus"; both are true, and Later is the Arcs page's name for it.

## Fold (review 44)
Recorded 2026-11-15 16:31 GMT, from b8c13a2f, the coordinator's rulings on review 44's shoulds and nits.

- **S1** (e5fd3102). Put it in Now (or Next) saves through putArc (`web/src/pages/arcs/data.ts`). On a 409 version_conflict it reads the focus again and tries once more on that version, with no second click. If the arc is in Now or that lane by then, nothing more is saved. If Now filled meanwhile, it says "<arc> isn't in Now: Now filled while this saved (n of m). Nothing was saved." A second 409 says "<arc> isn't in Now: the focus changed while this saved, and again as it tried once more. Nothing was saved, so try again." Both show as a warning under the line (arc-outside-moved), never the API's words for agents. Other refusals keep ProblemNotice.
- **S2** (1f2dec31). While Now holds now_max arcs, not_in_now's fix adds: "Now is full (n of m), so also take one arc out of now as <arc> goes in, the one you choose, named in the reason, or ask for now_max raised by one instead."
- **S3** (eeef21c2). At focus version 0 (no focus saved), the claim check refuses nothing. The panel says "No focus is saved yet, so agents are offered the tickets as any others; once one is, only while <arc> is in Now, top first." The dialog's Leave line says "It stays in Later. Until a focus is saved, agents are offered its tickets as any others." From version 1 both read as before. The Next and Now lines were already true at version 0 and are unchanged.
- **N3, N4** (893e1224). With Now full, Put it in Next shows only when the arc's tickets count in Later (`counts === 'next'` is the test). An arc in Next, or under an arc in Next, gets Change focus…. e2e 220 covers an arc under an arc in Next, along with unplaced's Next branch (its plan starts at Next, with Leave out of the focus).
- **N5** (05e119c7). The panel and the approve call both read the choice through placeChoice (`web/src/lib/arcActions.ts`). A Now picked before Now filled falls back to the first place: Next for an arc in no lane, and Leave otherwise. A picked Now comes back if Now has room again.
- **N2** (3b365b40). readArcs gives each arc `above`, its nearest arc past any parent that isn't an arc (arcAbove, bounded at 100 steps as the server is). It reads a non-arc parent's ticket only when one exists. focusLanes and the arc page's countsIn walk by `above`. Deviation: countsIn and placeOf already skipped a key the focus doesn't list. The gap was in the data they walk, which had arcs' parents only, so the fix is there and the functions are unchanged.
- **N1** accepted. Put it in Now keeps loose_at, as the server's approve placement does (place.go:219). Change focus's moveTo keeps its own rule (focusDraft.ts:98: a last loose row stays last). Nothing changed.
- **The merge note** (bfe6273f, 1d5ce6d1). web/e2e/219-arc-place-default.spec.ts is now 220-arc-place-default.spec.ts, and its line 1 and this record's e2e mentions say 220. 43b's 219-arc-look-in-app.spec.ts keeps 219.

Checks (all exit 0):
- `npm run typecheck`, both configs: clean.
- `npx vitest run` under pipefail: 204 files, 1837 tests passed.
- `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test ./internal/focus/ ./internal/ticket/ -count=1`: ok.
- `scripts/with-postgres.sh scripts/guard-check.sh -j 2 ./internal/focus`: 3 cases in 1 package, every case as expected, with every test in ./internal/focus passing on both engines (42).
- Playwright with BATON_E2E_BUILD=1, `--workers=1`, desktop and phone, SQLite: 220, 154, 163, 214 and 215, 54 passed.

Red runs and mutants (logs in the work folder):
- S1: putArc.test.ts against putArc without the retry: 4 failed, 1 passed (fold-red-s1.log).
- S2: TestClaimOutsideNow on SQLite: three phrases missing (fold-red-s2.log).
- S3: arcActions.test.ts at version 0: 1 failed (fold-red-s3.log).
- N2: arcs.test.ts against a walk that stops at a non-arc parent: 2 failed (fold-red-n2.log).
- e2e 220's four new tests on the build before the fold: 8 failed, desktop and phone, each at its own assertion (fold-red-e2e.log). The lines are 131 (no person's words), 151 (the version 0 words), 191 (Put it in Next shown, not Change focus…) and 209 (Now still chosen).
- Mutant S1: the first catch rethrows every error. putArc.test.ts: 4 failed. Restored, and cmp equal to HEAD (fold-mut-s1.log).
- Mutant N5: placeChoice returns the pick whether Now is full or not. arcActions.test.ts: 1 failed. Restored, and cmp equal to HEAD (fold-mut-n5.log).

Tests graded:
- putArc.test.ts, 5 tests: keep.
- placeLine at version 0: keep, merged into its describe.
- placeChoice: keep.
- arcAbove and the non-arc walk: keep.
- TestClaimOutsideNow's Now-full phrases: keep, merged.
- e2e 220's four new tests (stale save, version 0, under an arc in Next, Now filled): keep.

Found:
- The arc page's own placeOf calls look at the direct parent only (ArcPage.tsx:168, 274, 464 and 1264, and useArcFacts). With a parent that isn't an arc, they read Later where the server holds the arc in a pause above. This was present before 44a and is left for a follow-up. The Arcs page's Every arc table (Arcs.tsx:749) and its holders line (Arcs.tsx:653), and New arc's Inside line (NewArc.tsx:225), walk the direct parent too, so on the Arcs page an arc under a task under a paused arc sits inside the pause in Paused while its Every arc row reads Later (review c43); the same follow-up covers them.
- An arc under an arc in Next, with Now full, starts Then put it in at Next. That lists it in Next itself, which changes nothing for agents (firstPlace). It is harmless and is left as is.

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
