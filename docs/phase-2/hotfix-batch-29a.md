# Hotfix batch 29, the web's request bursts

BAT-154. Product-wide (R147): any person who reads and approves picture-heavy tickets on the web reaches their credential's request limit (internal/ratelimit: a GCRA bucket per credential, 600 requests a minute, every request costing one). The limit and its rules are unchanged here; the web sends fewer requests.

## Premise

Checked on the base, 3ebe0006.

- The gallery reads each attachment's details with its own attachment.get (web/src/pages/ticket/Gallery.tsx:157-167), for the metadata chips and what an archive's lint read, which attachment.list's rows leave out (internal/api/attachment.go:330-360; internal/attach/files.go:294). The effect that reads them depends on `whole`, the details already read, so each answer runs it again and reads again every id still in flight: 78 attachment.get for 18 pictures.
- The gallery counts each kind's tiles with 8 attachment.list reads (4 kinds, live and redacted, Gallery.tsx:131-150) besides its own 2, on each view and on each attachment event.
- The activity's chip counts are 5 entry.list reads (web/src/pages/ticket/counts.ts:19-36), read again whenever the ticket's sequence moves: on every event the page hears, and on the page's own reloads.
- Nothing is cached past a component's life: each ticket view reads all of the above again. Content and thumbnails are already kept by the browser: their addresses carry the hash (v), and the server answers them `private, max-age=31536000, immutable` while v names the current content (internal/api/attachment.go:448-460), else `private, no-cache` with an ETag.
- Which install made it worse: neither. Between b7e03b4f and 3ebe0006 no commit touches the gallery, the counts, the read cache, the review step or internal/ratelimit (`git log b7e03b4f..3ebe0006 -- <those paths>` names only two unrelated changes to the ticket page's head). The reads are as old as the gallery and the counts; what was new was the workload, sixteen picture-heavy approvals in a row.

### The counts, before

Playwright test 198 (web/e2e/198-request-bursts.spec.ts) counts what a page sends Baton by operation, through the browser's network events, leaving out what the browser serves from its own cache (web/e2e/support/requests.ts). Its world: five tickets awaiting approval, each with an agent's note of nine pictures; two of them also with a decision about the ticket whose three options carry three pictures each.

On 3ebe0006, desktop:

| What | Requests | By operation |
| --- | --- | --- |
| One view of a ticket, the app open | 128 | attachment.get 78, attachment.thumbnail 18, attachment.list 10, entry.list 7, decision.list 3, event.read 3, one each of config.get, entry.get, item.list, member.list, needs.get, notification.list, snapshot.get, template.list, ticket.get |
| One live event (an agent's note) | 10 | entry.list 7, event.read 1, needs.get 1, ticket.get 1 |
| Opening, approving and leaving five in a row | 573 | attachment.get 285, entry.list 70, attachment.list 50, attachment.thumbnail 45, needs.get 24, event.read 20, ticket.get 19, decision.list 11, notification.list 7, config.get 6, member.list 6, entry.get 5, item.list 5, snapshot.get 5, template.list 5, ticket.transition 5, event.list 2, auth.session 1, event.stream 1, workspace.list 1 |

At 573 requests for five tickets, sixteen tickets in a row pass 600 within the minute.

### Plan

1. attachment.list's rows carry what a tile shows (the first metadata pairs and their count, what an archive's lint read), within the row's budget; the gallery reads its rows once per view and never one attachment.get per picture.
2. The gallery's counts come from the rows it read when one page holds them all; its reads, and the entry counts, go through the shared read cache, so identical reads in flight are one and a live event invalidates each read once.
3. The entry counts are read again only on events that change entries.

### Verification standard

Test 198 is red on the base (attachment.get read one by one; m-base2's run) and green after, with budgets set from the measured counts. Vitest for each changed module; Go tests on both engines for attachment.list.

## The changes

### attachment.list carries what a tile shows (server, 966e149a)

attachment.list takes `meta`: each live row then also carries its `meta` and `linted_inside` as attachment.get's view carries them, its values cut by the same rule to fit 2 KB (internal/attach/files.go, `withMeta`). A row read without `meta` is as before, at most 360 bytes, so an agent's list reads cost what they did; a redacted or withdrawn row never carries them. The page still stops at 8 KB, keeping at least one row.

### The gallery reads once (web, 966e149a)

The gallery reads the ticket's attachments once, `state=all` with `meta`, up to three pages (web/src/pages/ticket/Gallery.tsx, `readGallery`), through the read cache under `attachment.list:<ticket>:gallery`. Each tile, its metadata chips and each kind's count come from those rows; Show more shows the next twenty it holds and reads on only past them. Only a ticket whose attachments pass three pages reads each kind's totals, once per read. No attachment.get is sent for a tile.

### One invalidation per event batch (web, 966e149a and 539f897b)

The activity's chip counts are one read in the read cache (`entry.list:<ticket>:counts`, web/src/pages/ticket/counts.ts), so its five totals are one entry in flight however many components ask, shown from the cache when the ticket opens again and read behind it. The ticket page invalidates the gallery's read once for a batch of events that holds an attachment or redaction event, and the counts once for a batch that holds an entry or redaction event (web/src/pages/Ticket.tsx), where before the counts were read again on every event the page heard.

### A write counts against the writes only (server, 6c696834; R374)

The limiter counts a write against its credential's and its actor's writes a minute only, never their requests (internal/ratelimit/ratelimit.go, `Allow`), so a person's reads, however many, never refuse their approval. A read counts against the requests as before, and writes keep their own limit (`--write-rate`, 120 a minute by default); the defaults stay 600 requests and 120 writes a minute. Guard `rate_write_bucket` switches it off; the API reference's A13 table says it (docs/phase-1/api-reference.md). A configuration built by hand with requests limited and writes not (zero) now limits a write by nothing; the server's flags take 1 to 1,000,000 for both.

### Test 198's budgets (05ac9325)

Test 198 counts the requests besides the thumbnails' and the contents' loads, which the browser keeps once read, and holds them to 25 for one view, 12 for one live event and 190 for five in a row, from the counts below; attachment.get stays 0.

## The counts, after

The binary built from 6c696834, test 198 on each project:

| What | Desktop | Phone | Besides pictures, both | By operation, desktop |
| --- | --- | --- | --- | --- |
| One view of a ticket, the app open | 40 | 42 | 22 | attachment.thumbnail 18 (phone 20), entry.list 7, event.read 3, decision.list 2, one each of attachment.list, config.get, entry.get, item.list, member.list, needs.get, notification.list, snapshot.get, template.list, ticket.get |
| One live event (an agent's note) | 10 | 10 | 10 | entry.list 7, event.read 1, needs.get 1, ticket.get 1 |
| Opening, approving and leaving five in a row | 217 | 225 | 172 | attachment.thumbnail 45 (phone 53), entry.list 45, needs.get 24, event.read 20, ticket.get 19, decision.list 10, notification.list 7, config.get 6, member.list 6, attachment.list 5, entry.get 5, item.list 5, snapshot.get 5, template.list 5, ticket.transition 5, event.list 2, auth.session 1, event.stream 1, workspace.list 1 |

Before, on desktop: 128, 10 and 573 (110, 10 and 528 besides pictures). attachment.get went from 78 a view and 285 for five to none, attachment.list from 10 a view to 1.

### What the counts still hold

The goal, one view a handful and five in a row well under 100 besides pictures, is not reached: 22 and 172. Each ticket opened with Next costs about 33 requests besides pictures. The largest parts:
- entry.list, 9 a ticket and 7 a live event: five of them are the activity's counts, one total per chip and the questions answered (the snapshot's activity counts hold only all and current).
- The read cache reads again behind every mount (web/src/api/useApi.ts, `useApi`), so what rarely changes, config.get, member.list, template.list, notification.list and snapshot.get, is read once for each ticket opened: 5 a ticket.
- An approval's write invalidates the ticket and Needs me, and its live event invalidates them again: needs.get and ticket.get, 4 each a ticket.

Each is a change past this batch's: the counts in one read on the server, a time the read cache trusts what it holds, and a write's invalidation standing for its own event.

## Checks

| Check | Result | Red run |
| --- | --- | --- |
| Typecheck | Passed | |
| Vitest, web/src/pages/ticket/Gallery.test.tsx | 1 passed | 59ba1558's Gallery.tsx: 1 failed |
| Vitest, all (--maxWorkers=2) | 160 files, 1,436 tests passed | |
| Go, both engines: internal/ratelimit, internal/attach, internal/api, internal/config | Passed | TestListRowsCarryMeta on 59ba1558's files.go: "shot.png's row carries map[] and ""; attachment.get map[revision:9c41e7a screen:checkout]". TestWriteNotStarvedByReads on 59ba1558's ratelimit.go: "write 1 of 120, after the reads used up the credential's requests, refused, waiting 100 ms"; TestCredentialLimit: "484 reads passed after the 121 writes, want 600" |
| Guard check, internal/ratelimit | 8 cases as expected | `rate_write_bucket` off fails TestWriteNotStarvedByReads and TestCredentialLimit |
| npm run build and the binary | Built | |
| Playwright --workers=1, desktop: 47, 77 to 81, 110 to 112, 122, 198 | 26 passed, 2 skipped | 198 on the base: attachment.get 78 a view |
| Playwright --workers=1, phone: the same | 14 passed, 2 skipped | |

## R375: the web reads each thing once

The coordinator's R375 rules on what the counts above still held. Each ruling's change is measured by test 198 on desktop, on a binary built from its commit, against the binary built from 6c696834 (the before); test 198 now also holds each operation R375 names, so that run is its red run.

### Premise

- The activity's counts were five entry.list reads (web/src/pages/ticket/counts.ts at c83475cc), read again on each batch of entry events. The ticket page already reads ticket.get with `view=current` (web/src/api/queries.ts, `readTicket`) and reads it again once for each batch of its live events (web/src/pages/Ticket.tsx, `onEvents`); its current view's activity counted only all, current and collapsed (internal/entry/source.go, `Current`).
- The snapshot cannot carry more: its never-cut floor has 40 to 156 bytes to spare (TestGoldenSizes2d and TestGoldenSizes3), and the counts by type are up to 216 bytes. So the counts go on ticket.get's current view, the read the page makes anyway, not on snapshot.get.
- useApi read a cached read again behind every component that mounted it (web/src/api/useApi.ts), so a prefetched ticket (the review step's Next) was read again by the page that showed it, and the config, the members and the templates once for each ticket opened; the bell read the notifications on every page opened (web/src/components/Bell.tsx).
- A move invalidated the ticket and Needs me (web/src/components/MoveFlow.tsx, the page's `onMoved`), and its live events read the ticket again. The move's reply carries `event_seq`, its first event's; the move's command emits its effects' events after it (internal/ticket/transition.go, `effects`), all with the command's time and actor (internal/core/events.go, `appendEvent`).
- Thumbnails and contents already carry immutable cache headers: `private, max-age=31536000, immutable`, with an ETag of the SHA-256, when the address's `v` names the current content, and `private, no-cache` otherwise (internal/attach/files.go, `fileOut`); every address the web makes carries `v` (Gallery.tsx, AttachmentRef.tsx, CiteAttachment.tsx). Test 198 now checks it: no picture address without its hash and none reaching the server twice, which held on the before too, so nothing changed for it.

### The changes

- **The counts come with the ticket's read (da33297b).** ticket.get's current view carries `entry_counts`: every entry by type in any state (`by_type`, as entry.list's total with `state=all`) and the questions answered (`answered`), never cut, at most 216 bytes (internal/api/entry.go, `EntryCounts`); the snapshot leaves them out. The page counts its chips and At a glance from them (web/src/pages/ticket/counts.ts, `entryCounts`), so a view and a live event read no entry.list for them.
- **What the live feed or the page's own writes keep fresh is trusted (722a117d).** useApi takes a trust (ms): a component that mounts a read within that time after it arrived is shown it and reads nothing; an invalidation reads it at once, as before. The config, the members and the templates are trusted for five minutes (`TRUST_FEED`), the notifications for the bell's minute, and the bell no longer reads on each page opened (its minute, the window's focus and its notifying events read it). A ticket's read is trusted for ten seconds by the next component that mounts it (`TRUST_JUST_READ`: the review step's, the page after Next's prefetch), and for five minutes by its page, whose feed brings every event after the read's `as_of_seq`.
- **A write stands in for its own event (ba449aa0).** The move records its reply's `event_seq` before it invalidates (`wrote`); each read records the page's writes it began after; and the ticket page's live batch (`heardOf`) counts each event of one of the page's writes (the same time and actor as its first) as that first event, so `invalidate(…, heard)` passes by a read that already shows them. Needs me's count, just read, is trusted for ten seconds by the next component that mounts it.
- **Test 198's budgets (38ffb873).** Besides the thumbnails' first loads: one view 18, one live event 6, five in a row 130; entry.list at most 2 a view or an event; the config, the templates and the notifications at most once in the five, the members twice; ticket.get 12 and needs.get 26 in the five.

### The counts, step by step

Desktop, test 198; besides pictures (all requests in brackets):

| Build | One view | One live event | Five in a row |
| --- | --- | --- | --- |
| Before (6c696834) | 22 (40) | 10 (10) | 172 (217) |
| 1. Counts with the ticket's read (da33297b) | 18 (36) | 5 (5) | 148 (193) |
| 2. Trusted reads (722a117d) | 17 (35) | 5 (5) | 124 (169) |
| 3. A write stands in for its event (ba449aa0) | 16 (34) | 5 (5) | 120 (165) |

After step 3, five in a row by operation: attachment.thumbnail 45, needs.get 24, entry.list 20, event.read 20, decision.list 11, ticket.get 10, attachment.list 5, entry.get 5, item.list 5, snapshot.get 5, ticket.transition 5, event.list 2, member.list 2, auth.session 1, config.get 1, event.stream 1, notification.list 1, template.list 1, workspace.list 1. Step by step: entry.list 45, 20, 20, 20; config.get 6, 6, 1, 1; member.list 6, 6, 2, 2; template.list 5, 5, 1, 1; notification.list 7, 7, 1, 1; ticket.get 19, 19, 15, 10. A first build of step 3 matched a batch's newest event against the reply's `event_seq`; the move's effects come after it, so nothing passed by (ticket.get stayed 15, five 125); counting a write's events as its first fixed it.

### What the counts still hold

The aim, one view a handful and five in a row well under 100 besides pictures, is not reached: 16 and 120, about 23 a ticket. What remains, a ticket in the five:
- needs.get, about 5: the app bar's count on each page opened (web/src/components/AppBar.tsx), the reads of Needs me's sections when the page opens, and the move's invalidation of every Needs me read with the review's read of the next approval.
- entry.list, 4: the stream's read and its reads again (the viewer's own approval entry, and two more not traced here).
- event.read, 4: the history's own read, its long-poll, and a new long-poll after each batch.
- decision.list, 2; one each of snapshot.get (the claim line), item.list, attachment.list, entry.get and ticket.transition; ticket.get 2 (the prefetch and the move's).
- member.list is read twice in the five, not once; the second read is not traced here.
Each is past R375's four rulings: the app bar's read on each page, the stream's reads, and a shared feed for the page's history.

### Checks (R375)

| Check | Result | Red run |
| --- | --- | --- |
| gen-api and drift | No drift | |
| Typecheck | Passed | |
| Go, both engines: internal/entry, internal/api | Passed | TestCurrentViewEntryCounts with the counting taken out of source.go: "note: the view counts 0, entry.list 2, want 2", and so for evidence, question and answer |
| Go, both engines, `-timeout 40m`, at 3e4d0a84: internal/ticket and internal/entry | Passed: internal/ticket in 442 s, internal/entry in 139 s | |
| guard-check internal/entry, alone | 94 cases, every case as expected | |
| guard-check internal/ticket, alone | 204 cases, 203 as expected; TestTransitionRefusedWithoutEntrySource/postgres with entry_source_closed off gave no result, its test binary stopped by the coordinator's quiet window past its five-minute timeout. Run alone three times, it failed as expected each time: "without an entry source: 200 …; want refused" | |
| Vitest, full, two workers | 160 files, 1439 tests passed | |
| Vitest, web/src/api/useApi.test.tsx | 5 passed | da33297b's useApi.ts: the trusted prefetch "expected 2 to be 1"; 722a117d's: "wrote is not a function" |
| npm run build and the binary | Built, from ba449aa0's tree | |
| Test 198, desktop | The counts above on each step's binary | 6c696834's binary: entry.list 7 a view and 7 an event, config.get 6, member.list 6, template.list 5, notification.list 7, ticket.get 19 and needs.get 24 in the five, each over its bound |
| npm run build and the binary, at 3e4d0a84 | Built; the binary of the Playwright runs below | |
| Test 198 with 38ffb873's budgets, on 3e4d0a84's binary | Passed. Besides pictures (all requests in brackets): desktop one view 16 (34), one live event 5 (5), five in a row 120 (165); phone 16 (36), 5 (5), 120 (173) | |
| Playwright, desktop and phone, `--workers=1`, on 3e4d0a84's binary: 198, 47, 48, 54, 187, 77 to 81, 110 to 112, 122, 29, 30, 50, 109, 104, and the ticket page's and Needs me's other specs, 20, 58, 123, 128, 141, 155, 172, p25 and p26 | Desktop 75 passed, phone 63 passed; 5 skipped on each, the screen captures that run only with BATON_SCREENS | |

## Review

An adversarial review of 3ebe0006..7c1463a1 (BAT-154, R374 and R375), on 10 Nov 2026.

**Direction fit.** The work does what R374 and R375 rule: a card's pictures in one read with no attachment.get per tile; a write counts against the writes only, the defaults unchanged; the activity's counts come with ticket.get's current view; config, members, templates and notifications are trusted for a time; a move's invalidation stands in for its live events; thumbnails and contents were already immutable, now checked by test 198. The aim (one view a handful, five in a row well under 100 besides pictures) is not reached, 16 and 120, and the record says so and names what remains past R375's four rulings.

**Verdict: merge,** with the three commits below; the design finding goes to a fix lane or a card.

### Findings

| # | Severity | Finding | Evidence | Fix |
| --- | --- | --- | --- | --- |
| 1 | Should, applied at 6ae77d5b | A read that failed kept the writes it began after (`shows`), so the move's own live events passed it by: after a failed ticket read following a move (a refused read in a burst, a dropped connection), the page showed the ticket as before the move, with the error, until some other event of the ticket | web/src/api/useApi.ts, `refetch`'s error branch; the review's test on 7c1463a1's useApi.ts: "expected 2 to be 3" | A failed fetch restores the `shows` it had; test "reads a write's events again when the read the write started failed" |
| 2 | Should, applied at 0c071c6b | Nothing pinned heardOf's actor: with the mark's actor taken out, another actor's event in the same batch and millisecond as the page's write is passed by, and the lane's useApi tests all pass | Mutant M2 below | Test "reads another actor's event in the batch of a write's events, at the same time" |
| 3 | Should, design | On every page but the board, the config, the members and the templates are read again only after the five minutes trusted: no event invalidates the members or the templates anywhere, and the config only on the board (web/src/pages/Board.tsx, its `config.` events); the ticket page's feed is the ticket's events only. Before, each page opened read them. Another admin's workflow change, a member removed or a template changed shows on the ticket page, in its addressee choice and its move dialogs, for up to five minutes; the server refuses what no longer holds. R375 asks for an event's invalidation where an event says they changed (config.changed and member.* exist) | grep of web/src for invalidations of the three keys | A workspace feed the app already holds (or one shared by the app bar) invalidates the three on config.*, member.* and template.* events; or the record and useApi's TRUST_FEED say they are time-only |
| 4 | Nit | heardOf counts any event of the same actor and millisecond at or after a recorded write's first event as that write's: a second write of the same person in that millisecond that the page did not record (another tab, a write sent alongside) would be passed by. Two writes recorded in one millisecond only read more, never less | web/src/api/useApi.ts, `heardOf` (reasoned, not run) | The reply names the write's last event, or `wrote` records the range |
| 5 | Nit | `entry_counts` is never cut but sits outside `neverCut` (internal/ticket/view.go), so C1's never-cut measure leaves out its up to 216 bytes; it fits in the 2 KB between NeverCutBudget and ViewBudget | view.go's `neverCut`; TestEntryCountsSize | Add it to `neverCut` with the golden sizes measured again, or say it in the comment |
| 6 | Nit, applied at 6ad58dae | `--request-rate`'s help said a credential's requests a minute without that its writes count against `--write-rate` only | internal/config/config.go | The help says it |

What holds, by lens:
- Staleness: the ticket page's trusted read is corrected by its feed, which starts at that read's `as_of_seq` (Ticket.tsx, `useHistory`), so a ticket moved by an agent, or by the same person in a second tab (whose writes this page never recorded), reads again. The notifications are read each minute, on focus and on notifying events; Needs me's count is trusted ten seconds.
- heardOf: a refused write and a write whose reply is lost record nothing, so their events read as before; a move's effects emitted as another actor count as themselves and read again (more reads, not stale); a write's events heard before its reply read again too.
- The write bucket: a write its handler refuses spends a write on both engines (the review's probe: three ticket.transition refused 404, then ticket.create 429); a write refused before the limiter (an unknown credential, a kind the operation refuses) counts nothing, as before. A credential reaches its requests plus its writes a minute (600 and 120 by default); the actor's buckets follow the same rule; the API reference's A13 row says it.
- entry_counts: the view and entry.list count from the same rows and the same state rule (internal/entry/read.go, `matches`), so a redacted or withdrawn entry counts alike in both; the chips sum their types as their entry.list reads did.
- attachment.list with meta: list and get admit the same callers (the ticket's read), and a withdrawn or redacted row never carries meta (internal/attach/files.go, `listAttachments`). A row with meta reaches about 2.4 KB, so a page of 8 KB holds at least three and the gallery's three pages at least nine; test 198's pictures carry no meta. Past three pages the gallery shows what it read, reads each kind's totals once, and Show more reads on.
- The guard-check mismatch: TestTransitionRefusedWithoutEntrySource/postgres with `entry_source_closed` off, run alone three times by lane 4, failed as expected each time.

### Mutants

Each restored from a copy taken before it and checked equal with cmp.

| Mutant | Killed by |
| --- | --- |
| M1, writes unlimited (`Allow` adds no write bucket) | TestCredentialLimit ("the connection's 121st write in a minute: wait -1 ms, want 500"), TestWriteNotStarvedByReads, TestActorLimit, TestRateLimitedRefusal on SQLite and PostgreSQL |
| M2, heardOf's mark without the actor | The review's test at 0c071c6b ("expected 2 to be 3"); the lane's five useApi tests passed |
| M3, the questions answered counting every question | TestCurrentViewEntryCounts on SQLite and PostgreSQL: "questions answered: the view counts 2, entry.list 1, want 1" |
| M4, the gallery reading attachment.get for each live row | Gallery.test.tsx: the reads sent, four, where one is wanted |

### Checks

| Check | Result | Red run |
| --- | --- | --- |
| The lane's Playwright runs, reconciled with `--list` on the same specs | Desktop 80 declared: 75 passed, 5 skipped; phone 68: 63 passed, 5 skipped | |
| The lane's other recorded runs | Vitest 160 files, 1,439 tests; Go internal/ticket 442 s and internal/entry 139 s on both engines; guard-check internal/entry 94 cases | |
| Vitest, web/src/api/useApi.test.tsx, at 6ae77d5b | 7 passed | 7c1463a1's useApi.ts: 1 failed ("expected 2 to be 3"), 6 passed |
| Typecheck | Passed | |
| Go, the probe and the mutants' tests, both engines | As above; the probe was removed | |
| go build ./internal/config/ at 6ad58dae | Built | |
