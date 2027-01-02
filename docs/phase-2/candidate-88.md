# Candidate-88

## What it does

- **Agents' calls cost the server less (BAT-338).** An agent's notices read what it holds once, and of the reasons for which a ticket has not moved only those that tickets in those states can have. On a copy of a large board on SQLite: `config.get` of an agent 4.0 ms where it took 11.4; the newest events of a ticket 7.7 ms where they took 118; a rare type of event 0.3 ms where it took 55; `event.list` of a decision 1.9 ms where it took 45.8; `similar.stats` 577 ms where it did not end in 50 s. The dashboard's whole read shows no clear gain on SQLite. The answers are the same as before, compared byte for byte on both engines.
- **Scan ends with an answer on a large board (BAT-339).** A page of `lint.scan` ends by how much it has read (5,000 texts or 2 MB), in each of its three scopes, and carries the place to go on from. The Lint page reads on by itself to the end or to 50 matches, and says that nothing was found only at the end. A text with more than 8 KB of matches no longer holds the scan for ever, and a page of attachments that was cut no longer loses matches.
- **No writer of entries can forget the event that a long ticket's outline needs (BAT-337):** in tests, a read fails where an entry was written with no event that names its ticket.
- Three tests no longer judge by the clock, or by a page that is drawing itself anew.
- No migration.

## Checks

The full check ran on 49e2abe6 on 2 January 2027 from 10:58 to 16:32, in four parts, with Go 1.27.5, which the installed program is made with too. In the first four hours the computer did other heavy work too, not this project's: its load was between 20 and 62 on 16 cores, the check's own share included. 16 tests failed in those hours; each passed when it ran once more by itself at the same commit, at a load of 11 to 14.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: 83 ok at once. In the piece of `needs` one test failed, TestNeedsUnderLoad, which gives the server 2 s for a read: parts of the list were left unread on SQLite; on PostgreSQL a read ran past its limit, and a part that ran out was stopped by closing its connection.
- The guard cases: 3,413 in 49 packages, every one as expected.
- The soak: 1,000 rounds on each engine, alone on the computer: passed, without a violation. The find acceptance on both engines: passed.
- Web: types, 3,500 unit tests, the guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 2,100 passed, 177 skipped and 2 failed: 26-markdown:119 on desktop and phone (drawn in 127 and 103 ms, where 100 are allowed). On PostgreSQL: 2,086 passed, 180 skipped and 13 failed, each on a wait that ran out, none on a wrong answer:
  - a part of the page not there within 5 s: 152-focus-proposal:123, 185-approve-undo-deny:123 and 162, 247-auto-ask:110, 255-steps-fold:135, 293-approval-lean-held:11, 302-plan-asker:175, and 238-picture-in-place:17 in WebKit;
  - the test's 60 s run out: 18-accounts:21, 246-auto-no-fit:45, 248-auto-composer:26, 251-picker-config:74;
  - a write that waited over 5 s for its workspace: 252-auto-coordinator:67.
  - Eight of them ended between 14:12 and 14:28. PostgreSQL's log of that time shows writes that waited for another write, which itself had no statement over half a second, the least that the log records.
  - In the whole pass the log has 1,378 statements over half a second: 1,217 made or dropped a test's database, 157 waited for a workspace's lock, and 4 were others. Candidate-87's pass, without these changes, failed 12 tests in the same ways and had 962, in the same parts.

## Known

- 26-markdown:119 still judges by the clock, so it can fail on a busy computer.
- A single zip with more than some 40 MB of text may pass the 5 s that a read has on a busy computer. The Lint page then asks again with 30 s; an agent that calls `lint.scan` itself is told busy.
- Of a text with more than 8 KB of matches, Scan names the first ones; the rest show in a new scan once those are redacted.
- A page of events of an old project costs by the board's age (BAT-340).
- The words of `lint.scan` in the API reference still name 64 MB for a call over attachments, which is the most it may be and no longer what it reads.
- A session ends when its computer changes network (BAT-330).
- What candidate-87 lists as known holds, but for BAT-337 and BAT-339, which are mended here.

## Install

38f987d8, the merge of 49e2abe6 with candidate-87's record and no other change, is released as v0.2.0-dev.85. Known security faults in what it is built from: none. The trial ran on a copy of the live data as they were on 1 January, before dev.82: it started, and the audit was right over 78,933 events.

Installed on 2 January 2027 at 16:44 UTC, after a backup; the server was away for 5 seconds. `readyz` answers, `audit verify` is right on the live data, and the page's files are those of the release. There is no migration, so the way back is the program of dae6a27b alone.
