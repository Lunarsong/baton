# Candidate-77

## What it does

- **Progress, a page that shows what was built (BAT-66).** Each workspace has one, between Board and Docs: its days, newest first, with the pictures of each day's results.
  - A ticket has a line of its own when a person approved or closed it, or when a picture shows its result. The rest are technical: one line counts them, and Show opens their titles.
  - Group by project puts a small header over each project's part of the day, and In no project last. It is off at first and kept for each workspace in the browser.
  - A line says who approved the ticket, or who closed it when nobody approved. An approval stands while the ticket goes on, and ends with a reject, a reopen or a move back over the approving step.
  - Back from a ticket finds the page as it was left. A day that changes while the page is open is read again by itself.
  - A project's page links to its own part as "What was built" once something of it is finished.
  - `progress.get` gives the same to a program: `GET /v1/workspaces/{ws}/progress`.
- **Tickets that wait on each other for ever (BAT-287).** A project ends only when its tickets do, so a ticket that waits on its own project, or on a ticket that does, can never end. A new wait that would close such a circle is refused. A restore, a move, a merge, an unmerge or a new parent that closes one goes through, with a warning that names the tickets and the wait to withdraw.
- **Approving an agent's proposal shows its warnings (BAT-294).** The page says what it says when a person makes the same change, for one approval and for several at once. Nothing of it is left on the sign-in page.
- **What an agent asks reads less (BAT-293).** Its own list of what waits for it looked up its newest entry on each of its tickets among all of the ticket's. On a copy of a working server the two agents that read the most now read 6,996 pages where it was 11,879, and 6,671 where it was 12,039. Whole answers are the same for every agent of the copy.
- **The Board and Projects open faster (BAT-293).** Each project's figures needed the time of its last event, and SQLite looked for it by reading every event of the workspace. It now starts from the project's tickets. On a copy of a working server the 23 projects of one workspace, asked six at a time as the page asks them, take 70 ms where they took 789. 702 answers compared, none differs. PostgreSQL planned the old statement well already.
- **An open Dashboard asks for its count once for each event it hears**, where it asked twice (BAT-293).
- **The log says what a slow Dashboard read asked for:** `fields`, `section` and `limit` on a `needs.get` line, and never a caller's own words (BAT-293).
- **One migration (12011):** two indexes, on the entries and the claims. The version before opens the same data.
- **Approval by review.** A ready review written before a ticket was sent back never approves it again. An approval that a person's review gave is shown as theirs.
- **Tests.** The two tests that call every operation send required query values. A wait's back-off is held to its own least, so a busy computer does not fail it. Browser spec 182 looks a picture up again when its text is drawn once more. The plans of Progress and of a project's figures are held on PostgreSQL too, in a workspace of 4,000 tickets and 40,000 moves. The guard check makes one migrated PostgreSQL database for each guard that can change the schema and one for all the others, where it made one for each of over a thousand sets: a package's run takes 33 MB of disk where it took 467.

## Checks

The full check ran on 733226c4 from 19:35 on 26 December to 01:36 on 27 December 2026, beside other work on the same Mac, which was short of memory for the first hours. Two browser tests failed, each for a fault of the test: below. What was installed is what was checked.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none.
- For memory, the packages ran one to three at a time, and internal/ticket in six parts. Two tests failed when the run was frozen for some minutes (`TestResumeAfterSessionEnds`, `TestQuietAway`: 503 after a time limit); both packages passed whole, run again without a pause.
- The guard cases: 2,976 in 48 packages, as expected. Three of them were cut off by the same pause at their limit of 15 minutes, and passed when their package's 122 cases ran again.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 2,960 unit tests, the build, both name scans and the web's 283 guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,792 passed, 168 skipped, 1 failed. On PostgreSQL: 1,791 passed, 169 skipped, 1 failed. The screens: 228 passed.
- The failure on SQLite: the test of a refused change of look (p30) used an act that also reads the choice back, and the refusal undid the choice first. By itself it failed 28 of 60 times; as a plain click it passes 60 of 60.
- The failure on PostgreSQL: the test of Team's sort (p18) read the list before its first load had ended. With that load held back a second it failed 2 of 2 times; waiting for the list, it passes. Both tests are mended in the next candidate.

## Known

- A page of `progress.get` that is read project by project can repeat a ticket reopened between two pages. The web always reads one project at a time, where it cannot happen.
- "n more projects" on a very full day cannot be opened; each project's own page shows its part.
- An agent whose proposal met a warning is not told of it: the person who approved is.
- A wait inside a project that a workspace's own rule holds open is not seen as part of a circle.

## Install

Installed on 27 December 2026 at 01:37 as ae53dba8. The server was away for 14 seconds, the migration among them, and the audit passes on the live data, stored files included.
