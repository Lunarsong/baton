# Candidate-86

## What it does

- **An answer counts for the words it was given to (BAT-326).** `as_read` on an answer names the question, or its correction, that it was given to. When other words hold by then, the answer is refused with them, nothing is kept, and the page holds what was typed for the next press. An answer of before a correction says so in one line, and an answered question shows its corrected words with the first ones below. `baton needs`, `baton wait` and the digest print the commands with it; to an older server they leave it out.
- **An edited lint rule's or allowed text's old words leave the database file (BAT-324).** An edit after a redaction owes the workspace's latest redaction a clear again, so the old text goes within about a minute, and Server admin, Lint and `baton redaction clear` say so until then. After the upgrade one clear runs for the edits since the last redaction. On PostgreSQL nothing is owed.
- **Redact… names the allowed texts that hold the redacted words (BAT-328)**, before and after, by their rule and never by their text. Lint edits an allowed text, whole. Removed rules and allowed texts made of the words are offered as places to redact.
- Migration 12016 (which edits of a rule a redaction's clear waits for).

## Checks

The full check ran on 1 January 2027 from 14:57 to 2 January, 00:05, in four parts, with Go 1.27.5, which the installed program is made with too. It began on a0c91a43 and went on at 639bafc8 after the computer it ran on was switched off in between; it stood still once more for a quarter of an hour. **What was installed differs from both in tests only.** That computer did other heavy work all day, and most of what failed at first were limits of time in tests.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: ok. Four failed at first and passed when they ran again: three had tests that a slow computer fails (the order in which writers arrive, a server's start within 15 s, a waiting read's wake-up within 1 s), which now look at what happens and not at how soon; and the search's list of an entry's fields did not know the new one yet.
- The guard cases: 3,340 in 49 packages, every one as expected but two: in two packages a test of a time limit failed with no guard off, in the computer's busiest half hour. Both packages ran again whole, 217 cases, every one as expected.
- The soak: 1,000 rounds on each engine: passed, when it ran by itself. Beside the other three parts it had failed on both without a violation: requests that stayed busy for 30 s, and one broken connection. The find acceptance on both engines: passed.
- Web: types, 3,483 unit tests, 328 guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 2,095 passed, 177 skipped, none failed.
- Browser tests on PostgreSQL: 2,090 passed, 180 skipped and 2 failed, both in one minute in which writes waited up to 5 s for each other. Both passed when they ran again, one of them with fewer writes at once.

## Known

- `as_read` is stored unchecked on an entry that is no answer, where it says nothing.
- An answer that names no words is taken, with a warning where its session was told of the question but not yet of its correction.
- An approved proposal keeps an allowed text after a redaction (BAT-329).
- A session ends when its computer changes network (BAT-330), and a ticket with thousands of entries opens slowly (BAT-332).
- What candidate-85 lists as known holds, but for its first two, which are mended here.

## Install

Installed on 2 January 2027 at 00:12 UTC as 1c2517a9. Migration 12016 ran. The server was away for 5 seconds, the audit passes on the live data, and no clear was owed: no text had been redacted there. The rehearsal before it ran on a copy of the data of 1 January, 11:35, from before candidate-85, so it took four migrations at once; the step from candidate-85 alone was tried in tests only.
