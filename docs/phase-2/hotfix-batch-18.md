# Hotfix batch 18: a note typed after a reply posts as a note; a write out of time answers 503 (BAT-93, BAT-94)

Product-wide (R147): every operator's ticket page and every write.

Recorded Sat  7 Nov 2026 00:32:26 GMT; R285's parts and the checks, Sat  7 Nov 2026 01:05:58 GMT; R287's parts and the checks, Sat  7 Nov 2026 02:20:59 GMT.

Both reds were seen once in arcs' final integration run (arcs-results.md, "The final integration run (ea8c06ad)"): spec 29 on the desktop project, and the PostgreSQL soak at round 404 of 500.

## Premise

Confirmed at 136bb2a4, before any change.

- BAT-94. The soak's 500 is not the classification the card names. Its report counts `internal_errors` 0 beside the 500, and that counter moves only in `recordInternal` (`internal/core/write.go:202-209`), which `runWrite`'s internal branch (`:198-199`) and `Engine.internal` (`internal/core/execute.go:111-114`) call. Its body carries `violations: [{code: internal, detail: "timeout: context dead…"}]` and the detail as its own: the shape `Violations.merged` builds (`internal/core/bind.go:241-271`) from a handler's violation. link.add's Rules phase runs statements and keeps a failed one's error as `v.Add(problem.Internal(err.Error()))` (`internal/link/handlers.go:180-222`, five places), since a Rules phase returns no error (`bind.go:123-129`). Its statements run on `c.Ctx`, `commandContext` of the write's own context (`execute.go:221`), whose deadline is the write time-out (`write.go:158-162`). `runWrite` passes every `*problem.Problem` through as it is (`write.go:177-182`), so `classify` (`:119-136`), which makes any error after the time-out busy, never saw it. The deadline was the write's own, not another context's: no write phase runs on any other context with a deadline but the lock budget's, which `begin` and `lockErr` already answer busy (`begin`, `write.go:237-302`; `lockErr`, `:381-389`).
- BAT-93. The inline composer starts as an answer to the oldest question open to the writer (R209 item 1; `web/src/pages/ticket/Composer.tsx:455-466`) and drops a question at once only when its own answer is posted (`answered`, `:124`, `:161`). A question answered any other way leaves it when the page's read of the open questions comes back (`useQuestionsToMe`, `:677-695`, read again at each new `as_of_seq`; `web/src/pages/Ticket.tsx:224`). r opens the reply dialog, a second composer (`Ticket.tsx:652-667`), whose answer the inline composer is not told of.
- BAT-93's Mark answered (R285, confirmed at 39243e0e). An entry's menu closes a question two ways, neither telling a composer: Mark answered… on the question (`MoveForm`'s send, `web/src/pages/ticket/EntryMenu.tsx:242-256`) and This answers… on an entry since it (`markAnswers`, `:102-118`); each posts `state: answered` and closes the menu (`:113`, `:252`).
- The soak's deny (R285). `tools/soak/followup.go:351` called for `access_required` from a deny by dev-1. Since R251 (`internal/proposal/life.go`, deny's Authorize) whoever may not read a proposal gets `not_found`; for a person on the web, may read is may approve (`mayReadAndDeny`, `internal/proposal/read.go:112-117`), and dev-1, a member everywhere and no operator (`tools/soak/world.go:274`), may approve neither kind the soak proposes: agent.create is an operator's, connection.update an operator's or an admin's of every workspace the connection lists (`canApprove`, `read.go:40-104`).
- R287 (confirmed at 849d568a). A composer's dropped questions (`answered`, `Composer.tsx:138`) only grow: the inline composer leaves out every one of them (`asked`, `:483`), so a question closed on the page and reopened on it is not offered again. `MoveForm`'s send calls `questionClosed` for `answered` alone (`EntryMenu.tsx:253`), not for withdrawn or superseded. The soak's model reads each state's `required_fields` (`tools/soak/workflow.go:61`) and no `required_one_of`, so `moveCodes` (`:242-263`) calls a move to done naming neither merged_revision nor result_ref allowed.

## Causes

### BAT-93: the inline composer kept aiming at the question the reply dialog answered

The failing run was the desktop project: Chromium at 1280 by 800, as the trace's context options say; `@webkit` is the test's tag, which only the webkit project selects. The trace of the run (`int10-e2e-29-fail/trace.zip`), read as its events: the actions and their times from `1-trace.trace`, the requests and their bodies from `1-trace.network`, and the page at each action rebuilt from its frame snapshots as the trace viewer rebuilds them (subtree references into earlier snapshots, nodes counted in post-order). Times are the trace's monotonic milliseconds.

| Time | Event |
|---|---|
| 300009.6 | Ctrl+Enter in the reply dialog: `POST /v1/tickets/PA-7/entries` `{"type":"answer","body":"Yes: the code first.","fields":{"target":<the question>}}`, 201, `question_state` answered, event 28 |
| 300013.5 | Snapshot before the dialog closes: the inline composer's placeholder already reads "Answer impl-1’s question of 23:25. Markdown works.", its target select holds the question: it had started as the question's answer when the page opened |
| 300037.2 | The dialog is hidden; the snapshot at 300038.6 draws the answer in the timeline and the question `data-state="answered"` |
| 300040.4 | The page reads the open questions again (`entries?type=question&state=open`): `{"entries":[],"total":0,"as_of_seq":28}` |
| 300040.1 to 300054.0 | k, `.`, the entry's menu open (its `<dialog>` in the snapshots of 300048.7 to 300052.0), Escape; the snapshot after Escape (300054.7) has no dialog |
| 300054.9 | a; by 300064.5 the composer's text is focused |
| 300065.3 | Snapshot: the composer still reads "Answer impl-1’s question of 23:25", with "Answers impl-1’s question of 23:25: Is the receipt order decided?" and Post as a note instead over its bar |
| 300065.7 to 300084.8 | The note is typed, all of it, into the composer (its value check passes) |
| 300088.6 | Ctrl+Enter: `POST` `{"type":"answer","body":"a note typed with e, a, j and x.","fields":{"target":<the question>}}`, 201, event 29 |
| 300118.1 to 305119.1 | The spec waits for an entry with the note's words and finds the answer, drawn collapsed as "a reply to a question already closed" |

So the menu took no keys: it had closed before a, and the whole note reached the composer. The composer was an answer to the question before the reply was posted and stayed one after the page knew it was answered: the post carried the answer's type and target. Why the empty read had not reached the composer 48 ms later is not shown by the trace; the fix does not wait for that read. Alone the spec passed 20 of 20 (arcs' rerun).

The red test, `ComposerAnswer.test.tsx` "drops a question the reply dialog answered at once, before the open questions are read again (BAT-93)": the inline composer aimed at a question, a reply dialog on the same ticket posts its answer, the inline composer is still given the question (the read has not come back), and a note typed in it posts. Red at 136bb2a4's Composer.tsx: `expected [ 'answer', …(2) ] to deeply equal [ 'note', null, 'Post' ]` (lane/bat93-red.log).

### BAT-94: a rule's statement stopped by the write time-out answered 500 internal

The red test, `TestRuleStatementPastTimeOutIsBusy` (`internal/core/stages_test.go`): the stage tests' update runs, in its Rules phase, a statement the write time-out (200 ms for that operation) stops, and keeps its error as an internal violation's text, as link.add's rules do: on PostgreSQL `SELECT pg_sleep(5)`, which pgx cuts at the deadline; on SQLite a statement begun once the deadline has passed. Red at 136bb2a4's write.go on both engines (lane/bat94-red.log):
- SQLite: the statement's error "context deadline exceeded"; the write answered `500 internal: context deadline exceeded`.
- PostgreSQL: the statement's error "timeout: context deadline exceeded", the soak's wording; the write answered `500 internal: timeout: context deadline exceeded`.

## Fixes

- BAT-94 (`internal/core/write.go`, `runWrite`): an internal problem goes through `classify` as any other error; when `classify` makes it busy, it answers as every busy after the time-out does: 503 busy, retryable, counted as timed out, "ran over the server's … write time-out and changed nothing". Any other problem passes through as before, and an internal one in time stays the 500 it was. After the time-out nothing was committed: a problem returned from the phases rolls the transaction back, and COMMIT never starts after the deadline. The guard `timeout_busy` keeps its meaning: off, only the bare `context.DeadlineExceeded` is busy after the time-out, which a problem's text never is, so the 500 comes back; two guard cases name the new test, both engines.
- BAT-93 (`web/src/pages/ticket/Composer.tsx`): each composer tells every composer on the same ticket of an answer it posts, and each drops that question at once, as the inline composer already dropped its own. The inline composer falls back to the next question open to the writer, or to a note, in the same render the dialog's post resolves, before the page reads the open questions again. A note typed then posts as a note; one typed while another question to the writer is still open is its answer, as R209 item 1 has it.
- BAT-93's Mark answered (R285; `Composer.tsx`'s `questionClosed`, `EntryMenu.tsx`): a question closed on the page leaves every composer at once. `questionClosed(ticket, question)` tells each composer on the ticket, which drops it as above; a composer's posted answer, Mark answered… and This answers… each call it once the server has taken the move. A question still open is answered as before; an answer someone else posts arrives by the read and the live feed, as before.
- The soak (`tools/soak/followup.go`, proposal.deny): a deny by dev-1 calls for exactly `not_found`, decided already or not, since who may deny is judged before the proposal's state. The soak's model knows dev-1's access and the two kinds it proposes, neither a move with an edge, so it calls for the exact answer; the comment says why.
- A dropped question comes back when reopened (R287; `Composer.tsx`): each composer forgets a question it dropped once a read no longer lists it as open (`forget`, from the inline composer's open questions at each read). A question reopened on the same page is then offered again, as before the batch; one dropped and still listed by a stale read stays dropped.
- Withdraw and Supersede close a question on the page (R287; `EntryMenu.tsx`, `MoveForm`): a question moved to withdrawn or superseded calls `questionClosed`, as Mark answered… does, once the server has taken the move, and leaves every composer on the ticket at once.
- The soak's model reads `required_one_of` (R287; `tools/soak/workflow.go`, `ops.go`): each state's sets are read beside its required fields, and `moveCodes` calls for `required_fields_missing` when neither the ticket nor the move fills every field of one set, a field counting as filled as it does for a required field. A move into a state with sets fills every field of one set, chosen at random, one in ten left out, so the soak sends both kinds. This changes the soak tool alone.

## Tests

| Test | Grade | Red run |
|---|---|---|
| `TestRuleStatementPastTimeOutIsBusy`, SQLite and PostgreSQL | keep: the only test of a handler-built internal problem past the time-out; pins the soak's wording on PostgreSQL | lane/bat94-red.log, at 136bb2a4's write.go; with `BATON_GUARD_OFF=timeout_busy`, lane/bat94-guardoff.log |
| guard cases `fail sqlite\|postgres timeout_busy ./internal/core TestRuleStatementPastTimeOutIsBusy` | keep | lane/bat94-guardoff.log |
| `ComposerAnswer.test.tsx` "drops a question the reply dialog answered at once …" | keep: the race, without timing | lane/bat93-red.log, at 136bb2a4's Composer.tsx |
| `ComposerAnswer.test.tsx` "a question marked answered from the entry menu leaves the inline composer at once (R285)", two cases: Mark answered… and This answers… | keep: the only test of a menu's move reaching a composer | lane/bat93-mark-red.log, at 94cd5df6's `EntryMenu.tsx` and `Composer.tsx`: 2 failed, `expected [ 'answer', …(2) ] to deeply equal [ 'note', null, 'Post' ]` |
| `ComposerAnswer.test.tsx` "offers a dropped question again when a read no longer lists it and it is then reopened (R287)" | keep: the only test of a reopened question coming back | lane/r287-1-red.log, at 849d568a's `Composer.tsx`: 1 of 9 failed, `expected [ 'note', undefined, 'Post' ] to deeply equal [ 'answer', 'e_q8', 'Answer' ]` |
| `ComposerAnswer.test.tsx`, the R285 describe's withdraw and supersede cases (R287) | keep: one per move, beside Mark answered… and This answers… | lane/r287-2-red.log, at 50d5600f's `EntryMenu.tsx`: 2 of 11 failed, `expected [ 'answer', …(2) ] to deeply equal [ 'note', null, 'Post' ]` |
| `TestMoveCodesRequiredOneOf` (`tools/soak/workflow_test.go`), three cases: no set filled, the move fills one, the ticket fills one | keep: the soak model's only unit test of a required_one_of state; the soak itself meets the case only by chance | lane/r287-3-red.log, at 631427b0's `workflow.go`: "no set filled: moveCodes = [], want [required_fields_missing]" |
| `ComposerAnswer.test.tsx` "keeps a question whose answer from the reply dialog the server refused (BAT-93)" (review round 1) | keep: the only test that a refused answer drops nothing | review/applied-web-red-mr1.log, under M-R1: `expected [ 'note', undefined, 'Post' ] to deeply equal [ 'answer', 'e_q8', 'Answer' ]` |
| `TestBusyCause`, a COMMIT that fails after the write time-out (review round 1) | keep: the only runWrite-level test of outcome_unknown past the deadline | review/applied-go-red-mr2c.log, under M-R2c: `503 busy … want outcome_unknown, counted` |

## Mutants

Each restored with `git checkout` and compared with `cmp` against HEAD, equal (the last line of each log).
- M1, BAT-94's fix reverted (136bb2a4's `write.go`): killed by `TestRuleStatementPastTimeOutIsBusy`, SQLite and PostgreSQL, `500 internal` (lane/mut-m1-bat94.log).
- M2, BAT-93's fix reverted (136bb2a4's `Composer.tsx`): killed by ComposerAnswer's "drops a question the reply dialog answered at once …", 1 of 6 failed (lane/mut-m2-bat93.log).
- M3, the Mark answered wiring reverted (94cd5df6's `EntryMenu.tsx`, Composer's `questionClosed` kept): killed by both R285 cases, 2 of 8 failed (lane/mut-m3-mark.log); restored by copy and compared with `cmp` against the fix, equal.
- M4, the inline composer's `forget` effect removed (R287 part 1): killed by ComposerAnswer's "offers a dropped question again …", 1 of 11 failed (lane/r287-mut-m4.log, the mutant's diff at its head); restored by copy and compared with `cmp` against HEAD (70cb583d), equal.
- M5, the `oneOfMet` clause removed from `moveCodes` (R287 part 3, the fill kept): killed by `TestMoveCodesRequiredOneOf`, "no set filled" (lane/r287-mut-m5.log, the mutant's diff at its head); restored by copy and compared with `cmp` against HEAD, equal. The soak is not its killer: with the fill kept, nine moves in ten fill a set and the model agrees with the server, and the soak, SQLite, seed 7, passed 500 rounds under the previous lane's M5, which the unit test killed the same way (lane/mut-m5-unit.log, lane/mut-m5-soak-seed7.log).

The review's mutants (round 1), each restored by copy and compared with `cmp` against HEAD, equal; logs in review/.
- M-R1, `questionClosed` called before the answer's POST (`Composer.tsx`): the lane's ComposerAnswer and MarkAnswered cases pass under it; killed by the review's refused-reply case (mut-r1.log, applied-web-red-mr1.log).
- M-R2, `classify` checks the time-out before a failed COMMIT: killed by `TestClassifyAfterTimeOut`, "a failed COMMIT after the deadline" (mut-r2.log).
- M-R2c, `runWrite` answers busy for any error after the time-out before `classify`: every other `internal/core` test passes under it, SQLite; killed by the review's `TestBusyCause` case (mut-r2c.log, applied-go-red-mr2c.log).
- M-R3, the fix's `classify(err, timedOut) != classBusy` made `!timedOut`: equivalent with the guard on; with `timeout_busy` off the test still fails as its guard case expects (mut-r3.log).

## Checks

Each gated with the load wait (threshold 16).

| Check | Result | Output |
|---|---|---|
| `gofmt -l`; `go build ./...`; `go vet ./...` | empty; exit 0; exit 0 | lane/go-build.log, lane/go-vet.log |
| `internal/core` and `internal/link`, SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | both pass, none skipped: 62 top-level tests (core 59, link 3); 49 engine subtests on each engine (core 46, link 3); 6 cases under an engine subtest (`TestEveryWriteRechecksCredential`, 3 on each engine); 166 in all | lane/go-core-link.json |
| `gofmt -l cmd internal tools`; `go build ./...`; `go vet ./...`, again at the record's last commit's parent (7033b3f3) | empty; exit 0; exit 0 | lane/go-vet-head.log |
| `scripts/guard-check.sh ./internal/core` | 96 cases as expected; every test with every guard on: 157 passed, 0 PostgreSQL skipped; two older cases marked ok* | lane/guard-core.log |
| The soak, PostgreSQL, 500 rounds, seeds 1 and 7, before the soak's change | red, not this batch's: both stop on `proposal.deny by dev-1: not_found, not the answer this case calls for ([access_required])`, seed 1 at round 4, seed 7 at round 25; the same at round 4 with 136bb2a4's `write.go` | lane/soak-pg-seed1.log, lane/soak-pg-seed7.log, lane/soak-pg-seed1-base-write.log |
| The soak at 08119a6e, 500 rounds, seed 1, SQLite and PostgreSQL | both pass: 500 rounds, no violation, no unexpected error; `busy_503` 26 (SQLite) and 35 (PostgreSQL) | lane/soak-sqlite-r285-seed1.log, lane/soak-pg-r285-seed1.log |
| The soak at 08119a6e, 500 rounds, seed 7, SQLite (twice) and PostgreSQL | red, not this batch's: each stops on `ticket.transition by impl-N: required_fields_missing, not the answer this case calls for ([])`, "Moving PA-N to done needs merged_revision, or result_ref", at rounds 181 and 270 (SQLite) and 288 (PostgreSQL). With 39243e0e's `write.go`, SQLite seed 7: 1 of 3 passed, 2 stopped the same way (rounds 239, 265). The soak's model, fixed at 70cb583d (R287), passes seed 7 on both engines (below) | lane/soak-sqlite-r285-seed7.log, lane/soak-sqlite-r285-seed7-run2.log, lane/soak-pg-r285-seed7.log, lane/soak-sqlite-seed7-base-write.log, lane/soak-sqlite-seed7-base-write-run2.log, lane/soak-sqlite-seed7-base-write-run3.log |
| `npm run typecheck` | exit 0 | lane/web-typecheck.log |
| ComposerAnswer, ComposerTitle, ComposerDecisions (Vitest) | 3 files, 11 passed | lane/bat93-green.log |
| ComposerAnswer, MarkAnswered, ComposerTitle, ComposerDecisions, QuestionsToMe (Vitest), at the Mark answered fix | 5 files, 20 passed | lane/bat93-mark-green.log |
| The full Vitest, `--maxWorkers=2` | 113 files, 1012 passed | lane/check-vitest.txt |
| `npm run build`; `npm run guard-check` | exit 0, the bundle check's 8 files; 163 cases as expected | lane/web-build.log, lane/web-guard-check.log |
| `go build -o lane/baton-final ./cmd/baton`, after the build | exit 0 | lane/baton-final |
| Spec 29, `--repeat-each 20`, desktop and phone, `--workers=2`, against lane/baton-final | 40 passed: 20 desktop, 20 phone; also webkit, 20 passed | lane/pw-29-loop.log, lane/pw-29-loop-webkit.log |
| The specs that touch the composer or the entry menu (a grep of `e2e/` for the composer's and the menu's test ids and words), desktop and phone, `--workers=2`, against lane/baton-final: 114, 119, 120, 121, 129, 14, 15, 23, 25, 28, 29, 30, 34, 40, 41, 72, 76, 79, p12, p14, p25, p26, p36 | 187 passed, 32 skipped (the specs' own skips: screen captures without `BATON_SCREENS`, Chromium-only clipboard, and the like) | lane/pw-composer-menu.log |

R287's checks, at 70cb583d, each gated with the load wait (threshold 16).

| Check | Result | Output |
|---|---|---|
| `gofmt -l cmd internal tools`; `go build ./...`; `go vet ./...` | empty; exit 0; exit 0 | lane/r287-go-checks.log |
| `go test -count=1 ./tools/soak/` | ok | lane/r287-soak-unit.log |
| The soak, 500 rounds, seeds 1 and 7, SQLite and PostgreSQL | all four pass: no violation, no unexpected error, `internal_errors` 0. SQLite seed 1: 9212 requests, `busy_503` 19; SQLite seed 7: 9249, 46; PostgreSQL seed 1: 9161, 34; PostgreSQL seed 7: 9242, 41. SQLite seed 7 was run again at the commit: the first run ended before it, so its code is not shown | lane/soak-sqlite-r287-seed1.log, lane/soak-sqlite-r287-seed7-rerun.log, lane/soak-pg-r287-seed1.log, lane/soak-pg-r287-seed7.log |
| ComposerAnswer (Vitest), at each web part | 9 passed (part 1); 11 passed (part 2) | lane/r287-1-green.log, lane/r287-2-green.log |
| The full Vitest, `--maxWorkers=2` | 113 files, 1015 passed | lane/r287-vitest.log |
| `npm run typecheck`; `npm run build`; `npm run guard-check` | exit 0; exit 0, the bundle check's 8 files; 163 cases as expected | lane/r287-web-typecheck.log, lane/r287-web-build.log, lane/r287-web-guard-check.log |
| `go build -o lane/baton-final ./cmd/baton`, after the build | exit 0 | lane/r287-baton-final.log |
| Spec 29, `--repeat-each 20`, desktop and phone, `--workers=2`, against lane/baton-final | 40 passed: 20 desktop, 20 phone | lane/r287-pw-29-loop.log |
| The 23 composer and entry-menu specs above, desktop and phone, `--workers=2`, against lane/baton-final | 187 passed, 32 skipped, as at R285 | lane/r287-pw-composer-menu.log |

## Found

- A handler's internal problem built from an error, as link.add's Rules phase builds one (and decision, identity's enrolment, grant and person), is never counted by `recordInternal`: the soak's 500 left `internal_errors` at 0, and only its unexpected-errors list caught it. In time it answers 500 as before, uncounted.
- Review round 1's fold: `merged()` (`internal/core/bind.go`) answers transition_not_allowed alone, dropping every violation merged beside it, an internal one too. That stands (the coordinator's ruling): the edge doesn't exist, so no rule could allow the move, and 422 transition_not_allowed is the true answer even past the time-out. The internal problem it drops in time goes uncounted; that belongs to BAT-95.
- Review round 1's fold: one PostgreSQL soak, seed 1, stopped at round 403 on `ticket.transition (legal, items_unsettled, with a summary edit: in-progress to in-review) of PB-3 at version 21 by impl-1: applied, but the ticket as read calls for [items_unsettled], and no change since explains it`; the same seed passed 500 rounds when run again (fold/soak-pg-seed1.log, fold/soak-pg-seed1-run2.log). Not this fold's: the fold changed only the case's label in `tools/soak/ops.go`. The soak's check of an applied move explains required_fields_missing, summary_edit_required, handoff_required, blocked and wip_limit_reached by a change since its read, but never items_unsettled, though other writers update items (145 `item.updated` in that run). Inferred, not shown: an item another writer touched between the read and the move settled it. The fold's check found the soak's model wrong, not the server: every write takes the workspace's row lock before its Load phase, where the move reads `SettledSince` and `Unsettled` (`internal/ticket/transition.go`), so a move and an item change are serialized. A probe on both engines (foldcheck/probe-race.log) held each write in turn: with the item change first, the move waited for its commit and passed, its events after the `item.updated`; with the move first, the item change waited and the move was refused items_unsettled. The soak now explains items_unsettled by an `item.updated` naming the ticket (`explains`, `tools/soak/ops.go`; `TestExplainsItemsUnsettled`, red at the extraction: foldcheck/soak-explain-red.log).

## Commits

| Commit | What |
|---|---|
| b2927f31 | BAT-94: an internal refusal after the write time-out answers 503 busy; `TestRuleStatementPastTimeOutIsBusy`; two guard cases |
| 80fdecec | BAT-93: an answer the reply dialog posts leaves the inline composer at once; the ComposerAnswer test |
| ef6ec1b1 | the record; the guard cases' comment |
| 94cd5df6 | phase-2-build (39243e0e, R285) merged in |
| 08119a6e | the soak: a deny by dev-1 calls for not_found (R251, R285) |
| 7033b3f3 | BAT-93: Mark answered… and This answers… leave every composer at once (R285); the two ComposerAnswer cases |
| cf6f9bd4 | the record: R285's parts, the checks |
| 8ad520d8 | the record: seed 1's busy counts per engine; gofmt, build and vet at the fix |
| 849d568a | phase-2-build (24d1cfd8, R287) merged in |
| 50d5600f | R287: a composer forgets a dropped question once a read no longer lists it; the ComposerAnswer case |
| 631427b0 | R287: Withdraw and Supersede close a question on the page; the withdraw and supersede cases |
| 70cb583d | R287: the soak's model reads required_one_of, and a move fills one set; `TestMoveCodesRequiredOneOf` |
| f27759d9 | the record: R287's parts, the mutants, the checks |
| 6511d7fe | phase-2-build (31673da8, R288) merged in |
| 1956da65 | review round 1: the refused-reply ComposerAnswer case |
| b8606637 | review round 1: `TestBusyCause`'s COMMIT after the write time-out |
| 75066f35 | review round 1: the record's tests, mutants and commits |

## Review round 1 and its fold

R289 (2026-11-07) rules on review round 1's findings. The fold works on 75066f35 with phase-2-build merged in (a01b0998, R289). Its logs are in fold/.

| Finding | Fix | Test | Red run |
|---|---|---|---|
| S1: past the write time-out, a refusal whose other violations are real but which carries an internal violation (`merged`, `internal/core/bind.go`) answers 422, though its rules didn't finish | `runWrite` (`internal/core/write.go`) asks `internalText` whether the problem carries an internal problem, as its code or as a merged violation; when `classify` makes it busy, it answers 503 busy, retryable, counted as timed out. `timeout_busy` keeps its meaning | `TestRuleStatementPastTimeOutIsBusy`, the case "beside a broken rule's refusal", SQLite and PostgreSQL: the reviewer's probe, kept | fold/s1s2-red.log: `422 required_fields_missing: Updating PA-1 needs 1 field., want a retryable 503 busy`, both engines |
| S2: a converted internal problem loses its text | `core.Config.Logger` (`internal/core/types.go`, wired from the server's logger in `internal/app/app.go`; nil logs to slog's default): one Warn line, "an internal problem past the write time-out answered 503 busy", with `op` and `detail`, where the conversion happens. `Stats.BusyInternal` keeps the first 5 as "op: text"; the soak's report keeps at most 5 as `busy_from_internal_samples`, beside its early-busy errors, never as unexpected | the same core test: the Warn lines, the sample and 2 writes timed out; `TestReportSamplesBusyInternal` (`tools/soak/report_test.go`) | fold/s1s2-red.log: `0 warnings logged, want 1`, `the sample [], want two`; fold/soak-unit-red.log: `the sample [], want the first 5 of 7` |
| N1: a composer forgets a dropped question once a read no longer lists it, so a read that landed before the closing post forgets a question reopened since | a drop keeps the question's id and the closing write's `event_seq` (the answer's post, Mark answered…, This answers…, and the entry menu's Withdraw and Supersede); `forget` drops a question only on a read whose `as_of_seq` is at or past that sequence, never at the drop. `useQuestionsToMe` returns the read's `as_of_seq` beside its rows; `Ticket.tsx` and `TicketPeek.tsx` pass it to the inline composer | ComposerAnswer "offers a reopened question again when the read without it landed before the post that closed it (R289 N1)": the reviewer's probe P5, kept; the R287 case rewritten with sequences | fold/mut-n1.log, `forget` back to "once unlisted": 1 of 14 failed, `expected [ 'note', undefined, 'Post' ] to deeply equal [ 'answer', 'e_q10', 'Answer' ]` |
| N2: an answer's post tells the composers only after the cited pictures are kept | `questionClosed` runs just after `idem.settle()`, before `uploads.keepCited` | ComposerAnswer "drops a question its answer from the reply dialog closed as soon as the post settles, before the cited pictures are kept (R289 N2)": the uploads module mocked so keeping never settles | fold/n2-red.log, the old order: 1 of 14 failed, `expected [ 'answer', …(2) ] to deeply equal [ 'note', null, 'Post' ]` |
| N3: a run can't show it met a refusal for a field set | `workflowModel.refusalLabel` (`tools/soak/workflow.go`) labels the case "required_fields_missing, one of a field set" when a state's `required_one_of` is left unfilled | `TestMoveCodesRequiredOneOf` gets a set of two fields ("one field of a set of two"); `TestRefusalLabelFieldSet`, new | fold/soak-unit-red.log: `label "required_fields_missing", want "required_fields_missing, one of a field set"` |
| N4: the record's subtest counts | the R285 checks row now counts lane/go-core-link.json in full: 62 top-level, 49 engine subtests on each engine (core 46, link 3), 6 cases under an engine subtest, 166 in all | — | — |

N1 rests on one sequence: the drop's `event_seq` and the read's `as_of_seq` are the workspace's one event counter. `Emit` (`internal/core/events.go`) numbers an event one past the counter it locked from `workspace.event_seq` (`internal/core/write.go`, `lockWorkspaceSQL`) and writes the counter back at commit; entry append and set-state return that number as `event_seq` (`internal/entry/append.go`, `internal/entry/setstate.go`); the ticket read returns `workspace.event_seq` as `as_of_seq` (`internal/ticket/model.go`, `loadSpace`; `internal/ticket/read.go`). A read that sees the close's commit has `as_of_seq` at or past its `event_seq`.

Tests:

| Test | Grade | Red run |
|---|---|---|
| `TestRuleStatementPastTimeOutIsBusy`, "beside a broken rule's refusal", SQLite and PostgreSQL | keep: the only test of a merged internal violation past the time-out, and of the log line and the sample | fold/s1s2-red.log |
| `TestReportSamplesBusyInternal` | keep: the only test of the report's bounded sample | fold/soak-unit-red.log |
| ComposerAnswer "offers a reopened question again when the read without it landed before the post that closed it (R289 N1)" | keep: the only test of the race's order | fold/mut-n1.log |
| ComposerAnswer "forgets a dropped question on a read at or past the event that closed it…" (R287's case, rewritten) | keep: the forget's other side | none of its own: its R287 form's red is lane/r287-1-red.log |
| ComposerAnswer "drops a question its answer from the reply dialog closed as soon as the post settles…" (N2) | keep: the only test of the order around `keepCited` | fold/n2-red.log |
| `TestMoveCodesRequiredOneOf`, "one field of a set of two" | merged into the existing test | fold/mut-n3.log |
| `TestRefusalLabelFieldSet` | keep: the only test of the label | fold/soak-unit-red.log |

Mutants, each restored by copy and compared with `cmp` against the fix, equal (the last line of each log):
- S1's check reverted (`p.Code != internal` back in `runWrite`): killed by `TestRuleStatementPastTimeOutIsBusy`, "beside a broken rule's refusal", SQLite and PostgreSQL (fold/mut-s1.log).
- N1's `forget` back to "once unlisted": killed by the P5 case alone, 1 of 14 failed (fold/mut-n1.log).
- N3's set check made "any one field is the whole set": killed by `TestMoveCodesRequiredOneOf`, "one field of a set of two", and `TestRefusalLabelFieldSet` (fold/mut-n3.log).

Checks at 29ac5afc, each gated with the load wait (threshold 16):

| Check | Result | Output |
|---|---|---|
| `gofmt -l cmd internal tools`; `go build ./...`; `go vet ./...` | empty; exit 0; exit 0 | fold/go-checks.log |
| `internal/core`, `internal/link` and `tools/soak`, SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | all pass, none skipped: 66 top-level tests (core 59, link 3, soak 4); 49 engine subtests on each engine (core 46, link 3); 6 cases under an engine subtest; 170 in all | fold/go-core-link-soak.json |
| `scripts/guard-check.sh ./internal/core` | 96 cases as expected; every test with every guard on: 157 passed, 0 PostgreSQL skipped; two older cases marked ok* | fold/guard-core.log |
| The soak, 500 rounds, seeds 1 and 7, SQLite and PostgreSQL | SQLite seed 1: pass, 11262 requests, `busy_503` 39; SQLite seed 7: pass, 11252, 87; PostgreSQL seed 7: pass, 11253, 37; PostgreSQL seed 1: stopped at round 403 on an unexpected error (Found, above), and passed when run again, 11290, 59. `internal_errors` 0 and no `busy_from_internal_samples` in every run. No case is labelled "one of a field set" in any of the five: the soak meets that path only by chance | fold/soak-sqlite-seed1.log, fold/soak-sqlite-seed7.log, fold/soak-pg-seed1.log, fold/soak-pg-seed1-run2.log, fold/soak-pg-seed7.log |
| The focused Vitest run of the composer's test files, at 29ac5afc's web change; `npm run typecheck` | 5 files, 26 passed; exit 0 | fold/web-focused-green.log, fold/web-typecheck.log |
| The full Vitest, `--maxWorkers=2` | 113 files, 1018 passed | fold/vitest-full.log |
| `npm run build`; `npm run guard-check` | exit 0, the bundle check's 8 files; 163 cases as expected | fold/web-build.log, fold/web-guard-check.log |
| `go build -o fold/baton-fold ./cmd/baton`, after the build | exit 0 | fold/baton-fold-build.log |
| Spec 29, `--repeat-each 10`, desktop and phone, `--workers=2`, against fold/baton-fold | 20 passed: 10 desktop, 10 phone | fold/pw-29-loop.log |
| The 23 composer and entry-menu specs above, desktop and phone, `--workers=2`, against fold/baton-fold | 187 passed, 32 skipped, as at R285 and R287 | fold/pw-composer-menu.log |

S2's narrowest hook is `core.Config.Logger`, not a `Hooks` entry: the hooks are for tests only.

| Commit | What |
|---|---|
| a01b0998 | phase-2-build (0bc309ff, R289) merged in |
| 6cf0956c | S1, S2: a write past its time-out whose answer carries an internal violation answers 503; the converted text is logged and sampled |
| c8fafb21 | N3: the soak labels a refusal for a field set; the unit test has a set of two fields |
| 29ac5afc | N1, N2: a composer forgets a dropped question on a read at or past its close, by sequence; an answer's post tells the composers as soon as it settles |
| 24f797f1 | The fold's check: the soak explains a move applied past an items_unsettled reading by an item of the ticket's changed since |
