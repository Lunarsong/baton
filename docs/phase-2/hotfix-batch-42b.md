# Hotfix batch 42b: web follow-ups from reviews 40a, 40b and 41d

Product-wide. Eight follow-ups the reviews of batches 40a, 40b and 41d left open, and one the batch found: The changes and the focus history say a closed exception is listed, never running; the Config page names each field once and fits the Decisions line by width; the board's peek reads a claim again when it changes; the ticket stream asks again when news returns; a proposal's head waits for its arcs. Branch hotfix-batch-42b on 17415a8c, not pushed.

## Rulings
- **Item 1 (review 41d N10): one line, not none.** A done or dropped exception whose rank alone changes among its pause's exceptions (an open one listed before it leaves, or is added before it) is one row: "+ Dropped PA-17 · listed inside PA-30, from 2nd to 1st". The server counts that move as a change (`focus.Changes`, `internal/focus/change.go`, one line per arc whose place differs, the rank included) and `focus.changed` records it, and `Where` ranks a closed exception in Now by its order among its pause's exceptions while its ready tickets are still offered (41d's Fold 2), so the order means something. Dropping the item would leave Change focus's count one short of the server's. The two rows it had read the same, since "listed inside" names no rank.
- **A closed arc in Next keeps its two rows.** When only its rank in Next changes, it reads "- Dropped PA-17 · listed in Next 2 / + Dropped PA-17 · listed in Next 1": each row names its rank, as every rank move in The changes does ("- Next 2 PA-51 / + Next 1 PA-51"), so the pair already says what moved. Only an exception's pair said nothing, because an exception's place words have no rank. The test pins both.
- **Item 4 (review 40a F1): by width.** The card shows the longest of three lines its width holds whole: every kind with its own audience said whole; the first said whole and "N more with its/their own audience"; then counts only ("6 kinds · 1 with its own audience · 3 more by role · others may answer"). The whole line is the shortened line's title. The box's ellipsis stays for a width too narrow even for the counts. On a phone the line wraps, so it is always whole. Ruling (a) of review 40a (the role groups collapse to a count once a kind has its own audience) stands in every line. The fold adds middle lines between the whole and the counts (see Fold, S1).
- **The history's closed exceptions are judged by the arc's state now.** `focus.get`'s Focus versions read whether each arc a version lists as an exception is closed when the history is read (`refs`, once per read, after the versions), as the line already names its actor by today's handle and reads an approval's why against today's workflow, and as the web's change list places an arc by its category now. Versions already written read true too. An exception listed while open and closed later leaves the focus in a newer version ("PA-38 is done, so it no longer runs on while PA-30 is paused"); the older version's line then reads "PA-38 is listed inside PA-30", which is true of that version as well.
- **Item 8 note:** `useFocusHead` returns nothing until the proposal's arcs are read, so the Arcs page's proposal banner shows "a change to the focus" with no reason for that moment, then the head and the proposer's reason together. Kept as is: the reason waits with the head until the ticket reads land.

## Premise (at 17415a8c)
- Item 1: `changeItems` (`web/src/lib/focusDraft.ts`) gave a finished arc's rows the note "listed inside PA-30" for an exception and "listed in Next 2" elsewhere; an exception's rank was in neither row. Confirmed by review 41d's probe and this batch's red run.
- Item 2: `setExcept` replaced a pause's exceptions in the order the dialog handed them back (open first, then closed), so Keep these choices could reorder them.
- Item 3: the premise said at least seven Config fields were named twice. **Exactly three are**: the Capacity card's When an arc finishes (`cfg-arc-finished`), the Files card's template editors (`cfg-editors`) and the Decisions card's raise default (`cfg-raise-default`): each row's visible label named its select, which drew a hidden label of its own. Field type, who writes and the kinds' selects have one label each; the kinds' captions are aria-hidden; AdminConfig's JSON text area has one label. The red run fails on exactly those three cards.
- Item 4: the Decisions line was fitted by a count of its parts (ruling (a)); with handles of 40 characters, the most `^[a-z0-9][a-z0-9._-]{0,39}$` allows (`internal/workflow/authority.go`), one kind's own audience overflows the card at 1280 by 701 px.
- Items 5 to 8: as reviews 40a F3 and F5, 40b F5 and fold check 41d's self-attack 1 describe them (`Stream.tsx` hold reset only at 0; `CardView.tsx` lean chip title; `TicketPeek` and the board feed not reading a claim again; `useFocusHead` placing before the categories are read).
- Found: `internal/focus/history.go` said "X runs on while Y is paused" for any move into a pause's exceptions, and "but X runs on" for a new pause's, a closed arc's too.

## Verification standard
Each behavioural change has a test that is red without it and green with it; the e2e for item 4 is red on a server built at 17415a8c. Vitest whole (two workers), typecheck of both configs, `go test ./internal/focus` on SQLite and PostgreSQL, and Playwright on SQLite, one worker, desktop and phone, over the specs that touch Config, the focus, the board and peek, and the stream.

## Commits
| Commit | Item | What |
| --- | --- | --- |
| 4531091b | 6 (40a F5) | A lean chip on a card cut to its size says "You are asked your view on it: opens the ticket, where you lean". |
| 32160bbc | 5 (40a F3) | The stream's hold falls with the news count, so a rise back to it is asked again. |
| c8d8b53a | 8 (41d fold check) | A proposal's head is placed once its arcs' categories are read. |
| 9f81b034 | 7 (40b F5) | The peek's own change, and the board feed's claim events, read the ticket's claim again. |
| eb4f3c5f | 3 (41d N6) | `Select` takes `labelOutside`; the three rows' selects draw no label of their own. |
| 0e52116b | 2 (41d Fold 2 Found) | `setExcept` keeps the listed exceptions' order and adds new ones at the end. |
| 4ced2beb | 1 (41d N10) | A finished exception's rank-only move is one row that says it. |
| df359619 | Found | The focus history says a closed exception "is listed inside" its paused arc. |
| 82b709eb | 4 (40a F1) | `decisionsLines` and `FitLine`: the Decisions line fits its card by width. |
| 74801d12 | 4 (40a F1) | e2e 204 reads the Decisions line whole (its title when shortened) and checks it fits at 1280. |
| d933f874 | Found (review 42b) | A done or dropped arc in Now whose limits alone change is one row that says its limits. |
| f3058196 | test (review 42b, M3) | A closed exception listed inside another pause keeps its two rows, each naming its pause. |
| 0cea797a | test (review 42b, M1) | A fall in the news count brings no news: the one held stays held. |
| b8c27197 | 4 (review 42b) | `FitLine` fits again once the page's fonts land. |
| f2a38169 | text (review 42b) | `changeItems`' comment names its one-row items. |
| 3acd681a | Fold S1 | The Decisions line steps through the leading role groups and "N more roles", or "<kind> has its own audience", before counts only. |
| 5995c054 | Fold N2 | An arc whose read fails leaves the proposal's head unsaid: "a change to the focus", never "to Later". |
| 0785c0ac | Fold N3 | Test: a proposal that names no arc is headed with no arcs to wait on. |
| 2d248841 | Fold N4 | Test: `FitLine` fits again when its box narrows, and again when it widens. |
| 1ddcf35e | Fold N6 | The Now-limits row reads "listed in Now 5, limits now at least 1". |

## Tests
| Test | Grade | Red run |
| --- | --- | --- |
| `CardView.test.tsx`, its last case | keep | i6-red.log |
| `StreamHold.test.tsx` (new harness) | keep | i5-red.log (onShownNew called 0 times) |
| `needs/FocusHeadRead.test.tsx` | keep | i8-red.log ("PA-17 to Later") |
| `board/heard.test.ts`, `TicketPeek.test.tsx` last case | keep | i7-red.log; mutant i7-mutant.log killed |
| `ConfigCards.test.tsx` "every Config field is named once" | keep | i3-red.log (3 failed: capacity, decisions, files) on Today's source; mutant i3-mutant.log killed |
| `focusDraft.test.ts` "keeps a pause's exceptions in their order" | keep | i2-red.log; mutant i2-mutant.log killed |
| `focusDraft.test.ts` "says a done or dropped exception's rank move in one line" | keep | i1-red.log (the two identical rows); mutant i1-mutant.log (an open exception collapsed too) killed |
| `configCards.test.ts` decisionsLines expectations | keep (merged into "says each card in one line") | new function; the e2e is the behavioural red |
| `ui/FitLine.test.tsx` (4 cases) | keep | new component; mutant i4-mutant.log (never steps) 3 failed |
| e2e 212 "the Decisions line fits its card at 1280 with handles of 40 characters" | keep | red212-today.log: overflow 701 px at 1280 |
| e2e 204 "an admin edits Decisions…": the line's whole text and its fit at 1280 | keep (changed) | e2e-204-today.log: 103 px over on Today |
| `TestChangeLine`'s closed cases | keep (merged) | fh-red.log (closed-ness ignored) |
| `TestHistoryListsClosedExceptions` (both engines) | keep | fh-red.log |

The logs are kept with the batch's work notes. i3-red.log was rerun by the second lane on Today's source (17415a8c) with the committed test, after an unrelated log took its name.

## Checks
All on the batch's tree, behind the load gate (load at most 30, no quiet window).
- Typecheck: `tsc -p tsconfig.json` and `tsc -p tsconfig.node.json`, both clean (the second again after the 204 change).
- Vitest whole, two workers: 200 files, 1,790 tests passed.
- Go, `internal/focus`: SQLite whole ok; under PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) the four history tests ran on both engines with no skip, and the package whole ok.
- Playwright on SQLite, one worker, desktop and phone, server and web built from 82b709eb (the head's code; later commits are an e2e and this record), over 38 specs: Config (12 14 143 173 174 19 203 204 212 24 217 41 46 68 77 98 84), the focus (150 151 152), the board and peek (05 116 121 161 170 197 202 36 49 55 57 p25 p26 p29 p34 p36) and the stream (28 74): 271 passed, 41 skipped by the specs' own conditions (20 desktop, 21 phone), 1 failed: 204's "an admin edits Decisions…" on desktop. It asserted "reviewer: process" in the Decisions line's text, which Today's line held past its ellipsis and the width fit now leaves to the title. The assertion now reads the whole line (the title when shortened, else the text) and checks the line fits at 1280: 204 then passed whole, 14 of 14, desktop and phone; on Today's server the new fit check is red (103 px over).
- e2e 212 on Today's server (17415a8c): the new test is red, 701 px over at 1280; on the batch's head 212 passed, 4 of 4, desktop and phone.

## Pictures
Today (17415a8c) | Built (the batch's head), lead's view, Graphite dark, each change outlined with a plain label:
- The Decisions line at 1280 (retaken by the fold): Today cut at the card's edge; Built "6 kinds · scope has its own audience · 3 more by role · others may answer", whole, the whole line as its title. At 390 both wrap the whole line.
- The Capacity card's When an arc finishes row at 1280 and 390, one of item 3's three rows (the other two, Files' template editors and Decisions' raise default, are pinned by the test's failing cards, not pictured): the same on screen; the accessibility snapshot names the select "When an arc finishes When an arc finishes" on Today and "When an arc finishes" on Built.

## Found
- With no kind of its own audience, the Decisions line stepped from every role group straight to counts ("N kinds · N by role · …"), as 204's world does at 1280 once reviewer joins process. Fixed in the fold (S1, 3acd681a): a middle line keeps the leading role groups and says "N more roles".
- A closed arc in Now whose limits alone change read "- Dropped PA-17 · listed in Now 2 / + Dropped PA-17 · listed in Now 2": `changeItems` gave a finished arc the listed note in place of its limits. Fixed at d933f874 (review 42b) and VERIFIED: red a1-red.log (the two identical rows), green a1-green.log; the fold reworded it (N6, 1ddcf35e).

## Fold (review 42b round 1)
Written 2026-11-15 08:28 GMT. The review passed the batch with five applied commits, one should (S1) and seven nits. The coordinator's rulings, each its own commit:
- **S1, the Decisions line (3acd681a).** `decisionsLines` has middle lines between the whole and the counts. With no kind on its own, the leading role groups and how many roles more, one group fewer each step: in 204's world, "… · coordinator: process · 1 more role · …", then "6 kinds · owner: reversal, product-direction · 2 more roles · only the one asked answers", then "6 kinds · 3 by role · …"; e2e 204 checks that a middle line shows at 1280. With one kind on its own, that kind named: "6 kinds · scope has its own audience · 3 more by role · others may answer" (212's world). Each line is shorter than the one before; a step as long or longer is left out, so `FitLine`, which shows the first line its box holds whole, shows the longest that fits. "N more roles" counts role groups; the counts line's "N by role" counts kinds.
- **N2 (5995c054).** One arc's read failing fails the proposal head's arc reads, so the head stays unsaid and its callers say "a change to the focus", as before the reads land; an arc with no category read was placed "to Later" though dropped.
- **N3 (0785c0ac).** A test: a proposal that names no arc is headed once it and the focus are read ("Arcs in Now: at most 4"). It kills the review's M2 (the gate without `keys.length > 0 &&`), which leaves the head unsaid.
- **N4 (2d248841).** A test: `FitLine` fits again when its box narrows, and again when it widens (a ResizeObserver the test fires).
- **N6 (1ddcf35e).** The Now-limits row names only the limits set now: "+ Dropped PA-17 · listed in Now 5, limits now at least 1"; "… limits now at least 2 and at most 3"; "… no limits now". One string, as before.
- **Accepted, record only:** N1 (the history reads closedness when it is read, so a version that listed an arc open, closed and reopened since, reads "runs on" for that old version), N5 (a closed arc in Now whose rank and limits both change shows no limits), N7 (the whole Decisions line lives only in a title on a span that takes no focus; a screen reader gets the shortened line, which is true).

| Test | Grade | Red run |
| --- | --- | --- |
| `configCards.test.ts` decisionsLines: the one own kind named, 204's world's middle lines, the world's, and a step left out when not shorter | keep (merged into "says each card in one line") | s1-red.log (the seeded world has no named step); mutant s1-mutant.log (no role-group steps) killed; restored, cmp |
| e2e 212 "the Decisions line fits its card at 1280…": "scope has its own audience" | keep (changed) | red-prefold.log, on a server built at f2a38169: the counts line |
| e2e 204 "an admin edits Decisions…": a middle line at 1280 | keep (changed) | red-prefold.log: "6 kinds · 3 by role · only the one asked answers" |
| `FocusHeadRead.test.tsx` "stays unsaid while an arc's read fails" | keep | n2-red.log and n2-red-alone.log: "PA-17 to Later" |
| `FocusHeadRead.test.tsx` "a proposal that names no arc" | keep | n3-m2.log: M2 leaves it "none"; restored, cmp |
| `FitLine.test.tsx` "fits again when its box narrows, and again when it widens" | keep | n4-mutA.log (no restart on resize: red on the narrow step), n4-mutB.log (a re-render with no restart: red on the wide step); restored, cmp |
| `focusDraft.test.ts` the Now-limits row, three wordings | keep (merged) | n6-red.log: the old "from no minimum, no cap to at least 1, no cap" |
| `configCards.test.ts` decisionsLines: each line shorter than the one before, not only the first; with one kind "x" and a 40-character Goes to, the counts line "1 with its own audience", one longer than "x has its own audience", is left out (the fold check's, 1ee2727d) | keep (merged into "says each card in one line") | review42/b fc-mutant-red.log: the filter measured against the first line, not the one before, keeps it (1 failed); restored, cmp (fc-restore.txt) |

The test file `FocusHeadRead.test.tsx` now clears the read cache after each case, so no case reads another's arcs.

Checks, on the fold's tree (1ddcf35e), behind the load gate (load at most 30, no quiet window):
- Typecheck: `tsc -p tsconfig.json` and `tsc -p tsconfig.node.json`, both clean (exit file 0).
- Vitest whole, two workers: 200 files, 1,794 tests passed.
- Playwright on SQLite, one worker, desktop and phone, a server built from 1ddcf35e: 204, 212, the focus and its proposals (150, 151, 152) and the specs that read the proposal's head (157, 159): 70 passed.
- Pictures: the decisions pairs at 1280 and 390 were retaken on Built; Today's (17415a8c) are the lane's.

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
