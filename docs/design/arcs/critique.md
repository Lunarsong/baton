# Arcs mock-ups: the critique's findings and what became of them

Two critics read the polished set: one for polish (AP) and one for the design against the owner's answers and the cards (AD). Every blocker and should is fixed at its cause, and so is every nit; one should is declined with its evidence.

The owner's answers in R126 decide the largest finding (AD-01, AP-01): the set follows them. An arcs permission replaces "admins" (BAT-D12), and arcs come after slice 4 (BAT-D13), so the slice 3 and slice 4 tags are gone and only the Later tag stays. BAT-D11 stays open, drawn as its recommended option.

| ID | Severity | Disposition | What changed, or why not |
|---|---|---|---|
| AD-01 | blocker | fixed | The set follows R126: the arcs permission at edit or propose only on Team, Arcs, Change focus, the proposal and plan review; no slice tags; the overview shows BAT-D9, D10, D12 and D13 answered, BAT-D11 open beside Arc steps compared, 15 cards open, and that arcs never appear on the board. |
| AD-02 | should | fixed | Arcs launch after slice 4, so reviewer verdicts and the "Tell plan-1" notice exist at launch and need no tag. |
| AD-03 | should | fixed | Drawn as one rule: making an approved plan's tickets is planner work, which runs wherever the arc sits, counts in Capacity and pauses with planner work; plan review on both sizes, Arcs, Change focus and the overview's Work outside Now row say so. |
| AD-04 | should | fixed | New arc on Wed 14 Oct says plan-1 and plan-2 are free; it names no arc that does not exist yet. |
| AD-05 | should | fixed | A smaller arc, PA-38 under PA-30, on Arcs (its lane and Every arc), Change focus, the overview, which says how the focus treats it, and its parent's page, a parent arc (`arc-parent.html`), which lists it under Smaller arcs. |
| AD-06 | should | fixed | The page is Needs me, 2c's home (R63), in its title, every back link, the notes and the overview; its notes say the app bar's count opens it, and the app bar stays the blend's. |
| AD-07 | should | fixed | Every card's Assumes chips and every row's Screens cell are recounted against what each page draws. |
| AD-08 | should | fixed | On Checking, PA-57 shows the moved arrow and "moved to PA-62", so nothing under the arc reads as open. |
| AD-09 | should | fixed | Checking checks every line of the brief against the outcome, Done when and Needs included, each with its test run. |
| AD-10 | nit | fixed | The slice tags are gone, so none sits in the wrong place. |
| AD-11 | nit | fixed | PA-3 is 5 of 5 done on Arcs and in the overview's sample data, which fits the free keys. |
| AD-12 | nit | fixed | Arcs is the current nav item on every arc page. |
| AD-13 | nit | fixed | Building's position no longer says "offered after PA-10"; New arc says a ticket made early is flagged; shaping says "You may place it when you approve the plan". |
| AD-14 | nit | fixed | Checking says Accept asks you to confirm and draws the confirmation (`?s=confirm`); shaping's card button reads "Open PA-D7"; the proposal's card says Change… opens the 10:25 draft. |
| AP-01 | should | fixed | As AD-01. |
| AP-02 | should | fixed | As AD-06. |
| AP-03 | should | fixed | One docked bar, `.arc-dock` in arcs.css, on plan review below 700 pixels, Checking and plan review on a phone: what you approve, then Send back… and the primary. |
| AP-04 | should | fixed | One arc header, `.arc-head` in arcs.css, on all four arc pages: the arc mark with its key, the hill, what waits on you, its place in the focus, the people and the last change; Edit brief carries its E key wherever it shows. |
| AP-05 | should | fixed | The phone stepper's rule lives in arcs.css for phones and phone frames, and the page copies are gone, so no line starts with a dash. |
| AP-06 | should | fixed | Every key in running text is the blend's `.key`, which never breaks; a key in a heading keeps the heading's type and stays whole; the audit finds no broken key at 1440, 390 or 360. |
| AP-07 | should | declined | The committed blend.css scopes the rule to `.dcard .why`, so neither page picks it up: both of the proposal's columns start at the same height, and Checking shows no stray hairline. |
| AP-08 | should | fixed | One brief block, `.brief-rows`, in New arc's fields, order and labels on shaping and building; plan review and Checking check the brief line by line in the same order (`.bcheck`). |
| AP-09 | should | fixed | Building and Checking use the ticket's activity timeline, as shaping does; nothing is clamped. |
| AP-10 | should | fixed | The page-wide overrides are gone; every page is the blend's 1240 pixels. |
| AP-11 | nit | fixed | Shaping's unsure list keeps its own point and one line that sends you to Waits on you for the other two. |
| AP-12 | nit | fixed | One form for the effort guess on plan review, building and Checking: an Effort row, "About N agent-hours" with its guess mark, and "A budget per arc" marked Later. |
| AP-13 | nit | fixed | Below 700 pixels page titles are 24/30 and an arc's title 22/28. |
| AP-14 | nit | fixed | The Idea field, All 12 versions, Change…, Before you save, the focus link and the design file's link are 44 pixels to tap on a phone. |
| AP-15 | nit | fixed | Send back… opens the same dialog as Approve, a sheet on a phone, on plan review and Checking (`?s=send-back`). |
| AP-16 | nit | fixed | Later rows show an unranked en dash on Arcs and Change focus; the arc's mark means only the arc. |
| AP-17 | nit | fixed | "From Now N" comes first in each draft row, and the draft's columns are narrower, so the Paused row's tags sit on one line. |
| AP-18 | nit | fixed | The proposal's raiser avatar is 28 pixels. |
| AP-19 | nit | fixed | The overview groups its cards by stage (3, 5 and 2), puts each file name on its own line, and reads "Deny…;". |
| AP-20 | nit | fixed | Each card in the overview gives its screen's day and time, and how many items wait on lead then. |
| AP-21 | nit | fixed | One diff, `.fdiff` in arcs.css, on both focus pages, compact in Before you save; the proposal's facts are a Details panel. |

**Counts:** 35 findings; 34 fixed, 1 declined. By severity: 1 blocker fixed; 18 shoulds, 17 fixed and 1 declined; 16 nits fixed.

## The follow-up pages: the critique's findings and what became of them

One critic read the three pages drawn after the owner's answers: Team with the arcs permission, a parent arc, and Arc steps compared (AC). Every finding is fixed at its cause.

| ID | Severity | Disposition | What changed |
|---|---|---|---|
| AC-01 | blocker | fixed | Arc steps compared ends with "What each costs", on the screen and to build. A: a Used by setting on each move and in every check of a move; the board, the editor's preview, the filters and the Move dialog leave out arc steps; one name per state. B: two workflows in the settings, both checked by `config.validate`; every check of a move and an agent's next moves pick the workflow by type; a proposed change shows both; 2d's tabs move under a Ticket workflow tab. Recommended says why B differs from the exploration's A: arcs come after slice 4, so neither is added to 2d, and arcs stay off the board under both, so A must also leave arc steps out of every list of states. B's header and note say 2d's sections move under Ticket workflow, three of them, with Authority beside both. The card that replaces BAT-D11 recommends B with the same reason. |
| AC-02 | blocker | fixed | A draws the arc's last step as Accepted beside the tickets' Done, in the table, its labels and its stepper. Row 2 reads "the same page under both, but for one step's name" and draws both steppers. A's costs include names no ticket state uses, and the note on reusing Backlog, Ready, Won't fix and Done sits beside that cost. |
| AC-03 | blocker | fixed | On Team the admin who gives the permission is said plainly and marked, in a mock-up note, as the design's assumption, not yet ruled; an admin holds edit level while an admin, so lead's row reads "as admin". The overview's BAT-D12 row says only what the owner answered; who gives it moves to "Drawn as the design reads it, for the owner to confirm". |
| AC-04 | should | fixed | Each level on Team says what it allows on the focus and on an arc. For a person, edit level covers the brief, Shape this, approving or sending back a plan, accepting or sending back an outcome, and dropping; propose only proposes a focus change; none still files ideas and works tickets. An agent at edit steers the focus only; at edit and approve it also approves plans and accepts outcomes (BAT-D41, BAT-D44). The level is called edit everywhere: Edit on Team, "arcs · edit", "at edit level". |
| AC-05 | should | fixed | PA-38 is at To shape: lead pressed Shape this at 10:34, after the pause, and the hold keeps it from every planner until PA-30 is back. Arcs, the parent's page and the overview's sample data agree; Change focus, at 10:25, still shows it as an idea. Plan approval does not count as Shape this, since that would have offered PA-38 to the free planners from Wed 14 Oct, while PA-30 was in Now. |
| AC-06 | should | fixed | The question is off the parent's page and its card in the overview. It is a card, "Pausing a parent", listed with the open cards (15 open, 19 in all) and drawn as its recommended option on Arcs, Change focus and a parent arc. |
| AC-07 | should | fixed | Three short answers under the title: workflow means rules, not a screen; an arc is kept as a ticket of type arc with a key from the same numbers, but the board never shows it; the board's columns are the ticket workflow's steps. Then the recommendation in one line, linked to why. |
| AC-08 | should | fixed | "Changing the arc steps (admins, rarely)" lists three steps under each option, the untick in step 2 under both; A's extra work is in its steps: Used by on each move, the preview, and the check before saving. A new row, "Moving an arc, day to day", the same under both, draws Shape this, Approve plan, Send back…, Accept outcome and Drop…: a person's buttons on the arc's pages, never a drag. |
| AC-09 | should | fixed | `.arc-of` is in `arcs.css`, in its header and a section of its own. "No arc" is gone. Lanes: arc is drawn from `board-states.html`'s lanes: a lane per arc, named with its step, and one for tickets with no arc. The overview's aside and its pieces name the three things the board gains under both options. |
| AC-10 | should | fixed | AD-01 and AD-05 above say what is true now. PA-30's rows on Arcs open `arc-parent.html`. |
| AC-11 | nit | fixed | PA-34 in Ready shows Paused, and PA-33 shows "Paused · finishing", on the board and in PA-30's lane. |
| AC-12 | nit | fixed | The note reads "The empty boxes around it pair a ticket state with an arc step; none can ever be ticked." The corner cell has no border. |
| AC-13 | nit | fixed | The arcs' block has a `--border-strong` edge in every theme and a stronger tint in dark; the legend's swatch has a `--border-strong` edge. |
| AC-14 | nit | fixed | The hold is said in the pause panel and on PA-38's row; the Focus panel's Smaller arcs row and the glance row in How it is going are gone; the plan's item reads To shape; the header has one Paused badge with "Was Now 1" beside it. |
| AC-15 | nit | fixed | None is an en dash with words for a screen reader, hidden on a phone as before; plan-2 sorts above plan-1; the hero's linked tags are underlined with an arrow; `i-dots` is copied from `arcs.html`; the comparison is the first group of screens. |

**Counts:** 15 findings, all fixed: 3 blockers, 7 shoulds and 5 nits.
