# Slice 2b follow-up: static security review

**For the owner, first.** I read the follow-up's code (agents setting up agents) without running anything, because another session was taking timing measurements on this Mac. The floor holds on every path I traced: no token, agent session, proposal body or grant use reaches an admin step without a human in a web session. I found **1 blocker, 10 should-fix and 12 nits**. The blocker: an agent can propose a machine for *another* agent, and once a human approves, the proposer collects that machine's code and can act as that agent. The approval card never says who receives the code. The fix is small. Nothing here was run: every claim is "inferred, not run", and the live reviewer checks each finding by running it (each has a "Live check").

- **Date:** 2026-10-13, during the CPU hold the owner's 2026-10-12 instruction covers ("keep things moving forward correctly and critically reviewed").
- **Scope:** `git diff 4bb1cfe..HEAD -- internal web/src cmd scripts .github` at 89c2b97, against the [follow-up plan](slice-2b-followup-plan.md) (R51 to R58), its [results](slice-2b-followup-results.md) and the owner's decisions in [owner-sync](owner-sync.md) (O7 above all).
- **Method:** reading only (`git diff`, `git show`, `grep`). No `go`, `npm`, `node`, Playwright, Docker, PostgreSQL or `scripts/*.sh` was run. Line numbers are at 89c2b97.

## Summary

| Id | Severity | Area | Finding |
|---|---|---|---|
| S-01 | blocker | Proposals | A `machine.add` proposal for another agent hands that agent's identity to the proposer, and the card never says so |
| S-02 | should-fix | Grants | A grant revoked without cascade can never be cascaded later, and the web offers no Revoke once a grant is used up or expired |
| S-03 | should-fix | Grants | Cascade leaves the roles a grant added to an existing membership |
| S-04 | should-fix | machine.update | Removing a scope leaves live sessions holding it for up to 24 h |
| S-05 | should-fix | Proposals | `config.change` proposals can lower the floor, shown only as a raw path diff |
| S-06 | should-fix | Proposals | A proposal stays approvable after its proposer is disabled, removed or revoked |
| S-07 | should-fix | Requests | Anonymous requests write permanent rows and events, never swept; one list reads them all into memory |
| S-08 | should-fix | Requests | The 50-request global pending cap is cheap to fill, which blocks every `enroll --request` |
| S-09 | should-fix | Requests | The request's address facts trust `X-Forwarded-For` from any local process by default |
| S-10 | should-fix | Requests UI | `provision` and `propose` start ticked on the request card with no warning |
| S-11 | should-fix | Grants | A grant may give `propose`, which ruling 9 forbids: the plan contradicts itself |
| S-12 | nit | Proposal card | The server's `omitted` keys are not the ones the UI reads (latent) |
| S-13 | nit | Requests | The `user_code_prefilled` tick is enforced only in the UI |
| S-14 | nit | Requests | The user-code check is not constant-time, and wrong codes sent to `approve` are not counted as misses |
| S-15 | nit | Requests | The request card shows an admin facts from workspaces it does not administer |
| S-16 | nit | Proposals, grants | Two handle-existence oracles for agents |
| S-17 | nit | Requests | Duplicate workspace keys are accepted in request and approval bodies |
| S-18 | nit | Requests UI | Bidi and control characters are allowed in the anonymous note |
| S-19 | nit | Requests | A denial gives the anonymous device the handle of the admin who denied it |
| S-20 | nit | Pickup | A pickup is not bound to any address when the granted binding is `off` |
| S-21 | nit | Requests | A request whose code is already void can still be approved |
| S-22 | nit | Grants | Machines provisioned under a grant outlive it, without limit |
| S-23 | nit | CI | `npx` fetches Playwright outside the lockfile and runs `sudo`; the apt key's fingerprint is not pinned |

## Blocker

### S-01 · blocker · A `machine.add` proposal for another agent hands that agent's identity to the proposer

**Evidence.**
- `internal/proposal/target.go:287` (`placeTarget`, `*api.MachineAddIn`) checks only that the machine lists the proposal's workspace. `body.agent` may name any agent member, not just the proposer.
- `internal/identity/machine.go:312` withholds the code from the approver.
- `internal/proposal/collect.go:61` gives it to any session of the proposer's principal.
- `internal/proposal/what.go:112` says "Add machine box-z for impl-1 in PA with …". Neither it nor `web/src/pages/approve/ProposalCard.tsx` says who receives the code.
- `web/src/pages/Proposal.tsx:106` tells the approver "The proposer collects the enrolment code" only *after* approval.

The plan names this exact risk for grants ("A grantee impersonates another agent through a new machine": plan section 11; `agentLimits`, `internal/identity/grant.go:522-530`) but not for proposals.

**What happens (inferred, not run).**
1. coord-1 holds `propose`. It proposes `machine.add {agent: impl-1, workspaces: [PA], scopes: [read, write, decide], responsible: lead}`.
2. lead reads "Add machine box-z for impl-1" and approves.
3. coord-1 calls `proposal.collect`, gets the code, and runs `baton enroll`.
4. coord-1 now holds a machine token of impl-1, decide included. It acts and answers decisions as impl-1, and the record attributes those acts to impl-1.

**Change.**
- In `proposal.create`, refuse with `not_proposable` a `machine.add` whose `agent` is not the proposer's own principal. This mirrors the grant rule.
- If cross-agent machine proposals are wanted, they need instead:
  - a card line in bold: "The enrolment code goes to coord-1, which can then act as impl-1";
  - a server-side confirmation the approval must carry (as `enrolment.approve`'s ticks). An approval of a proposal has no confirm field today, so this is the larger change.

Add `TestMachineProposalOnlyForProposer` with a guard.

**Live check.** In the demo after step 4: coord-1 proposes `machine.add` for impl-1 with `decide`. lead approves it on `/p/PA-Pn`, which shows no warning. coord-1 calls `proposal.collect` and then `baton enroll`. `session.start` succeeds as impl-1.

## Should-fix

### S-02 · should-fix · A grant revoked without cascade can never be cascaded later

**Evidence.**
- In `internal/identity/grant.go:872` (`loadGrantRevoke`), `if g.RevokedAt.Valid || !in.Body.Cascade … { return t, nil }` loads no machines or members once the grant is revoked.
- `grant.go:950` (`revokeGrant`) then returns the revoked state ("terminal").
- The web offers Revoke only while a grant is `live`: `web/src/pages/AdminGrants.tsx:112` and `:209` (`onRevoke && state === 'live'`). A grant that is used up or expired gets no Revoke button. That is the usual way a grant ends: the demo's 2-use grant is used up at step 7. The server would still cascade such a grant through the API.

**What happens (inferred).**
- An admin revokes with "also revoke what it made" unticked, or through the API without `cascade`. Every machine and member the grant made must then be found and revoked by hand. Only `grant.get`'s uses list them.
- Once a grant is used up or expired, the web gives no way at all to revoke what it made.

**Change.**
- Let `grant.revoke {cascade: true}` on an already-revoked grant run the cascade. It records `grant.revoked` again, or a `grant.cascaded` event, and the grant's own fields do not change. Keep the plain repeat terminal.
- In `AdminGrants.tsx`, offer Revoke, with "also revoke what it made" ticked, on every grant that made something and is not yet cascaded, whether used up, expired or revoked.

**Live check.**
- Grant 2 uses and use both. The grants page shows "used up" with no Revoke button.
- Through the API, revoke a grant with `cascade: false`, then again with `cascade: true`. The second response says `machines_revoked: 0`, and the machine's session still works.

### S-03 · should-fix · Cascade leaves the roles a grant added to an existing membership

**Evidence.**
- `provisionMember` calls `grantMembership(c, ws, a, roles, g.ID, "")`.
- For an agent that is already a member, `internal/identity/enrolment.go:1384` updates `role_labels` without setting `grant_id`. Only the insert at `:1349` records it.
- The cascade reads `membership … WHERE m.grant_id = ?` (`grant.go:903`), so it never sees those roles.
- `grantAudit` (`check.go`) checks only rows with `grant_id`, so `audit verify` cannot see them either.

**What happens (inferred).** A grant names impl-2, already PA's implementer, with roles `[reviewer]`. The grantee adds `reviewer` to impl-2 in PA. A cascading revoke reports `members_removed: 0`, and impl-2 keeps `reviewer`, which may widen the decisions it may answer.

**Change.** Record the roles a grant added: a `membership_grant_role` row, or `grant_roles` in the `grant.used` payload. In the cascade, emit `member.updated` removing exactly those roles if the membership still has them. Extend `TestGrantCascade` to a named agent that was already a member.

**Live check.** As above, with impl-2 already a member. After the cascade, `member.get PA impl-2` still lists `reviewer`.

### S-04 · should-fix · Removing a scope leaves live sessions holding it for up to 24 h

**Evidence.**
- `internal/identity/machine.go:527` updates only `credential … WHERE kind = 'machine_token'`.
- A session token copies its scopes at start (`internal/identity/session.go:270`, `Scopes: c.Actor.Scopes`).
- `Recheck` refreshes the actor from the session token's own row (`internal/auth/identify.go`, `ReadCred` reads `c.scopes`).
- `SessionLife` is 24 h (`identify.go:45`).

The plan says "live sessions keep theirs until restarted". That is right when a scope is added, unsafe when one is removed.

**What happens (inferred).** An admin removes `decide`, `propose` or `provision` from a misbehaving agent's machine. Its live session keeps answering, proposing or provisioning for up to a day.

**Change.** When `machine.update` removes any scope, apply the intersection to the machine's live session tokens in the same command. Ending them, with `session.ended` and the reason `scopes_narrowed`, also works. Added scopes still wait for a restart. Add a test that a narrowed live session gets `scope_missing` at once.

**Live check.** In the demo after step 6, remove `decide` from box-a through `machine.update`. impl-1's live session still answers a `technical` decision.

### S-05 · should-fix · `config.change` proposals can lower the floor, shown only as a raw path diff

**Evidence.**
- `notProposable` (`internal/proposal/target.go:207`) refuses admin access, the operator flag and humans. It looks at nothing inside a config.
- The config carries floor settings: `human_only` on transitions, `human_only_fields`, `awaits_human`, `decision_kinds[].answerable_by`, `answers_need_web`, `provisioning_grants`, `others_may_answer` and `review_by_other` (`internal/workflow/config.go`).
- `configDiff` and `diffValues` (`internal/proposal/what.go:179`, `:221`) list them as JSON paths. `ProposalCard.tsx:105-148` shows them with no warning and no tick.

R31 ("config edits stay floor-only") holds, since a human must approve. But ruling 6's principle, that no proposal grants what an agent may not hold, has no equivalent for config.

**What happens (inferred).** A proposal flips `workflow.transitions[4].guards.human_only` from true to false and `decision_kinds[2].answerable_by` from `["human"]` to `["any"]`, among other edits. The approver sees two lines of JSON paths.

**Change.** Classify floor-lowering diffs on the server (`ProposalView.warnings`: `human_only_removed`, `answerable_by_agents`, `answers_need_web_off`, `provisioning_grants_on`, and so on). Show each on the card as a warning to tick, as on the request card. Have the approval carry them in a `confirm` member that the hook checks. The simpler alternative is to make those paths not proposable.

**Live check.** Propose a config with `answers_need_web: false` and one transition's `human_only` removed. The card approves it with no warning.

### S-06 · should-fix · A proposal stays approvable after its proposer is disabled, removed or revoked

**Evidence.**
- `Consume` (`internal/proposal/hook.go:53-120`) checks the approver, the operation, the open state and the hash, but never the proposer.
- `canApprove` (`internal/proposal/read.go:40`) and `whatLine` do not check it either.
- A cascading `grant.revoke` removes a grant-made agent's memberships, but its pending proposals stay in the queue.

**What happens (inferred).** An agent whose machine was revoked for misbehaving still has its pending `member.update` and `config.change` proposals in the Approve tab. They read as live, and a human can approve them up to 7 days later. For a stale `machine.add`, the approval creates a machine whose code nobody collects.

**Change.** Mark a proposal on read, and refuse it in `Consume`, when its proposer is disabled, is no longer a member of the proposal's workspace, or has no live machine with `propose`. Use `409 request_closed` with the state `proposer_gone`, or auto-withdraw it inside `principal.update`, `member.remove`, `machine.revoke` and the grant cascade. Show "proposer no longer active" on the card.

**Live check.** coord-1 proposes. Revoke coord-1's machine and disable coord-1. lead still approves the proposal (201).

### S-07 · should-fix · Anonymous requests write permanent rows and events, never swept; one list reads them all into memory

**Evidence.**
- `request` (`internal/identity/enrolment.go:550-603`) writes an `enrolment_request` row, a `credential` row and an `enrolment.requested` event into the hash-chained instance stream, with the caller's note, host label and agent text.
- The plan says "Expiry is derived on read: nothing was granted, so nothing is swept" (plan line 66). Expired rows keep `state = 'pending'` forever, and so does the partial unique index (`07000_enrolment_request.sql:47`).
- `listRequests` (`enrolment.go:774-799`) reads *every* row of a state, then pages in memory. `state=expired` grows without bound.

**What happens (inferred).** The global cap allows about 50 requests per 10 minutes, so up to about 7,200 unauthenticated rows and chained events a day. Each carries up to 300 characters of the caller's text, which nobody can remove from the chain. An admin's `enrolment.list?state=expired` gets slower and larger over time.

**Change.**
- Sweep expired, unapproved requests and their credentials after a retention period (24 h, for example). This is bookkeeping, as R17's code voiding is.
- Write `enrolment.requested` without the note (keep it in the row only), or write it only on approval or denial.
- Page `enrolment.list` in SQL (`LIMIT` and a keyset).

**Live check.** On a fake clock, make 100 requests from 20 addresses and let them expire. `SELECT COUNT(*) FROM enrolment_request` and the instance event count both keep them.

### S-08 · should-fix · The 50-request global pending cap is cheap to fill, which blocks every `enroll --request`

**Evidence.** `internal/auth/request.go:31-34` sets 5 requests per prefix per 10 minutes, 3 pending per prefix and 50 pending in all. `PrefixKey` (`:51`) counts IPv6 per /64.

**What happens (inferred).** One IPv6 /48 holds 65,536 /64s. Seventeen IPv4 /24s are enough too, as is one local process forging addresses (S-09). Any of these keeps 50 requests pending at all times, so every legitimate `baton enroll --request` gets `429 rate_limited`. The admin's `machine.add` code path still works.

**Change.** Count IPv6 at /48 for the per-prefix limits. Reserve part of the global cap (10 of 50, say) for prefixes seen before (`addressSeen`). Give admins "deny every pending request from this prefix" on the Approve tab.

**Live check.** With `--trusted-proxy` at its default, send 50 requests from loopback with `X-Forwarded-For` rotating across 17 /24s. A request from a real device then gets 429.

### S-09 · should-fix · The request's address facts trust `X-Forwarded-For` from any local process by default

**Evidence.** `internal/config/config.go:73` trusts 127.0.0.0/8 and ::1 as proxies by default ("which trusts every local process", `:92`). `clientAddr` (`internal/httpapi/credential.go:196`) then believes the forwarding header. The follow-up builds new decisions on that address:
- `address_seen` and the `new_address` tick (`enrolment.go:328`);
- the throttle key (`:436`);
- the request's `client_address`, which the pickup is bound to (`machine.go:701`).

**What happens (inferred).** A local agent process, the usual case when agents run beside the server, can claim the admin's LAN address. The card then says "seen before" and asks for no `new_address` tick. It can also rotate addresses past the throttles (S-08). This default comes from slice 1, but this follow-up is the first to show the address to a human as a trust signal.

**Change.** Mark a request whose address came from a forwarding header ("via a proxy header from 127.0.0.1") and treat it as unseen. Alternatively, make the default trusted-proxy list empty when the public URL is not behind a proxy. Note it in the README's agent-setup section.

**Live check.** `curl` `enrolment.request` from loopback with `X-Forwarded-For: <an address prefix a session used>`. `enrolment.get` shows `address_seen: true`.

### S-10 · should-fix · `provision` and `propose` start ticked on the request card with no warning

**Evidence.**
- `initialGrant` (`web/src/lib/approvals.ts:103`) unticks only `decide`.
- `warnings` (`:155-166`) warns only for `decide`.
- On the server, `approveRules` asks for a tick only for `decide` (`internal/identity/enrolment.go:1141`).

**What happens (inferred).** An anonymous device asks for `read, write, propose, provision`, and approving with the defaults grants both. `provision` lets the agent use any grant that names it. `propose` puts admin proposals in front of humans.

**Change.** Start `propose` and `provision` unticked. Add warnings with ticks (`propose`, `provision`) on the card. Add the matching `need(...)` in `approveRules` and the enum in `EnrolmentApproveBody.Confirm`. Extend `ui_decide_unticked` and `TestApproveNeedsTicks`.

**Live check.** `enroll --request --scope read,write,provision`. On `/approve`, the card shows no warning, and Approve grants `provision`.

### S-11 · should-fix · A grant may give `propose`, which ruling 9 forbids: the plan contradicts itself

**Evidence.**
- Plan ruling 9 (line 223), accepted by R51: "humans give both [propose and provision], and no grant gives either."
- Plan section 2 (line 49) and section 4 (line 80) allow `propose` in a grant when it is named.
- The code follows sections 2 and 4: `GrantCreateBody.Scopes` enum `read,write,decide,propose` (`internal/api/grant.go:30`), `machineUseRules` (`internal/identity/grant.go:566`), `GRANT_SCOPES` (`web/src/pages/AdminGrants.tsx:38`).

**Change.** A coordinator ruling. The safer default, matching ruling 9, takes `propose` out of grants: the enum, the use rules and the form. Then no agent obtains the right to propose admin changes without a human giving it to that machine directly.

**Live check.** Grant with `scopes: [read, propose]`. `provision.machine_add` with `scopes: [read, propose]` returns 201.

## Nits

### S-12 · nit · The server's `omitted` keys are not the ones the UI reads (latent)

**Evidence.** `fitCard` counts `diff_changes`, `diff_values_cut` and `body_bytes` (`internal/proposal/read.go:390-423`). The UI reads `omitted.diff` (`ProposalCard.tsx:66`) and `omitted.body` (`approvals.ts:291`). The unit test pins the UI's key (`approvals.test.ts:214`).

**Effect.** It is latent, because every card the UI shows is read with `full=true` (`Proposal.tsx:33`, `ApproveTab.tsx:193`), and `useProposal` (full=false) is unused. If a cut card is ever shown, "And N more changes" never appears. A config change with more than 40 changes would then look complete.

**Change.** Use the server's keys in the UI, or delete `useProposal`, and pin the keys in the schema (`omitted` with named properties).

### S-13 · nit · The `user_code_prefilled` tick is enforced only in the UI

**Evidence.** `EnrolmentApproveBody.Confirm` lists `user_code_prefilled` (`internal/api/enrolment.go`). `approveRules` (`enrolment.go:1060-1145`) never requires it; it cannot know where the code came from.

**Change.** Say in the schema's doc that the server cannot enforce it, or drop it from the server's enum and keep it as UI state. That way nobody reads it as a server guarantee.

### S-14 · nit · The user-code check is not constant-time, and wrong codes sent to `approve` are not counted as misses

**Evidence.** `enrolment.go:1062` compares with `!=`. Misses are counted only on `enrolment.list?user_code=` and `enrolment.get` (`:479`, `:743`, `:837`), not when `enrolment.approve` refuses a wrong code.

**Effect.** It is not exploitable: there are 2.56·10¹⁰ codes and 10 minutes, and only an admin can call `approve`.

**Change.** Use `subtle.ConstantTimeCompare`, and count a wrong `user_code` on `approve` against the session's `Misses`.

### S-15 · nit · The request card shows an admin facts from workspaces it does not administer

**Evidence.** `factsOf` (`enrolment.go:280-318`) lists *all* the agent's live machines and reports `label_in_use` across the instance. `agent_exists` is true for any principal, a human handle included. Anyone can create a request that names any agent and any workspace.

**Effect.** An admin of PA learns the existence, machine ids and host labels of agents in workspaces it cannot see (`machine.list` and `principal.list` limit it to its own). Related: an admin of one requested workspace can deny a request that also asks for others.

**Change.**
- List only the machines listing a workspace the viewer administers, and count the rest.
- Compute `label_in_use` among those.
- Make `agent_exists` false, with `agent_is_human` instead, for a human handle.

### S-16 · nit · Two handle-existence oracles for agents

**Evidence.** `proposal.create` of `member.add` answers "No principal is named X" (`internal/proposal/target.go:268`). `provision.member_add` with `new_agent` answers "An agent, or another principal, is called X already" (`grant.go:712`).

**Effect.** Both give an agent a yes or no on any handle in the instance, which ruling R20 and `responsible_unknown_404` avoid elsewhere.

**Change.** Answer both cases alike, or leave the check to approval, where a human sees it.

### S-17 · nit · Duplicate workspace keys are accepted in request and approval bodies

**Evidence.**
- `EnrolmentRequestBody.Workspaces` (`internal/api/enrolment.go:40`) and `EnrolmentApproveBody.Workspaces` (`:219`) have no uniqueness rule.
- `byKey` (`internal/identity/rows.go:84`) does not remove duplicates, so `t.ws` and the machine's `workspaces` may hold one id twice.
- The roles map keeps the last role, while the card lists both.

**Change.** Refuse a repeated workspace key with `validation_failed` in both bodies. Remove duplicates in `byKey`.

### S-18 · nit · Bidi and control characters are allowed in the anonymous note

**Evidence.** Stage 2 refuses only NUL and invalid UTF-8 (`internal/core/stages.go:25`). The note is anonymous text shown on the approval card.

**Change.** In `enrolment.request`, refuse or strip C0 and C1 controls and the bidi overrides and isolates (U+202A to U+202E, U+2066 to U+2069) in `note`. Alternatively, render the note with `unicode-bidi: plaintext` and show control characters as visible escapes.

### S-19 · nit · A denial gives the anonymous device the handle of the admin who denied it

**Evidence.** `enrolment.go:645-646` puts the decider's handle in `detail` and in `who_can.principals` of `403 enrolment_denied`, which goes to a device holding no credential.

**Change.** Say "A human denied …" and leave `principals` empty.

### S-20 · nit · A pickup is not bound to any address when the granted binding is `off`

**Evidence.** `pickupBound` compares under `rq.Granted.AddressBinding` (`internal/identity/machine.go:701`).

**Effect.** With `off`, which the approver must tick, the request code and the install id are enough from anywhere. The install id is shown on the card and in `enrolment.requested`.

**Change.** Bind the pickup itself to at least the request's subnet, whatever binding the machine is given.

### S-21 · nit · A request whose code is already void can still be approved

**Evidence.** `approve` updates the credential (`enrolment.go:1265`) whatever its `failed_attempts`. A void code can never pick up, so `/approve` then waits until the pickup deadline.

**Change.** In `authorizeApprove`, refuse with `409 request_closed` (state `void`) when the request's credential is void.

### S-22 · nit · Machines provisioned under a grant outlive it, without limit

**Evidence.** `ProvisionMachineAddBody.ExpiresInDays` allows up to 3,650 days, or never when absent (`internal/api/grant.go:181`). The grant itself lasts 1 to 30 days.

**Change.** Cap a provisioned machine's token expiry, by default the grant's expiry plus a margin, unless the grantor sets a longer `machine_expiry_days` ceiling on the grant.

### S-23 · nit · `npx` fetches Playwright outside the lockfile and runs `sudo`; the apt key's fingerprint is not pinned

**Evidence.**
- `.github/workflows/check-all.yml:83` runs `npx --yes "playwright@$version" install-deps`, which downloads `playwright` from the registry outside `package-lock.json`'s integrity hashes and runs `apt-get` through `sudo`.
- `:61` trusts whatever key `postgresql.org` serves.

**Change.**
- Run `npm ci` in `web/` first, then `npx playwright install-deps chromium webkit` from `node_modules`.
- Check the key's full fingerprint, as postgresql.org publishes it (it ends `ACCC4CF8`), with `gpg --show-keys` before trusting it.

## Checked and holding

These are what I traced and found sound. Each is still inferred, not run; the tests the results cite cover most of them.

- **The human-only floor.**
  - A proposable operation must be a floor write, and the registry refuses to start otherwise: `validateProposable` (`internal/registry/registry.go`) and `IsFloor` (`spec.go`, pinned by `floor_pinned`).
  - The hook refuses an approver that is not a human in a web session, even with core's checks off (`hook.go:54-57`, `proposal_floor`).
  - `enrolment.approve` and `.deny`, `grant.create` and `.revoke`, and `machine.update` are web-only `Admin` operations.
  - `provision.*` take only an agent session with `provision`.
  - `grant.create` and `enrolment.approve` are not proposable.
  - `app.New` refuses to start without the hook (`app.go`, `proposal_hook`).
- **The request code.**
  - 128 random bits from `crypto/rand` (`auth.NewRequestCode`, `clock.Secret(16)`), stored as a hash.
  - Compared in constant time against a row found by the credential id (`identifyCode`), never by the secret.
  - Void after 5 wrong secrets. Single use (`checkRequest`).
  - Never in an event: `enrolment.requested` names only the credential id.
  - The CLI keeps it in memory, leaves it out of `--json`, and `baton call enrolment.request` is refused.
- **The user code.**
  - 8 letters of RFC 8628's 20, drawn without bias (`x < 240`, `enrolment.go:217-233`).
  - One per pending request (partial unique index).
  - 10 minutes by the server's clock. Approval and denial each happen once (conditional updates, `approve_once`).
- **The throttle before any lock.** `enrolment.request`'s `Prepare` checks the in-memory window, then the caps on the reader pool, then the caps again under the lock (`enrolment.go:428-468`; R57).
- **Pickup.** It must come from the same install id, address (under the binding) and host label, checked before the lock. A mismatch voids the code and is recorded (`machine.go` `pickupBound`). The pickup deadline is the later of the request's expiry and 2 minutes after approval.
- **The proposal hash.**
  - SHA-256 over canonical JSON (RFC 8785) of the *decoded* body and the path parameters, with `expected_version` in and `proposal` and `idempotency_key` out (`core/proposal.go` `ProposalHash`). Unknown members are refused before hashing (`DisallowUnknownFields`).
  - Consumed under the operation's lock, after the operation's own checks. The operation must match, and the workspace must match for workspace operations.
  - Replays are idempotent, and a second approval gets `request_closed`. A moved object reads stale, and approving it applies nothing.
- **Grants.**
  - `used_count` is checked in Rules under the instance lock, and the `UPDATE … AND used_count < max_count` is conditional (`useGrant`).
  - A use never gives admin access, the operator flag, a human or `provision`.
  - The grantor is rechecked at each use: disabled, still an admin of each workspace, an operator for new agents, the switch on (`commonLimits`, `authorizeUse`).
  - Only the grantee uses a grant, and any other caller gets the same 422 as for an unknown grant.
  - The cascade revokes machines and ends their sessions in the same command (gaps: S-02, S-03).
- **R50.** With `others_may_answer` off, only the addressed human answers, or an admin after escalation. This now covers delegating too (`decision/authority.go`, `answer.go`).
- **XSS.**
  - The request note, the proposal reason, the deny reasons, the body fields, the body JSON and the diff values all render as React text.
  - The one markdown path is the note behind its guard, and it goes through markdown-it with `html: false`, then DOMPurify with an allow-list (`web/src/lib/markdown.ts`). The task marks add only `span[data-task]`.
- **CI.**
  - The only trigger is `workflow_dispatch`, with `permissions: contents: read` and `persist-credentials: false`.
  - The four actions are pinned by commit, caches are off, there are no secrets, and the `quick` input reaches the shell through `env`, never interpolated into the script (`check-all.yml`). Gaps: S-23.

## Not covered

- Anything that needs running: every live check above, the soak and the timing.
- The idempotency store's handling of `secret` fields on `proposal.collect` and `provision.machine_add` replays. The code is slice 1's mechanism, and I did not re-read it.
- `internal/apitest` and the demo script, read only where the results cite them.
