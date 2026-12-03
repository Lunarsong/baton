# Hotfix batch 34a: a note never shows a cut excerpt as whole

BAT-175. Product-wide: it works the same on any operator's server.

## Premise (at 37b51179)

- **The report.** A link to a long note (`#entry-<id>`) showed the note clipped. The stored body was whole: 1,095 characters, an @mention, four paragraphs, three of them with a bold lead-in.
- **The row.** `internal/entry/fit.go:67` (`excerptOf`) gives a row the body's start on one line (`oneLine`, `fit.go:61`, joins on spaces), and `makeRow` cuts it to the row's budget (`RowBudget`, 360 bytes) and says `truncated`. The reported note's excerpt is 170 characters.
- **The card.** `web/src/pages/ticket/Stream.tsx` (`EntryCard`) reads a truncated entry whole and showed `r.excerpt + '…'` until the read arrived. A read that failed was dropped (`.then(setWhole, () => {})`): the excerpt stayed, on one line, with nothing to say the rest was missing, and the link's ask to open it whole (`openWhenCut`, R270) never fired, since an excerpt that short is never cut.
- **The other path is by design.** A long body is clamped to eight lines with Show all; a linked entry opens whole once its height cuts it.
- The same code is in the build the report came from; between that build and 37b51179 only `web/src/api/client.ts` changed among these files (the quiet retry of a busy read, R394).

### The reproduction

Playwright, lead, 1280 by 800, Graphite dark, a ticket with the reported note (the mention pointed at the test's lead) and two short notes after it; the note opened by its link and plainly. The whole read was answered by the server, or routed to answer 503 busy every time, or 429.

| Read | b7e03b4f (the report's build) | 37b51179 |
|---|---|---|
| answers, by the link | opened whole: 4 paragraphs, 3 bold, Show less, 300 px | the same |
| answers, plainly | clamped: Show all, 176 px | the same |
| 503 busy, by the link or plainly | 1 read; one line of 170 characters ending "…", no Show all, 44 px | 4 reads (3 quiet retries), then the same line |
| 429, by the link or plainly | 1 read; the same line | 1 read; the same line |

The owner most likely saw a failed whole read: when the read answers, the link opens the note whole, so the clipped note is the one-line excerpt left by a failed read. The reporting server runs a build without the quiet retry, so one busy answer on a loaded host leaves the excerpt for good. A 429 is less likely: a session may make 600 requests a minute, and the card reads at most three entries at a time.

## The change

- **A rate refusal is waited out once.** The card reads an entry whole through `readEntryWhole`: `call()` already sends a busy read again quietly (R394); a read refused 429 is sent once more after its `retry_after`, held between 250 ms and 2.5 s (`busyDelays`).
- **A failed read is never hidden.** When the read still fails and the card holds no whole entry, and the row is cut (or is a hand-off or a decision, whose fields come from the read), the card keeps the excerpt with its "…" and says, under it, "The rest of this note couldn’t be read." (the entry's type, in lower case; a hand-off, which shows nothing without its read, says "This hand-off couldn’t be read.") with Retry. Retry reads it again, busy while it reads, and the line stays until a read answers; then the card shows the entry whole, the line goes, and a keyboard's focus moves from Retry to the card. A finding, evidence or a status read only for the evidence it cites, and an answer read for its paragraphs, show no line: their text is whole.
- **A link opens the entry whole.** Unchanged (R270): once Retry reads it, the linked card is cut and opens whole.
- **The row's excerpt stays one line.** Keeping its paragraphs would change the row for every reader of it: 26 places in the web app (collapsed lines, the peek, the composer, the redaction dialog and others) and the redaction plan in Go read it as one line. The card shows it as now.

## Pictures

In the lane's evidence folder (`shots/`), not committed:

- Before, the reported note (by its link), on both builds: `b7e03b4f-ok-link.png` (whole), `b7e03b4f-503-link.png` and `head-503-link.png` (the one-line excerpt), and the plain and 429 variants.
- After, the test's note: `after/desktop/graphite-dark/01-lead-note-read-failed.png` (the excerpt, "The rest of this note couldn’t be read." and Retry), `02-lead-note-whole-after-retry.png` (opened whole), and the same pair under `after/phone/graphite-dark/`.

## Commits

| Commit | What |
|---|---|
| 1eb36972 | The card's whole read: a 429 sent once more; a failed read keeps the excerpt as an excerpt with "The rest of this note couldn’t be read." and Retry. `EntryCard.test.tsx`, e2e 207 |
| 8619a1f2 | While Retry reads, the line stays and Retry is busy |

## Checks

| Check | Result | Red run |
|---|---|---|
| `EntryCard.test.tsx` (Vitest) | 5 pass | red on the card as it was at 37b51179 (exported for the test): 3 failed, the 429 sent once more (1 read, not 2), the failure line, and the 429 waited only once. The whole read answering and a finding read for its evidence show no line before and after. Red on 1eb36972's card: 1 failed, the line gone while Retry reads |
| Vitest, all (`--maxWorkers=2`) | 174 files, 1,605 tests pass, at 1eb36972 and at 8619a1f2 | |
| `npm run typecheck` | passes, at 1eb36972 and at 8619a1f2 | |
| `npm run build`, and a binary with the UI | built at 1eb36972 and at 8619a1f2; check-bundle passes | |
| e2e 207, desktop and phone (`--workers=1`) | 8 pass (the screens test with `BATON_SCREENS`), at 1eb36972 and at 8619a1f2 | red on a binary of 37b51179: 4 failed (the busy read's line and Retry, and the 429 sent once more, on each project); the link opening the note whole passed before too |
| e2e 26, 28, 114, 122, 134, 135, 206, p07, p36, desktop and phone (`--workers=1`) | 73 pass, 13 skipped (tagged for the other project or for WebKit), at 1eb36972 | |

Go was not run: the row's excerpt did not change.

## Tests

- `web/src/pages/ticket/EntryCard.test.tsx`: keep. Its two guards (the entry whole when the read answers; no line for a finding's whole text) stay as the bounds of the rule.
- `web/e2e/207-entry-read-fails.spec.ts`: keep. The link test confirms R270 on a long note; the busy and 429 tests are the change's red runs; the screens test makes the pictures.

## Review (round 1)

**Direction fit.** The change does what BAT-175 and the brief ask: a failed whole read is no longer hidden; the card keeps the excerpt with its "…", says the rest couldn’t be read, and offers Retry; a 429 is waited out once; a link still opens a long note whole (R270). The excerpt stays one line, the brief's "otherwise as now", for the reason given above (the row is read as one line in 26 places and by the redaction plan).

**The lane's results, reconciled, not rerun.** Card Vitest 5 pass; its red, 3 failed and 2 passed on 37b51179's card, is in the lane's `vitest-red2` log (an earlier `vitest-red` log, 4 failed, ran an older text of the test). Full Vitest 174 files, 1,605 tests. e2e 207: 8 passed after the fix; 8 declared on 37b51179's binary = 4 failed + 2 passed + 2 skipped (the screens test, without `BATON_SCREENS`). Stream specs 86 declared = 73 passed + 13 skipped. The red on 1eb36972's card (1 failed) has no kept log: relayed.

### Findings

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | should | When Retry's read answers, the line and its Retry go, and a keyboard's focus fell to the page (WCAG 2.4.3; Button keeps focus while busy for this reason). Red on 991b03e9's card: the active element was `body`, not the card | Applied at a6a92c2a: focus moves to the card, without a scroll |
| 2 | should | The board peek's More swallowed a failed read (`TicketPeek.tsx`, `PeekText`, `() => {}`): under Less, the excerpt and its "…" stood for the whole | For a fold lane: a patch in the review's scratch folder (`peek.patch`) gives the peek the same line and Retry, kept while Retry reads, with a test (red with the failure swallowed, green with the line; typecheck passes). Not applied: 19 lines in the component, over the ten-line bar |
| 3 | nit | A hand-off's card shows nothing without its read, so "The rest of this hand-off" had no start above it | Applied at a6a92c2a: "This hand-off couldn’t be read." Red: the new hand-off test |
| 4 | nit | The two 429 tests waited 400 ms of real time for a 250 or 300 ms timer: a loaded host can run the timer late | Applied at 97163f92: a fake clock, one millisecond before the wait (one read) and at it (two) |
| 5 | nit | The known limit: a card holding an older version whole whose re-read fails keeps the older read, with no line. Accepted: every version bump (`decision.go:164-170`, `setstate.go:321`, `closewith.go:61`, `append.go:518`, `556`) changes state, resolution, reason, superseded_by or the closed fields, never the body or `fields`, so the body shown is the current one. A decision drawn from the older read may lag its state until a reload; its badge reads the row | Finding only. Follow-up, from before this batch: a redaction rewrites an entry's body (`redact/apply.go:435`) with no version bump, so a card already holding the whole keeps the text from before the redaction until a reload |
| 6 | nit | The line is not announced when it appears, and a Retry that fails again says nothing new to a screen reader (only `aria-busy` goes off). The line is text inside the card, which is labelled by its type and author; announcing each failed card on load would be noise | Follow-up: a polite status after a Retry that fails |
| 7 | — | The other `() => {}` rejections (`Stream.tsx:183`, `RaiseDecision.tsx:150`, `Bell.tsx:102`, `ClockBanner.tsx`, `session.tsx`) show no cut excerpt as whole. `Stream.tsx:183` keeps a row's older state when its re-read fails | Follow-up only |

### Mutants

On the card's Vitest, `Stream.tsx` copied back and compared (`cmp`) after each:

| Mutant | Killed by |
|---|---|
| The failure swallowed again (`setFailed(false)` in the failed read's branch) | 3 tests: "keeps the excerpt as an excerpt …", "says a hand-off whose read fails …", "waits out a rate refusal only once …" |
| The line hidden while Retry reads (`&& !retrying`) | "keeps the excerpt as an excerpt …" |
| A 429 not waited (the wait removed) | "sends a read refused for the rate once more …", "waits out a rate refusal only once …" |

### Checks the review ran

| Check | Result |
|---|---|
| `EntryCard.test.tsx` | 6 pass; red on 991b03e9's card: 2 failed (the focus, the hand-off's words) |
| `npm run typecheck` | passes |

No build, binary or e2e run: the applied changes move focus and change a hand-off's words; e2e 207 drives a note, whose words did not change.

Tests added: the card's hand-off test, keep.

**Verdict:** install, with the two applied commits.

## Fold: the board's peek

The review's finding 2, applied from its tested patch: the board's peek (web/src/pages/board/TicketPeek.tsx, PeekText) swallowed a failed whole read, so under Less a cut excerpt and its "…" passed for the whole note; it now says the rest couldn't be read, with Retry, as the card does. Red: the peek test with the failure swallowed (1 failed); green: the peek and card tests, 8 passed; typecheck clean.

## Installed

Batches 32, 33 and 34 were checked together (candidate-33): run 1 at 37b51179 (race and the API suite on both engines, fuzzing, the guard check with no mismatch); runs 2 to 5 from API drift on, after test fixes (spec 84 read the review's old quotes; spec 69 and the slice 2d demo had an agent propose what R395 now refuses), with three PostgreSQL browser cases that failed under load passing alone; every demo on both engines, both soaks (1,000 rounds each) and the names check: rc 0.

Installed on the owner's server as 94446247 on 11 Nov at 17:55: no migration; the rehearsal on a copy kept events unchanged (14,254), audit ok and readyz; the install took a stopped backup, verified the audit and came up ready.
