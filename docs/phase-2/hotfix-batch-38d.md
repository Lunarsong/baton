# Hotfix batch 38d: share a decision or an approval, to decide or to weigh in

BAT-184, ruling R406 part 4, with Weighs in from R407. Product-wide: it works the same on any operator's server. The design round's Option 2 (design-work: decision-audience, "share, at two levels"; pictures pair-2-share, pair-2-lean, pair-2-weigh) and its Config row (cfg-3) are the layout spec.

## 38d

### Premise (at 0b71aeef)

- **Addressees (38b).** A decision stores everyone it asks as `decision.addressees`, a JSON list of handles, role:<label> or any_human, the first kept in `addressee` (`internal/store/migrations/11700_decision_addressees.sql`; unreleased, so this batch may add 11701). `row.to()` reads it (`internal/decision/authority.go:52`); `updateRequest` writes it with the request's other fields and bumps the version (`internal/decision/lifecycle.go:655`). Raise checks each addressee with `addresseeMayNot` under the authority of the whole list (`internal/decision/raise.go:597-600`), naming who may in who_can; the cap is 10 (`maxAddressees`, `internal/decision/goesto.go`).
- **Goes to (38c).** `withGoesTo` (`internal/decision/goesto.go`) adds a kind's goes_to after the request's own, skipping (never refusing) one already asked, the raiser, one past the cap, one that names no person or held role (`goesToFault`), one that may not answer (`addresseeMay`), and one that would stop an addressee from answering (`answersAsAddressed` before and after); `goesToAdded` is the warning; `GoesToProblems` is config.change's check, registered by internal/app into `workspace.UseGoesToCheck`.
- **Ratification does not yet give "they choose, I confirm".** `settle` asks ratification only for an answer no human gave on the web, and only when the kind's ratification is set and not none (`internal/decision/answer.go:752-753`: `needs := !a.HumanBacked && k.Ratification != "" && ...`); `ratifierOf` reads the kind's ratified_by or the asker's person, never a ratifier stored on the decision (`answer.go:968`). A designer's answer on the web is human-backed, so under today's rule no ratification would be pending. Ratify and override are a person's, on the web (`authorizeAnswer`, `answer.go:229-251`). So "I confirm" needs a ratifier stored with the share that `settle` honours ahead of the kind and the human-backed skip (settled below).
- **Who may answer.** A person answers when the kind's roles admit them (`humanMay`, `authority.go:167`) and R50 lets them (`othersMay`, `authority.go:491`: always while others_may_answer is on); an agent when addressed and admitted (`checkPlain`, `authority.go:403`). `mayAnswer` (`authority.go:461`) drives decision.take, who_can and the quiet "may" line. Withdraw's authorization is the model for who may share: the raiser, or a person it is addressed to on the web (`lifecycle.go:683-696`).
- **Needs.** `waitingFor` (`internal/decision/queue.go:23`) says what a decision asks of a party (answer, final, ratify, may); `Owed` (`internal/decision/needs.go:82`) makes the Decide and Ratify rows and sets `For` (you, role, person) with `forOf`.
- **Approvals (R406 part 1).** An approval is a wait (`internal/wait/add.go:517`, `openApproval`): owed by the holders of the roles its approving edges name, or else by whoever sent it (`owed_by`, an actor:<id>); `owing.go` reads who owes it. Who may approve is the move's (ticket.transition's roles).
- **The web's Delegate… picker** is in the decision card (`web/src/pages/decide/DecisionCard.tsx:546`, the mode switch in `web/src/lib/decisions.ts:134`); Change kind… and Withdraw… are the page's actions (`web/src/pages/Decision.tsx:214`).
- **The floor** is `internal/auth/testdata/floor.json`: of the decision ops, decision.record and decision.reclassify are on it; decision.amend and decision.answer are not.

### Plan (parts, each committed and tested)

- **(a) Server, decisions.**
  - Migration 11701: `share` (a decision's or an approval's shares: subject, subject id, party, level decide or weigh_in, by, confirm, at) and `lean` (one leaning per person and subject: option, line, at), unique per (subject, subject id, party) and (subject, subject id, actor).
  - decision.share (`POST /v1/decisions/{key}/share`; to, level, confirm, expected_version): the raiser, a person it reaches (addressed, or the delegate) or an admin; open or delegated only. Decide adds each to addressees, checked as raise checks them (refused 422 no_eligible_answerer naming who may); Weigh in adds a weigh-in share. Event decision.shared.
  - decision.lean (`POST /v1/decisions/{key}/lean`; option, line of at most 200 characters): someone asked to weigh in; one per person, replaced until the decision is answered; refused once it is closed. Event decision.leaned.
  - 403 weigh_in_only: an answer from someone only a weigh-in share names.
  - "I confirm": the sharer ratifies the answer.
  - decision.get: shares and leanings; the answered event lists the leanings.
  - Needs: "for you, shared by lead" (shared_by on the Decide row) and "lead asks your view" (a lean row, counted until they lean).
- **(b)** DecisionKind.weighs_in: config check (as goes_to's, without the answer test: they lean), raise fill after goes_to, warning weighs_in_added.
- **(c)** Approvals: share to approve or to weigh in (approve or send back, with a line), on the same tables and rules; to approve adds only someone the move admits.
- **(d)** Web: the Share panel (the Delegate… picker), leanings on the decision page, the weigh-in card, Needs rows, history, Weighs in in Config's kind row.
- **(e)** Docs: the ops' docs, needs.get's row for an agent asked to lean ("lean, don't answer").
- **(f)** Pictures: Today | Built and Design | Built, at 1280 and 390, Graphite dark.

### Verification standard

- Each behaviour has a Go test red with its guard off (guardcases.txt) and green on: who may share; decide adds an addressee and refuses one who may not answer; weigh in adds a share; lean one per person, replaced, closed by the answer; 403 weigh_in_only; I confirm asks the sharer's ratification of a person's answer; decision.get carries shares and leanings; Needs rows and counts.
- Both engines; guard-check on internal/decision and internal/needs; Vitest and Playwright for the web parts.

### Decisions taken (declared)

- **"I confirm" is the sharer's ratification, and it blocks.** A share to decide with confirm stores the sharer as the decision's ratifier. An answer by anyone but the sharer then asks the sharer's ratification, human-backed or not, whatever the kind's ratification says (today's rule asks it only of an answer no person gave, which a designer's answer on the web never is), and the decision's waits stay open until the sharer ratifies or overrides: "they choose, I confirm" means nothing moves on until I confirm. Only a person confirms: an agent's share with confirm is refused (ratify is a person's, on the web).
- **Neither op is on the human-only floor.** The raiser, often an agent, may share, and an agent holding a shared role leans (Option 2's agents line). Sharing grants nothing the kind or the move refuses: a share to decide adds an addressee who must already be able to answer, checked as raise and amend check them (amend is off the floor too), and a weigh-in grants no answer at all; it narrows (weigh_in_only). So the floor neither grows nor shrinks, and floor.json is unchanged.
- **weigh_in_only.** Someone whose only link to a decision is a weigh-in share is refused an answer, even with others_may_answer on; anyone it asks (addressed, a holder of a role addressed, the delegate) answers as before. mayAnswer says the same, so who_can, decision.take and the quiet line leave them out.
- **Shares and leanings are tables**, keyed by subject (decision or approval), so part (c) reuses them.
- **A share to decide is checked as a raise is.** Each named must be a person who can write or a role such a member holds (an agent's handle is refused: an agent is asked through a role it holds), not the raiser; then everyone the decision would ask, the new ones and those it asks already, must be able to answer under the authority it would have (`addresseeMayNot`, raise's words and who_can), so a person added who would stop an agent addressee from answering is refused naming that agent. At most 10 asked, and at most 10 asked to weigh in.
- **Already asked is left out, not refused.** One already asked to decide is left out at either level; one already weighing in is left out of another weigh-in; a weigh-in shared to decide becomes one it asks (its share row moves to decide). Sharing never removes anyone. A share that adds no one writes no event and keeps the version.
- **A share bumps the decision's version** (the addressees, or the weigh-ins, changed); a leaning does not (it is outside the version, like decision.take).
- **A kind's weighs_in** (R407) names people and roles; config.change refuses an entry that names no person who can write, an agent, any_human, or a role no writer holds (in goes_to's words, with weighs_in). No answer test: they lean. A raise of the kind asks them, skipping anyone it asks to decide (after goes_to's fill) and the raiser, shared by the raiser with by_kind; the warning is `weighs_in_added` on `kind`: "Asked pat and role:designer to weigh in: a 'scope' decision asks their leaning (the kind's weighs_in in the config); whoever it asks decides." Their Needs row reads "impl-1 asks your view".
- **decision.list** with waiting_on=me lists a decision the caller is asked to weigh in on, marked `waiting_for: lean` with `shared_by`, until they lean, as Needs me counts it; never with `others` (the coordinator's ruling on review 38d's F2, which replaced the rule that it never listed one).
- **Approvals (c).** approval.share and approval.lean act on the ticket's open approval wait (`POST /v1/tickets/{key}/approval/share` and `/lean`), on the same tables (subject approval, the wait's id). Who may share: whom it is owed by, whoever sent it for approval (the mover it is owed to, or the person it stores as asking), or an admin. To approve adds only someone every approving edge naming roles admits (a person who acts; an arc's plan: an arcs approver, no role), else `422 no_eligible_answerer` naming who may; when the edges name roles every holder owes it already, so such a share adds no one, and it adds someone only where any person may approve. An agent's handle is `400 validation_failed`, as for decisions. Weigh in: a leaning (approve or send_back, a line of at most 200 characters), replaced until the move; one asked only to weigh in is refused a move along an approving edge (`403 weigh_in_only`, through the wait source's `ApprovalWeighIn` hook in ticket.transition's Authorize) and left out of the quiet "may" line. Neither op takes expected_version; approval.lean takes the decide scope, as decision.lean. Their events are the wait's (`approval.shared`, `approval.leaned`, on its ticket), at the wait's version: neither changes the wait's row, and the wait replay passes them by. They name the ticket, so they raise its updated_seq, as a decision's events do (a changed_since_seq scan and the board's refresh see a share or a leaning). The coordinator ruled this right: it follows the decision events' precedent, and a share or a leaning is a change people want to see. A wait check of their own rebuilds every approval's shares and leanings from them and compares shared_with and leaning (a redacted `approval.leaned` is compared by its event only). Leanings stay keyed by the wait, so they close with it; the move's event does not list them. The approver reads them by name in `wait.get` (`shared`, `leanings`).
- **The approval call for one asked to weigh in.** The ticket page and the board's ticket peek draw the approval call for an open approval wait even when the viewer may make no approving edge: it is then the weigh-in card for one asked to weigh in, and nothing for anyone else. The Needs row ("lead asks your view") lands on it.
- **namescan's allowlist.** approval.shared's and approval.leaned's user text is named in tools/namescan's allowlist (225a9b1d), mirroring decision.shared's and decision.leaned's; the coordinator ratified the entries.
- **The Needs row for an approval one only weighs in on** opens the ticket (`/t/<key>`), where the weigh-in card is, not the review step (`?review`), which for one with no move of theirs opened the move picker.
- **Redaction.** A leaning's line is a redaction target (`leaning`), a decision's or an approval's: its carriers are its subject's events (the decision's, or the approval wait's), an approval's is on the wait's ticket, an approval wait's events need its leanings' lines beside them, and a scan hit on a leaning names its decision's or ticket's key.

### Commits

| Commit | What |
|---|---|
| f05a2666 | This record's premise, plan and declared decisions |
| a3780522 | decision.share and decision.lean; 403 weigh_in_only (answer, mayAnswer, the queue); confirm's blocking ratification in `settle`; decision.get's `shared` and `leanings`; the answered event's `leanings`; Needs rows (`shared_by`, `lean`); migration 11701 (shared_with, leaning) with redaction and namescan coverage; the checker rebuilds addressees from decision.shared; gen-api and the API reference rows; Go tests and guard cases |
| 38ca5eda | DecisionKind.weighs_in: the config check and the raise's fill with weighs_in_added; Go test and guard cases |
| 41ad4209 | weighs_in on decision.amend and decision.reclassify (in place and on the successor), past those it is shared with already, with weighs_in_added; decision.raised, .amended and .reclassified list `weighs_in`; Replay rebuilds every share (party, level, sharer, by_kind, confirm) from the events and compares shared_with; view=card cuts shares then leanings from the last, counted under omitted; the seed rule (1,979 of 2,000 characters) and the raise doc say weighs_in asks for a leaning |
| 8e8cfb8f | Config's kind row: Weighs in after Goes to (cfg-3), with its Vitest; needs.get's lean row: an agent leans, does not answer (the row doc and the API reference) |
| d40a0159 | decision.share and decision.lean in plan section 2's table, their events in A10, weigh_in_only in the code count; gen-api |
| 9257f47f | approval.share and approval.lean; 403 weigh_in_only on the move; shared_by and lean rows under Approve; wait.get's `shared` and `leanings`; plan rows, A10, gen-api (186 operations); TestApprovalShare and five guard cases |
| 22bb1373 | Web: Share… and the Share panel on a decision and an approval card; the leanings line and leaners per option; the weigh-in card on a decision and an approval; leanings in the decision's answers; Needs rows; Vitest |
| 225a9b1d | namescan: approval.share's and approval.lean's text fields mapped, approval.shared's and approval.leaned's user text in the allowlist (TestAllowlistCoversTextFields failed at 2becb22f) |
| ec2a1300 | Web: the Share panel's picker is a chip input, as drawn (coordinator's call 1); SharePanel.test.tsx |
| 5135c6a6 | Web: Cmd or Ctrl+Enter on a weigh-in card sends the leaning, never decision.answer (call 3); SendKey.test.ts, ApprovalCall.test.tsx |
| 22d69115 | Web: the approval's weigh-in card for one who may make no approving edge, on the ticket page and the board's ticket peek, which passes the ticket key (call 2); ApprovalCall.test.tsx |
| 1d7746b3 | approval.share and approval.lean raise the ticket's updated_seq; guard approval_touch |
| 4aa2fc72 | The wait check over approval shares and leanings (call 4); guard replay_approval_shares |
| 3ba4afea | Redaction of a leaning's line, a decision's or an approval's (call 5); TestRedactLeanings; gen-api |
| cbd92c21 | Web: a pick in the Share panel closes its list, which dropped over the level choice (a press on Weigh in or Decide landed on a person); SharePanel.test.tsx |
| 7e7af471 | Web: Needs me's "lead asks your view" row for an approval opens its ticket, where the weigh-in card is, not the review step (which opened the move picker); needs.test.ts |
| 1c502046 | Web: fidelity to pair-2-share, -lean and -weigh: who leans under an option a row of its own across the options' grid (it pushed every option's words right), the weigh-in ask in --accent-bg, You lean B in the Send bar's type, the Share panel's type sizes and radios |
| 1538a666 | e2e 213: share to weigh in (two leanings, one by Cmd or Ctrl+Enter, no decision.answer request; leaners by name; the answer lists them), to decide with I confirm (lead ratifies), and an approval to weigh in (the Needs row lands on the weigh-in card; lead approves) |

### Checks

- gen-api and check-api-drift: none (184 operations), at 38ca5eda. go build, go vet (decision, workflow, api, namescan, redact) and gofmt -l: clean.
- Both engines (scripts/with-postgres.sh, BATON_REQUIRE_PG=1) at a3780522's code: internal/decision ok (127.5 s), internal/needs ok (88.8 s) (hotfix-81-work logs/a1-dec.log).
- SQLite at a3780522's code: internal/redact, internal/store/..., tools/namescan, internal/problem ok.
- After 38ca5eda: TestShare*, TestWeighsInKind and TestGoesTo* on SQLite ok. The owed full run (both engines, every package the brief names) started at 15:26 and was stopped when the quiet window began (logs/ab-go.log): not yet run.
- Not yet verified: since the ops and weighs_in were added, internal/workflow (DecisionKind's new field, Normalise), internal/workspace (config.change's path), internal/app (TestImportGraph), internal/auth (TestFloorPinned), internal/api, internal/apitest, internal/wait and internal/ticket have not run, and internal/decision has not run on PostgreSQL with 38ca5eda's code; guard-check has not run.

- Lane 2, after the quiet window, at 8e8cfb8f's code plus d40a0159's test-table fixes (hotfix-81-work logs/c2-go.log, both engines, BATON_REQUIRE_PG=1): internal/decision ok (735 s), internal/needs ok (524 s), internal/wait ok, internal/ticket ok (1,095 s), internal/workflow ok, internal/workspace ok, internal/app ok, internal/auth ok (TestFloorPinned: floor.json unchanged), tools/namescan ok, internal/redact ok. Failed, and fixed in d40a0159 (then internal/api and internal/problem ok on SQLite; neither has engine subtests): TestA10NamesEveryEvent (decision.shared and decision.leaned not in A10), TestRegistryDeclarations (share and lean not in plan section 2's table), TestEveryCodeHasStatusFixAndRetryRule (108 codes). internal/apitest: TestUpgradeFromLookWorld's "pat does not owe approval PA-7/PA-8" on both engines, fixed on candidate-38 (2fd42a49), not 38d's.
- guard-check, both engines, internal/decision and internal/needs (logs/c2-guard.log): 324 cases, every case as expected; two ok* (supersede_once, a 500 first) are older than 38d.
- gen-api and check-api-drift: none (184 operations). go build ./..., go vet (decision, workflow, api), gofmt -l: clean. Web typecheck ok; Vitest --maxWorkers=2: 189 files, 1,720 tests, one failing (the new Weighs in test's second save, which sent nothing: emptying the only change leaves nothing to save), fixed, the file 29 of 29.

- Lane 4, at 2becb22f, both engines, BATON_REQUIRE_PG=1 (hotfix-81-work logs/d1-go.log): internal/decision ok (587 s), internal/needs ok (436 s), internal/wait ok, internal/ticket ok (775 s), internal/workflow, internal/api, internal/app, internal/auth, internal/redact and internal/problem ok. tools/namescan failed (TestAllowlistCoversTextFields: approval.share's and approval.lean's fields unmapped), fixed in 225a9b1d. internal/apitest: TestUpgradeFromLookWorld alone, on both engines, candidate-38's (2fd42a49), not 38d's.
- Lane 4, at 3ba4afea, both engines (logs/d2-go.log): internal/wait, internal/redact, internal/app, internal/api and tools/namescan ok; internal/apitest TestUpgradeFromLookWorld alone, as above. guard-check, both engines, internal/decision, internal/needs, internal/wait and internal/ticket: 622 cases, every case as expected (decision 296, needs 227, ticket 512, wait 84 tests pass with every guard on, no PostgreSQL test skipped); the four ok* (supersede_once, wait_targets, a 500 first) are older than 38d.
- gen-api and check-api-drift at 3ba4afea: none, 186 operations. go build ./..., go vet ./... and gofmt -l: clean. internal/workflow, internal/auth and internal/problem ran at 2becb22f only: nothing since touches them. Web typecheck ok; Vitest --maxWorkers=2: 193 files, 1,731 tests, all pass (logs/d-vitest.log).
- Lane 5, the browser pass (hotfix-81-work pics38d, at 1280 and 390, lead's and ines's views, Graphite dark, beside the design's pair-2-share, pair-2-lean, pair-2-weigh and cfg-3). Found and fixed: the Share panel's list stayed open over the level choice after a pick (cbd92c21); the approval's "lead asks your view" Needs row opened the move picker, not the weigh-in card (7e7af471); who leans sat in the options' mark column and pushed every option's words right, about 217 px at 1280 (1c502046); type sizes, radios, the weigh-in ask's background (an undefined variable) and the lean bar's type (1c502046). Verified: the Needs row lands on the approval's weigh-in card with no dialog open, and the chips are picked by a tap on the phone project (e2e 213). cfg-3 matched as built. Differences that remain, each with its reason, are in hotfix-81-work shots/INDEX.md: the chip's × (call 1; at 390 the input then wraps under a role chip), Share…'s pressed state, the kit's primary Share button, who leans at a quarter of the width, the kit's avatars, the I confirm line.
- e2e, BATON_E2E_WORKERS=1, the UI and server built from the tree (web as at 1c502046): 211, 212 and 213 on desktop and phone, SQLite: 10 passed (logs/e-e2e-sqlite.log); PostgreSQL (scripts/with-postgres.sh, BATON_E2E_ENGINE=postgres): 10 passed (logs/e-e2e-pg.log).
- Web typecheck ok; Vitest --maxWorkers=2: 193 files, 1,732 tests, all pass (logs/e-vitest.log). No server code changed in lane 5, so no go build or gen-api.
- Pictures (f): hotfix-81-work shots/, INDEX.md: Today | Built and Design | Built for pair-2-share, pair-2-lean, pair-2-weigh and cfg-3, at 1280 and 390; Today a build at 0b71aeef.

### Red runs (guardtest build, BATON_GUARD_OFF, SQLite)

| Guard | Test | Red with it off |
|---|---|---|
| share_who | TestShareWho | dee's share (not asked, not admin) answered 200 |
| share_decide | TestShareDecide | after the share it asks [lead]; dee has no Decide row |
| addressee_may_answer | TestShareDecide | pat shared to decide a product-direction decision: 200 |
| weigh_in_only | TestShareWeighIn | ines's answer 201; she has no lean row |
| lean_row | TestShareWeighIn | ines's Decide empty, count 0 |
| lean_closed | TestShareWeighIn | a leaning after the answer: 200, replaced B |
| confirm_ratifies | TestShareConfirm | after ines's answer: no ratification pending, blocks [] |
| weighs_in_added | TestWeighsInKind | weighs_in_added absent |
| weighs_in_checked | TestWeighsInKind | config.change with weighs_in impl-1: 200 |
| weighs_in_added | TestWeighsInKindChange | after the amendment to scope, shared [pat] alone (both engines, c2-guard.log) |
| replay_shares | TestWeighsInKindChange | the world's check: the decision rows and their events differ (both engines) |
| card_shares | TestCardBudgetsShares | the card is 13,270 bytes |
| (the field absent) | ConfigCards.test.tsx, Weighs in | with 8e8cfb8f's parent ConfigCards.tsx: no cfg-kind-weighs-scope input (expected -1 to be 2) |
| approval_share_who | TestApprovalShare | pat's share (neither owes it nor sent it) answered 200 (logs/c3-red.log) |
| approval_share_owes | TestApprovalShare | after the share to pat, owed_by [lead] |
| approval_share_may | TestApprovalShare | pat shared to approve an owner-only move: 200 |
| approval_weigh_in_only | TestApprovalShare | dee's move to approved: 200 |
| approval_lean_row | TestApprovalShare | dee's Approve row: nil |
| (needs words) | share.test.ts, words the Needs rows | with 22bb1373's parent needs.ts: "for you" (logs/c3-vitest-red.log) |
| (the chip input) | SharePanel.test.tsx, both tests | with 2becb22f's SharePanel.tsx: "expected <select …> to be null"; no option to pick (logs/d-sharepanel-red.log) |
| (the send key) | SendKey.test.ts | sendKeyAction with the parent's rule (return p.onSendKey): "expected [Function answer] to be [Function lean]" (logs/d-web-red.log) |
| (approval key, no moves) | ApprovalCall.test.tsx, three tests | with 2becb22f's ApprovalCall.tsx: Cmd+Enter posts nothing (0 calls); without moves, "Cannot read properties of undefined (reading 'primary')" (logs/d-web-red.log) |
| approval_touch | TestApprovalShare | the ticket check: "updated_seq is 9, its events say 14" (logs/d-go-red.log) |
| (panel list) | e2e 213, all three tests | at 0ee5bc70's build: the click on share-level-weigh_in or -decide is intercepted by an open share-option (logs/e-red1.log); SharePanel.test.tsx at 0ee5bc70's SharePanel.tsx: "expected [ 'ines', 'omar' ] to deeply equal []" (logs/e-sharepanel-red.log) |
| (lean row link) | e2e 213, the approval test | at cbd92c21's build: getByRole('dialog') count 1, wanted 0 (logs/e-run2.log); needs.test.ts at cbd92c21's needs.ts: "expected '/t/PA-9?review&from=needs' to be '/t/PA-9'" (logs/e-rowhref-red.log) |
| (leaners' column) | e2e 213, the weigh-in test | at cbd92c21's build: option A's words at x 456.98, wanted 240 (logs/e-leaners-red.log) |
| replay_approval_shares | TestApprovalShare | dee's share made approve, dee's line changed: "the check says <nil>" (logs/d-go-red.log) |
| (redaction, parent code) | TestRedactLeanings | at 2becb22f: the scan's hits on both leanings name ""; redaction.plan 400 (leaning not a target) |
| (locate) | TestRedactLeanings | locate.go at 2becb22f, the rest fixed: redaction.plan 500 (SELECT ticket_id FROM leaning) |
| (eventRows) | TestRedactLeanings | occur.go at 2becb22f, the rest fixed: approval.leaned's occurrence needs [] (logs/d-go-red.log) |

## Fold (review 38d)

Review 38d round 1 asked five should items (F1 to F5); the coordinator ruled each. This fold fixes those and nothing else. Logs are in the fold's scratch folder, fold1/logs.

### Premise (at b3449c0d)

Each finding was confirmed against the code before any change; none was contradicted.

- **F1.** `internal/needs/source.go:69-77` marked each ticket with the row's section whatever `r.Lean` said, and `sectionRank` (:19) had no entry for a leaning, so dee, asked only to weigh in on PA-1's approval, read `owed_by_me: approve`. The enums at `internal/api/ticket.go:184` and :376 had no lean. `web/src/pages/Board.tsx:1447` sent approve to `reviewHref`, the review step, whose move she is refused. The Approve tab row (`ApproveTab.tsx:224-230`) read Review and "moved here by…"; its link was fixed at b3449c0d.
- **F2.** `internal/decision/read.go:631-632` turned a lean into "" for waiting_on=me, so the row was dropped. `DecisionRow.waiting_for` (`internal/api/decision.go:947`) had no lean, and no row named the sharer. `Decide.tsx:159` takes the tab's list from decision.list and :333 its count from needs.get. The other waiting_on=me readers are `Decision.tsx:94` (Next), `useDecisionQueue` (`MoveFlow.tsx:120`, `DecisionsBlock.tsx:47`) and `useDecisionsWaitingOnMe` (`DecisionsBlock.tsx:268`, the ticket's in-place answer cards).
- **F3.** `internal/decision/check.go:272` passed decision.leaned by. Its redacted branch (:143-161) continues before the switch, and the final loop skips `check.RedactedObjects`, so a leaning on a decision with any redacted event would go uncompared. `internal/wait/sharecheck.go:36-168` is the approval side's model. A leaning row is only inserted or updated (`internal/decision/share.go:490-493`), never deleted, so each leaner's last event rebuilds it.
- **F4.** `weighInOnly` (`internal/decision/share.go:169-179`) counted only those it asks and its delegate. It is called by the answer (`answer.go:195`), `mayAnswer` (`authority.go:466`), the leaning's authority (`share.go:440`) and `waitingFor` (`queue.go:57`, before the escalation branches). `humanMay` (`authority.go:167`) admits an admin once escalated, and `othersMay` (:491) exempts them. In a test world lead is the one admin and holds owner (`internal/apitest/apitest.go:117`).
- **F5.** `shareRules` had no check for a confirm that adds no one, and `shareApply` answered 200 with `added []` and stored nothing. The web toasts "Everyone named is asked already." (`Decision.tsx:365`). The Share panel catches a refusal into its ProblemNotice (`SharePanel.tsx:89-99`, :188). No existing 422 code fits, and validation_failed is 400.

Plan: F3, F5 and F4 on the server first, then F1 and F2, which change the API's enums and the web. Each change gets a guard and a test, red with the guard off.

### Dispositions

| Finding | Commit | What changed |
|---|---|---|
| F3 | f75d34b4 | `Replay` ends with `replayLeanings`. It rebuilds each (decision, leaner)'s last option and line, at its event's seq, from decision.leaned. It compares them with leaning's rows of subject decision for every decision, including one with redacted events. A redacted leaned event is compared by its event only (the seq marker), as the approval check does. Guard `replay_leanings`, tamper block in TestShareWeighIn (option and line changed behind the event, then put back). TestRedactLeanings covers the redacted case. |
| F5 | e253ee42 | New code `confirm_adds_no_one` (422; codes 108 to 109). shareRules refuses a decide share with confirm whose `added` is empty: "Everyone named is asked PA-D2 already, so the share adds no one, and confirm needs someone new…", field confirm. decision.share's errors and the API reference name it. Guard `confirm_adds`, case in TestShareConfirm (the review's P4: the refusal, the version kept, pat's answer settled with no ratification asked). The web needed no change: the Share panel shows the refusal and stays open, and a SharePanel Vitest case now pins that (green before and after). |
| F4 | c3e321bc | `weighInOnly` takes `escalated`: an admin (a person who writes) once the decision has escalated is not "only weighing in", so they answer as escalation lets them, and `waitingFor` gives them the answer row, not the lean row. Those it asks, the delegate and the ratifier were already outside the check (a ratify answer and a closed decision skip it). Guard `weigh_in_escalated`, TestShareWeighInEscalates: the review's P1 (ops-1, an admin without owner) and the single-admin case (lead, the only admin, asked by impl-1 to weigh in on a scope decision asked of a silent pat). The leaning's authority keeps the narrow test (`asksWeighInOnly`), so such an admin may still lean. The web's `decisionWeighIn` gives them the answer card once escalated (share.test.ts). The API reference and the share level's doc say so. |
| F1 | 7dbfdc91 | A row with lean marks its ticket `owed_by_me: lean`, ranked after every action (`api.OwedLean`; both enums). This covers a decision the ticket waits on as well as its approval. Guard `owed_lean`, board.get assertion in TestApprovalShare (dee lean, pat approve). Web: the chip reads Weigh in with the comment mark. `forYouHref` (moved to lib/review.ts) opens the ticket for an approval and the decision's card for a decision, never the review step. The Approve tab row reads Weigh in and "lead asks your view" (`approvalRowWords`). ReviewStep's next-to-review list (owed_by_me approve) leaves lean cards out. |
| F2 | 49b08c1e | decision.list waiting_on=me keeps a lean as `waiting_for: lean` with `shared_by`, but never with `others`. Guard `list_lean`, TestShareWeighIn (listed with lean and lead before the leaning, not on the quiet line, gone after it). Web: the Decide row carries the badge "lead asks your view". A lean row stays out of a batch, out of the phone's card opened in place (it opens /d/KEY, where the weigh-in card is), and out of the ticket page's decisions waiting on the viewer. The declared decision above and the API reference state the new rule. |

### Red runs (guardtest build, BATON_GUARD_OFF, SQLite; fold1/logs)

| Guard | Test | Red with it off |
|---|---|---|
| replay_leanings | TestShareWeighIn | "ines's option changed: the check says <nil>", and the same for the line (f3-red.log) |
| confirm_adds | TestShareConfirm | decision.share: 200 with added [] (f5-red.log) |
| weigh_in_escalated | TestShareWeighInEscalates | ops-1's Decide after escalation is a lean row; ops-1's answer is 403 weigh_in_only (f4-red.log) |
| owed_lean | TestApprovalShare | dee's board marks PA-1 "approve"; want lean (f1-red.log) |
| list_lean | TestShareWeighIn | ines's decision.list waiting_on=me: []; want PA-D1, lean, shared by lead (f2-red.log) |
| (web, F4) | share.test.ts | at c3e321bc's parent: the escalated admin's card is a weigh-in (f4-vitest-red.log) |
| (web, F1) | review.test.ts, ApproveTab.test.ts | without the lean case: forYouHref undefined for an approval and a decision; the row reads Review (f1-vitest-red.log) |

### Checks

All at 49b08c1e, run by fold1/final.sh after the peer's quiet window, with the load gate under 30 (fold1/logs/final.log).

| Check | Result |
|---|---|
| gen-api, check-api-drift | both exit 0; nothing left to commit in api/, web/src or docs/phase-1 (c-genapi.log) |
| go build ./..., go vet ./..., gofmt -l | exit 0; gofmt lists nothing (c-vet.log) |
| go test -count=1 -timeout 45m, both engines (with-postgres.sh, BATON_REQUIRE_PG=1) | ok: internal/decision 401 s, needs 316 s, wait 163 s, ticket 554 s, api 28 s, app 214 s, auth 4 s, redact 301 s, problem 4 s (c-go.log) |
| guard-check on internal/decision, internal/needs and internal/wait | 404 cases in 3 packages, every case as expected; decision 299, needs 227 and wait 84 tests passed with every guard on, 0 PostgreSQL skipped; the fold's five guards fail their tests on both engines when off (c-guard.log). The four ok* rows (supersede_once, wait_targets) predate the fold. |
| web typecheck, Vitest --maxWorkers=2 | tsc exit 0; 194 files, 1,739 tests passed (c-tsc.log, c-vitest.log) |
| Playwright 211 and 213, desktop and phone, SQLite, BATON_E2E_WORKERS=1 | 8 passed, on a binary of 49b08c1e with its web build (c-build.log, c-e2e.log) |

TestUpgradeFromLookWorld (internal/apitest) is not run here: its fix, 2fd42a49, is on candidate-38, not on this branch.

## Install

Installed with hotfix-batches 38c, 38d and 39b (candidate-39) as 94e0790a at 2026-11-14 08:54. The full check passed at 0f59cd4c and f96da5db, in candidate-39 runs 1 to 5: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,323 lines), 1,295 browser tests on SQLite and 1,295 on PostgreSQL, the screens (228), 21 demos, the soak on each engine and the names check. Load failures each passed alone: the guard check's slow-request line and e2e 198's request count, which sits at its limit. Two tests needed fixing:
- e2e 44 read the approval's config.changed from one page of config events, which the 16 KB page limit now cuts off before it; it reads the event by its seq (4fedfd19).
- The polish screens held the answer behind "1 new entry" with the pointer, which the answered-question bar moves off the timeline; they hold it with the focus in the composer (7671667d).

It was rehearsed on a copy of live data (migration 11701 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
