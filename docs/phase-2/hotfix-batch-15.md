# Hotfix batch 15: You asked's link shows the answer, and the options for an answer that waits on you (BAT-77, R270, R271)

Product-wide (R147): every operator's You asked works this way.

## Premise

Confirmed at ae962593, only what this batch changes.

**Part 1 (R270's first bullet, which R271 keeps).**
- `rowHref` sends every question row to `/t/KEY?reply=Q` (`web/src/lib/needs.ts:197-198`), so You asked's row title (`web/src/pages/needs/rows.tsx:241`) opens the ticket with the composer over it, as an Answer row's does. The two Reply buttons link by `rowHref` too (`rows.tsx:359`, the Answer row's; `web/src/pages/needs/asked.tsx:212`, You asked's), and must keep `?reply=`. The row knows it is the viewer's own question only from the `asked` prop the section hands it (`rows.tsx:220`, `:245-249`): both kinds sit under `data-section="answer"`.
- The row has no id for the answer. `OwedAnswer` holds `by`, `at` and `text` (`internal/api/needs.go:167-176`); `answerOf` reads the answer's words from the entry the question's resolution names, and drops its id (`internal/entry/needs.go:310-334`).
- On the ticket, `/t/KEY#entry-<id>` scrolls to the activity and calls the stream's `goTo` once the stream has its rows (`web/src/pages/Ticket.tsx:110-121`). `goTo` opens a run of collapsed entries that holds the entry and focuses it, which marks it with the focus outline (`web/src/pages/ticket/Stream.tsx:166-171`, `:187-204`, `Stream.module.css:176-182`). It never opens the entry itself: a collapsed line stays one line (`Stream.tsx:362-363`, `:816-875`) and a long card stays clamped (`showAll`, `Stream.tsx:289-290`).
- An entry collapses by its `why` (`web/src/lib/entries.ts:158-160`): a note or correction before the newest hand-off, or older than 14 days; an answer that did not close its question; a closed question with no answer loaded (`internal/entry/model.go:265-286`, `entries.ts:478-480`). An answer entry that closed the question never collapses, so an answer that collapses is a note the question was marked answered with.

**Plan.** The server names the answer's entry on You asked's row (`OwedAnswer.entry`, when the resolution names an entry that exists). `rowHref` takes whether the row is the viewer's own question: then a question row links to `/t/KEY#entry-<answer>`, or to the question's entry when the row names no answer; otherwise `?reply=` as now. The row's title passes `asked`; both Reply buttons stay as they are. The ticket's `#entry-` arrival opens the entry whole: its run, then the entry itself (a collapsed line expands, a clamped card shows all), then marks it as now. Tests: a Go test for the answer's entry on the row; Vitest for `rowHref`'s two kinds; a Playwright spec, desktop and phone, with lead's question answered by impl-2's note, three later notes, and the answer aged past 14 days; the mutant puts the link back to `?reply=`.

**Part 2 (R271).** A design page, `docs/design/blend/asked-prominence.html`, in the style of `ask-choices.html`, with its palettes, `blend.css` and switcher: one ticket in lead's view, drawn today and as options A, B and C. Nothing in the product changes for it.

**Verification standard.** Each behavioural claim has a test red on the base binary (lane/baton-before, built at ae962593 with its UI) and green on the batch's; the checks the brief names, each gated on the machine's load.

## Part 1 (R270's first bullet)

**Cause.** `rowHref` sent every question row through `?reply=`, so You asked's title opened the composer over the ticket; the row named no answer to go to; and a link to an entry focused it but left it collapsed or clamped.

**Fix.**
- Server: `OwedAnswer.entry` is the entry the question's resolution names, set when that entry exists (`internal/entry/needs.go`, `answerOf`); regenerated `api/openapi.json` and `web/src/api/schema.d.ts`. The id is 39 bytes that are never cut, so You asked's row budget grows from 600 to 640 bytes (`api.AskedRowMax`), keeping R250's question 120 and answer 160 whole on an everyday row. At the write limits needs.get keeps 7 of You asked's 10 rows (8 before), 16,083 to 16,107 bytes after the fit, within its 16 KB (`TestNeedsGoldenSizes`).
- `rowHref(r, asked)`: a question the viewer asked links to `/t/KEY#entry-<answer>`, or to the question's entry when the row names no answer; otherwise `?reply=` as before. The row's title passes `asked`; both Reply buttons stay on `?reply=`.
- The ticket's `#entry-` arrival calls `goTo(id, true)`: the stream opens the entry's run, expands it when it is drawn collapsed, and scrolls it to the top of the view, focused, which draws the focus outline. A card is asked for whole instead (`wholeFor`): the card opens itself (Show all) as soon as its height cuts it, which is often only when the entry read whole arrives, after the list's 400-character excerpt fit the clamp; a card that fits stays as it is, since it would only gain Show less. The reader's own Show all or Show less ends the ask, and a card already open is not asked. In-page links to an entry are unchanged (they prevent the hash change). Every arrival at `#entry-` now opens the entry whole: the quick view's time, Admin's lint links, and FYI's reply and mention rows as well.

**Tests.**
- Go `TestYouAskedAnswers` requires the answer's entry on the row: red on the base `answerOf` (lane/red-go.txt). `TestAskedRowFit` sets the entry at the limits and keeps it whole: red at 600 bytes (the question kept 39 bytes, the everyday row 99 to 104), green at 640. Grade: keep, both merged into the existing tests.
- Vitest `rowHref`'s two kinds (`web/src/lib/needs.test.ts`): red 1 of 50 on the base `rowHref` (lane/red-vitest-rowHref.txt). Grade: keep.
- Spec 134 (`web/e2e/134-asked-link.spec.ts`), desktop and phone: lead's question answered by impl-2's note, which `ageEntry` (`support/ticket.ts`) moves 15 days back so it collapses as aged, then three later notes by impl-2. From Needs me, the row's link is `#entry-<answer>` and Reply's is `?reply=`; on the ticket the answer is a collapsed line, expanded, focused with the outline, in view with its last paragraph, and no dialog is open. A second test types the address. A third is the path real tickets take: impl-2's long answer posted as an answer (which never collapses, but is a card cut at eight lines), then three later notes; from You asked's link, Show all is expanded, the last paragraph is read, the body is not cut, and the card is focused with the outline, in view, with no dialog. Red 6 of 6 on lane/baton-before (the link `?reply=`; the typed address leaves the line closed) (lane/red-134.txt); the long-answer test red 2 of 6 on lane/baton-p1, part 1's first build, which measured the card once at the next tick, before its whole text came (Show all not expanded; lane/red-134-card-p1.txt); green 6 of 6 on lane/baton-p2 (lane/green-134.txt). Grade: keep, all three.
- Spec 132's row-link assertion now expects `#entry-<answer>`.
- Specs 116 and 121, which follow `#entry-` links, on lane/baton-p2, desktop and phone: 11 passed, 12 skipped (the skips are the captures that run only with `BATON_SCREENS`) (lane/spec-116-121.txt).

**Mutant.** `rowHref`'s asked branch disabled, so the link goes back to `?reply=`: killed by the Vitest (1 failed) and by spec 134's link tests on desktop and phone (4 of 6 failed: the aged answer's and the long answer's; the typed-address test passes, as it should) on lane/baton-m1 (lane/mut-m1-vitest.txt, lane/mut-m1-134.txt).

## Part 2 (R271, R272): the design page

`docs/design/blend/asked-prominence.html`, in the style of `ask-choices.html`: the same palettes, `blend.css`, `replies.css`, `ask.css` and switcher, and the ticket drawn from `ticket.html` and the real ticket page. Nothing in the product changes.

It draws one ticket, PA-31 "Export last month's orders" in Project A, in lead's view: lead's question to impl-2, impl-2's answer, then a note by impl-2, a finding by rev-1 and a note by rev-1. "Show older entries" stands above them in every view, as on a ticket with history, so that C's pinned card reads as a move. Five views, each alone with its caption, and each caption says how a waiting answer looks when it would collapse (R272):
- **Today:** the answer looks like any entry, with Accept, Reply and Reopen under it.
- **Today, when the answer would collapse:** impl-2 answered with a note and marked the question answered with it, and the note is older than 14 days: the question and the answer are one line each, with no actions. An answer posted as an answer never collapses.
- **A:** the answer with an accent border on its left, a light tint, and "Waits on you" above Accept, Reply and Reopen. It never collapses while it waits; once lead acts it collapses as any entry.
- **B:** a bar under the ticket's header, "impl-2 answered your question", with Accept, Reply, Reopen and Show answer; Accept is the page's primary action, so Move steps back, as it does for an approval (R92). Show answer scrolls to the answer and marks it. When it would collapse, the answer is one line in the stream; the bar keeps the actions and Show answer opens the line.
- **C:** lead's question and impl-2's answer pinned as one card at the top of Activity, above the newer entries, with the three actions, until lead acts; then both go back to their place and collapse as any entry.

**Pictures**, each the option's section alone, in the same three views in the same order, under hotfix-24-work/lane/pictures/ (lead's view in all):

| View | Caption | Today | Today, collapsed | A | B | C |
|---|---|---|---|---|---|---|
| 1280, Slate light | On a desktop | today-desktop.png | today-collapsed-desktop.png | A-desktop.png | B-desktop.png | C-desktop.png |
| 390, Slate light | On a phone | today-phone.png | today-collapsed-phone.png | A-phone.png | B-phone.png | C-phone.png |
| 1280, Graphite dark | In the dark | today-dark.png | today-collapsed-dark.png | A-dark.png | B-dark.png | C-dark.png |

Each was read. Reading them found three faults, fixed in the page's second commit: A's class name was one `blend.css` already uses (its text came out accent-coloured); B drew two primary actions; and the phone drew the collapsed lines unlike the app (the app puts the author on a row of its own and Expand beside the reason).

## Part 3 (the coordinator): an answer older than the stream's first page

**Premise**, confirmed at 2ec257a3:
- The stream reads a ticket's entries 20 to a page (`web/src/lib/entries.ts:295`), newest first (`internal/entry/model.go:116`, `ORDER BY en.created_seq DESC`); older pages load on Show older entries (`web/src/pages/ticket/Stream.tsx:374-380`).
- The `#entry-` arrival calls `goTo(id, true)` once per hash, as soon as the first page is in (`web/src/pages/Ticket.tsx:116-122`).
- `goTo` handles a row it holds (`Stream.tsx:200-211`) and a row waiting in the news (`:212-218`); anything else opens the linked-entry dialog (`:220`, `else setLinked(id)`). An answer older than the newest 20 entries is in neither, so You asked's link, or any `#entry-` link to it, opens the dialog over the stream instead of the entry in place.

**Plan.** When a link's entry is not loaded, the stream loads older pages, one at a time, until a page holds it, no older page is left, or a cap of pages is reached; then it goes to the entry as for a loaded one (opened whole and marked). Only an entry still out of reach falls back to the dialog. Test: spec 134, desktop and phone, with twenty later notes, so the aged answer and its question are on the second page. Mutant: the loop removed.

**Cause.** `goTo` knew only the pages loaded and the news; an entry older than both went straight to the dialog.

**Fix** (`web/src/pages/ticket/Stream.tsx`).
- A link's entry the stream does not hold is reached (`reach`): older pages load one at a time from the stream's cursor, as Show older entries loads them, until one holds the entry. The stream then goes to it as to a loaded one, once it draws it (`reaching`, gone to by that render's `goTo`): its run opened, the entry opened whole, focused at the top of the view with the focus outline.
- `load` returns the page it read, so the loop reads each page's entries and next cursor without waiting on the stream's state.
- The cap is `REACH_PAGES`, 10 pages (200 entries older than the first page). The dialog stays for an entry still out of reach, and why: past the cap, a link would pull hundreds of entries into the page and keep the reader waiting on them, so the dialog shows the entry at once instead; past the oldest page, the stream does not hold the id at all; and a filtered stream may leave the entry out. A load the reader's own filters overtake ends the loop with no dialog.
- An entry waiting in the news: the news loads as before; a link whose entry is in neither the news nor the pages loaded goes on to older pages too, and the entry the news holds is gone to the same way, whole for a link.
- In-page references to an entry not loaded (a line's "to", the glance panel) still open the dialog, as before.

**Test.** Spec 134's fourth test, desktop and phone: the aged answer and three later notes as in the first test, then twenty more notes by impl-2, so the stream's first page is those twenty and the question and its answer are on the second. From You asked's link the answer lands in place, expanded, focused with the outline, in view, its last paragraph read, the question in the stream, and no dialog open. Red 2 of 2 on lane/baton-pre3, the build at 811eb168 (the answer not in the stream; lane/red-134-older.txt); green 8 of 8 with the whole spec on lane/baton-p3 (lane/green-134-p3.txt). Grade: keep. Since review round 1 (f9ddb8fd) the test adds forty notes, so the question and its answer are on the third page and the test pins the loop's cursor advancing (see Review round 1).

**Mutant.** The loop removed (it runs no page): killed by the fourth test on desktop and phone, 2 of 8 failed, the rest passed, on lane/baton-m2 (lane/mut-m2-134.txt); its picture shows "Showing 20 of 25 entries" and the answer in the dialog.

## Checks

Each gated on the machine's load (`waitload.sh 16`), on the tree at e6368b91 (lane/check-*.txt):
- The web typecheck: clean.
- Vitest `--maxWorkers=2`: 112 files, 992 tests passed. A run before 811eb168 failed one: batch 13's `AskedRows.test.tsx` still expected You asked's row link on `?reply=`; it now expects the question's entry, as that row names no answer (811eb168).
- `npm run build`: clean. The web guard-check (`npm run guard-check`): 163 cases as expected.
- Playwright on lane/baton-final, built with the UI at e6368b91, desktop and phone, `--workers=2`: specs 116, 121, 124 to 134, p01 and p33, 100 tests: 88 passed, 12 skipped (the captures of specs 116 and 121, which run only with `BATON_SCREENS`). For part 3's change to the news path, specs 28, 74 and 119, which show news in the stream, on the same binary: 24 tests, 16 passed, 8 skipped (lane/check-news.txt); no spec goes to an entry that waits in the news.
- Go: `internal/needs`, `internal/entry` and `internal/api` passed at 25b8f3ee, the last commit that changes Go (lane/go-pkgs.txt).

## Commits

| Commit | What |
|---|---|
| b40ce2e8 | The premise |
| 25b8f3ee | Part 1, server: You asked's row names the answer's entry (`OwedAnswer.entry`); the row's limit 640 bytes (R272) |
| c3db8b13 | Part 1, web: You asked's link opens the ticket at the answer, whole and marked, never a composer; spec 134; Vitest |
| 7fa18bbe | The record, part 1 |
| 276579db | Merge of phase-2-build (R272) |
| c85a7ce5 | Part 1: a link opens a long answer's card whole when its text arrives; spec 134's long-answer test |
| f5034607 | The record, part 1's card fix, red runs and mutant |
| 406343d5 | Part 2: the design page |
| 5ed3f853 | Part 2: the page's fixes from reading its pictures |
| b77eddb3 | The record, part 2 |
| 811eb168 | Part 1: batch 13's You asked row test expects the new link |
| 2ec257a3 | The record, the checks and the commits |
| e6368b91 | Part 3: a link to an entry older than the first page loads older pages and opens it in place; spec 134's fourth test |

## Review round 1

At 0bbf81e1, the merge of phase-2-build (batch 14 and the rulings to R275) into hotfix-batch-15: no conflict, and the merge leaves `api/openapi.json` and `schema.d.ts` as they were. Each run gated on `waitload.sh 16`; logs in hotfix-24-work/review/.
- `check-api-drift`: none (r1-api-drift.txt).
- Go `internal/needs`, `internal/entry` and `internal/api`: passed on SQLite (r1-go-sqlite.txt) and through `scripts/with-postgres.sh`, PostgreSQL 17 (r1-go-pg.txt).
- The web typecheck: clean. Vitest `--maxWorkers=2`: 112 files, 994 tests passed (992 at e6368b91 and batch 14's two). `npm run build`: clean. `npm run guard-check`: 163 cases as expected.
- Playwright on review/baton-merged, built at 0bbf81e1 with its UI, desktop and phone, `--workers=2`: specs 116, 121, 124 to 134, p01, p33, 28, 74 and 119, 128 tests: 108 passed, 20 skipped, the `BATON_SCREENS` captures of 116, 119 and 121 (r1-playwright.txt). 128 is the lane's 100 and 24, and batch 14's four more in spec 130.

**Mutants**, each restored and the file proven equal to its copy with `cmp`:
- M1, `OwedAnswer.entry` left unset in `answerOf`: killed by `TestYouAskedAnswers`, the only failure in `internal/needs` (mut-M1-needs.txt). `TestAskedRowFit` builds its row itself, so it cannot see `answerOf`.
- M2, `reach` reading every page from the same stale cursor (its `after` never advances): survived spec 134 as it stood, 8 of 8 (mut-M2-134-asis.txt), because twenty notes put the answer on the second page, the first one the loop reads. Applied at f9ddb8fd: the fourth test adds forty notes, so the answer is on the third page; M2 fails it on desktop and phone, 2 of 8 (mut-M2-134-amended.txt), and the head passes the spec 8 of 8 (green-134-amended.txt).
