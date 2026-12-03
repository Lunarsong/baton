# Slice 2c plan: adversarial review

**Summary.** The plan is sound in shape. Making everything that blocks a ticket a wait, with one `OwedFor` per kind and the cycle check under the workspace lock, is right. Three things must change before B1's contract commit: ticket waits around a closed target (a stuck wait, a 500 on a human's reopen, and a cycle that reopen closes again); a section 3 check that cannot pass on the follow-up fixture; and *Check* rows that carry one workspace's decisions and addresses to a human who is not a member there. Nineteen should-fix findings tighten who owes each wait kind, the approval wait's lifecycle, Needs me's live path and budget, R61's arithmetic (the 14 KB branch is the likely outcome), the acknowledgement markers, and the contradictions between section 6 and R63 and R64. There are ten nits.

- **Method.** This review was written during a CPU hold, so it only reads documents and code at HEAD (89c2b97). Nothing was built or run. Every byte figure below is **inferred, not run**: it comes from the slice 2b results' model and appendix H4, not from a measurement.
- **Read against:** the brief and its decision addendum; design sections 1 to 10 and appendix A2 to A13, B, C1 to C5, E1 to E7 and H4; the [follow-up](slice-2b-followup-plan.md), [GitHub](github-plan.md), [2d](slice-2d-plan.md), [3](slice-3-plan.md) and [5](slice-5-plan.md) plans; the [2b results](slice-2b-results.md) and [follow-up results](slice-2b-followup-results.md); the [UI critique](ui-critique-followup.md); and the code named in each finding.
- **Ids.** P-01 to P-32. Plan references are to `docs/phase-2/slice-2c-plan.md`, by section and line.

| Id | Severity | Finding |
|---|---|---|
| P-01 | blocker | Ticket waits around a closed target: a wait nothing satisfies, a 500 on reopen, and a cycle reopened |
| P-02 | blocker | Section 3's approval check fails on the follow-up fixture, and no command runs the checks on the owner's copy |
| P-03 | blocker | *Check* rows cross workspaces: verbatim answers, client addresses and grants |
| P-04 | should-fix | 08006 needs config parsing, but `store/migrations` may import nothing |
| P-05 | should-fix | The backfill's rows: owed to `system`, "since" 0, and two existing checks that fail on them |
| P-06 | should-fix | The approval wait's lifecycle is undefined off the happy path |
| P-07 | should-fix | Who owes: four cases where a wait is owed by nobody |
| P-08 | should-fix | One wait in two Needs me sections, against "once" |
| P-09 | should-fix | `supersedes` with `duplicates` needs a direction, and self-references must be refused |
| P-10 | should-fix | `owed.list` has no stable keyset, and `Owed` reads every row of every source |
| P-11 | should-fix | Cut list rows have no read that returns them whole (R14) |
| P-12 | should-fix | `event_audience`: purge, export and restore, pre-upgrade events, an integrity check, "narrows, never grants" |
| P-13 | should-fix | Needs me's live path needs one long-poll per workspace, and the cap is four |
| P-14 | should-fix | Needs me's one read: what a *Decide* row is, the 16 KB sum, and one snapshot |
| P-15 | should-fix | Acknowledging *Check* by a time marker acknowledges rows never shown |
| P-16 | should-fix | *FYI*'s Dismiss moves the marker that "since I last looked" reads |
| P-17 | should-fix | R61: the one named lever falls about 1 KB short, so 14 KB is the likely outcome |
| P-18 | should-fix | Acceptance fact 1 cannot hold on Basic for person, role and external waits |
| P-19 | should-fix | Section 6's one-tap *Approve* contradicts R64, and R64's detail for an approval wait is undefined |
| P-20 | should-fix | R63's single count regresses the critique's C-01 under cut line 3 |
| P-21 | should-fix | Cutting *FYI* breaks A6 and the GitHub step; no never-cut list |
| P-22 | should-fix | Re-anchor on the polish batch's commit, not the follow-up's |
| P-23 | nit | `waiting_on=human` renames `blocked_on=human` and defines neither |
| P-24 | nit | `wait.close` on a self-closing kind answers a workflow code |
| P-25 | nit | `item.update` lets the adder tick, beyond A2 |
| P-26 | nit | `blocks` has no link row: `link.remove` and the view's "blocks PA-50" |
| P-27 | nit | A reopen may pass 20 open waits |
| P-28 | nit | Moving `/` breaks four existing specs; name the workspaces route |
| P-29 | nit | Nobody owns the read-marker route |
| P-30 | nit | "Correct my answer": server time, and blocking while it waits on the owners |
| P-31 | nit | The view's four wait rows need an order without a holder |
| P-32 | nit | Plan fixes and the contract-step model can run beside the polish batch |

## 1. Who owes each wait kind

### P-07 · should-fix · Four cases where a wait is owed by nobody

**Evidence.** Plan section 2, line 44, reads who owes from the target. Four targets resolve to nobody:

- **A `ticket` target with no assignees.** It is owed by "its assignees", which is an empty set.
- **A question with no addressee.** This is allowed today: `internal/entry/append.go:237` closes such a question on an answer from "anyone but the asker".
- **A `role` that no member holds.** `wait.add` has no refusal for it. A decision gets `no_eligible_answerer` in the same case (A6).
- **An `external` wait.** In 2c only a human or `integration` can close it (ruling 8), yet the plan stores no default `owed_by`.

In each case the wait reaches no *Unblock* row and no Needs me count, and `blocked` names no one. A further gap: "any human" (approval with no roles, questions to `any_human`) does not say whether it includes viewers, who cannot move or answer (design 6), or `owed_to` must be a member.

**Change.** Give each case a stated party:

- An unassigned `ticket` target is owed by `unassigned`. `blocked` and the row say "PA-8 (unassigned)", with a `fix_call` to `ticket.update` assignees. The adder's owed-to list still shows the wait.
- `wait.add` on a question with no addressee is refused `422 invalid_reference`, with the fix "address the question first".
- A `role` wait naming a role no member holds is refused `422 no_eligible_answerer`, as A6 does.
- An `external` wait is owed by `any_human` until the GitHub step's integration exists, and then by `role:integration`.
- "Any human" means human members with access above viewer who are not disabled.
- `owed_to` must be a member (`not_member`).

`TestOwedMatchesBlocked` gets a case for each.

### P-08 · should-fix · One wait in two Needs me sections, against "once"

**Evidence.** Line 42 says *unblock* is "waits it owes". A decision wait is owed by the decision's addressee, a question wait by the question's addressee, and an approval wait by the approving roles. The same object is therefore also in *Decide*, *Answer* or *Approve*. Acceptance fact 4 (line 116) asserts each request appears "once". The same line uses "on its tickets" in both directions: in the *by* list it means waits that target my tickets, and in the *to* list it means waits my tickets hold.

**Change.**

- *Unblock* lists only `ticket`, `principal`, `role` and `external` waits, plus items. A decision, question or approval wait is represented by its own section's row, which carries the wait ids it stands for, so the cost line ("blocks PA-42") stays.
- Reword the two directions as "waits targeting tickets it is assigned" and "waits held by tickets it is assigned".

## 2. The cycle check, its races, and the three relations

**What held.** Writes are serialised by the workspace lock (design 1.3), and all three relations stay within one workspace (I18), so two racing adds cannot both pass, provided the walk reads through the command's transaction (`c.Q`), never the detached read pool. Only ticket waits stop forward moves (I16; `internal/workflow/basic.go:8`). Parents and links never block in 2c, so a cycle that mixes a parent or a link with a wait cannot deadlock. Question, principal, role, external and approval waits close without any ticket moving, so no cycle across kinds can deadlock either. Keeping the three relations separate is right, and it also matches the import graph: `ticket` owns parents, `link` owns links, and `wait` owns waits. The one deadlock the plan misses comes from reopen (P-01).

### P-01 · blocker · Ticket waits around a closed target

**Evidence.**

- Plan section 2, line 33: "its reopen reopens them unless their ticket closed".
- `wait.add`'s refusals (line 23) cover a closed *waiting* ticket only. `internal/wait/wait.go:118-122` likewise checks only the waiting ticket's category.
- Line 56 adds a unique open index on (ws, ticket, kind, target) for ticket waits.
- Line 79 runs the cycle check on adds; nothing runs it on `ticket.transition`.

Three failures follow:

1. **A wait nothing satisfies.** `rev-1` adds PA-7 `blocked-by` PA-8 while PA-8 is done. The wait is created open, and only PA-8 closing again satisfies it. PA-7 stays blocked until a human cancels the wait.
2. **A 500 on a human's reopen.** PA-7's earlier wait on PA-8 (w1) was satisfied when PA-8 closed, and the case above then added w2. When `lead` reopens PA-8, reopening w1 violates the unique open index inside the command. That is an error on a human-only move (a 500, inferred, not run).
3. **A cycle reopened.** PA-7 waits on PA-8 (w1). PA-8 goes to done, which satisfies w1. `impl-1` then adds PA-8 `blocked-by` PA-7, which passes because w1 is no longer open. `lead` reopens PA-8, and w1 reopens with no check. PA-7 and PA-8 now wait on each other. I21 is broken, section 3's "no cycle" check fails, and on Basic neither ticket moves forward without a human confirming past the waits.

**Change.**

- A ticket wait whose target is done or closed is created satisfied, with `already_satisfied: true` and the close's sequence, as A5 does for an external wait whose event came first.
- On reopen, per waiting ticket, reopen only the newest wait that this target's last close satisfied, and skip it if an identical wait is already open.
- Run the ticket-wait cycle check at stage 10 for each wait the reopen would reopen. A reopen that would close a cycle is refused `422 dependency_cycle` with the path and a `fix_call` to `wait.cancel`. A human is present, since reopen is human-only on Basic. This follows "refuse, never rewrite".
- Tests: `TestNoCycleAnyRelation` gains a reopen case and a self-reference case (P-09). `TestTicketWaitFollowsTarget` gains the add-on-a-closed-target case. The soak races reopens against `wait.add`.

### P-09 · should-fix · `supersedes` with `duplicates` needs a direction

**Evidence.** Line 79 makes "`supersedes` with `duplicates`" one relation, but gives the edges no direction. Drawn from source to target, "PA-1 duplicates PA-2" is PA-1 → PA-2 and "PA-2 supersedes PA-1" is PA-2 → PA-1. That is a cycle, so the pair is refused, although both links say the same thing: PA-1 is obsolete and PA-2 is canonical. The plan also says nothing on self-references (PA-1 waits on PA-1; PA-1 is its own parent). A walk that starts from the target's outgoing edges misses those. Nor does it say whether `relates-to`, which is symmetric, is stored once or once per direction, so `link.list` "both ways" would show it twice.

**Change.**

- Draw every edge from the obsolete ticket to the canonical one: `A duplicates B` is A → B, and `B supersedes A` is also A → B.
- Refuse self-references in all three relations, as cycles of length one.
- Store `relates-to` once, whichever end adds it; the reverse add returns the existing link.
- `TestNoCycleAnyRelation` asserts each of these.

## 3. Approval waits, and the backfill on the owner's data

### P-02 · blocker · Section 3's approval check fails on the follow-up fixture

**Evidence.** Line 63 adds a check: "an approval wait (of any state) for each entry into an `awaits_human` state (08006's rows count)". But 08006 backfills only tickets that are in such a state *now*.

The upgrade fixture walks tickets through `awaiting-approval` to `approved`, `done`, `rejected` and reopened (`scripts/make-upgrade-fixture.sh:348-400`, and again at 528-616). Those earlier entries have no approval wait, so `TestUpgradeFromFollowupWorld`'s "chains and checks pass" (line 128) cannot pass. A check of every historical entry would also need the config in force at each entry, because 2c lets an admin toggle `awaits_human` on an unoccupied state.

Separately, line 195's "a rehearsal on a copy" does not run these checks. `baton audit verify` runs the chain and E7's insert-only checks only (`internal/cli/audit.go:178-196`), and no command runs `app.Checks` on a data directory.

**Change.** Replace the check with three state checks:

1. Every ticket now in an `awaits_human` state has exactly one open approval wait. This is 2d's check, pulled forward.
2. Every open approval wait's ticket is in an `awaits_human` state.
3. Every approval `wait.added` sits in a `ticket.transitioned` or `ticket.created` command into such a state, or is an 08006 row.

Then either give `audit verify` a read-only `--checks` that runs `app.Checks`, or say that the rehearsal checks only the chain and that the upgrade test carries the checks.

### P-04 · should-fix · 08006 needs config parsing, but `store/migrations` may import nothing

**Evidence.** `08006_approval_backfill.go` reads each workspace's config "through R36's defaults" (line 63). The import-graph test lists `"internal/store/migrations": {}` (`internal/app/importgraph_test.go:34`), and the plan's new edges (line 186) do not add one.

**Change.** Say which approach the migration takes:

- **Preferred:** it decodes only `workflow.states[].{name, awaits_human}` with its own struct, frozen as of 2c, so a later config field can never change what the migration did.
- **Otherwise:** add the edge `store/migrations → workflow` to the contract's edge list.

### P-05 · should-fix · The backfill's rows

**Evidence.**

- `owed_to` is "the adder unless named" (line 44), and 08006's adder is `system`, so every backfilled wait is in nobody's owed-to list.
- `created_seq` is 0, so the rows' "since", their sort ("overdue first, then work held up") and the view's `since` read as the epoch.
- The existing check "a wait without exactly one `wait.added`" (`internal/wait/check.go:29`) fails for every 08006 row. `Replay` reports "no events rebuild it" (`check.go:195`). After the human approves, it reports "`wait.satisfied` before `wait.added`" (`check.go:142`). The plan says only "waits from 08006's baseline".

**Change.**

- 08006 sets `owed_to` to the actor of the ticket's last `ticket.transitioned` into its state, or else to the ticket's assignees, and sets `created_at` to the ticket's `state_entered_at`. "Since" reads `created_at`.
- Name both check changes. The count check excludes rows with `created_seq = 0` and `created_by = 'system'`. `Replay` seeds those rows as open at version 1, as 05002's summaries seed summary replay.
- Give 08006 a Down that deletes only open, version-1, system approval waits with `created_seq` 0.
- The fixture adds a ticket in `awaiting-approval` in BASIC under an owner-shaped config. The rehearsal on the owner's copy asserts the backfilled count against the owner's tickets in that state.

### P-06 · should-fix · The approval wait's lifecycle is undefined off the happy path

**Evidence.** Line 71 says the approval wait is "satisfied by the human-only move out". But `blockingWaits` exempts an approval wait on *any* move out of its state (`internal/workflow/evaluate.go:450-469`). `WaitSource.Moved(…, human bool)` (line 174) does not say whether `human` means the mover or the edge. Five cases are open:

- **A non-human edge out** (a custom workflow; 2c's config allows it). The move passes, the wait stays open on a ticket no longer in the state, and it then blocks every later forward move on Basic-style edges.
- **`wont-fix`.** It is both the human-only move out (satisfy) and a move into closed (cancel, "ticket closed"). The order and the event are unstated.
- **`wait.cancel` of "any kind"** (line 26). Cancelling an approval wait leaves an `awaiting-approval` ticket with no wait, which breaks 2d's check and drops the ticket from every *Approve* row.
- **`ticket.create`** into an `awaits_human` initial state adds no wait.
- **An admin edit** that removes the human-only flag from every edge out of an occupied `awaits_human` state. 2c allows it; 2d refuses it as `approval_no_exit`. The wait can then never be satisfied.

**Change.**

- Every move out of an `awaits_human` state closes its approval wait in the same command. It is satisfied when the edge is human-only and the mover is a human in a web session; otherwise it is cancelled, with the reason "left by `<edge label>`".
- Rename the parameter `humanOnlyEdge`.
- On `wont-fix`, record the approval as satisfied before the remaining waits are cancelled.
- Approval waits cannot be cancelled by hand: `422 reserved_wait_kind`, with the fix "make the move".
- `ticket.create` into such a state adds the wait.
- Pull 2d's `approval_no_exit` violation into 2c's `config.change`.
- `TestApprovalWaitLifecycle` covers each case.

## 4. `event_audience`, the hash chain and the audit

**What held.** The audience is written in the command's transaction, so a refused command leaves no audience row. It holds no text, so redaction (D6) has nothing to rewrite.

### P-12 · should-fix · `event_audience` needs five statements

**Evidence.** Line 60 puts the table outside the hash as "a route, not history". Slice 3 makes it load-bearing: "Notices derive on read from the audience" (`slice-3-plan.md:216`). The GitHub step stamps it on inbound events (`github-plan.md`, section 2). The plan does not say:

- whether workspace purge deletes these rows, or whether `baton export` and `restore` carry them (slice 5's plan does not list them);
- that events written before the upgrade have no rows, so `addressed_to=me` over older events returns nothing;
- what check ties each row to an event;
- that the audience only narrows reads and never grants one;
- what database rights the server role has on the table (E7 and G6 give `event` insert-only rights).

**Change.**

- State that the audience only filters events the caller may already read, and never authorises one.
- Purge deletes the rows. Export carries them with their events. Restore keeps them, or records that pre-restore events are unaddressed, which is harmless because the epoch resets every cursor.
- Pre-upgrade events have no audience. The README says so, and the digest and `decision.list?waiting_on=me` cover open work.
- Add a check that every row names an event of its workspace.
- On PostgreSQL, grant only `INSERT` and `SELECT`, plus `DELETE` for purge.

## 5. Needs me's one read and its 16 KB

### P-14 · should-fix · What a *Decide* row is, the 16 KB sum, and one snapshot

**Evidence.**

- **What a row is.** Section 6 (line 101) has rows "act in place: 2b's card and batch". Section 5 (line 91) bounds rows at 360 bytes. R63 (line 226) has *Decide* link through to `/decide`. A 2b card holds 2 to 6 options of up to 580 characters, so it is not a 360-byte row, and batch mode needs more than 5 rows.
- **The sum.** Five sections of 5 rows, plus *Check* 5 and *FYI* 10, make 40 rows. At 360 bytes that is 14,400 bytes. With seven section wrappers (counts and the whole-read call, about 100 bytes each), the total is about 15,100 of 16,384, which leaves about 1,280 bytes (inferred, not run). Any per-workspace counts or `as_of_seq` map for the live feed then grow with the number of workspaces.
- **One snapshot.** Under PostgreSQL's READ COMMITTED, separate statements can disagree: a count can say 3 while 4 rows are shown. If `as_of_seq` is read after the rows, an event can fall between them and be missed.

**Change.**

- Rows are summaries. Acting on a *Decide* row opens 2b's card with its own `decision.get`. Batch mode stays on `/decide` (R63).
- Write the sum into section 5, and bound the per-workspace parts at 10 workspaces and a count.
- `needs.get` reads in one transaction (REPEATABLE READ on PostgreSQL) and reads each workspace's head first, as E7 does for chain checks.
- `needs_fit` asserts the sum at 10 workspaces.

### P-13 · should-fix · The live path needs one long-poll per workspace, and the cap is four

**Evidence.** Line 101: Needs me is "live from `addressed_to=me`". The UI's feed is one long-poll per workspace (`web/src/lib/feed.ts`). The server refuses a fifth open poll per credential (`internal/feed/poll.go:15`, A13), and every tab of one browser shares the cookie credential. The multi-workspace cursor (`GET /v1/events?after=PA:…,PB:…`) arrives only in slice 3 (`slice-3-plan.md:38`). A human in five workspaces, or with Needs me and a board open in two tabs, gets `429`. `54-needs-live` tests one workspace.

**Change.** Either:

- **Preferred:** pull A9's multi-workspace long-poll (not SSE) into 2c for Needs me; or
- Needs me refreshes `needs.get` on focus and every 30 s, and long-polls at most one workspace.

`54-needs-live` then runs with five workspaces and a second tab.

## 6. R61's never-cut arithmetic

### P-17 · should-fix · The one named lever falls about 1 KB short

All figures here are **inferred, not run**.

**Evidence.**

- **Starting point.** The 2b model's never-cut set is 10,314 to 10,716 bytes without claims or waits (`slice-2b-results.md`, section 8). C1's waits row (1,500) brings it to 11,814 to 12,216.
- **The fields_missing cap.** This is the only lever the plan names (line 97, R61). In the 2b model, 30 names of 40 characters and 6 `summary.*` names take about 1,430 bytes. Ten names and a count take about 475, a saving of about 950. That gives about 10,860 to 11,260 bytes.
- **The gap.** R61's target is about 9,900 (12,288 − 2,350 − about 40), so the gap is about 960 to 1,360 bytes.
- **Cuts that spare what agents need.** Three more cuts save about 710 bytes: the compact `by` on the summary's `edited` and on the last hand-off (about 265), activity counts on the cut side (267), and status evidence addresses cut from 100 characters to 40 (about 180). That still leaves about 150 to 650 bytes over. Reaching 12 KB would mean cutting wait rows, the hand-off or the decisions, which is R61's trigger for the 14 KB branch.
- **At 14 KB** (14,336), the set must stay within 11,986. It fits with the cap (about 730 to 1,130 to spare), and not without it at the whole-identity end. The 16 KB default view then leaves 2,048 bytes for the cut parts, against C1's "at least 4 KB".
- **The test line.** Section 5 still says `TestGoldenSizes2c` "asserts 16 KB and 12 KB" (line 97).
- **The wrong lever.** R61 names the decisions block as the lever, but agents need that block.

**Change.**

- Expect the 14 KB branch. Have the owner-sync row ready, along with the edits to C1 (the cap, "at least 4 KB" becoming about 2 KB, the measured table), C2 (`budget=` from 14 KB), design 10.3 and the changes-since-approval table.
- R61 lists the candidate cuts in order with their savings, and marks which ones are "what agents need".
- `TestGoldenSizes2c` asserts R61's recorded figure and the cap minus 2,350, never a hard-coded 12 KB.
- The fields_missing cap is required in both branches.

## 7. Are the acceptance facts asserted as facts?

**What held.** Facts 2 to 5 (lines 114 to 117) are rows, sequences and moves, as section 7 promises. Steps 2, 3, 9 and 10 of the demo assert facts ("no event", "the same id in both owed lists, then neither", "not the edit").

### P-18 · should-fix · Fact 1 cannot hold on Basic for person, role and external waits

**Evidence.** Fact 1 (line 113) says a ticket blocked on "a person, a role or an external event is refused the move". Basic's `no_open_waits` names only decision, ticket and approval (`internal/workflow/basic.go:8`; design 5, I16). On Basic, a principal, role, external or question wait marks the ticket blocked, but never refuses a move. A builder who writes the test on Basic will see it fail, and may "fix" the seed.

**Change.** Fact 1 runs on a test workflow whose edges name all seven kinds, and Basic stays as design 5 has it. A Basic case asserts the other half: a principal wait does not refuse the move, but it shows in both owed lists, on the board badge and in `ticket.list?waiting_on=`.

R64 and R63 also lack an assertion; P-19 and P-20 add one each.

## 8. *Check* and *FYI* across workspaces

### P-03 · blocker · *Check* rows cross workspaces

**Evidence.** Line 46 lists the sources as "answers by agents they are responsible for", "those agents' refused human-only attempts … and `machine_mismatch`", and "`grant.used` under their grants". The `Check(ctx, q, human, since)` signature (line 183) takes no memberships. Four facts make this a leak:

- **Responsibility is per machine.** A machine is named at enrolment by "any human member" (A3; E1 `machine.responsible_human`), and a machine spans workspaces.
- **Security events carry no workspace.** `security_event` has no workspace column but does hold `address` (`internal/store/migrations/00001_instance.sql:132-144`). A3 shows last-use addresses only to operators and to admins of a shared workspace.
- **Membership can lapse.** A grantor can lose admin of a workspace while its uses are still listed.
- **The rule they break.** Design 6 gives an object outside the caller's scope exactly the 404 of an unknown key, and I18 says workspaces share nothing.

For example, `impl-1` works in PA and PB, and its machine box-a names `lead` responsible. `lead` is in PA only. When `impl-1` answers PB-D3, PB-D3's key and verbatim answer reach `lead`'s *Check* with *Reclassify*.

**Change.**

- `Check` takes the human's current memberships. The GitHub step's `needs → integration` implements the same signature.
- Decision-sourced rows come only from those workspaces. Others are counted ("2 in workspaces you are not in"), with no key and no text.
- Security-event rows show the agent's handle, the code, the day and a count only, never an address, credential or machine id. They are joined credential → machine → `responsible_human`, never by principal, so another machine's human is not shown them.
- Grant rows appear only for workspaces the human still administers.
- Add `TestCheckScopedToMembership` with an agent in two workspaces, and guard `check_scope`.

### P-15 · should-fix · Acknowledging *Check* by a time marker acknowledges rows never shown

**Evidence.** *Check* is "counted until acknowledged" (C5), and `needs.get` shows 5 rows (line 91). The `check` scope "holds a time" (line 61). Moving one time marker past the rows shown also acknowledges older rows the human never saw. An applied default the human never sees defeats design 18's mitigation for "surprising defaults". Read markers are a touch table that is "coalesced in memory and flushed … every 30 s" (E2), so for up to 30 s a `needs.get` read from the database also brings acknowledged rows back.

**Change.**

- *Check* shows the oldest unacknowledged rows first. Acknowledging moves the marker to the last acknowledged row's (time, id), never past an unshown row.
- `needs.get` reads markers through the coalescer, or a `check` marker is flushed at once.
- `TestCheckAcknowledged` adds 7 rows, acknowledges the 5 shown, and asserts 2 remain.

### P-16 · should-fix · *FYI*'s Dismiss moves the marker that "since I last looked" reads

**Evidence.** *FYI* runs "since the workspace read marker" (line 46), and Dismiss moves it (line 101). C3 moves that marker only on "Mark all seen" or on reading to the end. Slice 5's `changes.since` reads the same marker (`slice-5-plan.md:29`). Dismissing one *FYI* line would therefore empty that workspace's "since I last looked".

**Change.** *FYI* gets its own scope, `fyi`, per workspace. The workspace scope stays for C3 and slice 5.

## 9. Needs me as home against `/decide` (R63, R64)

### P-19 · should-fix · Section 6's one-tap *Approve* contradicts R64

**Evidence.**

- Section 6 (line 101): "*Approve* in one tap through `MoveFlow`".
- R64 (line 227): "never a one-tap approval from a summary line". It promises "the same first-class detail the follow-up built" for an approval wait, but the follow-up built detail pages only for enrolment requests and proposals (`web/src/App.tsx:45-47`).
- C5 says "Approve and Ratify cards batch the same way", so R64 narrows the approved design without saying so.
- No test asserts R64.

**Change.**

- Strike "in one tap" from section 6.
- For an approval wait, R64's detail is the ticket page opened with the move dialog for the human-only edge (for example `/t/PA-9?move=approved`), showing its guards and fields.
- Record R64 as a narrowing of C5's Approve batching.
- `47-needs-me` asserts that tapping an *Approve* row sends nothing until the detail's *Approve*.

### P-20 · should-fix · R63's single count regresses the critique's C-01 under cut line 3

**Evidence.**

- R63 makes Needs me's count the app bar's only badge.
- The critique's broken finding C-01 (`ui-critique-followup.md:37`) is that the badge hid machine requests and proposals; its fix adds the Approve queue's count for admins and operators.
- Cut line 3 (line 197) moves the follow-up's requests out of Needs me and back to `/decide`. A machine request could then expire under a badge reading 0 again.
- The plan does not say what the count includes. Is *FYI* in it? Are items owned by a role in it?

**Change.**

- The count is *Decide*, *Ratify*, *Approve* (requests and proposals included, whether or not cut 3 is taken), *Answer*, *Unblock* and unacknowledged *Check*. It excludes *FYI*.
- One query serves both Needs me's *Approve* and `/decide`'s Approve tab.
- `47-needs-me` asserts that the badge equals the sum of the sections while a machine request is pending.

## 10. The cut lines, and the sequence

### P-21 · should-fix · Cutting *FYI* breaks A6 and the GitHub step; no never-cut list

**Evidence.** Line 197's second cut drops *FYI*, but other designs rely on it:

- **A6:** a moot decision is "listed once in FYI", and a stood ratification "moves to FYI".
- **The GitHub plan:** it gives closed-unmerged pull requests to assignees as *FYI* (section 2 and section 6), and its demo step 8 asserts "No move; *FYI*".

The last cut, `wait.withdraw`, silently reverses ruling 7. Unlike 2d (R73), the plan names nothing as never cut.

**Change.**

- Move *FYI* below the WebKit runs in the cut order.
- If it is still cut, the GitHub plan's closed-unmerged row becomes a *Check* row, and A6's moot and stood rows wait for it. Record both.
- If `wait.withdraw` is cut, record that ruling 7 is reversed.
- Name the never-cut set: waits of all seven kinds, items, links and parents, the cycle check, owed lists, Needs me's five action sections with *Check*, the approval backfill, and `addressed_to=me`.

### P-22 · should-fix · Re-anchor on the polish batch's commit, not the follow-up's

**Evidence.**

- Ruling 1 (line 203) re-anchors on the follow-up's confirmed commit.
- The sequence (lines 230 to 237) puts the polish batch between that commit and 2c, and the audit says 2c "starts from the polished kit" (`ui-polish-audit.md:8`). The batch changes `web/`, including the app bar's badge (C-01), the editor dialogs and `/approve`.
- The follow-up's F1 (an origin on device requests) and F2 (approved operations' events do not name the proposal) still await rulings (`slice-2b-followup-results.md:138-147`). F2 bears on which events need a `proposal` stamp beside their audience.
- The status line (line 5) still says "proposed".

**Change.**

- The contract names two commits: the follow-up's confirmed commit for the `07*` pins and the fixture, and the polish batch's confirmed commit for B2's starting point and for any API change the batch made.
- F1 and F2 are ruled before the contract.
- The status reads "accepted (R60 to R65)".

### P-32 · nit · Plan fixes and the contract-step model can run beside the polish batch

**Evidence.** The serial sequence's reason (line 237) is that half-built endpoints would sit under the critics' browser runs. That applies to the server and UI build. It does not apply to editing this plan or to R61's model, which touch neither `web/` nor a running server.

**Change.** Once the CPU hold ends, fold this review into the plan and run R61's model while the polish batch runs. The build stays after it.

## 11. Things a builder could misread

### P-10 · should-fix · `owed.list` has no stable keyset

**Evidence.** `owed.list` sorts "overdue first, then work held up" (line 36). "Work held up" changes between pages, so a cursor can skip or repeat rows, against R14's keyset rule (design, changes since approval). Each source's `Owed(ctx, q, p, dir)` (line 182) takes no limit or cursor. `needs` must therefore read every row from every source and sort in memory: for a role owning items on 500 tickets, every request reads them all.

**Change.**

- Define the sort key as (overdue first, `due_at`, `since` sequence, id), all fixed at write.
- `Owed` takes `after` and `limit`, and `needs` merges the sources k-way.
- "Work held up" is shown, not sorted on.

### P-11 · should-fix · Cut list rows have no read that returns them whole

**Evidence.** Rows of `wait.list`, `item.list` and `link.list` are cut at 360 bytes, with `truncated` (line 90). At their limits, a wait's condition and reason are 200 characters each, an item's evidence is up to 10 references, and a link's address is 1,000 characters. R14 says a cut row "names the read that returns it whole", but there is no `wait.get`, `item.get` or `link.get`.

**Change.** Add the three gets (read, one row whole) to ruling 10's list, or give the lists `full=true`.

### P-23 · nit · `waiting_on=human` renames `blocked_on=human` and defines neither

**Evidence.** Design 10.1 and the slice 1 plan say `blocked_on=human`. Line 34 says `waiting_on=human` and does not say which waits count (`brief-coverage.md`, B-AG-13).

**Change.** Keep `blocked_on=human` as the design's name, or record the rename. Define it as: an open approval wait; a decision whose effective authority is human-only; a question to a human or `any_human`; a principal wait on a human; or a role wait whose role no agent holds.

### P-24 · nit · `wait.close` on a self-closing kind answers a workflow code

**Evidence.** Line 24 refuses a `ticket`, `decision`, `question` or `approval` close with `transition_not_allowed`. B's fix for that code lists allowed workflow states.

**Change.** Use `422 reserved_wait_kind`, whose fix names what closes the kind ("closes when PA-8 is done").

### P-25 · nit · `item.update` lets the adder tick

**Evidence.** Line 29 allows "the owner or a holder of its role, the adder, or a human". A2 allows "only the item's owner, the holder or a human" (`not_item_owner`). An agent could add an item owned by another agent and tick it itself.

**Change.** Drop "the adder", or record it as a ruling beside ruling 9.

### P-26 · nit · `blocks` has no link row

**Evidence.** Line 30: `blocks` and `blocked-by` add a ticket wait and no link row. `link.remove` therefore cannot undo one, and the view's links line ("blocks PA-50", design 7's example) needs a read of other tickets' waits that target this one, which section 5 does not list.

**Change.** Say that `wait.withdraw` or `wait.cancel` undoes a `blocks`, and that `link.remove` on one is a 404 whose fix names them. Add "waits targeting this ticket, 5 and a count" to the view's links block.

### P-27 · nit · A reopen may pass 20 open waits

**Evidence.** A reopen can take a waiting ticket past `MaxOpen` (20; `internal/wait/wait.go`) when it added other waits meanwhile.

**Change.** Say that the cap governs adds only, and that a reopen may pass it, recorded in the reopen's acknowledgement count.

### P-28 · nit · Moving `/` breaks four existing specs

**Evidence.** `/` is the workspaces home today (`web/src/App.tsx:39`). `web/e2e` specs 02, 13, 16 and 21 navigate to `/`. Operators already have `/admin/workspaces` (`App.tsx:56`).

**Change.** List the four specs in B2's work package, and say that `/workspaces` is the member's list, distinct from the operator's page.

### P-29 · nit · Nobody owns the read-marker route

**Evidence.** `read_marker.set` is a cookie `POST` written as bookkeeping outside `execute` (line 38). No read-marker table or route exists yet. No builder owns `internal/httpapi`, the same gap the follow-up's F1 found.

**Change.** Name the owner (B1, through a registry flag for bookkeeping writes), with the CSRF and same-origin checks of A3.

### P-30 · nit · "Correct my answer": server time, and blocking while it waits on the owners

**Evidence.** Line 50 gives the correction an hour after a human's answer, and the reversal "blocks nothing unless ticked". When it goes to the owners rather than the answerer, agents keep acting for that time on the answer the human has just said is wrong.

**Change.** Measure the hour from the answer's server time. Tick "block the open tickets the old decision blocked" by default when the reversal is addressed to someone else.

### P-31 · nit · The view's four wait rows need an order without a holder

**Evidence.** C4 orders waits "those blocking the holder first". 2c has no holder (line 93).

**Change.** For 2c: the kinds the ticket's next forward edge names first, then oldest.

## 12. Rulings that held

- **R60 and ruling 2.** Reading who owes a wait from its target, with one `OwedFor` per kind, is right. P-07 only fills in the cases where it resolves to nobody.
- **Ruling 3.** `blocks` and `blocked-by` as ticket waits matches design 2. P-26 adds how to undo one.
- **Ruling 4.** Three relations is right (section 2's "What held"). P-01 and P-09 complete it.
- **Ruling 5.** Explicit question waits avoid double counting.
- **R62.** `needs.go` stubs in the contract keep B1's refactors compiling.
- **R65.** Showing notes checklists apart from items is a cheap, clear rule.

## 13. Plan edits for the coordinator

1. **P-01:** define ticket waits on a closed target and the reopen path, with the cycle check on reopen. Add the tests.
2. **P-02:** replace section 3's approval check with three state checks, and say what the rehearsal runs.
3. **P-03:** scope `Check` to memberships, strip addresses, join by machine, and add `TestCheckScopedToMembership`. Tell the GitHub plan its signature changes.
4. **P-04, P-05:** state how 08006 parses config, its `owed_to` and `created_at`, its Down, and the two check changes.
5. **P-06:** define every exit from an `awaits_human` state; make approval waits uncancellable; cover create; pull `approval_no_exit` into 2c.
6. **P-07, P-08:** fallbacks and refusals for who owes; *Unblock* excludes kinds that have their own section.
7. **P-09:** orient `supersedes` and `duplicates`, refuse self-references, and store `relates-to` once.
8. **P-10, P-11:** a stable owed keyset with a paged `Owed`; whole reads for waits, items and links.
9. **P-12:** `event_audience` purge, export and restore, the pre-upgrade gap, a check, "narrows, never grants", and database rights.
10. **P-13, P-14:** the multi-workspace long-poll or a polled fallback; summary rows; the written 16 KB sum; one snapshot read with heads first.
11. **P-15, P-16:** acknowledge in order; read markers through the coalescer; *FYI* gets its own scope.
12. **P-17:** prepare the 14 KB branch, list R61's cuts, and fix `TestGoldenSizes2c`'s assertion.
13. **P-18 to P-21:** a test workflow for fact 1; strike "one tap" and define R64's detail; the count's composition; the cut order and the never-cut set.
14. **P-22:** two anchor commits, F1 and F2 ruled first, and the status line.
15. **P-23 to P-32:** as each nit says.
