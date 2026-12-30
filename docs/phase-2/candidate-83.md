# Candidate-83

## What it does

- **What agents decided without asking (BAT-185).** An agent that settles something small records it, with why and where it can be seen. Dashboard, Decisions, Ratify has one card for each agent, where a person confirms, confirms all, or changes it. No ticket waits on it and nobody is notified. It stands by itself after the kind's days, 7 unless the workspace says otherwise, except where the kind's ratification blocks or did when it was recorded: then it waits for a person. An agent records only kinds of decision that agents may answer. Where a person was asked, or has decided, on the same ticket, the record names each of those decisions as one it is not about, or is refused.
- **Redacted words stay out (BAT-318).** A save made from a text read before a redaction is refused and says what was redacted, for a ticket, its summary, an item, a decision, a document, a hand-off, and the approval of a proposed change. The writer takes the words out, or saves again having seen it; the event then says so. What was typed is kept.
- **Answers told to an agent's other sessions (BAT-319).** `needs.get` tells the session that asked when another session of its agent answered its question, and the agent's other sessions when the one that asked has ended.
- **Writing while entries arrive (BAT-317).** The box stays where it is, and a link to an entry takes neither the page's place nor the keys.
- **Menus and buttons in Safari (BAT-320).** The first press beside a focused text box counts; a menu's own bar keeps it open; Escape closes it.
- No migration.

## Checks

The full check ran on 9bdf0144 on 30 December 2026, from 11:52 to 15:24, in four parts, with Go 1.27.5, which the installed program is made with too. **What was installed differs from it in one test** (05fbac7a): the program's code is the same.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: 81 ok, 3 failed, each on one test. Those three pieces were not run again whole, as every other test in them passed.
  - TestSummaryMentionReach, in two pieces and in the guard check's run of the same package, wrote over a redaction without saying so, which this version refuses. The test says so now (05fbac7a); alone, with the race detector and on the real operations, on both engines: 5 of 5 each.
  - TestQueryTurns on PostgreSQL: the test leaves a waiting search and goes on before the server has noticed. Searching and this test are unchanged since candidate-82. Alone, on this version, 12 of 15 pass.
- The guard cases: 3,154 in 49 packages, every one as expected.
- The soak: 1,000 rounds on each engine, and the find acceptance on both: passed.
- Web: types, 3,328 unit tests, 314 guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 1,983 passed, 170 skipped, 1 failed; on PostgreSQL: 1,983 passed, 171 skipped, none failed. The one is 02-signin on desktop: five wrong passwords took longer than the test's 15 seconds beside the other parts of the check. Alone it passes on desktop, phone and WebKit.

## Known

- TestQueryTurns can still fail on PostgreSQL under load, as above.
- The history of a ticket does not show that a save was written over a redaction; the event says it.
- A template's editor may send redacted words back when another version was saved meanwhile, and a leaning that was undone, refused or held may too.
- Two equal texts in a template are both taken for redacted when one is.
- A ticket's reports stay as they were: what an agent only tells, without having decided it, is still filed and closed the usual way.
- A link to an entry is left when somebody is writing as the entries come in.
- What candidate-82 lists as known holds, except what the list at the top mends.

## Install

Installed on 30 December 2026 at 15:27 as 3186f785. The server was away for 9 seconds. No migration ran, and the audit passes on the live data.
