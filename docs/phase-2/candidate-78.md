# Candidate-78

## What it does

- **An agent proposes a new workspace, and the person it names approves it (BAT-4).** `workspace.create` can be sent as a proposal: a key, a name and the admin, an operator of the server who is a member where the agent asks.
  - Only that person can approve it. Everyone else who reads it is told who can, and may deny it. When the person no longer runs the server, has left or is disabled, it says that nobody can approve it.
  - The card says what approving makes. It warns when the key is used already, when a key reads almost the same (O and 0), and when a name is another workspace's but for letter case, spacing or characters nobody sees.
  - Once approved, the page says that the workspace is made, and one button adds the agent that asked.
  - An agent may propose three in 24 hours.
  - Nothing is made ahead of a person's approval, and the agent does not join by itself.
- **A workspace's name holds no hidden character.** Control characters, formatting ones and blank letters are refused in a new name, but for the two joiners that some scripts need. Names given before stay as they are.
- **The first page after a start is quick (BAT-293).** A start reads the SQLite database file into memory once, up to 1 GB, beside its first requests. On a copy of a working server the first Dashboard count took 120 ms where it took 404. One line of the log says how much was read and how long it took.
- **The Projects page reads its projects in one request (BAT-293).** It sent one for each project. `ticket.list with=project` gives each project's figures with its row, computed for all of them at once: 23 projects of a copy of a working server take 31 ms where the 24 requests took 53, and 33 ms of processor time where they took 267. 1,378 answers compared, none differs. When a read again fails, the page keeps the figures it had, under a notice with Try again.
- **Tests.** Two browser tests wait for what they read (p18, p30). The tests at the write limits name their workspaces within the new rule; the storage list keeps one older name with control characters, the longest there is.
- **No migration.**

## Checks

The full check ran on 389295eb on 27 December 2026, from 04:20 to 06:15, in four parts side by side: no test failed. What was installed is what was checked.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none. This part took 1 hour 41 minutes.
- The guard cases: 2,987 in 48 packages, every one as expected.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 2,974 unit tests, the build, both name scans and the web's 283 guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,805 passed, 170 skipped. On PostgreSQL: 1,804 passed, 171 skipped. The screens: 228 passed.
- Before it, the whole Go suite ran once on SQLite without the race detector. It found six tests at the write limits whose workspace names the new rule refuses; they were mended before the check.

## Known

- An agent that proposed a workspace joins it in a second step of the person's; it is not asked for in the proposal.
- Nobody is told when the person a proposal names stops running the server: the page says so to whoever opens it.
- On a Mac short of memory the system can drop what the start read before a page needs it.
- On Linux and Windows the read at the start was not measured.

## Install

Installed on 27 December 2026 at 06:15 as e4fc889a. The server was away for 8 seconds, and the audit passes on the live data, stored files included. It read the database, 221 MB, into memory in 59 ms.
