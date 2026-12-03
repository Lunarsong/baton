# Hotfix batch 35b: the bar after a late font; fewer repeated reads

BAT-152 and BAT-160. Product-wide: both are in the web app every operator's server serves.

## Premise (at b0ffe8f2)

BAT-152, the bar after a late font:

- `web/src/components/AppBar.tsx:119`: useFit measured what fits again on the header's ResizeObserver, a MutationObserver of its words and the fonts' `loadingdone` only. A probe in Playwright with the fonts held: Chromium fires `loading` and `loadingdone`; WebKit fires `loading` and no `loadingdone`, so in WebKit a bar measured in the fallback font kept that fit once its own font arrived.
- The width: at 1,160 pixels the test world's bar folds in either font, so a test there passed on the old code too. With spec 158's widest bar (a ten-letter key, a 20-letter handle, a count of 128) the fit turns on the font from 1,275 to 1,315 pixels, in Chromium and WebKit alike: folded behind Menu in the fallback font, the switcher's tile in Nunito Sans. Test 209 holds the fonts at 1,300.
- Kept reads: `web/src/pages/ticket/ItemsBlock.tsx:77` keeps the whole reads of a plan's steps in a module map. Sign-out (`web/src/session.tsx:90`, dropSession) cleared only the read cache (`web/src/api/useApi.ts:164`, clearCache), so a later sign-in in the same tab was answered from the last account's whole reads without asking the server.

BAT-160, the web's last repeated reads (five picture-heavy tickets in a row: 165 requests, 120 besides pictures):

- needs.get: `web/src/components/AppBar.tsx:145-149` read Needs me's count on every page opened (an effect on `location.pathname`), and `web/src/api/queries.ts:254` trusted a count only just read, so the bar's hearer read it again on every event that changes it, the page's own write's among them.
- event.read: one feed per ticket view (`web/src/pages/Ticket.tsx:320`, useHistory at `:1077`). Four reads a ticket: the history's read, the feed's catch-up read at once (no wait), its long-poll, and its poll again after the approval's event. There was no second long-poll beside the page's; the read to save was the catch-up read, which the history's read had just answered.
- entry.list: the stream (`web/src/pages/ticket/Stream.tsx:148`), the review (`web/src/components/ReviewStep.tsx:365`) and the open questions (`web/src/pages/ticket/Composer.tsx:728`), which were read again at every new `as_of_seq` of the ticket's read (`:731`), whatever the event.
- decision.list: the move's queue (`web/src/components/MoveFlow.tsx:118`) and the decisions block's (`web/src/pages/ticket/DecisionsBlock.tsx:47`), the same read with no trust, so each one's mount read it again, beside the ticket's own (`DecisionsBlock.tsx:268`).
- A command's reply naming its last event: the transition's reply carries it already (`MoveFlow.tsx:138`, `wrote(…, out.event_seq)`), so the server is unchanged.

## The change

- `AppBar.tsx` useFit measures again on `document.fonts.ready`: once as it starts, and after each `loading` event. `loadingdone` stays.
- `useApi.ts` `forgetOnClear`: clearCache, as at sign-out, also forgets reads kept outside the cache; `ItemsBlock.tsx` registers the whole reads of a plan's steps.
- The bar's count (`queries.ts` useNeedsCounts) is trusted as a feed's read is (TRUST_FEED, five minutes) and read on no page opened. A write's invalidation, the bar's focus and 15 s reads (forced, `useApi.ts:235`) and its hearer keep it fresh; the hearer invalidates with R375's heard by workspace (`invalidate` takes a list), so a count read after the page's own write of that news is left.
- The ticket's feed (`feed.ts`, `answered`) starts live as of the history's read and goes straight to its long-poll (`Ticket.tsx` useHistory).
- The open questions (`Composer.tsx` useQuestionsToMe) are read once a page view and again only when the page's feed hears an event that `changesQuestions` says may ask, answer, reopen or withdraw one.
- The decision queue (`queries.ts` useDecisionQueue): the move's and the decisions block's read is one, trusted as just read, so the second to mount shows the first's; the page's decision events read it again (`Ticket.tsx`).

## Request counts (test 198, besides pictures; desktop / phone)

| | before (b0ffe8f2) | after |
|---|---|---|
| one view | 16 / 17 | 13 or 14 / 13 (snapshot.get once or twice) |
| one live event | 5 / 5 | 4 / 4 |
| five approved in a row | 120 / 120 (165 / 173 with pictures) | 98 / 98 (143 / 151) |
| needs.get in the five | 26 / 24 | 17 / 17 |
| event.read in the five | 20 / 20 | 15 / 15 |
| entry.list in the five | 19 / 20 | 15 / 15 |
| decision.list in the five | 10 / 11 | 6 / 6 |

Test 198's caps: one view 15, one live event 5 (its stream's entry.list 1), five in a row 105; in the five, needs.get 19, event.read 16, entry.list 16, decision.list 7.

## Commits

- 11cc2079 BAT-160 and BAT-152: fewer repeated reads on the ticket page; the bar measures again when its fonts are ready; sign-out forgets kept whole reads.
- a72d768c BAT-152 and BAT-160: test 209 holds the fonts with the widest bar at 1,300 pixels; test 198 caps five in a row by operation.
- This record.

## Checks

- Typecheck: clean.
- Vitest, focused (feed, ItemsBlock, useApi, Composer, DecisionsBlock, MoveFlow, Ticket, AppBar, queries): 28 files, 141 tests pass.
- Vitest, full (`--maxWorkers=2`): 173 of 174 files, 1,612 of 1,615 tests. The three that failed are `markdown.test.ts`'s linear-time checks, at a load of about 19 to 25; the file alone passes, 24 of 24. Nothing here touches the Markdown parser.
- `npm run build` (with check-bundle) and a binary with the UI: built.
- Playwright `--workers=1`, desktop, phone and WebKit, on the binary with this UI: 198, 209, 158, p35, 199 (the bar and its fit), 123, 48, 32, p21, p10 (the count and the decision queue), 135, 109, 28, 74, p01, 25, 30, p25 (the ticket page and its live entries): 116 passed, 8 skipped (the screens tests, run on demand), none failed.
- Red runs:
  - Test 209 on the old UI: red in WebKit (the bar folded, a fresh measure tight), green in Chromium, which fires `loadingdone`; green in both on the new UI. Its first check (the bar in the fallback font differs from a fresh measure) passed in every run, so the width turns on the font.
  - Test 198 on the old UI: red on desktop and phone, all seven new caps; green on the new UI.
  - ItemsBlock's "forgets every kept whole read at sign-out": red on the old `ItemsBlock.tsx` and `useApi.ts` (one read where two are owed), green on the new; the file 7 of 7.
  - The feed's "starts with a long-poll, live as of the page's own read": red on the old `feed.ts` (its first read did not wait), green on the new; the file 9 of 9.

## Follow-ups

- The review's Next reads Needs me's approvals (`section=approve`) twice a ticket, with no trust (useNeedsSection, `web/src/api/queries.ts:282`): 10 of the five's needs.get by path at the base, which the change leaves, so about 10 of the 17. Whether trusting a read just made, as the decision queue now does, would save them is not measured.
- event.read is three a ticket: the history's read, the long-poll, and its poll again after the approval's event.
- A page with no live feed shows the bar's count as read up to 15 s before (the bar's 15 s read), where a page opened used to read it.
- `markdown.test.ts`'s linear-time checks fail under a full parallel run on a loaded machine.

## Review

Round 1, of b0ffe8f2..1cac806f, against BAT-152, BAT-160, R375 and R385.

Direction: fits. BAT-152's bar measures again on `document.fonts.ready` after each `loading` event, test 209 holds the fonts in WebKit, and sign-out forgets the kept whole reads. BAT-160's count is trusted until an event or a write changes it, the open questions and the decision queue are read once a page view unless an event changes them, and test 198 records the counts before and after. The brief's second long-poll did not exist; the lane saved the catch-up read instead and says so in the premise. R375's aim, five in a row well under 100 besides pictures, is met only just (98); the follow-up names the next reads to save.

Findings:

1. Should, applied at 4ed04fc7: nothing pinned `changesQuestions`. A mutant without `entry.state_set` passed the ticket's 20 test files (103 tests), though that one type carries a question marked answered, reopened or withdrawn, a decision's, and a move's closing or reopening of questions (`internal/entry/closewith.go`: one `entry.state_set` per question, in the move's command). `QuestionsToMe.test.tsx` gains a table of the events that read the questions again and those that don't: red with the mutant (the table's first row, `entry.state_set` false), green restored, the file 2 of 2.
2. Should, applied at 6d8e705f: test 198's one live event had no room (measured 4, cap 4), while the bar's 15 s read of Needs me's count runs from the first page load through the view and the event (only the five's page load starts it again); a run slow enough for the event to catch that read counts 5 and fails. The event's cap is 5, and its stream's `entry.list` cap 1 (was 2), so a question read at every new `as_of_seq` still fails it: red on the old UI on desktop and phone (`entry.list for one live event`, 2 where 1 is owed, beside the five's caps), green on the new (one live event 4 and 4).
3. Follow-up, not this batch's: ticket.transition's registered events (`internal/api/register.go`, ticket.transition) leave out the `entry.state_set` its closing of questions writes.

The lenses:

- Freshness. The count: the bar's focus and 15 s reads call `refetch`, which ignores trust, so on a page whose feed does not hear a change the count is at most 15 s old (ruling 21's 10 minutes hold); a heard event reads it again unless the read began after the page's own write of every workspace's events in the batch (`invalidate`'s list, `every`). The open questions: `entry.appended` (a question, an answer, a supersede), `entry.state_set` and `redaction.applied`. The decision queue: trusted 10 s, read again on the page's decision events; one raised on another ticket is seen at the next mount after 10 s, as the old per-mount read saw it only at the next mount. The feed: it starts after the ticket read's `as_of_seq` (useHistory's `startRef`), and a long-poll with events past its cursor answers at once (`internal/feed/module.go`), so nothing between the page's reads and the long-poll is missed.
- Sign-out: the only reads kept outside the cache are ItemsBlock's whole reads, now forgotten. The other module maps hold board places, choices, diagram parses keyed by their text, and listeners; `useApi`'s written and writes hold sequence numbers only.
- The bar: measured on `fonts.ready` once at start and after each `loading`, `loadingdone` kept; a flag stops a measure after unmount.
- The caps: each of the five's caps fails the old UI by 3 to 7 (needs.get 24 to 26 against 19, event.read 20 against 16, entry.list 19 to 20 against 16, decision.list 10 to 11 against 7) and has 1 to 2 of room over the new; one view has 1 to 2.

Mutants, each restored and compared equal with `cmp`:

| Mutant | Killer |
|---|---|
| `changesQuestions` without `entry.state_set` | none in the lane's tests (20 files, 103 green); the review's `QuestionsToMe.test.tsx` table |
| ItemsBlock without `forgetOnClear(forgetWholeItems)` | ItemsBlock.test "forgets every kept whole read at sign-out" |
| useHistory's feed without `answered` | TicketHistory.test (a read at once where a long-poll is owed) |
| Feed ignoring `answered` | TicketHistory.test and feed.test "starts with a long-poll" |

Reconciled: the full Vitest's 1,615 = 1,612 passed + 3 failed (Markdown's linear-time checks under load), none skipped; Playwright's 124 = 116 passed + 8 skipped; the red runs of 209 (WebKit), 198 (desktop and phone) and the sign-out test are in the lane's logs as recorded. The lane's one logged typecheck failed on an earlier 209; the review's typecheck of the head with its two test changes is clean. The review ran: the four mutants (20, 2, 2 and 2 test files), `QuestionsToMe.test.tsx` red and green, the typecheck, and test 198 on the old and the new UI, desktop and phone (2 failed, then 2 passed).

## Install

Installed with hotfix-batches 35c and 35g as e403c036; the checks are in hotfix-batch-35c.md's "Check and install".
