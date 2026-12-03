# Approvals that fit, and progress you can see

Many tickets are technical, written by agents for agents, and every one of them waits for a person's approval before it is done. At the same time there is no place to see what has been built, with pictures, over days and weeks. This exploration looks at both: how to separate "is it right technically" from "is it what I want", and how to show progress. The pages are in `docs/design/blend/` (`progress-*.html`); [progress.md](../design/blend/progress.md) is their record.

## In short

- **Today every ticket waits on a person.** In the Basic workflow a ticket reaches done only through `approved`, and only a person approves. The review step then shows revisions, verification tables and findings: what a reviewer needs, not what you need.
- **Split the two questions.** "Is it right" belongs to agents and an independent reviewer, which slice 3 makes real (`review.submit`, `review_by_other`). "Is it what I want" belongs to you, and is asked only where there is something for you to see.
- **The recommended way: each ticket says who it is for.** A ticket is *for you* or *technical*. Technical work closes after an independent review and is listed for you to look at and reopen within 7 days, as a delegate's answer to a decision stands unless you override it. Tickets for you still wait for your approval, and their approval card leads with what changes for you and the pictures.
- **Visible changes carry pictures.** A ticket marked as a visible change that reaches you without pictures gets a warning, never a refusal. GIF recordings work today; video would need a player.
- **Progress gets a page.** *Progress* lists what was built, newest first, with pictures and one line each, per workspace and per arc, and shows where each arc stands.

## Why approvals feel heavy today

1. **Every ticket, whatever it is.** A refactor, a test fix and a new checkout screen each wait in Needs me's Approve section. Nothing tells the work you should judge from the work a reviewer already judged.
2. **The card speaks to reviewers.** The review step shows the head revision, the verification table, the review's verdict, open findings, links, evidence and the hand-off. It says what was done, not what changes for you.
3. **The check is done twice.** By the time a ticket reaches you, another agent has reviewed it (`review_by_other`, from slice 3). For technical work your approval repeats that review, without the context to add to it.
4. **One at a time, by design.** Approving a ticket always opens its review step, and approval waits never batch (ruling 27, R64). That keeps you from approving work unseen, and it also means ten technical tickets are ten full reviews.
5. **Pictures are optional and buried.** The README asks agents for before and after screenshots on interface changes, but the approval card does not lead with them, and nothing reminds an agent who forgot.
6. **No view across tickets.** Progress is visible only ticket by ticket, at the moment you approve one.

## Ways to separate "is it right" from "is it what I want"

### Way 1: who a ticket is for

Each ticket says who it is for: **for you** (a change you would notice: a screen, a behaviour, a word in the product) or **technical** (everything else). A technical ticket moves from in-review to approved on its own once an independent review says READY, and an agent may make that move; it never waits in Approve. Each technical close is listed for you for 7 days, with its one line of what it means for you and a *Reopen…* button; reopening is the move Basic already has. A ticket for you waits for your approval as today, and its card leads with "What changes for you" and the pictures, with the technical detail folded below.

- **Gains:** your Approve section holds only what you can judge. Nothing technical is hidden: each close is listed, and reopening works. It reuses the review, the reopen move and the ratification window's idea.
- **Costs:** a ticket marked technical by mistake closes without you. Who marks it (question 2) and the listing are the guard.

### Way 2: technical work approved together

Every ticket still waits for you, but technical tickets carry a one-line "for you" and can be approved together from one card: each row ticked, its line and its reviewer's verdict shown, its review step one click away, and one *Approve 5*.

- **Gains:** fewer clicks; you still approve everything.
- **Costs:** it reopens ruling 27 (approval waits never batch), which owner-sync records as a reversible default. You still approve work you cannot judge, now with less in front of you.

### Way 3: approve the arc, with its showcase

Once arcs are built, the tickets inside an arc are technical by default: each closes on its review. You approve the arc's plan and its outcome, as the arcs design already has it, and the outcome's card (Checking) becomes a showcase: each milestone's tickets with their pictures and their one line, technical ones counted in a line of their own. Loose work, outside any arc, is approved per ticket or by way 1.

- **Gains:** you judge results at the size you care about, with the pictures side by side. It adds no gate: Checking exists.
- **Costs:** it needs arcs, so it helps only after they are built, and only for work inside an arc.

### Way 4: an approval policy per workspace

A setting in the workspace's config says which tickets wait for a person: *every ticket* (today's Basic, and the default), *tickets for you* (way 1), or *tickets for you, and each arc's outcome* (ways 1 and 3). It is the switch that holds the other ways, not a way of its own. It works for any operator: nothing changes on a workspace until its admin picks a policy.

### Side by side

| | Way 1: who it is for | Way 2: together | Way 3: the arc |
|---|---|---|---|
| What waits on you | Tickets for you | Every ticket; technical ones in one card | Each arc's plan and outcome; loose tickets for you |
| What closes without you | Technical tickets, after an independent review | Nothing | An arc's tickets, after their reviews |
| How you see what closed | Listed for 7 days, with Reopen | You approved it | In the arc's showcase, then on Progress |
| Rulings it touches | None | Ruling 27 | None; arcs' Checking gains its showcase |
| When it can be built | After slice 3 | After slice 3 | After arcs |

## Visible changes

- **A mark, then a soft rule.** A ticket can be marked as a visible change, with a label the workspace names in its config. When it moves to in-review with no picture attached, the move succeeds and its answer carries a warning: "PA-41 is a visible change with no pictures: attach before and after shots." The approval card then says "No pictures" in one quiet line. Nothing is ever refused, and a ticket that is not marked asks for nothing.
- **The approval card leads with them.** For a ticket for you, the card opens on "What changes for you", then the pictures (before and after, side by side, opening the viewer), then the review's verdict in one line. The revision, verification, findings and links fold under *Technical detail*.
- **Recordings today.** GIF is accepted and served inline, so a short screen recording plays where a picture would. GIFs are large and silent, with no pause or scrubbing.
- **What video would add.** MP4 or WebM, a fraction of a GIF's size for the same length, with a player to pause and scrub, and a frame as its thumbnail. It needs a new type served inline as video, a thumbnail taken from a frame, and the lint to accept it. It is a later step, not part of this one.

## A progress view

- **What's new.** A page, *Progress*, lists what was built, newest first, grouped by week: each done ticket for you with its title, its one line, its after picture or recording and the day it closed, and technical work as one line per day ("4 technical tickets closed: Open"). A filter chooses an arc, or *For you* alone.
- **Where each arc stands.** At the top, each arc in Now: its state, uphill or downhill, and its tickets counted in words, as the Arcs page draws them, never a bar or a percentage.
- **Per arc.** An arc's own progress lists its milestones in order, each with the day it was done and its pictures, and what is still open. The arc page links to it.
- **Built from what exists.** Done tickets, their summaries and the pictures their summaries and evidence cite. Before arcs are built, Progress shows the workspace alone; arcs add the filter and where each stands.

## Open for the owner

Each question is drawn on `progress-choices.html`, one view per option, every view your own (lead's). [progress.md](../design/blend/progress.md) lists the pictures per option.

1. **How technical work reaches done.**
   - A. It closes after an independent review, and is listed for you to reopen (way 1).
   - B. You approve it, several at once, each with its one line (way 2).
   - C. You approve each arc's outcome with its showcase, and loose work as today (way 3).

   *Recommended: A,* with C's showcase on Checking once arcs are built. A takes technical work out of your queue without hiding it, and touches no ruling. B keeps you approving what a reviewer judged, and reopens ruling 27.
2. **Who decides a ticket is technical.**
   - A. Its template: a person marks a template technical, and tickets made from it are; a person can change it on any ticket.
   - B. The agent that files it, on a field; the reviewer confirms it in its verdict; a person can change it.
   - C. Only a person, on each ticket; agents may suggest it.

   *Recommended: A.* The line is drawn once, by a person, where a ticket's shape already lives, so it cannot drift ticket by ticket, and any agent can still mark its work for you. B lets the agent whose work skips you decide that it does; C puts every ticket back in front of you.
3. **Where a technical close shows afterwards.**
   - A. Needs me's FYI, not counted, for 7 days, with *Reopen…*.
   - B. Needs me's Ratify, counted until you look at it.
   - C. Only on Progress.

   *Recommended: A.* It is in front of you without asking anything of you. B makes each technical close a task again, the weight this is meant to remove; C hides it where you may not look.
4. **Where progress lives.**
   - A. A *Progress* page of its own, per workspace, with arcs as a filter.
   - B. A *What's new* tab on the Arcs page, and a *Built* section on each arc's page.

   *Recommended: A.* It can be built before arcs, from done tickets alone, and arcs then add to it. B waits for arcs, and leaves loose work out.

## What it would take

- **A move for technical work:** `in-review → approved` for tickets marked technical, guarded by `review_by_other`, not `human_only`; Basic keeps today's path for tickets for you.
- **A "for you" line** in the summary, one sentence, written when the ticket moves to in-review.
- **The mark:** a template's audience (question 2), and a label for visible changes, both in the workspace's config.
- **The listing:** a Needs me FYI row per technical close for 7 days (question 3).
- **The progress view:** a read over done tickets, their summaries and cited pictures.
- **The policy:** a workspace config setting with today's behaviour as its default.

## Mock-ups

- `progress-choices.html`: the open questions, each option alone in lead's own views.
- `progress-1.html`: way 1, who a ticket is for.
- `progress-2.html`: way 2, technical work approved together.
- `progress-3.html`: way 3, approving the arc with its showcase.
- `progress-view.html`: the progress view, a workspace's and an arc's.
