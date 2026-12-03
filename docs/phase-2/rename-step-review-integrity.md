# Rename step plan: integrity and upgrade review

**Summary.** The plan's mechanism for migration 07100 is sound. The migration is explicit, it verifies before it rewrites, it runs in one transaction, it keeps redacted payloads, and a fixture and an oracle come first. The weak points are around it. The owner's live database is accepted on the word of `baton audit verify`. That command checks the chains and three insert-only checks, and nothing else. It never compares the rows 07100 rewrites with their events. The new event 07100 appends has no defined time. With the wall clock, the plan's own upgrade tests break the chain or their time windows, and the copy trial cannot predict the live heads. Around the upgrade itself:
- the owner's server stays down for the whole trial, including any stop for the owner;
- an old binary would serve a migrated database without complaint;
- step 9 cannot start a session on the trial as written;
- an old `baton enroll` after the upgrade spends its code and loses its token;
- two stored payload values that section 2 misses would pass every check, because the oracle and the old-name scan both read section 2.

There are 2 blockers, 16 should findings and 7 nits.

- **Method.** Only documents and code were read, at aaf9af2 on `rename-step` (fd7416b's code). Nothing was built or run. **Every statement about behaviour is inferred, not run.** That includes the PostgreSQL and launchd behaviour named below.
- **Read against:** the [rename step plan](rename-step-plan.md); R97, R98, R103 and R109 in the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md); the [proposals step plan](proposals-step-plan.md) and its [review](proposals-step-review.md), PS-01 to PS-13; [owner-sync](owner-sync.md)'s running notes; the code named in each finding; and goose's own `internal/gooseutil/resolve.go` (goose v3.28.0, in the module cache, not Baton's `internal/`).
- **Ids.** RS-I01 to RS-I25. A second pass added RS-I22 to RS-I25, so the table below groups by severity and the ids are not in order. Plan references are by section and step. Code references are repository paths at aaf9af2.

| Id | Severity | Finding |
|---|---|---|
| RS-I01 | blocker | `baton audit verify` runs none of the rows-against-events checks, so the owner's upgrade gate never checks the rows 07100 rewrites |
| RS-I02 | blocker | `history.rewritten` has no defined `at`; the wall clock breaks the chain or the upgrade tests, and the trial cannot predict the live heads |
| RS-I03 | should | An old binary serves a migrated database without complaint, and the rollback text covers only steps 8 and 11 |
| RS-I04 | should | `launchctl bootout` does not survive a login, and nothing proves the live directory is unchanged since the backup |
| RS-I05 | should | Step 9 cannot start a session on the trial from a real configuration directory; the workaround corrupts a live one |
| RS-I06 | should | An old `baton enroll` after the upgrade spends its code and discards the token |
| RS-I07 | should | Sessions survive the restart, so an old binary mid-session never meets the 426 |
| RS-I08 | should | Section 2 misses two stored values: `credential.revoked`'s reason and `session.started`'s credential |
| RS-I09 | should | The oracle and `TestNoOldNames` both derive from section 2's table, so a missed path passes every check |
| RS-I10 | should | "Keep their payload and hash" contradicts section 3.2: every hash after a stream's first match changes |
| RS-I11 | should | 07100 must not change a row's `version` or `updated_*`; the proposal replay check compares versions |
| RS-I12 | should | `--plan`'s description runs before 07000 to 07003 on an older database, where its tables do not exist |
| RS-I13 | should | R3's `target` handle has no stated source; leave `target` as recorded |
| RS-I14 | should | The verify-first step is a second implementation of the verifier, tested against one tampering case |
| RS-I15 | should | Ruling 7's "no migration applied" lets a restore skip 07100 |
| RS-I22 | should | The owner's server is down from step 2 to step 12, through the trial and any stop for the owner |
| RS-I23 | should | `audit verify` cannot list pending migrations: its read-only store has no writer pool, which goose needs |
| RS-I25 | should | Section 2.3 says how 07100 rewrites `agent.created` and the others, not what the new code writes |
| RS-I16 | nit | PostgreSQL's lock for `DISABLE TRIGGER` is probably not ACCESS EXCLUSIVE |
| RS-I17 | nit | Steps 4 and 5 open the backup through a writable SQLite connection |
| RS-I18 | nit | R4's bucket rewrite must be anchored to the code column, never a substring replace |
| RS-I19 | nit | `session.json` and `credentials.json` embed API types; say which nested keys change |
| RS-I20 | nit | Pin 07100 when the owner's database applies it, not at the proposals step's contract |
| RS-I21 | nit | Restore `event_no_update` from its stored SQL, not from a copy of 00004's text |
| RS-I24 | nit | `history.rewritten`'s `object_id` is the workspace key, which `config.changed` already uses on the same stream |

**Checked and holding.** These claims were tested against the code and hold:
- **MCP.** No MCP code exists under `internal/` or `cmd/`, so section 1's "nothing is renamed here" holds.
- **Workspace heads.** Every matched event type is written to the instance stream, except `proposal.*` (`identity/*.go`, every `Emit` names `core.Instance`). So for slice 1, 2a and 2b only the instance stream changes, as section 7 says.
- **Watchers and cursors.** Feed cursors carry the sequence number and the epoch, not hashes (`feed/read.go:265`). 07100 changes neither, so watchers and long-polls survive it.
- **P9's lookups.** A `machine.update` or `machine.revoke` proposal always names an existing machine, since creation refuses an unknown id (`proposal/target.go:310` to `:318`). So P9's machine-to-agent lookup cannot fail.
- **Atomicity.** goose runs each Go migration and its version row in one `RunTx` transaction (`migrations.go:62`). A database at 06003 that fails in 07100 is left at 07003.
- **The proposal hash.** `body_hash` is the SHA-256 of canonical `{"params","body"}` over `ProposalBody()` (`core/proposal.go:130`). The stored body is `canon.Marshal(ProposalBody())` (`proposal/target.go:185`), so the raw-JSON formula in P11 matches whenever the new body types round-trip. `TestRenamedProposalHashMatches` proves that.
- **No row holds an event's hash.** Only `instance.head_hash` and `workspace.head_hash` do (`00001_instance.sql`, `00002_workspace.sql`). Every other reference to an event is a sequence number (`created_seq`, `result_seq`, `idempotency.event_seq` and the rest), and 07100 changes no sequence number. So step 5's heads are the only stored hashes to move.
- **No redacted event exists yet.** `event_no_update` refuses every UPDATE until slice 4 relaxes it (`00004_event_append_only.go`, header). PS-09's case guards later restores, not the owner's data today.

## 1. The owner's upgrade gate

### RS-I01 · blocker · `baton audit verify` runs none of the rows-against-events checks

**Evidence.**
- `internal/cli/audit.go:116` to `:198` (`auditVerify`) runs `check.NewVerifier()` on every stream, then three insert-only checks: entries, decision answers and decision entries. Nothing else.
- The full set of checks is `App.Checks()` (`internal/app/app.go:164`): `check.Foundation()` plus every module's `Checks`. Only `internal/apitest/apitest.go:273` and `tools/soak/main.go:258` call it.
- So these never run against the owner's database:
  - the proposal checks, `Replay`, `approvals` and `stamps` (`internal/proposal/check.go:22`);
  - the identity checks and the grant audit (`internal/identity/check.go`);
  - the idempotency checks (`check/check.go`, `Foundation`).
- Those checks are exactly the ones that compare R1 to R4's rows with their events. The grant audit's own comment calls them "audit verify's checks", which the command does not run.
- Section 5.1 accepts the live upgrade on `audit verify`: step 4 "every chain and check passes", step 8 "everything passes", step 11 "the same counts and heads".
- Ruling 13 says `audit verify` on a pending database "skips the checks of rows against events". The command runs none of them, pending or not.

**Why it matters.** 07100 rewrites proposal rows, sessions, idempotency records and security events beside their events. The tests check those pairs only on the four fixtures. The owner's database is the one dataset with shapes no fixture holds. On it, a row and its event that 07100 left disagreeing would pass every step of 5.1. Because the step 4 baseline skips these checks too, a disagreement already present would also be carried through unseen.

**Change.**
- `baton audit verify` also runs `check.Foundation()` and every module's `Checks`, read-only. The modules' checks are static fields, so they can be listed without `app.New` and its migrating `Open`.
- It prints one line per check, as it does for the insert-only ones.
- Ruling 13's rule then means something: on a database with a pending explicit migration, these checks are skipped with the plan's line.
- 5.1 steps 4, 8 and 11 name the row checks in their *Expect* column. `TestAuditVerifyPendingChainsOnly` asserts both sides: the checks are skipped while 07100 is pending, and they run and pass after it.
- `proposal.Replay` also compares `params`. Today it compares operation, body, hash and the rest, but not `params` (`internal/proposal/check.go:270`, the row query; `createdPayload.Params` at `proposal/create.go:36` is read and dropped). R1 and P9 rewrite `params` on both sides, so a row and its `proposal.created` that disagree there would pass this check as well.
- The proposals step's README upgrade ("`migrate`, `audit verify`", [proposals-step-plan.md](proposals-step-plan.md), section 8) relies on the same command, and gains the same checks.

### RS-I02 · blocker · `history.rewritten` has no defined `at`, and its row is hand-built

**Evidence.**
- Section 3.3 gives the event "the system actor, as core writes it for jobs". Section 3.2 says the rewrite is deterministic "except each `history.rewritten` event's `at` and hash". So `at` is the wall clock at migration time.
- Core never writes a time behind a stream's last write. `setNow` takes the later of the clock and every locked stream's `last_now` (`internal/core/write.go:435`). Commit stores it (`:465` and `:467`).
- `check.Verifier` refuses a time that runs backwards (`internal/check/verify.go:109`).
- `upgradedWorld` runs `app.Migrate`, with the wall clock, then serves on a fake clock at the fixture's last time plus 60 s (`internal/apitest/upgrade_test.go:319`, `:340`, `lastTime` at `:178`). Fixtures are committed and read for months.
- Section 3.2 step 5 updates `event_seq` and `head_hash` only, not `last_now`. That leaves two outcomes:
  - **`last_now` left as it was.** Lead's sign-in after the upgrade writes `session.started` to the instance stream at the fake time, before `history.rewritten`'s wall-clock time. The chain then fails "time runs backwards" in all four upgrade tests.
  - **`last_now` raised to the wall clock.** Every later write takes the wall clock instead of the fake one. `TestUpgradeFromFollowupWorld` step 7 collects a proposal "within its hour" and approves a pending proposal within its 7 days. Both fail once the fixture is older than that.
- A wall-clock `at` also makes the trial and the live run end on different heads. 5.1 step 11's "the same counts and heads as steps 7 and 8" can then only compare `rewritten_head`, not the stream heads.
- `store/migrations` may import only `canon` (PS-13). So 07100 cannot call `core.System`, `core.ActorJSON` or `lint.RulesetVersion` (`core/events.go`, `appendEvent`). It must hand-build:
  - the actor JSON's bytes and the four actor columns, which `actorAgrees` compares;
  - `lint_ruleset_version`, `version_after`, `ticket_ids` and `idempotency_key`, all inside the chain hash (`store/event.go`, `HashFields`).

**Change.**
- `history.rewritten`'s `at` is the stream's `last_now` before the rewrite. That is never behind the stream's last event. 07100 reads no clock and leaves `last_now` as it is. The time of the rewrite is already in goose's version table.
- `TestRenameDeterministic` then asserts byte-identical event tables, heads included, which restores PS-06's property. 5.1 step 11 compares every stream head with step 7's.
- Section 3.3's table lists every column of the event:
  - `version_after` 1;
  - `ticket_ids` `[]`;
  - `idempotency_key` empty;
  - `lint_ruleset_version` as a constant fixed in 07100's file;
  - the actor's exact canonical JSON and its four columns.
- A test compares that actor and those columns with what core writes for `core.System("")`.

### RS-I23 · should · `audit verify` cannot list pending migrations

**Evidence.**
- `store.provider()` refuses when the store has no writer pool: "migrations need the writer pool; the store was opened read-only" (`internal/store/migrate.go:20` to `:23`). `Migrations` and `Pending` both go through it (`:52`, `:73`).
- `audit verify` opens with `app.OpenStoreReadOnly` (`internal/cli/audit.go:135`), which sets `ReadOnly`. Neither engine opens a writer pool then (`internal/store/store.go:171` for SQLite, `:223` for PostgreSQL).
- Ruling 13, and 5.1 steps 5 and 8, need `audit verify` to know whether 07100 is pending, to skip or run the row checks. As written it can only learn that by erroring, or by opening a writer pool. A writer pool brings RS-I17's writes to the backup, and it breaks the reason `audit verify` is read-only: to run beside a server without the instance lock (`audit.go:125` to `:127`).

**Change.**
- One read-only helper reads goose's version table directly through the reader pool, and compares it with what the binary knows: `migrations.Known()`, each version with its explicit flag. A missing version table means a new database.
- `audit verify`, `serve`'s refusal and RS-I03's newer-database refusal all use it. None of them needs a `goose.Provider`.
- `TestAuditVerifyPendingChainsOnly` opens read-only, on both engines.

## 2. The launch agent and the binaries

### RS-I03 · should · An old binary serves a migrated database without complaint

**Evidence.**
- goose's own `UpVersions` (goose v3.28.0's `internal/gooseutil/resolve.go:19` to `:79`, not Baton's) collects "missing" versions only among those the binary knows. It ignores an applied version it does not know.
- So a binary from fd7416b, which knows up to 07003, opens a 07100 database, finds nothing pending and serves it. Nothing in `store.Open` or `app.New` compares the database's highest version with the binary's.
- That binary writes `machine.added`, `principal.created` for agents and `$.machine` keys into the rewritten history: the two-names state R98 forbids.
- 5.1 step 10 says "put the new binary in the install directory". It does not say that this is the path the plist runs, nor that this is checked.
- The rollback paragraph covers failures at steps 8 and 11 ("the old binary goes back"), not at step 12 or 13. A failure there leaves a migrated DIR and an obvious, wrong fix.

**Change.**
- Step 10 names the plist's `ProgramArguments` binary and runs `<that path> version`, expecting this step's commit, before step 11.
- The rollback paragraph becomes: on any failure from step 11 onward, DIR is restored from step 3's backup *before* the old binary runs on it. The old binary never opens a migrated directory.
- New in `store.Open`, for every mode: a database holding an applied version this binary does not know is refused. For example: "this database was migrated by a newer Baton (07100); this binary knows up to 07003". This cannot protect this upgrade from the old binary. It protects every later explicit migration and every rollback from now on, in the spirit of R109c's general safety feature. Test `TestOpenRefusesNewerDatabase`.

### RS-I04 · should · `bootout` does not survive a login, and DIR is not shown unchanged before step 11

**Evidence.**
- 5.1 step 2 uses `launchctl bootout`. As commonly documented, bootout unloads the job for the current session only. A launch agent in `~/Library/LaunchAgents` is loaded again at the next login (with `RunAtLoad`), unless it was disabled with `launchctl disable`. This has not been run.
- Owner-sync's running note of 2026-10-13, 20:41 says "Baton now starts with your login", so this launch agent is one that loads at login.
- Steps 3 to 10 take minutes, or longer if the trial raises a question for the owner (R90). A login in that window starts the **old** binary on DIR, which is allowed to serve it. Writes after step 3's backup then follow:
  - the trial no longer predicts the live run;
  - a rollback from the backup loses those writes.
- Step 3 copies DIR "whole" with no check that the server has exited. bootout sends SIGTERM and returns; a copy taken during shutdown can catch the WAL mid-write.
- Step 11 migrates DIR directly. Its counts and heads are compared with the trial's only afterwards.

**Change.**
- Step 2: `launchctl disable gui/<uid>/<label>`, then `bootout`. Step 12: `enable`, then `bootstrap`.
- Before step 3: `baton migrate --plan --data DIR` succeeds. It takes the instance lock and is refused while any server holds it (G2), which proves the server has exited.
- Step 11 starts with `baton audit verify --data DIR`. Every stream's head must equal step 5's. Any difference stops for the owner (R90). Only then `baton migrate`. (Under RS-I22's split, the comparison is with the cutover's own backup.)

### RS-I22 · should · The owner's server is down from step 2 to step 12

**Evidence.**
- 5.1 boots the server out at step 2 and brings it back at step 12. Steps 3 to 11 run in between:
  - two `audit verify` runs, a trial migration and a third verify;
  - step 9's interactive check: serve the trial, sign in, open Team, start a session, make a call;
  - and, on "any surprise on the live data", a stop for the owner (R90, 5.1's opening paragraph).
- The rollback text restores DIR "before step 12", but says nothing about restarting the server during a stop for the owner.
- 5.3's notice promises that Baton stops "for a few minutes".
- Owner-sync's running notes record Baton left down for almost three hours on 2026-10-13 while waiting, called a mistake, with the rule "From now on I never leave it stopped while waiting".
- Steps 4 to 9 never touch DIR (5.1, last paragraph). Only the backup needs the server stopped.

**Why it matters.** The trial is the step most likely to raise a question for the owner, and the plan holds the owner's server down while that question waits. That breaks the rule the coordinator gave the owner.

**Change.** Split 5.1 into a rehearsal and a cutover.
- **Rehearsal, with the server serving.** Disable and boot out the launch agent (RS-I04). Prove the server has exited. Copy DIR to a rehearsal directory. Enable and bootstrap the launch agent again at once: the old binary on the unchanged DIR, down for under a minute. Steps 4 to 9 then run on copies of the rehearsal directory. A stop for the owner leaves the server serving.
- **Cutover, later and short.** Send the notice. Disable and boot out. Copy DIR to the backup. With the new binary: `audit verify` the backup, then `migrate` and `audit verify` a copy of it (seconds, not minutes), and note its heads. Swap the binary. `migrate` and `audit verify` DIR. Its heads must equal the copy's (RS-I02 makes them deterministic). Enable and bootstrap.
- Any failure in the cutover restores the backup and restarts the old binary first, then stops for the owner (RS-I03).
- **The trade-off.** The rehearsal's heads no longer predict the live heads, because the live server wrote after the rehearsal copy. The cutover's own copy run predicts them instead, and the old heads in each `history.rewritten` still tie the backup to the new chain.

### RS-I05 · should · Step 9 cannot start a session on the trial from a real configuration directory

**Evidence.**
- With an enrolled directory, `baton session start` refuses a `--server` that is not the enrolled one (`internal/cli/session.go:173` to `:176`): "--server … is not the server this machine enrolled with". The server comes from `credentials.json`.
- 5.1 step 9 serves TRIAL "on a spare loopback port" and starts a session "from one of the coordinator's configuration directories". That directory names the live port, so the start is refused or reaches nothing.
- Each obvious workaround does damage:
  - **TRIAL on the live port.** Another session's watchers, which only got a notice, reconnect to TRIAL and write work into a copy that is then thrown away.
  - **The real directory with its `server` edited.** `session start` writes a token that exists only in TRIAL into the live directory's `session.json` (`:205`). After step 12 that agent's calls fail, and its real session is left live and unrecorded.
- The same pinning affects `TestConfigDirFromFollowupStillStarts` and the rename demo's step 6. The kept directory names the fixture world's URL at 5d2272e, not the upgraded world's random port (`upgrade_test.go`, `upgradedWorld`).
- Step 9's sign-in has the same problem in the browser. The web session cookie is host-only, with a fixed name and path `/` and no port (`internal/auth/web.go:77` to `:80`). Browsers do not separate cookies by port. Signing in to TRIAL on another `localhost` port replaces the owner's live session cookie, so after step 12 the owner is signed out of the live server.

**Change.**
- Step 9 copies one configuration directory to a scratch location and sets its `credentials.json` `server` to the trial's URL. The token is valid in TRIAL, which is a copy. It runs `baton --config-dir COPY session start`. The live directory is never touched, and TRIAL never listens on the live port.
- Step 9 signs in to TRIAL in a private window, or on a different host name (`127.0.0.1` when the live server is used through `localhost`).
- Step 6 also passes the spare port. If the refusal it tests were broken, a TRIAL server on the default port would take the live server's agents.
- The test and the demo do the same with the kept fixture directory, and say so.

### RS-I06 · should · An old `baton enroll` after the upgrade spends its code and discards the token

**Evidence.**
- `connection.enroll` keeps `POST /v1/enroll` (O12), so a binary from before this step still reaches it.
- Its answer's `machine_token` becomes `connection_token` (F3).
- The old CLI checks `out.MachineToken == ""` only after the server has spent the code and issued the token (`internal/cli/enroll.go:151`). It then exits with "the server's answer holds no machine token". The connection is enrolled with a token nobody holds, the cli-write-failure-orphan case.
- `enroll` starts no session, and `min_client_version` is checked only in `session.start` (`internal/identity/session.go:46`, `:66`). So R5's 426 never fires here.
- Two ways this happens on the owner's instance:
  - a `baton enroll --request` started before step 2 keeps polling, and picks up after the upgrade;
  - an agent collects an approved `connection.add` proposal's code and runs the old binary's `enroll`.

**Change.**
- `ConnectionEnrollBody` gains a required `client_version`. The old CLI never sends it, so Huma's closed schema refuses its body with 422 before the code is read.
- With the field present, `connection.enroll` refuses a version below `min_client_version` with `426 client_too_old`, also before the code is spent.
- Test: an enrol without `client_version`, and one at `0.1.0-dev`, both leave the code unspent.
- Step 1 and the notice (5.3) ask that no enrolment be in flight across the upgrade.

### RS-I07 · should · Sessions survive the restart, so an old binary mid-session never meets the 426

**Evidence.**
- Sessions are rows. A restart does not end them, and 07100 does not touch live sessions.
- `min_client_version` is read only by `session.start` (`identity/session.go:46`). The server never reads `Baton-Client` (`client/client.go:376` sends it, and nothing in `internal/` reads it).
- An agent that started its session with the old binary before step 2 keeps it after step 12. Its CLI maps `machine.list` to `GET /v1/machines`, which is now a bare 404 route miss, not "no operation". Unrenamed operations keep working, so the break is partial and silent.
- 5.2 says "a binary built before this step gets `426 client_too_old` at `baton session start`", and 5.3's notice says "an old one gets 426". Both hold only for new sessions.
- The web has the same gap. Nothing in `web/src` checks the server's build, and `index.html` is served `no-cache` (`internal/httpapi/ui.go:115` to `:131`), which only helps on a reload. A tab left open across the upgrade, the owner's phone included, keeps the old pages and calls `/v1/machines` and `/v1/principals?kind=agent`, which now get 404.

**Change.**
- Step 1 asks every agent, the coordinator's and another session's, to stop its watchers and run `baton session end` before step 2.
- Step 13 starts new sessions with the new binary, and tells the owner to reload every open Baton tab, phone included.
- The notice says that a session started before the upgrade must be ended and started again with the new binary, and that until then renamed calls get 404.

## 3. The rename table and the oracle

### RS-I08 · should · Section 2 misses two stored values

**Evidence.**
- **`credential.revoked`'s `$.reason`.**
  - `machine.revoke`, and a grant revoke's cascade, revoke the connection's credentials with `revokeCreds(c, auth.EndMachineRevoked, …)` (`internal/identity/machine.go:808`).
  - `revokeCreds` writes `"reason": reason` into every `credential.revoked` (`internal/identity/rows.go:407`). So every revoked connection's token and code events hold `"reason": "machine_revoked"`.
  - C2 changes `EndMachineRevoked` to `connection_revoked`. From then on, new events say `connection_revoked` while old ones keep `machine_revoked`: two spellings of one value in the history.
  - P6 renames only `session.ended`'s `$.end_reason`.
- **`session.started`'s `$.started_with.credential`.**
  - Every agent session's `session.started` records `"started_with": {"credential": "machine_token", …}` (`internal/identity/account.go:79`, written at `session.go:297`).
  - It is neither in 2.3 nor in "Not rewritten", which names only `$.kind` in `credential.*` (ruling 5).
  - `event.read` returns it as stored.

**Change.**
- Add P12: `$.reason`, value `machine_revoked` → `connection_revoked`, in `credential.revoked`. It is an absolute path whose value is fixed by code, so user text is never touched.
- List `$.started_with.credential` with ruling 5's kept names, and decide whether the edge maps it as it maps the actor's `credential`. With these two, the counts in 2.10 change.

### RS-I09 · should · The oracle and the old-name scan share section 2's blind spots

**Evidence.**
- Section 4 says "a different source: it is written from this plan's section 2". 07100's table is written from section 2 too.
- `TestNoOldNames` scan 4 checks "every path of the rename table" in the migrated fixtures. That is the same table again.
- So a path section 2 omits stays old in the migration, in the oracle and in the scan, and every check passes. RS-I08 found two such paths.

**Change.**
- Add a residue scan that does not read the table. In every migrated fixture, on both engines, it walks:
  - every event's type, object type and payload, at every depth;
  - every column of R1 to R4's tables.
- It fails on any string or key containing an old name of 2.10's count table. Its allowlist names kept paths explicitly:
  - the actor JSON;
  - `$.kind` in `credential.*`;
  - `$.started_with.credential`, if RS-I08 keeps it;
  - the user-text paths: config labels and roles, entry fields, decision options and answers.
- Adding an entry needs the coordinator, as for `TestNoOldNames`.
- 5.1's rehearsal runs the same scan on TRIAL after step 8, so the owner's data gets it too.

### RS-I10 · should · "Keep their payload and hash" contradicts section 3.2

**Evidence.**
- Section 4's oracle states "the count of events that must keep their payload and hash".
- `TestUpgradeFromFollowupWorld` step 4 "checks that the unchanged events kept their bytes".
- Section 3.2 step 3 says that after a stream's first matched event, every `prev_hash` and `hash` changes.
- `TestRenameChangesOnlyNames` ("every column outside the table's paths is unchanged") does not say whether the hash columns are inside or outside. PS-11's wording ("plus `prev_hash`, `hash` and `payload_hash`, is unchanged") had the same fault.

**Why it matters.** The oracle is the one artefact meant to be fixed before the code. If its expectation is ambiguous, the first disagreement is settled by reading the code, which is what independence was meant to prevent.

**Change.** State the rule once, in section 3.2, and have the oracle and both tests cite it:
- in a matched, unredacted event, `type`, `object_type`, `payload` and `payload_hash` may change;
- in a matched, redacted event, only `type` and `object_type`;
- in every event from the stream's first matched event on, `prev_hash` and `hash`;
- nothing else, in any event.

The oracle counts "events whose payload and payload hash are unchanged". It lists, per stream, the first sequence number whose hash changes.

The oracle states each new payload "as JSON", and the verifier only checks that `payload_hash` is the hash of the stored bytes. Nothing checks that the bytes are canonical: no check in `internal/check` compares a payload with its canonical form. A rewrite through `encoding/json` would escape `<`, `>` and `&` and order non-ASCII keys differently, and pass both. So `TestUpgradeFromFollowupWorld` compares each rewritten payload, byte for byte, with `canon.Marshal` of the oracle's value.

### RS-I11 · should · 07100 must not change a row's `version` or `updated_*`

**Evidence.**
- Every mutable table carries `version`, `updated_at` and `updated_by` (`00001_instance.sql`, header), and every write path raises `version`.
- `proposal.Replay` rebuilds each proposal from its events and compares the whole row, `Version` included, with `g != *w` (`internal/proposal/check.go:298`).
- A builder following the house convention, raising `version` when 07100 rewrites a proposal, therefore breaks every rewritten proposal's replay. By RS-I01, the owner's gate would not see it.

**Change.** Section 3.2 step 4 says it: 07100 changes only the named columns, never `version`, `updated_at` or `updated_by`. A rewrite is not a change to the object. `TestRenameChangesOnlyNames` covers R1 to R4's rows as well as events.

### RS-I12 · should · `--plan`'s description runs before 07000 to 07003 on an older database

**Evidence.**
- Section 3.1 has `describe` read the database for `--plan`. It counts proposals, idempotency records, sessions and security events.
- On a database at 06003, `--plan` lists 07000 to 07003 before 07100, but none has run. So `proposal`, `provisioning_grant` and `enrolment_request` do not exist (`07000` to `07002`), and a count over them fails.
- `upgradedWorld` runs `app.Migrate(ctx, cfg, true)` on slice 1, 2a and 2b's fixtures (`upgrade_test.go:319`). Those tests would fail at `--plan`, and so would the owner's older backups.
- Section 3.1 also has `serve`'s refusal name the notes, so a failing `describe` could turn the refusal into a different error.

**Change.**
- `describe` treats a table that a lower pending migration creates as empty. On such a database it says the counts are "before 07000 to 07003".
- A failing `describe` never changes `--plan`'s list or `serve`'s exit 2. Its line becomes "counts unavailable: …".
- The slice 1 upgrade test asserts 07100's line.

### RS-I13 · should · R3's `target` handle has no stated source

**Evidence.**
- An idempotency record's `target` is the canonical JSON of the path parameters only (`internal/core/execute.go:171`). A keyed `machine.add` has `target` `{}`. Its agent is in neither `target` nor `request_hash`, only in the `machine.added` event at `event_seq`. `event_seq` may be 0 when a keyed call wrote no event in its own stream (`Emit`, `c.keyed`).
- R3 says "`target` gains `handle`" without a source. Any lookup that finds nothing makes 07100 fail, which stops the whole upgrade on the owner's database.
- After the rename the record can never replay anyway. `replay` compares `op`, `target` and `request_hash` (`internal/core/idempotency.go:97`), and `request_hash` covers the old operation's name (`:71`), which ruling 11 keeps.

**Change.**
- Rewrite `op` only. Leave `target` as recorded, as `request_hash` and `response_body` are, under ruling 11.
- If the handle is kept, state its source per operation: the machine row for `update` and `revoke`, the event at `event_seq` for `add`. State the fallback when there is none: unchanged, never an error.
- The oracle states the same.

### RS-I14 · should · The verify-first step is a second verifier, tested on one case

**Evidence.**
- `store/migrations` cannot import `check` (PS-13), so 07100's step 1 reimplements `check.Verifier`. The verifier is the one guard against laundering earlier tampering (PS-06).
- `TestRenameRefusesTamperedChain` uses "one edited payload".
- `check.Verifier` reads events only up to the recorded head (`seq <= headSeq`, `internal/check/verify.go:85`). An event inserted past the head is invisible to it. Section 3.2's "the stream's head … is its last event" reads stronger, but does not say how it is checked.

**Change.**
- Make `TestRenameRefusesTamperedChain` table-driven, with one case per break `check.Verifier` detects:
  - an edited payload;
  - an edited `type` or `object_type`;
  - an actor column that disagrees with the actor JSON;
  - a deleted event, leaving a gap;
  - a head naming the wrong hash;
  - an event past the head.
- Each must leave the database byte for byte as it was. Step 1 states the last check as "`MAX(seq)` equals `event_seq`".

### RS-I15 · should · Ruling 7's "no migration applied" lets a restore skip 07100

**Evidence.**
- Section 3.1: "On a database with no migration applied yet, Implicit applies every migration, explicit ones included."
- Section 4, *Restore*: slice 5 "loads an export at its schema version and then migrates in the *All* mode". The plan gives the modes, but no way to migrate *up to* a version.
- A restore that prepares the target with an ordinary `Open`, the default Implicit mode, on an empty database applies 07100 to nothing. Rows loaded after that keep `machine.*` under a schema that records 07100 as done. Nothing ever renames them.
- R5 uses a different test of "new": "a database that holds events".

**Change.**
- Section 3.1 defines a new database once, as R5 does: one with no events. Implicit mode applies explicit migrations only there.
- `store.Open` gains `UpTo(version)` beside *None*.
- Section 4 says restore opens with *None*, migrates `UpTo` the export's version, loads, then migrates in *All*. It never runs an Implicit `Open` on the empty target first.
- `TestRestoreOldExports` (slice 5) asserts renamed events after restoring a pre-rename export.

### RS-I25 · should · Section 2.3 says how 07100 rewrites the renamed events, not what the new code writes

**Evidence.**
- `principal.created` is written with `principalPayload`: `principal`, `kind`, `handle`, `display_name` and `operator` (`internal/identity/account.go:544` to `:545`). P4 renames only `$.principal`. So a rewritten `agent.created` keeps `"kind": "agent"` and `"operator": false`.
- F8 removes `kind` from every agent answer, and section 2 never says what `agent.create`, `agent.update` or the `connection.*` operations put in their events. A builder writing a new `agentPayload` without `kind` or `operator` would follow the plan.
- 6.2 adds `confirm` to `connection.add` and `.update`. `enrolment.approved` already records it as `"confirmed"` (`internal/identity/enrolment.go:1545`). If the new `connection.added` does the same, every rewritten one lacks the key.
- The oracle states only rewritten events, and `TestNoOldNames` checks names, not shapes. Nothing compares a rewritten event with a new one of the same type.

**Why it matters.** Two shapes of one event type is the legacy layer the owner ruled out, moved from names to keys. Every reader of these events then handles both: the feed's words, `GrantUse`'s reader (`identity/grant.go:1387`), and the grant audit's `LIKE` patterns (`identity/check.go:76`). And 07100 cannot be corrected after it is pinned (R103: "after release, never again").

**Change.**
- Section 2.3 lists, for E1 to E5, E7 and E8, the payload keys the new code writes. 07100's output has exactly those keys. A key that only a new feature writes, such as `confirmed`, is listed as "absent before 07100".
- The default keeps every key as written today and changes only the names in the map, so `agent.created` keeps `kind` and `operator`.
- Test `TestRenamedShapesMatchNewWrites`: for each renamed type, a migrated event's keys equal those of one the new code writes, apart from the listed additions.

## 4. Nits

### RS-I16 · nit · PostgreSQL's lock for `DISABLE TRIGGER`

**Evidence.** Section 3.2 and section 9 say disabling the trigger takes ACCESS EXCLUSIVE, so "a reader holding the table, such as an `audit verify` beside it, makes 07100 fail". PostgreSQL's ALTER TABLE documentation gives SHARE ROW EXCLUSIVE for ENABLE and DISABLE TRIGGER. That lock conflicts with writers, not with SELECT. This was not run.

**Change.** Verify against the documentation and restate. A reader does not block 07100; a writer would, and the instance lock already excludes one. Keep "stop readers" as hygiene only, and drop it from the error text.

### RS-I17 · nit · Steps 4 and 5 open the backup through a writable SQLite connection

**Evidence.** `OpenStoreReadOnly` opens SQLite with `query_only(1)` and `journal_mode(WAL)` (`internal/store/store.go:146` to `:159`), not `mode=ro`. Closing the last connection may checkpoint the WAL into the main file. Step 3 promises "the backup, never written again".

**Change.** Steps 4 and 5 verify a second copy, or the backup is kept as an archive and verified from a copy.

### RS-I18 · nit · R4's bucket rewrite must be anchored

**Evidence.** The bucket key is `minute|who|address|code|rule` (`internal/secevent/stream.go:69`). `who` can be `handle:` plus a typed sign-in handle.

**Change.** Rewrite only rows `WHERE code = 'machine_mismatch'`. Replace the suffix `|machine_mismatch|<rule_id>`, never a substring anywhere in the key.

### RS-I19 · nit · The configuration files embed API types

**Evidence.**
- `session.json` stores an `api.SessionView` (`internal/cli/configdir.go:99`), whose `machine` tag F1 renames. An old `session.json` reads back with no connection id.
- `credentials.json` stores an `api.MachineEnrolled` (`:87`), which F15 renames.
- Nothing branches on either (`cli/session.go:354` to `:364`), so this is harmless today.

**Change.** 5.2 says ruling 6 covers `credentials.json`'s keys. It says `session.json`'s nested `session.machine` becomes `session.connection` from the next start. It says F15's rename keeps `MachineEnrolled`'s JSON tags, which `TestConfigDirFromFollowupStillStarts` then proves.

### RS-I20 · nit · Pin 07100 when the owner's database applies it

**Evidence.** Section 8, *Pins*: 07100 is pinned "by the proposals step's contract, once the owner's database has applied it". The proposals step plan says the same ([proposals-step-plan.md](proposals-step-plan.md), section 3, "this step's contract pins 07100"). Between the owner's upgrade and that contract, the file can still change while live data depends on its exact behaviour. A restore of an older backup would then rewrite differently.

**Change.** The commit that records 5.1's result in `rename-step-results.md` also pins `07100_rename_connections.go` and sets `lastReleased` to 7100. The proposals step plan's line then says 07100 is already pinned.

### RS-I21 · nit · Restore `event_no_update` from its stored SQL

**Evidence.** Section 3.2 step 6 copies 00004's trigger text into 07100, and a test asserts the result byte-identical. The pinned file holds that text inside Go raw strings, tabs included (`00004_event_append_only.go`).

**Change.** On SQLite, 07100 reads the trigger's `sql` from `sqlite_master` before `DROP TRIGGER`, and recreates it from exactly that text. "Exactly as it was" then holds by construction, and the test still asserts it.

### RS-I24 · nit · `history.rewritten`'s `object_id` is already a config's id

**Evidence.**
- Section 3.3 sets `object_id` to "the stream's name (`instance` or the workspace key)".
- On a workspace's stream, `config.changed` already uses the workspace key as its `object_id` (`internal/workspace/config.go:103`, `create.go:112`).
- Core lists a version conflict's earlier events by `object_id` and `version_after` alone, without `object_type` (`internal/core/cmd.go:410`). A `config.change` conflict can therefore list the rewrite as a change to the config, whenever its `version_after` is above the version sent. RS-I02 proposes `version_after` 1, which makes that rare, not impossible.
- The id is inside the chain hash, and 07100 is never changed once pinned.

**Change.** 3.3 gives `history.rewritten` an `object_id` no object has, such as `07100`, with `object_type` `stream`. `TestRenameRecordsHeads` asserts that no other event in the stream shares its `object_id`.

## Disposition

Revised on 2026-10-15 by the plan's reviser. Each finding was checked against the code at fd7416b before it was acted on; nothing was run. **All 25 are accepted**: both blockers, all 16 should findings and all 7 nits. None is declined. Where the plan resolves a choice the finding left open, the row says which way. Plan references are to [rename-step-plan.md](rename-step-plan.md) by section, step id or ruling number.

| Id | Severity | Disposition | Where the plan changed |
|---|---|---|---|
| RS-I01 | blocker | **Accepted.** Confirmed: `cli/audit.go:116` to `:198` runs the verifier and three insert-only checks only, and `App.Checks` has two callers, `apitest` and the soak. `proposal.Replay` reads no `params` (`proposal/check.go:270`). One limit is stated rather than fixed: no pre-rename baseline can run the checks that name event types (the old binary lacks them in `audit verify`, the new one skips them while 07100 is pending, and 07100 cannot import `check`), so the rehearsal runs them first on the migrated copy, with the server serving | 3.1 "`baton audit verify` runs every check" (one snapshot, read-only; module checks skipped while pending; `Replay` compares `params`); 5.1 R6, R7, R10, C5, C8 and the note after the rehearsal table; 7 `TestAuditVerifyPendingChainsOnly`; 8 contract commit; ruling 13 |
| RS-I02 | blocker | **Accepted.** Confirmed: `core/write.go:435` keeps time monotonic through `last_now`, `check/verify.go:109` refuses a backward time, and `upgrade_test.go:319`, `:340` migrate on the wall clock then serve on a fake one. `at` is the stream's `last_now`; 07100 reads no clock | 3.2 step 5 and "07100 reads no clock"; 3.2 "A second run"; 3.3's column table (actor JSON, four columns, `version_after`, `ticket_ids`, `idempotency_key`, `lint_ruleset_version`); 5.1 C8; 7 `TestRenameDeterministic`, `TestHistoryRewrittenColumns`, the upgrade tests' fake clock; demo step 5; ruling 9 |
| RS-I03 | should | **Accepted.** Confirmed in goose v3.28.0's `UpVersions`: applied versions the binary does not know are ignored | 3.1 "A database newer than the binary is refused"; 5.1 C6 (`version` of the plist's binary) and "If the cutover fails" (restore before the old binary returns); 7 `TestOpenRefusesNewerDatabase`, guard `newer_db_refused`; 9 risk row; ruling 18 |
| RS-I04 | should | **Accepted.** Owner-sync 2026-10-13, 20:41 confirms the agent loads at login. `--plan` proves the lock is free because `store.Open` takes the instance lock before its `SkipMigrate` return | 3.1 *None* mode and the launch agent paragraph; 5.1 R1, R2, C2, C3, C7 (DIR's heads equal the backup copy's before migrating), C9 |
| RS-I05 | should | **Accepted.** Confirmed: `cli/session.go:173` to `:176` refuses another `--server`, and the loopback cookie is host-only with path `/` (`auth/web.go:77` to `:80`) | 5.1 R8 (spare port), R13 (a copied configuration directory with `server` rewritten, `--config-dir COPY`, a private window); 4's configuration directory row; demo steps 3 and 6 |
| RS-I06 | should | **Accepted.** Confirmed: `cli/enroll.go:151` checks the token after the code is spent, and `min_client_version` is read only in `session.start` | 5.2 "An old `baton enroll` after the upgrade"; L9; T8; 5.1 C1; 5.3; 7 `TestEnrollNeedsClientVersion`; demo step 6; ruling 17 |
| RS-I07 | should | **Accepted.** Confirmed: sessions are rows, and nothing in `internal/` reads `Baton-Client` | 5.1 C1 (`baton session end`) and C10 (new sessions, every tab reloaded); 5.2 "Sessions and pages that outlive the restart"; 5.3; "For the owner"; ruling 19 |
| RS-I08 | should | **Accepted,** with RS-C01's correction that no operation serves instance-stream payloads today | P12; 2.3 "Not rewritten" (`$.started_with.credential` kept, ruling 5); 2.10 exclusions and counts; ruling 5 |
| RS-I09 | should | **Accepted.** The scan's old names and allowlist were written from a walk of every payload in the three pinned fixtures, which found P1's keys, P12's value, ruling 5's kept values and user text, and nothing else | 4 "The residue scan, independent of section 2"; 5.1 R11 (`BATON_RESIDUE_DATA`); 7 `TestRenameResidue`; 9 risk row; ruling 20 |
| RS-I10 | should | **Accepted** | 2.3 "Which columns 07100 may change", cited by 4's oracle (counts of unchanged `payload` and `payload_hash`, the first changed `hash` per stream) and by 7's `TestRenameChangesOnlyNames` and `TestUpgradeFromFollowupWorld` step 4, which compares rewritten payloads byte for byte with `canon.Marshal` |
| RS-I11 | should | **Accepted.** Confirmed: `proposal/check.go:298` compares whole rows, `Version` included | 2.4's opening paragraph; 3.2 step 4; 7 `TestRenameChangesOnlyNames` covers R1 to R4's rows; ruling 12 |
| RS-I12 | should | **Accepted.** Confirmed: `upgrade_test.go:319` runs `app.Migrate(…, true)` on every fixture | 3.1 `--plan` paragraph (counts before 07000 to 07003; "counts unavailable"; `serve` does not run `describe`); 7 `TestMigratePlanSaysRewrite` and the slice 1 upgrade test |
| RS-I13 | should | **Accepted,** the first of its two options: `target` is left as recorded. Confirmed: `target` is the path parameters only (`core/execute.go:171`) | 2.4 R3; 4's oracle; ruling 11 |
| RS-I14 | should | **Accepted.** A time running backwards is added to the cases, since `check.Verifier` detects it too | 3.2 step 1 (`MAX(seq)` equals `event_seq`; times); 7 `TestRenameRefusesTamperedChain`, table-driven |
| RS-I15 | should | **Accepted** | 3.1 *UpTo* mode and "A new database is not an upgrade" (no events, as R5); 4 "Restore"; 7 `TestFreshDatabaseRunsExplicit`; ruling 7 |
| RS-I22 | should | **Accepted.** 5.1 is split into a rehearsal, with the server serving, and a short cutover | 5.1 rewritten; "For the owner"; 5.3; 8's triage line; 9 risk rows; ruling 19 |
| RS-I23 | should | **Accepted.** Confirmed: `store/migrate.go:20` to `:23` and `store.go:171`, `:223` | 3.1 "Reading what is pending without goose" (`store.MigrationState`); 7 `TestMigrationStateReadOnly`; 8 contract commit |
| RS-I25 | should | **Accepted.** The default keeps every key written today, `kind` and `operator` included. The example of a key only new code writes, `confirmed`, is resolved by not recording `confirm` at all: the powers confirmed are always those `scopes` adds, so no type has a key absent before 07100 | 2.3 "What the new code writes"; 6.2; 7 `TestRenamedShapesMatchNewWrites`; rulings 1 and 21 |
| RS-I16 | nit | **Accepted, verified.** PostgreSQL's `ALTER TABLE` documentation: "This command acquires a SHARE ROW EXCLUSIVE lock" for `DISABLE` and `ENABLE TRIGGER` | 3.2 "Transactions"; 9 risk row; the plan's opening note on what was read outside the repository |
| RS-I17 | nit | **Accepted.** Confirmed: the read-only DSN is `query_only(1)` with `journal_mode(WAL)` (`store.go:146` to `:159`) | 5.1 R5 and C4: REHEARSAL and BACKUP are never opened; every verify reads a copy |
| RS-I18 | nit | **Accepted** | 2.4 R4 |
| RS-I19 | nit | **Accepted.** `api.MachineEnrolled`'s tags hold no old name, so F15's rename changes no key in `credentials.json` | L5, L7, L8; 5.2 |
| RS-I20 | nit | **Accepted** | 8 *Pins*; ruling 15; 10; [proposals-step-plan.md](proposals-step-plan.md) section 3 |
| RS-I21 | nit | **Accepted** | 3.2 steps 2 and 6 |
| RS-I24 | nit | **Accepted.** `object_id` `07100`, and the payload gains `stream` to name the stream | 3.3's column table; 7 `TestRenameRecordsHeads` |

**What needs the owner.** None of these reverses an owner decision, so the coordinator can rule on all of them. The owner should be *told*, in owner-sync at the time: Baton stops twice (under a minute for the rehearsal's copy, a minute or two for the cutover); the launch agent is disabled and enabled again; and every open Baton tab, the phone's included, must be reloaded afterwards.

---

**See also.**
- [Rename step plan](rename-step-plan.md), sections 2 to 5 and 7 to 9.
- [Rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R97, R98, R103, R109a to R109c, R109g #26.
- [Proposals step plan](proposals-step-plan.md) and its [review](proposals-step-review.md): PS-02, PS-04 to PS-13.
- [Owner-sync](owner-sync.md): the launch agent (2026-10-13, 20:41), the running note on the server left stopped while waiting (2026-10-13), and BAT-D4.

**Playwright numbers (R84c, R103, R109 and the rename plan):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. This review adds none.

**Rulings this review reads against:** R97, R98, R103 (07100), R109a (fixture and oracle), R109b, R109c (explicit migrations, the stored actor, verify first) and R109g #26 (restore).
