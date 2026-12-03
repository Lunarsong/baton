# Slice 3's load test: the pre-registration

This file fixes the load test's workload, measures and pass rules before any run (slice 3 plan, section 7; design 12, G12). A run's report names the commit of this file it ran against. A change to the workload or a rule after the first run is a new pre-registration, committed before the runs it governs, and the report says which one each run followed.

The harness is `tools/load`. It drives one `baton serve` through its HTTP interface only, the way the agents' command line and the web do, and reads the database directly only for the checks after a run.

## Workload

One instance, a fresh database, two workspaces (PA and PB), each with the Basic workflow and 200 tickets spread over its states, 25 agents and 5 people in each.

| Who | How many | What each does, for the whole run |
|---|---|---|
| Agent sessions | 50, 25 per workspace, each its own connection and host | Claims one ticket at the start (`claim.take` with `move_to`, a 900 s lease); a plain renewal (`claim.renew`, no progress) every 300 s; a renewal with progress every 10 minutes; a write every 30 s, in turn a summary edit, an entry, an item tick and a field edit on its held ticket; one feed each (`event.read` long-poll, its workspace) |
| People | 10, 5 per workspace, each in a web session | A board read (`board.get`) every 20 s; a write a minute, in turn a comment, an assignee change and a move of an unheld ticket; one SSE stream each (`event.stream`) |

- **Duration:** 30 minutes per engine, after a 2-minute warm-up whose numbers are not judged.
- **Timing:** each actor's first action is offset by a random fraction of its period, from a seed the report prints, so actors do not fire together.
- **Clients:** the harness runs on the same machine as the server, with its own clock for latencies; each request's latency is from just before it is sent to its last byte read.
- **Engines:** SQLite and PostgreSQL 17, one after the other, never at once.

## Measures

| Measure | How |
|---|---|
| Write latency | Every non-GET request, per operation and all together; p50, p95, p99 and the maximum |
| Read latency | Every GET but the long-poll and the stream, likewise |
| Feed delivery | For each write, the time from its response to the first feed (long-poll or SSE) that carries its event, per feed; p99 and the maximum |
| Reaper lag | A probe session takes a claim with a 60 s lease every 5 minutes and never renews it; the time from its `expires_at` to its `claim.expired` event |
| Errors | Every 5xx and every `busy`, by operation; 409 and 422 answers are counted apart, since the workload's moves may meet a column's limit |
| Renewal events | `claim.renewed` events written for plain renewals (the event table, by payload) |
| Bytes per 1,000 events | The database's size (SQLite: the file and its WAL; PostgreSQL: `pg_database_size`) before and after, over the events written |

## Pass rules (judged)

A run passes only if all hold, on each engine:

1. no 5xx and no `busy`;
2. p99 write latency at most 250 ms, p99 read latency at most 200 ms;
3. p99 feed delivery at most 2 s;
4. reaper lag at most 30 s for every probe;
5. plain renewals write no event;
6. after the run, every check passes: `baton audit verify`, and the soak's invariants (I5, I7, I9, I17) read in one snapshot.

## Reported, not judged

- **A ramp:** after the judged run, writers double (agents and people together) every 2 minutes until p99 write latency passes 1 s; the report gives the writers and the writes a second at each step, beside the spike's 159 and 197 commits a second.
- Bytes per 1,000 events (G12).

## Where

- **macOS:** labelled "shared laptop" in every table and chart, run only outside the timing holds other work on the machine sets; its numbers are evidence of shape, not of capacity.
- **Linux:** ubuntu-24.04 (ruling 13), the numbers the pass rules are judged on.

## What voids a run

- The harness's own errors (a refused connection, a client timeout) above 0.1% of requests: the run is void, not failed, and is rerun once; a second void is a failure.
- The machine's one-minute load, other than the run's own processes, above 16 at any sample (every 10 s): the run is void on macOS and rerun once.
- Every void run is reported with its reason; none is dropped.
