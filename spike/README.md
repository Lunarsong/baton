# Baton slice 0 spike

A throwaway prototype of the riskiest mechanism in the [Phase 1 design](../docs/phase-1/design.md): the write path's lock, claims, versions, idempotency keys, the event feed and the session-ending race, on SQLite and PostgreSQL, in the stack section 13 chose. It also measures the MCP tool-list size and cross-compiles a binary for six targets. It is not the start of the product: slice 1 rebuilds these pieces properly. What was found is in [RESULTS.md](RESULTS.md).

## Stack

Go 1.27; bun v1.3 over `modernc.org/sqlite` (pure Go) and pgx v5; goose v3 with embedded migrations in the SQL both engines share; the official MCP Go SDK (only for the tool-list measurement); `net/http` for a small HTTP layer.

## Layout

| Path | What it is |
|---|---|
| `internal/store` | Opens either engine under bun, takes the instance lock (I22) and migrates. SQLite: one writer connection under `BEGIN IMMEDIATE` behind a first-come-first-served gate, WAL, `synchronous=FULL` with `fullfsync`, read-only readers. PostgreSQL: a writer pool and a reader pool, READ COMMITTED; each lock statement bounded by `statement_timeout`. |
| `internal/store/migrations` | The schema, in the subset both engines share. The unique partial index on active claims is I5. |
| `internal/core` | The write path: validation, the lock statement, `now` read after it, gap-free hash-chained events, reader and long-poll (rechecking its session), sessions, claims (take, renew, takeover, release, reaper), versioned summary updates, idempotency keys, WIP limits. Writes and feed reads run detached from the caller's context; writes under a server-side time-out that never cancels `COMMIT`. |
| `internal/canon` | RFC 8785 canonical JSON (integers only). |
| `internal/guard` | Names each invariant guard; a build tagged `guardtest` can switch guards off through `SPIKE_GUARD_OFF`. |
| `internal/httpapi` | The HTTP routes of appendix A2 for these operations (a handler's panic is recovered and counted), and a client that reports cancelled requests. |
| `internal/check` | The invariants as queries, and checks over each round's new events (chain, keys, takeover authority, holder-only updates), used by the cancellation test and the soak. |
| `internal/testenv` | A fresh database per test: a SQLite file in a temporary directory, or a new database on the throwaway PostgreSQL cluster. |
| `internal/mcptools` | The 42 MCP tools of appendix A2, grouped into the A11 profiles. |
| `cmd/soak` | The soak: mixed concurrent operations with checks after every round. |
| `cmd/spike` | The smallest binary linking the whole stack and both drivers. |
| `cmd/toolsize` | Measures each profile's `tools/list` result through the SDK. |
| `scripts/` | `with-postgres.sh`, `guard-check.sh`, `soak-guard-check.sh`, `cross-build.sh`. |
| `results/` | The outputs RESULTS.md cites. |

## Running it

Run these from this directory. PostgreSQL runs need the server binaries (`initdb`, `pg_ctl`, `postgres`): put them on `PATH`, or set `PG_BIN` to their directory, for example `PG_BIN="$(brew --prefix postgresql@17)/bin"`.

**Tests on both engines.** `scripts/with-postgres.sh` runs `initdb` into a new temporary directory, starts the server on a free port with its socket in that directory, exports `BATON_SPIKE_PG_URL`, runs the command, then stops the server and deletes the directory, also when the command fails or the script is interrupted. It exits with the command's status. On macOS it starts the server with `wal_sync_method=fsync_writethrough`, the only setting there that makes a commit survive a power loss; `BATON_SPIKE_NONDURABLE=1` keeps PostgreSQL's default for comparison, and `PG_OPTS` passes further server options.

```sh
scripts/with-postgres.sh go test -race -count=1 ./...
```

Every test runs once per engine as the subtests `sqlite` and `postgres`. Without `BATON_SPIKE_PG_URL` the PostgreSQL subtests are skipped and say so, so `go test ./...` alone tests SQLite only. SQLite commits are durable on macOS too (`fullfsync`), which makes the suite take about a minute and a half; `core.Config.NonDurable` turns that off for comparison.

**Each guard's test fails without the guard.** This builds the tests with the `guardtest` tag, runs each invariant's test with its guard switched off, and prints one line per case; it exits non-zero if any case differs from its expectation. The soak's check runs up to 1,000 rounds per guard, states for each whether the soak itself should catch it, and prints each run's throughput and lock-wait p99.

```sh
scripts/with-postgres.sh scripts/guard-check.sh
scripts/with-postgres.sh scripts/soak-guard-check.sh   # the soak's assertions catch them too
```

To switch a guard off by hand: `SPIKE_GUARD_OFF=wip go test -tags guardtest -run 'TestWIPUnderConcurrentClaims' ./internal/core`. The names are listed in `internal/guard/guard_test_build.go`.

**The soak.** Each round, every worker sends one request over HTTP (a quarter of them cancelled after 0 to 3 ms); then the invariants are checked at the round's time, and the fake clock moves on. Every refusal must be one appendix B gives that operation in that case (a `503 busy` only once its lock wait passed the budget or the write time-out fired), and successes are checked too (one effect per version, claim and key; a retried takeover or release returns its result). It stops at the first violation, prints a JSON report and exits non-zero on failure.

```sh
go run ./cmd/soak -engine sqlite -rounds 10000 -out out/soak-sqlite.json
scripts/with-postgres.sh go run ./cmd/soak -engine postgres -rounds 10000 -out out/soak-postgres.json
```

Flags: `-workers` (16), `-seed` (1), `-cancel-pct` (25), `-full-check-every` (500), `-lock-timeout` (5s), `-write-timeout` (500ms), `-stall-permille` (1: commands per thousand that stall holding the lock for up to twice the write time-out), `-session-ttl` (20m, so sessions expire and the reaper revokes), `-non-durable` (skip SQLite's `fullfsync`, for comparison). The report gives throughput and lock waits per 1,000 rounds as well as overall, since the database grows as the soak runs.

**Cross-compiling.** Builds `cmd/spike` with `CGO_ENABLED=0` for Linux, macOS and Windows on amd64 and arm64 into `bin/`, and prints the sizes.

```sh
scripts/cross-build.sh
bin/spike-darwin-arm64 -engine sqlite -dsn ./x.db            # opens, migrates, prints the version
bin/spike-darwin-arm64 -engine sqlite -dsn ./x.db -listen 127.0.0.1:8080
```

**The MCP tool list.**

```sh
go run ./cmd/toolsize -out out/toolsize.json
```

`bin/` and `out/` are ignored by git.
