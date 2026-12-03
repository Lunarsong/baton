# Goals and arcs: steering agents above the ticket

**Summary.** Baton tracks small tasks well. It has no place yet for a big idea that agents should plan and design for your review, or for choosing which big pieces agents work on now. This exploration recommends one new kind of ticket, the **arc**, and one new lever, the **focus**. An agent shapes an arc into a design and a plan. You approve the plan once and accept the result once. The focus is a short ranked list that decides what every agent is offered next, with pause and divert as single edits. Most of it is built from pieces Baton already has or has planned.

- **Status:** written 2026-10-18 for the owner's question of that date, and revised to every answer the owner gave (R126, R132, R135). Every question is answered; section 9 lists the answers. This is an exploration, not the plan: the build plan is `docs/phase-2/arcs-plan.md`, and the pages are in `docs/design/arcs/`. Nothing was run, and every size is inferred.
- **Inputs:** three research angles (tools people use above tasks; how agent tools handle plans, gates and budgets; Baton's own brief, design and plans) and three candidate designs, scored in section 8. Mock-ups follow section 10's list.

## 1. In short

- **Is this Jira epics plus priority? Partly.** Baton already has epics: 2c's parent tickets. Three things are missing. First, a shaping step, where an agent explores, designs and plans before work starts, and you approve. Second, a container that must end and shows how it is going. Third, one lever above tickets that changes what every agent picks next, instead of twenty priority edits.
- **One new thing: the arc.** An arc is a ticket of type `arc`. It holds a high-level idea with needs, no-gos and a "done when". An agent shapes it: design, plan, and questions to you as decision cards. You approve the plan, the agent turns it into child tickets, and you accept the outcome at the end. That is two approvals per arc. Everything else is cards you already answer on your phone.
- **One new lever: the focus.** Each workspace has a short ranked list of arcs: Now, Next, Paused and Later. Agents are offered Now work only, in rank order. Pausing arc C or moving agents to arc B is one edit. A release is a focus with a name and a date.
- **Budgets, said plainly.** Baton cannot see tokens. What it can enforce is how many agents work at once, in total and per arc, and that is how you stay inside a usage limit. A per-arc budget in agent-hours, with an "extend or stop" card, can come later. Token figures would only ever be "reported by the agent", never enforced.
- **Mostly reuse.** Summaries, items with done_when, waits, decisions, Needs me, claims, notices and config proposals do most of the work. The new parts are the arc workflow on a tab of its own, a children rollup, the focus section, an arc scope on claim limits, the arcs permission, and the arc pages.
- **When.** Arcs are built after slice 4, so images and attachments exist when they arrive (BAT-D13), and before slice 5. The plan builds them after slice 3 too, so claims, refusals, notices and limits exist from the first day. A budget in agent-hours comes later. Section 9 lists the owner's answers.

## 2. The words

One glossary, used the same way in the UI, the API and the docs.

| Word | What it means | Built from |
|---|---|---|
| **Arc** | One high-level piece of work with an end: "gift cards at checkout". It holds the idea, the plan and the work, and it finishes as done or dropped | A ticket of type `arc`; its children are ordinary tickets (2c's parents) |
| **Line of work** | A long-lived area, such as checkout or onboarding. It is **not** an arc, because an arc must end. Use a label | Labels and label lanes (built) |
| **Brief** | What you write: the idea and why, needs, nice-to-haves (marked ~), ideas to explore, no-gos, a rough size, and done when | The summary's goal line and notes; a template (slice 4) can give it fixed sections |
| **Design** | The agent's answer to the brief: approach, options, risks, open points | A short Approach in the notes; a longer design as a design document in Baton, with comments on each section (BAT-D15), once the design-docs step is built |
| **Plan** | Milestones, each an item with done_when, each naming the ticket it will become | 2c's items with done_when (R83g) |
| **Shaping** | The agent explores, designs and plans, and asks you about real choices | The arc is claimed; questions and decision cards |
| **Plan review**, **Checking** | The two approvals: the plan before work, the outcome at the end | Each opens an approval wait owed by the arcs permission's approvers: people at edit find it in Needs me under *Approve*, and agents at edit and approve in their digest |
| **Uphill**, **downhill** | Uphill: something is still being worked out (an open question, a pending decision, a wait on a person). Downhill: only building is left | Worked out on read from 2c's data; nobody sets it |
| **Quiet** | Nothing substantive has changed in the arc or its children for 24 hours | Design 7's staleness rule, read at arc level |
| **Focus** | The workspace's ranked list of arcs | A versioned document beside the workspace config, changed at the arcs permission's edit level and proposed at propose only (BAT-D12) |
| **Now, Next, Paused, Later** | Now: agents work here, in rank order. Next: approved, waits its turn. Paused: held. Later: everything else, ideas included | Positions in the focus |
| **Loose work** | Tickets with no arc, such as bugs and chores. One row in the focus, last in Now by default | Their own priority, as today |
| **Release** | A focus with a name and a date. The arcs in Now are what is in the release, and loose work is kept apart (BAT-D25) | The focus section; no new object |
| **Capacity** | How many agent claims may run at once in the workspace | Slice 3's workspace limit |
| **At least**, **at most** | At least: how many agents an arc in Now gets before rank decides the rest, 1 unless changed (BAT-D20). It is set on each arc only, 1 when the arc enters Now, with no workspace-wide value (BAT-D38). At most, the cap: an optional ceiling on one arc's agents. A pause is a place in the focus, not a cap of 0 | Slice 3's limits, with an arc scope |
| **Hold** | Hold is what a pause does (BAT-D21), and the only pause (BAT-D39): holders finish their step, then hand off. To stop an agent sooner, a person uses slice 3's *Take over* or *Break claim* on the ticket | Slice 3's notices, hand-off and park |
| **Appetite** (later) | How much agent effort an arc is worth, set before design, in agent-hours | Worked out from claims Baton already records |

The summary keeps its field named `goal`. An arc's goal is simply its goal line, which is one reason the type is called arc and not goal. Arcs may contain arcs, because parents already nest. Focus reads the nearest arc it names above a ticket, and a pause on any arc above holds it, unless the focus records it as an exception kept running (BAT-D24).

## 3. From idea to done

An arc walks eight states. They live in the arc workflow, a workflow of their own edited on its own tab (BAT-D18), so no task can use them and no arc appears on the board. Three reuse Basic's states, and five are new.

| State | Category | How it is entered | What happens there |
|---|---|---|---|
| **Idea** | backlog (Basic's `backlog`) | Created, by you or an agent | Quiet. Ideas an agent files never reach Needs me. An idea untouched for 30 days folds away, and is not deleted |
| **To shape** | ready (Basic's `ready`, needs the goal line) | You press *Shape this* (human-only) | Offered to the planner role, like loose work |
| **Shaping** | active (new) | A planner agent claims it, or you send a building arc back to shaping, with a reason | Design, plan, questions, decision cards |
| **Plan review** | review, awaits an approver (new) | The planner submits | **Approval 1.** In Needs me under *Approve*, and in the digest of an agent at edit and approve |
| **Building** | active (new) | You approve, or an agent at edit and approve (BAT-D44); or you reopen a done arc, with a reason | Children are created and worked. The arc waits on them, parked |
| **Checking** | review, awaits an approver (new) | The planner, once no child is open | **Approval 2.** Another agent has reviewed the result against the plan |
| **Done** | done (new: no merged revision needed) | You accept, or an agent at edit and approve (BAT-D44) | Leftovers are settled; follow-ups filed |
| **Dropped** | closed (Basic's `wont-fix`) | You drop it, with a reason, from any state | Open children are listed for you to settle |

**The steps.**

1. **Idea.** You write a brief: two minutes, on a phone if need be. Agents may file ideas too, but only you move one forward.
2. **Shape this.** One move, by a person. The arc enters the planner role's ready list.
3. **Shaping.** A planner agent claims the arc. It writes the Approach into the notes, or, once the design-docs step is built, a longer design into a design document in Baton (BAT-D15). It writes the plan as items, each with done_when and the ticket it will become. Real choices become product-direction decision cards, raised `about` the arc (R105), so the answer lands on it. Smaller questions are addressed to you and land in Needs me under *Answer*. A second agent reviews the plan with `review.submit` before you see it, and a NOT-READY verdict sends it back to the planner.
4. **Plan review.** The planner moves the arc here and releases its claim. You get one *Approve* row. It opens the full detail (R64) and never batches (R120). The screen says what approving does: "creates 7 tickets in 2 milestones". You either approve or send it back with words, which are kept verbatim and reach the planner. If you hold the arcs permission at edit level, the same screen offers "and put it in Now" or "in Next".
5. **Building.** The planner creates one child per plan item, under the arc, and ticks each item with the child's key. Each child gets a `blocks` wait on the arc: one call per child, after the create. Then the planner hands off and parks the arc. Agents find the children in their ready lists, ranked by the focus. Work found along the way may become new children. They are allowed, and are shown as "added after the plan". Scope growth is visible but never blocked. If the approved plan proves wrong, you send it back: *Send back to shaping* moves the arc to Shaping, with a reason. The open tickets made from the plan stay, but its ready tickets leave agents' lists, as a pause holds them, until a plan is approved again; agents mid-step finish their step and hand off.
6. **Checking.** When the last child closes, its wait closes in the same command, and the arc heads the planner's ready list again (A4's parking). The planner checks each item's done_when against evidence. It writes an Outcome into the notes and settles leftover items: done, dropped with a reason, or moved to a follow-up. A different agent reviews the result against the approved plan (`review_by_other`). The arc then moves to Checking.
7. **Done.** You accept the outcome from one *Approve* row, or send it back with a reason. An outcome accepted too soon, by you or by an agent, is reopened: *Reopen* moves the arc back to Building, with a reason. Its tickets stay as they are, and it goes to the top of Next, where a person moves it into Now.
8. **Follow-ups.** Larger leftovers become a new Idea arc linked `relates-to` the finished one, so the history reads both ways. Smaller ones become loose tickets.

**How many gates.** *Shape this* is a cheap move. The two approvals are the plan and the outcome. Design talk uses the decision cards you already answer. **If it fits in one ticket, it is a ticket, not an arc.** There are no sizes to choose and no third review.

**With slice 3's claims.** Arcs are built after slice 3, so an arc moves with claims. A planner claims the arc to shape it and parks it at plan review. A Building arc holds its waits on its children. When the last child closes, the arc returns to the planners' ready list, and a planner claims it to check it.

**Limits to know.**

- A ticket holds at most 20 open waits (`too_many_waits`). So an arc tracks at most 20 open children at once. A bigger arc splits into smaller arcs under it, which is the fix the API already suggests. That is also a useful brake on arcs turning into buckets.
- The notes hold 2,000 characters. The brief, a short Approach and the Outcome fit. A long design does not, which is why it lives in a design document in Baton, with comments on each section (BAT-D15).
- Waits go stale after 72 hours (design 7). An arc's waits on long children would raise false alarms, so a wait on a child that is still moving should not count as stale. This needs a ruling.
- Agents can create children before you approve, because `ticket.create` is not a floor operation. The rule is a convention: children made before approval are flagged. A guard is an option (question 10).
- `review_by_other` today means "held no claim since the ticket last entered in-progress". Arcs never enter in-progress, so the guard must read the active category, not the state name.
- A child that was never given its wait would let the arc reach Checking early. A small new guard, *no open children*, on the move into Checking closes that gap.

## 4. Focus: choosing what agents work on

**What it is.** The workspace's `focus`, a versioned document beside its config (the plan's ruling 4). It holds Now (ranked arcs, plus the loose-work row), Next, Paused (held), at least N agents per arc in Now and an optional cap, an optional name and date (a release), and how many arcs may be in Now at once (default 3). Anything not listed counts as Later. With no focus set, everything is loose work in Now, so agents see today's order. Config is versioned, and only people change it. The focus is the arcs permission's (BAT-D12): someone at edit level, person or agent, changes it, and someone at propose only, person or agent, proposes a diff through 2d's `config.change` proposal, which someone at edit level approves.

**What it does, all computed on read.**

1. **Order.** `ready_for_me` (A7) keeps its three groups: parked work whose waits have closed, then unheld work, then ready work. Inside each group the order becomes focus rank, then priority, then age. An urgent ticket always comes first, unless it sits under a paused arc.
2. **Only Now is offered.** Tickets under Next, Later or Paused arcs leave every agent's ready list. You still see them on the board and the arc pages. An agent that finds nothing should end its session, which is the cheapest outcome when tokens are short.
3. **Refusals (slice 3).** An agent's `claim.take` under a paused or full arc is refused in the existing `wip_limit_reached` shape. The scope is the arc, and the reason is `paused` or `full`. The refusal names who can change the focus and gives a `fix_call` to the agent's next ready ticket. A person's claims are shown but not counted (slice 3, ruling 3), so a person can still pick up paused work by hand.
4. **Notices (slice 3).** Agents holding paused work hear it on their next call: "PA-30 paused: finish this step, then hand off." Nothing is ever cut off mid-write, and Baton never breaks a claim by itself. `claim.break` stays a person's action.
5. **Quiet flags.** Stale, unheld and stranded flags skip tickets under a paused arc. The card shows "paused with PA-30" instead, so pausing 20 tickets raises no alarms. This mirrors the rule for parked tickets.
6. **Resume.** Taking an arc out of Paused puts its handed-off tickets back in the unheld group, longest first. Resuming comes ahead of starting new work, by A7's existing rule.
7. **Sharing agents in Now (BAT-D20).** Each arc in Now gets at least N agents, 1 unless you change it, and rank decides the rest. An arc whose minimum waits for a free agent says so. An optional cap limits an arc from above.
8. **Pausing a parent arc (BAT-D24).** A pause holds the smaller arcs inside it. The pause dialog lists them, each ticked by default. Unticking one keeps it running, and the focus records that exception.
9. **Board columns (BAT-D22).** Paused tickets leave the column's count, and the column head says "n paused", so a pause never jams a column's limit.

**Enforced from the first day.** Arcs are built after slice 3, so pauses, minimums and caps are enforced at `claim.take`, and holders get notices, from the arcs step on.

**A release (BAT-D25, BAT-D26).** A release is the arcs in Now, with loose work kept apart. Each arc in it gets one line of facts against the date, in words, with no forecast.

**The release example, worked through.** There are 20 open tickets: arc A (PA-10) has 8, B (PA-20) has 7 and C (PA-30) has 5. Capacity is 4 agents. Release 1.4 needs A and B by Friday 30 October.

1. You open **Arcs** and press *Change focus…*. You name the focus "Release 1.4", due 30 October. You drag A to Now #1 and B to Now #2, cap B at 2 agents, and move C to Paused with Hold. Loose work stays last in Now.
2. Before you save, the review panel says what will happen, in words: "2 agents on C finish their current step, then hand off. C's 3 ready tickets leave agents' lists. Agents get A's 6 ready tickets first, then B's, with at most 2 agents on B." Save records one config version.
   - Or the coordinator agent sees the release in the notes and proposes the same change. You get one *Approve* row with the diff on your phone.
3. On their next call, the two agents on C get the notice, finish their step, hand off and release. Their next ready list starts with A's work. Any agent that tries a C ticket is refused, with a pointer to the top A ticket.
4. On Wednesday, B shows **uphill**: one question waits on you. You answer it on your phone. To move effort, you raise B's cap to 3 and lower A's to 1. That is one edit. One A holder hears "after PA-12, take B work". Nothing is broken.
5. Mid-week your usage is running low. You lower Capacity from 4 to 2 on the same page. Baton does not pick who stops. As claims end, only the top-ranked work is handed out, until no more than 2 agents are working. If you need an agent stopped sooner, *Take over* or *Break claim* on its ticket frees it (slice 3).
6. After the release you move C back to Now. Its handed-off tickets come back first in line.

Without the focus, the same result takes about 20 priority edits and claims broken by hand.

**Budgets and usage limits.**

- **Enforced now (BAT-D27):** agents at once, per workspace (Capacity) and per arc (at least and at most), at `claim.take` under the lock, like slice 3's other limits.
- **Later (BAT-D27):** a budget in agent-hours per arc, worked out from claim spans Baton already records. It counts agents only, never people, and nobody enters it by hand.
- **Appetite and the breaker (later):** an arc may carry an appetite in agent-hours. At two-thirds, you get a *Check* row. At the cap, new agent claims under the arc are refused, current holders carry on to a hand-off, and you get a card: *Extend by N hours*, *Cut scope* or *Stop*. *Stop* holds the arc and is the default. Only a person answers it, because agents approve their own extensions almost every time.
- **Not possible:** a token cap. Baton has no usage telemetry. A token figure could only be reported by the agent, labelled "reported", and never used to refuse work. None is shown at first (BAT-D28).

**Keeping it calm.** At most 3 arcs in Now by default ("stop starting, start finishing"). Every focus change shows its cost in hand-offs before you save. Hold, the gentle pause, is the default.

## 5. What agents see and do

**Every agent: nothing new to learn.** An agent that takes the top of its ready list already does the right thing. The rules live in the server, not in the agent's memory.

- **Ready list.** `ticket.list?ready_for=me` comes in focus order. The digest's ready rows are the same list. The digest cuts the ready list first when it is full, so correctness never depends on reading the digest.
- **One focus line** on the digest's cut side, at most 200 bytes: "Release 1.4: A, B now; C paused". It adds nothing to the never-cut set.
- **An arc block** on a child ticket's snapshot, on the cut side, about 300 bytes: the arc's key and goal line, its no-gos, this ticket's done_when, and its focus position. R61's never-cut figure is untouched. If the block is cut, the agent reads the arc's own snapshot.
- **Refusals that teach:** `paused` or `full`, with who can change it and a ready-made `fix_call`.
- **Notices:** paused, cap lowered, and plan sent back (with your words verbatim).

**A planner agent** claims an arc in To shape. It writes the Approach, the plan items with done_when, and, once the design-docs step is built, the arc's design document in Baton (BAT-D15). It raises decision cards for real choices and asks you questions. It gets another agent's review, then submits for plan review. After approval, it creates the children, adds their waits and parks the arc. When the arc comes back, it checks the evidence, writes the Outcome, settles leftovers and moves to Checking. It never sets its own appetite, and any child it creates before approval is flagged (BAT-D16).

**An implementer** works as today: claim from the ready list, work, hand off. It may add a child to the arc when it finds new work, and the arc shows it as added after the plan.

**A coordinator** reads the arcs list (`ticket.list` with `type=arc`) At propose only, it proposes a focus change as a `config.change` proposal with a diff; at edit level, it changes the focus itself (BAT-D12).

**What no agent may do:** press *Shape this*, send back a plan or an outcome, send an approved plan back to shaping, reopen an accepted outcome, drop an arc, extend an appetite, or set priority. These stay a person's moves, on the web. **The focus is the arcs permission's (BAT-D12).** An agent at propose only proposes a focus change as a diff, which someone at edit level approves, changes or denies. An agent at edit level changes the focus itself: rank, pauses, the limits per arc and Capacity, each change a focus version that names it; it steers the focus only. **An agent at edit and approve,** an agent's fourth level, also approves plans and accepts outcomes (BAT-D41, BAT-D44). Each such approval is recorded with the agent and its session and shown on the arc's page, and a person can still send the plan or the outcome back: *Send back to shaping* for a plan already building, *Reopen* for an outcome already accepted.

## 6. What you see and do

**Your part.** Write a brief. Press *Shape this*. Answer questions and decision cards on your phone, as today. Approve or send back a plan. Set the focus, if you hold the arcs permission at edit level. Accept the outcome. You never have to manage single tickets unless you want to.

**Needs me gains rows, not sections**, and every row is at arc level:

- *Approve:* a plan to review, an outcome to accept, an agent's focus proposal.
- *Decide:* design choices, and later *extend or stop*.
- *Answer:* the planner's questions.
- *Check:* an arc quiet for 24 hours, work added after the plan, and later two-thirds of appetite.
- *FYI:* an arc done.

Noise from child tickets stays on the arc page.

**How an arc reads at a glance**, in words, never as a percentage: its state ("Building"), uphill or downhill, counts ("5 done · 3 doing · 2 ready"), "1 waits on you", and "quiet 2 days" if so. Colour only for "waits on you" and "quiet". There are no burndown charts, bars of percent done, or sprint bars, because task lists grow as agents find work.

**The board stays a board.** Arc tickets never show as cards, and their states never show as columns. A card shows its arc's key. *Lanes: arc* groups cards by arc. A paused arc's cards carry "paused" in words and leave their column's count, and the column's head shows "n paused" (BAT-D22).

## 7. How it maps onto Baton's slices

**What the planned slices already give.**

| Piece | From |
|---|---|
| Ticket types, priority (human-only), labels and label lanes, the living summary, typed entries | Built (slices 1, 2a) |
| Decision cards with options, a recommendation, a default and verbatim "change" answers; product-direction kind (owner, human-only) | Built (2b) |
| `awaits_human` states and human-only moves | Built (2a, 2b); approval waits and Needs me from 2c. The arcs step adds an approval wait owed by the arcs permission's approvers |
| Parents and children, `blocks` waits, items with done_when, owed lists, Needs me, `about` on decisions, external links | 2c |
| `ready_for_me`, the snapshot, the digest, hand-off, `item.settle`, the workflow editor, `config.change` proposals with a diff | 2d |
| Claims, park, notices, limits per workspace, role and agent, `review.submit`, saved views | Slice 3 |
| The design-brief template, whose checklist seeds items | Slice 4 |
| The daily rollup, built from summaries | Slice 5 |

**What is new**, built in the arcs step (`docs/phase-2/arcs-plan.md`) unless the row says otherwise, on what the slices give:

| New piece | Builds on | Size |
|---|---|---|
| Children rollup on the arc's view and snapshot: counts by state, blocked children and who owes them, added after the plan, uphill or downhill, quiet | 2c's parents and waits | Small |
| The arc workflow, on a tab of its own in the workflow editor, never on the board (BAT-D18) | 2d's editor | Medium |
| *No open children* guard on the move into Checking | 2d's guards | Small |
| The `focus` document, its validation, and focus order in `ready_for_me` and the digest | 2d's versioned config and ready list | Small to medium |
| "Children moved since the summary" as a reason in R106's `behind` registry | 2d | Small |
| The arc type and its states; the Arcs page, the arc page, plan review, Change focus with the pause dialog, Needs me rows | The arcs step | Medium |
| Arc scope in claim limits (paused, at least and at most per arc); pause notices; quiet flags for paused work; *Lanes: arc*; paused cards out of the column's count | Slice 3's claims and limits | Small to medium |
| The arcs permission, apart from access (BAT-D12), as a column of Team's permissions grid | BAT-38's Team grid | Small |
| Brief template with fixed sections | Slice 4 | Small |
| A budget in agent-hours per arc (BAT-D27) | Later | Medium |
| One rollup line per arc | Slice 5 | Small |

**Its place in the roadmap.** The owner chose to build arcs after slice 4, so images and attachments exist, and before slice 5 (BAT-D13). The plan puts them after slice 3 as well, because pauses, minimums, agents per arc and planner work rest on claims. Shaping, plan review and ranking also need 2c's items, parents and waits, and 2d's ready list, editor and config proposals. So:

1. **One arcs step, after slices 3 and 4.** It adds the arc type and its workflow, the focus, the pages and plan review, enforcement through slice 3's claims, and the arcs permission.
2. **Design documents are a step of their own** (BAT-D15), the design-docs step, built right after arcs (BAT-D37). Until it is built, an arc's page leaves its Design row out.
3. **Later, a budget** in agent-hours per arc (BAT-D27).

## 8. Alternatives and why not

Three designs were drafted and scored, 1 to 5 on each line. These scores are a judgement, not a measurement. The recommendation takes the first design's skeleton, the third's steering, and the second's brief, flags and gates.

| | Minimal: goals as tickets, focus as order | Goals and arcs: two levels, shaped goals | Focus and appetite: steering by arc | **Recommended mix** |
|---|---|---|---|---|
| Goals that agents plan and design, you approve, followed to the end | 4 | 5 | 3 | 4 |
| Arc-level focus, pause and budgets | 3 | 5 | 5 | 4 |
| Simplicity | 5 | 2 | 3 | 4 |
| Fit with Baton's model and slices | 5 | 3 | 4 | 5 |
| Agent ergonomics | 4 | 4 | 5 | 5 |
| Calm for you | 4 | 3 | 4 | 4 |
| **Total of 30** | **25** | **22** | **24** | **26** |

**Left out, and why.**

- **Priority and labels alone (plain epics).** Steering 20 tickets takes 20 edits. There is no shaping step, and a container with no end rots into a bucket.
- **Two levels (a goal inside a long-lived arc).** This is more words and more screens. One level that may nest, plus labels for long-lived lines, covers the same ground. Revisit if you find you need it.
- **One command that creates the plan's children on approval.** It is cleaner, but it is a new mechanism. Start with the convention, and add the command if agents skip steps.
- **A health word the agent writes (on track, at risk).** Agents report "on track" too readily. Facts computed on read (uphill, quiet, waits on you, added after the plan) are harder to fake.
- **A token cap, or a weekly token envelope.** Baton cannot see tokens. Capacity and caps meet a usage limit with what Baton can enforce.
- **A "Now only" switch.** It is not needed, because only Now is offered by default (question 5).
- **Pausing by adding a wait to every child.** That is one row per child, it hits the 20-wait limit, and it binds only moves that check waits. Computing the pause on read is cheaper and honest.
- **A release as its own object, or a milestone field on every ticket.** A named focus is enough.
- **An arc as a label.** Enforcement would depend on tagging every child, and an untagged child slips through. A parent is walked reliably.
- **Sprints, cycles, story points, velocity, burndown, Gantt scheduling, goal trees.** These are the brief's non-goals, and they are what teams complain about most.

## 9. The owner's answers

Every question is answered, and nothing is left open. Each line names the card, the answer and the ruling that records it. `docs/design/arcs/revision-r135.md` names the commit that draws each of R187's answers.

1. **Names (BAT-D9, R126).** A: the type is an **Arc**, and the page is **Arcs**.
2. **Levels (BAT-D10, R126).** A: one level. An arc may hold smaller arcs, and long-lived areas stay labels.
3. **Arc steps (BAT-D18, R132, replacing BAT-D11).** B: arcs have a workflow of their own, edited on its own tab. Arcs never appear on the board.
4. **Who sets the focus (BAT-D12, R126).** The owner's own option: an **arcs permission**, apart from workspace access, that can be given to some people and not others. Agents hold it at a level of their own: propose only, or edit.
5. **When to build (BAT-D13, R126).** The owner's own option: after slice 4, so images and attachments exist when arcs arrive, and before slice 5.
6. **Who files ideas (BAT-D14, R132).** A: anyone, agents included. Agents' ideas wait in a quiet list.
7. **Where long designs live (BAT-D15, R132).** B: design documents live in Baton, with comments on each section. They are a step of their own, the design-docs step.
8. **Tickets before plan approval (BAT-D16, R132).** A: allowed, but flagged.
9. **Accepting the outcome (BAT-D17, R132).** A: the owner accepts, after another agent's review against the approved plan.
10. **Work outside Now (BAT-D19, R135).** A: agents are offered nothing outside Now except shaping, which counts against Capacity and can be paused. Making an approved plan's tickets is planner work too (BAT-D36).
11. **Sharing agents between arcs in Now (BAT-D20, R135).** B: each arc in Now gets at least N agents, 1 unless the owner changes it, and rank decides the rest.
12. **What a pause does (BAT-D21, R135).** A: Hold. Agents finish their step, then hand off.
13. **Paused tickets and column limits (BAT-D22, R135).** A: paused tickets leave the column's count, and the header shows "n paused".
14. **Across workspaces (BAT-D23, R135).** A: a read-only view now, with a shared limit considered later.
15. **Pausing a parent arc (BAT-D24, R135).** A: a pause holds the smaller arcs inside it. The pause dialog lists them, each ticked by default; unticking one keeps it running, and the focus records that exception.
16. **What a release holds (BAT-D25, R135).** A: the arcs in Now, with loose work kept apart.
17. **The release date (BAT-D26, R135).** A: one line of facts per arc against the date, in words, with no forecast.
18. **The budget (BAT-D27, R135).** A: a limit on agents at once now, and later a budget in agent-hours per arc.
19. **Token figures (BAT-D28, R135).** A: none at first; later an optional figure agents report, never enforced.
20. **A smaller arc kept running (BAT-D35, R187).** A: it sits where its parent was in Now, until the parent is back.
21. **An approved plan's tickets outside Now (BAT-D36, R187).** A: making them is planner work wherever the arc sits. It counts against Capacity and pauses with planner work, like shaping.
22. **Design documents (BAT-D37, R187).** A: they are built right after arcs.
23. **At least (BAT-D38, R187).** A: it is set on each arc only, 1 when the arc enters Now. There is no workspace-wide value.
24. **A pause (BAT-D39, R187).** A: Hold only. Slice 3's *Take over* and *Break claim* cover an emergency.
25. **Who gives the arcs permission (BAT-D40, R187).** A: a workspace admin gives and removes it, and holds it at edit.
26. **What the arcs permission allows (BAT-D41 and BAT-D44, R187).** A: for a person, None, Propose only and Edit; Edit covers the focus and the arc's own steps. For an agent, a fourth level, **Edit and approve**: an agent at Edit steers the focus only, and an agent at Edit and approve also approves plans and accepts outcomes. Every agent approval is recorded with the agent and its session and shown on the arc's page, and a person can still send it back: the arc workflow's *Send back to shaping* takes an approved plan from Building to Shaping, and *Reopen* an accepted outcome from Done to Building, each a person's move with a reason. The level is chosen in the arcs cell on Team's grid.

## 10. Screens for the mock-ups

These extend the blend's spec. They follow its rules: quiet surfaces, colour only for meaning, and one primary action per view. Once built, they get the same side-by-side check as the blend's pages. One new app-bar item, **Arcs**, sits between Needs me and Board.

1. **New arc (the brief).** Web, and usable on a phone. Primary action: *Shape this*. It must make obvious which fields matter: the idea, needs, no-gos and done when. Nice-to-haves, ideas to explore and the rough size are optional. Pressing the button hands the arc to a planner agent, and *Save as idea* only parks it. No colour except the primary button.
2. **Arc page, while shaping.** The ticket page's layout: summary first, with the brief, then the Approach and a link to its design document in Baton. The side column holds open questions to you, decision cards and the reviewer's verdict. A quiet text stepper reads "Idea · Shaping · Plan review · Building · Checking · Done". Primary action: *Answer* while something waits on you, otherwise none. It must make obvious what the agent is unsure about, and what it needs from you to go on. Colour only on "waits on you".
3. **Plan review.** Web, with a phone version opened from Needs me. Primary action: *Approve plan*. *Send back…* opens a text box whose words are sent verbatim, and people at the arcs permission's edit level see "then put it in Now / Next". It must make obvious what approving creates ("7 tickets in 2 milestones"), each milestone's done_when, that the no-gos are respected, what the reviewing agent said, and that no ticket exists yet.
4. **Arc page, while building.** The children rollup replaces *At a glance*: counts by state, blocked children and who owes them, and "added after the plan". Plan items link to their child tickets. The side column shows focus position, cap and agents working, and later the appetite as text. Primary action: none while building, or *Accept outcome* in Checking. It must make obvious whether the arc is uphill or downhill, what is stuck and on whom, and where scope grew. Colour only for "waits on you" and "quiet".
5. **Arcs and focus.** The new page. Its header names the release and date, with a capacity line ("Agents 3 of 4 · 2 finishing on paused work"). Sections: Now (ranked, with the loose-work row), Next, Paused, and Later folded. Each row shows state, uphill or downhill, counts in words, and agents against the cap. Primary action: *Change focus…*. It opens a draft for dragging, at least and at most per arc, Hold with the pause dialog's list of smaller arcs, and capacity, then a review panel that states the effects in words before *Save*. An agent's proposal opens in the same review as a diff. It must make obvious what agents are working on and why, what is held, and the cost of a change before it is made. Colour only for paused, quiet and "waits on you".
6. **Needs me on a phone, at arc level.** The existing decision card, reused for a design choice raised by the planner, an agent's focus proposal ("pause C, raise B to 3 agents: Approve · Change… · Decline") and, later, *Extend / Cut scope / Stop*, with a recommendation and its default. It must make obvious that every arc decision comes to one place, one card at a time, and that child-ticket noise does not.

## Mock-ups

Each screen in section 10 is drawn as a static page in [docs/design/arcs/](../design/arcs/index.html), in the blend's look. Start at the index. The pages use the blend's tokens and components, plus `arcs.css` for the few new pieces: the stepper, uphill and downhill, the flags, and the arc's design document row. The sample data is one workspace, Project A, over about two weeks, so counts move between pages. Every page was rendered in light and dark, at 1280 and at 390 wide, with no sideways scroll.

| Screen | Page | What it shows |
|---|---|---|
| 1. New arc | [new-arc.html](../design/arcs/new-arc.html) | The brief. The four fields that matter come first, the optional ones sit apart, and *Shape this* is the one primary action |
| 2. Shaping | [arc-shaping.html](../design/arcs/arc-shaping.html) | What the planner is unsure about, its Approach and design document, the brief, and the 2 points that wait on you |
| 3. Plan review | [plan-review.html](../design/arcs/plan-review.html) | "Creates 7 tickets in 2 milestones", each done when, the plan against the no-gos, the reviewer's verdict, *Send back…* and Now or Next |
| | [plan-review-phone.html](../design/arcs/plan-review-phone.html) | The same review on a phone, opened from Needs me |
| 4. Building | [arc-building.html](../design/arcs/arc-building.html) | Plan items linked to tickets, "added after the plan", the rollup, what is stuck and on whom, and focus, cap and agents |
| | [arc-checking.html](../design/arcs/arc-checking.html) | Approval 2: each done when against evidence, leftovers settled, and *Accept outcome* |
| 5. Arcs and focus | [arcs.html](../design/arcs/arcs.html) | Release 1.4 and "Agents 4 of 4", then Now, Next, Paused with Hold, and Later folded |
| | [focus-change.html](../design/arcs/focus-change.html) | The draft: rank, caps, Hold, agents at once, and the effects in words before *Save* |
| | [focus-proposal.html](../design/arcs/focus-proposal.html) | The coordinator's proposal of the same change, with the diff and *Approve* |
| 6. Needs me | [needs-me-phone.html](../design/arcs/needs-me-phone.html) | Arc rows only, a design choice on the decision card, a focus proposal, and later the *Extend, Cut scope or Stop* card |
| | [focus-change.html?s=pause](../design/arcs/focus-change.html?s=pause) | The pause dialog: the smaller arcs a pause holds, each ticked by default; unticked, one keeps running as an exception the focus records (BAT-D24), where its parent was in Now until the parent is back (BAT-D35) |
| | [arc-parent.html](../design/arcs/arc-parent.html) | A parent arc paused with Hold, its smaller arc held with it |
| 7. Arc steps | [arc-steps-compare.html](../design/arcs/arc-steps-compare.html) | The arc workflow on its own tab (BAT-D18); the board with each card's arc, and "n paused" on its column heads (BAT-D22) |
| 8. Team | [team-arcs-permission.html](../design/arcs/team-arcs-permission.html) | What each level of the arcs permission allows (BAT-D12). The build places it as a column of Team's permissions grid |

## Critique

A fresh read on 2026-10-19 of this document and every mock-up page, in light and dark, at 1280 and 390 wide. The pages render cleanly, with no sideways scroll, and `calm.css` is an unchanged copy. Findings, most important first.

1. **The release example is a slice 3 story, and the pages do not say so.** "Agents 4 of 4", *Agents now*, "Finishing", Hold, caps, refusals and notices all need claims, which arrive in slice 3. Only the appetite carries a *Later* tag. So the first arcs step after 2d shows ranking and a soft pause, with no view of who works on what. Tag every slice 3 piece the way the appetite is tagged, and say in one note what *Arcs* shows after 2d.
2. **Strict rank starves the second release arc.** Agents take all of A's ready work before any of B's, and a cap is only a ceiling. On *Arcs*, B is needed for the release, uphill, and waits on you, yet has "0 of 2 agents". "Focus on A and B" usually means both at once. Let an arc in Now ask for "at least N agents", or share agents across Now, or say plainly that A and B side by side means capping A, as the Wednesday step does by hand. The building page shows two agents on B with A uncapped, and does not say whether A's ready list had emptied, which the rule would need.
3. **Defaults on human-only decisions.** The approved design gives product-direction `auto_default: false`: a request to a person escalates instead of defaulting. Yet the shaping page shows "Default in 2 days: on the receipt page" on PA-D7, a product-direction card, and the phone card says "If unanswered: On the receipt page, in 2 days". The appetite card is "human only" yet says "If unanswered: Stop, in 1 day". Remove the first default and check PA-D3's kind. Keep Stop only as a named exception in question 8, since it is the safe side.
4. **Shaping sits outside the focus and the agent count.** A new arc is "Later, until you rank it", yet a planner shapes it, and Needs me shows plan-2 shaping PA-47 in Later. Section 4 says Later work leaves every agent's list, and *Agents now* shows 4 of 4 with no planner. Design work reads a lot of code, so it costs tokens. Say that To shape arcs are offered whatever the focus, count planners in Capacity, show them in *Agents now*, and let a release pause shaping.
5. **Nothing owns the step right after you approve a plan.** The planner released its claim at plan review. Nothing names how the Building arc gets back to a planner to create the children; it is a convention. If no planner picks it up, "Approving creates 7 tickets" does not come true. Before slice 3 the doc gives the planner role a *Check* row, but 2c's *Check* is for humans. Name the hand-back (a ready-list entry, or the create command section 8 set aside), and word the headline "plan-1 will create 7 tickets".
6. **You cannot start a design discussion.** The owner asked to "discuss the design". The arc page drops calm's comment box, so you can only answer what the planner asks, or send the whole plan back at review. The design lives in a repository file, which is hard to read on a phone. Add a "Tell plan-1…" box whose words reach the planner as a notice, and show the design file's text on the arc page.
7. **The date is shown, but nothing reads against it.** The header says "due Fri 30 Oct · 12 days", and no row says whether A or B looks likely to make it. There is one focus, so 1.5 cannot be staged while 1.4 runs. "What is in Now is what is in the release" also puts every loose bug into 1.4. A words-only line would help, such as "B: uphill, 1 question open, 12 days left". Otherwise say plainly that scheduling is light by design.
8. **Token limits: honest, but thin for the ask.** Capacity is the only enforced lever. It saves tokens only if idle agents end their sessions, which is a "should", not a rule. Plan review shows the ticket count, and only the brief gives a rough size; there is no effort figure until the budget step. Say that lowering Capacity does not stop an agent that keeps polling, and show the planner's effort guess at plan review, labelled as a guess.
9. **Small things.** The stepper leaves out To shape and Dropped, which the state table has. The Uphill and Arc icons look alike in the arc header. On a phone, "How it is going" sits below the whole plan, and "Before you save" sits below the Save bar.

**What works.** Both needs get concrete answers. An arc with two approvals carries an idea to done, and the focus turns twenty priority edits into one. It reuses decision cards, items with done_when, waits, Needs me and config proposals rather than inventing new ones. Plan approval, acceptance and focus changes stay with a person. The pages are quiet, with colour only on waits, pauses and quiet.

**Verdict:** a concrete, well-reused answer to both needs, but the release story only holds after slice 3, rank alone runs A and B one after the other, and two pages break the human-only default rule.
