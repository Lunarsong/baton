# Ask in the blend: the record

An explicit Ask (BAT-62), and Needs me showing an agent's reply to your question or to a ticket you filed (BAT-61), drawn in the blend. The exploration is [docs/explorations/ask.md](../../explorations/ask.md); this file is the record of what was found, drawn and captured. It builds on the replies design ([replies.md](replies.md)) and on slice 3's bell ([bell-3.html](bell-3.html)), and does not redraw them.

## Premise note

How a person asks and where an answer shows, as the code on `phase-2-build` holds it at 550d446a.

**A question entry, its addressee and its answer:**

| What | Where | What it does |
|---|---|---|
| A question names whom it asks | `internal/entry/append.go:36`, `:195-240` | A `question` takes `addressee`: a member who is neither a viewer nor disabled, a role (`role:…`) such a member holds, or `any_human`. With none, anyone but the asker may answer. |
| An answer names its question | `internal/entry/append.go:37`, `:371-386` | An `answer` takes and needs `target`, a question of the same ticket; anything else is refused (`invalid_reference`). |
| Which answer closes it | `internal/entry/append.go:252-270` | Only an answer from whom the question asks; any other is a reply and the question stays open. |
| Its state | `internal/entry/append.go:452-458`; `internal/api/entry.go:137` | A question starts `open`; the closing answer sets it `answered` in the same command. `question_state` is `open`, `answered`, `withdrawn` or `superseded`. |
| Accept and Withdraw | as [replies.md](replies.md)'s premise records (`internal/entry/setstate.go`) | The asker accepts an answer by someone else, or withdraws their own question. |
| Settled, to be built (R209) | `docs/phase-2/coordinator-rulings-2026-10-13.md`, R209 | The composer starts as an answer when a question to the writer is open; the asker or the one asked marks a question answered with an entry already written; done or closed closes a ticket's questions ("closed with the ticket"); an agent's note gets a `question_open` warning; the agent's digest gains Questions to you and Your questions with a reply. |

**Ask… on the ticket page, and nowhere else:**
- The ticket header's **Ask…** (`web/src/pages/ticket/TicketHeader.tsx:87-88`, titled "Ask a person, an agent or a role a question on this ticket") opens the composer in a dialog titled "Ask a question on PA-31" (`web/src/pages/ticket/Composer.tsx:327`).
- Its addressee is chosen from people, agents, roles and any human, never the asker, and starts at the ticket's one assignee, else the agent that last updated its summary (`Composer.tsx:14-18`).
- It can block the ticket until the question is answered, with a question wait added in the same action (`Composer.tsx:304-315`).
- No other page asks. The keyboard map has `c` for Create a ticket anywhere, and `a` (Add an entry) and `r` (Reply to the question) on a ticket; no key asks (`web/src/lib/keys.ts:51-80`). "Ask for a decision" (`web/src/pages/ticket/DecisionsBlock.tsx:86`) raises a decision, not a question.

**Needs me's sections:**
- The sections that count are Decide, Ratify, Approve, Answer and Unblock (`internal/needs/get.go:42`), then Check, counted until acknowledged, and FYI, never counted (`:157-164`).
- **You asked** is read from `decision.AskedOf` alone (`internal/needs/get.go:88`) and shown under Decide, never counted (`internal/api/needs.go:234-236`, `:250-252`; `web/src/pages/Needs.tsx:474`). A person's own open question has no row; the replies design's way 3 draws one ([replies-needs.html](replies-needs.html), view 2).
- Check and FYI rows are made from decision events only (`internal/decision/needs.go:225-233`; sources in `internal/api/needs.go:152`; FYI's are `internal/needs/get.go:44-46`).
- A ticket records who created it (`internal/api/ticket.go:96`, `created_by`), and nothing in Needs me reads it. A reply on a ticket the person filed shows nowhere but on the ticket.

**Ticket types and templates:**
- A workspace's types come from its workflow; the Basic workflow's are `task` and `bug` (`internal/workflow/basic.go:81`). There is no question type.
- Each workspace starts with six seed templates (`internal/template/seeds.go`; README, "Templates"): `bug-report`, `design-brief`, `hand-off`, `pull-request`, `measurement` and `decision-request`. A template makes a ticket, an entry or a decision of a type it names (`internal/api/template.go:97-100`). There is no question template.
- `design-brief` makes a `task` with a human-only `owner_signoff` and the sections Problem (required) and Constraints, among others (`internal/template/seeds.go:28-34`). A ticket filed from it asks in its words, but holds no question entry: nothing records whom it asks or whether it was answered.

**What an agent sees of a question to it:**
- `baton wait --addressed-to-me`, the default, wakes on "tickets assigned to it, questions and decisions addressed to it or its role" (`internal/cli/wait.go:174-187`).
- `needs.get` and `owed.list` list the question under Answer; the session digest does not until R209's Questions to you is built ([replies.md](replies.md)'s premise, "What an agent sees").
- The agent answers with `entry.append`, type `answer`, `fields.target` naming the question.

**Plan.** The exploration first, in plain words, with each open choice as a question; then the pages in the blend's markup, one per way, an agent's page and an open-choices page with the owner's own views first; each captured and read before its commit; then this record's pages, open choices with their pictures, captures and commits.

**Verification standard.** Every page and state captured in Slate light and Graphite dark at 1280 and 390, with 0 errors and scrollWidth 390 at 390; every shot read; each option's crop read; `go test ./tools/namescan/` passes.

## The pages

The pages are generated from page bodies by a builder kept with the design lane's tools (each body wrapped with the blend's head, the app bar and the icons it uses); from here they are edited directly. Their styles are in `ask.css`, which only these pages load, after `blend.css` and `replies.css`; it carries slice 3's bell rules, so `slice-3.css` is not loaded with `replies.css`.

| Page | What it draws |
|---|---|
| `ask-choices.html` | The open choices, each option alone in the same view with the same caption, lead's own views first: question 1 as lead's Needs me and lead's bell when impl-2's answer arrives; question 2 as lead's Needs me after coord-1 replies on PA-60, which lead filed; question 3 as lead's Ask dialog opened on PA-31. At 390 pixels each view is lead's phone. |
| `ask-1.html` | Way 1, Ask from anywhere, on a ticket (7 views): lead's Needs me with Ask in the app bar and `Q`, and at Needs me's head on a phone; the Ask dialog opened from Needs me; PA-62, the question ticket, after lead asks, with a toast saying where the answer will show; impl-2's terminal; lead's Needs me when the answer arrives, counted in You asked, with a toast; PA-62 answered, with Accept; the three on lead's phone. |
| `ask-2.html` | Way 2, a question ticket (7 views): the Ask dialog over lead's board, making a question ticket assigned to impl-2; PA-62's card on the board with the question mark; PA-62 assigned to impl-2; impl-2's terminal, woken by the ticket and the question at once; the answer arriving on Needs me, with a toast; PA-62 answered; lead's phone. |
| `ask-3.html` | Way 3, Ask from Needs me (8 views): the field at Needs me's head, with Replies to you above Decide; the field opened in place; PA-62 after lead asks; impl-2's terminal; Replies to you when the answer arrives, with a toast; Replies to you at 15:10 with coord-1's reply on PA-60, not counted; PA-62 answered; lead's phone. |

Each way page is drawn with the recommended options (question 1 B, question 2 B, question 3 B), so the ways differ where Ask starts, in what it makes there and in where the answer shows; way 2's own bell (question 1 C) and its always-a-new-ticket dialog (question 3 A) are on `ask-choices.html`. Every view is lead's, but impl-2's terminal. In the terminal, `baton wait`'s text line is `<workspace>:<seq> <type> <object> by <who>` (`internal/cli/wait.go:750`), and an entry's event names the entry's id as its object, since an entry has no key (`internal/api/feed.go:53`; `internal/check/entries.go:44`): `PA:1213 entry.appended e_01JD… by lead`.

## Open for the owner

Each option is drawn alone, in the same views as the other options of its question, with the same caption title (R203). Every view is lead's: the person who asked, or who filed the ticket.

| Question | Views drawn per option | Left out, and why |
|---|---|---|
| 1. An answer to your question, on Needs me and the bell | `ask-choices` 01 to 03 (lead's Needs me when impl-2's answer arrives), 04 to 06 (lead's bell then) | impl-2's terminal: the agent answers the same way under every option. A and B's bell views look the same; both are kept, since C's differs. |
| 2. A reply on a ticket you filed | `ask-choices` 07 to 09 (lead's Needs me after coord-1 replies on PA-60), drawn with question 1 at B | The bell: no option adds the reply to it. |
| 3. What Ask makes | `ask-choices` 10, 11 (lead's Ask dialog opened on PA-31) | The dialog opened from Needs me: there both options make a new question ticket. |

Pictures per option, by view number. Each view's shots are named `ask-choices--<nn>-<letter>-…-<width>-<look>.png`, and its crop to the part that differs (the elements marked `data-crop`: the frame for Needs me, the bell and its list for the bell, the dialog for the Ask dialog) `ask-choices--<nn>-<letter>-q<question>-<width>-<look>.png`, at 1280 and 390, in Slate light and Graphite dark.

- **Question 1.** A: 01, 04. B: 02, 05. C: 03, 06.
- **Question 2.** A: 07. B: 08. C: 09.
- **Question 3.** A: 10. B: 11.

## Plan gaps

- **Accept on a question ticket.** The pages draw Accept moving PA-62 to done. The Basic workflow starts a ticket in backlog (`internal/workflow/basic.go:41`) and reaches done only from approved (`:64-65`), so no move takes a question ticket from backlog to done today. How Accept closes it, in any workflow a workspace has, is for the build plan.
- **Way 2's wake.** impl-2's terminal shows `ticket.created` for the ticket assigned to it. `baton wait --addressed-to-me` wakes on "tickets assigned to it" (`internal/cli/wait.go:183-186`); that a new ticket's assignment reaches it as `ticket.created`, rather than as a later `ticket.updated`, is drawn from the event names (`internal/ticket`, `EventCreated`), not traced through the filter.

## Captures

Every page in Slate light and Graphite dark, at 1280 by 800 and at 390 by 844 (scale 2), each view scrolled to the top and shot alone; each option's view also cropped to the elements marked `data-crop`. Console errors, page errors, failed requests and HTTP errors are counted; scrollWidth is read at 390.

| Page | Views | Shots | Crops | Errors | scrollWidth at 390 |
|---|---|---|---|---|---|
| `ask-choices` | 11 | 44 | 44 | 0 | 390 |
| `ask-1` | 7 | 28 | none | 0 | 390 |
| `ask-2` | 7 | 28 | none | 0 | 390 |
| `ask-3` | 8 | 32 | none | 0 | 390 |

The way pages draw no options, so they have no crops. Each of `ask-choices`' 44 crops was read, on contact sheets at half scale: each shows what its caption says, except that views 04 and 05's 1280 crops show the bell alone, so Needs me's count, which tells A from B, is in their 390 crops and full shots.

## Commits

| Commit | What |
|---|---|
| 4aeabc05 | The premise note. |
| 95310aa6 | The exploration. |
| 14c63375 | `ask-choices.html` and `ask.css`; the record's pages, open choices with their pictures, and captures; the README's paragraph and the switcher's entry. |
| 6d4fdb63 | The way pages `ask-1.html` to `ask-3.html` and their rules in `ask.css`; the record's pages; the README's and the switcher's entries; question 1's toast as a line shared by every option. |
