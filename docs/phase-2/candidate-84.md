# Candidate-84

## What it does

- **A project's page tells what happened (BAT-82).** Its Activity shows its moves between the notes, one quiet line for each turn: sent back, approved, moved, paused, its tickets opened and finished, live as they come. Near the top a line says what is new since its reader last looked, and Show goes to where that begins. What a reader reads stays where it is when something comes in above it. `event.read` reads a history back from its end with `order=newest` and `before`.
- **An agent that proposes a workspace may join it (BAT-4).** When the proposal says so, its card says it first, with what the agent will be able to do there. It joins under ordinary roles, over the connection it proposed from, with exactly what the approver read, or the approval is refused.
- **An agent may make workspaces ahead of time (BAT-4).** Under Server admin, a person who runs the server lets one agent, over one connection, make up to 5 workspaces within 30 days. Each stands in Check. The permission ends there, in its list, with *Revoke* on the connection, and with its giver's own right; an ended one does not come back. Removing the agent from one workspace does not end it.
- **Redacted text leaves the database's own files (BAT-32).** On SQLite a clear writes the file anew some seconds after the last redaction and empties the log. Reads go on; a save waits for it, for 5 seconds of writing at most. Over 512 MiB, or when it took longer than that, `baton redaction clear` does it with the server stopped. What an earlier run of the server left, redactions of earlier versions too, is cleared a minute after a start. *Redact…* and Server admin say where the old text may still be. PostgreSQL's files are its own server's to clear.
- Migrations 12013 (workspace grants) and 12014 (when a redaction was cleared).

## Checks

The full check ran on 5b78c570 on 30 and 31 December 2026, from 22:56 to 02:49, in four parts, with Go 1.27.5, which the installed program is made with too. **What was installed differs from it in four test files** (e3360cad to 25ea2231): the program's code is the same.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: 80 ok and 4 failed at first. The four were mended or explained and run again whole at 25ea2231: ok.
  - Two were tests of what goes on beside a clear, which rested on how fast the computer is: a slow clear in a test's own setup, 700 ms for thirty saves, and the 5 seconds a clear may take where that was not the question.
  - One had listed an agent's scopes in an order, and with levels, that a real connection does not have.
  - One, a time limit in an old test of workflows, was passed while other tests were run beside the check. Its time is the same as in candidate-83.
- The guard cases: 3,225 in 49 packages, every one as expected.
- The soak: 1,000 rounds on each engine, and the find acceptance on both: passed.
- On a copy of a database of 290 MB, made ready for this version, a clear took 1.1 to 1.5 seconds in three runs, and the server answered all the while.
- Web: types, 3,413 unit tests, 319 guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 2,025 passed, 174 skipped, none failed; on PostgreSQL: 2,023 passed, 176 skipped, none failed.

## Known

- A clear that fails for another reason than room or time is tried again after up to 64 minutes, and no page says that it fails. A clock set back by an hour after a clear holds the next one up for that hour.
- An admin who does not run the server has no page that says when the file is clear.
- A lint rule made of the redacted words keeps them in the database.
- Nobody is told when a permission to make workspaces ends by the way, with a connection or a right; its list says it for 30 days. A restored backup brings back those that ended since it was made.
- Check reaches back 30 days, so a giver who is away for longer finds an agent's workspaces in the permission's list only.
- Where every entry a project's page has read is new to its reader, the line near the top says at least how many there are and not of which kind. Past ten pages of history it may leave older news out. The first line after the upgrade may name an earlier look than the last one.
- What candidate-83 lists as known holds; its test of a waiting search is mended here.

## Install

Not installed on its own. Candidate-85 holds it; its record says where that was installed.
