# Arcs build plan

**Summary.** The arcs step gives Baton a place above the ticket. An **arc** is a ticket of type `arc` with a workflow of its own: a brief, shaping by a planner agent, a plan an approver approves, children built by agents, and an outcome an approver accepts; an approver is a person at the arcs permission's edit level or an agent at edit and approve. The **focus** is each workspace's ranked list of arcs, Now, Next, Paused and Later, and it decides what every agent is offered next. Pausing an arc, sharing agents between arcs and naming a release are each one edit. The **arcs permission** decides who changes the focus and moves an arc forward. Enforcement rides on slice 3's claims, so the step is built after slice 3. Three builders: server; integration; UI.

- **Status:** proposed, built after slice 3 is confirmed. Written on 2026-11-02 from the owner's answers and the pages. Nothing was run, and every byte, count and time figure is **inferred, not run**, unless it names its measurement; the arcs contract measures them.
- **Inputs:** BAT-16; the owner's answers BAT-D9 to BAT-D28 (R126, R132, R135) and BAT-D35 to BAT-D41 and BAT-D44 (R187), listed in the [exploration](../explorations/goals-and-arcs.md)'s section 9; R187's queue; R184 and slice 3's re-anchored plan; R143's migration rule; R181 and R182's connection row; R113's names, R114's present state and R147's any operator. The pages in `docs/design/arcs/` and their record, [revision-r135.md](../design/arcs/revision-r135.md), with the commit that draws each of R187's answers. The [2c](slice-2c-plan.md), [2d](slice-2d-plan.md), [slice 3](slice-3-plan.md) and [slice 4](slice-4-plan.md) plans. The code on `phase-2-build`: one `Workflow` in `workflow.Config` (`internal/workflow/config.go:12`), `membership`'s `access` and `role_labels` (`internal/store/migrations/00002_workspace.sql:26`), `ConnectionRow` and `ConnectionRowMax` (`internal/api/connection.go:74` to `:101`), Team's grid (`web/src/pages/team/Grid.tsx`) and the app bar (`web/src/components/AppBar.tsx`).

## Order and what arcs take from slice 3

**Order (R187).** The queue is 2d, slice 3, arcs, design documents, the find step, the proposals step, slice 5, the acceptance run, then the GitHub step. Arcs are built on slice 3's confirmed commit, because Capacity, agents per arc and planner work need claims (R184). Slice 4, done, gives images and attachments (BAT-D13). Design documents are built right after arcs (BAT-D37); this plan builds arcs without them.

| Arcs use | Slice 3's piece | Where arcs use it |
|---|---|---|
| Planner work counted in Capacity and pausable (BAT-D19) | The **claim**: an agent's claim counts against the workspace limit (slice 3's ruling 3) | A planner's `claim.take` on an arc in To shape; the Capacity line on Arcs |
| A refusal under a paused, full or reserved arc | `claim.take` and `claim.takeover`'s `wip_limit_reached`, I9's limits after the command | Section 2's arc scope and reasons |
| Hold: holders finish their step, then hand off (BAT-D21) | The **holder**'s notices, derived from `notice_seq` on `session_seq` (R184's ruling 16); `handoff.write` with `release` and `park` | "PA-30 paused: finish this step, then hand off" |
| Resume ahead of new work | A7's groups in `ready_for=me` (R184's ruling 20): unheld work handed off to the caller's role comes before ready work | Resumed tickets lead the unheld group |
| A paused arc raises no alarms | Stale, unheld, stranded and idle flags (R184's ruling 21) | Those flags skip tickets under a paused arc; the card says "paused with PA-30" |
| Agents per arc in Now; "finishing" on paused work | The `claim` table's active rows, by holder and ticket | Arcs' rows ("2 agents · at least 1"), the Capacity meter, the arc page's side column |
| Capacity | `limits.workspace` in config (slice 3) | The focus holds it from the arcs step on (ruling 5) |
| The planner's claim through Shaping, and the arc parked through Building | The **lease** and `park` with 2c's `blocks` waits on the children | The arc page; the arc leaves ready lists while its children are open |
| *Lanes: arc* and saved views | Slice 3's lanes and views (R77) | The board |
| Paused cards out of the column's count (BAT-D22) | Claim-based WIP (R34) | The board's column heads: "n paused" |
| Agent-hours per arc, later (BAT-D27) | Claim spans: `run_started_at`, `run_active_at` | A later step, not this one |

## 1. Scope

| In the arcs step | Left for later |
|---|---|
| The arc type with its own workflow (BAT-D18 B), edited on the workflow editor's *Arc steps* tab; arcs never on the board | **Design documents** (BAT-D15, BAT-19): a step of their own, built right after arcs (BAT-D37). The arc page leaves its Design row out until it is built |
| The focus: Now (ranked, with the loose-work row), Next, Paused, Later; at least and at most per arc (BAT-D20), at least set on each arc only, 1 when the arc enters Now, with no workspace-wide value (BAT-D38); Capacity; arcs allowed in Now (3); a release's name and date | **A budget** in agent-hours per arc, with its *Extend, Cut scope or Stop* card (BAT-D27); the pages tag it *Later* |
| `focus.get`, `focus.change`, `focus.validate`, and focus proposals | **Token figures** an agent reports, never enforced (BAT-D28) |
| `ready_for=me` in focus order; only Now offered, except planner work: shaping (BAT-D19) and making an approved plan's tickets (BAT-D36) | **A limit shared across workspaces** (BAT-D23) |
| Hold, the only pause (BAT-D21, BAT-D39), and the pause dialog's exceptions for smaller arcs (BAT-D24), each kept running where its parent was in Now until the parent is back (BAT-D35) | |
| Refusals and notices through slice 3's claims | **One rollup line per arc** (slice 5) |
| The arcs permission (BAT-D12, BAT-D41, BAT-D44): people at none, propose only or edit; agents at none, propose only, edit, or edit and approve, as the Arcs column of Team's grid | **The proposals step's** `scope.request` listing the arcs permission |
| The children rollup, uphill or downhill, quiet, "added after the plan", children made before approval flagged (BAT-D16) | |
| Plan review and Checking, each an approval wait owed by the arcs permission's approvers and approved by a person at edit or an agent at edit and approve, whom a person can still send back: *Send back to shaping* takes a building arc back to Shaping and *Reopen* a done arc back to Building, each with a reason (BAT-D44); the outcome accepted after another agent's review (BAT-D17) | |
| Ideas from anyone, agents' ideas in a quiet list (BAT-D14) | |
| Needs me's arc rows; the Arcs page; the arc page in each state; plan review on desktop and phone; Change focus with the pause dialog; the focus proposal; New arc; Arcs across workspaces, read only (BAT-D23) | |
| The release: the arcs in Now, loose work apart, one line of facts per arc against the date (BAT-D25, BAT-D26) | |
| The board: the arc's key on cards, *Lanes: arc*, "paused" in words, "n paused" heads (BAT-D22) | |
| The digest's focus line; the snapshot's arc block | |

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428, `rate_limited`) are not repeated; every 403 carries `who_can`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `focus.get` | `GET /v1/workspaces/{ws}/focus` | read. `version`; `release` (name, date); `capacity`; `now_max`; `now` (arc, `at_least`, `at_most`), with the loose-work row's place; `next`; `paused` (arc, `except`); and on read: agents per arc, places free, finishing, minimums waiting. No focus set reads as everything loose work in Now | — | — |
| `focus.change` | `PUT /v1/workspaces/{ws}/focus` | The arcs permission at edit: a person, or an agent's connection with `arcs` or `arcs_approve`. The whole document with `expected_version`; a no-op records nothing; `proposal` approves a proposal with its stored body | `focus_invalid`, `arcs_permission_required` (`needed: edit`) | `focus.changed` (version, keyed changes, `proposal`) |
| `focus.validate` | `POST /v1/workspaces/{ws}/focus/validate` | The arcs permission at propose only or above. `change`'s code path; `changes` and `effects`: holders to be told, tickets leaving or joining ready lists, minimums waiting, places used | — | — |
| `proposal.create` (changed) | The follow-up's | Operation `focus.change` joins; needs the arcs permission at propose only or above, not `propose` | The follow-up's; `arcs_permission_required` (`needed: propose`) | The follow-up's |
| `ticket.create` (changed) | As before | Type `arc` (ruling 9) starts in Idea. Anyone with `write` files one (BAT-D14); an agent's idea is quiet | `arc_state_not_initial` | As before |
| `ticket.transition` (changed) | As before | An arc moves in the arc workflow. *Shape this*, *Send back*, *Send back to shaping*, *Reopen* and *Drop* are human-only moves needing the arcs permission at edit (BAT-D41); all but *Shape this* need a reason, kept on the event. *Approve plan* and *Accept* need a person at edit or an agent at edit and approve (BAT-D44); an agent's approval is recorded with the agent and its session (every event's `actor_session_id`), the arc page names both, and a person can still send it back. *Send back to shaping* (Building → Shaping) keeps the open tickets made from the plan and holds the ready ones as a pause does until a plan is approved again; holders finish their step and hand off. *Reopen* (Done → Building) keeps the arc's tickets as they are and puts it back at the top of Next (R188), writing a focus version in the same command when the place changes. The move into Checking needs no open child. An approval may carry `place` (now with a rank, next, or later), which writes a focus version in the same command | `children_open` (lists them, with a `fix_call`), `arcs_permission_required` (`needed: edit`, or `approve` for an agent's approval), `human_only`, `required_fields_missing` (`reason`) | `ticket.transitioned` with the reason; `focus.changed` with `place` or a reopen's place |
| `ticket.list` (changed) | As before | `type=arc`; `arc=PA-20` (the tickets whose nearest arc it is); `ready_for=me` in focus order, Now only, planner work excepted (shaping and an approved plan's tickets, BAT-D36); an arc sent back to shaping holds its tickets out of every agent's list until a plan is approved again; each row's `why` names its place ("Now #1, PA-20") | — | — |
| `ticket.get`, `snapshot.get` (changed) | As before | An arc's `rollup`: counts by state, blocked children and who owes them, added after the plan, made before approval, uphill or downhill, quiet. A child's arc block (section 5) | — | — |
| `board.get` (changed) | As before | Cards carry `arc` and `paused`; columns carry `paused`; arcs never appear | — | — |
| `digest.get`, `session.start` (changed) | As 2d | One focus line on the cut side: "Release 1.4: PA-20, PA-10 now; PA-30 paused". For an agent at edit and approve, the arcs' approval waits count among the owed counts | — | — |
| `claim.take`, `claim.takeover` (changed, slice 3's) | Slice 3's | Under a paused arc, an arc sent back to shaping, an arc at its at most, or an arc outside Now (planner work excepted, BAT-D36): refused for agents. Each arc in Now gets its at least first (ruling 7). A person's claims are shown, not counted (slice 3's ruling 3) | `wip_limit_reached` with `scope: arc`, the arc, and `reason`: `paused`, `sent_back` (an assumed name), `full`, `reserved` or `not_in_now`, with a `fix_call` to the agent's next ready ticket | As slice 3's |
| `member.update` (changed) | As before | `arcs`: none, propose only or edit, for a person. An admin gives or removes it, and admins hold edit (BAT-D40) | — | `member.updated` |
| `connection.add`, `.update`, `.update_batch`, `grant.create`, `enrolment.request`, `session.get` (changed) | As before | Three permissions join: `arcs_propose`, `arcs` (edit) and `arcs_approve` (edit and approve), at most one held, each allowing what the levels below it allow; all three join `confirm` (R95(a)) | — | As before |
| `config.change`, `config.validate` (changed) | As 2d | `arc_workflow`, validated as `workflow` is, with 2d's remap and `state_map`. `limits.workspace` gives way to the focus's Capacity (ruling 5) | `config_invalid` | As 2d |

**New `focus_invalid` violations,** each naming the arc and a `fix_call`, with `who_can` naming those at edit level: `arc_unknown`, `not_an_arc`, `arc_listed_twice`, `too_many_in_now` (above `now_max`), `minimums_over_capacity` (the sum of at least above Capacity), `at_least_over_at_most`, `exception_not_inside` (an exception names an arc not inside the paused one).

**Warnings never refuse:** a closed arc still listed (it reads as gone), an arc in Now with no ready work, Capacity below the agents holding claims now.

**New codes:** `422 focus_invalid`, `arc_state_not_initial`; `409 children_open`; `403 arcs_permission_required`, with `needed`, the level the call needs (`propose`, `edit`, or `approve` for an agent's edit and approve), and `who_can`. `wip_limit_reached` gains `scope: arc` and its four reasons.

## 3. Data model and migrations

| Change | Where |
|---|---|
| `focus` (`workspace_id`, `version`, `body`, `changed_at`, `changed_by`, `proposal`) | A table of its own, one row per workspace; `focus.changed` holds every version's changes (ruling 4) |
| `membership.arcs` (`''`, `propose` or `edit`) | A column; an admin reads as edit |
| `arcs_propose`, `arcs` and `arcs_approve` in a connection's permissions | The permission list's allowed values; no new column (assumed: the contract confirms how permissions are stored) |
| `arc_workflow`: the arc type's states and moves; `arc_type`: the type's name, `arc` when absent | Config JSON; absent fields read as the default arc workflow and `arc` (R36), so nothing is rewritten |
| A ticket's nearest arc | Computed on read from 2c's parent links (ruling 8) |
| Limits: 50 arcs named in a focus; 20 exceptions per paused arc; at least and at most 0 to 20 | `focus.Validate` |
| An approval wait owed by `arcs_approvers` | A new `owed_by` party beside `any_human` and `role:<label>`, resolved on read from `membership.arcs` at edit and the connections holding `arcs_approve`; a state field `approvers: "arcs"` opens it (assumed names; the contract confirms them) |

**The arc workflow,** from the exploration's section 3: Idea (backlog), To shape (ready), Shaping (active), Plan review (review, approvers), Building (active), Checking (review, approvers), Done (done), Dropped (closed). Plan review and Checking set `approvers: "arcs"` and not `awaits_human`, because an agent at edit and approve may approve them. Each ticket in either state gets an approval wait owed by `arcs_approvers`, people at edit and agents at edit and approve, which a move out of the state closes. People at edit see it in Needs me under *Approve*, and people below edit do not; agents at edit and approve see it among the digest's owed counts. `workflow.Validate` refuses a state with `approvers` and no approving edge out (`approval_no_exit`), as it does for `awaits_human`. Four moves go back, each `human_only` and `requires_reason` as Basic's `reopen` edge is: *Send back* from Plan review to Shaping and from Checking to Building, *Send back to shaping* from Building to Shaping, and *Reopen* from Done to Building (BAT-D44).

**Migrations** take a block above slice 3's last. Slice 3 numbers 11000 to 11004, and R184's ruling 17 may drop 11001 and 11004, so slice 3's last is known only when it is confirmed. Proposed: `11100_focus.sql` and `11101_membership_arcs.sql`, pinned at the arcs contract by R143's rule (a later step numbers above whatever landed before). Neither writes an event (I1). The contract pins slice 3's migrations by hash and sets `lastReleased` to the highest (R55). The design-documents, find and proposals steps number above arcs.

**Checks.** Focus replay: each `focus.changed` rebuilds the stored body. New checks: `focus_valid` (every stored focus passes `focus.Validate` but for warnings); `arc_state_known` (every arc's state is in `arc_workflow`); `arc_off_board` (no arc in any `board.get`); `focus_after_approval` (an approval's `place` and its `focus.changed` share a command).

## 4. Permissions and guards

| Who may | A person | An agent |
|---|---|---|
| File an idea | Anyone with `write` | Anyone with `write`; quiet (BAT-D14) |
| Shape this, send back a plan or an outcome, send an approved plan back to shaping, reopen an accepted outcome, drop an arc | Edit level, on the web, with a reason for all but Shape this (BAT-D41, BAT-D44) | Never |
| Approve a plan, accept an outcome | Edit level, on the web | `arcs_approve` (edit and approve), recorded with the agent and its session; a person can still send it back (BAT-D44) |
| Change the focus | Edit level | `arcs` or `arcs_approve` |
| Propose a focus change | Propose only or edit | `arcs_propose`, `arcs` or `arcs_approve` |
| Approve a focus proposal | Edit level | Never |
| Give or remove the arcs permission | An admin, who holds edit (BAT-D40) | Never |

**Team's grid.** Slice 3 adds `claim` as the grid's seventh column, so the Arcs column is its eighth. The grid's cell is a box, and the arcs permission has levels. The plan item: the Arcs column's cell reads its level in words ("Propose", "Edit", "Edit and approve", or empty) and opens Team's per-row control from `team-arcs-permission.html` in a popover: None, Propose only and Edit as one radio group, and for an agent a fourth, Edit and approve (ruling 6). The column's top box and *Change permissions…* offer the levels every ticked row can hold: Edit and approve only when every ticked row is an agent. A person's level is also set in the member dialog, None, Propose only or Edit, as the page draws it.

| Rule | Test · guard |
|---|---|
| Only Now is offered; Next, Paused and Later leave every agent's ready list | `TestReadyOnlyNow` · `ready_only_now` |
| Planner work, shaping and making an approved plan's tickets, is offered outside Now, counts in Capacity, and pauses with planner work (BAT-D36) | `TestShapingOutsideNow`, `TestPlanTicketsOutsideNow` · `shaping_counted` |
| A paused arc refuses an agent's claim; a person's claim is shown, not counted | `TestClaimUnderPausedArc` · `arc_paused_refuses` |
| Each arc in Now gets its at least first; rank decides the rest | `TestAtLeastReserves` · `arc_minimum` |
| At most refuses past the cap | `TestAtMostFull` · `arc_full` |
| A pause holds the smaller arcs inside it, except those unticked | `TestPauseKeepsException` · `pause_exception` |
| Holders of paused work hear it once and finish their step | `TestPauseNotifiesHolders` · `pause_notice` |
| Paused tickets leave the column's count | `TestPausedOutOfColumnCount` · `paused_out_of_wip` |
| Quiet flags skip paused work | `TestPausedNotFlagged` · `paused_not_flagged` |
| Checking needs no open child | `TestCheckingNeedsNoOpenChild` · `children_open` |
| Arcs never reach the board | `TestArcNotOnBoard` · `arc_off_board` |
| The focus changes only at edit level; propose only proposes | `TestFocusChangeNeedsEdit` · `focus_edit_only`; `TestAgentProposesFocus` · `focus_propose_only` |
| Only an admin gives the arcs permission | `TestArcsPermissionAdminOnly` · `arcs_grant_admin` |
| An agent approves a plan or accepts an outcome only at edit and approve; at edit it is refused `arcs_permission_required` with `needed: approve`; a person cannot hold edit and approve | `TestAgentApprovesAtEditAndApprove` · `arcs_agent_approve` |
| An agent's approval records the agent and its session, the arc page names both, and a person can send it back | `TestAgentApprovalRecordsSession` · `agent_approval_session` |
| Send back to shaping and Reopen are a person's, at edit: an agent is refused `human_only`, and a blank reason `required_fields_missing` | `TestArcMovesBackHumanOnly` · `requires_reason` |
| Send back to shaping keeps the plan's open tickets, holds the ready ones out of agents' lists and refuses agents' claims under the arc (`sent_back`) until a plan is approved again; holders hear it once and finish their step | `TestSendBackToShapingHolds` · `sent_back_holds` |
| Reopen returns a done arc to Building with its tickets as they are, at the top of Next (R188), in one command | `TestReopenTopOfNext` · `reopen_place` |
| Plan review and Checking each open an approval wait owed by the arcs permission's approvers: Needs me shows it to a person at edit and not below; the digest's owed counts show it to an agent at edit and approve and not at edit; a state with `approvers` and no approving edge is refused | `TestArcApprovalOwedByApprovers` · `arc_approval_owed`; `TestArcApproversNeedExit` · `approval_no_exit` |
| A child made before approval is flagged | `TestChildBeforeApprovalFlagged` · `child_before_plan` |
| An approval with a place is one command | `TestApproveAndPlaceOneCommand` · `approve_place_atomic` |

**Fail closed (R33).** `claim` asks the focus through a hook that `app` wires; `app.New` refuses to start without it, and `claim.take` refuses rather than skip the arc checks (`TestArcHookRequired` · `arc_hook`).

**Races.** A focus change and a claim meet under the workspace lock: a claim that commits first is a holder and hears the pause; one that comes second is refused. The soak races both orders.

## 5. Budgets

Every figure here is inferred, not run, and the arcs contract measures it at the write limits in 2d's four texts. **Arcs add no never-cut part:** the snapshot's floor has one byte of margin beside slice 3's claims block (RA3-G1), so every arc part sits on the cut side.

| Response | Budget | How it holds |
|---|---|---|
| `focus.get` | 8 KB | 50 arcs at about 150 bytes each; computed counts cut first |
| The digest's focus line | 200 bytes, cut side | Arcs named by key; a count past five |
| A child's arc block in `snapshot.get` | About 300 bytes, cut side | The arc's key and goal line, its no-gos (cut to 120 bytes), this ticket's done_when, its focus place; cut whole, then the agent reads the arc's own snapshot |
| An arc's `rollup` | About 600 bytes, cut side | Counts by state; 5 blocked children, then a count |
| A `connection.list` row | 405 bytes measured with six permissions (R182); about 413 with slice 3's `claim` (`,"claim"`, 8 bytes); about 428 with the arcs permission, at any of its levels | A row holds at most one of `arcs`, `arcs_propose` and `arcs_approve`; the widest, `,"arcs_propose"` or `,"arcs_approve"`, adds 15 bytes, so edit and approve does not grow the row. Measured again by R181's method, and `ConnectionRowMax` becomes that measurement |
| A board card | Slice 3's measured budget (R184's ruling 22), plus about 40 bytes | The arc's key (up to 31 bytes) and `paused`; raised by what keeps 61 title characters, by ruling 22's method |
| A board column | About 12 bytes more | `paused`, a count |
| `ready_for=me` rows | `why` within 434 bytes (R182) | The focus place fits inside `why` |
| `focus.changed` | 2 KB | Changes by key; 20, then a count |
| A pause notice | Slice 3's notice size | "PA-30 paused: finish this step, then hand off" is about 50 bytes |
| Refusals | 1.5 KB | `wip_limit_reached` names the arc, the reason and `who_can`; `focus_invalid` one violation per arc |

## 6. UI

The pages in `docs/design/arcs/` are the layout spec, in the blend: the build follows them side by side, with `blend.css`'s tokens and `arcs.css`'s components moved into the kit.

| Screen | Route | Pages | What it holds |
|---|---|---|---|
| Arcs | `/w/:ws/arcs` | `arcs.html` | The release and its date; the Capacity meter (at work, finishing, free); Now, Next, Paused, Later folded; agents against at least; ideas in a quiet list; other workspaces read only; *Change focus…*; a waiting proposal's banner |
| Change focus | `/w/:ws/arcs/focus` | `focus-change.html`, with `?s=pause` and `?s=pause-except` | The draft: 2d's `Reorder` with Alt+↑ and Alt+↓, at least and at most, Hold, Capacity and arcs in Now; the pause dialog listing the smaller arcs, each ticked; *Before you save* from `focus.validate` |
| Focus proposal | `/w/:ws/arcs/focus?proposal=PA-P9` | `focus-proposal.html` | 2d's `Diff`; *Approve*, *Deny* with a reason, *Copy into my draft* |
| New arc | `/w/:ws/arcs/new` | `new-arc.html` | The brief's sections |
| The arc page | The ticket route, laid out for type `arc` | `arc-shaping.html`, `arc-building.html`, `arc-checking.html`, `arc-parent.html` | State steps, the rollup, uphill or downhill, quiet, the focus place; an agent's approval with the agent and its session (BAT-D44); *Send back to shaping…* in Building and *Reopen…* once accepted, each asking a reason, as `arc-steps-compare.html`'s row 3 draws them; no Design row until BAT-19 |
| Plan review | The arc page in Plan review | `plan-review.html`, `plan-review-phone.html` | What approving does first; *Approve plan*, *Send back…* (words verbatim); *Then put it in* at edit level |
| Needs me | `/` | `needs-me-phone.html` | Arc rows under Approve, Decide, Answer, Check and FYI; children's noise stays on the arc page |
| Arc steps | The workflow editor's tab | `arc-steps-compare.html` (B) | The arc workflow on a tab of its own; the board's "n paused" heads and phone state tabs |
| Team | `/team` | `team-arcs-permission.html` for the levels; `Grid.tsx` for the place | The Arcs column (section 4), its cell's control offering Edit and approve for agents only; the member dialog's None, Propose only or Edit |
| The app bar | `AppBar.tsx` | Every page's bar | *Arcs* after *Decide*, a workspace page as *Board* is |
| The board | As built | `arc-steps-compare.html`'s board | The card's arc key, *Lanes: arc*, "paused" in words |

Every page uses 44-pixel targets and theme tokens; focus returns after each dialog; axe checks each page. **Acceptance includes the screenshot pass:** each screen and dialog full, empty and refused, at 1280×800 and 390×844 in Chromium and at 1280×800 in WebKit, in both themes, then the critic loop on the owner's lenses, at most 3 rounds.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`).

| Acceptance fact | Test · guard |
|---|---|
| **An arc goes from idea to done.** lead files PA-40 and presses *Shape this*; plan-1 claims it outside Now and writes the plan; rev-1 reviews it READY; lead approves with *Now #2*; plan-1 makes 7 children and parks the arc; impl-1 and impl-2 build them in focus order; plan-1 moves the arc to Checking; rev-1 reviews; lead accepts | `TestArcIdeaToDone` · `approve_place_atomic`, `children_open` |
| **A pause holds work without breaking it.** impl-1 holds PA-31 under PA-30; lead pauses PA-30 with PA-38 excepted; impl-1 hears it, finishes, hands off; impl-2's claim under PA-30 is refused `paused`, under PA-38 it succeeds; on resume PA-31 leads the unheld group | `TestPauseHoldsWork` · `pause_notice`, `pause_exception`, `arc_paused_refuses` |
| **Sharing agents in Now.** With Capacity 3 and PA-20 at least 1, impl-3's claim on PA-10 is refused `reserved`, naming PA-20 | `TestAtLeastReserves` · `arc_minimum` |
| **The focus by proposal.** coord-1 at propose only dry-runs, proposes, and is refused saving directly; lead approves the identical body | `TestAgentProposesFocus` · `focus_propose_only`, `proposal_mismatch` |

**Golden sizes** cover section 5's rows. **The soak** races focus changes against claims, takeovers and hand-offs, running section 3's checks each round.

**Upgrade** (`TestUpgradeFromSlice3World`, both engines), from a fixture made at slice 3's confirmed commit by `scripts/make-upgrade-fixture.sh`: the migrations apply with no event; with no focus, every ticket is loose work in Now and each agent's `ready_for=me` is unchanged; no arc is invented; members read none and admins edit; connections keep their permissions; a workspace whose config already names a type `arc` keeps its tickets as they are (ruling 9).

**Playwright** (prefix `a`, R84c's rule of a range per step): `a01-arcs`, `a02-focus-change`, `a03-pause-dialog`, `a04-focus-proposal`, `a05-new-arc`, `a06-plan-review`, `a07-plan-review-phone`, `a08-arc-building-checking`, `a09-arc-steps-board`, `a10-team-arcs`.

## 8. The demo

`demo/arcs.sh [--engine sqlite|postgres] [--keep]`, set up as slice 3's, with `lead`, `pat` (a member), `plan-1`, `rev-1`, `impl-1`, `impl-2`, `impl-3` and `coord-1`. Each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | lead gives pat the arcs permission at edit; `coord-1` gets `arcs_propose` | `member.updated`; confirm lists the power |
| 2 | lead files PA-40 and presses *Shape this*; `impl-1` files an idea | PA-40 in the planners' ready list; the idea in no Needs me |
| 3 | `plan-1` claims PA-40, outside Now; writes items; `rev-1` reviews; `plan-1` submits | Counted in Capacity; one *Approve* row |
| 4 | pat approves with *Now #2* | One command: `ticket.transitioned`, `focus.changed` |
| 5 | `plan-1` makes 7 children and parks PA-40 | Children under PA-40; the arc parked on them |
| 6 | `impl-1` and `impl-2` read `ready_for=me` | Now's work in rank order; Next's absent |
| 7 | `plan-1` tries *Send back to shaping* on PA-40; lead sends it back, first with no reason, then with one; `impl-1` reads `ready_for=me`; `plan-1` resubmits and pat approves | `human_only`, then `required_fields_missing` (`reason`); PA-40's tickets absent, then back at Now #2 |
| 8 | `coord-1` proposes at least 2 on PA-20, then changes the focus directly | A proposal; `arcs_permission_required` |
| 9 | lead approves; `impl-3` claims under PA-10 | `wip_limit_reached`, `reserved`, naming PA-20 |
| 10 | lead pauses PA-30 with PA-38 excepted | A notice to the holder; `paused` refusal; PA-38 still offered; "1 paused" on the column |
| 11 | `plan-1` moves PA-40 to Checking early; then once children are done; `rev-1` reviews; lead accepts; lead reopens PA-40 with a reason and accepts again; `audit verify` | `children_open`, then Done; Building with its tickets as they were, at the top of Next (R188), then Done; "demo passed" |

`--keep` leaves a waiting focus proposal and a paused arc with an exception.

## 9. README

The README's status names the arcs step. New sections cover arcs and the focus in plain words; filing, shaping, approving and accepting; Change focus, Hold and the pause dialog; the arcs permission for people and agents; `baton call focus.get` and `focus.change`; and upgrading: back up, `migrate --plan`, `migrate`, `audit verify`.

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `ticket`, `claim`'s arc hook, `identity`, `digest`, `cli`, `client`, `app`, `apitest`; a new `internal/focus`; the migrations; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** specs, types, codes, the hooks as fail-closed stubs, the migrations and pins, and section 5's measurements: the connection row with eight permissions, the card, the arc block, `focus.get` at its limits. **Then** the focus, the arc type, refusals, notices, the rollup and their tests |
| **B3 Integration** | `internal/workflow` (the arc workflow), `workspace`, `check`; `upgrade_test.go`, `testdata/`; `scripts/`; `tools/soak`; `demo/arcs.sh`; `README.md`; the results | After the contract: validation, checks, fixture and upgrade test. After B1: soak, demo, integration run, results |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// focus (B1): pure, beside its command.
type Focus struct { Version int64; Release *Release; Capacity, NowMax int; Now, Next []Place; Paused []Pause; LooseAt int }
type Place struct { Arc string; AtLeast, AtMost int }
type Pause struct { Arc string; Except []string }
func Validate(f Focus, arcs map[string]ArcRef) (problems, warnings []problem.Violation)
func Where(f Focus, nearest string) (section string, rank int) // now, next, paused, later, loose
// claim (slice 3) gains, wired by app; fail closed.
func UseArcLimits(check func(c *core.Cmd, t *ticket.Ref, who core.Caller) *problem.Problem)
// ticket (B1): computed on read.
func NearestArc(ctx context.Context, q store.Queryer, ws int64, key string) (string, error)
```

**New edges:** `focus → ticket, workflow`; `claim` reaches the focus only through `app`'s hook.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| At least idles agents while a reserved arc has nothing ready | Only arcs with ready work reserve places (ruling 7); a warning names an arc in Now with no ready work |
| The nearest arc slows ready lists at 2,000 tickets | Measured at the contract; stored with a backfill only if over budget (ruling 8) |
| A focus change races claims | The workspace lock; the soak races both orders |
| An operator's workspace already uses the type `arc` | `arc_type` (ruling 9); the upgrade test covers it |
| Slice 3 slips or changes its claims | Nothing of arcs is built before slice 3 is confirmed; the contract re-anchors on it |
| The card's budget | Measured with the arc key at the contract, by R184's ruling 22's method |

B1's contract is the critical path. **Cut lines, in order:**

1. Arcs across workspaces (the read-only panel).
2. The release's line of facts per arc.
3. *Lanes: arc*.
4. `focus.validate`'s effects beyond counts.
5. WebKit runs of the new specs.

## 12. Rulings needed

Each has the default this plan builds.

1. **Re-anchor (as R56).** B1 first reconciles with slice 3's results and code at its confirmed commit, pins its migrations and measures section 5.
2. **Order.** Arcs follow slice 3 (R185, R187) and are built without design documents, which come right after arcs (BAT-D37); the arc page's Design row waits for BAT-19.
3. **No never-cut part.** Every arc part in the snapshot and the digest is on the cut side (RA3-G1).
4. **The focus is a document of its own,** versioned apart from config and changed by `focus.change`. *Why:* `config.change` is a floor-only admin save, while an agent at edit level changes the focus (BAT-D12), and frequent focus edits would leave workflow drafts and proposals stale.
5. **Capacity is the focus's.** With no focus set, slice 3's `limits.workspace` reads as Capacity; from the first focus version, `config.change` refuses `limits.workspace` with a `fix_call` to `focus.change`. Role and agent limits stay in config.
6. **The arcs permission on Team's grid** is one column whose cell opens None, Propose only, Edit and, for agents, Edit and approve (BAT-D41, BAT-D44). An agent's level is one of three connection permissions, `arcs_propose`, `arcs` and `arcs_approve`, at most one held, with no coupling to `propose`; a person's is `membership.arcs`, which has no edit and approve. *Why not the alternatives:* the existing `propose` also proposes other admin operations, and a column per level would let a row hold two levels at once.
7. **At least's reserve.** A claim is refused `reserved` when the places left would not cover the at least of every other arc in Now that has ready work and fewer holders than its at least. Rank decides the rest.
8. **The nearest arc** is computed on read from parent links, and stored only if computing it on read takes `board.get` or `ready_for=me` at 2,000 tickets over its budget (R184's ruling 17's pattern).
9. **The type's name.** `arc_type` names the arc type, `arc` when absent. Where a workspace already has tickets of type `arc`, the upgrade sets `arc_type` to the first free of `arc-2`, `arc-3` and so on, and its tickets stay as they are (R147).
10. **Codes:** `422 focus_invalid`, `arc_state_not_initial`; `409 children_open`; `403 arcs_permission_required`; `wip_limit_reached` with `scope: arc` and the reasons `paused`, `full`, `reserved` and `not_in_now`.
11. **A closed arc** reads as gone from the focus; nothing writes for it. The next focus change drops it.
12. **Playwright** takes `a01` to `a10` (the coordinator's answer); the list of ranges records it.

**The owner's answers in R187,** each as the pages draw it; [the record](../design/arcs/revision-r135.md) names each one's pictures and commit:

1. **BAT-D35:** a smaller arc kept running sits where its parent was in Now, until the parent is back.
2. **BAT-D36:** making an approved plan's tickets is planner work wherever the arc sits; it counts against Capacity and pauses with planner work, like shaping.
3. **BAT-D37:** design documents are built right after arcs; until they are, this plan leaves the Design row out.
4. **BAT-D38:** at least is set on each arc only, 1 when the arc enters Now; there is no workspace-wide value.
5. **BAT-D39:** a pause is Hold only; slice 3's *Take over* and *Break claim* cover an emergency.
6. **BAT-D40:** a workspace admin gives and removes the arcs permission, and holds it at edit.
7. **BAT-D41 and BAT-D44:** the levels and what each allows, in section 4 and ruling 6.
