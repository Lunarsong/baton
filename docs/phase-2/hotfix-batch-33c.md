# Hotfix batch 33c: the floor counts writable_by; busy reads ridden out

BAT-172, and two follow-ups of batch 33b under R394. Product-wide: it works the same on any operator's server.

## Premise (at 23abfe79)

- **BAT-172.** `internal/workflow/floor.go:86` (`FloorChanges`, ruling R82b) counted a name dropped from `human_only_fields` as lowering the human-only floor, but nothing about a field's `writable_by`. A field is made people-only through `writable_by: human` (`internal/ticket/fields.go:296`, `humanOnlyField`; enforced at `internal/ticket/update.go:55`, `create.go:154` and `transition.go:286`), so a `config.change` proposal that took `writable_by` off such a field was proposable and approvable.
- `FloorChanges` has one caller, `internal/proposal/floor.go:89` (`floorProblem`), reached when a proposal is made (`internal/proposal/create.go:186`) and again when a person approves it (`internal/proposal/hook.go:208`). A person's own `config.change` (`internal/workspace/config.go:172`, a floor operation: web session, admin) never consults it: a person lowers the floor directly, on the web (R82b). So the paths are the proposal's two, and the person's direct change keeps its behaviour.
- **The soak's follower.** `tools/soak/ops.go:1256` (`follow`) failed the run on any feed answer that was not a success, a 503 busy included. The soak's clients never retry (`tools/soak/world.go:148`, `MaxAttempts: 1`).
- **A read whose connection is lost.** `internal/core/read.go:342` (`readErr`) answered 503 busy for `store.IsBusy`, but `store.IsConnLost` (`internal/store/store.go:358`) fell through to a counted 500 internal. A write maps it to 503 busy (`internal/core/write.go:132`, `classConnLost`).

## The change

- **The floor counts writable_by (BAT-172).** `FloorChanges` lists, by field name in sorted order, each field whose `writable_by` is `human` in the config in force and is anything else in the next, at `fields.<name>.writable_by`: "agents could write the field <name>, which only a human writes now". A proposal doing so is refused 422 `not_proposable` when it is made and when it is approved, as a dropped `human_only_fields` name is. Removing the field lowers nothing (nobody can write it), as removing an edge or a state lowers nothing. A person makes the change directly, as before. Guard `proposal_config_floor`'s text names writable_by; two cases join `internal/proposal/guardcases.txt` per engine.
- **The follower rides out a busy read.** `follow` reads through `followFeed`. A feed read answered 503 busy and retryable is sent again after `busyWaits`, the web's waits (`web/src/api/client.ts`, `busyDelays`): its retry_after held between 250 ms and 2.5 s (1 s when it gives none), then 2.5 s, then 5 s. The tries start again after a read that succeeds. A read still busy after three tries, or any other refusal, fails the run as before. The wait ends with the run.
- **A read whose connection is lost is busy.** `readErr` maps `store.IsConnLost` to 503 busy, retryable: "<op> lost its database connection; nothing was changed.", fix "Retry in a moment." It is not counted as an internal error. Guard `read_conn_lost_busy`, with its cases in `internal/core/guardcases.txt`.

## Commits

| Commit | What |
|---|---|
| 36059c96 | The floor counts writable_by: `FloorChanges`, guard text, `TestFloorChanges` cases, `TestConfigProposalCannotLowerFloor/writable_by` and `/writable_by_at_approval` |
| aedd849b | The soak's follower retries a busy read: `followFeed`, `busyWaits`, `TestFollowerRidesOutBusy` |
| 82582a37 | A read whose connection is lost answers busy: guard `read_conn_lost_busy`, `TestReadConnLostIsBusy` |

## Checks

| Check | Result | Red run |
|---|---|---|
| `TestFloorChanges` (no engine) | 24 cases pass | red at 23abfe79: `writable_by` found no floor change. The holds cases "a human-only field removed" and "a new field writable by agents" passed before too |
| `TestConfigProposalCannotLowerFloor`, both engines | pass | red at 23abfe79 on both engines: `writable_by`'s proposal was stored (201); `every_change` counted 15, not 16; `writable_by_at_approval`'s approval applied the config (200) |
| `TestFollowerRidesOutBusy` | 4 cases pass | red with `followFeed` before its retry: the three busy cases failed on "feed PA: 503", no waits |
| `TestReadConnLostIsBusy`, both engines | pass | red at 23abfe79 on both engines: 500 internal, counted |
| `go test` whole: `./internal/workflow`, `./internal/proposal`, `./internal/core`, `./tools/soak`, both engines | all pass | |
| `scripts/guard-check.sh ./internal/core`, both engines | 182 tests pass with every guard on, 0 PostgreSQL skipped; 103 cases as expected | `read_conn_lost_busy` off fails both engines with the 500 (ok*) |
| `scripts/guard-check.sh ./internal/proposal`, both engines | 214 tests pass with every guard on, 0 PostgreSQL skipped; 106 cases as expected (the two ok* are `code_reissued`'s, as before) | `proposal_config_floor` off fails `writable_by` and `writable_by_at_approval` on both engines |
| `go vet` on the four packages | clean | |
| PostgreSQL soak, 300 rounds | 300 rounds passed in 44 s: 7,632 requests, no violations, no unexpected errors; 9 writes answered busy, none before the budget. The followers met no failure; the run does not count a follower's busy reads, so whether one met busy here is not shown (the test shows the riding out) | |

`scripts/check-api-drift.sh` was not owed: no API type or document changed.

## Notes

- On PostgreSQL, a read whose backend is ended meets the server's FATAL 57P01 (admin_shutdown) on its next statement, and only the statement after it finds the connection closed (`driver.ErrBadConn`). `store.IsConnLost` counts `driver.ErrBadConn`, a failed connect, class 08 and class 57P (batch 33's folds, ffcc3ee9), so a read or a write before COMMIT that meets 57P01 first answers 503 busy. `TestReadConnLostIsBusy` takes whichever error the read's next statement meets.
- SQLite runs in the server's own process and has no connection to lose; its arm of the test meets `driver.ErrBadConn` as a driver gives it.

## Batch 33's folds

The review findings of 33a and 33b and the found items of 33c and 32a, folded on candidate-33 from 12ef2105.

### Premise (at 12ef2105)

| # | Finding | Premise |
|---|---|---|
| 1 | A one-shot read with wait=0 is never retried quietly | `web/src/api/client.ts:158-162` `retriesQuietly` skipped any GET with a `wait`; the one-shot reads with wait=0: the ticket's history (`Ticket.tsx:1109`), the arc's moves (`ArcPage.tsx:431`), the workflow editor's config check (`WorkflowEditor.tsx:176`); the ticket feed's catch-up reads send wait=0 too (`Ticket.tsx:1119`) |
| 2 | A read's own-connection lock answered busy | `internal/core/read.go:346-352` took SQLITE_LOCKED as busy (`store.IsBusy`, `store.go:341`); the deadline branch (`read.go:337`) logged nothing |
| 3 | The soak failed a busy read | `tools/soak/ops.go:174` `record()` and `ops.go:193` `want()` failed the run on a read answered busy; `followFeed` (`ops.go:1289`) counted no retries |
| 4 | 57P was not a lost connection | `internal/store/store.go:358-368` `IsConnLost` counted `driver.ErrBadConn`, a failed connect and class 08, not class 57P |
| 5 | Done and Dropped named only by their badge | `ArcPage.tsx:572` the step's `Popover`; `Popover.tsx:80` names its button only when it draws an icon alone |
| 6 | An entry or attachment beside Done at the head's size | `ArcPage.tsx:546` a bare span; `ArcPage.module.css:42` styles only `.stepState > a` |
| 7 | The Authority tab read an absent others_may_answer as off | `EditorTabs.tsx:533` `!!draft.cfg.others_may_answer`; the server reads absent as on (`internal/workflow/config.go:326`), as the web's `othersMayAnswer` does (`decide/Authority.tsx:27`) |

### Commits

| Commit | Findings | What |
|---|---|---|
| ffcc3ee9 | 2, 3, 4 | A read's own-connection lock (SQLITE_LOCKED) is a counted 500 (guard `read_self_lock_counted`); a read that runs out of time or waits on another session's lock answers 503 busy, logged at Warn with the driver's code (`store.DriverCode`); `store.IsConnLost` counts class 57P; the soak takes a retryable busy read as no violation and reports `busy_reads_503` and `follower_busy_retries`; `TestReadErrLocks`, `TestBusyReadIsNoViolation`, 57P cases |
| b68e9a3d | 1 | `retriesQuietly` retries a read whose wait is absent or 0; `CallOptions.feed` keeps a live feed's reads (the ticket feed's catch-up reads too) to the feed's own back-off; two `client.test.ts` cases, one `ui_busy_retry` guard case |
| 099e95ea | 7 | `AuthorityTab` reads `othersMayAnswer(draft.cfg)`; `AuthorityTab.test.tsx` |
| 6308ff87 | 5, 6 | `Popover`'s `name`: "Step 2 is done: who settled it, and its evidence", "Step 4 is dropped: who dropped it, and why", the badge's word kept in the name; `.stepEvidence` 13 px, muted; spec 154's R394 case gains a fifth step, settled with an entry as its evidence |

### Checks

| Check | Result | Red run |
|---|---|---|
| `TestReadErrLocks` (5 cases), both engines | pass | red at 12ef2105: all 5; SQLITE_LOCKED answered 503 busy with no internal error counted; the busy cases' Warn lines kept no driver code, and the read limit's logged nothing |
| `TestClassifyAfterTimeOut`, `TestReadConnLostIsBusy`, both engines | pass | red at 12ef2105: 57P01 and 57P03 classed 0, want 2; on PostgreSQL a read meeting 57P01 answered 500 internal |
| `TestFollowerRidesOutBusy` (4 cases), `TestBusyReadIsNoViolation` | pass | red at 12ef2105: the follower counted 0 busy retries (want 2, 6, 3); a busy read met 2 violations, and 0 busy reads were counted (want 1) |
| `go test` whole: `./internal/core`, `./internal/store`, `./tools/soak`, both engines | all pass | |
| `scripts/guard-check.sh ./internal/core`, both engines | 188 tests pass with every guard on, 0 PostgreSQL skipped; 105 cases as expected (4 ok*, `read_conn_lost_busy`'s SQLite arm among them, as before) | `read_self_lock_counted` off fails `TestReadErrLocks` |
| `go vet` on the three packages | clean | |
| Vitest: `client.test.ts`, `AuthorityTab.test.tsx` | 19 pass | red with 12ef2105's `client.ts` and `EditorTabs.tsx`: 2 failed: the wait=0 read was not sent again and threw its busy ApiError, and "Others may answer: Off" (want On). The feed's opt-out case: red with `opts.feed` taken out of `retriesQuietly`, the read sent 4 times (want 1) |
| typecheck; full Vitest (`--maxWorkers=2`) | clean; 171 files, 1,567 tests pass | |
| `npm run guard-check` | 203 cases as expected | `ui_busy_retry` off fails the wait=0 case |
| `npm run build`; a binary with the UI | ok | |
| Playwright `--workers=1`, desktop and phone: 154, 206, 49 | 41 passed, 1 skipped (206's screens-project case, outside desktop and phone; not run) | spec 154's R394 case on a binary with 12ef2105's web: failed at the Done button's accessible name; without the name checks, failed at the entry's look ("15px rgb(237, 238, 241)", want the link's "13px rgb(185, 188, 195)") |
| PostgreSQL soak, 300 rounds | 300 rounds passed in 63 s: 7,581 requests, no violations, no unexpected errors; `busy_reads_503` 0, `follower_busy_retries` 0; 16 writes answered busy (timed out), none before the budget | |

`scripts/check-api-drift.sh` was not owed: no API type or document changed (the new fields are the soak's own report; `feed` is the web client's call option).

## Review

Round 1, of 33c (23abfe79..9ca9ac34) and batch 33's folds (12ef2105..9f2cbfcf), on candidate-33 at 9f2cbfcf. Verdict: install, with findings 4 to 6 for a ruling or a later fold.

**Direction fit.** 33c and the seven folds do what BAT-172, R394 and the coordinator's rule for the folds' finding 2 ask. R82b's own path is unchanged: `FloorChanges` has one caller, the proposal floor (`internal/proposal/floor.go:89`), and a person's direct `config.change` never consults it; the last step of `TestConfigProposalCannotLowerFloor/writable_by_at_approval` (the lead's direct change answers 200) pins that.

### Findings

| # | Severity | Finding | Evidence | Done |
|---|---|---|---|---|
| 1 | should | A read's later part (`Part`) that met SQLITE_LOCKED was taken as run out: the part was left out and the read stood, uncounted, against the folds' rule that a lock the read's own connection holds is a counted 500 | `internal/core/read.go:180` used `store.IsBusy`, which counts SQLITE_LOCKED (`store.go:344`); `TestPartSelfLockFails` red: "the part read false, the read's error <nil>" | applied at 1347bb9f: `&& !store.IsSelfLocked(err)`; `TestPartSelfLockFails` |
| 2 | nit | A read whose connection was lost answered busy with nothing logged, though `readErr`'s comment says both busy answers keep the driver's code at Warn | `read.go:367`; `TestReadErrLocks`' new 57P01 row red: "the log \"\" does not keep the driver's code 57P01 at Warn" | applied at 1347bb9f: a Warn line with `store.DriverCode` |
| 3 | text | The Notes called counting class 57P as lost a follow-up, though the folds count it | Notes, first item | applied at 09ee4f96 |
| 4 | should, design | The floor across two proposals: removing a field that is writable_by human lowers nothing, and adding a field writable by agents lowers nothing, so two approved proposals (remove a human-only field, then add it back without writable_by) leave agents able to write it, and the tickets' stored values come back with it. A rename in one proposal is the same pair. The same holds today for a human_only edge and an awaits_human state (removing lowers nothing, by `FloorChanges`' design); a kind that arrives answerable by agents is counted | `internal/workflow/floor.go:94-105`; `TestFloorChanges`' holds cases "a human-only field removed" and "a new field writable by agents"; `config.change` leaves tickets' fields as they are | for a ruling: count removing a human-only field (and, alike, a human_only edge or an awaits_human state) as lowering, so a person removes it on the web |
| 5 | should | `human_only_fields` naming a field the config defines is accepted but no write honours it: a config that names a field there reads as people-only while agents may write it. Not a lowering path. Found by 33c | `internal/workflow/validate.go:275`; `internal/ticket/fields.go:296` reads writable_by alone, and `humanOnlyAttr` serves the five attributes | for a fold: refuse such a name and point to `writable_by: human`, or have `humanOnlyField` honour it |
| 6 | should | The ticket feed's opt-out from quiet retries has no test: with `true` taken out of `Ticket.tsx:1122`'s read, no Vitest file runs it | `npx vitest related --run src/pages/Ticket.tsx` on that mutant: "No test files found" | for a fold: a test of the history's feed reads |
| 7 | nit | `IsConnLost`'s "57P" prefix also takes 57P04 (database_dropped) and 57P05 (idle_session_timeout), 500 before; both end the backend, so busy fits | `internal/store/store.go:395` | none |
| 8 | nit | The four list feeds (Board, decide, Needs, arcs) pass no `feed` option; their waits are 1 or 25, so none is retried quietly today | `pages/Board.tsx:260`, `decide/live.ts:63`, `Needs.tsx:160`, `arcs/data.ts:135` | none |

The Done and Dropped names keep the badge's word ("Step 2 is done: who settled it, and its evidence"), so label-in-name holds; the entry beside Done matches the link's 13 px and colour (spec 154); the Authority tab reads `othersMayAnswer` as the server's `OthersMayAnswerOn` does.

### Mutants

Each applied by script, its killers run, then restored with `git checkout` and proved with `cmp` (0 each).

| Mutant | Killers |
|---|---|
| `FloorChanges` ignores writable_by | `TestFloorChanges/writable_by`; `TestConfigProposalCannotLowerFloor/{sqlite,postgres}/writable_by`, `/every_change` and `/writable_by_at_approval` |
| SQLITE_LOCKED answered busy (`readErr`'s self-lock arm off) | `TestReadErrLocks/its own connection's lock (SQLITE_LOCKED)`; no PostgreSQL arm, as SQLITE_LOCKED is SQLite's alone |
| The soak counts a retryable busy read a violation (`record`'s 5xx check without `readBusy`) | `TestBusyReadIsNoViolation/a busy read` |
| A feed's read retried quietly (`retriesQuietly` without `opts.feed`) | `client.test.ts` "leaves a live feed's read to its own back-off…": 1 failed, 16 passed |
| The ticket feed's read without `feed` (`Ticket.tsx:1122`) | none in Vitest (finding 6) |

### Checks

| Check | Result |
|---|---|
| Reconciled, 33c | `go test` whole (workflow, proposal, core, soak) ok; guard-check core 182 passed, 103 cases, and proposal 214 passed, 106 cases, 0 PostgreSQL skipped; soak 300 rounds, 7,632 requests; the red run's exit 1 as recorded |
| Reconciled, the folds | core, store and soak whole ok; guard-check core 105 cases, 4 ok*; Vitest 171 files, 1,567 tests; Playwright 41 passed and 1 skipped of 42; soak 300 rounds, 7,581 requests, `busy_reads_503` 0, `follower_busy_retries` 0 |
| Findings 1 and 2, red at 9f2cbfcf | `TestPartSelfLockFails` and `TestReadErrLocks`' 57P01 row failed |
| Findings 1 and 2, green, both engines | `TestReadErrLocks`, `TestPartSelfLockFails`, `TestReadConnLostIsBusy`, `TestReadPastItsLimit`, `TestReadTimeOutIsBusy`, `TestPartLeavesTheTimeoutAsBefore` pass, 0 skipped; `go test ./internal/core` whole ok; `go vet ./internal/core` clean |

guard-check was not rerun: no guard or case changed, and it runs only the listed cases with a guard off.

## Fold: R395

Review findings 4 to 6, under R395. Product-wide: it works the same on any operator's server.

### Premise (at 11ac20b9)

- **Finding 4.** `internal/workflow/floor.go:101-113` (`FloorChanges`) counted a field's `writable_by` leaving human, and a state's `awaits_human` turned off, only while the field or the state stayed in the next config; `:64-77` counted a human_only move only when an edge without the guard took it. Removing any of them lowered nothing, so two approved proposals (remove, then add back open) or one rename opened them to agents.
- **Finding 5.** `internal/ticket/fields.go:296` (`humanOnlyField`) read `writable_by` alone, while `internal/workflow/validate.go:275` accepts a defined field in `human_only_fields`: no write honoured that name. Its readers are `update.go:57`, `create.go:154` and `transition.go:286`.
- **Finding 6.** `web/src/pages/Ticket.tsx:1122`: the feed's read passes `feed` as true; no Vitest file ran it.

### The change

- `Config.FieldHumanOnly` (`internal/workflow/config.go`): a defined field whose `writable_by` is human or that `human_only_fields` names. `humanOnlyField` reads it, so every ticket write honours `human_only_fields` for a field as it does `writable_by: human`; appendix E4 of the API reference says so.
- `FloorChanges` also counts a people-only field the next config removes, at `fields.<name>` ("the field <name>, which only a human writes, would be removed"); a human_only move left with no edge, at `workflow.transitions` ("the move from <a> to <b>, which only a human makes, would be removed"); an awaits_human state removed, at `workflow.states`. A rename is a removal and an addition. A field's name dropped from `human_only_fields` is counted there, as before; a field that stays people-only either way (named, its `writable_by` dropped; or `writable_by` human, its name dropped) lowers nothing. Guard `proposal_config_floor`'s text names removal.
- In Basic every open state has a human_only move to wont-fix, and ready the reopen move, so no proposal removes one of those states: a person does, on the web, or first takes the moves off it. `TestAgentProposesWorkflowChange` pins that refusal, and its lead then takes the moves off ready before the agent proposes ready's removal.
- `useHistory` is exported for `TicketHistory.test.tsx`, which checks the history's catch-up read sends `feed: false` and the feed's first read (after the page's start, wait 0) `feed: true`.

### Commits

| Commit | What |
|---|---|
| aae5345f | `FloorChanges` counts removals; `Config.FieldHumanOnly`; guard text; tests and guard cases |
| 99c4cd82 | `humanOnlyField` honours `human_only_fields`; `TestHumanOnlyFieldsNamesField`; guard cases; appendix E4 |
| 07b0c604 | `TicketHistory.test.tsx` |

### Checks

| Check | Result |
|---|---|
| Red, at 11ac20b9 with the tests | `TestFloorChanges`: the four new table cases (a human-only field removed and renamed, a human_only edge removed, an awaits_human state removed) and five of the six named-field cases; `TestConfigProposalCannotLowerFloor` `field_removed`, `field_renamed`, `edge_removed`, `state_removed`, `remove_then_add` (201) and `named_field_removed` (named `human_only_fields`, not `fields.notes`), sqlite and postgres; `TestHumanOnlyFieldsNamesField` (update 200), sqlite and postgres |
| Red, Vitest | the review's mutant (`true` taken out of `Ticket.tsx:1122`'s read): `TicketHistory.test.tsx` 1 failed, "expected { feed: false } to deeply equal { feed: true }"; restored, `cmp` 0 |
| Go whole, both engines | workflow ok; ticket ok; proposal ok, after `TestAgentProposesWorkflowChange`'s change (its first green run: 422 not_proposable naming ready's three human_only moves) |
| Other config.change proposals | `TestNeedsMeSections`, `TestRedactedProposal`, `TestFixtureShapesMatchNewWrites`, `TestUpgradeFromSlice2bWorld` ok |
| guard-check (proposal, ticket) | every new or changed row ok: `proposal_config_floor`'s 22 (8 new) and `floor_field`'s 4 in ticket (2 new); with no guard off, proposal 226 passed and ticket 488, 0 PostgreSQL skipped; 225 rows ok and 2 ok* (`code_reissued`, as before) when a peer's quiet window stopped the run at ticket's `TestGoldenSizes2a`; the rest of ticket's rows are owed |
| check-api-drift; go vet (workflow, proposal, ticket) | go vet clean; check-api-drift owed (appendix E4 changed), held by the quiet window |
| Vitest | `TicketHistory.test.tsx` 1 passed; full, `--maxWorkers=2`, 172 files, 1,568 tests; typecheck clean |

Every test added is kept. Follow-ups: `template.Version.HumanOnly` (`internal/template/use.go:166`, no caller outside tests) and the template check at `internal/template/handlers.go:169` read `writable_by` alone. A from-to pair the config in force lacks is never counted, so a proposal may add a state with an open edge from done or to wont-fix.

R395's fold, its last checks: the checks run went on after a peer's quiet window had stopped it for 77 minutes. The API drift check found no drift and go vet was clean. The guard check's one mismatch, TestGoldenSizes2a on SQLite under entry_row_fit ("no result: test timed out"), was the window's frozen timer: internal/ticket's guard check run alone afterwards passed every case on both engines (rc 0), and internal/proposal's 22 floor rows had all passed in the run itself.

Spec 69 under R395: the spec had an agent propose merging Approved into Done, which removes Approved's people-only moves, and R395 now refuses that proposal (422 not_proposable). The spec's lead first takes the people-only marks off Approved and its moves (a person may lower the floor, R82b), then the agent proposes the merge. Red: spec 69 on a binary with this batch's server (4 failed, desktop and phone); green: 4 passed.

The slice 2d demo under R395: its step 7 has coord-1 propose removing the occupied in-review state, whose moves include people-only ones, and R395 now refuses that proposal (422 not_proposable). The demo's lead first takes the people-only marks off in-review and its moves (a person may, R82b), then coord-1 proposes as before. Red: check-all c33 run 4, slice 2d demo on SQLite, step 7; green: the demo on SQLite and on PostgreSQL.
