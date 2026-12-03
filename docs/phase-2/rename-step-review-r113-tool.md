# Rename step plan, amended for R113: the one-off tool and the owner's cutover

**Summary.** The tool's core is sound. It verifies before it writes, runs in one transaction under the instance lock, reads no clock, lifts and restores the two insert-only triggers, and keeps redacted payloads. The schema claims hold against the migrations: 2 tables, 17 columns, 11 indexes and 14 PostgreSQL constraint names, with no CHECK constraint, word-bearing default or trigger body that names either word. Each binary does fail at start on the other's data, before any write. The floor keeps its semantics.

The weak points are around the tool, in the live cutover:
- each stop window is a series of steps one agent runs by hand. Usage limits have stopped this project's agents mid-work three times, and Baton once stayed down for nearly three hours while an agent waited. `launchctl disable` persists, so an interrupted window leaves Baton down, even across a reboot;
- "restore DIR from BACKUP" can replay a converted WAL onto the restored database. Once C9 has run, nothing stops the service first, and a KeepAlive restart into a missing or half-copied DIR starts a fresh, empty Baton;
- after C9, no point of no return is defined, so a late rollback silently drops writes and voids tokens;
- C7's safety comparisons are read after the conversion commits, and cover event heads only;
- the schema comparison and the residue scan never run at the cutover itself, and R10 gives them no runnable form;
- verify-first checks less than `check.Verifier` does, and the tool recomputes proposal hashes it never verified;
- nothing compares converted data with what the new code writes, except for renamed event types. The plan already treats one path parameter two ways (P9 against R3);
- C10's rollback for one directory restores a file that no binary can then use.

There are 2 blockers, 11 should findings and 8 nits.

- **Lens.** The one-off tool (plan 3.2, 3.4, 3.6 to 3.9, section 4's oracle) and the owner's cutover (5.1, 5.2), with R113's questions: verify first, atomicity, determinism on both engines, insert-only triggers, redacted events, every stored row, the equivalence proof, the oracle's independence, configuration directories and their rollback, the launchctl steps, the floor (section 11), and the release guard (3.7).
- **Method.** Read R97, R98, R109 and R111 to R114, and the plan at b51cbce on `rename-step` (unchanged at ca70b30), with the code at fd7416b plus contract 1. Read the migrations, `internal/store`, `internal/check`, `internal/core`, `internal/cli/configdir.go`, `internal/app`, `internal/identity`, `internal/proposal`, `internal/auth` and goose v3.28.0's SQL parser and SQLite dialect. Walked the four fixtures with `jq` for every key and value naming either word, in events and in every other table. **Nothing was built or run.** Every statement about behaviour is **inferred from code or documentation, not run**. That includes SQLite's WAL replay, launchd, PostgreSQL's `pg_dump` output, and macOS's handling of a binary overwritten in place.
- **Overlap.** The completeness review ([`rename-step-review-r113-completeness.md`](rename-step-review-r113-completeness.md)) covers the residue allowlist (RC2-04), `kind` in stored response bodies (RC2-08) and who deletes `.bak` files (RC2-09). This review cites them and adds only the tool's and the cutover's side. The earlier integrity review's RS-I04 (a copy taken while the server shuts down) is fixed by C3's lock check; RT2-01 builds on it.
- **Ids.** RT2-01 to RT2-21. Plan references are to `docs/phase-2/rename-step-plan.md` at b51cbce, by section, step or line.

| Id | Severity | Finding |
|---|---|---|
| RT2-01 | blocker | Each stop window depends on one agent running every step; an interrupted window leaves Baton down and disabled |
| RT2-02 | blocker | "Restore DIR from BACKUP" can replay a converted WAL onto the restored database, and after C9 a KeepAlive restart can start a fresh Baton in the middle of it |
| RT2-03 | should | No point of no return after C9: a late rollback drops writes, voids new tokens, and leaves converted directories |
| RT2-04 | should | C7's comparisons come after the commit and cover event heads only; R9 and "DIR unchanged" have no command |
| RT2-05 | should | The schema comparison and the residue scan never run at the cutover, and R10 gives them no runnable form |
| RT2-06 | should | Verify-first checks less than `check.Verifier`: redaction markers, redaction naming, events outside any stream |
| RT2-07 | should | The tool recomputes every proposal's `body_hash` without first verifying the old one |
| RT2-08 | should | The equivalence test's data half compares the tool with itself; shapes are checked only for renamed types; P9 and R3 disagree on `handle` |
| RT2-09 | should | `configdir` takes no lock, its write order can leave no `credentials.json`, and the CLI's error says "enrol again" |
| RT2-10 | should | C10's rollback for one directory puts back a file no binary can use against the converted server |
| RT2-11 | should | Old-format data outlives the tool, and between the merge and the cutover the README's upgrade breaks the owner's server |
| RT2-12 | should | The regenerated oracle, far larger than the old scope, gets no independent check like R112's |
| RT2-13 | should | C6 and its rollback replace a binary in place |
| RT2-14 | nit | The schema comparison's details: SQLite's index order, `sqlite_sequence`, goose's rows, `pg_dump`'s restrict lines |
| RT2-15 | nit | The frozen migrations cannot include the two Go migrations |
| RT2-16 | nit | The report is written after the commit; TOOL's own commit and location are unstated |
| RT2-17 | nit | The converted fixtures' `meta` names a script and commit that no longer produce them |
| RT2-18 | nit | The floor holds; pin the credential-kind maps that ruling 21 edits |
| RT2-19 | nit | R2 lengthens the rehearsal's stop for nothing |
| RT2-20 | nit | The release guard is two skips no guard case notices, and is re-armed before the owner's rehearsal |
| RT2-21 | nit | Free-text `reason` paths to add to RC2-04's table |

**What was checked and holds.**

| Claim | Evidence |
|---|---|
| 2 tables, 17 columns, 11 indexes, 14 PostgreSQL constraint names (2.11) | Counted in `00001`, `00002`, `00003`, `05000`, `06000`, `07000` to `07003` |
| No CHECK constraint, view, ANALYZE, `SERIAL` or `AUTOINCREMENT` in Baton's own schema | `07000_enrolment_request.sql:6` ("no CHECK constrains a credential's kind"); `06001_wait.sql:4`; none in any migration; no `ANALYZE` or `optimize` in `internal/`. goose's own version table is the one exception (RT2-14) |
| The partial index whose predicate names a value is only `credential_live_per_machine` (R7) | `00001_instance.sql:94` to `:95`; the other predicates read `revoked_at`, `state`, `type` and `finding_no` |
| No trigger reads a renamed column | `00004_event_append_only.go:29` to `:43`, `06003_answer_insert_only.go:29` to `:43` |
| No CREATE statement holds a comment, so SQLite's stored SQL carries none of the old comments | goose v3.28.0 drops comment lines before a statement (`internal/sqlparser/parser.go:196` to `:204`); in all 16 SQL files, no comment line sits inside a statement |
| No data migration reads a name the tool renames, so converting an old fixture then upgrading it equals upgrading then converting | The only data statements are `00001_instance.sql:20`, `05001_ticket_2a.sql:13`, `05002_summary_backfill.sql:8` and `:14`; none names a renamed table, column, type, key or value |
| Each binary fails at start on the other's data, before any write | `app/app.go:48` (secevent and auth have no `Start`; identity's is the first), `:150`; `identity/module.go:69`; `identity/account.go:635` to `:652`; `store/migrate.go:47` (the epoch update is a no-op once set); `core/engine.go:48` reads no renamed column; `cli/serve.go:32` to `:38` writes nothing before `app.New` |
| The tool's lock check excludes a server | `store/store.go:129` to `:135`, `store/instancelock.go:39` to `:40` (SQLite) and `:41` to `:70` (PostgreSQL). The lock is non-blocking (`instancelock_flock.go:22`) |
| No stored copy of an event hash exists outside `event`, `instance` and `workspace` | only `core/write.go:465` writes heads; no API type carries `hash`, `prev_hash` or `head_hash`; `redaction.applied` names payload hashes, which the tool keeps |
| Payloads and actor records are canonical when written, so re-encoding an unchanged one gives the same bytes | `core/events.go:89`, `:97`; `canon` keeps integral `json.Number` (`canon/canon.go:197` to `:199`) |
| Every key and value naming either word in the four fixtures maps to E1 to E13, P1 to P20, R1 to R7 or 2.11, or is user text | `jq` walk of every event payload and every other table's text and JSON columns; RC2-04 holds the user-text gaps |
| Expired idempotency records are never swept | `core/idempotency.go:166` deletes only on reuse of the same key, so R3 meets records from every slice |

## 1. The live cutover

### RT2-01 · blocker · Each stop window depends on one agent running every step; an interrupted window leaves Baton down and disabled

**Evidence.**
- 5.1 (lines 773, 781 to 784, 801 to 810) has the coordinator run each step: R1 `disable` and `bootout`, R2 `check`, R3 a copy, R4 `enable` and `bootstrap`; at the cutover C2 to C9, eight steps with comparisons read by eye.
- R111c (rulings line 503) says `launchctl disable` "writes persistent state". So if the steps stop between R1 and R4, or C2 and C9, Baton stays stopped and disabled through logins and reboots.
- R111c's "R1 never starts unless R4 can follow at once", and R113c's "never leaving the server stopped" (rulings line 603), are promises about scheduling. No mechanism backs them.
- The record shows the risk is real:
  - weekly usage limits stopped this project's agents mid-work on 2026-10-11, early on 2026-10-13, and from the evening of 2026-10-13 to 2026-10-15 (owner-sync lines 124, 118 and 109);
  - Baton was down from 16:25 to 19:12 on 2026-10-13 because the coordinator left it stopped while waiting (owner-sync line 114).
- C3's `check` takes the instance lock without waiting (`store/instancelock_flock.go:22`, `LOCK_NB`). If `bootout` returns before the server has exited, C3 fails at once, and the plan does not say to retry.
- Nothing says what happens if `bootstrap` fails at R4 or C9.

**Why it matters.** The owner's rule is that the server is never left stopped. Here that rule rests on an agent session staying alive for every step of both windows. The cutover window also holds the riskiest state: NEW installed, DIR converted or half-restored.

**Fix.** Run each stop window as one script, started detached so that it outlives the session that starts it. The coordinator starts it and reads its log. The script:
- after `bootout`, retries `check` until the instance lock is free, within a bound;
- runs the window's steps, and makes every comparison itself (heads and digests, RT2-04), with no step waiting on a reader;
- on any failure, on a deadline (say 5 minutes), or on a trap (EXIT, INT, TERM, HUP), restores as RT2-02 says (cutover) and then runs `enable` and `bootstrap`;
- after `bootstrap`, polls `launchctl print gui/<uid>/LABEL` and `/readyz`. On failure it tries `launchctl kickstart -k`, and logs if that fails too.

The tool's demo drives the script against a stub `launchctl`, since writing a real launch agent was refused as persistence (R111c). Any question for the owner then waits with the server serving, as 5.1 intends.

### RT2-02 · blocker · "Restore DIR from BACKUP" can replay a converted WAL onto the restored database, and after C9 a KeepAlive restart can start a fresh Baton in the middle of it

**Evidence.**
- 5.1, *If the cutover fails* (line 812): "From C6 on: put OLD back at its path, restore DIR from BACKUP whatever C7 did, and only then enable and bootstrap." It covers C9 and C10 too, but says nothing about `disable` and `bootout` once C9 has enabled the agent.
- **The WAL.** SQLite runs in WAL mode on every connection (`store/store.go:149`, `journal_mode(WAL)`). C7's tool, C8's `audit verify` and C9's server each open DIR. A server stopped hard, or still running, leaves `baton.db-wal` and `-shm` beside the database (`config/config.go:203`), with frames from the converted database. If BACKUP holds no `-wal`, copying BACKUP's files over DIR leaves DIR's converted `-wal` in place. SQLite checks a WAL's frames against the WAL's own header, not against the database file, so at the next open it replays them onto the restored file: a database of mixed pages, or a corrupt one.
- **KeepAlive.** From C9 on, the launch agent is enabled with KeepAlive, which restarts the server within about 10 s (rulings line 443). A restart during the restore does not simply fail:
  - `app.New` makes the data directory if it is missing, then opens the store (`app/app.go:95` to `:98`);
  - `store.Open` takes the lock and migrates (`store/store.go:129` to `:139`), and on an empty or missing `baton.db` goose applies all 18 migrations, then the epoch is set (`store/migrate.go:44` to `:47`);
  - identity's start finds no operator and makes a setup link (`identity/account.go:641` to `:652`), written to `DIR/setup-link` (`:695`, `config/config.go:208`).

  So a restart into a moved-aside or half-copied DIR serves a fresh, empty Baton at the owner's URL, and every agent's token gets 401. Its pages and WAL then land in the directory being restored.

**Why it matters.** The restore runs exactly when something has already gone wrong, on the owner's only live database. As written, the safety net can itself damage the data, or replace it with an empty instance.

**Fix.** Define the restore as these steps, in order:
1. If C9 has run: `launchctl disable`, then `bootout`, then wait until the instance lock is free.
2. Move DIR aside whole, renamed and dated, and keep it for triage. Never delete it.
3. Copy BACKUP whole to DIR's path, so that DIR holds exactly BACKUP's set of files, with no `-wal` or `-shm` of its own.
4. Run TOOL `check --data DIR`, and compare its old heads and digests with C3's (RT2-04).
5. Put OLD back by rename (RT2-13), and run `<path> version`.
6. `enable`, then `bootstrap`.

C4 says it copies `-wal` and `-shm` with the database when they exist.

### RT2-03 · should · No point of no return after C9: a late rollback drops writes, voids new tokens, and leaves converted directories

**Evidence.**
- The failure text covers everything "from C6 on", with no end (line 812).
- After C9, NEW writes to DIR: the owner's web actions, agents' new sessions, and enrolments that issue `bt_c_` tokens (ruling 21). At C10 the directories are converted, keeping `<name>.bak` (5.2, line 818).
- Restoring BACKUP loses every write since C4. Each token issued since C9 is then unknown to the restored database, so its agent gets 401 and must enrol again.
- OLD cannot read a converted directory: it refuses with "holds no server or machine token: enrol again" (`cli/configdir.go:249`). The plan restores no directory.

**Why it matters.** A rollback an hour after the cutover looks like the same safe step as one in minute two. It is not, and the plan does not say so.

**Fix.** Set the point of no return at C9's first good `/readyz`.
- **Before it:** restore as RT2-02 says.
- **After it:** fix forward, unless the owner decides otherwise. If the owner chooses a rollback, the procedure also:
  - lists what is lost: each stream's events after its C3 head, by sequence number, and the enrolments since C9;
  - has every agent end its session;
  - restores every converted directory from its `.bak`.

Say this in 5.1 and in the notice (5.3).

### RT2-04 · should · C7's comparisons come after the commit and cover event heads only; R9 and "DIR unchanged" have no command

**Evidence.**
- C7 (line 807) says: "Its old heads equal C3's, so DIR is unchanged since the backup … its new heads equal CHECK's". These numbers come from the report (3.2 step 7, line 620), which exists only once `convert` has committed DIR.
- Heads cover events only. Rows are not chained (2.4, line 312). Some rows the tool rewrites never reach an event: idempotency records (`core/execute.go:261`) and security events (`00001_instance.sql:132` to `:144`). So do rows it leaves alone. Equal heads therefore do not show that DIR's rows equal BACKUP's, or that DIR's conversion equals CHECK's.
- R9 (line 789) asks to "compare B with A, table by table and byte for byte", but 3.9's commands are `check`, `convert`, `fixture` and `configdir` (lines 686 to 691). None of them compares.

**Why it matters.** The comparisons that prove "the live run is the rehearsed run" are made after the live run is irreversible except by restore. And they leave the rows out.

**Fix.**
- `check` and the report give, for every table, its row count and the SHA-256 of its rows in canonical form, in primary-key order, before and after the conversion.
- `convert --expect-before FILE --expect-after FILE` refuses and rolls back before COMMIT unless:
  - the before-digests equal C3's `check` output;
  - the after-digests equal CHECK's report.
- A read-only `digest` command serves R9 and RT2-02's step 4.

Then C7 cannot commit a DIR that differs from BACKUP, or a conversion that differs from the one rehearsed at C5.

### RT2-05 · should · The schema comparison and the residue scan never run at the cutover, and R10 gives them no runnable form

**Evidence.**
- R10 (line 790) runs "3.8's schema comparison of A with FRESH" and `BATON_RESIDUE_DATA=A go test ./tools/namescan -run TestResidue`.
- 3.8 (lines 669 to 678) is `TestConvertedEqualsFresh`, a test on the fixture, with no input for another database.
- `go test` may cache a passing result. R10 has no `-count=1`.
- The cutover runs only `check`, `convert` and `audit verify` (C3 to C8; C5 says "As R7 and R8"). The rehearsal and the cutover are hours or days apart, across the notice (5.3). A shape first written in between is never scanned: a first `principal_disabled`, a role label, a new reason text (RC2-04).
- The tool's equivalence and residue checks are this step's acceptance test (R113b). On the owner's data, they would run only on a copy taken before those writes.

**Why it matters.** The live database could keep an old word, or differ in schema from a fresh install, with no check ever reading it. Once R114c deletes the tool, nothing will convert what was missed.

**Fix.**
- Give both checks a runnable form: a `schema-diff A B` command in the tool, sharing 3.8's normalisation with the test, and the residue scan as a test binary built in advance with `go test -c`, run with `-test.count=1`.
- Run both on CHECK at C5, and read-only on DIR at C8. Build both binaries before C2, so the stop stays short.
- A hit at C5 restores and stops for the owner (RT2-01's script does this).
- Add `-count=1` to R10.

## 2. The tool and its proofs

### RT2-06 · should · Verify-first checks less than `check.Verifier`: redaction markers, redaction naming, events outside any stream

**Evidence.**
- 3.2 step 1 (lines 598 to 607) lists seven checks.
- `check.Verifier.Verify` also checks two things:
  - a redacted event's payload must be exactly the marker (`check/verify.go:114`, `:173` to `:185`);
  - each redacted event must be named, with its payload hash, by a later `redaction.applied` (`:117` to `:134`, `:191` to `:215`).
- For a redacted event the payload hash is not checked (`:104`), so these two are the only checks on its payload.
- `check.Streams` reads streams from the `workspace` table (`:40` to `:55`), and `event.workspace_id` has no foreign key (`00003_events.sql:10` to `:32`). Events whose `workspace_id` names no workspace row are never verified. Yet step 3 rewrites "every event".
- `TestToolRefusesTamperedChain`'s cases (line 902) include none of the three.

**Why it matters.** Section 7 says the tool's verify covers "one case per break `check.Verifier` detects". These three breaks are missed. The tool would rewrite and rehash around them, and they would show only at R8, after the commit. That is the laundering PS-06 forbids. No redacted event exists yet, but the `redacted` column sits outside the chain hash, so setting it is exactly the edit this check must catch.

**Fix.** Step 1 does everything `check.Verifier` does, under the old field names, and also refuses an event whose `workspace_id` names no stream. Add one test case for each of the three. State the test's requirement as parity with `check/verify.go`.

### RT2-07 · should · The tool recomputes every proposal's `body_hash` without first verifying the old one

**Evidence.**
- P11 and R1 recompute `body_hash` in `proposal.created` and in the `proposal` row (lines 256 and 316).
- An approval is refused when the hash it computes differs from the row's (`proposal/hook.go:125`). That check is what stops an edited body from being applied.
- Step 1 verifies chains only. A row whose `body` was edited after its hash was taken, which `hook.go:125` refuses today, would get a fresh hash of the edited body. The edit would then show only as a row-against-event difference in `proposal.Replay` (`proposal/check.go:236`, `:294` to `:298`), at R8, after the commit.
- OLD's `audit verify` never ran that replay on the owner's data (5.1, line 795).

**Why it matters.** The one hash the approval rule relies on is recomputed blind. The failure moves from "refused, nothing changed" to triage after a committed conversion.

**Fix.** The rule: verify every hash the tool recomputes, before recomputing it. In step 1, for every proposal:
- check the row's `body_hash`, and its `proposal.created` event's `$.body_hash`, against the old formula over their old params and body;
- check that the row's operation, params and body equal the event's.

Refuse on any difference, writing nothing. Add a case to `TestToolRefusesTamperedChain`.

### RT2-08 · should · The equivalence test's data half compares the tool with itself; shapes are checked only for renamed types; P9 and R3 disagree on `handle`

**Evidence.**
- 3.8 step 5 (line 676) compares the converted database with a fresh database loaded with the tool's `fixture` output. Both sides are the tool.
- The oracle is written from the same section 2 as the tool (section 4, line 742), so a gap in section 2 is in both.
- `TestRenamedShapesMatchNewWrites` covers "each renamed type" (lines 306 and 953).
- The tool also changes the payloads of types that keep their names (P1 to P3, P5 to P7, P12, P14 to P19): `session.started`, `session.ended`, `credential.issued`, `credential.revoked`, `member.*`, `enrolment.approved`, `grant.used`, `grant.revoked`, `grant.cascaded`, `proposal.created`, `proposal.approved` and `proposal.collected`. It also changes row JSON (R1, R3).
- Two divergences are already visible:
  - **`kind`.** R3 renames the properties of stored `principal.create` bodies, `{"principal":{"handle","kind","version"}}` (`api/identity.go:181` to `:193`; 12 such records in the follow-up fixture, 21 in all four), but F8 removes `kind` from `PersonCreated`. RC2-08 covers that case.
  - **`handle`.** Ruling 4 moves the connection id operations under `/v1/agents/{handle}/connections/{id}`. So P9 adds `handle` to `proposal.created`'s `$.params`. But R3 leaves `idempotency.target` "as recorded", and `target` is the path parameters (`core/execute.go:171`). The follow-up fixture's `machine.revoke` record holds `{"id":"m_…"}` where the new code writes `{"handle","id"}`. The plan rewrites this path parameter for proposals and leaves it for idempotency records, without saying why. The record never replays either way (`core/idempotency.go:97`), but its 422 shows the old `target`.
- The general point is that R3's "as 2.5 renames it" needs a per-schema answer: `principal` becomes `person`, `agent`, `actor` or `id`, depending on the schema (F7, F19 to F22).

**Why it matters.** R113 asks whether a converted database can differ from what the new code would have written for the same history. For these types and rows, nothing would notice: the oracle shares the tool's source, the schema half sees no data, and the residue scan sees only the two words.

**Fix.**
- Widen `TestRenamedShapesMatchNewWrites` to every event type whose payload or actor record the tool changes, and to the JSON columns that R1 and R3 rewrite.
- Compare key sets, recursively for objects the API defines, with what the new code writes when B2's updated demo and fixture script build the same world.
- Give R3 its per-schema rename table, and the rule for fields the new schema removes (F8, F9, P10).
- Rule on `target` for the connection id operations: add `handle` as P9 does, or record that it is kept and why.

## 3. Configuration directories

### RT2-09 · should · `configdir` takes no lock, its write order can leave no `credentials.json`, and the CLI's error says "enrol again"

**Evidence.**
- 3.2 says "Neither needs a lock" (line 628). 5.2 says `configdir` "keeps the old file beside it as `<name>.bak`" (line 818), but not in what order.
- The CLI takes the directory's `.lock` (an exclusive `flock`) for `session start`, `session end` and `enroll`, while it reads and writes these files (`cli/configdir.go:57` to `:76`; `cli/lock_flock.go:14` to `:26`). That lock exists because two writers lost a token before (finding cli-concurrent-starts-orphan). A `session start` that writes `session.json` while `configdir` converts it can be overwritten by the stale converted copy, leaving its session live with no local record: the same orphan.
- `credentials.json` holds the only copy of the connection token (`cli/configdir.go:83` to `:89`).
- Suppose the original is renamed to `.bak` before the new file is renamed in, and the run stops in between. Then no `credentials.json` remains, and the CLI says "holds no server or machine token: enrol again" (`:249`). An agent that obeys spends an admin's approval, and the old connection's live token sits only in `.bak`.
- The new CLI's message on an unconverted directory also says "enrol again" (5.2, line 832), the opposite of what the notice says.
- "A directory already converted is left as it is" (line 822) does not say whether that is decided per file.

**Why it matters.** This command touches the only copies of every agent's token, other sessions' included. It must not lose one through a crash, a race with a hook that starts a session, or an error message that sends an agent to enrol again.

**Fix.**
- `configdir` takes the directory's `.lock` exactly as the CLI does, and refuses if it is busy.
- For each file, in this order:
  1. write the converted file to a temporary file, and fsync it;
  2. link or copy the original to `<name>.bak` at 0600, and fsync it; refuse if a `.bak` with other content exists;
  3. rename the temporary file over the original;
  4. fsync the directory.
- Rename `credentials.json` last, so that a run that stops part way leaves the token file unconverted and readable by the old CLI (RT2-10).
- Decide per file whether it is already converted.
- The notice and C10 tell agents in plain words not to enrol on the "no connection token" error during the cutover.
- RC2-09 covers who deletes each `.bak`.

### RT2-10 · should · C10's rollback for one directory puts back a file no binary can use against the converted server

**Evidence.**
- 5.1's failure text (line 812): "If C10 fails for one directory, Baton keeps serving: that directory is put back from the copy `configdir` keeps (5.2)".
- After C9 the server is NEW on converted data, with `min_client_version` raised to `0.2.0-dev` (R5).
- With the old file put back:
  - the new CLI cannot read it: `baton session start` exits 4 with "holds no server or connection token: enrol again" (5.2, line 832; today's form at `cli/configdir.go:249`);
  - the old CLI can read it, but gets `426 client_too_old` at `session start` (5.2, line 838).
- So the put-back leaves that agent with no way to start a session, and an error that tells it to enrol.

**Why it matters.** The rollback is meant to be the safe answer to a failed directory. It is a dead end, and its error message pushes the agent toward spending an admin's approval on a new enrolment.

**Fix.** Make `configdir` atomic per directory, so there is never anything to put back:
- convert both files to temporary files first;
- rename `session.json` in, then `credentials.json` last (RT2-09's order);
- on any failure before the last rename, nothing the CLI reads has changed.

Then 5.1's text becomes: "If C10 fails for one directory, Baton keeps serving; triage the cause, fix the tool if needed, and run `configdir` again. Never enrol again, and never put the old file back while the converted server runs." Put the old file back only in RT2-03's full rollback, together with BACKUP and OLD.

## 4. Before and after the cutover

### RT2-11 · should · Old-format data outlives the tool, and between the merge and the cutover the README's upgrade breaks the owner's server

**Evidence.**
- Owner-sync's "To reverse" cells offer `demo-data.bak-fu` and `demo-data.bak-2b` as rollbacks (lines 51 and 73). C4 adds BACKUP. All three are in the old format.
- R114c deletes the tool in the commit that records the cutover (3.9, line 698; section 8, step 7).
- NEW fails at start on old-format data (3.2, line 622), and restore across the rename is struck (section 4, line 761).
- Between the merge (section 8, step 5) and the cutover (step 6), the README still says the binary "upgrades the database it finds in place" (`README.md:194`; T6, line 433). That is false for the owner's database until it is converted.
- Any binary built from `phase-2-build` after the merge fails at start on the owner's database, and KeepAlive loops (rulings line 443). The proposals step's binary, or a routine demo upgrade, would do this.

**Why it matters.** Once the tool is deleted, every old backup can be served only by checking out an old commit. The rollback cells in owner-sync become untrue. In the window before the cutover, a routine upgrade takes the owner's server down.

**Fix.**
- Before the cutover's commit, list every Baton data directory and database on the Mac: the live one, the `.bak-*` copies, BACKUP, and any demo directory.
- For each, either convert a copy with the tool and verify it with NEW's `audit verify`, or keep a built TOOL beside it, with TOOL's commit.
- Record in the results how to rebuild TOOL from git.
- Update owner-sync's rollback cells.
- Rule that no binary from a commit at or after the merge is installed on the owner's Mac until the cutover is recorded, and schedule the cutover right after the merge.

### RT2-12 · should · The regenerated oracle, far larger than the old scope, gets no independent check like R112's

**Evidence.**
- For contract 1, an independent checker reimplemented sections 2.2 to 2.4 from the plan alone, found no difference, and checked 96 statements by hand (R112, rulings line 519).
- The amended plan has only "the coordinator compares a sample of the oracle's rows with section 2" (line 1038).
- The new oracle covers far more: four fixtures, not one; P13 to P20 (the actor record alone is in 1,308 of 1,316 events); R3's walk of every response body along the frozen OpenAPI document; R6 and R7.
- The oracle and the tool share their source, section 2, and for R3 their algorithm. B2 writes both the oracle and the residue scan, the one check that does not read section 2.

**Why it matters.** The oracle's independence is what lets `TestToolMatchesOracle` mean more than "two readings of section 2 agree". The larger and more algorithmic it becomes, the more one checker's reading is worth.

**Fix.** Repeat R112's check on the regenerated oracle before B3's rewrite body lands. A second reader reimplements from section 2 alone, diffs the outputs, and the result goes in the results.

### RT2-13 · should · C6 and its rollback replace a binary in place

**Evidence.**
- C6 (line 806) says "Install NEW at OLD's path, keeping OLD beside it". The failure path (line 812) says "put OLD back at its path".
- On macOS, overwriting an executable's bytes in place, for example with `cp` onto the existing file, can leave the kernel's cached code signature for that file stale, and the next exec is killed. Go binaries on Apple silicon are signed by the linker. This is stated from platform documentation and reports, not run here.
- C6's `version` check would catch this for NEW. After the rollback, nothing runs OLD before `bootstrap`.

**Why it matters.** On the failure path, OLD would be killed at every KeepAlive restart. Baton would be down, with a restored database and a binary that looks right.

**Fix.**
- Install by rename: move OLD to `OLD.prev`, copy NEW to a temporary name in the same directory, then `mv` it to OLD's path. That makes a new file, not overwritten bytes.
- Roll back the same way.
- Run `<path> version` after each swap, the rollback's included, before `bootstrap`.

## 5. Nits

### RT2-14 · nit · The schema comparison's details: SQLite's index order, `sqlite_sequence`, goose's rows, `pg_dump`'s restrict lines

- SQLite's `PRAGMA index_list` order and `seq` follow creation order. The tool drops and remakes 11 indexes (3.2 step 5), so for `actor`, `connection`, `credential`, `session`, `membership` and `ticket_assignee` the order differs from a fresh install's. 3.8 says "compared exactly" (line 675). Compare as sets keyed by index name, without `seq`.
- `sqlite_sequence` exists in every Baton SQLite database: goose's version table is `id INTEGER PRIMARY KEY AUTOINCREMENT` (goose v3.28.0, `internal/dialects/sqlite3.go:20`). Its row for `goose_db_version` counts every migration the database ever applied, so it differs between the owner's database and a fresh one. Exclude `sqlite_sequence` with goose's table, by name. Assert that no `sqlite_stat*` table exists: nothing in the code runs `ANALYZE` today, and a table rename does not update `sqlite_stat1`.
- 3.8 step 5 compares rows "table by table". Exclude goose's table there too, since its `tstamp` values differ.
- On PostgreSQL, goose's table has an identity column (`internal/dialects/postgres.go:21`). Strip its sequence and its constraint lines along with the table. Require a `pg_dump` of the server's major version.
- Recent PostgreSQL minor releases print `\restrict` and `\unrestrict` lines with a random key in `pg_dump`'s plain output. This is from PostgreSQL's release notes, not run here. Strip those lines, or pass a fixed `--restrict-key`, or two dumps of one schema will differ.

### RT2-15 · nit · The frozen migrations cannot include the two Go migrations

3.9 (line 697) keeps "frozen copies of `internal/store/migrations`". But `00004` and `06003` declare the guards `event_triggers` and `answer_triggers` (`00004_event_append_only.go:11`, `06003_answer_insert_only.go:11`). `guard.Declare` panics on a second declaration (`guard/guard.go:47` to `:48`). The tool imports `store`, which imports the live migrations (`store/migrate.go:10`), so a frozen copy of either Go file in the same binary panics at start. And Go builds no package under a `testdata` directory, so a frozen copy there could not be compiled at all.

Say that the frozen copy is the 16 SQL files only. The old schema is built from them plus the live Go migrations, which 3.6 leaves unchanged.

### RT2-16 · nit · The report is written after the commit; TOOL's own commit and location are unstated

- Write the report to a temporary file before COMMIT, and rename it into place after. Print it too. Then no committed conversion lacks its report, which C7 and RT2-04 depend on.
- Record TOOL's commit in the report (from `debug.ReadBuildInfo`'s `vcs.revision`), and refuse to run from a modified tree. C6 checks NEW's commit; nothing checks TOOL's.
- Keep TOOL in a stable place that another session can read and run, beside BACKUP, rather than in a session's scratch directory. The notice gives that path (5.2, line 830).

### RT2-17 · nit · The converted fixtures' `meta` names a script and commit that no longer produce them

Section 4 (line 728) keeps `source_commit` (for example 5d2272e or 4ccd427) and `made_by` (`scripts/make-upgrade-fixture.sh`) in each converted fixture, and replaces its `note`. Once R114c deletes the tool and the old-world half of the script, neither field names anything that produces the file, against R114a's "true now". The same line also says "never by hand", which conflicts with replacing `note`. Today's notes name "07100" and "machines", which the residue scan reads in `meta`.

Have `fixture` write the new `note` from a fixed text kept in the tool's directory. Drop `source_commit` and `made_by` from the converted `meta`, keeping them in the results with the input's SHA-256.

### RT2-18 · nit · The floor holds; pin the credential-kind maps that ruling 21 edits

Checked by name, as R113c asks:
- The values the floor compares, `web_session`, `human` and `web`, and every comparison stay as they are (section 11's table, read against `core/cmd.go:199`, `core/stages.go:77` to `:98`, `identity/account.go:637`, `auth/token.go:17` to `:55`).
- `TestFloorUnchanged` pins each operation's floor, credentials, access and scope. The 35 floor operations become 39, correctly, since all five `principal.*` operations are on the floor today (`api/openapi.json`, `x-baton.floor`).
- The proposal floor fails closed on an operation it does not know (`proposal/what.go:68`), so a missed rename refuses rather than admits.

One gap remains. Ruling 21 edits the maps that decide a credential's kind: `KindMachine` (`auth/token.go:18`), `credKinds` (`:29` to `:43`), `rowKinds` (`:45` to `:55`) and `credKind`'s `case CredMachineToken` (`core/stages.go:86`). A wrong entry there changes which credential the floor sees, and no golden file pins these maps. Add them to `TestFloorUnchanged`'s golden: `m` and `c` both map to `connection_token`, `w` only to `web_session`.

### RT2-19 · nit · R2 lengthens the rehearsal's stop for nothing

R2 runs `check`, a full verify of every chain, while the server is down (line 782). It proves only that no server holds DIR, which `bootout` has just ensured. The same `check` on A, after R5, gives the same counts.

Keep the rehearsal's stop to R1, R3 and R4, and run `check` on a copy. An online snapshot through SQLite's backup API would remove that stop altogether, but R113c keeps "two short stops", so that would need a ruling.

### RT2-20 · nit · The release guard is two skips no guard case notices, and is re-armed before the owner's rehearsal

- `05_released_test.go` declares no guard, and no `guardcases.txt` names its two tests. So "lifted" (3.7, line 665) is two `t.Skip`s that guard-check never notices, and while they skip, `00004` and `06003` are unpinned too, though 3.6 says they do not change. At the re-arm, check that their pinned SHA-256s equal today's (`05_released_test.go:28` and `:38`).
- 3.7 re-arms the guard at the step's confirmation (line 666), which comes before the owner's rehearsal (section 8, steps 4 to 6). If R10 then finds the owner's copy unequal to a fresh install, the plan does not say what changes. Say that the fix goes into the tool, which still exists then, and never into a pinned migration file or a second lifting of the guard.

### RT2-21 · nit · Free-text `reason` paths to add to RC2-04's table

RC2-04 lists the residue allowlist's missing user text. Walking the four fixtures also finds these payload paths, which neither section 4 (line 757) nor RC2-04 names:
- `proposal.created`'s `$.reason` (34 events; RC2-04 names the `proposal.reason` column and the body's `$.body.reason`);
- `proposal.denied`'s and `proposal.withdrawn`'s `$.reason`;
- `enrolment.denied`'s `$.reason` (section 4 names only the `deny_reason` column);
- `ticket.transitioned`'s `$.reason`;
- `wait.cancelled`'s `$.reason`.

Each is text a person or agent typed (`api/proposal.go:34`, `:164`, `:185` mark such fields `lint:"text"`). A test that maps every `lint:"text"` field in `internal/api` to an allowlist entry would keep the table complete as features are added.

## Disposition

Revised on 2026-10-16 by the plan's reviser. Each finding was checked against the code at 4a03976, against goose v3.28.0's source in the module cache, and against owner-sync, before it was acted on; nothing was built or run. **All 21 are accepted**: both blockers, the 11 should findings and the 8 nits. None is declined. Where the plan resolves a choice the finding left open, the row says which way. Plan references are to [rename-step-plan.md](rename-step-plan.md) by section, step id or ruling number; ruling numbers are that plan's current ones (section 9).

| Id | Severity | Disposition | Where the plan changed |
|---|---|---|---|
| RT2-01 | blocker | **Accepted.** Confirmed: the instance lock is non-blocking (`store/instancelock_flock.go:22`, `LOCK_NB`); R111c records that `launchctl disable` persists; owner-sync records three usage-limit stops mid-work and Baton left down from 16:25 to 19:12 on 2026-10-13. Each stop is now one script, `window.sh`, started detached, with a deadline set from the rehearsal's measured times (at least 5 minutes), traps, the restore, and the poll with `kickstart -k`. That it outlives its session is inferred, so the tool's demo and `TestWindowScript` prove it against a stub `launchctl`. The one case left, a reboot mid-window, is stated, with the remedy in owner-sync | 5.1 "Each stop is one script", "the poll", the *script* steps; 3.9; 7 `TestWindowScript`, demo step 8; 9 risk row; ruling 13; owner item |
| RT2-02 | blocker | **Accepted.** Confirmed: WAL on every connection (`store/store.go:149`); `app.New` makes a missing data directory (`app/app.go:95`), `store.Open` migrates (`store/store.go:129` to `:139`), and identity writes a setup link when no operator exists (`identity/account.go:641` to `:652`). The WAL replay itself is inferred from SQLite's design, not run. There is now one restore, in the finding's six steps, run by the script until the point of no return; C4 and R3 copy `-wal` and `-shm` when present | 5.1 "The restore", C4, R3; 9 risk row; ruling 13 |
| RT2-03 | should | **Accepted.** The point of no return is C9's first good `/readyz`. After it we fix forward; a rollback is the owner's call, listing the events after each C3 head and the tokens issued since C9, ending every session and putting every directory back from its `.bak` | 5.1 "The point of no return"; 5.3; "For the owner"; 9 risk row and owner items; ruling 13 |
| RT2-04 | should | **Accepted.** Confirmed: C7's heads came from a report written after the commit, and idempotency records and security events never reach a head. Every table now has a logical digest (row count and SHA-256 of canonical rows in key order); `convert --expect-before/--expect-after` rolls back before COMMIT on any mismatch; `digest` serves R9 and the restore. Digests also avoid a false difference a byte compare would show, since a read-only SQLite open may checkpoint the WAL | 3.2 steps 1 and 7, "Digests"; 3.9; 5.1 R6, R9, C3, C5, C7, restore step 4; 7 `TestToolDigests`; ruling 30 |
| RT2-05 | should | **Accepted.** `schema-diff` shares 3.8's normalisation with the test; the residue scan is prebuilt with `go test -c` and run with `-test.count=1`; both run on CHECK at C5 and on DIR at C8, built before any stop | 3.8; 3.9; 5.1 "Before either window", R10, C5, C8; ruling 30 |
| RT2-06 | should | **Accepted.** Confirmed: `check.Verifier.Verify` also checks the redaction marker and naming (`check/verify.go:173`, `:191`), and `check.Streams` reads only `workspace` (`:40`). Step 1's requirement is now parity with `check/verify.go`; the tool reads streams from `event`'s distinct `workspace_id` and refuses one with no `workspace` row | 3.2 step 1; 7 `TestToolRefusesTamperedChain`'s cases |
| RT2-07 | should | **Accepted.** Confirmed: approval refuses on a hash mismatch (`proposal/hook.go:125`), and `core.ProposalHash` hashes canonical `{params, body}` (`core/proposal.go:142`). The rule: every hash the tool recomputes, it verifies first under the old formula, the proposal row's and its event's, with the row equal to its event | 3.2 step 1; 7 `TestToolRefusesTamperedChain`'s two proposal cases |
| RT2-08 | should | **Accepted.** `TestRenamedShapesMatchNewWrites` now covers every event type whose payload or actor record the tool changes, and the JSON columns R1 and R3 rewrite, compared in-process with what the new code writes. R3 gets its per-schema table and drops removed properties (RC2-08). Ruled on `target`: the connection id operations' `target` gains `handle`, as P9 does, so a record shows what the new code writes; other targets stay | 2.3; 2.4 R3 and its table; 3.8 step 5's note; 7; 9 risk row; ruling 6; section 9's RS-I13 row |
| RT2-09 | should | **Accepted.** Confirmed: the CLI locks `.lock` for start, end and enroll (`cli/configdir.go:57` to `:76`), and the only token is in `credentials.json`. `configdir` now takes that lock, decides per file, writes temporary files and 0600 `.bak` copies with fsync, and renames `credentials.json` last. The CLI's error for a file with no token drops "enrol again", since the CLI may not mention the conversion (R114a); the notice gives the remedy and says never to enrol | 3.2; 5.2; L4; 5.3; 7 `TestConfigDirConverted`; ruling 31 |
| RT2-10 | should | **Accepted.** `configdir` is atomic per directory, so a failed C10 is triaged, fixed and rerun; nothing is put back while NEW serves. `.bak` files are used only in the owner's full rollback | 5.1 "If C10 fails"; 5.2; ruling 13 |
| RT2-11 | should | **Accepted.** Confirmed: owner-sync's rollback cells name `demo-data.bak-fu` and `demo-data.bak-2b`, both old format, and the README's upgrade section (`README.md:194`) cannot hold for the owner's unconverted data. The inventory, a converted copy or a kept TOOL for each, the rebuild recipe, owner-sync's cells, and no post-merge binary for the owner before the cutover, which follows the merge | 5.1 "Old-format data outlives the tool"; 3.9; 8 steps 6 and 7; "For the owner"; ruling 32; owner item |
| RT2-12 | should | **Accepted.** A second reader, neither B2 nor B3, implements 2.2 to 2.4 and R3's table from the plan and diffs with the oracle before B3's rewrite body lands | 4; 8 contract stage 1; ruling 33 |
| RT2-13 | should | **Accepted.** The code-signature behaviour is from platform documentation, not run. Binaries are swapped by rename, and `version` runs after every swap, the rollback's included | 5.1 C6 and restore step 5; 9 risk row; ruling 13 |
| RT2-14 | nit | **Accepted.** Confirmed in goose v3.28.0: `AUTOINCREMENT` in the SQLite dialect (`internal/dialects/sqlite3.go:20`) and an identity column in PostgreSQL's (`postgres.go:21`). The `\restrict` lines are from PostgreSQL's release notes, not run | 3.8 step 4; 7 `TestSchemaDiff` |
| RT2-15 | nit | **Accepted.** Confirmed: both Go migrations declare guards, and `guard.Declare` panics on a second (`guard/guard.go:47`) | 3.8 step 1; 3.9; ruling 22 |
| RT2-16 | nit | **Accepted.** The owner's runs check the report's commit and `vcs.modified`, rather than the tool refusing a modified tree, so tests and `go run` still work | 3.2 step 7; 3.9; 5.1 (the script refuses otherwise); ruling 22 |
| RT2-17 | nit | **Accepted, dropping `source_short` too.** `upgrade_test.go:122` reads `source_short`, so the upgrade tests identify a fixture by file name and `migration` instead; `fixture` writes `note` from fixed texts in `notes/` | 4; 3.9; 7's upgrade tests; ruling 34 |
| RT2-18 | nit | **Accepted.** The golden file also pins `rowKinds`, `credKinds` and `credKind` | 11 `TestFloorUnchanged` |
| RT2-19 | nit | **Accepted.** The rehearsal's stop is R1 to R4, with R2 a lock-only probe (`check --lock-only --wait`); the full `check` runs on A. The online-snapshot alternative is not taken: it would change R113c's two short stops | 5.1 R2, R6; 3.9; ruling 13 |
| RT2-20 | nit | **Accepted** | 3.7; ruling 23 |
| RT2-21 | nit | **Accepted.** Each path is in the exact table, and `TestAllowlistCoversTextFields` maps the 110 `lint:"text"` fields in `internal/api` to entries | 4; 7; ruling 14 |

**What needs the owner.** None of these reverses an owner decision, so the coordinator can rule on all of them. Three are for the owner to be told, in owner-sync and in the plan's "For the owner": after the cutover's first good `/readyz` we fix forward, and a rollback is the owner's call, losing what was written since the backup (RT2-03); a reboot mid-window leaves Baton disabled, with a one-line remedy (RT2-01); and the cutover comes right after the merge, at the owner's screen, with no newer Baton installed before it (RT2-11).
