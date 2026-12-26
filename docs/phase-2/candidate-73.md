# Candidate-73

## What it does

- **A quiet ticket waits before it goes back (BAT-239, BAT-238; BAT-D121).** When an agent's claim runs out, its ticket stays where it is for the workspace's hours, 4 unless Config's Agents and claims card says otherwise (0 to 168; 0 sends it back at once). The board's card says "quiet since 14:05"; the ticket's page and the board's panel say who was on it and when it goes back. Anyone may take it meanwhile, and what its agent writes on it starts the hours again. A hand-off the agent wrote while it kept the claim is a note on the way and changes nothing. Where the workflow has no move back to a ready state, the ticket stays and the person who answers for the agent is asked to look, until somebody takes it; Config names the missing move.
- **The agent is told, and how to take it back (BAT-239).** Once when its claim runs out and once when the ticket has gone back, in `baton needs`, the digest, the notices of its calls and the stream, with the command that takes it. The row ends when somebody holds the ticket, it moves on or is given to another, or the agent hands it off.
- **Tickets on no step of a project's plan (BAT-182).** A ticket's page says which step of the plan it is on, or that it is on none, and puts it on one. The project's page says how many are on none, and asks the agent that wrote the plan to sort them; its answer and what is left are shown there.
- **Waits on a project hold (BAT-277).** A ticket that waited on a project was let go at once: whether the project was open was judged by the tickets' workflow. The same fault is gone from an answered question on a project that goes back to open, from the Check row for a project whose agent ended its session, and from the open tickets a finished or dropped project may also settle. A wait on a document is still satisfied at once: a document has no moves.
- **Notices (BAT-276).** Hooks that run at the same moment never show one notice twice, and show at most twenty. A session its agent replaced with a new one is not told that its claims were taken over.
- **Team's words (BAT-68).** The review of several changes says when a connection gets what is added only from its next session, because the same change takes a permission away.
- **No migration.**

## Checks

The full check ran on 114e22f6, from 22:41 on 25 December 2026 to 01:32 on 26 December, in four parts beside each other. What was installed differs from it by two tests only (03349c70, 165be62f).

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok but for one test, below. Fuzzing, 60 s each: nothing found. API drift: none.
- The guard cases: 2,922 in 48 packages, all but four as expected. The four were two guards, each on both engines, that a test no longer proved, since quiet tickets had given the product a second way to the same result: a claim ended twice (`expire_once`) and the news of a lapse (`notice_claim_lost`). Each guard still protects a case of its own, which had no test; both have one now, red with the guard off and green with it on, on both engines.
- Web: types, 2,823 unit tests, the build, both name scans and the web's 255 guard cases: ok. 1,000 rounds of the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,754 passed, 168 skipped. On PostgreSQL: 1,753 passed, 168 skipped, 1 failed. The screens: 225 passed, 3 failed. The four failures, each looked into:
  - Three screens tests (claims, and part b of the project pages in both looks) waited in vain for a page that had its answers: the test browser held them back for 5 to 10 s after a click, on a busy computer. Repeated on the same build: 50 of 50 passed. A page of Baton's in a whole browser never did so in 3,800 rounds. The next candidate switches that behaviour off in the test browser (BAT-286).
  - A test of who is asked for a plan (302, on PostgreSQL) threw after its last check: its own stand-in for the server was at work on a read as the page closed. Repeated: 19 of 20 passed. The race, forced, failed 15 of 32 runs, and none of 32 with the next candidate's correction.
- One server test in the API suite (proposals, on PostgreSQL) was answered busy as it set up its server, after 5.9 s on a budget of 5 s. The computer itself stood still: the database's log, which has a line about every half second, has none for 8.5 s at that moment. macOS's file-event service had taken 61 GB of memory, and the swap space was full. Repeated: 3 of 3 passed.

## Known

- Tickets let go by the fault in BAT-277 before this version stay let go; add the wait again where it still matters.
- A ticket of a project can wait on that project, and then neither can finish (BAT-278). A person can cancel the wait.
- At the first minute after the upgrade, tickets whose claim ran out in the last 30 days and whose hours are over go back to a ready state, where the workflow has that move. For those that stay, nobody is asked to look when their hours ended more than a day before.
- The projects' workflow has no move back, so a project whose agent's claim runs out in Shaping asks its person to look after the hours; its own page does not say that it is quiet (BAT-281). A project in Building is worked through its tickets, so nothing is said of a claim on the project itself.
- Quiet hours run on while the server is off, so tickets can go back at its first minute (BAT-282).
- With five boards open in one browser, one gets no updates (BAT-279); this is older than this version.

## Install

Installed as df8a2b81 at 2026-12-26 01:34 (no migration). The server was down for about 12 seconds. The audit passes on the live data, stored files included.
