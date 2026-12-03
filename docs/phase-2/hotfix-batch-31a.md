# Hotfix batch 31a: a review offer needs write; replays across a redaction

A review state's role is not offered to an agent that can't submit a review (BAT-159), and the integrity check replays a ticket and an entry across a redacted event, while a ticket's reopen finds the questions its close took from the event rows (BAT-149). Both are product-wide (R147). Built on efafb7ac.

## Premise

Checked on efafb7ac, by reading.

### BAT-159

- `internal/ticket/reviewneeds.go:198-208`: BAT-151's write check. An agent assignee that is not among `reviewingAgents` (`:378-405`: a member above viewer, not disabled, with a live connection that lists the workspace and holds write, review.submit's scope) is treated as not assigned, and `assignedBeyond` (`:448-466`) passes such an assignee by.
- `internal/ticket/reviewneeds.go:209-218`: the role path. When the review state names roles and the caller holds one (`heldRoles`, `internal/ticket/model.go:290-298`, an agent's session's acting role, whatever its connection's scopes), the row is offered owed by `role:<name>`, with no write check. The row reaches Needs me (`:53`) and `ticket.list ready_for=me` (`internal/ticket/ready.go:195`) alike.

**Plan.** Probe in `TestNeedsReview` (internal/needs): rev-1, holding the reviewer role the review edge names, with its connection's scopes set to read alone. If the role path offers the review, add BAT-151's check there (an agent not among `reviewingAgents` is passed by, as an agent that holds no role the state names is), behind a guard of its own, `review_role_able`.

### BAT-149

- **(a) The ticket replay** (`internal/ticket/check.go:104-195`) reads no `redacted` column. A redacted `ticket.created` parses as a ticket with no state, so the next `ticket.transitioned`'s `from` check (`:159-161`) reads "moves from backlog, but the ticket was in " (empty). A redacted `ticket.transitioned` (a move whose fields a redaction took) parses with no `from` and no `to`, so it fails the same check and leaves the state empty for the move after it. `ticket.state_remapped` (`:175-178`) checks `from` the same way. The rows of a ticket with a redacted event are not compared (`:233-242`, `check.RedactedObjects`).
- **(b) The entry replay** (`internal/entry/check.go:88-93`) skips every redacted event; a redacted `entry.appended` is remembered (`redactedAppend`) and its own later events are skipped. An answer's `entry.appended` closes its question (`:160-181`) and a successor's closes what it supersedes (`:149-157`); redacted, that move is lost, so the question's next `entry.state_set` fails its `from` check (`:199-201`) and its version check (`:202-204`). An answer and a successor are always on their target's ticket (`internal/entry/append.go:135`, `loadOne` by the ticket), and the event's `ticket_ids` survive a redaction.
- **(c) The reopen** (`internal/entry/closewith.go:37-44`, `:86-101`): `closedSeq` reads `closed_seq` from the payload of the question's last `entry.state_set`; after a redaction that payload is the marker, `closedSeq` returns 0, and the reopen leaves the question closed. A redaction reaches that event when someone redacts the question's `reason`, which a close sets to the state the move entered. The entry replay then also skips the redacted close (`check.go:88-93`), so the reopen's `entry.state_set` would fail its `from` and version checks.
- Questions reach `closed` only through `CloseQuestions` (`closewith.go:24`; `internal/ticket/transition.go:1080-1105`), in a move from an open state into a done or closed one, and a reopen's `LeftSeq` is the move into the state it leaves (`transition.go:441`), after which the ticket has not moved.

**Plan.** One rule for the replays: across a redacted event, an object's state is taken from its next event; the marker carries no structure, and the redacted data stays as it is. The ticket replay reads `redacted`: a redacted event of a ticket has its version checked and taken and its payload unread (a redacted `ticket.created` makes the ticket), and the ticket's next move takes its `from`. The entry replay: a redacted `entry.state_set` of a held entry has its version checked and taken; a redacted `entry.appended`, `handoff.written` or `review.submitted` leaves each held entry of its ticket with its state and version unknown; an entry's next `entry.state_set` takes its `from` (and its version when unknown), and an answer's `question_state` is taken for such a question. The reopen reads the seq of the question's last `entry.state_set` from its event row and opens the question when that close came after the move it undoes (`seq > LeftSeq`), not from the payload's `closed_seq`. No migration; the stored events stay as they are.

**Verification standard.** Red first, both engines: the BAT-159 step of `TestNeedsReview`; `TestRedactThenChangedAgain` gains (a) a ticket's title redacted, then moved, and a move's field redacted, then moved again, (b) an answer redacted, then its question taken back to open, and (c) a question closed with its ticket, its reason redacted, then the ticket reopened, the question open again; each with World.Check and `w.Audit`. Then the changed packages (ticket, entry, needs, redact) whole on both engines, `go vet ./...`, guard-check on internal/needs, and `baton audit verify` on a scratch world.

## Changes

### BAT-159: a review offer needs write

The probe confirmed it. `TestNeedsReviewPeople` already asserted the bug: its last step names the reviewer role while rev-1's connection lacks write, and expected rev-1 to hold all three reviews. That step now expects none for rev-1 while it lacks write, then gives it write back and expects all three. On efafb7ac it is red on both engines, in every reader: "rev-1's Review once the edge names a role rev-1 holds without write: [PA-1 PA-2 PA-3], want []", and the same for the digest's owed and ready parts and `ready_for=me`.

The fix (`internal/ticket/reviewneeds.go`, the role case of `reviewSpace`): an agent that holds a named role but is not among `reviewingAgents` is passed by, as an agent that holds no named role is. The row still reaches the role's other holders. The guard is `review_role_able`, with cases in `internal/needs/guardcases.txt`. It also covers an agent assignee that BAT-151 treats as unassigned and that holds the role.

### BAT-149: replays across a redaction

- **(a) The ticket replay** (`internal/ticket/check.go`) reads `redacted`. A redacted `ticket.created`, `ticket.updated`, `ticket.transitioned` or `ticket.state_remapped` has its version checked and taken, and its payload is not read. A redacted creation creates the ticket. After a redacted creation, move or remap, the ticket's state is unknown (`across`), and its next move or remap takes `from` as that state.
- **(b) The entry replay** (`internal/entry/check.go`) has an `unsure` map. A redacted `entry.appended` or `handoff.written` makes each held entry of its ticket unsure of both state and version, since it may have answered or superseded any of them. A redacted `entry.state_set` of a held entry has its version checked and taken, and makes that entry unsure of its state. An unsure entry's next `entry.state_set` takes `from` as its state (and version_after − 1 as its version when that is unknown) and clears the entry. An answer's `question_state` is taken for an unsure question. Entries the redacted event did not move keep their replayed state and are still compared with their rows. Entries it did move name the redacted entry in `superseded_by` or `resolution`, or are redacted themselves, so they stay with the redaction's record, as before.
- **(c) The reopen** (`internal/entry/closewith.go`). The probe confirmed what was read. After the close's reason is redacted, the reopen left the question closed on both engines ("the question is closed after the reopen, want open"). The replay had a second half: once a reopen does open it, the skipped redacted close makes the reopen's `entry.state_set` fail. The base binary reports "entry.state_set at seq 18 moves from closed, but the entry was open" on the scratch world below. `closingSeq` now reads the seq of the question's last `entry.state_set` from its event row. "From the rows" means the event row's `seq` column, because the entry row has no closed_seq column and this batch adds no migration. The reopen opens the question when that seq is greater than `LeftSeq`. This matches the payload's `closed_seq == LeftSeq` because no move lies between `LeftSeq` and the reopen: a move would have changed `state_entered_seq`. Only `CloseQuestions`, in a move into a done or closed state, puts a question in `closed`, and a command's events are consecutive, so a close after `LeftSeq` belongs to that move. (c)'s replay half is fixed by (b)'s rule for a redacted `entry.state_set`.

No migration. The stored events are unchanged.

## Commits

| Commit | What |
|---|---|
| `05b6b6a9` | The premise note |
| `341cff0f` | BAT-159: the role path's write check, guard `review_role_able`, `TestNeedsReviewPeople`'s role step |
| `1baa5e87` | BAT-149: the ticket and entry replays across a redacted event, the reopen's seq from the event row, `TestRedactThenChangedAgain`'s four new kinds |
| this record | The record |

## Tests

| Test | Grade | Red run |
|---|---|---|
| `TestNeedsReviewPeople` (internal/needs): the role step, rev-1 without write and then with write | keep (merged into the test whose last step encoded the bug) | efafb7ac, both engines, both kinds (true, session): rev-1 offered PA-1, PA-2 and PA-3 in Needs me, the digest's owed and ready parts, and `ready_for=me` |
| `TestRedactThenChangedAgain/ticket` (internal/redact): the title redacted (its `ticket.created`), then moved to wont-fix | keep | efafb7ac, both engines, World.Check and the audit: "ticket.transitioned at seq 3 moves from backlog, but the ticket was in " |
| `TestRedactThenChangedAgain/move`: a wont-fix move's field redacted (its `ticket.transitioned`), then reopened and moved to wont-fix again | keep | efafb7ac, both engines: "ticket.transitioned at seq 2 moves from , but the ticket was in backlog" |
| `TestRedactThenChangedAgain/answer`: an answer's body redacted, then its question taken back to open | keep | efafb7ac, both engines: "entry.state_set at seq 5 moves from answered, but the entry was open" and "has version_after 3 after version 1" |
| `TestRedactThenChangedAgain/closed_question`: a question closed with its ticket, the close's reason redacted, then the ticket reopened; the question is open again | keep | efafb7ac, both engines: "the question is closed after the reopen, want open" |

The four kinds join BAT-146's item, wait and summary kinds in one test, so each change has its own subtest.

## Checks

At `1baa5e87`, both engines (`BATON_REQUIRE_PG=1`, `go test -count=1 -json`, with tests and engine subtests counted together):

- ticket: 485 pass, 1 skip (`TestReadyAtScale`). entry: 144 pass. needs: 197 pass, 1 skip (`TestNeedsPartTimes`). redact: 174 pass. No failures.
- `go vet ./...` is clean, and gofmt lists nothing.
- guard-check on `./internal/needs`: 103 cases, every case as expected, and no `ok*` rows. `review_role_able` fails `TestNeedsReviewPeople` on both engines as listed. No other guard changed.
- **`baton audit verify`, the binary, on a scratch world.** A throwaway test (not committed) built a real SQLite world with `apitest.NewReal` at `1baa5e87`. It has three tickets: one whose title holds the word; one whose question lead answers with the word; and one whose question closes with the ticket's move to wont-fix. One `redaction.apply` takes the first ticket's title, the answer's body and the closed question's reason, which redacts 3 events: `ticket.created`, the answer's `entry.appended` and the close's `entry.state_set`. Then the first ticket moves to wont-fix, the answered question goes back to open, and the third ticket reopens to ready, which opens its question. `VACUUM INTO` copied the database into a data directory of its own. The binary built from efafb7ac (a `git archive` export) exits 1 with 2 of 94 checks failing: "ticket.transitioned at seq 14 moves from backlog, but the ticket was in ", "entry.state_set at seq 15 moves from answered, but the entry was open", "has version_after 3 after version 1" and "entry.state_set at seq 18 moves from closed, but the entry was open". The binary built at `1baa5e87` exits 0, with 4 streams and 94 checks verified.

**R90 triage.** There were no failures outside the red runs above. One probe run first failed on the test's own reopen, which needed the summary goal that the move to ready asks for. That was fixed in the test before the red runs that are recorded.

## Found

- When a review state names a role and the only agent holding it lacks write, the row reaches no one. This is the same as a role that nobody holds, and BAT-159 does not change it. Whether such a row should fall back the way an unnamed role does is a product question.
- The entry replay's `unsure` mark covers every held entry on the ticket of a redacted `entry.appended`, because the marker does not say which entry the event closed. Each of those entries loses one `from` check and one version check, at its next `entry.state_set`. Its row is still compared at the end.

## Review

Round 1, on `ca575115`. Verdict: **install**.

### Direction fit

Both items do what their cards ask. BAT-159 puts BAT-151's write check on the role path, so every reader (Needs me, the digest's owed and ready parts, `ready_for=me`) passes by an agent that holds the role but can't submit a review. People are unchanged: the new branch runs only for an agent. BAT-149 follows the brief's rule: across a redacted event, an object's state is taken from its next event, and the stored events are unchanged. "The reopen reads closed_seq from the rows" is read as the seq column of the closing event's row, because the entry row has no such column and the brief allows no migration. That reading fits. The equivalence with `closed_seq == LeftSeq` holds: only `CloseQuestions`, in a move into a done or closed state, puts a question in `closed`. No move lies between `LeftSeq` and the reopen, and a command's events are consecutive.

### Findings

| # | Severity | Finding | Evidence | What happened |
|---|---|---|---|---|
| 1 | nit | `stateSetPayload.ClosedSeq`'s comment says a reopen reads it | `internal/entry/payload.go:56-58` | Applied at `c2970282`: it is a record, and a reopen reads the closing event's seq from its row. Text only, so no run. |
| 2 | design (product question) | A review state whose role is held only by an agent without write reaches no one | Probe P5 below | This matches today's behaviour for a role that nobody holds. Whether such a row should fall back, as a state with no role does (R358), is the owner's call. |
| 3 | nit, no change | The entry replay's `unsure` mark covers every held entry on the ticket of a redacted `entry.appended` | `internal/entry/check.go`; `internal/redact/register.go:23-27` | Narrowing it to the entry the redacted event closed would need a link that survives. The answer's `fields` (its target) and a question's `resolution` are redactable, and a restored entry clears `superseded_by`. Each marked entry loses one `from` check and one version check, and its row is still compared. Keep the broad mark. |

### Probes

Each probe was run at `c2970282` on both engines, inside one `scripts/with-postgres.sh` cluster with `BATON_REQUIRE_PG=1`. Each kind ends with `World.Check` and `w.Audit`, which is `app.AuditVerify`, the function `baton audit verify` runs. The probe tests are kept in the review's scratch directory and are not committed.

| Probe | What it does | Result |
|---|---|---|
| P1, close and reopen twice | Close the question with the ticket, reopen it and close it again. Redact the question's reason, which takes both closes in one apply. Reopen, then close and reopen once more. | The question is open after each reopen. Check and audit pass. |
| P2, the redacted event is the object's last | Redact a ticket's creation and nothing follows it. Separately, redact a question's close and nothing follows that. | Check and audit pass. |
| P3, two redactions in a row | Redact a ticket's creation and its move in one apply, then reopen the ticket and move it. Separately, redact a note and the close of its ticket's question together, which are consecutive entry events, then reopen the ticket. | The question is open after the reopen. Check and audit pass. |
| P4, an answer, then a close | Redact an answer. Take its question back to open and close it with the ticket, then redact the close. Reopen the ticket and answer the question again. | The question is open after the reopen and answered after the second answer. Check and audit pass. |
| P5, a role nobody holds (`TestNeedsReviewPeople`, extended) | After the lane's last step, the review edge names `auditor`, a role nobody holds. | Every reader lists the same rows as in the lane's found case: pat has its assignment and nobody else is offered anything. Both engines and both kinds pass. |
| P6, a person holding the role | The edge names `auditor`, and pat holds that role. | pat is offered all three reviews in Needs me and in `ready_for=me`. People never reach the new branch. |

The probes ran green: `TestReview31aProbes` had 13 passes and no failures, P5 had 7 passes and P6 had 7 passes. On the lens's "unsure" set, see finding 3.

### Mutants

Each mutant was applied in the tree, run on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), then restored with `git checkout` and proved with `cmp` against `HEAD`.

| Mutant | Change | Killer, both engines |
|---|---|---|
| M1 | The role path without the write check (`if false && a.Kind == core.KindAgent ...`) | `TestNeedsReviewPeople/{sqlite,postgres}/{true,session}`: "rev-1's Review once the edge names a role rev-1 holds without write: [PA-1 PA-2 PA-3], want []". The same failure appears for `ready_for=me` and for the digest's owed and ready parts. |
| M2a | The ticket replay ignores `redacted` and parses the marker as the event | `TestRedactThenChangedAgain/ticket` and `/move`: "ticket.transitioned at seq 3 moves from backlog, but the ticket was in " |
| M2b | The entry replay takes a redacted `entry.state_set`'s state from its payload (the marker's empty `to`) | `TestRedactThenChangedAgain/closed_question`: "entry.state_set at seq 8 moves from closed, but the entry was " |
| M2c | A redacted `entry.appended` marks no held entry, as its payload names none | `TestRedactThenChangedAgain/answer`: "entry.state_set at seq 5 moves from answered, but the entry was open" |
| M3 | `closingSeq` reads the payload's `closed_seq` again (efafb7ac's `closewith.go`, `== LeftSeq`) | `TestRedactThenChangedAgain/closed_question`: "the question is closed after the reopen, want open" |

Every mutant was killed, and each restore matched `HEAD` (7 restores, each checked with `cmp`).

### Checks

- The lane's recorded results, reconciled from its `go test -json` record: ticket 486 declared = 485 pass + 1 skip (`TestReadyAtScale`); entry 144 = 144; needs 198 = 197 + 1 skip (`TestNeedsPartTimes`); redact 174 = 174. No failures. The engines are even: ticket 153 subtests on each, entry 47, needs 52 and redact 67. Guard-check: 103 cases, every case as expected. `review_role_able` fails `TestNeedsReviewPeople` on both engines. The scratch world's `baton audit verify` was SQLite only: 94 checks, the base exits 1 and the head exits 0. Both engines' audits are covered by `w.Audit` in the lane's test and in the probes below.
- Nothing the lane ran was rerun.
- This review's runs, at `c2970282`, on both engines: the probes' 13 passes, P5's 7 and P6's 7; five mutants, each killed by its subtest on both engines.
- One deviation: `go vet ./internal/redact`, run on the probe file before the first run, was not behind the load gate. It printed nothing.
- `c2970282` is text only, so it has no run of its own. Batch 31a's code is unchanged since the lane's `1baa5e87`, so the lane's runs still hold.

## Merged: the cancelled-write test's query match

The full check of batches 30 and 31 (run 2) failed TestInvariantsAfterCancelledWrite on both engines: "the check never read past the ticket events". The test spots the ticket check's event read by its exact prefix, `... payload FROM event`, and this batch's replay reads `payload, redacted FROM event`, so the test never released the held write. The test now matches the event read whatever columns follow payload. Red: check-all run 2, both engines; green: the test alone under -race, both engines.
