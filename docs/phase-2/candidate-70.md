# Candidate-70

## What it does

- **A list of tickets says where each stands (BAT-186).** A `ticket.list` row carries its project's key (`arc`), the place of its step in the plan (`step`) and the step's id (`item`); a row with none carries no such member. `arc=none` lists the tickets on no project. A row stays within its size: one with a long title gives up the step's id first and says `truncated`.
- **An agent is told when its ticket is on no step (BAT-266).** A ticket an agent makes under a project whose plan has open steps, or puts under it afterwards, is answered with a warning that names those steps and the call that puts the ticket on one. It stays quiet for people, for a sub-ticket of a ticket on a step, for a closed ticket and where the plan has no open step. Where the agent may not change the ticket, the warning says who can. The Lint page counts these tickets under "Plans as tasks, tickets on no step".
- **A plan's steps have one order.** Where two steps share a position, the plan review's warnings, Make a ticket for each step and a refusal's open steps now count them as the item list and the project's page do.
- **The Dashboard is read in fewer steps (BAT-264).** A person's `needs.get` takes about a fifth less on both databases, 92 ms instead of 113 for the busiest person on a copy of real data. No answer differed among more than 10,000 compared.
- **A picture's preview is held to its memory.** A picture with a side past 65,535 pixels gets no preview. What a decode takes is counted for every kind of PNG, and for a JPEG whose header is out of place. A decode past its 20 seconds ends at its next read.
- **Errors that can be acted on.** A refusal about a decision's picture names the option by its letter and label, and the id of a picture since withdrawn or redacted is said to be gone (BAT-73). Every error code has a row in the API reference, and a test fails when one has none (BAT-85).
- **The checks run faster.** `scripts/with-postgres.sh` takes `BATON_PG_FAST=1`: its throwaway database flushes nothing to disk, and a package's tests take about half the time. `check-all.sh` runs the API suite and the guard check on it. The race run, the browser tests, the demos and the soak keep a database whose commits last.
- **Test:** `needs.get`'s recorded answer leaves out how many events each workspace holds, which counted how the test's world was made and failed in the API suite.
- **Test:** `TestNewsUnread` takes 6 seconds where it took about 28 minutes: it asked 21 times for news it had itself made unreadable.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, and reviewed by someone else before the install, but for two: larger previews (BAT-215) and Team on a slow computer (BAT-265). Their review followed the first install, found a fault in each, and both were taken back the same day (see Hotfix).
- **Web unit tests:** 2,649 passed. Types passed.
- **Playwright on SQLite:** 1,692 passed and two failed: in each the page stopped answering until its minute ran out, with no wrong result. Not explained: both passed on PostgreSQL and in every repeat since, the last of them on the release build, and none of 600 further page loads stopped.
- **Playwright on PostgreSQL:** 1,688 passed and six failed.
  - Four were the tests' own timing: a stood-in reply still in flight when its test ended (two), and a phone's Menu looked for before the bar was drawn (two).
  - Two found small, older faults: the second of two quick choices of the Dashboard's grouping is refused, and the bell, opened before its first read, says No notifications beside 1 new. Both are mended in the next version.
- **Go:** every package passed under race on both engines, and so did the API suite. The fuzz run and the API comparison passed.
- **Guard check:** 2,798 of its 2,804 cases came out as expected. Six gave no result: the check stood paused for 16 minutes, past the 15 a case may take. The 27 cases of their package, run again without a pause on this version, all came out as expected.
- **Demos, soaks, find acceptance:** every demo, the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes were scanned for names by hand before the push.

## Known

- A second choice of the Dashboard's grouping, or of which steps fold, made within a moment of the first, can be refused and has to be made again. Mended in the next version.
- The bell opened while a page still loads can say No notifications beside a 1 new button, which shows the row. Mended in the next version.
- A picture past 25 megapixels has no preview, unless it is a PNG that is not interlaced, up to 50. An interlaced or 16-bit PNG and a progressive JPEG have a lower limit.
- A few kinds of picture (WebP with many codes, CMYK and RGB JPEG) take 400 to 500 MB while a preview is made, and twice that when two are made at once. A server with less than about 1.1 GB free should not let accounts it does not trust attach files.
- A preview whose making ends the server is tried again at the next start, without a limit.
- On Team, a person or an agent that already has an account can be refused as "taken", and a press on Add in Add agents can be lost, when pressed before the page's lists have loaded. Pressing again works.
- A review moved from one review state to another, and a change of the workspace's settings that makes a state a review state, wake nobody. `baton needs` lists those reviews, at the latest when the wait ends.
- A reply that is only a note wakes nobody; `baton needs` prints the newest one on each open question.
- An agent taken off a ticket before its wait reads an older move may be told of it as "a review for you".
- On a phone 320 pixels wide, the workspace's tile overlaps Dashboard in the app bar.

## Hotfix

Version 58206d43 was installed from 09:14 to 10:01 and is not to be used.

- **Pictures.** A small picture made for the purpose could make the server ask for many gigabytes: its preview held memory by the picture's longest side. Larger previews (BAT-215) made it far worse, and are taken back; the fault itself is older, and every version before 8c71996b has it in a lesser form. The limits above mend it. No stored picture came near such a size.
- **Team.** An Add pressed before an agent's details had loaded could add the agent to another workspace than the one chosen (BAT-265). The change is taken back.
- **Review and tests:** the hotfix was reviewed by someone else before it was installed, with pictures made to do harm, and two more limits came of it. The packages for pictures, uploads, the API and the server passed on both engines, with each guard case for pictures as expected; every web unit test passed, and Team's browser tests on a computer and a phone.

## Install

Installed as 8c71996b at 2026-12-25 10:01 (no migration). The server was down for about 11 seconds. The audit passes on the live data, stored files included.
