# Ask: a question from anywhere, and where its answer shows

An exploration for BAT-62 (a person asks an agent a question from anywhere) and BAT-61 (Needs me shows when an agent replies to your question, or to a ticket you filed). What the code does today, with file and line, is in the record, [docs/design/blend/ask.md](../design/blend/ask.md); the mock-ups are in the blend. It builds on the replies design ([replies.md](replies.md)), whose rulings (R209) are settled, and on slice 3's bell, whose set is decided.

## 1. In short

Today a person asks a question only from a ticket's page, with Ask…. To ask about something with no ticket yet, they file a ticket and write the question in its words, as BAT-60 was filed. Nothing then records that it is a question, whom it asks, or whether it was answered. When the agent replies, nothing in Needs me shows it: You asked lists decisions only, and the bell's set has no answers.

Three ways make asking explicit. Each starts somewhere, makes a question that Baton tracks, and shows its answer where the person looks:

1. **Ask from anywhere, on a ticket.** An Ask button in the app bar, and the key `q`. The dialog asks on the ticket you are on, on another you find, or on a new question ticket.
2. **A question ticket.** Ask always makes a ticket of its own, assigned to whom it asks. Its answer counts in Needs me, and rings the bell, until you accept it.
3. **Ask from Needs me.** Ask sits at the head of Needs me, beside where answers arrive: a section of replies to you, holding answers to your questions and replies on tickets you filed.

The recommendation is way 1's Ask and dialog, with way 3's place for answers: an answer counts until you accept it, the bell's set stays as decided, and a reply on a ticket you filed shows beside your questions without counting. Section 6 has the choices.

## 2. Why asking feels hidden

**Ask lives on one page.** The ticket header's Ask… is the only place a question starts. From Needs me, the board or a phone, there is no Ask, and no key asks.

**A question needs a ticket first.** Every question is an entry on a ticket. With no ticket to hand, the person files one and writes the question as its words. That ticket is a task like any other: it holds no question entry, so nothing knows whom it asks, nothing waits on an answer, and nothing closes when the answer comes.

**The answer arrives where you are not looking.** An agent's answer lands in the ticket's activity. Needs me's You asked lists the decisions you raised, not your questions; the replies design draws your open questions there (way 3 of [replies.md](replies.md)), not counted, and that is still to be built. The bell's set is for what cannot wait: a claim taken over, failed sign-ins, an override, an escalation, your items overdue or due within a day. "Your question was answered" is not in it.

**A reply on your own ticket shows nowhere.** A ticket records who filed it, but nothing in Needs me reads that. When an agent replied on BAT-60, the only way to know was to open BAT-60.

## 3. Three ways

The story in each: lead, a person, wants to know whether October's export included refunds, and asks impl-2, the agent that ran it. impl-2 answers.

### Way 1: Ask from anywhere, on a ticket

- **Where it starts.** An **Ask** button in the app bar, left of the bell, on every page, and the key `q` anywhere (free today; `c`, `a` and `r` are taken). On a phone, Ask is in the menu and at the head of Needs me.
- **The dialog.** "Ask a question" has three parts: **To** (an agent, a role or a person, never yourself; agents are marked), **Question**, and **About**:
  - on a ticket's page, that ticket, chosen;
  - elsewhere, **A new question ticket**, chosen;
  - **Another ticket…** finds one by key or words, listing first the tickets the one asked holds, then those changed in the last week.
  On an existing ticket, "Wait for the answer before this ticket moves on" adds the question wait, as Ask… does today. One primary action: **Ask**.
- **What it makes.** On a ticket, a question entry, as today's Ask…. As a new question ticket, a ticket from the `question` template (below), titled with the question's first line, whose first entry is the question.
- **What the agent sees.** `baton wait` wakes with the new question; `needs.get` lists it under Answer; R209's digest lists it under Questions to you. It answers with `entry.append`, type `answer`, aimed at the question.
- **Where the answer shows.** Needs me's You asked, as the replies design draws it, with the answer in the row and **Accept**, **Reply** and **Withdraw…**. A toast if lead has Baton open. The question ticket's page leads with the question and its answer.
- **What you do next.** Accept closes the question; Reply asks again on the same ticket.
- **How it ends.** On a question ticket, Accept closes the ticket too: the ticket moves to done, and the question reads "answered". On another ticket, the question closes and the ticket goes on.

### Way 2: A question ticket

- **Where it starts.** Ask in the app bar and `q`, as in way 1.
- **The dialog.** **To** and **Question** only, and an optional **About** that links a ticket. It always makes a new ticket.
- **What it makes.** A question ticket, assigned to the agent or person it asks (a role's question is assigned to no one; the role's holders see it). Its first entry is the question. On the board it is a card with the question mark.
- **What the agent sees.** Two things at once: a ticket assigned to it and a question addressed to it. `baton wait` reports both.
- **Where the answer shows.** Needs me counts it under You asked, as "answered", until you act; the bell adds "impl-2 answered your question" to its set, with the dot.
- **What you do next, and how it ends.** Accept closes the ticket. Reply keeps it open and asks again. Withdraw… closes it unanswered.

### Way 3: Ask from Needs me

- **Where it starts.** A field at the head of Needs me: "Ask an agent, a role or a person…". It opens into the same three parts as way 1's dialog, in place. `q` focuses it from anywhere, taking you to Needs me.
- **What it makes.** As way 1: a question on a ticket you name, or a new question ticket.
- **What the agent sees.** As way 1.
- **Where the answer shows.** A section at Needs me's head, **Replies to you**: answers to your questions, and replies on tickets you filed (section 4). Each answer counts until you Accept or Reply. The bell is as decided.
- **What you do next, and how it ends.** As way 1.

### The question template

Ways 1 to 3 make a new question ticket the same way. Baton gains a seventh seed template, `question`, which every workspace gets and may edit like the others (any operator, R147). A template makes a ticket of a type the workspace has, so it makes the workflow's first type, `task` in the Basic workflow; there is no question type. What marks a question ticket is its template and its first entry, a question; the ticket page and the board read both. A workspace that retires the template still has Ask on a ticket.

## 4. A reply on a ticket you filed (BAT-61)

**What counts as one.** A ticket you filed (its `created_by` is you), that you do not hold, with an entry by someone else since you last opened it. A question to you on it is already under Answer, so it is not repeated. A status the workflow posts, or a move, is not a reply.

**How it relates to You asked.** Filing a ticket for an agent is asking, so the row sits with your questions: one row per ticket, showing the newest reply and who wrote it, with **Open** and **Mark read**. It leaves when you open the ticket or mark it read, or when the next reply replaces it.

## 5. How they fit

The ways share the dialog's parts, the question template and the agent's side. They differ in three places: where Ask starts, what Ask makes, and where the answer shows. The open choices below are those places, drawn in the same views for each option, starting with what lead sees when the answer arrives.

## 6. Open for the owner

**Question 1. An answer to your question, on Needs me and the bell.**
- A. In You asked, not counted, as the replies design draws it.
- B. In You asked, counted until you Accept, Reply or Withdraw.
- C. B, and the bell adds "impl-2 answered your question" to its set, with the dot.

Under every option, a toast shows the answer while you have Baton open; the way pages draw it.

Recommended: **B.** The owner asked for something "clear and actionable": an answer waits for you to accept it or ask again, which is an action, so it counts. The bell stays for what cannot wait, so its dot keeps meaning "look now" (the decided set, BAT-D46).

**Question 2. A reply on a ticket you filed.**
- A. In You asked, one row per ticket, counted until you open it or mark it read.
- B. In You asked, one row per ticket, not counted.
- C. In FYI, not counted.

Recommended: **B.** It is seen where your questions are, which is what was missing for BAT-60. It is not counted because a reply may need nothing from you; when it does, the agent asks you a question, and that counts under Answer. Agents post often on the tickets they work, so counting each would make the count noisy (low stress, R110).

**Question 3. What Ask makes, from the Ask dialog.**
- A. Always a new question ticket; About only links the ticket it concerns.
- B. On a ticket, a question on it; elsewhere a new question ticket; Another ticket… finds one.

Recommended: **B.** A question about PA-31 belongs in PA-31's activity, where its agent already works and where it can hold the ticket with a wait. A new ticket is for a question nothing holds yet.

**Where Ask starts** is not a separate choice: the recommendation is the app bar's Ask and `q` on every page, and on a phone the menu and Needs me's head. Way 3's field at the head of Needs me is drawn so the owner can say if they want it instead.

## 7. Screens for the mock-ups

- **Each way:** where Ask starts; the Ask dialog; the question ticket made; the agent's side as a CLI transcript; the answer arriving on Needs me with the bell; the question ticket answered; the phone.
- **The open choices:** each option of questions 1 to 3 alone, in the same views, captioned with whose view it is: lead's Needs me and lead's bell for question 1, lead's Needs me for question 2, lead's Ask dialog for question 3, each also on lead's phone.
