# Hotfix batch 11: Needs me under load (BAT-70), and a workspace the session does not act in (BAT-71)

R225 and R224, for every operator's server (R147): Needs me failed whole when the server's machine was overloaded, and an agent whose session does not act in a workspace its connection holds got the not_found of an unknown workspace. This record holds the premise, each part's cause, fix and tests, the measurements, the checks, the captures and the commits.

## Premise note

Checked against the code at 586e9e55. The lines this batch changes:

| What | Today | Where |
|---|---|---|
| needs.get's read | One `c.Read`: the caller's workspaces, then `owedRows`, `decision.AskedOf` and, for a person, `checkRows` (Check and FYI), each a run of statements; any error fails the whole read. | `internal/needs/get.go:55-133` |
| The read limit | `ReadCmd.Read` runs fn in one transaction on the reader pool under `context.WithTimeout(ReadTimeout)`, then commits; a deadline is 503 busy ("ran past the server's read limit"), with no fix. | `internal/core/read.go:41-56`, `:90-98`, `:131-145` |
| Its setting | `config.ReadTimeout` is fixed at 5 s with no flag; `--max-poll-wait` is the pattern (flag, range check and message). | `internal/config/config.go:66-68`, `:143`, `:161`, `:231-233` |
| needs.get's answer | Counts, sections, heads; no way to name a part left out. Section reads take `decide` to `fyi`; You asked rides in Decide's section. | `internal/api/needs.go:216-271` |
| The web | `useNeedsCounts` keeps `counts` alone; Needs me shows a whole failure with Retry. | `web/src/api/queries.ts:229-237`; `web/src/pages/Needs.tsx`; `web/src/components/AppBar.tsx:107-150` |
| A session outside a workspace | Stage 2a answers not_found when the caller is not a member or its credential's workspaces (a session's acting roles) do not reach the workspace, the same 404 in both cases. | `internal/core/stages.go:507-531`, recheck `:743`; `tokenAllows` `:475-485` |
| session_ended | "Session S has ended (REASON)." with `end_reason`; no fix. Returned by `checkSession`'s `ended()`. | `internal/problem/constructors.go:36-41`; `internal/auth/identify.go:478-512` |
| `baton session show` | Names the session, its roles and permissions; nothing of the connection's other workspaces. | `internal/cli/session.go:374-422` |

**What a cancelled statement does to a read transaction**, probed on both engines (a throwaway test, not kept: a read transaction, one statement that never ends on its own, then another statement, a rollback and the pool):

| Engine, how the statement is stopped | The statement | The transaction after | Rollback | The pool |
|---|---|---|---|---|
| SQLite, the statement's context deadline (modernc interrupts it) | `context deadline exceeded` | open: the next statement reads | clean | the same connection |
| PostgreSQL, the statement's context deadline (pgx's default) | `timeout: context deadline exceeded` | gone: `driver: bad connection` | `conn closed` | pgx closed the connection; the pool opened another |
| PostgreSQL, a server-side `statement_timeout` | `57014 canceling statement due to statement timeout` | aborted: `25P02` on the next statement | clean | the same connection |

So on PostgreSQL a part is stopped by the server (`statement_timeout`, set local to the transaction) and never by its context, which would close a connection under load (the cost `TestCancelledReadsKeepConnections` guards against); on SQLite its context interrupts it. Either way, after a part runs out no later part has time left, no further statement runs, and the transaction ends with a rollback.

**The plan.**
1. needs.get reads its parts in order: owed rows (failing whole as now), then You asked, then Check and FYI; each later part has the read limit's remaining time less a fifth of the limit. A part that runs out is named in `unread`; its counts are 0 and left out of `total`. A section read reads its own part first. The busy refusal's fix says to retry and names `--read-timeout`.
2. `--read-timeout` seconds, default 5, 1 to 60, checked as `--max-poll-wait` is.
3. The web shows what came: one line per unread section with Retry (that section alone); the badge marks a partial count.
4. Each part timed on a world at the write limits; a query changes only with both times and its plan here.
5. 403 `workspace_not_in_session` for a member whose connection holds the workspace and whose session does not act there; every other case keeps not_found word for word.
6. session_ended's detail says how the session ended, its fix names `baton session start` with the session's roles.
7. `baton session show` names the connection's other workspaces.
8. The README's agent walkthrough: a session acts only in the workspaces it names, and how sessions end.

**Verification.** Each fix has a test that fails without it; the read-limit tests slow one part with a statement that never ends on its own (no sleeps), on both engines, and check the pool afterwards. The checks the brief names, at each part.

## Parts 1 and 2: needs.get reads its parts in order, and `--read-timeout` (R225)

One commit: the busy refusal's fix names the flag, and the flag's operator docs name what Needs me does within it.

**Cause.** needs.get read the owed rows, You asked and Check and FYI in one transaction under one 5-second limit; past it, the whole read was 503 busy, so on an overloaded machine Needs me showed nothing. The limit was fixed in the code.

**Fix.**
- `core.ReadCmd.Part` runs a later part on the read limit's remaining time less a fifth of the limit, and reports a part that runs out without an error; `Read` then ends the transaction with a rollback, since PostgreSQL has aborted it and its COMMIT would answer that it rolled back. On SQLite the part's context interrupts it. On PostgreSQL the part's statements run on the read's own context, under a `statement_timeout` local to the transaction that ends each one by the part's end (set again only when the one set would let a statement run past the end by more than a tenth of the limit), and none starts after the end; the timeout is reset after a part that reads in time, so COMMIT runs without it. A cancellation by the server (57014) counts as running out even when the server's clock reaches the end a moment before ours: the first runs of the test met that once in six.
- needs.get reads the owed rows first (failing as before), then You asked, then a person's Check and FYI. A part that runs out is named in `unread` (`asked`; `check` and `fyi`), its sections count 0, and so the one count leaves them out. A section read reads its own part first, so Retry of an unread section reads it ahead of the rest; `section=asked` pages Decide's You asked alone, for its Retry. Guard `read_parts`.
- The busy refusal of a read says "Retry in a moment."; to an operator it adds the read limit and `baton serve`'s `--read-timeout`.
- `baton serve --read-timeout SECONDS`: 5 by default, 1 to 60, refused as `--max-poll-wait` is ("--read-timeout 0 must be 1 to 60 seconds: one read's limit is 5 by default", exit 2). `config.ReadTimeout` stays a duration, so tests set shorter limits. The README's quick start names it; the API reference's `needs.get` and `busy` rows say what the read does.

**Tests.**
- `TestNeedsUnderLoad` (needs; keep), both engines, a 2-second read limit, one part slowed by a statement that never ends on its own (SQLite: a recursive count its context interrupts; PostgreSQL: `pg_sleep`, which the server's timeout stops), no sleeps: Check slowed leaves `unread` [check fyi] with Decide's row and You asked shown and the one count less Check (also with `fields=counts`); You asked slowed leaves [asked check fyi], and for an agent [asked]; `section=check` with the owed rows slowed answers Check with the owed sections and You asked unread; `section=asked` answers You asked's row; the owed rows slowed are 503 busy, the fix "Retry in a moment." for a member and naming `--read-timeout` for an operator. After each partial read no reader connection is in use and, on PostgreSQL, the pool opened none. Red runs: guard `read_parts` off, 503 on both engines; the PostgreSQL part on its own context (pgx closes the connection), 500 on PostgreSQL; COMMIT after a partial read, 500 on PostgreSQL.
- `TestReadTimeoutFlag` (cli; keep): the default 5, the usage, 0, 61 and -1 refused with the message and exit 2, 2.5 refused as a flag that does not parse. Red run: without the range check, 0, 61 and -1 are not refused.

**Checks at 54d59321** (`go test` without `-v`: results per package, counts not captured). go build, go vet ./... and gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/core ok (86.7 s), internal/needs ok (80.1 s), internal/api ok, internal/config ok, internal/cli ok (83.4 s), internal/app ok (80.5 s). tools/namescan ok, after the README's first wording met its vocabulary rule. `scripts/check-api-drift.sh`: none. The web typecheck fails on the new section `asked` (`src/lib/needs.ts:33`, `:44`; `src/pages/Needs.tsx:54`, `:348`: records keyed by every section lack `asked`); part 3 starts there.

## Part 3: the web shows what came (R225)

**Cause.** The web read `unread` nowhere: a section a busy server left out came as an empty section, so Needs me said "Nothing to check." of rows it had not read, and with nothing owed the page said "Nothing waits on you."; the bar showed the partial count as whole. The schema's section enum gained `asked`, which broke the web's typecheck where records were keyed by every section.

**Fix.**
- `SectionName` is Needs me's sections, `asked` left out: You asked is Decide's fold, read and retried on its own as `section=asked`, never a section of the list, so the records keyed by section keep their seven keys and `asked` never enters the breakdown's verbs. `NeedsQuery.section` takes `asked`.
- Needs me: each section in `unread` is one line, "Check · Not read in time: the server is busy." with Retry; You asked, unread, is the same line where its fold goes, under Decide. Retry reads that section alone (`section=check`, `fyi` or `asked`, as many rows as the whole read shows; the rest come with Show more) and shows it in place; an error of the retry shows under the line. A read with a section unread is never "Nothing waits on you." A whole failure keeps its Retry. Guard `ui_needs_unread`.
- The bar: `useNeedsCounts` keeps `unread` beside the counts. A count that leaves out a counted section shows what was read marked partial, "14+", and its breakdown (the tooltip and the description) ends "Check not read: the server is busy"; You asked and FYI, never counted, leave it whole. `data-partial` on both counts. Guard `ui_count_partial`.
- The README's quick start says what the web shows.

**Tests.**
- `src/lib/needs.test.ts` (keep): "a count a busy server read in part" (3+, the name, the breakdown, 0+, whole when only You asked is unread) and `unreadOf`. Red run: before the helpers, 3 failed, 42 passed. Guard cases `ui_count_partial` and `ui_needs_unread` in ui-guardcases.txt, each failing with its guard off.
- `e2e/123-needs-busy.spec.ts` (keep), desktop and phone: lead's Needs me over the needs world, the real server's answer rewritten as a busy server's for every read but a section's: Decide and You asked shown, Check and FYI each its line with Retry, no "Nothing to check.", the bar `total - check` with "+" and its title naming Check; Retry sends `section=check`, Check shows its count and row, FYI keeps its line; then You asked unread: its line under Decide, the count whole, Retry shows the fold and lead's question to pat. Red run: the spec against the web at 22a8f2e6 (the part's five web files put back, built), desktop, fails at the first `data-unread` (Check showed as an empty section).

**Captures** (`hotfix-19-work/lane/shots/`, INDEX.md): the owner's (lead's) view of Needs me with Check and FYI unread, and after Retry of Check, Slate light and Graphite dark at 1280 and 390, whole page. Read: desktop slate-light 01 (Check and FYI lines, "14+"), desktop graphite-dark 02 (Check's row after Retry, FYI's line kept), phone graphite-dark 01 (the line wraps its Retry to the line's end).

**Checks** (web/). Typecheck clean. Vitest `--maxWorkers=2`: 101 files, 908 tests passed. Build: check-bundle clean. guard-check: 159 cases as expected. Playwright, desktop and phone, `--workers=2`: 123 with 47, 48 and 53, 13 passed and 4 skipped (the captures, which run with `BATON_SCREENS`); 123 with p35 (the bar) and the captures, 11 passed. tools/namescan ok.

## Part 4: the parts, measured (R225)

`TestNeedsPartTimes` (internal/needs, on demand with `BATON_NEEDS_TIMES=1`; keep) builds a world at the write limits: lead is owed 200 decisions (question 300 characters, context 4,096, six options with label 80, explanation 300 and trade-off 200, recommendation reason 200), 20 approvals and 20 questions, has asked pat 200 such decisions, and answers for impl-1, which answered 200 (Check 200). Counts: total 440, Decide 200, Approve 20, Answer 20, Check 200, You asked 200. Each part's start is recorded by the part hook (`PartStarts`); medians of 20 reads after 3 warm-ups, at a load of about 6, on e093a8f6's code (parts 1 to 3):

| Read | Engine | Whole read | Before the parts | Owed rows | You asked | Check and FYI |
|---|---|---|---|---|---|---|
| Needs me (whole) | SQLite | 69.0 ms | 0.3 | 30.9 | 27.9 | 9.5 |
| Counts alone | SQLite | 68.6 ms | 0.3 | 30.8 | 28.9 | 9.0 |
| Needs me (whole) | PostgreSQL | 102.0 ms | 0.3 | 46.8 | 42.3 | 12.3 |
| Counts alone | PostgreSQL | 101.3 ms | 0.3 | 46.6 | 42.4 | 11.9 |

**Every part is within a fiftieth of the 5-second limit** at four times the rows Needs me shows, so on this world nothing comes near the limit; the failure R225 answers came from an overloaded machine, which the parts' order and `unread` now absorb. What the times showed: You asked cost as much as the owed rows though it is never counted. `decision.AskedOf` reads every pending decision in the caller's workspaces whole (400 here, each with its 4 KB context) and keeps those the caller raised, then read per row the raiser's handle, the decision's open waits and its looks (`decisionRow`); the owed Decide rows take the same per-row reads.

**Checks.** gofmt and go vet clean; internal/needs on both engines through `scripts/with-postgres.sh`, `-timeout 30m`: ok (36.8 s; `TestNeedsPartTimes` skips without `BATON_NEEDS_TIMES`); with it, both engines ok (18.6 s), the times above.

### You asked's reads, batched (the coordinator's ruling on part 4)

**Cause.** `AskedOf` built each kept row with `decisionRow`: three statements per row (the raiser's handle, the open waits, the looks), 600 for the 200 rows above.

**Fix.** Every kept row is the caller's own (`askedOfAnother` requires `raised_by` to be the caller), so the handle is read once. Each workspace's kept rows' open waits are read in one statement, `wait.OpenOnTargets`, whose order (ticket number, then the wait's sequence) is `wait.OpenOn`'s, so each row's first ticket, five waits and cost are as before. The looks come from the decision row `pendingIn` already read (`rowColumns` holds `d.looks`). `decisionRow`'s fields from the decision alone and from its waits are two helpers both paths use; the owed rows' reads are unchanged. The `pendingIn` scan is unchanged.

**Test.** `TestAskedOfReadsBatched` (internal/decision, both engines; keep): six asked decisions blocking no, three and six tickets, and one another raised; You asked gives `decision.Owed`'s rows (per-row reads), JSON-equal, with at most one actor read, one wait read and no looks read. Red on 2887afb6: `You asked read map[FROM actor:6 FROM wait w:6 SELECT looks:6] over 6 rows in one workspace`.

**Times** (`TestNeedsPartTimes`, same world and command, medians of 20; before on 2887afb6 at a load of about 6.5, after at about 7):

| Read | Engine | Whole read | Owed rows | You asked | Check and FYI |
|---|---|---|---|---|---|
| Needs me (whole), before | SQLite | 66.5 ms | 29.7 | 27.1 | 9.4 |
| Needs me (whole), after | SQLite | 47.6 ms | 29.6 | 8.4 | 9.4 |
| Counts alone, before | SQLite | 65.9 ms | 29.3 | 27.3 | 8.9 |
| Counts alone, after | SQLite | 47.8 ms | 30.1 | 8.5 | 8.7 |
| Needs me (whole), before | PostgreSQL | 88.0 ms | 40.4 | 36.9 | 10.6 |
| Needs me (whole), after | PostgreSQL | 65.8 ms | 43.2 | 12.0 | 11.1 |
| Counts alone, before | PostgreSQL | 90.6 ms | 42.3 | 37.1 | 10.7 |
| Counts alone, after | PostgreSQL | 65.2 ms | 41.8 | 12.0 | 10.6 |

You asked falls to about a third on both engines; what remains is the `pendingIn` scan. The test now logs the wait read's plan over the 200 kept ids:

- SQLite: `SEARCH w USING INDEX wait_target_state (workspace_id=? AND kind=? AND target=? AND state=?)`, then `SEARCH t USING INDEX sqlite_autoindex_ticket_2 (workspace_id=? AND id=?)`, the workspace by its key, and a temporary B-tree for the order.
- PostgreSQL: `Index Scan using wait_decision_open on wait w` (`workspace_id` and `target = ANY(...)`) in a nested loop with `Index Scan using ticket_number on ticket t` and `workspace_pkey`, under an incremental sort on `t.number, w.created_seq`.

The actor read is by its primary key.

**Checks.** gofmt and go vet clean; internal/decision, internal/needs and internal/app on both engines, `-timeout 30m`: ok (224.5 s, 88.9 s, 91.9 s).

## Part 5: a workspace the session does not act in (R224, BAT-71)

**Cause.** Stage 2a (`internal/core/stages.go`, `preauthorize`) gave the not_found of an unknown workspace whenever the caller was not a member or its credential's workspaces did not reach the workspace. An agent session acts only in the workspaces it named when it started. So a member of a workspace its connection holds, in a session that did not name it, got "Workspace PB was not found." and "Check the key or id.", which says neither that the session is the reason nor how to add the workspace. lint.check's body `workspace` (`internal/workspace/lint.go`, `readableWorkspace`) answered the same.

**Fix.** `core.NotInSession` decides the case, on the refusal path only: a session token on a connection; a workspace the session does not act in, which the connection's `workspaces` hold and where the caller has a membership. It answers 403 `workspace_not_in_session`:
- the detail names the workspaces the session acts in ("impl-1's session acts in PA, not in PB."), and `session_workspaces` lists them;
- the fix is `baton session start --replace` with the session's `--role WS=ROLE` flags and one for the workspace: the agent's role there when it holds one, else the roles it may choose from, or ROLE;
- `who_can` is the agent on its connection token, which starts sessions.

Every other case returns the 404 it returned before. Stage 2a and lint.check's `readableWorkspace` call it. The code is in internal/problem (403, not retryable) and in the API reference's error table; the registry adds it to every operation that takes an agent session and names a workspace's stream in its path (`internal/api/errors.go`), and lint.check declares it. It is not a security event, as the 404 it replaces was not. Guard `workspace_not_in_session`.

**Where else a workspace is resolved against the caller, classified:**

| Site | What it checks | Answer |
|---|---|---|
| Stage 5's recheck (`recheckMember`) and a read's recheck (`internal/core/read.go`) | A session's workspaces are fixed when it starts, so a command that passed stage 2a cannot fail them here; only a membership removed while it waited | 404, unchanged |
| session.start's `acting_roles` (`internal/identity/session.go:89`, `:95`) | The caller is the connection token: a workspace outside the connection (:89), or one it is not a member of (:95) | 404, unchanged: neither is the case |
| session.list's and connection.list's `workspace` filters (`session.go:430`, `connection.go:1076`) | Membership, or the connections the caller sees; not the session's workspaces | 404, unchanged |
| person.list and agent.list (`agentplaces.go:27`) | An admin of the workspace, or an operator | 404, unchanged |
| read_marker.set (`internal/needs/marker.go:74`) | Web sessions only | 404, unchanged |
| needs.get's `workspace` | Narrows the rows; never refuses | unchanged |
| event.list's cursors (`internal/feed/list.go:158`, `:258`) | The session's workspaces; the live feed is slice 3's area, which this batch stays clear of | 404, unchanged: a follow-up in the triage |
| proposal.collect by key (`internal/proposal/collect.go:61`) | Its proposer, in a session acting in its workspace; the caller names a proposal, not a workspace | the proposal's 404, unchanged: a follow-up in the triage |

**Tests.** `TestWorkspaceNotInSession` (internal/identity, both engines): an agent on a connection holding PA and PB, a member of both, in a session acting in PA, reads ticket.list in PB and lint.check with `workspace` PB, and gets the 403 with the detail, the fix, `session_workspaces` and `who_can` above. Then the unknown workspace's 404, byte for byte with the key swapped, for PB from a connection that holds PA alone, from an agent that is not a member of PB, and from a web session that is not. Red with the guard off, on both engines: `ticket.list: 404 not_found ... "detail":"Workspace PB was not found." ... want 403 workspace_not_in_session`. Grade: keep. Its guard case is in internal/identity's guardcases.txt. Two tests changed with it: `TestAddWorkspaceExtendsConnection` expected the 404 for a session started before its connection gained AT, which is R224's case, and now expects the 403; `TestEveryCodeHasStatusFixAndRetryRule` counts 80 codes, not 79.

**Checks** (`go test` without `-v`: results per package). go build, go vet and gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/core ok (242.8 s), internal/identity ok (376.1 s), internal/problem ok, internal/workspace ok (268.0 s), internal/api ok, internal/app ok (156.4 s). tools/namescan ok. gen-api, then `scripts/check-api-drift.sh`: none.

## Part 6: session_ended names its way back (R224)

**Cause.** `checkSession` (`internal/auth/identify.go`) answered every ended session with "Session S has ended (REASON)." and the code's fix, "Start a new session.": it said neither what the reason means nor which roles to start in.

**Fix.** `internal/auth/ended.go`. The detail says how the session ended, from auth's own limits: "it reached its 24-hour limit" (a web session's: 30-day), "it was unseen for 30 minutes" (12 hours), "it was ended", "it was revoked", or by its connection, the token it started from, its account or its connection's permissions; `end_reason` stays. For a session token, the fix names `baton session start` with a `--role WS=ROLE` for each role the session acted in, read by workspace id on the refusal path only, sorted. Where a session start alone would be refused, the fix puts the step before it: enrol this host again (connection or token revoked), or ask an admin to enable the agent (account disabled). A web session's fix is "Sign in again." A person's CLI session, which acts in no role, keeps the code's fix. The fix keeps as many roles as fit the refusal budget (1.5 KB) and counts the rest, which `baton session show` lists. Guard `session_ended_way_back`.

**Tests.**
- `TestSessionEndedWayBack` (internal/identity, both engines): an agent's session acting in PA and PB, past its 24 hours, unseen for 31 minutes, and after session.end, each gets the detail and the fix "Start a session in the roles it acted in: baton session start --role PA=implementer --role PB=implementer."; a web session unseen for 13 hours gets "Sign in again.". Red with the guard off, both engines: `expired: detail "Session s_... has ended (expired)."` and `fix "Start a new session."`. Grade: keep.
- `TestEndedWayBackFits` (internal/auth): a session in 50 workspaces, each key and role at its longest, for every reason, within the budget, the first roles named and the rest counted. Red with the fitting removed (a mutant, restored): `expired: 3262 bytes; want at most 1536`. Grade: keep.

**Checks.** go build, go vet and gofmt clean. Both engines, `-timeout 30m`: internal/auth ok, internal/identity ok (777.8 s), internal/app ok (246.8 s), internal/httpapi ok (300.8 s).

## `baton enroll --scope`'s help, read from the server's list (the coordinator's item)

**Premise, checked.** The coordinator's item said `--scope`'s help, "read, write, decide, propose, provision", leaves out attach. enrolment.request does not accept attach: its body's `scopes` enum is `read,write,decide,propose,provision` (`internal/api/enrolment.go:41`), as is the approval's (`:252`), so a request naming attach is 400 validation_failed. The help listed what the server accepts, typed by hand. Attach reaches a connection through connection.update (the web's Team page) or a provisioning grant. Whether enrolment should take attach, with or without an approval tick, is the coordinator's call (in the hand-back).

**Fix.** `--scope`'s help and its "names no scope" message read the scopes from that enum (`enrolScopes`, `internal/cli/enroll.go`), so they follow the server when it changes. The help reads as before today.

**Test.** `TestEnrollScopeHelpNamesEveryScope` (internal/cli): `baton enroll --help`'s `--scope` line names every scope in enrolment.request's enum. Red with the enum given attach (a mutant, restored) and the help typed by hand: `--scope's help "... read, write, decide, propose, provision (default [read,write])" does not name attach`; green with the same mutant and the help read from the enum. Grade: keep.

## Part 7: `baton session show` names the connection's other workspaces (R224)

**Cause.** `session.get` answered a session's acting roles and permissions, not the workspaces its connection holds where it does not act, so an agent refused with `workspace_not_in_session` could not see from `baton session show` which workspaces it could add.

**Fix.** `api.SessionDetail.OtherWorkspaces` (`other_workspaces`, `internal/api/connection.go`): the connection's workspaces, by key, that the session's acting roles leave out. `sessionDetail` (`internal/identity/permissions.go`) fills it on the reads that carry the permissions (a person's read of any session it may read, an agent's of its own), and leaves it absent when there are none or the session has no connection. `baton session show` (`internal/cli/session.go`) prints "Its connection also holds PB, QA, where this session does not act; to act there too: baton session start --replace, with a --role WS=ROLE for each workspace." Guard `session_get_other_workspaces`. gen-api; the API reference's `session.get` row.

**Tests.**
- `TestWorkspaceNotInSession` (internal/identity, both engines) also reads the PA-only session of an agent whose connection holds PA and PB: `other_workspaces` is `[PB]`. Red with the guard off, both engines: `session.get other_workspaces []; want [PB]`. Grade: keep (merged into part 5's test, which builds the same world).
- `TestSessionShowAsksTheServer` (internal/cli) prints the line from a fake server's `other_workspaces`. Red with session.go's print reverted (restored): the line missing from the output. Grade: keep.

**Checks.** go build, go vet and gofmt clean. gen-api, then `scripts/check-api-drift.sh`: none. The focused tests above on both engines; the packages whole in the final checks.

## Part 8: the README (R224)

The README's agent walkthrough (*Enrolling an agent*, step 3) says that a session acts only in the workspaces it names with `--role`, what a call elsewhere in its connection answers (`403 workspace_not_in_session`, with the start that adds it) and what a workspace out of reach answers (`404 not_found`); how a session ends (24 hours, 30 minutes with no request, `baton session end`, a revocation of it, its connection or its token, its account disabled, its connection's permissions narrowed) and what a call then answers (`401 session_ended`, naming how and the start in its roles); and that `baton session show` names the connection's other workspaces. Present state only. tools/namescan ok.

## Part 9: an enrolment request may ask for attach (R235)

**Premise, checked.** enrolment.request's `scopes` enum and enrolment.approve's were `read,write,decide,propose,provision` (`internal/api/enrolment.go:41`, `:252`), connection.add's and connection.update's `read,write,decide,propose,provision,attach` (`internal/api/connection.go:25`, `:240`). The approval's confirmations are decide, propose and provision only (`internal/identity/enrolment.go:1592`), and its narrowing check takes any scope asked for (`:1545`). The web's approval card already lists `SCOPE_ORDER`, attach included, ticks every asked scope but the three powers (`web/src/lib/approvals.ts:63`, `:133`, `:142`) and sends the scopes left when one is unticked (`:343`).

**Fix.** Both enums add attach, so a request and its approval take the same list as connection.add; attach is no power and needs no confirmation. gen-api. `baton enroll --help`'s `--scope` follows by itself (the `--scope` item above): it now reads "read, write, decide, propose, provision, attach". The README says a host may ask for attach and the approver may untick it. The web needed no change.

**Tests.**
- `TestEnrolmentAsksForAttach` (internal/identity, both engines): a request for read, write and attach shows attach on its card, and approving it as asked, with only the new-agent and address ticks, gives a connection `["attach","read","write"]`; one narrowed to read and write gives `["read","write"]`; one asking also decide, approved with read, write and attach, keeps attach. Red with the request's enum as it was, both engines: `enrolment.request: 400 ... validation_failed`; red with only the approval's enum as it was: `enrolment.approve: 400 ... validation_failed` (line 44). Grade: keep.
- `TestEnrollScopeHelpNamesEveryScope` (internal/cli) passes with attach in the help. Grade: keep (from the `--scope` item).
- Vitest, `RequestCard.test.tsx`, "a request that asks for attach (R235)": attach is a tick after write, ticked, with its sentence and no consequence or warning tick, and the body confirms nothing for it; clicking it hands back a grant of read and write, narrowed, whose body sends `["read","write"]`. Red with attach taken out of `SCOPE_ORDER` (a mutant, restored): both cases fail. Grade: keep.
- Playwright, `42-approve-request.spec.ts`, "a request for attach ... (R235)", desktop and phone: attach is ticked with its sentence and no tick of its own; approved as asked, the request grants attach, read and write; unticked, the card says narrowed and the request grants read and write. Red against a server with the request's enum as it was: `enrolment.request: wanted 201, got 400`. Grade: keep.

**Captures** (lane/shots, INDEX.md): the owner's view of /approve with a request for read, write, attach and decide, as asked and with attach unticked; desktop Slate light, phone Graphite dark. Read.

## Part 10: event.list's cursors refuse as R224 says (R235)

**Cause.** `listQuery.start` (`internal/feed/list.go`) skipped every member workspace outside the caller's scope, then answered a cursor naming one with the 404 of an unknown workspace, so a watcher whose session left a workspace out was not told why.

**Fix.** A cursor naming a member workspace outside the caller's scope asks `core.NotInSession` (part 5) first, on that path only: where the connection holds the workspace and the session does not act in it, the answer is 403 `workspace_not_in_session`, with part 5's detail, fix and `session_workspaces`. Every other cursor outside the scope keeps its 404 word for word. event.list declares the code (`internal/api/register.go`); gen-api; the API reference's row for the code names `event.list`'s `after`. The long-poll's recheck keeps its 404: a session's workspaces do not change while it waits, so a workspace leaves its scope there only by losing the membership or the connection's hold, the 404's cases. Under part 5's guard, `workspace_not_in_session`.

**Tests.** `TestWorkspaceNotInSession` (internal/identity, both engines) adds event.list: the PA-only session's `after=PA:0,PB:0` gets the 403 with the same detail, fix, `session_workspaces` and `who_can` as ticket.list's; `after=PA:0,QZ:0` keeps the 404, and `after=PA:0` reads; outside the connection, not a member and a web session, `after=PB:0` answers `after=QZ:0`'s 404 word for word. Red with list.go as it was, both engines: `event.list: 404 not_found ... "Workspace PB was not found."`. Grade: keep (merged into part 5's test, whose world it needs).

## Final checks (at cfe4cb1d)

- go build, `go vet ./...` and gofmt clean. gen-api, then `scripts/check-api-drift.sh`: none. tools/namescan ok.
- `scripts/with-postgres.sh scripts/guard-check.sh` on the touched packages with guard cases (api, auth, cli, core, decision, feed, identity, needs, workspace): every test of each passes with every guard on, on both engines; 669 cases in 9 packages, every case as expected. Six cases print `ok*` (their test failed first on a 500 or a panic): `read_detach` and `text_validation` (core), `supersede_once` (decision, both engines), `request_single_use` (identity, both engines); none is a guard of this batch. config and problem have no guard cases.
- Both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-timeout 30m`, `go test` without `-v` (results per package): internal/api ok (19.4 s), auth ok, cli ok (159.9 s, the whole suite), config ok, core ok (391.3 s), decision ok (499.8 s), feed ok (260.4 s), identity ok (559.9 s), needs ok (152.4 s), problem ok, workspace ok (280.8 s), app ok (214.8 s), httpapi ok (267.1 s).
- web: typecheck clean; Vitest `--maxWorkers=2`, 101 files, 910 tests passed; build and check-bundle clean; guard-check, 159 cases as expected.
- Playwright, desktop and phone, `--workers=2`: 123, 42, 43, 56, p16 and p33, 27 passed and 8 skipped (the captures of 123 and 42, which run with `BATON_SCREENS`).

## Triage

- **Out of scope (the coordinator files a card):** a PostgreSQL read that runs past the read limit as a whole (the owed rows, or a read with no parts) is stopped by its context, and pgx closes its pooled connection. That predates this batch; the later parts here are stopped by the server's `statement_timeout`, which keeps the connection.
- **Follow-ups for the coordinator (R224), ruled in R235:** event.list's cursor for a workspace the session does not act in answered 404; part 10 gives it `workspace_not_in_session`. proposal.collect of a proposal in such a workspace keeps not_found: the caller names a proposal, not a workspace. event.list's `decision` filter, which names a decision, also keeps its not_found.

## Commits

| Commit | What |
|---|---|
| 8614b6be | The record: the premise note, and what a cancelled statement does to a read transaction on each engine |
| 54d59321 | Parts 1 and 2 (R225): needs.get reads its parts in order, `unread`; `--read-timeout` |
| 22a8f2e6 | The record: the checks of parts 1 and 2 |
| e093a8f6 | Part 3 (R225): Needs me shows what came, each unread section with Retry; the badge's partial count |
| 2887afb6 | Part 4 (R225): the parts timed at the write limits on both engines |
| dd156d7d | Part 4, the ruling: You asked's reads batched, with times before and after |
| d153dd4b | Part 5 (R224, BAT-71): 403 `workspace_not_in_session`; every other case keeps its 404 |
| e17ce259 | Part 6 (R224): session_ended says how and names the start in the session's roles |
| b223d315 | `baton enroll --scope`'s help read from enrolment.request's list |
| 5fdf5c30 | Part 7 (R224): `baton session show` names the connection's other workspaces |
| 5f5c34d5 | Part 8 (R224): the README's agent walkthrough |
| 1ec442cb | Part 9 (R235): an enrolment request and its approval take attach; the approval page's tick |
| cfe4cb1d | Part 10 (R235): event.list's cursors answer `workspace_not_in_session` |
| (this commit) | The record: part 10 placed before the final checks, the triage, and this table |

## Review round 1

The adversarial review, on 2026-11-04. Its probes, logs, mutants and walk are in the coordinator's `hotfix-19-work/review/`.

**The merge.** phase-2-build at ba62bfca merged into hotfix-batch-11 at a2052c31: the rulings file alone (R231 to R236), no conflict, the API files untouched, so no gen-api. `scripts/check-api-drift.sh`: none. `TestImportGraph` (internal/app) ok. gofmt and `go vet ./...` clean.

**The checks.** The whole Go suite on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-timeout 30m`, `-p 4`, in four groups:

| Group | Packages | At | Result |
|---|---|---|---|
| A | entry, wait, ticket, decision | 8a96b1ea (first at a2052c31: 4 ok, 358 s) | 4 ok, 328 s |
| B | app, api, proposal, item, needs, template, identity | 8a96b1ea (first at a2052c31, with the review's edits arriving: 7 ok, 403 s) | 7 ok, 464 s |
| C | cmd/baton, attach, auth, cli, digest, httpapi, store, workflow, workspace | 8a96b1ea's tree | 8 ok, 1 with no test files, 238 s |
| D | the 29 others: apitest, blobstore, canon, check, client, clock, config, core, decode, deps, edgetest, feed, guard, link, lint, mdref, outbound, problem, redact, registry, secevent, seed, seen, store/migrations, testenv, textstore, thumb, watermark, tools/... and web | 8a96b1ea | 26 ok, 11 with no test files, 376 s |

57 packages: 45 ok and 12 with no test files, none failing. The web, at the merged head (the review changed no web file): typecheck clean; Vitest `--maxWorkers=2`, 101 files, 910 tests passed; build and check-bundle clean; guard-check, 159 cases as expected. Playwright 123, 42, 43, 56, p16, p33, 47, 48, 53 and p35, desktop and phone, `--workers=2`, against a baton the global setup built with the UI at 8a96b1ea: 51 tests, 43 passed and 8 skipped (the captures of 123 and 42, which run with `BATON_SCREENS`).

The lane's final checks reconcile: 13 packages ok on both engines; guard-check 669 cases, every one as expected, the six `ok*` named and none of this batch; Vitest 910; Playwright 27 passed and 8 skipped of 35 on six specs. Declared is ran plus disabled in each.

**Applied** (commits, not pushed):
- 4fabe9f9: `TestWaitEndsOnWorkspaceNotInSession` (internal/cli; keep): event.list's 403 `workspace_not_in_session` ends `baton wait` after one call with exit 2, its detail and fix printed; a `wait_fatal` guard case. Red with `wait_fatal` off: exit 8 after 12 calls.
- 8a96b1ea: `ReadCmd.Part` reads no later part once a part ran out. A part the PostgreSQL server stopped (57014) before our clock reached the part's end left time for the next part, which then ran on the aborted transaction: `25P02`, and needs.get answered 500. `TestNeedsUnderLoad` (keep) adds the case on PostgreSQL: You asked stopped at 50 ms by a `statement_timeout` the part sets itself; unread is `[asked check fyi]`. Red before the fix: `needs.get: 500 ... internal`. internal/needs and internal/core ok on both engines after it.

**Mutants**, each restored and proved with `cmp` and a clean `git diff`:

| Mutant | Result |
|---|---|
| The `read_parts` reserve removed (`end.Add(0 * -limit / 5)`) | Killed by `TestNeedsUnderLoad` on both engines: needs.get answers 500 in check, asked and section |
| The `statement_timeout` reset after a part that read in time removed | Survives: `TestNeedsUnderLoad` ok. No test reads the setting after such a part; needs.get runs no statement after its parts but COMMIT, which ends within any timeout left, and each later part sets its own |
| The 403's condition that the connection holds the workspace removed | Killed by `TestWorkspaceNotInSession` on both engines: PB from a connection holding PA alone answers 403, want the 404 |
| session_ended's fix naming no roles | Killed by `TestSessionEndedWayBack` on both engines (`baton session start.`, want `--role PA=implementer --role PB=implementer`) and `TestEndedWayBackFits` |

**The walk**, as impl-1 with the CLI against a test server on a loopback port (`walk/walk.log`, `walk2.log`): a session in PA reading PB, which the connection holds, gets the 403 naming PA and the start that adds PB; the fix's command, run as printed, works and PB reads; QC (a member, outside the connection) and ZZ (unknown) answer the same 404 with the key swapped. `baton session show` names PB. A session unseen for 31 minutes gets 401 "it was unseen for 30 minutes (unseen)" and the start in its two roles, which, run as printed, works; one revoked from the web says "it was revoked". An enrolment request for read, write and attach shows attach; approved narrowed it grants read and write, approved as asked attach, read and write. `baton wait --ticket PB-1` and `baton wait` with a saved cursor naming PB each exit 2 with the 403.

**Findings for the fold:**
- *Should:* `workspace_not_in_session` is not fitted to the refusal budget (1,536 bytes). Built by `NotInSession`'s own format strings at the limits (40-character handle, 10-character keys, 40-character roles, 20 role labels in the workspace), it is 1,409 bytes for a session in one workspace, 1,745 in five and 5,441 in 49. Fit it as `endedWayBack` does: cut the role labels' note first, then the `--role` flags, counting the rest, with a test at the limits.
- *Should:* after an agent narrows its session on purpose (PA and PB, then PA alone), `baton wait`'s saved cursor still names PB, so every wait exits 2 with the 403, whose fix says to add PB again; nothing says how to wait without it but removing `wait-cursors.json` by hand. `baton wait` could leave out of its cursor the workspaces outside the 403's `session_workspaces` (or the session's roles) and go on, saying so.
- *Should:* a test that kills the reset mutant: a read with a part that reads in time, then `current_setting('statement_timeout')` or a statement longer than the part's end, on PostgreSQL.
- *Nit:* an unread section's line wears the empty section's dashed frame and muted words ("Ratify Nothing to ratify." beside "Check Not read in time: the server is busy."), so at a glance it reads as empty.
- *Nit:* the tab's title carries the partial count without its "+".
- *Nit:* `TestReadTimeoutFlag` refuses 0, 61 and -1 but never accepts 1 and 60.

## Review round 1 fold

The fold, on 2026-11-04, of the coordinator's rulings on the findings above; the reviewer's applied items, 4fabe9f9 and 8a96b1ea, are accepted as they are. Its scratch, mutants, logs, walk and captures are in the coordinator's `hotfix-19-work/fold/`.

**S1, 79ca5df3: `workspace_not_in_session` fits the refusal budget (1,536 bytes), as session_ended's way back does.** `NotInSession` builds its refusal through `notInSession`, which cuts in the ruled order: the ROLE note first, then the session's other `--role` flags from the last, counted ("and a --role for each of this session's 49 other workspaces (baton session show lists them)"). The workspace to add and its own `--role` are never cut. Those two cuts do not reach the budget at 49 workspaces: with the note and every other flag gone it is still 1,823 bytes, the detail's 49 names and `session_workspaces` holding most of it. So a third cut follows, the detail's names from the last, counted ("K000000000, … K000000025 and 23 other workspaces, not in ZZZZZZZZZZ."). `session_workspaces` always lists every workspace, since `baton wait` reads it (S2). At the limits (a 40-character handle, 10-character keys, 40-character roles, 20 role labels of 40):

| Workspaces | Bytes | Kept |
|---|---|---|
| 1 | 1,409 | everything, the note too |
| 5 | 891 | every flag and name; the note cut |
| 49 | 1,536 | the new workspace's flag and 26 names; 49 flags and 23 names counted |

`TestNotInSessionFits` (internal/core; keep) checks this at 1, 5 and 49 workspaces, and the one-workspace refusal word for word. Red with the fit removed (mutant `fold/mutants/S1.mut`, restored and proved with `cmp`): `5 workspaces: 1745 bytes; want at most 1536`, `49 workspaces: 5441 bytes`.

**S2, 969c0769: `baton wait` drops a saved cursor's workspaces that the session does not act in.** When event.list answers 403 `workspace_not_in_session` to a saved cursor, the wait drops from the cursor every workspace outside the refusal's `session_workspaces`, and saves the cursor. It says so in one line on standard error: "baton wait: this session does not act in PB, so the wait goes on without it; to wait on PB again, start a session that also acts there (baton session start --replace, with a --role for each workspace), then run baton wait". Then it goes on waiting on the rest. It drops once per run: a second 403 ends the wait with exit 2, as does `--ticket` or `--decision` on such a workspace. Guard `wait_not_in_session`. `TestWaitLeavesOutWorkspacesNotInSession` (internal/cli; keep): a cursor `PA:40,PB:7`, the 403, then a page; exit 0 after two calls, the second with `after=PA:40`, the one line, the saved cursor `PA:41`. Red before the change, and again with the guard off: `exit 2 after 1 calls`. The README's `baton wait` paragraph says so. **Walk 1e again** (`fold/walk/walk.log`, the review's walk through 1f against a test server, plus 1g). After the agent narrows its session to PA, `baton wait --all` prints the one line naming PB and waits out its 2 s (exit 8, not 2), and the saved cursor is `PA:21`. 1f, `baton wait --ticket PB-1`, still exits 2 with the 403. 1g, a ticket created in PA, then `baton wait --all`: the event prints, exit 0, cursor `PA:22`.

**S3, be0a241e: `TestPartLeavesTheTimeoutAsBefore`** (internal/core, PostgreSQL; keep). It reads `current_setting('statement_timeout')` in a read before a part, inside it and after it: the part's own, then as before. Red with the review's reset mutant (`review/mutants/M2.mut`, restored, `cmp` and `git diff` clean): `statement_timeout "0" before the part, "3998ms" in it, "3998ms" after it`.

**N1, 987e5a91: an unread section reads as a warning.** `UnreadSection` (web/src/pages/needs/Unread.tsx) puts the kit's warning `Alert` in the empty line's place: a solid frame, the warning icon, the words at the page's own weight and colour, the section's name bold, and Retry as a button, not a link. Guard `ui_needs_unread_warning`. Vitest `Unread.test.tsx` (keep): the notice's tone, its icon, its words, Retry's variant and its click. Red with the guard off: `expected undefined to be 'warning'`. Playwright 123 checks the notice's tone and that Retry is not a link. **Captures** (`fold/shots/`, with INDEX.md), from the owner's view as lead: desktop Slate light and phone Graphite dark, read. The empty Ratify keeps its dashed, muted line; the unread Check and FYI each show an amber-framed notice with the warning icon and a framed Retry.

**N2, 16e553e9: the tab's title marks a partial count "+"**, as the bar does: "(3+) Needs me · Baton", and "(0+)" at 0. Vitest (keep), red before the change: `Expected: "(3+) Needs me · Baton"`, `Received: "(3) Needs me · Baton"`. Playwright 123 checks the title.

**N3, 61c95d18: `TestReadTimeoutFlag` takes 1 and 60.** With `--listen nowhere`, the refusal is `--listen`'s, the check after `--read-timeout`'s. Red with each bound's off-by-one mutant (restored, `cmp`): `--read-timeout 1: exit 2, "... must be 1 to 60 seconds ..."`, and the same for 60.

**Checks at the fold's head (987e5a91)**, each gated with `waitload.sh 16`:

| Check | Result |
|---|---|
| go build, `go vet ./...`, gofmt | clean |
| gen-api, `scripts/check-api-drift.sh` | no change; none |
| tools/namescan | ok |
| core, needs, cli, identity, api, app on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 30m`, `-p 3`) | 6 ok: core 454.4 s, needs 137.5 s, cli 148.6 s, identity 517.3 s, api 23.8 s, app 224.9 s |
| web typecheck | clean |
| Vitest `--maxWorkers=2` | 102 files, 912 tests passed (910 and this fold's two) |
| build and check-bundle | clean |
| guard-check | 160 cases as expected (159 and `ui_needs_unread_warning`) |
| Playwright 123, p35 and 47, desktop and phone, `--workers=2`, the binary the global setup built with the UI just built | 17: 13 passed, 4 skipped (123's captures, which run with `BATON_SCREENS`) |
| 123's captures, `BATON_SCREENS=fold/shots` | 4 passed |

**Commits** (not pushed): 79ca5df3 (S1), 969c0769 (S2), be0a241e (S3), 61c95d18 (N3), 16e553e9 (N2), 987e5a91 (N1), and this record.
