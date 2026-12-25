# Candidate-72

## What it does

- **Team's dialogs send only what they show (BAT-265).** Add agents, Add connection and Invite a person wait until the accounts they need are read, say so, and offer a failed read again. The server is asked whether a typed name has an account at the moment it is added, so one that exists is not made again. Cancel sends nothing more and says what was made by then, or that it is not known. What is shown once, such as a code or a link, stays on screen. A double click or a held key on the button that asks for a stronger permission does not also give it.
- **A project's plan waits on the person who asked for it (BAT-245).** The Dashboard shows it as theirs. The others who may approve projects see one quiet line, and may still approve it. Share… on the project asks one more person to approve or to weigh in, as on a ticket. Where the asker can no longer approve, everyone who may is asked. `wait.get` and the approval part of `ticket.get` say who asked (`asked_by`).
- **Approve plan waits until the plan is read (BAT-275).** Until its steps, tickets and place are on the page, the button is held and the page says why; what could not be read is offered again. Send back… is there throughout.
- **A permission added on Team works at once (BAT-68).** It reaches the agent's running session, which is told what it gained, once. Taking one away ends the session, as before. An opened agent on Team shows the connection in use first, with what the agent may do and a button for each permission it lacks; one that decides, proposes or adds agents asks once more. Connections not in use fold into one line. A change refused because someone else changed the connection says who did, and the next press goes by what it holds now.
- **What Baton tells a session reaches its agent (BAT-276).** Notices, such as a claim taken over, came with whichever reply was next, and the commands and the hook that read that reply themselves dropped them. Every command now says them on standard error unless it prints the reply; `baton wait` says them as they come; the Claude Code hook adds them to the agent's context, each once an hour at most, and keeps one until it has been shown.
- **A state that does not exist is refused in a list (BAT-273).** `ticket.list` with a state the workspace does not have names the one meant, where a name in words was sent, and those there are. It returned an empty list.
- **Previews take turns (BAT-274).** The accounts that brought the pictures take turns, first tries go before retries, and a round ends after ten seconds with at least one picture for each account. Many slow pictures from one account no longer hold up everyone's.
- **The keyboard on the board (BAT-270).** When a card is moved to where none is drawn, a hidden column or a phone's other state, the focus goes on to the next card, also when it was approved in the review step. A decision's card names the state a project waits in by its name, not its key.
- **One voice.** Not fixed and Not done on the Dashboard are said once to a screen reader.
- **Tests:** each page of a browser test keeps a timer going, so the cut-down Chromium does not stop running it (BAT-272); six browser tests that depended on timing.
- **No migration.**

## Checks

The full check ran on 6ce0b004, from 17:56 to 20:46 on 25 December 2026, in four parts beside each other. What was installed differs from it by two demos and the README only (a761fd18, b0c3d4ae, 744c8950, 5cf27d22).

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none. The guard cases: all 2,871 in 48 packages as expected.
- Web: types, 2,780 unit tests, the build, both name scans and the web's 244 guard cases: ok. 1,000 rounds of the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. Browser tests on SQLite: 1,738 passed, 168 skipped, 1 failed; the screens 228 passed. On PostgreSQL: 1,739 passed, 168 skipped.
- Three failures, each looked into:
  - The board after Back from a ticket's full page (p26, in WebKit on SQLite) said "Connecting" for longer than the test waits: the browser acted 6 s late on an answer it had after 1 s, on a busy computer. Repeated: 30 of 30 passed, and it passed on PostgreSQL.
  - Slice 2b's follow-up demo expected that a permission added to a connection waits for the agent's next session, which this candidate changes (BAT-68). The demo is corrected and passes on both engines; the README said the same and is corrected too.
  - The projects' demo expected everyone who may approve a project's plan to have a row for it; this candidate asks the person who asked for the plan (BAT-245). The demo is corrected and passes on both engines.

## Known

- A server.stop that meets a busy database for its whole 10 seconds is not recorded, and the next start says so.
- `handoff.write` closes no wait and does not say that one is open; an entry of type handoff does both.
- An approved ticket's closing move is not checked for the roles it allows or for open items, so an agent can be told of a move it is then refused.
- Some large pictures have no preview because of the memory they take: lossless WebP past about 14 megapixels, WebP with lossless transparency past about 10, and progressive, CMYK or interlaced pictures past 15 to 45, by kind. Some of the WebP ones had one before; previews that exist stay.
- Going back to the version before leaves a picture that ended the server at "On its way" until the next upgrade.
- A second permission pressed on Team while the first is on its way is dropped without a word; pressing it again works.
- On a ticket whose approving move names roles, a share to approve may outlive the role.

## Install

Installed as 27824777 at 2026-12-25 20:47 (no migration). The server was down for about 16 seconds. The audit passes on the live data, stored files included.
