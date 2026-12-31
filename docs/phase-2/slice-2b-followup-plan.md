# Slice 2b follow-up build plan

**Summary.** Agents can set up agents, and a human in a web session still authorises every admin step (design question 2, O7). A new machine asks to be let in, and an admin approves it on the web, as a TV is signed in to an account (RFC 8628). An enrolled agent proposes an admin operation, which a human approves exactly as shown. An admin grants a named agent a bounded right to add machines and agent members. Also: a formatting toolbar (O5), R50, a manual-only GitHub workflow (O2) and the CLI and client table pin. Three builders: server and identity; UI; proposals, CLI, CI and integration.

- **Status:** proposed on 2026-10-12, under the owner's authority (owner-sync O2, O5, O6/R50, O7); built only after slice 2b is confirmed.
- **Inputs:** design 3, 6, 17 and 19; appendix A2, A3, A13, B, C2, E1 and G; the [slice 1 plan](slice-1-plan.md) (section 4); the [2a](slice-2a-plan.md) and [2b](slice-2b-plan.md) plans (R38, R44 to R50); the [2b results](slice-2b-results.md); the code at 12354cd. Bare numbers are the design's sections, letters the appendix's.

## 1. Scope

| In this follow-up | Left for later |
|---|---|
| **1a** Enrolment requests: `baton enroll --request`, a user code, approval on the web, pickup by the polling client | **2c:** *Check* entries for grant uses and refused pickups (until then the grants page lists them) |
| **1b** Proposals of admin operations; `machine.update` (scopes), so an agent can ask for `decide` (2b results, open points) | **Slice 4:** template proposals, design 5's first use of `propose` |
| **1c** Provisioning grants, off per workspace by default | **Slice 5:** MCP tools for proposals and grants (O1's groups) |
| **2** One markdown editor: toolbar, shortcuts, Write and Preview | WYSIWYG, never: it can rewrite text (I13) |
| **3** R50; **4** a `workflow_dispatch` workflow; **5** the table pin | CI on push (O2: no) |

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428) are not repeated; new codes go into B, and every 403 carries `who_can`.

**Enrolment requests** (instance stream):

| Operation | HTTP | Credential · rules | Further refusals | Events |
|---|---|---|---|---|
| `enrolment.request` | `POST /v1/enrolment-requests` | None, as `auth.login`; throttled before the lock (section 4). Body: install id, host label, agent (a handle; `new: true` for a new one), workspaces each with a role, scopes, binding, note (300 characters, plain). Reply: `user_code`, `verification_uri` (`<public_url>/approve`), `verification_uri_complete`, `request_code` (`bt_r_<id>_<secret>`, 128 bits, secret), `expires_at` (10 minutes), `interval` (5 s). Handles are not checked, so nothing tells which exist (R20) | `rate_limited` | `enrolment.requested` |
| `enrolment.status` | `GET /v1/enrolment-requests/self` | Request code; once per `interval` | `rate_limited` (interval +5 s), `enrolment_denied` (403, the reason), `request_closed` (expired) | — |
| `enrolment.list`, `.get` | `GET /v1/enrolment-requests`, `…/{id}`, `?user_code=` | Web; those the caller could approve; `get` adds the client address, `address_seen`, `label_in_use`, the agent's live machines, `new_agent` | An unknown code is an unknown id's 404; 10 misses per web session, then back-off | — |
| `enrolment.approve` | `POST …/{id}/approve` | Web, floor; key; version; `user_code`; section 4's ticks; narrowed workspaces, roles and scopes, a binding no looser, expiry, responsible (the approver by default). One command, as the approver: `principal.create` (agent), `member.add` or a role per workspace, `machine.add` with the request's label and install id; the request code becomes the machine's code. No secret in the reply | `access_required`, `not_narrowing`, `confirmation_required`, `request_closed`, `invalid_reference` | `enrolment.approved`, `principal.created`, `member.added` or `.updated`, `machine.added` |
| `enrolment.deny` | `POST …/{id}/deny` | Web, floor; a reason | `request_closed` | `enrolment.denied` |
| `machine.enroll` (changed) | As slice 1 | Also takes an approved request code (identify sets the actor's `MachineID` from it, as for a code), only from the request's install id and address under the approved binding; a mismatch voids it at once (R17's bookkeeping) | `machine_mismatch` | As slice 1 |

**Proposals** (workspace stream; keys `PA-P7`, located as R40 locates `PA-D7`):

| Operation | HTTP | Credential · rules | Further refusals | Events |
|---|---|---|---|---|
| `proposal.create` | `POST /v1/workspaces/{ws}/proposals` | A session with `propose`; key required; `operation` (section 4's set), `params`, `body`, `reason` (1,000, plain). The body passes the operation's schema and lint, and `config.validate` for config. `ws` is the operation's workspace; for an instance operation, one of the proposer's (one it names, for machines) | `not_proposable`, `config_invalid`, `invalid_reference` | `proposal.created` |
| `proposal.list`, `.get` | `GET /v1/proposals`, `…/{key}` | Web: what the caller may approve, and an operator every proposal in every workspace, a member there or not (R88); a session: its principal's. `get`: the body whole, its hash, a line saying what it does; for config a diff (path, before, after), `stale` if the config moved | — | — |
| `proposal.withdraw` | `POST …/{key}/withdraw` | The proposer's principal; version | `not_raiser`, `request_closed` | `proposal.withdrawn` |
| `proposal.deny` | `POST …/{key}/deny` | Web, floor; whoever could approve, or an operator in any workspace (R88); a reason | `request_closed` | `proposal.denied` |
| **Approval** | The operation's own route, plus `"proposal": "PA-P7"` | The operation's floor and access, unchanged; an identical body; `machine.add` then withholds its code | `proposal_mismatch`, `request_closed` | Its events, naming proposal and proposer; `proposal.approved` |
| `proposal.collect` | `POST …/{key}/collect` | The proposer's session with `propose`; once, within an hour of an approved `machine.add`: issues its code | `request_closed` | `credential.issued`, `proposal.collected` |
| `machine.update` | `PATCH /v1/machines/{id}` | Web, admin of all its workspaces; version; scopes. Removing a scope ends the machine's live sessions in the same command (`session.ended`, `scopes_narrowed`); an added scope waits for the next session (R82d) | — | `machine.updated`, `session.ended` |

**Grants** (instance stream):

| Operation | HTTP | Credential · rules | Further refusals | Events |
|---|---|---|---|---|
| `grant.create` | `POST /v1/grants` | Web, floor; admin of every listed workspace (operator for `new_agents`), each with `provisioning_grants` on. Ceiling: `grantee` (an agent), `workspaces`, `scopes` (of read, write, decide: no grant gives `propose` or `provision`, ruling 9 and R82c), `roles`, `agents` (existing agents it may add machines for), `new_agents`, loosest `binding` (subnet), `max_count` (1 to 50), `expires_in_days` (1 to 30) | `grants_disabled`, `invalid_reference` | `grant.created` |
| `grant.list`, `.get` | `GET /v1/grants`, `…/{id}` | Web: grantor, its workspaces' admins, operators; a session: the grantee's own; with every use | — | — |
| `grant.revoke` | `POST …/{id}/revoke` | Web, floor; grantor, an admin of all its workspaces, or an operator; a reason; `cascade` revokes its machines, removes its members and takes back the roles it added to other members in the same command, and on a grant revoked already does only that (fix round, r-07 and r-08) | — | `grant.revoked` or `grant.cascaded`; `machine.revoked`, `member.removed`, `member.updated`, `credential.revoked`, `session.ended` |
| `provision.machine_add` | `POST /v1/provision/machines` | An agent session with `provision`; key required; `machine.add`'s body plus `grant`, within the ceiling; the grantor is responsible; the code goes to the caller, withheld on replay | `grant_exceeded` (each limit broken), `grants_disabled` | `machine.added`, `credential.issued`, `grant.used` |
| `provision.member_add` | `POST /v1/provision/members` | As above: a new agent (with `new_agents`) or a named one; access `agent`; roles within the ceiling | As above | `principal.created`, `member.added`, `grant.used` |

**R50.** With `others_may_answer: false`, a human not addressed gets `403 not_addressee`, `who_can` naming the addressee; roles, "any human", `final`, escalation, `ratify` and `override` are unaffected. **Security events** (A3) add `enrolment_denied`, `confirmation_required`, `not_narrowing`, `proposal_mismatch`, `grant_exceeded`, throttled requests and polls, missed user codes and pickup mismatches.

## 3. Data model and migrations

| Table | Columns (beyond the conventions) | Indexes |
|---|---|---|
| `enrolment_request` (instance) | `id` (`er_`), `user_code`, `credential_id`, `install_id`, `host_label`, `client_address`, `client_version`, `requested`, `granted` (JSON), `state` (pending, approved, denied), `expires_at`, `machine_id`, `decided_by`, `decided_at`, `deny_reason` | unique (`user_code`) where pending; (`state`, `expires_at`) |
| `proposal` (workspace) | `number`, `operation`, `params`, `body` (canonical JSON), `body_hash`, `reason`, `state` (pending, approved, denied, withdrawn), `expires_at` (7 days), the proposer's identity (I4), `decided_by`, `decided_at`, `result_seq`, `collected_at` | unique (ws, `number`); (ws, `state`) |
| `grant` (instance) | `id` (`g_`), `grantee`, `granted_by`, the ceiling's fields, `used_count`, `expires_at`, `revoked_at`, `revoked_by`, `revoke_reason` | (`grantee`) where live |
| `machine`, `membership`, `principal`; `workspace` | `grant_id`; `machine.request_id`; `next_proposal_no` | (`grant_id`) |

A credential of kind `enrolment_request` (`bt_r_`; no CHECK constrains kinds) gains its `machine_id` at approval. **Migrations** `07000_enrolment_request.sql`, `07001_proposal.sql`, `07002_grant.sql`, `07003_made_by.sql`, above anything 2b adds; no data rewritten, no event (I1). The contract commit raises `lastReleased` to 6003 and pins 06000 to 06003 by hash (2b results, section 7). **Config:** `others_may_answer` and `provisioning_grants` in `workflow.Config`, reading true and false when absent (R36). Expiry is derived on read; a request that expired undecided is swept with its request code 24 hours later, as bookkeeping, and its note was never in the chain (fix round, finding r-12). **Checks:** rows replay their events; `audit verify` adds that every `grant_id` row has its `grant.used` and every approved proposal's events name it.

## 4. Guards and authority

**The floor holds: a human authorises in a web session every time,** per request (1a, 1b) or ahead of time (1c), never through a token.

| Path | Actor | Why the floor holds | Test · guard |
|---|---|---|---|
| Request a seat | None | One row and one inert credential: no principal, member, machine or token | `TestPendingGrantsNothing` · `request_inert` |
| Approve a request | Human, web | Floor, with the authority of what it creates: admin of every workspace (as `machine.add`, `member.add`), for a new agent an operator, or a person who administers the one workspace it is approved for (as `agent.create`) | `TestApproveNeedsCreatorsAuthority` · `approve_authority`; `TestAdminApprovesNewAgent` · `agent_make_one`; `TestAdminAgentApprovesNoNewAgent` · `agent_make_person` |
| Pick up | Request code | Exchanges only what was approved, once, from where it asked | `TestPickupBound` · `pickup_bound` |
| Propose | Session, `propose` | Writes a proposal and nothing else | `TestProposalChangesNothing` · `proposal_inert` |
| Approve a proposal | Human, web | Approval is the target operation, whose spec is unchanged (`IsFloor`): an agent sending it gets `human_only`, a member `access_required`, before the proposal is read (stage 7). The hash is canonical JSON (RFC 8785) without `proposal` and `idempotency_key`; `expected_version` stays in, so a moved config applies nothing | `TestAgentCannotApproveWithProposal` · `proposal_floor`; `TestProposalBodyMustMatch` · `proposal_mismatch` |
| Grant | Human, web | Floor; the switch is off by default | `TestGrantsOffByDefault` · `grants_default_off` |
| Use a grant | Agent, `provision` | `machine.add` and `member.add` stay floor; `provision.*` are separate. A use is the grantor's authority narrowed, rechecked each time (still admin, not disabled, switch on). Never admin access, the operator flag, a human, `propose` or `provision` (ruling 9, R82c); `decide` only if named; machines only for the grantee, agents it made, and agents named | Section 7 |
| All | — | `TestFloorSetOnlyGrows` pins the floor operations by name (8 added, none removed); slice 1's wrong-credential test covers each new operation | `floor_pinned` |

**Proposable:** `principal.create` (agents), `member.add` (access `agent` only), `.update`, `.remove`, `machine.add` (for the proposer only, R82a), `.update`, `.revoke`, `config.change`; a body giving admin access, the operator flag, `propose` or `provision` (r-17), or a config lowering the human-only floor (R82b), is `not_proposable`, checked again at approval. Every event of an approval names the proposal and its proposer (R82g). **Locks:** a workspace operation's proposal lives in that workspace (one lock); an instance operation's Load locks the home workspace after the instance (A4's order). Approve and deny share the lock, so the second gets `request_closed`.

**Enrolment request risks:**

| Risk | Mitigation | Test · guard |
|---|---|---|
| Phishing: an attacker's request passed off as the admin's | The admin types the code the device shows (a prefilled one needs a tick); the card shows address, `address_seen`, times and expiry; `decide` starts unticked; the note is plain, without links | `TestApproveNeedsTheCode` · `user_code_confirm`; `e2e/43-approve-phishing` · `ui_request_note_plain` |
| A misleading host label | Shown as the device's claim, not editable; a label a live machine uses is flagged and needs a tick | `TestLabelInUseFlagged` · `label_in_use` |
| An address not seen before | Its prefix against machines' and sessions' last uses and recent sign-ins; unseen needs a tick | `TestNewAddressNeedsTick` · `new_address` |
| Floods | Per address prefix: 5 requests per 10 minutes, 3 pending; 50 pending in all; polls at the interval | `TestRequestThrottle` · `request_throttle`; `TestPendingCap` · `pending_cap`; `TestPollInterval` · `poll_interval` |
| Replay | Request and user codes single use; approval versioned and keyed; after pickup, 401 | `TestRequestCodeSingleUse` · `request_single_use`; `TestApproveOnce` · `approve_once` |
| A token stolen between approval and pickup | No token before pickup; pickup needs the request code (no human sees it), the install id and the address; a mismatch voids it, recorded | `TestNoTokenBeforePickup` · `token_at_pickup`; `TestPickupBound` |
| Expiry; widening | 10 minutes, server clock; approval only narrows | `TestRequestExpires` (fake clock) · `request_expiry`; `TestApproveOnlyNarrows` · `not_narrowing` |

**R50:** `TestOthersMayAnswerSetting` · `others_may_answer` (`workflow/config.go`, `decision/authority.go`).

## 5. Budgets

At the write limits (R14), golden tests in Latin, a three-byte script and quote-heavy text:

| Response | Budget |
|---|---|
| `enrolment.request`, `provision.machine_add`, `proposal.collect` | 1 KB (a secret, C2) |
| `enrolment.status` | 200 bytes; pending at most 100 |
| Other new writes | 200 bytes (R44's 512 stays for decisions); approval names the machine and counts what it made |
| Rows (requests, proposals, grants, uses) | 360 bytes; pages of 20 or 8 KB |
| Request card | 4 KB. Never cut: label, address and its facts, agent, roles, scopes, times; workspaces 10 and a count; the note last |
| Proposal card | 8 KB. Never cut: operation, proposer, what it does, state. Body to 6 KB, diff to 40 changes of 200 characters, counted under `omitted`; `full=true` whole |
| Refusals | 1.5 KB; `grant_exceeded` lists each limit |

A request's facts fit 390×844 above a sticky *Approve* bar; the toolbar is one row.

## 6. UI

**The editor** (`components/MarkdownEditor.tsx`) replaces `TextArea` wherever the API calls the text markdown: the four summary fields, entry bodies (notes are design 2's comments), and decision context. The toolbar has bold, italic, heading, bulleted, numbered and check lists, link, inline code, code block and quote. Cmd or Ctrl with B, I and K are shortcuts, and *Write*/*Preview* use 2a's `Markdown` (R38). Goal, status and next step are inline, with only bold, italic, code and link. A button wraps or prefixes the selection through `insertText`, so undo works. It never changes a character it did not insert, and pressing it again removes only its own marks. The renderer shows `[ ]` and `[x]` that start a list item as read-only marks (`data-task`), never `<input>`. The toolbar is a `role="toolbar"` with arrow-key focus, labels and `aria-keyshortcuts`; on a phone it is one scrolling row of 44-pixel buttons; both themes use tokens. Answer words keep 2b's verbatim plain text, so their boxes get no toolbar.

**Approve**, a counted tab on `/decide`, lists requests and proposals, soonest expiry first, each saying what it grants ("impl-4 on box-k · PA implementer · read, write · 7 min left"); batch mode reuses 2b's stack and undo, one command per item. **`/approve`** asks for the code (8 letters, case and hyphen ignored). It shows every requested field, the warnings (new address, label in use, new agent, binding `off`, `decide`) and the narrowing controls, then *Approve* or *Deny*, then "Waiting for box-k… collected 10:41:07". **The proposal card** gives the operation in words, the body as fields and JSON, a config diff marked + and − (one column on a phone) and a stale banner; *Approve* sends the stored body. **Grants** (`/w/:ws/admin/grants`): the switch, the ceiling form, and live grants with uses ("box-m for impl-4 · by coord-1 under G3"); *Revoke* has "also revoke what it made" ticked. Machines show "under grant G3, given by lead" or "via request". **Authority** shows "Others may answer", with an admin switch sending `config.change`. 2b's screenshot pass covers every new state.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`); section 4 lists the floor and request-risk cases.

| Behaviour | Test · guard |
|---|---|
| Proposals | `TestProposalApprovalRunsAsHuman` (the human acts, the payload names the proposer) · `proposal_attribution`; `TestProposalConsumedOnce` (approve against approve and against deny) · `proposal_once`; `TestNotProposable` · `proposable_set`; `TestProposeScope` · `propose_scope`; `TestStaleConfigProposal` · `proposal_version`; `TestConfigDiff` · `proposal_diff`; `TestMachineCodeToProposerOnly` · `collect_once`; `TestProposalKeyLocatesItsWorkspace` (in `internal/core`) · `proposal_stream` |
| Grants | `TestGrantCeiling` · `grant_ceiling`; `TestGrantNeverAdmin` · `grant_no_admin`; `TestGrantDecideOnlyNamed` · `grant_decide`; `TestGrantNoChain` · `grant_no_chain`; `TestGrantNoOtherAgent` · `grant_agents`; `TestGrantorRechecked` · `grantor_recheck`; `TestGrantCountRace` · `grant_count`; `TestGrantCascade` · `grant_cascade`; `TestGrantUsesListed` · `grant_uses`; `TestProvisionScope` · `provision_scope`; `TestGrantExpires` · `grant_expiry` |
| Other | `TestMachineUpdateScopes` · `machine_update`; `TestAuditVerifyGrantRows` · `grant_audit`; `TestNoStoredSecret` extended to request and collected codes |
| Editor (Vitest) | Each action a pure function of text and selection; a property test that removing its marks restores the original · `ui_editor_insert_only`; `ui_md_task_no_input` |
| The pin | `TestCLIAndClientTablesAgree` in `internal/cli`, which imports both: each operation in the CLI's registry has the same method, path and body in `client.Lookup`, the name sets are equal, `SystemOnly` in neither. Absent today: `TestOpsListsEveryOperation` compares names only |

**Golden sizes** (`followup_fit`): section 5's rows. **Upgrade** (`TestUpgradeFromSlice2bWorld`, both engines): a fixture from the confirmed 2b commit (`make-upgrade-fixture.sh --slice 2b`). It checks that 07000 to 07003 apply with no event, chains verify, PA and BASIC read the two settings as true and false, and machines keep their scopes. **Playwright:** `40-markdown-editor` (each button and key, preview, stored bytes equal typed bytes, phone, axe), `41-editor-fields`, `42-approve-request`, `43-approve-phishing`, `44-proposal-diff`, `45-grants`, `46-authority-r50`. **Soak** adds racing approvals and denials, pickups and grant uses at the limit; each round checks one approval per object, no token without pickup, `used_count` within `max_count`.

**The workflow** (`.github/workflows/check-all.yml`): only `workflow_dispatch`, with a `quick` input; `ubuntu-24.04`, `timeout-minutes: 180`, `permissions: contents: read`, actions pinned by hash; Go from `go.mod`, Node 26. It installs PostgreSQL 17 and its client from the PostgreSQL apt repository, `sqlite3` and `jq` (`curl` and `shasum` ship with the image), and Playwright's `install-deps chromium webkit` at `web/package.json`'s version. Then it runs `scripts/check-all.sh` with `PG_BIN=/usr/lib/postgresql/17/bin` and uploads the report on failure; the names check stays a warning (waived). **`with-postgres.sh`**, with `PG_BIN` unset and no `initdb` on `PATH`, tries `pg_config --bindir`, then the newest `/usr/lib/postgresql/*/bin` (Debian keeps them off `PATH`). It names the version and refuses one below 15 (design 12); Linux keeps the default sync method. **`check-all.sh`** adds the new demo on both engines.

## 8. The demo

`demo/slice-2b-followup.sh [--engine sqlite|postgres] [--keep]` is set up as 2b's, plus a second human, `pat`; each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | On box-k: `baton enroll --request --agent coord-1 --new-agent --workspace PA --role PA=coordinator --scope read,write,decide,propose,provision --note "Coordinator for Project A"` | A code and URL; no `coord-1`, member or machine row |
| 2 | `lead` approves without the code, adding BASIC, then dropping `decide` with the code | `confirmation_required`; `not_narrowing`; 200, no secret; within 15 s box-k holds a token; `machine.enrolled` names the request; the code then gets 401 |
| 3 | A request `lead` denies; one picked up from another install id | Exit 2, `enrolment_denied`; `machine_mismatch`, code void, a security event |
| 4 | `coord-1` proposes a workflow edit and making `impl-1` admin; `impl-1` proposes; `coord-1` sends `config.change` with `proposal` | PA-P1; `not_proposable`; `scope_missing`; `human_only` |
| 5 | `lead` sends a changed body, the proposed one, then again | `proposal_mismatch`; `config.changed` by `lead` naming PA-P1 and `coord-1`; `request_closed` |
| 6 | `coord-1` proposes `decide` for `impl-1`'s box-a; `lead` approves; `impl-1` restarts and answers a `technical` decision | 2b's open point closed |
| 7 | `coord-1` provisions; `lead` turns grants on and grants PA, read and write, implementer, new agents, 2 uses, 1 day; `coord-1` adds `impl-4`; asks for `decide`, role reviewer, a machine for `rev-1`; adds box-m for `impl-4`; tries a third use | `grants_disabled`; 201; `grant_exceeded` naming scope, role, agent; 201, box-m enrols; `grant_exceeded` naming the count |
| 8 | `lead` revokes with cascade | box-m's session gets `401 session_ended`; `impl-4` removed; 2 uses listed |
| 9 | `pat` answers a request to `lead`; `lead` turns `others_may_answer` off; `pat` answers another | 201; `not_addressee` naming `lead` |
| 10 | Five more requests from box-k's address; `audit verify` | `429 rate_limited` by the fifth, recorded; "demo passed" |

`--keep` leaves a pending request, a stale proposal and a live grant.

## 9. README

Status "slice 2b follow-up". It covers setting up agents with an agent (requests, proposals, grants: who approves and what none can do), `baton enroll --request`, the toolbar and its keys, `others_may_answer`, starting the manual workflow, and upgrading (back up, `migrate --plan`, `migrate`, `audit verify`).

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server and identity** | `internal/api`, `problem`, `registry`, `core`, `identity`, `auth`, `secevent`, `workflow`, `decision`, `app`, `apitest` (but B3's files); migrations `07*`; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** section 2's specs, types and codes; `Request`, `propose`, `provision` (`machine.add` and `machine.update` accept both); the hook with fail-closed registration; migrations, pins, config fields, stubs; regenerated OpenAPI and types. **Then** 1a, 1c, `machine.update`, R50 and their Go tests |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |
| **B3 Proposals, CLI, CI, integration** | new `internal/proposal`; `internal/cli`, `internal/client`; `.github/workflows/`; `scripts/check-all.sh`, `with-postgres.sh`, `make-upgrade-fixture.sh`; `internal/apitest/upgrade_test.go`, `testdata/`; `tools/soak`; the demo; `README.md`; the results | After the contract: proposals; `baton enroll --request` (prints the code and URL, polls, stores the token as `enroll` does, and keeps the request code only in memory); the pin; the workflow; the fixture. After B1: soak, demo, integration run, results |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// registry
const Request Cred = …                // an enrolment request's code, bt_r_
const Propose, Provision Scope = …, … // Spec.Proposable: input implements core.ProposalInput
func Proposal(param string) Stream    // StreamProposal, PA-P7

// core
func SplitProposalKey(key string) (ws string, n int64, ok bool)
type ProposalInput interface {
	ProposalKey() string // "" when not an approval
	ProposalBody() any   // the body without proposal and idempotency_key
}
type ProposalRef struct{ Key, Proposer string; WS int64 }
type ProposalHook interface {
	// Stage 7, after the operation's floor and access checks, under its lock;
	// locks the home workspace when the stream is the instance.
	Consume(c *Cmd, spec *registry.Spec, key string, bodyHash []byte) (*ProposalRef, error)
	Approved(c *Cmd, p *ProposalRef) error // after Apply, same command
}
func UseProposals(h ProposalHook)     // app.New refuses to start without it
func (c *Cmd) Proposal() *ProposalRef // events carry proposal and proposed_by

// identity: proposal.collect issues an approved machine's code.
func IssueCode(c *core.Cmd, machineID string) (code string, expires int64, err error)
```

One new edge, `proposal → identity`, never the reverse; `app` registers proposal after identity. Later migrations go above 07003, through B1.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| An admin approves an attacker's request | The typed code, ticks, server facts over the device's claims, narrowing, `decide` unticked |
| A grantee impersonates another agent through a new machine | Machines only for itself, agents it made, and agents named |
| A proposal approved with a body other than the one shown | Hash match under the lock; no editing on approval |
| A missing hook passes proposals | `UseProposals` fails closed, as R33 |
| The editor rewrites text (I13) | Insert-only actions, a property test, the byte check in `40-markdown-editor` |

B1 is the critical path; the contract unblocks B2 and B3. **Cut lines, in order:** `proposal.collect` and machine proposals (requests cover them); `machine.update`; grants' `new_agents`; WebKit runs of the new specs; the cascade's member removal (machines are still revoked).

## 12. Rulings needed

Each has the default this plan builds.

1. **Requests.** An instance-level `enrolment_request` with its own `bt_r_` credential; approval creates principal, members and machine as the approver; the token is minted only at pickup, through `machine.enroll`.
2. **Who approves.** Whoever could create what it makes: admins for an existing agent, an operator for a new one (as `principal.create`). The alternative is admins creating agent principals.
3. **Numbers.** An 8-letter code from RFC 8628's 20-letter alphabet; 10 minutes; single use; polls every 5 s, +5 s per early poll; 5 requests per address prefix per 10 minutes, 3 pending, 50 in all; 10 missed codes per web session; pickup by expiry or 2 minutes after approval, whichever is later.
4. **Approval friction.** The typed or confirmed code, and a tick for a new address, a label in use, a new agent, binding `off` or `decide`; the label is not editable; the note is plain text.
5. **Proposals are a new object, not a decision kind.** Approval is the target operation with `proposal` and an identical body, in one command, never edited; 7 days. A decision's answers are verbatim words judged by kind authority, some kinds are answerable by agents, and deadlines apply defaults: none of that may ever run an admin operation. Reusing `decision.answer` unchanged would also lock the decision's workspace before the instance that `machine.*` needs. The queue, cards, phone layout and batch are reused.
6. **Proposable set:** section 4's; no admin access or operator flag.
7. **Machine proposals.** The code is withheld from the approver; the proposer collects it once within an hour.
8. **`machine.update`** (scopes, floor) is in this follow-up, so the owner's agents can get `decide`.
9. **Scopes.** `propose` (design 6's, extended to admin proposals) and a new `provision`; humans give both, and no grant gives either.
10. **Grants.** `provisioning_grants` false when absent; at most 50 uses and 30 days; the grantor is responsible and rechecked at every use; the cascade is offered, ticked.
11. **The editor's reach.** Fields the API calls markdown; answer words stay verbatim, without a toolbar; check lists are read-only marks.
12. **CI and upgrade.** Section 7's workflow; migrations 07000 to 07003, with 06000 to 06003 pinned; the fixture from the confirmed 2b commit.

## Coordinator rulings (2026-10-12)

**R51.** All 12 rulings in section 12 are accepted, with their defaults, as sharpened by R52 to R58. On 2026-10-12 the owner confirmed all three parts of O7, provisioning grants included.

**R52 to R58** bind every builder:

| # | Ruling |
|---|---|
| R52 | **One reusable editor, checked (the owner asked for reuse).** It lives in the kit as `web/src/ui/MarkdownEditor.tsx`, not under `components/`. Its props API is documented in the file: `value`, `onChange`, `variant` (`block` or `inline`), `actions` (a subset of the toolbar), `label` and the aria props, `maxBytes`, `onSubmit` (Cmd or Ctrl+Enter). Every field the API calls markdown uses it, now and in later slices. The contract commit marks those fields in the OpenAPI with `format: markdown`. A UI test lists every such field from the schema and asserts that each form control bound to one renders the shared editor. Reuse is then a tested property. |
| R53 | **The approval page is first-class (the owner's note).** The owner will open `verification_uri_complete` from a message, probably signed out. Signing in returns to `/approve?code=…` with the code kept. A prefilled code needs ruling 4's confirmation tick rather than retyping. *Approve* uses 2b's send bar, with its 10 s undo. The same request is a card under *Approve* on `/decide`, which works on a phone. The screenshot pass lists each state at 1280×800 and 390×844 in both themes: code entry; details with each warning (new address, label in use, new agent, binding `off`, `decide`); narrowed; approved and waiting; collected; denied; expired. The proposal card's states are listed the same way. |
| R54 | **An existing handle marked new.** Request time never checks handles (no enumeration). `enrolment.get` says which case applies: "creates `coord-1`", or "`coord-1` already exists; approving adds a machine to it", which needs a tick. An approval whose `new` flag disagrees with what exists is refused with `409 agent_exists` or `404` for a missing agent, never resolved silently. Test `TestRequestNewFlagMismatch`, guard `request_new_flag`. |
| R55 | **Migration pins from the confirmed 2b commit.** The contract pins every `06*` migration present at the confirmed slice 2b commit and sets `lastReleased` to the highest of them. The upgrade fixture is made from that same commit. |
| R56 | **Re-anchor at the contract step.** The plan was written at 12354cd while 2b was still building. Before writing anything, B1 reads `docs/phase-2/slice-2b-results.md` (its open points and review) and the code at the confirmed 2b commit, and reconciles any drift in codes, mounts (`internal/httpapi/huma.go`) and interfaces. The contract commit lists what it changed. |
| R57 | **B1's order, for safety if a limit stops it.** B1 delivers, committing after each: 1a (enrolment requests) first, then R50, then `machine.update`, then 1c (grants). A stop then leaves the dogfooding path complete. `TestFloorSetOnlyGrows` derives the added floor operations from the spec table rather than hard-coding a count. `enrolment.request`'s throttle runs before any lock or writer gate on both engines, with a test that a throttled flood never reaches SQLite's writer gate. |
| R58 | **The manual workflow.** Its only trigger is `workflow_dispatch`, with `permissions: contents: read`, actions pinned by hash, and no secrets. GitHub shows *Run workflow* only once the file is on the default branch. The README says so; `main` moves to the confirmed follow-up commit under O3, and the button then appears. |

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [static security review](followup-static-review.md) and the [UI critique](ui-critique-followup.md).
