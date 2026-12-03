# Hotfix batch 28, claims lane: assign on claim, and the responsible human beside an agent

R367's BAT-135 and BAT-140 (the owner's BAT-D80, option A). Product-wide (R147): both work the same on any operator's server.

## Premise note

Confirmed at 8c95fc86 before any code:

- **BAT-135.** claim.take never touches a ticket's assignees: its Apply (internal/claim/take.go:96-105, takeApply at :160-191) inserts the claim and emits claim.taken, and nothing in internal/claim writes ticket_assignee (the only writer is internal/ticket/create.go:582 writeAssignees, called from ticket.create :229 and ticket.update internal/ticket/update.go:113). A person's assignment is ticket.updated with set.assignees and was.assignees, by the actor, the ticket's version raised (update.go:76-116), addressed to the assignees (A9). World.Check replays ticket.updated's set.assignees and checks each event's version_after follows the last (internal/ticket/check.go:136-146, :190), so an assignment must raise the version.
- **BAT-140.** CardHolder (internal/api/ticket.go:386-393) is a handle, host label, human, lease; ClaimBrief (internal/api/resume.go:108-124) a handle, host label, session, role; TicketView.Assignees (ticket.go:101) handles only. Actor.Responsible (internal/api/common.go:224) is written at write time only. connection.list (internal/api/register.go:287-291) is Access Self: an admin's workspaces', an operator's all, or responsible=me. The connection's responsible_human is a column (migration 00001_instance.sql:50); the board's live claims and the snapshot's claims already join the claim's connection for its host label (internal/ticket/holders.go:59-64, snapshotclaims.go:60-65).

**Plan.**
1. internal/ticket gains AssignClaimer: in the claim's transaction, a ticket with no assignee gets the claimer, as ticket.updated with set.assignees and was.assignees and the claim's id, by the claimer, its version raised; any assignee leaves it unchanged. claim.take calls it last (after move_to, which checks the version the caller read), and its ticket_version is the version after. The setting is `assign_on_claim` (a top-level boolean beside others_may_answer: true when absent), read with AssignOnClaimOn; config.change validates its type as it does every boolean's.
2. Web: a SettingSwitch on the Config page; the history line of a claim's assignment says so.
3. CardHolder and ClaimBrief (the live claim's) gain `responsible`, the claim's connection's responsible human's handle, joined when read; TicketView gains `assignee_responsible`, each agent assignee's live connections' responsible humans in the workspace, filled by ticket.get. The card budget rises by the field's longest.
4. Web: the agent's tag reads "pat's agent" (two: "pat's and sam's agent"; none: "Agent") in the ticket's head (which the peek shares) and on the claim line; the card's hover text and accessible name say it.

**Verification standard.** Each behaviour has a test red without the change, on both engines where the server changes, with the red run named; the focused suites run whole on both engines; guard-check on claim, ticket and workspace; gen-api and drift; typecheck, Vitest on the touched files, Playwright on the board, ticket, peek and claim specs at desktop and phone against a binary rebuilt with the UI.

## Commits

| Commit | What |
|---|---|
| 05598a4b | BAT-135, server: a claim on a ticket with no assignee makes the claimer its assignee; `assign_on_claim` turns it off |
| e6e8ba5d | This record: the premise and the server step |
| 41d1d929 | claim.takeover, and a takeover that finds no live claim, assign through the same function (R368) |
| 4e9efb9e | A claim's assignment is part of the claim where Check, Not moved and ready read a ticket; the five tests R368 triaged |
| 097e37b1 | BAT-135, web: the Config page's Assign on claim switch, and the history line of a claim's assignment |

BAT-140 moved to a lane of its own after 05598a4b; this lane does BAT-135 alone.

## BAT-135, server

- **The setting** is `assign_on_claim`, a top-level boolean beside `others_may_answer` and `provisioning_grants`: true when absent, read with `AssignOnClaimOn`. config.change refuses a value that is not a boolean, as it does every boolean's.
- **The assignment** is `ticket.AssignClaimer` (internal/ticket/claimassign.go), called last in claim.take's command, after move_to, so move_to checks the version the caller read. It records ticket.updated with `set.assignees` and `was.assignees`, as a person's assignment does, and `claim`, the claim's id, by the claimer, addressed to it; the ticket's version rises, and the reply's `ticket_version` and `event_seq` are the assignment's.
- **No assignment** for a ticket with any assignee (never replaced or added to), with `assign_on_claim` false, for a re-claim, for a claim refused in its command (a refused move, a limit), and for an agent's claim where the config lists `assignees` in `human_only_fields` (the default lists only `priority`).
- **Guards** `assign_on_claim` and `assign_on_claim_off`, with cases in internal/claim/guardcases.txt.

### Tests and their red runs

- TestAssignOnClaim (internal/claim/assign_test.go), keep: green on both engines (with-postgres, BATON_REQUIRE_PG=1). Red on both engines with BATON_GUARD_OFF=assign_on_claim ("PA-1 is assigned [] at version 1; want [impl-1] at 2") and with assign_on_claim_off ("PA-4 is assigned [impl-1] at version 2; want [] at 1").
- Expected shifts (R90): claim and ticket tests that read a ticket's version before its first claim now claim first (arcmoveperm, review, transition) or expect the raised version (TestClaimTakeMoveTo, TestRequiresClaim, TestEndsClaims, TestParkAndUnblock); TestHolderInAudience assigns the lead first, so it tests the holder rule alone; TestReadyForMeGroups reads the parker's row as assigned to it.

## BAT-135 after R368

- **One path.** `assignClaimer` (internal/claim/take.go) takes the ticket and its config; claim.take and both of claim.takeover's paths (a live claim taken over, and plainClaim in end.go when none is live) end a new claim with it. A takeover's unchanged reply (the caller's own session) assigns no one. An agent's claim assigns no one when the config lists `assignees` in `human_only_fields`; a person's still does. A self-assignment an agent's claim made stays when a person takes the claim over, since an existing assignee is never replaced.
- **The version.** The assignment raises the ticket's version; the reply's `ticket_version` and `event_seq` are the assignment's, as a move_to's are the move's. The soak reads a ticket's version afresh before each write (tools/soak/facts.go:94; claim.take's move_to sends the version read before the claim, which move_to checks before the assignment). The e2e helpers read it afresh too (support/decision.ts ticketVersion, claimMove): no claim is followed by a write at a remembered version.
- **Part of the claim.** Not moved already counts from the claim's taking (internal/item/behind.go claimedUnmoved joins claim.taken and claim.taken_over) and items untouched counts only summary edits, moves, evidence and hand-offs; the stale clock (internal/ticket/claimflags.go:90) reads the same substantive changes, never `updated_seq`. Check's stale row is the one reader that changed: an assignee its own claim made counts as none (`claimAssigned` in internal/claim/needs.go: the newest event that set the ticket's assignees names a claim), so the row goes where an unassigned ticket's went, to no one, and the claim's own rows (stranded, stopped) say what became of it. Guard `check_stale_claimed`.
- **Web.** The Config page has a Claims panel between Agent rules and Decision authority with the "Assign on claim" switch (web/src/pages/ClaimSettings.tsx), an admin's SettingSwitch as "Others may answer" is; a member reads it with no switch. A ticket.updated naming a claim reads "became its assignee by claiming it" in the ticket's history (web/src/lib/events.ts), the claimer on its identity line.

### R90 triage of the five failures

| Test | Cause | Verdict |
|---|---|---|
| item TestClaimedUnmoved | The test read the claim's taking from the reply's `event_seq`, which is now the assignment's; the product's Not moved already counted from claim.taken (since 2, the taking; the reply named 3, the assignment) | Test: it reads the claim.taken event's seq. R368 asked for a product fix; none was needed |
| needs TestCheckClaimRows | The claim-made assignees gave lead five stale rows beside the claims' own rows, where the test wants only the explicitly assigned ticket's | Product: `claimAssigned`; the test passes unchanged and is red with `check_stale_claimed` off |
| item TestReadyForMe | The handed-off tickets are assigned to impl-1 by its claims, so their why reads "assigned to me" | Test keeps its meaning with `AssignOnClaimOff`; TestReadyForMeClaimAssigned covers the assigned path |
| identity TestWorkspaceArchiveAndRestore | The agent's claim assigned the ready ticket, so lead's ready_for=me after the restore had nothing | Test claims another ticket; the restore keeps that ticket's claim-made assignee |
| needs TestNeedsReviewPeople | solo is impl-1's by its claim; once impl-1 lacks write it still lists solo in Review, ready_for=me and the digest, all four agreeing | Test keeps its meaning with `AssignOnClaimOff`; TestNeedsReviewClaimAssigned covers the assigned path. Reported, not folded: an agent assignee that lacks write is still offered its ticket's review (R358 drops it in every other way) |

TestReadyForMeGroups (claim), changed in 05598a4b, keeps its meaning: impl-1 reads the parked ticket by its role, and impl-2, the parker, reads it as assigned by its claim, the assigned path.

### Tests after R368, graded, with their red runs

- TestAssignOnTakeover (internal/claim/assign_test.go), keep: red before 41d1d929 on SQLite at assign_test.go:163 (the person's takeover left PA-1 unassigned); red on both engines with `assign_on_claim` off at :156; green on both.
- TestCheckClaimRows (internal/needs), keep, unchanged but its comment: red before 4e9efb9e at claimcheck_test.go:133 (lead's six stale rows), red with `check_stale_claimed` off at the same line; green on both engines.
- TestClaimedUnmoved (internal/item), keep: it reads the claim.taken event; green on both engines.
- TestReadyForMeClaimAssigned (internal/item/readyclaim_test.go), keep; TestNeedsReviewClaimAssigned (internal/needs/reviewclaim_test.go), keep; the archive test's claimed-ticket check (internal/identity/archive_test.go), keep: each red with `assign_on_claim` off (readyclaim_test.go:25, reviewclaim_test.go:39, archive_test.go:190), with guard cases in their packages.
- events.test.ts "says a claim made its claimer the assignee", keep: red without the events.ts change ("changed assignees"), green with it. e2e 174-assign-on-claim, keep: the history line, the switch with its recorded config version and a claim that then assigns no one, and a member's read; it cannot pass without the panel, whose test id is new.

### Checks

- `go test ./...` on SQLite, whole, -timeout 40m: exit 0, 53 packages ok.
- Both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1, -timeout 40m): claim, ticket, workspace, api, identity, item and needs ok.
- `go vet ./...` clean; gofmt clean; TestImportGraph ok; scripts/check-api-drift.sh: no drift, 180 operations (no API change after 05598a4b).
- Web: typecheck clean; Vitest events.test.ts 6 of 6; Playwright, desktop and phone, --workers=1, against a binary rebuilt with the UI: 85 passed over 174-assign-on-claim, 100-claims, 101-lanes, 104-bell, 105-claim-line, 106-break-claim, 108-claims-phone, 12-config, 143-config-agent-rules, 46-authority-r50, 16-big-board, p27-calm-board, p25-calm-ticket, p26-ticket-peek and 30-ticket-phone.
- guard-check (scripts/with-postgres.sh scripts/guard-check.sh), each package alone, every case as expected and none marked ok*: claim 84, ticket 204, workspace 62, needs 95, item 48. The identity case (`assign_on_claim`, TestWorkspaceArchiveAndRestore) was run by hand with the guard off: red on both engines at archive_test.go:190.
- The web's claim from the ticket page reads the ticket again after it (web/src/pages/ticket/HoldLine.tsx `done` invalidates ticket.get), so the page's next write sends the assignment's version.

## Review (round 1)

**Direction fit.** The build does what R367's BAT-135, R368 and R370 ask:
- One path: `assignClaimer` runs from claim.take, from claim.takeover and from plainClaim.
- The human-only rule binds agents' claims alone.
- The setting is on by default, and absent means on.
- The reply carries the assignment's `ticket_version` and `event_seq`.
- The assignment is part of the claim for Not moved and the stale clock.
- Check's stale row passes over only a claim-made assignee, and an explicitly assigned holder keeps its row.

The Config page's Claims panel follows Others may answer's switch. No picture was owed for it. Verdict: **merge**.

### Findings

| # | Severity | Finding | Evidence | Done |
|---|---|---|---|---|
| 1 | should | The API reference's claim.take and claim.takeover rows did not say that a new claim assigns its claimer, nor name the setting, the human-only rule or the reply's version. | docs/phase-1/api-reference.md:58, :60 | Applied at fb43c63d (text). |
| 2 | nit | `claimAssigned` matches substrings in the newest event that set the assignees: `"assignees":` and `"claim":"`. Suppose one ticket.update sets the assignees and also a custom field named `claim` to a string. It would read as claim-made, and its explicitly assigned holder would lose its stale row. | internal/claim/needs.go `claimAssigned`; update.go:47 records `set.fields` by name | INFERRED, not probed. A card: decode the payload's top-level `claim`. |
| 3 | merge risk | 28e's e2e (100, 105, 106, 108, p25, 197) and its TestResponsibleBesideAgent ran without assign on claim. With both merged, a claimed ticket shows its claimer in the head too. | INFERRED | The merged tree owes those specs and the claim package once. |
| 4 | relayed | An agent assignee without write is still offered its ticket's review. R370 sends this to a card. | the lane's triage of TestNeedsReviewPeople | For a card. |

**Probes** (a scratch test, not committed, both engines green):
- A claim retried with its idempotency key gets the same reply and records one assignment.
- A ticket.update at the reply's `ticket_version` succeeds.
- When one claim is released and another agent claims, the first assignee stays, alone.
- A person's takeover of an agent's claim-made assignment leaves it (R370).
- A viewer's claim is refused and assigns no one.
- World.Check and the audit pass after all of these.

**Read, not run:**
- A real race was not run. Two claims are serialized by SQLite's writer gate and by PostgreSQL's workspace lock, which every write takes first (core/write.go `lockWorkspaces`). A ticket also has one live claim, so the second claim gets `claim_held` or finds an assignee.
- notification.list reads six event types and not ticket.updated (internal/needs/notify.go). So a claim notifies no one of its own assignment. The event is addressed to the claimer, as A9 addresses an assignment, and the CLI's wait leaves out its own events.
- WIP limits count claims, never assignees.

### Mutants (both engines; each restored, `cmp` clean)

| Mutant | Killed by |
|---|---|
| assignClaimer skips the assignee count and deletes the existing assignees before writing the claimer (it replaces) | TestAssignOnClaim at assign_test.go:89, "PA-3 is assigned [impl-1] at version 3; want [impl-2] at 2"; the review's probe (the second claimer) |
| assignClaimer skips the human-only check | TestAssignOnTakeover at assign_test.go:153, "PA-1 is assigned [impl-1] at version 2; want [] at 1" |
| claimAssigned matches any assignment, not only a claim-made one | TestCheckClaimRows at claimcheck_test.go:136, "lead's stale rows: [], want one" |

### Checks reconciled

- all-sqlite failed on TestOpenAPIMatchesCommit. all2-sqlite, run after the openapi was regenerated, supersedes it: 53 packages ok, exit 0.
- ct-pg failed on the ticket package at go test's default 10 minutes. pg7 supersedes it, run with -timeout 40m: claim, ticket, workspace, api, identity, item and needs ok.
- The guards log holds the five packages' cases, 493 of them, all as expected.
- Playwright: 85 passed, none skipped.
- fb43c63d and this section are text and owe no run.
