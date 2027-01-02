# Candidate-87

## What it does

- **Long tickets open quickly (BAT-332).** The last entries of a ticket with 5,000 entries cost the server about 1 ms of work where they cost 22, and a page of 50 of them about 4 ms where it cost 110 on SQLite. SQLite no longer looks through every event of the workspace for each entry that a page shows, and the outline of a ticket of 200 entries or more (who, when, which kind, never the words) stays in memory until the ticket changes. Each read checks it against the ticket's events.
- **A redaction reaches the requests that wait (BAT-329).** Words redacted in an allowed text or another change that an agent proposed are replaced by the marker in the request too. Such a request can only be denied, and its page, its card and its row say so. Redact… lists these requests with the other places, and says where longer texts may still hold the words.
- **A session renewed on a slow line keeps every ticket (BAT-331).** `baton session start --rotate` takes each ticket with a time limit of its own, asks again when an answer is lost, and keeps the old session until nothing can be left in it. When the line stays down it says which tickets are left and the one command that finishes. `--replace` ends no session whose tickets it could not read.
- **A redaction that names a text which was never set says so (BAT-336)**: "holds no text", where the server failed.
- No migration.

## Checks

The full check ran on c79323ae on 2 January 2027 from 04:56 to 10:11, in four parts, with Go 1.27.5, which the installed program is made with too. For the first four hours the computer did other heavy work too, among it this project's own tests of the next version. Everything that failed in them passed when it ran again by itself at the same commit.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: 82 ok at once. Two failed in one test each: a write that had half a second of real time, and a read that took 2.55 s where the test allows 2.5. The first package passed whole when it ran again by itself, and the second's test three times on each engine.
- The guard cases: 3,395 in 49 packages, every one as expected, with no failure in the run with every guard on.
- The soak: 1,000 rounds on each engine, alone on the computer: passed, without a violation. The find acceptance on both engines: passed.
- Web: types, 3,493 unit tests, the guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 2,097 passed, 177 skipped and 5 failed; on PostgreSQL: 2,087 passed, 180 skipped and 12 failed. All 17 passed when they ran again by themselves, those of SQLite twice; why each failed beside the other work was looked into only as far as its message says:
  - SQLite: 155-needs-arcs:70 (a row still said "focus", not "checking"), p37-team-grid:26 on desktop and phone (a notice not seen in 5 s, or over the bar), p40-project-story:198 on the phone (the entries were asked for twice), 323-reply-lines:177 in WebKit.
  - PostgreSQL: 207-entry-read-fails:61, 220-arc-place-default:78, 230-needs-start-here:61, 232-project-brief-first:109 and 205, 247-auto-ask:125 and 324-typed-text-kept:147 (a part of the page not there within 5 s), 25-summary-first:233 and 283 (a write that waited over 5 s), 26-markdown:119 (drawn in 253 ms, where 100 are allowed), 323-reply-lines:177 on desktop and in WebKit.
  - 323-reply-lines had a gap of its own: it looked at the page a second time while the page drew itself anew. It is mended for the next version.

## Known

- A redaction empties a long ticket's outline in memory, so that ticket's next read costs once what it cost before.
- An outline is good while no event since names its ticket. Every write of an entry leaves such an event today; no test holds the next one to it yet (BAT-337).
- Approve together does not hear of a redaction while it is open: the request is refused when it is sent, with the reason.
- `baton session end` names no ticket that it leaves.
- Scan on the Lint page fails with "busy" in a workspace with about 20 MB of entries, as it did before: one page of it reads every text, which takes longer than a read may (BAT-339).
- The API reference does not describe yet what BAT-329 adds: the field `redacted` of a proposal, and the refusals that go with it.
- A session ends when its computer changes network (BAT-330).
- What candidate-86 lists as known holds, but for BAT-329 and BAT-332, which are mended here.

## Install

dae6a27b, the merge of c79323ae with no change of its own, is released as v0.2.0-dev.84. Known security faults in what it is built from: none. The trial ran on a copy of the live data as they were on 1 January, before dev.82: it started, and the audit was right over 78,933 events.

Installed on 2 January 2027 at 11:26 UTC, after a backup; the server was away for 6 seconds. `readyz` answers, `audit verify` is right on the live data, and the page's files are those of the release. There is no migration, so the way back is the program of 1c2517a9 alone.
