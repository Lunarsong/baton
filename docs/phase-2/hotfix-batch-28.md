# Hotfix batch 28: the install candidate

Batch 28's five reviewed branches are merged onto the installed build in the order 28d, 28a, 28c, 28e, 28b, with the reviews' small fold items (R367 to R372). Each branch was built on 8c95fc86, whose code the installed build holds. The installed side adds demos, deploy files, the rulings and the migrations' release pins, and no branch touches any of them. No branch adds a migration.

## The merges

| Merge | Branch | Conflicts and how they were resolved |
|---|---|---|
| 312bf09a | hotfix-batch-28d (BAT-130, BAT-134, BAT-146, the follow-ups) | None. |
| adf5bdd0 | hotfix-batch-28a (BAT-137, BAT-143 parts 2 and 3, BAT-128, BAT-125) | internal/proposal/guardcases.txt: 28d's `workspace_archived_hidden` rows and 28a's `proposal_floor` rows were both appended at the file's end. Both kept. |
| 5fc82a03 | hotfix-batch-28c (BAT-135, R368, R370) | internal/item/guardcases.txt: 28a's `item_plain_steps` rows and 28c's `assign_on_claim` rows. Both kept. |
| d20ec0b9 | hotfix-batch-28e (BAT-140, R369, R371) | internal/claim/guardcases.txt: 28c's `assign_on_claim` and `assign_on_claim_off` rows and 28e's `responsible_beside_agent` rows. Both kept. |
| f1d372cf | hotfix-batch-28b (the web: arcs, the items block, the app bar, the house dialog; R372) | None. It touches only web/ (25 files), two design pages and its own record. |

Git merged the rest without a conflict: api/openapi.json and web/src/api/schema.d.ts (all four server branches), docs/phase-1/api-reference.md, internal/api's register.go and ticket.go, internal/workflow/config.go (28a's `StateLabel` and agent rules beside 28c's `AssignOnClaim`), internal/needs/review_test.go and 28e's e2e specs. After each server merge, scripts/check-api-drift.sh found no drift: the committed description and types match what the registry generates, and the API reference has a row for each of its 180 operations.

## Semantic clashes

None found. What was checked:
- **28c's assign on claim with 28e's responsible human.** A claimed ticket now has its claimer as its assignee, so the ticket's head names the agent with its tag ("lead’s agent"). On the merged tree, 28e's TestResponsibleBesideAgent passes on both engines. So do 28e's e2e specs (100, 105, 106, 108, p25 and 197), desktop and phone, and 197 passes on WebKit.
- **28a's refusal labels with 28c's claim paths.** A claim's assignment changes no state and leaves `state_entered_at` and `state_entered_seq` as they were, so "a moment ago" reads the same after a claim. ticket.transitioned is written in one place, the move's own write in ticket/transition.go. That write is also the only one that sets `state_entered_seq` after a ticket is created. A claim's `move_to` therefore enters its state as ticket.transitioned, and the fold below still says "a moment ago" after one.
- **28a's required `expected_version` with 28c's writes.** Every Go package passes on both engines, and the web's typecheck passes with the field required.
- **28b with the server branches.** 28b's arcs specs (150 to 159) pass against the server with fold 3's labelled refusals. No e2e spec asserts a refusal's state by its id.

## The fold items

| # | From | Change | Commit | Red run |
|---|---|---|---|---|
| 1 | 28c review, finding 2 | `claimAssigned` (internal/claim/needs.go) decodes each event that mentions assignees, newest first. It skips one that does not set them: a ticket.created needs top-level `assignees`, a ticket.updated needs `set.assignees`. The first one that does set them counts as claim-made only when its own top-level `claim` is set. A ticket field named `claim` is never read as a claim. | 49dc7967 | `TestStaleRowFieldNamedClaim` (internal/needs) on both engines: "lead's stale rows: [], want one for PA-1, impl-1's". A person's assignment that also set a field named `claim` read as claim-made. Keep. |
| 2 | 28e review, finding 3 | e2e 197 is tagged @webkit. | e813c340 | None owed (a tag): 197 passes on WebKit. |
| 3 | 28a review, findings 3 and 4 | Every remaining refusal that named a state by its id now names it by its label, as BAT-128's do. The sites: human_only on a move (ticket/transition.go), the WIP and self-review confirmations, required_fields_missing on a move and on its proposal (ticket/propose.go), the open-wait refusals (one wait and several), arcs_permission_required (ticket/arcs.go), and the update and summary refusals that name the state a ticket is in, their fixes too (update.go, summary.go). "A moment ago" is said only when a move put the ticket in its state: the event at `state_entered_seq` is ticket.transitioned, not ticket.created. | c38f289e | `TestRefusalsNameStateLabels` (internal/ticket) on both engines, with Basic's states labelled: eight assertions red, one per site it covers. "Someone moved PA-1 to Backlog a moment ago" was said for a ticket just created, and "wont-fix", "ready", "in-review" and "building" were named by id. Keep. The open-wait and proposal sites were read, not tested. |
| 4 | 28a review, finding 6 | `ViewDeleteBody`'s `expected_version` is `nullable:"false"`: an integer, with null refused 400 validation_failed, as ticket.transition's is. A missing field still answers 428 version_required. gen-api and the drift check were rerun. | 5c286869 | `TestTransitionVersionRequired` (internal/api) now pins both bodies, and was red for ViewDeleteBody in the generated and the committed description ("[integer null]"). `TestViews` (internal/view) adds null → 400 and was red on both engines (it answered 428). Keep both. |

## Checks

The Go checks ran at 5c286869, the last Go commit; 28b's merge changes no Go file. The web checks ran at f1d372cf.
- gofmt: no file listed. `go vet ./...`: clean. TestImportGraph (internal/app): ok.
- scripts/check-api-drift.sh: no drift, 180 operations.
- Every Go package on both engines (`BATON_REQUIRE_PG=1`, PostgreSQL 17, `-timeout 40m`): 52 packages ok and one failure. The failure is tools/namescan's TestVocabulary, with five matches in four deploy/aws files. Neither those files nor tools/namescan differ from the installed build's (`git diff af8b0dde -- deploy/ tools/namescan` is empty), so batch 28 did not cause it. It goes to the coordinator.
- guard-check, each package alone, on both engines: claim 86 cases, ticket 204, proposal 94, item 51, needs 95, redact 42 and workspace 62. Every case was as expected. Proposal's two `ok*` cases, which failed first on a 500, are `code_reissued`'s, as before.
- Web: `npm ci`, then the typecheck passes. Vitest (`--maxWorkers=2`) passes 1,436 tests in 160 files. `npm run build` and check-bundle pass. The baton binary builds with the UI.
- Playwright on SQLite, `--workers=1`, against that binary:
  - Desktop and phone, on 28e's specs (100, 105, 106, 108, p25, 197), 28c's (174, 101, 104, 12, 143, 46, 16, p27, p26, 30) and 28b's (150 to 159, p35, p10, 72): 198 passed, 8 skipped by the specs themselves, none failed or flaky.
  - WebKit, the @webkit tests of 197, 154 and 158: 6 passed.

## Fold: the soak's WIP finding

check-all's third run on this candidate failed the soak on SQLite (`go run ./tools/soak -engine sqlite -rounds 1000`, seed 1) with one unexpected error: dev-1's move of PA-9 from ready to in-progress applied, though the soak's reading called for wip_limit_reached and no change since explained it. Run alone, the same command passed.

**The cause is the soak's count, not the product.** A column's WIP limit leaves out documents (R327) and the work a pause holds (R245). internal/ticket counts a column that way (`facts` in transition.go, `pausedWork` in arcpaused.go). The soak counted every ticket of the workspace by state (`readFacts` in tools/soak/facts.go). It took an applied move as explained only when a ticket moved out of the column (`explains` in ops.go). In PA, lead's focus changes pause the arcs that pool tickets sit under, and link.add's child-of re-parents pool tickets during the rounds. So when in-progress held paused work and stood at its limit of 6 by the soak's count, the soak predicted wip_limit_reached for a move the product rightly applied. In PA, in-progress seldom reaches 6: a 200-round probe saw at most 5. That is why the failure showed only once.
- Batch 28 did not bring it. tools/soak is unchanged since 27ba38f5, and batch 28 changes neither a column's count nor the focus.
- With in-progress's limit lowered to 2 (a temporary change, not committed), the soak fails the same way within seconds, at this candidate and at 27ba38f5 alike. At this candidate, lead's move of PA-11 applied while the soak counted PA-3 and PA-8 in in-progress. Both are under PA-13, which was paused with no exception, so the product counted neither.

**The change** (27c5a506, tools/soak only):
- The soak counts a column as its WIP limit does. `readColumns` reads the workspace's tickets and its focus in the reading's own transaction. `columnCounts` leaves out documents, and each ticket whose nearest arc, walked up to the first arc the focus lists, is a paused one. A smaller arc a pause excepts keeps running.
- `explains` also accepts a focus change, or a child-of link added or removed, between the reading and the move as explaining wip_limit_reached.
- The workflow model reads the arc and design types' names from the config.

**Tests**, both kept:
- `TestColumnCountsLeavePausedWorkAndDocuments` was red in all five cases with every ticket counted, as before.
- `TestExplainsWIPByAPause` was red with the focus change and the links taken out.
- With the limit lowered to 2, the soak was red at seed 1 before the change. After it, the soak passed 200 rounds at seeds 1 to 4.

**Checks** at 27c5a506:
- gofmt: no file listed. `go vet ./tools/soak`: clean. `go test ./tools/soak`: ok on both engines.
- No product package changed, so no guard-check is owed.
- The soak, 1,000 rounds, three times on each engine, all passed with no violation and no unexpected error:

| Engine | Seed | Requests | Commits |
|---|---|---|---|
| SQLite | 1 | 20,777 | 10,390 |
| SQLite | 2 | 20,622 | 10,258 |
| SQLite | 3 | 20,676 | 10,193 |
| PostgreSQL 17 | 1 | 20,635 | 10,440 |
| PostgreSQL 17 | 2 | 20,722 | 10,350 |
| PostgreSQL 17 | 3 | 20,708 | 10,188 |
