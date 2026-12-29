# Candidate-80

## What it does

- **Tickets are found by the words in them (BAT-296).** `search.query`, and `baton search WORDS`: the tickets that have every word, each anywhere in the title, summary, entries or steps, closed ones too, in one workspace or in all the caller's. A row says where the words stand and shows the sentence.
  - A key comes first, then titles, then the ticket changed last. A short word must begin a word; a longer one is found inside others too. Capitals and accents do not matter.
  - The words are looked for in a folded copy of each text (`search_text`), written in the command that writes the text. A redaction takes the words out of it in its own command.
  - Two searches run at once on a server, one of each caller; the next waits its turn and holds no connection. One whose caller leaves is ended.
  - An archived workspace is not looked in; named, it says so to its members and to nobody else.
  - The text every session starts with tells an agent to look before it files a ticket.
- **One workspace gone no longer silences the others (BAT-303).** The place that `baton wait` keeps names every workspace; with one of them archived, or no longer the agent's, the server refused it at every call.
  - The 404 names the workspace in `workspace`, and so does a refused session start. `baton wait` goes on without it and says so once; one that comes back is said too.
  - `baton listen` starts in the workspaces that are left, also when the agent lost its role in one, and its inbox says so. Each later start tries every role again.
  - `baton session start --replace` refuses to lose claims also after one workspace is gone, and `--rotate` needs no role there.
  - An open board, project or Progress page stays live when another workspace of its reader's is archived; the Dashboard and Decide read again.
- **Reply (BAT-78, first part).** An entry somebody else wrote has Reply at the end of its head, and the key `r` does it for the entry the keyboard stands on. It opens a note that begins with the writer's handle, so the writer is told. In a narrow head an old entry's age is a few letters ("5w"), its full date in the title.
- **The first steps work as they are written (BAT-304).** README and guide start with a release's download. `scripts/fresh-install.sh` runs the README's commands from an empty folder to an agent's first ticket, with a build made beforehand or from source, and fails at the line that does.
  - A command that waits for its directory's lock says so on standard error; when an enrolment request holds the lock, at once, with what it waits for, until when and how to go on without it.
  - `baton enroll --request` refused beside a live session says that nobody was asked. An enrolment that takes the place of another agent's, or another server's, in the same directory says whose token is gone.
  - *Enrol an agent* starts the role on the workspace's default.
- **No package of the web UI has a known advisory (BAT-305).** DOMPurify 3.5.2, markdown-it 15.1.1, React Router 8.5.5, Vite 8.4.3. markdown-it had one that reaches Baton: a crafted text of 64 KB took 0.2 s to draw, growing with the square of its length; it takes 4 ms. `go.mod` names Go 1.27.5.
- **A sign-in link whose next address a browser reads as another site opens the Dashboard (BAT-306)**, not an empty page. Signing in returns to the place on the page (#) a link named, and a link's token never goes into the address's query.
- The README says how a Mac's launchd limits a server whose job file has no `ProcessType`, and what to set.
- Add agent's *A new agent…* opens on a new agent also when nothing was typed.
- Approve plan and Accept outcome name the planner once the page has read who it is. Approve plan sends the place its dialog says; refused because Now filled meanwhile, or with the project's place changed by somebody else, it says so in a person's words, and the next dialog says the place there is now (BAT-275).
- **The review of a workflow change says what a coordinator gains or loses by it (BAT-301)**, also when only the order of the states changed.
- **No hidden characters in names (BAT-300).** A workflow takes no new name of a state, a move, a label or a role with a character a reader does not see, as a workspace's name does already. Names stored before stay as they are, drawn with its code.
- **What `baton` prints for a person shows control characters as their codes (BAT-302)**, so that somebody's text cannot act on a terminal. `--json` and the bytes of files are as they were.
- **Migration 12012** makes `search_text` and `search_fill`, empty. The server fills the copy at its start, beside its other work, and `search.query` says so while it is not whole (`filling`). A start after an older build ran on the same data fills it anew.

## Checks

The full check ran on 491c8fc8 on 27 December 2026, from 17:31 to 19:29, in four parts, with Go 1.27.5, which the installed program is made with too. What was installed differs from it in one file of the web UI (LeaveGuard.tsx: Discard, below) and in tests.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none. The API suite on the real operations, on both engines: ok but for `internal/ticket`, whose size test gave a severity a name with hidden characters, which a config now refuses. Mended; the package then passed whole in the same mode.
- The guard cases: 3,027 in 49 packages. Six named two tests of `internal/cli` that ran in another order than the check looks them up by. Mended; the 84 cases of that package then went as expected, and the package passed whole with the race detector.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 3,120 unit tests, the build, the README's first steps, both name scans and the web's 290 guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,821 passed, 170 skipped. The screens: 228 passed. On PostgreSQL: 1,817 passed, 171 skipped, 3 failed:
  - Two of leaving a page with unsaved text (191-new-document, 192-whole-text): a fault older versions have too. Back moves the address, and the page puts it back while it asks. Discard pressed before that was done did not leave the page. Mended: Discard waits for it (BAT-308). A new test presses it in that moment; it fails with the version before in Chromium and WebKit. The mend's reader found two more ways to lose the text, both older: Back pressed twice at once, and a link pressed the moment Keep editing closes the question. Mended too, each with a test that was red first in both browsers.
  - p35-app-bar pressed Manage 10 ms after the window had widened, while the bar still measured itself. The test is mended.
- All browser tests ran again on feeeadb5, which has the first mend: 1,823 passed on PostgreSQL and none failed; on SQLite 1,823 passed and 1 failed. That one (190-section-edit, a picture in a section) waited for the picture's name where the page showed the picture itself already; the test is mended.
- With the last mend, on the installed code: 3,120 unit tests, and the 19 browser files that leave a page or go back, three times each. On SQLite 596 passed and 1 failed: 204-config-cards measured the contrast of a button in the tenth of a second in which it turned from Save to Discard. On PostgreSQL 587 passed and 7 failed, all within one minute in which another job had the computer at a load of over 50. Two days later, on a quiet computer, the four files they were in and the three of Discard ran five times each on PostgreSQL: 420 passed, none failed.
- Before the full check: the whole Go suite on both engines without the race detector, 58 packages, all ok. No package of the web UI and nothing in the Go version has a known advisory.
- On a copy of a server's real data (222 MB, 2,698 tickets) the migration took 2 seconds, the database grew to 271 MB, and `baton search` answered in 0.02 seconds.

## Known

- A place that was dropped is not kept: what happened in a workspace while it was away is not told when it comes back. `baton needs` says what is still owed there.
- A listener hears a workspace that came back at its next session start, at most 23 hours later.
- Decide with one workspace says "Not live" where the board says that the workspace is archived.
- Typing mistakes and plurals find nothing. The Docs search does not fold an accent typed as a character of its own.
- The search has no box on the pages yet (BAT-D136).
- At 10,000 tickets with 100 MB of text a search takes 1 to 210 ms on both engines. One of a single letter that begins a word in fewer than ten tickets reads every text: 0.7 s on SQLite, 1.6 to 2.2 s on PostgreSQL.
- What a killed `baton enroll --request` leaves in its directory (`.lock-note`) is removed by the next command that takes the lock. Where that command may not write, it can be shown for another command that holds the lock.
- Approve plan waits without need when the project's place could not be read, a place was picked, and the read came later. Cancel, and approve again.
- A link to `/me#connections` or `/me#keyboard` opens the page at its top.
- A build before v0.2.0-dev.72, run in between on the same data, is not noticed by the search copy's start.

## Install

Installed on 29 December 2026 at 22:45 as 0fd1c4a0. The server was away for 22 seconds, migration 12012 included, and the audit passes on the live data, stored files included.
