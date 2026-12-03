# Hotfix batch 16: an answer waiting on its asker gets the bar at the top and the mark on the answer (BAT-77, BAT-D73, R277)

Product-wide (R147): every operator's asker sees the bar and the mark.

## Premise

Confirmed at ad81adef, only what this batch changes.
- The ticket reads You asked (needs.get's asked section) only while its loaded stream holds an answer to a question of the viewer's (`useAskedHere`, `web/src/pages/needs/asked.tsx:104-108`, through `myAnswered`, `:91-97`). An answer older than the stream's first page (batch 15, part 3) is not loaded, so nothing on the ticket knows it waits. The rows name the answer's entry (`OwedAnswer.entry`, batch 15); `askedRowOf` (`:111-113`) finds a row by its question.
- `AskedActions` (`asked.tsx:137-225`) holds Accept, Reply and Reopen, their calls, toasts and `invalidate(needsKeys.all)`, drawn small for You asked's row and under the answer. The ticket draws it under an answer through the stream's `afterEntry` (`web/src/pages/Ticket.tsx:445-461`), inside the card; the card itself is unmarked (`web/src/pages/ticket/Stream.tsx:825`).
- An entry is drawn as a collapsed line by `drawnCollapsed` (`web/src/lib/entries.ts:478-480`), at two places in the stream: the grouping (`Stream.tsx:172`) and a link's expand (`goTo`, `:212`). A collapsed line draws no `afterEntry`, so an aged answer, or one before a hand-off, shows none of the three actions (batch 15's Found).
- The approval call is the one call under the header (`Ticket.tsx:580`, `web/src/pages/ticket/ApprovalCall.tsx`, `ApprovalCall.module.css`), and Move stops being the primary while it shows (`Ticket.tsx:558`, `moveIsPrimary`). The page tightens its gaps under a call (`data-call`, `web/src/pages/Ticket.module.css:28-32`).
- The `#entry-` arrival scrolls the activity into view and calls `goTo(id, true)` (`Ticket.tsx:116-122`), which reaches an older entry, opens it whole and marks it with the focus outline (batch 15).
- Needs me's counts (`useNeedsCounts`, read by the app bar for every signed-in page, `web/src/components/AppBar.tsx:107`) carry `answers`: the answers to the person's questions not accepted, replied to or reopened.
- Spec 134 expects lead's aged answer as a collapsed line, opened (`web/e2e/134-asked-link.spec.ts:38-49`): R277 draws it whole and marked while it waits, so spec 134 changes with this batch.

**Plan.**
1. The ticket reads You asked while the stream holds such an answer, as now, or while Needs me's counts say an answer waits on the viewer (the app bar's read, shared); a viewer with no counted answer still never reads the section. The rows of this ticket that offer Accept, Reply and Reopen are the answers that wait.
2. B: under the header, one bar per waiting answer, at most two, then "N more answers wait on you", which opens the rest. Each bar: "impl-2 answered your question", the question's first words in quotes and the answer's time, then Accept (the first bar's is the page's one primary, the others' plain), Reply, Reopen and Show answer, drawn as the approval call is (its module's classes, shared). Accept, Reply and Reopen are `AskedActions` (one component, a bar variant). Show answer does what the `#entry-` arrival does. Move is not the primary while a bar shows; the page keeps B's gaps around the bar (see Part 2).
3. A: the stream takes the set of answers that wait; it never draws one collapsed (both places), and marks its card: the accent rail, the left border and tint, and "Waits on you" above the three actions.
4. Spec 134's lead view expects the answer drawn whole and marked; the collapsed line is checked after Accept.

**Verification standard.** Each behavioural claim has a test red on the base binary (lane/baton-before, built at ad81adef with its UI) or the base source, and green on the batch's; the checks the brief names, each gated on the machine's load.

## Parts

**Part 1: who an answer waits on (the read).** Cause: the ticket read You asked only while its loaded stream held an answer to the viewer's question, so an answer older than the first page waited unseen. Fix: `useAskedHere` also reads the section while Needs me's counts (the app bar's read, shared) count an answer waiting on the viewer; it gives the ticket's waiting rows, the answer entry each marks (`OwedAnswer.entry`, else the stream's answer to its question), and whether its reads have settled (`web/src/pages/needs/asked.tsx`). A viewer with no counted answer still never reads the section. Tests: Vitest `AskedHere.test.tsx`, "is made when Needs me counts an answer waiting on the viewer, though the stream holds none of it": red 1 of 3 on the base hook (lane/red-vitest-askedhere.txt). The first test now filters the section's read (the counts read is the app bar's). Grade: keep, merged into the existing file.

**Part 2: B, the bar.** Fix: `AskedBars` (`web/src/pages/ticket/AskedBar.tsx`, `AskedBar.module.css`) under the header, after the approval call: one bar per waiting answer, drawn with `ApprovalCall.module.css`'s classes (the frame is shared, not copied), "impl-2 answered your question", the question's first words in quotes (`firstWords`: its first sentence, else its words cut at a space under 80 characters) and when the answer was written, as You asked's row gives it (`dayClock(answer.written || answer.at, now)`: "13:24" today, "Tue 14:24" within the week, else "22 Oct"; see Fold). Its Accept, Reply and Reopen are `AskedActions`, with a bar variant (full size, then Show answer, ghost): the same calls, toasts and count. The page has one primary: the first bar's Accept; every other bar's Accept, an opened one's too, is a plain button (`AskedActions`' `primary`, given by `AskedBars` to the first bar alone). While the approval call shows, its Review is the page's one primary and every bar's Accept is a plain button (`AskedBars`' `primary`, false while `approval`). Show answer scrolls to the activity and calls `goTo(answer, true)`, as the `#entry-` arrival does: reached past the first page, opened whole, focused with the outline. Two bars, then "N more answers wait on you" (a toggle, `aria-expanded`), which opens the rest. Move is not the primary while a bar shows (`moveIsPrimary`, as B draws it). The page keeps its gaps (no `data-call`): B draws the bar 16 pixels under the header and the columns 20 under the bar. At 390 the actions take their own rows, Show answer on the last, as B's phone view.

**Part 3: A, the mark.** Fix: the stream takes the answers that wait (`waiting`); `drawnCollapsed` leaves them out (`web/src/lib/entries.ts`), and the stream asks it at all three places it decides (the grouping, the drawing, a link's expand), so a waiting answer is never a collapsed line or part of a run. Its card is marked (`Stream.module.css` `.onAsker`: the accent left border, the light tint and the accent rail mark; `data-waits`), with "Waits on you" and the clock above the page's Accept, Reply and Reopen. A row's excerpt is one line, so the waiting answer is read whole with its paragraphs, as its line would open. Once the asker acts, the count goes, the section is read again, and it is an ordinary entry. The `#entry-` arrival waits until the reads have settled, so it lands on the card the stream keeps drawing: without it, on the phone, the arrival focused the collapsed line, then the read turned it into a card and the focus was lost (spec 134, 1 run on lane/baton-p2, green-p2.txt).

**Tests.**
- Spec 135 (`web/e2e/135-asked-bar.spec.ts`), desktop and phone: the bar under the header and the aged answer drawn whole and marked; Show answer reaches the answer past the first page (forty later notes), opens it and marks it; Accept clears the bar, the mark and the count (the answer is a collapsed line again); Reply posts the note to impl-2 (`support/reply.ts`) and clears both; three waiting answers show two bars and "1 more answer waits on you", which opens the third, and Reopen leaves two bars and no more line; ana, who did not ask, sees neither. Red 12 of 12 on lane/baton-before (lane/red-135.txt); the paragraphs' assertion red 2 of 2 on lane/baton-p1 (lane/red-135-paragraphs.txt); green with specs 132 and 134, twice each, 60 passed on lane/baton-p3 (lane/green-p3.txt). Grade: keep, all six; the capture test runs only with `BATON_SCREENS`.
- Spec 134: lead's aged answer is now the card drawn whole and marked (R277); the typed-address test accepts it, then follows the address to the collapsed line, expanded and focused, so the line's path stays covered. Red 6 of 8 on lane/baton-before (lane/red-134.txt; the long-answer test passes there, unchanged). Grade: keep (the spec's own tests, changed).
- Vitest `AskedBar.test.tsx`: which rows wait, the entry each marks, two bars then the more words, the first words, the never-collapse rule through `groupStream`, the bar's words and buttons, its Accept's call and toast, and the toggle. Red: the file cannot import on the base (none of it existed). `AskedHere.test.tsx`'s settled test: red 1 of 4 against 65deadcd's hook (lane/red-vitest-settled.txt). Grade: keep.
- One primary on the page: Vitest "holds the page's one primary" (three bars, opened: Accept primary on the first, secondary on the second and third, one primary in all), red 1 of 9 on c752a081's source (lane/red-vitest-one-primary.txt); spec 135's three-waiting test checks the first bar's Accept is the primary and the bars hold one, red 2 of 2 on lane/baton-p3, desktop and phone (3 primaries; lane/red-135-one-primary.txt). Green at b1713214. Grade: keep, the Vitest one new, the spec's assertions merged into its test.
- The approval call's Review keeps the one primary: Vitest "holds no primary while the approval call holds it (Review)" (two bars, `primary={false}`: both Accepts secondary, no primary), red 1 of 10 on 95766f45's source (review/red-vitest-approval-plain.txt), green with `AskedHere.test.tsx`, 14 passed (review/green-vitest-approval-plain.txt). The page's wiring (`primary={!approval}` in `Ticket.tsx`) is pinned in the browser by spec 135's approval test (see Fold). Grade: keep.

## Deviations

- The ticket reads You asked (needs.get's asked section) not only while its stream holds an answer to the viewer's question, as batch 13 had it, but also while Needs me's counts show an answer waiting on the viewer (Part 1), so an answer older than the first page is found. The coordinator let it stand.

## Mutants

Each built into its own binary with the UI, run (lane/mut-*.txt), and restored with `git checkout`; the `cmp` output against HEAD was not kept, and the tree is clean at 95766f45.
- M1, the bar shown to every viewer (the bars made from every answered question in the stream): killed by spec 135's "ana, who did not ask" and spec 132's "someone else viewing the ticket", desktop and phone (lane/mut-m1.txt; 10 failed, the rest of 135's failures follow from the same mutant).
- M2, the never-collapse removed (`drawnCollapsed` ignores `waiting`): killed by Vitest "is never drawn collapsed" (1 of 8) and spec 135's four aged-answer tests, desktop and phone, 8 failed (lane/mut-m2-vitest.txt, lane/mut-m2-135.txt).
- M3, the bar left after Accept (Accept no longer reads Needs me again): killed by spec 135's Accept test, desktop and phone, the bar still 1 (lane/mut-m3-135.txt).

## Captures

lane/shots/INDEX.md: lead's view in Project A at 1280 and 390, Slate light and Graphite dark, the bar and the marked answer; three waiting answers, closed and opened, the first bar's Accept the one primary and the others' plain (04, 05); ana's view of the same ticket; after Accept; a long waiting answer cut, then opened (10, 11). All 20 taken on lane/baton-final2, built from b848f484 (foldcheck/shots-run.txt, 4 passed): the aged answer's bar and the stream's answered line give its day, "22 Oct". design/ holds asked-prominence.html's A and B, read side by side.

## Checks

On b1713214's source; lane/baton-final built from it after `npm run build`. Each gated with the load wait (threshold 16).

| Check | Result | Output |
|---|---|---|
| `npm run typecheck` | exit 0 | lane/check-typecheck.txt |
| `npx vitest run --maxWorkers=2` | 113 files, 1005 passed | lane/check-vitest.txt |
| `npm run build` | exit 0; check-bundle: 8 files, fonts within budget | lane/check-build.txt |
| `npm run guard-check` | 163 cases as expected | lane/check-guard.txt |
| `go build ./cmd/baton` to lane/baton-final | exit 0 | lane/check-gobuild.txt |
| Playwright 116, 121, 124 to 135, p01, p33, desktop, `--workers=2` | 54 passed, 8 skipped (62) | lane/check-e2e-desktop.txt |
| the same, phone | 50 passed, 8 skipped (58) | lane/check-e2e-phone.txt |

The 8 skipped in each are the capture tests of specs 116, 121 and 135, which run only with `BATON_SCREENS`; the counts differ by the tests each project's tags select.

## Commits

| Commit | What |
|---|---|
| 8ad32a5e | the premise |
| 65deadcd | the bar and the mark, for the asker alone; spec 135; spec 134's lead view |
| 00061d42 | a waiting answer read whole, with its paragraphs; the `#entry-` arrival waits for the read of what waits |
| ab6f6dd9 | the record: parts, tests with red runs, mutants, captures |
| c752a081 | the record's plan names B's gaps, as built |
| b1713214 | one primary on the page: the first bar's Accept; the others' plain |
| 95766f45 | the record: one primary, the deviation, the checks and the commits |
| 83f294e0 | merge of phase-2-build (the coordinator's rulings) |
| 2db26cc6 | review round 1: while the approval call shows, its Review is the one primary: every bar's Accept is a plain button (the coordinator's ruling) |
| 79a8d6b4 | review round 1: the record's mutant restores say what the logs hold |
| 3d3e0293 | fold: an answer that arrives while the ticket is open is read for, also while another answer already waits on the asker (S1) |
| 33ad7b6e | fold: You asked's `answer.written`; the bar and the row say when the answer was written, with its day when not today (N3) |
| 449a2513 | fold: spec 135's live, approval and day tests; captures of a long waiting answer; `TO_APPROVAL` in `support/decision.ts` (S1, S2, N2, N3) |
| 25039530 | fold: the record (N4) |
| b848f484 | fold check: the stream's answered line ("answered by impl-2’s note of 22 Oct", "marked by lead, Mon 14:22") and Mark answered's preview give each time with its day when not today |
| 4cb662e4 | fold check: the record; the captures retaken on lane/baton-final2 |
| c9634d8e | fold check: the bar's Accept pinned to send `at` while `written` differs |
| this commit | fold check: the record's Accept pin |

## Fold

After review round 1 (hotfix-25-work/review/verdict.md), on 79a8d6b4. Logs in hotfix-25-work/fold/.

**S1 (blocker): a live answer missed while another answer waits on the asker.** Cause: once Needs me counts any waiting answer, the asked section's read key is set when the ticket opens, and nothing read it again when the stream gained an answer. Fix: `useAskedHere` keeps the answer ids the section was read with; when the stream gains one that no mark holds, it reads the section again, once (`asked.tsx`). The stream's first rows only seed it (no read on open), and an answer the read still does not mark is not read for again. Loading older entries that hold answers the viewer has already accepted costs one read. Tests:
- Vitest `AskedHere.test.tsx`, "is made again when the stream gains an answer ... and only then" (first rows: 1 read; a live answer: 2; a later note: still 2). Red 1 of 5 on 79a8d6b4's hook (fold/red-vitest-live.txt), green (fold/green-vitest-live.txt). Grade: keep.
- Spec 135, "an answer that arrives while lead has the ticket open gets its bar and its mark", with and without another answer already waiting on lead (the review's probe, adopted). On lane/baton-final, without the fix, the case with another answer is red: 0 bars, on desktop and phone, and the case without one passes (fold/red-135-final.txt). Grade: keep, both.

**S2: the approval call's one primary, pinned.** Spec 135, "while the approval call shows, its Review is the one primary and the bar's Accept is a plain button": the ticket moves to awaiting-approval first (`TO_APPROVAL`, now in `e2e/support/decision.ts` for specs 25 and 135), then lead's question is answered; `approval-review` is the primary, the bar's Accept is secondary, and the approval call and the bars hold one primary. Red 2 of 2 on lane/baton-final, built before 2db26cc6 (Accept "primary"; fold/red-135-approval.txt). Grade: keep.

**N3: the bar's time is the answer's own.** Server: You asked's `answer.at` is when the question was marked answered (`x.closedAt`, `internal/entry/needs.go`), what Accept sends as `at` and what Needs me compares a question marker with, so it stays. A question marked answered with an entry written earlier, and the fixture's aged answer, show the later time. Fix: `OwedAnswer.written`, the time the answer's entry was written (none without an entry), read in the same query (`answerOf`), with `api/openapi.json` and `schema.d.ts` regenerated (check-api-drift: none). UI: `dayClock` (`web/src/lib/format.ts`): "13:24" today, "Tue 14:24" within six days, else `shortDate`'s "22 Oct". The bar and You asked's row show `dayClock(written || at, now)`. Tests:
- Go `TestYouAskedAnswerWritten` (`internal/needs`): marked answered with a note written an hour earlier gives `at` the marking and `written` the note; an appended answer gives both the same. Red with `Written` 0 (fold/red-go-written.txt); green on sqlite and postgres (fold/go-written-engines.txt). Grade: keep.
- Vitest: `dayClock` (format.test.ts), the bar's written time (AskedBar.test.tsx) and the row's (AskedRows.test.tsx, one assertion added to its test). Red 3 of 39 (fold/red-vitest-written.txt), green 44 of 44 (fold/green-vitest-written.txt). Grade: keep.
- Spec 135's first test: the aged answer's bar gives its day ("22 Oct"). Red 2 of 2 on lane/baton-final ("· 14:05", fold/red-135-final.txt). Grade: keep (an assertion changed).

**N2, ruled: stands as built.** The coordinator ruled that a long waiting answer stays a card cut at 8 lines, with "Waits on you", its actions and Show all, and that Show answer opens it whole. Captures: fold/shots/desktop/slate-light/10-lead-long-answer-cut.png and 11-lead-long-answer-opened.png (spec 135's screens test, BATON_SCREENS, on lane/baton-fold; fold/shots-run.txt). 01 shows the bar's day, "22 Oct".

**N4.** The Commits table above.

**Mutants.** Each restored with `git checkout`, and the `cmp` against HEAD is kept in its log.
- S1's fix removed (no read when the stream gains an answer): killed by the Vitest above, 1 of 5 (fold/mut-s1-vitest.txt). lane/baton-final, which predates the fix, is the browser's form of it: spec 135's live test with another answer waiting is red there.
- The primary wiring dropped (`primary={!approval}` removed from `Ticket.tsx`), built into lane/baton-mut-primary: killed by spec 135's approval test, desktop and phone, 2 failed and 16 passed (fold/mut-primary.txt).

**Checks** (on 449a2513's source; lane/baton-fold built from it after `npm run build`; each run waited for the load to drop below 16 first):

| Check | Result | Output |
|---|---|---|
| `npm run typecheck` | exit 0 | fold/typecheck-2.txt |
| `npx vitest run --maxWorkers=2` | 113 files, 1009 passed | fold/check-vitest.txt |
| `npm run build` | exit 0; check-bundle: 8 files | fold/check-build.txt, check-build-2.txt |
| `npm run guard-check` | 163 cases as expected | fold/check-guard.txt |
| `go build ./cmd/baton` to lane/baton-fold | exit 0 | fold/check-gobuild.txt |
| `scripts/with-postgres.sh go test ./internal/needs/ ./internal/entry/ ./internal/api/` | ok, all three, both engines | fold/check-go-both.txt |
| `scripts/check-api-drift.sh` | none | fold/check-api-drift.txt |
| Playwright 116, 121, 124 to 135, p01, p33, desktop, `--workers=2` | 57 passed, 8 skipped (65) | fold/check-e2e-desktop.txt |
| the same, phone | 53 passed, 8 skipped (61) | fold/check-e2e-phone.txt |
| Playwright 25 (its `TO_APPROVAL` moved), desktop and phone | 5 passed | fold/check-e2e-25.txt |

The 8 skipped in each are the capture tests, which run only with `BATON_SCREENS`.

## Fold check

On 25039530. Logs in hotfix-25-work/foldcheck/.

**Mutant.** `dayClock` always the clock alone: killed by `format.test.ts` "dayClock gives the time today, the weekday and time within the week, else the day", `AskedBar.test.tsx` "gives when the answer was written..." and `AskedRows.test.tsx` "shows whom it asked, when, the answer...", 3 of 39 (foldcheck/mut-dayclock.txt; restored with `git checkout`, `cmp` against HEAD identical).

**Applied at b848f484: the stream's answered line gives its day.** "answered by impl-2’s note of 15:15" gave a bare time for an old note. `answeredBy` (`web/src/lib/entries.ts`) now says the note's time and the marking's with `dayClock`: "note of 22 Oct", "marked by lead, Mon 14:22"; Mark answered's preview (`EntryMenu.tsx`), which quotes that line, says the same. Tests: `entries.test.ts` (a note of 20 Oct marked two days ago) and `MarkAnswered.test.tsx` (the preview's full time). Red 2 of 21 (foldcheck/red-vitest-noteday.txt: "note of 09:05", "of 13:05"), green with the ticket folder's Vitest, 71 passed, and the typecheck (foldcheck/green-vitest-noteday.txt, typecheck-noteday.txt). Grade: keep, both.

**Applied at c9634d8e: Accept sends `at`, pinned.** No Vitest held a row whose `written` differs from `at`, so Accept sending `written` passed AskedBar.test and AskedRows.test, 24 of 24. `AskedBar.test.tsx`'s Accept test now gives its row a `written` a day earlier: red 1 of 11 under that mutant, restored with `git checkout` and `cmp` identical (foldcheck/mut-accept-written.txt); green 11 of 11 (foldcheck/green-vitest-accept-at.txt). Grade: keep (an assertion's fixture changed). Test only, so lane/baton-final2 holds b848f484's source as the head does.

**Captures and checks on lane/baton-final2** (`npm run build`, then `go build`, from b848f484; foldcheck/build-final2.txt, gobuild-final2.txt):

| Check | Result | Output |
|---|---|---|
| spec 135's captures, `BATON_SCREENS`, desktop and phone | 4 passed; 20 pictures in lane/shots | foldcheck/shots-run.txt |
| Playwright 124 to 135, p01, p33, 25, desktop and phone, `--workers=2` | 104 passed, 4 skipped (108: desktop 59, phone 49) | foldcheck/e2e-final2.txt |

The 4 skipped are the capture tests. Spec 25's tests are desktop only.
