# Approvals and progress in the blend: the record

Approvals that fit the person who gives them, and progress a person can see (BAT-66), drawn in the blend. The exploration is [docs/explorations/progress.md](../../explorations/progress.md); this file is the record of what was found, drawn and captured.

## Premise note

What the pages depend on, as the code on `phase-2-build` holds it at 8e1aeb9a.

| What | Where | What it says |
|---|---|---|
| Every ticket passes a person's approval | `internal/workflow/basic.go:47-48`, `:59-66` | `awaiting-approval` awaits a person (`AwaitsHuman`); `in-review → awaiting-approval` is guarded by `review_by_other`; `awaiting-approval → approved` is `human_only` ("approve"); `done` is reached only from `approved` (`:65`) |
| Reopening a done ticket | `internal/workflow/basic.go:69-70` | `done → ready` is `human_only` ("reopen") with a reason, at any time |
| How many went through | Relayed in the brief, not counted here | 24 done tickets on one workspace and 110 on another, each approved by a person |
| Approve on Needs me | `docs/design/blend/needs.html:19`, `:185-189` | Needs me's sections are Decide, Ratify, Approve, Answer and Unblock, then Check and FYI; an Approve row opens the ticket's review step |
| The review step | `web/src/components/ReviewStep.tsx:11-15`; `ticket-2c.html`, view "the review step" | Approve is its one primary; it shows what was filled on entry, the review, open findings, links, the latest evidence and hand-off, and what blocks the move |
| Approval waits never batch | `docs/phase-2/slice-2c-plan.md:540` (ruling 27), `:577` (R64) | Every path to approving a ticket opens its review step; an approval wait never joins a batch. Owner-sync records this as a reversible default |
| Delegation and ratification | `internal/workflow/config.go:113-146`, `:165` | A decision kind has `answerable_by`, `delegable` and `ratification_stands_after`: a delegate's answer stands unless a person overrides it within the window, 7 days when absent |
| Reviews in slice 3 | `docs/phase-2/slice-3-plan.md:70`, `:113`, `:278` | `review.submit` records a READY or NOT-READY verdict with up to 20 findings; `review_by_other` needs a READY verdict from an actor with no claim since the ticket last became active; a person on the web may confirm past it, badged "self-reviewed" |
| Pictures | `internal/attach/files.go:539`; `README.md:328-332` | PNG, JPEG, GIF and WebP are served inline; any other file is a download, so there is no video playback. The README's "Show pictures" rule asks for before and after screenshots on a change to a user interface |
| Arcs | `docs/explorations/goals-and-arcs.md` sections 1 and 3; `docs/design/arcs/arcs.css:15-16` | An arc has two approvals, its plan (Plan review) and its outcome (Checking), and another agent reviews the outcome first. An arc's progress is counts in words with each state's shape, never a bar or a percentage. Arcs are built after slice 3 |
| A workspace's config | `internal/workflow/config.go:18-20`, `:69` | The allowed types, priorities and labels are lists of names; templates have their own editors setting |

**What the pages rest on.** Ways 1 and 3 add a move from `in-review` straight to `approved` for technical work, guarded by `review_by_other` and not `human_only`; reopening is the move that exists. Way 2 reopens ruling 27. The progress view reads done tickets, their summaries and the pictures they cite; arcs add a filter and where each arc stands, drawn as arcs draw it.

## The pages

The pages are generated from page bodies by a builder kept with the design lane's tools (each body wrapped with the blend's head, the app bar and the icons it uses); from here they are edited directly. Their styles are in `progress.css`, which only these pages load, after `blend.css`, `replies.css`, `ask.css` and `slice-4.css`. The pictures in them are made-up drawings of a checkout, an account page and an order email.

| Page | What it draws |
|---|---|
| `progress-choices.html` | The open choices, each option alone in the same view with the same caption, lead's own views: question 1 as lead's Needs me under each way; question 2 as lead's view of PA-44 after it closed; question 3 as lead's Needs me after three technical closes; question 4 as lead's desktop where progress is shown. |
| `progress-1.html` | Way 1, who a ticket is for (4 views): lead's Needs me, with Approve holding the tickets for lead with their pictures and the technical closes under FYI; the review step for PA-41 leading with what changes and the pictures; PA-44 later, closed on review, with *Reopen…*; the agents' terminals, with the visible-change warning and rev-1 closing PA-44. |
| `progress-2.html` | Way 2, technical work approved together (4 views): lead's Needs me with one row for three technical tickets; the card that approves them together; PA-44 later; impl-2's terminal, warned of a missing line for lead. |
| `progress-3.html` | Way 3, the arc (4 views): lead's Needs me with PA-20's outcome to accept; the outcome's card as a showcase of milestones and pictures; PA-44 later, shown in the arc's outcome; the agents' terminals. |
| `progress-view.html` | The progress view (2 views): lead's Progress for Project A, where each arc stands and what's new a day at a time; lead's Progress for PA-20, its steps with their days. |

Every view is lead's, but the agents' terminals. At 390 pixels each view is lead's phone; no view is drawn twice for a phone. In the terminals the `for_you` line, the warnings and the notes are proposals, not today's API.

## The app bar as built

R216 puts the admin places under one menu, so the bar has room for the daily ones.

- **From 1,100 pixels** the nav is Dashboard with its count, Projects, Board, Progress and Docs, then **Manage**. Manage holds Team, Templates and Config, a rule, then Grants, Lint and Server admin, each for those who may see it. A viewer with one of these places has that link in Manage's place. The bar is the same width for a member and for the server's admin.
- **Manage is a disclosure**, as the account menu is: a button with `aria-expanded`, links reached with Tab. Esc closes it and gives focus back; a press elsewhere, focus leaving and a page opening close it too. On a page of Manage's the button has the nav's fill, and the page's row is the one marked as current.
- **Below 1,100 pixels** Menu lists Projects, Board, Progress and Docs, then the same places in the same order under the heading Manage, then Keyboard shortcuts and the account. A list taller than the screen scrolls in itself, over the page and its New ticket button. When the window narrows with Manage open, Manage closes and Menu takes its focus.

## The Progress page as built

`/w/:ws/progress`, over `progress.get`: what a workspace finished, a day of the reader's own at a time, newest first. The heading, the day headings, the card a day with hairlines, a row's order and the place of the line that folds technical work follow `progress-view.html`. It departs from the drawing here:

| `progress-view.html` draws | The page | Why |
|---|---|---|
| "Where each arc stands", cards at the top | One link, "Where each project stands: Projects" | The Projects page shows it |
| A project's steps with their days (view 02) | Not drawn; `?arc=` shows that project's finished tickets | The project's page has the steps, and links here as "What was built" once something of it is finished |
| Chips: All, For you, one a project | A check box, Group by project, off at first and kept in the browser for each workspace; only on a board that has projects | The owner's choice (BAT-D127); a large board has more projects than chips fit |
| Every row with a picture | A picture only where one shows the result: at most three, then "+n", which opens the ticket | Most tickets have none, and an option's picture is not what was built |
| Every ticket for the owner listed | Six rows a day, then Show more | A busy day is read in a minute |
| "impl-2 · approved by lead" | "approved by lead" or "approved by agents"; "closed by" either where nobody approved it; nothing where no move finished it | Who built it is on the ticket |
| "3 technical tickets closed on review: PA-44, PA-45, PA-46" | Their count by project, most first, three named; Show opens titles, ten at first | A list of keys tells a person nothing |

- **Grouped**, a day stays one card. Each project has a slim tinted header with a folder mark, its name (a link to its page), its key and what it finished; In no project is last, in plain grey with a dashed mark, a look held by one rule of the stylesheet. A project with only technical tickets is its header, their number and Show. A day names four projects, then "n more projects" with what they finished, in words: a row of one of those has its project's name over it, without counts.
- **A day is one read** of six rows. When they stop inside a project, Show more stands there; a later project with rows has its header and Show. Each reads that project alone, and reads on past an answer that stops at its size.
- **The first load** goes back until three days or twelve rows show; Earlier goes on. A ticket finished with the page open reads its day again, and so does one reopened: when only its day's count held it, every day on screen is read again. A day read once stays on screen, over midnight too.
- **An approval** is one that leads to review or done, whatever the workspace calls the move, or a review the closing move had to pass on. It holds while the ticket goes on, and ends with a reject, a reopen, or a move back over the step it was approved in. An answer that sends a ticket back into work is none.
- **Back from a ticket, and Forward to the page**, finds the days, the open lists with as many titles, the scroll and the focus on the link followed, kept for the history entry as the board keeps its own. A reload keeps the place; a visit opened anew starts at the top with three days. The days are read again behind it: one that changed since shows what it holds now under the same open lists, and when the link's ticket has left its day, the day's heading has the focus.
- **A read that fails** leaves one way to try again, in the place of what it was for, and the focus on it: Earlier goes while a day it asked for could not be read, and Show more while its rows could not.

## Open for the owner

Each option is drawn alone, in the same views as the other options of its question, with the same caption title (R203). Every view is lead's. Questions 2 and 3 are drawn with question 1 at A.

| Question | Views drawn per option | Left out, and why |
|---|---|---|
| 1. How technical work reaches done | `progress-choices` 01 to 03 (lead's Needs me) | Each way's card: on `progress-1` to `progress-3`, view 02 |
| 2. Who decides a ticket is technical | 04 to 06 (lead's view of PA-44) | Needs me: it looks the same under every option |
| 3. Where a technical close shows afterwards | 07 to 09 (lead's Needs me) | The ticket: it looks the same |
| 4. Where progress lives | 10, 11 (lead's desktop, where progress is) | An arc's own progress: on `progress-view`, view 02 |

Pictures per option, by view number. Each view's shots are named `progress-choices--<nn>-<letter>-…-<width>-<look>.png`, and its crop to the part that differs (`data-crop`: the screen for Needs me and progress, the side panel for PA-44) `progress-choices--<nn>-<letter>-q<question>-<width>-<look>.png`, at 1280 and 390, in Slate light and Graphite dark.

- **Question 1.** A: 01. B: 02. C: 03.
- **Question 2.** A: 04. B: 05. C: 06.
- **Question 3.** A: 07. B: 08. C: 09.
- **Question 4.** A: 10. B: 11.

Recommended (the exploration says why): 1 A, with C's showcase once arcs are built; 2 A; 3 A; 4 A.

## Plan gaps

- **A move for technical work.** `in-review → approved` without `human_only` for tickets marked technical needs a guard that reads the mark; Basic's guards today name no ticket field (`basic.go:59-66`).
- **The mark.** Templates have no audience, and types are a list of names (`config.go:18-20`); question 2's answer decides where it lives.
- **The "for you" line.** The summary has no such line; the terminals draw `for_you` as a proposal.
- **Warnings on a move.** The terminals draw a move's answer carrying `warnings`; whether a move's answer has room for them is for the build plan.
- **Video.** No video type is served inline (`files.go:539`); GIF is drawn, video is not.
- **Arcs.** Way 3 and the progress view's arc parts wait for arcs, after slice 3.

## Captures

Every page in Slate light and Graphite dark, at 1280 by 800 and at 390 by 844 (scale 2), each view scrolled to the top and shot alone; each option's view also cropped to the elements marked `data-crop`. Console errors, page errors, failed requests and HTTP errors are counted; scrollWidth is read at 390.

| Page | Views | Shots | Crops | Errors | scrollWidth at 390 |
|---|---|---|---|---|---|
| `progress-choices` | 11 | 44 | 44 | 0 | 390 |
| `progress-1` | 4 | 16 | none | 0 | 390 |
| `progress-2` | 4 | 16 | none | 0 | 390 |
| `progress-3` | 4 | 16 | none | 0 | 390 |
| `progress-view` | 2 | 8 | none | 0 | 390 |

The 44 crops were read on four sheets, one per question; each shows what its caption says.

## Commits

| Commit | What |
|---|---|
| 9241a1bb | The premise note. |
| ff4749f7 | The exploration. |
| 80f59559 | The pages and `progress.css`. |
| 60309163 | The record's pages, open choices, plan gaps, captures and commits; the README's paragraph and the switcher's entries; the pages' captions, arc counts and the batch card's backdrop. |
