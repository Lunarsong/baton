# FM-5: a ticket row its events do not rebuild, under load (investigation)

**Summary.** FM-5 is a defect in the test, not in the product, and stored data is unaffected. A cancelled request's write runs on in the server until it commits or rolls back. `TestCancellationStress` read its invariants as soon as its own clients returned, while such a write could still be committing. The ticket replay reads the ticket events and the ticket rows in separate statements, so an update that committed between the two reads looked like a row one version ahead of its events. A row and its event are written in one transaction, so they cannot commit apart. The test now drains the server before it reads the stats and the invariants. The test is from slice 1 (f09392d2), so the fix applies to phase-2-build as well as to slice 2d.

**The failure.** In check-all run 1's guard check (every guard on, the one-minute load at 20 to 38), `TestCancellationStress/postgres` (`internal/httpapi/cancel_test.go`) failed its invariant at `cancel_test.go:245`: "a ticket row that its events do not rebuild: ticket t_01M6D55ACQ1PGNVADR2SQASGWW: title is Checkout flow: w4 step 111, its events say Checkout flow: w0 step 104; version is 11, its events say 10". The same run's other assertions held: no lost connection, no commit of unknown outcome, no early busy. It did not recur in ten runs alone on each engine (ruling R189; `slice-2d-results.md`, "FM-5").

## Premise

Read at c51afb2a (slice 2d's tip). `cancel_test.go`, `harness_test.go`, `internal/core/write.go` and `internal/core/execute.go` are the same on phase-2-build (`git diff phase-2-build HEAD` on them is empty); the test dates from f09392d2.

**The row and its event are written in one transaction, on both engines.**
- `internal/core/execute.go:138`: the whole write, from identifying the credential to COMMIT, runs inside `runWrite`'s `fn`.
- `internal/core/execute.go:216`: `e.begin` opens one transaction on one writer connection; `execute.go:221` gives the command that transaction as both `c.Tx` and `c.Q`.
- `internal/ticket/update.go:91`: ticket.update's `UPDATE ticket ... version = ?` runs on `c.Q`, so on that transaction, with `WHERE ... AND version = ?` on the version it loaded.
- `internal/core/events.go:115`: `appendEvent` inserts the event through `store.InsertEvent(w.ctx, w.tx, ...)`, the same transaction.
- `internal/core/execute.go:273`: a keyed write's idempotency record (`w.putIdem`) is in the same transaction too.
- `internal/core/write.go:484`: one `w.tx.Commit()` commits all three; any error before it rolls back (`write.go:470-481`, `rollback` at `write.go:516`).

**The caller's context, before, during and after COMMIT.**
- `internal/core/write.go:154`: the write's context is `context.WithTimeout(context.WithoutCancel(ctx), WriteTimeout)`: a client that gives up cannot cancel it; only the server's write time-out can.
- `internal/core/write.go:266-273`: the transaction begins on `context.WithoutCancel(ctx)`, with no deadline at all (guard `commit_detach`).
- Before COMMIT, `write.go:477-481` checks the write time-out and rolls back if it has passed; statements before it run on `w.ctx`, so the time-out can cancel them, and the write then rolls back.
- During COMMIT, `database/sql`'s `Tx.Commit` checks the transaction's own context first (`sql.go:2298` in Go 1.27.1's library) and pgx's stdlib commits on the context `BeginTx` was given (`stdlib/sql.go:498` and `:926` in pgx v5.11.0). Both are the uncancellable `txctx`, so COMMIT is never cancelled. Were it cancelled mid-flight, pgx would close the connection and the outcome would be unknown, which `write.go:487-492` reports as `commitError` and the test asserts never happens (`cancel_test.go:235`).
- After COMMIT the handler builds its reply; writing it to a client that has gone fails, and changes nothing stored.

**A cancelled write keeps running on the server, and the test does not wait for it.**
- `runWrite` calls `fn` synchronously in the request's handler (`write.go:158`), so the handler, and its write, run to COMMIT or rollback after the client has given up.
- The client returns `context.Canceled` at once (`cancel_test.go:102`, `harness_test.go:476-478`).
- `cancel_test.go:203`: `wg.Wait()` waits for the eight client goroutines only.
- `harness_test.go:232-235`: the server is an `httptest.Server`, and `srv.Close()`, which waits for every request the server is still running, is called in `t.Cleanup`, after the invariants at `cancel_test.go:244`.
- So the invariants, and the stats read at `cancel_test.go:221`, can run while a cancelled request's write is still committing. A write runs at most the 150 ms write time-out to its deadline check, then COMMIT, which on macOS's test cluster flushes with `fsync_writethrough`.

**How the invariant reads.**
- `cancel_test.go:244` runs `check.Run(bg, w.st.R, ...)` on the reader pool (`internal/store/store.go:87`), not in a transaction: every query is its own statement with its own snapshot (PostgreSQL's read committed; SQLite autocommit).
- `internal/ticket/check.go` `Replay` reads the tickets' keys (`check.go:78`), then every ticket event (`check.go:101`, `ORDER BY workspace_id, seq`, with no limit or page), then the ticket rows (`check.go:206`).
- A ticket.update that commits between the event read and the row read leaves the row one version ahead of the events the check read: exactly FM-5's "version is 11, its events say 10".
- `baton audit verify` does not read this way: `internal/app/local.go:64` `AuditSnapshot` runs every check in one read-only transaction (repeatable read on PostgreSQL).

**The hypothesis.** The test reads its invariants while a cancelled request's write is still committing, through separate statements. It is not a product defect: a row and its event cannot commit apart. Both possibilities are tested below: if the row and the event disagree after every write has finished, it is a product defect.

## Plan

1. Reproduce `TestCancellationStress/postgres` under CPU load: the guard-check build (`-tags guardtest`), a throwaway cluster from `scripts/with-postgres.sh`, `yes` loops for load, many runs.
2. Prove the cause with a diagnostic build of the test (not committed): count the commits that land during the invariant check, and when the check fails, wait for the server's requests to finish and run it again. A second check that passes means the reads raced a commit; one that fails means a product defect.
3. A deterministic test of the interleaving: hold a cancelled ticket.update just before COMMIT, and let it commit between the check's event read and its row read.
4. Fix: the test waits for every request the server is still running before it reads the stats and the invariants.

## Verification standard

- The deterministic test is red without the fix (it fails with FM-5's message) and green with it, on both engines.
- `TestCancellationStress` at the load that reproduced the failure passes, on both engines, many times.
- `go test` of `./internal/httpapi` on both engines.

## Reproduction

Every stressed run below uses the guard check's build of the package (`go test -c -tags guardtest`, every guard on), a throwaway PostgreSQL 17 cluster from `scripts/with-postgres.sh` (`fsync_writethrough`), and 24 `yes` loops on the 16-core machine, stopped when each batch ends. The one-minute load during the batches was 28 to 77, including other sessions' work; check-all's was 20 to 38.

| Build | Runs (PostgreSQL) | Failures | Message |
|---|---|---|---|
| c51afb2a, unchanged | 50 | 1 | "title is Checkout flow: w7 step 115, its events say Checkout flow: w5 step 113; version is 9, its events say 8" |
| c51afb2a with the diagnostics below | 60 | 1 | "title is Checkout flow: w7 step 110, its events say Checkout flow: w2 step 111; version is 8, its events say 7" |

Two failures in 110 runs, both with FM-5's form: the row is one version ahead of its events, and the row's title is from one of a worker's last requests, of which two in three are cancelled.

## The cause, with its evidence

**The diagnostics (not committed).** The diagnostic build adds a `BeforeAdvance` hook, which core calls after COMMIT has returned. Once the clients have finished, the hook notes each commit's time. The invariant check runs through a `store.Queryer` wrapper that notes when each query starts. Commits are counted before and during the check. When the check fails, the diagnostics wait two seconds and run it again.

- **Writes commit during the check.** In 13 of the 60 diagnostic runs, one to three commits landed while the check was running, and in 2 runs one landed between the clients finishing and the check starting. Passing runs show the race too: it fails only when a commit lands between the replay's two reads.
- **The failing run's trace** (milliseconds after the clients finished):

  ```
  21.33 ms  query: SELECT t.id, t.workspace_id, w.key, t.number FROM ticket t JOIN workspace w ...
  21.75 ms  query: SELECT workspace_id, seq, at, type, object_id, version_after, payload FROM event WHERE obj...
  23.09 ms  query: SELECT seq, ticket_ids FROM event WHERE ticket_ids <> '[]' ORDER BY workspace_id, seq
  23.10 ms  COMMITTED ticket.update
  23.65 ms  query: SELECT t.id, t.workspace_id, t.number, t.type, t.title, t.state, t.priority, t.fields, ...
  ```

  The replay read the ticket events at 21.75 ms. A cancelled ticket.update committed by 23.10 ms. The replay read the ticket rows at 23.65 ms and found the update's row, but not its event. Two more ticket.update commits landed earlier in the same check.
- **The data is whole.** The same run's check, run again two seconds later, passes: "FM5 recheck after 2 s: passes". Every write had finished by then, and every row matched its events.

**The interleaving, deterministically.** `TestInvariantsAfterCancelledWrite` (`internal/httpapi/cancel_test.go`) creates a ticket, sends a ticket.update on a context it cancels, and holds the update in the `AtCommit` hook, after the deadline check and just before COMMIT. The client returns `context.Canceled`. The held write commits a second later, or as soon as the invariant check has read the ticket events, whichever comes first: a `store.Queryer` wrapper waits for the commit before the next query. Without a drain, the check reads the events, the update commits, and the check reads the rows. It fails on both engines with FM-5's message: "a ticket row that its events do not rebuild: ticket t_…: title is after, its events say before; version is 2, its events say 1".

**Not a product defect.** The row, its event and a keyed write's idempotency record are written on one transaction and committed by one COMMIT (the premise above). The client's cancellation never reaches that transaction, and COMMIT is never cancelled. The stress test's assertions that no connection was lost and no commit had an unknown outcome held in every run, the failing ones included. `baton audit verify` already reads every check in one snapshot (`AuditSnapshot`), so it cannot report this race on a live server.

**SQLite.** The same race can happen on SQLite, and the deterministic test fails there too without the fix. The stress test has not failed on SQLite, most likely because the window is narrower there (inferred, not measured): the tests' SQLite store leaves out fullfsync (`NonDurable`), so its commits are quicker than PostgreSQL's under `fsync_writethrough`.

## The fix

- `internal/httpapi/harness_test.go`: the world keeps its `httptest.Server`. `world.drain` closes it, which waits for every request the server is still running, a cancelled request's write included. Requests the server has not yet read are dropped. The cleanup's `srv.Close` stays, and does nothing on a drained server.
- `internal/httpapi/cancel_test.go`: `TestCancellationStress` drains after its clients finish and before it reads the server's stats and the invariants, so the stats count the late writes too. Its comment says that the invariants are read once the server has finished every request.
- `TestInvariantsAfterCancelledWrite`, as above. It drains, as the stress test does, then checks that the row and its events agree, that the check read past the ticket events (so the wrapper fired), and that the row holds the cancelled update at version 2.

Nothing in the product changes. The other places that run the invariants after HTTP requests already drain first: the feed fixture closes its server, and the soak shuts its server down before its final check.

## Red and green

| Run | Result |
|---|---|
| `TestInvariantsAfterCancelledWrite` with `w.drain()` removed, both engines | **red** on SQLite and PostgreSQL: "version is 2, its events say 1" |
| The same test with the fix, both engines | green (1.1 s and 1.6 s: the drain waits for the held write) |
| `TestCancellationStress` before the fix, under load (PostgreSQL) | **red** in 2 of 110 runs (Reproduction) |
| `TestCancellationStress` with the fix, under the same load | green in 200 runs on each engine: four batches of 40 with the plain build, and one batch of 40 with the diagnostics, in which 0 of the 80 runs had a commit during the check (2 had a commit during the drain, which the drain waited for) |
| `go test ./internal/httpapi`, both engines, at a9cde510 | ok (44 s) |
| phase-2-build with the fix applied (`git merge-tree`, tree 72c11e44, no conflict), the two tests on both engines | green |

At the reproduced rate (2 in 110), 200 clean runs would happen by chance about 3 times in 100. The diagnostic signal is stronger: 13 of 60 runs had a commit during the check before the fix, and 0 of 80 after it.

## Tests graded

- `TestInvariantsAfterCancelledWrite`: **keep**. It is the only test that pins the drain. Without the drain it is red on both engines, with FM-5's message.
- `TestCancellationStress`: unchanged apart from the drain.

## The live database

Not owed. FM-5 is a defect in the test, and no stored row or event can disagree this way, so `baton audit verify` on a copy of the owner's database was not run.

## Follow-ups (not this fix's)

- The soak runs `check.Run` on its reader pool in separate statements during rounds, as well as after shutdown (`tools/soak/main.go`, `remap.go`, `attach.go`, `waits.go`). Whether writes can still run during a round's checks was not examined here. If they can, the same race applies there.
- A test helper that runs `check.Run` inside one read-only snapshot, as `AuditSnapshot` does, would make every test's invariants immune to a late commit. It is not needed for this test once the drain is in place.

## Commits

| Commit | What | phase-2-build |
|---|---|---|
| d6a2ae3f | The premise note | fc9519ea |
| a9cde510 | The fix: `world.drain`, the stress test drains, `TestInvariantsAfterCancelledWrite` | 1c101dfd (merge-tree 72c11e44), tests green there |
| The record's commit | The investigation record | dbe20d8d |
