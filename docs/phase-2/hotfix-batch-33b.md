# Hotfix batch 33b: riding out a busy host

BAT-170 (the owner's answer on BAT-D88) and BAT-171, under R394. Product-wide: it works the same on any operator's server.

## Premise (at 858b8594)

- `internal/core/read.go:319` (`readErr`) answered 503 busy only for a read past its read limit (`lateError`) or a `context.DeadlineExceeded`; any other error was `e.internal`, a counted 500 "<op> failed inside the server." A statement or lock wait that ran out of time inside the limit (PostgreSQL's `statement_timeout`, 57014, or `lock_timeout`, 55P03) was such an error. The soak on PostgreSQL met "feed PA: 500 ... event.read failed inside the server." while PostgreSQL logged statement time-outs; the soak did not record the driver's error, and this is the path such a time-out takes.
- `internal/core/write.go:121` (`classify`) already maps `store.IsBusy` to 503 busy for a write; the read path had no such rule.
- `web/src/api/client.ts:139` (`call`) threw every refusal at once: a read answered 503 busy showed its error on the page, in the server's words, with an operator's `--read-timeout` advice.
- `web/src/lib/feed.ts:45` keeps the live feed's own back-off (1, 2, 5, 10 s) for its reads, which carry a `wait`.

## The change

- **A read that runs out of time is busy (BAT-171).** `readErr` maps `store.IsBusy` (PostgreSQL's 57014 and 55P03; SQLite's busy and locked) to 503 busy, retryable, with its retry_after: "<op> waited too long for the database; nothing was changed." It is not counted as an internal error. Guard `read_time_out_busy`, with its case in `internal/core/guardcases.txt`.
- **The web retries a busy read (BAT-170).** `call()` sends a GET answered 503 busy and retryable again after its retry_after (held between 250 ms and 2.5 s), then after 2.5 s and 5 s: three retries, ten seconds of waiting at most. While it waits the caller's promise is pending, so the page keeps what it shows. A write is never sent again without the person. A read with a `wait` (the live feed's) is left to its own back-off, so the retries do not stack on it. Stopping the read (its abort signal) ends the wait.
- **The error that remains says why.** After the retries the problem reads "Baton is slow because this computer is busy. It tried again three times." with the fix "Try again in a moment." and the page's Try again. The server's own detail and an operator's `--read-timeout` advice stay in the server's answer, its log and the CLI.
- Guard `ui_busy_retry`, with two cases in `web/ui-guardcases.txt`.
- `e2e/49-waits.spec.ts` serves the workflow's read busy for good; it now awaits that failure past the retries (15 s).

## Pictures

Lead's view, Graphite dark, at 1280, in the lane's shots folder, before (at 858b8594) and after:
- `before-01-lead-board-read-retried.png`, `after-01-lead-board-read-retried.png`: 1.5 s after the board's read was answered busy. Before, the error at once; after, the board's loading frame and no error.
- `before-02-lead-board-busy-error.png`, `after-02-lead-board-busy-error.png`: a read that stays busy. Before, the server's words and its `--read-timeout` flag; after, the plain words with Try again.

## Commits

| Commit | What |
|---|---|
| 6e6e63fd | Web: a busy read sent again quietly three times, the plain error, guard `ui_busy_retry`, Vitest, e2e 206, 49-waits |
| b7d3fecc | Server: a read whose statement or lock wait runs out of time answers 503 busy; guard `read_time_out_busy`; `TestReadTimeOutIsBusy` |

## Checks

| Check | Result | Red run |
|---|---|---|
| `TestReadTimeOutIsBusy`, both engines | pass | red on PostgreSQL before the change: 500 internal, "canceling statement due to statement timeout (SQLSTATE 57014)". The SQLite arm (a statement interrupted by its own context) passed before too: SQLite has no statement time-out, and its interrupted statement already answered busy |
| `scripts/guard-check.sh ./internal/core`, both engines | 179 tests pass with every guard on, 0 PostgreSQL skipped; 101 cases as expected | `read_time_out_busy` off fails the PostgreSQL case with the 500 (ok*) |
| `scripts/check-api-drift.sh` | no drift (181 operations) | |
| `npm run typecheck` | clean | |
| Vitest, `api/client.test.ts` | 15 pass | red on 858b8594's `client.ts`: 4 failed (no retry, no plain words, no abort of the wait, no `busyDelays`) |
| `npm run guard-check` | 202 cases as expected | |
| Vitest, full (`--maxWorkers=2`) | 170 files, 1,557 tests pass | |
| `npm run build` and a binary with the UI | built; `baton version` runs | |
| Playwright `--workers=1`, desktop, 206 on the 858b8594 binary | 2 failed, 1 passed (the pictures) | the red run: the error showed at once, in the server's words |
| Playwright `--workers=1`, desktop and phone: 206, 49-waits, p06-error-states, p08-notices, 182-doc-comments, 123-needs-busy | 64 pass, 5 skipped (screens), 1 failed: 49-waits' busy workflow read, which failed only after the retries | |
| Playwright `--workers=1`, desktop and phone, 49-waits after its update | 21 pass | |

## Review (round 1)

**Direction fit: yes.** The batch does what R394 (as amended) and BAT-170/171 ask: a busy GET is sent again quietly after its retry_after and twice more with back-off; a write never is; the remaining error reads "Baton is slow because this computer is busy. It tried again three times." with Try again and no serve flag; a read whose statement or lock wait runs out of time answers 503 busy, not a counted 500. One class of reads misses the retry (finding 1).

| # | Severity | Finding | Evidence | Fix, or what was done |
|---|---|---|---|---|
| 1 | should | A one-shot read that carries `wait=0` is never retried: `retriesQuietly` leaves out any GET whose URL has `wait`, and a `wait: 0` read is a plain read. The ticket page's history (`web/src/pages/Ticket.tsx:1109`, shown as the history's error), the arc's moves (`web/src/pages/arcs/ArcPage.tsx:430`) and the workflow editor's config check (`web/src/pages/WorkflowEditor.tsx:176`) still show a busy answer at once, in the server's words, with the operator's flag. | A Vitest probe: an events read with `wait: 0` answered busy, then the answer, is sent once and throws. | Fold lane: retry when `wait` is absent or 0, and let the live feeds' reads opt out (a call option the `Feed` reads pass), since the ticket feed's catch-up reads also carry `wait=0` (`Ticket.tsx:1119`). |
| 2 | should | `readErr`'s busy branch dropped the driver's error: no log, no count. A lock conflict that is a bug (SQLite's SQLITE_LOCKED, a same-connection conflict; PostgreSQL's 55P03) was a counted 500 the stage fixtures fail on (`internal/core/stages_test.go:192`); it now answers busy, the page retries it and says the computer is busy, and nothing recorded it. | `internal/core/read.go`'s branch returned the problem without `err`. | Applied at 3c389c40: the branch logs the driver's error at Warn, and `TestReadTimeOutIsBusy` checks the log keeps 57014 on PostgreSQL (red without the log line). Left for a fold: what to count, so that a read's lock bug fails the tests again (as a write's early busy does, `internal/core/write.go:257`) while a busy host's time-outs do not fail a soak. |
| 3 | nit | With the server's 250 ms retry_after the waits come to 7.75 s (0.25 + 2.5 + 5); only a retry_after of 2.5 s or more makes ten, against R394's "about ten seconds". | `busyDelays`; `problem.Busy` sets 250 ms. | Coordinator's call: accept, or make the back-off 3 s and 6.5 s. |
| 4 | nit | The SQLite arm of `TestReadTimeOutIsBusy` does not reach the new branch: it answers busy through the context's deadline, as before (the guard case says `pass sqlite`, and mutant M2 survives there). | M2's run below. | Accept: modernc's `sqlite.Error` has no public constructor, and a forced SQLITE_BUSY in a read needs a second connection holding the lock. |

Checked with no finding: the method check keeps writes from being sent again (M1); the board's, Needs', arcs' and Decide's feeds carry `wait` 1 or 25 and keep their own back-off; stopping a read ends the wait (`pause` listens to the request's signal); the response-to-request pairing holds, since the one middleware returns nothing from `onResponse` and openapi-fetch 0.17.0 then returns the response it passed, and a send outside the typed client has no pair and is not retried; two reads retried at once each get their own answer, a 429 is not retried, and a busy answer that turns non-retryable stops there (Vitest probes); `useApi`'s refetch is single-flight and keeps the data shown; the error is one `role="alert"` (`ProblemNotice.tsx:75`), shown once after the retries; every read binds through `core.BindRead`, so its errors reach `readErr`. Spec 49 still tests what it did: with the workflow's read failing, the drop is held and nothing is sent; the failure now comes after the quiet retries (8.5 s, its busy body has no retry_after), inside the 15 s wait, and both waits fit the 60 s test time-out.

**Mutants** (each restored and compared with `cmp`):

| Mutant | Killer |
|---|---|
| M1: `retriesQuietly` without the GET check, so a write is retried | `client.test.ts` "never sends a write again without the person" (fails at its 5 s time-out, waiting on the retry) |
| M2: `readErr` without the `IsBusy` branch | PostgreSQL: `TestReadTimeOutIsBusy` (500 internal, 57014). SQLite: survives (finding 4) |
| M3: `busyDelays` ignoring retry_after (1 s) | `client.test.ts` "sends a busy read again after its retry_after, then with back-off, and returns the answer" |

**Checks the review ran:**

| Check | Result | Red run |
|---|---|---|
| `TestReadTimeOutIsBusy`, both engines, at 3c389c40 | 2 of 2 pass | without the log line: PostgreSQL fails "the log does not keep the driver's error" |
| `go test ./internal/core`, both engines, PostgreSQL required, at 3c389c40 | ok | |
| Vitest `api/client.test.ts`, unmutated | 15 pass | |
| Vitest probes (four, not committed) | 4 pass | |
| Playwright `--list`, 49-waits, desktop and phone | 21 declared, the lane's 21 passed | |

The lane's results reconcile: its Playwright run declares 70 = 64 passed + 5 skipped + 1 failed (49-waits before its 15 s waits); client Vitest 15 = 11 passed + 4 red on the old client.
