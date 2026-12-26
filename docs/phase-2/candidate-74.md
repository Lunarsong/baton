# Candidate-74

## What it does

- **Every open tab is told (BAT-279, BAT-280, BAT-284).** A server holds at most four waiting reads for each session, and every open tab held one, so with five boards open in one browser one got no updates and did not say so. A tab out of sight for ten seconds now gives its read up, and reads what it missed when it is looked at again. A tab that is refused a held read asks every few seconds and stays live. A read that only asks what is new (`event.list` with `wait=0`) answers at once and takes no place. A page read that is never answered ends after 45 seconds and is asked again. A page that the Back button brings back goes on from where it was; words half written and an answer held for its undo are kept.
- **A project whose tickets are all closed says so (BAT-283).** While it is being built, the people who can move it have a line in Check, once its every ticket is closed and no open step is without one. Its page has a button for the move the line names, into Checking in the seed, also while somebody holds the project; it then says whose claim the move ends. A step without a ticket is told to the planner, or to the next person once the planner can no longer act, and to nobody who may only view.
- **A project's page says when its agent went quiet (BAT-281)**, and that its person is asked to look.
- **A ticket is not made to wait on its own project (BAT-278).** A wait, a parent or a merge that would have a ticket wait on a project it is part of could never end. A new wait or parent is refused in words that name the wait; a merge drops the wait, and undoing the merge opens it again.
- **Quiet hours after the server was away (BAT-282).** When the server comes back from a stop, or its computer from a sleep, a quiet ticket stays an hour more at least, or its workspace's hours where those are shorter. A wait that was over before stays over, so nobody is asked twice.
- **Tests.** The test browser is told not to hold a page's answers back after a click (BAT-286), and a route that a test answers itself fails nothing once the page is gone. The fuzz step tries new inputs for its whole minute: it spent most of it shortening the first one that reached new code.
- **Small.** A card that is quiet and Not moved says both. An agent whose ticket went back to Ready and was closed since is told in one line, not two. The setting for quiet hours says that they hold for a project being shaped too.
- **No migration.**

## Checks

The full check ran on a6f8def1, from 02:30 to 05:09 on 26 December 2026, in four parts beside each other. It ended with four failures, in three tests. Each is the test's own fault, and each is mended for the next candidate; what was installed is the commit that was checked.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok but for one test, below. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none.
- The guard cases: 2,950 in 48 packages, all but two as expected, below.
- Web: types, 2,875 unit tests, the build, both name scans and the web's 278 guard cases: ok. 1,000 rounds of the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,767 passed, 168 skipped, 1 failed, below. On PostgreSQL: 1,768 passed, 168 skipped. The screens: 228 passed. No test waited in vain for a page that had its answers (BAT-286); the check before had three such.
- The failures:
  - `TestSortStepsOnce` (sorting a plan's steps, SQLite): the race detector found the tests' own client reading and keeping a person's token without a lock, in a test where one person acts three times at once. Repeated: 1 of 12 runs; with the client mended, none of 15.
  - A browser test of a menu at the window's foot (221) found it 8 pixels too low. The page moves an open menu with its button once a frame, before the frame is drawn; the test measured between two frames. Repeated under load: 7 of 210 failed so, each to the pixel; measured in a frame, none of 180.
  - Two guard cases, `quiet_away` on each engine, never ran: they name a test whose parts stand in another order than the guard check reads. Run by hand on the same commit, the test fails with the guard off on both engines, as it must, and passes with it on.

## Known

- A project whose every ticket is closed has no line for a person when it has no ticket at all, its steps ticked by hand; when its asker is gone or may only view and no person is assigned; and while an agent holds it whose person may only view. The agent itself is told. A paused project keeps its line.
- Where the projects' own workflow lets only a person at the projects permission's edit level move a project to Checking, a person below that level can be told to make the move, and is refused (BAT-288). Baton's own workflow has no such rule.
- A server restored from a backup keeps its epoch, so an agent's own reader of the event stream is not told that history was cut (BAT-285).
- Two tickets can still wait on each other through a third, and a restored project can bring back a wait on itself (BAT-287).
- After a second start within the hour, a quiet ticket that stays where it is, because its workflow has no move back, has no more than its own hours. If no command ran between the end of its hours and a stop, its person may be asked once more. And if that person acknowledged the row between the two starts, they are not asked again (BAT-289).

## Install

Installed as 3009b610 at 2026-12-26 05:14 (no migration). It differs from what was checked by candidate-73's written record only. The server was down for about 7 seconds. The audit passes on the live data, stored files included.
