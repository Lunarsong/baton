# Rename step plan: completeness review

**Summary.** The name map in section 2 is close to complete, and every OpenAPI hit traces to one of its rows. One stored value is missed: `credential.revoked` events say `"reason": "machine_revoked"`, and no rename row reaches them. Once the owner's database applies 07100, history holds both spellings for good. That is the one blocker.

The larger problem is the test list. Several of `TestNoOldNames`'s scans cannot fail on a missed name, or fail on a correct build:
- scan 6 runs inside `go test`, before `check-all` builds the bundle it scans;
- scan 7's allowlist leaves out the kept names that ruling 5 and section 3.5 keep, and it reads no prose;
- scan 4 shares section 2's blind spots (RS-I09).

The other should-fixes are knock-ons of rulings 1 and 3 that the plan names in one place and not in another:
- the agent split leaves Server admin's *Disable*, the only web path to disabling an agent, with nothing to call;
- four "nothing exists yet" checks pass vacuously after the split;
- several outward names are missing from the tables, among them two actor decode sites, `who_can.credential` and a floor check's field;
- 2c's plan would add a second `TestUpgradeFromFollowupWorld` to the same package.

- **Lens.** Completeness and consistency against the code: every outward `machine`, scope-as-permission and principal-as-agent name, with no alias, dual read or fallback (R98). The plan is also read against R97, R98, R103, R109 and the proposals-step review.
- **Method.** Read the plan at aaf9af2 and the code at fd7416b in the `rename-step` worktree. Used `git grep` and `sed` over `internal/`, `cmd/`, `web/src`, `web/e2e`, `tools/`, `scripts/`, `demo/`, the README and the fixtures, and a short Python pass over `api/openapi.json`. **Nothing was built or run.** Every statement about behaviour is **inferred from code, not run**.
- **Overlap.** The [integrity review](rename-step-review-integrity.md) is committed. Where a finding here meets one there, it says so and keeps only what it adds. RS-I02 covers 5.1 step 11's heads, so that is not repeated here.
- **Ids.** RS-C01 to RS-C21. Plan references are to `docs/phase-2/rename-step-plan.md`, by section, row id or line.

| Id | Severity | Finding |
|---|---|---|
| RS-C01 | blocker | `credential.revoked`'s `$.reason` value `machine_revoked` is in no rename row |
| RS-C02 | should | Scan 6 runs before the bundle exists, and disagrees with the W table on what may stay |
| RS-C03 | should | Scan 7 fails a correct build, reaches no prose, and only scan 1 has a guard |
| RS-C04 | should | Ruling 1's knock-ons: an identity check, three registry event lists, web words and an invalidation |
| RS-C05 | should | Ruling 3 says Server admin reads `agent.list`; W7 does not, and agents lose their *Disable* |
| RS-C06 | should | Removing `kind` (F8) also breaks every human creation |
| RS-C07 | should | Fix texts send agents to `principal.create` and `.update`; the split's test covers get and update only |
| RS-C08 | should | Four "nothing exists yet" checks pass vacuously after the split |
| RS-C09 | should | The floor check `proposal_own_machine` reads `body.agent`, which F9 removes |
| RS-C10 | should | `who_can.credential` and refusal details say `machine_token` and "machine token" |
| RS-C11 | should | Two actor decode sites in `internal/decision` are missing from 3.5, and a miss there is silent |
| RS-C12 | should | Web names the W table omits |
| RS-C13 | should | CLI runtime text is unscanned, `configdir.go` is allowlisted whole, guard descriptions meet scan 7 |
| RS-C14 | should | R3 cannot rename `principal.create` records without reading the response body |
| RS-C15 | should | The kept configuration directory cannot start a session as committed |
| RS-C16 | should | `seed`, `workflow`, `secevent` and design.md have no owner; T5 misses four packages |
| RS-C17 | should | Parts of PS-02, PS-13 and PS-33 are carried by neither plan |
| RS-C18 | should | 2c's plan adds a second `TestUpgradeFromFollowupWorld` to the same package |
| RS-C19 | nit | Small names missing from the tables |
| RS-C20 | nit | The slice 5 claim, the other plans' footers, and stale numbers in the proposals plan |
| RS-C21 | nit | `fetch-depth: 0` is described as present; the workflow has none |

## 1. Stored history

### RS-C01 · blocker · `credential.revoked`'s `$.reason` value `machine_revoked` is in no rename row

As RS-I08 found, revoking a connection writes `credential.revoked` with `"reason": "machine_revoked"`, and no row renames it. This finding adds why it is a blocker, who reads it, and a correction.

**Evidence.**
- `internal/identity/machine.go:808` calls `revokeCreds(c, auth.EndMachineRevoked, …)`. `revokeCreds` writes `{"credential", "kind", "reason": reason}` (`internal/identity/rows.go:407`).
- The pinned slice 1 fixture holds two such events (`internal/apitest/testdata/slice1-world.json`).
- C2 renames the constant at `auth/identify.go:64`, so every later revocation writes `connection_revoked`. P6 renames `$.end_reason` in `session.ended` only, and 2.3's "Not rewritten" line keeps every unmatched payload byte for byte.
- **No planned check fails on it.** The oracle is written from section 2 (section 4), and scan 4 reads "every path of the rename table" (line 484).
- **Correction to RS-I08.** `event.read` is workspace-scoped (`/v1/workspaces/{ws}/events`, `register.go:329`), and `credential.*` and `session.started` are written to the instance stream (`rows.go:407`, `session.go:296`). No operation serves instance-stream payloads today: `grant.get` and `enrolment.get` read single fields.
- **The outward reader is slice 5's export,** which writes every stream out as JSON Lines (`slice-5-plan.md:117`). The export would carry both spellings.

**Why a blocker, where RS-I08 says should.** Section 8's *Pins* fixes 07100 once the owner's database applies it, and R103 says "after release, never again". After the owner's upgrade the two spellings are permanent. No test catches the gap first.

**Fix.**
- Add P12 to 2.3: `$.reason` in `credential.revoked`, value `machine_revoked` → `connection_revoked`. The value is fixed by code, so no user text is touched.
- List `session.started`'s `$.started_with.credential` with ruling 5's kept names, as RS-I08 says. It always says `machine_token` for an agent run, old and new alike, so it is consistent.
- Update section 2's counts (line 224) and the oracle's list.

## 2. Whether the scans can fail

### RS-C02 · should · Scan 6 runs before the bundle exists, and disagrees with the W table

**Evidence.**
- Scan 6 is part of `TestNoOldNames`, a Go test (line 486). `scripts/check-all.sh` runs `go test` at step 2 (`:134`, `:136`), and builds the UI at step 5 (`:153`).
- `web/dist` holds only `.keep` in a fresh checkout (`.gitignore:17`, `:18`). So in CI, scan 6 has nothing to scan and passes. On a developer's machine it scans whatever bundle was built last.
- Scan 6 allows "only the R102 route" in the bundle. Minification keeps object keys, CSS module class names and DOM ids. The W table renames none of these:
  - `keys.machines` and `keys.myMachines` (`api/queries.ts:16`, `:17`);
  - `machines` in `teamRows`'s input (`lib/team.ts:61`) and in `DecideScope` (`lib/addressees.ts:102`);
  - the form id `add-machine` (`team/Connections.tsx:381`, `:388`, `:395`);
  - CSS classes `.machines` and `.machine` (`pages/Me.module.css:43`, `:52`; `team/Connections.module.css:7`, `:16`, `:23`).
- Read literally, scan 6 then fails a build that followed the W table exactly.

**Fix.**
- Move the bundle half of scan 6 into `web/scripts/check-bundle.mjs`, which `npm run build` already runs after every build, with a case in `check-bundle.test.mjs`.
- Say what it looks for: old operation names, routes, keys and values from section 2. Say that identifiers, object keys, class names and DOM ids are internal, or add them to the W table. Either way, scan 6 and the W table must agree.

### RS-C03 · should · Scan 7 fails a correct build, reaches no prose, and only scan 1 has a guard

**Evidence.**
- Scan 7 looks for "old event and operation names and old JSON keys inside string literals" under `internal/` and `cmd/` (line 487). Section 2's count lists `machine` and `machine_token` as old keys.
- The allowlist names "one storage-names file in `internal/core`" and `cli/configdir.go` (lines 491, 492). But ruling 5 and 3.5 keep these literals elsewhere, correctly:
  - `machine_token` as a credential row kind: `auth/token.go:32`, `:47`; `auth/identify.go:272`; `identity/machine.go:557`, `:650`, `:808`, `:1092`; `identity/principal.go:332`; `apitest/cast.go:174`; `apitest/real.go:294`;
  - the stored actor key: `check/verify.go:150` (`json:"machine"`), which 3.5 says "keeps reading storage".
- So a correct build fails scan 7, or B1 moves every one of these through the core file, which the plan never says, or adds allowlist entries, which "needs the coordinator" (line 496).
- Line 487 does not say whether `_test.go` files are read.
- **No scan reads prose.** Scan 3 reads codes, default fixes and constructor texts. C4 names its `proposal` and `auth` texts by line, but `identity/*` without lines. These computed `identity` texts reach callers, and nothing checks them:
  - `SetTarget("machine", m.ID)` (`identity/machine.go:421`, `:720`, `:788`) makes a version conflict on a connection say "machine m_… is at version 3" (`core/cmd.go:355`);
  - `notFound("Machine", …)` (`machine.go:360`, `:419`, `:433`, `:779`, `:786`) says "Machine m_…" in a 404;
  - `identity/issue.go:32` to `:45`, `identity/session.go:76` and `:416`, and `identity/grant.go:616`.
- The only guard, `r98_names` (line 451), proves scan 1. Scan 4 shares section 2's blind spots (RS-I09).

**Fix.**
- Define scan 7's patterns: quoted operation and event names, `"machine":`, `json:"machine…"`, and a quoted `machine_token`. Add every ruling 5 and 3.5 site above to the allowlist now, by file and line pattern.
- Add the word *machine* in non-SQL string literals to scan 7, with SQL literals skipped. Or list C4's `identity/*` sites by line, as the other rows do.
- Give each scan a seeded case: one planted old name per scanned artefact, which the scan must report. A scan that matches nothing then fails.

## 3. Rulings 1 and 3: what else they touch

### RS-C04 · should · Ruling 1's knock-ons are not in the contract commit

**Evidence.**
- `internal/identity/check.go:22` and `:23` ("a principal without its principal.created") require `principal.created` for every principal row. Under ruling 1 an agent's creation is `agent.created`. So `audit verify` fails for every agent: on every migrated fixture, and on a fresh database once `agent.create` runs.
  - Section 8's contract commit names `identity/check.go:24` and `:76` only (line 561).
- The registry's `Events` lists still say `principal.created` where an agent is created: `principal.create` (`internal/api/register.go:121`), `enrolment.approve` (`:471`) and `provision.member_add` (`:552`).
  - `principal.created` stays a valid name for humans, so `TestNoOldNames` cannot flag these.
- Web words:
  - `lib/problem.ts:24` has words for `principal.updated`, and none for `agent.created` or `agent.updated`;
  - its `operationWords` (`:57` onwards) have `principal.create` but nothing for `agent.create` or `agent.update`, which RS-C07's fix texts will name;
  - W5 lists only the `machine.*` words.
- `pages/approve/requests.ts:87` invalidates the `machine.` and `principal.` prefixes after an approval that may create an agent. W2 renames `machine.` but adds no `agent.`, so `agent.list` stays stale after an enrolment approval.

**Fix.**
- Add to the contract commit:
  - the identity check, split: humans need `principal.created`, agents `agent.created`;
  - the three `Events` lists;
  - a registry test that every operation that may create or update an agent declares `agent.*`.
- Add to W5 the words for `agent.created`, `agent.updated`, `agent.create`, `agent.update` and the `connection.*` operations. Add `agent.` to W2's invalidation.

### RS-C05 · should · Ruling 3 names Server admin; W7 does not, and agents lose their *Disable*

**Evidence.**
- Ruling 3 (line 609): "Team and Server admin read `principal.list` and `agent.list`". W7 names `pages/Team.tsx` and `lib/team.ts` only. W1 lists `ServerAdmin.tsx:89` and `:245` as route renames.
- Server admin lists every account with `principal.list`, fetches cut rows with `principal.get` (`ServerAdmin.tsx:77`, `:78`; `api/queries.ts:99` to `:101`), and says "people and agents" (`:125`).
- Its *Disable* and *Enable* (`:196`) send `PATCH /v1/principals/{handle}` (`:89`). It is the only web page that disables an agent. `principal.update` is web-only, for operators (`register.go:132` to `:134`), and 2.1 gives `agent.update` the same rules (line 63).
- Followed as tabled, agents leave Server admin's list, and no page sends `agent.update`. Disabling "ends its sessions and revokes its tokens" (`register.go:133`), across every connection. The operator is left with revoking connections one by one on Team, and cannot re-enable a disabled agent at all. No Playwright case covers it.
- Server admin also creates accounts with a *Kind* select and `POST /v1/principals {kind, …}` (`:235` to `:245`).
- The member dialog finds a typed handle's `kind` in `principal.list` (`team/MemberDialogs.tsx:99` to `:103`). Without agents there, and without `kind` (F8), it offers human access, and adding an agent member is refused.
- `web/e2e/09-members.spec.ts:18` to `:20` asserts that behaviour, and `18-accounts.spec.ts` drives the *Kind* select. Neither is in T4.

**Fix.**
- Extend W7 to Server admin: list, whole row, create, and disable and enable through `agent.update` for agents. Extend it to the member dialog, which reads `agent.list`.
- Add an agent's disable and enable to Playwright 97, and 09 and 18 to T4.

### RS-C06 · should · Removing `kind` also breaks every human creation

**Evidence.**
- `PrincipalCreateBody` has `additionalProperties: false`, with `kind` required (`api/openapi.json`). F8 removes `kind`, so a body that still sends `"kind": "human"` is refused.
- Human creators that send it:
  - `demo/slice-2b-followup.sh:420`;
  - `web/e2e/support/api.ts:168` and `web/e2e/p08-notices.spec.ts:27`;
  - `tools/soak/world.go:262`;
  - `internal/apitest/real.go:245`;
  - `internal/identity/flow_test.go:32` and `:114`, `helpers_test.go:95`, `size_test.go:103`, `:150` and `:275`, `review_test.go:162`, and `principal_test.go:101` and `:102`.
- T3, T4 and T8 describe the work as "routes, operations, fields" and "old routes". `POST /v1/principals` stays valid for humans, so a route-led search finds none of these.

**Fix.** State in F8 that removing `kind` is breaking for humans too. List the human callers above in T3, T4, T5 and T8.

### RS-C07 · should · Fix texts send agents to `principal.*`, and the split's test is narrow

**Evidence.**
- Refusals about an agent that name an operation ruling 3 closes to agents:
  - `internal/identity/machine.go:244`: "an operator creates one with principal.create";
  - `:248`: "Enable it first with principal.update";
  - `internal/identity/grant.go:305`: "as principal.create does";
  - `:329`: "Enable it first with principal.update".
- `grant.go:325`, `:327` and `machine.go:246` also say "Name an agent principal".
- C4's rule is about *machine*, and `principal.create` is not an old name, so no scan reaches these.
- `TestPrincipalOpsAreHumanOnly` (line 462) checks that `principal.get` and `principal.update` of an agent get 404. Nothing asserts that `principal.list` returns no agent, that `principal.create` cannot make one, or that `agent.list` returns no human.

**Fix.**
- Rewrite these texts to `agent.create`, `agent.update` and "Name an agent", and list them in C4.
- Extend `TestPrincipalOpsAreHumanOnly` to list and create. Have it check that no refusal about an agent names `principal.create`, `.get` or `.update`.

### RS-C08 · should · Four "nothing exists yet" checks pass vacuously after the split

**Evidence.** These assert that an agent does not exist yet, through `principal.get`:
- `web/e2e/42-approve-request.spec.ts:21` (`coord-1`) and `:151` (`coord-2`);
- `web/e2e/45-grants.spec.ts:23` (`impl-4`);
- `demo/slice-2b-followup.sh:458` to `:459` ("principal.get coord-1 before any approval").

After ruling 3, `principal.get` answers 404 for every agent, so each check passes whether or not the agent exists. They name a route that stays valid for humans, so T3 and T4's "old routes" do not reach them.

In the same way, `web/e2e/support/api.ts:148` to `:150` decides whether to create an agent from `principal.list`. After the split it always tries, and the second call fails. That one at least fails loudly.

**Fix.** Point all five at `/v1/agents/{handle}` and `agent.list`, and list them in T3 and T4.

## 4. Outward names the tables miss

### RS-C09 · should · The floor check `proposal_own_machine` reads `body.agent`

**Evidence.**
- `internal/proposal/floor.go:60` refuses a `machine.add` proposal whose `d.machAdd.Agent` is not the proposer (guard `proposal_own_machine`, R82a). Its refusal names the field `body.agent` (`:63`).
- F9 removes `agent` from the body; P9 and P10 move it to `params.handle`. `floorProblem` already receives the params (`hook.go:139`).
- Q4 lists `what.go`, `read.go`, `target.go` and `collect.go`. C4 names floor.go's texts (`:61`, `:100`), not the check.

**Why it matters.** This is a floor path. The compiler forces a change at `:60`, but the plan does not say what the check becomes.

**Fix.**
- Add `floor.go:60` to Q4: compare `params.handle` with the proposer, at creation and again at approval. The refusal's field becomes `params.handle`.
- Re-point `TestMachineProposalOnlyForProposer` (`guardcases.txt:71`, `:72`) at a proposal whose path names another agent.

### RS-C10 · should · `who_can.credential` and refusal details say `machine_token`

**Evidence.**
- `internal/core/stages.go:125` to `:133`: `credName(registry.Machine)` returns `CredMachineToken`. `:298` puts it in `problem.WhoCan{Credential: …}`, an API field.
- Under ruling 5, `core.CredMachineToken` keeps its value. So `who_can.credential` keeps saying `machine_token`, while `x-baton.credentials` says `connection_token` (C3).
- `stages.go:111` and `:112`: `credLabel` says "machine token" in a refusal's detail ("… does not accept a machine token") and in its fix ("Use a machine token.", `:278`).
- C3 names `registry/spec.go:196`, the actor at the edge and `format.ts:117`. C4 names `stages.go:287` and `:291`. Neither names `:111` or `:133`.

**Fix.** Map `credName(registry.Machine)` to `connection_token` and `credLabel` to "connection token", and list both in C3 and C4.

### RS-C11 · should · Two actor decode sites are missing from 3.5, and a miss there is silent

**Evidence.**
- `internal/decision/model.go:428` to `:438` (`eventActor`, used for a decision's `raised.by`, `read.go:112`) and `internal/decision/read.go:135` to `:138` (`actorJSON`, for `changed.by`, `:127`) decode the stored actor straight into `api.Actor`.
- 3.5 lists `feed/read.go:434`, `entry/model.go:198`, `ticket/transition.go:731`, `identity/grant.go:1349`, `identity/enrolment.go:1101` and `proposal/read.go:395`, but not these two.
- Once F1 renames `Actor.Machine` to `Connection` (`json:"connection"`), these sites decode the stored key `machine` into nothing. No old name appears, so neither `TestNoOldNames` nor Playwright 98 sees it.
- `TestActorShownAsConnection` covers decision answers, which are built from columns (`answer.go:698`), not these.

**Fix.**
- Add both sites to 3.5.
- Add a source test under guard `actor_edge`: outside `api.ActorFromStored`, no `json.Unmarshal` targets an `api.Actor`.
- Extend `TestActorShownAsConnection` to `decision.get`'s `raised.by` and `changed.by`.

### RS-C12 · should · Web names the W table omits

**Evidence.** Beyond RS-C02's identifiers, the W table does not list:
- `pages/Login.tsx:15`: the end-reason key `machine_revoked`. It must be **replaced**, not joined by a second key, or the map reads two names;
- `pages/approve/RequestCard.tsx:198`: visible text "; no live machine";
- `pages/Proposal.tsx:137`: `p.operation === 'machine.add'` (Q4 names only `approvals.ts:557` to `:565`);
- the query keys `machine.list:${ws}:grantee` (`AdminGrants.tsx:344`), `${keys.team}:machines` (`api/queries.ts:83`) and `machine.provenance:${sig}` (`team/Connections.tsx:579`);
- response fields the regenerated types will flag, outside W4's list: `team/Connections.tsx:586` and `:593` (`u.machine`, `v.machine`), `Team.tsx:428` (`r.machine`), `Me.tsx:185`, `AdminGrants.tsx:379` (`machines_revoked`), and `team/Connections.tsx:105` (the `machine=` query of `session.list`).

**Fix.** Add these rows to W2, W4, W5 and Q4.

### RS-C13 · should · CLI runtime text is unscanned; `configdir.go` is allowlisted whole; guard descriptions meet scan 7

**Evidence.**
- Scan 5 covers `baton --help` and `baton ops` only. CLI errors and output are not scanned.
- `internal/cli/enroll.go:257` ("an agent's machine acts in one role per workspace") is outside L4's range (`:57` to `:206`).
- The allowlist exempts `cli/configdir.go` whole (line 492), but ruling 6 keeps only its two JSON keys (`:87`, `:88`). The file also holds user-facing errors: `:249` ("holds no server or machine token: enrol again") and `:276` ("enrol this machine again").
- Thirteen `guard.Declare` descriptions name old operations, for example `identity/machine.go:22` to `:33`, `cli/call.go:28` and `auth/touch.go:11`. They are string literals, so scan 7 flags them. 2.10 calls guard *names* internal, and says nothing of their descriptions.

**Fix.**
- Narrow the `configdir.go` entry to the two struct tags. Add `:249`, `:276` and `enroll.go:257` to L4.
- Scan the output of the CLI's existing error-path tests, or state that L4's list is the whole set.
- Say whether guard descriptions are rewritten or allowlisted.

## 5. The migration's inputs and the kept directory

### RS-C14 · should · R3 cannot rename `principal.create` records without reading the response body

As RS-I13 found, R3's "`target` gains `handle`" has no source. This adds the same problem for `op`.

**Evidence.**
- R3 (line 114) says "`op` as 2.1". O1 renames `principal.create` only when `kind` is `agent`.
- A record's `target` is the canonical map of path parameters (`internal/core/execute.go:171`). It is `{}` for every `principal.create`, human or agent. The request body is not kept, only its hash (`request_hash`).
- The pinned fixtures hold keyed `principal.create` records for both kinds, for example `fixture:dev-1` (a human) and `demo:impl-1` (an agent). The follow-up demo the new fixture runs adds more (`demo/slice-2b-followup.sh:420` for a human, `:437` for agents).
- Only `response_body.principal.kind` tells them apart. 07100 has no other way to choose between `agent.create` and leaving `op` alone.

**Fix.** State the rule in R3: a `principal.create` record becomes `agent.create` when `response_body.principal.kind` is `agent`; a `principal.update` record becomes `agent.update` when the principal its `target.handle` names is an agent. The oracle states the same.

### RS-C15 · should · The kept configuration directory cannot start a session as committed

**Evidence.**
- `internal/cli/session.go:174` to `:179` starts the session at `creds.Server`, the URL stored in `credentials.json`, and refuses any other `--server`. The kept directory records the fixture run's loopback port.
- `internal/cli/configdir.go:151`, `:182` and `:318` (`checkPrivate`) refuse a directory or file that other users may read. Git checks files out without their 0700 and 0600 modes.
- `TestConfigDirFromFollowupStillStarts` (line 475), `TestUpgradeFromFollowupWorld` step 7 (line 511) and the rename demo's step 6 (line 539) all start a session from it.

**Fix.** State that the test and the demo copy the kept directory to a temporary one and set 0700 and 0600. Then they either serve at the recorded URL or rewrite `server` in the copy. Rewriting changes no key ruling 6 protects.

## 6. Ownership and other plans

### RS-C16 · should · Four places have no owner, and T5 misses four packages

**Evidence.**
- Section 8's ownership lists cover none of:
  - `internal/seed` (T7, `seed/data.go:79`, `:80`);
  - `internal/workflow` (F18: `workflow/config.go:57`, `floor.go:164`; the config schema reaches the OpenAPI document);
  - `internal/secevent` (its tests assert `machine_mismatch`: `secevent_test.go:129`, `:168`);
  - `docs/phase-1/design.md`, whose *Changes since approval* records breaking I1 "at the contract step" (line 317; R103).
- T5 names Go tests in `apitest`, `identity`, `proposal`, `core`, `feed`, `cli` and `client`. Tests with old names also live in `internal/api` (`api_test.go`, `floor_test.go`), `httpapi` (`harness_test.go`, `errors_test.go`), `decision` (`acceptance_test.go:153`) and `secevent`.

**Fix.** Give `seed`, `workflow`, `secevent` and design.md's entry to B1. Add the four packages to T5.

### RS-C17 · should · Parts of PS-02, PS-13 and PS-33 are carried by neither plan

**Evidence.**
- **PS-13** has two halves. This plan carries `store/migrations → canon` and `ChainFields`. The `workspace → identity` half stays with the proposals step, but `proposals-step-plan.md:242` still says "There are no new package edges".
- **PS-33**'s second change, a test of the lock order on both engines, is in neither plan. `proposals-step-plan.md:119` still says "inferred from `lockWorkspaces`".
- **PS-02** asks the README's upgrade section to start by unloading the launch agent. T6 covers the README's lines 194 to 222 but does not say what changes there. Today that section says "Each slice's build upgrades the database it finds in place" (`README.md:194`) and ends "Start the server as before" (`:199`). With 07100 explicit, both are wrong: `serve` refuses, and `baton migrate` must run first.
- Section 10 says "Everything else in it, PS-14 to PS-26 included, stays the proposals step's" (line 640). That does not name these remainders.

**Fix.**
- In section 10, name the remainders: PS-13's `workspace → identity` edge and PS-33's lock-order test stay the proposals step's. Edit `proposals-step-plan.md:242` and `:119` in the same change.
- Give T6 the upgrade section's new content: unload the launch agent, back up, `serve`'s refusal, `migrate --plan`, `migrate`, `audit verify`, and reload.

### RS-C18 · should · 2c's plan adds a second `TestUpgradeFromFollowupWorld` to the same package

**Evidence.**
- This step adds `TestUpgradeFromFollowupWorld` to `internal/apitest/upgrade_test.go`, from `make-upgrade-fixture.sh --slice followup` (section 4, line 335).
- `slice-2c-plan.md:128` adds a test of the same name in the same package, from `--slice 2b-followup`, with "`migrate --plan` lists 08000 to 08006". Two functions of one name in one package do not compile.
- After this step and the proposals step, 2c's `--plan` lists 07100 to 07104 first, and 2c re-anchors on whichever lands last (R109b; map conflict 12).
- PS-27 asked for "a one-line note" in 2c's plan. None was made.

**Fix.** Add that note to `slice-2c-plan.md:128`: its fixture and test name follow the step it re-anchors on, `TestUpgradeFromFollowupWorld` is this step's, and its `--plan` list starts at 07100 and ends at 08007 (R109g #13).

## 7. Nits

### RS-C19 · nit · Small names missing from the tables

- `internal/seed/data.go:80`: the goal "A new agent machine is enrolled …". T7 names only `:79`'s title.
- `README.md:3`: "for an agent the machine, its host label and the session". T6 starts at line 14.
- "agent principal" in API docs: `internal/api/grant.go:32`, `:133`, `:220`, and the summary at `register.go:118`. This is principal-as-agent wording; F18 covers only *machine*.
- `GrantUse.Operation`'s enum `provision.machine_add` (`internal/api/grant.go:126`) and the example `"Machine retired"` (`api/machine.go:187`). Neither is a `doc:` string, so F18's wording misses them; scans 1 and 2 would catch them.
- `demo/slice-1.sh:381` and `:388` assert and print the value `machine_revoked`. T3 names routes, operations, fields and two lines of the follow-up demo.
- `tools/soak/main.go:485`: the soak report's key `machine_revocations`. It is the soak's own output, so the reviewer's call.
- `baton session show` prints a held session's stored `credential` (`cli/session.go:354`, `:364`), so an old `session.json` shows "machine token" until the next start. RS-I19 covers the embedded types.

### RS-C20 · nit · The slice 5 claim, the other plans' footers, and stale numbers in the proposals plan

- Line 35 says "Slice 5's plan already uses the new names (`provision_connection_add`, map row 172)". The slice 5 plan has no such name, and `slice-5-plan.md:70` still says "machine token". The new names are the map's recommendation (`rulings-to-plans.md`, row 172 and section 12). Say so.
- Only this plan and the proposals plan list "rename step 97 to 99" in their Playwright footers. The find, GitHub, 2c, 2d, 3, 4 and 5 plans and the map do not.
- The proposals plan's rulings, which section 10 says it updated:
  - ruling 1 says "2c's 08000 to 08006" (`proposals-step-plan.md:265`), where R109g #13 made it 08007;
  - ruling 2 says "Slice 3's 66 to 75 already overlap" (`:266`), where R103 moved slice 3 to 100 to 109 and its own footer says so.
- Section 10 says the proposals plan "pins 07000 to 07003 and 07100" (line 632). That plan says the rename step pins 07000 to 07003 (`proposals-step-plan.md:84`), as section 8 does. Section 10's bullet should match.

### RS-C21 · nit · `fetch-depth: 0` is described as present

Line 545 says the workflow "checks out with `fetch-depth: 0`". `.github/workflows/check-all.yml:41` uses `actions/checkout` with no `fetch-depth`, so the checkout is shallow and the demo fails in CI. Write that B2 adds it.

## 8. Checked and clean

- **The OpenAPI document.** Every "machine" in `api/openapi.json` traces to a row: paths (2.1), schema names and fields (F1 to F17), `info.description` and the bearer scheme's description (F18, `httpapi/huma.go:352`, `:368`), `x-baton.errors` (C1) and `x-baton.credentials` (C3).
- **Schema names.** F15's count matches: 19 `Machine*` and 2 `ProvisionMachineAdd*`.
- **Principal-as-agent fields.** The only API fields named for a principal that can only be an agent are `principal_created` in `EnrolmentApproveOut` and `ProvisionMemberAddOut` (F6) and the agent use of `Principal*` (F7, F16).
- **Scope as permission.** No visible "scope" in `web/src`. The CLI keeps `--scope`, and the field stays `scopes` (R98).
- **Stored rows.** Beyond R1 to R4, no table stores an operation name, event type or code. `security_event` has no operation column, and `proposal.proposed_credential` holds session-token kinds.
- **MCP tool tables.** None exists outside `spike/`. `cli/ops.go`'s table and the Go client's are built from the registry, so L2 and L6 cover them.
- **Test ids.** W6's eight match the source.
- **Numbers.** `web/e2e` holds 01 to 46, p01 to p22 and zz; no plan uses 97 to 99, and slice 3 is at 100 to 109. Migrations end at 07003, and `lastReleased` is 6003 (`05_released_test.go:43`), so contract step 2's pins hold. 07100 to 07104 sit in R103's range, below 2c's 08000 to 08007.
- **The proposals plan's edits.** Section 10's list is present in `proposals-step-plan.md`: summary and status, scope row 5, migrations 07101 to 07104, the I1 line, the tests and fixture (`--slice rename`), README, B1 and B3, cut lines, rulings 1 and 12, and the footer. RS-C17 and RS-C20 list what remains.
- **No legacy layer.** The plan keeps no alias, dual read or fallback beyond R109c's actor key and rulings 5 and 6's stored names. RS-C12's `Login.tsx` key is the one place a builder might add one.
- **`audit verify`** already opens the store without migrating (`internal/app/local.go:33`, `OpenStoreReadOnly`; `internal/cli/audit.go:135`), so ruling 13 needs no new open mode.
- **`TestChainHashGoldenVector`** exists (`internal/core/chain_test.go:37`), as 3.2 says.

## Disposition

Revised on 2026-10-15 by the plan's reviser. Each finding was checked against the code at fd7416b before it was acted on; nothing was run. **All 21 are accepted**: the blocker, all 17 should findings and all 3 nits. None is declined. RS-C18's fix text is corrected, as its row says. Where a finding offered two fixes, the row says which one the plan takes. Plan references are to [rename-step-plan.md](rename-step-plan.md) by section, row id or ruling number.

| Id | Severity | Disposition | Where the plan changed |
|---|---|---|---|
| RS-C01 | blocker | **Accepted,** with its correction to RS-I08. Confirmed: `identity/machine.go:808` and `rows.go:407`; the slice 1 fixture holds two such events | P12; 2.3 "Not rewritten" (`$.started_with.credential` kept, and no operation serves instance-stream payloads); 2.10 counts (91 rows); 4's residue scan; ruling 5 |
| RS-C02 | should | **Accepted,** taking "call them internal": object keys that are not API fields, CSS module classes and DOM ids are internal like Go identifiers, and are not added to the W table. Test ids stay in W6. Confirmed: `check-all.sh` runs `go test` before the UI build, and `web/dist` holds only `.keep` | 7 scan 6 (the bundle half moves to `web/scripts/check-bundle.mjs`, with a seeded case in `check-bundle.test.mjs`); 2.9 "Internal web names"; 2.10 exclusions; 8 B2; ruling 16 |
| RS-C03 | should | **Accepted,** taking "list C4's `identity/*` sites by line" over a scan of the word *machine* in every non-SQL literal. SQL fragments passed as `WHERE` clauses (such as `revokeCreds`'s, `identity/machine.go:808`) cannot be told from prose by their start, so that scan would need a long, brittle allowlist | 7 scan 7 (patterns stated; `_test.go` excluded; `guard.Declare`'s description skipped); 7's allowlist written out by file and line; every scan gets a seeded case; C4 lists the `identity` sites |
| RS-C04 | should | **Accepted.** Confirmed: `identity/check.go:22`, `register.go:121`, `:471`, `:552`, `lib/problem.ts:24` and `:57`, `requests.ts:87` | 2.2 "Every path that makes an agent writes `agent.created`"; W2; W5; 8 contract commit; 7 `TestAgentEventsDeclared`; Vitest `lib/problem.test.ts` |
| RS-C05 | should | **Accepted.** Confirmed: `ServerAdmin.tsx:89` and `:196` are the only web path to disabling an agent | 2.1 "Server admin and the member dialog read both lists"; W1; W7; T4 (09 and 18); Playwright 97; ruling 3 |
| RS-C06 | should | **Accepted.** Confirmed: `PrincipalCreateBody` requires `kind` with `additionalProperties: false` | 2.1; F8; T2, T3, T4, T5, T8; ruling 3 |
| RS-C07 | should | **Accepted** | 2.1 "Every refusal about an agent names `agent.*`"; C4; 7 `TestPrincipalOpsAreHumanOnly` |
| RS-C08 | should | **Accepted** | T3 (`slice-2b-followup.sh:458`, `:459`); T4 (`42-approve-request.spec.ts:21`, `:151`, `45-grants.spec.ts:23`, `support/api.ts:148` to `:150`) |
| RS-C09 | should | **Accepted.** Confirmed: `proposal/floor.go:60` and `:63`; `hook.go:139` passes the params | Q5; 7's re-pointed `TestMachineProposalOnlyForProposer` |
| RS-C10 | should | **Accepted.** Confirmed: `core/stages.go:111`, `:133`, `:278`, `:298` | C3; C4; 8 contract commit; ruling 5 |
| RS-C11 | should | **Accepted.** Confirmed: `decision/model.go:437` and `read.go:136` unmarshal straight into `api.Actor` | 3.5; 7 `TestActorShownAsConnection` and its source test under `actor_edge` |
| RS-C12 | should | **Accepted.** Each site confirmed in `web/src` | W1, W2, W4, W5; Q4 (`Proposal.tsx:137`) |
| RS-C13 | should | **Accepted,** taking "allowlisted" for guard descriptions: `guard.Declared()` has no caller outside `internal/guard`, so nothing shows them, and they are internal like guard names. L4's list is declared the whole set | L4 (`enroll.go:257`, `configdir.go:249`, `:276`); 2.10 exclusions (configdir's two tags only; guard descriptions); 7 scan 7 and allowlist |
| RS-C14 | should | **Accepted,** with a fallback: if the response holds no kind, the principal row named by its handle decides, and a lookup that finds nothing leaves `op` unchanged | 2.4 R3; 4's oracle; ruling 11 |
| RS-C15 | should | **Accepted** | 4's configuration directory row; 5.1 R13; 7 `TestConfigDirFromFollowupStillStarts` and `TestUpgradeFromFollowupWorld` step 7; demo step 6 |
| RS-C16 | should | **Accepted.** Each site confirmed | 8 B1 (`seed`, `workflow`, `secevent`, design.md's entry); T5; T7 |
| RS-C17 | should | **Accepted** | 10 "What stays the proposals step's, by name"; T6 (the upgrade section's new content); [proposals-step-plan.md](proposals-step-plan.md) section 4's lock order and test, section 7's table, section 9's README line and section 10's package edge |
| RS-C18 | should | **Accepted, with the fix corrected.** The finding says 2c's `--plan` "starts at 07100". Under R109b, 2c re-anchors on the step that lands last before it, the proposals step, whose fixture is already at 07104. So 2c's `--plan` lists 08000 to 08007 only, and its fixture and test name follow that anchor. The note says so | 10's last paragraph; [slice-2c-plan.md](slice-2c-plan.md) line 128, in a separate commit |
| RS-C19 | nit | **Accepted.** The soak's report key is renamed (`connection_revocations`), since the results quote it | T7 (`seed/data.go:80`); T6 (README line 3); F18 ("agent principal", the `GrantUse` enum, the example); T3 (`slice-1.sh:381`, `:388`); T2 (`main.go:485`); L5 (`session show`) |
| RS-C20 | nit | **Accepted.** The rulings map is a dated record and is left as it is | 1 "MCP tool names"; 10's pin bullet; [proposals-step-plan.md](proposals-step-plan.md) rulings 1 and 2; the Playwright footers of the find, GitHub, 2c, 2d, 3, 4 and 5 plans gain "rename step 97 to 99", in a separate commit |
| RS-C21 | nit | **Accepted.** Confirmed: `.github/workflows/check-all.yml:41` has no `fetch-depth` | 7's demo paragraph; 8 B2 |

**What needs the owner.** Nothing here reverses an owner decision; the coordinator can rule on all of it. RS-C05 keeps a capability the owner already has (disabling an agent from Server admin) rather than changing one.

---

**See also.**
- [Rename step plan](rename-step-plan.md), the plan reviewed, and the [proposals step plan](proposals-step-plan.md) it edits.
- [Integrity review](rename-step-review-integrity.md): RS-I02, RS-I08, RS-I09, RS-I13 and RS-I19 meet findings here.
- [Proposals step review](proposals-step-review.md): PS-01 to PS-13, PS-27 and PS-33.
- [Rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R97, R98, R102, R103, R109a to R109c, R109g #13 and #26.
- [Rulings map](rulings-to-plans.md): section 12, and conflicts 8, 10, 11, 12 and 26.
- [2c plan](slice-2c-plan.md), line 128, for RS-C18.

**Playwright numbers (R84c, R103, R109 and the rename plan):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91.

**Rulings this review reads against:** R97, R98 (no legacy layer), R102, R103 (07100), R109a (the fixture), R109b (the step), R109c (PS-02, PS-04, PS-06, PS-14), R109g #13 and #26.
