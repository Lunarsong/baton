# Candidate-71

## What it does

- **State names in words (BAT-75).** A new workspace's Basic workflow has a name in words for every state (In progress, Awaiting approval, Won't fix and the rest), and every page, refusal and wait names a state by it. What an agent or a script sends stays the key. A workspace that exists keeps the names its settings have; without any, it shows the key as before. A move sent to a state's name by an agent is answered with the key it should send.
- **An approved ticket nobody has closed is told to its agent (BAT-269).** An hour after an approval, `baton needs` and the digest list the ticket for its agent with the move that closes it, and the board marks it; a day after, a person sees it under Check. Only a move that is an approval counts, and the mark names the assigned agent that held the ticket last.
- **`baton needs` says what to do about an agent's own rows.** Work on a ticket nobody has claimed, and a ticket said to be done but not moved, read as words with the move to make.
- **An entry can close the wait it answers (BAT-49).** `entry.append` takes `satisfies`, the ids of waits the entry is the result of, and closes them in the same command under `wait.close`'s rules. An agent's entry on a ticket with a wait open on it, sent without it, is kept with the warning `wait_open`, which gives the call that closes the wait.
- **`ticket.get` gives the ticket's status without the whole view (BAT-52).** `ticket.summary_status` is the summary's status on one line, at most 280 characters.
- **A decision's link can say why to look at it (BAT-220).** `why`, up to 160 characters, stands under the link's label. A link that the decision's text also names keeps its tile when it has a picture or a `why` (BAT-17).
- **What you type stays yours.** Words typed in a ticket's composer after its decision card was closed stay when the card's answer goes. Words the card took from the composer and you took out of the card stay in the composer. A short comment of your own is not taken for part of the words carried to the card. Another person's change to the decision no longer drops the carried words.
- **Details names a ticket's step of the plan (BAT-268).** The step comes from the ticket's nearest project, also where the ticket sits under another ticket. A step that was dropped, or that cannot be found, is said in words.
- **The app bar on narrow phones (BAT-267).** At 320 pixels the workspace's tile stays whole and Dashboard shows its mark and count; its name is still read out.
- **Signing out clears what the page was saying.** A message on screen goes when its person signs out or someone else signs in.
- **A project's hill** says a decision is not settled yet, which also holds for one answered and waiting to be ratified.
- **The keyboard on a phone.** In a window hardly taller than its bars, what Tab reaches lands between them. On the Dashboard, the line of other people's decisions and You asked stop clear of the pinned head, as the rows do.
- **Two quick choices are both saved.** The Dashboard's grouping and a project's Fold choice save one after the other, each against the account's newest version.
- **The bell.** Opened before its first read, or empty, it shows rows as they come, and it says when its notifications could not be read.
- **Previews within one memory limit (BAT-215).** What a preview takes is counted from the picture's headers before it is made, and all that are being made share 256 MB, in the order they were asked for. Photos and full-page screenshots of up to 50 megapixels get a preview, where 25 was the limit. The largest use measured in review was 260 MB, with ten of the worst pictures at once. A PNG with two headers is refused a preview, and what a file's empty pieces cost is counted.
- **A picture that ends the server is given up on (BAT-271).** A try is on record before the picture is read. One during which the server ended is tried once more, by itself, and then has no preview, so it cannot keep a server from starting. An ordinary stop counts nothing.
- **Tests:** the permissions grid with a refused row (BAT-40), the words of a refused move that needs a review (BAT-51), and four browser tests that depended on timing.
- **No migration.**

## Checks

The full check ran on d395121c, from 11:48:59 to 17:25 on 25 December 2026, beside heavy work by others (a load of up to 134 on 16 cores). What was installed differs from it by two test fixes only (4b65ba9f, fbc12c2e).

- gofmt, vet, the PostgreSQL script's own test: ok. Every package with the race detector on both engines: ok, but for the three packages below, which pass when repeated. The API suite on the real operations, on both engines: ok. Fuzzing, 60 s each: nothing found. API drift: none. The guard cases, run in parts on fbc12c2e: all 2,829 as expected.
- Web: types, 2,682 unit tests, the build, both name scans and the web's 236 guard cases: ok. Every demo, 1,000 rounds of the soak and the find acceptance passed on both engines. The names check was skipped, having no list to read; the changes were scanned for names by hand before the push. Browser tests on SQLite: 1,704 passed, 168 skipped, 2 failed; the screens 228 passed. On PostgreSQL: 1,693 passed, 168 skipped, 13 failed.
- Failures, each looked into:
  - The tests' own: a word the page now writes as "Done" (202, both engines; 4b65ba9f); a memory limit set without the race detector (internal/thumb; fbc12c2e); a project's plan measured before it was drawn, and two places read one after the other while the page settled (165, 163; mended for candidate-72).
  - As in the version before: two on Team (09-members, 115; BAT-265); the approval dialog of a project (215; BAT-275); Not fixed on the Dashboard told twice to a screen reader (226; mended for candidate-72).
  - The computer's load, on code that candidate-71 does not change: internal/core (two tests) and internal/httpapi (one) on PostgreSQL; 107, 130 and 158 on PostgreSQL. Repeated at a load of 24 to 40: both packages whole, and every failed browser test twice on PostgreSQL, all pass.
  - A page of the cut-down test browser that stopped (24; BAT-272): 8 times in 2,890 rounds of one test, none in 1,807 with a timer in the page, none in 3,784 in the full browser. It is the test browser's own; candidate-72's tests keep a timer going.

## Known

- On a slow computer, a person or an agent who has an account can be refused as "taken" when they are added on Team before its lists have loaded (BAT-265). Adding them again works. Where a permission needs a confirmation, a double click on Add also accepts it. Both are mended in candidate-72.
- Approve on a project, pressed before its tickets have loaded, opens a dialog that leaves their number out (BAT-275). What approving does is right.
- `ticket.list` with a state that the workflow does not have, such as a name in words, returns an empty list and does not say why. Mended in candidate-72.
- What Baton tells an agent's session is not shown by the commands that read the reply themselves, nor by the hook that renews its claims (BAT-276). Mended for candidate-72.
- A server.stop that meets a busy database for its whole 10 seconds is not recorded, and the next start says so.
- `handoff.write` closes no wait and does not say that one is open; an entry of type handoff does both.
- An approved ticket's closing move is not checked for the roles it allows or for open items, so an agent can be told of a move it is then refused.
- Some large pictures have no preview because of the memory they take: lossless WebP past about 14 megapixels, WebP with lossless transparency past about 10, and progressive, CMYK or interlaced pictures past 15 to 45, by kind. Some of the WebP ones had one before; previews that exist stay.
- Previews are made in the order asked, so many slow pictures sent by one account keep everyone's waiting.
- Going back to the version before leaves a picture that ended the server at "On its way" until the next upgrade.

## Install

Installed as b57cdfa5 at 2026-12-25 17:26 (no migration). The server was down for about 14 seconds. The audit passes on the live data, stored files included.
