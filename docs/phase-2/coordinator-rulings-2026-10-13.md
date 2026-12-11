# Coordinator rulings, 2026-10-13 (R82 to R86)

**Summary.** During the CPU hold on the night of 2026-10-12, read-only reviewers produced five documents:
- the [cross-plan consistency review](plan-consistency-review.md): X-01 to X-42;
- the [slice 2c plan review](slice-2c-plan-review.md): P-01 to P-32;
- the [static security review of the follow-up](followup-static-review.md): S-01 to S-23;
- the [duplicates design](duplicates-and-related-design.md): O10;
- the [agent tracking evaluation](agent-tracking-evaluation.md): O11.

This page rules on all of them at once.

**The rule for every finding not named below:** it is accepted with the change its reviewer recommends, and the slice that owns it applies it. A finding about the slice 2b follow-up is applied in that slice's fix round. A finding about a later slice is applied at that slice's contract step, which reads this page with its plan (R56's re-anchoring). Where a finding and an earlier ruling disagree, the ruling below decides.

- **Status:** written by the coordinator; the advisor checked it on 2026-10-13, before the follow-up's fix round and 2c's build. Its first check sharpened R82f and added R87.
- **Owner decisions touched:** none is reversed. O10 and O11 stay open for the owner; X-03 adds a note to O8.

## R82. The slice 2b follow-up (its fix round)

The paused live review checks every S finding by running it. The fix round applies these whether or not the review reports them.

| # | Ruling |
|---|---|
| R82a | **S-01: a `machine.add` proposal may name only the proposer's own principal.** Any other agent is refused with `not_proposable`, mirroring the grant rule. A cross-agent machine needs a human, or a grant naming that agent. |
| R82b | **S-05: floor-lowering config changes are not proposable.** `config.change` proposals are refused `not_proposable` when they would do any of these: remove a `human_only` edge; widen `answerable_by` to agents; turn off `answers_need_web`; turn on `provisioning_grants`; loosen any decision kind's authority. A human still makes such changes directly on the web. This is the review's simpler alternative, and it keeps the floor out of reach of any agent-written body. |
| R82c | **S-11: ruling 9 stands.** No grant gives `propose` or `provision`. The code, plan sections 2 and 4, and the grants page are corrected to match. |
| R82d | **S-04: narrowing a machine's scopes ends that machine's live sessions in the same command** (their notice says why). Widening takes effect at the next session start. |
| R82e | **S-10: `provision` and `propose` start unticked on the request card,** with warning ticks enforced by the server, as `decide` already is. |
| R82f | **F1: `enrolment.request` without an `Origin` header is accepted,** since command-line clients send none. One with an `Origin` that does not match is still refused, so a cross-site page cannot file requests from a visitor's browser to fill the throttle or the pending cap (S-08). The CLI stops sending its workaround `Origin`, which also fixes F1's loopback-alias case. `auth.login` keeps the full check. Tests: no `Origin` accepted, a foreign `Origin` refused, and `auth.login` unchanged. |
| R82g | **F2 and X-12: every event of an approved command carries `proposal` and `proposed_by`,** stamped by core. `audit verify` checks it alongside `proposal.approved`. |

## R83. Slice 2c (folded in before its build)

| # | Ruling |
|---|---|
| R83a | **P-01 to P-03, the blockers, are accepted as the review wrote them:**
- a ticket wait on a closed target is created satisfied, and its reopen is checked at stage 10 against the open-wait index;
- the approval-wait audit check counts only entries after 08006's baseline;
- Check rows never cross workspaces: each source is filtered to the viewer's memberships, and security events show only agents the human is responsible for in workspaces they share. |
| R83b | **P-17 and R61: plan for a never-cut cap of 14 KB.** The contract step still measures. If 14 KB is needed, it goes into design.md's "Changes since approval" and owner-sync as a reversible default, and `budget=`'s floor moves with it (X-42). |
| R83c | **P-19 and X-09: R64 stands.** There is no one-tap approval; section 6's "in one tap through `MoveFlow`" is struck. An approval wait's detail is the ticket page, with the human-only move dialog. |
| R83d | **P-20 and X-08: one count in the app bar.** It counts Needs me's action sections, with enrolment requests and proposals always included, plus unacknowledged Check rows. FYI is not counted. 2c's cut line for requests in Approve is removed, and slice 3's bell shares this count. R63 is amended to say so. |
| R83e | **P-16 and X-10: read markers have separate scopes** (`workspace`, `ticket`, `fyi`, `check`, `notify`), declared in 08005. |
| R83f | **P-22: 2c re-anchors on the newest confirmed commit,** which will be the polish batch's. It also reads the follow-up's confirmed commit for the server. |
| R83g | **O11's F1 and F2 join 2c:**
- F1: items gain `done_when` and `touched_seq`; an identical open item is returned, not duplicated; closing a ticket drops its open items, and a reopen restores them;
- F2: the `no_open` items guard gets an `unverified` mode.
Both sit on the cut list after FYI. The seed changes reach new workspaces only. The owner's demo gets them through a workflow proposal the owner approves (O4). |
| R83h | **X-04: in 2c only humans close an external wait by hand.** The GitHub step's integration closes waits only through inbound events, never by hand. Other agents never close them. |

## R84. The order of builds and the numbers they share

| # | Ruling |
|---|---|
| R84a | **The default order** is: the follow-up; the polish batch; 2c; the **find step (O10)**; the GitHub step; 2d; then slices 3, 4 and 5. The find step's place is the owner's call under O10; this is the default until they answer. |
| R84b | **X-13: migration ranges.**

| Step | Range |
|---|---|
| 2c | 08000 to 08006 |
| The find step | 08100 to 08199 |
| GitHub | 09000 to 09004, amended in place for R78 and X-02 |
| 2d | 10000 onwards |
| Slice 3 | 11000 onwards |
| Slice 4 | 12000 onwards |
| Slice 5 | 13000 onwards | |
| R84c | **X-36: Playwright numbers.** The polish batch uses `p01` onwards, 2c `47` to `54`, the find step `55` to `59`, the GitHub step `60` to `67`, 2d `68` to `75`, slice 4 `76` to `83` and slice 5 `84` to `91`. Slice 3 takes the numbers its plan lists. |
| R84d | **X-17 and X-18: measure the shared budgets at every contract from 2c on:** the 360-byte board card (with a ledger in C2), the never-cut set, and O1's 14 KiB core tool list. The cap never rises without an owner-sync row. |

## R85. The GitHub step and slice 3

| # | Ruling |
|---|---|
| R85a | **X-02: `inbound_ref` is keyed (ws, integration_id, ref, event, source)** from 09001 onwards. Slice 5 reuses that key and does not rekey it. |
| R85b | **X-03: a rule never moves a ticket an agent holds.** Once slice 3's leases exist, a rule that matches a held ticket becomes a notice to the holder ("PR 88 opened: move PA-42 to in-review"), who makes the move, plus a Check row if it is not made within the rule's window. Unheld tickets still move directly. `config.validate` warns about rules from active states. The limit is noted under O8 for the owner. |
| R85c | **X-01: in slice 3, `write` implies `claim`,** read at authorisation time, so no stored scope is rewritten and existing machines keep working after the upgrade. `claim` is listed beside `write` on the forms, in requests and in grants. |
| R85d | **X-21: slice 3 updates the earlier demos and specs to claim first,** so `check-all` keeps running every demo on the current build. |

## R86. The polish batch

- **X-20: the F04 fix writes the new C4 arithmetic** into the audit's results, and the one-screen test (S8) with 200 entries stays green.
- **X-07's server halves go to 2d,** which builds `workflow.Diff`; `/p/:key` stays the one detail page for a proposal.
- **X-35: "Others may answer" keeps one control,** the follow-up's Config switch. 2d's Authority tab shows it read-only.

## R87. What the first draft left implicit

- **O11's remaining features go to their slices:**
  - F3 and F4 to 2d: `item.settle` with the `settle_items` guard, and the caller's items first in the snapshot and digest;
  - F5 and F6 to slice 3: the `items_behind` flag, orphaned items, item notices, `snapshot.get?since_seq` and `item.cues`;
  - F7 to slice 4: templates with done criteria;
  - F8 to slice 5: `baton todo`, the markdown import, and the MCP `work` group.
  The experiment waits for the owner's budget under O11.
- **R85c changes design 6's scope model** (`write` implies `claim`). Slice 3's contract records it in design.md's "Changes since approval", as R61 is recorded at 2c's.
- **The find step (O10) gets a 12-section plan before it is built.** A planner writes it after 2c is confirmed, from the design, re-anchored on 2c's code. The design alone is not a build plan.

## R88. The follow-up's narrow round (2026-10-13, advisor checked)

The follow-up's confirmation was clean on every product path. The one blocker was `web/e2e/zz-screens.spec.ts`, which the fix round's r-19 made stale. As with R59, one narrow round runs, then one re-confirmation. (Its stop condition was superseded by R90.)

- **The screenshot spec** handles the new "Discard your text?" dialog and captures it as a state. `npm run e2e:screens` runs again, and the results list an image for each of R53's states, including expired, and for the editor in the summary, move, raise and amend forms.
- **The confirmer's minor gaps:**
  - add the `propose_scope` guard-case line;
  - add a test for the `ratification_blocks` clause of `workflow.FloorChanges`;
  - make `TestGrantNeverGivesPropose` reach the grant rule itself, not the schema;
  - extend `TestOthersMayAnswerSetting` to `final`, `ratify` and `override`;
  - have `TestAgentCannotApproveWithProposal/agent` expect `human_only` exactly;
  - refresh the soak's round numbers, and fix the test-name line.
- **Operators and proposals (the contract's open item):** an operator in a web session may read (`proposal.get`, `proposal.list`) and deny any proposal in any workspace, as operators act at instance level. Test `TestOperatorReadsAndDeniesAnyProposal`, with a guard. This is the round's only product change.

## R90. Failure triage replaces the one-fix-round stop (2026-10-13, the owner's direction)

The rule "a slice stops if its confirmation still shows a blocker after one fix round" was the coordinator's own, written into the overnight safety check on 2026-10-11, and wrongly attributed to the owner. The owner rejected it: a failing tool should not reject everything, the tool should be fixed too, and failures should be evaluated properly.

**Triage.** Every failed check gets a short record in its slice's results: what failed, its kind, the evidence, the fix, and the re-run that proved it. There are four kinds:

| Kind | What happens |
|---|---|
| **Product defect:** Baton behaves wrongly | It is fixed, with a test that fails without the fix and a guard case |
| **Tooling defect:** a test, spec, harness, script or fixture is wrong or stale | The tool is fixed and the checks that depend on it are re-run. A product change is not required |
| **Environment:** a usage limit, a CPU hold, a busy port, a flaky machine | Wait or retry. A failure that recurs is investigated as a possible product or tooling defect, never ignored or quarantined silently |
| **Plan or ruling gap:** the plan is ambiguous or contradicts itself | The coordinator rules on it (advisor checked) and the fixer applies the ruling |

**Rounds.** After a fix round, a fresh agent confirms again. Rounds continue while each one makes progress. A slice stops for the owner only when:
- the same root cause survives two fix attempts;
- a fix would change an owner decision;
- there is a security or data-loss risk to the owner's live data;
- the decision is genuinely the owner's.

**Fixing the tool behind R59 and R88.** `scripts/check-all.sh` runs the on-demand screenshot projects (`npm run e2e:screens`) as their own step on SQLite, counted apart from the default Playwright run. A UI change that makes the screenshot spec stale then fails the builder's own `check-all`, not the confirmer's. The next build to touch `scripts/` does it, which is the polish batch's round 0. The confirmer prompts keep running the screens projects as well.

## R91. "Send now" (the owner's request, 2026-10-13)

The shared send bar's 10-second undo (R47) gains a **Send now** button beside *Undo* while the countdown runs. Pressing Cmd or Ctrl+Enter again during the countdown does the same. It applies wherever the send bar appears: decision cards, batch mode, `/approve` and proposal cards. The button sends at once and skips the rest of the undo window.

**Tests:** a Vitest unit test that Send now sends exactly once and cancels the timer, and a Playwright step in the polish batch's specs (`p01` onwards). The screenshot pass captures the countdown with both buttons. It is built in the polish batch's round 0.

## R92. One clear primary action on approval cards (the owner's finding, 2026-10-13)

On `/approve`, the owner found the Approve and Deny choice buttons confusing next to a second **Approve** in the send bar at the bottom right. The same pattern is on proposal cards and the Approve tab's cards.

**Rule:** a card has exactly one primary action, and no two controls on it carry the same label. Approving is a single primary *Approve* in the send bar, with its undo and R91's *Send now*. *Deny…* is a secondary action that asks for the reason, then sends through the same bar labelled *Deny*. Narrowing stays a set of inline controls above them.

The polish batch's round 0 applies this, and the critics check it by name on every card with a send bar: decisions, approvals, proposals and batches. Decision cards keep their option-then-Send pattern, since choosing an option is not the same as sending.

## R93. Agents told of answers without polling (the owner's question, 2026-10-13)

The server already pushes answers to an agent through a held request. `event.read` with `wait` (up to 600 s) and `until=match` holds the agent's request open on the server and returns the moment a matching event commits. A decision answer arrives within 2 s (S6), verbatim (A9). Only a harness can wake an idle agent, and harnesses wake an agent when a background command finishes. So Baton adds one command for that:

- **`baton wait`** (the CLI, built in 2c by B3) blocks until something the agent cares about happens, then prints it and exits 0. It is given one of:
  - `--decision KEY`: its answer or any state change;
  - `--addressed-to-me`: 2c's audience feed;
  - `--ticket KEY`: a move or a wait closing.
  
  It chains long-polls past 600 s from a saved cursor, so a restart misses nothing, and exits 3 on `--timeout`. Run in the background, its exit is the ping. 2c's README shows the pattern for Claude Code (a background task or Monitor) and for a plain shell loop.
- **Later layers, already planned:**
  - slice 3: notices on every response to the agent's session, and SSE;
  - 2d: the session-start digest, for an agent that restarts;
  - slice 5: the MCP bridge adding pending notices to the next tool result, a `wait` tool in the `decisions` group, and outgoing webhooks for harnesses that accept them.
- **Tests:** `TestWaitReturnsOnAnswer` (exits within 2 s of a human's answer, the text verbatim) and `TestWaitResumesFromCursor` (an answer committed while no wait was running is reported at once), with a guard each.

## R94. Asking an agent, and describing a new ticket (the owner's findings while dogfooding, 2026-10-13)

The owner tried to ask the coordinator agent a question. They created PA-7, then used *Ask for a decision*. The raise form addressed PA-D2 to `role:owner`, which is the owner, as a human-only *scope* decision, so it came back to them to answer, and no agent could. They also found that *New ticket* has only a title, a type and a priority: no description, and no formatting.

The polish batch's round 0 fixes both, before any other priority-2 item:

- **Ask a question is the obvious way to ask anyone, agents included.**
  - The ticket page gets a visible **Ask…** action that opens the composer's question entry with an addressee picker. It lists members, agents with a badge, roles and "any human".
  - The asker cannot address it to themselves.
  - The addressee answers with an answer entry.
- **The raise form makes the addressee an explicit choice.**
  - It has no silent default.
  - It warns, in words, when the request would come back to the asker ("This goes to you, as role owner").
  - When an agent is chosen, it offers only the kinds that agent may answer, says whether its machine holds `decide`, and explains a human-only kind instead of letting it be sent to an agent.
  - The form says, in one line each, how a question differs from a decision: a question asks for information, a decision chooses between options.
- **New ticket gains Goal and Description (audit F05).** The description uses the shared `MarkdownEditor` (R52) with its formatting toolbar. Both are sent as `summary` in `ticket.create`. A ticket can now be described when it is created, and moved to *ready* without being reopened.
- **Critics:** the workflows lens walks these tasks by name, among them "ask an agent a question on a ticket and see its answer", "raise a decision to an agent", and "create a described ticket and move it to ready".

## R95. Agents ask for permissions, and the decide tick reads as a confirmation (the owner, 2026-10-13)

**(a) The decide confirmation.** Ticking *decide* on a machine shows a second tick: "Its agent may answer the decisions its roles cover." The owner read it as a second permission. It is not. It is the confirmation the server requires before an agent gains `decide` (R82e's pattern). Human-only kinds stay refused whatever it says. The polish batch rewords it as a confirmation directly under *decide*, in the warning tone: "I understand: with decide, coordinator may answer the decisions its roles cover. Decisions only humans may answer stay refused." The same applies on the request card and in grants.

**(b) Agents ask for a permission, and the human is alerted.** Today an agent refused with `403 scope_missing` can only be told to ask its responsible human, and asking through a proposal needs the `propose` scope it may not hold. So:
- **Scope requests.** Any agent session may make one kind of request without `propose`: `scope.request`, which asks to add named scopes to **its own machine**. Never another machine, and never `provision`. It is an inert proposal of `machine.update` with the agent's reason, approved only by a human admin on the web (the floor), exactly as a proposal is. One request can be pending per machine.
- **`scope_missing` carries the fix.** The refusal gains a `fix_call` to `scope.request` naming the missing scope, so an agent asks in one step.
- **The human is alerted.**
  - The request appears under *Approve*, counted in the app bar (R83d).
  - It also appears as a live toast on any open page ("coordinator asks for decide on coordinator-mac · Review"), from the workspace feed.
  - It joins slice 3's notification bell and notices when those exist.
- **After approval,** the agent's next response carries a notice to restart its session, because widening takes effect at the next session start (R82d).
- **Where:** it is built in the proposals step (BAT-4), with workspace proposals and the workspace grant, after the polish batch. The wording fix in (a) is the polish batch's.

### R95(a), revised after the owner's follow-up the same day

The owner asked whether the second tick should be a confirmation at all, or something better. It should not be a second checkbox: it looks like a second permission and adds a click to every grant. Instead:
- **Each scope says what it does,** always visible, as helper text under its checkbox. For example, under *decide*: "Answers the decisions its roles cover; decisions only humans may answer stay refused."
- **Adding a powerful scope confirms once, at Save.** When a change adds `decide`, `propose` or `provision`, *Save* opens one short confirmation in the kit's Dialog. It lists each added power in plain words, with *Give these permissions* as the primary action and *Cancel*. That dialog is what sends the server's confirmation flag; the server still refuses without it.
- **The /approve request card keeps its warning ticks.** Each records a different thing the approver checked (a new address, a label in use, a new agent), and R53 requires them. The decide tick there becomes the same consequence text, confirmed by the card's single primary action (R92).

### R93, extended after the owner's question the same day

`baton wait --addressed-to-me` watches **every workspace the session acts in**, not one. It covers events stamped with the agent as audience (2c's `event_audience`): tickets assigned to it, questions and decisions addressed to it or its role, waits it owes, and changes on tickets it is assigned to. Slice 3 adds the tickets it holds, and slice 5 the tickets it watches. The coordinator's own watcher switches to it when 2c lands.

### R93, settled with the owner (2026-10-13): two levels of listening

The owner: "a global listen is good to have, especially for you and me, but a specialized listen/wait is also good for general use so AIs don't get overwhelmed."

- **Focused, the default for agents.** `baton wait` with a filter: `--decision KEY`, `--ticket KEY`, or `--addressed-to-me`, which carries only what concerns the agent and is the default when no filter is given. It returns one event, or a small batch, and exits. An ordinary agent's context is never flooded.
- **Global, by choice.** `baton wait --all` wakes on any event in the chosen workspaces. It may narrow with `--types`, `--actor-kind human` and `--exclude-self`. It still returns compact one-line events, coalesced in up to 2 s batches of at most 20, then a count, so even a global listener stays within a bounded size per wake. It is meant for coordinators and humans. Its README section says when to use it.
- **For people,** the UI's live feed and slice 3's notification bell are the global view, and Needs me is the focused one.

Both are built in 2c by B3. Tests: `TestWaitAllCoalesces` (a burst of 50 events gives at most 20 lines plus a count), and `TestWaitDefaultIsAddressedToMe`.

## R96. An agent joins another workspace without a new machine (found while dogfooding, 2026-10-13)

To work in PA, BAT and a third workspace, the coordinator agent needed three enrolment requests, three machines, three configuration directories and three sessions, all on one Mac. An enrolment request always creates a machine, and `machine.update` changes scopes but not workspaces. That is clumsy for an agent, and it makes "Machines" read as if they were three computers (BAT-D2).

The proposals step adds **`access.request`**. An agent session asks for its own machine to be added to another workspace with a role, with the same inert-request rules as R95(b)'s `scope.request`. That workspace's admin approves it on the web (the floor). Approval adds the membership and the machine's workspace together, in one command. The agent's next session can then act in both workspaces, with one role per workspace as today. Enrolment requests stay for new machines. Tests and guards follow the proposals step's plan. The step's planner is told after its first draft.

## R97. "Agents", with their connections (the owner's answer to BAT-D2, 2026-10-13)

The admin page called *Machines* becomes **Agents**. It lists agents, and under each one its **connections**: one row per place the agent runs, showing the host label it reported, its workspaces, its permissions, when it was last seen, and how it came in (request, grant or added). Adding, approving and revoking happen there. The nav, headings, buttons, empty states and the request card say *connection* wherever they said *machine*. The polish batch's next fixer round does it, and the critics check the words. Whether the API follows is BAT-D3.

## R98. Agents and connections in the API, with no compatibility layer (the owner's answer to BAT-D4, 2026-10-13)

The owner chose A: the API speaks the page's words. They asked that we not write migrations or a legacy layer for data that only we have.

**Vocabulary, one set of words everywhere:**

| Word | What it is | API | Was |
|---|---|---|---|
| **Agent** | Who: one AI identity with a handle, a responsible human, and memberships (workspaces, each with a role) | \`/v1/agents/{handle}\`: \`agent.create\`, \`agent.list\`, \`agent.get\`, \`agent.disable\` | \`principal.*\` for principals of kind agent |
| **Connection** | Where an agent runs and signs in from: its own token, host label, workspaces and permissions. One agent can have several | \`/v1/agents/{handle}/connections/{id}\`: \`connection.add\`, \`connection.update\`, \`connection.revoke\`, \`connection.reissue_code\`; \`baton enroll\` keeps its name | \`machine.*\` |
| **Permissions** | What a connection may do: read, write, decide, propose, provision | The field stays \`scopes\`, the usual word for tokens | Shown as "Scopes" in the UI |

Humans and operators stay \`principal.*\`. Enrolment requests, proposals and grants name agents and connections in their fields and on their cards.

**No compatibility layer.**
- No old operation names are kept as aliases.
- No database migration is written, because table names are internal and unchanged.
- No code anywhere reads old event names.

Nothing outside Baton uses the API yet, so the old names are simply replaced.

**Existing history is rewritten once.** The owner's demo database and the upgrade-test fixtures hold events named \`machine.*\`, and the log is hash-chained. A one-off tool, \`scripts/oneoff/rename-machine-events\`, which is never built into the binary, renames those event types and payload keys and recomputes the chain. It is run like an upgrade:
1. back up the database;
2. run it on a copy first;
3. run \`audit verify\` on the result;
4. then run it on the demo itself.

It also regenerates the fixtures. This is acceptable only because the data is ours and nothing has been released. After release, history is never rewritten, and renames get compatibility instead.

**Where:** with the proposals step (BAT-4), which reworks this area anyway (R95, R96). The polish batch's UI words (R97) change in the same direction, and the UI says *Permissions*.

## R99. A decision card's details are prominent (the owner, 2026-10-13)

The owner nearly missed the context on BAT-D4: the details section was collapsed and its header plain. On decision cards and decision pages:
- the context section is **open by default** when it holds text, under a clear styled header ("Why this is asked", or the raiser's own heading);
- the explanations show under each option rather than behind a disclosure;
- they collapse only on a phone when longer than 6 lines, behind a "Show all" that keeps the first lines visible.

The polish batch applies it, and the critics check it by name.

## R100. Each people page says its reach (the owner's question, 2026-10-13)

The owner asked how *Principals* differs from *Members*, since both list the same two accounts. *Principals* is the operator's list of every account on the server, people and agents. *Members* is who belongs to one workspace, with each person's or agent's access and roles there. The pages did not say so.

The polish batch makes each one state its reach in its title and subtitle:
- **People and agents**: "Everyone with an account on this Baton server. Operators manage accounts here."
- **Members of Project A**: "Who works in this workspace, with their access and roles here."
- **Agents** (R97): "Agents in this workspace, and where each one runs."

Each row links to the others: a member's name opens their account, and an account lists its workspaces. The critics' coherency lens checks the three pages together.

## R101. One People page with filters, replacing Principals and Members (the owner, 2026-10-13; supersedes R100's split)

The owner asked whether Members should have filters to show everyone, or one project. Yes, and that removes the separate *Principals* page altogether.

- **One page, *People*** (`/people`, nav "People"). It has filters for:
  - **Workspace:** *All*, or one workspace;
  - **Kind:** *Everyone*, *People* or *Agents*;
  - a search by name or handle.
  
  The old routes redirect: `/admin/principals` goes to `/people`, and `/w/:ws/admin/members` to `/people?ws=<key>`.
- **What *All* shows depends on who is looking.** An operator sees every account on the server. Anyone else sees the members of the workspaces they belong to. Nobody sees a workspace they are not in.
- **Rows:**
  - with one workspace selected: access and roles there;
  - with *All*: the workspaces each person or agent is in, compactly.
  
  Agents show a count of their connections, linking to the *Agents* page.
- **Actions appear only where they apply.**
  - Account actions (disable, operator, reset a password) are for operators.
  - Membership actions (access, roles, add, remove) need a single workspace selected and the viewer to be its admin.
  - Every action keeps its floor and its confirmation.
- **The *Agents* page (R97, BAT-D2) stays,** with the same Workspace filter, and lists agents with their connections. The two pages link to each other.
- **Titles state their reach** (R100's wording): "People: everyone you share a workspace with" (operators: "everyone on this server"), and "Agents".
- **The API is unchanged.** The page combines `principal.list` for operators with `member.list` for each workspace.

The polish batch builds it. The critics walk it as the owner, an admin of one workspace, and a viewer.

## R102. One Team page, scoped by the workspace switcher (the owner's answer to BAT-D5, 2026-10-13; supersedes R100, R101 and R97's separate page)

- **Team** (`/team`, nav "Team") replaces *Principals*, *Members* and *Machines*. Old routes redirect.
  - People and agents are listed together. Agents carry a badge, and an agent's row expands to its connections: where it runs, its workspaces, its permissions, when it was last seen, and how it came in. Connection actions sit there.
  - The filter chips are *Everyone*, *People*, *Agents* and *Pending*, with a search.
- **Scope comes from the workspace switcher,** the dropdown at the top left of the app bar: compact on a phone (F06), and showing "PA · Project A" on a ticket. It gains **All workspaces**, which Team, Decide and the board's cross-workspace views honour. What *All* shows depends on the viewer: an operator sees every account, anyone else the members of their workspaces.
- **Waiting for you,** at the top of Team: pending invitations, enrolment requests, and agents' access and permission requests (R95, R96), each with its approve card (R92, R53).
- **Server admin** (`/admin`, operators only) holds the account-level tools: disabling an account, resetting a password, the operator flag, workspaces, and creating a workspace. Team links there from an account.
- Actions appear only where they apply, with their floor and confirmations (R95(a) revised). The API is unchanged here; R98's API rename comes with the proposals step.

The polish batch builds it. The critics walk it as an operator, a workspace admin and a viewer, on a phone and a desktop.

## R103. The proposals step's plan, accepted (2026-10-13, advisor checked)

[`proposals-step-plan.md`](proposals-step-plan.md) is accepted with its 12 rulings, except as changed here.

- **Migrations 07100 to 07199** (its ruling 1). The step lands before 2c, so its numbers sit below 2c's 08000 and above the released 07003. **R84b is amended:** the proposals step takes 07100 to 07199; 2c stays at 08000 to 08006, and the find step at 08100 onwards.
- **Playwright numbers.** The proposals step takes 92 to 96. **R84c is corrected:** slice 3 takes 100 to 109, since the numbers its plan lists collide with the GitHub step's and 2d's.
- **`scope.request` may also ask for `propose`** (ruling 7, changed). A request is inert until a human approves it on the web, and that approval is the floor, so asking costs nothing. `provision` still never comes through a request (R95(b)), and no grant gives `propose` (ruling 9).
- **R95(b)'s live toast is the plan's mechanism:** the Approve queue's 15-second read, plus a reload when a board, ticket or Decide feed that is already open sees the request. It does not open a long-poll of its own.
- **R102's Team page has a 'Waiting for you' slot,** which the polish batch builds with invitations and enrolment requests. This step adds scope and access requests to it.
- **R98's rename is a migration, not a hand-run tool (changed).** One Go migration, 07100, does it:
  1. drops the insert-only triggers on the event log;
  2. renames the `machine.*` event types and payload keys to the new words;
  3. recomputes the hash chain;
  4. reinstates the triggers.
  
  It runs under the instance lock like every migration. The upgrade tests from the slice 1, 2a, 2b and follow-up fixtures exercise it, so the fixtures themselves stay as their pinned commits wrote them. It reaches the owner's demo through the usual trial on a copy, the backup and `audit verify`.
  
  No aliases and no code reading old names remain afterwards. This is the owner's "just edit the database", done once and tested, rather than a separate unexercised tool. Breaking I1 once is recorded in design.md's "Changes since approval" at the contract step, with "after release, never again".

## R104. Answered decisions have a home (the owner, 2026-10-13)

The owner could not find their answered decisions: a decision that blocks no ticket appears on no board, and Decide lists only what is still waiting.
- **Decide gains a *Decided* tab:** recent answered, defaulted and withdrawn decisions, newest first, scoped by the workspace switcher, each showing its verbatim answer and who gave it, linking to its page. The polish batch builds it.
- **A decision page lists the tickets that mention it** when it blocks none, from the decision keys in their entries.
- **Process:** the coordinator raises each decision with `blocks` or a note on the ticket it concerns, so it shows where the work is.

## R105. A decision can be about a ticket without blocking it (the owner's question, 2026-10-13)

The owner looked for BAT-D1 and BAT-D4 on BAT-4 and found them only as keys inside a note. The ticket's decisions block shows only decisions that block the ticket, or that wrote decision entries onto it. A decision raised with no `blocks` writes no entry anywhere.

**Slice 2c** adds `about` to `decision.raise` and `decision.amend`: up to 20 tickets the decision concerns, with **no wait**. When it is answered, Baton writes the decision entry onto each of them, as it already does for blocked tickets. The decision is then listed in each ticket's decisions block as one in force, and in the ticket's entries. `about` and `blocks` may name the same ticket.

The raise form offers "About tickets" beside "Blocks". The test `TestDecisionAboutWritesEntries` asserts that an answer writes byte-identical entries onto each ticket it is about, and that no wait is created, with the guard `decision_about`. Until 2c, the coordinator uses `blocks` on the ticket's own ready state only when blocking is truly meant, and otherwise a note naming the decision keys.

## R106. Tickets that fall behind reality are flagged to their agent (the owner's question, 2026-10-13)

The owner asked how agents are reminded to move and update their tickets. The coordinator's own BAT tickets sat in backlog while their work went on, which is O11's top cause in action: nothing asks for an update at the moments that matter.

Baton already plans the *channels*: the 2d digest at session start, slice 3's notices on every response to an agent's session, staleness flags, and the hand-off required at `session.end`. This ruling adds the *signals*, a `behind` flag on a ticket with a reason. Baton computes it on read from facts it already holds:

| Reason | When | From |
|---|---|---|
| `working_unmoved` | The agent writes entries or edits the summary on a ticket in a backlog or ready state | 2d |
| `items_settled_unmoved` | Every item is done or dropped, but the ticket has not moved | 2d (O11 F1 to F3) |
| `handoff_unmoved` | A hand-off was written, but the ticket stays in an active state for more than 8 hours | 2d |
| `pr_merged_unmoved`, `pr_opened_unmoved` | A linked pull request merged or opened, but the ticket's state disagrees and no rule moved it | The GitHub step |
| `claimed_unmoved` | The agent holds the claim, but the ticket is not in an active state | Slice 3 |

**Where the flag shows:**
- The agent's digest lists its behind tickets first (2d).
- Its next response carries at most one notice, about the most behind ticket, with a ready-made `ticket.transition` fix_call (slice 3).
- The board marks the card "behind".
- After 24 hours, the responsible human gets a Check row.

**Tests:** `TestBehindReasons` (each reason appears, and clears when the ticket moves) and `TestOneBehindNoticePerResponse` (slice 3), with the guard `behind_flag`.

**For the coordinator now:** each safety check reconciles the BAT board with the real state of the work.

### R93, hardened after the coordinator's own watcher misbehaved (2026-10-13)

The coordinator's stand-in watcher (a script around `baton call event.read`) spun for hours. While the server was down from 16:25 to 19:12, the agent's sessions passed 30 minutes unseen and ended. Every read then failed at once with `401 session_ended`, and the script retried every 5 s. Two watchers made about 2,000 failed calls each, and the extra CPU blocked another session's timing run. `baton wait` (2c) must not repeat this:

- **A refusal that retrying cannot fix ends the wait.** `401 session_ended` or `token_revoked`, and any 4xx not marked `retryable`, ends the wait with exit 4 (authentication) or 2, printing the fix. It never loops.
- **A server that is down or restarting is retried with exponential backoff,** from 5 s doubling to 5 minutes, with jitter. Each attempt is logged on stderr, never stdout, so it never wakes the agent.
- **A held wait keeps its session seen.** A session holding an open `event.read` long-poll counts as seen. A wait running across the 30-minute unseen limit therefore does not end its own session while the server is up.

**Tests:**
- `TestWaitExitsOnSessionEnded`: one call, then exit 4;
- `TestWaitBacksOffWhenServerDown`: the attempts' spacing grows, and stays under a call per 5 s on average;
- `TestHeldPollKeepsSessionSeen`.

Each has a guard.

## R107. Decide opens where the work is (the owner, 2026-10-13)

The owner saw "Decide 1" in the app bar, then an empty Decide tab. The waiting item was under *Ratify*. The two tabs hold different work:
- **Decide:** questions waiting for the owner's answer;
- **Ratify:** answers someone else, usually an agent, already gave, which need the owner's sign-off before they count, so they can ratify or override.

The badge counted both while the page opened on the empty tab.

**Rules** (the polish batch, with R104's *Decided* tab):
- `/decide` opens on the first tab that holds items, in the order Decide, Ratify, Approve.
- Each tab shows its own count.
- The app-bar badge's tooltip breaks the count down ("1 to ratify").
- An empty tab names where the waiting work is ("Nothing to decide. 1 answer waits for your ratification →").
- Each tab starts with a one-line explanation of what it holds and what the owner's action does.

The critics' workflows lens walks "ratify an agent's answer from the badge" end to end.

## R108. A visual design direction, chosen by the owner (2026-10-13)

The owner asked for a general pass on readability, design and styling, "prettier and modern". That is taste, so the owner chooses.

1. **Three designers** each mock up one direction as static HTML on the local design site: board, ticket, a decision card on a phone, and the Team page, in both themes:
   - *Calm and precise*, in the Linear vein;
   - *Warm and friendly*;
   - *Crisp and technical*.
2. **The owner picks one** through a decision card in BAT, or a mix with a comment.
3. **The polish batch adopts it** through the kit's tokens and components: type scale, palette, spacing, radii, elevation and icons. The critics then judge it against the chosen mockups, not only against Linear and GitHub.

No product code changes until the choice is made.

## R109. The proposals-step review, the find plan and the rulings map (2026-10-13, advisor checked)

Three read-only documents came in during the crowd-rerun hold:
- [`proposals-step-review.md`](proposals-step-review.md): PS-01 to PS-33, with 6 blockers;
- [`find-step-plan.md`](find-step-plan.md);
- [`rulings-to-plans.md`](rulings-to-plans.md): 26 conflicts and 3 gaps.

### R109a. A correction to R103

R103 said the existing upgrade fixtures would exercise migration 07100. They do not (PS-11). No fixture from after the follow-up exists, and the 2b fixture's proposal, grant and enrolment-request tables are empty. So, before 07100 is written, the rename step's contract builds a fixture from 5d2272e, the follow-up's confirmed commit. It holds:
- every proposal shape, in every state;
- a grant with uses;
- enrolment requests in each state;
- connections with every scope.

An independent oracle states the expected rewrite.

### R109b. The rename becomes its own step, built first

The rename (R98, with migration 07100) and the proposals features have different risks. The rename is mostly mechanical plus one dangerous migration. The features add new floor paths. They become two steps:
1. **The rename step:** one or two builders, its own review and confirmation.
2. **The proposals step:** the features, built against the new names.

Build order (R84a, amended): polish, then rename, then proposals, then 2c, then find, then GitHub, then 2d, 3, 4 and 5. 2c re-anchors on whichever of these lands last (amending R83f and map #12).

### R109c. The review's findings

All six blockers and the should-fixes are accepted as the reviewer wrote them, with these sharpenings:
- **PS-02 is a general safety feature.** A migration can be marked *explicit*. `baton serve` refuses to start while an explicit migration is pending, and says to run `baton migrate`. Only `baton migrate` applies it. This protects every future risky migration and the owner's launchd setup, whose KeepAlive would otherwise loop, harmlessly, every 10 s. 07100 is explicit. The upgrade procedure stops the service (`launchctl bootout`) before swapping the binary.
- **PS-04: the stored actor key `machine` stays as stored, and the API shows it as `connection`.** Rewriting it would touch every event an agent ever wrote, in every stream. It is treated like a table name, as internal storage, and is the one named exception to "no legacy layer". The owner is told plainly in owner-sync.
- **PS-06 is the batch's key integrity rule.** 07100 verifies every chain before rewriting, aborts on any break, and records each stream's old and new head in its event. Test `TestRenameRefusesTamperedChain`, guard `rename_verify_first`.
- **PS-14:** the floor check knows the request's origin, so a `scope.request` may add `propose` (R103), never `provision`. The plan's "never propose" text is stale and is struck.

### R109d. Who builds the behind flag (map #15, find plan ruling 8)

The find step lands first, so it builds R106's registry, the board and view mark, and the reason `fixed_by_done`. GitHub, 2d and slice 3 add their own reasons to it. O11's F5 becomes the reason `items_untouched`, under the one-notice cap (map #20).

### R109e. The polish batch waits for the owner's look

The critic rounds judge the look. If the owner chose a direction after the critics ran, three rounds would be repeated. So the polish batch resumes only once the CPU hold has ended **and** BAT-D6, the visual direction, is answered. R108 then goes into round 0's fixer as a definite instruction.

R102's Team page also takes PS-24 and PS-25's rule now. *Waiting for you* and *Pending* show an outside agent's details only for the workspaces the viewer shares with it, and counts otherwise. Proposal payloads never reach a viewer who may not read the proposal.

### R109f. The find plan is accepted with its 14 rulings, with two checks

- **Ruling 10** (duplicate to ready, open to any member with a reason) loosens Basic's human-only reopen. The find step's reviewer must attack it by name: can an agent use merge-then-unmerge to get a ticket past a guard?
- **Ruling 5** (512-byte acknowledgements for `related_open`) is another C2 exception. It is recorded in design.md at the contract, as R44 was.

### R109g. The map's 26 conflicts

All are accepted with their recommendations. Three amend earlier rulings:
- **#1:** `baton wait --timeout` exits with a **new code 8**, "waited; nothing happened". This reverses the coordinator's own 2026-10-11 default that a time-out exits 1, which is logged in owner-sync.
- **#13:** R105's `about` needs **08007**, which amends R84b's 2c range to 08000 to 08007.
- **#26:** restore runs 07100 on an older export, so restoring across that format change is in slice 5's scope.

Section 14's stale Playwright numbers are fixed in the plans' footers now (R84c and R103).

## R110. Calm, as it is (the owner's answer to BAT-D6, 2026-10-15)

The owner looked at the three mock-ups and first answered in chat with a mixture: "Maybe the colors from crisp but the UI and layout from calm?" Minutes later, before any of it was built, they reconsidered: "On second thought I wonder if calm is best as it is? Or the best direction? Maybe we should go in the calm direction and evaluate what to polish there if any?"

The coordinator agreed. Calm was the recommended direction. Its colours were chosen and checked for contrast together with its layout, while crisp's palette was tuned for crisp's denser, dark-first screens. The look stage of the mixture had just started and was stopped before it changed anything.

So the polish batch adopts **calm as it is** (`calm/calm.css` and calm's pages): palette, layout, spacing, type scale, radii, density, component shapes and elevation, in both themes.
- **Unchanged:** the kit's theme default and the per-account switch. Inter is self-hosted.
- **Checked:** WCAG AA for every text and state pair in both themes, and 44px touch targets on a phone.

The critic rounds then judge what to polish within calm, never the choice itself.

**Calm's job is a low-stress screen.** The owner added: "I can't explain it but tabbing over to crisp and warm both literally makes me feel stress for a moment, it might be the extra header at the top, maybe the extra lights." The mock-ups bear it out. Crisp has an extra bar above its app bar, and warm and crisp use several glows each where calm uses one. So the fixer and the critics treat stress as a defect:
- no extra bars or chrome above or around the app bar;
- no glows, bright highlights or saturated fills beyond what a state needs;
- one primary action per view (R92);
- quiet surfaces, with colour kept for meaning.

Anything that adds visual noise without adding meaning is reported and removed.

## R111. The rename step's plan and its 21 rulings (2026-10-15, advisor checked)

[`rename-step-plan.md`](rename-step-plan.md) came back revised after two adversarial reviews: [integrity](rename-step-review-integrity.md), RS-I01 to RS-I25, and [completeness](rename-step-review-completeness.md), RS-C01 to RS-C21. All 46 findings were accepted, each checked against the code at fd7416b. The advisor checked the plan and these rulings before any build.

### R111a. The 21 rulings: every default accepted

The defaults in the plan's section 9 are ruled as written. None reverses an owner decision. Two need a note:
- **Ruling 1: agents' events are renamed** (`agent.created`, `agent.updated`). It is the only choice that leaves nothing reading two names, and the GitHub plan's row already assumes it. PS-03's concern was user text, which absolute paths protect. So PS-03's disposition is amended: the types are renamed and user text is untouched.
- **Ruling 6: the CLI configuration file keeps its keys** (`machine`, `machine_token`). This overrides the coordinator's own request to the planner. It is the same rule as PS-04's actor key, the stored credential kind (ruling 5) and the table names: a stored name, never read under two names, so not a legacy layer. Every existing directory keeps working with no action. New `credentials.json` files will keep writing `machine_token` indefinitely, which the owner may notice; owner-sync says so.

The planner left one item open, check-all's extra build of 5d2272e for the rename demo. It is accepted, and the build is cached by commit in the run's temporary directory, so one check-all builds it once.

### R111b. Sequencing (amends the plan's section 8)

The polish batch's critic rounds and confirmation run heavy checks for hours on the same Mac. Another session also runs CPU timing windows. So:
1. **One heavy pipeline at a time.** While polish runs, the rename step does only light checks: typecheck, Vitest with two workers, a build, and `go test` of a touched package (on both engines through `scripts/with-postgres.sh`, which starts its own server on a free port). Its check-all, Playwright, screens and soak sit behind a gate.
2. **Its web part waits for polish.** The critic rounds still rewrite `Team.tsx`, `team/Connections.tsx`, `Me.tsx` and `lib/approvals.ts`. Renaming them on fd7416b would be done twice.

The order is:
- the contract: the fixture and oracle, the explicit mechanism, the compiling contract commit;
- B1: the server and 07100;
- B2: everything except the web (fixture, oracle, residue scan, CLI, client, soak, demos, upgrade tests);
- then, once polish is confirmed, `rename-step` is rebased onto `phase-2-build`;
- B2: the web;
- one check-all on that tree, then the adversarial review, fix rounds and a fresh confirmation;
- a fast-forward merge.

This replaces section 8's check-all before the merge and its re-run after it with a single check-all on the merged tree.

### R111c. launchctl in the owner's upgrade (amends the plan's section 5.1)

On 2026-10-13 the coordinator's write of the launch agent's plist was refused as persistence, and `launchctl disable` and `enable` write persistent state too. So the launchctl steps may be the owner's to run with `!`: `disable` and `bootout` at R1 and C2, `enable` and `bootstrap` at R4 and C9. The rehearsal's copy and the cutover are each scheduled when the owner says they are at a screen. R1 never starts unless R4 can follow at once, so the server is never left stopped (owner-sync, 2026-10-13).

### R111d. Two items for the owner, as status, not as decisions

- **The shape.** BAT-D4 asked for no "entire migration and legacy data layer". The plan keeps to that: one edit, no aliases, nothing read under two names. But it is bigger than that sentence sounds:
  - a general mechanism for explicit migrations;
  - `audit verify` running every check;
  - a version bump, so every CLI must be the new binary;
  - `principal.*` for humans only;
  - an upgrade in two short stops, with every tab reloaded.

  Each item guards the owner's live data (RS-I01 and RS-I02 were real blockers). A note on BAT-12 tells the owner so.
- **The stored names that stay:** the actor key (PS-04), the credential kind (ruling 5) and the configuration keys (ruling 6).

## R112. The rename oracle's check: one count defined, one latent gap closed, two allowlist entries (2026-10-15)

The contract's first commit (a9f3cbf) holds the follow-up fixture at 07003 and its oracle: 257 events, of which 122 are rewritten. An independent checker wrote its own implementation of sections 2.2 to 2.4 and 3.3 from the plan alone. It found **no difference** from the oracle, in any of its statements, and checked 96 of them by hand. It reported three plan issues, and the fixture's builder reported eight gaps (G1 to G8 in [`rename-step-results.md`](rename-step-results.md)). Under R90 these are plan gaps, and the coordinator rules on them.

### R112a. What counts as a rewritten event

`history.rewritten`'s `events_changed` and `--plan`'s "rewrites N events" count the events whose `type`, `object_type` or `payload` changes. Events whose only change is `prev_hash` and `hash` are not counted, because the head change already says so. "Other rows" counts the rows R2 to R4 change, plus the instance row when R5 raises its minimum. This is the oracle's reading (G2, G3). On the fixture it gives 122 events in 2 streams (instance 99, PA 23), 17 proposals and 35 other rows. The count sits inside a hashed payload, so B1 implements exactly this.

### R112b. `at` is 3.3's formula

`history.rewritten`'s `at` is the stream's `last_now` before the rewrite, or its last event's `at` if that is higher (3.3). Where sections 7 and 9 say "the stream's `last_now`", that is shorthand for the same thing.

### R112c. E7 reads the principal's row, as E8 does

A redacted event's payload is replaced by the redaction marker. So E7, which decided `principal.created` from `$.kind` in the payload, would leave a redacted agent's `principal.created` under its old type, and the identity check split by kind would then fail. P8 inherits the same failure through E7. The fix: E7 decides from the principal row named by `object_id`, as E8 already does, since a principal's kind never changes.
- **B1:** `TestRenameRedactedEvent` gains a redacted agent `principal.created`, which must become `agent.created` with its marker payload kept.
- **B2:** the oracle's jq reads the principal row too. On this fixture, which has no redacted event, its output must stay byte-identical.

The gap is latent today, because redaction is first recorded in slice 4, but 07100 is pinned at the cutover and never changes after it.

### R112d. The residue scan's allowlist gains two user-text subtrees

The fixture holds the bare label `machine` as a whole value, which the residue scan would flag. Both places are user text, like `config.changed`'s `$.config`, so they join the allowlist (G7):
- **ticket labels:** `$.labels` in `ticket.created` and `ticket.updated`, and the `ticket_label` table;
- **the configuration a proposal carries:** `$.body.config` in `proposal.created`, and the `config` subtree of the `proposal.body` column.

### R112e. The fixture builder's gaps G1 to G8: accepted as recorded

- **G1:** the oracle states no hash. The upgrade test fills hashes in from the migrated rows and proves them with `check.Verifier` and `core.ProposalHash`.
- **G4:** the kept configuration directory is `internal/apitest/testdata/followup-configdir/`.
- **G5:** the role named `machine` comes through a new decision kind, `hardware`, in the fixture only.
- **G6:** P8 looks up the event each approval names.
- **G8:** the shapes test compares an approved write with an approved write.

### R112f. Cases the fixture cannot hold become B1's unit cases

The checker named four paths this fixture never takes. Each becomes a required case in B1's 07100 tests, on hand-built rows:
- R3's fallback, which finds a principal by handle;
- `grant.cascaded`;
- idempotency records for `machine.list`, `.get`, `.reissue_code` and `.enroll`;
- a redacted event of each renamed type.

## R113. Clean everywhere, by editing the database once (the owner's answer to BAT-D7, 2026-10-16)

The owner asked whether a new Baton would keep any trace of "machine" or "principal", heard that under the plan it would, and answered in chat: "Let's go clean everywhere, I thought that's what we were going to do? Didn't we agree to remove machine and principal earlier? And just edit our current database as needed to avoid having to keep migration layers".

They were right about the earlier agreement. BAT-D4 chose agents and connections, and asked for a direct edit of the database with no migration or legacy layer. Three coordinator rulings then narrowed that without asking. **The owner's clarification reverses them:**
- **R98's "humans and operators stay `principal.*`".** This was never put to the owner.
- **R109c's (and R103's) explicit migration 07100,** which replaced R98's one-off edit. R109g #26, restore running 07100 on an older export, falls with it.
- **R111a's rulings 5 and 6,** and PS-04's kept actor key: the stored credential kind, the configuration file's keys and the actor record's `machine`.

### R113a. One vocabulary, everywhere

"machine" and "principal" appear nowhere: not in the API, CLI, UI, database (tables, columns, indexes, event types, payload keys, actor records, credential kinds), configuration files, Go identifiers, tests or docs. The one-off tool and its tests are the only exception, since they must name what they convert. One word per concept, matching the UI and the brief:
- **person:** a human account, the UI's People;
- **agent:** an AI identity;
- **connection:** where an agent runs;
- **member:** a person or an agent in a workspace, with a role;
- **actor:** a field that can name a person or an agent;
- **operator:** as today.

No other words are invented. In particular, `kind: human` stays unless the planner shows a reason. New ids and tokens get new letters. Ids and tokens already issued keep theirs, since they are opaque and changing them would invalidate every token.

### R113b. No rename migration: the migrations are edited in place, and our data is converted once

- **Nothing is released, so the existing migration files are edited in place.** A fresh install then creates the clean schema directly. This step lifts the release guard (`lastReleased`, `TestNoMigrationBelowReleased` and the pinned files) and re-arms it, with the clean migrations pinned, at the step's confirmation. After release, history is never rewritten again (R98).
- **A one-off tool, never built into the baton binary, converts existing data once:** the owner's database, every fixture in `testdata`, and agents' configuration directories. It:
  1. verifies every chain first and aborts on any break (PS-06's rule, kept);
  2. rewrites the event types, payload keys and actor records, and recomputes the chains;
  3. rewrites the rows;
  4. renames the tables, columns and indexes.

  Its output is deterministic. It runs like an upgrade: back up, try it on a copy, `audit verify` with every check, then run it live.
- **Its acceptance test is equivalence with a fresh install.** On both engines, a fresh install's schema (`sqlite_master`, or `pg_dump --schema-only`, normalised) must equal the converted database's. The oracle and the residue scan must also pass.
- **Every fixture is converted.** There is no cross-rename upgrade left to test: the upgrade tests load a converted fixture, verify it and serve it. Slice 5's restore handles only exports made after the rename.
- **The explicit-migration mechanism is not built,** and neither is the newer-database refusal: the old binary fails loudly at open on renamed tables. The WIP is kept on `backup/rename-explicit-wip`. The plan's 5.1 rule stands: on any failure, the old data is restored before the old binary runs.

### R113c. What carries over

- the fixture taken at 5d2272e (`followup-world.json`), as input;
- the independent oracle, though not its content: it is regenerated from the revised section 2;
- verify-first and determinism;
- the residue scan;
- `TestNoOldNames` over the whole tree;
- the two polish server items;
- R111b's sequencing (the web after polish lands; one heavy pipeline at a time);
- the owner's upgrade in two short stops. The coordinator runs `launchctl` (the owner allowed it, 2026-10-16), still never leaving the server stopped.

The human-only web-session floor is the owner's decision, and the rename must keep its semantics exactly; the reviews check this by name.

### R113d. The re-plan

The existing plan is amended, not rewritten: its 46 dispositioned findings stand where R113 does not change them. A planner marks section by section what R113 changes, and strikes the explicit mechanism and 07100. It also counts the size before committing to it, since `principal` is far more pervasive than `machine`. Two adversarial reviewers follow, one on completeness against the code (schema included) and one on the one-off tool and the live cutover. Then a reviser, then the coordinator's advisor check, then the build.

## R114. Documents, APIs and data say only what is true now (the owner's standing instruction, 2026-10-16)

The owner: "When updating documents/designs/etc make sure to update to the present case, not including legacy, historical or what was which just ends up being confusing and verbose for no reason. We don't need a trace of the history once the change is done, just the current state. No comments about \"this was changed to that\" etc, just a clean up to date version, docs, apis and state".

### R114a. What it covers: everything that describes Baton as it is

This means the design (`docs/phase-1/design.md`), `docs/phase-1/api-reference.md`, the README, the OpenAPI descriptions, CLI help and errors, UI text, problem details, code comments, test and guard names and descriptions, and the stored data. Each is written as if it had always been so:
- no "formerly", "renamed from", "was X, now Y", "changed to" or "since ruling N", and no notes on what used to be;
- no compatibility notes for names that no longer exist;
- a comment may cite the rule it implements (for example "R95(a)"), but never what came before.

### R114b. The design's "Changes since approval" goes

Its rows are folded into the body of the design where they still hold, and the section is removed. The reasons and the dates stay where they already are: in the rulings and in owner-sync. The rename step does this in its docs pass, together with the new vocabulary, so the design is rewritten once.

### R114c. The rename leaves no trace once it is done

- New code, migrations, fixtures and docs name only the current words.
- The one-off conversion tool and its tests are the only things that name the old words. They are **deleted from the tree** in the commit that records the owner's cutover, so `TestNoOldNames` then has no exclusions at all. Git's history keeps them, which is enough.
- The converted fixtures and the owner's converted database hold only current names.
- The upgrade steps for this one cutover live in the step's results and in owner-sync, not in the README.

### R114d. Work records keep their dates

The rulings, owner-sync, the plans, reviews and results under `docs/phase-2/` are the record of the work and the owner's decisions, which the addendum requires. They keep their history, and nothing describing the product cites them as its source of truth.

## R115. The rename plan under R113 and R114: 34 rulings and the build order (2026-10-16, advisor checked)

[`rename-step-plan.md`](rename-step-plan.md) was amended for R113 and R114, then attacked by two adversarial reviews: [completeness](rename-step-review-r113-completeness.md), RC2-01 to RC2-15, and [the tool and the cutover](rename-step-review-r113-tool.md), RT2-01 to RT2-21. The reviser checked all 36 findings against the code and accepted them all. The advisor checked the plan and these rulings before any build.

### R115a. The 34 rulings: every one accepted as the plan states it

Each ruling in the plan's section 9 is accepted as written, including the vocabulary of section 2.0b. None reverses an owner decision. The plan's three flagged items are settled as follows:
- **User text is data.** The converted fixtures keep user text that contains the word "machine" (a revoke reason, a label, a seed ticket's title), because Baton never restricts names in its data (the name rule) and PS-03 forbids rewriting user text. So the tree scan's only exceptions are the four world files, read through the exact user-text allowlist. This is how R114c's "no exclusions" reads: no exclusions for vocabulary.
- **R102's two old-route redirects go** (ruling 26). They served only the old words, and the owner's BAT-D5 answer did not ask for them.
- **Dated records** (ruling 25): `docs/phase-0/`, `docs/phase-1/review-log.md` and `spike/` are work records under R114d, and keep their words.
- **`my_other_claims`** is plain English, not a coined concept, so it is taken. So are the new letter `a_` and the other new letters (ruling 21).

### R115b. Four amendments

1. **Fixtures convert at their own migration.** The tool converts a JSON fixture at the migration it was taken at (01001, 05003, 06003 or 07003). The upgrade tests then load it into a database built with the edited migrations up to that version, and migrate it forward with the clean migrations. A live database is converted only at the last migration before the rename.
2. **"07003" means the merged tree's last migration before the rename.** No polish commit has touched `internal/store/migrations` since 5d2272e (checked on 2026-10-16). The merge gate checks that this still holds. If it does not, the tool's input version follows the merged tree before anything is converted.
3. **The oracle now covers every event.** The actor record's key (ruling 17) and the chain hash's field names (ruling 19) change in every event of every stream, so no stream is quiet any longer, BASIC included. The oracle's independent check (ruling 33) samples the actor record and every stream's head across all events, not only the renamed types. It also computes the re-pinned `TestChainHashGoldenVector` from the formula, never from the code's output.
4. **Polish's look reaches the owner first.** The confirmed polish batch changes no schema, so its binary is installed on the owner's server when polish is confirmed: a binary swap under `launchctl`, which the coordinator runs (owner-sync, 2026-10-16). Ruling 32 still forbids installing any binary built after the merge before the cutover. Section 5.1's OLD is whichever binary the plist runs at cutover time.

### R115c. The build order (amends the plan's section 8 where it says "rebased")

`rename-step` is already on origin, so once polish is confirmed `phase-2-build` is **merged** into it, never rebased. The final step is a fast-forward of `phase-2-build`.

The order:
1. B2: the inputs, the oracle and the scans;
2. the independent oracle check, with each difference ruled on;
3. B3: the schema and the tool's skeleton, with the equivalence test's schema half passing;
4. B1: the compiling contract commit;
5. B1, B2 (without the web) and B3, with light checks only;
6. once polish is confirmed: the merge, then B2's web;
7. outside any timing window: one check-all on the merged tree;
8. the adversarial review and its fix rounds;
9. a fresh confirmation;
10. the fast-forward;
11. the owner's cutover, with every configuration directory converted;
12. the inventory, then the recording commit that deletes the tool (R114c).

Between B3's schema commit and B1's contract commit the tree does not compile. Each builder is told so, and neither "fixes" the other's area.

### R115d. Told to the owner, not asked

None of these needs the owner's decision:
- After the cutover's first good health check, problems are fixed forward. Going back would lose every write since the backup, so a late rollback is the owner's call.
- A reboot during a stop window leaves Baton disabled. The one-line remedy is in owner-sync.
- The cutover follows the merge, when the owner is around.
- A workflow config that names the wait kind `principal` has it changed to `actor`. The rehearsal reports how many first.
- R102's old-route redirects go.
- Polish's calm look reaches the owner's demo first.

The other session is told before the merge, so it can choose a quiet hour to end its sessions. The tool kept beside the backup lives under the owner's backups directory, not in a scratch folder.

## R116. The rename contract's gaps (2026-10-16)

The contract is in. The inputs, the oracle and the scans are done. The oracle's independent check passed: 144 statements checked by hand, no mismatch. The schema and the tool's skeleton are done, and the schema half of the equivalence proof passes. The server's contract commit (ce11f73) compiles, and every package it touches passes on both engines. Its builder recorded plan gaps G9 to G28 in [`rename-step-results.md`](rename-step-results.md). Under R90 the coordinator rules on them.

### R116a. An idempotency record's target for adding a connection carries `handle` (G9, G28)

The new code stores a record's target as the request's path parameters, and a connection is now added at `/v1/agents/{handle}/connections`. So a record the new code writes for adding a connection holds `{"handle": <agent>}`. Converted records must equal what the new code writes (RT2-08), so they gain the same `handle`: the conversion reads the connection id from the record's stored answer, then that connection's agent. The oracle (B2) and the tool's R3 (B3) both follow this, and the oracle is regenerated before the tool's rewrite body lands. `TestRenamedShapesMatchNewWrites` covers it.

### R116b. The other gaps: accepted as recorded

- **G10:** the report gives both readings: rows changed by any value, and rows changed by R1 to R8 with the heads shown apart.
- **G11:** rewritten JSON columns are canonical.
- **G12:** the oracle's rules for reading one and listing several, where neither occurs in the fixtures.
- **G13:** the new type of the event an approval names.
- **G14:** the residue scan also reads schema text.
- **G20:** to make the tree compile, the server's builder edited only Go identifiers in B2's files. B2 keeps every string, JSON key, help text and behaviour there, and the CLI's use of the new audit checks. Adding a connection now requires `client_version`, so the CLI, the demos, the soak and the end-to-end tests send it.
- **G21 to G27:** accepted as recorded:
  - the agent's view carries no operator flag or theme;
  - a handle of the other kind gets the same 404 as an unknown one;
  - adding a connection for an unusable agent stays 422 on `handle`;
  - the test harness fills `{handle}` from the connection;
  - the operator-flag proposal case is dropped, because people cannot be proposed;
  - paging is checked on the agent list;
  - the letter `m` is still accepted on tokens issued with it, and is never issued again.

## R117. The rename build's gaps (2026-10-16)

All three builders finished their groups with light checks, and every touched package passes on both engines. Their plan gaps are G29 to G63 in [`rename-step-results.md`](rename-step-results.md). Under R90 the coordinator rules on these.

### R117a. Names people choose are user text, wherever they are stored (G41)

The name rule says Baton never restricts names in its data. So every name a person or an agent chooses counts as user text in every place it is copied, and the residue scan allows either word inside it. That covers:
- handles and display names;
- workspace keys, and the ticket and decision keys built from them;
- host labels;
- role labels, ticket labels, and type and state names from a workflow config;
- notes and reasons.

So:
- `idempotency.target`'s key, decision events' `$.key` and the batch `results[].key`;
- `params.ws` in a proposal and in `proposal.created`;
- `workspaces[]` lists;
- `session.acting_roles`' JSON keys;
- `ticket.created`'s `$.assignees[].handle`;
- `ticket.updated`'s `$.set.type` and `$.was.type`;
- `decision.recorded`'s text paths;
- `decision_answer.source`;
- `decision.answered`'s `$.client_hint`;
- `decision.reopened`'s and `decision.withdrawn`'s `$.reason`;
- the note on `enrolment_request.requested`;

all join the allowlist. A key copied out of user text counts as user text, never as a name the scan may forbid. B2 adds the 31 places, and `TestAllowlistCoversTextFields` passes.

### R117b. Where the residue scan meets loaded fixtures, permanently (G42, G61)

While the tool exists, `TestToolMatchesOracle` runs the residue scan on each loaded converted fixture, on both engines. The scan's permanent home is the upgrade tests (B1): each loaded fixture is scanned on both engines, using readers that `tools/namescan` exports (B2). If the import graph forbids that edge, the readers move into an internal package that both can import. That location is B1's choice, recorded in the results.

### R117c. The floor's proof outlives the tool (G45)

The human-only web-session floor is the owner's decision, so its pinned proof is kept permanently.
- B1 adds a permanent test now, `TestFloorPinned` in `internal/auth`. It pins the registry's floor operations and the three credential maps, in the current words, from a golden file under `internal/auth/testdata/`, and is guarded by `floor_pinned`.
- `auth.RowKinds`, `auth.CredKinds` and `core.CredKindOf` stay as its readers, so nothing is left unused when the tool goes.
- The tool's `TestFloorUnchanged`, which maps the old registry through section 2.1, goes with the tool at the cutover.

### R117d. The owner's rehearsal reads connections as a person (G53)

Listing connections is on the human-only floor. So in 5.1, R12 checks the agent's converted directory with `baton session show` and one ordinary operation the agent may call. The list itself is checked through the web sign-in in a private window. B3's demo already does this.

### R117e. The rest: accepted as recorded

- **G58:** if the restore's digests disagree, the script logs it, still puts the old binary back, starts it, and stops for the owner with the server serving.
- **G62:** check-all builds 5d2272e once: B2 sets `RENAME_DEMO_CACHE`, as R111a intended.
- **G29 to G40, G43, G44, G46 to G52, G54 to G57, G59, G60 and G63:** accepted as each builder recorded them.
- **Still to come:** the web (after polish), PostgreSQL 18's `_not_null` names (proved by the equivalence test when that engine is available, and noted in the results), and the release guard and the tool's deletion, both at their planned points.

## R118. The R117 follow-ups: the plan follows the code's allowlist (2026-10-16)

Both R117 follow-ups are in:
- `TestFloorPinned` keeps the floor's proof in `internal/auth`, in the current words.
- The upgrade tests run the residue scan on each loaded converted fixture, on both engines, and find nothing.
- The allowlist covers every copy of a chosen name: 158 places, read from the code. That reaches past R117a's list of 31, as its rule intended.

The builder asked the coordinator to amend the plan (G65, G66):
- **The allowlist lives in the code.** The plan's section 4 no longer copies its tables. It states the rule and points to `tools/namescan/allowlist.go`, kept complete by `TestAllowlistCoversTextFields` (G68).
- **Keys can be user text.** A place ending in `*` makes the key there user text (a config's field names, a ticket's field names, `session.started`'s `acting_roles` keys). Every other key is a name the scan may forbid.
- **G67, G69, G70 and G71** are accepted as recorded:
  - the session row's `acting_roles` keys are workspace ids, and stay checked;
  - `grant.created` carries agent handles;
  - the stamped proposal key may appear on any event;
  - a raise's `changed[]` holds decision kinds, while Baton's own enumerations stay checked.

## R119. Slice 2c moves ahead of the proposals step (2026-10-17)

The owner saw eight tickets in awaiting-approval with nothing telling them so. The app bar counts only decisions, and Decide's *Approve* tab lists only enrolment requests. They asked whether something on the board should show "a task for me". It should, and slice 2c is what does it:
- entering a state that awaits a human adds an approval wait, owed by whoever may approve;
- *Needs me* becomes the home page across workspaces, with *Decide*, *Ratify*, *Approve*, *Answer* and *Unblock*;
- the app bar carries one count for all of it (R63, R64).

Both the owner and the other session now meet this every day. So R109b's order changes:
1. polish;
2. rename;
3. **2c**;
4. proposals;
5. find, GitHub, 2d, 3, 4 and 5.

Consequences:
- **2c re-anchors on the rename step** (R109b's rule: it re-anchors on whichever lands last before it). It takes its fixture from the rename's converted world, in the current vocabulary (R113, R114). Its migrations stay 08000 to 08007.
- **The proposals step renumbers its migrations above 2c's** (08100 onward, in place of 07101 to 07104), since the release guard refuses numbers below the last released one. Its plan is edited to say so at its contract.
- **2c's plan is revised** for R113's words, R114, R117's chosen-names rule and this order before its build. The adversarial review and the advisor check run as usual.

## R120. The 2c plan under R119: rulings 15 to 32 and four amendments (2026-10-17, advisor checked)

[`slice-2c-plan.md`](slice-2c-plan.md) was amended for R113, R114, R117 and R119, then attacked by two reviews:
- [consistency](slice-2c-review-r119-consistency.md), C2C-01 to C2C-14;
- [the owner's need](slice-2c-review-r119-owner.md), N2C-01 to N2C-16.

All 30 findings, two blockers among them, were checked against the code and accepted. The advisor checked the plan and these rulings.

### R120a. Rulings 15 to 32: accepted as written, 25 confirmed

None reverses an owner decision; every change that touches the human-only floor grows or tightens it. The owner is told these, not asked:
- **The floor gains `wait.cancel` and `read_marker.set`.**
- **Ticket approvals never batch** (ruling 27). This narrows the design's batching, which the owner approved, so owner-sync records it as a reversible default.
- **External waits** go to whoever asked, not every human.
- **`awaits_human`** can be turned on for an occupied state.
- **The board shows one mark per card** (R110).
- **The backfill** gives the tickets already waiting their approval waits, so they appear on the first day.

### R120b. Four amendments (the plan was written before this morning's lessons)

1. **Fidelity to calm.** Following the owner's 2026-10-17 lesson, 2c's contract stage produces a calm mock-up, or a written layout drawn from calm's pages, before any UI is built. It covers *Needs me* at desktop and 390 px, the *For you* chip and its column count, and the review step. The build's review and its confirmation compare the built pages with it side by side, and a clear divergence is a defect.
2. **One approval affordance.** The polish batch is adding an interim one (finding F4): a "Waiting for your approval" call to action on the ticket page, a "Needs your approval" tag on board cards, and a count in the column header. 2c replaces all three, in the same commit, with the *For you* chip, "n for you" and the review step. The polish items 2c changes are listed by name at its contract (N2C-11).
3. **2c does not wait for the owner's cutover.**
   - 2c's fixture is made at the rename step's confirmed commit, and its contract and build start right after the fast-forward of `phase-2-build`.
   - Only 2c's merge waits for R115c step 12's commit, which deletes the one-off tool. That commit is merged into 2c's branch first, so 2c's merged tree holds neither the tool nor its scan exception.
   - Ruling 15 is amended accordingly.
4. **Ruling 28's read of each workspace's config.** The coordinator's agents are members of PA, BAT and a third workspace but not of the owner's BASIC workspace (`config.get` answers 404). So the rehearsal on the owner's data copy, which reads the database directly, reports every workspace's approval states and the backfill's waits per workspace. The coordinator checks those against each board, rather than reading configs through the API.

### R120c. Told to the owner

- Until slice 3's notices and slice 5's webhooks, the count is seen only with Baton open; nothing alerts the owner outside it.
- The eight tickets show on the polish build's interim call to action and tags, then on *Needs me* when 2c lands.

## R121. Fidelity to calm: a ruling on each gap the confirmation found (2026-10-18, advisor checked)

The polish batch's independent confirmation passed every check: check-all exited 0, with 375 Playwright tests passing on each engine, and nothing changed in `internal/` or `api/`. It failed on fidelity to calm, the owner's chosen design, and on gaps in the results doc. Calm's pages are now committed at [`docs/design/calm/`](../design/calm/), and they are the layout spec (R110, design-fidelity). These rulings settle every item before a fixer starts.

### R121a. The mock-up governs layout, hierarchy, density and visible controls

Behaviour that a mock-up shows but Baton lacks is in scope: the owner chose the pages, not a palette. Where a mock-up conflicts with a ruling that guards a decision or the human-only floor, the ruling wins on the action and the mock-up wins on the layout.

### R121b. Per page

**Board:**
- the title is one line, "Board · Live", with the workspace named in the switcher;
- the toolbar holds a "Filter cards" search, a Filter button, the lanes select and New ticket;
- each open column has a "+" that opens New ticket with that state preselected, asking for the fields the moves need (R94). A refused move leaves the ticket at the last state it reached, with the refusal shown;
- closed columns show "…";
- Backlog ends with a "+ New ticket" row.

**Ticket:**
- the composer is calm's quiet box at rest: the text, the type select, "⌘ Enter to post" and Post. The shared editor's toolbar and the confidence and evidence disclosure appear on focus (R52 kept);
- an answer is its own item on the timeline rail ("Answer to …"), linked from the question's "1 answer".

**Decide on a phone:** `/decide` stays the full queue (R63), so its mock-up applies:
- the first card is open under the tabs;
- the other ways to answer are one row of three buttons (Change…, Other…, Delegate…);
- each tab's one-line explanation shows on a phone too. R107 stands over R2-35; R107 governs which tab opens, not rows versus a card;
- the card holds the key, kind, urgency and blocks chips, the question and "asked you";
- while a choice is sending, the bar names it on a second line and draws a progress rule.

**Decided tab (R104):** built now, from `decision.list`'s state filter. R104's other half, the tickets that mention a decision, has no read that answers it, so it moves to 2c's `about` (R105). Owner-sync says so.

**Team:**
- the header offers "Enrol an agent" and "Invite a person". Under All workspaces, each asks which workspace;
- notices shrink to one quiet line;
- chips, a compact search and Sort share one row;
- the columns are Name (with pending tags: "1 request", "Invited", "Asking to join"), "Workspaces and access" (chips with the workspace tile), Last seen (agents only: no read gives a person's, which is an exclusion, not a gap), Connections (a count) and a chevron;
- rows carry no buttons: actions live in the opened detail;
- connection cards are compact, one row in four columns: runs on; workspaces and permission chips; last seen and how it came in; and Edit permissions and Disconnect.

**Waiting for you (R53, R64):** one panel of rows with avatars. Each row offers Deny and "Review and approve", which opens the full detail. Nothing is ever approved from the row.

**App bar:**
- the nav order is Decide, Board, Team, Config, then a separator before Grants and Server admin for those who have them;
- the switcher shows the workspace tile, as an accessible custom listbox in place of the native select;
- there is no theme toggle in the bar (R110 keeps the per-account switch).

### R121c. The six parked items, ruled as reversible defaults

- **F18:** column heads stay put while a column scrolls, on the desktop board.
- **F29 and R2-43:** targets are 44 px on touch (`pointer: coarse`) and at least 32 px with a mouse.
- **R1-05(c):** on load, focus goes to the page's heading, behind the skip link, never into a field.
- **R1-35:** single-key shortcuts are on by default, and the account page has a switch to turn them off (WCAG 2.1.4).
- **R1-50:** no option is preselected on a card, as the API's own doc says.
- **S8:** the side column shows open decisions first, capped with "n more"; no change.

### R121d. The results doc and the stop rule

- The results gain one consolidated F01 to F40 table with each finding's final state, and check-all recorded at the final commit.
- One fixer per page, in order: board, Team, Decide and the decision, then the ticket. Each takes its own side-by-side capture against the committed mock-up as its acceptance test. Then one fresh confirmation.
- If that confirmation fails again on the same pages, the same root cause has survived two attempts (R90), and the question goes to the owner rather than a third round.

## R122. The look moves between calm and warm (the owner, 2026-10-19)

The owner compared the recovered originals of the three directions and said: "I think I may have made a mistake and confused Calm and Warm. I think my preference is for something in-between the 2. I like Warm's larger UI and styling overall, maybe need the colors to be slightly cooler or slightly less muddy, but I do think visually it's the nicer one. There are some issues with it, for example I can't find the filter controls on its board, but overall I think it's better styled, except for some color changes might be worth doing."

This is the owner revising their own decision BAT-D6. It replaces R110's "calm, as it is" as the target of the look. R110's other half stands, in the owner's words: the look's job is a low-stress screen. That means no extra bars or chrome around the app bar, colour kept for meaning, and one primary action per view (R92).

### R122a. Mock-ups first, chosen by the owner

- A design round draws the blend before anything is built. It starts from warm's pages and styling: warm's type scale, weights, radii, elevation, and people and agent avatars.
- It offers three palettes on the same pages, from slightly cooler than warm to cool neutral, each in light and dark. Each is less muddy than warm: cleaner neutrals, lower chroma in the greys, and no yellow cast in light or brown cast in dark.
- It fixes warm's gaps, starting with the board's filter controls: Filter cards, Filter, lanes and New ticket.
- It draws, in the blend, the screens built since the directions:
  - the in-place ticket panel;
  - the approval call to action;
  - the question's addressee;
  - Decide's Decided tab;
  - Team's Waiting for you panel;
  - the ticket page's structure from F3.
- Where warm's and calm's layouts differ, the overview says which the blend takes and why.
- Critics check the owner's request, low stress, WCAG AA in both themes, and completeness against the app's real controls.
- The owner then chooses a palette on a BAT decision card.
- The committed recovered original of warm (`docs/design/warm/`) is the reference. The blend's pages are committed in `docs/design/blend/`, so nothing lives only under /tmp.

### R122b. The calm round finishes

- The fidelity round (R121) completes and confirms against calm as planned. Almost everything it built is structure and behaviour that any look keeps: the peek, F1 to F4, the approval call to action, the addressee, the Decided tab, the composer and Team's panel.
- Its confirmation still gates the rename, and the confirmed build goes on the owner's demo.
- BAT-1 completes on calm's look. The blend is its own ticket.

### R122c. Order

1. Polish confirms.
2. The rename runs: web, checks, review, confirmation.
3. phase-2-build fast-forwards, and the owner's cutover follows when the owner is around.
4. Then the look step and 2c, in this order:
   - If the owner has chosen a palette by then, the look step goes first: the blend's tokens, type and shapes, and the page layouts its mock-ups set, checked side by side against them. 2c's new screens are then drawn once, in the blend.
   - If not, 2c goes first in the confirmed look, with its layout in the kit's tokens, and the look step follows.
- The look step never runs alongside the rename's web phase, since both touch every web file.
- The rename's web phase keeps the polish batch's look as confirmed, whatever its name.

### R122d. Fonts

Warm's mock-ups load Nunito Sans and JetBrains Mono from Google Fonts. The look step self-hosts whichever fonts the owner's choice uses, as the kit self-hosts Inter today. Their licences (both SIL OFL) are recorded in the notices.

## R123. Designs and explorations use the present words (G72, 2026-10-19)

The merge of the confirmed polish batch brought `docs/design/` (calm's and warm's mock-ups) and `docs/explorations/` (goals and arcs) into the tree scan's scope. They held 35 old-word matches in 22 files: an icon id, Team's connection labels and counts, and one "machinery" in prose. No builder owned them (G72).

- **The ruling:** every page and note under `docs/design/` and `docs/explorations/` uses the present vocabulary (R113), as R114 asks of designs. They do not join the scan's dated records.
  - The icon id is `i-host`.
  - Team's labels read "Add a connection", "1 connection" and "Search by handle or connection".
  - The exploration says "a new mechanism".
  - Only the words and the ids change, never a page's layout. So calm's pages stay the spec they were confirmed against, and warm's stay the blend's reference.
- **Who does it:** the coordinator made the change on `rename-step`, and the web phase goes ahead.
- **The blend:** its pages (`docs/design/blend/` on `look-blend`) already use only the present words, and the same rule holds when they land.

## R124. The web phase's gaps, G73 to G83 (2026-10-19)

- **G73, a licence's own words.** `web/src/fonts/OFL.txt` is the Inter font's SIL Open Font License. Its text says "machine-readable", and a licence must stay word for word.
  - The tree scan passes over third-party licence texts by exact path (`ThirdPartyTexts` in `tools/namescan`, pinned by `TestInScope`).
  - It is not an exclusion for Baton's vocabulary: nothing of Baton's own is passed over this way (R115a).
  - The blend's fonts (R122d) add their licence files to the same list when the look step lands.
- **G74:** accepted. The bundle scan stays in `tools/namescan/bundle_test.go`, as the plan's section 7 places it. `check-bundle.mjs` names no words.
- **G75 to G83:** accepted as recorded in the results:
  - G75: who reads `person.list` on Team.
  - G76 and G77: an invitation's expiry and Reissue link.
  - G78: approving a connection proposal confirms every power it lists.
  - G79: a row's kind comes from the list it came from.
  - G80: the test ids.
  - G81: spec 98's records.
  - G82: no spec names the old routes.
  - G83: the client versions the e2e helpers send.

  None changes an owner decision. G78 asks for more confirmation than the server needs, never less.
- **T44:** recorded. Workers use absolute scratch paths, because the worktree path is a symlink.

## R125. Slate by default, Graphite by choice (the owner, 2026-10-19)

The owner, after seeing the blend's palettes: "I'm torn between slate and graphite. I think I prefer slate. Can we make those themes changeable in the settings and simply let users choose, with Slate the default?" This answers BAT-D8, which is withdrawn with that reason.

- **The look:**
  - The blend's styling: warm's type, fonts, shapes and avatars.
  - The app's structure, as drawn in `docs/design/blend/`.
  - **Slate** is the default palette. **Graphite** is the other.
  - Both come in light and dark, with the contrast already measured in the blend's overview.
- **The setting:** palette joins theme on the account.
  - The account page offers Slate or Graphite beside light or dark, each with a small preview.
  - The choice is stored with the account, so it follows the person across browsers, and `auth.session` returns it with the theme.
  - A new account starts on Slate. The theme's default is unchanged.
- **The look step builds it,** after the rename lands (R122c). It covers:
  - the palette field: one column on the person's account, its migration numbered after 2c's and the proposals step's ranges, and the operation that changes the account's theme taking the palette too;
  - both palettes as token sets in `web/src/theme.css`;
  - the preview tokens;
  - self-hosted Nunito Sans and JetBrains Mono, with their licence files added to `ThirdPartyTexts` (R124);
  - side-by-side checks against the blend's pages in both palettes and both themes.
- **The mock-ups:** the switcher defaults to Slate. Warm as drawn and Porcelain stay in the overview as the reference they were chosen against.
- **Later:** the Roboto font comparison, which the owner asked for, uses the same switcher.

## R126. Goals and arcs: the owner's first answers (2026-10-19)

The owner answered the first batch of the goals-and-arcs cards (BAT-16).

- **BAT-D9, names:** A. The type is an **Arc**, and the page is **Arcs**.
  - The owner asked to see a mock-up before arcs become something to build.
  - Nothing about arcs is planned or scheduled until the owner has reviewed the screens in the chosen look.
- **BAT-D10, levels:** A. One level: an arc may hold smaller arcs, and long-lived areas stay labels.
  - The owner asked for a more polished version of the UI, which is being drawn now.
- **BAT-D11, arc steps:** open.
  - The owner is unsure and asked to see, in mock-ups, an arc's steps in the shared workflow and in a workflow of their own.
  - They are concerned that arcs would clutter the board, sitting "in progress" for a long time.
  - In both options arcs never appear as cards or columns on the board; they live on the Arcs page and their own pages. "Workflow" here means only the rules for which moves an arc may make.
  - The comparison is drawn as two mock-ups, and a new card follows.
- **BAT-D12, who sets the focus:** the owner's own option. A dedicated **arcs permission**, separate from workspace access, that can be given to some people and not others. Agents get it too, at a level of their own: propose only, or edit.
  - The design adds the permission and its levels to Team and to the focus pages.
  - Every change to the focus is recorded with its version, whoever makes it.
- **BAT-D13, when to build:** the owner's own option. **After slice 4**, so that images and attachments exist when arcs arrive.
  - Nothing is added to 2c or 2d for arcs.
  - The arcs step follows slice 4, before slice 5.
  - The design's slice 3 and slice 4 tags become plain features at launch, since claims and attachments exist by then.
- **The later batches** go up as each is answered. Every card names the answered ones as left in force (`unrelated_to`).

## R127. What a decision card shows to look at (2026-10-19)

The owner asked: "Can we add images in cases like this or more clear links in the questions? Anything to improve here on the UI/UX/visuals?" A review of the card with real design questions, and the drawn proposal, are in `docs/design/blend/decision-visuals.md` (with `decision-visuals.html` and `decision-visuals-phone.html`). The rulings below are reversible defaults, recorded for the owner.

- **Now:** cards I raise lead with a "Look first" line of named mock-up links ("Arcs page (mock-up) ↗"), and say that the links open only on the owner's computer.
- **The look step, web only:**
  - the context stays open, with each option's explanation under it (R99);
  - a trade-off shows whole, never clamped;
  - every link says where it opens;
  - evidence shows its kind, host and the end of its path, never the raw address.
- **2c gains a small API addition:** a decision's `looks`, each a labelled link with a kind (`design`, a page, a pull request).
  - It shows as a "Look first" row under the question and above the options, never folded, kept on answered decisions.
  - Decide's rows say when a card has something to look at.
  - A visual choice may give each option a "See A ↗" link, outside the option's click area.
- **Slice 4, with attachments:**
  - a thumbnail on each look;
  - a picture beside each option;
  - a full-size viewer with Compare, in which nothing can be answered.
  - The pictures' size on a desktop (125 px pictures, or the one-line chips the slice 4 plan sets) is ruled at slice 4's contract, with the owner shown both.
- **On a phone:** "Look first" is one compact row of chips above the options, so the options stay on the first screen.
- **Unchanged:**
  - nothing is answered from a picture or a link (R53, R64);
  - no image from another server (the CSP stays);
  - Send stays the one primary action;
  - Decide keeps its next-card flow, which the owner praised.

## R128. The look step's plan, ruled (2026-10-20)

The plan is `docs/phase-2/look-step-plan.md`. Two reviews raised 32 findings (4 blockers) and all were accepted. Its seventeen rulings are accepted as recommended, with these readings:

- **Migration 07500** (`07500_actor_settings.sql`). It sits above the rename's 07003 and below 2c's 08000, because the step reaches the owner's demo before 2c and goose refuses an older unapplied number. R125's "after 2c's and the proposals step's ranges" meant "not in their way". 07500 does that, so it is not a departure.
- **The four preview tokens** R125 listed become scoped previews (ruling 5). Same result, one less set of names.
- **The shortcuts switch** on the account page is R121c's R1-35 default, stored per account. It is not new scope.
- **R127's look-step pieces** (#4, #6, #9) are built (ruling 9). "Every link says where it opens" covers a decision's card and page and every evidence link. Links inside ticket text keep the external-link mark they already have.
- **The four drawings** (ruling 15) are made in a design round on `look-blend` before the step's contract:
  - the account page with Appearance and Keyboard;
  - written layouts for the pages the blend does not draw;
  - the app bar's overlays;
  - a rendered-markdown sample.
- **The owner is told,** not asked, at the demo upgrade (ruling 17). Only a real conflict between the larger type and C4's one-screen budget goes to the owner (ruling 12).
- **Order (R122c):**
  1. The step's build starts after the rename lands on `phase-2-build`, as the only heavy run.
  2. 2c follows on the look step's confirmed commit.

## R129. The look step's design round, accepted (2026-10-20)

The design round drew the account page (`docs/design/blend/account.html`), the menus and the workspace switcher open, the sent card with its Next on a desktop and a phone, and a rendered markdown sample. One critic read it: no blockers, ten findings, all fixed or answered below. It is accepted as the spec for those pieces.

- **R128's list of drawings** reads, as the plan's ruling 15 and section 10 step 2 have it:
  - the account page;
  - the menus and the switcher open;
  - the sent card with its Next;
  - the markdown sample.

  The written layouts for the pages the blend does not draw stay with B4 at the contract (section 4.3).
- **Links in a ticket's text are unchanged** (plan ruling 9): no host, and no mark. R128's "the external-link mark they already have" rested on a mark that does not exist. R127's "every link says where it opens" covers a decision's card and page and every evidence link.
- **Every mouse target reaches 32 px** (R121c), not only `.more` and `.link-btn`. That includes crumbs, keys, evidence links and the ticket's side-column links. The B3 fixers widen their hit areas without moving what is drawn, as the round did for `.more` and `.link-btn`.
- **Preview tokens:** the app's generated palette files leave out the four preview tokens, and the parity test with the blend's files ignores them. The blend's files keep them for the mock-ups (ruling 5).
- **A defect found on `rename-step`:** the account page's "Connections you answer for" has two faults:
  - it lists a revoked connection that was never confirmed under "Confirmed", with Confirm offered;
  - it shows a connection that was confirmed and then revoked in no group.

  The look step rebuilds that page, so its account-page builder fixes the grouping, with a spec, and BAT-18 tracks it until then.
- **The Keyboard section** keeps one line, as section 2.4 has it. The designer's second line is cut.

## R130. The rename's first review round, ruled (2026-10-20)

The first adversarial review of the built rename raised eight findings, one a blocker (RB1-01). Fix round 1 fixed all eight, and check-all passes at 7367daf. Its four plan gaps:

- **G84, accepted:** a build refuses any database whose schema it does not make, and writes nothing (2e08bcd). Below 07003, the renamed binary would otherwise have half-migrated an old-format database.
  - An old-format backup or copy below 07003 is opened only on a copy, by a binary built before the merge. That binary upgrades it to 07003, and the rename's tool converts it.
  - It is never put back in Baton's data directory as it is, and never opened by the installed build.
  - Ruling 32's inventory lists each such backup with the binary that opens it.
  - The two "To reverse" cells in owner-sync (`demo-data.bak-fu` at 06003, `demo-data.bak-2b` at 05003) are rewritten to say so.
- **G85, accepted:** the invitation row shows what the API states (not yet accepted, and when the link expires), since an invitation records no sender or sent time.
- **G86, ruled:** the vocabulary tests are named for what they check, `TestVocabulary` and `98-vocabulary` (R114), and the coordinator made the change on `rename-step`.
- **G87, accepted:** the cutover's restore never starts the old binary over data it cannot prove unconverted. It stops for the owner instead.

## R131. The rename's second review round, ruled (2026-10-20)

Review round 2 raised four findings, none a blocker. Fix round 2 fixed all four, and check-all passes end to end at 44e7627. Its two plan gaps:

- **G88, ruled:** the cutover's remedy names the restore's new stop.
  - If the window's restore cannot copy the backup whole into Baton's data directory, it stops for the owner and starts nothing.
  - At that point the data directory as the conversion left it is kept at `DIR.failed-<stamp>`, and the backup is whole.
  - The data directory holds a partial copy, which is moved aside before the backup is copied again; the old build then serves it.
  - Owner-sync's "Needs the owner" row for the cutover says so.
- **G89, confirmed:** the rename plan's rulings are cited as "R115a, ruling N", so no bare "ruling N" names two rulings in one tree.

## R132. Goals and arcs: the owner's second batch, and a picture rule (2026-10-20)

- **BAT-D18, arc steps** (replacing BAT-D11): B. Arcs have a workflow of their own, edited on its own tab. Arcs never appear on the board.
- **BAT-D14, who files ideas:** A. Anyone, agents included; agents' ideas wait in a quiet list.
- **BAT-D15, where long designs live:** B. **Design documents live in Baton**, with comments on each section. The owner, verbatim: "It'd be good to be able to see designs here and comment on them directly. It makes it centralized and easy to find things, as well as let us embed pictures and other work. Ideally it can also provide tools to agents to help keep it up to date, find references to things that need updating, etc. It also helps us reduce bloat from the git repos".
  - This is a feature of its own, a **design-docs step**: documents with sections, versions, comments per section, embedded pictures (slice 4's attachments), and agent tools to read a section, propose an edit and find references that need updating.
  - It follows slice 4, beside the arcs step, and is planned, drawn and put to the owner like every other step.
- **BAT-D16, tickets before plan approval:** A. Allowed, but flagged.
- **BAT-D17, accepting the outcome:** A. The owner accepts, after another agent's review against the approved plan.
- **Pictures on decision cards** (BAT-17, the owner on 2026-10-20): each option's pictures sit inside its card, one or several as a strip, never beside it. This amends R127's slice 4 piece.
- **Batch 3 is up:** BAT-D19 to D24.

## R133. Pictures on decision cards, as redrawn (2026-10-20)

The redrawn proposal (`docs/design/blend/decision-visuals*.html` and `.md`) puts each option's pictures inside its card, as the owner asked (R132). It replaces three parts of R127:

- **"A picture beside each option":** an option carries up to 8 pictures, each with an optional caption of up to 40 characters, shown inside its card under the option's text.
  - One picture shows as a thumbnail; several show as a strip, the card showing the first four and "+n".
  - The viewer steps through that option's pictures, and Compare sets two options side by side.
  - A picture never chooses.
- **The picture size on a desktop:** 128 × 80 thumbnails by default. The trade is measured in the proposal: with three options, the third falls under the Send bar at 1440 × 900. It is ruled at slice 4's contract, with the owner shown the strip, a compact strip and the plan's chips.
- **The phone:** "Look first" comes before the options. The first screen then shows the question, what to look at and the first option's text, and the pictures follow as the owner scrolls.

## R134. The rename's third review round, ruled (2026-10-20)

Review round 3 raised two findings, neither a blocker. Fix round 3 fixed both, and check-all passes end to end at 5477ced.

- **G90:** the report's `rows_changed_by_rule` counts a config.change proposal that only R8 changes under R1's proposals as well as under R8, as the oracle and the tool both do. R1's row in the plan reads "every proposal any rule changed". Only a count in the report is affected, never data, so no code changes.
- **The oracle's independent check:** R116a's 21 regenerated connection.add targets are hand-checked at the fresh confirmation, by a reader who is neither B2 nor B3. The second reader's tools are kept with the coordinator, outside the repository.

## R135. Goals and arcs: the owner's last two batches (2026-10-22)

The owner answered every remaining card on BAT-16.

- **Steering (batch 3):**
  - BAT-D19, work outside Now: A. Agents are offered nothing outside Now except shaping, which counts against Capacity and can be paused.
  - BAT-D20, sharing agents between arcs in Now: B. Each arc in Now gets at least N agents, 1 unless the owner changes it, and rank decides the rest.
  - BAT-D21, what a pause does: A. Hold: agents finish their step, then hand off.
  - BAT-D22, paused tickets and column limits: A. Paused tickets leave the column's count, and the header shows "n paused".
  - BAT-D23, across workspaces: A. A read-only view now, with a shared limit considered later.
  - BAT-D24, pausing a parent arc: A. A pause holds the smaller arcs inside it. The owner, verbatim: "Will there be a way to set an exception for smaller/sub-arcs to continue in case they're important, or is that option B? It might be good to be clear in the UI/UX that this will pause the other arcs and let you tick/untick to include/exclude or something?"
    - So the pause dialog lists the smaller arcs it will hold, each ticked by default.
    - Unticking one keeps it running, and the focus records that exception.
- **Releases and budgets (batch 4):**
  - BAT-D25, what a release holds: A. The arcs in Now, with loose work kept apart.
  - BAT-D26, the release date: A. One line of facts per arc against the date, in words, with no forecast.
  - BAT-D27, the budget: A. A limit on agents at once now, and later a budget in agent-hours per arc.
  - BAT-D28, token figures: A. None at first; later an optional figure agents report, never enforced.
- **What follows:**
  - The goals-and-arcs design is revised for every answer (R126, R132, this ruling) and the design fixes.
  - The pause dialog with its tick list is drawn.
  - The arcs step is planned to follow slice 4, beside the design-docs step (BAT-19).

## R136. The look step's contract, ruled (2026-10-22)

The contract (884d09e to 0e45428) and B4's measurements (06a3b35 to c1f6ca3) are accepted.

- **C4, the one-screen budget:** proceed. With every block at its cap and the approval call above the summary, the ticket's summary column ends at 802 px at 1280 × 800: 2 px over. The blend's own page ends the same case at 831.
  - As section 11 says, the ticket fixer tightens gaps first and never touches the caps, the type or the 800.
  - Only a conflict that remains after that goes to the owner (ruling 12).
  - Spec 25's at-cap case stays as written and must pass.
- **The before inventory's departures,** all accepted:
  - KIT-9: the "Skip to content" link stays (WCAG 2.4.1).
  - BAR-10: Decide's link keeps its hidden comma for screen readers ("Decide, 2").
  - BAR-14: the workspace switcher stays a select-only combobox (R121b), drawn as the blend draws it.
  - TEAM-2 and TEAM-12: buttons keep accessible names that carry their subject (WCAG 2.4.6); their visible words are the blend's.
  - TICKET-18: Details keeps the workflow's fields as built, since they are real data.
- **The written layouts** (`docs/phase-2/look-step-layouts.md`) are accepted as the spec for the pages the blend does not draw. That includes B4-G7's readings:
  - /approve is the code form, then a request's card;
  - Change, Other, Delegate and Override are modes inside the card;
  - the dialogs are Change kind, Withdraw, Amend and Reopen.
- **Gaps:**
  - B4-G1 to B4-G6 are accepted as recorded.
  - CG1 to CG6 are accepted. CG4's built behaviour stands, and B1 adds its guards (me_update_palette, me_update_shortcuts).
  - CG5's arrows and ⌘ fall back to the system font, as in the mock-ups.

## R137. The look step's builders, ruled (2026-10-22)

B1 Server (dabd262 to dc98f93) and B2 Kit (4773927 to f031315) are accepted. Neither blocks. Their gaps:

- **B1-G1 to B1-G4,** accepted:
  - the every-actor-reads-slate check runs in every upgraded world;
  - C4 states the 800 px end as S8's requirement, which the ticket fixer must meet (R136), and its heights are checked again against spec 25 once that fixer lands;
  - C4's other rows stay as the design's caps;
  - me.update records a named palette or switch even when its value is unchanged, as it does for the theme.
- **B2-G1:** the account page's fourth group, Revoked, is accepted. It is drawn in the frame of the three groups the blend shows: a danger "revoked" badge, and no action. This fixes BAT-18 (c78065f, spec 10).
- **B2-G2:** the two paths outside B2's list (lib/myConnections.ts with its test, and spec 10) are accepted.
- **B2-G3:** the folded Decide is named "Decide, 2", with its breakdown as the description, as R136's BAR-10.
- **B2-G4, for the page fixers and B4:** the kit's changes move label, dialog and chord numbers on their pages. They read them against the blend, and specs follow the kit.
- **B2-G5, for B4:** the inventory's snapshot parser unquotes lines with text after the colon.
- **B2-G6:** the menus' current-page fill is checked by the anchor table and a structure spec in p32 to p39.

## R138. The board fixer, ruled (2026-10-22)

The board, its states and the peek (947220d to 962d748) are accepted. Its proposed departures are all accepted:

- **B3B-D1:** New ticket's accessible name leaves out its drawn key C, which `aria-keyshortcuts` carries.
- **B3B-D2:** Filter's panel is the kit's disclosure group "Filter the cards", not a dialog.
- **B3B-D3:** the peek's title keeps the plan's sheet-title role, 19/26.
- **B3B-D4:** Open findings' heading carries its count in its name, as R136 accepted for Decide's count.
- **B3B-D5:** the search field keeps its right padding for the clear button.
- **B3B-D6:** the kit's link button keeps a transparent hairline and radius, which draw nothing.
- **B3B-D7:** on a phone, the state tabs bring the chosen tab to the strip's middle (R2-15).

Its gaps go where it says:
- B3B-G1's two additive kit props stand.
- PEEK-4 and the peek's ticket parts are the ticket fixer's (B3B-G2, G3).
- "No assignee" stays mapped on the board (B3B-G4).
- p12, 15-contrast and p25 go to the Decide and ticket fixers and B4 (B3B-G5).
- The phone tab's regex is B4's (B3B-G6).

A builder's note that starts "Nothing blocks" or "Not blocking" no longer stops the run. Departures it lists are ruled at the next stop or at the confirmation.

## R139. The ticket, Decide, Team and the other pages, ruled (2026-10-23)

The B3 page fixers for the ticket, Decide, Team and every other page are accepted. All their proposed departures are accepted, for the reasons each gives in `docs/phase-2/look-step-results.md`:

- B3T-D1 to D12 (ticket).
- B3D-D1 to D12 (Decide and a decision's page).
- B3TM-D1 to D6 (Team).
- B3O-D1 to D6 (the other pages).

They fall into a few kinds:
- **Accessibility:** names that say what a control does, headings that skip no level, keys in `aria-keyshortcuts`, focusable regions that scroll, and counts heard after a comma.
- **Kit patterns:** radio groups for chips, native disclosures, a dialog that fills a phone when it holds several fields, and the search field's room for its clear button.
- **Real data the mock-ups do not draw:** the summary's flags, Related decisions, the workflow's fields, the request card's facts, and Not found's second line.
- **Safety rules:**
  - the code field on /approve stays (ruling 4);
  - each permission's helper stays visible (R95(a));
  - a polled view never claims to be live (R2-49);
  - while a Send's window runs, the card's other ways to answer are disabled.

Two rulings beyond those:
- **B3TM-G2:** team.html's CSS draws two hairlines under "Waiting for you" because of a selector that never matches. The app follows the mock-up's intent, one hairline.
- **B3O-G4:** a failed read keeps the kit's danger notice with Try again on every page. A failure is not an empty state, and the notice offers the way out.

The run moves on to the full checks.

## R140. The look step's last review round, ruled (2026-10-24)

Review round 3's fixes (314e0eb to deeb599) are accepted: RL3-01, RL3-02 and RL3-04 are fixed at their causes, and check-all passes end to end at db86094.

- **RL3-03 and RL3-G4: departure RL3-D1 is accepted.** At 1000 pixels and wider, the ticket's description shows the 200 characters the current-state view keeps, where `ticket.html` draws it to its six lines. Reasons:
  - the whole description stays one click away, since Show more reads `summary.get`;
  - the layout is as drawn: the 452-pixel summary panel and its six-line clamp are built, and a phone fills them;
  - branch (b) moves a budget the owner holds;
  - branch (c) would replace R2-69's preview after the last review round, with no reviewer to read it.
  The owner's message lists RL3-D1 with its captures. Whether to raise the view's cut or fill the six lines with one more read goes to the owner as a decision after the step lands.
- **RL3-G1:** the plan says what is true now. A refused account change reads the account again, and the page puts back its last read only when that read also fails.
- **RL3-G2, RL3-G3, RL3-G5 and RL3-G6** stand as the fixer settled them: short words for the three longest phone-bar statuses, with the whole sentence for screen readers; the focus rule matching only text fields; the specs as the stylesheet fixes' checks; and the bar showing what Approve grants when nothing stops it.

The run moves on to pinning the release guard and a fresh confirmation, after the current quiet window on this Mac ends.

## R141. The look step's first confirmation, ruled (2026-10-24)

The fresh confirmer found one discrepancy and nothing else. check-all passes end to end at 59c0622, and every other page matches its mock-up in all four looks.

The discrepancy: on a phone, the Answer tab drops its search field and its folded Filters once its last card is sent. `decision-phone.html`'s second screen draws both under the sent card. No accepted departure covers it.

- **It is fixed to the mock-up, not accepted as a departure.** The mock-up draws this state, and keeping the tab's tools is a small change.
- The fixer also looks for the same pattern elsewhere: a tab or list whose tools vanish when its last item leaves it while a mock-up keeps them.
- A spec case covers the unfiltered path from Send to the sent card, which the Decide fixer's captures never compared.
- A second fresh confirmer runs check-all end to end, re-captures Decide and the phone screens in all four looks, and spot-checks the other pages.

## R142. The look step closed; the description's cut follows the owner's answer (2026-10-26)

The look step is confirmed at 645870f and live on the owner's Baton as 2ff6f79.

**The gaps the fixers settled within the plan are accepted as settled.** No earlier ruling named them:
- RL1-G1 to RL1-G3: All workspaces in the bar; every evidence link; the hosts that open on one network or one computer.
- RL2-G1 to RL2-G3: two keys side by side on touch sharing the room between them; S8's text; the lane head wrapping at 390 where `board-states.html` draws it past the screen.
- CF-G1 and CF-G3: Ratify's sent state; no batch control on an emptied tab.
- B3T-G5: the glance value at the row's end, where a mock-up rule collision moves it.
- B3D-G4: the phone's bar see-through on every page, as on the other pages.
- B3O-G3, B3O-G5, B3O-G7 and B3O-G8: the composer's tabs; `/approve`'s 1,000-pixel frame; three states as built; the Send bar on a request's card.

The owner's page of departures lists the ones a person can see.

**BAT-D29: the owner chose B.** The ticket's current-state view keeps 400 characters of the description, not 200, so a typical description shows whole on a wide screen. This supersedes departure RL3-D1.
- The hosting step carries the change, because it is a server change and that step is the next one built.
- It covers:
  - `ViewNotesChars` in `internal/ticket/summary.go`;
  - the golden-size tests;
  - appendix C1's header-and-summary row and the never-cut table, at the measured figure, which must stay within the 12 KB bound;
  - every doc that gives the 200.
- Web specs that assert the 200-character cut may change with it. No web source changes.

## R143. The build order after BAT-D30, and lanes (2026-10-26)

**The order.** The owner answered BAT-D30 with B: all of slice 4 right after 2c. The proposals and GitHub steps come later. The order is now:
1. the hosting step;
2. 2c;
3. slice 4;
4. 2d;
5. slice 3;
6. the find step;
7. the proposals step;
8. the GitHub step;
9. slice 5.

The find step's place after slice 3 is the coordinator's default; the owner may move it.

**Migration numbers.** Goose refuses a database that lacks a number below the highest one it has applied, so a step that lands later always numbers higher:
- 2c keeps 08000 to 08007;
- slice 4 takes 08100 onward;
- each later step numbers above whatever landed before it, renumbering at its contract if its plan says otherwise (R119's rule, made general).

**The hosting step also carries G16: Baton serves its own command-line builds.** The owner asked for `baton.exe` as a build that updates with new versions rather than a file handed over.
- **The builds:** a server flag names a directory of builds of `baton` for Linux, Windows and macOS on amd64 and arm64, made from the server's own commit at each upgrade, with a manifest holding each file's SHA-256.
- **The operations:**
  - one lists the builds;
  - one downloads a build per system and architecture.

  Both answer on the API hostname behind Access without a Baton credential, the one other exception beside `/v1/enroll` in G4's guard test.
- **The account page** links the builds for a person.
- **`baton update`:**
  - fetches the build for its own system from the server it is enrolled with, through the same Access headers;
  - checks the checksum;
  - replaces itself. On Windows it renames the running file aside first.
- **The CLI says when the server runs a different build,** suggesting `baton update`.
- **GitHub releases are not used.** The repository is private, publishing needs the owner each time, and a release can drift from the server it talks to.

With R142's BAT-D29 change, this joins the hosting step's plan at its ruling.

**Lanes.** Steps may run side by side, each on its own branch and worktree:
- **Light phases run in parallel:** plans, design rounds, contracts, builds with light checks, and reviews.
- **Heavy phases run one at a time on this Mac:** `check-all`, full Playwright runs, soaks and confirmations. Each is gated by its run's `heavy` argument.
- **During another session's timing window,** every lane in a build or test phase stops. Planning and design keep going.
- **Design rounds in parallel add pages** in `docs/design/blend/`, changing shared files only to link them.
- **A step that lands after another merges that step in before its `check-all`.**
- **The real limits are usage, which every lane draws on, and the one heavy run at a time.** More lanes shorten planning and building, not the checks.

**Lane 2, 2c,** starts now:
- its first stage is a design round in the blend for Needs me, the For you chip and the app bar's count (not calm, which is no longer the look);
- its contract re-anchors on the kit as the look step built it;
- it corrects RG-G1's lines (07500, 19 files).

**Lane 3, slice 4,** re-plans now, documents only:
- its dependencies on 2d, slice 3 and the GitHub step are cut or moved, and the GitHub mirror's re-publishing goes to the GitHub step;
- it adds R127, R132 and R133's pictures inside each decision option, and BAT-17;
- it re-anchors on the blend kit, with a design round;
- it numbers 08100 onward;
- it is adversarially reviewed, then ruled.

Its build starts on top of 2c, once 2c's check-all passes.

## R144. The hosting step's plan, ruled (2026-10-26)

The plan at ec73969 is accepted, with its review's dispositions (H1 to H15) and its gaps PG1 to PG19. The rulings it asks for:

- **Before the build,** `phase-2-build` is merged into `hosting-step`, bringing R142 to R144.
- **RQ1:** BAT-D29's three web files may change, because none of them is UI code. They are:
  - the generated line in `web/src/api/schema.d.ts`;
  - one comment in `web/src/api/queries.ts`;
  - spec 25's expectation.

  R142's "no web source changes" means no change to the UI's behaviour, and that holds.
- **RQ2: G16 becomes a step of its own, the builds step.** It follows the hosting step (the plan's option C).
  - The hosting step builds G4 to G15 and BAT-D29. Its plan's section 10 records the split, and nothing in it is built here.
  - The reason: G16 gives a process on the server's host a way to run code on every remote host that updates (T1), and its security design is unreviewed. That should not delay the agents' address, which is the step's purpose.
  - The trust root is the owner's choice, asked as a decision card. Option A, the owner signing each upgrade's builds off the server's host, is recommended.
  - The builds step gets its own plan, a security-first review and a drawing of the account page's builds section in the blend. Its download is a registry file answer, designed with slice 4's attachments, which need the same.
  - Until it lands, a remote host installs `baton` by hand from G13's recipe, checked against the build's SHA-256 list. The coordinator hands the owner the Windows build once the hosting step lands.
  - **The label:** R143's "G16" collides with the hosting plan's G16 (per-credential rate limits). The builds step's items are numbered CB1 onward.
- **RQ3:** the import graph places:
  - `internal/edgetest` with `allowed["internal/edgetest"] = {"api"}`, and in `nothingAbove`, so no product package imports it;
  - `tools/fakeaccess` with `toolExtra["tools/fakeaccess"] = {"edgetest"}`.
- **RQ4:** the step's scope lists the web files above. The hosting plan's decision 6 kept the step clear of web files while the look step was building. The look step has landed, so that reason has passed.

## R145. Slice 4's re-plan, ruled (2026-10-26)

Slice 4's plan as re-anchored for R143 is accepted, at 1014c66 on `slice-4`, with its review's dispositions (S4R-01 to S4R-26). Its design round is accepted: `attach.html`, `decision-pictures.html`, `decision-pictures-phone.html`, `lint.html`, `slice-4.css`, `attach.md` and `templates.md`.

- **Rulings 16 to 38** are accepted with the defaults the plan builds, except:
  - **Ruling 20, the pictures' size on a desktop,** goes to the owner now as a decision card, so the answer is in hand before the contract.
  - **Ruling 38 (S4R-10): `looks` belong to 2c (R127).** 2c's re-anchored plan fixes their shape, storage and budget, ruled at 2c's design stop. If 2c's plan leaves them out, ruling 21's fallback applies, and slice 4 builds them in 08104.
- **S4R-01: 2c's block in `blend.css` stands.** The 2c design round was told it could add its new components' styles there, marked as 2c's. Slice 4's parts live in `slice-4.css`, and a trial merge is clean. Merge order: 2c lands first, then slice 4 merges 2c's confirmed commit.
- **The other plans' stale lines** are corrected at each plan's own re-anchor (R143's rule): the GitHub plan's mirror hook, the proposals and find steps' migration numbers, 2d's Reorder and Diff, slice 3's review-verdict seed, and `rulings-to-plans.md`'s missing rows.
- **The build** starts on top of 2c once 2c's `check-all` passes and `looks` are settled, as the plan's section 13 orders it.

## R146. 2c's design round and re-anchored plan, ruled (2026-10-26)

**The design round is accepted** as revised for its critique (B1, S1 to S10 and N1 to N8, at a92d569): `needs.html`, `needs-phone.html`, `board-2c.html`, `ticket-2c.html`, `decision-2c.html` and `needs.md`. The re-anchored plan is accepted at a0259fb.
- **Gaps settled as the round reads them:** DR-G1 to DR-G6; DC-G1 (the count line is a shown row, so "Acknowledge these" takes it); DC-G2 (the board's ticket panel goes through the review step, and its Next follows the board's own cards); DC-G6; DC-G7.
- **DC-G5:** `index.html`'s markdown sample is redrawn at 2c's merge, with the quieter marks (R65).
- **DC-G3, the ticket's first screen at the write limits:** S8 reads as RL2-G2 read it.
  - At the write limits a block starts in the first screen and may run below it. The summary panel stays whole in the first screen.
  - The build measures the ticket at 1280 × 800 in spec 25's at-cap world.
  - If the summary panel is cut, that is a defect. Columns ending past 800 because 2c's links line and Waits are at their caps are not.
  - The owner's departures page lists this.
- **DC-G4, Items within C4's 6 lines:**
  - an item without `done when` takes one line, and one with it takes two;
  - the block shows as many whole items as fit in 6 lines, then "n more";
  - no cap changes.
- **Ruling 33, a decision's `looks`, is accepted as the plan words it:**
  - `fields.looks`, up to 4, in a `looks` column added by 08007;
  - an option's `look`;
  - the card's budget, before the evidence;
  - Look first as `decision-2c.html` draws it.

  The raise form takes no looks in 2c; agents add them through the API. Slice 4's drawn raise form adds looks beside its pictures, so slice 4's ruling 21 fallback is not used.
- **Ruling 34, `baton wait` behind Cloudflare,** is accepted as recommended:
  - each call asks a wait of at most 90 s;
  - edge error pages back off as R93 has it;
  - an Access sign-in exits 4, and a refusal 2;
  - a 524 exits 1.
- **RA-G7: `hosting-step` is merged into `slice-2c` now,** since it is built with light checks. B3 then builds `baton wait` on the hosting step's client. Later fixes arrive through the merge of `phase-2-build` before 2c's `check-all`. `phase-2-build`, with R144 to R146, is merged first (RA-G1).
- RA-G4, RA-G5, RA-G8 and RA-G9 stand as settled.

## R147. The builds step serves every operator (2026-10-26)

The owner answered BAT-D31 by pointing out that Baton is for anyone running their own server: people must be able to use the CLI with their own servers and hosts without the owner's or the project's approval. The card wrongly framed a product design as the owner's own setup. R144's builds step is therefore designed per server:

- **Each server's operator controls its own builds.** A server serves `baton` builds for its clients from the operator's own build directory, made from that server's own commit. Nothing involves the Baton project, a central service or anyone's approval.
- **Default: a CLI trusts the server it enrolled with,** as it already trusts that server with its connection token.
  - `baton update` fetches over the same TLS connection, with the same Access headers, and checks the build's SHA-256 from the server's manifest before it replaces itself.
  - It runs only when a person or agent asks; nothing updates on its own.
  - The README states the risk plainly: an operator who lets other processes write the server's host also lets them reach every host that updates.
- **Optional, per server: the operator requires signed builds.**
  - The operator may name a public key with a server flag, and sign each manifest with the private key kept off the server's host.
  - A CLI learns the key at enrolment, pins it, and from then on installs only manifests that key signed.
  - Operators who never set a key never meet any of this.
- **BAT-D31 is closed:** its options described one server's setup, not the product. Whether the owner turns signing on for their own server is a separate, later question, asked plainly when the builds step lands, as owner-only configuration.
- The builds step's plan (CB1 onward) follows this ruling.

## R148. Pictures on decisions start at 128 × 80 (2026-10-26)

The owner answered BAT-D32 with A, and said: "I wonder if it should be even bigger so we can see some details at a glance, or have a setting to allow users to toggle between larger or not. We can start with 128x80 and see."
- **Slice 4 builds 128 × 80 on a desktop and 112 × 70 on a phone,** as drawn (its ruling 20).
- **The size is one kit value, not a figure repeated across pages,** so a larger size, or a per-account setting beside palette and shortcuts, is a small change later.
- **A backlog ticket keeps the owner's idea:** a larger size or a per-account picture-size setting. It is revisited once the owner has used pictures on real decisions.

## R149. 2c's contract, ruled (2026-10-27)

The contract at 0fd5c6a is accepted, with its gaps CT-G1 to CT-G14 settled as recorded.

- **CT-G3, (b): a ticket's parent is set and cleared through `link.add` and `link.remove`,** with the kinds `child-of` and `parent-of`.
  - The command sets the ticket's `parent` and writes no link row, as `ticket-2c.html`'s composer draws it ("This ticket is a child of / is the parent of").
  - `ticket.create`'s `parent` stays as built.
  - `decision.record`'s further fields go under a `fields` object, as `decision.raise`'s do, so a recorded decision takes `about` and `looks` there.
  - Budgets-05's refusal form is unchanged, and every schema refusal still fits 1,536 bytes.
- **CT-G6: confirmed.** `proposal/needs.go` and the edge `needs → proposal` stand, since Approve lists proposals (section 0).
- **CT-G1:** the plan's Names table names every operation on one wait, item or link under its ticket's key, as 2a's entries are.

## R150. 2c's contract measurements, ruled (2026-10-27)

The measurements at 20d768d are accepted. Their four budgets over cap are ruled as follows.

1. **R61's never-cut set takes the 14 KB branch,** as a reversible default recorded in owner-sync.
   - Measured, the set is 10,703 bytes with 2c's waits block, over R61's target of 9,938 but within 12 KB.
   - Reaching the target would cut waits to two rows, or cut decisions, hand-off or summary. R61 names that condition for this branch.
   - C1's cap becomes 14,336. B1 writes C1's measured table and C2's smallest `budget=`.
   - 14,336 less slice 3's 2,350 leaves 1,283 bytes beside 2c's set.
2. **The card's budget is 700 bytes, as the code has had since slice 1** (`CardBudget`, `TestGoldenSizes/cards`).
   - The plans' 360 was never true at the write limits. R84d, X-17, the 2c plan's section 5 and its ruling 18 now say 700 (R114).
   - 2c fits within it, keeping 40 characters of the title at the write limits.
   - CM-G7 stands: the GitHub and find steps' contracts must fit within the 40 bytes left, or rule the card again.
3. **`decision.list`'s row carries one `looks` count, not `look_counts`.** That is all the row's "n mock-ups" mark needs.
   - B1 measures again.
   - If the row is still over 360 at the write limits, its budget becomes 400, as a reversible default in owner-sync.
4. **O1's core `tools/list`:** 2c's widening stands.
   - The trim is slice 5's.
   - Slice 5's contract measures on the registry's own OpenAPI schemas, where trim step 1 alone is not enough.
- **CM-G2:** an external wait's condition is cut to 100 characters in all, not per member, so C1's waits row holds 1,500 bytes.
- **CM-G6:** C1's modelled rows are replaced by the measured ones. Slice 3's contract measures its claims row the same way.
- B2's list stands, with the five specs that assert the interim approval affordances, and `NotHereLinks`.

## R151. The hosting step's full check, ruled (2026-10-27)

The full check at 0cf6fff is accepted (1d3afe7):
- check-all's first run passed every step end to end;
- the second failed only at FT1, and every step from there on passed when run by hand;
- the six builds and the Windows and Linux vets pass.

- **FG2: the hosting step commits FT1's fix,** an exception beside R144's three web files, because it is a test, not UI code.
  - The fix is one line in `web/e2e/p19-permissions.spec.ts`: wait for the Agent field to read `coord-1` before Add connection, as spec 10 already waits for `impl-1`.
  - Its check is p19 thirty times on phone with PostgreSQL, where the race showed.
  - No third check-all end to end: the change is to one spec, and every review fix round runs check-all at its end.
- **The UI note becomes a product defect, filed for the next UI step:** pressed before the agent list loads, Add connection does nothing and says nothing. It should wait for the list, or say why it cannot add yet.
- **FG1** is a note for the builds step: a build's commit does not say which UI it embeds, because `web/dist` is ignored by git. Agent hosts use the build without the UI.
- The review rounds start.

## R152. 2c's builders, ruled; an integration pass before check-all (2026-10-27)

B1's server (5 commits), B3's needs, feed, wait, upgrade, demo and soak (17 commits) and B2's UI (13 commits) are accepted, with their settled gaps.

**One integration pass runs before check-all,** in 2c's worktree, with light checks:
- **B2-G17, a product defect:** FYI's `wait.Check` reads only `wait.satisfied`, so a wait its party closes (`wait.closed`, state satisfied) never reaches the assignee's FYI. Fixed at the cause, with a test that fails without the fix.
- **B1-G4, one owing rule:**
  - who owes each wait kind is worked out by one function per kind (`wait.OwedFor`, `ApprovalOwedBy`), which feeds `owed.list`, `needs.get`, `board.get` and `ticket.list` alike;
  - `owed.list` follows the `owed_from_target` guard;
  - TestOwedMatchesBlocked keeps every reader agreeing.
- **Fields the UI needs, added within each row's budget and measured:**
  - B2-G1: an approval row's state name;
  - B2-G5: an owed decision row's kind, and an item row's ticket title;
  - B2-G18: a wait's reason in `WaitBrief`;
  - B2-G19: the move a blocked ticket waits on, in the decision view;
  - B2-G21: a satisfied wait's target in FYI rows.

  B2 then uses them, as `needs.html` and `ticket-2c.html` draw. A field that cannot fit its budget is left out and recorded, never squeezed past a cap.
- **The demo's step 11:** the demo waits with `--all` for the burst it expects. Ruling 25's rule stands: `baton wait` exits at the first matching event.
- **DC-G5 and B2-G10:** `index.html`'s markdown sample is redrawn with 2c's quieter marks.

**Rulings:**
- **B2-G8:** the Approve tab keeps Decide's toolbar and a polled mark. A polled view never claims to be live (R2-49).
- **B2-G11:** For you · Decide follows section 2's breadth (B3-G1). The review watches the count for noise; a noisy count is a named risk.
- **B2-G16:** `TicketPicker` stays in `components/` until a second page needs it.
- **B2-G20:** `/owed` and the role pages use Needs me's row form, the drawn page they belong to.
- **B2-G7:** Items at their caps follows the summary panel below the first screen. That is R146's reading.

2c's check-all waits for the hosting step's heavy phases. Heavy runs go one at a time, and the hosting step is nearer done.

## R153. Slice 4's contract and builds start now, on 2c's tip (2026-10-27)

The owner asked for more parallel work, and images are what they wait for.
- **Slice 4's contract and builds start now** in `wt-4`, after merging `phase-2-build` and `slice-2c`'s tip. That amends slice 4's section 13, step 3, which waited for 2c's `check-all`.
- 2c's interfaces are built and ruled (R149 to R152), and `looks` is settled (R146). Slice 4's parts are mostly new packages: attachments, storage, lint, templates and redaction.
- Slice 4 runs light checks only until its Check phase.
- **Before its `check-all`,** it merges 2c's later commits, then 2c's confirmed commit, as its step 5 already says. The upgrade fixture is made at 2c's confirmed commit.
- **Heavy runs stay one at a time:** the hosting step's, then 2c's, then slice 4's.
- Its contract may not change 2c's fixed interfaces. A change it needs goes to the coordinator, who routes it to 2c's lane.

## R154. The hosting step's review rounds, ruled (2026-10-27)

Both review rounds are closed, at cb4ab8e:
- **round 1:** S1 and S2 fixed, with nine nits;
- **round 2:** S1 fixed at its four causes, with N1 to N6;
- **check-all** passes end to end at d86a4e0 (run 2, exit 0).

Gaps R2G1 to R2G5 stand as recorded. The step goes to its fresh confirmation.

- **RV4 is the board's, not this step's.** Under load, `05-keyboard`'s desktop test once found no card focused after a keyboard move, though the move was done. Alone, the spec passed 20 of 20.
  - It is a race in the board's return of focus to a moved card, or in the spec's wait.
  - 2c's lane owns it, since 2c changes the board's move flow. It needs a test that reproduces it under CPU stress, and a fix at the cause in the board or the spec.
  - It is filed as a bug on BAT.
- **A tooling defect fixed:** the workflows' stop rule treated a builder's "None. …" with a note after it as a stop. It now ignores a leading "None" or "Nothing", in all three lanes' scripts.

## R155. Slice 4's contract, ruled (2026-10-27)

The contract at 6bf1b0e is accepted, with its gaps CT4-G1 to CT4-G19 settled as recorded.

- **CT4-G3: `decision.list`'s row takes R150's standing fallback of 400 bytes,** recorded in owner-sync as a reversible default.
  - It carries the pictures count beside 2c's looks count, so Decide's row can read "2 mock-ups · 6 pictures".
  - TestGoldenSizes2cRows' row budget becomes 400, and B3 measures it.
- **CT4-G5 and CT4-G6 are confirmed:**
  - the import graph gains `core → api` for the fixed `Resolve` signature;
  - content and thumbnails are registry RawFile reads through core, so credentials, scope and membership are checked in one place. No `attach.ContentHandler`.
- **CT4-G11: `attach` joins the enrolment request's and the approval's scope lists,** beside the five bodies ruling 36 names.
  - A human approves every request and sees each scope it asks for, so asking for `attach` grants nothing on its own.
  - Ruling 31 stands: after the owner's upgrade, the coordinator's connections propose `attach` for the owner to approve.
- **CT4-G1:** the plan's section 2 names attachment operations under `/v1/tickets/{key}/attachments/{id}`, and redaction under `/v1/workspaces/{ws}/redactions`, as 2c's CT-G1 set the precedent.
- CT4-G12 stands: 08104's trigger relaxation and G6's function land in the build, while the file is unpinned.

## R156. Slice 4's contract measurements, ruled (2026-10-27)

The measurements at d8359ad are accepted. No cap rises.

1. **CM4-G1: the decision card with pictures stays within 8,192 bytes, by (a) and (b) together.**
   - **(b) The card's `refs` are compact:** id, ticket, state and size, about 120 bytes each. Who attached a picture is in `decision.get` only. A redacted picture's who and when is a handle and a time.
   - **(a) Past the plan's last step, before any text, the card cuts further,** in this order, counting each step:
     1. the answer's pictures, to a count;
     2. options' first pictures, from the last option;
     3. the looks' pictures.
   - Once no picture is left, 2c's existing overflow (evidence, then looks) makes room for the counts.
   - B1 builds `fitCard`'s picture rule to this. The card's picture strip shows the counts as "+n".
2. **CM4-G2: `refs` list only what the response's shown text, pictures and evidence cite.**
   - They are in bare form on cards, rows and the view.
   - They are cut with the text that cites them and counted under `omitted`.
   - An image whose entry is cut shows as typed, as section 6 says.
   - Section 5 gives `refs` a row in each budget. They are never in the never-cut set.
3. **CM4-G4: slice 4's widening of O1's core list stands.** The trim stays slice 5's, measured on the registry's own schemas, as R150 ruled for 2c.
- **CM4-G3 corrects R155's test name.**
  - `decision.list`'s budget is `api.DecisionRowMax`, asserted by TestGoldenSizes2b. B1 sets it to 400 there.
  - At the write limits a delegated row drops its question last, as its fit rule says.
- **CM4-G5:** the card's options use an output type of their own, so `images_omitted` never appears in the raise's input schema.
- **Needs me's decision rows** keep 2c's looks count only. The pictures count is Decide's, as section 6 asks.
- **B2 builds an upload helper** for the e2e specs (76 to 83 and 110 to 112), and the web upload request with progress, abort and the CSRF header.

## R157. Slice 4's server and storage builds, ruled (2026-10-29)

B1's server (18 commits to 66ba827) and B3's attachments, storage and integration (21 commits) are accepted, with their settled gaps. The UI build starts.

**B1-G8, the admin reads over budget:**
- **`lint_rule.list` and `lint_allow.list` are paged,** with each row cut to 360 bytes. A pattern or note cut short carries `truncated: true`, and `lint_rule.get` and `lint_allow.get` return the whole entry.
- **`template.get` stays whole, because the template's own limits come down until the worst case fits 16 KB.**
  - Agents create tickets from templates and need all of a template, so a cut template would break the read.
  - B1 picks the figures (fields, enum values, docs, sections and hints), measures the worst case and records it. The plan's limits are amended to match.
- **B1-G4: template versions take the redaction marker,** as events and answers do. Their insert-only triggers are relaxed to the marker's shape, because a redaction must reach every copy of the text (D6).
- **B1-G12: an upload keeps only the base name of its file part's filename,** and the directory part is never stored. Section 7's S7 row reads "dropped, not stored" in place of a 422. TestEveryTextFieldRefusesAbsolutePath holds that.
- **B3-G1:** B3's four edits in B1's paths are accepted (e9b6150, 1501d6a, 84b98e6 and 4352797). The optional `Release()` on a Prepare phase's value, called once the command commits or fails, is an additive change to slice 4's own contract, not to 2c's fixed interfaces.
- **B3-G2:** B1 adds an operator's read, `admin.storage`, giving each workspace's stored bytes and quota and the store's free space. Server admin's figures then draw from it (ruling 35, section 6).
- **TestUpgradeFrom2cWorld** waits for 2c's confirmed commit, as section 13, step 5 orders.
- **B1-G15:** the README says that a server whose PostgreSQL role owns `event` warns at every start, and how to give it a separate runtime role.

These B1 follow-ups run beside B2's build, in B1's paths. B2 builds Server admin's storage figures against `admin.storage` once it lands.

## R158. Slice 4's B1 follow-ups, ruled (2026-10-29)

The follow-ups at f43da3d to e6cfac2 are accepted.

- **B1-F1: a template version is limited as a whole,** in addition to the lower per-value limits.
  - Its fields and sections take at most 14,336 bytes as `template.get` sends them, so the worst case is 14,997 bytes on both engines in every script.
  - Per-value figures alone cannot hold a six-byte script. A version past the limit is refused with `template_invalid`, and the fix names the limit.
- **B1-F6:** `admin.storage` lives in `internal/attach`. The import graph keeps `workspace` from importing the store, and B3-G1 set the precedent.
- **B1-F2:** a template field allows at most 16 enum values. A field that mirrors a larger config enum is refused, with a fix naming the limit; mirroring a long list in a template is rare. Revisit it if the owner meets it.
- **B1-F3: an agent's template proposal is checked against the size limit when it is proposed, not only when a person approves it.**
  - A proposal is checked as its operation's own input, as B1-G6 already does for the lint.
  - A follow-up builds it now, with a test.
- **B1-F7: a workspace admin reads their own workspace's stored bytes and quota,** as ruling 35 asks.
  - It is `workspace.storage`, an admin's read of one workspace beside `admin.storage`'s operator-wide view.
  - The same follow-up builds it, and B2 shows it on the workspace's Config page.
- B1-F4 and B1-F5 stand as recorded. Because 08104 changed in place, a development database migrated before cfb38af is rebuilt before a template version is redacted. The owner's Baton is unaffected: it has never run 08104.

## R159. Slice 4's UI build, ruled (2026-10-29)

B2's UI (18 commits) is accepted, with its settled gaps.

- **B2-G1 is accepted.** The sanitiser never passes `<img>`. A picture in text is drawn only for an id that the read's `refs` list, from that ref's ticket and id. This is stricter than the list asked, and safer.
- **B2-G5 is accepted.** On a phone, the composer's tabs and tools sit on two rows, as `attach.html` draws them.
- **Cuts accepted:**
  - the template Preview panel (cut line 5);
  - WebKit runs of the new specs (cut line 11);
  - on the raise form, the picture menu, a look's picture, and uploads into the context. The API accepts all of them already.
  - The reviews judge B2-G7's undrawn details.
- **Before the Check phase, a B1 and B3 pass:**
  - **B2-G2:** `lint.scan`'s row hits carry their ticket, so the Lint page links each hit to its place.
  - **B2-G3:** `lint_rule.list` carries the built-in rules, `image-location`, `image-embedded` and the twelve text defaults, each with `builtin: true` and its words. The page then reads them instead of keeping constants.
  - **B2-G4:** `redaction.apply` refuses `version_conflict` when a target's field changed after the plan's `as_of_seq`, as section 2 says, with a test that fails without it.
  - **B2-G6:** the README gains B3's web sentences: pasting, the gallery, Withdraw, the redraw of a picked photo, and Server admin's figures.
  - **p12-kit and p36-targets** extend to the new kit parts.
- **Spec 18-accounts** fails because 2c makes Needs me the home page. That is 2c's to fix, and it reaches slice 4 through the merge of 2c before slice 4's `check-all`.

## R160. Redaction reaches a target's earlier values (2026-10-29)

The R159 pass (3bd92a8 to 1765cd7) is accepted. B1-P2 and B1-P3 stand as settled.

**B1-P1: `redaction.plan` lists every event that holds a target's earlier values, not only its current text.**
- D6 says a redaction reaches any stored text everywhere it is kept. A secret pasted into a title and then edited away lives on only in the older event, so the plan must find it.
- For each target, the plan lists each of the object's events whose payload holds an earlier value of that field, with the field's place in the payload. The admin ticks the ones to redact.
- `redaction.apply` redacts them with the marker, and the chain still verifies.
- The plan's search for other occurrences of 16 or more characters covers event payloads as well as rows.
- A test pastes a secret into a title, edits it away, then plans and applies a redaction. Afterwards no read and no event holds the secret, and `audit verify` passes.

**B1-Q1, ruled with R160 (2026-10-29): the current text can be left alone.** A target in `redaction.apply` may leave out its current text. The admin can then tick only the earlier values, and the field's current text is left as it is. The common case is a secret edited away while the current title is clean. The Redact… dialog offers "only the earlier values" whenever the plan lists any. A test redacts only the earlier values, and checks that the current title is unchanged and `audit verify` passes.

## R161. 2c's second review round, ruled (2026-10-30)

Fix round 2 (11 commits) is accepted, and check-all passes end to end at b6e1c86.

- **R2-S1 and RR2-G1: the web gets the controls.** `wait.cancel` takes a web session only, so without a control no one could cancel a wait at all. A person who added "is blocked by" by mistake could not undo it.
  - **Waits:** Cancel… asks for a reason, on a wait the viewer may cancel. Withdraw appears on a wait the viewer added.
  - **Links:** Remove.
  - **Items:** Drop… asks for a reason.
  - They are drawn first in `ticket-2c.html`, in the blocks' row menus, in the kit's menu and confirm-dialog pattern, then built to the drawing.
  - A Playwright case per control, including that an approval wait offers no Cancel.
  - README line 17 stays as it reads, because it is true once these land.
- **R2-S2 and RR2-G2: `decision-2c.html` at 390 binds the phone's Approve tab:**
  - a list with the batch button in its head;
  - search and filters;
  - Review rows, each opening the review step.

  2c's design round (R146) is the later, accepted design for this tab, and every approval opens the review step there. It supersedes `decision-phone.html`'s first-request-in-place for this tab.
- **RR2-G3 is accepted.** The sent line also names the person the approval wait was owed to.
- **RR2-G4 is accepted as built.** The held-move dialog follows the kit's dialog. It is listed among the departures in the owner's page.
- **RR2-G5 is noted.** Needs me's Assign… dialog sits inside its row.

A fix pass builds R2-S1 and R2-S2 before review round 3. Review round 3 then reads the controls and the tab against their drawings.

**R161's pass, accepted (2026-10-30), at 140a6bc to dc6a929:**
- R161-G1: Withdraw… asks for a reason, as `wait.withdraw` requires one.
- G2: a wait the viewer added offers Withdraw… alone.
- G6: the Approve tab shows its filters on a phone, as drawn.
- G8: on a phone, a page action over 32 characters moves under the title.
- G5, G7 and G9 are noted for review round 3.

## R162. Slice 4's full check, ruled (2026-10-30)

The full check is accepted: check-all run 6 at 5a46f15 passes every step end to end.

- **FC-G1:** the reviews go ahead on the merge of 2c at 53799a4. 2c's later commits arrive with the merge of 2c's confirmed commit before slice 4's confirmation, and the confirmer runs check-all on that tree.
- **FC-G2 and FC-G3 are required fixes in slice 4's fix rounds,** whatever the reviewers find:
  - `redaction.plan` scans the event payloads once per plan, not once per target;
  - a template version's redaction rewrites its row once;
  - the trigger's json_tree join uses EXCEPT, so it is not quadratic on SQLite.

  Each fix gets a size or timing test that shows the gain.
- **FC-G6: proposals become redaction targets,** their rows and their events alike, so a redaction reaches every copy (D6).
- **Process notes accepted:**
  - FC-G5: a build that adds an operation also runs `internal/auth`, `internal/identity` and `internal/api` in its light checks.
  - FC-G8: a lane names a defect in another lane's component on the board before fixing it, so two lanes don't fix the same thing.
- FC-G4 and FC-G7 stand as settled.

## R163. 2c's confirmation, ruled (2026-10-31)

The confirmation at d8ca2ce holds everywhere but fidelity:
- check-all passed end to end;
- the release guard pins 08000 to 08007;
- the upgrade from two 07500 copies wrote no event beyond the backfill;
- the one count equals Needs me's sections;
- no path approves in one tap;
- `baton wait`'s exit codes match A11;
- the results doc dispositions every finding.

A chosen design is a layout spec, so the three fidelity discrepancies are required fixes, made in a fold before the merge:
- **C-G1:** the ticket panel's Waits and Items heads offer '+ Add' and '+ Add item', as `board-2c.html` draws them. If the add form cannot live in the panel at 390, the fold stops and the coordinator rules.
- **C-G2:** the board's drop hint has the mock's padding, 8 by 12, with centred text.
- **C-G3:** the Waits block's count line names what is hidden, worded as `ticket-2c.html` and the critique's S10 disposition word it ("1 more: a question, owed by you").

Two nits go in the same fold. Both follow `decision-2c.html`'s Approve tab:
- **C-N1:** the 'Review ›' link is grey.
- **C-N2:** 'Show n more' is left-aligned.

The re-check's scope depends on the fold's diff since d8ca2ce:
- **The diff touches only `web/` and the results doc:** the run at d8ca2ce stands for:
  - the Go suites and the race step;
  - Playwright on PostgreSQL;
  - the soak and the demos;
  - the release guard and the upgrade.

  A checker then:
  - reconciles the fold's web unit, UI guard, bundle and SQLite Playwright runs;
  - captures the touched views against the design pages;
  - probes the panel's Add.
- **The diff touches anything else:** check-all runs end to end again.

## R164. 2c's re-check after R163, ruled (2026-10-31)

The re-check at 3422127 holds:
- C-G1 to C-G3, C-N1 and C-N2 match their design pages in all four looks at 1280 and 390.
- The panel's Add lands a wait and an item and sends nothing else.
- No path approves in one tap.
- Nothing else moved.
- The diff stays in `web/` and the results doc, so the run at d8ca2ce stands.

**D1 is applied, with no new fold round.** The Waits count line's padding is 7.5 by 16, so one line stands 40 tall, as the blend draws it. Spec 55 pins the height. A two-line count line keeps its words clear of the rule above at both widths.

Two nits ride with D1, both from the same design pages:
- **FF-G4:** the gap before the Approve tab's Review chevron is 5px, as `.qrow-u` draws it.
- **'Show n more'** on the Approve tab is 14px, as `decision-2c.html` draws it.

The fold's gaps:
- **FF-G1 is accepted.** The Waits block reads the hidden waits once per view change, when the view hides any.
- **FF-G2 is accepted as built.** Several hidden waits are named by kind and by who owes them, joined with semicolons, and the line wraps within the block.
- **FF-G3 is accepted.** In the panel, an empty Waits or Items head offers Add, as the ticket page does.
- **FF-G5 is superseded by D1.**

**When the apply's focused checks are green, 2c is confirmed** and merges into phase-2-build. The checks:
- each new assertion red before its fix;
- specs 50, 55 and 56 and p28 whole;
- the screens pass;
- the build with its bundle check.

## R165. Slice 4's review round 1 fixes, ruled (2026-10-31)

Fix round 1 is accepted: S1 to S5 and the shoulds are fixed, with check-all run 7. The gaps it left:

- **RR1-G1 is accepted.** One actor sends at most two uploads at once. A third waits 10 s, then gets 429 rate_limited, and the web sends two per page. The README and plan section 4's upload row both say so.
- **RR1-G2 is accepted.** Section 3's meta limit reads: 20 pairs, names of 1 to 40 characters (a-z, 0-9, '.', '-', '_'), values 200.
- **RR1-G3 is accepted.** It affects development databases only, because the owner's Baton has never run 08104. Slice 4's pin stage freezes 08100 to 08104.
- **RR1-G4: an occurrence search lists the events of an object whose table redaction does not change** (lint rules, workspace config, members). Each such event carries a need that names the object, while the object's current value still holds the words:
  - such an event cannot be ticked alone;
  - the refusal's fix says to edit the object first;
  - once it is edited, the event's earlier values can be redacted (R160).

  An operator always sees every copy (D6), and a redaction never reports a removal it did not make.
- **RR1-G7: the Go client and `baton attach` write JSON without HTML escaping** (SetEscapeHTML(false)), so the web, the CLI and the client count the same bytes against the 16 KB form budget. The budget stays at 16 KB. At the pair limits, four-byte characters get the clear 413 naming meta, and the README says the budget is in bytes.
- **RR1-G5 and RR1-G6 stand as settled.**
- **N5's phone Look first row is accepted as a departure.** The label is the link, with ↗ inline as on the desktop tile, so a screen reader announces it once. It is listed in the owner's departures page.

A fix round builds RR1-G4 and RR1-G7, each with a test that is red without it.

## R166. 2c confirmed (2026-10-31)

R164's apply is accepted, with every owed check green:
- D1 (6f55f8e): one Waits count line stands 40 tall at both widths.
- FF-G4 (8e4cfe1): the Review chevron's gap is 5px.
- N3 (98f58a3): 'Show n more' is 14px.
- Each new assertion was red before its fix.
- Specs 50, 55, 56 and p28 pass whole, as do the screens pass, the build and its bundle check.
- The diff since d8ca2ce touches only `web/` and the results doc.

R164's two-line clearance is measured on the ink. At 390, a two-line count line's ink stands about 4px below the rule. Its word boxes overlap the rule by 0.5px, because the link's 44px touch target and its margins set them. This is accepted, and the touch target stays.

With R163, R164 and this apply, slice 2c is confirmed at 81bc6a7 and merges into phase-2-build. The upgrade of the owner's Baton follows, after the current quiet window on this Mac.

## R167. Slice 4's R165 fold, ruled (2026-10-31)

The fold is accepted: RR1-G4 and RR1-G7 are built, and the text items are in the plan. Its gaps:
- **R165-G1 is accepted.** A held event carries an `edit_first` list (object, id, field) beside its needs, because a held object is not a target the apply can take.
- **R165-G2: no value is held for good.** Some values can never be edited:
  - a retired template's `retire_reason`;
  - a removed lint rule's or allow entry's rule and pattern.

  Each of these becomes a redaction target itself, and the redaction rewrites that field in its row and in its events together. A fold builds it, with a test that is red without it.
- **R165-G3 is accepted.** A member's hold reads the handle and the roles, which is the safe side.
- **R165-G4 is noted for a follow-up, not slice 4.** Copies on the instance's own stream, such as `workspace.created`'s name, are outside a workspace's search. Redaction across the whole instance is a follow-up card.
- **R165-G5 is accepted as built.** A held event's box stays off, with words that name what to edit.
- **R165-G6 and R165-G7 are accepted.** The README says the 16 KB budget counts bytes as each client writes them.
- **N5's departure is recorded in the results' Departures table.** The owner hears of it with slice 4's confirmation.

Slice 2c is confirmed (R166), and its merge into slice-4 lands before this fold. The fold first checks that the merge builds: go build, go vet, the typecheck and the web build. It triages any break the merge caused and fixes it, before it builds R165-G2.

## R168. Slice 4's R167 fold, ruled (2026-10-31)

The fold is accepted:
- The merge of 2c at 1ad4ead builds and passes its light check with no fix needed.
- R165-G2 is built, and a test that is red without it shows a retired template's reason and a removed rule's or allow entry's rule, pattern and reason leaving both row and events.
- The README's byte-budget sentence is corrected.

Its gaps:
- **R167-G1: a member's handle stays held in slice 4.** A handle is identity across the whole instance, not a workspace's text. An instance admin's way to change a handle, which also removes the old handle from events, belongs with redaction across the instance's own stream (BAT-30). Until then, R165-G3's hold names the handle, which is the safe side.
- **R167-G2 is accepted.** `lint.scan`'s row pass reads a retired template's reason. It leaves out lint_rule and lint_allow rows, so a confidential pattern never reaches a token. Their events are scanned as before.
- **R167-G3: the redaction dialog names these places in words,** for example "the retired template's reason" and "the removed lint rule's pattern", not the API's object and field names. This is a text item: review round 2 applies it.

## R169. Slice 2d's re-anchored plan and first design stage, ruled (2026-10-31)

The re-anchor at 7226b8e and 36bf20b is accepted. Its rulings 13 to 17 take their defaults:
- **13:** 2d builds R106's shared behind flag: `ticket.Behind` and its registry, the board mark, the 24-hour Check row and `behind_flag` with its three reasons. The contract measures the flag's bytes against the 1,283 bytes beside claims, and moves the flag to the cut side if it does not fit (RA2D-G9).
- **14:** `State.description` keeps slice 4's workspace exemption. Lint at write is the first defence. Slice 4's R165 path covers the earlier values: a `config.changed` event carries `edit_first` while the current config holds the words, and its earlier values can be redacted once the config is edited (R160).
- **15:** R105's 'about' decisions join the never-cut decisions block within its existing rows and bytes, and go to the cut side if they do not fit.
- **16:** 2d's migrations start at 08200.
- **17:** 2d builds on slice 4's tip with light checks. Before its check-all, it merges phase-2-build with slice 4 confirmed.

The design round's first stage is accepted in direction. The two editor pages fit the owner's ask: a picture first, with tables and dialogs as the precise and keyboard path. The rest of the round is required before the owner sees it:
- `ticket-2d.html`, with F3's item settling and R106's behind mark;
- `digest.html`;
- `2d.md`, explaining snapshot, digest and hand-off in plain words;
- the links in README.md and index.html;
- captures in all four looks;
- the critic's open shoulds F4 to F8.

The design questions:
- **F10:** the remove dialog's state map offers only the removed state's allowed targets, and never a state reached by an approving edge. A state map moves tickets but never approves one (R64).
- **F16:** a save whose changes touch no ticket and no rule saves after the review with one more click, Save. Label, description and order changes are of this kind. The confirm dialog appears only when a save moves tickets, removes a state, or changes a move, a rule, a required field or authority.
- **ready_for=me** lives in the digest and in a ready line on the ticket's hand-off, as the next stage draws it. Section 6 records that.

## R170. Slice 2d's design round, ruled (2026-10-31)

The round is accepted in direction, with critic round 2's fixes at d7d7900 to b513d95. The owner sees it once the items below are applied.

- **The digest's order and its cut (S3).** An agent that restarts finishes what it has before it takes new work. The parts run in this order:
  1. answers to its questions and decisions;
  2. its behind tickets;
  3. what it owes (waits and items);
  4. its open items;
  5. the ready list.

  When the digest is over its budget, it is cut from the end. Each part keeps at least its first row, its count and the call that lists the rest, so nothing is cut silently. Plan section 5, `digest.html` and `2d.md` each say this in the same words.
- **Rows per part (S4).** Each list part shows up to 5 rows, then a count and its call. The budget cut applies only beyond that.
- **Your own behind tickets.** `ticket.list` gains `behind=me` and is the call the behind part names. The contract measures it.
- **Others may answer (S1)** is read-only on the Authority tab, linked to Config's switch (R86 X-35). The plan's section 6 line is corrected.
- **R106's mark reads "Not moved"** on cards and tickets, with its three reasons:
  - worked on but not moved;
  - items settled but not moved;
  - handed off but not moved.

  2c's "Summary behind" keeps its words, so one card never shows the same word for two things (N7). `behind_flag` stays the API's name.
- **The `settle_items` guard checks the mover's own open items.** Other people's open items are listed in the move's confirm, as information, and never block it.
- **The design's own choices are accepted:**
  - `ready_for_me` rows carry why and what blocks each (R75), and the contract measures the bytes;
  - R105's 'about' decisions sit in the digest's superseded part;
  - ready_for=me lives in the digest and in the hand-off's ready line, and section 6 records this.

A text fold applies these to the pages, `2d.md` and the plan. It gets no check round. Then the owner reviews the pages.

## R171. Slice 4's fresh confirmation, ruled (2026-11-01)

The confirmation at c0abb3b did not confirm, and nothing substantive blocks it:
- check-all's second run passed 31 of 31.
- The security, location, redaction, upgrade and release-guard checks hold.
- Its items are small.

One check applies each item, with a test that is red without it, and checks it. They get no fold round:
- **The phone viewer's Next names the next set**, as decision-pictures-phone.html draws it at the end of one option's pictures. Mid-set it stays "Next". A chosen design is a layout spec.
- **The Lint page's Remove takes the danger tone**, as lint.html's first view draws it, from the existing token.
- **The results doc** gains an entry for the merge c0abb3b and names review round 1's applied item ef8497a.
- **The guard check names the real failure.** Run 1's every-guard-on row for `./internal/decision` failed, and its first-failure line was a logged line from a passing test, so the failing test is unknown. The likeliest cause is a timeout: the package took 835 s in that run's go test step while the Mac was shared, and the guard check allowed 900 s. The guard check now:
  - prefers a panic, then a `--- FAIL` line;
  - keeps a failing package's log beside the test binaries;
  - gives the every-guard-on run check-all's 45-minute limit.

  The package passed in 9 reruns and in run 2.

One probe goes with the check: whether redacted text survives in SQLite's raw files (free pages and the write-ahead log). If it does, the README's list of what redaction cannot reach says so, and a product-wide card takes up the storage fix. The plan never promised removal from storage, so this does not block slice 4.

The README's wording on occurrences is noted. Text redaction takes whole fields, and the README's "holding 16 or more of the same characters" reads wider than that. A text commit on slice-4 corrects it before the merge.

## R172. Slice 4 confirmed (2026-11-01)

R171's check applied every item, each with its red run, and every owed check passed:
- **The phone viewer's Next names the next set** (6b42d3e, spec 111). At 390 a long set name wraps inside the steps row, and the viewer no longer pushes sideways.
- **Lint's Remove takes the danger tone** (67dd8fc, spec 80). The allowed table's Remove takes it too, as lint.html draws both.
- **The guard check names the real failure** (1ed5f87). It reports a panic, then the first failing test, and keeps a failing package's log. Six logs show this, and the old function misnames each one. The every-guard-on run waits 45 minutes.
- **The results doc** names the merge c0abb3b and ef8497a, and records the items (c34540d, ca4b35f).
- **The README** says redaction cannot reach bytes the database has not yet overwritten (b2537b6). The probe found a redacted title's text in SQLite's write-ahead log, and in the database file's free space after a checkpoint, with no live row holding it.

Its items:
- **Items 1 and 4 run past ten lines** (about 25 and 42 lines). This is accepted: the brief asked for both, and each has a red test.
- **A row's destructive action is red where the page's mock-up draws it red.** The muted rule still holds elsewhere. Button's comment names Lint and Team (1eaee2f).
- **The viewer words a decision's sets itself**, because the scope gate kept the decision page unchanged. This is accepted. The next change to the viewer passes the words in from the decision page instead.
- **Redacted bytes in free space and the write-ahead log are a product decision.** BAT-32 asks it, for every operator's Baton.
- **No ESLint step exists.** check-all's typecheck and unit tests stand in for it.

The README's occurrence wording is corrected (1eaee2f). With R171, slice 4 is confirmed at 1eaee2f and merges into phase-2-build. The upgrade of the owner's Baton follows.

## R173. Slice 2d's contract gaps, ruled (2026-11-01)

The contract lane reached its context cap with the declarations committed (3d02397) and the stubs not started. A fresh lane continues from its STATUS.md. Its gaps:
- **CT2D-G1: four new operations, not three.** `item.settle` is the fourth. Both the CLI's and the client's tables derive from `api.Specs()`, so all four are in both.
- **CT2D-G2: the fixed interfaces take `core.Actor`.** `core.Caller` does not exist, and no alias is added: one name for one thing. Section 10's code block says `core.Actor`.
- **CT2D-G3: `digest` imports `identity` for `SessionRef`.** This is accepted, because `identity` owns the hook's type. The edge is added to section 10's list. `identity` never imports `digest`.
- **CT2D-G4: the session-start seam is an after-commit step in core's write path.** `core.Write` gains an optional `After` that runs after the commit, outside the transaction, and only reads. It never fails the command: an error or an over-budget digest gives `digest_omitted`. `session.start` is its one user in 2d.
- **CT2D-G5: `UseAwaitsHuman` is declared beside 2c's `UseAwaitsHumanOn` for the contract.** B3 builds it, moves the wiring, and removes the old hook in the same change, so one hook remains.
- **CT2D-G6 is accepted.** None of the four operations is on the floor, so floor.json gains no rows. `config.change` with a `state_map` stays a floor operation, as it is.
- **CT2D-G7 is accepted.** The `settle_items` guard is added to `workflow.Guards` with its enforcement, in B1's `item.settle` part, never before it.
- **CT2D-G8: the hand-off's entry is recorded by `handoff.written`,** as section 2's events and section 3's checks say: entry replay learns `handoff.written`. The audit's entry checks count it as an entry's one creating event, with a test, so `audit verify` holds after a hand-off. E7's check compares the entry with that event's payload.
- **CT2D-G9: the digest and the ready rows are measured when B1 builds them,** in the digest's golden test at 6,144 bytes with every part full. The contract measures everything else.

**One fail-open is fixed first.** `ticket.list` accepted `ready_for=me` and `behind=me` and ignored them, so a caller got every ticket. Until B1 builds them, either parameter is refused, with a test that is red without the refusal.

The lane edited files through edit scripts, against the contract's one-Edit rule. Each script asserted a single match, so the edits stand. The next lanes follow the contract.

## R174. Slice 2d's contract measurements, ruled (2026-11-01)

R173's continuation completed the contract (408b8fa, bc644b1, 728807f), with a red run for each of its two new tests. The measurements (f46b802 to 4ee4274) found three budgets over their caps. The rulings:
- **CM2D-G1: snapshot.get's flat shape leaves out the ticket's `created_by` and `created_at`, and omits empty blocks.** Together these save about 560 bytes, so the parts no cut reaches fit at the floor of 14,336 beside slice 3's 2,350 reserve, with room to spare. The floor stays R61's figure. `view=current` keeps 2a's shape unchanged: one builder serves both reads, and only the flat shape changes. `TestGoldenSizes2d` asserts the floor with the reserve.
- **CM2D-G2: item.settle acknowledges with counts:** `{ticket, settled, moved, event_seq}`, within 200 bytes, as other acknowledgements do. A moved item's new id is read from the ticket it moved to.
- **CM2D-G3: 2d's widening of O1's core list stands.** The trim stays slice 5's, as CM4-G4 ruled for slice 4. `handoff_write`'s schema is kept to the words an agent needs.
- **CM2D-G4: a card's budget rises from 700 to 760 bytes.** The card carries `behind`, the newest reason's code, and `fields_missing`, each omitted when absent. Together they cost at most 55 bytes. ticket-2d.html draws the reason on the card ("Not moved · worked on"), so the reason stays on the card. At 760, a card at the write limits keeps its whole title with both. A card with neither costs nothing more. B1 re-measures any budget derived from the card's, and records it.
- **CM2D-G5: config.validate answers at most a 64 KB page,** even with `full=true`, and counts the rest in `changes_more`. A cut before or after value ends in "…", and `effects` keep 20 keys a state. These stay within the fixed interfaces.
- **CM2D-G6 is accepted as built:** a violation's state is in `field`, its count in `detail`, and the problem carries one `fix_call`.
- **CM2D-G7: `items_unsettled` lists at most 20 items** and counts the rest in `omitted`, naming `item.list?owner=me`.

B1 adds a start check that a digest is registered, as the entry source has. Slice 5 places `item_settle` in A11's MCP profiles when it builds them.

## R175. Needs me shows new rows when nothing would move under the pointer (2026-11-01)

The owner left Needs me open. The bar's count rose while the page still said nothing waits on them, and the "n new" control was easy to miss (BAT-34). The design holds new rows behind "n new" so the list never moves under the pointer (C5, P-13). That reason does not hold when nothing is shown or nobody is using the list. The rule is now:
- **New rows appear at once when nothing would move under the pointer.** That is when the page shows no rows, when the tab was hidden, or when neither the pointer nor the focus is in the list and no row's action is in flight.
- **Otherwise they wait behind "n new", as before.** The control takes needs.html's look: the accent pill (`.feed-btn.new`) beside Live, not a plain small button.
- **Rows that appear at once are marked new for a moment,** with the accent's tint, the colour that marks what is the viewer's. Under reduced motion the tint does not fade; it is removed after a few seconds.
- The same rule applies to every list that holds new rows behind a count in the same way, such as Decide's. The fix lists each one.

This is product-wide, and it goes into one install with BAT-33.

## R176. Slice 2d's first build round, ruled (2026-11-01)

B1 built part 1 of 9, the snapshot's one builder (507d65e). B3 built the workflow server's core (8e95b43, 6094a0d). Both reached their caps. Fresh lanes continue each from its STATUS.md. The rulings:
- **CB1-G1: at the floor, free text in the never-cut set is cut to its Latin size.** A wait's condition and the work pointer are free text, so in a three-byte script the parts no cut reaches pass 11,986 bytes. At the floor, the snapshot cuts each such member to the bytes its Latin value at the write limit takes, ending it in "…" and counting it under `omitted`. At the default budget nothing is cut. The floor stays R61's figure. `TestGoldenSizes2d` asserts this in all four texts.
- **R174's empty blocks: a block with no rows is never sent in the flat shape,** whether or not it fits. Cutting rows then sending a block whole stays as built.
- **CB1-G2 is accepted:** `ticket.Snapshot` reads at the clock's time. A links block whose rows are cut goes whole before the ticket's own fields.
- **The reader's open items come first in both reads.** That changes only `view=current`'s order, not its shape, and 2c's tests pass. `item`'s owner filter `me` and `ticket.Mine` become one definition, in B1's `item.settle` part.
- **TestViewIsSnapshot needs no guard.** The two reads share one builder, so no switch can part them.
- **B3-G1: `ticket.state_remapped` is not work.** `settle_items`, the behind reasons and any "newest substantive change" leave it out (ruling 7). B1 tests it.
- **B3-G2: existing violations keep their fields.** Only 2d's new violations are keyed by state, so nothing a client matches on today changes.
- **B3-G3: R169's F10 bars only the target of the removed state's Approve,** the first approving edge in the config's order (2c's ruling 27). Reject and the other approving edges move a ticket away from approval, not through it, so their targets may be map targets. In Basic, awaiting-approval may map to in-review or in-progress, never to approved.
- **B3-G4, B3-G5 and B3-G6 are accepted as built.**
- **config.validate's 64 KB page bounds the whole answer.** Violations come first and are never cut below one per state. Then changes, effects and warnings, each cut part counted (`changes_more`, `effects_more`, `warnings_more`). B3 measures this at 50 states at the limits.
- **app.New refuses to start without the remap and awaits hooks** (section 4). A registry test checks that only `config.change` records `ticket.state_remapped`.

## R177. BAT-33's field text, ruled (2026-11-01)

The fields hotfix is built (879ee21, 9a1de7e, 2b8023d):
- Addresses in a field's value are links, by markdown's own rules.
- A table field's rows stand apart on the review step.
- Cells keep line breaks.

One item remains, and it predates the fix. At 390 the side panel's table fits by breaking short words mid-word ("chec/k"), because its cells wrap anywhere. The ruling:
- **Words stay whole:** text in a field's value and in the panel's details wraps between words (`overflow-wrap: break-word`).
- **Only an address may break anywhere,** so a long link never widens the table.
- **A table's head stays whole.** A long word that is not an address can still make a table scroll sideways, within its region.

A fold applies this with an assertion that is red without it. The same fold trims trailing punctuation from markdown's own linked addresses, as FieldText does, if that is a small change to markdown.ts. If it is not, it is recorded as a follow-up.

## R178. An agent reads its own permissions (2026-11-01)

An agent could read its own session but not its connection's permissions. `connection.get` is a person's read of any connection. A proposal to change a connection's permissions replaces the whole set, so an agent could not even propose adding one (BAT-37). The ruling:
- **`session.get` on the caller's own session answers its connection's permissions** (`scopes`), as the connection holds them now. An added permission still waits for the next session, so the answer also says which permissions this session holds (`session_scopes`) when the two differ.
- **`baton session show` prints them.**
- **`session.start`'s reply is unchanged.** It keeps its 1 KB budget, which 2d's digest measurements depend on.
- **`connection.get` stays a person's read.** Another agent's connections, and anything beyond the caller's own permissions, stay out of an agent's reach.

This applies on every operator's Baton. It goes out with BAT-36's fix, in one upgrade.

## R179. 2d's build gaps and the integration lane's questions (2026-11-01)

B1's parts are all built. The integration lane built the demo, which passes on both engines, and stopped at its context cap. The rulings:

**B1's gaps.**
- **CB1-G3, confirmed.** The newest substantive change counts a summary edit, an evidence or hand-off entry and the state's entry. It does not count item changes or status entries, so settling items one at a time never unsettles the earlier ones.
- **CB1-G5: the snapshot never passes its budget.** The cut's trigger counts the `omitted` counts at their largest, so no answer lands within the 150 bytes the trigger leaves out. A test sweeps tickets across that line at the floor and asserts that each answer fits.
- **CB1-G6, confirmed.** The `items_unsettled` refusal lists what fits and counts the rest under `omitted`, with its `item.list` call. Three items at the write limits is enough, because the call gives the rest.
- **CB1-G7, confirmed.** `behind=me` lists the tickets the caller is assigned and the ones it made behind.
- **CB1-G8: B2 lands the 24-hour Check row.** It lands it from B1's patch, with the web's row for the new source. Like BAT-36's refused rows, the row names the ticket and why it is behind, and it opens the ticket.
- **CB1-G10: in the ready list, work in hand comes first.** R170 orders the digest so an agent finishes what it has before it takes new work. So `ready_for_me`, and `ticket.list ready_for=me` with it, lists the active tickets first, then the ready-category ones, as `digest.html` draws it. Ruling 5's "then" says which tickets are listed, not their order. The golden bytes are measured again.
- **CB1-G11: `ticket.list ready_for=me` rows carry `why`.** It is the digest's short reason, sent only with `ready_for=me`. The row's budget is measured again.
- **CB1-G12, confirmed.** An actor's first window starts at 0. Each part is still at most 5 rows and a count.
- **CB1-G13, confirmed.** The digest has the contract's shape (R173, R174). `digest.html`'s JSON showed the content, and the contract fixed the shape.
- **CB1-G14, confirmed as built.** A `since=` that names a workspace the session does not act in is left out of the header too, so the omission shows.
- **CB1-G15: the plan's acceptance test is owed.** `TestResumeAfterSessionEnds` is built in `internal/apitest` as plan section 7 states it, adjusted only by this ruling's B3I-G2 and B3I-G3. Each guard the plan names either exists under its name with a test that goes red without it, or the results map it to the guard that protects the same claim, with that test. There are no duplicate guards for one claim.
- **CB1-G16, confirmed.** A decision the session raised stays in `answered`. An `about` row names the first held ticket.

**The integration lane's questions.**
- **b653344 stands.** It is a small fix in `internal/cli`, with a test, made at its cause (R90).
- **B3I-G1: `baton session start` prints the digest as text.** It comes after the start's two lines, laid out as `digest.html` draws it and built from the contract's shape. `--json` prints it whole. The README says so.
- **B3I-G2, as built.** The next session settles items with `item.settle` and moves with the ticket's version from a snapshot read after its own writes.
- **B3I-G3, as built.** An external wait is closed by its event or by a person, so an agent cannot close one by hand.
- **A ticket with an open wait is not ready.** Section 7's demo lists it under `my_open_items` and lists the answer under `answered`.
- **`handoff_unmoved` is shown by its unit test with a fake clock.** No demo waits 8 hours.
- **The integration run is the full check's check-all.** It runs the soak and every demo on both engines. The integration lane runs its soak races at a short count on both engines and adds `demo/slice-2d.sh` to check-all. It does not make the 1,000-round runs itself.

## R180. handoff.write's version codes and the ready list (2026-11-01)

The R179 lanes are done. TestResumeAfterSessionEnds passes on both engines, and the soak has slice 2d's races. Three items are left:
- **RI7: `handoff.write` declares its version codes.** Its move carries the ticket's `expected_version`, so it can answer 409 `version_conflict` and 428 `version_required`. It declares both, as other specs that are not Versioned declare `version_conflict`. The OpenAPI, `schema.d.ts` and the reference are regenerated. The soak then runs once, as committed, at a short count on both engines. It is the same soak the full check runs at 1,000 rounds.
- **B1R-G2: a ticket with an open wait is not ready, in any category.** An agent cannot start a ready-category ticket that waits on an event, a person or a decision, so `ready_for_me` and `ticket.list ready_for=me` leave it out.
- **B1R-G1: the ready row's budget follows from that.** A `ready_for=me` row never carries an open wait, so it is measured again without one. If 360 bytes keeps the title a plain row keeps, the ready rows use 360 and `ReadyRowBudget` goes. If not, `ReadyRowBudget` is the smallest budget that does, with its measurement recorded.
- **B1R-G3, as built.** impl-2 reads lead's answer in the snapshot's decisions. A digest lists an answer for the session that asked, or for one assigned to the ticket, not for the role of the ticket's last hand-off.

## R181. Team's grid: the connection row's budget and Reissue code (2026-11-01)

BAT-38's build found that a `connection.list` row cannot fit 360 bytes at the write limits. The uncuttable parts are the id, three names at their 20-byte floor, one workspace key, the count, the permissions (56 bytes with all six), the timestamps, the live-session count, the version and `truncated`. With them, a live row with six permissions is 374 bytes, and a revoked one is 401. The size test missed this because its world puts a two-letter workspace first. The ruling:
- **A connection row has its own budget,** the smallest that holds the worst row at the write limits: revoked, six permissions, a 10-character key and names at their limits. It follows the card's 760 and the ready row's budget. The budget is recorded with its measurement. Other identity rows keep 360, and a page stays at 8 KB.
- **The size test's world includes that row,** so a row that grows past the budget fails the test.
- **The contract is otherwise unchanged.** No member is dropped, and a revoked row keeps its timestamps.
- **Reissue code is offered only where the server allows it.** It uses the same rule as Edit permissions: an operator, or an admin of every workspace the connection lists.
- **A row cut to its budget is locked for anyone but an operator.** Its workspace list is incomplete, so the page cannot check the server's rule.

## R182. The connection row's version digits, and two confirmations (2026-11-01)

- **The connection row's budget holds a version up to six digits.** The version is a counter with no write limit, so one digit is not the worst case. The size test raises the widest row's version past 9 through real updates before it revokes the row. The budget is then that measured row plus the four bytes that take its version to six digits, recorded with the measurement.
- **e2e/21-cut-rows joins BAT-38's Playwright set.** It asserts that a connection row is cut to its budget. If the larger budget means its row is no longer cut, its setup adds workspace keys until it is cut again. The spec's claim is unchanged.
- **R180G1, confirmed.** The ready row's budget is 434: the smallest that keeps the 68 characters a plain row with its wait keeps.
- **Ruling 5's ready list reads "with no open wait" for every category,** as R180 ruled. The plan's line on it (section 12, ruling 5) is re-anchored at slice 2d's review fold.

## R183. The full check's four gaps (2026-11-01)

The first check-all on slice 2d found four failures that need a ruling. The other four failures (FC1, FC2, FC3 and FC7) are fixed. The rulings:
- **FC4: the summary starts on the first screen.** The "Not moved" notice stays under the header, as `ticket-2d.html` draws it. 25-summary-first keeps its claim for an unflagged ticket: the whole summary sits within the first screen. On a flagged ticket, the summary starts within the first screen, above everything else in the left column, with its goal and status visible. Its end may pass the first screen by at most the notice's height.
- **FC5: a notice that appears live follows R175.** It shows at once only when nothing would move under the pointer. Otherwise it waits for the "n new" pill, as new rows do.
- **FC5: "worked on" means work, not conversation.** `workingUnmoved` leaves out an agent's question, answer and decision entries. Evidence, hand-offs, status, findings, notes and summary edits still count. A test covers an agent's answer on a backlog ticket.
- **FC6: on a phone, the board's Workflow button moves into the tools' row as an icon button.** Its accessible name and tooltip are "Workflow". The title row stays as drawn, so 20 and p27 keep their limits.
- **FC8: `items_unsettled` ranks with the other refusals the mover can fix.** In stage 10's order it comes after `handoff_required` and before `blocked`. A mover settles its items, as `handoff.write` does, before anything outside its reach is named. The server's `violationRank` lists it, with a test, and the soak keeps its prediction.
- **B2-G15: after a hand-off, the composer starts again.** It shows its default entry type, empty, as it does after any other entry.

## R184. Slice 3's re-anchored plan: rulings 15 to 23, and its design round (2026-11-02)

Slice 3's plan is re-anchored on the code as built through 2d (read at 297b555). The plan's defaults are accepted for rulings 15 to 23:
- **15.** One `event.stream`: `GET /v1/events/stream?after=PA:n,PB:m`, over `event.list`.
- **16.** `notice_seq` is a column on 2d's `session_seq` touch table, flushed by `seen`.
- **17.** Activity columns are computed on read with 2d's one definition. They are stored only if `board.get` at 2,000 tickets passes its budget.
- **18.** The digest's claims come as one part: `lost_claims`, then `my_other_claims`. It runs second in R170's order, after answers, so an agent hears it lost a claim before anything else. The WIP line goes in the header.
- **19.** The holder as an item's owner is spelled `ticket:holder`, outside the handle pattern. No handle is reserved, so any operator's existing names stay valid (R147).
- **20.** `ready_for=me` has three groups, the work in hand first (R179): held by me; unheld work handed off or parked to my role with its wait closed; then 2d's ready work. A ticket another session holds is never ready.
- **21.** Stale, unheld, stranded, idle and parked are separate flags. Only `claimed_unmoved` and `items_untouched` are behind reasons.
- **22.** The card is measured with its holder. Its budget rises from 760 by what keeps 61 title characters, with an owner-sync row (R84d).
- **23.** Specs past ten extend slice 3's own range.

Three other changes the re-anchor made are accepted:
- Section 6's "holder (default)" now reads "the default for a workspace with claims".
- `claim_required` ranks before `items_unsettled` in stage 10's order. A mover needs its claim before it can settle anything.
- New codes take their statuses from appendix B.

The re-anchor found a budget at its edge, RA3-G1. The snapshot's floor has one byte of margin beside slice 3's 2,350-byte claims reserve, which was measured in Latin under the old names. **Slice 3's contract measures the claims block first,** in all four texts at the write limits, before any builder starts. If it does not fit, the contract stops for a ruling.

**The design round goes ahead now.** It runs in parallel with 2d's finish, since it makes documents and pictures only. It draws every page the plan's design round lists in the blend, at desktop and phone, in the four looks. A critic reviews the pages, and they are revised for its findings. The pages go to the owner as pictures, and each visual choice the plan leaves open is raised as a decision with pictures per option.

## R185. The build queue: GitHub last (2026-11-02)

The owner moved the GitHub step to the end of the queue. The brief's acceptance scenario does not need it, so it goes after the acceptance run. The queue is now:
1. 2d;
2. slice 3;
3. arcs;
4. the find step;
5. the proposals step;
6. design documents;
7. slice 5;
8. the acceptance run;
9. the GitHub step.

Arcs follow slice 3, because capacity and agents per arc need claims (R184).

Design documents sit beside arcs in the owner's answer (R132). Their order against arcs goes to the owner with the arcs decisions.

Each step numbers its migrations above whatever landed before it (R143). The GitHub plan renumbers at its contract.

## R186. The arcs plan's rulings (2026-11-02)

The arcs design is revised for every answer, and the arcs plan is written (`docs/phase-2/arcs-plan.md`, merged at 7d92d62). Its rulings 1 to 4 and 6 to 12 are accepted at their defaults:
- the focus is a versioned document of its own, changed by `focus.change`;
- no arc part is never-cut;
- the nearest arc is computed on read;
- `arc_type` avoids an existing `arc` type (R147);
- the arcs permission is one column of Team's grid, the eighth after slice 3's `claim`, whose cell opens None, Propose only or Edit.

**Ruling 5 is narrowed.**
- **The workspace's capacity stays an admin's setting.** It remains slice 3's `limits.workspace`, changed in Config.
- **The focus only shares that capacity out between arcs,** through each arc's at least, with rank deciding the rest. It shows the capacity read-only, with a link to Config.
- **Why:** how many agents may work at once in a workspace is the workspace's own limit. The arcs permission, which agents can hold at edit level (BAT-D12), decides what is worked on, not how much at once. Slice 3's Limits and timings tab is unchanged.
- **The owner decides otherwise if they want.** This goes to the owner with the arcs decisions.

Seven items stay open for the owner, as the plan lists them. They go to the owner as decisions, with pictures where the choice is visual.

## R187. The owner's answers on arcs and slice 3's look (2026-11-02)

The owner answered the open arcs items and two of slice 3's visual choices.

**Arcs:**
- **BAT-D35, a smaller arc kept running: A.** It sits where its parent was in Now, until the parent is back.
- **BAT-D36, an approved plan's tickets outside Now: A.** Making them is planner work wherever the arc sits. It counts against capacity and pauses with planner work, like shaping.
- **BAT-D37, design documents: A.** They are built right after arcs.
- **BAT-D38, at least: A.** It is set on each arc only, 1 when the arc enters Now. There is no workspace-wide value.
- **BAT-D39, a pause: A.** It is Hold only. There is no "Pull back now", and slice 3's Take over and Break claim cover an emergency. The pages and the plan drop Pull back.
- **BAT-D40, who gives the arcs permission: A.** A workspace admin gives and removes it, and holds it at edit.
- **BAT-D41 and BAT-D44, what the arcs permission allows: A.**
  - The owner wants some agents to automate arcs.
  - **Levels:** for a person, None, Propose only and Edit. For an agent, there is a fourth level, **Edit and approve**.
  - **What each level allows:**
    - Edit covers the focus and, for a person, the arc's own steps: its brief, Shape this, approving or sending back a plan or an outcome, and dropping it.
    - An agent at Edit steers the focus only.
    - An agent at Edit and approve also approves plans and accepts outcomes.
  - **Every agent approval** is recorded with the agent and its session and shown on the arc's page. A person can still send a plan or an outcome back.
  - **Where it sits:** the level is chosen in the arcs cell on Team's grid.
  - **Why not decide or provision:** neither ties to arcs. `decide` answers questions, and `provision` sets up workspaces and connections.

**Slice 3's look:**
- **BAT-D42: A.** With lanes by holder, the Agents strip sits above the lanes. Each lane's head also says its claims against the limit.
- **BAT-D43: A.** A card shows its lease as a small ring beside the minutes. The ring takes the warning tone when renewals stop.
- **The bell's count** goes to the owner as a decision once its rows match C5 (DR3-G2).

**The queue is now (R185 as BAT-D37 changes it):**
1. 2d;
2. slice 3;
3. arcs;
4. design documents;
5. find;
6. proposals;
7. slice 5;
8. the acceptance run;
9. GitHub.

**Found while raising BAT-D44 (BAT-39):** a decision request must name every answered decision in force on the tickets it blocks, in `supersedes` or `unrelated_to`. But `unrelated_to` takes at most 20 entries, so a ticket with more than 20 decisions in force cannot be blocked by a new decision. BAT-D44 was raised `about` BAT-16 instead. This applies to every operator's Baton, and the fix is planned with BAT-39.

## R188. Arcs: sending back an agent's approval (2026-11-02)

R187 promises that a person can still send back what an agent approves. The arc workflow had no move back once an arc moved on, so it gains two person-only moves. Each needs a reason, and each is recorded:
- **Send back to shaping, Building → Shaping.** The arc's tickets stay, but its ready tickets leave agents' lists, as a Hold does, until a plan is approved again. Agents mid-step finish their step and hand off.
- **Reopen, Done → Building.** It is for an outcome accepted too soon. A reopened arc goes to the top of Next, with its tickets as they are, and a person moves it into Now with Change focus. This replaces "where it was, or Next if taken", which left "taken" undefined.

Plan review and Checking owe an approval wait to the arcs approvers: people at Edit and agents at Edit and approve. They do not use `awaits_human`. The arcs contract confirms the names (`arcs_approvers`, `sent_back`).

## R189. Slice 2d's review round 1 (2026-11-02)

Review round 1 found that 2d fits its plan. Its fold built the one design blocker (B2-G11, "Also move to…" asks for the move's fields). It also took the screen captures in WebKit and added Playwright 75. The fold's questions are ruled here.

**FM-5 comes first.**
- **The failure:** under load, TestCancellationStress on PostgreSQL once found a ticket row that its events do not rebuild: the row was at version 11, and its events ended at 10. It did not recur in twenty runs.
- **Investigation first:** a lane finds out whether this is a product defect or the test reading while cancelled writes are still finishing. It reproduces the failure, finds the cause and fixes it with a test that is red without the fix, on whichever branch it belongs.
- **Then a clean run:** fix round 2 runs check-all end to end after FM-5's fix is merged. Run 1 plus the probe is not enough while an integrity failure is open.

**The rest of the fold's questions:**
- **B2-G3, cut for 2d.** The editor's Authority tab stays read only. Its hint is fixed (FM-3): it says where authority is edited, and links there. Editing authority in the editor goes on a card.
- **B3-G10, as proposed.** F10 reads the edge labelled `approve`, and Validate warns on an approve into a done state.
- **Accepted as built:**
  - B2-G1 to G14;
  - G15, where "Also move to…" names each move by its target state's label alone, as drawn;
  - B3-G7 and B3-G8.
- **B3I-G6.** The soak gives `remap_at_cap` its own write time-out of 5 s. A 503 there is still a failure.
- **Built as drawn, as fidelity asks:**
  - **FM-1:** the ticket's own Fields missing notice under its header (who moved it, from which state, in which version, and "Fill them in"), from the remap entry.
  - **FM-2:** the saved-meanwhile alert names who saved, when and what changed, and whether the draft touches that change.
  - **FM-4:** on a phone, the review's bar puts its summary on one line above the buttons, with "Show the changes".
- **The hand-off card asks for a move's `summary.*` needs,** as it asks for `fields.*`.
- **The screens' critic loop is review round 2's.** Its reviewer reads fix-1's captures beside the drawn pages, in the four looks, at 1280 and 390, and in WebKit.

## R190. FM-5 closed; the editor rebases a draft on a conflict (2026-11-02)

- **FM-5 was the test, not Baton.** TestCancellationStress read its invariants while cancelled requests were still finishing on the server. It read the events, then a write committed, then it read the rows. A row and its event share one commit. The test now drains the server before it reads, and a deterministic test shows the race (fc9519ea, 1c101dfd, dbe20d8d on phase-2-build, from fix-fm5). Stored data is unaffected. The soak's checks during its rounds read the same way. Slice 3's contract has them read in one snapshot or after a drain.
- **FM-2: the editor rebases a draft on a conflict.**
  - When someone saved the workflow while you worked, your draft is merged onto the new version, change by change. Where your draft still holds the old value, it takes theirs. Where you both changed the same thing, yours is kept and the alert says so.
  - The review then lists only your own changes, and the bar reads "Saved as version N, on top of <who>'s", as drawn.
  - Saving never quietly sets back another person's change.
  - A test changes one thing in each of two sessions and checks that both survive. Another changes the same thing in both and checks that the alert names it.
- **FM-1: the notice uses the states' labels where they have them.** `ticket.state_remapped` records the removed and target states' labels beside their keys. The notice prefers the labels and shows the keys only for states with no label.

## R191. Slice 2d's review round 2 (2026-11-02)

Review round 2 found the work fits its direction. It found one blocker, a digest that still listed a workspace its session had left, and fixed it in the digest's read (0ea16894). Fix round 2 then ran check-all end to end, and every step passed, in 6,365 s. Its two names-check lines are fixed on phase-2-build at 758587f8. The rulings:
- **The left workspace stays a read-side rule.** The digest, ready lists and snapshot read membership as it is now, so a removed member's session sees nothing of a workspace it left. `member.remove` does not write identity's `session.acting_roles`. A test covers all three reads after a removal.
- **A removal wins over an edit.** When the other session removed a state your draft also changed, by its moves or rules, the state stays removed. The alert lists your changes that were dropped with it, and you can add the state back. A Vitest case covers it.
- **"Go to the first" is built as drawn.** It sits on the desktop bar.
- **The save toast lists the tickets a save moved, as drawn.**
- **Accepted as built:**
  - the phone's "Back to editing";
  - B2-G15, CB1-G9 and B3-G9;
  - a member's view without the Moves, Required fields and Authority tabs, as drawn. On a phone a member keeps the read-only "About <state>".

## R192. Slice 2d's review round 3, and two tests that fail under load (2026-11-02)

Review round 3 found no blocker, and its fold is in at 1e3ce43b. The fold's check-all failed twice under load from another session, each time on a test's setup:
- TestWriteTimeout's fixture creates its ticket under the fixture's own 300 ms write time-out.
- TestWebSessionAbsoluteLimit's `setup.complete` ran past 2 min 30 s with the race detector on.

Both pass on their own. The rulings:
- **The tests are made sound before the confirmation.**
  - TestWriteTimeout runs its setup under the default write time-out, and only the write it measures under 300 ms.
  - TestWebSessionAbsoluteLimit's setup is timed, its slow step found and fixed at its cause: test-only hashing cost if that is the cause, never a longer time-out to hide it.
  - Both pass with `-race` on both engines while another session loads the machine.
- **The confirmation's check-all is the clean end-to-end run.** It starts while the one-minute load is under 16, and never in a quiet window. A failure it judges to be load is rerun once alone, and named in its record.
- **The fold's readings are accepted.**
  - A check that meets a newer version rebases the draft at once. Its alert shows in the review, as drawn, with no dialog mid-edit.
  - The problems count is a button, and the "draft kept" line hides while a problem stands.
  - The saved toast keeps the app's one toast pattern.
  - The dropped map entry is covered by Vitest, with no Playwright test.

## R193. The PostgreSQL wait in check-all's race step (2026-11-02)

R192's fold fixed TestWriteTimeout at its cause (97894ad8). For TestWebSessionAbsoluteLimit it found that neither the test nor its hashing is slow. The test passes with `-race` on both engines under another session's load. The stall came from a wait on the PostgreSQL cluster that check-all's race step shares across up to 16 packages. Every test's `DROP DATABASE` there forces an immediate checkpoint, under `fsync_writethrough`.

The ruling:
- **The confirmation's check-all runs with the cluster's waits logged.** It sets `PG_OPTS="-c logging_collector=on -c log_directory=<a directory under 2d-work/confirm-pglog> -c log_checkpoints=on -c log_lock_waits=on -c log_min_duration_statement=500"`, so a recurrence names the statement that waited.
- **If it does not recur, the run stands.** If it does, the confirmation reruns the failing package once alone and records the logged statement. The fix is then made at that statement.
- **The fix is not made now.** Skipping the drops would keep every test database on disk for the whole run, and dropping durability is a design choice. Neither is made on a guess.

## R194. Slice 3's bell (2026-11-02)

The owner answered:
- **BAT-D45, the app bar's count: A.** The one count stays on Needs me.
- **BAT-D46, whether the bell stays: B.** The owner asked whether the bell is needed at all, and chose a bell with a small dot. It stays beside Needs me's count, and holds the person's own notifications under C5: their claim taken over or broken, failed sign-ins, overrides of their answers, escalations, and their items overdue, urgent or due within a day.
  - The dot shows while anything is new.
  - It is in the accent tone, never the danger red, and carries no number.
  - The bell's label and tooltip say how many are new.

**What the pages keep:**
- bell-3.html keeps the chosen bell (views 5 to 7) and its list. The not-chosen view, where the bell carries the count, goes.
- needs-3.html's "For you" option goes.
- 3.md records BAT-D45 and BAT-D46 as decided.
- Slice 3's B2 builds the bell to the kept views.

## R195. Slice 2d's confirmation: two fidelity items (2026-11-02)

The fresh confirmation of slice 2d at 6f5e0054 ran check-all end to end, and every one of its 33 steps passed. It verified the floor, the digest, the snapshot's budgets, the remaps, the upgrade and the release guard. It withheld confirmation on two fidelity items in the workflow editor:
- **A removed state's moves are counted again. Fixed.** The design's counting rule (2d.md, "How changes are counted", critique F4) lists a removed state's moves under it and does not count them again. One removal is one change, "State In review, its 2 tickets to Doing", with its moves beneath it. The fix runs through the review, the bar's count, the phone review (which folds past four into "N more changes", as drawn) and the proposal's review, with the grouping made where workflow.Diff's changes are counted. Tests cover removing a state with five moves (one change), and Playwright covers the review on desktop and phone.
- **The proposal banner keeps the kit's Alert.** The Alert puts its action below the text, as every alert in the app does. The banner draws it on the same line, and one alert pattern across the app outweighs the frame here, as R192 ruled for the toast. 2d.md records the departure.

After the fix, check-all runs end to end once more. A short fresh confirmation then checks the two items and reconciles that run.

**Found in the confirmation's PostgreSQL log (R193):** test databases' `DROP DATABASE … WITH (FORCE)` takes up to 17.8 s, with 443 forced checkpoints in one check-all, and waits of up to 1.9 s on pg_database. No test failed. Slice 3's contract improves the test databases' lifecycle: a drop per package or a template, measured on check-all's time.

## R196. The confirmation fold's regression, fixed before the re-check (2026-11-02)

The confirmation fold built R195, a removed state counted once. check-all passed end to end at 7bc46294 (33 of 33, 6,803 s). The fold also found that it had caused a regression: the saved-meanwhile alert drops the moves of a state the other session added, because the reversed changes lose `moves` (WorkflowEditor.tsx:181). The rulings:
- **The regression is fixed now, with a Vitest case red without the fix.** In the same change, the alert lists a state the other session removed with its moves under it, if that is as small. Otherwise that is recorded and goes on a card.
- **The checks owed are the web's,** since no Go or server file changes: the typecheck, Vitest whole, the UI guard check, the web build with its bundle scan, and Playwright 68 and 69 on desktop and phone on SQLite and PostgreSQL. check-all at 7bc46294 stands for everything else. The short confirmation reconciles both runs and the web-only diff between them.
- **Two gaps go on cards, not into 2d:**
  - a rule several moves share counts once (2d.md), since R195 named only a removed state;
  - the proposal's review folding on a phone, which no frame draws.

## R197. Small fixes alongside slice 3, and BAT-39 (2026-11-02)

The owner asked for work in parallel with slice 3. Two tracks run beside it:
- **Design documents (BAT-19):** an exploration, pages and the owner's choices with pictures. Documents only.
- **hotfix-batch-3:** small fixes on phase-2-build, kept clear of slice 3's areas:
  - **BAT-39:** a new decision can block a ticket with many answered decisions (below).
  - **BAT-25:** a host already enrolled can ask for another workspace's role, and the approved request completes.
  - **BAT-14:** the enrolment flood limit counts only pending requests, and the Approve tab says when a request was held back and when it can retry.
  - **BAT-22:** Add connection works when pressed before the agent list loads.
  - **BAT-13:** the README's agent example sets a goal before moving a new ticket to ready.
  - **BAT-35's guidance:** the product's agent docs tell agents to show pictures. UI changes carry before and after screenshots, and a visual choice is raised as a decision with a picture per option. The operations' own descriptions wait for slice 3, which owns them.

**BAT-39.** A request that blocks tickets with answered decisions in force may say `unrelated_to_all: true` instead of listing them. That leaves every one in force. The list form stays, with its cap of 20. The raised decision records which decisions the field left in force, so its history names them as a list would. `supersedes` still names each decision it replaces.

BAT-28 (sessions ending as unseen while the host polls through the connection token) and BAT-27 (the WIP limit that blocks finished tickets) wait for slice 3. Its renewals and claim-based WIP change both, and they are checked again after it lands.

## R198. hotfix-batch-3: BAT-14's row and BAT-25's policy (2026-11-02)

The batch's first lane built BAT-39, BAT-13 and BAT-35's guidance. Its questions are ruled here.
- **BAT-14: only the limit is built.** The flood limit counts only pending requests: an approved, denied or expired request gives its place back.
  - Approve does not list held-back requests. A held-back request writes no row (R57), and remembering attempts from unauthenticated hosts would be new surface for spam.
  - The refusal the host receives says when it may retry, with Retry-After and the time in words, and the CLI prints that.
  - The card's "cancelled" is read as expired, since no cancelled state exists.
- **BAT-25: an approval extends the host's existing connection.** When an approved request comes from a host whose agent already has a live connection with the same install id, the approval adds the requested workspaces and roles to that connection, instead of inserting a second connection that pickup then refuses.
  - Its permissions stay as they are, unless the approver changed them on the request, and then the approved set applies and the review shows the change.
  - At pickup without `--replace`, the host keeps its token, and the answer says the connection was extended.
  - With `--replace`, the host gets a new token for the same connection, and the old token is revoked.
  - Tests cover both, through the CLI against a test server, red without the fix.
- **BAT-39's loose ends are built in this batch:**
  - `decision.record` takes `unrelated_to_all` as raise does;
  - the web Raise form sends it when more than 20 answered decisions are in force and the person supersedes none of them, and says so in the form;
  - the amendment's kept-ticket branch gets its test.

## R199. Design documents: the owner's answers (2026-11-02)

The owner answered the design-documents choices (BAT-19):
- **BAT-D47, comments: the owner's own option.**
  - By default, a section's comments sit beside it in the margin (A).
  - A per-person toggle shows them under each section, folded (B), and Baton remembers the choice.
  - An **All comments** panel opens from the document's head and lists every thread with its section, filtered open or resolved.
  - On a phone, comments are always under each section.
- **BAT-D48, reviewing an agent's edit: B, with a toggle.** Desktop shows before and after side by side by default. A phone shows the edit in the text, struck through and underlined, by default. A toggle switches between the two, as split and unified views do.
- **BAT-D49, versions: A.** Every save is a version, a person's save or an approved agent edit, named by who made it.
- **BAT-D50, updates: B.** When something a section names changes, Baton asks the document's agent, which proposes the edit, and a person or an approving agent approves it.
- **BAT-D51, the list: A.** One list, newest change first, filtered by arc, author or "needs updating".
- **BAT-D52, who approves: A, and agents with approval.** Any person who may write in the workspace approves an agent's edit.
  - The owner asked that agents be able to approve too, for plans and reviews agents write. This needs no new permission: an agent at **Edit and approve** (the arcs permission's agent level, BAT-D44) may approve a document's edit.
  - An agent never approves an edit it proposed.
  - Every approval is recorded with its approver and session, and a person can restore any earlier version.
- **BAT-D53, importing: B, with an option.** An imported file becomes version 1 and links to its history in the repository. The import offers "Bring its history as versions" (A) for the person to tick.

Next, the pages and the exploration are folded to these answers. The build plan follows, built after arcs (R187), and it answers the plan-level questions P1 to P4 from the exploration.

## R200. Slice 3's contract measurements (2026-11-02)

Slice 3's contract fits RA3-G1: the claims block is 2,150 to 2,170 bytes, and the snapshot's floor holds it with 20 to 98 bytes to spare. The card's budget rose to 1,076 as ruling 22 orders. The measurements' overruns and gaps are ruled here:
- **CM3-G1, list rows.** A row carries `holder` (`me` or `other`) and `lease` (`not_renewing` when it applies) as short values, and `RowBudget` rises to 400, which keeps 68 title characters at 20 rows to an 8 KB page. The five claim flags stay on the card and in `ticket.get`. `ReadyRowBudget` is measured again from the new row.
- **CM3-G2, the agents row.** It keeps 160 bytes. Counts above 999 read "999+".
- **CM3-G3, session.start.** Its fit cuts acting roles first, then notices. The behind notice's `fix_call` stays in the digest's behind part, which already carries its call.
- **CM3-G4, claim acknowledgements.** They stay within 200 bytes: the claim's id, version and expiry, `event_seq` and `ticket_version` (146). A takeover adds only the previous claim's id (188). The previous claim's state is read with `ticket.get` or the snapshot.
- **CM3-G5, `changed`.** Five ids in all, then a count, as measured.
- **CM3-G6, `holder_health`.** It carries times and flags, never the progress note, which stays in the snapshot.
- **CM3-G7, `event.stream`.** Section 5 gains a row: a frame is at most 2,048 bytes, measured at 50 workspaces. The `id:` line keeps the whole cursor map, since Last-Event-ID resumes from it.
- **CM3-G8, `review.submit`.** Its acknowledgement carries the review entry's id, the findings' count and `event_seq`, within 200 bytes. The findings' ids are read with the entry.
- **CM3-G9, the card's members.** B1 types them to the measured shape, or measures again, and `TestCardTitleAtWriteLimits` checks the typed members.
- **O1's core list** is over, as CM2D-G3 found. Its trim stays with slice 5.

## R201. The design-documents plan's rulings (2026-11-02)

The design-documents pages are folded to R199, and the build plan is written (`docs/phase-2/design-docs-plan.md`). Its rulings are accepted at their defaults:
- **P1:** a document is a ticket of type `design`, named by `design_type` as arcs name theirs. It never shows on the board, in ready lists or in claims, through arcs' off-board machinery, so attachments, entries and links work as they are.
- **P2:** one text per version, with hidden heading ids in the version's `sections`. Export stays plain markdown.
- **P3:** names are read from the text on every save, as `attachment:` references are, and the index can be rebuilt.
- **P4:** the diff is by word, inside a section.
- **Approval:** `doc.save` with `proposal`.
  - An agent session may send it only at the arcs permission's Edit and approve level.
  - The proposer is refused with a new 403 `own_proposal`.
  - A deny stays a person's, on the web.
  - `doc.propose` needs write.
- **Agents create documents directly.** Version 1 is the creator's, and the creator is the document's agent until a person changes it.
- **Import:** a file chosen on the web comes in as version 1. `baton doc import --history` brings a repository's history, since a browser cannot read it.
- **Edit before approving:** a person's save with `edited: true` closes the proposal as approved with edits, the one exception to `proposal_mismatch`.
- **The comments choice is stored on the membership.** The diff toggle is kept in the browser.
- **Numbering:** migrations 11200 to 11202, above arcs', are pinned at the contract, and Playwright uses d01 to d10.

At its contract, the step re-anchors on arcs as built. It also fixes the pages' version numbers, which disagree in two places (design-docs-phone.html view 2 and doc-refs.html:121).

## R202. hotfix-batch-3's review: an extension needs proof of the connection (2026-11-02)

hotfix-batch-3's review found that the direction fits R197 and R198. It found one hole that blocks the batch (F1). An install id is the host's own claim. A machine elsewhere could ask while claiming an enrolled host's install id and label, and if approved, pick up with `--replace`: it then held the connection, and the real host's token was refused.

The ruling: **an extension needs proof that the host holds the connection.**
- **How the CLI proves it:** `baton enroll --request`, run from a directory that holds a connection token, sends that token as proof of possession. The server checks it against the connection the install id names, and never stores it or writes it to an event.
- **Only with that proof is a request offered as an extension.** A request that claims a live connection's install id without the proof is refused when made: 409 `install_id_in_use`. Its fix says to ask from the enrolled directory, or to use a new install id for a new connection.
- **The replace pickup needs the proof again.** A pickup with `--replace` on an extension presents the connection's current token, then gets a new one, and the old one is revoked. A pickup without `--replace` gets no token.
- **What the card says:** "This host proved it holds coord-1's connection on box-k".

The review's smaller findings:
- **F2:** an extension of a connection with no address binding asks for the binding-off tick too, as the held powers do.
- **F3:** the Raise form never sends both `unrelated_to` and `unrelated_to_all`, and counts only keys in force toward 20.
- **F4:** accepted. One more refused Ask after supersedes is set.
- **F5:** the window gives a place back after the approval commits.
- **F6:** on an extension, the card's "Asks for" says the connection's own permissions apply.

Each fix comes with a test red without it. F1's covers the reviewer's probe, a forged install id from another address, refused both at request time and at pickup. The batch then gets a short second review of F1 alone.

## R203. Reading attachments from the CLI, and decision pictures agents line up (2026-11-03)

Two reports from agents. Both are product-wide.

**An agent could not read an attachment's bytes (BAT-43, BAT-44).** The connection held `read` and `attach`, and the session had started after `attach` was added. The cause was the CLI: `baton call` expects JSON from every operation, so `attachment.content` and `attachment.thumbnail`, whose answer is the file itself, stopped at "not in JSON". There was no download command either. Until the fix ships, `attachment.get … max_chars=65536` gives a text file's whole text.

hotfix-batch-4 fixes it, branched from phase-2-build:
- **`baton download KEY at_… [--out FILE]`** writes an attachment's bytes to a file. The default name is the attachment's own base name in the current directory. `--out -` writes to standard output. It never overwrites a file without `--force`, and never writes a binary file to a terminal. `--thumbnail 400|800` takes a picture's thumbnail.
- **`baton call` on an operation whose answer is a file** writes the bytes to `--out`, or to standard output when that is not a terminal. It never fails on them as "not in JSON".
- **`baton ops NAME`** prints the operation's method, path, credentials and access, then its path, query and body fields with their types, limits, required marks and descriptions, from the schema the server publishes.

The batch merges after hotfix-batch-3, rebased on it. Both are installed together, and a CLI pre-release follows the install.

**Decision pictures that don't line up (BAT-45).** An agent put before and after pictures on one option and none on the other. On another decision, it put three pictures on one option and a picture of two choices on the other. The owner could not compare either. The README already gives the rule, but agents learn decision.raise from its field descriptions, and those said only "at most 8 pictures".
- **Now:** the agent guide and the coordinators' card (BAT-45) say it in full. An option's pictures show that option alone. Every option gets the same views, in the same order, with the same captions. An option with nothing new to show gets a picture of the current state. The current state, before pictures and comparisons go in the context.
- **hotfix-batch-4:** the README's picture paragraph says the same.
- **Slice 3's integration lane:** slice 3 owns the operations' descriptions (R197), and R200 measured their bytes.
  - `DecisionOption.images` and `DecisionImage.caption` say the rule in one line each.
  - `decision.raise`, `decision.amend` and `decision.record` answer with `warnings` when some options have pictures and another has none, or when the options' shared captions are not in the same order.
  - It is a warning, not a refusal: the README allows views only one option has.

**The rest of the agents' reports** are cards: BAT-46 (done for work with nothing to merge, a decision for the owner), BAT-47 (a note in reply to a question), BAT-48 (answering a decision by a note on its ticket), BAT-49 (closing an actor wait), BAT-50 (no assignee at create), BAT-51 (what satisfies `review_by_other`, checked against slice 3's review.submit) and BAT-52 (the compact ticket view's summary line).

## R204. The arcs contract's choices and gaps (2026-11-03)

The arcs contract commit (arcs-build, through 7ddc239e) is built and tested. Its measurements come next. Its gaps are ruled as follows.

- **AC-G13, `place` on ticket.transition:** a single string, `now:N` (N from 1 to 20), `next` or `later`, not an object. With an object, the every-field refusal of ticket.transition passed 1.5 KB and left fields out. The string fits with room to spare. The plan's "with a rank" means `now:N`.
- **AC-G10, the rank's limit:** 20, the same as `now_max`'s top (0 to 20). The release name stays at 40 characters, and focus.change and focus.validate keep writer access, as the contract chose.
- **AC-G11, `arc_type`:** checked as one of the config's types, with the same limits as `types` and no pattern of its own, so it is never stricter than the types it names.
- **AC-G12, `focus.changed`'s payload:** the contract declares its type now, so the name scan covers the event before anything writes it.
- **AC-G14, focus.get's `changed_at` and `changed_by`:** the API keeps these names, read from the focus row's `updated_at` and `updated_by`. The row has one record of its last change.
- **The fail-closed tests:** TestArcsParametersRefusedUntilBuilt sends a move and a body that are valid in every other way. Only the arcs refusal stops it, and the test proves that with a red run. TestArcWorkflowSeed gets its red run too.
- **AC-G3 stays the builder's:** register focus.body with the redaction engine before focus.change writes it.

AC-G1, AC-G2 and AC-G4 to AC-G9 stand as the results file records them. The measurements in plan section 5 come next, each against its budget.

## R205. hotfix-batch-3's second review: the proof respects the address binding (2026-11-03)

The second review found F1 as R202 rules it. The round 1 hijack is closed, and the proof reaches no table, event, log line or answer. It found one gap. The proof check ignored where the proof came from. Anyone holding a copy of a connection's token could prove the connection from any address. If the approver then ticked the new address, the extension added workspaces and roles to the copy's reach, and a replace pickup gave the copy a new token and revoked the real host's.

The ruling: **a proof counts only from an address that matches, under the connection's binding, the address its token was picked up from**, as a session token's address is checked. This applies at request time and at the replace pickup. A connection with its binding off accepts any address. A proof from elsewhere is refused 409 `install_id_in_use`, in the same words as a missing proof. The fix says to ask from the host's own network, or to enrol a new connection.

The proof is stricter than the token itself: a connection token still works from another address, and only two addresses at once within a minute are refused. A stolen token therefore keeps what the connection already holds, but cannot widen it. A host that moved networks keeps its token and its sessions. To extend the connection it asks from its old network. Otherwise it enrols a new connection for the other workspace, which a person approves.

Two small fixes go with it:
- **The CLI compares servers in one form.** `ParseServer` normalises the host's case and drops a default port, so the same server written two ways still gets the proof.
- **A failed read of the held credentials is reported**, never passed over as "no token held".

## R206. The arcs contract's measurements (2026-11-03)

The arcs contract measured plan section 5's budgets on four texts (arcs-results.md, "Contract measurements"). Two are within: the board column's `paused`, and `focus.changed`'s listed form. The rest are ruled here.

- **CMA-G1, a child's arc block in snapshot.get:** the goal line, the no-gos and done_when are each cut to 120 bytes, and the block's budget is 460. It stays on the cut side, cut whole when the snapshot is over its budget. The floor is unchanged.
- **CMA-G2, an arc's rollup:** children are counted by state category, the workflow's fixed set, never by state name, so the child workflow's size doesn't grow it. Blocked children are listed up to five, with `owed_by` cut to 40 characters, then counted. The budget is 800.
- **CMA-G3, the board card:** `CardBudget` rises to 1,128 by ruling 22's method, so a card with its arc and `paused` keeps 61 title characters.
- **CMA-G4, the ready row:** `why` names the place, as the plan says, so `WhyBytes` rises by the place's 41 bytes to 124. The ready row's budget rises to 474.
- **CMA-G5, focus.get:** focus.Validate counts each pause exception among the 50 arcs a focus may hold, with a `too_many_arcs` violation past 50. focus.get then stays within 8 KB.
- **CMA-G6, the digest's focus line:** 200 bytes. The release name is cut to 29 bytes when needed (with an ellipsis), Now's keys are listed up to five, and the rest are counted.
- **CMA-G7, a connection.list row:** `ConnectionRowMax` rises to 424, the measured widest row with an arcs level.
- **AC-G15, `arc_type`:** it names none of the config's `types`, as ruling 9's "first free" upgrade implies. Naming one is the violation `arc_type_taken`.
- **AC-G16, replaying the focus:** a focus.change of up to 20 changes keeps them as a list in `focus.changed`. One of more than 20 writes the whole resulting body instead, as `config.changed` carries the whole config. Each event either lists every change or carries the body, so the replay is exact. The 2 KB budget is for the listed form; the body form is within focus.get's 8 KB.

The contract takes the parts that shape the interface now: CMA-G5's violation, AC-G15's violation and AC-G16's payload, each with its test. The budget raises (CMA-G3, CMA-G4, CMA-G7) and the cut rules (CMA-G1, CMA-G2, CMA-G6) are the builders', alongside the fields that need them, each measured again when built.

## R207. Slice 3's builders: B3's gaps, and who edits which file (2026-11-03)

B1 and B3 split slice 3's files (plan section 10), and most of B3's remaining items need a line in a file of B1's. The order: B1 finishes its continuation first. Then B3 builds what is left, and may edit B1's files for the items named here. Each edit is one B3 commit, with a test red without it.

**Files B3 edits after B1:**
- **B3-G10:** `core.Reply` carries the resolved session, so `httpapi` splices `notice.For` into each session-token reply. Rate limits (A13) follow, with `ratelimit` placed in the import graph.
- **B3-G3, B3-G17:** `view`, `notice`, `ratelimit` and `restart` join the app's modules, and each gets its place in `TestImportGraph`'s fixed graph, as B3-G17 lists them.
- **B3-G9:** declare `clock.jumped`, `server.stopped` and `server.restarted`. Wire the start-up clock check's caller and its flag in `app` and `cli`.
- **B3-G12:** `api.Digest` gains its claims part and the header's WIP line, as the contract measured them (ruling 18). B3 fills them in `internal/digest`.
- **B3-G1, B3-G2:** `event.stream` declares `not_found`, and its OpenAPI describes `text/event-stream`.
- **B3-G14:** `behindWords` and `api.Behind.Reasons`' doc gain slice 3's reasons in 3.md's words ("Not moved · claimed, unmoved").
- **B3-G15:** the holder's snapshot marks an open item someone else owns, as the digest's `why` does.
- **B3-G8:** `api.ItemCue` gains `line` and `item` (the matching open item's key, when one says the same). The 20 rows of 150 characters stand.
- **B3-G11:** a migration adds an index on `event (workspace_id, type, seq)` for `notification.list`'s read.

**B3-G7, sign-in activity:** `me.signins` (`GET /v1/me/signins`) is human-only. It reads the caller's own sign-in rows from `security_event`, newest first: time, address, client and result. It pages 50 rows with B3-G6's cursor and keeps 90 days, as the sweep does. `sign_in_failed` reads the same rows. A failed sign-in counts as from a new address when that address has no successful sign-in by the account in the last 90 days. So nothing depends on identity's memory.

**Defaults confirmed:** B3-G4 (the stream's slot), B3-G5 (only the owner changes a view; its owner, or an admin once shared, deletes it), B3-G6 (the minute and count cursor), B3-G11's numbers (30 days, 200 events, 50 rows, 160 characters), B3-G13 (the two reasons' readings) and B3-G16 (items_orphaned's defaults).

**B3-G18:** the integration lane builds the soak's slice 3 races and the load test's pre-registration, as its task already says.

**B1:** its fifth continuation committed runs and idle limits (b9c22424) before stopping at a usage limit. A fresh continuation records that commit and continues from STATUS.md's step 2.

## R208. Done without a merge: a merge or a result (BAT-46, 2026-11-03)

The owner answered BAT-D54 with A: done takes a merge or a result reference. They left the exception and unblocking the agents to the coordinator: "Might be useful to add an exception for things that don't require a merge? Unsure. Leaving it up to you to analyze and figure out, and unblock agents somehow."

**The exception is the result.** Work that is merged names its merge. Work that succeeded without one (a release built from a tag, a measurement, a report, a cleanup) names its result instead. No ticket type or label switches the rule off, so every done ticket still says where its work is.

**What is built (hotfix-batch-5, product-wide):**
- **A state's `required_one_of`:** a list of field sets. A move into the state needs every field of at least one set: at most 4 sets of up to 4 fields, each naming a field the config defines. It stands beside `required_fields`, which stays as it is. Validation refuses an empty set or an unknown field.
- **A field type `reference`:** a revision of 7 to 40 hex characters, an http or https address, an entry or attachment of the ticket (`e_…`, `at_…`), or a tag name of at most 100 characters, which is letters, digits, `.`, `_`, `-` and `/`. The lint applies as it does to any text.
- **The default template:** done gains `result_ref` (type `reference`), and its rule becomes `required_one_of: [["merged_revision"], ["result_ref"]]`. Existing workspaces keep their config. The README's upgrade entry says how an admin adopts the rule in the workflow editor.
- **The refusal:** `required_fields_missing` names the sets in words ("done needs merged_revision, or result_ref"). Its fix shows both forms of the move.
- **The workflow editor:** a state's required fields show "or" between the sets. Adding a set is one control beside the existing required-fields picker. Captured before and after.
- **The API reference, OpenAPI, the README's agent walkthrough and `baton ops`** follow from the schema.

**Until it ships:** a ticket whose result is in a commit on the main line (a release's head, the commit holding a measurement's record) names that commit as `merged_revision`, saying so in its done entry. A ticket with no commit waits for this batch. After the install, the coordinator proposes the new done rule for each of the owner's workspaces, for the owner to approve.

## R209. The owner's answers on paths (BAT-D55 to D58) and replies (BAT-D59 to D62) (2026-11-03)

**A path a reader needs (BAT-29).** The owner answered BAT-D55 "other", in their words: "I'm actually not too sure what I'm seeing in these screenshots. Some of these look like if I were to post them, but as a user I usually get the results from the AI. Also, quite often scripts aren't put in %USERPROFILE% so we can't expect them to be there always. It makes sense to give a concrete path for that machine. Let's make it more clear what I'm seeing. I think visually as the reader B looks the nicest? But suggesting a reusable path is also nice (although note it'd be different for mac and windows) although often not viable." They chose A on D56, B on D57 and A on D58.
- **The way is the host mark (B).** When the lint refuses a path, it offers to mark it as a path on a host. An agent's host defaults to its connection's host label; a person picks one. Inside a mark, only the path rules stop checking. Secrets never pass.
- **A portable form is a suggestion, never a requirement.** It is offered beside the mark only where one exists, in the host's own form: `%USERPROFILE%` on Windows, `$HOME` on macOS and Linux. A concrete path on its host is always acceptable.
- **The writer alone marks it (D56 A).** It is recorded with the writer, the host and the rules it passed, and listed on the Lint page.
- **An account name in a marked home path is rewritten when stored (D57 B),** to the host's home variable. A path outside the home folder stays as written.
- **The reader sees a box under the sentence (D58 A),** with the host and Copy.
- **Allow entries stay an admin's tool,** not offered in the refusal. BAT-55 (secret rules can never be allowed) and BAT-56 (the home path's hint) are built with this.
- **The pictures at approval lead with the reader's view:** an agent's entry as the owner reads it. Each picture says whose view it is.

**Replies that land where they count (BAT-47).** The owner chose B on D59, adding "Make sure the UI/UX is clear if it's an answer or a note and easy to understand as a user", then B on D60, B on D61 and A on D62.
- **The composer starts as an answer** when a question to the writer is open. It must be unmistakable which one is being posted:
  - the type control reads Answer;
  - the bar names the question being answered;
  - the Post button says "Answer" or "Post note";
  - "Post as a note instead" switches all three at once;
  - the posted entry reads "Answer to impl-2's question".
- **The asker or the one asked marks a question answered** with an entry already written (D60 B), from the question's menu or Needs me's row.
- **Done or closed closes a ticket's open questions** (D61 B). They read "closed with the ticket", leave Needs me, and reopen when the ticket reopens. This fixes BAT-54.
- **An agent's note on a ticket with a question open to it is kept** (D62 A). The reply carries a `question_open` warning naming the question and how to answer it. The agent's session digest gains *Questions to you* and *Your questions with a reply* (BAT-53).
- **A note that looks like a decision's answer points to the decision card** (BAT-48). Baton never takes it as the answer.

**Order:**
1. hotfix-batch-6 builds BAT-29 with BAT-55 and BAT-56 after batch 5 merges.
2. hotfix-batch-7 builds BAT-47 with BAT-48 and BAT-54. Both batches change the composer, so batch 7 follows batch 6.
3. The digest's two parts (BAT-53) are built when slice 3's B3 has finished the digest's claims part, which edits the same file.

## R210. Slice 3's B1: tests that write as an agent claim first (B1-G21), and three gaps B3 finishes (B1-G32, G36, G37) (2026-11-03)

**B1-G21: the lease lands now, and B1 makes the earlier tests claim first.** Once the lease is committed, an agent's write on a ticket needs its claim. 51 tests in B1's own packages and 27 in `item` and `decision` write as an agent without one. These tests are about something else, so each of them claims first, as a real agent does:
- **One helper in `internal/apitest`** takes the claim for an agent client before its write. Taking a claim the client already holds records nothing.
- **B1 calls it** from each package's move and summary helpers, and from the tests that write directly: the 51 tests in `workflow`, `ticket`, `claim`, `wait` and `apitest`, and the one line in each of `item`'s and `decision`'s move helpers (`helpers_test.go`). Those are test setup only, with no change to `item` or `decision` code. B3 is waiting for B1 (R207), so nothing else edits those files.
- **A test of the lease itself never uses the helper.** Each operation the lease gates has a test showing `claim_required` without a claim.
- Then B1 builds what the lease was holding back: `requires_claim`, `Require`, `claim_required` ranking before `items_unsettled`, `review_by_other` with `review.submit`'s entries, the emptied ledger, claim-based WIP and `self_reviewed`. B1 also builds `session.end`'s `abandon`, which its STATUS.md designs. It runs the `decision` and `ticket` suites whole first.
- The integration lane makes the earlier demos and Playwright specs claim first (R85d).

**B1-G36: B3 builds `snapshot.get`'s `since_seq`.** It is F6, which section 10 gives B3. B3 adds it to `internal/ticket/snapshot.go`, one more of the B1 files R207 lets B3 edit.

**B1-G32 and B1-G37: B3 tells the holder, in `notice.For`.** This covers:
- a person's move or close that ends an agent's claim (`claim.released` with `moved_to`, or `ticket_closed`);
- `ticket.unblocked` to the actor whose claim parked the ticket.

Each is one commit with a test that fails without it.

**Accepted as built:**
- `wait` reads the ticket's newest claim by SQL to name who parked it. `wait.parked_by` stays unwritten, since writing it would change wait versions with no wait event.
- A wait added and closed after an unblock, with no claim taken in between, records `ticket.unblocked` again. `ready.go` follows the same rule.

## R211. Slice 3's B1: the holder's own move keeps its claim (B1-G41), and a hand-off through entry.append needs the claim (B1-G42) (2026-11-03)

**B1-G41: a holder's own move out of the active states keeps its claim.** A claim ends only on the record: a release, a hand-off with `release`, a takeover, an expiry or a revocation. R106 defines `claimed_unmoved` for exactly this case: the agent holds the claim while the ticket is not in an active state. The card's flag and the behind notice tell the holder to release, so B1's product stays as built.

The three tests in `item` adopt the lease, test setup only:
- `TestBehindReasons` expects `claimed_unmoved` where its holder keeps the claim, or releases first where it tests another reason;
- `TestReadyForMe` releases after its walk, or expects the holder's row (ruling 20);
- `TestItemsUntouched` takes its long claim before the walk.

B1 edits them, as R210 lets it edit `item`'s helpers: B3 is waiting for B1 (R207), so nothing else edits those files.

**B1-G42: `entry.append` with `type: handoff` needs the claim,** like `handoff.write`. It goes through the same `Require`, in `entry`, with a test that fails without it.

## R212. Approve to Next, needs.get and pictures, faster; the viewer's Full screen and new tab (BAT-57, BAT-58) (2026-11-03)

The owner reported that the next item after Approve, decision pictures, and the decision and board pages were slow. An investigation on copies of the live data found no regression: every step costs at most 0.1 s on the server, within 1.5 times across loads of 3 to 16. The wait the owner sees comes from round trips in sequence, a duplicate read, Next loading a whole ticket page cold, pictures revalidated on every view, and the Mac's load that day. hotfix-batch-8 builds:
1. **One needs.get per Approve.** The review step's open order is read once, when the step opens, so Next follows it as designed. The second Approve read runs beside the first, not after it.
2. **Next is warm.** As soon as Approve succeeds, the next item's ticket is fetched, so Next opens without waiting.
3. **needs.get costs less.** A counts-only read skips the per-row checks it does not need. The decision check reads its events in one query, not one per decision (no N+1). No migration: slice 3 holds migrations from 11000.
4. **Slow requests are logged:** each request slower than 500 ms writes one line with its operation, status, duration and workspace key. It records no ids, paths or text.
5. **Pictures are cached by content.** A picture's and a thumbnail's address names its content's SHA-256. When the address names the current content, the answer is `private, max-age=31536000, immutable`; any other address revalidates as today, so a redacted or withdrawn picture never shows from a cache in a page loaded after the redaction (guard `content_revalidate` keeps its meaning).
6. **BAT-58, the picture viewer.** Beside Actual size:
   - **Full screen** grows the viewer to fill the browser window on a desktop, where it is capped at 1100 by 820; it uses the full-screen layout phones already have.
   - **Open in a new tab** opens the picture alone at full size.
   - Esc closes the viewer, as now.

The batch follows hotfix-batch-6 and does not wait for it. It keeps out of the composer, the lint, and slice 3's areas.

## R213. hotfix-batch-8's review: the desktop's Full screen, what a cached picture keeps, and failed prefetches (2026-11-03)

- **Full screen keeps each device's own layout.** On a desktop, the viewer fills the browser window with the desktop's layout: side arrows, the header and the compact foot. The picture's drawn size is never smaller than in the dialog. A phone's viewer already fills the screen. This replaces R212 item 6's "uses the full-screen layout phones already have".
- **A picture viewed before a redaction stays in that browser's own cache.** It stays at its old content address and is never served again by the server. Pages loaded after the redaction never name that address. The README's operator notes say so.
- **A failed prefetch is not kept.** Next's page reads the ticket again, not the cached error.
- **Later:** a thumbnail's address may gain a rendition token when thumbnails are drawn differently. Today's addresses name the content only.

## R214. The owner's answers on adding agents (BAT-D63 to D65), Ask (BAT-D66 to D68), and @mentions (2026-11-04)

**Adding an agent that already exists (BAT-60).**
- **D63, "a mix of A, B and C".** Team's button reads **Add agent**, and replaces Enrol an agent. It opens one flow: a searchable list of the agents the person may see (handle, hosts, workspaces), with **A new agent…** last for enrolling one. The agent's own row offers **Add to a workspace…** (B), and creating a workspace asks **Who works here?** (C). All three open the same flow.
- **D64, A, made smart as the owner suggested.** The dialog shows every permission the agent's connection holds as ticks, set as it holds them.
  - Left as they are, the connection gains the workspace and its permissions apply there too.
  - Changed in either direction, the agent gets a separate connection for this workspace, with the permissions ticked. The dialog says so: a connection's permissions apply in every workspace it holds.
  - One connection is one token, on one host, with one set of permissions in all its workspaces; one revocation ends it everywhere. Separate connections are separate tokens and enrolments, each revoked alone.
- **D65, A.** At its next session start, the agent is told its connection holds the workspace, who added it, its role there, and how to act there.

**Ask (BAT-62) and replies (BAT-61).**
- **D66, B.** An answer to your question shows in You asked on Needs me, counted until you accept it, reply or withdraw.
- **D67, other.** A reply on a ticket you filed shows under FYI, not counted. Being named in an entry is BAT-67.
- **D68, B.** Ask puts the question on the ticket you are on, or on another ticket you find, or on a new question ticket. The owner added: **a quick-action button on every page.** It is a round floating button that opens New ticket and Ask, and later more actions (documents, arcs). It replaces the app bar's Ask button in the design; the q key stays.

**@mentions (BAT-67).** `@handle` in an entry's text names a member, and the named member is told:
- a person sees it under FYI on Needs me, not counted;
- an agent finds it in its session notices, and `baton wait --addressed-to-me` wakes for it.
A mention never moves or blocks anything.

**Order:**
1. hotfix-batch-7a: R209's replies (BAT-47, BAT-48, BAT-54), BAT-63, BAT-64, BAT-65, and the agent picker in today's Enrol an agent.
2. hotfix-batch-7b: Ask, You asked, FYI replies and the quick-action button (BAT-61, BAT-62), then @mentions (BAT-67).
3. hotfix-batch-9, beside 7a: the Add agent flow (BAT-60).

## R215. Batch 7a and batch 9's split, and the added agent's notice (2026-11-04)

- **The agent picker moves from hotfix-batch-7a to hotfix-batch-9.** Batch 9's Add agent flow replaces Enrol an agent, picker included; building the picker twice would collide in the same files.
- **The added agent's notice (D65 A) is delivered by slice 3's notices.** Batch 9 records the workspace a connection gains in that connection's event. Slice 3's notice.For tells the agent at its next session start; the line joins slice 3's integration when both are on phase-2-build.
- **The digest's two question parts (BAT-53) stay with slice 3's digest work,** as R209 says. Batch 7a builds the rest of R209's replies.

## R216. The owner's answers on approvals and progress (BAT-D69 to D72, BAT-66) (2026-11-04)

The owner asked for views on D69 and D70; the coordinator's answers on BAT-66 stand unless the owner changes them.
- **D69: A now, C with arcs, the showcase apart from technical work.**
  - A technical ticket closes when an agent that did not build it approves its review (slice 3's review_by_other).
  - A ticket for the owner still waits for a person's approval, opening on "What changes for you" and its pictures.
  - Once arcs exist, an arc may be set to accept at its milestones. Its tickets for the owner then close on review and gather in its showcase, and the owner accepts each milestone once.
  - Showcases and Progress draw only from tickets for the owner. Technical work is one folded line.
- **D70: the template sets the default, and agents raise but never lower.**
  - A template says whether its tickets are technical or for the owner, and a person can change one ticket either way.
  - The agent doing the work, or the reviewing agent in its review, may raise a technical ticket to "for you" with a reason.
  - Only a person turns a ticket for the owner into a technical one.
  - When a technical ticket carries before and after pictures, the review asks whether it should go to the owner.
- **D71: A.** A technical close shows under FYI on Needs me, not counted, with Reopen… for 7 days.
- **D72: A, a Progress page,** with the owner's worry about a crowded app bar answered in the same build. The app bar keeps the places used daily (Needs me, Decide, Board, Progress and, once they exist, Arcs). The admin places (Team, Config, Lint, Server admin) move under one menu at its end, with the phone's menu matching. Pictures come at approval.
- **Visible changes:** a ticket for the owner that changes what people see carries pictures or a GIF. A move to review without them gets a warning, never a refusal.

**Order:** the Progress page and the app bar may come first. The technical close, the raise and its FYI rows follow slice 3's merge, since they need its reviews. Arcs' part comes with arcs.

## R217. Slice 3's B3 after B1: the notice hook, the backup before migrating, the clock banner, and the revoked-claim notice (2026-11-04)

- **B3-G20: app may give notice a hook.** The hook lets notice read a ticket's behind reasons and its items' changes without importing ticket or item. internal/app sets it, as it sets the other hooks, and the import graph stays as it is. The integration lane builds the hook and TestOneBehindNoticePerResponse and TestNoticeItemsChanged, each failing without it.
- **B3-G38: the integration lane builds G5's backup before migrating** (guard backup_first), as plan sections 1 and 7 say, with coverage item 19's settings as its defaults, and records any departure.
- **B3-G39: the UI lane builds the admins' clock banner** in the app's existing banner pattern: one line naming the jump and when it happened, for admins only, dismissable. The screens critic reviews it with the rest.
- **B3-G37: confirmed.** "Your claim was revoked" has no live reader, since only an ended session's claims are revoked, so it stays without a live-session test.
- **Batch 9's connection.updated** carries `added` and `roles` (R215). Slice 3's notice.For reads them when both are on phase-2-build, so an agent is told at its next session start that its connection gained a workspace.

## R218. The arcs step's B1 Server gaps (arcs B1-G1, G2, G6), and slice 3's unregistered column (2026-11-04)

Arcs gaps are named "arcs B1-Gn" here, after the "## B1 Server" section of docs/phase-2/arcs-results.md, apart from slice 3's B1-Gn.
- **Arcs B1-G1: ticket.transition's every-field-wrong refusal fits the 1,536-byte envelope again.** `place`'s pattern becomes `^(now:\d{1,2}|next|later)$`, and the rank's range is checked in code with the same refusal; R204's "stand as built" allows this. The envelope never grows.
- **Arcs B1-G2: an exception sits where its paused parent was in Now (BAT-D35, the owner's answer).** The fixed interface `Pause` gains `At int`, the arc's rank in Now when it was paused. Where runs the exception at that rank among Now's arcs. A focus stored before `At` existed reads `At` as after Now's arcs, as built. The coordinator changes this fixed interface here.
- **Arcs B1-G6: an agent's focus.change through a proposal** uses hotfix-batch-7a's rule for item.update: a proposable write that a token also reaches, whose approval is limited to those the arcs plan names, a person at the arcs edit level or an agent at edit and approve. Until batch 7a is on phase-2-build, build the same rule on arcs-build, and reconcile the two at the merge.
- **focus.validate's leaving_ready and joining_ready** are omitted, not shown as 0, until the claims part computes them (gen-api).
- **AC-G3:** `focus.body` is exempt like the config's body, with the redaction hold's "focus" query, as built.
- **Slice 3: claim.idle_stop** (migration 11004) is neither registered with redaction nor exempt, so TestRedactionCoverage fails on slice-3's head. It holds no text, so slice 3 exempts it in internal/redact/register.go, with the reason. The integration lane, or the full check's fold, does this.

## R219. Who may add a workspace to an agent's connection, and batch 9's fold (2026-11-04)

- **Who may (BAT-60, the coordinator's ruling given with BAT-D64).** An operator, or an admin of the new workspace who also administers at least one of the workspaces the connection already holds. Anyone else is refused 403 access_required, naming who can, and a non-operator never learns whether the connection exists. A separate connection keeps connection.add's own rule, since its host enrols with a code.
- **The design page's view 03** drew decide and propose as unticked confirmations. D64 rules ticks set as held, and add-agent-team.html says so in a note.
- **Batch 9's fold:**
  - revoked, expired and not-yet-enrolled connections refused, with tests;
  - "already in" judged by the server, not by a row's cut workspace list;
  - a non-operator's view tested and pictured;
  - agent.list's row cut tested;
  - the dialog's body naming the workspace by name;
  - the event's `roles` giving the membership's roles after the merge;
  - agent.list's match bounded in the number of host labels it asks for.

## R220. Arcs B1-G9 and G10, and slice 3's upgrade tests (2026-11-04)

- **Arcs B1-G9: only an admin gives an arcs level.** A change to a connection's arcs level needs an admin of every workspace the connection lists, as the plan says ("an admin, who holds edit"). An operator who is not that admin is refused, as built.
- **Arcs B1-G10: the arcs levels are ordered.** Edit and approve includes edit, and edit includes propose. enrolment.approve takes a lower level than the one asked as narrowing, never as not_narrowing. The next lane builds it, with a test that fails without it.
- **Slice 3:** apitest's TestUpgradeFromSlice1World and TestUpgradeFromSlice2aWorld fail with 422 review_required since slice 3's review_by_other. The earlier worlds' walks submit a review before the move, in test setup only, as R210 had the earlier tests claim first. The integration lane, which owns the upgrade fixtures, does it.

## R221. Arcs B1-G11, G12, an agent approver's claim, and the arc workflow on every read (2026-11-04)

- **Arcs B1-G11:** changing a ticket's type into or out of the arc type stays refused (422 invalid_reference on type), as built. arc_state_not_initial is removed from the contract if nothing declares it.
- **Arcs B1-G12: placing an arc in the focus goes through a hook that app wires,** as claim reaches the focus: ticket declares the hook, focus provides it, and app sets it, failing closed when unset. This adds one edge to the plan's section 10 (ticket to focus through app's hook), and the import graph test names it.
- **An approval needs no claim.** A move out of an arc's approval state, by a person at edit or by an agent at edit and approve, is exempt from slice 3's claim requirement. The arc's planner may be holding the arc, and approving is not doing its work. The exemption carries its own guard and a test.
- **Every read gives an arc its own workflow,** not only writes: ticket.list, the snapshot, ready_for, the digest, the claim flags and behind. One helper does it, tested by a ticket.list with type=arc and a ready_for=me reading an arc's state.
- **Names:** the ticket guard arc_off_board is renamed board_leaves_arcs, so arcs' integration check keeps arc_off_board. api/ticket.go's type field says it takes the config's types or the arc type, with gen-api.

## R222. Arcs' ready list, the approval exemption's fail-closed edge, and the remaining readers (2026-11-04)

- **An arc in To shape is ready only for an agent that may shape it:** an agent whose arcs level is propose or higher. ready_for=me leaves it out for any other agent. It is built with part 3's UseArcLimits, with a test.
- **The approval exemption fails closed.** With no claim source registered, an arc approval is refused as lease() would refuse it (errNoClaims).
- **children_open's reach is accepted:** into a done state, or into any state with an edge into done. That is the plan's "into Checking" read from the workflow's shape.
- **The remaining readers use the arc's own workflow too:** wait/check.go, workspace/read.go, item/check.go and claim/sessionend.go, through ForType. Each gets a test where it matters.
- arcs-plan.md's mentions of arc_state_not_initial are superseded by R221. The plan stays as written, and this ruling is the record.

## R223. Agents' pictures and refusals made easy (BAT-69; the owner's "high priority") (2026-11-04)

An agent spent hours failing to put pictures on five decisions. Its connection lacked attach, its decisions were linked to no ticket, and its notes named the pictures by bare id, which the web shows as text. hotfix-batch-10 removes each trap, for every operator:
1. **`baton attach` prints the line to cite each picture,** `![<caption or name>](attachment:at_…)`, in its output and as `cite` in --json. `--caption` sets the words.
2. **A bare attachment id in text shows as what it is.** An `at_…` id outside an image, a link or code, in an entry, a decision's context or an option, is drawn on the web as the attachment's chip: a picture's thumbnail, or a file's name, opening the viewer. The writer's reply carries a `bare_attachment` warning with the line to cite it. Never a refusal.
3. **A decision's pictures link their own ticket.** A decision whose picture lives on a ticket it neither blocks nor is about gains that ticket in `about`, with a warning naming it, in decision.raise, decision.amend and decision.record. This replaces the refusal. A picture from another workspace stays refused.
4. **scope_missing names the way out:**
   - the connection by id and host label;
   - that a permission added applies from the agent's next session;
   - who may add it;
   - for an agent, the line to ask its person.
5. **The README's agent walkthrough and the agent guide** show a worked example: attach pictures, raise a decision with each option's own pictures, then read it back.

BAT-68's Team design (an agent's connections at a glance) follows separately.

## R224. Arcs B1-G16, and a workspace the session does not act in (BAT-71) (2026-11-04)

- **B1-G16: an agent's idea stays quiet as built.** No Needs me source reads ticket.created, so an agent's idea reaches no one's Needs me, and TestAgentIdeaQuiet pins it. The quiet list and its 30-day fold belong to the Arcs page (B2), read from each arc's created_by and its kind. B1 checks that the arcs read carries created_by with its kind, and adds it with a test if not. A person an agent names as an idea's assignee hears of it as of any ticket.
- **BAT-71: a workspace the session does not act in.** When the caller is a member of a workspace that its connection holds, and its session does not act there, the answer is 403 `workspace_not_in_session`. It names the workspaces the session acts in, and its fix names `baton session start --replace` with the `--role WS=ROLE` to add. This opens no existence oracle (appendix B): the caller holds the connection and already knows its workspaces. Any other workspace, unknown or outside the connection, keeps not_found, word for word. workspace.list stays the session's workspaces; `baton session show` also names the connection's other workspaces.
- **session_ended names its way back.** Its fix names `baton session start` with the roles the session acted in, and the detail says whether it ended at its 24-hour limit, unseen for 30 minutes, or by an end or revocation.
- BAT-71 is built in the next small batch, with BAT-70.

## R225. Needs me under load (BAT-70) (2026-11-04)

Needs me failed whole when the server's machine was overloaded: needs.get ran past the 5-second read limit. It must show what it can, for every operator.
- **needs.get reads its parts in order.** First the owed rows (Decide, Ratify, Approve, Answer, Unblock), then You asked, then Check and FYI. Each later part reads only with the read limit's remaining time, less a reserve of a fifth of the limit. A part that runs out is left out, and the answer names it in `unread`. Its sections' counts are left out of `total`, and the answer says so. If the owed rows themselves run out, the read fails as now. The busy refusal's fix says to retry, and for an operator it names the read limit's setting.
- **The read ends cleanly on both engines.** A cancelled statement aborts a PostgreSQL transaction, and SQLite's interrupt leaves it open. A read with a part left out returns what it read on both, with a test on each.
- **The web shows what came.** Each unread section shows one line, that it was not read in time because the server is busy, with Retry, which reads that section alone. The badge counts what was read and marks that it is partial. A whole failure keeps its Retry.
- **The read limit is the operator's setting:** `--read-timeout` beside the other limits, default 5 s, from 1 s to 60 s, in the operator docs.
- **Cheaper parts, measured.** Time needs.get's parts on a world at the write limits, before and after. Change a query only with both measurements and its query plan in the record.

## R226. Slice 3's B2 plan gaps: Needs me's Review and the claim Check rows, and the rest (2026-11-04)

The plan gives Needs me a *Review* section and new *Check* rows (its sections 1 and 6, needs-3.html), but no lane was given their server. They are built now, before the full check, as additions to needs.get (v1 is additive). B3, which holds needs (section 10), builds items 1 to 8 with their tests; then B2 builds part 11 and the web for items 5 to 8 and 10; then the full check.
1. **B2-G1, Review.** needs.get gains section `review`: the tickets in a review state (one whose moves out carry review_by_other) that wait on the viewer. That is a ticket assigned to the viewer or to a role the viewer acts in, never one the viewer wrote or held since it entered the state. Overdue first. A row says when it goes stale (72 hours in review) and what it blocks. Review counts in `total`, and reads with the owed rows (R225's order).
2. **B2-G1, the claim Check rows.** CheckRow gains four sources:
   - `claim_forced`;
   - `claim_stranded`: a session ended holding the ticket;
   - `claim_stopped`: the 8-hour stop;
   - `stale`: an active ticket assigned to an agent, unheld, unchanged for 3 days.
   Each goes to the person who answers for the agent and counts until acknowledged. Each is worded as BAT-36's rows are: what happened and on what, why, and where to act.
3. **B2-G5.** A person's takeover of a holder that still renews is recorded as forced, as an agent's is. It lands as `claim_forced` for the person who answers for the agent whose claim was taken.
4. **B2-G9.** ClaimBrief carries `lease_s`, the claim's own lease, within the row budget.
5. **B2-G12.** A notification carries its event's `seq`; a request that is due carries none. Opening an event row marks read to its seq. *Mark all read* marks to the newest seq the list showed, per workspace (the list's `as_of`), never to the workspace's head.
6. **B2-G18.** A notification carries its `actor` when it has one, and the web words the row as bell-3.html draws it ("ops took over PA-16 from you").
7. **B2-G26.** board.get carries `claims_held`, the workspace's live claims, and the *Limits and timings* line reads it.
8. **B2-G28.** security_event.list carries `operation` and `object`, and a row is worded from them ("Tried to move PB-7"). "New to this account" and the connection's host stay out.
9. **Accepted as built:**
   - B2-G22: the review says the connection's claims end, without naming them;
   - B2-G23: the six-permission order;
   - B2-G24: the run gap is clamped to the idle limit, and the tab says so;
   - B2-G29: the first tab, *Workspaces*, holds the page as it was;
   - B2-G30: the sign-in notice stays until the account page is opened or it is dismissed.
10. **B2-G27.** A save of limits, timings or who may take over is confirmed (2d's rule). The dialog's line says when it applies:
    - limits, at each agent's next claim;
    - timings, from each claim's next renewal;
    - who may take over, at once.
11. **B2-G31 is deferred.** event.stream gains no workspace or ticket filter in slice 3; a card follows. The ticket page keeps event.read.

## R227. Arcs B1-G17 and G18: claim's arc refusals as built, with two changes (2026-11-04)

- **Work under an arc whose plan was never approved is held**, as work under an arc sent back to shaping is. Its refusal names its own reason, `not_approved` ("its plan is not approved yet"); `sent_back` stays for an arc sent back.
- **Planner work can be refused `reserved`:** a claim on an arc takes a place like any other, and the other arcs' minimums hold. Accepted.
- **Places count agents' claims only, everywhere.** A person's claim is shown, not counted (slice 3's ruling 3). focus.get's `places_free` counts as the claim check does, with a test that the two agree.
- **An agent below propose may claim an arc in To shape.** The ready list steers it away (R222), and the arc's own edits are gated by its arcs level. Accepted.
- **A ticket under an unlisted arc is refused `not_in_now`,** naming its nearest arc. Accepted.
- **B1-G18:** the ready list's arc rule is a second ticket hook, wired by app, that fails closed as UsePlacer does. Accepted.
- **The refused claim is not counted twice:** the fix_call's search for ready work judges places without the refused claim, with a test that a takeable ticket is offered.

## R228. hotfix-batch-10's review, round 1: an option's picture goes in its images (2026-11-04)

An option's label, explanation and trade-off are plain text, so a cite line written there is itself a bare id. If the warning asks for the cite line again, the agent loops. This amends R223.2:
- **In a plain field, the warning names the option's `images`.** For a bare id in an option, `bare_attachment`'s fix gives the entry to add to that option's `images`, `{"image":"attachment:at_…","caption":"…"}`, never a cite line. In a Markdown field (an entry, a decision's context), it gives the cite line as now.
- **Each id is named under the field it was found in,** such as `options[B].explanation`, not under the first field.
- **An id that is no file of the workspace** is named as text that stays text, with no promise of a chip.
- **The API reference** gains rows for:
  - `bare_attachment` and `pictures_linked`, and the decision writes' warnings;
  - the refs' `filename`, `size` and `kind`;
  - scope_missing's connection, `host_label` and `ask`;
  - attach's `cite`.
- **Smaller items:**
  - linkPictures' own workspace scope gets a test that fails without it (the review's mutant survived);
  - spec 116-bare-attachments takes a free number in the batch's range;
  - scope_missing's plain output keeps `ask`;
  - "on Team" names the place: Team, the agent, its connections.

## R229. Arcs B1-G19 and G20 (2026-11-04)

- **B1-G19: the workspace's claim limit counts agents' claims only.** Slice 3's ruling 3 says claim limits count agent claims only, and a person's claim is shown, not counted. claim's checkWIP counts a person's claim against `limits.workspace`, so slice 3 fixes it in its full check, with a test where a person's claim leaves an agent's claim within the limit. The arcs lane does not change slice 3's code.
- **B1-G20: a planner's claim on an arc counts under that arc.** A claim on an arc itself is work on that arc. Its arc in Now shows the agent, its at least is met, and it gets no `arc_no_ready_work` while a planner holds it. Test it.
- **Accepted:**
  - the version-0 walk's fix in focus.check (validate's and change's effects now count holders and minimums at the next version);
  - `arc_no_ready_work` on any arc in Now whose children are all in backlog. It is a warning and never refuses.

## R230. Slice 3's R226 server gaps: Review's fallback, one stale rule, lapsed claims (2026-11-04)

- **B3-G42: Review falls back to the workspace's people.** A ticket in review that names no role on its review edges, and has no assignee but its writer, waits on every person in the workspace, as an approval does. An agent sees a review only through its assignment or its role, so a review is never broadcast to every agent. The writer is never asked. Test it on the basic workflow.
- **B3-G43 is accepted:** "wrote" means a substantive change since work began, the rule review_by_other uses.
- **B3-G40: one stale rule.** The Check row `stale` uses the workspace's `stale_active_s`, the same moment as the board's stale badge, not a fixed 72 hours. Review's "goes stale" keeps `stale_review_s`.
- **B3-G41: a lapsed claim strands its ticket too.** A claim whose lease ran out without renewal, on a ticket still active and held by no one, gives a `claim_stranded` row whose line says that the claim lapsed, as well as a session that ended holding it.
- **B3-G44: the web's Review section comes next.** The count already includes Review, and B2's part 11 draws the section before anything ships. Before it builds on them, B2 runs the Playwright specs owed from the forced-takeover change (104, 105 and 108).

## R231. Arcs part 3b's choices (2026-11-04)

- **Accepted as built:**
  - a planner's claim on an unlisted smaller arc counts as work under the listed arc above it;
  - a person's ready list is not filtered, since a person's claim is never refused;
  - work under a full or reserved arc stays listed, since the refusal names the next ready ticket.
- **R222's shaping check reads the session's scopes,** the token's, as Preauthorize does, not the connection's. A permission changed on the connection applies from the agent's next session, as everywhere else.
- **Measure before the second half.** Time ready_for=me for an agent at 2,000 tickets (ruling 8's budget) with arcs nested three deep. If it is over budget, cache each ticket's standing by its nearest arc. Record the numbers before and after.

## R232. Arcs: the ready list's budget (2026-11-04)

- **The budget is slice 3's read budget, p99 at most 200 ms,** measured at 2,000 tickets. PostgreSQL's single idle read at 179 ms leaves no room for load. So the ready list reads the workspace's arcs (id, parent, type) once per read and walks NearestArc in memory, decoding the workspace config once. Record TestReadyAtScale's numbers before and after, on both engines.
- **An agent with no scope list fails closed:** it may not shape. A person's ready list is not filtered, so this never touches a person.
- **TestReadyAtScale is kept** as a measurement harness, run with BATON_MEASURE=1. It asserts no time.

## R233. Slice 3's last web gaps: fields, not word-matching (2026-11-04)

The web must not read meaning out of the server's words. Three small fields go in before the full check, each with its test:
- **Review's fallback row carries `owed_by: any_human`** (wait's party name), and the web words it "for anyone here, from <mover>", never "for you".
- **A notification carries `forced: true`** when a claim ended by force. The bell's "forced" and its danger tone read the field, not the text.
- **A stale Check row carries `span_s`,** the span it has stood unchanged, and the web words its title from that.
- **Accepted as built:**
  - a lapse stopped at 8 hours gets only its claim_stopped row, never a second claim_stranded row;
  - Review shows its stale moment within 24 hours of it, or once it has passed;
  - the confirm's lines for changes past changes_more's cut are left out;
  - "None held now." for zero.

## R234. Arcs B1-G21: the digest's actor carries its session's scopes (2026-11-04)

- **B1-G21: option 1.** identity's SessionActor reads the session token's scopes, through the session's credential. So the digest judges an agent as ticket.list does, and an agent at arcs_propose or higher is offered arcs in To shape there too. Test that the digest and ready_for=me agree for an agent with and without the scope. Built first, before part 3b's second half.
- **The claim's reserved check walks the same tree.** readyArcs reads ArcTree once, instead of walking each ready ticket through the database. Measure claim.take at 2,000 tickets before and after, against the write budget.

## R235. Enrolment asks for attach; event.list's cursors refuse as R224 does (2026-11-04)

- **An enrolment request may ask for every permission a connection holds,** attach included. The request body and the approval accept the same list as connection.add and connection.update. Attach is no power, so it needs no confirm. The approval page shows it as a tick beside the others and lets the approver narrow it. `baton enroll --help` reads the list, so it follows. Today an agent that needs to post pictures must be enrolled and then changed, and then start a second session.
- **event.list's cursors refuse as R224 says.** A cursor naming a workspace that the connection holds, and that the session does not act in, answers 403 `workspace_not_in_session`, not not_found. A watcher polling a workspace its session left out is told why.
- **proposal.collect keeps not_found:** the caller names a proposal, not a workspace.
- Both are built in hotfix-batch-11.

## R236. Arcs B1-G22: the ready row's budget and a person's order (2026-11-04)

- **Accepted:**
  - ReadyRowBudget is 498. It is R206's place added to slice 3's current base of 457.
  - A person's ready_for=me is in focus order with places, though never filtered.
  - The words "loose work", "Paused, <arc>" and "Later, <arc>", with no rank.
  - focus.validate's leaving_ready and joining_ready count work any agent may list; they are not counted per agent. Their docs say "may list".
- **The rank's subquery names its workspace.** A person's list rose from 7 to 17 ms on SQLite, perhaps because the rank's CASE runs over the whole table. Add the workspace predicate inside it, then record TestReadyAtScale's times before and after on both engines.
- **ticket.list's "in hand" stays as slice 3 built it:** held and active rows together. ReadyMine and the digest put held rows first.

## R237. Arcs part 4a: who is told of a pause (2026-11-04)

- **Every holder is told, a person too.** Claim limits count agents only (R227), but telling a holder is no count. A person holding work under the arc being paused hears it in the bell, and an agent in its session's notices.
- **holders_told counts the holders told,** one per session or person, the same as `told`. It does not count claims.
- **Accepted:**
  - the notice ends with a period, as slice 3's notices do;
  - a holder that released its claim before its next read still hears the notice once;
  - a person's ready list at 18 ms, well inside the budget.
- **The declared docs follow CMA-G1 and CMA-G2** when the rollup and the child's arc block are built: by state category, with budgets of 800 and 460.

## R238. Arcs B1-G23 to G25: the bell's pause row, the arc block's texts, and the plan's children (2026-11-04)

- **B1-G23 is accepted:**
  - the bell's kind is `arc_paused`;
  - one change that pauses two arcs gives one row naming both;
  - a person is not shown a pause they made.
- **B1-G24: the arc block's texts get typed storage.**
  - An arc carries `no_gos`, a list of at most 10 lines of at most 120 bytes each. new-arc.html's form writes it, and the arc's edit changes it.
  - A child made from one of its arc's plan items names that item: ticket.create takes `fields.from_item` (an item of the child's arc), and the child keeps it. The child's `done_when` in its arc block is that item's done-when. A child made otherwise has no done_when there, and the block leaves the field out.
  - The arc block reads both, each cut to 120 bytes within its budget of 460 (CMA-G1).
- **B1-G25: a plan's children are the ones made from its items.**
  - `made_before_approval`: the child was created before its arc's first approval.
  - `added_after_plan`: the child was created after that approval and names no `from_item`.
  - TestChildBeforeApprovalFlagged · child_before_plan tests both.

## R239. Arcs B1-G26 and G27, and the rollup inside the view's budget (2026-11-04)

- **B1-G26: config refuses the server's own field names.** A workspace config that defines a field named `no_gos` or `from_item` is refused by config.validate, naming the field, so the server's meaning never meets a config field of the same name. They stay in the ticket's fields, with no column.
- **B1-G27:**
  - **Quiet reads the latest event on the arc or a child,** entries and waits included, not only updated_seq. Measure the read at 2,000 tickets.
  - **Accepted:** the rollup covers direct children; before any approval, every child counts as made before approval.
  - **A cut arc part is named in `omitted`,** as every other cut part is.
- **The rollup never pushes out slice 2a's parts.** In ticket.get's current view, the arc block and the rollup are cut first, each whole, and named in `omitted`, before any part fitView keeps today. Test it at the write limits.

## R240. Arcs: the snapshot floor's margin, and refs before the arc parts (2026-11-04)

- **The floor keeps a margin.** After R239, the quote-heavy snapshot floor stands at 14,335 of 14,336 bytes. One byte more breaks it.
  - Name both cut arc parts under one key in `omitted`: `arc`, counting the parts cut.
  - Assert in TestArcPartsCutFirst that every text's floor leaves at least 64 bytes.
  - If one key does not reach 64 bytes, stop and report the numbers. The budget is not raised without a ruling.
- **The arc parts are cut before refs too.** A view that keeps its rollup but cuts its refs would draw no pictures. The arc block and rollup are cut, whole, before any part that fitView, viewRefs or fitRefs keeps today.
- **The arc block is measured at its widest place,** "Next #50, <key>".
- **B1-G27's record is corrected:** entries and waits already raised updated_seq. Quiet now also reads a claim's events and ticket.unblocked.

## R241. Batch 7b: accepting an answer, and the design's open points (2026-11-04)

**Accept acknowledges; it changes no state (option a).** An answer from the one asked still closes the question as today.
- You asked lists that answered question, counted until the asker does one of three things:
  - **Accept,** a read-marker acknowledgment per question, with its own marker scope;
  - **Reply,** an entry by the asker on the ticket after the answer;
  - **Reopen,** set_state back to open, as today, when the answer did not answer.
- Withdraw does not belong on an answered row; Reopen does.
- **A question ticket made by Ask** carries the label `question`. When it holds no other open work, Accept also closes it: it moves the ticket to its workflow's closed state if the asker may make that move with no further fields. Otherwise the ticket stays open, and the toast says why.

**The open points:**
- **Replies go to FYI (D67).** A reply on a ticket you filed shows under FYI, drawn as ask-choices question 2 C's row, not 2 B's. The ruling wins over the brief's pointer.
- **The question ticket is assigned only when the addressee is a member,** a person or an agent. A role or any_human leaves it unassigned.
- **FYI's reply rows** have Open and Mark read (the `fyi` marker), with their own window of 7 days (D71), not checkDays' 30.
- **The quick-action button replaces Ask at Needs me's head on a phone too.** One way in, on every page.

## R242. Slice 3's full check: the rate limits' setting and the hold line (2026-11-04)

- **A13's rate limits become operator settings (option a).** `baton serve --write-rate N` and `--request-rate N` are per credential, per minute. They default to A13's 120 and 600, and take 1 to 1,000,000, refused outside that range as `--max-poll-wait` is. They are named in the operator docs; an operator with many agents may raise them.
  - The e2e server and the demos set both to the maximum, so seeding thousands of entries never waits.
  - One spec keeps the default and proves a 429 at the 121st write.
  - Nothing else seeds around the API.
- **The hold line shows only where ticket-3.html draws it (option a).** "Nobody holds it" shows on an unheld ticket in an active state. It is left out outside the active states, where nobody is expected to hold it, so FC4's and spec 36's bounds stand. A held ticket shows its holder in every state. Capture an awaiting-approval ticket and a backlog ticket, before and after, from the owner's view.

## R243. Batch 7b: the question label, closing a question ticket, and agents' answers (2026-11-05)

- **`question` is a built-in label,** accepted in every workspace like the server's own field names, so Ask's question ticket is never refused. config.validate refuses a workspace label of the same name with a different meaning.
- **Closing a question ticket on Accept:**
  - If its workflow has a move to a closed state that needs no fields, Accept makes it.
  - If the move needs only a result reference, the accepted answer entry is that reference.
  - Otherwise the ticket stays open, and the toast says why and links the ticket.
  - The web makes the move as a second call after the marker.
- **Accepted as built:**
  - an answered question is listed for 30 days (Check's window), so an upgrade does not count every past answer at once;
  - an accepted or replied answer leaves You asked.
- **An agent's answered questions are listed, not counted.** An agent acts on an answer through its wait and its next move; Accept is a person's.
- **The guard cases live with the package that declares the guard,** so guard-check runs them.

## R244. An agent proposes a human-only move (BAT-42) (2026-11-05)

The owner raised it again: an agent that may not move a ticket (to Won't fix, say) can only raise a decision, and answering one moves nothing. It is built now, as hotfix-batch-12, on batch 7a's item.update pattern, for every operator (R147):
- **ticket.transition is proposable** for a move refused only because its edge is human-only.
  - The proposal names the ticket, the target state, the move's fields (a won't fix reason, say) and the version it was made against. Its hash covers all of them.
  - A move into or out of an approval state is not proposable; Approve already holds those.
  - A move the agent could make itself is refused as a proposal, with the fix to make it.
- **An agent's human_only refusal names the way:** its fix gives the proposal.create line for that move.
- **The person approves on the web,** as with every proposal.
  - The move runs under the person's own authority, with the proposed fields.
  - A ticket that changed since is refused, with the fix to propose again.
  - Several proposals approve together through Approve's batch.
  - Under slice 3, an approval needs no claim (R221).
- **Needs me's Approve row and the proposal's card say the move in words:** "Move PA-19 from backlog to Won't fix", the reason, who proposed it, and the ticket's title.
- **The README's agent walkthrough shows it:** propose the move, wait for the approval, read the result.

## R245. Arcs B1-G28 and G29, the card budget, and the send-back notice (2026-11-05)

- **B1-G28: the arc block keeps its budget of 460 and cuts the goal first.** The goal reads whole on the arc itself. Its no-gos and this ticket's done-when are what the holder acts on.
  - Cut the goal's line first, then the no-gos from the last, each marked as cut.
  - The done-when and the place are never cut.
- **B1-G29: no place before any focus is set,** as the ready filter adds none then.
- **CMA-G3: CardBudget rises to 1,128,** with the size test setting arc and paused at their widest. This comes first.
- **A WIP refusal's `tickets` list leaves paused tickets out,** agreeing with its count.
- **The send-back notice reads "PA-30 went back to shaping: finish this step, then hand off."** Each holder is told once, a person in the bell, as R237's pause notice is.
- **Measure pausedWork:** board.get, and a move into a column with a WIP limit, at 2,000 tickets in TestReadyAtScale.
- **HeldBy fails closed** on a missing tree, with an error, never a panic.

## R246. Batch 12's choices: confirms at approval, who sees a move proposal, a denial's wake, and a key's prefix (2026-11-05)

- **A move proposal never carries a summary edit or a confirm.** When the person approves, the web asks for any confirm the move needs (open waits, a WIP limit), as a normal move does. The confirm is theirs, made at that moment.
- **A move proposal shows only to people who may make that move,** holders of its edge's roles when it names any. A member who would be refused role_not_held never sees it.
- **Accepted as built:**
  - `reason` on every proposal's row;
  - the clearer version-conflict fix for every proposable operation.
- **A denial wakes its proposer:** the proposal's denial is addressed to the agent, so `baton wait` returns with it. Test it.
- **A key names its own workspace.** loadByKey ignored a key's prefix, so a ticket key with another workspace's prefix could load the wrong ticket.
  - Check every operation that takes a key.
  - A key whose prefix is not the resolved workspace answers not_found, as an unknown key does, everywhere.
  - Add a test that a move or a read with PB-1 never touches PA-1.

## R247. Batch 12: an approval wakes its proposer too; operators read every proposal (2026-11-05)

- **An approval is addressed to its proposer, as a denial is,** for every proposable operation. One default `baton wait` returns on either outcome. The README's walkthrough waits once and reads which.
- **Accepted:** an operator reads every proposal through proposal.list and proposal.get (R88). Needs me lists only the ones its reader may act on, and approving or denying still needs the edge's role.

## R248. Batch 7b: Ask with no workspace chosen, and one Ask dialog (2026-11-05)

- **The button and `q` work on every page, a workspace chosen or not.** At All workspaces, with no workspace remembered, Ask and New ticket open with a workspace select first: the person's workspaces, the one used last chosen. The `c` key does the same.
- **One Ask dialog.** The ticket header's Ask… stays, and opens the same Ask dialog with this ticket already chosen. The composer's question dialog is no longer a second way to ask. Links that opened it (p01, RaiseDecision's ?ask) open the Ask dialog.
- **Accepted:** the find hint's words, "a search of every ticket's text comes later", naming no internal step.

## R249. Batch 7b: pictures in a question (2026-11-05)

- **The Ask dialog's question takes pictures, as New ticket's description does** (batch 7a's held uploads). A pasted or dropped picture is held in the browser until Ask. It is then attached to the ticket the question lands on, whether this ticket, another or the new question ticket, and the question cites it. Moving Ask out of the composer must not lose what the composer could do.
- **Accepted:**
  - the toast, rather than the composer's old note, says where the answer shows;
  - "the one used last" means the remembered workspace while the person may still write there, else the first.
- **The comments that still name the composer's Ask** (Composer.tsx, addressees.ts) name the Ask dialog.

## R250. Batch 7b: You asked's row, and the last details of Needs me's rows (2026-11-05)

- **You asked's question rows have a budget of their own, 600 bytes.**
  - The question's words keep up to 120 bytes and the answer's up to 160.
  - Fields that say nothing to the asker are left out: `by` is the viewer.
  - The web shows a row without reading more; Read all opens the question when the answer is longer.
  - At most 5 rows, so needs.get stays within its budget. Measure it.
- **One Retry when You asked was not read in time,** under Answer, where questions now show. Decide does not draw a second one.
- **The words follow the design:** Answer's empty line reads "Nothing to answer."
- **A made question ticket locks To on a retry too,** as it locks About, so the ticket and the question name the same person.
- **Accepted:**
  - Accept's close tries done states before closed ones;
  - on a workflow whose only finishing move needs a field, such as Basic's backlog and its won't fix reason, the question ticket stays open, and the toast says why;
  - a reply row leaves out "held by", which has no field;
  - Decide keeps its head with only You asked rows.
- **Spec 120's flake:** wait on the condition the URL change shows, not a fixed 5 s.

## R251. Batch 12's review: who sees a move proposal, for good (2026-11-05)

- **A move proposal keeps its edge.** proposal.create stores the state it leaves and its edge's roles, outside the hash. Visibility, approval and the history row judge by them, never by where the ticket is now. Once approved, a member without the role still never reads it, as R246 says.
- **Deny answers not_found to whoever may not read the proposal,** for every kind of proposal. It is no way to probe one.
- **The details:**
  - an agent's refused approval names the edge's role holders in who_can;
  - a ticket key with another workspace's prefix answers not_found in event.read and the needs marker too;
  - a stale approval reads "PA-P1 was made against version 1; PA-7 is at version 2".
- **Basic's states get labels** ("Won't fix", "In progress") in a separate card. It changes the default for new workspaces only, and this batch leaves Basic alone.

## R252. Arcs B1-G31: the focus row gets its checks (2026-11-05)

- **B1 builds plan section 3's four focus checks in the focus module:** focus replay, focus_valid, arc_state_known and focus_after_approval. They are registered with check the way other modules register theirs, so `baton audit verify` and the worlds' Check run them. There is no B3 lane in the arcs step, so focus's owner builds them.
- **The test:** TestArcWalkVerifies' focus mutant (a row stored without its paused arcs) fails through Check and audit verify, not only through the test's own replay.
- **Recorded acceptance:** the WIP refusal reads paused work twice (cont27's acceptance). Record it in arcs-results.md's plan gaps.

## R253. Batch 12's fold: the migration, approval through the API, and what the feed carries (2026-11-05)

- **Migration 08202 is accepted** (proposal.move_from and move_roles, outside the hash). It sits above the last released 08201, and below 09000 and slice 3's 11000, as goose's order requires. The install's rehearsal runs it on a copy of the live data and checks audit verify. Slice 3's and the arcs step's upgrade tests learn 08202 at their merges.
- **Approval checks the stored edge everywhere.** Consume, the approval through the API, checks mayMakeMove against the stored roles, as the web does. A member without the role cannot approve by calling the operation. Test it.
- **Proposal events carry no body.** proposal.created, approved and denied carry the proposal's key, operation and state, and the proposer for the wake. The move's fields, reason and title are read through proposal.get, which checks who may read. So a member without the role learns no more from event.read than that a proposal exists.
  - This is older than the batch and applies to every kind of proposal. Check what reads those payloads (the web's live mark, the bell, replay) and move them to proposal.get.

## R254. Batch 7b: mentions in FYI, the fit at Answer, You asked's paging, and the migrations' order (2026-11-05)

- **A mention shows under FYI for 7 days,** like a reply (D71), never counted.
- **Accepted:**
  - at Answer's step, the fit cuts Answer's rows and the answered questions in turn, the longer first, keeping one of each;
  - handles ending in `.`, `_` or `-` cannot be mentioned;
  - a mention of yourself is dropped without a warning;
  - an agent's answered questions are kept by the fit like counted rows.
- **section=asked pages correctly.** Its cursor names the run it is in (answered, open, decisions) and the key within it, so paging never skips or repeats a row. Test paging through all three runs.
- **The migrations install in their numbers' order.** Batch 12's 08202 installs before batch 7b's 08203, because goose refuses an older unapplied migration. If 7b were ready first, it would wait, or its migration would take the next number after the last installed one.

## R255. Arcs B1-G32 to G34: the approval's focus event, what focus_valid judges, and the focus line (2026-11-05)

- **B1-G32: an approval's `focus.changed` carries its arc and place** (plan section 2: "focus.changed with place"). ChangedPayload gains `arc` and `place`, additively; focus.change's own events leave them out. focus_after_approval holds that every `focus.changed` with a place follows its arc's approval or reopen at the seq before. Build it, and kill a mutant that drops the place.
- **B1-G33: focus_valid leaves out what other writes may cause.** An admin may lower `limits.workspace`, and a parent move may take an exception out of its paused arc. Neither is refused. focus_valid leaves `minimums_over_capacity` and `exception_not_inside` out, as it leaves warnings out, and focus.get and focus.validate show both as warnings.
- **B1-G34 is accepted as built:**
  - several workspaces' lines joined with " | " while they fit;
  - Focus cut first and whole;
  - paused arcs named to five, then counted;
  - bytes measured encoded.
- **An empty Now reads "Now: loose work",** not "nothing now", since loose work fills Now then.

## R256. Arcs B1-G35 to G37, and the arcs step's next lanes (2026-11-05)

- **B1-G35: a focus proposal needs an arcs level, not the propose scope** (plan section 2). proposal.create reads the operation before checking scopes. For focus.change, arcs propose or higher is enough; every other operation keeps the propose scope.
- **B1-G36: an agent at arcs approve reads and lists focus.change proposals,** the ones it may approve, and no others.
- **B1-G37: proposal.create runs the focus rules,** so a proposal that would be focus_invalid is refused at once, with the same refusal focus.change gives.
- **The step's next lanes:**
  - B1 builds G35 to G37.
  - B3, the integration lane (plan section 10), first merges slice-3's head into arcs-build, resolving each conflict at its cause, and checks the merged tree. Then it builds its list, with the acceptance walks TestArcIdeaToDone and TestPauseHoldsWork.
  - B2 builds section 6's pages on the merged tree, to the arcs design pages, with Playwright and the screenshot pass.
  - B1 and B3 share the tree by their owned packages, as slice 3's builders did.

## R257. Arcs B2-G1 to G7, and the server's last small items (2026-11-05)

**B1 adds these on the server, each with a test** (the page then reads them):
- **G1:** each of me.get's memberships carries its arcs level, so the page never reads member.get for the viewer.
- **G3:** focus.get carries `history`, its last three versions (version, at, by, a one-line change), so the page never scans the event log forward.
- **The two leftovers from R256:**
  - proposal.withdraw and proposal.collect take the same scope as the proposal's create, so an arcs-level proposer withdraws its own focus proposal;
  - an agent at arcs approve finds the focus proposals it may approve in its digest's Approve, as needs.get shows them.

**Accepted:**
- G2: the rollup is read per arc, six at a time, for the arcs in Now and Next. Later arcs are read when opened.
- G4: Capacity stays read-only with its link to Config (R186).
- G5: New arc's brief goes to the summary's goal and notes, `fields.no_gos` and the parent (R238).
- G6: an arc's approval row is known by `owed_by: arcs_approvers`.
- G7: the brief's spec numbers, with the plan's names after them.

**The page never reads meaning from words** (R233):
- whether a plan waits on you comes from the arc workflow's approval states, not a state's name;
- the arc list uses a real table, or no table roles, so axe passes.

## R258. Arcs B3-G1 to G3, the merge's three reds, and B1-G15 confirmed (2026-11-05)

- **B1-G15 is confirmed:** a ticket workflow's state never takes approvers; `approvers_arc_only` refuses it for good. The three new codes' names are accepted.
- **B3-G1 is accepted:** with no state map for arcs, a state that holds arcs keeps its category and approvers until they leave.
- **B3-G2: ruling 9's upgrade is built by B1.** Where tickets of type `arc` exist before arcs, the workspace's `arc_type` becomes the first free `arc-2`, `arc-3` …, by a migration in the arcs block. Test it on an upgraded world with such tickets.
- **B3-G3: B3 builds `arc_off_board`** in check (plan section 3), with its red run.
- **The merge's three reds are B1's to fix:**
  - TestPauseNotifiesHolders and TestSendBackNotifiesHolders: the test claims move into an active state (`move_to`), as an agent would, so slice 3's not-moved notice does not arrive first;
  - TestEveryTextFieldRefusesAbsolutePath: its connection holds arcs propose, so the call reaches the lint;
  - ticket.Unheld's leaving out paused work gets a test.

## R259. Arcs B2-G13 to G16 and B3-G7, G8 (2026-11-05)

- **B2-G13: a person at arcs propose proposes a focus change from the web.** The design gives people None, Propose only or Edit. proposal.create accepts a person's web session for operation focus.change when their arcs level is propose. Every other operation keeps its rules: a person at edit changes the focus directly, and proposals of other operations stay as they are. Test both sides.
- **B2-G14: "Pause planner work" is not drawn.** focus.change has no field for it; it is recorded for the step's review.
- **Accepted:**
  - B2-G15: the loose row's at most reads as text;
  - B2-G16: Arcs in Now offers 1 to 20, since now_max 0 is the default 3;
  - screen 2's kept differences.
- **B3-G7: focus.get groups exception warnings per paused arc and cuts within 8 KB, setting truncated.**
- **B3-G8: ConnectionRowMax stays 428.**

## R260. Arcs: ruling 9's upgrade happens at the first start, with its event (2026-11-05)

A migration that rewrites a workspace's config breaks the config's replay, which requires the stored config to match its last config.changed. A migration may write no event (arcs-plan.md:183). So:
- **The migration only marks.** It records each workspace that holds tickets of type `arc` and has no arc_type, in a small table, and changes nothing else.
- **The first start applies it, with its event.** Before it serves, the app changes each marked workspace's arc_type to the first free `arc-2`, `arc-3` … as the system. It writes the config.changed event that replay reads, then clears the mark. It is written once, at start, like slice 3's server.restarted, which B3's upgrade test already allows.
- **The upgrade test** expects one config.changed per marked workspace at the first start, then every check and audit verify passing. Its skip and checksOwingRuling9 go.
- **TestArcGoldenSizes' exact count of 47 warnings** follows B3-G7's grouping: B1 changes that one line when it groups the warnings.

## R261. Hotfix batch 13: the quick-action button follows the content, and the Ask box's text starts at the top (BAT-76, BAT-62) (2026-11-05)

Two layout fixes, web only. They are product-wide.
- **BAT-76: the quick-action button sits at the content's bottom right.** Where a page's content is narrower than the window, the button's right edge lines up with the content column's right edge, not the window's. It keeps the same gap from that edge as from the window's edge today. Where the content fills the window, as on the board or a phone, nothing moves. It stays fixed while the page scrolls, and stays lifted over a pinned bar (--quick-lift) and clear of a phone's home indicator. Pictures at 1280, 1920 and 3440 pixels wide, before and after, on Needs me, a ticket and the board.
- **BAT-62: the Ask dialog's question box starts its text at the top.** On a desktop, an editor whose toolbar holds the Image button alone keeps that button inside the box at the top right, out of the text's flow, as the summary editor's inline fields do. Its text starts on the first line and keeps clear of the button. The phone keeps its label-row slot. Editors with tabs or a fuller toolbar don't change.

## R262. Arcs: B1's questions on R260 and a person's web proposal (2026-11-05)

- **The mark table's one line.** B1 lists the mark table where the store's checks require it: store_test.go's unversioned list if its columns are integers only, else redact's exempt list. It is one line in a package that isn't B1's, committed by its path.
- **One writer of config.changed.** R260's upgrade doesn't copy config.change's write. B1 moves the write in config.change's Apply (the config.changed event and the workspace row's UPDATE) into one function in internal/workspace. config.change and the upgrade both call it, so the event's payload and the stored config can't drift apart. The upgrade runs as the system through a system-only operation. It never goes through config.change's rules, so arc_type_in_use doesn't stop it. It changes only a marked workspace's arc_type and clears the mark in the same transaction. The shared function is the only change in B3's package; B1 commits it by its path, and B3's tests in internal/workspace run green after.
- **A person's own focus proposal on the web.** A person who proposes a focus change on the web may read it and withdraw it while it is open. Deny stays with the people who may approve; withdrawing is the proposer's way to take it back. proposal.get, proposal.list (their own) and proposal.withdraw accept the person's web session for their own focus.change proposal only.
- **B1-G13's deviations are accepted.** The web path is open to anyone who may propose a focus change (propose, edit or admin). The generated API files are committed with the change. A person's focus proposal stands while they may still propose it.
- **A person's proposal of any other operation reads as proposer gone.** This is found, not fixed here. B1 records it in arcs-results.md as a gap for the review, with the operation and the line that decides it.

## R263. Hotfix batch 13, part 3: You asked's answer opens in place, and the ticket offers what Needs me offers (BAT-77) (2026-11-06)

The owner reported that More on You asked leads away to the ticket, and the ticket gives no way to accept, reply or reopen. They have to go back to Needs me and find the row again. They also asked what Reopen means. This is product-wide and web only.
- **More opens the answer in place.** On a You asked row, More shows the answer's whole text inside the row, read with entry.get as the quick view's More does, and Less closes it. Opening the ticket stays a separate link. A picture in the answer shows as it does on the ticket.
- **The ticket offers the same three.** The person who asked sees Accept, Reply and Reopen on the ticket, under the answer to their question, while You asked still counts it. They behave as on Needs me: the same calls, the same toast, and the same effect on You asked's count. Reply opens the composer on the question, on the same page. Nobody else sees them.
- **Reopen says what it does.** Reopen keeps its word, from the chosen design. On both pages it gets a title and an accessible description: "The answer doesn't settle it: your question opens again for impl-2", naming whoever answered.

## R264. Arcs: B1's upgrade deviations stand, and a person's own proposal stays readable (2026-11-06)

- **D1, the mark is narrower, and it stands.** Migration 11102 marks a workspace only if it holds tickets of type `arc`, its config's types name `arc`, and it has no arc_type. A database already at 11100 or 11101 that holds real arcs under the default name keeps them as they are.
- **D2, the three edits outside the brief, stand.** They are app.go's wiring of the config writer, httpapi's mount, and TestSystemSpecs' list. Each was forced by a test that guards the whole build.
- **D3 stands.** focus.validate keeps one problem per exception, so a refusal points at each one. Only the warnings that Carried writes are grouped.
- **A person's own focus proposal on the web (R262).** They read it in any state, and withdraw it only while it is open.

## R265. Hotfix batch 13: the button's right edge meets the cards' right edge (BAT-76) (2026-11-06)

R261's "the content column's right edge" is the edge a reader sees: the right edge of the page's cards and rows, not the padded frame around them. The button's right edge lines up with it exactly, with no gap. If that edge is less than 16 pixels from the window's edge, the button keeps the 16 pixels it has today. Where the content fills the window, as on the board or a phone, nothing moves.

## R266. Slice 3, review round 1's fold: the four items left for the coordinator (2026-11-06)

- **R3-07: a stale row is drawn from a served read.** stale_active_s keeps its 3,600-second minimum, and the e2e server keeps the real clock. The capture and one Playwright check draw a stale row by serving a recorded claim read through page.route, with the stale state it reports. They show the row's wording on the board, the ticket and Needs me. The server's stale computation stays covered by its Go tests. The record says the picture comes from a served read.
- **R3-08: the board's Workflow control is recorded as a departure from board-3.html.** It goes in docs/design/blend/3.md's departures, with the reason it is there. The page itself isn't redrawn.
- **R3-12: the merge brings it.** phase-2-build gets the soak's required_one_of when slice 3 merges. Nothing is carried over before then.
- **R3-04: no asynchronous dropper in slice 3.** The upper bound on its saving is recorded, and the batched drops were measured slower and not kept. A dropper with a TestMain in 32 packages is a follow-up card for the test suite's speed, after slice 3.

## R267. Hotfix batch 13's fold: the asker's Reply is a reply, not an answer (BAT-77) (2026-11-06)

Round 1 found that You asked's Reply opens the composer as an answer to the asker's own question, so posting it reads "Added the answer. The question is answered." Part 4 makes that path reachable. So:
- **Reply replies to the answer.** From You asked, or under the answer on the ticket, the asker's Reply opens the composer as a reply to the answer: a note whose target is the answer entry. It is never an answer to their own question. The question stays answered by whoever answered it. Posting the reply ends You asked's count, as R241 says, and the person or agent who answered is told as for any reply to their entry. The fold checks that an agent's `baton wait` wakes for it.
- A person may still answer their own question on purpose, through the composer's own type. Only the Reply path changes.
- **The ticket's actions go once the reply posts.** The ticket reads You asked again when the composer posts, so Accept, Reply and Reopen leave together with the count.
- **The review's nits are folded in.** The button refits through a ResizeObserver. QuickActions' shadowed `frame` is renamed. A Vitest checks that a viewer who didn't ask never reads You asked on the ticket.
- **The Approve page's foot at 390 is folded in too.** It was there before this batch: the button covers the grant's expiry field there. The page's foot keeps room under its last control, as other pages do.

## R268. Hotfix batch 13's fold: the asker's Reply is a note that names the answerer (BAT-77) (2026-11-06)

The server has no reply to a note or an answer: a note takes no target, and an answer can't target an answer. Batch 13 stays web only, so R267's Reply is built this way:
- **Reply opens a note with the answerer named.** From You asked, or under the answer on the ticket, Reply opens the composer as a Note, with "@<answerer> " already written and the cursor after it. Posting it is an ordinary note with a mention. The question stays answered by its answerer. The mention makes the answerer's `baton wait` wake, and the note ends You asked's count, as any entry the asker writes after the answer does. The fold proves both: the wait wakes, and the count ends.
- **A threaded reply to any entry is a follow-up card,** after slice 3 and arcs. It would be a note with a target, told to the target's author. So is the finding that an answerer who is neither assigned nor named hears of no reply today.
- **The Approve page's foot is not a fault.** The control round 1 counted sits inside a closed disclosure. The fold adds a test that a page tall enough to scroll keeps room under its last control, which the foot-room mutant then fails.

## R269. Hotfix batch 14: the quick-action button sits beside the content, never over it (BAT-76) (2026-11-06)

The owner found that, lined up with the cards (R265), the button covers the last row's controls on Needs me while the page scrolls. They asked to push it a little out. So:
- **Beside the cards where there's room.** When the space between the cards' right edge and the window's edge fits the button and 16 pixels on each side (88 pixels), the button's left edge sits 16 pixels right of the cards' right edge. It never covers the content.
- **At the window's edge where there isn't.** Where the gap is narrower, as on the board, a phone or a window just wider than the content, the button keeps 16 pixels from the window's edge, as before batch 13. The page's foot keeps room under its last control, as today.
- It stays fixed while the page scrolls, lifted over a pinned bar, and it refits when the window or the content's width changes. Pictures at 1280, 1920, 3440 and 5120 wide, before and after, on Needs me, a ticket and the board.

## R270. Hotfix batch 15: You asked's link shows the answer, and the ticket's actions show on every ticket (BAT-77) (2026-11-06)

On their own Baton, the owner found two faults with batch 13's BAT-77:
- **The row's link opens a reply, so they can't read the answer.** A You asked row links like an Answer row, through `?reply=`, so the ticket opens with the composer over it (lib/needs.ts rowHref, kind question). Now a You asked row's ticket link opens the ticket scrolled to the answer, with the answer marked as `#entry-<id>` marks an entry. It never opens a composer. Reply stays the only way to the composer. An Answer row, a question waiting on the viewer, keeps `?reply=`.
- **Accept, Reply and Reopen don't show on their real tickets.** They are meant to show under the answer whenever You asked counts it. Find the cause on real shapes of data before fixing it:
  - a question older than the stream's first page;
  - a question ticket that Ask made;
  - "All workspaces" chosen;
  - an answer by an agent through the CLI.
  Fix the cause, so the actions show wherever You asked counts the answer, and never for anyone else. If the cause needs needs.get's asked rows for the ticket whatever the stream holds, read them only for a person, and only for the ticket's own key.

## R271. Hotfix batch 15: the actions were there; an answer that waits on you must stand out (BAT-77) (2026-11-06)

The owner confirmed that the actions show on their tickets. The answer was hard to find because more replies came after it. R270's second bullet is closed: there is no fault to find. In its place:
- **An answer waiting on the asker must stand out** on the ticket however many entries follow it. How it looks is the owner's choice: a decision with a picture per option, all in the asker's view. The options:
  - **A,** the answer marked with an accent border, a tint and a "Waits on you" label;
  - **B,** a bar at the top of the ticket with the three actions and Show answer;
  - **C,** the question and its answer pinned at the top of Activity until the asker acts.
  Batch 15 draws the options as a design page and builds nothing for them until the owner chooses.
- **R270's first bullet stands:** You asked's link shows the answer and never opens a composer.

## R272. Hotfix batch 15: You asked's row carries the answer's id, within 640 bytes (BAT-77) (2026-11-06)

R270's link needs the answer's entry id on You asked's row (OwedAnswer.entry, 39 bytes, never cut). R250's 600-byte row would then cut the question to as little as 39 bytes. So the row's limit becomes 640 bytes. That keeps R250's 120 bytes of question and 160 of answer whole on an ordinary row. needs.get stays within its 16 KB, and in the worst case keeps 7 of You asked's 10 rows, not 8.

The lane also found that a collapsed answer is drawn as one line with no actions under it. So R271's options must each say what an answer waiting on its asker looks like when it would collapse. Option A draws it never collapsed while it waits.

## R273. Arcs B2-G26 and G27: an arcs level shows where the other powers show (2026-11-06)

Adding an agent at an arcs level, or approving an enrolment that asks for one, is refused with 422 confirmation_required. The server confirms every power the connection will hold, but the web neither shows nor confirms the level. No new design is needed, because the level joins the powers' existing place:
- **B2-G26, Add agent.** An arcs level is one more power in the list Add agent confirms (AddAgent.tsx:122), worded as the grid's chip: "arcs · Edit". It is confirmed in the same step as decide, propose and provision. Both ways of adding a connection get it: extending one and making a separate one.
- **B2-G27, the enrolment card.** A level the request asks for shows among the powers asked for, ticked, and it can be narrowed (R220) down to a lower level or none. Approving sends what is shown and confirms it.
Each fix comes with a test that is red against today's refusal.

## R274. Arcs: extending a connection at an arcs level needs the workspace's admin (2026-11-06)

171afea0 runs arcsAdmin on connection.add_workspace's operator branch. An operator who isn't the new workspace's admin can't give a connection's arcs level there. That stands. It matches connection.add and the plan (arcs-plan.md:100): only an admin gives the arcs permission. The API reference now says so. Its Powers line names the three arcs levels as powers that confirm lists. The connection.add, connection.update, connection.update_batch and connection.add_workspace rows each say who may give a level. The web shows that 403 in words where Add agent extends a connection, with the fix naming the workspace's admins.

## R275. Slice 3, review round 2's fold: the four items left for the coordinator (2026-11-06)

A chosen design is a layout spec, so each item follows its page wherever the data can be had:
- **R3R2-01's rest: the Progress section's work pointer per note, quiet_until and "All N".** Add the fields the panel needs to snapshot.get's claim block, within the claims block's measured budget (RA3-G1's floor margin), with the size tests proving it. "All N" opens the ticket's Activity filtered to that claim's progress notes. If the fields can't fit the budget, the work pointer and quiet_until stay and "All N" shows the count alone. Record that as a departure in 3.md, with the measurement.
- **R3R2-02: build ruling 19's holder as an item's owner (B1-G27).** api/item.go accepts `ticket:holder` beside handles. The item resolves it through wait's holder: for who owes the item, for owner=me, and in Needs me. The item_holder guard comes with TestHolderOwes, red without it.
- **R3R2-05: build the side panel's Claims row** from the snapshot's claim block, as ticket-3.html draws it: the count, and since when the live one runs.
- **R3R2-08: Check's forced row takes the warning tone** that needs-3.html draws. Break claim… stays the kit's danger button, the one destructive pattern R192 and R195 kept. That is recorded in 3.md's departures.

## R276. Arcs B2-G29: a refusal names a workspace's admins to an operator (2026-11-06)

An operator administers the whole server, so a refusal's who_can may name a workspace's admins to them, by handle, as it does for a member of the workspace. This is limited to who_can on a refusal: member.list still needs membership. The usual case is an operator who created a workspace for someone else, then extends an agent into it at an arcs level. They are told whom to ask. Both of Add agent's ways get the same words, extending a connection and making a separate one, since connection.add's arcsAdmin refuses alike.

## R277. Hotfix batch 16: an answer waiting on its asker gets the bar and the mark, A with B (BAT-77, BAT-D73) (2026-11-06)

The owner answered BAT-D73 with B and said "A + B looks good". They also liked C, but not its breaking of time order. So both of these are built, as asked-prominence.html draws them, for the asker alone, while You asked counts the answer:
- **B, the bar.** Under the ticket's header: "impl-2 answered your question", the question's first words and the answer's time, then Accept (the primary), Reply, Reopen and Show answer. Show answer scrolls to the answer, expands it and marks it, as You asked's link does. The bar goes with the count: after Accept or Reopen, or once a reply posts. Two waiting answers show two bars; three or more show the first two and "N more answers wait on you", which lists the rest.
- **A, the mark.** The answer itself gets the accent border on its left, the light tint, and "Waits on you" above its Accept, Reply and Reopen. It never collapses while it waits: an answer that would collapse is drawn whole and marked. Once the asker acts it is an ordinary entry again.
- **Nobody else sees either.** A viewer who didn't ask sees the ticket as before.

## R278. Arcs B2-G30: Add agent's separate way is offered to the workspace's admin only (2026-11-06)

member.add needs the workspace's admin, and it has no operator reach. So Add agent's separate way never reaches connection.add's level check for anyone who isn't the admin. An operator outside the workspace is refused at member.add with a misleading 404. R276's sentence on the separate way is replaced:
- **The separate way is offered only to an admin of the workspace.** Anyone else, an operator included, is told before Add that only an admin of that workspace adds a member there, with the admins named (R276's who_can). They are offered the extend way when the agent's connection allows it.
- member.add keeps its rule. No operator branch is added.
- A refused separate add for another reason (a host label in use, say) keeps the membership for a retry, as built. Cancelling then says the agent is now a member with no connection, and offers Remove.
B1-G29's operator token learning the admins stands.

## R279. Arcs review round 1: what is built now, what becomes a card, and what stands (2026-11-06)

Three reviewers ran: A on the server and authority, B on the screens against their pages, and C on the evidence and gaps. A chosen design is a layout spec, so where a read gives the data, the page draws it.

**Built now, server (B1's fold):**
- **A-F1(a).** config.change refuses arc_type_taken when the new config's types name the arc type and the old config's didn't. The fix names the first free arc-2, arc-3 and so on, to set as arc_type. A-F1(b) stands as R264's D1 left it.
- **A-F2.** Approving a plan and accepting an outcome need a web session for a person (RequireHuman in arcMove's person branch). Agents at arcs_approve keep their path.
- **A-F3.** P1 and P2 join identity's tests, with an arcs_grant_admin guard row on P2.
- **A-F4.** canApprove applies arcsAdmin's rule to a proposal that changes an arcs level.
- **A-F5.** member.update refuses an arcs level for a viewer.
- **B-B3 and C-S2.** needs.get's proposal rows carry `operation` and `reason`, and approval rows carry `owed_by`, so the web reads no meaning from words.
- **B-B2's server part,** only if entry.get leaves out the review's verdict.
- **C-S5.** The API reference gains rows for focus_invalid, children_open and arcs_permission_required, and the wip_limit_reached row its arc reasons.
- **C-N1.** The guard rows for focus_propose_only on TestPersonProposesFocusOnWeb.

**Built now, web (B2's fold):**
- **B-B1.** In Shaping and Plan review, the arc page's first panel is the summary's goal, status and next step, with author, time and revision, as arc-shaping.html draws it.
- **B-B2.** "What rev-1 said" with its verdict, on Plan review, and "Reviewed against the plan" on Checking, both from the newest review entry.
- **B-B3.** Needs me and the Arcs banner read the new fields, not words.
- **B-S2.** The Arcs banner's title comes from proposalHead, and its line is the reason.
- **B-S3.** "Who may change it" lists the agents at an arcs level as well as the people.
- **B-S4.** Every target on the arcs screens is 44 pixels on a phone, by stretched links where a row holds one.
- **B-S5.** Change focus draws arc titles plain and bold, as designed.
- **Built now from reads that exist:** G23 (the pause panel's since, version and by, from focus.get's history); G24 (from the arc's history); "Settled while shaping" (decision.list on the arc); and Size's ticket count.
- **B-S8.** The unnumbered gaps get numbers.
- **The nits:** B-N1 to N3, and screen 3's overlapping Change… hit area.

**Built now, tests and record (B3's fold):**
- **C-S1.** TestPauseHoldsWork files pa32 before pa31, so only the work-in-hand group puts PA-31 first. It is red under reviewer C's mutant.
- **C-S3, B3-G9 and G10.** The server's answer stands: an agent's focus.change without the scope gets scope_missing, and a person without the level gets arcs_permission_required. The demo asserts it. Record it as a departure from plan step 8's words.
- **C-N3.** Cut line 5 is taken: specs 150 to 159 run on desktop and phone, and WebKit is captured but not run. Record it.

**Cards, after arcs:**
- the arc page's Activity telling the arc's story (B-S6);
- editing the arc workflow on its tab (B-S7 and C-S4; Advanced JSON stands until then);
- the undrawn facts B2-G14, G17, G18, G21 and G25, with Against your brief and Checking's Met and re-run lines;
- Add agent naming the admins before Add, and its cancel loss;
- the API reference's 20 older codes;
- R262's proposer-gone gap;
- B1-G38, an arc filter for the feed;
- the phone bar with long workspace keys.

**Departures that stand:** G19's "Goes to", and G20's Approach until the design-documents step (BAT-19).

## R280. Slice 3, review round 3's fold: the forced row's tone, two undrawn lines, and All N (2026-11-06)

- **R3-R3-01: R275's tone for Check's forced row is amended.** needs-3.html draws that row as why-d, the danger tone (slice-3.css:578), and the build already matches it. R275 misread the page. The forced row keeps the danger tone, and Break claim… stays the kit's danger button.
- **R3-R3-05: needs-3.html's "rev-1 also holds this role" and "impl-1 asks" quote.** Build each where a read gives it: the role's other holders from member.list, and the claim's ask from its progress note or hand-off. Where no read gives it, record it as a 3.md departure with the read that is missing.
- **"All N" with the count alone stands** (R275's fallback, 3.md departure 3), because progress notes are events, not entries.

## R281. Arcs fold: G23's size at the limits, and a proposal says whether its viewer may approve it (2026-11-06)

- **G23's fields stand, with focus.get's cut.** paused_at, paused_version and paused_by add about 3 KB at the write limits (30 paused arcs). focus.get then fits its 8 KB by its cut, which drops the oldest history and sets truncated (B3-G7). Below the extreme, it is sent whole. TestArcGoldenSizes measures after the cut.
- **A proposal view carries `may_approve`, from the server's whole rule.** The web must not parse a connection.update's words to learn the scopes before the change. So proposal.get and proposal.list rows carry `may_approve`, a boolean for the caller, computed by the same rule the approval runs: canApprove, arcsAdmin and the rest. The web offers Approve only when it is true. It stays within the proposal rows' budgets.
- **whoCanApprove names nobody the approval would refuse.** Check it, and fix it if it names an operator for an arcs-level connection proposal they don't administer.

## R282. Arcs fold A-F5: demoting a person to viewer clears their arcs level (2026-11-06)

A viewer never holds an arcs level, and member.update refuses giving one to a viewer. But demoting someone to viewer isn't refused for the level they hold. The demotion clears it, sets arcs to none, and member.updated records both changes, so whoever demotes a person isn't stopped by a level they may not see. The web's member dialog sends {access, roles} as before.

## R283. Batch 17: an entry's words on one line, and the workspace a new ticket goes to (2026-11-06)

- **A line that shows an entry's words shows them as plain text** (BAT-91). These are Needs me's rows: a question's words, its newest entry's line and the answer's line, in every section and in You asked. The ticket's bar for a waiting answer does the same, as does every other place that draws an entry's words on one line.
  - A fenced block's fence lines go; its words stay.
  - Quote, heading and list marks at a line's start go.
  - Emphasis marks around words go. A word's own underscores and asterisks stay (`may_approve`).
  - A link says its words. A picture says "(picture)".
  - On its ticket, the entry still draws its Markdown whole.
- **The workspace a new ticket goes to is a field** (BAT-92).
  - The New ticket page names it in a Workspace select, among the workspaces where the person may file one. It starts at the workspace shown, or at the one used last. Changing it keeps the title and the words written; what the other workspace's config doesn't have starts again.
  - The Ask dialog shows its Workspace select whenever it isn't opened on a ticket, starting at the one used last. Opened on a ticket, it asks in that ticket's workspace.
  - With one such workspace, neither select shows.
  - R248's choose-first select stays for when no workspace is remembered.

## R284. Batch 17's lane questions (2026-11-07)

- **Ask's Workspace select follows R283:** it shows whenever the dialog isn't opened on a ticket, on a workspace's own pages too. It starts at the page's workspace, else the one used last. When it starts with one chosen, the dialog's first focus stays where it was (To); the select takes the first focus only when nothing is chosen (R248).
- **A new question ticket's title is the question's plain words** (`questionTitle`), never a fence's marks.
- **Accepted:**
  - Switching New ticket's workspace keeps the goal and the held pictures with the title and the description.
  - With one workspace to file in, New ticket goes straight to it.
  - A redaction's earlier versions stay word for word.
  - Two in-word asterisks on one line pair as emphasis, as CommonMark reads them; one alone stays.

## R285. Batch 18's lane questions (2026-11-07)

- **A question closed on the page leaves every composer at once** (BAT-93). That covers an answer posted from any composer or from the reply dialog, and Mark answered from the entry menu. A question still open is answered as before. An answer someone else posts arrives by the read and the live feed, as now.
- **A write past its time-out answers 503, retryable** (BAT-94), whether a rule's statement or the store raised the error. That holds under the guard timeout_busy. In time, an internal problem stays a 500.
- **The soak calls for the answer R251 gives.** When the person denying a proposal may not read it, the answer is not_found. When they may read it but not deny it, it is access_required. Where the soak's model knows the edge's roles it calls for the exact one; where it doesn't, it accepts either and says so in the code.

## R286. Batch 17's review round 1 (2026-11-07)

- **S1, applied as built:** New ticket and Ask never start in a workspace the person only reads.
- **S2 and N1: a cut row drops a dangling mark.** When the words were cut (the row's truncated, firstWords' cut, an excerpt's truncated), plainText drops an unclosed opener in the last run of text: `*` or `_` once to three times, `~~`, or one to three backticks, at a word's start. A cut picture or link mark is dropped the same way. Uncut words keep every mark they have ("Pass *args and **kwargs", "Wow![ really").
- **N2:** a New ticket page typed for a workspace the person only reads shows the select with nothing chosen, and says they only read that workspace.
- **N3:** a test pins that a workspace switch replaces the history entry.
- **N4:** in lines mode, a table row's cells join with spaces.
- **N5 is declined:** the page's subtitle names its workspace on every page, and New ticket keeps it.
- **Folded from before the batch:** + and q don't show to a person who only reads every workspace they're in.

## R287. Batch 18's continuation questions (2026-11-07)

- **A dropped question comes back when it is reopened.** A composer forgets a question it dropped once a read no longer lists it as open. So a question reopened on the same page is offered again, as it was before the batch.
- **Withdraw and Supersede count as closing a question on the page** (R285). They drop it from every composer at once, as Mark answered does. This answers… is accepted as built.
- **The soak's model reads required_one_of.** A move whose state needs one of several fields (done: merged_revision or result_ref, BAT-46) is predicted as the server rules it. Seed 7 then runs 500 rounds on both engines. This fixes the soak tool alone, in this batch, because the arcs merge's checks need it.

## R288. BAT-D74: a question's own words lead its line (2026-11-07)

The owner chose B: when a question opens with quoted text, its line leads with the asker's own words.
- **The rule, on the server and the web alike:**
  - A question's words on one line read its own lines first: every line outside a fenced block and outside a `>` quote, in order.
  - The quoted and fenced blocks follow, in order, when there's room.
  - A question with no words of its own reads its quoted words, as written.
  - On its ticket the question still draws its Markdown whole, in the order written.
- **Where it applies:**
  - Needs me's question rows, in Answer and in You asked. The server orders the words before it cuts them, so the asker's own words survive the 120-byte cut.
  - The ticket's bar for a waiting answer.
  - A new question ticket's title.
  - Every other line that shows a question's words: the composer's asked line, and Add wait's question options.
- **One rule, two codes.** A Go helper beside mdref and a web helper beside plainText share one testdata corpus, as mdref's corpora are shared.
- **The API reference says what a question row's `what` holds.**

## R289. Batch 18's review round 1 (2026-11-07)

- **S1: a write past its time-out whose answer carries an internal violation answers 503, retryable.** Its rules didn't finish, so whatever refusal sits beside the internal violation may be incomplete. A retry gets the whole answer. This holds under timeout_busy.
- **S2: a converted internal problem keeps its text.** When an internal problem past the time-out becomes busy, the server logs one line with the operation and the problem's detail. The soak's report keeps a bounded sample of them beside its early-busy errors.
- **N1: a composer forgets a dropped question only on a read newer than the drop,** by sequence. A reopened question is then offered again whatever order the POST and the read land in.
- **N2:** an answer's post tells the composers it closed the question as soon as the post settles, before the cited pictures are kept.
- **N3:** the soak's report labels a refusal for a field set (one of several), and the unit test has a set of two fields.
- **N4:** the record's subtest counts match the run.

## R290. Batch 17's review round 2 (2026-11-07)

- **Accepted as applied:**
  - the twelve corpus cases;
  - entry.list's ordered question;
  - FYI's reply and mention rows leading with a question's own words;
  - q and + on a ticket of a workspace the person only reads, which open Ask with a workspace to choose rather than on that ticket.
- **A question's excerpt is ordered before it is cut.** loadDetails reads a question's body up to 4,000 characters (other entries keep their 400). excerptOf orders the words, keeps 400, and marks the cut, so a block just under 400 characters can't leave the question cut mid-word with no mark.
- **A read past its limit answers 503, retryable** (BAT-94's class, at the read). Once a part has run out, the rollback's ErrTxDone is not an internal error. readErr treats an error after the read's deadline as busy, as classify does for writes.
- **Declined, as a known limit:** a fence opened on a list item's own line. The corpus pins it and the record names it.

## R291. Batch 18's fold check (2026-11-07)

- **The soak stop at round 403 was the soak's model, not the server.** A move takes the workspace row's lock before it reads its items, in both orders, on both engines. The fold check's soak fix stands as applied: an item.updated naming the ticket explains items_unsettled. It runs past twenty lines only because four cases moved word for word.
- **Accepted as a known limit (F1):** a question closed and reopened, read again, and only then dropped by the late answer's post stays hidden until the next read. The page reads again at every later event, and the error is the safe kind: a note, never an answer to a closed question. The record names it.

## R292. Slice 3's confirmation (2026-11-07)

Check-all passed end to end on a fresh worktree, and every probe, mutant and fidelity check held. Three items remain.
- **D1: the lease guards a ticket's work, not its name or its people.** On a claimed or active ticket, an agent's summary edits, template-field updates, moves and hand-offs need the live claim, as built. The title and the assignees stay open to any writer the workspace allows. Reassigning is how coordination moves work, and a coordinator never holds every claim. The design's sentence says "template-field updates", so it reads only one way.
- **F1: every Not moved code has words** on the web, the same words the server's digest uses (claimed, unmoved; items untouched). A card and Needs me's Check row never show a raw code. A test runs over every code the server can send.
- **G1: the plan's ready_groups and ready_unheld.** Each is declared as a guard with its cases where the code has the branch it names. Otherwise the results doc maps it to the test that pins the behaviour (S4 is TestResumeAfterSessionEnds) and says why there is no guard.
- **F2 is accepted as applied** (Team's grid on a phone, 00c818fe), and joins slice 3.

## R293. Slice 3's merge with phase-2-build (2026-11-07)

- **A review on a ticket you filed is FYI news to you,** as a reply is (R241). It never shows to the person who wrote the review.
- **Needs me's fit order keeps phase-2-build's steps** (FYI first, then the counted sections). Review fits after Check.
- **The bell refuses a marker for an entry first, then the no-workspace bell branch.** Both sides' rules hold.
- **The soak fills a field set by R287's random choice alone.** That changes the soak's odds of a short move, not the product.
- **The merge gets a review beside its check-all.** The reviewer reads the conflicts, the auto-merged API reference and the bell's new refusal path.

## R294. Slice 3's merge review (2026-11-07)

- **A review reaches the filer's FYI as the review, never as its last finding.** In the reply rows, a finding that targets a review by the same author, written in the same write, folds into that review's row. The row says the verdict and leads to the review.
- **A proposed move shows every refusal the server would give,** review_required included. checkProposedMove keeps it beside required_fields_missing, so a person isn't shown a move the server would refuse.
- **The API reference names every operation and code.** That means item.cues, me.signins and the view operations, and in section B every code the server can send that is still missing (the merge review counted 15).

## R295. Slice 3's merged check-all: a schema refusal stays whole (2026-11-07)

Check-all on the merge failed at one test, TestEverySchemaRefusalFits. ticket.transition's body now has both sides' fields (slice 3's confirm_review and phase-2-build's proposal). A body with every field wrong then gives eleven violations, and two are left out of the 1,536-byte refusal.
- **The limit stays at 1,536 bytes, and every schema refusal stays whole.** The violation texts the schema check writes get shorter for every operation: say each limit once, in the fewest words that still name the field and the rule. The worst body of every operation must then fit whole, with at least 10% to spare.
- **Check-all runs again, whole,** on the fold's head.

## R296. Arcs' merge with slice 3's final head (2026-11-07)

- **A deny follows R251 and R285.** Someone who may not read a proposal gets not_found. Someone who reads it but may not deny it gets access_required. The arcs tests that pinned another answer follow this.
- **The arc page keeps its design: no claim progress panel.** The arc page draws an arc's planner status and next step (R279) and has no progress panel. Whether an arc an agent holds should show slice 3's progress notes there is a design question for after arcs lands, with pictures. It is BAT-103.
- **Slice 3's world fixture is remade** at slice 3's confirmed head, as its own comment says, once that head's check-all passes.
- **whoCanApprove's connection filter (R281) stays.** No deny refusal reaches it now, but approve refusals still do.

## R297. BAT-D75 A: agents ask where people answer (BAT-102) (2026-11-07)

The owner chose A: fix it where agents write, and add nothing to Needs me. It is product-wide (R147). The warnings follow bare_attachment's form: a warning in the reply, under its field, with the exact fix to send.
- **ask_as_question.** An agent's note, hand-off or summary that asks a person something answers 2xx with this warning. "Asks" means a sentence ending in "?" that names a person (an @handle of a person in the workspace) or speaks to the reader ("you", "your") on a ticket a person filed or is assigned. Words in code spans, fences and quotes don't count. The fix gives the command that fits:
  - a question addressed to that person (entry.append type question, addressee);
  - a decision when the sentence offers choices ("A or B?", a numbered list of options);
  - a decision with a default option and a deadline when it says it will go ahead unless told otherwise;
  - an answer with its target when it replies to an open question by that person.
- **pictures_not_in_decision.** An agent's decision.raise or decision.amend gets this warning in two cases. One is when pictures the same actor attached to an about-ticket in the last 6 hours are cited nowhere in the decision. The other is when the question, context or options say "attached", "screenshot" or "see the ticket" with no picture cited. The warning lists each picture with the images entry or the cite line that shows it.
- **Agent rules.** A workspace's config gets `agent_rules`, Markdown of up to 2,000 characters that admins edit. session.start returns each acting workspace's rules, and the CLI prints them when a session starts. New workspaces start with two rules: ask with a question or decision, never in a note; put the pictures and detail in the decision.
- **Lint counts.** The Lint page lists, per agent, over the last 7 days, asks left in notes and decisions sent without their pictures. Each count links to its entries. The rows follow the page's design (lint.html).
- **Strictness.** `agent_checks: warn` (the default) or `refuse` in the config. With refuse, the two warnings become refusals with the same fix.
- **People are never checked,** only agents.

## R298. Batch 19's lane questions (2026-11-07)

- **Batch 19's migration is numbered after arcs':** 11200_agent_check, never 11008. Arcs' 11100 to 11102 land first and are pinned at their release. A number below them would then sit under the released line and fail the release guard.
- **session.start carries agent rules in a list of their own,** beside the session's 1 KB part, with an 8 KB budget: each acting workspace's rules, whole, in the order the roles name them. A workspace whose rules don't fit is listed with `cut: true`, and its fix names the read that gives them whole. The CLI prints the rules and any cut workspace's fix line.
- **Accepted:**
  - A decision fix's placeholders (KIND, OPTION-A, OPTION-B) stay where only the agent knows the words. The addressee and the ticket are always filled in.
  - A "you?" on a person's ticket warns, as R297 reads, even when it is rhetorical. A warning costs the agent a look, never a refusal, unless an admin chose refuse.
- **Pictures_not_in_decision applies to agents' decisions in every fixture, seed and spec.** Tests and seeds that count warnings exactly change to cite their pictures, or count the new warning, whichever their decision means.

## R299. Batch 19's second lane questions (2026-11-07)

- **The agent-check warnings are bounded, and sent after the fitted reply,** as bare_attachment is. pictures_not_in_decision lists at most 6 pictures, then "and N more" with the read that lists them all. ask_as_question gives at most 3 warnings per write, each fix at most 300 characters. A reply's warnings come to at most 1 KB in all. The refusals keep the 1,536-byte envelope.
- **Agent rules go to agents' sessions,** in workspace-key order. People read them on the Config page.

## R300. Arcs' merge: the schema refusal and the arc row's reads (2026-11-07)

- **A schema refusal names a format, not its pattern,** where the format has a name. With arcs' `place` beside slice 3's `confirm_review` and phase-2-build's `proposal`, ticket.transition's worst body gives twelve violations in 1,427 bytes, over R295's 1,382. A violation of a known format says what the field must be: "must be a ticket key, like PA-7", or an idempotency key, a handle, an attachment id, an entry id. This holds for every operation. A pattern with no name keeps "must match P". The 10% margin stays, and the test lists the formats it knows.
- **An arc row's reads run only for an arc row.** Arcs' hooks in Needs me's rows now sit above the row's early return, as React needs. Each one reads nothing for a row that isn't an arc's, so slice 3's You asked rows fetch no ticket.
- **Recorded, no change:** the deny's read check asks only whether the caller reads on the web. The floor refuses a session's deny first, and TestSessionDeniesOwnProposal pins that.

## R301. Batch 19's third lane questions (2026-11-07)

- **session.start's agent rules are built cut-first:** every workspace with rules is listed cut, then each gets its rules whole, in key order, while the list still fits 8,192 bytes. Accepted as built.
- **A fix runs to at most 400 characters where the schema's longest values need it.** At those values, the decision-with-default fix (ticket, addressee, default and deadline all named) can't fit R299's 300, and R298 keeps the ticket and the addressee in it. R299's 300 stays the aim at ordinary lengths. The 3-warning cap and the 1 KB in all still hold, and a test pins both at the schema's longest values.

## R302. A review by someone else is off by default (2026-11-07)

The owner: "Can we disable the rule by default that it needs someone else to review? Otherwise we're going to make our lives harder as I can't run so many agents."
- **The Basic workflow ships with review_by_other off** on every move. An admin turns it on per move in the workflow editor, under "A review by someone other than who did the work". New workspaces start without it.
- **A workspace that has it keeps it until its admin unticks it.** No migration changes a workspace's config. In BAT the owner unticks it on in-review to awaiting-approval.
- **When a move has it on,** everything slice 3 built for it stands: READY reviews, confirm_review for people, and review_required in proposals.
- It is built in hotfix batch 19.

## R303. A person can move past a required review on the web (2026-11-07)

The server lets a person in a web session move past review_required with confirm_review, on the record, but the web never sends it. On a move whose only refusal is review_required, the owner is stuck.
- **The move picker offers it.** When a move's refusal is review_required and the viewer is a person who may confirm (the refusal's who_can names them), the picker says why and offers "Move without that review". That sends the move again with confirm_review. The event records it, as the server does today.
- **Agents never get it.** The fix tells them to ask for a READY review.
- It is built in hotfix batch 19, with R302.

## R304. Arcs' merge: the move proposal's row, and R300's wording (2026-11-07)

- **A move proposal's row carries no separate reason.** Its `what` already says the move and its reason ("Move PA-7 from backlog to wont-fix: …"). Arcs' `reason` field stays on focus proposals' rows, where the web draws it, and is left off a move proposal's row. That way the row fits its 360 bytes again without cutting its words, and spec 140 reads them whole.
- **R300's wording is accepted as built.** The ticket key gives its example ("like PA-7"), and the other formats are bare names. A pattern that states a length no name gives (a batch key's 125) keeps "must match".
- **R300's arc-row reads are accepted as built.** Owed rows with a ticket read their arc line, as arcs did before the merge. You asked rows read nothing.

## R305. BAT-D76 A: a separate session's review can count (BAT-107) (2026-11-07)

The owner chose A: each move that requires a review by someone else chooses what counts, another actor or another session. It is product-wide (R147).
- **The guard takes two values.** `review_by_other: true` counts a READY review from an actor that held no claim on the ticket since its work began, as today. `review_by_other: "session"` counts one from any session that held no claim since then, even a session of the same agent. Basic ships with neither (R302).
- **The workflow editor offers both** under the move's checkbox "A review by someone other than who did the work": by another person or agent, or by another session, where an agent may review its own work in a separate pass. A config written with true reads as before.
- **The review shows who gave it.** A review on the ticket names its author and its session's host. The move's event records the review that let it pass.
- **An agent can run a second session beside its first,** on the same connection, without ending the first. The CLI starts it under its own name, and the review lanes use it to submit review.submit with their verdict and findings.
- **review_required's fix says which kind counts.**
- It is built after batch 19's current part, as its part B.

## R306. Questions that miss their answer, and the review rule's default (2026-11-07)

The owner reported that You asked sometimes offers no Accept or Reply: that a ticket "had responses to, but I didn't get the option to accept. It may have been sent to the wrong coordinator however." Three causes, all product-wide (R147):
- **Ask's To starts at the agent working the ticket.** On a ticket, To starts at the live claim holder. If there is none, it starts at the agent that last edited its summary, and if there is none, at its one assignee. The owner's ticket was assigned to one agent and worked by another, so the question went to the one that wasn't working it.
- **An agent's note that answers a person's open question warns** (`answer_as_note`, beside R297's checks, under agent_checks). It fires when the note comes after the question on the same ticket, by any agent. The fix is the entry.append line with type answer and the question as its target.
- **You asked offers Accept when a question has replies but no answer.** Its row shows the newest reply by anyone but the asker. Accept marks the question answered with that reply, and Reply and Reopen work as for an answered question. No new row kind and no new section.
- **The review rule's default** (R302, R305): off for new workspaces. When an admin ticks it on a move, "another session" is chosen first, and "another person or agent" is the stricter choice. Unticking turns it off.
- These are built with R305, as batch 19's part B.

## R307. Batch 19's fourth lane questions (2026-11-07)

- **A fix has no length limit of its own.** R299's 300 and R301's 400 are withdrawn. The warnings are bounded by R299's 3-warning cap and their 1 KB in all, and that is enough. The decision-with-default fix still shortens its idempotency key to the ticket number and a short suffix. The tests pin the cap and the 1 KB, not a per-fix number, and the docs say so.
- **A refusal counts everything it found.** Under refuse, the refusal is fitted after the decision to refuse. Its headline counts every check that failed, and its violations never carry warning wording.
- **TestBareAttachmentIDs gets a fixed attachment id** in its example address, so the secret-entropy lint can't trip it at random.

## R308. Batch 20's second lane: Needs me's width waits on the quick-action button (2026-11-07)

- **BAT-97 waits.** At 1280, a 1240 frame leaves 52 pixels beside the cards, under R269's 88. The quick-action button then falls back to the window's edge and covers the cards' right edge, where Needs me's row actions are. The 1000 frame is what kept the button clear of them. Needs me keeps width 1000, and spec 130's 1280 test stays, until the owner chooses where the button goes when there's no room beside the content. The same choice fixes the Arcs pages and arc pages, whose 1240 frames have the same overlap now.
- **The button's place is the owner's choice.** It is raised as a decision with pictures at 1280 and 390, since R261 and R269 placed it at the owner's request. BAT-106's board fix (the board opens at its top on a phone) ships in batch 20 without it.
- **Inbound events belong to slice 5,** beside webhooks. Design 10.1 describes them and design 17's slice 5 row names them.

## R309. BAT-D77 B: an arc page shows its holder as a ticket page does (BAT-103) (2026-11-07)

The owner chose B. It is product-wide (R147).
- **An arc an agent holds shows the ticket page's claim line** under its facts: who holds it and where, the lease ring and time left, when it was claimed and when progress was last written, with Take over… and Break claim… for those who may. These are the ticket page's own pieces, unchanged, with the same rules for who sees the actions.
- **Its Progress panel sits above the Brief:** the newest three progress notes and "All N", as on a ticket, with the work line where a note carries one.
- **On a phone both come before the Brief,** on the first screen.
- **The side's Planner panel stays** as built ("Holding it").
- An arc nobody holds shows neither, as a ticket doesn't.
- It is built in batch 21, after batch 20, which changes the Progress panel's work line (BAT-104).

## R310. Batch 19's review of part A: the asks agents actually write (2026-11-08)

The review probed the ask detector with an agent's usual words. It missed eleven of eleven common asks, because R297 listed only some forms. The owner's complaint was agents waiting on asks that never became questions, so the detector covers the forms agents use:
- **On a person's ticket** (where "you" already counts), these also warn as asks: "Should I…?", "Shall I…?", "Is it OK to…?", "Do you want me to…?", "Want me to…?", "Let me know…", "please confirm", "if nobody objects", "unless you'd rather", and a question tagged to a person at its end ("…, is that right, @alice?").
- Each is in the corpus with a near miss that must not warn: a rhetorical question the report answers itself, a quotation, code.
- "Unless … says otherwise" warns only when a person or "you" is who would say so. A config, a server or a benchmark saying otherwise is a report, not an ask.
- A sentence that opens with an agent's @handle is addressed to that agent, even when it names a person later.
- **A fix's shell quoting must hold.** An apostrophe in a fix's sentence is encoded in its JSON ('), so the command survives single quotes in sh and PowerShell.
- **A fix's idempotency key** adds six hex characters of the asking sentence's hash, so a second, different ask on the same ticket within the key's 7 days isn't refused as a reused key. R307's shortened form stays otherwise.
- **agent_check.counts keeps every agent's counts** within its 8 KB, and trims places first, newest kept.
- **The Agent rules panel uses the one Markdown editor** (R52), as every config text field does.

## R311. Batch 19's fold check: three more asks, a fix's words whole, and the session lock's test (2026-11-08)

- **Three more asks warn on a person's ticket:** "Is that OK?" (and "Is this OK?", "Is that all right?"), "Can I…?" and "Could I…?", and "…if there are no objections". Each comes with a near miss in the corpus.
- **A question that answers itself:** the next sentence may also open with Only, None, Not, Just, All, Both, Neither or Either, as well as Yes or No. So "Do you need to restart your agents after this? Only the ones pinned to the old tag…" is a report.
- **A fix sends the asking sentence as written.** The quotes and code are blanked only for detection. The question's body is cut from the raw text, so `Should I rename "totals" to "sum"?` arrives whole.
- **F6's row lock gets its test,** from the fold check's probe: another connection's start isn't blocked, and the row is free after the start commits.
- **Left as known limits, recorded:**
  - reported speech ("Bob said he'd merge if nobody objects");
  - an unquoted UI label quoted in prose ("now shows Please confirm your email");
  - inch marks pairing across sentences.
  Each is a warning at worst, and the agent's fix makes it a question.

## R312. Batch 22: the claimed-but-unmoved Check row, and the Playwright worlds after R302 (2026-11-08)

- **A claimed-but-unmoved Check row falls due when the board shows its badge** (BAT-112). The row and the board's "Not moved · claimed, unmoved" badge on the same ticket read the same timing, so the row appears while the claim is live. An agent session and its claim last 24 h, so a row due 24 h after the ticket's newest change could never appear. If the badge's timing is also 24 h or longer, the lane stops and reports before building it.
- **Browser tests that expect a Review row tick the rule first.** Since R302 a Basic workspace has no review edge with review_by_other, so Needs me shows no Review rows. A Playwright world that expects one ticks review_by_other on in-review to awaiting-approval through config.change, as an admin would, before it makes its tickets. This mirrors the Go tests' World.ReviewByOther. The product is unchanged.
- **The rest of batch 22 as filed:** a review's @handles notify (BAT-99); a refusal with several schema problems reads in plain words, and who_can on a proposal's required review is tested (BAT-101); Needs me finds Review rows through each ticket's own workflow (BAT-113); the API reference names only what the server has (BAT-114, R114); the board head measures the label it shows.

## R313. Batch 22's first lane: the Check row's due time, a review's mentions, and /metrics (2026-11-08)

- **R312's first point is replaced.** The board's "Not moved · claimed, unmoved" badge shows from the moment an agent holds a claim outside an active state, with no timing of its own, so the Check row can't share one. A claimed-but-unmoved Check row falls due at half the workspace's idle_limit_s after the badge's mark (the newer of the claim's taking and the ticket's entry into its state): 1 hour with the default idle limit. That is before even a silent holder's renewals stop, so the row shows while the claim is live. The other behind reasons keep BehindCheckAfter.
- **A review's @handles reach FYI and the addressed-to-me feed,** as a note's do. The bell reads its own six events and holds no mentions, a note's included. BAT-99's summary said "bell", which was wrong; the bell is unchanged.
- **/metrics stays planned in design.md section 17,** in slice 5's list of what it also builds, beside subscriptions, secrets and exports. The reference no longer names it.
- **proposal.create declares review_required.** The server already answered it as a 409, but counted it as an undeclared code, and a test build failed it. This came out of BAT-101's who_can test.

## R314. Batch 22's review: the held row's words, a review's unknown handle, and two tests that failed under load (2026-11-08)

- **A held ticket's Check row names the reason that fell due first:** its change, actor and span. The row's words then match what timed it. An hour after the claim it says the ticket is held and unmoved, not "Not moved for a day: working". Accepted as the reviewer applied it.
- **review.submit warns on an unknown @handle,** as entry.append does: an unknown_mention warning in a new `warnings` field on its answer, the same shape as entry.append's. It is an additive field, so check-api-drift's regenerated files carry it, and a client that ignores it is unaffected.
- **The browser tests' route handlers end quietly when their answer is gone** (BAT-115). A handler that fetches and rewrites a server answer, and finds it disposed or the page closed, lets the route go instead of failing the test. Needs me refreshes itself, so a request can still be in flight when a test moves on.
- **A parse-time test measures the parser, not the machine's load.** markdown.test.ts's pathological-input cases keep their 100 ms budget, but take the best of five runs. One slow run under a load of 66 is no evidence of quadratic parsing, and five slow runs still are.

## R315. The parse-time test compares the parser with itself (2026-11-08)

- **R314's last point is replaced.** markdown.test.ts's pathological-input cases already take the best of three runs, and the best was still 104 ms at a load of 58. More runs can't help when the whole host is slow.
- **Each case now compares two sizes of its own input.** It times the full 16 KB body and a quarter-size body built from the same unit, each the best of three runs. A linear parser takes about 4 times as long on the full body, and a quadratic one about 16 times, so the case fails above 8 times. Load slows both sizes alike. An absolute cap of 1 s on the full body stays as a backstop.
- **Mutant:** a parse made quadratic on open brackets fails the ratio.

## R316. Design documents: the plan against the code as built (2026-11-08)

The refresh (docs/phase-2/design-docs-refresh.md) checked the plan's premises against the installed code. Its rulings A to I are accepted at their recommendations:
- **A. Documents stay off the board, ready lists and claims** through an off-board reading of the config, and claims and ready lists refuse the design type. Arcs' handling covers only the arc type, so documents need their own.
- **B. A document's workflow is one state with no moves:** ForType gives the design type that workflow. Every reader of workflows, Needs me's Review rows among them, then treats a document correctly without a special case.
- **C. An agent's approval is admitted by a per-operation table** in internal/proposal: doc.save and focus.change, each with its floor. This replaces focus.change's hard-coded case without changing its behaviour.
- **D. The proposer is the agent,** so no session of the agent that proposed may approve it, a named second session included. That is the owner's BAT-D52: an agent never approves its own edit. `own_proposal` is new, a 403.
- **E. Agent checks reach a document's comments, proposal reasons and save notes:** ask_as_question, and the agent_check counts.
- **F. @handles in a document's comments notify through FYI,** as a note's do. They are the cut line if the step runs long.
- **G. The docs notice has a source of its own,** so a document's agent hears on its next call that the document needs updating (BAT-D50), without holding a claim.
- **H. Numbers:** migrations 11300 to 11304, the last following arcs' Go upgrade; Playwright specs 180 to 189, each keeping the plan's name.
- **I. A decision names a section by its absolute URL on this server,** with no schema change.
- **The proposal rules treat doc.save as a write:** withdraw, "proposer gone", and Needs me's Approve rows include doc.save proposals.
- **Every new operation gets its row in the API reference's section A2,** which the drift check holds.
- **focus.change keeps no own-proposal refusal.** An agent at Edit and approve already changes the focus directly: its scope covers focus.change's (core/stages.go:661), so approving its own proposal gives it nothing more. A document is different, because an agent's edits to one always go through a proposal (BAT-D52).

## R317. BAT-D78: the + keeps floating over the content (2026-11-08)

The owner: "Keep it floating on top of the content for now, the user can scroll to see what's under if it truly blocks. The reserved column reduces the view of important content on the phone too much and on the PC we're already moving it to the right of the content anyway, aren't we?"
- **The + stays as R269 places it:** beside the content where the window has room to its right, and otherwise at the window's edge, over the content. There's no reserved column and no app-bar button.
- **Scrolling uncovers what it covers.** Every page leaves room under its last row for the button (Layout's main, 88 px), so scrolling to the end brings the last row clear of it. This is already built and stays.
- **BAT-97 goes ahead:** Needs me takes its design pages' width, 1,240, which R308 held for this choice. At 1280 the + then sits over the content's right edge, as on the Arcs pages; from about 1,352 it floats beside.
- **BAT-106 is done as installed:** every page opens at its top. Its + part closes under this answer.

## R318. BAT-116's fold: the session bound is tested in the gate, and every lost start says so (2026-11-08)

- **The gate tests the bound.** check-all's 1,000-round soak at its default cancel rate (25%) never puts a ninth live session on a connection, so a broken bound passes it. tools/soak's own Go tests gain a short run at a 75% cancel rate on both engines, which go test -race ./... runs in the gate. In it, the bound refuses at least one start, the per-round check stays silent, and the run passes. The bound raised past 8 must fail it.
- **A start lost in transport says what a lost answer says.** When session start fails before any answer arrives (internal/cli/session.go, "starting a session at …"), the CLI adds the same words: a session may have started, when it ends, and session.revoke to end it sooner.

## R319. Design documents: the revised plan's three open points (2026-11-08)

The plan is revised under R316 (docs/phase-2/design-docs-plan.md, with its appendix). Its section 12's three points are ruled at their defaults:
- **A claim on a document is refused with a new 409 `doc_not_claimable`,** which says a document takes no claim and how its agent works on it. transition_not_allowed would mislead, because a claim makes no move.
- **The approval table holds only what doc.save and focus.change share:** who may approve, own_proposal, withdraw, proposer gone and Approve rows. focus.change's own rules for a person's own focus change (R262) stay named cases.
- **Agent checks don't read a document's text.** A design asks questions by nature, so refuse would block one. They read its comments, proposal reasons and save notes (R316 E).
- **The build starts with B1a, the contract, alone,** and then runs the plan's waves, at most three lanes at once, each reviewed before the next wave merges.

## R320. Design documents' contract (B1a): paths, preferences, the stub files, redaction and two more refusals (2026-11-08)

- **A document's path takes its key only.** A title in a path segment breaks the name patterns and the absolute-path lint. doc.list finds a document by its title, and the CLI may turn a title into a key before it calls. Section A2 says key only.
- **doc.prefs is bookkeeping:** POST /v1/doc-prefs, with the workspace in its body and no event. It is one person's view of comments (beside or under, BAT-D47's remembered toggle), not the workspace's record, so it writes no event, as the registry allows only for bookkeeping. Section A2 says so.
- **One list of stub files: section 10's.** internal/doc's doc.go and handlers.go, then core.go, proposed.go, comments.go, stale.go, transfer.go and upgrade.go. Appendix A5's ask.go, refs.go and approve.go fold into stale.go (asks and references) and proposed.go (approval). A5 is corrected to match.
- **Redaction's column list:** the lane that lands migrations 11300 to 11304 classifies their text columns in internal/redact/register.go, as redaction's own test requires of every new column. B1c1 still owns how comments and their mentions are redacted.
- **Two refusals beyond A2 are accepted:** doc.save declares request_closed, and doc.propose declares human_only. A2 lists both.
- **Two files beyond B1a's list are accepted:** internal/httpapi/huma.go's typed mounts, which gen-api needs, and check-api-drift.sh's reading of names with more than one dot.
- **TestImportGraph's failure came from hotfix-batch-22** (the CLI importing auth for BAT-116's words). It is fixed on that branch, and B1a takes the fix through a merge.

## R321. Design documents' contract (B1a): three owners (2026-11-08)

- **B3a validates design_type,** with design_type_taken and design_type_in_use, as part of the config pair in internal/workspace it already owns. Until then nothing reads it.
- **document_version is insert-only,** as template_version is: triggers in the style of 08104 refuse an update or a delete. B1a adds them to 11300, which is unreleased, so the migration still changes freely. Test it on both engines.
- **Redaction's targets for documents are B1c1's.** Until then redaction.apply refuses a document's objects, which fails closed. B1a's column classes stay.
- **B1a's edits outside its list are accepted:** internal/store/store_test.go's unversioned list, internal/redact/locate.go's tables, and the id, version and who/when columns their tests require.

## R322. Design documents: B1a's review, and how wave 2 starts (2026-11-08)

- **B1a3 owns apitest's DesignTicket** (internal/apitest/design.go and design_test.go). Its doc_type_create refuses the ticket.create the helper uses today. In a world built through the real operations, the helper makes a design ticket with doc.create once that is built. Otherwise it inserts the ticket's rows directly, as apitest's other helpers do. The helper never sends ticket.create for the design type.
- **document_version's triggers let redaction through,** as 08104 lets template_version's: an update that only replaces a text with redaction's marker passes, and every other update or delete is refused. A fold of B1a adds it to 11300, with a test on both engines, before B1c1 starts. The same fold adds:
  - the indexes on document by workspace and by agent, and on document_ask by agent;
  - TestDesignDocumentsMigrations' membership check on a world with members;
  - 11304's handling of a workspace whose config dropped the type but kept its tickets, marked or recorded as left, with a test;
  - the record's one-word fix.
- **B1b's Diff and Names** say when they found nothing because the text failed to parse, as Split does, rather than answering an empty success. B1b decides the shape.
- **B1a2 names doc.save in api.ProposableOperations** and decodes a stored doc.save, so proposal.create doesn't answer 500.
- **Wave 2's packages build in worktrees of their own,** each from design-docs-build at 7c498cae, and merge in the plan's order: B1a2, B1a3, B1b. The B1a fold runs when a wave 2 lane finishes, so three lanes build at a time.

## R323. Design documents, B1a3: a person's claim, a type change, and the remap checks (2026-11-08)

- **Nobody claims a document,** person or agent. B1a3 may change internal/claim/arcs.go so checkArcs asks the claim hook for a person's claim too. Then claim.take and claim.takeover answer doc_not_claimable to everyone, each with a test.
- **ticket.update refuses changing a type to or from the design type,** with the same refusal and fix as ticket.create's (doc_type_create). That is B1a3's, in internal/ticket, with a test.
- **B3a takes the remap checks:** workspace/remapcheck.go's ticket_state_known reads each ticket's workflow with ForType, so a document in its one state passes. InStates and the config remaps (ticket/remap.go, workspace/config.go) leave the design type out where they match ticket states by name. Each comes with a test of a document beside a ticket workflow that has a state of the same name.
- **DesignTicket always inserts directly,** accepted. doc.create's stub is bound, so apitest's Built can't tell it from the handler. The helper skips the ticket check group for the rows it inserts.
- **TestDocTypeNotCreatable's no-types case** writes the stored config directly, since config.change refuses a config with no types. Only a stored older config reaches that case.

## R324. Design documents, B1b: a document's ticket is rebuilt from its events (2026-11-08)

- **Every row doc.create writes outside internal/doc's own tables comes from an event,** as the same row written by the ticket operations does. A document's ticket rebuilds from a ticket.created, its summary as ticket.created carries one, and each `about` link from the event the link operations record. So doc.create records ticket.created (type design) before doc.created and doc.saved, plus the link events, unless ticket.created's payload already carries its links. Its spec in register.go, section A2 and the reference say so. World.Check passes on every document test, with no test leaving it out. B1b's fold may edit register.go's doc.create row for this.
- **doc.list's q matches a document's title and its text,** never the keys of its stored sections JSON.
- **A document's state and its keys' kinds are read at save time,** accepted. A later change to the workflow or the types shows on the next save. The record says so.
- **B1b's fold also** reruns the restore mutant and records the red runs of TestDocSizes, TestSplitRefuses and TestDiffAndNames. A test written beside its code shows its red through a mutant.

## R325. Design documents, B1a2: doc.save proposals come from doc.propose alone (2026-11-08)

- **R322's point on api.ProposableOperations is withdrawn.** A proposed edit to a document is made with doc.propose, never with proposal.create. So proposal.create's operation enum keeps doc.save out and answers 400 to it, as today, and api.ProposableOperations doesn't name it. The 500 that point aimed at was proposal.get decoding a stored doc.save, and B1a2 fixed it there.
- **B1a2's sweeps name doc.save:** focus_test.go and agentapprove_internal_test.go each gain one line, with their focus.change assertions unchanged. That's accepted, since doc.save has been proposable in the registry since B1a.
- **Once B1b's Load reads the document,** B1a2's test helper docProposal makes a real document with doc.create, and its doc.save proposals come through doc.propose (B1b2's), not a rewritten focus.change row. Whoever merges B1b after B1a2 fixes the helper if B1b's Load breaks it. B1b2 then moves it to doc.propose.

## R326. Design documents, B1b's review: budgets, renames and trimmed names (2026-11-08)

- **A section's text is never cut.** A3's 24 KB section budget is spent on what comes with the text: comments, names and the outline around it. The text itself is always whole, up to what a save accepts. JSON escaping can carry a reply past 24 KB, and that is accepted.
- **doc.history's diff has a budget of 32 KB.** A from/to diff larger than that is cut at a section boundary, says `truncated: true` with the sections left out counted, and its fix points to reading the diff a section at a time. A3 lists it.
- **A section is renamed only when its body is mostly kept.** When a heading changes at the same place, the section keeps its id only if at least half of its body's words are kept. Otherwise it is a removed section and an added one, and the old one's comments and names stay with the versions that had it. Test both ways, including a delete and an add at the same level between two kept sections.
- **Trimmed names say so:** doc.read's section gives `names_more`, the count it left out, as comments give their total. gen-api and the reference row follow.
- **B1c1 and B1c2 re-measure doc.list's page and the outline** once they add comment counts and needs-updating flags, and keep both within A3 (16 KB and 4 KB). doc.list measures a row with its arcs.
- These four go to a fold of B1b before it merges.

## R327. Design documents, B1a3's review: readers that match states by name, and parent links (2026-11-08)

- **B3a makes every reader that matches ticket states by name leave documents out,** beside R323's remap checks. That means Needs me's Review rows (reviewneeds.go: no type filter, and every row but an arc's judged by the ticket workflow), the claim flags (claimflags.go), the behind flags (ticket/behind.go, item/behind.go), focus's state matches (handlers.go, claimcheck.go), and a move's column WIP count (transition.go). Each comes with a test of a document beside a ticket workflow that has a state of the same name. The digest and the feed match no state by name, and the board counts its cards, so they need nothing.
- **A document is never a parent or a child:** link.add refuses a parent link whose either end is a design ticket. A document relates to an arc through `about` (a relates-to link), which is how the arc page's Design row finds it. Otherwise children_open would hold an arc open for its design document. That is B3a's too, with a test.
- **ticket.update sending a document its own type** is refused with doc_type_create's fix, like any other type change on a document. B3a's.
- **The review's finding on 11304** is settled by the B1a fold: 11304 marks every workspace with design tickets and no design_type, whatever its types say.

## R328. Batch 24: one warning for options' uneven pictures (2026-11-08)

- **BAT-120's option_pictures_uneven is not added.** pictures_missing already flags options with pictures beside options without (internal/decision/pictures.go), for people and agents, so a second code would warn twice. Instead, pictures_missing's fix says what BAT-120 asked for: every option shows the same views, and an option that changes nothing shows a picture of how things stand today. An agent gets its fix whole, after the fitted reply, as question_cut and context_missing are sent.
- **context_missing stays outside the agent-check counts.** Under agent_checks: refuse, that path turns every code it counts into a 422, and context_missing is a warning only. The Lint page's Agent checks don't count it.
- **11201 also closes PostgreSQL's gap** (a NULL caption or alt passed decision_answer's check) and SQLite's event-payload gap, both found by its red run.

## R329. Design documents, B1c1: a comment's warnings, replies to a resolved thread, and guard names (2026-11-08)

- **doc.comment's answer carries `warnings`,** in entry.append's shape. A kept ask_as_question and an unknown_mention then reach the agent that wrote the comment. B1c1 may add the field to DocCommentOut and its spec, with gen-api and the reference row. Its register.go line adding ask_as_question to doc.comment's errors is accepted.
- **A reply to a resolved thread reopens it,** recording doc.comment_reopened beside doc.commented, so a person sees the new reply as open. Test it.
- **doc.agent.set naming the agent the document already has records nothing:** 200 with the same answer and no event.
- **Guard names don't collide.** B1c1's check on comments is `doc_comment_agent_check`. B1b2's on reasons and notes stays `doc_agent_check`.
- **A comment's mention in FYI opens the document's section, not a ticket's entry.** B2a's link for a doc_comment row goes to the document page at that comment. Until then, the row's `read` names doc.read.
- **doc.prefs answers 400 for a workspace the caller isn't in,** accepted: its path names no workspace, so not_found isn't declared.

## R330. Design documents, B1b2: Edit before approving, one version writer, and what an approval records (2026-11-08)

- **Edit before approving is built as the plan's ruling 10 says.** A person's doc.save naming a proposal with `edited: true` passes the hook's body check, the one exception to proposal_mismatch. An agent's approval is always exact. The same command closes the proposal as approved with edits (proposal.approved with `edited: true`). The version's author is the proposer, and it records the person who edited and approved it. B1b2's fold may change internal/proposal/hook.go's hash comparison for this case only, and DocSaveIn's hashing, with tests: a person's edited approval passes and closes as edited, and an agent's `edited: true` is refused.
- **One version writer.** store.go's newVersion takes the author, the approver, the approving session and the proposal, and saveApproved goes. Its replay of doc.saved still passes World.Check.
- **What an approval records:** an agent's approval records its session (R305's host). A person's approval records the person and no session id, since the design pages show a session only for an agent's.
- **Writes tell the agent their warnings.** doc.save's and doc.propose's answers carry `warnings` in entry.append's shape, as doc.comment's do (R329). doc.propose's spec declares ask_as_question, so `agent_checks: refuse` answers 422, with a test.
- **closeAsks becomes a hook** that doc.propose calls when it is set, as StaleSections is. B1c2 sets it.
- **No doc_agent_approve guard.** The floor is the hook's, so TestAgentApprovesDocEdit sits under approval_table and proposal_floor, and A6 says so.

## R331. Design documents, B3a: no path makes a document a parent or a child (2026-11-08)

- **R327's parent rule holds for every path that sets a parent.** link.add, ticket.create's `parent`, and any update that sets one refuse a parent link whose either end is a design ticket, with one refusal and one fix. Each path gets a test.
- **ticket.update sending a document any type is refused,** its own type included. The check is keyed on the type sent, not only on a type change. diffUpdate drops an unchanged type before updateRules sees it, so the check runs ahead of that.
- **Needs me's Review query leaves documents out,** so its row loop needs no ForType branch. The record says so.
- **A guard case is paired only with a test that fails when the guard is off.** TestDocsLeftOutOfStateRemaps runs ticket_state_known by name, so it is not that guard's case.

## R332. Batch 24's review: R328's reading, and two follow-ups (2026-11-08)

- **R328 means the new words for everyone:** a person's pictures_missing carries the new fix text, fitted with the rest of the reply as before. An agent's is sent whole, after the fitted reply.
- **Two follow-ups, for a later batch:**
  - ❓ followed by the emoji variation selector (U+FE0F) ends a question, so question_cut doesn't warn on it.
  - A test where an agent's pictures_missing would not fit the reply budget, so that sending it whole is pinned.

## R333. Design documents, B1c1: the outline always fits, and what later packages inherit (2026-11-08)

- **The outline always fits its 4 KB.** After headings are cut to their floor, it drops per-section extras in this order: decision names, then other names, then comment counts, then needs-updating flags. If it still doesn't fit, it ends at a section and says how many sections it left out (`sections_more`), with a fix pointing to doc.read by section. B1c2, which adds the needs-updating flags, builds this rule and its test at the worst case: 64 sections, each with names, two-digit counts and a flag.
- **Every writer of document_version stores body_hash as the sha256 of its text,** as saveVersion does, since readers now trust it to tell a redacted version. B1d's doc.import is the next writer, and its test reads an imported version back whole.
- **A redaction plan's occurrences on a document's objects name the document's ticket.** B1c1's reviewer applies it.
- **The plan's B1c1 row and A6 name the comment guard doc_comment_agent_check** (R329). B1c1's reviewer corrects them.
- **B1c1 and B1c2 both change doc.list's page loop.** Whoever merges second keeps B1c1's measure-with-arcs and adds its own row parts inside the same budget.

## R334. Design documents, B1b2's fold: what it leaves to others (2026-11-08)

- **core.ProposalRef carries Edited,** accepted. Approved receives only the ProposalRef, and the alternatives were a migration or reading the event's payload back.
- **B1c2 sets `doc.CloseAsks = closeAsks`** (the exported hook in proposed.go) when it builds stale.go. Filling in the stub alone would leave doc.propose closing nothing.
- **`edited: true` without `proposal` is refused** with 400 validation_failed, which says edited goes with a proposal. B1b2's reviewer applies it with a test.
- **DocAck's `warnings`** also shows on doc.create's and doc.restore's answers, always empty, accepted.
- **The note's docs are corrected:** DocSaveBody.note and A2 no longer say doc.save checks an agent's note, since an agent's approval must match the stored body, which has none. The agent check reads doc.propose's reason. B1b2's reviewer applies it, with gen-api.

## R335. Design documents, B1c1's review: names, the remembered layout, and a damaged version (2026-11-08)

- **Redaction rebuilds a document's names.** document_ref is derived, but a redaction changes a version's text without a save, so the redaction rebuilds the names of every version it changes, with the text as redacted. TestRedactDocument's text holds a code span, and after the redaction no table holds the redacted word. Until this lands, design documents don't go to main.
- **doc.read's head carries the reader's comment layout:** `comments: "beside" | "under"`, from membership.doc_comments (BAT-D47's remembered choice), absent when it was never set. That's so B2a can draw it. gen-api and the reference row follow.
- **A version is read as redacted only when its text is redaction's marker.** Redaction takes whole fields. Any other body_hash mismatch is a damaged version: doc.read answers 500 internal, naming the version, and the checks (B3a's doc_versions_chain) report it.
- **A proposal's stored body is pinned by a test:** once B1b2 is merged, TestRedactDocument also proposes the text with doc.propose and checks the redaction reaches it. Whoever merges B1c1 after B1b2 adds it.

## R336. Design documents, B1c2: when Baton asks, and what counts as changed (2026-11-08)

- **B1c2's four choices stand:**
  - a proposal closes the asks that share a section with it and name the proposing agent;
  - flags count changed names only;
  - a person's ask reaches only the asked agent;
  - the docs line names workspaces, then "in N workspaces" past 80 bytes.
- **Baton stops asking once the agent has answered.** A section covered by a pending proposal of the document's agent is left out of Baton's ask, the docs line and the notice, until that proposal is approved, denied or withdrawn. The agent has answered, and the wait is a person's. Test it: after doc.propose, the notice no longer names those sections, and after a deny it names them again.
- **The docs notice repeats on every reply while sections are due,** as the behind notice does, except as above.
- **A name counts as gone only if it resolved when its version was saved.** An operation or state that was never known (a typo, or a name from another product) is not "changed". Record what resolved at save, or read it from the names index, and compare that.
- **The notice is cheap for agents that hold no document.** It first asks, through the index on document's agent, whether the agent is any document's agent in its workspaces. If not, it reads nothing more.
- **An arc's move out of a review state counts as its plan moving,** checking to done included, accepted.

## R337. Design documents, B1d: import without staging, and the commit on its row (2026-11-08)

- **doc.import has no `stage`.** No table holds a staged import, and nothing rules on one. B2c's Import dialog previews the file in the browser and sends doc.import once. The field leaves the spec, the register.go summary, A2 and the reference row. gen-api follows.
- **doc.history's row carries `import_commit`,** so a version made from an imported history names its commit, as well as the note that holds author, date and message.
- **The history's lint naming commit and line lives in the CLI** (doc_import_lint), as attach_local_lint does, since core's lint stage refuses before the server can name a commit. The server still names the commit for doc_invalid. Accepted.
- **With history, `text` must equal the last commit's text,** or the import gets 422 doc_invalid, and a version's created_at is the import time, with the commit's date in its note. Both accepted.
- **At merge:** store.go keeps B1b2's version columns and adds import_commit. createDoc and newDocument share one ticket-making function, which whoever merges second makes. B3a's doc_section_ids check runs on an imported history in a test.

## R338. Design documents, B1b2's review: what the history shows, and the integration fold (2026-11-08)

- **doc.history shows an approval made with edits.** document_version records `edited` beside its approver, set by newVersion, in 11300 (unreleased, so it changes in place). DocVersionRow carries it, so B2b's history can draw "approved with edits by …". It's in the integration fold.
- **A person's edited approval with a stale expected_version** gets wording about the document's version, not the proposal's. Where core's CheckVersion builds that refusal for doc.save, its words name the document. In the integration fold.
- **Present-state text:** appendix A7 and the plan's section 12 say agent checks read proposal reasons, comments and their own notes, not "save notes", since no agent note reaches doc.save (R334).
- **The integration fold runs once all of wave 3 is merged.** It also takes:
  - R337's merge items: the shared ticket-making function for createDoc and doc.import, and B3a's doc_section_ids on an imported history;
  - any API file regenerated after the merges.

## R339. Design documents, B1c2's review: expiry, cost, and what else counts as a change (2026-11-08)

- **The notice reads the engine's clock.** notice.For gets the clock as reads do, and answered() refuses to judge without one, as claim's nowOf does. A proposal that has expired stops covering its sections everywhere, the notice included. TestBatonAsksAgainAfterExpiry asserts the notice again.
- **The notice stays cheap.** The ref hook reads by kind with IN lists (about eight queries a workspace, whatever the document names), and the docs line is kept per agent until the workspace records a new event. Test the query count for an agent holding 10 documents in each of 3 workspaces.
- **Reopening counts as a change.** A ticket moving out of done or closed, and a decision withdrawn, superseded or reopened, flag the sections that name them, as their close and answer did. A section that says a ticket is done is stale once it reopens. Each case is tested, plus the arc and state branches and the 5-name cap on a doc.stale row, which no test covers yet. "In N workspaces" is tested too.
- These go to a fold of B1c2 before it merges.

## R340. Design documents, B1d's review: pictures on import, and the import's edges (2026-11-08)

- **Import brings the file's pictures, as the plan and the Import design page promise** (A2: "its pictures (uploaded first)"; docs.html view 2: "5 sections · 2 pictures"). Uploading first can't work, because an attachment needs its ticket. So doc.import takes the pictures in the same request, as attachment uploads take files. It stores them as the new document's attachments, and rewrites every imported version's links to them in the same command, so version 1 is whole. Pictures stay within the attachment limits, not the 1 MB JSON body. That's package B1d2, built in wave 4 beside B2a, with B2c's Import dialog showing the pictures it will send.
- **Until B1d2 lands, the text says what's true:** register.go's doc.import summary and DocImportBody.text's doc say pictures are not imported yet, and a local image link shows as a link. The integration fold makes that change; B1d2 changes it back when it ships.
- **A file last changed by a merge commit imports.** `git log --follow` skips merges, so when the file matches HEAD, the history ends with HEAD. In a B1d fold, with a test.
- **The 200-commit limit is checked before any `git show`.** In the B1d fold.
- **Export names a redacted attachment as redacted,** never by its original name. In the B1d fold, with a test once redaction's document targets are merged (integration fold).
- **Without --history, a file with uncommitted changes records no repo_commit**, so the import never claims a commit it doesn't match. In the B1d fold.
- **A3 lists doc.import's limits:** 256 KB a version, 200 commits, and the 1 MB request.

## R341. Design documents, B3a's review, and the end of wave 3 (2026-11-08)

- **design_type can't name a type stored tickets still have,** even when `types` no longer lists it, and freeDesignType skips such names too. The arc type gets the same rule, tested.
- **design_type's name is checked as a type's name is:** not blank, at most 40 characters.
- **B3a's checks read a version as redacted only by redaction's marker** (R335), not by a text that doesn't open with a heading. doc_refs_match's comment follows.
- **A single document is judged by its own workflow** where ticket.get's category, fields_stay_filled and emptiedRequired read the ticket workflow today (model.go, update.go, summary.go).
- **The legacy exemption's comment** says what happens to an unmarked workspace, which is no upgrade, since it has no design tickets.
- **Wave 3 ends in this order:**
  1. B1c2's and B1d's folds finish.
  2. One merge lane merges B1c2, B1d and B3a onto design-docs-build, reruns gen-api, and runs every touched package on both engines.
  3. An integration fold takes R338's list, the points above, B3a's name check using rebuildRefs' resolve filter, R340's export naming a redacted attachment as redacted, and the pictures text.
  4. A review of the whole of wave 3, then waves 4 and 5 (the screens, and B1d2's pictures).

## R342. Design documents: how a person writes a document is the owner's choice (2026-11-08)

- **No design page draws what New document or a document's Edit opens,** and no package owns them. Writing a document on the web is a visible choice:
  - (A) a page with the house Markdown editor (R52) for the whole text, with a note, then Save;
  - (B) editing a section in place, where comments and needs-updating already sit.
  A design lane draws both in the design pages' style, for New document and for Edit, at 1280 and 390, and the owner chooses (a BAT decision with a picture per option). The chosen one becomes a package beside B2b.
- **Until then, B2a leaves New document and Edit out.** Docs' empty state keeps its first sentence.
- **B2a's Needs updating is a filter chip on Docs** for now. The design's link to the Needs updating page comes with B2c, which builds that page.

## R343. Design documents: what the screens read (B1e), and B2a's choices (2026-11-08)

The document page as drawn (doc.html, design-docs-phone.html) needs reads the server doesn't give yet. A small server package, B1e, adds them on design-docs-build once the integration fold lands, before B2a's last lane:
- **A comments read:** `doc.comments` lists a document's threads, open or resolved, by section, paged, and one thread by its id. All comments' Resolved tab, Reopen on an older thread, and a #comment link past a section's first 10 read it. DocComment carries resolved_at and resolved_by.
- **Who saved the version:** doc.read's head carries the current version's saved_by and saved_at, so the meta line reads "Version 6, saved by lead 2 h ago" as drawn.
- **About's states:** each key in About carries its state, as the design draws it.
- **What changed:** a section's Needs updating carries what changed (a ticket done or reopened, a decision answered again) and that Baton asked the document's agent, from the same reading doc.stale uses.
Each is added to A2 and the reference with gen-api, tested on both engines, and within A3's budgets.

B2a's choices are accepted:
- below 1,000 pixels the outline opens in place under its row (the design's sheet comes with B2c's phone run);
- Docs' filter menus drop under the tools row on a phone;
- the head's buttons wait (All comments in B2a's last lane; New document, Edit, History, More and Import… per R342 and the later packages).

## R344. BAT-D79 B: a person writes a document section by section, with the whole text one step away (2026-11-08)

The owner chose B (a section in place), adding: "I wonder if a mix of these is worthwhile."
- **B is the way a person writes:** each section's Edit turns it into the house editor where it sits, with its comments and Needs updating mark beside it, then Save section. Add a section works the same way. On a refusal the page reads the new version and sends again when only other sections changed, and shows theirs and yours side by side when the same section changed (doc-edit-b.html).
- **The mix: the whole text, from the document's More menu.** "Edit the whole text" opens A's page (doc-edit-a.html) for what B can't do: moving, merging or renaming several sections at once. New document opens B's short page (the title and a first section), with a link to write or paste the whole text instead. A's page is the smaller build and reuses the same editor and save.
- **Both save through doc.save as today,** with a note, so versions, history and comments work as they do. Nothing in the server changes.
- **It is package B2d,** built after B2a and B1e, with its design pages (doc-edit-a.html, doc-edit-b.html and doc-edit.css, on branch docs-editor-design) moved into docs/design/blend as the spec.
- If the owner would rather keep B alone, B2d leaves A's page out.

## R345. Design documents' server review: install order, and what acceptance adds (2026-11-08)

- **Batch 24 installs before design documents.** Its migration 11201 sits below 11300, and goose runs no migration out of order: a store that has run 11304 refuses a later build that adds 11201. Batch 24 is under its full check now and installs first. Design documents then merges phase-2-build, batch 24 included, so its candidate holds 11201, and TestUpgradeFromArcsWorld runs through 11201 to 11304. No migration is renumbered.
- **B3b, acceptance, also takes the review's smaller findings:**
  - a check that a redacted document's names hold no redacted text, so a redaction that leaves old names fails a check and not only TestRedactDocument;
  - an ask's note redacted end to end;
  - checks or replay coverage for document_comment, document_ask, document_comment_mention and document.agent_actor_id, or a recorded reason each is safe without one;
  - doc.list measured at 200 documents, the plan's scale (section 11), on both engines.

## R346. A review never falls to a person by default (2026-11-08)

The owner: "There's a bunch of stuff shown as waiting on me for review … I believe these are agent items to be reviewed by agents and approved by me?" Needs me's Review rows fell back to the workspace's people (R230's fallback in R226) whenever a review move named no role and nobody was assigned, so every ticket in a review step landed on the owner.
- **A person sees a Review row only when it's theirs:** they are assigned, or the review move names a role they hold. The fallback to "the workspace's people" goes.
- **Under review_by_other "session",** the row goes to the agent that did the work, which reviews through a second session (R305).
- **Under review_by_other true,** it goes to the workspace's agents whose connections hold review_submit, and falls back to people only when no agent there can review.
- **People keep their Approve rows,** and "Move without that review" stays theirs.
- It is product-wide (R147). It is built as batch 25, with BAT-122's scope wording beside it.

## R347. An arc saved as an idea can be shaped and placed from the web (2026-11-08)

The owner: arcs an agent filed in a workspace "are all in 'Idea' and I can't find any where to change them and bring them to the focus or start them". No page offers it. The arc page's header has no Move, and its call covers plan review and checking only. Arcs and Change focus list agents' ideas as links, without the Later rows' Move menu. Shape this exists only on New arc. It is human-only, so no agent can make it either.
- **An arc in Idea gets its call on its page,** in the house call's style (ArcCall): "An idea" with Shape this, primary for a person at the arcs permission's edit level, which hands it to a planner (idea → to-shape, as New arc's Shape this does), and Drop…, asking why. A person below edit sees who can, as the other calls say.
- **Agents' ideas get the Later rows' actions** on Arcs and Change focus: the Move menu (Now, Next, Later) and Shape this. They stay a quiet list until someone acts, and keep folding after 30 days untouched.
- **The owner's own ideas in Later** get Shape this beside their Move menu too.
- Product-wide (R147). It is built as batch 26 (web), with pictures beside the arcs design pages for approval, and installs with batch 25.

## R348. B2b: approving a proposed edit counts down; it doesn't undo by restoring (2026-11-08)

The brief said Undo restores the previous version with doc.restore. The design (doc-proposal.html, the countdown "Approving in 7 s" with Undo and Send now) and the plan's acceptance fact ("Undo within 7 seconds sends nothing") say otherwise, and a chosen design is the layout spec.
- **Approve uses the house countdown** (SendBar and useUndoSend): nothing is sent until it ends or Send now is pressed, and Undo sends nothing.
- **The proposal's diff is made in the browser,** in lib with its unit tests: doc.history diffs stored versions only, and a proposal isn't one yet. It shows by section and by word as History does.
- **doc.save joins the approvals' proposal routes,** so approving a document's proposal goes through the same path as any other.
- **The banner a pending proposal shows** sits inside a section's Needs updating mark (doc.html), so it is built with the page's B1e reads, not in B2b.
- Restore's dialog returns focus to its trigger after Cancel.

## R349. The page's B1e reads, and Needs updating, are one lane (2026-11-08)

B1e (what the screens read) is merged into design-docs-build with its fold and check. The page's reads and a section's Needs updating mark draw on the same reads, so one web lane builds them, B2a-2, and B2c keeps the rest of its row.
- **B2a-2:**
  - All comments' Resolved tab, Resolved by, Reopen and a `#comment` link past a section's first ten (doc.comments);
  - the meta line's saved by; About's keys with their states and arc titles;
  - a section's Needs updating mark with what changed, its buttons, Ask for an update… and the waiting proposal's banner (R348);
  - the chips' changed edge; Linked here's decisions;
  - B2a review's two items: the outline marks the last section at the page's end, and a failed attachment read says so.
  - Its specs: 180, 182 and 183 extended, and `187-needs-updating`.
- **B2c:** the Import dialog with pictures (`181-import`, after B1d2's review), the arc page's Design row (`189-arc-design-row`) and the phone run (`188-docs-phone`).

## R350. Approving a proposed edit applies it onto a version saved since, when its sections are untouched (2026-11-08)

B2b found that the design and the server disagree. doc-proposal.html approves after someone saves another section ("pat saved version 7, which changes section 2 only"), and turns Approve off only when the proposal's own sections changed. The server refuses any later version (version_conflict), as the plan's Races line says. The stored proposal is its base version's whole text, so relaxing the check alone would quietly undo the other save. The chosen design is the spec.
- **The server applies the proposal's sections onto the current version** (package B1f), when every section the proposal changes, adds next to or removes is unchanged since its base. It saves the result as a new version with the proposal, the approver and their session, and History says which version it was applied onto. When one of those sections changed, doc_changed answers as now. The proposal's stored body and its hash check are unchanged. The plan's Races line says this.
- **The page diffs what approving would save** (the current version with the proposal's sections applied) against the current version, so another person's save never shows as the proposal's change. It names who saved which version and which sections, in the design's words.
- **A proposal is read by those who may decide it.** A viewer who opens one is told it isn't there, and the design's reader bar isn't built, since a viewer can't comment either.
- **The countdown keeps the house words** ("Sending in N s"); SendBar has no verb.
- **On a phone the send bar puts its buttons under its two lines,** as the design draws. This goes in SendBar if every other page that uses it still reads right in pictures, otherwise in the proposal page only.

## R351. Needs updating's Mark as still right, who changed it, and Linked here's section (2026-11-08)

B2a-2 found three things doc.html draws that the server doesn't give. The chosen design is the spec, so the server gives them (package B1g), and the web wires them in B2c.
- **Mark as still right:** a person who may write marks a section that needs updating as still right. The mark clears for the changes it named, Baton's open ask about that section closes, and the event is recorded with who and when. A later change to a named thing marks the section again. A pending proposal is left alone. It is a new doc operation, with its refusals, guard and reference row.
- **Who changed it:** each of needs_updating's changes carries who made it, when, and, for an answer given again, the answer it replaced, so the mark reads as the design writes it ("lead answered again 1 h ago: …, where the answer was …"). It stays within the section read's budget.
- **Linked here names the section** a decision's Look first points to, when it points to one.

## R352. B1d2 review: which local pictures the CLI may send, how many, and a commit that names none (2026-11-08)

B1d2's review applied the high finding: `baton doc import` read through links out of the document's folder. It now reads under a bound and names each picture it skips. Its fold settles the rest before the install.
- **The bound is the repository** when the file is inside a git work tree, so a text in docs/ can cite ../images/. Otherwise it is the file's folder. A path never leaves the bound, through `..`, an absolute path or a link. The server refuses anything that isn't a picture by its bytes, so a non-picture inside the bound is refused there.
- **At most 100 pictures in one import,** counted before any is stored and refused in the house style naming the limit, beside the 25 MB each and together (appendix A3).
- **With --history, a commit may name none of a path's pictures** when it cites a picture that arrives only in a later commit. The import goes ahead, and that commit's link stays as written, with picture_missing.
- **The skip line says it plainly:** "cites X, which is outside the repository (or the folder), so it is not sent", not the library's words.

## R353. A review that falls to an agent reaches it where agents read (2026-11-08)

Batch 25 built R346: a review with no role and no assignee falls to agents, not people. Its lane found that agents read the digest (what they owe) and ready_for=me, and neither reads Review rows. A review that falls to an agent would show only on the web's Needs me, so nobody would see it and the ticket would sit in review.
- **The digest's owed and ready_for=me include the Review rows that fall to the caller,** from the same rule as Needs me (ticket.Review), so every reader agrees. Each row says what to do: review it through a second session under "session", or review.submit under true.
- **An agent hears when a review falls to it,** through the same notice a person gets for a Review row, if one exists. Otherwise the digest is enough.
- **BAT-122's words name the write scope,** which review.submit needs. No review_submit scope or reviewer preset exists. The fix says the reviewer's connection needs write, and how an admin adds it (Team, then the agent, then its connections).
- **A ticket worked only by a person, under "session",** falls to nobody, as R346 reads. Needs me's Review rows are for reviewers, and a person's own work goes to approval as before.

## R354. Batch 26's review, and B1f's choices (2026-11-09)

**Batch 26 (R347)** merges. Its review applied a refusal that refreshes the lists and says what happened, and screen-reader names that name the arc.
- **On Arcs, agents' ideas get Shape this only,** since Arcs' Later rows have no Move menu there. The Move menu is on Change focus, as R347 says ("whatever a Later row offers on that page").
- **On a phone, the idea's call keeps its one line in the box,** as plan-review-phone.html keeps one, with the buttons pinned at the foot. This is a fold before the install, with a picture.
- **Focus after a call's action** (BAT-127) and **a refusal's state ids** (BAT-128) cover every call and move, so they go to a later batch.

**B1f (R350)** stands as built, with two of its readings accepted:
- **A person's edited approval on a document saved since isn't applied onto it.** It keeps R338's doc_changed or version_conflict. The person edited a whole text against the version they read.
- **A moved section is removed, then added.** Its id and its new preceding section must both be unchanged since.
- **The page reads what approving would save from the server,** so the browser and the server can't disagree about a renamed or moved section. B1f adds the read: the text approving would save, the version it applies onto, and the sections that block it when one does. B2b's page uses it in place of its own applyOnto.

## R355. B2a-2's review, B1d2's bound, and B1g's limit (2026-11-09)

**B2a-2** merges, with its review's fixes: a reopened thread reloads, a race reloads, focus stays on the thread, and the failed count says nothing it doesn't know.
- **Ask for an update… shows only on a document with no agent,** as doc.html and design-docs.md draw it. Where the document has an agent, Baton has already asked it, and the mark offers Review and Mark as still right. This replaces R349's listing.
- **B2c takes the review's fold items** with B1g's three:
  - focus after a Reopen in the Resolved tab;
  - state words in About and the chips (stateLabel for tickets, the arc's own words for arcs);
  - Try again and an honest count after a failed resolved read;
  - a word when a #comment link can't be read;
  - Linked here's arc title;
  - the waiting edit saying it was decided once it is.

**B1d2's bound** trusts git's top folder only when it holds `.git` (a folder, or the file a submodule or worktree leaves). Otherwise it falls back to the file's folder, so a repository's own config can't widen it (`core.worktree`). This goes in the acceptance package (B3b), red first.

**B1g's Gone limit stands as recorded.** An operation that goes, comes back and goes again doesn't mark a section a second time until the section is saved. Fixing it needs a record of the registry's operations at each start, which is out of scope.

## R356. Mark as still right clears what the person read, not what came after (2026-11-09)

B1g's review found that a decision answered again between reading a section and marking it still right gets cleared too. Answering a decision doesn't move the document's version, so expected_version can't see it. R351 says the mark clears "the changes it named".
- **The section read gives a seq on each change,** and `through`, the highest seq it reports for that section.
- **doc.still_right sends `through`** (required). It clears the names whose change is at or below it. A later change keeps the section marked.
- **The answer is 200 with a warning** (`changed_since`) naming each later change, so the page reloads and shows it. It isn't a refusal: what the person saw is marked, and the new change asks again.
- The fold lands before B2c wires the button.

## R357. B1f's review: who saved a version made by an approval, and the over-limit words (2026-11-09)

B1f merges after a small fold. Its review hardened the read's unsplittable answer and tested two approvals made from one version.
- **`since` and `blocked` name the approver too.** A version made by approving a proposal carries its author (the proposer) and its approver, as History's row does, so the page reads "plan-1's edit, approved by lead, saved version 7".
- **The over-limit words say what happened.** When the proposal applied onto the current version would pass 64 sections or 256 KB, doc_invalid says that the merged text is over the limit, and that its fix is to deny the proposal and ask for a smaller edit. The proposal's own text still splits.
- **DocApprovalOut.sections' description** says when it is empty.

## R358. Batch 25's review: when the writing agent can't review, and where `baton wait` points (2026-11-09)

Batch 25 merges after a fold. Its review sent the digest's owed part to needs.get when it holds reviews, and pinned an expired connection and claim's next-ready fix.
- **Under "session," a ticket whose writing agents can no longer review** (disabled, gone from the workspace, or with no live connection that holds write) falls to the workspace's other agents that can review, as under true. It falls to people only when no agent can. Nobody's review waits on nobody.
- **`baton wait` points where reviews are listed:** when what the agent owes includes a review, its hint names needs.get (or the digest), not owed.list.
- **The fold also:**
  - tests the three exclusions left untested (a revoked connection, one that doesn't list the workspace, a viewer membership);
  - makes ready_for=me and the digest compute the review rows once per read;
  - adds a ticket in review to TestReadyAtScale.

## R359. The web's Import dialog: what a browser can know (2026-11-09)

docs.html draws a person's import with the file's repository path, the commit it was read at, and "Bring its history as versions · 9 commits" (the owner's BAT-D53, B with the option). A browser's file picker gives a file's name and bytes, not its repository, commit or history. So the web can't fill doc.import's repo_path, repo_commit or history.
- **The dialog keeps the design's look,** with the sections found and the pictures it will upload (chosen with the file, at most 100, 25 MB each and together).
- **Where it lives:** an optional "Path in the repository" field, prefilled with the file's name. When given, version 1 links to it. No commit is asked for.
- **History:** in place of the tickbox, a line says how to bring the file's history as versions: run `baton doc import --history` in the repository, or ask the document's agent to. The CLI already does this (B1d2).
- The approval pictures name this as a difference. If the owner wants the web to hand the history to an agent itself, that's a follow-up.

## R360. Where the arc page's Design row sits (2026-11-09)

The arc designs draw the Design row as the last row of the Approach panel (arc-shaping, arc-building and arc-checking). The app's arc page has no Approach panel. ArcSummary shows in Shaping and Plan review, and ArcBrief in Building and Checking.
- **The Design row is the last row of the panel each phase shows:** ArcSummary in Shaping and Plan review, ArcBrief in Building and Checking, as the designs place it at the foot of the arc's approach.
- **It names each design document by title, linked,** with its Needs updating count when it has one. "5 sections" is left out: doc.list gives no section count, and the plan's fourth cut line allows it.
- **A decided edit hides Review** on the Needs updating mark, keeping the key's link. Accepted.

## R361. Nothing a person typed is lost by leaving the page (2026-11-09)

B2d's review found that leaving a document's page by a link, Back, a reload or closing the tab, while a section, the whole text or New document has changes, discards the text without asking. The app uses BrowserRouter, which has no route blocker, and the docs pages have no leave handling.
- **A shell-level guard, product-wide:** a small registry of open drafts that any editor sets while it has changes. While a draft is open:
  - an in-app link (caught in the capture phase), Back or Forward asks the house "Discard your text?" first, and Keep editing stays;
  - a reload or a closed tab gets the browser's own leave prompt (beforeunload).
  The decide page's send bar keeps its own handling, or moves onto the registry if that's simpler.
- **Not a data router:** moving the app to one would touch every route for one guard.
- **B2d merges after this fold,** which also adds what its review found untested:
  - the layout's geometry: comments beside the editor at 1280 and under it on a phone, and the whole text's list to its right;
  - a save whose network fails;
  - a picture withdrawn when the person leaves;
  - the whole text's pictures.

## R362. B2c's review, and what the last two packages take (2026-11-09)

B2c merges. Its review fixed Choose again… keeping the old path, and the phone's history line breaking.
- **A repository path that leaves the repository** (`..`, or starting with `/`) is refused, by the Import dialog before sending and by doc.import, since version 1 links to it.
- **On a phone, About's names, its +N and the Design row's links** take 44-pixel targets, with margins so the line doesn't move, as B2d's link does.
- **About's fold shows at most two names,** changed ones first, then +N.
- **B2e (web)** takes, before acceptance:
  - Edit before approving (B2d's editor on B2b's page);
  - B2b's review items 5, 6, 7 and 8;
  - B2c's review findings 3 (a file with no first heading refused before sending), 6, 7, 8 (the Design row's failed read says so with Try again) and 9 (an arc with no documents, a 409 on Mark as still right);
  - the dialog's half of the path rule.
- **B3b (acceptance)** takes the server items:
  - doc.import's half of the path rule;
  - the picture refusal's words (a path keeps its case, and the fix fits a non-picture);
  - the CLI's bound trusting git's top only with `.git` (R355);
  - a `through` above the workspace's last seq refused;
  - the Gone seq kept safe for JavaScript in event payloads;
  - R345's findings and doc.list at 200.

## R363. The CLI's picture bound is found on disk, not from git's settings (2026-11-09)

B1h's review showed that trusting git's top whenever it holds `.git` still lets a repository's own settings move the bound. A `core.worktree` naming a sibling repository, or a `.git` file whose gitdir sets it, moved the bound to that sibling, and its files were read and sent. R355's "holds .git" is replaced.
- **The bound is the nearest folder, from the file's own folder upwards, that holds a `.git` entry** (a folder, or the file a submodule or worktree leaves). Without one, it is the file's folder. git's settings (`core.worktree`, `--show-toplevel`) don't move it, and repo_path is named from the same bound.
- **doc.still_right's `through` check fails closed:** if the workspace's last seq can't be read, the mark is refused, not let through.
- Both go in a B1h fold, red first, with the review's probes (TestReviewProbeSibling and the gitfile case) as the red runs. B1h merges after it.

## R364. Hotfix batch 27: archiving a workspace, naming the first one at setup, and checking a proposal when it's filed (2026-11-09)

The owner doesn't want the setup's Basic workspace or the demo's Project A on their server, and a second team's server starts with Basic too (BAT-133). Approving a proposed move failed on a field limit that filing it never checked (BAT-131).
- **An operator archives a workspace:**
  - it leaves the switcher, Needs me, the digest, notices and every list;
  - its agents' sessions there end, and new ones can't name it;
  - writes in it are refused (workspace_archived), and an operator can still read it;
  - its history stays whole, so the audit verifies;
  - an operator restores it.
  It's done from Server admin, asking first and naming what archiving does. Product-wide (R147).
- **Setup names the first workspace:** the setup page asks for the first workspace's name and key, and the server makes that workspace instead of Basic. An existing server is unchanged. The demo's Project A still comes only with `--demo`.
- **proposal.create checks the proposed operation's body** as the operation would (the schema, the workflow's required fields and their limits, and guards it can check when filed). It refuses what approving would refuse, so a person is never handed a request they can't approve.
- **Migrations and order:** design documents (11300 to 11304) install first. A migration batch 27 needs is numbered 11400 or above, since goose runs none out of order.

## R365. An agent hears a document comment that mentions it (2026-11-09)

Acceptance found that a document comment naming @plan-1 records the mention, but plan-1's needs.get has no FYI row for it, since its FYI rows are built for people. The plan's first acceptance fact and appendix A4's step 2 expect the agent to hear it. Without that, an agent never answers a comment addressed to it.
- **A mention of an agent in a document comment** reaches that agent's FYI in needs.get and its digest, with the comment's link and a call that opens it (doc.read with the section and comment). It works as a person's FYI row does, from the same rule. It is cleared when the agent replies or reads it.
- **The demo's step 3** has an agent answer the decision first, so lead's answer is an answer given again, as the product defines one.
- Both are built in B3b, red first, on both engines.

## R366. How an agent clears a mention it has read (2026-11-09)

R365 said an agent's mention clears when it replies or reads it. The read marker can't serve agents: read_marker.set is on the human-only floor, which only grows (R113c, R117c, the owner's).
- **A new operation, fyi.read,** for an agent, outside the floor. The agent marks its own FYI read up to a seq, recorded as an event, and the mention rows at or below it clear. It never marks anyone else's, and people keep read_marker.set.
- **A reply still clears a mention,** as R365 built it.
- **The soak's document checks** get a planted fault, so a round that counts the checks without running them fails.

## R367. Hotfix batch 28: claims name their owner, arcs read plainly, and the loose ends (2026-11-10)

The owner's reports of 9 and 10 November, and the follow-ups earlier batches held. Every part is product-wide (R147).
- **Assign on claim (BAT-135):** a claim on a ticket with no assignee makes the claimer its assignee, recorded as its own change, by the claimer. An existing assignee is never replaced or added to. A workspace setting turns it off; it is on by default.
- **The responsible human beside an agent (BAT-140; the owner's BAT-D80, option A):** the agent's tag reads "pat's agent" in place of "Agent" beside its name, in the ticket's head, on the claim line and in the peek; two people read "pat's and sam's agent". The board card says it in its hover text and accessible name. The holder's human is its live claim's connection's, read when the ticket is read; an agent assignee's are its connections' in the workspace.
- **An arc's plan reads whole (BAT-142):** every step's text and Done when show whole on the arc page; a row cut to fit is read whole.
- **Plain steps (BAT-143, parts 2 and 3):** item.add and item.update warn, with a fix and never a refusal, when a step numbers itself (S1, Step 2, 1., (a), #1, Phase 1:) or its text is mostly code words. The planner's instructions and new workspaces' agent rules say: write each step as an outcome a person outside the work understands; the page numbers the steps; file names, flags, code and approach go in the ticket made from the step. Part 1, a step's detail, waits for the owner's choice of its pictures.
- **An agent proposes an arc's moves (BAT-137):** proposal.create judges a ticket.transition by the ticket's own type's workflow, as every other read and write does (R221).
- **Refusals name states by their labels (BAT-128),** and a move refused because someone moved the ticket a moment ago says so.
- **Focus after arcs' dialogs and calls (BAT-126, BAT-127):** focus returns to the opener in every browser, WebKit included, and after a call's action lands on its result.
- **Archived workspaces' proposals (BAT-134)** leave proposal.list as they leave Needs me; an operator reads them with archived=true.
- **Redacting an answer given again (BAT-130)** leaves World.Check and baton audit verify passing on both engines.
- **ticket.transition's expected_version (BAT-125)** is required, as the server already holds it; the schema says so, and a drift test pins it.
- **Follow-ups:** a pin for needs.get's Review count over two workspaces; needs.get's unread enum includes review; the API reference's A10 lists the proposal, agent, grant, lint, view and focus events.
- **Held for the owner's choices:** the card's doubled agent (BAT-138), the board's scroll bar (BAT-139), a step's detail (BAT-143 part 1), and the bar's fit at 1,100 pixels with Docs (BAT-144, shipped with design documents as a known cosmetic fault).
- **A restore that is sent twice** keeps answering validation_failed the second time, as batch 27's review kept it.
- **Migrations** batch 28 needs are numbered 11500 or above.

## R368. Batch 28's open points: claims that assign, a moment ago, and warnings on the web (2026-11-10)

The first lanes of batch 28 asked; the coordinator rules.
- **A claim assigns through one path.** claim.take, claim.takeover and any other way a live claim starts on a ticket with no assignee make the claimer its assignee, through the same function. An agent's claim assigns no one when the config lists assignees among its human-only fields; a person's claim still does.
- **A claim's assignment raises the ticket's version.** Its reply carries the new version, as a move_to's already does; a writer uses the reply's version. The soak and the e2e claim specs are checked for a claim followed by a versioned write.
- **A claim's assignment is part of the claim,** not a change of its own, wherever the product reads a ticket's activity: Not moved and untouched count from the claim's taking, as before.
- **A stale claim's Check row never goes to the holder itself.** When the holder is the ticket's only assignee, the row goes where it went for an unassigned ticket.
- **Tests that meant something else** keep their meaning: a test about hand-off roles, archives or review routing runs with assign-on-claim off, or assigns explicitly, and a new case covers the assigned path. An inconsistency the assignment reveals (ready_for=me or the digest listing a ticket Needs me leaves out) is reported for a card, not folded in.
- **"A moment ago"** means the ticket entered the state in the last five minutes; older, the refusal says it is there already.
- **A missing required expected_version** answers 428 version_required on every operation that requires it, ticket.transition and view.delete among them, each pinned by a test.
- **Plan-step warnings on the web:** none in this batch. They reach the writers that need them, agents through the API and the CLI; a person's step editor comes with the step's detail (BAT-143 part 1).

## R369. The responsible human on a card is cut first, not budgeted (2026-11-10)

BAT-140's lane kept the board card's and the claims block's byte budgets and cut the holder's responsible human first, whole, when a card or claims block is over its budget, which happens only at the write limits. The written rule says a member a later card gains raises the budget.
- **The rule stands for a card's own facts.** An extra that only repeats what another read gives whole (the responsible human is on ticket.get and the claim's reads) is cut first instead, so the board's worst case does not grow. The responsible human is such an extra: the card shows it only in its hover text and accessible name.
- **The claim line and the ticket's head** show it from ticket.get, where it is never cut.
- The API reference's board card row states the budget the code holds.

## R370. A stale claim's row and a claim-made assignee (2026-11-10)

BAT-135's lane read R368's stale-row rule narrowly; the coordinator confirms it.
- **Only a claim-made assignment is passed over.** A stale claim's Check row skips the holder when the holder became the assignee by claiming the ticket, and goes where it went for an unassigned ticket. A holder a person assigned explicitly keeps its row, as before batch 28: someone chose that agent, and its row tells it its claim went quiet.
- **A person who takes a claim over** leaves the agent's claim-made assignment in place, since an existing assignee is never replaced (R367); the person can change the assignees.
- **An agent assignee without write that is still offered its ticket's review** is a missing check, not a disagreement between readers; it goes to a card.

## R371. Where the claim line reads the responsible human (2026-11-10)

R369 said the claim line shows the responsible human from ticket.get, where it is never cut. The claim line reads snapshot.get's claim block, which R369's cut reaches. The review found it; the coordinator corrects R369 and keeps the behaviour.
- **At the write limits** the claim line may read "Agent" for a holder whose human was cut from the claims block. The ticket's head still names the human for an agent assignee, from ticket.get, uncut.
- No fallback read is added: the case needs a card or claims block at its write limits, and the human is never wrong, only absent.

## R372. The app bar folds when it doesn't fit, and batch 28b's review folds (2026-11-10)

28b's review found that a fixed width can't keep every bar clear: a ten-letter workspace key, a long handle or a three-digit count still collide or scroll the page sideways above 1,100 pixels.
- **The nav folds behind Menu whenever the bar's items would not fit,** measured as the bar lays out, not only below 1,100 pixels. Below 1,100 it folds as it does now; from 1,100 to 1,199 the switcher keeps its tile and the links' tighter spacing (BAT-144) first, and folds only if that still doesn't fit. The switcher shows the workspace's name whenever there is room for it. Nothing draws over anything and the page never scrolls sideways at any width.
- **Focus after an arc call lands only if the person hasn't moved it:** while focus is on the page itself, inside the call, or on a control the redraw removed. The landing is announced (the arc moved to its new state).
- **Whole reads of cut rows are kept by item and version,** so a reload or a live change reads only rows that changed; a reader that only counts items reads no row whole.
- **The approve dialog says where the arc goes in the chip's words:** "It goes into Now after PA-7".

## R373. The deployment kit is outside the vocabulary scan (2026-11-10)

The deployment files that came from main (deploy/aws and its workflow) are one operator's kit for one cloud, kept in the repository for now; the owner would rather they lived apart from the product. They use that cloud's words, which the tree scan's vocabulary (R113a, R114c) refuses.
- **deploy/ is outside the tree scan's scope,** as the dated records are: tools/namescan's OperatorDeploys, pinned by TestInScope.
- The push scan still reads every line pushed, deploy/ included.

## R374. A person's writes are never refused for their own reads (2026-11-10)

BAT-154's lane measured the owner's report: one view of a picture-heavy ticket cost 128 requests (the gallery asked for each picture's details about four times), five in a row 573, and one of the owner's approvals was refused because their reads had used up the credential's request bucket.
- **The web reads cheaply:** a card's pictures in one read, nothing re-asked while in flight, counts and the gallery invalidated once per batch of events. The limit's default stays 600 a minute.
- **A write counts against the write bucket only,** never the request bucket, so reads can't starve a write; writes keep their own limit (--write-rate). Product-wide.
- The comparison against older builds is dropped: the gallery's code is the same since before both of today's installs.

## R375. The web reads each thing once: counts, a trusted cache, and a write standing in for its event (2026-11-10)

BAT-154's lane 2 brought five picture-heavy tickets in a row from 573 requests to 217 (172 besides first thumbnail loads) and one view from 128 to 40, and named what remains. The coordinator rules each:
- **One counts read:** a ticket's activity counts (by entry type and state) come from one server read, not five entry.list reads, and a live entry event updates them with one read, not five.
- **A read the live feed keeps fresh is trusted until it is invalidated:** config, members, templates and notifications are read once per page life and read again when an event says they changed (or after a few minutes for what no event covers), not on every mount.
- **A write stands in for its own event:** the invalidation a write makes covers the live event that write causes; the event, recognised by its sequence, doesn't invalidate the same reads again.
- **Thumbnails and contents, which never change,** carry immutable cache headers, so a picture seen once is not fetched again while it stays in the browser's cache.
- The aim stands: one view a handful of requests, five tickets in a row well under 100 besides first picture loads.

## R376. A mention anywhere a person writes on a ticket is recorded and told (2026-11-10)

BAT-157's lane found that @ worked only in a ticket's composer: the summary's fields, the description, New ticket's description, a move's fields and Ask offered no one, showed the handle as plain text, and told nobody. It fixed the web's half. The coordinator rules the server's:
- **A mention in a ticket's summary or description** (goal, status, next step, description, as a person or an agent writes them, on create, edit or a move) is recorded with the change that added it and tells the mentioned member, person or agent, the way an entry's mention does: an FYI row naming who mentioned them and where, and a line in the digest.
- **Only a mention the new text adds tells.** A handle already in the previous text tells no one again; removing one clears nothing already told.
- **An agent hears an entry's mention too,** in its needs.get FYI and its digest, as R365 made it hear a document comment's; fyi.read (R366) clears it as it clears a comment's.
- **A document comment's box offers members on @** as the composer does.

## R377. Diagrams lay themselves out (2026-11-10)

BAT-148 part 2 draws a mermaid block with an automatic layout. The design's state diagram was placed by hand: left to right, with two states tucked under the first row. An automatic layout puts eight states in eight ranks, about twice a step detail's width.
- **A diagram keeps its author's direction when it fits at three quarters of its size or more; otherwise it is drawn top to bottom at full size,** and past that its box scrolls. It is never squeezed below three quarters.
- **Emphasis comes from the text,** not from the design's picture: a state is drawn plainly unless its text marks it (classDef and the like, a later addition).
- The design's picture stands for the look (tokens, shapes, captions, Show the text), not for hand placement.

## R378. An arc's pictures are set one way (2026-11-10)

BAT-148 part 1's lane asked:
- **fields.pictures is set by ticket.update only.** A move (ticket.transition) and a proposal that would set it are refused, with a fix naming ticket.update, so the own-arc, edit-level and reference checks can't be skipped.
- **Who may set them:** a person at the arcs permission's edit level, whether or not someone holds the arc (as people edit a held ticket's summary); an agent with write while it holds the arc's claim.
- **"Used in" names the place in words:** "the arc's pictures" for a picture the panel shows, not the ticket's id.
- **A step's pictures are read from its detail when the panel opens,** as built; recording them as references when the detail is written is a later card.

## R379. Batch 29's board and step detail: the review's points (2026-11-10)

- **Overlay scroll bars:** where scroll bars take no room (a trackpad-only Mac), the pinned bar keeps about 10 px of transparent room at the window's foot, so the overlay thumb still shows while scrolling; the board's own bar stays hidden as with classic bars.
- **The quick-action button's room** at a long column's foot stays (the owner's D68); the drawing that left it out is not the layout spec on this point.
- **A dropped step** reads "PA-7, a dropped step: <its words>" on its ticket (the review's fc95c827), accepted.
- **The step's edit dialog** measures the detail as it will be saved (trimmed), and its hint sits above the editor, as drawn.

## R380. Batch 29's agent guidance: the review's points (2026-11-10)

- **A refusal offers a proposal only for a body a proposal may carry.** Adding a person to a workspace and making someone an admin can't be proposed: their refusal keeps the human-only fix (an admin does it on the web) and offers no call. One rule decides it for both the refusal and proposal.create.
- **proposal.create refuses a value that still holds a placeholder** from a fix_call ("<…>"), with a fix naming the field, so an unfilled call is never filed.
- **A test reaches the refusal's last fitting step** (the call dropped, named in words) with cut roles, and the cut roles' fix survives it.

## R381. Not moved counts work, not conversation (2026-11-10)

The owner reported a ticket reading "Not moved: worked on but not moved" when it held only the coordinator's notes and waited on them.
- **working_unmoved counts work by an agent that holds, or has held, the ticket's claim since it entered its state:** its entries (any type but question, answer and decision, as before) and its summary edits. Another agent's notes are conversation and count for nothing.
- **A ticket with an open decision on it, or a question waiting on a person, is not flagged working_unmoved;** it shows what it waits on.
- **The words when it shows** name the agent and the state, plainly: "plan-1 worked on this but hasn't moved it out of Backlog".

## R382. Agents move tickets as they work (2026-11-10)

The owner asked how to guide agents so boards don't fill with Not moved. On their other server 5 of 7 flagged cards were in progress with a hand-off and no holder.
- **A hand-off on a ticket in an active state that its writer doesn't go on holding** answers with a warning, handoff_unmoved, whose fix is a ready ticket.transition back to the workflow's ready state (or "keep your claim"); never a refusal.
- **claim.take without move_to on a ticket in a backlog or ready state** answers with a warning, claimed_unmoved, whose fix names the move_to into the active state.
- **An agent's digest lists its own Not moved tickets** with the move each needs, and needs.get gives the same rows.
- **New workspaces' agent rules** say: move tickets as you work: claim into In progress, hand back to Ready when you stop unfinished, into review when done.

## R383. An arc's pictures under the lease, and the panel's viewer (2026-11-10)

- **R378 amended:** an agent with write sets an arc's pictures under the lease rules every field follows (holding the claim when someone holds it; free on an unclaimed arc), not only while holding it; a person at edit always may.
- **The panel's read is trusted** until an event names the arc's pictures or a step's detail (R375's trust), not read again on every Show; done at the merge, where R375's trust is present.
- **A picture opened from the panel** shows the viewer's Compare button and file size, as from the Gallery.

## R384. A hand-off is the right act; Not moved waits for it to go stale (R382 revised) (2026-11-10)

BAT-164's lane found R382's premise false: the seeded workflows have no move from an active state back to Ready, and no hand-off ends a session. An agent that stops unfinished already does the right thing when it writes a hand-off; the noise is that the board calls that "Not moved" at once.
- **No new workflow edge and no hand-off warning.** A hand-off with release or park leaves the ticket for the next agent, as designed.
- **A handed-off ticket reads "handed off · waiting to be picked up"** in a neutral tone on its card and ticket, not as a Not moved warning, until it has waited BehindCheckAfter (a day) without anyone taking it; only then is it flagged, in the Check rows of the people responsible and on the card.
- **claim.take without move_to on a backlog or ready ticket** answers with a warning, claimed_unmoved, whose fix names the move_to into the active state (R382 stands for this).
- **An agent's digest and needs.get list its own Not moved tickets** with the move each needs (R382 stands).
- **New workspaces' agent rules:** claim with move_to into In progress; when you stop unfinished, write a hand-off (release it) so the next agent picks it up; move into review when done.

## R385. Trusted reads a page can't hear about are trusted for a minute (2026-11-10)

29a's review found that off the board, config, members and templates refresh only through R375's five-minute trust: no page but the board hears config events, and none hears member or template events.
- **A trusted read is trusted for five minutes only where the page's feed invalidates it** (the board for config); elsewhere config, members and templates are trusted for a minute.
- The merge applies it, with a test.

## R386. Not moved's work rule, read in full (2026-11-10)

BAT-161's lane asked:
- **"Holds, or has held, the claim since it entered its state" counts any claim live at any moment since the entry:** a claim taken before the entry and held into the state counts, as does one taken after it, whether it still holds or has ended.
- **An open question to a role counts as waiting,** as one to a person or any_human does.
- **The ticket notice and the card's hover text name the agent:** api.Behind gains the agent's handle (the newest reason's actor), within the snapshot's and the board's size budgets.

## R387. An approval any person may give reads the same everywhere (2026-11-10)

BAT-158's lane made the arc page say "Waits on you" for an approval any person may give, while Needs me reads such a row "for anyone here", never "for you" (R233).
- **The arc page follows R233:** an approval any person may give reads "waits on any person" on the row and "for anyone here" where today it would say "Waits on you"; the hill and the strip still count it as waiting on a person (37e5258f stands).
- **"Waits on you" for a role** only when the viewer holds the role and may give the approval (write access); a viewer-access member never reads "Waits on you".
- **SmallerArcRow** follows the same rule.
- **The e2e specs numbered 198** across batch 29 are renumbered apart at the merge.

## R388. The hand-off's words on a card (R384 amended) (2026-11-10)

29i's review measured "handed off · waiting to be picked up" at 232 px, cut on every desktop card (188 to 205 px).
- **The card's badge reads "handed off · waiting"** (as the owner's BAT-D3 pictures drew it); the ticket page and the card's hover text and accessible name keep the full "handed off · waiting to be picked up". Spec 161 gains a handed-off card at the narrowest width.
- **The ticket page's hold line reads a hand-off only when the release came after the ticket entered its state.**

## R389. A handed-off ticket keeps its pill until picked up (2026-11-10)

BAT-163's lane found that after the first day a handed-off card shows "unheld", because the handed_off claim flag lasted a day (R384) while Not moved moved to the board's line (the owner's BAT-D3 choice C, whose pictures kept "handed off · waiting" on those cards).
- **The handed_off claim flag lasts until someone takes the ticket** (a claim after the hand-off), not a day; the card shows that one pill ("handed off · waiting") and no "unheld" beside it. After a day without a pickup the ticket also counts in the board's "haven't moved" line and the responsible people's Check rows, as R384 says.
- **One wording for a stale hand-off** everywhere (the board's list, the ticket's notice, Check rows, the digest): "<agent> handed it off a day ago and nobody picked it up".

## R390. A step's detail is a place a person writes on a ticket (2026-11-10)

BAT-162 found that an @handle in a plan step's detail shows as plain text and tells no one; R376 named a ticket's summary and description only.
- **A mention a step's detail adds is recorded and told** as R376 tells a summary's: the mentioned member, person or agent, gets an FYI row naming who mentioned them and the step, and a line in the digest; only a handle the new detail adds tells; fyi.read clears it.
- **The detail shows a mention as a link,** as the summary and an entry do.
- **A document comment shows a mention as a link** although comments stay plain text: the comment's text is not Markdown, only its @handles are linked.
- **A write that names an unknown handle warns** with unknown_mention, as an entry does, in a summary, a description and a step's detail alike; the write itself succeeds.

## R391. Config is a page of summary cards (2026-11-10)

The owner chose B on BAT-D87 (BAT-166): a workspace's Config page is one page of cards, one per group of settings, each showing its value in one line, with Edit opening that card's form in place and its own Save; "Edit as JSON" at the page's foot opens the whole config as JSON. The design lane's option B pictures are the layout spec.
- **Every setting the JSON alone reaches today gets a form;** the workflow (states, moves, required fields, authority) stays in the workflow editor, and the Workflow card summarises it and links there.
- **A form changes only its own settings** and sends the whole config it read with expected_version, so a key it doesn't show is kept as it was; a conflict reloads the card; a problem shows on the field it names.
- **Agents at once lives in Config's Capacity card.** The workflow editor's Limits and timings tab keeps the per-role and per-agent limits and claim timings, and links to Capacity for the workspace's number; Change focus keeps its select (BAT-165).
- **Arcs in Now stays 1 to 20** (3 when unset), shown on the Capacity card with a link to Change focus, where it is set.

## R392. Batch 30's review points: one pill, and the line follows the filter (2026-11-10)

- **A handed-off card shows one pill, "handed off · waiting", even when it has also gone stale.** A day after the hand-off the claim flags carry stale beside handed_off (both start at a day by default); the card folds stale into the hand-off pill, whose hover text and accessible name add how long it has been. The flags in the API stay as they are. A card that is stale and not handed off keeps its stale pill.
- **The board's "haven't moved" line counts the cards the board shows.** A filter narrows it as it narrows the columns; its list opens the same cards. "One line for the whole board" in the design means one line in place of a badge on each card.

## R393. Batch 31b's review points: who wrote a mention, and which step (2026-11-10)

- **A mention's author is whoever wrote the words.** When an approved proposal adds a mention (a step's detail, a summary), the proposing agent is its author, not the person who approved it: the FYI row names the proposer, and a proposer that names itself is not told of its own words. The same holds for summary mentions. An approver who edits the proposal before approving it doesn't change that: the proposer stays the author.
- **A step mention's FYI row names the step:** it carries the step's words, cut to fit the row, and Open goes to the arc with that step's detail open.
- **A comment's handles are read as plain text everywhere,** on the web and on the server (telling and the ask path alike): a backticked @handle in a comment is a mention.
- **unknown_mention names every handle in the text a write writes that names no member;** telling still covers only the handles the write adds.

## R394. A step shows its own state; Baton rides out a busy host (2026-11-11)

The owner chose A on BAT-D89 (BAT-169): in an arc's Plan and tickets, a step with no ticket shows its own state in place of a count: Open, Done with its evidence (a pull request, an entry, an attachment) and who settled it, or Dropped. A step with tickets keeps "1 of 2 done". The panel's head counts steps by their own state ("2 of 6 steps done · 3 tickets"): a step is done when it is settled done, not when its tickets are. The agent guide says a step's Done when is its finish line, not its status, and that a finished step is settled with its evidence.

On BAT-D88 (BAT-170) the owner chose neither priority for Baton nor lower priority for other work: the host's other work keeps its full speed. Baton rides out a busy host on its own side:
- **The web retries a busy read** (503 busy, retryable) quietly, after its retry_after and twice more with backoff, before it shows an error; the waits between tries come to about ten seconds, and each try may itself take up to the server's read limit, so on a very busy host the page waits longer rather than erring. While it waits, the page keeps what it shows. A write is never retried by the page without the person.
- **The error that remains says why** in plain words ("Baton is slow because this computer is busy. It tried again three times."), with Retry; an operator's flag is not the advice on a person's page.
- **A read that runs out of time answers 503 busy, never 500** (BAT-171).

## R395. Removing what only people may do lowers the floor (2026-11-11)

Batch 33's review found that an agent could open a people-only field in two approved proposals: one removes the field, the next adds it back without writable_by (or one proposal renames it), and neither counts as lowering the human-only floor. A human_only edge and an awaits_human state can be removed the same way. The floor only grows (R113c, R117c):
- **Removing a people-only field, a human_only edge or an awaits_human state counts as lowering the floor,** as changing writable_by from human does (BAT-172); a rename is a removal and an addition.
- **A field human_only_fields names is people-only for writes,** as writable_by human makes it; the config may name a field there, and every write honours it.
- An admin's own save may still lower the floor (R82b); BAT-173 has it warn first.

## R396. A new move can't open what only people may do (2026-11-11)

BAT-174: the floor compared only the from-to pairs the config in force has, so an agent's proposal could add a state with an open move into Won't fix, or out of Done, where every existing move is people-only.
- **A move a proposal adds counts as lowering the floor when every existing move into its target is people-only** (the target is reached only by people today), or when it leaves a state every existing move out of is people-only, unless the new move is people-only itself.
- **A template's readers honour human_only_fields** as the config does (R395): template.Version.HumanOnly and the template check read both.

## R397. An archived workspace says so: a banner on its board, a chip elsewhere (2026-11-11)

The owner chose C on BAT-D90 (BAT-150). The design lane's option C pictures (design-work: archived-floor, pair-150-c-*) are the layout spec.
- **The board of an archived workspace carries a slim banner** under the bar: "<name> is archived: read-only since <date>." with Restore (only operators read an archived workspace, so everyone who sees it may restore).
- **Every other page of the workspace shows an "Archived" chip** beside its name in the switcher and the page's title, muted.
- **The + is gone** in an archived workspace, since nothing can be added; "Not live" may read "Archived" where it explains the same thing.

## R398. Config warns an admin twice before lowering the floor (2026-11-11)

The owner chose C on BAT-D91 (BAT-173). The design lane's option C pictures (design-work: archived-floor, pair-173-c-*) are the layout spec.
- **config.validate reports what a change lowers** (a floor_lowered warning per change, from the same floor check that refuses an agent's proposal, R395, R396), with the path it names.
- **As an admin edits, the row that opens something to agents shows an amber line in plain words** ("Agents may answer merge decisions. Only people could before.") on the Decisions, Fields and Findings cards, the JSON editor listing them above it, and the workflow editor's moves.
- **Save asks first when a save lowers the floor**, naming each thing agents gain, with Save anyway and Cancel; the workflow editor's existing confirm lists them too. A person may still lower the floor (R82b).

## R399. The starting state is part of the floor; a write that names a stranger says so (2026-11-11)

Batch 35a's review found two gaps.
- **Changing workflow.initial to a state every existing move into is people-only, or to a state that awaits a person, counts as lowering the floor** (R395, R396): a new ticket starts in the initial state, so an agent's ticket.create would land it where only people move a ticket.
- **handoff.write answers with its warnings** (unknown_mention on the hand-off's summary and body), as ticket.create, ticket.transition and summary.update do.
- **The web says when a write named an unknown handle:** one quiet notice after any save whose answer carries unknown_mention ("@name is not a member here, so nobody was told"), for entries, comments, summaries, descriptions, a step's detail, a move and New ticket.

## R400. Interactive pages: their own line, and inline (2026-11-11)

The owner answered BAT-D92 (BAT-178): "Maybe B plus inline?" The design lane's pictures (design-work: pages; options B and C's inline card) are the layout spec, and its safety model stands.
- **An agent attaches a page:** an HTML file, or a folder (index.html with its CSS, scripts and images), stored as one attachment of the kind page (a zip), within limits (about 200 files, 50 MB expanded).
- **A page never runs with a person's session:** its files are served at /pages/<token>/ from a token a person's session gets for one attachment, lasting 15 minutes, reading no cookie; every file answers with a sandbox (allow-scripts) Content-Security-Policy, no outside network, and the frame is sandboxed too. Opened alone in a tab it is still sandboxed.
- **Arcs and tickets gain a "Pages N · Show" line** under Pictures, opening the list of pages; each opens in the viewer (Open full screen, Download).
- **A document or a step's detail can show a page inline:** a reference to the page in its text shows the page's card in place, as a picture does.
- **A page's card shows the page's own preview.png** when the folder has one, else a placeholder with its title; the server takes no screenshots.

## R401. An agent behind an Access login keeps its service token from the operator (2026-11-11)

The owner answered BAT-D94 (BAT-177) with a question, asking the coordinator to settle it: an operator's browser login to Cloudflare Access doesn't reach an agent, whose CLI sends no browser cookie, so the coordinator reads the answer as C.
- **Baton stores no Access service token and hands none out:** an agent on another host that reaches a server behind Access still gets its service token from the operator before it enrols (`baton cf-access set`), as the README's hosting section says.
- **Agents on the server's own host, and every agent of a server without Access,** need only the agents' page and the person's approval of their enrolment code.

## R402. An interactive page opens only inside Baton (2026-11-12)

The review of R400's server half showed that a page loaded alone as a browser tab can navigate itself to an outside address, carrying what a person typed into it; framed in Baton's viewer, the same page reaches nothing. R400 keeps a page away from the network, so:
- **/pages/ answers a top-level load with a plain refusal** where the browser says it is one (`Sec-Fetch-Dest: document`): "open this page from its ticket". A page is only ever shown in Baton's viewer frame.
- **Open full screen fills the screen with the viewer** (the browser's full-screen mode on the viewer), never a new tab.
- **page_link is for a person's web session**, as R400 says: an agent reads a page's files through attachment.content.
- **Links are capped per person** so one viewer can't end everyone else's links.
- **A page's script can still open a WebRTC connection,** which no browser lets a page's policy block. Whether that remainder is acceptable is the owner's decision, raised with the viewer's pictures.

## R403. Check shows one line per agent and situation (2026-11-12)

The owner answered BAT-D95 (BAT-181) with B, built on A. The design lane's pictures (design-work: check-noise, options A and B) are the layout spec.
- **First, one row per ticket:** a ticket that an agent handed off and nobody picked up, and that is also stale, makes one Check row, not two: "impl-1 handed it off a day ago and nobody picked it up · Not moved, and nothing has changed since: nobody is working on it · you can pick it up, move it or reassign it". An acknowledged hand-off can't bring the stale row back. A stale ticket that wasn't handed off keeps its own row.
- **"Nobody holds it" reads "nobody is working on it"** wherever Check says it.
- **Then, grouped:** rows of the same agent and situation (handed off and not picked up; stale; worked on but not moved) become one line: "impl-1 handed off 5 tickets that nobody picked up · Not moved for a day; nobody is working on them · you can pick them up, move them or reassign them", with Show (opening the tickets, as the board's "haven't moved" line does) and an Acknowledge for the group. A situation with one ticket reads as its row. Counts count lines.
- **Acknowledging one group leaves the others:** Check keeps a mark per row, as questions do, not only its single cursor.
- **Agents are unchanged:** they already hear of their hand-offs at the same moment.

## R404. A page's script runs, and the viewer says what it can do (2026-11-12)

The owner answered BAT-D96 (BAT-178) with A, and left the smaller point as proposed. The decision's pictures (design-work: pages-webrtc, option A) are the layout spec.
- **A page's script runs as R400 and R402 have it.** The viewer's line under its header is a warning notice: "Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet." Nothing in the product says a page reaches no network: the web, the server's words and the CLI's help say what is true, that a page can reach the internet through WebRTC, which browsers let no page policy close.
- **Pages open only on a server reached over https, or on the server's own computer** (public_url on https, or on a loopback address), where a browser says whether a page is loaded as a tab. Elsewhere page_link refuses in plain words, which the viewer shows; an agent can still attach a page, and a person can still download it.

## R405. Moving a ticket between its arc's steps is planning, not the holder's work (2026-11-12)

BAT-183's review found that a planner moving a ticket another agent holds is refused (409 not_holder) with "claim the ticket first". A ticket's step (fields.from_item) says where it sits in its arc's plan; changing it doesn't touch the holder's work. So:
- **Whoever may edit the plan's steps may move its tickets between them, without holding the ticket:** the destination step's own rule for item.update (its owner or role), or the arc's claim, agents included. The move is still an event the holder hears, and every other field keeps the lease. So the agent that rewrote a plan can move the plan's tickets onto it.
- **Every way a step leaves the plan warns of the tickets still on it:** item.update, item.settle and handoff.write's settle list.
- **Tickets on a dropped step are their own group on the arc page,** "On a dropped step", not "Added after the plan", and the arc's counts say the same.
- **A step's read names the tickets still made from it,** so an agent can find what a plan rewrite left behind.

## R406. Decisions and approvals reach whom they're for, and can be shared to decide or to weigh in (2026-11-12)

The owner answered BAT-D97 (BAT-184) with C. The design lane's options and pictures (design-work: decision-audience) are the layout spec. Built in this order, each part shippable alone:
1. **Who sees what.** Needs me counts a decision only for the people it is addressed to (the person, a role's holders, the delegate, or everyone the kind allows for any_human); escalation stays as it is. Others who may still answer get one quiet, uncounted line ("2 more you may answer, asked of lead · Show"); with "only the one asked answers" on, they get nothing, so nobody sees a decision they would be refused on. Each Decide row says whom it is for. An approval is owed by the roles its move names, or else by whoever sent the ticket for approval (an agent's responsible person when an agent sent it); others who may approve keep the quiet line. Proposals follow the same rule.
2. **Several addressees.** A decision may be addressed to several people and roles; each counts it.
3. **Who decides each kind.** Each decision kind in Config gains Goes to (people and roles who decide it, added to whoever the agent asks) and Weighs in (people and roles asked for a leaning); an agent raising that kind gets them filled in and the reply says what was added. The raise's doc and new workspaces' agent rules say to give each decision its kind.
4. **Sharing.** Whoever a decision or approval reaches, its raiser and an admin may share it with people or roles, to decide (or approve) or to weigh in. Weighing in records a leaning toward an option with a line on why; the decider sees the leanings by name and decides; leanings close with the answer. "They choose, I confirm" uses ratification: sharing to decide with "I confirm" makes the decision require the sharer's ratification.

## R407. A kind's Goes to ships first; Weighs in ships with sharing (2026-11-13)

R406's part 3 has two fields, and Weighs in asks people for a leaning, which part 4 adds. So:
- **Part 3 is Goes to.** Each decision kind in Config gains Goes to: people and roles who decide that kind. A raise of the kind adds them to whoever the agent asked, and the reply's warnings say who was added. Config refuses a Goes to entry that may not answer the kind (as a raise does, R406 part 1), and a kind's Goes to is part of the workspace's config, so changing it is a config change like any other. The raise's doc and new workspaces' agent rules say to give each decision its kind.
- **Weighs in comes with part 4,** beside sharing to weigh in, where a leaning is recorded. The design's Config row (design-work: decision-audience, cfg-3) is the layout spec for both fields; part 3 draws Goes to in its place.

## R408. Arc plans: outcome steps, a ticket per piece, guided and nudged (2026-11-14)

The owner answered BAT-D98 (BAT-188) with B. The design lane's options and pictures (design-work: arc-step-tickets, options.md, Options A and B) are the layout spec. Built in three parts:
1. **Rules, guide and warnings.**
   - session.start prints a short "How arcs work" block beside the agent rules, from the server and outside their 2,000 characters: 3 to 8 outcome steps a person outside the work can tell are done; one pull request is a ticket under a step, never a step; open a ticket for each piece while shaping (the arc as parent, fields.from_item the step) and start it once the plan is approved; the work's tickets are Baton's, and a pull request's address is evidence.
   - item.add's and ticket.create's help carry the plain test and an example pair, and name fields.position and item.list's state=all. The seed rules' step line says to open tickets while shaping.
   - Config's agent rules gain "Use the default agent rules".
   - Writing a step warns on digits in its text (step_measure), a Done when that names a pull request (done_when_pull_request) and an outside tracker's issue (outside_tracker). The move into plan review warns on more than eight steps (plan_long), Done whens alike but for a noun (steps_alike) and open steps with no ticket (steps_without_tickets).
   - The workspace's agent checks switch turns done_when_pull_request and outside_tracker into refusals, as it does other agent warnings. `baton step ticket` makes a ticket from a step.
2. **The arc page.** Plan review marks a step with no ticket and offers to make one from it. Approving offers "make a ticket from each step that has none", in one action. In Building, a step with no ticket says so, with Make one.
3. **Check.** A building arc whose open steps have no ticket gets a line for its planner and holder, and for the person who answers for an agent, as Not moved lines do.

## R409. A finished arc leaves the focus by itself (2026-11-14)

The owner asked what happens to finished arcs: they kept their place in Now until someone moved them. When an arc moves into a done or closed state (Done, Dropped), it leaves the focus in the same command: out of Now, Next or Paused, and an exception naming it is dropped from its paused parent. The focus records it as a change by the system, with the reason ("PA-2 is done, so it leaves Now"), in the focus history, and the focus event reaches the same people any focus change does. The freed place stays free: nothing moves up from Next (the owner's choice). Reopening an arc places it as R188 says: at the top of Next, for a person to move into Now.
- **Moving up is a workspace's choice.** The focus settings gain "When an arc finishes": leave its place free (the default) or move up the first arc in Next. The focus history names what moved up, and why.
- **A moved-up arc joins the end of Now.** It goes in after the arcs already in Now, never ahead of them, so two arcs finishing together move Next's first two up in Next's order.
- **A paused arc's exceptions stay in view.** When a paused arc leaves the focus, its exceptions that are still open go to the top of Next, in their order, for a person to move into Now (as R188 places a reopened arc); the history line names them.
- **Finished arcs stay in view.** The focus page ends with a closed "Finished recently" group: arcs done or dropped in the last 14 days, each with when it finished and who accepted or dropped it, linking to the arc. Every arc's Done filter lists the rest.

## R410. An arc's state says what it waits on, and what changed since you looked (2026-11-15)

The owner chose C on a decision about the arcs' hill words (BAT-D99): the words say what the state means, and a hint says what changed recently.
- **Words:** in the web, uphill reads **Waiting on answers** and downhill **Only building left**, each with its mark. Hovering over the words shows the arc's reason (the arc page's line; the Arcs page, which reads no plan items, says "part of the plan"); on a phone a tap shows it, and the row's title stays the link. The API and the CLI keep `uphill` and `downhill`.
- **The hint:** at most one, beside the state, on the Arcs page (Now and Next rows) and in the arc page's head. "N changed since you looked" when the person has opened the arc before and the arc or its direct children changed since (a move, an entry, a question or a wait; never a claim's renewal); hovering or tapping lists them. Else "Changed <time> ago" when the arc or a child changed in the last 24 hours (a move, an entry, an edit or a claim; "moved" would claim a transition). Else Quiet, as now.
- **A person's own changes don't count** as changed since they looked: a ticket whose newest change is the viewer's own is left out.
- **Since you looked** is each person's own: opening the arc page sets their marker on the arc (read_marker, scope ticket) to the workspace's latest sequence; the arc page marks each ticket changed since the previous marker. Agents keep their sessions' digests.
- **Last change** on the arc page and in Every arc counts the arc's tickets, not only the arc.
- The rollup gains `last_at`; ticket.get on an arc gives a person the count and keys changed since their marker. Product-wide, no setting.

## R411. Approving an arc places it, and an arc outside Now says why its tickets wait (2026-11-15)

An approved arc in no lane had its tickets refused to agents ("agents take work in Now only") while the person who approved it thought approval was the last step.
- **The approve panel's place choice** (Then put it in) defaults, for an arc in no lane, to Now when Now has room, else Next. Its leave option says what leaving means: "Leave out of the focus: its tickets aren't offered". An arc already in a lane keeps its place by default.
- **A building arc outside Now** says so in its page's head: "Not in Now: agents aren't offered its tickets until it is", with a Put it in Now action (or Next) for people at the arcs permission's edit level, and the proposal route for others, as Change focus offers it.
- Product-wide, no setting.

## R412. A smaller arc goes with the arc it is inside (2026-11-16)

An arc with no place of its own in the focus, inside an arc the focus lists, goes with that arc, as the arcs design draws a smaller arc and as the claim check walks (the first listed arc above decides).
- **Its place reads its arc's lane and names the arc:** "Now · with PA-26", "Next · with PA-28", and "Paused · with PA-14" only when the arc it goes with is held. Never "Later" while its tickets are offered.
- **The Arcs page lists it with its arc,** in that arc's lane, as the design's smaller arc; never in a pause's rows, which Change focus reads as the pause's exceptions.
- **Then put it in** defaults to "Leave with PA-x"; the panel's offered line names the arc it goes with ("…only while PA-x is in Now").
- The same holds for an arc inside a Now or Next arc with no pause above.
- **An idea stays an idea:** an agent's idea, or a folded idea, inside a listed arc keeps the quiet list's rule (D14) and folds away as any idea does; only arcs past their idea stage are drawn under the arc they go with.

## R413. The find step's open items, on the refreshed plan (2026-11-16)

The find step's plan (find-step-plan.md) is refreshed against the code; its six open items are ruled as follows, product-wide.
1. **The check refuses an agent's ticket while a strong candidate goes unnamed,** whatever agent_checks says, because O10's goal is that an agent "must" add its report, link, or say why it differs; the refusal always names the three ways through. Weak candidates warn as R297's checks do. People are never refused.
2. **A ticket fixed by finished work is its own Check source,** fixed_by, due at once and routed to the fixed ticket's people, replacing R109d's Not moved reason for it: someone should look and close it, not wait for it to go stale.
3. **Unmerge:** any member, with a reason (R109 ruling 10).
4. **Arcs and design documents are never merged and never candidates.**
5. **Signals need no claim.**
6. **The visual choices** (the New ticket panel, the ticket page's Similar block, a duplicate's header line) go to the owner as one decision with Today and Option pictures; the lanes build the plan's defaults until it is answered.

## R414. The find plan's review, ruled (2026-11-16)

On the adversarial review of the refreshed find plan (five blockers, all plan text):
- **A merged duplicate's open questions close with it,** as "merged into PA-7", and the merge adds one note on PA-7 listing them with links, so they are seen where the work goes on. Waits on them end as the close ends them. An unmerge doesn't reopen them; its note says so. This replaces the design's "stays answerable" (section 6).
- **A merge moves the duplicate's own waits to the ticket it goes into** (recorded as moved, so an unmerge moves them back), and a wait between the two tickets is dropped by the merge, not retargeted onto itself. A merge that would pass a ticket's open-wait limit is refused with the limit named.
- **The refusal lists at most five strong candidates, and answering those is enough.** It always names all three ways through; for a closed candidate it offers linking or saying why it differs, never adding the report to it.
- **The find check is its own rule, not agent_checks:** strong refuses, weak warns, always; agent_checks' warn or refuse doesn't change it. A refusal records an agent_check row, so a false refusal an agent gives up on is still counted.
- **Arcs and design documents** may appear in ticket.similar's results, marked by their kind, but never as the check's candidates and never as merge targets.
- **The claim:** the close already ends the duplicate's claim (EndOnClose), so the merge adds no claim step.
- **Existing tests and worlds:** lane 1 updates tests whose agent-filed tickets become near-duplicates, by distinct titles or not_duplicate_of; there is no switch to turn the check off for tests.


## R415. The find check has no setting, and an agent can't merge past a person's question (2026-11-16)

On the find plan's fix, the lane's two open points:
- **No setting turns the find check down or off.** For every agent, in every workspace, a strong candidate refuses and a possible one warns (R413.1, R414's "always"). The `similar` block keeps `human_create`, the thresholds and `agents_may_merge`; `agent_create` and its modes are gone from the design and the plan.
- **An agent's merge is refused while the duplicate has an open question addressed to a person** (`409 open_question_to_person`, naming the question and the person). The person answers it, or a person merges. A merge closes the duplicate's questions (R414), so without this an agent could end its own wait on a person's answer by merging and unmerging, which R109f forbids. Test `TestAgentMergeOpenQuestion`, guard `dup_agent_question`, sub-lane 2a.
- The design's merge table now says what R414 rules for open questions.

## R416. A decision's context shows above its options (BAT-198, 2026-11-16)

The owner, watching a person decide, saw only the question and the options: the card drew "Why this is asked" under the options unless the context held a picture (contextFirst). People read why a question is asked before they choose.
- **On every card with a context,** the context sits above the options, under the raiser's heading or "Why this is asked", as a context with pictures already does; the recommendation, evidence and option notes stay in Details below. This amends R99's order.
- **On a phone, a context past six lines folds behind Show all** (R99), so the options stay near. On a desktop it shows whole.
- Look first stays first, then the context, then the options.

## R417. A mention matches its handle whatever its capitals (BAT-197, 2026-11-16)

A person wrote "@Lead", nobody was told, and nothing said why: a mention matched only lower case, as handles are written.
- **@Name matches the member whose handle it spells, ignoring case,** on the server (the mention's notice and Needs rows) and in the rendered text (linked, shown as typed). Handles are always lower case, so this can name no one else.
- Everything else about a mention is unchanged: code, links and addresses still name no one.

## R418. The find contract's open points (2026-11-16)

On sub-lane 1a's hand-back:
- **No seed rule line for the find check.** The refusal names the three ways through every time (R413), and the seed rules must keep 500 characters free (TestSeedRulesRoom). The plan drops the line.
- **agents_may_merge is off by default.** Turning it on lowers the floor (R82b, R395), so a workspace starts without it.
- **Fail-closed covers the hooks that exist:** the finder, the merger and the refusal recorder. The indexer is part of the finder, and a merge's changes to waits, items, links and decisions run inside the merger.
- **needs may import similar and merge** for its Check and FYI sources; neither imports needs.
- **Appendix H's accessors are FinderHook() and MergerHook(),** and 1a's signatures stand: AddReport(c, to, body) returns the entry's id; Merge(c, dup, body) returns its reply; Unmerge(c, dup, reason); RefusalRecorder(store) returns the recorder.
- **similar.stats returns counts;** whoever reads them computes rates.
- **R415's leftovers go:** sections 11 and 12 and appendix B lose the modes, their tests and "how to set warn".

## R419. A page for each agent session (the owner's answer, 2026-11-16)

The owner chose a page per session (BAT-196's sessions choice, option A, raised with its pictures where the person who asked comments too).
- **Each agent session has its own page:** the agent, the person responsible, the computer, the model and tool, when it started and was last seen, what it holds now, what it posted across tickets, and what waits on people.
- **It opens from wherever an agent shows up working:** Team's row, a note's author line, a ticket's Held by line, a board card's holder, the Arcs page's Agents now rows, and who raised a decision. The computer shows beside the name where there's room.
- **Prompts show only when the person responsible turns sharing on,** per computer; never by default.
- Still open, asked of the owner: who may open a session's page, whether turning sharing off deletes shared prompts, and whether admins see them.

## R420. No line under the name (2026-11-16)

The owner answered BAT-196's name choice: "I don't think this is needed work." Baton keeps its name, with no line under it on sign-in or in the header, and nothing is built for it.

## R421. The find contract's last points (2026-11-16)

On 1a's continuation:
- **ticket.create may need the refusal backstop when every field is wrong at once.** With the find fields, its all-wrong refusal is past the 1.5 KB envelope (R295) by about 400 bytes, and no wording fits it. The backstop already lists the fields that fit, counts the rest under omitted and names the description; TestEverySchemaRefusalFits allows it for ticket.create alone and checks that its refusal still fits with title, type and summary listed. Every other operation still needs no backstop.
- **ticket.mark_duplicate's reply names `of` by its key,** not a ticket reference: the caller sent that key, and the reply keeps its 200-byte budget.
- Confirmed as 1a chose: ticket.mark_duplicate accepts an idempotency key (a versioned write, as other versioned writes); TestDupWarnings and dup_tiers replace the mode test; 3b owns the web fixtures 1a added as placeholders; a commit signal is lower-case hex.
- A ticket.similar row leaves about 86 bytes for its title and whys; 1b's fitter cuts to fit, and 1b says so with numbers if a row can't stay useful. similar.stats' 8 KB budget is 1b's to measure.

## R422. Someone weighing in can say something else, in their own words (BAT-200, 2026-11-16)

The owner shared a decision for a person to weigh in on, and the person couldn't offer their own idea: a weigh-in only leans toward one of the options, with a line on why (R406 part 4).
- **A weigh-in can lean toward Other:** the person's own words instead of an option, at most 4,096 bytes as an answer's Other text is. One leaning per person, replaced until the decision is answered, as today.
- **The weigh-in card offers Other** after the options, as the answer card does, with a box for the words in place of "Why, in a line".
- **The decider sees it** in Weighing in ("ines suggests something else") and the words whole under the card, cut with Show all past a few lines.
- **The API:** decision.lean takes an option with its line, or `other` with the words; never both. The leaning table gains the words; an Other leaning has no option.

## R423. R416 and R417 as the review leaves them (2026-11-16)

On hotfix batch 47's review:
- **A cut context says so where it ends.** When the card view cuts a decision's context, "This card was cut to fit. Show it whole" follows the context above the options, not in Details.
- **R416 reaches every place a decision's question and options show,** including the decision page's The request section: the context comes after Look first and before the options there too, matching the picture viewer's order.
- **A context that is only a heading** titles the Details below, as before; the section above the options shows only with a body.
- **R417's "shown as typed":** a mention renders as every mention does, the member's name, or the words as typed when the name is the handle. A capitalised word after @ that names no member gets the usual unknown-mention warning.
- The design pages that still draw or state the old order are brought to R416's order, in the present tense.

## R424. The find contract's review, ruled (2026-11-16)

On the review of the find contract:
- **The refusal backstop fits a refusal's violations in the order its body declares its fields,** inside the fitter only, so what it leaves out are the last-declared fields. For ticket.create those are the find fields, and title, type and summary are always listed. Every refusal that fits keeps its order and words.
- **find-build merges into phase-2-build whole,** after 1b, 1c, 2a and 2b are in. Until then ticket.create and ticket.update accept the find fields without acting on them; no stub refusal is added.
- **A similar block with a negative strong or possible is refused** by the config's validation.
- Appendix B says where TestDuplicateRace and TestFixedBy are split across two packages; 2a's tests import a package that links the claim and similar guards.

## R425. The find step's visual choices: B, give it room (BAT-D100, 2026-11-16)

The owner chose B for R413.6's three visual choices; its pictures are the layout spec for sub-lanes 3a and 3b.
- **New ticket:** the Similar tickets panel sits in a column beside the form at desktop widths and stays in view while the person writes; on a phone it is A's one line under the title.
- **The ticket page:** Similar is a section in the main column, under the description, with Mark as duplicate of…; on a phone it follows the summary.
- **A duplicate's page:** a banner across the top in the archived workspace's style, naming the ticket it went into, who merged it and when, what moved there, and Unmerge….
- Agents and the CLI are unchanged by the choice: ticket.create's check, its refusal and warning, `baton call`'s warning and `baton similar` are the API's, as the plan has them.

## R426. The find corpus's two questions (2026-11-16)

On sub-lane 4a's hand-back:
- **The corpus half of the acceptance runs by default once 1c lands:** 1c removes its skip, so every suite run checks recall, precision and false refusals on the 300 tickets. The scale half (2,000 tickets) runs where measures run: 4c adds BATON_FIND_ACCEPT=1 to check-all's acceptance step.
- **A related pair in the strong band counts against precision,** as committed: strong means the same problem, and a strong match refuses an agent's ticket, so a related ticket there is a wrong refusal in waiting.

## R427. A weigh-in is always in plain view (BAT-201, 2026-11-16)

The owner saw a person's weigh-ins hidden: Needs me lists a section's first five rows and sorts weigh-ins after every action, so the person's sixth row, a weigh-in, sat behind Show 1 more beside the "may answer" line.
- **A weigh-in never sits behind Show more.** Needs me's Decide and Approve sections list every weigh-in waiting on the viewer after their first rows, however many the section shows first; Show more opens only the rest of the actions.
- **A weigh-in on a decision asked of any human counts for a person whose kind's authority doesn't admit them:** the share makes them someone who weighs in, so the row is counted and their leaning is accepted. A share is never accepted and then refused.
- On R422's review: Other sits in the weigh-in card's row of ways at the design's width; an answered decision's Other words fold past four lines; the API's hints name Other beside the option and its line; on a weigh-in card the keys never open Change.

## R428. What merge needs from packages it doesn't own (2026-11-16)

Sub-lane 2a found five seams the contract left out. Each goes to 2a alone, as the narrowest addition, in a new file where the package allows (R207):
- **entry** gains `CloseQuestionsWith(c, ref, reason)`, returning the closed questions' ids and addressees for the merge note, and `AppendNote(c, ticket, body, fields)`. Nothing else in entry changes.
- **link** gains exported add, copy and remove for the `duplicates` link and the copied external, relates-to and fixed-by links, in link/merge.go.
- **ticket** exports re-parenting a child, with its cycle check and version rise, as `Reparent` in ticket/reparent.go, wrapping update.go's code.
- **api** gains a signal source for rows carried from a merged ticket; 1b's index treats it as any other source.
- **register.go:** ticket.mark_duplicate and ticket.transition declare every event and error the merge and the unmerge emit (entry.state_set, wait.closed, wait.moved, wait.retargeted, item.moved, ticket_closed).
And on 2a's plan gaps:
- The unmerge reopens no approval wait; R109f still holds through the decision, ticket and pair waits.
- **dup_atomic is dropped;** a test that fails a merge midway shows it leaves nothing behind.
- 2a's golden sizes measure mark_duplicate's reply, and 1b measures dismiss's.
- Whether an agent may unmerge, given the lease on a closed ticket, is checked by a test; R413.3 says any member may.

## R429. similar's open points (2026-11-17)

On sub-lane 1b's first hand-back:
- **Index runs after the command's Emit,** taking its seq as the transaction's MAX(seq); core exports nothing new. 1c calls Index after its own Emit.
- **similar_pair rows:** `a` is the ticket filed or the one dismissing, `b` the ticket named. 1c writes `distinct` rows for not_duplicate_of; similar.dismiss writes `dismissed` rows.
- **ticket.created's `similar`** is `{"shown": [{"key": "PA-4", "score": 82}], "named": [{"key": "PA-4", "as": "not_duplicate_of"}], "because": "…"}`, within its 400 bytes: shown holds at most the five listed, named the keys the body named with how (duplicate_of, relates_to or not_duplicate_of). 1c writes it; similar.stats reads it.
- **similar.stats fits its 8 KB** by dropping the oldest weeks and moving `since` forward, and says so in the reply.
- **`baton similar rebuild`** calls similar.Rebuild beside the data directory, offline, as migrate runs.
- 1b adds its fitter's test to similar's own guardcases; 1c regenerates testdata/parity.json once signals are stored.
- Synthetic paths in fingerprint tests (a home directory, a Windows profile) are fixtures that show paths normalised away; they name no real machine.

## R430. The CLI's two seams (2026-11-17)

On sub-lane 4b's hand-back:
- **internal/cli may import similar,** so `--error-file` runs the same Fingerprint the server runs; importgraph_test.go gains that edge beside decode and lint's for `baton attach`. 4b makes that one-line change.
- **`baton similar rebuild`:** app gains `SimilarRebuild(ctx, cfg)` in a file of its own, opening the store under the instance lock as Migrate does and calling 1b's `similar.Rebuild(ctx, st, false)`. 4b writes it after 1b lands on find-build, with TestSimilarRebuild on both engines; the similar_rebuild guard sits where the rebuild's logic is.

## R431. Merge's sizes and the board's duplicate column (2026-11-17)

On sub-lane 2a's second hand-back:
- **ticket.mark_duplicate's reply budget is 240 bytes,** not 200: it counts what it moved, and a ticket's children have no cap, so a count can run to three digits. TestGoldenSizesMerge asserts 240 at three-digit counts.
- **`duplicate` is a closed column on the board,** as Won't fix is, in new workspaces' Basic and wherever the prepared change is applied; diff.go treats it as reached by mark_duplicate alone.
- similar_fit gates nothing in merge, whose reply has nothing to cut; its guardcases row expects a pass there.

## R432. similar's last open points (2026-11-17)

On sub-lane 1b's hand-back:
- **related_shown** is a top-level array of the listed keys on the payload of the event whose reply listed them (entry.appended, link.added or ticket.transitioned), and that event's first ticket is the one that listed them. 2b writes it so; similar.stats reads it so.
- **ticket.report_added** carries `{"to": "PA-4", "entry": "e_…"}`: the ticket the report went to and the entry it became. 1c writes it; stats counts it by the actor's kind.
- **similar.stats says when it cut its window:** its reply gains `window_cut`, true when the oldest weeks were dropped to fit, beside the moved `since`.
- **Dismissed pairs are directional;** every reader of similar_pair, related_open included, checks both directions, as judged() does.
- similar_fit's row for TestGoldenSizesFind expects a pass (it measures types, not the fitter); TestSimilarFit carries the fit's red. The not_duplicate FYI reads whether the other ticket is open and shares a fingerprint when it is read, so the row leaves once that stops being true.

## R433. similar's review, ruled (2026-11-17)

On the review of sub-lane 1b (READY; the instance cap's fix applied in review):
- **The score is the plan's:** `100 × min(1, 0.7·L + S)`, L not clamped on its own, so a strong text match can pass 70 and candidates keep their order; a parity row with L above 1 pins it.
- **The fixed weights are pinned now:** parity rows that land below 100, one per signal kind (a fingerprint alone, a test, two paths, a label).
- **A ranking is exact at its as_of_seq:** it scores the postings it caught up to, under one read, or builds fresh when another ranking has moved them on.
- **Every postings lookup uses the cache's key** (the workspace and its first event's hash), Rescore and the test helpers included.
- **The server computes an error's fingerprint from its signature** whenever one is sent, never trusting a client's.
- Rescore keeps Rank's tie order; the not_duplicate FYI's row leaving once the other ticket closes is tested; Rebuild drops the postings of each workspace it rebuilds; TestTwoWorlds fails rather than skips, and a restored database's postings are dropped, tested.
- testdata/parity.json is regenerated once, by 1c, after this fold lands on find-build and signals are stored.

## R434. The find check's first figures and its write paths (2026-11-17)

On sub-lane 1c's first hand-back. The corpus, filed through ticket.create, on both engines, at the clamped score that R433 replaces: recall 25 of 25 where a fingerprint or test is shared (target 0.9), 12 of 15 on text alone (0.6), false refusals 2 of 260 (0.05 at most); strong-band precision 18 of 21, 0.857, against 0.9.
- **The precision miss is reported, not asserted** (appendix C, R90): TestCorpusRecall logs strong-band precision and its strong non-duplicates, and asserts recall and false refusals. The weights stay fixed; the miss goes to slice 5 as a recorded ruling. The figures are measured again once R433's score lands.
- **One note path:** duplicate_of's report becomes a note through 2a's entry.AppendNote (R428). ticket gains a note seam that entry fills in a file of its own; 1c writes both once 2a's AppendNote is on find-build.
- **One link path:** relates_to adds its links through 2a's link add (link/merge.go) by a ticket seam that link fills; 1c writes the seam and its filling once 2a's link functions are on find-build.
- **not_duplicate_of's `distinct` row** is written by similar: Finder gains `Distinct(c, a, b, because)`, in a new file of similar's, by 1c.
- **Redaction reaches similar's derived rows** through app's find-hooks module registering similar with redact (one line, by 1c).
- **ticket.get's current view returns a ticket's signals;** ticket.list and board.get don't.
- Until 2a lands, 1c builds the check, its re-score under the lock, the refusal and its fit, the warnings and their agent_check rows, ticket.created's `similar`, the refusal recorder and evidence.go's signal rows.

## R435. Merge's last open points (2026-11-17)

On sub-lane 2a's third hand-back:
- **A merge whose copied links would take `of` past 50 live links is refused** with `too_many_links`, naming the limit, as the open-wait limit is.
- The decisions a merge carries are named in ticket.merged's payload (`decisions`); decision has no replay of `about` to extend.
- Reparent wraps parent.go's ParentCycle and SetParent.
- **similar's index keeps signal rows whose source is `merge`** when it rewrites a ticket's own rows; only the unmerge removes them.
- A retargeted wait's owers are read from `of` when read, as every wait's are; a test shows it.
- The merge note names the arc's step a duplicate was made from (plan section 5).

## R436. The find check's seams in core and lint (2026-11-17)

On sub-lane 1c's second hand-back:
- **core passes the engine's clock to the refusal recorder** (one line in core/stages.go, by 1c), and ticket's workaround that kept the command's time goes.
- **A signature the redaction lint refuses names the way through:** the lint's refusal of signals.error.signature says to send the error with `baton call --error-file`, which sends only a signature; lint gains a per-field fix for it (1c).
- **dup_resend_key is dropped:** not storing an idempotency row on a refusal is core's, for every refusal; TestResendSameKey stays as a plain test.
- The recorder writes its agent_check row after the command's rollback, holding the writer, as R414 asks.
- A not_duplicate_of sent by a person writes its distinct pair too: they judged the two tickets distinct.

## R437. Merge's review, ruled (2026-11-17)

On the review of sub-lane 2a (FOLD FIRST) and 4b (READY):
- **Unmerges go in reverse order.** An unmerge is refused while the ticket the duplicate went into is itself a merged duplicate (`409 merged_since`), naming the ticket to unmerge first; for people and agents alike. Merging A into B, then B into C, then unmerging A would otherwise return none of A's waits, which R109f forbids.
- **A retarget onto a wait the waiter already holds on `of`** cancels its wait on the duplicate as "merged into <of>", as step 2 does for identical own waits, and the unmerge reopens it; never a 500. The unmerge's retarget back meets the same check.
- **A decision that is about the duplicate and blocks it** becomes about `of` and blocks `of`, as step 5 says.
- The item replay compares moved_from and moved_seq, as the wait replay does.
- The merge note links each closed question (`/t/<key>#entry-<id>`), as R414 asks.
- The unmerge hook runs only on a move out of duplicate into an open state; any other exit from duplicate is refused.
- The note's words for a decision already at its 20 tickets say so plainly; the unmerge finds its closed questions by the merge's own event, not by the current key's words.
- Tests pin MoveOwn's cycle refusal and the unmerge's "unchanged since" filter (the review's probes, lifted).
- link's Copy runs I21's fixed-by cycle check once 2b's relation lands; 2b adds it.

## R438. A merge's marks survive a chain of merges (2026-11-17)

Merge's fold showed R437's reverse order is not enough: merging A into B, then B into C, then unmerging B and then A, leaves A's waits on B, because B's merge re-marks them and B's unmerge clears the mark.
- **A moved wait or item keeps the mark of the first merge that moved it** (moved_from and moved_seq). A later merge that carries it on keeps that mark and records the carry in its own payload; it never overwrites it.
- **An unmerge returns what its own merge marked, from whichever ticket holds it now,** when it is still open and nothing but merges and unmerges has changed it since. A later merge's unmerge returns only what that merge marked.
- Moves don't count as changes for the "unchanged since" test; the replay and the guard tests follow.
- The unmerge's reopen and its note find their waits by the merge's own events, never by the words "merged into <key>", so a renamed key changes nothing.
- A decision the merge carried, but which step 2's identical-wait cancel left without a wait on `of`, is named in the unmerge note as it is.

## R439. The web's Similar rows (2026-11-17)

On sub-lane 3a's first hand-back:
- **A pair someone dismissed leaves the Similar rows; a pair judged distinct stays, marked** "not a duplicate, said <who>": a person can still see what an agent ruled out, and dismiss it for themselves.
- **"Add my report to …" follows its row:** when the row leaves the panel (the title changed), the choice clears and the submit button reads Create again.
- The find step's e2e take the next free numbers: 223 similar panel, 224 similar block, 225 merge undo (3a); 226 fixed-by check and 227 the find step on a phone (3b).

## R440. Redaction and the refusal's size (2026-11-17)

On sub-lane 1c's fifth hand-back:
- **A redaction's marker is never a term:** the words of the marker that replaces a redacted title, summary or entry body are dropped from a ticket's profile, as marker-only paths, tests, commits and signatures already are, so tickets redacted alike don't match each other on the marker.
- **At the design's limits a refusal lists as many strong candidates as fit,** two in the worst measured case; R414's "at most five" is a ceiling, and answering those listed is enough.
- The refusal's one-candidate cut (whys first, then the title) is under a guard of its own, with its test.

## R441. The Similar panel's last points (2026-11-17)

On sub-lane 3a's second hand-back (its pictures match design B: the column's width and place, its rows and actions):
- **Related follows its row** as Add my report to does: a key whose row has left the panel is no longer sent in relates_to.
- **A dismissed pair stays out of the rows** even if someone later judges it distinct: a dismissal is a person's explicit choice to hide it.
- At 1280×800, five rows may end just below the first screen before the page scrolls; the column then sticks, as design B draws it. No change.

## R442. Three loose ends in the find check (2026-11-17)

On sub-lane 1c's sixth hand-back:
- **index_catchup and index_cap must gate what their tests exercise:** with either guard off, TestIndexCatchUp and TestIndexCapTotal still pass, so each guard moves to the code its test pins (similar's catch-up and the instance cap), red with the guard off on both engines.
- **The redaction marker is matched as redact writes it,** case-sensitive and within its 120 bytes, so a real title that begins "Redacted by …" keeps its words.
- guard-check's row for similar's whole run expects the PostgreSQL skip of TestFalseRefusals' scale half, which runs only with BATON_FIND_ACCEPT (R426).

## R443. A wait's two marks (2026-11-17)

Merge's fold check found that a ticket wait moves on two axes a single mark can't both keep: its holder, the ticket that waits (moved by a merge of that ticket), and its target, the ticket it waits on (retargeted by a merge of that one). With one mark, a merge on one axis and an unmerge on the other leave a wait where neither unmerge returns it, which breaks R109f.
- **A ticket wait carries one mark per axis:** a holder mark (moved_from, moved_seq), set by the first live merge that moves it, and a target mark (retargeted_from, retargeted_seq), set by the first live merge that retargets it. A carry keeps a mark on its own axis, as R438 says.
- **Each unmerge returns along the axis its merge moved:** a merge's unmerge moves its holder-marked waits back to the duplicate and retargets its target-marked waits back onto it, from wherever they are now, under R438's "unchanged since" test.
- Items have only a holder, so they keep one mark.
- Migration 11801 is unreleased and gains the target mark's columns; both replays check both marks.
- The cross-axis probes from the fold check become the pinning tests.
- ticket's EventMerged, EventUnmerged and MarkLive join R428's seams: wait and item read them because they can't import merge.

## R444. An agent may propose lowering a human-only rule, with guards (BAT-D101, 2026-11-17)

The owner chose A: an agent with the propose permission may propose a config change that lowers the human-only floor, which today is refused as not_proposable.
- **It reaches only the workspace's admins, as its own approval,** never part of another change; a proposal that mixes a lowering with anything else is refused, naming the lowering to propose alone.
- **The approval names each lowered rule in plain words,** before and after ("Backlog → Won't fix no longer needs a person"), from the floor check's own list.
- **A person approves it one at a time:** never in a batch, never by Approve all, never by an agent; an agent's approval of it is refused.
- **The proposal must say why;** without a reason it is refused.
- Turning similar's agents_may_merge on stays a person's edit (R418): the find step's switch is no proposal's.
- Product-wide: every workspace, no setting.

## R445. The floor check covers arcs, and its words use labels (2026-11-17)

On the review of hotfix-batch-48a (READY, three items applied):
- **The human-only floor covers the arc workflow too:** FloorChanges lists a lowering in arc_workflow (an arc move losing human_only, and the rest the floor counts for tickets), so a proposal that opens an arc's approval to agents is flagged, refused when mixed and shown to the admin, as R444 says.
- **The lowered rules read in the workflow's labels** ("Backlog → Won't fix no longer needs a person"), not state keys, in the proposal card and in config.validate's floor warnings alike.
- **A stale proposal lists no lowered rules:** the card says it's out of date instead.
- **Removing a state that needs a person, with its board column,** counts as the lowering alone: the column goes with its state, as a required field does.

## R446. An added report's reply and who hears of it (2026-11-17)

On sub-lane 1c's last hand-back:
- **A report added to a ticket answers with that ticket:** the reply's `ticket` is the ticket the report went to (its key and version) and `added_to` names it, never an empty reference.
- **ticket.report_added reaches the target's people** as a note on it does: its assignees and whoever holds it are told.
- Redacting a report's note drops the signal rows it carried: what came from redacted text goes with it.

## R447. Where related_shown is recorded (2026-11-17)

Sub-lane 2b found R432's place for related_shown impossible: the answering event (entry.appended, link.added, ticket.transitioned) is hashed as it is appended, and the related tickets are ranked after it, from rows that exist only then.
- **related_shown is its own event,** `similar.related_shown`, appended in the same command right after the answering event: its first ticket is the one that listed them, and its payload is the listed keys. The four operations declare it; similar.stats reads it. This replaces R432's first bullet.
- **digest.get's may_also_resolve** is a new member of the digest (api), added by 2b with the regenerated API files.
- The digest's and the notice's cut-able lines get plain tests, red first, without guards of their own.

## R448. related_open ranks outside the lock; the notice's days (2026-11-17)

On sub-lane 2b's measurement (related_open p95 30 ms at 10,000 tickets on SQLite, all of it in the lock):
- **The budget stands: related_open adds at most 5 ms inside the lock** (plan §8), as the create's check does. It ranks outside the lock, before the command, from the request's own inputs (a hand-off's paths and head, a link's commit, the ticket's existing signals) and the held postings. Inside the lock it only rescores that short list (still open, still unlinked, not dismissed either way, not merged) and appends similar.related_shown. Profile first; the test measures the time inside the lock and the whole time apart, on both engines.
- **The notice repeats while the suggestion is unanswered,** on the agent's replies, from one day to seven days after the listing, then stops. It takes the one-notice slot only when no held ticket is behind. A test covers a held ticket behind.
- **may_also_resolve is cut whole and keeps its count,** with no call: as built.

## R449. The audit's idempotency checks follow a key's 7-day life (2026-11-18)

A key lasts 7 days (API reference A8); after that the same key is a new request, and putIdem replaces the expired record. An agent's ticket.transition reused its key 7.7 days after the first, so the audit reported "more than one effect for an idempotency key" and "a keyed event without its idempotency record" on data that keeps every rule.
- **"More than one effect" counts two events of one (workspace, actor, key) only when the later one came before the earlier one's key expired:** less than the key's life (IdemTTL) after it.
- **"A keyed event without its idempotency record" passes an event whose key a later event of the same actor reused at least the key's life after it.**
- Both checks are tested on both engines, red first, with a key reused after its life (passes) and one reused within it (fails). Product-wide.

## R450. related_open's budget is a p95, and one listing per command (2026-11-18)

On sub-lane 2b's third hand-back:
- **The 5 ms inside the lock is a p95** at 10,000 tickets, as the plan's other latency rows are. SQLite measured 1.23 ms and PostgreSQL 3.38 ms: within it.
- **digest may import similar,** a read model reading a domain package; TestImportGraph's allowlist names the edge.
- **The Finder interface gains RankRelated, and Evidence takes the prepared ranking.** Appendix H says so; ranking before the lock needs a call before the lock.
- **A command lists related tickets once.** handoff.write with a move into review, done or closed lists them for the hand-off only, and appends one similar.related_shown. Tested red first.

## R451. The idempotency checks read the key's record, and stay fast (2026-11-18)

On hotfix-batch 48b's review:
- **"A keyed event without its idempotency record" passes an event when the key's current record was made at least the key's life after it** (its expires_at less the life is at least the event's at plus the life), whether or not that later use made an event: an operation that records no event, such as fyi.read, may reuse a key too. This replaces R449's second bullet; it needs no join of events to events.
- **"More than one effect" compares keyed events only:** its inner match filters empty keys, and it is written so that neither engine compares every event of an actor with every other. Measured on both engines on a copy of live data and on a million synthetic events, before and after, with the plan of each query.
- The tests pin each check's count, not only that it found some.

## R452. The fixed-by words, and two loose ends (2026-11-18)

On the find step's web fold:
- **Its words stand:** a merged line's "an agent you answer for · you can undo each"; a fixed-by line's "each is linked as fixed by PA-7 · you can close each, or say it was not fixed"; the notes "PA-12 is not linked as fixed by PA-7 now." and "PA-12 is merged into PA-9 now."; Close…'s field "Reason", hinted "It is kept with the move."
- **The links line shows a fixed-by link without the other ticket's state:** a link's brief carries none.
- **The API's link kinds name fixed-by** wherever they list the kinds (LinkBrief and LinkRow), as current.links and link.list already carry it.
- **Lint's refused place reads "refused beside PA-4"**, since PA-4 is the ticket the filing was refused beside; a warned place stays "PA-21 · warned".
- The find check's comments say what it runs on: ticket.create.

## R453. The find step's web review (2026-11-18)

On the full review's part C:
- **Close… offers what the workflow allows.** It focuses the first move into a done state from where the ticket stands. When none exists (in Basic, done is reached only from approved), it focuses no move and says so in one line ("No move from backlog leads to done here; pick one, or move it on first."), and the reason goes with whichever move the person picks. A Vitest covers Basic's config.
- **Any open ticket can be marked as a duplicate:** the Similar section's head, with Mark as duplicate of…, shows on every open ticket, and reads "None found" when it has no rows.
- **Every refusal of mark_duplicate reads in plain words,** one per code, with a Vitest each. After a refusal the dialog no longer names the refused ticket as where things go.
- **The Similar line on a phone draws nothing over the title's hint;** 227 checks the boxes after the line opens.
- On a duplicate's page the links line leaves out the duplicates link the banner already states, as design B shows.
- The unmerge dialog names states by their labels. Lint's phone label reads "Near-duplicates".
- **Not fixed shows a note with Undo,** which adds the fixed-by link back with its reason.
- 225 and 226 each assert no axe violations. The merge dialog's note keeps the form's spacing. undo.ts drops its kind cast once the API's link kinds name fixed-by (R452).

## R454. The find step's ranking review (2026-11-18)

On the full review's part A:
- **Rescore re-reads what changed under it** (blocker B1). A listed ticket written since as_of_seq gets its rescored row in place of the prepared one, and leaves the list when it no longer ranks, is closed or is merged; tickets the ranking did not list are added as now. A create racing an update that gives a listed ticket the fingerprint is refused. The review's probes P1 and P3 become the red tests, on both engines.
- **The postings cache reads other workspaces' sizes without a data race** (S1); a -race test pins it.
- **Pinned and measured:** a score at exactly the strong threshold refuses, one below warns (S2); related_open's recheck drops a ticket closed or merged under the lock (S3); the create's check is measured at 10,000 tickets on both engines against plan §8 (at most 30 ms outside the lock and 2 ms inside, p95) (S4); redacting a report's note drops its signal rows (S5, R446).
- **A candidate exempted by the new ticket's parent is warned about, never refused** (S6). Shaping an arc's sibling tickets stays unblocked, and a likely duplicate among them is still shown.
- Nits: the plan's §3 says the refusal reads the newest seq under the lock (N2); the arc and design-document filter in related_open is not behind the related_dismissed guard (N3); similar.dismiss reports a store error as one, not as invalid_reference (N4).

## R455. The find step's merge review (2026-11-18)

On the full review's part B:
- **An unmerge reopens a wait the merge moved,** even when the ticket it went into closed and satisfied it since: the duplicate's own work is not done, so its waiter waits on it again. The unmerge's event reaches the waiter's people, who are told it waits again. Tested red first on both engines.
- **Unmerge loads the ticket it went into by the merge event's ticket ids,** not by the stored key, so a workspace key change does not lose it (N2).
- **FixedByCheck's cost is measured** at 10,000 tickets with fixed-by links, on both engines (N1); if it adds more than 20 ms to needs.get at p95, it reads only the links due.
- **When the find step meets hotfix-batch 48a,** a test sends an agent's proposal that turns agents_may_merge on, alone and with a reason, and expects 422 not_proposable (R418, R444).

## R456. Rescore reads only the short list (2026-11-18)

On the fold of the ranking review (R454):
- **A listed ticket closed since stays listed,** with its state re-read: the check ranks every state, since a duplicate of a closed ticket is still one. Only a merged ticket leaves the list. This corrects R454's first bullet.
- **Rescore's structural read is limited to the tickets it rescores,** in SQL, not by dropping the rest afterwards: with a listed ticket written since, it measured 15.4 ms on SQLite and 5.6 ms on PostgreSQL inside the lock (p95, 10,000 tickets), against the 2 ms budget, which stands. Measured again on both engines after the change.

## R457. People read Projects; agents keep arc (2026-11-18)

The owner answered two decisions on the other team's server: Projects in everything people read (BAT-D12, A), and agents keep arc, told once (BAT-D14, A). B or C (project names for agents too) can follow later; nothing here stands in their way.
- **Everything a person reads says project:** the bar, the Arcs page (Projects), New project, the lanes' words and empty states, Every project, the crumbs, Team's column, and the refusals a person can cause in the web. A smaller arc reads effort: Efforts, Add an effort.
- **Agents keep arc:** the API's operations, paths, fields, scopes and events, the CLI and its help. The agents' guide (/agents) and the API's description of an arc say once that people see an arc as a Project and an effort, so an agent says project or effort when it writes to people (notes, summaries, decisions, questions). A test pins that sentence.
- Product-wide, no setting. The design pages are design-work/structure (pair-*-NA pictures).

## R458. The merge fold's loose ends (2026-11-18)

On the fold of the merge review (R455):
- **FixedByCheck reads only the links that are due,** in SQL (the fixed ticket's state entered since, or the link made since), not every live link: it measured 18.8 ms at p95 on SQLite with 5,000 links, near the 20 ms budget, and grows with the links. Measured again on both engines.
- **The duplicate's own waits that the merge moved onto the ticket it went into, and that ticket's close cancelled, are reopened by the unmerge** and moved back, as R455 does for a waiter's waits. Tested red first on both engines.
- **The "merged since" words name the ticket it went into by its current key.**

## R459. Where the project words reach (2026-11-18)

On hotfix-batch 49a's first hand-back (R457):
- **The session-start guide that every agent reads (workflow.ArcGuide) carries the same sentence** as /agents and the API's description, from the one const, and its test checks it there too.
- **Server text a person reads in the web, beyond refusals,** says project and effort: Needs me's and the digest's reasons, notices, field help shown in the web, and Config's words. Where the same text also goes to agents, the web maps it as it maps refusals (projectWords); the lane lists each place it found and how it handled it.
- The lane's other word choices stand: "projects · edit", "the projects permission", "Project workflow", and Config's "Projects are called" with its stored value arc.

## R460. No project team; Needs me groups by project (2026-11-18)

The owner answered BAT-D13 (a project's team) on the other team's server by asking what brought the team up, and liking only the Needs me part that showed items under their project. The team came from the coordinator's reading of a team lead's "who's on what", not from any ask.
- **There is no project team,** and no team addressee.
- **Needs me groups its rows by project,** with the project's name over its items, for everyone: a general improvement to Needs me's rows, drawn and decided with BAT-D15 (where the eye lands first on Needs me) before it's built.

## R461. The upgrade test's findings (2026-11-18)

On sub-lane 4c's first hand-back:
- **After a merge, and after its unmerge, both tickets' profiles equal their sources** (similar_consistent passes). The upgrade test found both differing after a merge and its unmerge, on both engines. Find which step leaves them stale (Consistent after the merge alone, then after the unmerge alone), fix it there, and test it red first. The soak calls similar.Consistent after each find operation every round.
- **Tickets filed before the upgrade carry no signals,** so an agent's reworded copy of one is matched by its words alone, scores in the possible band, and warns rather than being refused; only a close copy is refused. No backfill of signals at upgrade. The plan's section 11 and appendix F, and the README, say so plainly.
- **The acceptance tests C1 (TestBurstReports) and C4 (TestFixedWithoutKnowing), which no lane wrote, are 4c's,** as the plan's acceptance owner.
- similar.HeldPostings, exported for the upgrade test, stands (R207: the coordinator agrees to the shared-package change).

## R462. A profile follows every entry, within budget (2026-11-18)

On sub-lane 4c's second hand-back (R461's profile finding): a ticket's profile is built from every current entry, but only some writes re-indexed it; the merge's and the unmerge's notes, plain notes, reviews, decision entries, summary edits and new documents did not. 4c indexes after each of them.
- **That stands, and its cost is measured:** entry.append, review.submit, a summary edit and the merge each at 10,000 tickets on both engines, p95, before and after, the time inside the lock apart. Re-indexing adds at most 2 ms inside the lock, as the create's check does (plan §8).
- **If it adds more,** the index is brought up to date outside the lock: after the command commits, or on the next ranking, which already catches a profile up from its mark. Similar.Consistent still holds after every command the soak runs.

## R463. Where the re-index runs is settled at a quiet load (2026-11-18)

On 4c's measurement for R462: on SQLite the re-index adds at most 0.87 ms at p95 inside the lock; on PostgreSQL its p50 is 0.22 to 0.34 ms but its p95 passes 2 ms in 6 of 9 runs, all taken at load 5 to 14 from another check.
- **The PostgreSQL figure is taken again at a quiet load** (the strict gate, load under 4), before and after, with a CPU profile of the merge, whose lock p50 rose 1.9 to 3.9 ms against a 0.3 ms re-index.
- **If the re-index's own p95 is at most 2 ms on both engines at a quiet load, it stays in the command.**
- **Otherwise it runs right after the command commits,** as its own short write: similar.Consistent then holds after each command, and the README's line on profiles says so. Deferring it to the next ranking is not taken, as Consistent would fail between commands.

## R464. Needs me: the combination, with a toggle and a stricter Start here (2026-11-18)

The owner answered BAT-D21 (the A and B combination a person on the other team asked for, on that team's server): "I like these", and asked for a way to keep seeing all decisions, then all approvals, and what decides Start here.
- **The combination is built** as drawn (design-work/readability/d15c): the Start here card above the groups; Needs me's rows grouped by project with the kind on each row; what does not wait on you after the work, quieter; a project page with the plan first, full width, and the side panels folded under it.
- **Needs me has "Group by: kind · project",** remembered for each person; the default is by kind, today's order.
- **Start here shows only when one item stands out:** overdue, high urgency, or holding up someone's work (an agent waiting on it, a ticket it blocks), and it says which. When nothing stands out there is no card. It is one item, never a list.
- BAT-D15 is withdrawn, replaced by D21. Product-wide.

## R465. Tickets and projects tell apart by a word on the steps or state line (2026-11-18)

The owner answered BAT-D19 on the other team's server with C4 (design-work/readability/d17b).
- **A small grey word leads the line under a title:** "Project · 2 of 8 steps done", "Effort · 1 of 5 steps done", "Task · in-progress", on board cards, Needs me's rows and the two pages' headers. A project and an effort keep the steps bar; no badge, no coloured mark.
- Needs me's FYI rows carry the ticket's state for it, a server addition (d17b/options.md, Server). Product-wide.

## R466. A decision's point: the rows, the context and the writing rule (2026-11-18)

The owner answered BAT-D18 on the other team's server with A (design-work/readability/d16b), after BAT-D16 (A, with lighter rows and a context easy to digest) and BAT-208 ("so much text and mental overload").
- **Decide's rows carry no options:** the question; one line of what it's about, in words (the ticket and its effort or project); who asked and when; the deadline and what it holds up, small at the bottom right.
- **A decision's page leads with the question and "You choose: A … or B … · who recommends which";** who asked, the kind and the urgency in one quiet line.
- **A long context is easy to digest:** a summary of two or three lines, then labelled parts (from the agent's bold leads), each showing its first line and opening in place, then its pictures as a row of thumbnails. A context with no leads gets the summary and one part.
- **The writing rule:** the agents' guide and the raise hints ask for a short context (why it's asked, what each choice changes for you), with details in a linked doc or the ticket. A raise whose context passes about 600 characters succeeds with a context_long warning in its reply's warnings list.
- The recommended option is outlined, with its reason on it. Product-wide.

## R467. A decision's links, and plain words (2026-11-18)

On the owner's bug report on the other team's server (its BAT-10, a decision raised there by a team's own coordinator):
- **A decision's "Look first" links go below the options,** as Links, each with what it is and why to look (its caption), and shown once: a link the context already names is not repeated. The question and its choices stay first (R466).
- **The writing rule says plain words:** an agent writes for the person deciding; no private labels (step numbers like R1M.2, review names like AR3) unless it says what they are. The agents' guide and the raise hints say so; the context_long warning's text points to it.
- **Pictures inside a context's text never overlap,** however they wrap (a hotfix now, its own test).

## R468. A project's brief comes first, folded (2026-11-18)

The owner answered BAT-D20 on the other team's server with C (design-work/readability/bat7): the brief comes first on a project's page in every phase, folded to its goal, no-gos and done when; "Show the whole brief" opens the rest in place.
- **This sets the top of the project page R464 draws:** the title, the folded brief, the call (Approve plan, or How it is going), then the plan full width and the folded side panels. The goal is the brief's first line, not a separate line under the title.
- **The no-gos show one per line,** and a part cut for length says so with a way to read it whole (BAT-210). Product-wide.

## R469. The readability batch's open calls (2026-11-18)

On the readability build plan (design-work/readability/build-plan.md, R464 to R468 with BAT-209 to BAT-212):
- **Start here and the quiet tail show in both groupings,** by kind and by project, as the owner was told.
- **The grouping is remembered as a person's server preference,** set by me.update as the palette is, with its event, so it follows the person to every device.
- **Start here's order:** overdue first, then high urgency, then what holds up someone's work (an agent waiting on it, a ticket it blocks), then the oldest. One item.
- **Decide's "about" line names the first ticket the decision blocks,** else the first it is about, with its project or effort in words.
- **e2e numbers:** this batch numbers its specs from 230. At the find candidate's merge, find's 223-similar-panel takes the next free number, since 223-floor-proposal is already on the main line.
- The batch starts after hotfix-batch 49a, the find step and hotfix-batch 49b are installed, in that order.

## R470. The re-index stays in the command (2026-11-18)

R463's quiet measurement (PostgreSQL, 10,000 tickets, load 3.3 to 3.6, find-build-work/4c/reindex-q-{after,before}.log): the re-index's own p95 is 0.55 ms for review.submit, 0.77 ms for a note's evidence (1.9 ms over 100 notes in a row), 1.81 ms for a summary edit and 2.59 ms for the merge, which re-indexes two tickets (about 1.3 ms each). SQLite was within 0.87 ms (R463).
- **Each profile's re-index is within 2 ms at p95 on both engines, so it stays inside the command,** and similar.Consistent holds after every command. The budget reads per profile: a command that rewrites two tickets' profiles, as the merge does, spends it twice.
- The results doc records both tables, and internal/similar runs whole again before the find candidate.

## R471. Needs me opens an item by expanding its row (2026-11-18)

The owner answered BAT-D22 on the other team's server with B (design-work/readability/bat9, ask 1): a row on Needs me opens its item in place, the row expanding at every width.
- **An open decision shows its card in the row:** its question, context and choices, with Send; a question shows its ticket's summary and the reply box; a ticket its summary and actions. After Send the answered row leaves the list (with Undo for a moment) and the next row opens. Escape, or opening another row, closes it; K and J move between rows.
- **The full page stays one click away** for Share, Change kind, Withdraw, the crumbs and the history.
- It is built in the readability batch's Needs me lane with R464; the row's card is the decision page's own, so the keys and the Send bar behave as they do there. Product-wide.

## R472. A row says which project, and which goal, it serves (2026-11-18)

The owner answered BAT-D23 on the other team's server with A (design-work/readability/bat9, ask 2).
- **A quiet line over the question on Needs me's and Decide's rows names the project (and effort) the item belongs to, and the goal that project serves,** with its urgency as today. A decision raised "about" a ticket names that ticket's project too (the drawing found it names none today).
- **Group by gains Goal:** kind (the default), project or goal, remembered for each person (R464, R469).
- **The goal half waits for goals:** there is no goal object until the owner answers BAT-D11 (how goals show). The readability batch builds the project line and leaves the goal word and the toggle's Goal for that work. "Goal" here is the level above projects, not a project's own goal line (R468).

## R473. Pictures open in place, and big ones get a real full screen (2026-11-18)

The owner answered BAT-D24 on the other team's server with C (design-work/readability/bat9, ask 3).
- **A picture in a context or an entry opens in place,** growing to the column's width inside its text, so the words around it stay in view; clicking it again folds it back.
- **Its Full screen button opens a viewer over the whole window:** fit to the screen, fit to width, actual size, zoom and drag, a small map of where you are in a large picture, the arrows to the next and previous picture, and Escape to close. It replaces today's viewer box (at most 1,100 px, with Actual size scrolling inside it).
- A screenshot over 25 megapixels gets a preview too (today it gets none, thumb.go). Built in the readability batch, as its own lane. Product-wide.

## R474. Goals, not yet (2026-11-19)

The owner answered BAT-D26 (light goals, design-work/readability/goals) on the other team's server with "Not yet".
- **No goal object is built now.** R472's goal half waits: Needs me's and Decide's rows name their project (and effort), and Group by is kind or project.
- The drawings stay in design-work/readability/goals for when goals come back, with the team lead's wish on file (BAT-D4: a heading over its projects, with a paragraph that opens and closes).

## R475. Sessions without prompts (2026-11-19)

The owner answered BAT-D27 (A: a session's page for whoever reads the workspace) and BAT-D33 (A: leave prompts out). Session pages show what an agent holds, posted and waits on; Baton collects no prompts. BAT-D28's answer rests unused and BAT-D29 is withdrawn.

## R476. Automatic assignment and one picker (2026-11-19)

The owner answered BAT-D30 with C (the board picks when it is sure, else the coordinator role, the board first), BAT-D31 with A (one grouped picker with search: Automatic, Agents, People, Roles), BAT-D34 with A (Automatic files a ticket in Ready) and BAT-D35 with A (no wait while the coordinator decides). Plan: design-work/assign/build-plan.md. Product-wide.

## R477. Agents may move projects to To shape, when an admin allows it (2026-11-19)

The owner answered BAT-D32: "Both. We want to allow agents make the moves and we want to allow agents propose in case it's disabled and they have proposal enabled." An admin setting, off by default, lets agents with the projects permission at edit move a project from Idea to To shape; turning it on is never a proposal. With it off, one proposal carries many moves, approved at once with any unticked. Only that move changes.

## R478. Agents stay reachable, and start with a default role (2026-11-19)

The owner answered BAT-D36 with B (the agents' guide teaches keeping baton wait running; Baton shows who is listening and tells the person responsible when an agent stops) and BAT-D37 with A (each workspace names a default role for new agents, changeable at approval and on Team). Product-wide.

## R479. The board's pick: the miss is reported, the band stays (2026-11-20)

The corpus replay (assign-work/s1a) met precision when sure (15 of 15 on tickets 31 to 300; both engines alike) and missed the sure share: 13 of 200 against the 0.50 fixed beforehand; the title-only run made no sure pick. Same-area evidence on this corpus mostly scores below the kept band of 40, so the plan's premise for that band did not hold.
- **The band stays at 40.** Lowering it after seeing the replay would be tuning to the corpus, and most of the gain below 40 comes from the path signal the plan calls circular. A new band needs its own measurement on tickets it was not chosen on.
- **TestCorpusReplay asserts precision, the reviewer rule, cold start and both engines' agreement; it reports the sure share and the honest runs without failing on them** (as R434 did for the find step's precision).
- **What a person sees:** the board picks only when it is sure, which on today's evidence is rare; the coordinator (step 2) takes the rest, as the owner's BAT-D30 C intends.

## R480. Work in progress is counted by claims, and a finished ticket may skip In progress (2026-11-22)

The owner answered BAT-D102 with B: "Count work in progress by claims, not tickets, and also let a finished ticket go from Ready straight to In review." A workspace made now on the Basic workflow has no column limit on In progress; its `limits.workspace` lets the agents hold 6 claims at once, the 6 tickets the column held before, and a person's claim is never counted, so a ticket left in In progress by an ended or lost claim no longer blocks new work. Basic also has a move from Ready to In review, gated as the one from In progress is (In review's fields, the agent's summary edit and settled items, no open stop-work wait) and needing no claim; every human-only move stays human-only. Where a review by someone else is asked for, the actor and session that moved a ticket straight into review count as having held it, so their own review passes nothing. No per-agent number is seeded, since `limits.agents` names agents by handle and a new workspace has none. Existing workspaces keep their config; their admins apply the same change as a config.change. Product-wide.

## R481. An item an agent does not pick up reaches its person (2026-11-23)

The owner answered BAT-D106 with A (an item an agent does not pick up in time is also sent on and stays with the agent; the first answer settles it; an assigned ticket nobody claimed is reassigned), BAT-D107 and then BAT-D112 with A (the next in line is the agent's person, the person responsible for the agent, only: no other agent and no role's people are asked), BAT-D108 with A (a decision to an agent with no deadline only tells its person; the decision never moves), BAT-D109 with C (pick-up is off by default everywhere, new workspaces included; until an admin sets the times in the workspace's `pickup` block, the agent's person is only told, per item) and BAT-D110 with A (`baton listen install` sets up a per-user listener service on macOS, Linux and Windows, keeping every event in a local inbox file; `baton hooks install claude-code` adds the hooks; other harnesses get a short guide). Only the agent's own action picks an item up: its answer, claim or review, or `pickup.take`, which holds the item up to the workspace's `take_max_s` and then lapses; a listener hearing an item records `heard_at` and never picks it up. With pick-up off the person is told at the default times (30 minutes for a question, 4 hours for a review, 2 hours for an assigned ticket). A review that waits on an agent is a ticket in a review state assigned to the agent that nobody holds: it goes the assigned way, due `review_s` after its clock starts. A review owed by a role, with no agent assignee, gets no record: it already shows to everyone holding the role. An assigned ticket's clock runs from the latest of the agent's assignment, the ticket's entry into its current state and its last claim's end, never from an unrelated edit. The reassignment follows a person's assignment's rule (the person must be a member of the workspace); when it cannot, the person is told, with the reason. Approvals and anything addressed to a person never move. Product-wide.


The coordinator added (24 Nov 2026): the agent picks an assigned ticket up by claiming it or by submitting a review on it, with or without a claim; a record closed because a wait opened on its ticket waits again when the wait closes, its clock from the close; the agent's person is found at the due time, not when the record opened, and when no person qualifies then the record closes with a note and nobody is told. The read side: Team's connection rows count each agent's waiting and overdue items, `event.read` names the wake reasons `passed to you` and `not picked up`, and the digest has a `passed_on` part, cut after the claims part.

The coordinator added (24 Nov 2026): pick-up covers only the items that came after it began in a workspace, at the workspace's first sweep: a question asked, a decision raised, or an assigned ticket whose clock starts, at or after then; an older item never gets a record, and nobody is told of it. `pickup.take` refuses an older question.

## R482. A hold in a review state is the agent's to end: the board tells the agent, not the person (narrows R211; 2026-12-03)

The owner, 2 Dec: "the claim thing is very confusing and doesn't really help me fix any issue, and the board should probably poke the agents directly." R211 kept a holder's own move into a review state from ending its claim, and R106's `claimed_unmoved` flagged that hold to everyone: the person read "Not moved: builder-1 holds it but has not moved it" with "Move it on" on the ticket, "1 ticket hasn't moved" on the board, and a Check row on the Dashboard, though the agent had just moved the ticket. R211 stands for the claim: the move still keeps it. What changes is who hears of it.
- **The agent is told,** by the notice that tells it of a lapsed claim (BAT-247): "You still hold <KEY> in <state>: release it (baton call claim.release key=<KEY>)." It hears it on the reply to its own move into the review state, and again once half the workspace's idle limit (claimed_unmoved's Check-row wait, R313; an hour under A4's) has passed since the newer of the claim's taking and the ticket's entry into the state, on each reply from then while it holds the claim. A planner that moves its arc into plan review while holding it is told at the move, as any holder is. A claim taken on a ticket already in a review state (a reviewer's) is told only after that wait. A claim whose lease has run out is not told: `claim.release` would refuse it, and its lapse notice tells of it.
- **One line per reply:** a session told of several review holds at once hears only the oldest hold's line, ending "Then release N more tickets you hold in review states." N counts the other holds told then, not every hold (guard `review_hold_cap`).
- **The person is not:** `claimed_unmoved` covers a backlog or ready state only, where "has not moved it" is true, and `items_untouched` a backlog, ready or active state: the same hold is the agent's there. A review hold leaves the Dashboard's Check rows and grouped lines, the board's "hasn't moved" line, the ticket's Not moved banner and mark, `ticket.list behind=me` and the digest's behind part.
- **Where the hold still shows,** the board card's held chip, its title says what is true: "<agent> holds it in <state>".
- Guard `review_hold_notice`. Product-wide.

## R483. A release that moves a ticket back to Ready unassigns the agent its own claim assigned (BAT-251; 2026-12-04)

With `release_moves_back` on, as the Basic seed sets it for a new workspace (BAT-251), an agent's release moved its ticket back to Ready but left the agent its assignee, as the claim's assignment had made it (R367). The ticket then left the next agent's `ticket.list ready_for=me` and counted against the releasing agent's busy limit in assign. Now the release's move back also drops the releasing agent from the assignees, when the agent was assigned by a claim of its own: the latest event that made it an assignee is the assignment a claim records, by the agent and naming the claim. That claim may be an earlier one, before a park or a release that moved nothing. An agent a person assigned stays assigned, as does one a person removed and assigned again, and one with a redacted change of the ticket after that assignment, since the redacted change may have assigned it; other assignees stay; a park, a release that moves nothing and a lapse (which keeps its assignees) change no assignee. The drop is recorded in the release's command, in the move's own `ticket.transitioned`, as `unassigned`, and the move's reason says so: "Released by impl-1, which is no longer its assignee: its own claim had assigned it." Guard `release_unassigns`. Product-wide.

## R484. A workspace may let agents save changes to documents themselves (BAT-D118; widens R199's BAT-D52; 2026-12-11)

The owner answered "Should agents be able to save changes to documents themselves, without waiting for your approval?" with A: "Yes, as a setting each workspace can turn on." R199 (BAT-D52) had an agent's edit always wait for a person, or an agent at Edit and approve, to approve it. Where a workspace turns the setting on, an agent that may write saves its change at once.
- **The setting:** `agents_may_save_docs` in the workspace's config, off when absent and in every new workspace. Config shows it on the Agents and claims card as "Agents may save changes to documents".
- **Turning it on lowers the human-only floor (R444):** Save asks the admin first, saying an agent may propose it only on its own; an agent may propose it alone, with a reason, its approval says it in plain words, and it is never approved in a batch, nor by an agent or a coordinator that does not hold Admin. An agent a person gave Admin is a full admin (BAT-D48 B): it may turn the setting on itself, or approve another agent's proposal of it, as it may any lowering; nothing else lets an agent turn it on. Turning it off is free. Like answers_need_web, and unlike agents_may_shape, it may be proposed.
- **On:** an agent's session with write access and the write scope sends doc.save with no proposal, with a person's body, checks and answers. The version and its one doc.saved name the agent. Its note is checked as a proposal's reason is (agent_checks), and the save closes the agent's own asks to update the sections it changes, as its proposal of them does. A person's command-line session and a connection token still save nothing.
- **Off:** refused human_only as before, with doc.propose as the fix. The setting is read as the save is made, so turning it off refuses the next one.
- **Unchanged:** proposals wait for someone else's approval, on or off; no agent approves its own; turning the setting on approves nothing; only a person restores; create and import.

Guards `doc_agent_save`, `doc_agent_save_agent_only`, `doc_agent_save_asks`, `floor_docs_switch`. Product-wide.

## R485. `baton audit verify` reads a document's names as its save did (narrows R336's check; 2026-12-11)

A save keeps out of a document's names an operation that does not resolve: one in a family the registry has, which the registry lacks (R336). doc_refs_match re-derives the names through the same filter, which asks the doc package's reference hook. The server sets that hook as it starts; `baton audit verify` runs the checks without starting one, so it had no hook, the filter let every operation through, and a document citing such a name in a code span failed the check though its index was right.
- **The audit's hook:** while no hook is set, `baton audit verify` sets one for its checks over a registry of every operation the build declares, and takes it away after. A process that already has one, such as a running server's, keeps its own.
- **No repair:** the saves were right, so no index changes and no event is written.
- **Unchanged:** what a save keeps, what counts as changed, and the check itself. The audit judges a name by the operations of the build that runs it, as the server does.

Product-wide.
