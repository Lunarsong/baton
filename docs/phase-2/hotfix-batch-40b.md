# Hotfix batch 40b: the ticket view's approval part, the submit's own notice, Goes to with a mixed role, the guard check's stop, and item.list's default

Follow-ups from recent reviews and checks, all product-wide: the ticket page read the open approval whole on every view of a ticket in an approval state, a holder's own move into a review state answered "not moved since you worked on it", a Goes to person could take a request away from a role's agents, a stopped guard check could leave test processes running, and item.list's default hid a plan's done and dropped steps without saying so.

## Premise (at 77850c81)
1. **The ticket view's request budget.** `ApprovalCall` read `wait.get` whenever it knew its ticket (`web/src/pages/ticket/ApprovalCall.tsx:41-42`, `:57`), drawn from `Ticket.tsx:679` and `TicketPeek.tsx:242` for every ticket whose view names an approval wait. It needs who owes the wait whole (party, parties, actors), its shares and its leanings, which only `wait.get` gave (`internal/wait/handlers.go:649-658`); the view's brief has the party alone (`internal/api/wait.go:297`). e2e 198's one view sat at its limit of 15 requests besides pictures (`web/e2e/198-request-bursts.spec.ts:27`). The waits block is never cut and held to 1,500 bytes (`internal/ticket/view.go` `neverCut`; `size2c_internal_test.go`), so the new part sits outside it.
2. **The submit-plan notice.** The notice is `mostBehind` (`internal/notice/notice.go:257-289`), R106's behind notice on every reply while a held ticket is behind. The reason is `claimedUnmoved` (`internal/item/behind.go`): an agent holds the claim on a ticket in a backlog, ready or review state, its change the newer of the claim's taking and the ticket's entry into its state. Plan review is a review state (`internal/workflow/arcs.go:108`) and the planner keeps its claim, so the submit's own reply said "PA-2: not moved since you worked on it in plan-review". Any holder's own move into a review state does the same (in-review here, in the test).
3. **Goes to with a mixed role.** `withGoesTo` skips an entry that would stop someone already asked from answering through `answersAsAddressed` (`internal/decision/goesto.go:86-91`, `authority.go:562`), which is true while any member the addressee names may answer. A role held by agents and by a person the kind admits stays true after a person joins and makes the request human-only, so the person joined and the role's agents could no longer answer. `effective` (`authority.go:128`) changes only `HumanOnly` with whom a request asks, so a join can take answering away from agents only.
4. **The guard-check runner.** `run_job`'s trap sent TERM to the test binary alone and waited (`scripts/guard-check.sh:190`): no KILL for a binary that catches TERM, and nothing for the processes a test started.
5. **item.list's default.** `state` defaults to `open` (`internal/api/item.go:197`); the doc said "Only items in this state; all for every one" and the summary "open ones by default" (`internal/api/register.go:739`). The CLI describes an operation from the API description (`internal/cli/ops.go:141`).

## The plan
1. `ticket.get?view=current` gains `current.approval`: the ticket's oldest open approval wait, who owes it whole, its shares and its leanings, as `wait.get` gives them, through an optional interface on the wait source (`ticket.WaitsApproval`), read by `ticket.get` alone, never by the snapshot. The budget cuts it whole before any other part, counted under `omitted.approval`. `wait.get` stays. `ApprovalCall` draws from it, reads `wait.get` only when the view lacks it (cut) or names another wait, and reads the ticket again after a share or a leaning.
2. The reply to a session's own move skips a held ticket that move made behind: its newest behind change is its entry into its state, made by the session's actor after the session's notice mark. The next reply carries the notice.
3. A Goes to entry is skipped when it would stop anyone already asked from answering, in person or as a holder of a role asked: a role's agents count, though its people still answer.
4. Each test binary runs in a process group of its own (job control in `run_job`), with no standard input; a stop sends TERM to the group, KILL after 5 seconds while the binary runs, then KILL to whatever of the group is left.
5. The API description and the CLI help say that item.list lists open items unless `state` says otherwise, and name `state=all`.

Measured after step 1, one view still read 15 requests besides pictures: `wait.get` was gone, but `snapshot.get`, the claim's read, came twice. `useClaim` (`web/src/pages/ticket/HoldLine.tsx`) trusted no read, so each part of the page that mounts it after the first read lands reads it again; the race had cost the view one request before ("13 or 14" in 198's notes) and now lost every time. The claim's read trusts a read just made for 10 seconds, as the ticket's does (`useTicket`'s `TRUST_JUST_READ`); a claim's event, a claim action and an invalidation read it again as before.

## Verification standard
- Each behaviour has a test that is red without it: Go tests with their guards off (`approval_in_view`, `behind_own_move`, `goes_to_role_agents`) or the change undone; the Vitest additions against the base's `ApprovalCall`; e2e 198 against a build without the web change.
- Checks: gen-api then check-api-drift; go build, go vet, gofmt; go test of the packages touched on both engines; guard-check on internal/decision, internal/wait and internal/notice; web typecheck and Vitest; e2e 198, 213 and 214 on desktop and phone, SQLite, one worker. The runner's stop by hand.

## The change
- `api.CurrentApproval` and `current.approval` on `ticket.get?view=current` (`internal/api/wait.go`, `internal/api/entry.go`); `ticket.WaitsApproval` (`internal/ticket/waits.go`), filled in `ticket.get`'s view read (`internal/ticket/read.go`) and cut first in `fitCurrent` (`internal/ticket/view.go`); the wait source's `Approval` (`internal/wait/share.go`, guard `approval_in_view`). `wait.get` is unchanged.
- `ApprovalCall` takes `approval` and `onChanged`; the ticket page passes `cur.approval` and its block reload, the ticket panel its `changed` (`web/src/pages/ticket/ApprovalCall.tsx`, `Ticket.tsx`, `board/TicketPeek.tsx`).
- `useClaim` trusts a read just made (`web/src/pages/ticket/HoldLine.tsx`).
- `notice.Tickets.Behind` gives each mark's sequence number as well as its time (`internal/notice/notice.go`, `internal/app/app.go`); `mostBehind` skips a ticket whose newest behind change is its entry into its state, made by the session's actor after the session's notice mark (guard `behind_own_move`). The text of the notice is unchanged.
- `stopsAnswering` in `internal/decision/goesto.go` judges each member an addressee names, before and after the join (guard `goes_to_role_agents`); `answersAsAddressed` stays for `addresseeMay`.
- `scripts/guard-check.sh`: `stop_test` and `stop_grace=5`; `run_job` turns on job control, so each test binary leads a process group of its own, and gives it `/dev/null` as standard input.
- `item.list`'s summary and its `state` parameter's description (`internal/api/register.go`, `internal/api/item.go`), which `baton ops item.list` prints.

## Commits
| Commit | What |
|---|---|
| 9c59c350 | ticket.get's current-state view carries the open approval's owed_by, shares and leanings (approval), cut whole first; wait.get stays |
| c45e37c1 | notice: the reply to a holder's own move that makes its ticket behind carries no behind notice; the next reply does |
| 396b94d4 | decision: a goes_to person skips a request to a role whose agents may answer it, though a person holding the role may too |
| b3610dde | e2e 198: one view and one live event read no approval whole (wait.get) |
| a89b8c20 | web: the approval call draws from the ticket view's approval part and reads the ticket again after a share or a leaning; wait.get only when the view lacks it |
| f9be43b9 | web: the claim's read trusts a read just made, as the ticket's does, so one view reads snapshot.get once; e2e 198 holds it and five in a row to no wait.get |
| 49319404 | item.list: the API description and the CLI help say it lists open items unless state says otherwise, and name state=all |
| aa3395b0 | guard-check: each test binary runs in a process group of its own with no standard input; a stop sends the group TERM, then KILL after 5 s |

## Checks
Red runs:
- `TestApprovalInView` with `approval_in_view` off, SQLite: "ticket.get?view=current has no approval part" (`red-approval-in-view.log`).
- `TestApprovalPartCutFirst` with the cut disabled: "the view at the write limits kept its approval part" (`red-approval-cut.log`).
- `TestBehindNotOnOwnMove` with `behind_own_move` off: the reply to the move into in-review carried "PA-1: not moved since you worked on it in in-review: move it, or release it." (`red-behind-own-move.log`).
- `TestGoesToKeepsRoleAgents` with `goes_to_role_agents` off: the request asked `[role:implementer ola]` with goes_to_added, and ops-1's answer was refused 403 `human_only_decision` (`red-goes-to-role-agents.log`).
- The ApprovalCall Vitest file against the base's `ApprovalCall.tsx`: 2 of 6 failed, the view-carried read and the re-read after a leaning (`red-vitest-approvalcall.log`).
- e2e 198 desktop against a build with the server change and the base's web: "no approval read whole", expected 0, received 1; one view 15 besides pictures with `wait.get 1`, five in a row `wait.get 5` (`red-198.log`).
- e2e 198 desktop without the claim's trust: "snapshot.get in one view", expected at most 1, received 2 (`red-198-snapshot.log`).
- The runner's stop, by hand with stand-in binaries (`stop-synthetic.sh`, `stop-synthetic.log`): with the base's trap, a child that ignores TERM was left running, reparented to pid 1.

With the change:
- `scripts/gen-api.sh`, then `scripts/check-api-drift.sh`: no drift, 186 operations (`check-api-drift.log`). `go build ./...`, `go vet ./...` clean; `gofmt -l .` printed nothing.
- `go test -count=1 -timeout 45m` of internal/decision, ticket, wait, api, app and notice on SQLite: all ok (`go-sqlite.log`); under `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, PostgreSQL 17: all ok (`go-pg.log`).
- `scripts/guard-check.sh ./internal/decision ./internal/wait ./internal/notice` under PostgreSQL 17: every test with every guard on passed (302, 87 and 33, none skipped); 308 cases, every case as expected, the three new guards' six among them. Four cases marked ok*, `supersede_once` and `wait_targets` on both engines, as before this batch (`guard-check.log`).
- Web typecheck, both configs, clean; Vitest `--maxWorkers=2`: 194 files, 1,744 tests passed (`green-typecheck.log`, `vitest.log`).
- e2e 198, 213 and 214 on SQLite, desktop and phone, one worker, a fresh build: 12 passed (`e2e.log`). 198's one view: 14 requests besides pictures on desktop and on the phone, `wait.get` 0 and `snapshot.get` 1; one live event 4; five approved in a row 98 (was 103), `wait.get` 0.
- The runner's stop, by hand (`stop-hand.sh`, `stop-hand.log`): guard-check on ./internal/cli under PostgreSQL, TERM to the runner while two test binaries ran, each the leader of its own process group (pgid = pid, apart from the runner's): the runner and its cluster ended at once and no process was left. With stand-in binaries (`stop-synthetic.log`): one that ignores TERM, with a child that does too, ended 5 s after TERM with nothing left; one that ends on TERM, with a child that ignores it, ended at once with nothing left.
- The runner under a terminal (`script`, a pseudo-terminal as its controlling one), where job control gives each job's commands a process group of their own but leaves the terminal with the runner's group (under /bin/bash 3.2 a job's foreground command does not take the terminal, so an interrupt still reaches the runner's INT trap; review 40b): guard-check on ./internal/notice under PostgreSQL, 21 cases, every case as expected, exit 0 (`tty-guard.log`); `stop-hand.sh` on ./internal/notice, TERM while two test binaries ran, each its own group: ended within 1 s, no process left (`tty-stop.log`). The terminal's modes were as before both (`icanon isig echo`).
- Logs, in the lane's work folder.

## Found
- The behind notice says "not moved since you worked on it in <state>" for every reason. For `claimed_unmoved`, a holder still holding a ticket it moved into a review state, the next reply after the move still says so, though the holder did no work there; the words fit R106's "move it, or release it" but not "worked on it". Whether a planner keeps the arc's claim through plan review (and is told to release it on each reply) is for the coordinator.

## Install

Installed with hotfix-batches 40a and 40b (candidate-40) as 620730b6 at 2026-11-14 21:20. The full check passed at 34edacfa, in candidate-40 runs 1 to 5: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,216 cases), 1,295 browser tests on SQLite and 1,295 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked `lean_on` on a card and a ticket row, a read's answer that is never stored (34edacfa). Two failures were not the candidate's: the fuzz step lost its corpus to a cache trim during the run and passed when run again, and one guard case (the redaction plan's occurrence needs, on PostgreSQL) timed out under load and failed as expected when run alone.

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
