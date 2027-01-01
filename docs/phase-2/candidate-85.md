# Candidate-85

It holds candidate-84, which was not installed on its own.

## What it does

- **Whoever administers a workspace makes an agent for it (BAT-322).** On Team, one form makes the account and its membership in one write and then gives the command to run; `agent.create` takes `workspace` and `roles` for it. An agent that asks to join is approved by that admin on its card. The agent has that one workspace until another's admin adds it. A handle that reads like one that exists is refused, and an operator is asked about it; a workspace's admins make at most 10 in 30 days. Each operator's Check has a row with who made which agent for which workspace, and *Undo…*, which disables its account. An agent still makes none, unless an operator's grant says so.
- **A correction reaches whoever was told (BAT-316, BAT-325).** Who was told of a reply, an answer or a mention is told when it is corrected, or when the correction is taken back, and the lists have the words that hold. A corrected question tells whoever has it to answer; the box that answers it has the new words first and the old ones struck, says when they changed while somebody was typing, and keeps what was typed.
- **A question that moves on by time is noticed (BAT-313).** `needs.get` says after how long to look again (`look_again_s`). An open Dashboard looks then, and `baton wait` wakes once for each such question. Its cursor file keeps when to look, so a wait started again costs the server what it did.
- **A note to somebody who left the workspace says so to its writer (BAT-317)** (`reply_unheard`).
- **A clear that fails is told (BAT-323).** From the second failure in a row, Server admin says since when and what to do, and Lint tells a workspace's admin how many of its redactions are still in the file. Free space that can't be read refuses no redaction. A redaction names the lint rules whose own pattern holds words it took out.
- Migration 12015 (who an agent was made for).

## Checks

The full check ran on 667ec276 from 31 December 2026, 22:44, to 1 January 2027, 01:12, in four parts, with Go 1.27.5, which the installed program is made with too. **What was installed differs from it in two browser tests** (10a18528): the program's code is the same.

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines, fuzzing, and the API suite on the real operations, in 84 pieces: ok.
- The guard cases: 3,309 in 49 packages, every one as expected.
- The soak: 1,000 rounds on each engine, and the find acceptance on both: passed.
- Web: types, 3,464 unit tests, 321 guard cases, the build, the README's first steps, both name scans, 228 screens, the demos on both engines and on an S3 store: ok.
- Browser tests on SQLite: 2,078 passed, 177 skipped, none failed.
- Browser tests on PostgreSQL: 2,073 passed, 179 skipped and 3 failed at first. Midnight had made it a new year: one test did not know that a day of last year is shown with its year, and one, twice, did not wait for a bar that is read after the ticket. Both are mended, and the whole part ran again on 1 January: 2,076 passed, 179 skipped, none failed.

## Known

- An answer sent in the moment in which its question is corrected, or by an agent that read the question earlier, is taken without a word; its writer hears of the correction afterwards (BAT-326).
- A lint rule edited after a redaction leaves its old pattern in the database file until the next redaction is cleared (BAT-324).
- Whoever made an agent is not told when an operator undoes it (BAT-327). A request of a new agent for more than ten workspaces can only be denied by an admin.
- `look_again_s` covers what moves by time; a question that changes hands by a role, a membership or a setting shows within 15 minutes to a waiting agent, and on an open page at its next look.
- In the Dashboard, a row that stands still while news waits keeps a corrected question's old words; its open box has the new ones.
- An entry whose correction was taken back in an earlier version still says that it was corrected.
- An account made by an operator or under a grant may have a handle that reads like another one.
- What candidate-84 lists as known holds, but for its first three, which are mended here.

## Install

Installed on 1 January 2027 at 12:47 UTC as 4c76f34f, on another computer than the versions before it: the server had moved there an hour earlier, with candidate-83 and all of its data. It was away for 5 seconds. Migrations 12013 to 12015 ran, and the audit passes on the live data.
