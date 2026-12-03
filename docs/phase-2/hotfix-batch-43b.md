# Hotfix batch 43b: R410's web part, an arc's state says what it waits on and what changed since you looked (BAT-D99 C)

Product-wide, no setting; each person's marker is their own. The web half of R410, on hotfix-batch-43a's server half (merged at 3484a0f9): the hill says "Waiting on answers" or "Only building left" with its mark, and its words show why (a hover tip at a desk, a tap on a phone); beside the state, at most one hint: "N changed since you looked" (its tip lists the tickets and their states), else "Moved <time> ago", else Quiet. Opening the arc page is the person's look: it moves their marker, the head says the same count and each changed ticket in Plan and tickets carries a "changed" dot. Last change and Quiet count the arc's tickets too.

## Premise (at 002b310e, 43a at 516d7272)
- The words: Hill (`web/src/pages/Arcs.tsx:461-467` at 002b310e) said Uphill and Downhill; ArcTags, ArcStrip (`arcs/ArcPage.tsx:191`) and ArcGoing (`:267`) drew it; Every arc said "· uphill" (`Arcs.tsx:700`).
- Last change on the arc page (`ArcPage.tsx:223`, `:349`) and in Every arc (`Arcs.tsx:711`) read the arc's own `changed.at`; Quiet's day count read it too (`quietWords(a.changedAt)`, `quietWords(t.changed.at)`), while the rollup's `quiet` is set from the newest event on the arc or a direct child.
- 43a's contract, checked against its code: `last_at` is UTC milliseconds (`internal/api/focus.go`, ArcRollup, omitempty); `since_seen.keys` are plain keys ("PA-8"), newest change first, at most 20 (`internal/ticket/sinceseen.go`); since_seen counts the arc and its direct children whose `updated_seq` is past the marker. Every write of `updated_seq` names one ticket (`update.go:125`, `transition.go:428`, `remap.go:140`, `claimassign.go:46`, `entries.go:88,100`, `parent.go:125`, `summary.go:325`), so a child's change does not move the arc's own; 43a's `TestArcSinceSeen` "22 children filed" (no arc key among the newest) agrees. e2e 218 test 2's count of 2 (a child moved, an entry on another) fits that.
- since_seen is ticket.get's alone, never arcs.list's. The Arcs page already calls ticket.get once per arc (`arcs/data.ts` readArcs, six at a time), so the hint costs no further call.
- read_marker.set with scope ticket needs the workspace to be the key's prefix (`internal/needs/marker.go:149-160`).

## Verification standard
Each behaviour has a test red without it: three mutants (the words, the hint's order, the marker's POST) and the Quiet fix's case. Typecheck both configs, vitest whole, Playwright with BATON_E2E_BUILD=1 on SQLite (one worker, desktop and phone) over 218 and the arc specs, and 218 on PostgreSQL, desktop.

## Commits
| Commit | What |
| --- | --- |
| fc9dc345 | Design pages: the hill's words are Waiting on answers and Only building left |
| b5bd34b2 | The words, their reason by hover or a phone's tap (ui/Tip, a 44-pixel button on a phone, the row's title its link), Every arc's words under the state |
| 041ad2bf | The hint, the arc page's look (read_marker.set once per visit to the first read's read_seq), the changed dots, Last change counting the arc's tickets |
| 3484a0f9 | Merge hotfix-batch-43a (last_at, since_seen, read_seq, the read pin) |
| 6a516fad | The types from the API's (gen-api left schema.d.ts as 43a committed it); since_seen's keys are `string[] \| null` in the type, read as none |
| 93ad3d55 | Quiet counts its days from the rollup's last_at, on the Arcs page and the arc page |
| 9665ea71 | e2e 218: impl-1 writes a status entry (progress is no entry type) |

## Checks
All on the batch's tree behind the load gate (uptime at most 30: it read 7.5 to 18; no quiet window came).
- `scripts/gen-api.sh` after the merge: the tree stayed clean.
- Typecheck, `tsc -p tsconfig.json && tsc -p tsconfig.node.json`: clean, at 6a516fad and again at 93ad3d55.
- Vitest whole (`vitest run`, pipefail): 203 files, 1,817 tests passed.
- Mutants, each restored from `git show HEAD:<file>` and proven with cmp: (a) hillWords back to Uphill/Downhill: Hill.test 2 failed; (b) arcHint's two branches swapped: arcHint.test 1 failed ("says what changed since the viewer looked before when it last moved"); (c) useArcLook's POST dropped: ArcHint.test 1 failed ("sets the person's marker on the arc once ...").
- Playwright, SQLite, BATON_E2E_BUILD=1, one worker, desktop and phone, at 93ad3d55's code: 218, 150, 152, 154, 155, 163, 201 and 217: 66 passed, 2 failed (218 test 2 on both, below). After 9665ea71: 218, 4 of 4 passed. 154 and 201 are beyond the brief's list (the arc page and the row's who line).
- Playwright, PostgreSQL 17 (`scripts/with-postgres.sh`), desktop: 218, 2 of 2 passed.

## Red runs
- 218 test 2, both projects: `entry.append progress: wanted 201, got 400` (`type` must be note, status, ...). The test's setup, not the product: fixed at 9665ea71, then green.
- ArcHint.test's Quiet case before 93ad3d55: `expected ' Quiet 10 days' to be ' Quiet 2 days'` (the arc's own change, ten days back, against last_at's 50 hours); green after.

## Tests
| Test | Grade | Red run |
| --- | --- | --- |
| `pages/arcs/Hill.test.tsx` (6 cases) | keep | mutant (a): 2 failed |
| `lib/arcHint.test.ts` (7 cases) | keep | mutant (b): 1 failed |
| `pages/arcs/ArcHint.test.tsx` (6 cases) | keep | mutant (c): 1 failed; the Quiet case red before 93ad3d55 |
| e2e 218 test 1, the words, their tip and tap, Every arc's line | keep | none on Today's server (the words are new); 150's axe and row checks green with the row's div form |
| e2e 218 test 2, the hint, its list, the dots and the look | keep | setup red only (above); no run on Today's server |

The Quiet fix on the arc page (How it is going) is the same expression as the Arcs page's and has no case of its own: no unit test renders ArcGoing.

## Pictures
`hotfix-92-work/shots` (INDEX.md): Today (002b310e) | Built, lead's view, Graphite dark and light, 1280 and 390, on the design's world; the Arcs page, the hint's tip (hover, tap) and PA-5's arc page; Built's changes boxed with plain labels. Compared side by side with `design-work/arc-hill/shots/*-C*.png` and `v2/`: the words, the hint, its tip, the head's hint, Last change and the dots stand where the design put them, at both widths. Differences:
1. The tip lists the changes newest first, as since_seen orders the keys ("PA-9 ready · PA-8 waits on you · PA-6 done"); the design's listed them by key.
2. A Next row that changed within the day says "Changed just now". Option C's text puts the hint on Now and Next rows; its picture drew none in Next.
3. Every arc's words carry the hill's mark (R410: "each with its mark"); the design's picture drew the words alone.
4. Every arc's Last change counts the arc's tickets ("just now" for PA-5); the design left that column undrawn.
5. How it is going's Last change says "just now" without "· lead": who changed it is known for the arc's own change only, so it is named when that is the newest.
6. While the hint's tip is open the row's title is underlined (the stretched title link's hover); the design's tip pictures show none.
7. On a phone the words and the hint are 44-pixel tap buttons: the layout matches; the hint that wraps under the words sits 2 or 3 pixels lower, so the two targets touch without overlapping.

## Found
- `ArcSinceSeen.keys` is `string[] | null` in schema.d.ts though the server always sends a list (`Keys: []string{}`); the web reads null as none. A server follow-up could mark it non-null.
- The arcs list's Quiet day count and the arc page's both read the arc's own change before this batch (fixed at 93ad3d55).
- The worktree had no web/node_modules; `npm ci` installed them (ignored by git).

## Fold (review 43 round 1)
Written 2026-11-15 16:04 GMT. The review (candidate-work/review43/VERDICT.md) held the batch on one block (B1), two shoulds (S1, S2: S1 is the server's, in hotfix-batch-43a.md) and five nits. The coordinator's rulings, each its own commit:
- **B1, the look takes a read made during the visit (feeae63c).** The arc's ticket.get stays in the cache, trusted for TRUST_FEED, so a second visit inside the app was shown the read taken just after the first look and posted its read_seq again. `useShownSince` marks when the page began showing the arc; `useArcLook` takes only a read that arrived since, and while the read shown is older it waits for a newer one. The Ticket page passes the read's arrival time. A page that goes to another ticket and back takes a new look.
- **The fold's self-attack 1, one read on a revisit past TRUST_FEED (730bc486).** Past TRUST_FEED the page's own read fetches the arc again, and the look forced a second read on top of it (its `loading` was the render's, before that fetch began): five reads where four do. `useApi` exports `fetching(key)`; the look forces a read only when none is under way.
- **S2, "Changed <time> ago" (69e8b327).** The rollup's last_at counts any change on the arc or a child (a comment, an edit, a claim), so the hint says Changed, not Moved, as Last change and "N changed since you looked" do. The hint's test id is `arc-recent`.
- **N1, a case for the arc page's Quiet (4b2dee87).** `ArcQuiet.test.tsx` renders How it is going: Quiet counts its days from the rollup's last_at, not the arc's own change.
- **N2, Every arc's words are a button (a0549bf9, 66eac516).** A row with a hill links its title, stretched over the row, so its words are a Tip button that a tap, a key or a screen reader opens, as the Now and Next rows' are. 218 checks the button and that the words sit under the state by their mark: on a phone the button's 44-pixel target reaches above its line.
- **Tip is always a button (5edd2b8e).** With N2 no page drew hover-only words, so Tip's `tap` prop, its plain-words branch, Hill's `tap` and Hill.test's case for them are gone.
- **N4, the phone's targets no longer overlap (c23b2f68, 59b44021).** A hint that wraps under the words takes `Tip below`: its 44-pixel target reaches down, not up. The line it wraps onto sits lower on a phone: an Arcs row's tags 3 pixels (row-gap 9 px), the arc page's head 2 pixels (row-gap 10 px). The head was measured before its fix: the hill's target 268 to 312, the hint's from 310, 2 pixels over (fold2-218-probe.log). Each pair of targets now touches without overlapping (218's `apart()`, at both places).
- **N5** is the server's (hotfix-batch-43a.md).
- **Accepted, record only: N3.** The Arcs tip reads the arc's tickets (ticket.list parent=arc) each time it opens, and again on each Arcs feed event while open; while that read loads the tip lists bare keys, then widens as the states arrive.

Checks, at 59b44021 (uptime under 30 before each run: 4.6 to 14; no quiet window came):
- Typecheck, both configs: clean. Vitest whole (pipefail): 205 files, 1,820 tests passed (fold2-vitest.log).
- Playwright, SQLite, BATON_E2E_BUILD=1, one worker, desktop and phone: 218, 219, 150 (axe), 152, 155, 163 and 217: 50 passed (fold2-e2e-sqlite.log).
- Playwright, PostgreSQL 17 (`scripts/with-postgres.sh`), desktop: 218 and 219, 3 passed (fold2-e2e-pg.log).
- `scripts/check-api-drift.sh`: no drift, 187 operations (fold2-drift.log).

| Test | Grade | Red run |
| --- | --- | --- |
| `ArcLookVisit.test.tsx` "a second in-app visit counts what changed since the first visit…" | keep | fold-b1-red.log: the probe, 1 failed (the cached read's count and seq); mutants (the gate off; useShownSince never resets) red, restored (the first fold lane's runs, per its STATUS.md; no log kept) |
| `ArcLookVisit.test.tsx` "a page that goes to another ticket and back to the arc takes a new look" | keep | the useShownSince mutant, red (the first fold lane's runs, per its STATUS.md; no log kept) |
| `ArcLookVisit.test.tsx` "a visit after the cached read is no longer trusted reads the arc once…" | keep | fold2-revisit-red.log: 5 reads, not 4; green in fold2-revisit-green.log |
| e2e 219, a second look inside the app (new spec; the review suggested a third case in 218) | keep | fold-219-red.log, on the pre-fold server, desktop and phone: the second look posts the same seq, 22 |
| `arcHint.test.ts`, `ArcHint.test.tsx`, 218's four regexes: "Changed" | keep (changed) | the mutant (Moved back) red in both unit files (the first fold lane's runs, per its STATUS.md; no log kept) |
| `ArcQuiet.test.tsx` | keep | mutants (no last_at; the arc's own change: "Quiet 6 days") red (the first fold lane's runs, per its STATUS.md; no log kept) |
| e2e 218 test 1, Every arc's button, and its words under the state by their mark | keep (changed) | fold-218-red.log, on the pre-fold server: no Every arc button; fold2-n4-red.log, phone: the button's box 10 px above the chip's bottom |
| e2e 218 test 2, `apart()` on an Arcs row and on the arc page's head | keep | fold2-n4-red.log: `below` dropped, phone, the row (line 146); fold2-218-green.log: the head at row-gap 8 px (line 159); green 4 of 4 in fold2-218-head.log |
| `Hill.test.tsx` "draws plain words inside a link…" | delete | the mode is gone (5edd2b8e) |

Pictures: shot again from 59b44021 with the world above (sam's changes after lead's look keep the count at 3). The hint reads "Changed 2 h ago" (PA-10) and "Changed just now" (Next's PA-14); differences 2 and 7 above say so, as does shots/INDEX.md. Looked at: every 1280 pair, the phone tip pair, the tops of the phone Arcs pairs, and the phone arc page's head in both themes (Built's singles).

## Install

Installed with hotfix-batches 42a, 42b, 43 (R410), 44a (R411) and 45a (BAT-192), as candidate-43, as 89225ec8 at 2026-11-16 02:20. The full check passed at be415a68 (4664ca8f for the race tests, the API suite and fuzz, which the web-only 45a doesn't reach), in candidate-43 runs 1 to 3, paused three times for a peer's timing windows: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,244 cases, every one as expected), 1,351 browser tests on SQLite and 1,351 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. Nothing failed.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
