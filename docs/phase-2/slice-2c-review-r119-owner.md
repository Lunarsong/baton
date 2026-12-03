# Slice 2c plan, as amended for R119: review through the owner's need

**Summary.** The amended plan answers the owner's question. One count in the app bar covers decisions, ratifications, approvals, questions and blocked work, across every workspace. A ticket in a state that awaits a human gets an approval wait, and tickets already there get one when 2c is installed. The board marks what the viewer owes. This review walks the owner's day as a person and as the reviewer of agents' work, on a phone and a desktop, across three workspaces. It finds 16 gaps: 1 blocker, 11 should and 4 nits.
- **The blocker.** The one *Approve* source puts approval waits into `/decide`'s *Approve in a batch*. That approves up to 20 tickets from summary lines, which R64 forbids.
- **What waits on the owner but stays hidden, or is counted wrong.** Decisions the owner asked of someone else would be counted again (polish's R2-24). Two kinds of wait are owed by nobody. Rows from three workspaces are ordered by sequence numbers that only mean something within one workspace. A missing `awaits_human` could not be fixed until 2d.
- **Approving without seeing the work.** The approval dialog the plan relies on does not exist yet. The plan does not say what it shows the reviewer, which move it makes, or what the board's chip and drag-and-drop do.
- **Noise (R110).** The plan does not cite R110. One fact can show three marks on a card. External waits and items count once for every human, or once per item.
- **Agents.** Item owners and the party a wait is owed to are missing from `addressed_to=me`.

- **Status:** adversarial review of `slice-2c-plan.md` as amended on 2026-10-17 (commits 6ca76bf and 0d5c2e5). Findings N2C-01 to N2C-16.
- **Inputs:** the plan; [the 2c review](slice-2c-plan-review.md); [the tracking evaluation](agent-tracking-evaluation.md); [the rulings](coordinator-rulings-2026-10-13.md), R60 to R65 in the plan, R83, R84, R86, R93, R105, R109 and R113 to R119; [the rulings map](rulings-to-plans.md), section 4; [the rename plan](rename-step-plan.md)'s 2.0b; [the proposals plan](proposals-step-plan.md); and the code on `rename-step` at 0d5c2e5.
- **The polish batch's UI was read too.** It is at 8a072e7 on `phase-2-build`, which R115c merges into `rename-step` before 2c is built. So 2c's B2 builds on polish's app bar, Home, Decide, Team and board, not on `rename-step`'s. Every citation from that UI says "on `phase-2-build`". R110 is on that branch only.
- **Nothing was run.** Statements about code are read from source. Statements about behaviour are inferred, not run.

## 1. The owner's day, walked

| Moment | Where | What the plan gives | Gap |
|---|---|---|---|
| Signs in at a desk; three workspaces, eight tickets awaiting approval in the other session's workspace, two decisions in PA, and one human-only decision the owner asked another person to answer | `/`, Needs me | *Approve · 8*, *Decide · 2*, one count in the bar | The count reads 11, not 10: N2C-03. The eight rows are ordered by the wrong key: N2C-08 |
| Opens the first approval | `/t/KEY?move=approved` | "The human-only move dialog", with goal and status | No such confirm step exists. It does not show the work under review. Which edge it moves on is unstated: N2C-04, N2C-06 |
| Clears the rest from `/decide` | *Approve* tab | The same source as Needs me | *Approve in a batch* takes approval waits: N2C-01 |
| Looks at that workspace's board | Board | *For you · Approve*, "8 for you", badges per wait kind | What the chip does, and the drag into *approved*: N2C-05. Three marks for one fact: N2C-09 |
| On the phone at lunch | App bar at 390 pixels | The count in the bar, never in the menu | Held |
| An agent waits on CI; another asks a question with no addressee; a third waits on an unassigned ticket | Needs me | CI counts for every human. The other two reach no one | N2C-10, N2C-07 |
| A background tab | The tab's title | "(9) Needs me · Baton" | Set in eight places today: N2C-14 |
| Upgrade day | The rehearsal | Backfill counts per workspace; a state without `awaits_human` is "the owner's to fix in the config" | 2c itself refuses that fix: N2C-02 |
| An agent waits for what it is owed | `baton wait --addressed-to-me` | Assigned tickets, addressed questions and decisions, waits it owes | Items it owns, and waits owed to it, are not in its audience: N2C-12. Its first run: N2C-13 |

## 2. Blocker

### N2C-01 · blocker · Approval waits reach `/decide`'s *Approve in a batch*

**Evidence.**
- Plan section 0, line 42: "One query serves Needs me's *Approve*, `/decide`'s *Approve* tab and Team's *Waiting for you*". Line 32 puts approval waits in that source.
- `web/src/pages/decide/ApproveTab.tsx:75-76`: *Approve in a batch* stacks `queue.items.slice(0, 20)` and sends them under one Send. Polish keeps it, as the head action (`web/src/pages/Decide.tsx:260-263` on `phase-2-build`).
- R64: approving from Needs me "is never a one-tap approval from a summary line". The 2c review's P-19 asked the plan to record R64 as narrowing C5's "Approve and Ratify cards batch the same way". The amended plan records only "batch mode stays on `/decide` (R63)", and only for decisions (line 30).
- Plan line 397 lists "approving from Needs me opens the detail first" among the owner decisions that stand.

**Why it matters.** Built as written, the owner's eight tickets join the batch, and eight approvals go out under one Send. No ticket's work, fields or waits are seen. That is the one-tap approval R64 forbids, reached through the tab the plan feeds. A ticket move has no card for a batch to stack, so a builder would have to invent one.

**Fix.**
- Approval-wait rows never enter batch mode. *Approve in a batch* takes only enrolment requests and proposals, and its label counts only those. Those two can stay in a batch because each one's card is its whole detail (R53), while a ticket's detail is its page.
- An approval-wait row on the *Approve* tab opens the same review step as Needs me's row (N2C-04).
- Section 0's table says so. Section 12 records R64 as narrowing C5's Approve batching for approval waits.
- Team's *Waiting for you* reads only the request rows of that source (enrolment requests now; the proposals step's requests later). Ticket approvals are not Team's business, and listing them there is noise under R110.
- Test: `47-needs-me` asserts the batch toggle never lists an approval wait · `ui_no_batch_approval`.

## 3. Should

### N2C-02 · should · "The owner's to fix in the config" is a fix 2c refuses

**Evidence.**
- Plan line 58: "A workspace whose approval state lacks `awaits_human` gets no wait; the rehearsal says so, and that is the owner's to fix in the config, not 2c's to guess."
- Plan line 97 and line 65: changing `awaits_human` on an occupied state "is refused until 2d (R31)". Section 7 adds `TestAwaitsHumanEditRefused` (line 260).
- The code does not refuse turning it **on**. `statesInUse` (`internal/workspace/config.go:199-220`) refuses only states the new config drops. `workflow.FloorChanges` (`internal/workflow/floor.go:91-97`) refuses only turning `awaits_human` **off**. So the refusal comes from the plan, not the code.
- The 2c review's P-05 and the rename world (line 276) both plan for "an owner-shaped config". The Basic seed and the four world fixtures give their approval state the flag. Only synthetic size-test configs have review states without it (`internal/ticket/size_test.go:96`). Whether the owner's live configs have one is unknown until the rehearsal, which runs after the build (section 13, step 8).

**Why it matters.** If any of the owner's occupied approval states lacks the flag, that workspace's tickets stay invisible after 2c. That is R119's own case. The only remedy would then wait for 2d, four steps later in R119's order. The plan names the case and gives a remedy that 2c itself refuses.

**Fix.**
- 2c allows turning `awaits_human` **on** for an occupied state. The same `config.change` command adds an approval wait for each ticket in it, recorded as `wait.added` by the admin. This raises the floor, so it stays a web-session change.
- Turning it **off** on an occupied state stays refused until 2d. `TestAwaitsHumanEditRefused` covers off only. A new `TestAwaitsHumanOnAddsWaits` · `awaits_human_on_waits` covers on.
- At 2c's contract, the coordinator reads the owner's workspace configs read-only. They report each state that holds tickets and whether it awaits a human, so the gap is known before the build, not on upgrade day.

### N2C-03 · should · The one count counts again what polish stopped counting (R2-24)

**Evidence.**
- Plan line 99: *decide* is "2b's `waitingFor`", and the count sums it on the server (line 42, `needs.get?fields=counts`).
- `internal/decision/queue.go:92-95`: a human's queue holds every open decision that is human-only, addressed to `any_human`, or one no agent could answer, whoever it is addressed to. A human-only decision the owner raised to another person is "answer" for the owner too, whenever the owner's authority covers its kind (`internal/decision/authority.go:118`).
- Polish took those out on the client: `askedOfOther` and `waitingOnViewer` (`web/src/lib/decisions.ts:586-604` on `phase-2-build`), used by the app bar (`web/src/components/AppBar.tsx:91`) and Home (`web/src/pages/Home.tsx:42`) on that branch. `docs/phase-2/ui-polish-results.md:751` on that branch: "The server's count is unchanged."
- The amended plan does not mention R2-24, and `needs.get` replaces the client's reads (line 217).

**Why it matters.** After 2c, the owner's count would again include decisions they asked someone else to answer. Polish fixed that in round 2. The count would no longer mean "waiting on me", which makes it easier to ignore. The client's subtraction also works only on the 50 rows it reads, so it cannot fix a server count.

**Fix.**
- `needs.get` and `owed.list` apply R2-24's rule on the server. A decision the viewer raised, addressed to another named person or agent and not waiting for the viewer's ratification, is not in the viewer's *Decide* and is not counted.
- Needs me shows those decisions as an uncounted "You asked" line, as polish's Decide does.
- `TestNeedsMeSections` gets the case. The client helpers go, so there is one source.

### N2C-04 · should · The approval dialog the plan relies on does not exist, and the plan does not define it

**Evidence.**
- Plan section 0, line 51: the row opens "the human-only move dialog", which "shows the ticket's goal and status, the fields the move needs, its guards and any blocking waits. Nothing is sent until the dialog's single primary *Approve* (R92); *Reject* is its secondary action. After the move, the dialog offers the next approval".
- Section 6, line 226, says only that the move dialog "opens itself from `?move=`".
- Today every move path sends first. `useMoveFlow`'s `move` posts the transition at once (`web/src/components/MoveFlow.tsx:72-80`, `:158`). The picker sends on choice (`:192`). The ticket page's move buttons send on click (`web/src/pages/Ticket.tsx:255`). The *fields* dialog opens only after a `required_fields_missing` refusal, and Basic's approve edge requires no field.
- Basic has three human-only edges out of `awaiting-approval`: approve, reject and wont-fix (`internal/workflow/basic.go:54-60`). Reject requires no reason.
- R92: *Deny…* "asks for the reason". Polish's decision page made *Next* follow "the list you came from" (commit 638b94a on `phase-2-build`).

**Why it matters.** This dialog is what R64 depends on, and it is new UI, but the plan's work list does not name it. A builder could wire `?move=` to `move()`. Then a link in any note, such as `/t/PA-9?move=approved`, would approve when the owner taps it. Even built as section 0 says, the dialog shows the goal and status but not the work being approved. The approve edge needs no field, so "the fields the move needs" is empty. The owner, reviewing an agent's work, approves without seeing the revision, the verification, the review, the findings or the pull request. And *Reject* with no reason tells the agent nothing.

**Fix.** Section 6 and B2's work name a new **review step** in `useMoveFlow`:
- `?move=` and every *Approve* row open it, and opening it never sends.
- It shows the work: the fields filled on entry (Basic's `head_revision` and `verification`), the review verdict, open findings by severity, external links (a pull request first), the latest evidence and hand-off, and any blocking waits. On a phone it is a full-height sheet, with the ticket one tap away.
- One primary *Approve* (R92). *Reject…* asks for a reason and sends it with the move, as R92's *Deny…* does. The reason is written to Basic's human-only `approval_comment` field, or to the move's reason where the edge takes one.
- *Next* follows the list the owner came from (Needs me's *Approve*, or `/decide`'s tab with its filters), as polish's decision page does.
- Which edges *Approve* and *Reject* make is defined in N2C-06.
- Test: `ui_approve_detail` also opens `?move=` from a link in a note and asserts no `ticket.transitioned` until *Approve*.

### N2C-05 · should · The board's chip and drag-and-drop approve from a summary

**Evidence.**
- Plan line 49 and line 219: a card the viewer owes carries *For you · Approve*. Nothing says what tapping the chip does.
- `web/src/pages/Board.tsx:260-266`: dropping a card on a column calls `move()`, which sends at once (N2C-04). So dragging a card from `awaiting-approval` to `approved` approves it from the card, a summary.
- Plan line 51: "Nothing is approved in one tap from a summary line."

**Why it matters.** The chip is the board badge the owner asked for. It says "Approve" on a summary, and the column next to it accepts the drop. The plan closes the Needs me path but leaves the board path open.

**Fix.**
- The chip is a link to the ticket's review step (`/t/KEY?move=<approving target>`). It never moves the ticket itself.
- A drop, or an `m` pick, onto an edge that would close the viewer's approval wait opens the same review step instead of sending.
- `49-waits` asserts both: tapping the chip and dropping the card send nothing until the review step's *Approve* · `ui_board_approve_detail`.

### N2C-06 · should · Who owes an approval wait, and which edge approves, when the edges out differ

**Evidence.**
- Plan lines 53 and 101: an approval wait is owed by "the roles of the human-only edges out, else `any_human`". Section 0 names "that state's approving edge", but neither is defined.
- `internal/workflow/basic.go:60`: the wont-fix edge is human-only, starts from every open state, and names no roles. `Guards.AllowedRoles` is per edge (`internal/workflow/config.go:307-310`).
- The approval wait's `target` is not stated, yet line 143 adds a unique index on (ws, ticket, kind, target) for approval waits. 08006 and the move would each write it.

**Why it matters.** Take a config like the rename world's (line 276): approve and reject name role `owner`, and the shared wont-fix edge names none. Under "the roles of the edges", the union is `owner`, but wont-fix lets any human leave the state. Flip it: approve open to any human, reject limited to `owner`. Then the union hides an approval from humans who may make it. The owner's count depends on this rule. If the move and 08006 write different targets, the unique index stops guarding against duplicate waits.

**Fix.**
- **The approving edges** are the human-only edges out of the awaits-human state whose target is not in the done or closed category. Basic's are approve and reject, not wont-fix.
- The wait is owed by `any_human` if any approving edge names no `allowed_roles`. Otherwise it is owed by the union of their roles.
- *Approve* is the first approving edge in the config's order (Basic's approve). Each other approving edge is a secondary action under its own label (Basic's *Reject…*) and asks for a reason. Rows and the chip link to the first.
- The approval wait's `target` is the state's name, in the move and in 08006 alike.
- `TestOwedMatchesBlocked` gets the mixed-roles case.

### N2C-07 · should · Two kinds of wait are owed by nobody, so they never reach a Needs me

**Evidence.**
- Plan line 101: a ticket wait on an unassigned target is owed by `unassigned`. Line 35 puts in *Unblock* only waits the viewer, their role or `any_human` owes, so `unassigned` reaches no one's Needs me.
- Questions with no addressee are still allowed, and anyone but the asker may answer them (`internal/entry/append.go:228-238`). Plan line 34 puts only addressed questions in *Answer*. The rename-world fixture (line 276) has no unaddressed question.
- R94 made the addressee explicit in the UI only from polish on. Questions an agent asked through the API before then, or since then without an addressee, have none.

**Why it matters.** "What is waiting on me" has two holes. In the first, an agent blocks its ticket on an unassigned one and waits indefinitely: someone must assign the blocking ticket, and no count says so. In the second, an agent asks the owner a question without addressing it, and it waits unseen. That is R119's failure again, for questions.

**Fix.**
- A wait on an unassigned ticket is owed, for Needs me, by the person who can assign the blocking ticket. That is the adder if the adder is a person, else the adding agent's responsible human. It appears in *Unblock* as "Assign PA-8: PA-7 waits on it" and is counted. `blocked` keeps "PA-8 (unassigned)".
- An open question with no addressee goes to *Answer* for the ticket's assignees other than the asker. If none of them is a person, it goes to the asking agent's responsible human.
- The rehearsal reports, per workspace, the open unaddressed questions and the waits on unassigned tickets.
- `TestOwedMatchesBlocked` gets both cases.

### N2C-08 · should · Rows from different workspaces are ordered by per-workspace sequence numbers

**Evidence.**
- Plan line 92: `owed.list`'s sort key is "(overdue first, `due_at`, `since` sequence, id)", and `needs.get` reads the same rows.
- Sequences are per workspace: `event.list?after=PA:n,PB:m` (line 96).
- 08006 writes `created_seq` 0 (line 155), and its "since" reads `created_at` (the ticket's `state_entered_at`).

**Why it matters.** Needs me spans every workspace. Sequence 3,000 in PA can be older than sequence 45 in another workspace. The owner's eight backfilled tickets all sort first, among themselves in id order, whatever their age. Waits added later then sort by sequence numbers that cannot be compared across workspaces. The oldest approval does not come first, and *Next* (N2C-04) follows that order.

**Fix.** Sort on time: overdue first, `due_at`, then `since` as a time (`created_at`, which 08006 sets from `state_entered_at`), then (workspace key, sequence, id) to break ties. The keyset follows the same key. `TestNeedsMeSections` adds two workspaces whose sequence order and time order differ.

### N2C-09 · should · R110's calm look is not in the plan, and a card can carry three marks for one fact

**Evidence.**
- The plan cites R82 to R119 (line 20) but never R110. R110 is on `phase-2-build` only (d46a43d): "no glows, bright highlights or saturated fills beyond what a state needs … Anything that adds visual noise without adding meaning is reported and removed."
- Plan line 219: on the board, a *For you* chip, "n for you" in the column header, **and** "badges per wait kind". On a card the owner owes, all three say the same thing.
- Today's card on `phase-2-build` (`web/src/pages/board/CardView.tsx:107-112`) has one accent badge from `open_waits`, worded "waiting on a decision". `open_waits` counts waits of every kind (`internal/ticket/waits.go:29-31`, `internal/api/ticket.go:246`). Unchanged, it would call every approval wait "a decision".
- Section 6's screenshot pass (lines 231-237) checks faults, but not stress.

**Why it matters.** The owner asked for one clear sign. They also said extra marks make them feel stress (R110). Eight cards, each with a chip, a kind badge and an accent fill, under a header that says "8 for you", is the opposite of calm.

**Fix.**
- Cite R110 among the rulings that bind section 6.
- One mark per card: when the viewer owes the card, the *For you · <action>* chip replaces its wait-kind badge. Otherwise the card shows one neutral badge that names the first wait's kind in words ("waiting on approval", "waiting on PA-8").
- The column's "n for you" is plain text. The accent fill stays on the app bar's count alone.
- The screenshot pass's critics judge stress by name on Needs me, the board with eight chips, and the app bar.

### N2C-10 · should · External waits and items swell every human's count

**Evidence.**
- Plan line 35 and line 101: an external wait is owed by `any_human` in 2c. Line 99 puts it in *Unblock*, and line 42 counts *Unblock*.
- Line 35 and line 99 count each item a person or their role owns. An agent may add 50 open items to a ticket (ruling 9, line 390), naming any member as owner.
- R110 treats noise without meaning as a defect.

**Why it matters.**
- When an agent adds "wait for CI run 9c41e7a", every human in the workspace gets a counted row. None of them can act until CI ends, and in practice one of them closes it.
- An agent that splits a task into 20 items owned by the owner adds 20 to the count.
- A count that is usually inflated with things the owner cannot act on teaches the owner to ignore it, which undoes R119.

**Fix.**
- An external wait is owed by the adder if the adder is a person, else by the adding agent's responsible human. It falls back to `any_human` only when neither exists. This narrows P-07 as R83 accepted it, so it needs a ruling.
- *Unblock* groups the items a viewer owns on one ticket into one row ("3 items on PA-7"), counted once.
- The rehearsal reports what the owner's count would be per section, and the count is checked against that before the live upgrade.

### N2C-11 · should · The amendment did not read polish's UI, and other counts survive next to the one

**Evidence.**
- Plan line 21: "the code on `rename-step` at aee3a44, read for this amendment". Since the two branches split, polish has changed 175 files under `web/src` on `phase-2-build`.
- On `phase-2-build`, three places count what waits on the viewer on the client:
  - Home's "n wait on you: … · Decide" line (`web/src/pages/Home.tsx:34-52`, R1-70 and R2-29), which section 6 moves to `/workspaces` (line 211);
  - Decide's tab counts (`web/src/pages/Decide.tsx:307`);
  - Team's *Waiting for you* count (`web/src/pages/Team.tsx:610`).
- Polish's Team does not list invitations at all: "Invitations are not listed: no read says whether one is still unused" (`web/src/pages/Team.tsx:14-17` on that branch). Plan line 38 says invitations show on Team.

**Why it matters.** If any of these counts stays, the owner sees two different numbers for what waits on them. One would be the app bar's, which includes approval waits. The other would be Home's or a tab's, which does not. The plan says "an item counts once wherever it shows" (line 42), but nothing in the plan lists these other places, so nothing makes them agree.

**Fix.**
- Ruling 15's re-anchor also covers the UI: B2 reads polish's confirmed UI at the merge, and the contract lists each polish item 2c changes.
- Every count on screen reads `needs.get?fields=counts` or its rows. Home's line goes, because Needs me is home. Decide's tab counts take the same breakdown. Team's count counts only its request rows (N2C-01).
- Line 38 is corrected to "invitations are on neither page" until a read can tell an unused invitation.

### N2C-12 · should · An agent is not told about its items, or about the waits it is owed

**Evidence.**
- Plan line 105: `addressed_to=me` covers assigned tickets, questions and decisions addressed to the caller or its role, waits it owes, and changes on tickets it is assigned. It does not cover items the caller or its role owns, or waits owed **to** it (`owed_to`).
- Line 99 puts owned items in *Unblock*, so the owed list has them and the feed does not.
- F1 (`docs/phase-2/agent-tracking-evaluation.md:52`): items dropped on close are "an `item.updated` event that the owners see under *FYI*". Plan line 103's *FYI* omits them.
- `owed_to` is the adder unless named (line 101). So a coordinating agent that adds a wait on a ticket it is not assigned is never told when the wait closes.

**Why it matters.** R93 says an agent waits for what concerns it "without polling". An item given to an agent on another ticket, or a wait it is owed closing, does not wake its `baton wait`. The agent has to poll `owed.list`, which is the polling R93 removes.

**Fix.**
- The audience of `item.added` and `item.updated` includes the item's owner (`actor:<id>` or `role:<label>`).
- The audience of `wait.satisfied`, `.closed`, `.cancelled` and `.reopened` includes the wait's `owed_to`.
- *FYI* gains items dropped by a close, for their owners.
- `TestEveryAddressedEventHasAudience` checks both additions.

## 4. Nits

### N2C-13 · nit · `baton wait`'s first run, and what came before the upgrade

**Evidence.** `TestWaitResumesFromCursor` (line 262) covers a saved cursor, but the plan does not say where `baton wait` starts without one. Events written before 2c have no audience (line 317), and 08006's waits have no event at all (line 156).

**Fix.** Without a saved cursor, `baton wait` starts at each workspace's head and says so on stderr. The README's pattern (line 315) begins with `baton call owed.list dir=by party=me`, then `baton wait`, so an agent first reads what it already owes. A test covers the first run.

### N2C-14 · nit · The page title's count needs one mechanism

**Evidence.** Plan line 48: "Every page's title carries the count". On `phase-2-build` the title is set in eight places, among them `web/src/components/Page.tsx:94`, `web/src/pages/Board.tsx:349`, `web/src/pages/Decide.tsx:122`, `web/src/pages/Ticket.tsx:347` and `web/src/pages/Approve.tsx:58`.

**Fix.** One hook adds the prefix to whatever title a page sets. There is no prefix while the count is unknown (never "(–)") and none at 0. `48-needs-phone` asserts the prefix on a board, a ticket and Team.

### N2C-15 · nit · What makes the app bar's count refresh

**Evidence.**
- Plan line 217: the bar reads the counts "at once when the page's own feed sees an event addressed to the viewer". A workspace feed's events do not carry their audience.
- Polish's bar reacts only to `decision.`, `proposal.` and `enrolment.` events (`web/src/components/AppBar.tsx:72` on `phase-2-build`).
- The *Approve* queue is read every 15 s today, because requests expire in 10 minutes (`web/src/pages/decide/ApproveTab.tsx:37-40`; the follow-up's r-18). Plan line 217 says every 60 s.

**Fix.** The bar refreshes on `wait.*`, `item.*`, `ticket.transitioned` and question entries as well as today's types. While a request is pending, it reads every 15 s, or `needs.get?fields=counts` returns the soonest expiry and the bar reads again then.

### N2C-16 · nit · 08006's `owed_to` is one column; "its assignees" is several

**Evidence.** Plan line 155: `owed_to` is "the actor of the ticket's last `ticket.transitioned` into that state, else its assignees". `wait.owed_to` is a single column (`internal/store/migrations/06001_wait.sql:23`).

**Fix.** Use "else its first assignee by handle, else null". Section 0's row "who moved it there" then reads "moved here before tracking began" when it is null.

## 5. What held

| Checked | Result |
|---|---|
| Decisions, ratifications, approval waits, enrolment requests, proposals, addressed questions and owed waits all reach Needs me and one count, across workspaces (lines 28-42) | Held, but see N2C-03, N2C-07 and N2C-10 |
| Needs me's own rows open the detail first, and `ui_approve_detail` asserts nothing is sent on tap (lines 51, 250) | Held for Needs me's rows. The tab, the board and the dialog are N2C-01, N2C-04 and N2C-05 |
| The count's place on a phone: in the bar at 390 pixels, never in the menu, a 44-pixel target, "–" while unknown (lines 46-47) | Held |
| The backfill: its reason, one wait per ticket, owed as a new one is, no event, a frozen decode, `created_at` from `state_entered_at`, the checks treating its rows as a baseline (lines 53-58, 153-156, 161-162) | Held, but see N2C-02, N2C-06 and N2C-16 |
| `baton wait`: focused by default, `--all` coalesced, exit 8 on time-out, exit 4 on `session_ended`, back-off, the held poll keeping its session seen (lines 125, 262, 409) | Held |
| BAT-13: the README's agent example creates a ticket with a goal and moves it to ready, and says the move is refused without one (line 312). Demo step 1 does the same (line 293) | Held |
| R113's words in every name 2c defines (section 2, *Names*) | Held: no retired word, and the parties and wait kind follow 2.0b |

## 6. For the reviser: where each finding lands

| Plan section | Findings |
|---|---|
| 0, the table and *The one count* | N2C-01, N2C-03, N2C-07, N2C-10, N2C-11 |
| 0, *Approving from a row* | N2C-04, N2C-06 |
| 0, *The tickets already waiting* | N2C-02, N2C-16 |
| 2, `wait.add`, `config.change`, *Owed rows*, *Who owes a wait*, `owed.list`, *FYI*, `addressed_to=me` | N2C-02, N2C-03, N2C-06, N2C-07, N2C-08, N2C-10, N2C-12 |
| 3, 08006 | N2C-06, N2C-16 |
| 6, Needs me, the app bar, the board, the ticket page, *Elsewhere*, the screenshot pass | N2C-01, N2C-04, N2C-05, N2C-09, N2C-11, N2C-14, N2C-15 |
| 7, tests | N2C-01, N2C-02, N2C-04, N2C-05, N2C-06, N2C-07, N2C-08, N2C-12, N2C-13, N2C-14 |
| 9, README | N2C-13 |
| 12, rulings | N2C-01 (R64 narrows C5), N2C-02 (`awaits_human` on), N2C-10 (P-07 narrowed), N2C-11 (re-anchor covers the UI) |
| 13, the order of work | N2C-02 (read the owner's configs at the contract) |
| The footer's rulings | N2C-09 (R110) |

## 7. Disposition

The reviser checked each finding against the code on `rename-step` and the polish UI on `phase-2-build`, read only, and accepted all 16. The plan's revision is commits 3319e7f and 017affe. Where the review's fix needed a choice or a correction, it is in the last column. Six of the fixes are rulings, since they change an earlier ruling or a permanent guard: rulings 27 to 31 in the plan's section 12 (32 is C2C-02's).

| # | Severity | Disposition | Where it landed, and what was checked |
|---|---|---|---|
| N2C-01 | blocker | **Accepted** | Confirmed: *Approve in a batch* stacks `queue.items.slice(0, 20)` (`ApproveTab.tsx:75-76`), and polish keeps it as the head action. Ruling 27: approval waits never batch; requests and proposals may, since each card is its whole detail (R53); an approval wait's row on the tab opens the review step; Team lists only request rows. R64 narrowing C5's batching is recorded there, and owner-sync logs it. Test `ui_no_batch_approval` |
| N2C-02 | should | **Accepted** | Confirmed: the code refuses dropping an occupied state (`statesInUse`) and, for proposals only, turning the flag off (`FloorChanges`, read by `proposal/floor.go:89`); the refusal of both edits was the plan's. Ruling 28: turning `awaits_human` on for an occupied state adds the waits in the same `config.change`, through a hook `app` wires (2d's pattern); off stays refused until 2d, whose plan takes the "on" half at its contract. The coordinator reads the owner's configs at the contract (section 13 step 3). Tests `TestAwaitsHumanOnAddsWaits` and `TestAwaitsHumanEditRefused` (off only) |
| N2C-03 | should | **Accepted** | Confirmed `queue.go:92-95` and polish's `askedOfOther` and `waitingOnViewer`. Ruling 30: the rule moves to the server; such decisions come as an uncounted *You asked* list; `decision.list`'s rows and `needs.get` carry `asked` from one server function, so the tab, the decisions block and the blocked move, which also used the helpers, keep a source; the client helpers go. `TestNeedsMeSections` has the case |
| N2C-04 | should | **Accepted, one choice made** | Confirmed: every move path sends at once (`MoveFlow.tsx`'s picker sends on choice; a drop calls `move()`), and no `?move=` handling exists. Section 6 defines the review step in `useMoveFlow`. *Reject…*'s reason is sent as the move's `reason`, which every edge takes (200 characters), not as `approval_comment`, which only Basic defines and only a human may write |
| N2C-05 | should | **Accepted** | Confirmed `Board.tsx`'s `onDrop`. The chip is a link that never acts; a drop, pick or button onto an approving edge opens the review step. Test `ui_board_approve_detail` |
| N2C-06 | should | **Accepted** | Confirmed `basic.go:54-60` and per-edge `AllowedRoles`. Ruling 29 and section 2 define the approving edges, who owes, which edge is *Approve*, and the target (the state's name, in the move, `config.change` and 08006). `TestOwedMatchesBlocked` has the mixed-roles case, and the rename world's approve and reject edges name different roles |
| N2C-07 | should | **Accepted, gap closed** | Confirmed `append.go:228-238`. Ruling 29 routes both. The review's fix left one case: a person's own unaddressed question on a ticket with no other person assigned; it goes to `any_human` other than the asker. `connection.responsible_human` is never null (`00001_instance.sql:50`), but its person may be disabled or gone, so `any_human` is the last fallback. The rename world adds an unaddressed question |
| N2C-08 | should | **Accepted** | `owed.list`'s key is `due_at` (nulls last, so the overdue come first), `created_at`, then workspace key, sequence and id, all fixed at write. `TestNeedsMeSections` has two workspaces whose orders differ |
| N2C-09 | should | **Accepted** | Confirmed polish's card badge (`CardView.tsx:107-112` on `phase-2-build`) words every wait "a decision". Section 6 cites R110: one mark per card; the chip replaces the wait badge; other waits get one neutral badge in words; "n for you" is plain text; the critics judge stress by name |
| N2C-10 | should | **Accepted** | Ruling 29 owes an external wait to the one who asked (narrowing P-07); *Unblock* groups a viewer's items per ticket into one counted row; the rehearsal reports the owner's count per section |
| N2C-11 | should | **Accepted** | Confirmed polish's Home, Decide and Team counts, and Team's note that invitations are not listed. Ruling 15's re-anchor covers the UI as merged, with B2's list of polish items at the contract; every count reads `needs.get`; the workspace list's waiting line goes; section 0 says invitations show nowhere |
| N2C-12 | should | **Accepted** | Ruling 31 adds item owners and `owed_to` to the audience; *FYI* gains dropped items (also C2C-07); `TestEveryAddressedEventHasAudience` checks both |
| N2C-13 | nit | **Accepted** | `baton wait` with no cursor starts at each workspace's head and says so on stderr (`TestWaitFirstRun`); the README's pattern reads `owed.list` first |
| N2C-14 | nit | **Accepted** | One hook adds the title's prefix, with none while unknown or zero; `48-needs-phone` asserts it on a board, a ticket and Team |
| N2C-15 | nit | **Accepted, one choice made** | The bar reads again on `wait.*`, `item.*`, `ticket.transitioned` and question entries as well as today's types, and every 15 s, the *Approve* queue's interval today, which R103's toast rides (ruling 21). No expiry field is added |
| N2C-16 | nit | **Accepted** | Confirmed `06001_wait.sql:23`. 08006's `owed_to` is the actor of the command that put the ticket there (`ticket.transitioned` or `ticket.created`), else the first assignee by handle, else null; a row names the mover only when that event does |
