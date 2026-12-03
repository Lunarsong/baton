# Hotfix batch 40a: web follow-ups

Branch `hotfix-batch-40a`, from 77850c81 (installed as 94e0790a). Nine commits, and review 40a's (below). Item 5's closed line overflowed at 1280 when a kind had Goes to or Weighs in; review 40a applied the coordinator's ruling, and it fits.

## Premise (checked at 77850c81)

1. **Item 1.** The ticket's stream asked whether news shows at once on every Ticket render: Stream.tsx's at-once effect depended on `onShownNew`, and Ticket.tsx passed it inline. When the answer drew the AskedBar above the page, the timeline moved about 90 px from under the pointer. The next render then showed the held answer under the reader. Needs me and Decide ask only at a read.
2. **Item 2.** The Decide tab's line was always `TAB_WHY.decide` ("Decisions waiting for your answer…"), even when its rows only ask a leaning.
3. **Item 3.** `owed_by_me` is `lean` for a lean on the ticket's approval and for a lean on a decision it waits on (internal/needs/source.go). The web chose by the card's first wait, so an approval lean on a ticket that also waits on a decision opened the decision.
4. **F3 to F6** (review 39b). On the arc page: "Dropped." showed before the step's whole read; the plan's call counted steps by the ticket list, not `made_count`; the head said "Added after the plan" before the approval; and the plan's step state had a Dropped arm it could not reach.
5. **Item 5.** The Decisions card's closed line did not say who decides a kind with Goes to or Weighs in.
6. **F7.** Needs me's arc row does not refresh on a child ticket or item event. Confirmed, but no fix fits: see the rulings.

## Commits

| Commit | What |
|---|---|
| 4757ff21 | Arc page: the plan's step state drops its unreachable Dropped arm, and `stepMark` drops `'dropped'` (F6) |
| 26a49713 | Arc page: the plan's call counts a step with no ticket by item.list's `made_count`, as the Later lane and Needs me do (F4) |
| 718d847f | Arc page: a dropped step says only "Dropped." until its whole read says whether it has a reason (F3) |
| 6eca3544 | Arc page: before the approval, a ticket made from no step is headed "Made from no step" (F5) |
| 18d7f6d1 | Decide: the tab's line says an answer, a lean, or both, as its rows ask (item 2) |
| b871f723 | Config: the Decisions card's closed line says who decides a kind with Goes to or Weighs in, and who weighs in (item 5) |
| ab13aec6 | Ticket: the stream asks whether news shows at once only when the count rises, so the AskedBar moving the page never shows held news (item 1) |
| 97e42f96 | Board and ticket list: a lean names the decision it is on, `lean_on`, and is absent for the ticket's approval. Guard `owed_lean_on`. `lean_on` is cut whole from a card or row over its size (item 3, server and schema) |
| 46660208 | Board: For you on a lean opens the decision `lean_on` names, or the ticket for its approval, never by the card's first wait (item 3, web) |
| 5a680c49 | Review 40a: a kind with its own audience leads Config's Decisions line, and the role groups say only "3 more by role", so it fits at 1280 (item 5, ruling (a)) |
| 13ddc9ae | Review 40a: a ticket row's `lean_on` doc says it is cut whole after why, as `fitRowTo` cuts it |

### Item 3's shape

- `ticket.OwedSource.OwedByMe` returns `map[string]ticket.OwedMark` (`Section`, `LeanOn`). `needs.source` sets `LeanOn` to the row's decision key on a lean row of kind `decision`. It sets it on the decision's own ticket and on each ticket it blocks. A lower rank replaces the whole mark, so a viewer who owes the action gets no `lean_on`.
- `api.Card.LeanOn` and `api.TicketRow.LeanOn`: `lean_on`, optional, with the decision key pattern. `owed_by_me` stays `lean`, so nothing breaks.
- The web's `forYouHref` handles `lean` on its own: it opens `/d/<lean_on>` when `lean_on` is set, and `/t/<key>` otherwise. CardView's chip title reads `lean_on` the same way.
- **Two things the ruling did not name:**
  - **Guard `owed_lean_on`.** It follows the package's pattern, with guard cases in internal/needs/guardcases.txt against `TestShareWeighInCard`.
  - **The size cut.** At its widest, `lean_on` adds 40 bytes to a card or row: 43 bytes for the field, less 3 for `lean` against `unblock`. Without a cut, a card at the write limits keeps 21 title characters (61 is owed) and a row keeps 28 (68 is owed).
    - The budgets stay as they are: a CardBudget raise needs a ruling, and RowBudget holds 20 rows to 8 KB.
    - Instead, `fitCard` cuts `lean_on` whole after the wait's target, and `fitRowTo` cuts it after why, marking the card or row truncated. Batch 28e handled the holder's human the same way.
    - A cut card's For you opens the ticket. Only a card over 1,128 bytes is cut.

## Rulings (coordinator, this batch)

- **Item 3: done, as an additive field.** `lean_on` holds the decision key, and is absent for the ticket's approval. It is set where `owed_by_me` is set, the API files are regenerated, and a test is red without the field. review.test.ts's lean case now expects the ruled behaviour.
- **F7: considered and dropped.**
  - Events never reach Needs me for a child ticket or an item. Needs me's feed is `addressed_to=me`. A child's `ticket.created` carries only its assignees and mentions, and item events carry no audience.
  - The arc row also reads again on every mount.
- **Accepted as recorded:**
  - Item 1: held news stays behind the button until it is shown or more arrives, as on Needs me and Decide.
  - Item 2's wording.
  - Item 5's segments and wording.
- **Item 5 at 1280: ruling (a).** A kind with its own audience leads the line, and the role groups collapse to a count. Review 40a applied it at 5a680c49 (see Pictures).

## Checks

| Check | Result |
|---|---|
| `go test -count=1` on internal/needs, ticket, api, wait and decision, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | all ok: needs 120.8 s, ticket 350.1 s, api 5.8 s, wait 45.9 s, decision 189.6 s (`go-item3.log`) |
| `scripts/check-api-drift.sh` | no drift; 186 operations |
| Guard `owed_lean_on` off (guardtest build, SQLite, by hand) | `TestShareWeighInCard` red: "lean on ", want "lean on PA-D1" (`guard-owed-lean-on.log`) |
| `npm run build`; `go build` | ok; `baton version` gives commit 46660208; web/dist/.keep kept |
| Vitest, whole, `--maxWorkers=2` | 194 files, 1,743 tests passed (`vitest-whole.log`) |
| Typecheck, tsconfig.json and tsconfig.node.json | clean (`typecheck.log`) |
| e2e green on the built binary: desktop and phone, SQLite, one worker. Specs: p01, 28, 74, 109, 07, 124, 151, 154, 214, 150, 155, 32, 213, p21, 204, 212, 198, 49 and 161 | 122 passed in 6.6 min (`green-e2e.log`) |
| 198's "one view" | 15 requests besides pictures on desktop and on phone, at the limit of 15 |

### Red runs

- **e2e on the installed build (94e0790a), with the UI served by it** (`red-e2e.log`): 7 failed at the new assertions, 9 passed.
  - 212:48, desktop and phone: the line had no "scope: lead and designer decide".
  - 213:82, desktop and phone: the line was the answer line.
  - 214:114, desktop and phone: the head was "Added after the plan".
  - p01:58, desktop: no "1 new entry" a second after the AskedBar.
  - p01 on phone passes on both builds. At 390 the AskedBar does not move the timeline from under the pointer, so the answer is held on both.
- **Vitest:**
  - `red-arcpage-vitest.log`: F3 and F4, 2 failed.
  - `red-items2-5-vitest.log`: item 2 with its line forced to `TAB_WHY[tab]`, and item 5 with the old line, 2 failed.
  - `red-item3-vitest.log`: Expected "/d/PA-D3", Received "/t/PA-9".
- **Go:**
  - `red-item3-go.log`: `TestShareWeighInCard` before the server change, card and row "lean on ".
  - `red-item3-fit.log`: the size tests before the cut. The lean card keeps 21 title characters and the lean row 28.

### Tests added or changed

| Test | Grade | Red |
|---|---|---|
| `TestShareWeighInCard` (internal/decision): ines asked to weigh in has her card and row marked `lean on <key>`; lead has `decide`, with no `lean_on` | keep | red-item3-go.log; the guard |
| `TestCardTitleAtWriteLimits` and `TestReadyRowAtWriteLimits`, lean case: the field is measured at 40 bytes, cut whole, and the title kept | keep | red-item3-fit.log |
| review.test.ts, For you on a lean opens `lean_on`'s decision whatever the first wait, and the ticket without it | keep (replaces the wait-based case) | red-item3-vitest.log |
| `boardOwed` (internal/wait) appends " on <lean_on>", so `TestApprovalShare` pins no `lean_on` on an approval lean | keep | none: the field is absent either way |
| p01:55-58, 213:79-82, 212:47-48, 214:114 and lane 1's Vitest | keep | red-e2e.log and the Vitest logs above |

## Pictures

Each pair puts Today (77850c81) beside Built (46660208, and 5a680c49 for item 5's pair), in Graphite dark at 1280 and 390. The change is in a bright box with a plain label.

- **Item 1, lead's ticket, a second after the AskedBar** (`pair-item1-1280`, `pair-item1-390`):
  - At 1280, Today shows the answer under the pointer, and Built keeps it behind "1 new entry: show".
  - At 390 both builds hold the answer, as p01 on phone shows.
- **Item 5, lead's Config, Decisions card closed** (`pair-item5-1280`, `pair-item5-390`). Scope's Goes to is lead and role:designer, and its Weighs in is sam.
  - At 46660208 the line overflowed by 235 px at 1280, and the ellipsis cut it at "scope: lead and designer dec…". The seeded line already fills the card's width.
  - Built (5a680c49, review 40a, by ruling (a)) reads "6 kinds · scope: lead and designer decide; sam weighs in · 3 more by role · others may answer". It overflows by 0 px at 1280 and at 390 (the harness's own measure). "3 more kinds by role" overflowed by 14 px, so the count drops "kinds".
  - The pairs were retaken with that build (the web served from web/dist in front of the installed server).
  - e2e 212 checks at 1280 that the line fits, and configCards.test.ts pins the line. That test was red at 9c39f244.
- **Item 2, ines's Decide tab, asked only her view** (`pair-item2-1280`, `pair-item2-390`). Today says "Decisions waiting for your answer…". Built says "Decisions that ask your view. Lean toward an option and say why in a line; whoever it asks decides."

## Self-attack, settled

- **213's world for ines** holds no answer row, so her line is the lean-only one. 213 is green on the built binary.
- **F3's moment of "Dropped."** 154 and 214 are green on the built binary.
- **Item 1 when the layout switches.** Crossing the one-column breakpoint draws the stream anew, and it asks again with the pointer off the list. That is R175's rule, not a leak. Over 3 s, a resize at the same width and a scroll keep the hold.

## Install

Installed with hotfix-batches 40a and 40b (candidate-40) as 620730b6 at 2026-11-14 21:20. The full check passed at 34edacfa, in candidate-40 runs 1 to 5: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,216 cases), 1,295 browser tests on SQLite and 1,295 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked `lean_on` on a card and a ticket row, a read's answer that is never stored (34edacfa). Two failures were not the candidate's: the fuzz step lost its corpus to a cache trim during the run and passed when run again, and one guard case (the redaction plan's occurrence needs, on PostgreSQL) timed out under load and failed as expected when run alone.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
