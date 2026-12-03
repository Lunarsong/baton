# Hotfix batch 29, Not moved counts work

BAT-161 (R381, R386). Product-wide (R147): it reads the same on any operator's server. "Not moved: worked on but not moved" flagged tickets that held only conversation, or waited on a person. working_unmoved now counts the work of an agent that has held the ticket's claim since the ticket entered its state, leaves a ticket that waits on a person or a role alone, and says plainly who worked on it and where it sits.

## Premise

Checked on the base, 3ebe0006:

- `workingUnmoved` (internal/ticket/behind.go:225) counted every agent's entry (but question, answer and decision) and summary edit since `state_entered_seq`, with no test of the claim and none of a wait. Another agent's note, a reviewer's say, flagged the ticket.
- A claim is live by `liveClaimCond` (internal/ticket/holders.go:40): active, its lease and its session not run out. A takeover makes a new claim row whose `claim.taken_over` event names it (internal/claim/end.go:381); the ended row keeps `replaces` on the new one. A dead claim is ended, lazily, at its lease's or its session's end (`deathOf`, internal/claim/reap.go:134); a release or a break is an act with its own event.
- A decision is about a ticket through `decision_about` with the decision open or delegated (internal/ticket/rollup.go:328). A question's addressee is a handle, `role:<label>` or `any_human` (internal/ticket/entries.go:134).
- `api.Behind` (internal/api/resume.go:151) carried reasons and a sequence number, and the card (`api.Card.Behind`, internal/api/ticket.go:362) the newest code alone: neither named who made the change.
- The apitest clock stands still between requests, so a ticket's entry into a state and a release can share a millisecond: acts are ordered by sequence number.

## The change

- **Whose work counts** (`heldSince`, internal/ticket/behind.go): an agent's entries and summary edits count when it held a claim on the ticket at any moment since the ticket entered its state (R386): taken before the entry and held into it, or taken after, live now or ended since. By the clock: an active, expired or revoked claim whose lease and session outlived the entry (those ends are lease and session times). By the record: an act on the claim after the entry (taken, taken over, renewed, released, broken), or the takeover that ended it. A claim whose lease ran out before the entry counts for nothing.
- **Waiting is not stalling** (`waitsOnPerson`): a ticket with an open or delegated decision about it, an open decision wait, or an open question to any_human, a person or a role (R386) is not flagged working_unmoved.
- **Who** (`behindBy`): `api.Behind.by` and `api.Card.behind_by` name the newest reason's actor by handle, read once per call of `Behind`. The board card's budget is unchanged: a card over it loses `behind_by` whole, after the holder's responsible human (`fitCard`, internal/ticket/fit.go). The view's and the snapshot's worst cases carry a 40-character `by` and fit their budgets as they are.
- **The words** (R381):

| Where | Before | After |
|---|---|---|
| Check row (server) | Not moved: worked on but not moved | impl-1 worked on this but hasn't moved it out of Ready |
| Digest (CLI) | worked on but not moved | plan-1 worked on this but hasn't moved it out of Backlog |
| Needs me (title, why) | impl-1 worked on PA-2 but did not move it; Not moved for a day: worked on but not moved | impl-1 worked on PA-2 but hasn't moved it out of Backlog; Not moved for a day |
| The ticket's notice | Not moved: worked on but not moved. | Not moved: plan-1 worked on this but hasn't moved it out of Backlog. |
| The notice, several reasons | Not moved: worked on but not moved; handed off but not moved. | Not moved: an agent worked on this but hasn't moved it; handed off but not moved. The newest change is impl-1's. |
| The card's hover | Not moved: worked on but not moved | Not moved: plan-1 worked on this but hasn't moved it |
| The card's badge | Not moved · worked on | Not moved · worked on |

The notice names the agent inside the reason's words only when the flag has one reason: `by` is the newest reason's actor, and the flag does not say which reason is newest. The card's hover names no state: the card sits in its column. Another reason's hover reads by its `did` words ("impl-1 handed it off but did not move it"). The badge keeps its short form: the sentence is more than twice the length of the longest short form spec 161 fits in a card's badge row ("Not moved · claimed, unmoved").

- The end-to-end specs whose agent's notes flagged a ticket now give the agent the claim first (`claimAndRelease`, web/e2e/support/decision.ts), so they mean what they meant: 74 (in backlog, and again in ready after the move), 72 (in ready) and 25 (in backlog, the 200-entry world).

## Checks

Red first, both engines (SQLite and PostgreSQL, `BATON_REQUIRE_PG=1 scripts/with-postgres.sh`):

- R381, against the base's behind.go: TestWorkingUnmovedCountsWork failed at workedbehind_test.go:44 (rev-1's note on an unheld ticket flagged it).
- R386 `by`, with the field present and unfilled: TestWorkingUnmovedCountsWork failed at workedbehind_test.go:60 ("PA-2's flag names \"\""); held into the state and released: TestWorkingUnmovedClaimSinceEntry failed at :126 (not flagged).
- R386 role question, with `by` filled: TestWorkingUnmovedCountsWork failed at :73 (flagged while the question to role:reviewer was open).
- The card's budget, with `behind_by` and no cut: TestCardTitleAtWriteLimits kept 6 title characters, under 61.
- Mutants, each killed on both engines: no clock branch (:144, the lease that ran out after the entry), no acts branch (:59 and :126), the clock branch for any claim state (:53, a claim released in backlog at the entry's millisecond), no lease test (:136, a lease that ran out before the entry), no role question (:73). Without waitsOnPerson (R381): killed at :64.
- Web: the new NotMoved cases failed against the base notice (2 failed, 11 passed).

Green:

- gen-api; gofmt clean; go vet ./... clean; TestImportGraph ok.
- Both engines: internal/item 108 s, internal/needs 169 s, internal/digest 16 s, internal/cli 126 s, internal/notice 45 s, internal/claim 131 s; internal/ticket after the card's cut, 531 s.
- guard-check ./internal/ticket alone: 204 cases after R381. After R386 the run reported a mismatch whose line the lane's log did not keep; the rerun, with its whole output, is owed.
- Web: typecheck; Vitest for behind, needs, NotMoved and the board, 5 files, 91 tests; the full Vitest (--maxWorkers=2), 160 files, 1,443 tests; lint; npm run build and the bundle check.
- Playwright (--workers=1, a binary built by the global setup) on 74, 72, 25 and 161, desktop, phone and webkit: 21 passed, 12 skipped by their tags, 4 failed: 25's two top-screen cases on desktop and webkit wanted the notice, but the ticket's 20 open questions to the lead hold it (R381). 25 now wants no notice there and still measures the top screen at its limit before and after the move; its rerun is owed. 25 no longer measures the top screen with a notice (R183's FC4): that wants a world whose questions go to an agent, which may change the lead's top screen this spec holds at its limit.

## Review (round 1)

Direction: the work does what R381 and R386 ask: an agent's entries and summary edits count only under a claim live at some moment since the state entry; a ticket waiting on a decision, or on a question to a person, any_human or a role, is not flagged; the Check row, the digest, Needs me, the ticket's notice and the card's hover name the agent, and the state where the row has room for it.

Owed checks, run by the review:
- guard-check ./internal/ticket alone, both engines, the whole output kept: 204 cases, every case as expected (load 6 to 10). The lane's earlier mismatch, whose line was lost, did not recur; it ran at load 25 to 32.
- Playwright 25-summary-first, desktop and webkit, one worker: 9 passed; every top-screen measure reads a notice of 0 px.

Findings:
- should: heldSince's session test is unpinned. A mutant without `s.expires_at > t.state_entered_at AND (s.ended_at IS NULL OR s.ended_at > t.state_entered_at)` survives TestWorkingUnmovedCountsWork, TestWorkingUnmovedClaimSinceEntry and the Behind tests of internal/item and internal/ticket on both engines (`-run 'WorkingUnmoved|Behind|NotMoved'`); a session-end flow in the item tests' world is more than a ten-line test, so it is left to a fold. Fix: a case in TestWorkingUnmovedClaimSinceEntry where the claim's session ends in backlog with its lease still running, the ticket moves to ready, and the agent's note from a new session leaves it unflagged.
- should: spec 25 no longer measures the top screen with the Not moved notice (R183's FC4). Fix: a world whose questions go to an agent, or one with them answered, so the notice shows at the limit.
- nit: the card's hover names no state ("plan-1 worked on this but hasn't moved it"); the column names it. Accepted.

Mutant, by the review: working_unmoved counting any agent's note (heldSince dropped from the entry query) is killed by TestWorkingUnmovedCountsWork at workedbehind_test.go:44 on SQLite and PostgreSQL; restored and compared with cmp.

At the merge with hotfix-batch-29i (git merge-tree of the two heads):
- conflict, internal/digest/digest.go: both build the behind row; keep 29i's Move and this branch's By and State (29i's ticket map already carries the state).
- conflict, internal/cli/session_digest_test.go: PA-18 takes 29i's words, PA-20 this branch's.
- auto-merged but wrong: 29i's ticket.BehindRows reads behindWords[f.Newest], which no longer holds working_unmoved, so an agent's own needs.get row would read "Not moved: working_unmoved". Use WorkedWords with the agent's handle and the state's label, as Check does, with a test of the row's words.
- auto-merged but red: NotMoved.test.tsx at :63 and :72 expect the hand-off words 29i replaced. On the merged tree's web, typecheck passes and Vitest for behind and NotMoved gives 19 passed, 2 failed; expect "handed off, nobody picked it up" and "impl-1 handed it off and nobody picked it up".
- internal/ticket/behind.go merges cleanly. working_unmoved is for backlog and ready states and handoff_unmoved for active ones, so no ticket carries both. behind_by names the hand-off's writer: "Not moved: impl-1 handed it off and nobody picked it up".

Verdict: merge, with the four merge items; the two "should" items are follow-ups.
