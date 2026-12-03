# Replies that land where they count

An exploration for BAT-47 and BAT-48: replies that answer in words but leave a question or a decision open. What the code does today, with file and line, is in the record, [docs/design/blend/replies.md](../design/blend/replies.md); the mock-ups are in the blend.

## 1. In short

Baton closes a question only when the one asked writes an answer aimed at it, and a decision only when someone answers on its card. People and agents often write the right words in the wrong place: a status, a note. The words land; the question or the decision stays open, and keeps waiting in Needs me.

Four ways make a reply land where it counts. They work together:

1. **The composer says what is open** to the writer, and posts the reply as its answer. An agent's write is told the same.
2. **Mark answered** with what was already said: an entry written since the question becomes its answer.
3. **Needs me answers in place**, and lists the questions you asked.
4. **Done settles the open questions.**

The recommendation is 1 and 2 first, then 4 as the net; 3's rows follow from 2.

## 2. What happened, and why

### A person's question stayed open after they finished

An agent asked a person, as a question, to run a script. The person asked back for the exact command, as a question of their own to the agent. The agent replied with a note. The person ran the script and posted "Done." from the composer at the foot of the ticket, as a status.

Two questions stayed open:
- **The agent's question to the person.** A status closes nothing. Only an answer aimed at the question closes it, and the composer at the foot of the ticket has no Answer type: answering takes Reply on the question itself, which opens its own dialog. So the question stayed in the person's Needs me, under Answer, and in the app bar's count.
- **The person's question to the agent.** The agent replied with a note, and a note closes nothing. Nothing told the agent: `entry.append` answers with the entry alone, and an agent's session digest never lists questions to it. Nothing told the person either: Needs me has no row for your own questions, since its You asked is for decisions only.

What the person could do: open the agent's question and Reply "Done." again, which closes it, as they are the one asked. Their own question could not be closed with the agent's note, because only an answer can be accepted; they could only withdraw it. Neither is obvious, and the "Done." already written cannot be counted.

### BAT-47: agents reply with notes

The same cause from the agent's side. An agent answering a person's question writes a note, and the question stays open for hours. Nothing in the response says so, and nothing in the agent's digest lists the question.

### BAT-48: "Go" as a note

A person answered a decision by writing "Go" as a note on its ticket. A decision is answered on its card, with an option chosen. The note sat in the activity, and the decision stayed open, holding the ticket. The ticket's Decisions panel had Answer, beside the activity; but the person was in the composer, and the composer says nothing about a decision waiting on them.

### The thread through all three

Where people and agents write (the composer, `entry.append`) does not know what waits on the writer, and what was written cannot be counted afterwards. When the work is finished, nothing settles what is left: a ticket moved to done leaves its questions open, and they stay in Needs me.

## 3. Four ways

### Way 1: the composer says what is open

**On the web.** When a question to the writer is open on the ticket, the composer at the foot of the activity names it above its bar ("impl-2 asked you: Run the export script…") and offers Answer as a type, aimed at that question. Posting an answer closes the question, and the toast says so. With two or more open to the writer, the line names the newest, and its select picks another. When a decision waits on the writer and holds this ticket or is about it, the same place says "PA-D14 waits on your answer" with **Answer on its card**, which opens the card in place, with any words already typed carried into its comment. The composer never reads the words to guess what they mean.

**For agents.** `entry.append` of a note, status or hand-off by an agent that a question on the ticket asks answers with `warnings`: the question's id, its words, and the call that answers it (type `answer`, `fields.target`). The same for a decision that waits on the agent. The session-start digest gains a part, **Questions to you**.

**Trade-offs.** It catches the reply at the moment it is written, where most go wrong, and there is nothing to learn. The composer gains a line and a type. A reply meant as a plain note goes as the answer if the writer does not look, or the answer is still missed if the writer does not click: question 1 sets the default. An agent can ignore a warning: question 4 asks whether it should refuse instead.

### Way 2: mark answered with what was said

**On the web.** An open question's menu gets **Mark answered…**, listing the entries written on the ticket since the question by anyone but the asker, of any type (note, status, evidence), newest first. Choosing one closes the question with it as the answer, and the question says "answered by lead's status of 14:20". An entry's menu gets **This answers…**, the same from the other end. For a decision, a note's menu gets **Answer PA-D14 with these words…**, which opens the card with the note's words as its comment; the person still chooses an option and sends.

**For agents.** `entry.set_state` to `answered` takes any entry of the ticket written after the question by someone other than the asker, not only an answer:

```sh
baton call entry.set_state key=PA-31 id=e_… --body '{"state":"answered","answer":"e_…","expected_version":1}'
```

Its refusal of a note today ("answer names e_…, which is no answer to e_…") gives way to the close.

**Trade-offs.** It repairs any slip after the fact, whoever made it, with nothing retyped, from the web and the API alike. It needs a server rule change: today only the asker accepts, and only an answer. Question 2 asks who may mark.

### Way 3: Needs me answers in place

**On the web.** An Answer row shows the newest entry on the ticket since the question, when there is one ("Your status, 14:20: Done."), with **Mark answered** beside Reply when that entry is the person's own. **Reply** opens a field in the row, so the answer is posted from Needs me and the row leaves. A new part, **You asked**, under Answer and never counted, lists the person's own open questions with the reply each got, with **Accept** when there is one and **Withdraw**.

**For agents.** Two parts of the digest, beside its answers part, which lists decisions only: **Questions to you**, as in way 1, and **Your questions with a reply**, the agent's own open questions that the one asked replied to without closing.

**Trade-offs.** A stale row clears in one click where it is seen, without opening the ticket. Needs me gains a line on some rows and a part, and it must stay calm (R110). Mark answered from a row needs way 2's rule.

### Way 4: done settles the open questions

**On the web.** A move to done, or a close, with open questions settles them, as question 3 decides: the move asks; or they close with the ticket, each marked "closed with the ticket"; or they stay open and leave Needs me's count. A reopened ticket reopens what its close closed, as its waits reopen today.

**For agents.** `ticket.transition` answers with the questions it closed, or with `warnings` naming those left open, as question 3 decides. A workflow that names questions in a move's `no_open` guard still refuses the move, as today.

**Trade-offs.** It settles whatever the other ways miss, at the moment the work is called finished, which is when the owner asked. Alone it changes nothing before done, and a question that mattered could close unread unless the ticket shows it.

## 4. How they fit

Way 1 prevents most slips as they are written; way 2 repairs the rest with what was already said; way 4 settles what is left at done; way 3 puts way 2 on Needs me's rows, where stale questions are seen. Each needs the server: way 1 the warnings and the digest's part (the composer's Answer type is the web's alone); way 2 the set_state rule; way 3 the row's newest entry and You asked; way 4 the transition.

## 5. Open for the owner

Each choice as a question. The record lists the picture of each option.

1. **The composer, when a question to the writer is open.**
   - A: a line names the question and the type stays Note; one click makes the entry its answer.
   - B: the type starts as Answer, aimed at the newest question to the writer; one click makes it a note.
   - C: nothing before Post; the toast after it asks "Did this answer impl-2's question?" with Mark answered.

   **Recommendation: B.** Someone writing on a ticket where they were asked something is nearly always answering it. The bar names the question before Post, so nothing happens unseen, and a wrong close shows in the activity, where the asker can ask again. A still needs the click that was missed; C asks a second time after every reply.

2. **Who may mark a question answered with an entry already written.**
   - A: the asker, as accepting an answer is today.
   - B: the asker, or the one asked.

   **Recommendation: B.** The one asked already closes the question by writing an answer; naming their own earlier entry is the same power without retyping. In the first case the person was the one asked, and under A only the agent could have closed it.

3. **Open questions when a ticket moves to done or is closed.**
   - A: the move asks: it lists them, each with Mark answered…, Withdraw (your own) or Leave open, and nothing closes without a click.
   - B: they close with the ticket, each marked "closed with the ticket", and a reopen reopens them, as waits do.
   - C: they stay open, and Needs me shows them under FYI, uncounted.

   **Recommendation: B.** Waits already close at done and reopen with the ticket, so it is one rule. The activity keeps each question with its mark, so nothing is lost, and it asks nothing at the moment the work is finished. A adds a dialog to every such move; C keeps open a question no one will answer.

4. **An agent's note on a ticket where a question to it is open.**
   - A: kept, with a warning naming the question and the call that answers it.
   - B: refused (`answer_expected`) unless it is an answer or says it is not one.
   - C: kept, and taken as the answer when it is the agent's first entry since the question; the response says so.

   **Recommendation: A**, with the digest's Questions to you. It follows R203: a warning, never a refusal. An agent writing progress notes on such a ticket is not slowed, and it learns the call when it matters. B makes every note on such a ticket cost a retry; C guesses, and a wrong guess closes a question that should have stayed open.

A decision needs no choice. The composer's line (way 1) and a note's "Answer PA-D14 with these words…" (way 2) both lead to the card, where an option is chosen. Baton never reads "Go" as an answer.

## 6. Screens for the mock-ups

One page per way and one for the phone, in the blend's markup and kit. Each choice's options are states of the same views with the same captions (R203); one primary per view (R92); colour for meaning only (R110, R122).

- `replies-compose.html`, way 1: the ticket with the composer under question 1's A, B and C; posted, the question answered; the decision's line and its card opened in place with "Go" carried into the comment.
- `replies-mark.html`, way 2: an open question's Mark answered…, an entry's This answers…, a question answered by a status; a note's Answer PA-D14 with these words… and the card it opens; question 2's A and B, as the one asked sees the question's menu.
- `replies-needs.html`, way 3: Answer rows with the newest entry, Mark answered and Reply in the row; You asked with Accept and Withdraw; question 2's A and B as Needs me's rows.
- `replies-done.html`, way 4: question 3's A, B and C, each the move to done, then the ticket, then Needs me.
- `replies-agent.html`: the agent's side as CLI transcripts: question 4's A, B and C for `entry.append`; the digest's Questions to you; `entry.set_state` naming a note; `ticket.transition` under question 3's B.
- `replies-phone.html`: each way on a phone, with question 1's and question 3's options.
