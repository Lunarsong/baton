# Hotfix batch 48b: the audit's idempotency checks follow a key's life (BAT-205)

## What it does

- **R449, R451:** an idempotency key lasts 7 days (API reference A8); after that the same key is a new request. The audit's two idempotency checks allow for it.
  - "More than one effect for an idempotency key" counts two keyed events of one workspace, actor and key only when the later came less than the key's life after the earlier. It reads keyed events only, in one ordered pass (a window over each key's events), so neither engine compares every event of an actor with every other.
  - "A keyed event without its idempotency record" passes an event when the key's record names it, or was made at least the key's life after it: a later use that made no event, such as fyi.read, counts too.
  - internal/check declares the key's life itself, so the audit imports nothing of the write path; a test in core pins the two values together.

## Commits

| Commit | What |
|---|---|
| 08e99625 | R449: both checks follow a key's life; TestIdemKeyReusedAfterItsLife and TestIdemChecksFollowKeyLife |
| 38a2ae32, e72381ce | R451: check 3 reads the key's record; check 1 reads keyed events only; counts pinned; a reuse by an operation that makes no event |
| dc96f30f | Applied in review: check 1's count pinned across actors and workspaces |
| 68aea5ea | check's own key life, pinned to core's (TestImportGraph) |

## Checks

Go on both engines: check, core, store and app; go vet; the guard check on check. Red first on both engines: a key reused after its life, within it, with a missing record, and reused by a read. Mutants: the lane's and the review's, each on both engines; the two that survive change nothing (time order, and the count of a grouped key). Measured before and after, on a copy of live data and on a million synthetic events: check 1 on PostgreSQL from 565 s to 0.61 s, on SQLite from 90.5 s to 1.06 s; check 3 under a second on both.

## Install

Installed as candidate-48 (0178eae2) at 2026-11-18 12:41, with no migration. The full check passed at 3f295b37 over runs 2 to 4: race tests on both engines, the API suite, fuzz and the guard check (its four PostgreSQL time-outs in one package came from a 25-minute freeze for another session's window and passed alone), Playwright on SQLite and PostgreSQL, the screens, every demo on both engines, the soaks (the PostgreSQL soak, frozen for 36 minutes in run 3, passed in run 4) and the names check. It was rehearsed on a copy of live data (events unchanged, audit ok, ready) and installed with a stopped backup; the live audit is ok.
