# Hotfix batch 39a: the instance lock is free once released

No card: a flaky start found by candidate-37's full check. Product-wide: any operator who runs `baton migrate` and then `baton serve` on PostgreSQL meets it.

## Premise (at a0a43782)
- On PostgreSQL, `lockInstance` takes a session advisory lock with `pg_try_advisory_lock` on a dedicated connection (`internal/store/instancelock.go:51-55`). Its release only closes that connection (`instancelock.go:70`).
- PostgreSQL drops a session's advisory locks when its backend process exits, which happens after the client has closed the socket. A start right after a release can therefore still find the lock held, and with the holder's backend on its way out the refusal names no holder (`instancelock.go:58-67`).
- `Store.Close` closes both pools, then calls that release (`internal/store/store.go:254-268`). `app.Migrate` opens a store and closes it on return (`internal/app/local.go:211-216`); `app.New` then opens its own (`internal/app/app.go:285`).
- Candidate-37's guard check, under a load around 60: `TestUpgradeFromArcsWorld/postgres` (`internal/apitest/upgrade_test.go`, `upgradedWorld`) runs `app.Migrate` twice (`:431`, `:447`) and then `app.New` (`:456`), which failed with "another Baton process holds this database's instance lock" and no holder named. The same test passed 3 of 3 alone.
- The same race meets an operator running `baton migrate` and then `baton serve`.
- SQLite's lock is an exclusive lock on a file, released when the file is closed; it is not affected and is unchanged.

## The plan
- The release unlocks before it closes: `SELECT pg_advisory_unlock($1)` under its own bounded context, then the close. A failed unlock still closes, and the server then drops the lock when the backend exits, as before.
- The lock's purpose is unchanged (I22, G2): a second live server is still refused, and the guard `instance_lock` still turns the lock off.
- A PostgreSQL test takes and releases the instance lock and at once tries it from another connection, already open, 200 times, and requires every try to succeed.

## Verification standard
- The new test is red without the fix (the number of the 200 tries that found the lock held is recorded below), or, if the race does not show on this host, that is said and the test kept as a pin.
- With the fix: go build, go vet, `gofmt -l` empty; `go test -count=1` on `internal/store` and `internal/app`, and `internal/apitest -run Upgrade`, on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`); `scripts/guard-check.sh` on `internal/store`.

## The change
- `internal/store/instancelock.go`: on PostgreSQL the release runs `SELECT pg_advisory_unlock($1)` under its own bound (`unlockTimeout`, 5 s, separate from `Options.LockTimeout`, the budget for taking locks), then closes the connection. A failed or timed-out unlock still closes. Taking the lock, the refusal and its holder's name, the guard `instance_lock` and SQLite's file lock are unchanged.
- `internal/store/instancelock_test.go`: `TestInstanceLockFreeOnRelease`, PostgreSQL only. A probe connection is opened once; each of 200 rounds takes the instance lock, releases it and at once tries it on the probe, then frees it there. A try that finds the lock held is counted, and the round waits (at most 5 s) for the old session to end, so the next round starts free; the test fails with the count. Grade: keep.
- `internal/store/export_test.go`: exports `lockInstance` and its key to the external tests (`testenv` imports `store`, so an internal test cannot reach a PostgreSQL database).

## Commits
| Commit | What |
|---|---|
| 034780db | store: the release unlocks before it closes; `TestInstanceLockFreeOnRelease` |

## Checks
- Red first, at a load near 26, the new test with the old release (`go test -count=3 -run TestInstanceLockFreeOnRelease ./internal/store`, PostgreSQL 17): 3 of 3 runs failed, with 3, 1 and 1 of 200 tries finding the lock still held (5 of 600). The same, with the fix: 3 of 3 passed, 600 of 600 tries free.
- go build ./... and go vet ./... clean; `gofmt -l internal/store` empty.
- `scripts/with-postgres.sh env BATON_REQUIRE_PG=1 go test -count=1 ./internal/store ./internal/app`: both ok (`go test -list` names 10 top-level tests in store and 20 in app; those that run per engine run on both).
- `scripts/with-postgres.sh env BATON_REQUIRE_PG=1 go test -count=1 -v -run Upgrade ./internal/apitest`: ok, 12 tests, each on SQLite and PostgreSQL; 38 passed (tests and subtests), none failed or skipped.
- `scripts/with-postgres.sh scripts/guard-check.sh ./internal/store`: 8 cases, every case as expected; with every guard on, 21 passed (guard-check counts tests and their engine subtests) and no PostgreSQL test skipped. With `instance_lock` off, `TestSecondServerRefused` still fails on both engines.
- Logs, in the lane's work folder: red.log, green.log, check-store-app.log, check-upgrade.log, guard-store.log, vet.log.

## Install

Installed with hotfix-batches 38a, 38b and 39a and the parallel guard check (candidate-38) as 144f68db at 2026-11-13 18:45. The full check passed at 2fd42a49 and 0fbbfef6, in candidate-38 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,199 lines, 87 minutes), 1,283 browser tests on SQLite and 1,283 on PostgreSQL, the screens, 21 demos, the soak on each engine and the names check. The check found two tests that still expected the old rule, where any person owes an approval: the look world's upgrade test (fixed at 2fd42a49) and e2e 201 (fixed at 0fbbfef6); under R406 an approval is owed by whoever sent it. Rehearsed on a copy of live data (migration 11700 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
