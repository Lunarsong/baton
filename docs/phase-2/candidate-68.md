# Candidate-68

## What it does

- **An answer typed on the Dashboard is always an answer (BAT-260).** Typed before its question had loaded, it could be stored as a note, its question left open. The box now answers that question from the first key.
- **Projects say whose decision they wait on, yours first (BAT-259).**
  - A blocked ticket names the most urgent decision its reader can answer. What asks you by name or role comes before what any person may do.
  - What you owe a project comes next: a question, an approval or any other wait the Dashboard lists as yours.
  - A decision asked of any person is offered to everyone who may answer it.
- **Importing a document with pictures needs the attach permission (BAT-257),** as attaching a file does. The text alone needs write.
  - Attach starts ticked wherever a person makes an agent's connection, and `baton enroll --request` asks for it.
  - The approval page says which of the permissions asked for a connection does not hold.
- **An agent's session starts with every open question that waits on it (BAT-53):** who asked, when, and the command that answers it, each of which runs as printed. On Windows it says how to give the JSON in PowerShell.
  - A question to a role waits on an agent only while its session acts in that role.
  - A coordinator's questions to any person come after its own, outside the count.
- **Signing out shows less of you (BAT-217):** no Sent stays on the sign-in page, and an answer that did not go is named by its key alone.
- **Layout:**
  - on a phone, a project's menu sits beside its title (BAT-221);
  - Send back to shaping… and Reopen… end the project's line, above the brief (BAT-222);
  - the app bar's links tighten before the workspace's name is cut (BAT-224);
  - at 400% zoom, Send stays clear of the app bar.
- **Shown late, shown right:** an answer that arrives while a ticket loads gets its bar, and Send back… names the planner once the page has read who that is.
- **Busy computers:**
  - a picture whose preview takes over 20 seconds to draw is tried again for up to 17 minutes, where it was said to have no preview for good;
  - `baton wait` leaves its place even when its time ran out before the server first answered, so the next one misses nothing.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, with mutants, and reviewed by someone else.
- **Race, both engines:** the first run found faults in five packages. In `internal/core` a test hung when the sign-in check used up its read's time. In `internal/attach` and `internal/thumb` a slow preview was given up for good. In `internal/cli` a first `baton wait` whose time ran out saved no place. `internal/ticket` passed everything it reached and ran out of its 90 minutes. The four were corrected and passed again; `internal/ticket` passed whole in three parts.
- **Web:** the build, the bundle scan, 2,644 unit tests, and the pages recorded for the name scan. The screens (228) ran on the same web source before the last changes, which touch no page.
- **Playwright on SQLite:** 1,689 passed and one failed, on a phone: the picture viewer's Previous and Next lose the keyboard's focus at the first and last picture. It passed three times when repeated; the fault is older and is mended in the next version.
- **Playwright on PostgreSQL:** 1,688 passed. Two never started, their test server taking over 20 seconds to come up on a stalled computer; both passed when repeated.
- **API suite, fuzz, guard check, API drift:** the API suite passed on both engines, fuzz and the API comparison passed, and each of the guard check's 2,772 cases came out as expected.
  - Its first runs, with every guard on, failed in four packages on a computer that stalled. In `internal/attach` a test gave slow uploads 0.3 seconds to begin; in `internal/needs` and `internal/redact` tests of something else met the read limit. Each passed when repeated. `internal/ticket` ran out of its 45 minutes, having passed everything it reached; it had passed whole in three parts.
  - Three cases on PostgreSQL ran past five minutes and showed their failure when given longer.
  - The next version gives a test's server, a package and a case more time.
- **Demos, soaks, find acceptance:** every demo passed on both engines, and the soak on SQLite passed its 1,000 rounds. On PostgreSQL the soak stopped twice on a computer too busy to answer: once while setting up, and once at round 959, where it took a busy answer to one of its own reads as a fault. With the next version's soak, which asks again, it passed 1,000 rounds against this version's server but for the stop, which there tries again. The names check was skipped, having no list to read; the changes were scanned for names by hand before the push.

## Known

- A server stopped while its database is busy may not record the stop. The next start then goes by the last event before it, as after a crash. The next version tries again.
- On a phone, a Dashboard row reached with the keyboard may sit partly under its section's heading, and the picture viewer's Previous and Next lose the keyboard's focus at the first and last picture. Both are mended in the next version.
- The app bar still cuts a workspace's name by a few pixels beside a handle of 20 letters and a count over 99.
- On a phone 320 pixels wide, the workspace's tile overlaps Dashboard in the app bar.
- The round + button covers the corner of a row while a page scrolls; every page leaves room for it at its end.

## Install

Installed as 210c4d8b at 2026-12-24 22:55 (no migration). The server was down for about 20 seconds. The audit passes on the live data, stored files included.
