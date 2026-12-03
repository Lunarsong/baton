# Hotfix batch 38a: Needs me counts what is asked of you

BAT-184, ruling R406 part 1 (who sees what). Product-wide: it works the same on any operator's server. The design round's pictures (design-work: decision-audience, Option 1) are the layout spec.

## Premise (at ceeca7e6)

- **Decisions.** Decide counted every decision a person may answer: `waitingFor` (`internal/decision/queue.go`) gave "answer" to any person a human-only decision's kind admits, and `others_may_answer` is on by default, so a decision asked of lead was counted for every member too. A Decide row did not say whom it was asked of.
- **Approvals.** An approval wait whose approving edges name no roles was owed by any human (`internal/wait/owing.go`, `approvalParty`), so every person counted every approval.
- **Proposals.** A pending proposal went to every person whose access may approve it (`internal/proposal/needs.go`).

## The change

Server:
- **Decide counts a decision only for whom it is asked of:** the person, a role's holders, the delegate, or every person for `any_human`. A human-only decision asked of an agent, or of a role only agents hold, stays every person's (`addressedToPerson`).
- **Escalation:** an escalated decision also counts for every person its kind lets answer, the admins included. With `others_may_answer` off, one asked of a single person counts after escalation only for that person, the admins and its delegate, because R50 refuses anyone else's answer (`othersRefused`, in the open and the delegated branches of `waitingFor`).
- **A decision is asked only of someone who may answer its kind.** `decision.raise`, and `decision.amend` when it changes the addressee or the kind, refuse a person who may not answer the kind, or a role none of whose holders may, with 422 `no_eligible_answerer` on `addressee`. For example, `product-direction` (role owner) cannot be asked of a member without the role. The detail names the kind and the role that answers it, `who_can` names who holds that role, and the fix says to address one of them or choose another kind. A decision already open keeps its addressee. Guard `addressee_may_answer`.
- **Each Decide and Approve row says whom it is for:** `for` is `you`, `role` (asked of a role the viewer holds; `owed_by` names it, the one the viewer holds when an edge names several) or `person` (an agent the viewer answers for sent it; `by` names the agent). It is absent on a row not asked of the viewer, whose `owed_by` names whom it is for.
- **An approval is owed by the roles its approving edges name, or else by whoever sent the ticket for approval:** the person, or the responsible person of the connection an agent moved it through (`any_human` when there is none). The wait stores that asker in `owed_by` (`actor:<id>`) only when no edge names roles. This holds for a move, a create, turning `awaits_human` on, and a remap into a state that awaits a human.
- **Proposals follow the same rule:** owed by the roles the move names, else by the sender's person while they may approve it, else by every approver. When the move names roles, a row is `for` `role`, and `owed_by` names the first of those roles the viewer holds.
- **The arc rollup names the same person.** An approval wait that stores no asker (one opened before the asker was stored) reads it from the event that moved the ticket in, as Needs me does.
- **The quiet line.** `needs.get` gives Decide and Approve `others` (how many the viewer may still answer or approve, asked of someone else, never counted) and `others_of` (whom, most first, at most four: a fourth means "and others"). With `others_may_answer` off there is no Decide quiet line. `needs.get` with `others=true` and `section=decide|approve` pages those rows, its count 0; `others` without one of those sections, or with `fields`, is 400 `validation_failed`. `decision.list` with `waiting_on=me&others=true` lists the quiet decisions.

Web:
- A row's first fact says whom it is for: "for you", "for you, as designer", "for you, as impl-1’s person", or "for lead" on a row asked of someone else.
- The quiet line sits under Decide's and Approve's rows ("1 more you may answer, asked of sam. Show"; "1 waits on lead. Show"), and inside an empty section's one line ("Nothing to approve. 1 waits on lead. Show"). Decide's Show opens `/decide?others=1`, which says "Asked of someone else, not counted" with Yours to go back. Approve's Show opens the rows in place, read with `needs.get` `others`, at most 50, and says "And N more." past them. On a phone, or on a touch screen, each Show is a 44-pixel target.

Decisions taken:
- No migration and no backfill write: the wait replay check (`internal/wait/check.go`) compares each row's `owed_by` with its `wait.added` payload. An approval wait opened before the asker was stored reads it from the event at the ticket's `state_entered_seq` (`enteredAsker`).
- A proposal's asker is read when it is read (`proposed_by`, its kind and connection). A move naming roles is owed by everyone who may make it.
- The asker is stored only when the approving edge names no roles.

## Pictures

In the lane's evidence folder (`shots/`, with `INDEX.md`), not committed: Today | Built and Design | Built, for lead and for sam (a member), at 1280 and 390, Graphite dark, with what changed outlined: `pair-today-built-{lead,sam}-{1280,390}.png` and `pair-design-built-{lead,sam}-{1280,390}.png`. Today and Design are the design round's (the build before R406, and Option 1 drawn). Built matches the design: lead counts 3 (Decide 2, Approve 1, "for you, as impl-1’s person"), sam counts 1, and the quiet lines read as drawn.

## Commits

| Commit | What |
|---|---|
| 3014c40a | Server: Needs me counts what is addressed to you; the quiet line (`others`, `others_of`); approval and proposal askers |
| 992e46bb | The asker stored only when no role owes the approval; a role no person holds stays every person's; `needs.get` `others`; `others_of` at most 4; web: whom each row is for, the quiet line and its Show; gen-api |
| 312602be | Tests: an edge naming two roles (the holder of the second sees that role); approval waits that `awaits_human` and a remap open are owed by the sender's person |
| c7a370d5 | Approve's quiet rows say how many more there are past the 50 they read |
| 45ff61f2 | e2e 210: two people's Needs me |
| 25f5d682 | Review: with `others_may_answer` off, an escalated decision asked of one person counts for that person and the admins alone (`othersRefused`) |
| 62e5e8e2 | Review: a row's "for you" is bold, as the design draws it; the quiet line's Show is described by its words (`aria-describedby`) |
| ca56bc02 | Fold: a decision is raised, or amended to ask, only of someone who may answer its kind (422 `no_eligible_answerer`; guard `addressee_may_answer`) |
| 123ac86d | Fold: the delegated and escalated branch of `waitingFor` refuses whom R50 refuses, keeping the one it was asked of |
| 880ac350 | Fold: tests for an approval and a proposal whose asker may no longer approve them |
| cdb555fd | Fold: the arc rollup reads an approval's asker from the event that moved the ticket in when the wait stores none |
| a325347e | Fold: a proposal whose move names roles is for the viewer as the role they hold |
| 2d170635 | Fold: Decide's quiet-line Show is a 44-pixel target on a phone or a touch screen |

## Checks

| Check | Result | Red run |
|---|---|---|
| `go vet ./...` | clean, at c7a370d5 | |
| `internal/api`, `decision`, `needs`, `proposal`, `wait`, `ticket`, `identity`, `app` and `tools/namescan` whole, both engines (`scripts/with-postgres.sh go test -count=1 -timeout 45m`, PostgreSQL 17) | all pass, at c7a370d5 | |
| `TestNeedsMeWhoSeesWhat`, `TestApprovalForWhoSentIt` | pass | red on the mutants under Tests added |
| `scripts/with-postgres.sh scripts/guard-check.sh` on `decision`, `wait`, `proposal`, `needs` and `ticket` | every test passes with every guard on, both engines; 659 cases in 5 packages, every one as expected. 6 are marked `ok*` (a 500 or a panic first), `wait_targets` among them; R406's three guards fail first on their assertions (next row) | |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/api` | 27 tests pass with every guard on, both engines, none skipped; 4 cases, every one as expected. `internal/app` and `internal/identity` did not change; their tests pass whole (above) | |
| `owed_addressed`, `approval_asker`, `proposal_asker` off, both engines (`BATON_GUARD_OFF`, `-tags guardtest`) | | each red: `owed_addressed` counts 3 decisions for lead and for pat (want 2), and none on the quiet line; `approval_asker` gives the approval to `any_human`, so pat counts it, and so does `TestApprovalForWhoSentIt` on the move, `awaits_human` on and the remap; `proposal_asker` has pat count the proposal and lead's row lose "person" |
| `scripts/gen-api.sh`, then `git diff` on `api/` and `web/src/api/` | no change | |
| `scripts/check-api-drift.sh` | no drift; the API reference has a row for each of its 181 operations | |
| `npm run typecheck` | passes, at c7a370d5 and at 45ff61f2 | |
| Vitest, all (`--maxWorkers=2`) | 176 files, 1,628 tests pass, at c7a370d5 | `Quiet.test.tsx`: 1 failed before c7a370d5 |
| `npm run build` | built; check-bundle passes | |
| `npm run guard-check` (web) | 203 cases as expected | |
| e2e 210, desktop and phone (`--project=desktop --project=phone --workers=1`) | 2 pass, on a binary of c7a370d5 | |
| The 70 e2e specs that touch Needs me, Decide or approvals (those naming a Needs me section, `/decide` or `awaiting-approval`; 210 among them), desktop and phone (`--workers=2`) | 431 pass, 38 skipped (tagged for the other project), at 45ff61f2 | |
| Fold, `go vet ./...` (logs in the fold's evidence folder, `fold/`) | clean, at a325347e | |
| Fold: `internal/decision`, `needs`, `proposal`, `ticket`, `wait` and `api` whole, both engines (`scripts/with-postgres.sh go test -count=1 -timeout 45m`) | all pass, at a325347e | |
| Fold: `scripts/with-postgres.sh scripts/guard-check.sh` on `decision`, `needs`, `proposal`, `ticket` and `wait` | every test passes with every guard on, both engines; 661 cases in 5 packages (the 659 before, and `addressee_may_answer` on each engine), every one as expected; 6 marked `ok*`, as before | `addressee_may_answer` off: `TestRaiseAddresseeMayAnswer` raises `product-direction` to pat (201) |
| Fold: the focused tests on SQLite, then each change taken out, restored and compared with `cmp` | each green | red: the delegated branch without the R50 check (sam counts the decision), and without the addressee kept (pat does not); `askerParty` without `acts()` (M3c: lead and pat lose the approval); the proposal fallback always taken (M4b: they lose the proposal); the rollup without the entering event (`any_human`); the proposal row without its role (`for` `you`) |
| Fold: `scripts/gen-api.sh` and `git diff`; `scripts/check-api-drift.sh`; `npm run typecheck`; Vitest (`--maxWorkers=2`); `npm run build`; `npm run guard-check` | no change; no drift; passes; 176 files, 1,628 tests pass; built; 203 cases as expected | |
| Fold: e2e 210, phone, on the lane's binary of c7a370d5 | | red: Decide's Show is 37 by 22 pixels |
| Fold: e2e 210 and the Needs me and Decide specs (47, 48, 54, 58, 123, 128, 155, 172, 187, 32, p21, p28, 35), `--project=desktop --project=phone --workers=2`, on a binary of a325347e with 2d170635's CSS | 62 pass, 4 skipped | |

## Tests whose expectations changed because of R406

- `internal/needs`: `TestNeedsMeSections` (pat counts 1; the quiet lines are 1 of lead each).
- `internal/wait`: `TestApprovalWaitLifecycle` and `TestOwedMatchesBlocked` (owed by lead, impl-1's person; pat owes nothing); `TestTicketListWaitFilters` (`actor:pat` no longer lists the approval; `actor:lead` does).
- `internal/proposal`: `TestDocProposalApprovers` (write-2 is on the quiet line); `TestAgentProposesFocus` (lead owes it, dev is quiet); `TestItemUpdateProposal`; `TestTicketMoveApproval` (pat finds it through `needs.get` `others`).
- `internal/ticket`: `TestRollupApprovalWaitsOnAPerson` (with no role it reads "lead"); `TestTicketWorkflowEditsLeaveArcs`; `TestAwaitsHumanLeavesDocs` (`owed_by` is now stored as `actor:...`).

## Tests added

- `internal/needs/audience_test.go` `TestNeedsMeWhoSeesWhat`: keep. Both engines; guards `owed_addressed`, `approval_asker` and `proposal_asker`. Its edge naming two roles (owner, reviewer) was green before 312602be; its red is a mutant, `approvalFor` taking the first role whether held or not: rae's row read `role/role:owner`.
- `internal/wait/remap_test.go` `TestApprovalForWhoSentIt`: keep. Guard `approval_asker`. Green before 312602be; red on two mutants: the `awaits_human` and remap paths storing `any_human` (lead's row `you/any_human`, and pat owes it), and the person check reading who added the wait instead of whom it is owed to (`you/lead`).
- `web/src/pages/needs/Quiet.test.tsx`: keep. "Says how many more there are" was red before c7a370d5 (no `needs-quiet-more`).
- `web/src/lib/needs.test.ts` (`forWords`, `quietWords`): keep.
- `web/e2e/210-needs-who-sees-what.spec.ts`: keep. Desktop and phone. Not run against a build before R406; the Today pictures show that build's Needs me for the same world. Its phone check that Decide's Show is at least 44 by 44 pixels was red on the lane's binary (37 by 22).
- `internal/decision/raise_test.go` `TestRaiseAddresseeMayAnswer`: keep. Both engines; guard `addressee_may_answer`. Red with the guard off.
- `TestNeedsMeWhoSeesWhat`'s sections for escalation with `others_may_answer` off: keep. The open branch was red before 25f5d682; the delegated branch was red with the change taken out (sam counted it), and with the addressee not kept (pat did not).
- `internal/needs/audience_test.go` `TestNeedsMeAskerWhoMayNotApprove`: keep. Red on M3c and on M4b, each on its own row.
- `TestRollupApprovalWaitsOnAPerson`'s wait storing no asker, and `TestMoveProposalSeenByEdgeRoles`'s row for qa-1: keep. Each red with its change taken out.

## Found

- `decision.reclassify` changes an open decision's kind in place without the raise's check, so a reclassified decision can ask someone who may not answer its new kind.
- The arc rollup names an approval's asker even when they may no longer approve it (a viewer, or disabled), where Needs me gives the approval to every person who may approve it.
- On the phone, the design's and the build's quiet-line outline label sits over the Approve heading: a drawing artifact of the pictures, not the page.

## Install

Installed with hotfix-batches 38a, 38b and 39a and the parallel guard check (candidate-38) as 144f68db at 2026-11-13 18:45. The full check passed at 2fd42a49 and 0fbbfef6, in candidate-38 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,199 lines, 87 minutes), 1,283 browser tests on SQLite and 1,283 on PostgreSQL, the screens, 21 demos, the soak on each engine and the names check. The check found two tests that still expected the old rule, where any person owes an approval: the look world's upgrade test (fixed at 2fd42a49) and e2e 201 (fixed at 0fbbfef6); under R406 an approval is owed by whoever sent it. Rehearsed on a copy of live data (migration 11700 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
