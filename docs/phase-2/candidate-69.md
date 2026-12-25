# Candidate-69

## What it does

- **An agent asks one thing: what is new, and what waits on me? (BAT-240)** It keeps one `baton wait` running and runs `baton needs` each time that exits.
  - `baton needs` prints what happened to the agent's own things since its last run, what waits on it now, and a reply to one of its open questions that did not answer it. Each comes with the command that acts on it. It exits 8, printing nothing, when there is nothing.
  - `needs.get` takes `since`, the caller's last place, or `session` for the end of its session before this one. News is kept apart from what waits: a decision answered, withdrawn or reclassified; a question answered or marked answered; a wait closed; a claim lost, and to whom or what.
  - The place is saved after printing, so a run that is killed repeats rows and never drops one.
- **More of what waits on an agent wakes it.**
  - A ticket that enters review wakes everyone its review waits on, but not whoever moved it.
  - A question asked of any person wakes a coordinator that may answer it.
  - A question opened again wakes the one it asks.
  - A question marked answered wakes its asker.
- **An agent's list reads in few steps (BAT-263).** Questions, replies, waits and reviews are read as sets, not row by row. On a copy of real data the busiest agent's `needs.get` takes 68 ms instead of 235 on SQLite and 84 instead of 410 on PostgreSQL, in about 155 statements instead of 2,400. The busiest person's Dashboard gains less, 100 ms instead of 116. No answer changed for any of the 38 people and agents compared.
- **On a phone or in a narrow window (BAT-261):** a row reached with the keyboard is never under its section's heading, Send back to a state with a long name takes a second line, and the picture viewer keeps the keyboard's focus at the first and last picture.
- **A server stopped while its database is busy records the stop (BAT-262),** trying again as a start does.
- **No migration.**

## Rules changed

- `baton wait`'s event for a review names actors, not the role: a role could not leave out the one who moved the ticket, its writers, or an agent that cannot review it.

## Checks

- **Building and review:** each part was built red first, with mutants, and reviewed by someone else.
- **Race, both engines:** every package passed but `internal/core`, where one test's write ran out of time before the part it wanted to see had begun. Repeated whole, `internal/core` passed. `internal/ticket` ran in three parts.
- **Web:** the build, the bundle scan, 2,644 unit tests, the screens (228), and the pages recorded for the name scan.
- **Playwright on SQLite:** 1,834 passed and one failed, on a phone: a page that the computer did not run for 13 seconds. It passed 40 of 40 when repeated. The check had also switched on the picture tests of the hand-off composer, which no check runs, and twelve of those failed; with them off, as always, that file passed on both engines.
- **Playwright on PostgreSQL:** 1,842 passed and four failed.
  - Two were the tests' own timing, a sign-in that took 1.03 of its 1 second and a label that moved from under the mouse; both passed when repeated.
  - One reads two places on a page one after the other while the page settles, and failed again when repeated. Reading both at once, it passed six of six on this version.
  - One found an older fault: a person or an agent that has an account, added on the Team page before its lists had loaded, was refused as "taken"; a second press worked. The next version asks the server instead.
- **API suite, fuzz, guard check, API drift:** the API suite passed on both engines but for one test in `internal/needs`, whose recorded answer counted how the test's world was made; the next version leaves that count out. Fuzz and the API comparison passed, and each of the guard check's 2,799 cases came out as expected.
- **Demos, soaks, find acceptance:** every demo, the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes were scanned for names by hand before the push.

## Known

- On the Team page, a person or an agent that already has an account can be refused as "taken", and a press on Add in Add agents can be lost, when pressed before the page's lists have loaded. Pressing again works; mended in the next version.
- A review moved from one review state to another, and a change of the workspace's settings that makes a state a review state, wake nobody. `baton needs` lists those reviews, at the latest when the wait ends.
- A reply that is only a note wakes nobody; `baton needs` prints the newest one on each open question.
- `baton needs --json` lists replies only for the five oldest open questions; the text lists fifty.
- An agent taken off a ticket before its wait reads an older move may be told of it as "a review for you".
- On a phone 320 pixels wide, the workspace's tile overlaps Dashboard in the app bar.

## Install

Installed as b1f80b97 at 2026-12-25 05:00 (no migration). The server was down for about 20 seconds. The audit passes on the live data, stored files included.
