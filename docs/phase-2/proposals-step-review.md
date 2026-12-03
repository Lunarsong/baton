# Proposals step plan: adversarial review

**Summary.** The step's shape is right. Requests are inert proposals, a human approves on the web, and grants are bounded and rechecked at each use. The weak point is R103's migration 07100, which the plan has not absorbed. The plan still describes a hand-run tool and claims "no data is rewritten". It gives 07100 to a different file. It never says which names the rewrite touches, and the step's own audit checks hard-code the old ones. Worse, `serve` applies migrations by itself at start, and the owner's launch agent restarts it, so the first history rewrite would reach the live database before the backup and the trial on a copy.

There are six blockers, all in the contract the builders will receive:
- the plan contradicts R103, and two migrations share the number 07100;
- `serve` rewrites history on the owner's live data at start;
- no table says which names change, and the checks hard-code the old ones;
- every proposal row and its events must be rewritten, bodies included, not only pending ones;
- the package edges the step needs are forbidden today;
- `scope.request` for `propose` (R103) can never be approved through the current floor.

Twenty-one should-fix findings cover the trigger handling, atomicity, laundering of earlier tampering, fixtures, and the Join path's invariants. They also cover the workspace grant's recheck and revoke, request floods and oracles, and two leaks across workspaces (the access-request card and `event.read?full=true`). There are six nits.

- **Method.** Written during a CPU hold. Only documents and code at HEAD (0fa83fb) were read; nothing was built or run. **Every statement about behaviour is inferred, not run.**
- **Read against:** [owner-sync](owner-sync.md) (O1 to O12, BAT-D1 to BAT-D5); the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R106), in particular R95, R96, R98, R102 and R103; the [follow-up plan](slice-2b-followup-plan.md) and [results](slice-2b-followup-results.md); the [2c plan](slice-2c-plan.md); and the code named in each finding.
- **Ids.** PS-01 to PS-33. Plan references are to `docs/phase-2/proposals-step-plan.md`, by section and line. Examples use PA, PB and PC, lead and pat (humans), and coord-1 and impl-1 (agents).

| Id | Severity | Finding |
|---|---|---|
| PS-01 | blocker | The plan contradicts R103: two migrations numbered 07100, and the hand-run tool still described in seven places |
| PS-02 | blocker | `serve` applies 07100 by itself at start, so the launch agent rewrites live history before any backup or trial |
| PS-03 | blocker | No rename table; `audit verify`'s own SQL and readers name the old words; a recursive key rename would corrupt user text |
| PS-04 | should-fix | The actor JSON's `machine` key and `machine_token` value: a ruling, with its blast radius |
| PS-05 | blocker | Every proposal, in every state, and its events must be rewritten, bodies included |
| PS-06 | should-fix | Recomputing the chain launders earlier tampering: verify first, record old heads, prove determinism |
| PS-07 | should-fix | Triggers: drop only `event_no_update`, honour the `event_triggers` guard, never touch TRUNCATE |
| PS-08 | should-fix | One transaction, the stream heads inside it, and a failure-injection test |
| PS-09 | should-fix | Redacted events and untouched payloads must keep their bytes and hashes |
| PS-10 | should-fix | Idempotency records must not be deleted; old CLIs need a 426, not 404s |
| PS-11 | should-fix | No fixture exercises the proposal, grant or enrolment rewrite, and three upgrade tests' I1 assertions break |
| PS-12 | should-fix | The CLI's configuration file keys must keep their names, or the owner's agents lose their tokens |
| PS-13 | blocker | Package edges: `store/migrations` may import nothing, and `workspace` and `identity` would need each other |
| PS-14 | blocker | R103's `propose` via `scope.request` cannot be approved: the floor refuses it, and the plan still says "never propose" |
| PS-15 | should-fix | "Proposable only through `access.request`" has no mechanism |
| PS-16 | should-fix | Workspace grants: the grantor's operator recheck and the revoke check are vacuous |
| PS-17 | should-fix | The cascade removes every membership carrying the grant's id, so the grantor's must not carry it |
| PS-18 | should-fix | Join breaks the responsible-human invariant |
| PS-19 | should-fix | Join carries `decide`, `propose` and `provision` into a workspace whose admin never confirmed them |
| PS-20 | should-fix | Join's contract omits the token's workspace list and the "already a member" case |
| PS-21 | should-fix | Scope requests can flood Approve by withdraw and re-request |
| PS-22 | should-fix | `access.request` is an oracle for workspace keys and their proposal counts |
| PS-23 | should-fix | `canApprove`'s default lets a home workspace's admin read and deny a workspace proposal; `proposerGone` closes every access request |
| PS-24 | should-fix | R102's *Waiting for you* and *Pending* rows show a requester's other workspaces and responsible human |
| PS-25 | should-fix | `event.read?full=true` hands every member the whole request, bypassing `proposal_read_scope` |
| PS-26 | should-fix | A scope request lives in one workspace but needs the admins of all its connection's workspaces |
| PS-27 | should-fix | Contract drift against HEAD: names, the fixed interfaces, and 2c's upgrade plan |
| PS-28 | nit | An access request's outcome never reaches its agent |
| PS-29 | nit | `key_prefix`'s pattern and what a one-letter prefix allows |
| PS-30 | nit | BAT-D1's "each creation shows in Check" waits for 2c; the switch should say so |
| PS-31 | nit | A workspace proposal's line must not resolve its admin's handle for the proposer (r-24) |
| PS-32 | nit | `join.roles` against the new workspace's roles, and duplicate labels |
| PS-33 | nit | `baton migrate --plan` should say what 07100 rewrites; assert the lock order |

## 1. Migration 07100

### PS-01 · blocker · The plan contradicts R103: two migrations numbered 07100, and the hand-run tool still described

**Evidence.**
- R103 says one Go migration, 07100, does R98's rename.
- Plan section 3, line 79, gives the same number to `07100_proposal_origin.sql`. Goose cannot hold two migrations with one version. `register` panics on a duplicate Go version (`internal/store/migrations/migrations.go`), and `TestNoMigrationBelowReleased`'s `versions` fails on a SQL and Go pair sharing a number (`05_released_test.go`).
- The plan still describes the hand-run tool R103 replaced:
  - section 2, line 66: `scripts/oneoff/rename-machine-events`;
  - section 3, line 84: "no data is rewritten and no event is written (I1). R98 needs no migration";
  - section 7, line 176: `TestRenameToolChains`;
  - section 7, line 179: a fixture "passed through the rename tool", against R103's "the fixtures themselves stay as their pinned commits wrote them";
  - section 9, line 220: "run the rename tool on a copy";
  - section 10, line 228: B3 owns `scripts/` "with `oneoff/`" and "the rename tool and regenerated fixtures";
  - section 12, ruling 12 (line 276): "The rename tool re-hashes pending proposals".

B1 and B3 would get two incompatible instructions.

**Change.**
- Give the rename the first number, `07100_rename_connections.go`, and move the four column migrations to 07101 to 07104. The rename then runs before any column default refers to it.
- Strike every tool reference, including B3's `oneoff/` ownership. B1 owns the migration. B3 owns the fixture and the rehearsal.
- Restate section 3's I1 line as: "07101 to 07104 only add columns; 07100 writes no event and rewrites history once (R103), recorded in design.md's *Changes since approval*."
- Rename `TestRenameToolChains` to `TestRenameMigrationChains`. The polish fixture is taken unmodified.

### PS-02 · blocker · `serve` applies 07100 by itself at start, so the launch agent rewrites live history first

**Evidence.**
- `internal/app/app.go:98` opens the store without `SkipMigrate`, and `store.Open` runs `Migrate` (`internal/store/store.go`, `Open`). Every `baton serve` therefore applies pending migrations before it serves.
- Owner-sync's running note of 20:41: the server runs under launchd and "restarts itself if it stops", and "Upgrades stop and start it through launchd".
- So replacing the binary while the launch agent is loaded makes the next restart rewrite the owner's event log at once. That happens before the backup, the trial on a copy and `audit verify` that R98 and R103 require.

Earlier migrations only added columns, so this never mattered. 07100 is the first that rewrites history. This is R90's stop condition: a data-loss risk to the owner's live data.

**Change.**
- A migration may declare itself `Explicit`.
  - `serve` refuses to start while an explicit migration is pending. It exits non-zero with: "Migration 07100 rewrites the event history once. Back up, run it on a copy, then run `baton migrate --data DIR`, then `baton audit verify`."
  - `baton migrate` applies it.
- The README's upgrade section and B3's rehearsal begin by unloading the launch agent, and end by reloading it.
- Test `TestServeRefusesExplicitMigration`, with the guard `explicit_migration`.

### PS-03 · blocker · No rename table; the checks name the old words; a recursive rename would corrupt user text

**Evidence.** R103 says "renames the `machine.*` event types and payload keys". The old word is in far more places than `machine.*` events:

- **Event types:** `machine.added`, `.confirmed`, `.updated`, `.enrolled` and `.revoked` (`internal/identity/machine.go:313`, `451`, `566`, `645`, `816`, `895`; `grant.go:703`; `enrolment.go:1512`).
- **`object_type` `"machine"`**, which the chain hash covers (`store/event.go`, `HashFields`) and `event.read` returns (`api/feed.go`).
- **The `machine` key in events that are not `machine.*`:**
  - `session.started` (`identity/session.go:298`) and `session.ended` (`rows.go:314`);
  - `credential.issued` (`rows.go:364`);
  - `enrolment.approved` (`enrolment.go:1543`);
  - `grant.used` (`grant.go:712`);
  - `proposal.collected` (`proposal/collect.go:32`).
- **Other keys:** `machines_revoked` in `grant.revoked` (`grant.go:1138`).
- **Values that name operations or event types:**
  - `operation` in `proposal.created` and `proposal.approved`;
  - `result_type` (`"machine.added"`) in `proposal.approved` (`proposal/hook.go:32` to `43`);
  - `"operation": "provision.machine_add"` in `grant.used` (`grant.go:712`);
  - `kind: "machine_token"` in `credential.issued`.
- **Code that must change in the same commit**, or "chains verify and every check passes" fails on every upgraded database:
  - `identity/check.go:24` to `29` matches `e.type = 'machine.added'`, `'machine.enrolled'` and `'machine.revoked'`;
  - `check.go:76` matches `'%"machine":"' || m.id`;
  - `grant.go:1387` reads `str(u.p, "machine")`.

A generic recursive key rename is unsafe. `config.changed` payloads carry a workspace's whole config, whose maps are keyed by labels an admin types. Entry `fields`, decision options and answers hold user text. A key `machine` there must stay byte-identical, or the insert-only checks (`check/entries.go`, `check/decisions.go`) fail.

**Change.**
- The contract commit carries one table, `renames.go`: for each event type, every JSON path whose key or value changes, with old and new. Paths are absolute (`$.machine`, `$.was.scopes`), never "any depth".
- The table decides, with a stated reason:
  - whether `principal.created` events for agents become `agent.created`. **Recommended:** no. The event's object type is still `principal`, and humans use the same type;
  - whether `provision.machine_add` becomes `provision.connection_add`. **Recommended:** yes, with `ProvisionMachineAdd*` renamed in `api`.
- `TestNoOldNames` scans every event of every migrated fixture: type, object type, every listed path, and the actor (PS-04). It also greps the server code for the old literals in SQL and JSON tags.
- A fixture event whose user text and config keys contain `machine` stays byte-identical. Test `TestRenameLeavesUserText`.

### PS-04 · should-fix · The actor JSON's `machine` key and `machine_token` value: a ruling, with its blast radius

**Evidence.**
- `core/events.go:40` and `46` write `"machine"` into every agent event's actor JSON. Its `credential` value is `"machine_token"`.
- `check/verify.go:150` reads that key to compare with `actor_machine_id`.
- `api/common.go:127` exposes it as `json:"machine"`, and `feed/read.go:434` decodes the stored actor straight into `api.Actor`.

The plan does not say whether the actor is renamed.
- **If it is,** every event of every agent in every workspace stream is rehashed. The workspace heads move, so all three upgrade tests' "head moved in the upgrade" assertions fail (`internal/apitest/upgrade_test.go:434`, `713`, `958`).
- **If it is not,** `event.read` still says `machine`, against R98's "the API speaks the page's words".

**Change (ruling needed).** **Recommended:**
- the stored actor JSON stays as written, as storage, like `actor_machine_id` and the table names;
- `api.Actor` gains `connection`, and the feed maps the stored key and `machine_token` to `connection` and `connection_token` at the edge;
- `verify.go` keeps reading storage.

This keeps 07100 to the instance stream plus the streams holding proposal events. *Alternative:* rewrite the actor too, and restate PS-11's head assertions for every stream.

### PS-05 · blocker · Every proposal, in every state, and its events, bodies included

**Evidence.**
- Section 2, line 66 rewrites "each pending proposal's `operation`, `params` (adding `handle`) and `body_hash`".
- `proposal/what.go:67`: `decodeStored` returns an error for any operation it does not know. One non-pending row left as `machine.update` therefore makes `proposal.list` and `proposal.get` fail (a 500) for whoever can see it. That includes the Approve tab's history and R104's *Decided*-style views.
- `proposal/check.go:236`: `Replay` rebuilds every proposal from its `proposal.created` and compares `operation` and `body_hash` with the row, in every state. Rewriting rows without events, or the reverse, fails `audit verify`.
- The bodies change too:
  - `connection.add` takes the agent from the path (`/v1/agents/{handle}/connections`), so `MachineAddBody.Agent` (`api/machine.go:20`) leaves the body;
  - `agent.create` has no `kind` (`api/identity.go:173`).
  
  The stored `body`, the `proposal.created` payload's `body`, and `body_hash` must all change.
- `proposal.approved` names `operation` and `result_type`.

**Change.** 07100 rewrites every proposal row in every state, and with it:
- `operation`, `params` (adding `handle` from the connection's principal), `body` and `body_hash`;
- the matching fields of `proposal.created`;
- `operation` and `result_type` in `proposal.approved`;
- the key in `proposal.collected`.

Test `TestRenamedProposalHashMatches`: for each proposable operation, the migration's recomputed hash equals `core.ProposalHash` of the decoded new input. A pending, renamed proposal is then approved end to end on both engines.

### PS-06 · should-fix · Recomputing the chain launders earlier tampering

**Evidence.**
- 07100 recomputes `payload_hash`, `prev_hash` and `hash` from whatever rows it finds.
- An event edited in the database before the upgrade would then verify cleanly. The design's answer to a database writer is "detected" (design 18, I2), and after 07100 it would not be.
- R98 and R103 rely on "`audit verify` on the result", which cannot fail after a full recompute.
- No anchors exist in code yet (brief-coverage gap 21). The owner's backups (`demo-data.bak-2b`, `demo-data.bak-fu`), however, hold the old chains, and nothing would connect them to the new ones.

**Change.**
- 07100 first runs the chain checks of `check.Verifier` on every stream, reimplemented inside the migration or reached as PS-13 allows: gap-free sequence numbers, `prev_hash` links, payload hashes of unredacted events, chain hashes, the heads, and the actor columns. On any break it aborts, naming the stream and sequence number, and changes nothing.
- It records each stream's old and new head (sequence number, old hash, new hash) in a new table, `chain_rewrite`, written once by 07100 and checked by `audit verify`. *Alternative:* a final `history.rewritten` event on the instance stream.
- `TestRenameRefusesTamperedChain`: a fixture with one edited payload leaves the database byte for byte as it was.
- `TestRenameDeterministic`: two copies give byte-identical event tables. That is what makes the copy trial predict the live run, and what makes re-running on a restored backup safe.

### PS-07 · should-fix · Triggers: drop only `event_no_update`, honour the guard, never touch TRUNCATE

**Evidence.**
- `00004_event_append_only.go:22` returns early when the guard `event_triggers` is off. 07100 must not then fail on a missing trigger, nor create one: a guard-off run would otherwise get triggers back, and the guard case would stop failing.
- On PostgreSQL, re-running 00004's statements fails at `CREATE FUNCTION event_append_only()` (line 36), which already exists.
- The rename only updates rows. Dropping the DELETE trigger and the statement-level TRUNCATE trigger (line 42) opens more than it needs.

**Change.**
- 07100 drops and recreates only `event_no_update` (`DROP TRIGGER IF EXISTS`), and recreates it only when `eventTriggers` is on.
- On PostgreSQL it reuses the existing function, or uses `ALTER TABLE event DISABLE TRIGGER event_no_update` and then `ENABLE`, in the same transaction.
- `decision_answer`'s triggers (06003) are not touched: no answer row changes.
- Test, on both engines: after the upgrade, an UPDATE, a DELETE and (on PostgreSQL) a TRUNCATE of `event` are all refused, and `pg_trigger` lists all three triggers.

### PS-08 · should-fix · One transaction, the stream heads inside it, and a failure-injection test

**Evidence.**
- A Go migration registered through `register` runs through goose's `RunTx` (`migrations.go:62`), so goose records the version in the same transaction. That is atomic on both engines only if 07100 stays a single Go migration and never uses `-- +goose NO TRANSACTION`.
- R103's four steps do not mention the heads. `StreamHead` reads `instance.head_hash` and `workspace.head_hash` (`store/event.go`). If they are not rewritten in the same transaction, the next write links to a head that no longer exists, and `Verify` reports "head does not match".
- On PostgreSQL the writer pool sets `lock_timeout` to 5 s (`store.go`, `openPostgres`). Dropping or disabling a trigger takes an ACCESS EXCLUSIVE lock, which a read-only `baton audit verify` would block. That reader takes no instance lock.

**Change.**
- State in the contract: one Go migration, one transaction, with the heads updated in it.
- `TestRenameRollsBack`: a fixture event whose payload the migration cannot parse makes it fail. The test then asserts the old events and hashes, all three triggers, and goose's version 07003 are unchanged.
- The upgrade steps stop read-only verifiers before migrating.

### PS-09 · should-fix · Redacted events and untouched payloads keep their bytes and hashes

**Evidence.**
- `check/verify.go`: a redacted event keeps its original `payload_hash`, and a later `redaction.applied` must name it by that hash. Its payload is the marker, so it cannot be renamed or rehashed.
- Redaction arrives in slice 4, so no fixture holds one. The migration must handle one all the same.
- Re-encoding payloads the table does not touch risks changing their bytes, for example a large integer decoded without `UseNumber`.

**Change.**
- For a redacted event, 07100 renames only `type` and `object_type`, keeps `payload` and `payload_hash`, and recomputes `hash`.
- Any event no table row matches keeps its `payload` and `payload_hash` byte for byte; only `prev_hash` and `hash` change.
- Decode with `UseNumber`, and re-encode with `canon`.
- `TestRenameRedactedEvent` builds the redacted case from rows: a redacted `machine.added`, then its `redaction.applied`. After 07100 the event still verifies and is still named.

### PS-10 · should-fix · Idempotency records must stay; old CLIs need a 426

**Evidence.**
- `check/check.go:88`, "a keyed event without its idempotency record", requires every keyed event to keep its record. Deleting the old operations' records breaks `audit verify`.
- A record's `request_hash` covers the operation's name (`core/idempotency.go:71`), and `replay` compares `op` (line 97). After the rename, a retry under the new name meets `idempotency_key_reused` (422), naming the old operation and returning the old response shape. That is safe, since nothing applies twice, but it is unexplained.
- A CLI built before the rename can still start a session, then gets 404 for every `machine.*` call. `min_client_version` is checked only at `session.start` (`identity/session.go:46`).

**Change.**
- 07100 keeps every idempotency record. It rewrites `op` and `target` through the table and leaves `request_hash` alone. The contract documents that a retry across the upgrade gets 422 with the original result.
- 07100 raises `instance.min_client_version` to the step's version, which is not hashed, so an old CLI gets `426 client_too_old` naming the minimum.

### PS-11 · should-fix · No fixture exercises the proposal, grant or enrolment rewrite, and I1 assertions break

**Evidence.**
- `internal/apitest/testdata/` holds slice 1's, 2a's and 2b's fixtures only. No follow-up fixture exists, although R103 names one. 2c's plan (line 128) expected to make it, and this step now lands first.
- The 2b upgrade test asserts that `enrolment_request`, `proposal` and `provisioning_grant` are empty after the upgrade (`upgrade_test.go:967`). So none of the four fixtures R103 names holds a proposal, a grant use, an enrolment approval or a `proposal.collected`. PS-05's rewrite would go untested.
- `upgrade_test.go:434`, `713` and `958` fail if any workspace head moves. Proposal events live in workspace streams, and so does the actor JSON if PS-04 goes that way.

**Change.**
- `scripts/make-upgrade-fixture.sh --slice polish` takes the polish batch's confirmed commit unmodified. It adds a world with:
  - proposals of every proposable `machine.*` and `principal.create` operation in every state (pending, approved and stamped, denied, withdrawn, expired, collected);
  - connection grants used for connections and members, then revoked with cascade;
  - enrolment requests approved and denied;
  - a config whose labels include the word "machine" (PS-03).
- That fixture is the follow-up's for R103's purpose. 2c then takes its fixture from this step.
- The I1 assertions become:
  - no event is added;
  - every stream keeps its sequence number;
  - a stream with no matched event keeps its head hash;
  - a stream with matched events gets the head an independent oracle computes. The oracle is a few lines in the test applying the table to the fixture's rows.
- `TestRenameChangesOnlyNames`: for each event, every column outside the table's paths, plus `prev_hash`, `hash` and `payload_hash`, is unchanged.

### PS-12 · should-fix · The CLI's configuration file keys must keep their names

**Evidence.**
- `internal/cli/configdir.go:87` and `88` store `"machine"` and `"machine_token"` in each enrolled agent's configuration directory, on its own computer.
- The plan renames "the CLI and client tables" (line 66), and "no code reads old names" invites renaming these JSON tags.
- If they are renamed, every enrolled agent, the owner's included, finds no token after the upgrade and must enrol again.

**Change.**
- Declare the configuration file's keys internal, as table names are (R98: "Table and Go names stay internal").
- `TestConfigDirFromPolishStillStarts`: a configuration directory written at the polish commit starts a session after the upgrade.

### PS-13 · blocker · Package edges: `store/migrations` may import nothing, and `workspace` and `identity` would need each other

**Evidence.**
- `internal/app/importgraph_test.go:34` gives `store/migrations` `{}`; only `guard` is exempt.
  - 07100 needs canonical JSON and SHA-256, which `canon` provides.
  - It needs the chain hash's field list, which is `store.Event.HashFields`. `store` imports `store/migrations`, so importing `store` back would be a cycle.
  - It needs `check.Verifier` for PS-06, which imports `store`: a cycle again.
- `importgraph_test.go:57` (`betweenThem`) has no edge between `workspace` and `identity`.
  - `workspace.create`'s `join` calls `identity.Join` (section 2, line 39; section 10's fixed interface), which needs `workspace` → `identity`.
  - `provision.workspace_create`, a grant use in `identity`, needs workspace creation, which lives in `internal/workspace/create.go`. That needs `identity` → `workspace`, a cycle with the first edge.
- Section 10, line 241: "There are no new package edges".

**Change (coordinator placement).**
- Add `store/migrations` → `canon`.
- Move the chain field list into `store/migrations` (`ChainFields(e)`). `store.Event.HashFields` calls it, so one definition serves both. `TestChainHashGoldenVector` pins it.
- 07100 carries its own small chain check, which the guard case `rename_preverify` proves.
- Add `workspace` → `identity`, and put `provision.workspace_create` in `internal/workspace`. It calls exported `identity.UseWorkspaceGrant` and `identity.Join`.
- *Alternative:* two core hooks registered at `Provide`, as `UseProposals` is, with `internal/app` refusing to start without them.

## 2. The floor

### PS-14 · blocker · R103's `propose` via `scope.request` cannot be approved

**Evidence.**
- R103: "`scope.request` may also ask for `propose`".
- `proposal/floor.go:74`: `floorProblem` refuses, under the guard `proposal_machine_scopes`, any `machine.update` whose scopes add `propose` or `provision`. It runs at creation (`create.go:91`) and again at approval (`hook.go:139`). A stored `connection.update` with `scopes: held ∪ {propose}` is therefore refused `not_proposable` when the human approves it.
- The plan still says the opposite in five places:
  - section 2, line 54: `not_proposable` for `propose`, and `scopes` limited to read, write and decide;
  - section 4, line 106: "never `propose` or `provision`";
  - section 11, line 249: "Requests as a path to `propose`: refused";
  - ruling 7, line 271;
  - R82e and R95(a), revised, require a confirmation when `propose` is added, which the plan applies to `decide` only (line 57).

**Change.**
- `floorProblem` takes the proposal's `origin`:
  - `scope_request` may add read, write, decide and propose, never provision;
  - `proposal` keeps refusing both, as ruling 9 and r-17 require.
- `origin` is set by the server and never by `proposal.create`.
- `connection.update` requires R95(a)'s confirmation flag whenever `propose` is added. The scope-request card shows `propose`'s consequence text: "may propose admin changes, new agents and workspaces included, for a human to approve".
- Tests: `TestScopeRequestProposeApproved`; `TestProposalCannotGivePropose`, where a `proposal.create` of `connection.update` giving `propose` is still refused at creation and at approval; and `TestRequestOriginNotForgeable`. Guard: `scope_request_origin`.

### PS-15 · should-fix · "Proposable only through `access.request`" has no mechanism

**Evidence.**
- `registry/spec.go:79` to `86`: `Proposable` is one flag. `proposal.create` accepts any proposable operation (`create.go:53`), and core consumes an approval only for one (`core/proposal.go:199`).
- If `connection.join` is proposable, an agent with `propose` can call `proposal.create` of `connection.join` for any connection, including another agent's. If it is not, its approval never reaches the hook.

**Change.**
- `Spec` gains `RequestOnly`: approvable through the hook, but refused by `proposal.create` with `not_proposable`. `ProposableOperations` leaves it out.
- Test `TestJoinNotProposable`, covering the proposer's own connection and another agent's.

### PS-16 · should-fix · Workspace grants: the grantor's operator recheck and the revoke check are vacuous

**Evidence.**
- `identity/grant.go:477` (`commonLimits`) rechecks the grantor per workspace in `t.ws` (line 495). A workspace grant names no workspaces, so that loop does nothing. The operator flag is rechecked only for `newAgent` (line 504). Reused as it stands, a grantor who lost the operator flag keeps creating workspaces.
- `authorizeGrantRevoke` (line 1089) allows `t.cs.covers(t.g.Workspaces)`, and `covers` of an empty list is true (`identity/machine.go:109`). Today only `grantVisible` stops a stranger, through `sees` of an empty list being false. Any later widening of visibility, such as admins of the workspaces a grant made, would make every viewer able to revoke it.

**Change.**
- A `workspaces` grant's use checks, explicitly and under the instance lock: grantor not disabled, grantor an operator, `instance.workspace_grants` on, not revoked, not expired, `used_count < max_count`, and the key prefix.
- Revoking one needs its grantor or an operator, checked by name and never through `covers`.
- Tests: `TestWorkspaceGrantorLosesOperator` (guard `ws_grantor_recheck`) and `TestWorkspaceGrantRevokeNotCovers`.

### PS-17 · should-fix · The grantor's membership must not carry the grant's id

**Evidence.**
- `leftOf` (`grant.go:960`) selects every membership `WHERE m.grant_id = ?`, and the cascade removes each one.
- If `provision.workspace_create` stamps the grant's id on all the memberships it makes, the grantor's owner membership is among them. The cascade would remove it and leave the workspace without an admin, against plan ruling 5, "the workspaces stay, with the grantor as admin".
- `grantAudit` (`identity/check.go`) requires each `membership.grant_id` to have a `grant.used` naming `"agent"` and `"workspace"`.

**Change.**
- The contract says which rows get the grant's id: `workspace.grant_id` and the grantee's membership, never the grantor's.
- `grant.used` names `workspace` and, with `join`, `agent`, `roles_added` and `connection`.
- Removing the connection's listing never leaves it with no workspace. If it would, the cascade revokes the connection instead and ends its sessions.

### PS-18 · should-fix · Join breaks the responsible-human invariant

**Evidence.**
- `connection.add` requires the responsible human to be a member of every workspace the connection lists (`identity/machine.go:258` to `285`). That human confirms the connection and is told of its refusals.
- Join adds a workspace without checking this:
  - a workspace proposal's `join` gives a new workspace whose only member is its admin;
  - `access.request` targets a workspace the responsible human may not be in.
- The responsible human would then be told of refusals in a workspace they cannot see.

**Change.**
- `identity.Join` refuses `invalid_reference` unless the connection's responsible human is a member of the target workspace.
- For a new workspace, that means the responsible human must be its admin. The card says so ("pat, responsible for box-k, is not PB's admin: approving without `join`").
- Test `TestJoinKeepsResponsibleMember`.

### PS-19 · should-fix · Join carries powerful scopes into a workspace whose admin never confirmed them

**Evidence.**
- A connection's scopes apply in every workspace it lists. When PB's admin approves "impl-1 joins PB as implementer", `decide`, `propose` and `provision`, given by PA's admin, start applying in PB.
- R95(a), revised, makes adding those powers a confirmed act. Section 6's access-request card (line 147) shows the role and the connection, not the scopes that come with them.

**Change.**
- The access-request and workspace-proposal cards list the scopes that come along as consequence text, for example "box-a holds decide and propose; they apply in PB too".
- `connection.join` requires the R95(a) confirmation flag when those scopes include `decide`, `propose` or `provision`. `ProposalBody()` leaves the flag out, as it does for scope requests.
- Test `TestJoinNeedsConfirmationForPowers`.

### PS-20 · should-fix · Join's contract omits the token's workspace list and the "already a member" case

**Evidence.**
- Tokens carry their own workspace list. `machine.update` rewrites the credential's scopes (`identity/machine.go:556`), and a partial revoke rewrites its workspaces (line 871).
- Section 10's `identity.Join` comment names only the membership, the connection's workspace and `widened_at`. Without the credential row, the next session never reaches PB, and `TestJoinAtNextSession` would fail for a reason the contract does not state.
- The plan is silent when the agent is already a member of PB through another connection: is the membership kept, or are its roles changed?

**Change.**
- `Join` also rewrites the connection token's `workspaces`.
- An existing membership is kept as it is: no access or role change, and only the connection's listing is added. The card says "impl-1 is already PB's implementer; box-a gains PB".
- Tests for both.

### PS-21 · should-fix · Scope requests can flood Approve by withdraw and re-request

**Evidence.**
- Section 2, line 54 allows one pending scope request per connection, with no daily cap. Line 59 lets the agent withdraw one.
- A loop of request, withdraw and request again makes a new key each time. Each new key toasts once (section 6, line 155) and writes two events.
- A denied request can be filed again at once.
- With R103, `propose` is now worth asking for repeatedly.

**Change.**
- Five scope requests per connection per day, counting withdrawn and denied ones, as `access.request` does (line 55). Twenty per agent per day across its connections.
- A withdrawn request's key is removed from the toast's record.
- Tests: `TestScopeRequestThrottle` (guard `scope_throttle`) and a soak case.

### PS-22 · should-fix · `access.request` is an oracle for workspace keys and their proposal counts

**Evidence.**
- Section 2, line 55 stores the request as a proposal in the target workspace and acknowledges with its key. `request_pending` names that key too.
- A request naming an unknown key cannot be stored, so it must be answered differently. An agent can therefore list the server's workspace keys.
- Each acknowledgement's number (PB-P57) shows how busy a workspace the agent cannot see is.
- Plan r-24 asks that handles and keys answer alike (line 37).

**Change.**
- `access.request` answers 202 alike for any well-formed key. Its acknowledgement carries an opaque request id, never the proposal key. Requests naming unknown keys count against the daily limit and are recorded as security events.
- `request_pending` names the opaque id.
- The budget stays at 200 bytes.
- Test `TestAccessRequestAlike`.

### PS-23 · should-fix · `canApprove`'s default and `proposerGone`'s membership test

**Evidence.**
- `proposal/read.go:90` and `92`: `canApprove` falls back to `admin(r.WS)`. A workspace proposal lives in a proposer's workspace (section 2, line 33), so PA's admin can read it and, through `mayReadAndDeny`, deny it. The plan says only that `canApprove` "gains the operator case" (line 38).
- `proposal/what.go:345`: `proposerGone` treats a proposer who is not a member of `r.WS` as gone. An access request lives in a workspace its proposer is by definition not in, so it would always read "proposer gone". Section 4, line 108 changes the test for requests but does not say to drop the membership part.

**Change.**
- `canApprove`: `workspace.create` is operator-only; `connection.join` is an admin of the target workspace, or an operator.
- `proposerGone` for requests: the proposer is disabled, the connection is revoked or expired, or (for a scope request) the connection no longer lists the request's workspace, or (for an access request) it already lists the target. Membership is not tested.
- Tests: `TestWorkspaceProposalHomeAdminCannotDeny` and `TestAccessRequestNotGone`.

## 3. R102's *Waiting for you* and leaks across workspaces

### PS-24 · should-fix · *Waiting for you* and *Pending* rows show a requester's other workspaces and responsible human

**Evidence.**
- R102 puts access requests in Team's *Waiting for you*. An agent's row "expands to its connections: where it runs, its workspaces, its permissions … how it came in", and the *Pending* chip lists pending agents.
- PB's admin, who may be in none of PA or PC, would see an outside agent's other workspace keys and names, and its responsible human's handle.
- R83a: Check rows never cross workspaces, and security events show only agents the human is responsible for in workspaces they share.

**Change.**
- For a viewer who is not an operator, an access-request card and a pending agent's row show: the agent, its connection's host label, the role asked for, the reason, the scopes that come along (PS-19), and "listed in 2 workspaces you are not in". Keys, names and the responsible human are shown only where the viewer shares that workspace.
- The critics walk this as PB's admin. Vitest `ui_request_no_leak`; Go test `TestAccessRequestViewNoLeak`.

### PS-25 · should-fix · `event.read?full=true` hands every member the whole request

**Evidence.**
- `proposal.created`'s payload is the proposal whole, with its `reason` (`proposal/create.go`, `createdPayload`).
- `feed/read.go:437` returns any payload with `full=true`, to anyone who passes `inScope` (`feed/scope.go`), which only requires membership.
- The full actor carries the requester's `responsible` handle, model and harness (`core/events.go`, `ActorJSON`).
- So PB's viewers and agents read what `proposal_read_scope` keeps from them: an outsider's access request, and every scope request in their workspace.
- This gap predates the step, but the step puts outsiders' requests into PB's stream.

**Change.**
- The feed leaves out `data`, and keeps the actor compact, for events of object type `proposal`. The exceptions are a caller who passes `mayReadAndDeny`, and the proposer.
- Test `TestFeedHidesProposalPayloads`, with the guard `feed_proposal_scope`.

### PS-26 · should-fix · A scope request lives in one workspace but needs the admins of all its connection's workspaces

**Evidence.**
- Section 2, line 54 stores a scope request in "one [workspace] the token lists, the first by key when absent".
- `canApprove` for a connection's update needs an admin of every workspace the connection lists, or an operator (`proposal/read.go:72` to `83`).
- With R96, connections listing PA and PB will be common. PA's admin cannot approve such a request, and nothing tells the agent or PB's admin.
- With the switcher on PB, *Waiting for you* filtered by the request's home workspace hides it.
- The feed bus reloads only when PA's feed is open (section 6, line 156).

**Change.**
- The request's acknowledgement and `fix_call` carry `who_can`: the admins of every listed workspace, or an operator.
- *Waiting for you* filters scope requests by "concerns this workspace", meaning the connection lists it.
- Test `TestScopeRequestWhoCan`.

## 4. Contract drift against HEAD

### PS-27 · should-fix · Names, the fixed interfaces, and 2c's upgrade plan

**Evidence.** The plan was written at 48cff9f. Thirteen commits have landed since, all documents plus polish round 0, and the following points do not match the code:
- **`decodeStored`, `canApprove`, `whoCanApprove` and `whatLine`** (`proposal/what.go`, `read.go`) switch on operation names. Each must gain `workspace.create`, `connection.join`, `agent.create` and the `connection.*` names, with no old name left (PS-05).
- **`api.ProposableOperations`** is a constant string (`api/proposal.go:14`). It must lose `connection.join` (PS-15).
- **Hash-chain readers.** The identity checks and the grant audit (PS-03), `actorAgrees` (PS-04), and `GrantUse.Machine` (`grant.go:1387`) must change in B1's contract commit, not later, or every builder's `check-all` fails on the fixtures.
- **`Consume`** (`hook.go:98`) requires the approver to be a member of the proposal's workspace, or an operator for an instance operation. It holds for `connection.join` only because the request lives in the target workspace. The contract should say so.
- **2c's plan** (line 128) expects `TestUpgradeFromFollowupWorld`, with `migrate --plan` listing 08000 to 08006. After this step it lists 07100 to 07104 first, and its fixture comes from this step.
- **The plan's section 10 fixed interfaces** leave out the credential row (PS-20), the origin parameter of `floorProblem` (PS-14), and `Spec.RequestOnly` (PS-15).

**Change.** B1's contract commit reconciles each point and lists it. 2c's plan gets a one-line note that its upgrade fixture and `--plan` list follow this step.

## 5. Nits

### PS-28 · nit · An access request's outcome never reaches its agent

**Evidence.** The agent cannot read the target workspace's proposals (`read.go:255`). An approval shows up only through the restart notice; a denial and its reason show up nowhere.

**Change.** `Baton-Notice` also carries "access to PB denied: <reason>" once. Slice 3's notices take it over.

### PS-29 · nit · `key_prefix`'s pattern and a one-letter prefix

**Evidence.** Section 2, line 46 says only "1 to 6 characters".

**Change.**
- Pattern `^[A-Z][A-Z0-9]{0,5}$`, with keys starting with it and longer than it.
- The grant form warns that a one-letter prefix allows most keys.

### PS-30 · nit · BAT-D1's "each creation shows in Check" waits for 2c

**Evidence.** BAT-D1 B promises that each creation shows in Check. Section 1, line 24 defers that to 2c.

**Change.** Until 2c, the switch's helper text says: "Each workspace an agent creates is listed under its grant; Check shows them from the next step."

### PS-31 · nit · A workspace proposal's line must not resolve its admin's handle for the proposer

**Evidence.**
- The proposer reads its own proposal (`read.go`, `getProposal`).
- If `whatLine` resolves the admin, for example its display name or kind, the proposer learns whether a handle exists, against line 37's r-24.

**Change.** For the proposer, the line shows the handle as typed. The facts on the operator's card stay operator-only.

### PS-32 · nit · `join.roles` against the new workspace's roles, and duplicates

**Evidence.** Section 2, line 37 says only "1 to 5 roles, never `owner`".

**Change.** The roles must be unique labels the new workspace's Basic config knows. They are rechecked at approval and at each grant use.

### PS-33 · nit · `migrate --plan` should say what 07100 rewrites; assert the lock order

**Evidence.**
- Line 119 infers the lock order from `lockWorkspaces`.
- `baton migrate --plan` lists versions only (`internal/cli/migrate.go`).

**Change.**
- `--plan` prints "07100 rewrites N events in M streams and K proposals", so the owner's copy trial shows the scale.
- A test asserts that the new workspace's id is above every locked id, on both engines.
