# Proposals step build plan

**Summary.** Agents ask, and a human on the web still decides (BAT-D1 answer B; R95(b); R96):
- an agent with `propose` prepares a workspace, which an operator approves unchanged in one step;
- an operator may grant a named agent a bounded, opt-in right to create workspaces, staying their admin;
- any agent session may ask for permissions on its own connection (`scope.request`) or to join a workspace (`access.request`), without `propose`.

Requests show under *Approve* (2c's Needs me, `/decide` and Team's *Waiting for you* read one source), in the app-bar count and in a toast. An approved agent is told to restart its session. R98's rename is no longer part of this step: it is the [rename step](rename-step-plan.md), built first (R109b), and this step is built against its names. Three builders: server; UI; CLI and integration.

- **Status:** proposed on 2026-10-13 under the owner's authority (BAT-D1, R95(b), R96, R98). Built after the polish batch, the rename step and slice 2c, re-anchored on 2c's confirmed commit (R56, R83f, R109b; R119 put 2c first, since the owner needs its *Needs me*).
- **Inputs:**
  - design 3 and 6;
  - the [follow-up plan](slice-2b-followup-plan.md) and [results](slice-2b-followup-results.md);
  - the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R82, R83d, R84, R88 and R90 to R98;
  - the code at 48cff9f.
- **Names:** R98's and R113's, as the [rename step](rename-step-plan.md) builds them: `connection.*` under `/v1/agents/{handle}/connections/{id}`, `connection.list` at `GET /v1/connections`, `agent.*` for agents and `person.*` for people. Tables, columns and Go names are renamed too (R113a). Its section 2 is the full map, and its six words (2.0b: person, agent, connection, member, actor, operator) are this plan's. ~~Table and Go names stay internal.~~ Struck by R113.
- **Nothing was run** during the CPU hold. Every statement about behaviour is **inferred from code, not run**.

## 1. Scope

| In this step | Left for later |
|---|---|
| **1** `workspace.create` proposable, with an optional `join` | Archiving workspaces: no archive state exists (ruling 5) |
| **2** Workspace grants: an instance switch (off by default), a ceiling, and `provision.workspace_create` | — (2c is built first: its *Check* reads `grant.used`, which covers workspace grant uses) |
| **3** `scope.request`; `access.request` with `connection.join` (R96); a `fix_call` on `scope_missing`; the restart notice | **Slice 3:** the notice becomes one of its notices |
| **4** UI: the workspace and request cards, the grant form, the toast | **Slice 5:** MCP tools |
| **5** — (R98's rename and its fixture moved to the [rename step](rename-step-plan.md), R109b; under R113 it edits the migrations in place and converts our data once with a one-off tool) | — |

## 2. Operations

Common refusals are not repeated. New codes go into B, and every 403 carries `who_can`.

**Workspace proposals** use the follow-up's machinery. The proposal lives in one of the proposer's workspaces, as for any instance operation.

| Operation | Rules | Further refusals | Events |
|---|---|---|---|
| `proposal.create`, `operation: workspace.create` | Body: `key`, `name`, `admin`, and an optional `join` (`connection`, `roles`):<ul><li>`join.connection` must be the proposer's session connection (R82a), with access `agent` and 1 to 5 roles, never `owner`;</li><li>`admin` may not be the proposer, nor an agent it shares a workspace with;</li><li>other handles and taken keys answer alike (r-24), and are settled at approval.</li></ul> | `not_proposable` | `proposal.created` |
| **Approval:** `workspace.create` with `"proposal"` | <ul><li>The spec is unchanged (web, operator). `canApprove` and `whoCanApprove` gain the operator case.</li><li>Its own Rules refuse a taken key, and an agent, disabled or unknown admin.</li><li>`floorProblem` rechecks `join`, which then adds the member and the connection's workspace in the same command (`identity.Join`).</li></ul> | `proposal_mismatch`, `request_closed`, `not_proposable`, `invalid_reference` | `workspace.created`, `config.changed`, `member.added`, `connection.updated`, `proposal.approved`; all stamped (R82g) |
| `workspace.create`, sent directly | Gains `join`, which the operator may use for any agent's connection | `invalid_reference` | As above |

**Workspace grants** (instance stream) reuse `provisioning_grant`; `grant.list`, `.get` and `.revoke`; the use count; expiry; the grantor recheck; and `grant.used`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `instance.get`, `.update` | `GET`, `PATCH /v1/instance` | Web, operator, floor, versioned. `workspace_grants` is false by default. Not proposable | — | `instance.updated` |
| `grant.create_workspaces` | `POST /v1/grants/workspaces` | Web, operator, floor, with the switch on. Fields:<ul><li>`grantee`: an agent;</li><li>`max_count`: 1 to 10;</li><li>`expires_in_days`: 1 to 30;</li><li>optional `key_prefix`: 1 to 6 characters;</li><li>optional `roles` for `join`, never `owner`.</li></ul>No admin field | `grants_disabled`, `invalid_reference` | `grant.created` (`kind: workspaces`) |
| `provision.workspace_create` | `POST /v1/provision/workspaces` | An agent session with `provision`; key required. Body: `grant`, `key`, `name`, and an optional `join` (own connection only).<ul><li>The admin is the grantor, with role owner.</li><li>Each use rechecks that the grantor is still an operator and not disabled, the switch, and every limit.</li><li>It never makes the agent an admin or an operator.</li></ul> | `grant_exceeded` (each limit), `grants_disabled`, `invalid_reference` | `workspace.created` (`grant`), `config.changed`, `member.added`, `connection.updated`, `grant.used` |
| `grant.revoke` (changed) | As before | The grantor or any operator. `cascade` (ticked by default) removes the grantee's membership, and its connection's listing, from each workspace made. The workspaces stay, with the grantor as admin | — | `grant.revoked` or `.cascaded`, `member.removed`, `connection.updated`, `session.ended` |

**Requests** come from agent sessions only and need no scope. Each one writes an inert proposal.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `scope.request` | `POST /v1/scope-requests` | Key required.<ul><li>`scopes`: 1 to 3 of read, write and decide (slice 3 adds `claim`).</li><li>`reason`: 1 to 1,000 characters, plain.</li><li>`workspace`: optional; one the token lists, the first by key when absent.</li></ul>There is no connection field: the connection comes from the credential. It locks the instance, then the workspace, and stores a `connection.update` proposal (origin `scope_request`; body `{expected_version, scopes: held ∪ asked}`). One may be pending per connection | `not_proposable` (`propose`, `provision`), `already_held` (422), `request_pending` (409, naming its key) | `proposal.created` (`origin`) |
| `access.request` (R96) | `POST /v1/access-requests` | `workspace` (one the token does not list), `roles` (1 to 5, never `owner`), `reason`. It stores a `connection.join` proposal in that workspace, so its admins see it. One may be pending per connection and workspace; 5 per connection per day | `request_pending`, `rate_limited`, `not_proposable` | `proposal.created` |
| `connection.join` (new) | `POST /v1/agents/{handle}/connections/{id}/join` | Web, floor; an admin of `workspace`, or an operator. Proposable only through `access.request`. Body: `workspace`, `roles`, `expected_version`. Adds the membership (access `agent`) and the connection's workspace in one command | `invalid_reference` | `member.added`, `connection.updated` |
| **Approval** | `connection.update` or `.join` with `"proposal"` | Floor, as for any proposal. `ProposalBody()` leaves out R95(a)'s confirmation flag, as it leaves out `proposal`; the card's *Approve* sends it | As for proposals | Their own, and `proposal.approved` |

A scope request can be withdrawn. An access request cannot, since its agent does not see that workspace: it expires, or a human denies it.

**Changed responses:**
- **`scope_missing`** gains a `fix_call` for agent sessions when the scope may be requested, sendable as is. For example: `POST /v1/scope-requests {"scopes":["decide"],"reason":"decision.answer needs decide","workspace":"PA"}`.
- **The restart notice (R82d).** Identification compares the connection's `widened_at` with the session's start. Until a new session starts, every response carries `Baton-Notice: restart_session; decide added to box-k; start a new session to use it`. The CLI prints it to stderr.
- **Security events** add requests refused as `not_proposable`, and repeated `request_pending`.
- **Needs me (2c, built first; R119).** Scope and access requests join 2c's *Approve* source as request rows, so they show in Needs me, on `/decide` and in Team's *Waiting for you*, which lists only request rows, and count once (R83d). Each one's card is its whole detail (R53), so they may join `/decide`'s *Approve in a batch*, as enrolment requests and proposals do; a ticket's approval wait never does (2c plan, ruling 27). The new security events and workspace grant uses join 2c's *Check* for the responsible human, scoped to their memberships. `proposal.approved` and `.denied` of a request carry the requesting agent as audience in 2c's `event_audience`, so its `baton wait` wakes and the restart notice follows (2c plan, ruling 26).

**R98's rename is the rename step's** ([rename-step-plan.md](rename-step-plan.md), R109b). It renames operations, routes, event types, payload keys, `api.ProposableOperations`, the CLI and client tables and `PROPOSAL_ROUTES`, with no aliases. Under R113 it also renames the tables and columns, by editing the migrations in place, and converts our existing data, every proposal included, once, with a one-off tool that is never part of Baton. This step's operations are born with those names. The rename step also adds R95(a)'s `confirm` flag to `connection.add` and `connection.update` (its section 6.2), which `scope.request` approvals (PS-14) and `connection.join` (PS-19) use.

## 3. Data model and migrations

| Table (internal name) | New columns | Index |
|---|---|---|
| `proposal` | `origin` (`proposal`, `scope_request` or `access_request`; default `proposal`); `connection_id` (the request's connection), beside the existing `proposed_connection_id` | (`connection_id`, `origin`, `state`) |
| `provisioning_grant` | `kind` (`connections` or `workspaces`; default `connections`, R98's word, since the value is visible in the API); `key_prefix` | — |
| `workspace` | `grant_id` | (`grant_id`) |
| `instance` | `workspace_grants` (default 0); `settings_version` (default 1) | — |
| `connection` | `widened_at` | — |

**Migrations** (R119; 2c plan, ruling 16):
- `08100_proposal_origin.sql`;
- `08101_workspace_grant.sql`;
- `08102_instance_settings.sql`;
- `08103_connection_widened.sql`.

08100 to 08103 only add columns with defaults: they rewrite no data and write no event (I1). The rename step converted our existing data once with a one-off tool, and edited the migrations in place (R113). It pins all 18 files, 00001 to 07003, with `lastReleased` 7003, at its confirmation; 2c pins 08000 to 08007, with `lastReleased` 8007, at its own. So this step's contract finds them all pinned. The range is above 2c's, because the release guard refuses numbers below the last released one (ruling 1). The find step, which comes next, moves to 08200 onward.

**Checks.** Rows replay their events. `audit verify` adds two checks:
- every `workspace.grant_id` has its `grant.used`;
- every approved request's connection change names its proposal.

**One pending request per connection** is checked in Rules, under the instance lock that every request takes first (A4). So two requests from two workspaces are serialised, and an expired row does not block, because the check reads `expires_at`.

## 4. Guards and authority

**The floor holds:** each grant of authority is a human's web command, per request or ahead of time, and never comes through a token.

| Path | Actor | Why the floor holds | Test · guard |
|---|---|---|---|
| Propose a workspace | Session with `propose` | It writes the proposal only | `TestProposalChangesNothing`, extended · `proposal_inert` |
| Approve it | Operator, web | The approval is `workspace.create` itself. Before the proposal is read (stage 7), an agent gets `human_only` and a non-operator `access_required`. The hash covers key, name, admin and join | `TestWorkspaceProposalNeedsOperator` · `ws_proposal_operator` |
| A human admin | — | Checked at approval by the operation's Rules and by `floorProblem`. Proposal time checks only what the proposer sees | `TestWorkspaceProposalAdminHuman` · `ws_admin_human` |
| No operator flag; no agent admin | — | The body's fields are pinned. `join` gives access `agent`, never the role `owner` | `TestWorkspaceBodyPinned` · `ws_body_pinned`; `TestJoinNeverAdmin` · `join_agent_only` |
| The proposer joins | — | Only as the body says, only its own session connection, and only from its next session | `TestJoinSelfOnly` · `join_self`; `TestJoinAtNextSession` · `join_next_session` |
| Turn grants on | Operator, web | Floor, not proposable; off when absent | `TestWorkspaceGrantsOffByDefault` · `ws_grants_default_off` |
| Grant | Operator, web | Floor. The ceiling has no admin, scope or operator field | `TestWorkspaceGrantCeiling` · `ws_grant_ceiling` |
| Use a grant | Agent with `provision` | A separate operation: the grantor's authority, narrowed and rechecked at each use. The admin is always the grantor | `TestWorkspaceGrantAdminIsGrantor` · `ws_grant_admin`; `TestWorkspaceGrantorRechecked` · `ws_grantor_recheck`; `TestGrantNoChain`, extended · `grant_no_chain` |
| Ask for permissions | Any agent session | A proposal for its own connection, never `propose` or `provision`. Approval is `connection.update` on the web, by an admin of every workspace it lists or by an operator | `TestScopeRequestInert` · `scope_request_inert`; `TestScopeRequestOwnConnection` · `scope_request_own`; `TestScopeRequestFloor` · `scope_request_floor` |
| Ask to join | Any agent session | As above; approval is `connection.join`, by the target workspace's admin | `TestAccessRequestApprover` · `access_approver` |
| Still approvable | — | `proposerGone` keeps the `propose` test for proposals. A request is gone when its proposer is disabled, or its connection is revoked or expired | `TestRequestNotGoneWithoutPropose` · `request_gone` |
| All | — | `TestFloorSetOnlyGrows` derives the three new floor operations. Slice 1's wrong-credential test covers each new operation | `floor_pinned` |

**R82 stays intact:**
- (a) `join` and requests name only the caller's own connection;
- (b) only a human turns the switch on;
- (c) a workspace grant gives no scope;
- (d) the notice covers widening, and narrowing is unchanged;
- (e) a requested `decide` reads as consequence text, confirmed by the single *Approve* (R95(a));
- (g) core stamps the events.

**Locks:** the instance, then the proposal's workspace after Load, then the new workspace in Apply. The new id is the highest, so A4's order holds. `TestWorkspaceCreateLockOrder` asserts it on both engines: the new workspace's id is above every id the command has locked (PS-33's second change; the rename step carries its first, `--plan`'s note).

## 5. Budgets

Golden tests at the write limits (R14):

| Response | Budget |
|---|---|
| New acknowledgements | 200 bytes |
| `scope_missing` with `fix_call` | 1.5 KB, of which the fix call at most 300 bytes |
| `Baton-Notice` | One header, 200 bytes |
| Grant and proposal rows | 360 bytes; pages of 20 or 8 KB |
| Workspace proposal card | 8 KB. Never cut: key, name, admin and its facts, join, proposer, state |
| Toast | 120 characters; the action is never cut |

R84d's shared budgets are measured at the contract and do not change.

## 6. UI

Everything comes from the kit, in both themes, at 1280×800 and 390×844, in R97's words.

- **The workspace proposal card** extends `ProposalCard` and `PROPOSAL_ROUTES` ("Create a workspace").
  - Heading: "Create PB · Project B, with lead as admin".
  - Fields: key, name, admin, and either "coord-1 joins as coordinator; connection box-k gains PB" or "The proposer does not join".
  - Operator-only facts from `proposal.get` (`key_in_use`, `admin_kind`, `admin_disabled`) appear in one warning box.
  - One primary *Approve*, in the docked Send bar with undo and *Send now* (R91, R92); *Deny…* is secondary.
- **The request cards** use the same card, worded for each request:
  - "Permission request: impl-1 asks for decide on box-k", with the reason, each permission's helper text, and R95(a)'s consequence text;
  - "Access request: impl-1 asks to join PB as implementer from box-k".
- **Workspace grants** live on `/admin/workspaces`, for operators only:
  - the switch (`SettingSwitch`);
  - *Grant…*, a `Dialog` with the agent picker, count, days, prefix and join roles, and the line "You will be the admin of each workspace it creates";
  - the live grants, with each use linked;
  - *Revoke…*, with a reason and "Also remove the agent from what it made" ticked.
- **The toast** ("impl-1 asks for decide on box-k · Review").
  - The kit's `Toast` gains an optional `action`. A toast with an action lasts 15 s, pauses while focused or hovered, and can be dismissed.
  - The source is 2c's *Approve* queue. 2c's app bar reads only counts (`needs.get?fields=counts`); when its *Approve* count rises, the bar reads the queue, and a new key toasts once. Keys are recorded in `sessionStorage`, so nothing toasts on page load.
  - The board, ticket and Decide feeds publish to `lib/feedBus`. A `proposal.created` reloads the queue at once where its workspace's feed is open; elsewhere, the app bar's 15-second counts read finds it, as the queue's read did (2c plan, ruling 21).
  - No long-poll is added: A13 allows 4 per credential, shared by every tab. Where Needs me is open, its `event.list` long-poll (2c) brings the request at once.
- **The count** is 2c's Needs me count, which already counts the *Approve* queue (R83d); requests join it.
- **Critics** use the polish batch's lenses:
  - R92 on every new card;
  - the workflows lens walks three named tasks: approve an agent's workspace; grant an agent two workspaces, then revoke the grant; see a permission request's toast and approve it;
  - axe checks, the phone size, and both themes.
  
  Screenshots cover pending, stale, proposer gone, key in use, approved, denied, the grant form, a used-up grant, and the toast.

## 7. Tests

Every database test runs on both engines and fails with its guard off. Section 4 lists the floor cases.

| Area | Test · guard |
|---|---|
| Workspace proposals | <ul><li>`TestWorkspaceProposalApproved` (stamped) · `proposal_stamp`</li><li>`TestWorkspaceProposalKeysAlike` · `ws_proposal_alike`</li><li>`TestWorkspaceProposalRace` (one key; one wins) · `proposal_once`</li><li>`TestWorkspaceProposalCard` (operator-only facts) · `ws_card_facts`</li><li>`TestWorkspaceCreateLockOrder` (section 4's lock order, PS-33) · no guard</li></ul> |
| Grants | <ul><li>`TestWorkspaceGrantCount` (racing) · `grant_count`</li><li>`TestWorkspaceGrantExpires` · `grant_expiry`</li><li>`TestWorkspaceGrantPrefix` · `ws_grant_prefix`</li><li>`TestWorkspaceGrantRevokeKeeps` · `ws_grant_cascade`</li><li>`TestWorkspaceGrantUseRecorded` · `ws_grant_audit`</li><li>`TestInstanceUpdateFloor` · `instance_floor`</li></ul> |
| Requests | <ul><li>`TestScopeRequestOnePending` (racing, from two workspaces) · `scope_request_one`</li><li>`TestScopeRequestWithoutPropose` · `scope_request_any_session`</li><li>`TestScopeRequestStale` · `proposal_version`</li><li>`TestAccessRequestJoinsBoth` · `access_join_both`</li><li>`TestAccessRequestThrottle` · `access_throttle`</li></ul> |
| Fix call and notice | <ul><li>`TestScopeMissingFixCall` (sent as is, it files the request) · `scope_fix_call`</li><li>`TestRestartNotice` · `restart_notice`</li></ul> |
| Sizes · Vitest | <ul><li>`TestProposalsStepGoldenSizes` · `ps_fit`</li><li>`ui_toast_once`</li><li>`ui_feed_bus`</li><li>`ui_ws_grant_form`</li></ul> |

**Upgrade.** `TestUpgradeFrom2cWorld`, on both engines, starts from a fixture taken at 2c's confirmed commit (`make-upgrade-fixture.sh --commit <2c-confirmed> --demo slice-2c.sh`), unmodified. It checks that:
- 08100 to 08103 apply with no event;
- the chains verify;
- the switch reads off;
- a scope request works end to end.

`TestNoOldNames` (the rename step's tree scan in `tools/namescan/`, which names no word and which every later step runs) and the converted follow-up fixture are the [rename step's](rename-step-plan.md). Its tool's tests are deleted with the tool at its cutover (R114c).

**Playwright** (ruling 2):
- `92-workspace-proposal`;
- `93-workspace-grant`;
- `94-scope-request-toast`: lead's open board shows the toast within 3 s;
- `95-access-request`;
- `96-approve-cards-phone`.

**Soak:** racing requests, approvals and grant uses at the limit.

## 8. The demo

`demo/proposals-step.sh [--engine sqlite|postgres] [--keep]` sets up two people and two agents:
- `lead`, an operator;
- `pat`, PA's admin;
- `coord-1`, on box-k with read, write, propose and provision;
- `impl-1`, on box-a with read and write.

| Step | Action | Asserts |
|---|---|---|
| 1 | `coord-1` proposes PB (admin `lead`, join coordinator), then admin `coord-1`, then joining box-a | PA-P1; `not_proposable` twice |
| 2 | `pat`, then `lead`, approve PA-P1 | `access_required`; then PB, `lead` owner, `coord-1` coordinator, events naming PA-P1, a notice on coord-1's next call |
| 3 | `coord-1` provisions; `lead` turns grants on and grants 2 uses, 7 days, prefix `PX`; `coord-1` creates PXA, QB, PXB, PXC | `grants_disabled`; 201; `grant_exceeded` (prefix); 201; `grant_exceeded` (count) |
| 4 | `lead` revokes with cascade | `coord-1` removed from both; both stay, `lead` admin; 2 uses |
| 5 | `impl-1` answers a `technical` decision; sends the `fix_call` twice; asks for `provision` | `scope_missing` with `fix_call`; PA-P2; `request_pending`; `not_proposable` |
| 6 | `lead` approves PA-P2; `impl-1` calls, restarts and answers | The notice, then none; 201 |
| 7 | `impl-1` asks to join PB; `lead` approves | PB-P1; member; box-a lists PB |
| 8 | `audit verify` | "demo passed" |

## 9. README

Status "proposals step". It covers:
- agents and connections (R98);
- asking for a workspace, a permission or a workspace to join, and who approves each;
- workspace grants;
- `Baton-Notice`;
- upgrading: the rename step's upgrade section, whose order holds (stop the service, back up, try it on a copy, `migrate --plan`, `migrate`, `audit verify`, start it again), with `migrate --plan` now listing 08100 to 08103. `serve` would apply them itself; the order is kept anyway. The README adds only these migrations; this cutover's steps are the rename step's results, not the README's (R114c).

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `auth`, `httpapi`, `identity`, `workspace`, `proposal`, `secevent`; migrations 08100 to 08199; OpenAPI; `schema.d.ts` | **First, a compiling contract commit** on the rename step's names: specs, codes, migrations, pins, `identity.Join` and stubs. It reconciles drift since 48cff9f with 2c's confirmed code, using the rename step's `confirm` flag and 2c's *Approve* source, *Check* sources and `event_audience`. **Then**, committing after each: requests, the fix call and the notice (the dogfooding path); workspace proposals; grants; `access.request` |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, Vitest, Playwright 92 to 96, screenshots |
| **B3 CLI and integration** | `internal/cli`, `internal/client`, `scripts/`, the upgrade test, `testdata/`, `tools/soak`, the demo, README, results | The notice in the CLI; the fixture from 2c's confirmed commit; the soak, demo and integration run (R90's triage); a rehearsal of the owner's upgrade on a copy |

**Fixed interfaces** (in the contract; changed only through the coordinator):

```go
// identity: adds an agent member and the connection's workspace in one command; sets widened_at.
func Join(c *core.Cmd, connectionID string, ws int64, roles []string, grantID string) error
// proposal
const OriginProposal, OriginScopeRequest, OriginAccessRequest = "proposal", "scope_request", "access_request"
// core: set by identify; httpapi writes Baton-Notice.
type Actor struct{ /* … */ Notice string }
```

One new package edge, `workspace → identity` (PS-13's second half): `provision.workspace_create` lives in `internal/workspace` and calls the exported `identity.UseWorkspaceGrant` and `identity.Join`, so `identity` never imports `workspace`. ~~The rename step adds the first half, `store/migrations → canon`.~~ Struck by R113: no migration hashes anything. Later migrations go above 08103, through B1.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| A proposal leaks which handles or keys exist | It checks only what the proposer sees (r-24) |
| Toast floods | One pending per connection, 5 access requests a day, one toast per key |
| Requests as a path to `propose` | Refused at the request and again at approval |
| A missed notice | It repeats until a new session |
| No feed open for that workspace | The 15-second read; the count stays right |

B1 is the critical path. **Cut lines, in order** (R98's rename is the rename step's):
1. `access.request` and `connection.join`;
2. `join`;
3. the feed bus;
4. WebKit runs;
5. the grant cascade.

## 12. Rulings needed

Each with the default this plan builds.

1. **Migrations 08100 to 08103, above 2c's range** (R119). 2c is confirmed before this step, and the owner's demo upgrades at each confirmation (O4), so 2c's 08000 to 08007 are released first. `TestNoMigrationBelowReleased` refuses numbers below `lastReleased`, and goose would skip them on the owner's database, so this step's numbers must sit above 8007. It takes 08100 to 08199, the find step's old range, and the find step moves to 08200 onward (2c plan, ruling 16, amending R84b and R103). This step pins 2c's `08*` at its contract and takes its fixture from 2c's confirmed commit.
2. **Playwright 92 to 96,** above R84c's 47 to 91. Slice 3 moved to 100 to 109 (R103), so nothing overlaps; the rename step takes 97 to 99.
3. **The proposer as member: allowed, opt-in, through `join`.** Own connection, access `agent`, never `owner`. Membership alone is useless, because `tokenAllows` limits a token to its connection's workspaces. So the same command adds the workspace (R96's shape), and the agent can use it from its next session. *Alternative:* no `join`, and a later `access.request` (a second approval).
4. **Workspace grants reuse `provisioning_grant`** (`kind`, `key_prefix`) and its machinery. Creation is a separate `grant.create_workspaces`, because `grant.create` requires workspaces and scopes. Limits: 1 to 10 uses, 1 to 30 days.
5. **Revoking keeps the workspaces.** No archive state exists, and the grantor is their admin. The ticked cascade removes only the agent.
6. **The switch** is `instance.workspace_grants`, set through `instance.update` (floor, not proposable). A server flag would not be recorded, and could not be seen on the web.
7. **Permission requests cover read, write and decide only.** Ruling 9 and r-17 stand: a human gives `propose` directly.
8. **Requests are proposals with an origin.** They live in a workspace the connection lists, or in the target workspace for access, and last 7 days. One is pending at a time. `proposerGone` checks the connection.
9. **The notice is a header** that repeats until the session ends. Slice 3 replaces it.
10. **The toast adds no long-poll.** It rides 2c's counts read, and Needs me's `event.list` long-poll where that page is open. *Alternative:* an app-wide `event.list` long-poll on every page; it would be live everywhere, but would cost each tab one of 4 long-polls.
11. **`fix_call`** is for agent sessions only, and names the refused call's workspace when the token lists it.
12. **R98 is the rename step's, built first** (R109b), so this step's operations are born with the new names. Its one-off tool converts every proposal there and re-hashes it (R113b).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. **Rulings since this plan:** R91 to R109, mapped in [rulings-to-plans.md](rulings-to-plans.md). R109b moved R98's rename to the [rename step](rename-step-plan.md); its section 10 lists what moved. **R113** (clean everywhere) and R114 apply: this plan takes the rename step's names, 2.0b's table of names for later slices included, and its edits for R113 were made on 2026-10-16 (rename step plan, section 10). **R119** (2026-10-17) puts slice 2c before this step: its migrations move from 07101 to 07104 to 08100 to 08103, it re-anchors on 2c's confirmed commit, and its requests, security events and grant uses join 2c's Needs me (sections 1 to 3, 6, 7, 9, 10 and ruling 1 were edited for it). The 2c plan's revision the same day (its rulings 21 and 27) narrowed Team's *Waiting for you* to request rows, kept ticket approvals out of every batch, and changed what the app bar reads; the summary and sections 2 and 6 say so.
