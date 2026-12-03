# Replies in the blend: the record

Replies that don't land where they count (BAT-47, BAT-48) drawn in the blend. The exploration is [docs/explorations/replies.md](../../explorations/replies.md); this file is the record of what was found, drawn and captured.

## Premise note

How a question and a decision open and close, as the code on `phase-2-build` holds it at 35328e46.

**A question opens and closes:**

| What | Where | What it does |
|---|---|---|
| A question opens | `internal/entry/append.go:430-433` | An entry of type `question` (or `finding`) starts `open`; every other type starts `current`. |
| An answer names its question | `internal/entry/append.go:378-388` | An `answer` may name its question in `fields.target`, or name nothing; a target that is not a question of this ticket is refused (`invalid_reference`). An answer with no target closes nothing. |
| Which answer closes it | `internal/entry/append.go:251-270` (`answerCloses`) | Only an answer from whom the question asks: its addressee, a holder of its role, a person for `any_human`, or anyone but the asker when it names no one. Any other answer is a reply, and the question stays open. |
| The close, and its waits | `internal/entry/append.go:451-458`, `:507-521` | The closing answer sets the question `answered` in the same command and satisfies its question waits. The response's `question_state` says `answered` or `open` (`internal/api/entry.go:134-137`). |
| A note or a status | `internal/entry/append.go:427-458` | Closes nothing, whatever it says. |
| Accept an answer | `internal/entry/setstate.go:20-29`, `:33-44`, `:51-67`, `:174`, `:315-323` | `entry.set_state` to `answered` is the asker's alone, and must name an `answer` entry to this question by someone else. A note or status cannot be accepted. |
| Withdraw | `internal/entry/setstate.go:51-67` | The asker withdraws their own question. |
| What `entry.append` answers | `internal/api/entry.go:245-248` | `entry` and `event_seq`, nothing more: no hint and no warning. |

**What the ticket page offers:**
- Every open question in the activity carries **Reply** (`web/src/pages/ticket/Stream.tsx:588`, `:715-718`; the key `r`), which opens the composer in a dialog titled "Reply to the question", typed `answer` and aimed at it (`web/src/pages/ticket/Composer.tsx:327`, `:357-362`).
- The composer at the foot of the activity offers note, status, question, evidence, finding and hand-off (`web/src/lib/entries.ts:20`). It has no Answer type and does not know a question is open to the writer.
- After a post, the toast says "Added …", and for an answer "The question is answered" or "open" (`Composer.tsx:143-144`).
- The entry menu's **Accept an answer** lists only answers by someone other than the asker (`web/src/lib/entries.ts:300-312`; `web/src/pages/ticket/EntryMenu.tsx:164-165`, `:237-243`).
- Ask… can block the ticket until the question is answered, with a question wait (`Composer.tsx:304-314`).

**How Needs me lists what waits:**
- **Answer** lists the open questions the person answers (`internal/entry/needs.go:44-50`, `:85-126`), from every open question of the workspace, whatever its ticket's state (`internal/entry/needs.go:152-162`). Each row's one action is **Reply**, which opens the ticket with `?reply=` and the reply dialog (`web/src/pages/needs/rows.tsx:243-252`; `web/src/pages/Ticket.tsx:132-155`).
- **You asked** is for decisions only (`internal/api/needs.go:250-252`; `web/src/pages/Needs.tsx:474`). A person's own open question to an agent has no row.

**A decision card:**
- The ticket's Decisions panel lists its open requests with **Answer**, which opens the decision's card in place (`web/src/pages/ticket/DecisionsBlock.tsx:1-11`). The card's options, Change…, Other…, Delegate…, the comment and Send write `decision.answer` (README, "Decide"). A note on the ticket has no tie to the decision.

**What an agent sees:**
- Nothing, when it posts a note on a ticket where a question to it is open: `entry.append` answers only the entry (above).
- Its session-start digest reads what it owes from `wait.Owed` (`internal/digest/digest.go:179-186`), which lists approval, ticket, actor, role and external waits; a question wait shows only in the question's own section (`internal/wait/needs.go:15-20`), which the digest does not read. So a question to an agent never reaches its digest. `owed.list` and `needs.get` read every source, the questions among them (`internal/needs/needs.go:73`), and the snapshot lists a ticket's open questions (`internal/ticket/snapshot.go:278`).
- The digest's answers part is about decisions only. `Read` fills it from `decision.DigestAnswers` (`internal/digest/digest.go:155-158`, `:224`), which lists the agent's own decisions answered since its window, the decisions waiting on it and those superseded (`internal/decision/digest.go:25-53`); it reads no entry. So the exploration's **Questions to you** (way 1) and **Your questions with a reply** (way 3) are new parts of the digest, not rows of the answers part.
- `entry.set_state`'s body names the new `state`, the `answer` the asker accepts and the `expected_version` it requires (`internal/api/entry.go:308-315`). Its response is the entry and the event's sequence; `ticket.transition`'s lists the waits and items the move changed (`internal/api/ticket.go:222-237`) and no question.
- A warning that never refuses has precedents: `config.validate`'s `warnings` (`internal/api/workspace.go:145`), and `warnings` on `decision.raise` for pictures that do not line up (R203, in slice 3).

**A ticket moving to done, or closed:**
- The Basic workflow's `no_open` guards name blocker findings only (`internal/workflow/basic.go:10-18`, `:26-36`), so an open question never holds a move. A workflow may name questions (`internal/workflow/evaluate.go:507-508`), and then the refusal says "Have each question answered by its addressee, or withdrawn by its asker" (`internal/ticket/transition.go:594-596`).
- A move into done or closed cancels the ticket's waits, question waits among them (`internal/ticket/transition.go:343-352`), but leaves each question `open`. It stays in its addressee's Needs me, under Answer, for as long as no one closes it.

**Plan.** The exploration first, in plain words, with each open choice as a question; then the pages in the blend's markup, one per way and one for the phone, each captured and read before its commit; then this record's pages, open choices with their pictures, captures and commits.

**Verification standard.** Every page and state captured in Slate light and Graphite dark at 1280 and 390, with 0 errors and scrollWidth 390 at 390; every shot read; `go test ./tools/namescan/` passes.

## The pages

The pages are generated from page bodies by a builder kept with the design lane's tools (each body wrapped with the blend's head, the app bar and the icons it uses); from here they are edited directly. Their styles are in `replies.css`, which only these pages load, after `blend.css`.

| Page | What it draws |
|---|---|
| `replies-compose.html` | Way 1: question 1's A, B and C as the composer when lead writes "Done." and as Needs me after; a reply posted as the answer; the composer's line when a decision waits on lead, and the card opened in place with "Go" in its comment. |
| `replies-mark.html` | Way 2: an open question's Mark answered…, the entries to choose from, a question answered by a note, an entry's This answers…, question 2's A and B as the question's menu seen by the one asked, and a note's Answer PA-D14 with these words…. |
| `replies-needs.html` | Way 3: an Answer row's Reply opened in the row; You asked, with Accept and Withdraw; question 2's A and B as impl-2's question in lead's Needs me. |
| `replies-done.html` | Way 4: question 3's A, B and C as the move to done with two questions open, and as Needs me after it. |
| `replies-agent.html` | The agent's side as CLI transcripts: question 4's A, B and C for `entry.append`; the digest's Questions to you and Your questions with a reply; question 2's A and B for `entry.set_state`; question 3's A, B and C for `ticket.transition`. |
| `replies-phone.html` | Each way on a phone: question 1's A, B and C as the composer; question 2's A and B as the question's menu; Needs me's row with its field open; question 3's A, B and C as the move to done. |

## Open for the owner

Each option is drawn alone, in the same views as the other options of its question, with the same caption title (R203). A view where every option looks the same is left out, and the table says why.

| Question | Views drawn per option | Left out, and why |
|---|---|---|
| 1. The composer, when a question to the writer is open | `replies-compose` 01 to 03 (the composer as lead writes "Done."), 04 to 06 (Needs me after lead posts and looks no further); `replies-phone` 01 to 03 (the composer on a phone) | The decision card and the CLI: a decision is always answered on its card, and `entry.append` has no composer; question 4 is the agent's side. |
| 2. Who may mark a question answered with an entry already written | `replies-mark` 05, 06 (the question's menu as the one asked sees it); `replies-needs` 03, 04 (impl-2's question in lead's Needs me); `replies-agent` 05, 06 (`entry.set_state` by the one asked); `replies-phone` 04, 05 (the menu on a phone) | The decision card: question 2 is about questions only. |
| 3. Open questions when a ticket moves to done | `replies-done` 01 to 03 (the move), 04 to 06 (Needs me after); `replies-agent` 07 to 09 (`ticket.transition`); `replies-phone` 07 to 09 (the move on a phone) | The decision card: question 3 is about questions only. A's dialog offers Reply… on the question to lead and Mark answered… only on lead's own, so it holds under either option of question 2. |
| 4. An agent's note where a question to it is open | `replies-agent` 01 to 03 (`entry.append`) | The ticket page, Needs me and the phone: lead's views differ only in whether lead's question shows answered, as `replies-mark` 03 draws it. |

Pictures per option, by page and view number. Each view's shots are named `<page>--<nn>-<letter>-…-<width>-<look>.png`, and its crop to the part that differs (the elements marked `data-crop`) `<page>--<nn>-<letter>-q<question>-<width>-<look>.png`, at 1280 and 390, in Slate light and Graphite dark.

- **Question 1.** A: compose 01, 04, phone 01. B: compose 02, 05, phone 02. C: compose 03, 06, phone 03.
- **Question 2.** A: mark 05, needs 03, agent 05, phone 04. B: mark 06, needs 04, agent 06, phone 05.
- **Question 3.** A: done 01, 04, agent 07, phone 07. B: done 02, 05, agent 08, phone 08. C: done 03, 06, agent 09, phone 09.
- **Question 4.** A: agent 01. B: agent 02. C: agent 03.

## Captures

Every page in Slate light and Graphite dark, at 1280 by 800 and at 390 by 844 (scale 2), each view scrolled to the top and shot alone; each option's view also cropped to the elements marked `data-crop`. Console errors, page errors, failed requests and HTTP errors are counted; scrollWidth is read at 390.

| Page | Views | Shots | Crops | Errors | scrollWidth at 390 |
|---|---|---|---|---|---|
| `replies-compose` | 9 | 36 | 24 | 0 | 390 |
| `replies-mark` | 7 | 28 | 8 | 0 | 390 |
| `replies-needs` | 4 | 16 | 8 | 0 | 390 |
| `replies-done` | 6 | 24 | 24 | 0 | 390 |
| `replies-agent` | 9 | 36 | 32 | 0 | 390 |
| `replies-phone` | 9 | 36 | 32 | 0 | 390 |
| All | 44 | 176 | 128 | 0 | 390 |

## Commits

| Commit | What |
|---|---|
| 4234541a | The premise note. |
| 9429ceb6 | The exploration. |
| 1cd164e9 | `replies.css`; the digest's answers part is decisions only; `entry.set_state`'s body as the code names it. |
| cad7ae2d | `replies-compose.html` and `replies-mark.html`. |
| 7dfffa9c | `replies-done.html` and `replies-agent.html`. |
| 9b5fc1b0 | The record's pages, open choices and pictures per option. |
| bfdf7d7b | A count of 0 in the drawn app bar is quiet, as the app draws it. |
| ee2dd594 | `replies-needs.html` and `replies-phone.html`; `data-crop` on each option's part that differs; phone fixes in `replies.css`. |
| 9f037844 | The record's needs and phone pages, pictures per option and captures; the README's paragraph and the switcher's entries. |
