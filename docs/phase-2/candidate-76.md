# Candidate-76

## What it does

- **A Dashboard stays quick on a Mac short of memory (BAT-293).** Each open page asks every 15 seconds how much waits for its reader. With memory full, macOS drops the parts of the database file that were read piece by piece within seconds, so each such question waited for the disk.
  - **The server's reads map the database file into memory** (`--sqlite-map`, in MB: 0 to 2047; 1024 on macOS unless set, elsewhere 0). The system then keeps the parts in use. Measured with memory full, one question every 14 seconds: 106 ms where it was 1,015. With `0` it is as before. SQLite only.
  - **A question reads less.** On a copy of a working server one person's count reads 8,278 pages where it read 21,912, and another's 6,876 where it read 19,087. The answers are the same, compared on both engines for each reader of the copy, whole and in parts.
- **One migration (12010):** six indexes on the events, tickets, decisions, entries, claims and refusals. The version before opens the same data.
- **Tests.** The focus page's test waits for the line that moves the button it presses.

## Checks

The full check ran on 42d4e025, from 10:51 to 18:09 on 26 December 2026, beside other work on the same Mac. One browser test failed, for a fault of the test: below. What was installed is what was checked.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none.
- The guard cases: 2,966 in 48 packages, all as expected.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 2,901 unit tests, the build, both name scans and the web's 283 guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,774 passed, 168 skipped, 1 failed. On PostgreSQL: 1,774 passed, 169 skipped, in 28 minutes where the round took 75 before (the test databases no longer wait for the disk). The screens: 228 passed.
- The failure: the test of a document's picture (182) held the picture's element as the page drew the text once more, about 100 ms after it opened, when the names in it had been read. By itself it passed 3 of 3, and on PostgreSQL in the same check. The test looks the picture up again in the next candidate.

## Known

- With the file mapped, an error of the disk under it, or another program cutting it short, stops the server; with `--sqlite-map 0` it is answered as an error.
- A mapped server's resident size counts the shared parts once for each of its read connections, so tools show more than is in use.
- An agent's own list of what waits for it still reads its newest entry on each of its tickets one by one.

## Install

Installed on 26 December 2026 at 18:10 as 23cc4c01. The server was away for 17 seconds, the migration among them, and the audit passes on the live data, stored files included.
