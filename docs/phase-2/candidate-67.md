# Candidate-67

## What it does

- **A slow page arrives late instead of failing.** On a busy computer, the Dashboard and other pages could give up with "503 busy" though the server only needed a few seconds more.
  - The page used to try again three times, each with the same short limit, so a read that needed longer could never arrive. It now tries again twice, and each time asks the server to read for up to 30 seconds (the `Baton-Read-Limit` header).
  - Such long reads take turns, one at a time for each person and page, on at most half of the reader connections. The other half answers everyone else. Leaving the page, or stopping the server, ends them.
  - Review is a part of the Dashboard of its own: when it runs out of time, the rest still shows.
  - Behind a proxy, allow at least 65 seconds before it gives up on an answer.
- **The Dashboard and its counts are faster.** Their reads no longer walk a workspace's every event. On a copy of live data under heavy load, the middle Dashboard read took 110 ms, down from 336, and a ticket's page 2 ms, down from 7.
- **An answer waiting out its 10 seconds is never lost.**
  - Its countdown and Undo follow you to any other page of Baton. Closing the tab or signing out sends it at once.
  - If someone else signs in on the same browser meanwhile, nothing goes under their name: the tab's session ends and says what was not sent.
  - A weigh-in on an approval has the same Undo as one on a decision, and shows that it was saved.
- **Sent once.** A question, note, hand-off, comment or upload sent again after a double press or a lost reply is stored once. `baton doc import` run again answers with the first import.
- **Slow uploads arrive.** A file or an import over a slow link is no longer cut off by the 15 seconds that a write may take.
- **Projects name the right decision:** an overdue one first, then the most urgent, not the oldest.
- **Refusals read better:** in Baton's own words, ending once, on the board, a ticket, Team and the Dashboard.
- **The audit refuses one more kind of damage:** an entry that is not an answer marked as a coordinator's.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, with mutants, and reviewed by someone else.
- **The full check** took five runs:
  - Run 1 passed race on both engines for every package but `internal/core`. There one test failed: it counted another reader's short sign-in check as a long read. The test was at fault and was corrected.
  - Run 2 passed `internal/core` under race, the API suite on both engines, fuzz, the guard check, API drift, the web build and unit tests, and 1,677 tests in Playwright on SQLite. One test failed on desktop and phone: it still expected three retries. It was corrected.
  - Run 3 passed that test, the screens on SQLite, and Playwright on PostgreSQL but for seven tests. Three of them never reached a page: the computer was so busy that their test server took over 20 seconds to start. The others met three faults older than this version, which only show when a page loads slowly; they are under Known.
  - Run 4 ran the failed tests again on PostgreSQL, and recorded the pages for the name scan. All seven passed, and the recorded pages name nothing they should not.
  - Run 5 passed every demo, both soaks and find acceptance. Its names check was skipped, having no list to read; the changes were scanned for names by hand before the push.

## Known

- Two pages that both need about 25 seconds may still fail one of their four reads; the page then says how long it tried.
- A proxy that gives up sooner than 65 seconds shows its own error, and the page does not try that again.
- A phone that closes a tab in the background can still lose an answer in its 10 seconds.
- Signing out while an answer counts down shows its result on the sign-in page, with the decision's key and the option chosen, to whoever is at that screen. The next version shows no Sent there, and names an answer that did not go by its key alone.
- An answer that arrives while a ticket's page is still loading may not get its bar until the ticket is opened again. An older fault, mended in the next version.
- An answer typed in a Dashboard row before its question has loaded is stored as a note, and the question stays open (BAT-260). An older fault, mended in the next version.
- Send back… and Reopen…, opened before the project's people have loaded, say "the planner" in place of the planner's name. An older fault, mended in the next version.

## Install

Installed as a54c190e at 2026-12-24 14:50 (no migration). The server was down for about 11 seconds. The audit passes on the live data, stored files included.
