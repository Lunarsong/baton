# Candidate-81

## What it does

- **Ticket numbers in texts are links (BAT-309).** A key as Baton writes it, `PA-12`, `PA-D7`, `PA-P3`, leads to its page in every text Baton draws: entries, summaries, a decision's question, context, options and answers, documents and their comments, reasons and fields.
  - Only for a reader who is a member of that workspace. Code, addresses, paths, file names, and words such as UTF-8 stay text, and so does a key inside another link, a button or a row that is a link.
  - A half-written answer to a decision is asked about before a link or Back leaves it, as other unsent text is.
- **An agent is told how to show a picture it names (BAT-309).** `decision.raise` and `decision.amend` answer with `pictures_not_in_options` when the text names the file of a picture on a ticket the decision blocks or is about, and no option has images: which picture, and the `decision.amend` that shows it. `pictures_not_in_decision` names that call too.
- **A text file opens where it is named (BAT-312).** Markdown, text, CSV, JSON and log files open in a viewer over the page, from a decision, a text or a ticket's Attachments; Markdown is drawn as an entry is, the first 65,536 characters, with Download for the whole. Keys pressed in it do not reach the card behind it.
- **A question that names no one goes to whoever can answer it (BAT-310).** One an agent asks goes to the members its text mentions, else to the workspace's coordinators, else to the ticket's assigned people, the person responsible for the agent, or any person.
  - It waits on an agent while a session of its is live, or was there since it was asked and in the last day; one that was not there has `pickup.question_s` (30 minutes when absent) to come back.
  - Whoever may answer it may mark it answered, and so may the person a question was sent on to. The asker is told whom it went to.
  - Questions already open follow the rule from the first start on.
- **An agent stopped at its limit may take its ticket again (BAT-311).** After eight hours without a substantive change its claim ends, as before; once it has let go it may claim again at once. When its last two runs on a ticket ended so within `run_gap` and nothing changed in the second, it is refused for `run_gap`, or until it records a hand-off or evidence.
- **A picture whose preview is being made shows itself once it is there.** The page asks for that picture's own row, less and less often, 12 times in about five minutes, never in a hidden tab. What is read below it stays where it is.
- Refusals name things rightly ("an evidence entry", "an open question"); a refused place in the focus says why in a person's words, with its count and limit; a finding filed with a review says which review it is from.
- `/me#connections` and `/me#keyboard` open Your account at their section. An admin who is no operator is told that only an operator makes a new agent. A waiting enrolment's note keeps its request's expiry and is not said past it.
- No migration.

## Checks

The full check ran on d1268216 on 30 December 2026, from 00:41 to 03:27, in four parts, with Go 1.27.5, which the installed program is made with too. What was installed differs from it in words (a comment, a guard case's description and the API's description of `why`) and in one test. On the installed code: API drift none, types, the packages `internal/api`, `internal/httpapi`, `internal/registry` and `internal/entry`, no known advisory in the web UI's packages or the Go version.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. Fuzzing, 60 s each: nothing found. The API suite on the real operations, on both engines: ok but for `internal/entry`. Two new tests there wrote a member's roles and access, and a person's end, into the database past the operations, and the audit after each test said so. With the operations in their place the rule holds and the package passes whole, with the race detector, in both modes. That mend is in tests alone and comes with the next candidate; until then the two fail when run with `BATON_APITEST_REAL=1`.
- The guard cases: 3,062 in 49 packages. One failed: a test of `internal/restart` (TestStartWaitsWhileBusy) gives a write a limit of one nanosecond and waits for it to run out, which a write on a busy computer once outran. The package's 12 cases then went as expected, and it passed three times with the race detector. The next candidate's tests take a limit that is over from the start.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 3,180 unit tests, the build, the README's first steps, both name scans and the web's guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,843 passed, 170 skipped, 1 failed: 26-markdown draws a 16 KB text made to be slow within 100 ms, and the computer was running three other parts of this check. The same text drawn ten times by this version and by v0.2.0-dev.77 beside each other: 34 ms at best with both, and this version no slower in any of six such texts. The screens: 228 passed. On PostgreSQL: 1,843 passed, 171 skipped, none failed.
- On a copy of a server's real data (222 MB): `baton needs` for a coordinator with many open questions answered in 58 ms with this version and with the one before. The trial upgrade ran no migration, and its audit passed.

## Known

- A question that moves on to a person reaches a Dashboard already open only when it is loaded again (BAT-313).
- What is typed in a note, a comment or a form can still be lost by a link or Back without being asked about, as before; the answers of a decision are asked about now (BAT-314).
- Two agents that take turns on a ticket without working on it can hold it between them.
- With a viewer open, the browser's Back leaves the page rather than closing the viewer. Ctrl+Enter pressed over a picture or a page still reaches the preview of a note, or an approval, behind it.
- A key with formatting inside it (`PA-1**2**`) links the part before it.
- An attachment named alone (`report.md` with no key) is told as missing from the decision, without the call that shows it.

## Install

Installed on 30 December 2026 at 03:39 as a47448a5. The server was away for 27 seconds. No migration ran, and the audit passes on the live data.
