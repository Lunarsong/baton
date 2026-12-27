# Candidate-79

## What it does

- **A project's page reads its tickets at once (BAT-293).** It asked for each ticket by itself, and for each held card once more in every round. `ticket.list with=child` gives with each row what the plan shows of it, and the board's card says when its hold began (`taken_at`). A project of 189 tickets with 20 held cards opens with 2 requests for its tickets where it sent about 195, and a round after a change needs 1 where it needed 21 (counted).
  - The "N children" menu of a ticket lists every child, not the first page of them.
  - A first read that fails has Try again, and a ticket list that may no longer be read leaves every part of the page.
- **A redaction leaves no word behind in what is derived (BAT-299).** The text of an answer stayed in the profile of each ticket its decision is about, so `ticket.similar` still found them by a redacted word. The question of a decision, redacted after an option it quotes, kept its other words in the copy the decision search reads. Both are made anew from the texts as redacted, in the redaction's own command. A start does the same for what an earlier redaction left; one without such rows costs a server of 2,700 tickets nothing that can be measured.
- **Redacting a long document works (BAT-295).** A text over 50,000 bytes was refused by SQLite's pattern limit. The text is now looked for whole, at any length, with its capitals as they are.
- **The review of a workflow change says all of it (BAT-298, BAT-41).**
  - The project workflow is read by its steps, moves and rules, under its own heading, where it was one line of cut text.
  - A new move says its rules, in the words of the rule's dialog; a list says what is added and what is taken away; a long value shows the part that differs.
  - One edit to a rule that several moves share is one change, with its moves beneath.
  - What the page leaves out is counted, and a save then asks once more.
  - A proposal's own page and Approve together show the same rows, where they showed the config's own keys, one line a value: a project workflow's first change was over 100 of them. A long list folds after four rows; a rule that is taken away stays outside the fold, and so does a new move that an agent may make.
  - Where Approve leads from a state is a change of its own whenever it changes, and so is a state that gains or loses its Approve: the order of the states or the moves alone can do that.
  - Characters a reader does not see are drawn as their code, so a name cannot pass for another.
  - `proposal.get` gives those rows as `changes`; `diff` stays as it was, and both are empty once the proposal is approved: until now they showed what a later save had changed.
- **The search in Docs finds words in any alphabet (BAT-297).** In capitals or not, on SQLite too: Ü, É, Д, a Greek final sigma, a capital sharp s.
- **Small things.**
  - On a phone the longest workspace key fits the bar: the Dashboard's word gives way first, then the key is cut short, and nothing overlaps (BAT-88).
  - An operator of the server who is outside a workspace reads who its admins are before trying to add an agent there, at most five, the names a refusal gave until now. `workspace.list` carries them for that reader alone (BAT-84).
  - A card or a ticket's panel puts "…" after a title only when the title itself was cut (`title_whole`) (BAT-293).
- **A slow request says why (BAT-293).** Its line in the server's log has the processor time the server used while it ran (`cpu_ms`) and how many pages it waited for the disk to read (`disk_pages`), on macOS and Linux. A request that took long with little of either waited: for a computer busy with something else, for its turn to write, for the system's own reads and writes, or for PostgreSQL.
- **The release's builds hold the web UI** and are built with Go 1.27.5, whose standard library has no known advisory (`govulncheck`; 1.27.1 had 19 in code that Baton calls). The full check ran with 1.27.1; the whole Go suite ran again with 1.27.5 on both databases. `go.mod` names it.
- **No migration.**

## Checks

The full check ran on 4c9d0a11 on 27 December 2026, from 11:15 to 14:02, in four parts. What was installed differs from it in four browser test files, and in `go.mod`, which names Go 1.27.5.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none. This part took 2 hours, on a computer shared with other heavy work.
- The guard cases: 2,987 in 48 packages, every one as expected.
- 1,000 rounds of the soak and the find acceptance passed on both engines.
- Web: types, 3,087 unit tests, the build, both name scans and the web's 283 guard cases: ok. The names check was skipped, having no list to read; the changes are scanned for names by hand before the push. The demos: all of them on both engines, and on an S3 store.
- Browser tests on SQLite: 1,815 passed, 170 skipped, 3 failed. On PostgreSQL: 1,812 passed, 171 skipped, 5 failed. The screens: 222 passed, 6 failed. These 14 failures come from six tests:
  - Two expected words that this version changes on purpose (101-lanes, and the screens of Add agent outside a workspace). Two pressed a button before the page was ready for it (52-decision-2c, p35-app-bar). The four are mended.
  - 215-arc-step-tickets found a small fault that older versions have too: Approve plan opened before the page has read who planned the project says "the planner" until it is closed. Mended in the next version.
  - 240-needs-in-place waited 5 seconds for an answer that the server had finished in 0.55. The cause is not known. Afterwards it passed 45 times out of 45 with the check's settings of PostgreSQL. In 15 runs with PostgreSQL writing every commit through to the disk it failed twice, at another step: the first read of the Dashboard took 4.5 seconds while three servers started on the busy computer.
  - Afterwards the five browser files passed whole on PostgreSQL in all three browsers (48 tests), and the screens of Add agent on SQLite.
- The whole Go suite ran again with Go 1.27.5, which the installed program and the release's builds are made with, on both engines without the race detector: 57 packages, all ok.
- With the finished program, made with Go 1.27.5: the 11 demos, and the browser tests of imports, pictures and 240 in all three browsers (22) passed; `internal/httpapi` and `internal/client` passed with the race detector.
- The next version's test of the README's first steps, run with this release's macOS build: from the file to an agent's first ticket in 11 seconds.

## Known

- Three packages of the web UI have published advisories (DOMPurify 3.4.16, markdown-it 15.0.2, React Router 8.4.0). One reaches Baton: a crafted text of 64 KB takes markdown-it 0.2 s to draw, growing with the square of its length. The next version replaces them (BAT-305).
- An e typed with a separate accent does not find a stored é in Docs.
- A step whose key changes reads as one removed and one added.
- Someone who is a member of a workspace but no admin of it is still offered a new agent for it in Add connection, and is refused at the end.
- The order of the states also decides which coordinator power opens a move, and the review says only that the order changed.
- In a folded list of more than four rows, a rule taken from a move into a state whose key has a dot in it can stand behind the count (BAT-301).
- A state's or a move's name may hold any character (BAT-300). The review draws the ones a reader does not see.

## Install

Installed on 27 December 2026 at 14:11 as 9f8e579c. The server was away for 18 seconds, on a computer busy with other work, and the audit passes on the live data, stored files included. It read the database, 222 MB, into memory in 1.1 seconds.
