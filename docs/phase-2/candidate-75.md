# Candidate-75

## What it does

- **A calmer app bar (BAT-66, BAT-291).** Dashboard, Projects, Board and Docs stay in the bar. Team, Templates, Config, Grants, Lint and Server admin stand under one menu, Manage, each for the people who may see it; a person with a single one of them keeps it as a plain link. A phone's Menu has the same places under the same heading, scrolls inside the screen, and stands over the New ticket button, so Sign out can be reached on a short phone.
- **Pictures of the result (BAT-66).** When a look was chosen on a ticket from pictures, and an agent sends the ticket for review with no picture of what was built, the move stands and Baton asks the agent for one (`result_picture_missing`), by `ticket.transition` and by a hand-off. A project's own move is not asked: its tickets are.
- **An approval says who gave it (BAT-292).** `ticket.get` said that a person approved a ticket that an agent had approved, where a workspace lets agents approve. It says `agent` now.
- **A server put back from a backup is noticed (BAT-285).** The place a reader keeps in the events now carries a mark of the event it stands at. When a server's data went back to an older backup and then on with other events under the same numbers, an agent's wait, its needs, a listener and an open page are told (`restarted`), say so once, and go on from the present state. Before, they missed the new events and nobody was told. A command line released before this one is given places without marks, so a server can still be put back to the version before.
- **When the server was away is kept (BAT-289).** A quiet ticket's hour holds over a second start, a person who was asked about a ticket is not asked again for a stop, and one whose hour ends after two starts is still asked.
- **A finished project's line fits the person who reads it (BAT-288).** It names who makes the move, a person at edit level, one with a role, or both, where the reader may not. On a narrow screen its words stay whole and the project's title is cut. Reopening a project names its states as projects do.
- **One bar at a phone's foot (BAT-290).** While a decision that is open on a project's page has its Send bar there, the project's own buttons stand in their place on the page.
- **Small.** The line of a ticket that went back to Ready stands where its return does. The API drift check runs under `sh`. `digest.get` takes a place as `next_after` gives it. As the window grows narrow, Menu takes the keyboard's place only when Manage has it.
- **Tests.** A made-up person can act from several goroutines at once. An open menu is measured within a frame, as a person sees it. The late-font test stands at a width where the font decides the shorter bar's fit, and the live-stream test expects a place with its mark.
- **One small migration (12009):** a column on the server's own row, for when it was away. The version before opens the same data.

## Checks

The full check ran on 0c2a28a3, from 05:50 to 08:19 on 26 December 2026, in four parts beside each other, on a Mac whose memory was full. Seven tests failed, none of them for a fault of the program: three tests were wrong and are mended in what was installed, which differs from what was checked by those three test files only; three met a moment when the whole computer stood still; one clicked while its page was still filling in.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok but for one test, below. Fuzzing, 60 s each: nothing found. API drift: none.
- The guard cases: 2,963 in 48 packages, all as expected. One package's own tests, run first with every guard on, had the failure below.
- Web: types, 2,901 unit tests, the build, both name scans and the web's guard cases: ok. 1,000 rounds of the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,771 passed, 168 skipped, 4 failed. On PostgreSQL: 1,767 passed, 169 skipped, 7 failed. The screens: 228 passed.
- The failures:
  - The live-stream test (109) expected the page to ask for events from a place without a mark; since BAT-285 the place carries one. Run after it was mended: 3 of 3 passed on each engine.
  - The late-font test (209) needs a width at which the font decides the bar's fit. The shorter bar moved that from about 1,315 pixels to about 1,215. Moved there: 6 of 6 passed, and red in WebKit when the bar does not wait for its fonts.
  - The API suite on the real operations: the test of the places a command line is given (`TestPlacesForCommandLines`, both engines) expected its own workspace first in the list; a real setup makes another before it. Mended: passes in both kinds of world, and is red with its guard off.
  - The focus page's test (151) in WebKit on PostgreSQL clicked 40 ms after the page appeared, as a line above the button arrived and moved it, and missed. By itself 10 of 10 passed. The test waits for that line in the next candidate.
  - Two browser tests on PostgreSQL (134, 154) and one test of `internal/wait` had a write refused as busy after 5 seconds, the limit. PostgreSQL's logs show no lock held there: statements in three separate servers ended together after 5 to 8 seconds, those of the one that does not wait for the disk too. By themselves they passed 10 of 10, 10 of 10 and 6 of 6, and the package passed whole with the race detector. The check before had the same stalls in its logs. Their cause is not known.

## Known

- A command line released before this one is not told that a server went back to a backup, unless its place is past the server's head; it is once it is updated.
- An agent's own program that keeps marked places has them refused by a server put back to the version before (`400 validation_failed` on `after` or `since`): send them without the dash and what follows. The same holds for the places this command line has saved, when an older command line reads them against an older server, and for `baton call`, which sends a place as it is given.
- If a server cannot store at its start that it runs, and then crashes, the next start takes it as away since the stop before, and a person may be asked once more about a quiet ticket. The same holds when a server is put back to the version before for a while and then upgraded again.
- On a phone, when someone else closes the decision a reader has open on a project's page, the page can move by up to the height of one bar.
- Two tickets can still wait on each other through a third, and a restored project can bring back a wait on itself (BAT-287).

## Install

Installed as 475b81b7 at 2026-12-26 08:19, with migration 12009. It differs from what was checked by the three mended test files, and by the records of candidates 73 and 74. The server was down for 16 seconds. The audit passes on the live data, stored files included.
