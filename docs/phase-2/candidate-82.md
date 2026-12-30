# Candidate-82

## What it does

- **Search from anywhere (BAT-296).** The Search button in the app bar, ⌘K or Ctrl+K, and `/` open a box over the page. It finds tickets by any words in them, and tickets, documents and decisions by their number, in this workspace or in all the reader's. A match shows the words it found, or the ticket's goal in one line.
- **Typed text is asked about before it is left (BAT-314).** A half-written note, comment, form or edit is asked about before a link, Back or a reload leaves it.
- **Replies stand under what they answer (BAT-78).** Under an entry, a line for each of its replies: who, their first words and when. The newest three show, the earlier ones open in place. A reply says at its top what it answers. Each leads to the other. What is being read stays where it is as a line comes in.
- **A redaction reaches the pages already open (BAT-78).** Redacted words go from open tickets, the Board, the Dashboard, decisions and documents within 15 seconds. An open editor keeps what its writer typed and says that words were redacted meanwhile.
- **What is still to do is asked while approving (BAT-187).** The approval's step lists what the approver wrote on the ticket in the last day, a tick each, and has a line for something else. What is ticked or written becomes an open item of the ticket, and the ticket is not closed as done until each is done or dropped. Items nobody asked for in the approval hold it only where the workflow says so; a new workspace's Basic does.
- **Another session of the same agent may answer its question (BAT-315)** when the question names no one. The session that asked is told when it is marked answered.
- No migration.

## Checks

The full check ran on 32382bdb on 30 December 2026, from 06:57 to 10:11, in four parts, with Go 1.27.5, which the installed program is made with too. **What was installed differs from it in the page's code**, two source files (`web/src/lib/holdPlace.ts` and `web/src/pages/ticket/Stream.tsx`), and in two tests: the check found that a ticket could open scrolled down by the height of its entries, when they arrived after the box to write in. A ticket opened from the Board on a phone did so in 7 of 90 runs, and in none of 60 on the version before. The server's code is the same.

On the installed code (20d136fc):

- The new test of it is red without the mend (950 pixels) and green with it, on desktop, phone and WebKit. The Board's test on a phone: 60 of 60.
- The browser tests that open a ticket, in 143 files: 978 passed, 96 skipped. Those that reach one another way, in 37 files: 225 passed, 13 skipped. The screens: 228 passed. Page units: 3,284 passed. The page's guard cases: 308 as expected. Types and the names scan: ok. All on SQLite; the browser tests were not run again on PostgreSQL.

On 32382bdb:

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations: ok, in 84 pieces.
- The guard cases: 3,112 in 49 packages, every one as expected.
- The soak and the find acceptance: 1,000 rounds on each engine and the find acceptance on both: passed.
- Web: types, unit tests, the build, the README's first steps, both name scans, the demos on both engines and on an S3 store, and the screens: ok.
- Browser tests on SQLite: 1,944 passed, 170 skipped, 4 failed; on PostgreSQL: 1,944 passed, 171 skipped, 3 failed. Two are the same on both: 254-day-times-one-line measured a time that a phone does not draw (a reply's line says "3d" there); the test leaves it out now. One is the scrolled ticket, above. 26-markdown drew a 16 KB text in 115 ms, over its 100, beside three other parts of the check; it passes alone. 324-typed-text-kept found once, on PostgreSQL, that a page still asked about a text already taken out again; the test then passed 10 of 10 there and its steps 120 of 120. Its cause is not found (BAT-321).

## Known

- A document's save reads the document again first. A link or a reload in that moment is not asked about, and the save may then not have been sent.
- A decision's row does not show that a file it cites was redacted.
- When two approvals of one ticket follow each other, what the first asked for no longer holds the ticket; its items stay open on it.
- What an agent asks for in a proposal to approve is dropped without a word: only the approver's own list counts.
- A save by the API, or an approval of a proposal, made from what was read before a redaction can bring the redacted words back; so can the page's own save in the moment between its read and its write (BAT-318).
- A page with no live feed misses a redaction made between its first read and its first counts.
- When a sibling session answers an agent's question, `needs.get` does not show it to the session that asked (BAT-319).
- Dialogs where something was only picked, not typed (Assign, Add a wait), ask before Back too.
- Somebody already writing on a ticket whose entries arrive late has the box pushed out of view until the next key. Words redacted above what is being read move it by a line (both BAT-317).
- In Safari the first press on "Use a template…" does nothing while the note's box has the focus, as in the versions before (BAT-320).

## Install

Installed on 30 December 2026 at 10:12 as 386902a6. The server was away for 11 seconds. No migration ran, and the audit passes on the live data.
