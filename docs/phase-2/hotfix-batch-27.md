# Hotfix batch 27: an operator archives a workspace, setup names the first one, and a proposal is checked when it's filed (R364)

## BAT-133

An operator archives a workspace and restores it, and setup names the first workspace instead of the server making Basic (R364). Product-wide (R147). This section is the server side; the web's Archive, its Archived list and the setup page are in the web section.

### Premise

Checked on the base, f1b19ae6:

- No operation archived or deleted a workspace: the workspace operations were `workspace.create`, `.list`, `.get` and `.storage` (internal/api/register.go:208, :214, :218, :789).
- An empty instance's first start made BASIC: `Seed` called `create(ctx, e, basic())` (internal/seed/module.go:37, :45).
- `setup.complete` made the first operator admin, with role owner, of every workspace without an admin (internal/identity/account.go:147, :178), which on a fresh server was BASIC.

### What landed

- **workspace.archive and workspace.restore,** operators only, on the instance stream, each with its event (`workspace.archived`, `workspace.restored`). Migration 11400 adds `workspace.archived_at`, with its down; it is not pinned. Archiving an archived workspace is `409 workspace_archived`; restoring a live one is `400 validation_failed`.
- **What archiving does.** Every session acting in the workspace ends (end reason `workspace_archived`), and its claims end as every session ender's do: revoked, or expired at their expiry (`claim.revoked`, `claim.expired`). A write in the workspace, a read by anyone but an operator, and a session naming it are refused `409 workspace_archived`, whose fix names `workspace.restore`; a non-member still gets 404. A write naming it in its body is refused too, once the caller's access is checked: `connection.add`, `connection.add_workspace`, `grant.create`, `provision.member_add`, `provision.connection_add`, `enrolment.approve` and `token.create`. An operator still reads it.
- **It leaves every list:** `workspace.list` (an operator's `archived=true` lists the archived ones, with `archived_at`), `auth.session`'s memberships (which the switcher lists) and every reader of an actor's memberships, Needs me, the digest, notices, session restarts' suggested roles, `session.list`'s admin reach and `ready_for=me`. Restoring brings each back.
- **The audit** checks that `archived_at` agrees with the workspace's last `workspace.archived` or `workspace.restored`.
- **Setup names the first workspace.** `setup.complete` takes `workspace_key` and `workspace_name`, checked by `workspace.create`'s rules (`400 validation_failed` names the field: the key's pattern, a key already used, a blank name), and makes that workspace with the Basic workflow, the operator its admin with role owner. It makes it through core's workspace maker (`core.WorkspaceMaker`), which app's `workspace-maker` module wires with `workspace.Maker`, in setup's own command: identity does not import workspace. app.New refuses to start without a maker. A first start makes no workspace; `--demo` still makes Project A, whose admin the operator becomes at setup. An existing server is unchanged.
- **Docs:** the API reference's rows for both operations, `workspace.list`'s `archived`, `workspace_archived` and `setup.complete`'s new fields; the install path and setup link notes; the README's quick start. gen-api regenerated the description and the web's types.

Guards: `workspace_archived_refused` and `workspace_archived_hidden` (core), `archive_ends_sessions` and `archive_audit` (identity), `seed_no_basic` (seed), `workspace_maker` (app), each with its guardcases rows.

### Deviations

- The test world (apitest) imports workflow: its PA and PB take `workflow.Normalise(workflow.Basic())` now that no BASIC is seeded to copy (the import graph lists the edge). The feature edges are unchanged.
- `workspace.archive` and `.restore` lock the instance stream, not the `{ws}` stream their path names: the instance records them, and archiving ends sessions whose other workspaces it locks too. TestRegistryDeclarations states the exception.

### Tests and their red runs

| Test | What it shows | Red run |
|---|---|---|
| TestWorkspaceArchiveAndRestore (identity) | the readers above before and after, sessions and their claims ended, writes refused, a non-operator refused, restore whole, the audit verifies | each guard off: `workspace_archived_hidden` (workspace.list still names PA; auth.session and ready_for=me list it), `workspace_archived_refused` (a write in PA accepted), `archive_ends_sessions` (no session ended); auth.session's check red on the code before the membership filter |
| TestArchivedWorkspaceBodyWrites (identity) | each body-named write refused | `workspace_archived_refused` off: `member.add` and the other writes accepted (`provision.connection_add` 201 with a grant of its own) |
| TestAuditVerifyArchivedAt (identity) | the audit finds an `archived_at` its events disagree with | `archive_audit` off |
| TestSetupNamesFirstWorkspace (identity) | setup's key and name rules; the named workspace alone, the operator its admin | red on the base; `seed_no_basic` off |
| TestSetupKeyTakenWithDemo (identity) | `--demo`'s PA: the key PA refused naming `workspace_key`; the operator admin of PA and the new workspace | mutant M4 |
| TestFirstStartSeedsNoWorkspace, TestDemoSeedsProjectA (seed) | no workspace at first start; `--demo` makes PA alone | red on the base; `seed_no_basic` off |
| TestNewRefusesWithoutWorkspaceMaker (app) | app.New refuses with no maker | `workspace_maker` off: app.New started |

The suites the change touched were fixed with it: plan section 2's list and the session enders' events (api), the floor (auth), the problem-code count, the residue scan's allowlist, the soak's setup, and the fixture-shape test, which now drives the seed and setup's unadmined loop in a `--demo` world.

### Mutants

Each restored and proved with cmp.

| Mutant | Killed by |
|---|---|
| M1 an archived workspace still in Needs me (needs.go:91 `LiveWorkspace` to `1 = 1`) | TestWorkspaceArchiveAndRestore, "Needs me still reads PA" |
| M2 a write accepted in an archived workspace (stages.go:726 and :952) | TestWorkspaceArchiveAndRestore, `ticket.create` 201 |
| M3 setup still making Basic (`Seed` makes `basic()` always) | TestFirstStartSeedsNoWorkspace, TestSetupNamesFirstWorkspace |
| M4 the key-taken check always false (`Maker.KeyTaken`) | TestSetupKeyTakenWithDemo, 500 for 400 |

### Checks

Each gated on the machine's load.

- gofmt: no file. `go vet ./...`: clean. TestImportGraph: passes, with the feature edges as on the base.
- gen-api, then check-api-drift: no drift; the API reference has a row for each of the 159 operations.
- Every package on both engines (`BATON_REQUIRE_PG=1`, scripts/with-postgres.sh, `go test -timeout 40m`, in four groups) at 0f5beb85: 63 packages, 52 ok and 11 with no test files, none failed.
- After 880ec5ca (the membership filter, which changes only what an archived workspace's members read, and only identity's tests archive one): guard-check, which first runs each package's whole suite with every guard on, on both engines: identity 258 cases, seed and app 42, workspace 56, core 98; every case as expected. The PostgreSQL red runs of this card's guards are among them: `workspace_archived_hidden`, `workspace_archived_refused` (both tests), `archive_ends_sessions`, `archive_audit`, `seed_no_basic` (its three tests) and `workspace_maker`. The cases marked ok* (`request_single_use`, `text_validation`) failed first on a 500, as before this card.

### Commits

| Commit | What |
|---|---|
| 43624d71 | workspace.archive and workspace.restore, operators only |
| eb7c28d9 | body-named writes, the archive audit check, more readers |
| 5ed53f18 | ready_for=me and provision.connection_add's refusal proved |
| 2ab32290 | the API reference's archive and restore rows, workspace_archived |
| 6da17d33 | setup names the first workspace, server side |
| 54bd9215 | setup makes the first workspace through core's maker; the suites green again |
| 0f5beb85 | the setup link names the first workspace, in the docs |
| 880ec5ca | auth.session leaves an archived workspace out |

## BAT-133, web

Product-wide (R147): every operator's setup page and Server admin. Recorded Mon  9 Nov 2026 18:49:37 GMT.

### What landed
- **The setup page** asks for the first workspace's name and key with the account (R364). The key is upper case as typed; its hint gives the rule and the ticket keys it makes ("Its tickets read STU-1, STU-2."), a character the rule never takes is named at once, and a short key or a missing name is caught before sending. setup.complete gets workspace_key and workspace_name, and the page lands on that workspace's board. The server's refusals (a key taken, as by the demo's PA) read in the house notice, with the fix.
- **Server admin:** each workspace row has Archive… beside Team of KEY. It asks first in the house dialog ("Archive PA?"), naming what archiving does: the workspace leaves every list, its agents' sessions there end, writes are refused while operators can still read it, and its history stays, to restore. Archiving tells how many agent sessions ended. An Archived section (workspace.list archived=true), shown while one exists, lists each archived workspace with when it was archived and Restore.
- **A workspace archived while someone is in it:** every refusal call() throws is heard (client onRefusal); workspace_archived reads the workspace list again, so the switcher drops it. Its fix reads "An operator restores it on Server admin; …" (uiText drops the API call beside it), and a page whose read is refused offers no Try again.
- The end-to-end operator names BASIC, Basic at setup, so the suite's world is as before.

### Tests and their red runs
- e2e 01-setup (updated, desktop, phone, WebKit): names the workspace, the key's live rule, axe; lands on /w/STU/board with no Basic beside it; the spent link with the fields filled; with the demo, PA taken is refused with its fix, then STU lands. Red on the base UI: all three fail at the Workspace key field.
- e2e 173-archive-workspace (new): Archive… asks, Cancel archives nothing, archiving drops PA from the switcher and the list without a reload, the Archived list shows when and Restore, Restore brings it back, axe on the page and the dialog; a page in PA archived mid-write shows the workspace_archived refusal with its fix and the switcher drops PA; a member's board read shows the refusal with no Try again. Red on the base UI: both fail (no Archive…; the fix carried the API call).
- Vitest: Setup.test.ts (landing on the named key, keyTypedError, keyHint), problem.test.ts (uiText of the workspace_archived fix), client.test.ts (onRefusal hears a 409 until stopped).

### Mutants (each restored, cmp OK)
- Archive without asking (the row button archives directly): killed by 173 "asked first", at the dialog's visibility.
- The archived workspace still in the switcher after archiving (no workspace.list invalidation): killed by 173 "asked first", at the switcher's PA option.
- The switcher not dropping it after a workspace_archived refusal (the onRefusal invalidation off): killed by 173 "while someone is in it", at the switcher's PA option.
- Setup sending no workspace key: killed by 01 "the setup link creates", at the landing URL.

### Checks
Web typecheck; full Vitest --maxWorkers=2, 149 files, 1316 tests; npm run build; web guard-check, 188 cases as expected; Playwright on 01, p10, 173, the Server admin specs (18, 77, 97, 99, 107, 158, p18, p35) and p01, desktop and phone, --workers=2, against a binary built with the UI (CGO_ENABLED=0): 78 passed; WebKit at 1280 on 01 and 173: 5 passed.

## BAT-131: proposal.create checks a proposed operation's body as the operation would

### Premise

Confirmed at f1b19ae6: approving a proposed move to wont-fix failed with "fields.wont_fix_reason has 228 characters; at most 200", a refusal filing it never gave.
- `proposal.create` already checks the body against the operation's schema (`decodeTarget`, `internal/proposal/target.go:52-67`, Huma's validator), the place (`placeTarget`, `:288`), the floor, `config.change` through `checkConfig` (`create.go:189`), and any check the operation registers (`core.ProposedCheckFor`, `create.go:181`).
- `ticket.transition`'s registered check, `checkProposedMove` (`internal/ticket/propose.go:51`), already refused a move along no edge (`proposableMove`, `:23-27`) and a missing required field (`workflow.Evaluate`, `:100-121`), but never ran the move's field checks: `checkFields` (`internal/ticket/fields.go:260`, the limit at `:232-233`), `checkRefs` (`:56`) and `checkImmutable` (`:472`), which `transitionRules` runs at `internal/ticket/transition.go:619-621`. Basic's `wont_fix_reason` holds at most 200 characters (`internal/apitest/basic.go:42`).
- No check was registered for `agent.create`, `member.*`, `connection.*` or `item.update`.

### What landed

- **A proposed move's fields:** `checkProposedMove` runs `checkFields`, `checkRefs` and `checkImmutable`, the functions the move itself runs, so the two cannot drift. Guard `proposed_field_values`.
- **The words:** `core.OnApproval` words each refusal as "Approving this proposal would fail: " and the operation's own detail, its fix the operation's own followed by "Make that change in the proposal's body and propose it again." The field is named in the proposal, as `body.fields.wont_fix_reason`. The existing proposal refusals (not proposable, required fields, review) keep their words.
- **Other operations,** under guard `proposed_rules`:
  - `agent.create`: a reserved handle (`reservedHandle`, split out of `checkNewHandle`). Whether a handle is taken stays with the approval, so a proposal tells an agent nothing of which handles exist (finding r-24).
  - `connection.add` and `connection.update`: scopes holding two arcs levels (`oneArcsLevel`). The confirmation of a power stays a person's, at approval: a proposal's body and hash leave `confirm` out, so an approver adds it with no `proposal_mismatch`, and an approval without it is refused `confirmation_required` (tested; no change was needed).
  - `member.update` and `member.remove`: the operations' own `Rules`, run on the membership as it stands, read without naming it as the proposal's target.
  - `item.update`: its owner, evidence, closed-ticket, drop-reason and blank-text checks move into `updateChecks`, which its `Load` runs (its `Rules` adds what they found) and the proposed check runs too. The proposed check judges the change as its approval does, a person's: a verified done without evidence is refused when filed, not stored assumed as the proposing agent's own change would be (F2). A ticket or item the workspace does not hold stays the proposal's own `invalid_reference`. `proposal.create` declares `not_member`, `evidence_required` and `ticket_closed`.
  - `member.add` gets nothing new: its rules read whether the handle exists and is a person, which r-24 keeps from a proposer. `connection.revoke` has no rules over its body. `template.edit`, `lint_allow.add` and `focus.change` were checked already, by their own registered checks. `config.change` runs its own check, the one `config.validate` runs (the fold, below; the review's R1).
- Left at approval: the version (`expected_version` is only required when filed), and the guards only an approver passes.
- API reference: `proposal.create`'s row says what is checked when filed, and what stays with the approval.

### Red runs

In the lane's evidence folder, both engines:
- `TestMoveProposalChecksFieldValues`, before the change: the 228-character `wont_fix_reason` was filed (201, `move_test.go:499`), on sqlite and postgres.
- `TestProposalsCheckedWhenFiled`, before the change: `agent.create` of `system` was filed (201, `filed_test.go:41`); with the member check's registration removed, `member.update` giving an agent arcs was filed (201, `filed_test.go:65`); before `item.update`'s check was registered, its drop without a reason was filed (201, `filed_test.go:79`).

### Mutants

Each restored and proved with `cmp`, both engines:

| Mutant | Killed by |
|---|---|
| The field limit not checked when filed (`checkFields` dropped from the proposed check) | `TestMoveProposalChecksFieldValues` (the 228 case, line 499) |
| The edge not checked when filed (`proposableMove` passes a missing edge) | `TestTicketMoveProposal` ("no edge", line 112) |
| The check copied rather than shared: a copy of the text limit, stricter (`>=`) | `TestMoveProposalChecksFieldValues` (exactly 200 characters refused when filed, line 505) |
| `item.update`'s shared check skipped when filed (its registration made nil) | `TestProposalsCheckedWhenFiled` (the drop without a reason filed, line 79) |
| `connection.add`'s proposal hash keeps `confirm` | `TestProposalsCheckedWhenFiled` (the approval with `confirm` refused `proposal_mismatch`, line 61) |

### Checks

- gofmt clean; `go vet ./...` clean; `gen-api` changed nothing and `check-api-drift` reports no drift (157 operations); `TestImportGraph` passes.
- Both engines (`BATON_REQUIRE_PG=1`, `with-postgres.sh`), all passing: `internal/proposal`, `internal/ticket`, `internal/workflow`, `internal/api` and `internal/core` (229 engine subtests each on sqlite and postgres, 333 top-level tests); `internal/httpapi`, `internal/workspace` and `internal/identity` (204 sqlite, 205 postgres, 216 top-level); `internal/apitest` (29 sqlite, 30 postgres, 32 top-level).
- `guard-check.sh ./internal/proposal`: a first run had `proposal_mismatch` on postgres time out after 5 minutes, during another session's timing window that froze the run. Rerun: 80 cases, every one as expected, `TestProposalBodyMustMatch` failing on both engines with the guard off; `code_reissued`'s two are ok* after a 500, which is that guard's own behaviour (its declaration says it fails as a server error), the same rows as the first run.
- After `item.update` and the `confirm` test, each gated, the same way: gofmt clean; `go vet ./...` clean; `gen-api` then `check-api-drift`, no drift (157 operations); `TestImportGraph` passes. Both engines, all passing, no PostgreSQL subtest skipped: `internal/proposal`, `internal/item`, `internal/identity`, `internal/api`, `internal/httpapi` and `internal/apitest` (269 sqlite and 271 postgres engine subtests, 308 top-level tests). `guard-check.sh ./internal/proposal`: 80 cases, every one as expected (2 ok* on `code_reissued`, as above).

### Tests

| Test | Grade |
|---|---|
| `TestMoveProposalChecksFieldValues` (new): 228 and 201 characters refused when filed, an undefined field and a reference to no entry refused, exactly 200 filed and approved | keep |
| `TestProposalsCheckedWhenFiled` (new): a reserved handle, two arcs levels on `connection.add` and `connection.update`, an agent member's arcs, an item's drop without reason, blank text, owner not a member and verified done without evidence, each refused when filed; fitting ones filed; a `connection.add` with an arcs level refused when approved without `confirm`, approved with it | keep |
| `TestTicketMoveProposal`, `TestTicketMoveApproval` (existing): a move along no edge and one missing its required field refused when filed; a good move filed and approved. They cannot be red without a mutant | keep |

### Not done

`item.update`'s closed-ticket check runs when filed but has no test of its own there: setting up a closed ticket costs more than the shared function needs, since the drop-reason test kills its skipping.

### Commits

| Commit | What |
|---|---|
| 5ccb1983 | A proposed move's fields checked as the move checks them; `core.OnApproval`; guard `proposed_field_values`; API reference row |
| e912633b | `agent.create` and `connection.add`/`update` checked when filed |
| 19add0b0 | `member.update` and `member.remove` run their own rules when filed |
| c46b35e7 | This record, first lane |
| 3d282f97 | `item.update` runs its own checks when filed, as the approving person's change; API reference row |
| a68baecd | A connection proposal's powers confirmed by its approver (test) |
| 9531a384 | This record, second lane |
| 939774c2 | Review: `proposal.create` declares the codes its shared checks answer; a filed refusal keeps the operation's own fix (tested) |
| f094abd3 | Fold: `config.change` checked when filed by its own check, the proposal package's copy deleted; `approval_no_exit` declared (tested) |

### BAT-131 review

**Direction:** the batch fits R364 and the coordinator's accepted limits: membership, references and immutable fields judged as they stand when filed, a handle taken left to the approval (r-24), and an `item.update` judged as its approving person's change (F2). The verdict is merge, with R1 routed to a fold lane.

| # | Severity | Finding | Verdict |
|---|---|---|---|
| R1 | medium, design | `config.change` is checked when filed by a copy: `checkConfig` in `internal/proposal/target.go`, with its own `answerers` and `kindsInUse`, runs `StateProblems`, `Validate` and `AuthorityProblems`, while `config.change`'s one check path (`checkConfig`, `internal/workspace/config.go`) also runs `arcProblems` and `arcTypeTaken`. A proposed config whose types name `arc` with no `arc_type` is filed (201, both engines) though `config.validate` refuses it `arc_type_taken`, so its approval would fail: the premise's case, for `config.change`. It predates this batch. | A fold lane: the workspace module registers `core.UseProposedCheck("config.change", …)` over its own `checkConfig`, and the copy goes. |
| R2 | medium | `proposal.create` did not declare `last_admin` and `no_eligible_answerer` (from `member.update`'s and `member.remove`'s rules) or `field_immutable` (from a move's `checkImmutable`), which the new checks answer. Proposing to remove the last admin answered an undeclared code, a 500 under test. | Applied at 939774c2: the three codes declared, `gen-api` run, and `TestProposalsCheckedWhenFiled` files that proposal (`last_admin`). The other two are declared from reading the code, untested when filed. |
| R3 | low | The tests checked that a filed refusal's fix says to propose it again, not that it keeps the operation's own fix: a mutant dropping it passed them on both engines. | Applied at 939774c2: `filedRefusal` checks the operation's own fix comes before the proposal's. |

**Judged, from reading unless a run is named:**
- **Shared, not copied:** a move runs `checkFields`, `checkRefs` and `checkImmutable`, the functions `transitionRules` runs; `member.update` and `member.remove` run their handlers' own `Rules`; `item.update` runs `updateChecks`, which its `Load` runs; `agent.create` runs `reservedHandle`, split out of `checkNewHandle`; `connection.add` and `connection.update` run `oneArcsLevel`. A move's summary-edit evidence is not checked when filed, since a proposal cannot carry a summary edit (`notProposable`). `config.change` is the copy, R1.
- **Nothing leaks:** `last_admin`, `no_eligible_answerer`, `not_member` and the role check say only what `member.list` (viewer access) and `config.get` already show a proposer. Whether a handle is taken, and `member.add`'s rules, stay with the approval; a connection's `confirm` stays the approver's.
- **Nothing good refused:** a `wont_fix_reason` of exactly 200 characters is filed and approved (the second mutant). The member and item checks, like the edge check before this batch, judge the state as it stands when filed.
- **The words:** "Approving this proposal would fail: " and the operation's detail; the fix is the operation's own, then "Make that change in the proposal's body and propose it again." (R3's test).
- **Every proposable operation** has a check registered with `core.UseProposedCheck`, but `config.change` (R1), `member.add` and `connection.revoke` (recorded above).

**Red runs:** R2, the same request as its new case, on 9531a384: "proposal.create returned last_admin, which its Errors does not declare" (a 500, sqlite). R3, the mutant below passed the lane's tests on both engines and failed with the review's.

**Mutants,** each restored and proved with `cmp`, both engines:

| Mutant | Killed by |
|---|---|
| `config.change`'s body not checked when filed (`create.go`'s `checkConfig` call skipped) | `TestProposalGoldenSizes` (`size_test.go:221`), its only killer |
| A field at exactly its limit refused (`>` to `>=` in `checkFields`' text limit) | `TestMoveProposalChecksFieldValues` (exactly 200 characters filed, line 505) |
| The operation's own fix dropped from `core.OnApproval` | `TestProposalsCheckedWhenFiled` (`filed_test.go:46` and each refusal after it); the lane's tests passed it |

**Checks:**
- gofmt and `go vet` clean on `internal/api` and `internal/proposal`; `gen-api` then `check-api-drift`: no drift, 157 operations; `internal/api` passes.
- Both engines (`BATON_REQUIRE_PG=1`, `with-postgres.sh`), all passing: `internal/identity` and `internal/workspace` (178 sqlite and 179 postgres engine subtests, 183 top-level; the one sqlite skip is `TestSessionStartLocksItsConnection`, a PostgreSQL lock); `internal/proposal`, `internal/ticket` and `internal/item` (199 engine subtests each on sqlite and postgres, 222 top-level, `TestReadyAtScale` skipped).
- guard-check not rerun: the review adds no rule.

### BAT-131 fold

The review's R1, folded at f094abd3. The workspace module registers `config.change`'s proposed check (`checkProposedConfig`, `internal/workspace/config.go`): it reads `config.change`'s own target (`readConfigTarget`, which its `Load` now reads too, so `checkConfig` with `arcProblems` and `arcTypeTaken` is the one path) and runs `config.change`'s own `Rules`, each refusal through `core.OnApproval`. The proposal package's copy (`checkConfig`, `answerers`, `kindsInUse` in `target.go`, and its call in `create.go`) is deleted. A config violation is named under `body.config` in the proposal (`body.config.arc_type`), a state map's under `body.state_map`. Two consequences: the check now runs under guard `proposed_rules` with the other operations' checks (two guard cases added), and `proposal.create` declares `approval_no_exit`, which `config.change`'s refusal can answer (`gen-api` run).

- **Red,** both engines, before the change: `TestConfigProposalCheckedAsConfigChange` filed a config whose types name `arc` with no `arc_type` (201, `filed_test.go:129`), though `config.validate` refuses it `arc_type_taken`. Green after: refused `config_invalid`, "Approving this proposal would fail: ", `config.validate`'s violations under `body.config`, the fix ending "propose it again", nothing stored.
- **Mutant,** restored and proved with `cmp`: `config.change`'s filing check skipped (its registration removed). Killed on both engines by `TestConfigProposalCheckedAsConfigChange` (`filed_test.go:129`), and still by `TestProposalGoldenSizes` (`size_test.go:221`).
- **Checks,** each gated: gofmt clean; `go vet ./...` clean; `TestImportGraph` passes; `gen-api` then `check-api-drift`, no drift (157 operations). Both engines, all passing: `internal/proposal`, `internal/workspace` and `internal/api` (86 sqlite and 86 postgres engine subtests, 112 top-level, none skipped). `guard-check.sh ./internal/proposal`: 82 cases, every one as expected (2 ok* on `code_reissued`, as before).
- **Test:** `TestConfigProposalCheckedAsConfigChange` (new), keep.
- API reference: `proposal.create`'s row names `config.change`'s check.

## Review (the batch 27 candidate)

**Direction:** the batch fits R364 and the coordinator's calls: one archive flag on the workspace, writes refused at the scope stage and again under the lock, reads only for an operator's web session, lists across workspaces filtered by `core.LiveWorkspace`, and setup naming its workspace through the same key rules as `workspace.create`. F1 and F2 were gaps in that filter's coverage, not a design miss. Verdict: install, with the fixes below.

| # | Severity | Finding | Done |
|---|---|---|---|
| F1 | major | `event.list`, `event.stream` and `decision.list` scoped a caller by its memberships without the archive filter: a member's web session and an agent's connection still read an archived workspace's events and decisions. | Applied at e7026d16: `feed/list.go`'s `start` and `decision/read.go`'s `callerSpaces` keep only live workspaces, as Needs me and the digest do. `TestArchivedWorkspaceLeavesFeedAndDecisions` (new, keep), red on both engines with both filters removed (five reads each). Guard rows for `workspace_archived_hidden`. |
| F2 | minor | `lint.check` names its workspace in the body, so the scope stage never saw it: a member read an archived workspace's lint rules (200). | Applied at 9e2d2f52: refused with `workspace_archived` except for an operator's web session; the code declared, `gen-api` run. Red on both engines (200, want 409); guard rows for `workspace_archived_refused`, each guard checked off on both engines. |
| F3 | minor, design | `proposal.list` has no archive filter: a proposer still lists its proposals in an archived workspace, and an operator lists pending ones that approving would refuse. | Not applied: whether archiving should withdraw or hide pending proposals is a call for the coordinator. |
| F4 | low, test | No lane test pinned a connection reaching its workspace again after a restore: the restore mutant below passed every lane test. | Covered by F1's test (its after-restore reads). |

**Judged, from reading unless a run is named:**
- **Nothing escapes an archive:** the probe (a member's web session and a connection) found only F1's three lists and, by reading, F2; Needs me, the digest, notices, `ready_for=me`, `auth.session`, `owed.list` and the identity lists filter. Reads by ticket or decision key go through the scope stage's check. An operator reads through the workspace's own routes (`event.read`, ticket and decision pages); the lists across workspaces hide it from everyone, as Needs me does. `agent.list`'s places still name an archived workspace's key to an admin: a follow-up.
- **Restore:** it clears `archived_at` only. Memberships and connections are never changed by an archive, so they come back as they were; the sessions it ended stay ended and new ones start (the lane's tests). Whether claims an archive ended show as ended in the history was not checked by this review.
- **Restore's retry:** a second restore answers 400 `validation_failed` ("not archived"). Kept: the web refreshes its lists on a refusal, so a lost reply shows the workspace live; answering as done would change the operation's contract.
- **Setup and the web:** reconciled from the lanes' records, mutants and pictures; not rerun.
- **BAT-131's fold:** the proposal copy is gone (`target.go`'s 101 lines deleted); `config.change`'s registered check is the one its handler runs; the refusal's fix and `who_can` name only what `member.list` and `config.get` show a proposer.

**Mutants,** each restored and proved with `cmp`, both engines:

| Mutant | Killed by |
|---|---|
| The event stream (and `event.list`) sends an archived workspace's events to a member: `feed/list.go`'s filter removed | `TestArchivedWorkspaceLeavesFeedAndDecisions` |
| Restore leaves each connection and its credentials without the workspace | `TestArchivedWorkspaceLeavesFeedAndDecisions` only (after the restore); the lane's tests pass |
| Setup skips the key rules `workspace.create` applies | `TestSetupKeyTakenWithDemo` (a taken key answers 500); malformed keys are refused by the schema first |

**Checks,** gated by load: gofmt and `go vet` clean on what changed; `gen-api` then `check-api-drift`, no drift (159 operations); the web typecheck passes. Both engines, all passing: `internal/identity`, `internal/core`, `internal/decision`, `internal/feed` (613 engine subtests, 1 skip by design); `internal/workspace`, `internal/seed`, `internal/app`, `internal/proposal` (217); `internal/apitest` (59, 1 skip by design). Playwright not rerun: the review changes no page, and the web lane's 01 and 173 runs stand.

| Commit | What |
|---|---|
| e7026d16 | F1: an archived workspace leaves `event.list`, `event.stream` and `decision.list` |
| 9e2d2f52 | F2: `lint.check` naming an archived workspace is 409 |

## Combined candidate: design documents with batch 27

Design documents (design-docs-build at 14abcb03) merged into the batch 27 candidate (c4107cd1) with `git merge --no-ff`, since their migrations 11300 to 11304 install before batch 27's 11400 (R345, R364). The release guard is unchanged: `lastReleased` stays 11201, and 11300 to 11304 and 11400 are neither released nor pinned.

### Conflicts

| File | Resolution |
|---|---|
| `api/openapi.json`, `web/src/api/schema.d.ts` | One side taken, then `gen-api` regenerated both; `check-api-drift`: none, 180 operations. |
| `internal/app/app.go` | Every module both sides wire: `workspaceMaker()` after `workflowHooks()`, and `docHooks()`, `doc.Module()` last. app.New keeps both refusals: no workspace maker, and no document reference hook or docs line. |
| `internal/digest/digest.go` | Both calls kept: `CallMentions` (R365) and `CallOwedReviews` (R353). |
| `internal/problem/problem_test.go` | 106 codes: 98 at the merge base, 7 from design documents and 1 from R364. Design documents' side counted 104 while declaring 105 (`doc_not_marked` and `not_an_agent` came in B1g), so its own test was red. |
| `internal/proposal/guardcases.txt` | Both sides' rows. |
| `internal/workspace/config.go` | One check path: config.change's Load reads `readConfigTarget` (BAT-131's fold), which now counts tickets by state leaving out both the arc type and the design type, as design documents' Load did. config.change, the filing check of its proposal (`checkProposedConfig`) and `config.validate` all run the one `checkConfig`, which holds design documents' design-type rules. |

### Semantic clashes

- **The notice's docs line read archived workspaces.** `docsSpaces` (`internal/doc/stale.go`) listed every workspace an agent is a member of, so the docs line every reply's notices carry still counted an archived workspace's sections. It now keeps only live workspaces (`core.LiveWorkspace`), as Needs me and the digest do. The digest's docs line and its mentions part, and an agent's FYI mentions in `needs.get`, were already filtered: they read only the workspaces the digest and Needs me list.
- **Document operations in an archived workspace.** Every `doc.*` operation but `doc.prefs` sits under `/v1/workspaces/{ws}`, so the scope stage refuses its writes (409 `workspace_archived`) and its reads by all but an operator, and `fyi.read` likewise. `doc.prefs` is bookkeeping that names the workspace in its body, as `read_marker.set` does, which batch 27 left unrefused; whether either should be refused is a call for the coordinator.
- `TestArchivedWorkspaceDocs` (`internal/doc`, new, keep): a document comment in an archived workspace is refused for a member and an operator; a member's `doc.list` of it is refused while an operator's reads; the agent's notice docs line leaves its sections out; restoring brings each back. Red on both engines before the filter (the docs line only: the refusals came with the merge). Guard rows for `workspace_archived_hidden` and `workspace_archived_refused`, each red on both engines.
- **The floor's pinned list** lacked `doc.still_right`, which the registry puts on the floor (R351); `TestFloorPinned` was red on design-docs-build. `floor.json` pins it.

### Checks

Each gated on the load.
- gofmt: no file. `go vet ./...`: clean. `TestImportGraph`: passes. `check-api-drift`: none, 180 operations.
- Every package on both engines (`BATON_REQUIRE_PG=1`, `with-postgres.sh`, `go test -timeout 40m`, in three groups): 64 packages, all ok but `tools/namescan` (below), with 11 holding no test files. `TestNeedsUnderLoad` (postgres, section) answered 503 busy once while nine packages ran together, and passed with `internal/needs` run alone.
- `guard-check.sh`, both engines: app and workspace 100 cases, proposal and doc 125, core 98; every case as expected. The ok* cases are `code_reissued`'s and core's two, as before.
- The web: `npm ci`; typecheck clean; Vitest `--maxWorkers=2`, 157 files, 1,419 tests passed; `npm run build` with check-bundle clean; the web's guard-check, 188 cases as expected.

### Not done

- **`tools/namescan`'s `TestAllowlistCoversTextFields` fails:** 59 text fields of the document operations and `fyi.read` are neither mapped to where they are stored nor listed as never stored, and the residue scan's allowlist holds no document table. It fails the same way on design-docs-build, which never changed `tools/namescan`. It needs a fold of its own.
- `guard-check` on identity, Playwright, the migration of an 11201 store with the audit's verify, and `TestUpgradeFromArcsWorld` run on its own were not run by the merge lane.

| Commit | What |
|---|---|
| 3f134a08 | The merge |
| 1fc43bfe | An archived workspace's sections leave the notice's docs line; `TestArchivedWorkspaceDocs` |
| 580dc40f | The floor's pinned list holds `doc.still_right` |

## Combined candidate: the live answer fix

**Finding (check-all of c29fdf58):** both variants of 135's "an answer that arrives while lead has the ticket open gets its bar and its mark" failed on the combined candidate and passed on the installed b7e03b4f: an agent's answer appended while lead has the ticket open was never drawn.

**Premise note, with the cause.** The failing run's trace shows the ticket stream's long poll return the answer's `entry.appended` (seq 24, full data); the page then re-read the question, the ticket, the open questions and the Asked section, but not the stream's entries, and the page read "2 entries · 1 new" with the button "1 new entry: show". The stream held the answer behind its count (R175): `Stream.tsx` loads news at once only when `useAtOnce` says nothing would move under the person, and `stillnessOf` (`web/src/lib/atOnce.ts:44`) counted `[aria-modal="true"]` anywhere in the document as an open modal. The leave guard (`web/src/components/LeaveGuard.tsx:103`, R361, mounted in the app shell) draws its `<dialog aria-modal="true">` closed on every page, so every live list that reads `stillnessOf` (the ticket's stream, Needs me and Decide) held all its news. The side is design documents: the leave guard came with B2d's fold and is not in the batch 27 candidate (c4107cd1), and `atOnce.ts` and the spec are unchanged since b7e03b4f. The diff settled it, so no side's binary was built. Not a design item: a closed dialog is not an open modal.

**Fix.** `stillnessOf` counts a `<dialog>` only while it is open, and any other element while it is marked `aria-modal="true"`: `dialog[open], [aria-modal="true"]:not(dialog)`. The leave guard is unchanged; while it asks, its dialog is open and still holds the news. No other selector in the web reads `aria-modal`.

**Checks**, each gated on the load, against a binary built with the UI at the fix:
- Vitest `atOnce.test.ts`: "sees a dialog marked aria-modal only while it is open" (new, keep) was red on c29fdf58 (1 failed, 7 passed: a closed dialog read as busy) and is green with the fix; with `src/pages/ticket`, 17 files, 86 tests passed.
- Typecheck clean; `npm run build` with check-bundle clean.
- Playwright, `--workers=1`: 135 on SQLite, desktop and phone, 18 passed and 4 skipped (the screens, which run with `BATON_SCREENS`); 135 on PostgreSQL, desktop and phone, 18 passed and 4 skipped. The red run is the check-all's: 135 on SQLite desktop, 2 failed and 7 passed.
- The specs that share the stream and the at-once rule, on SQLite desktop: 01, 07, 28, 32, 37, 54, 74, 109 and 173, 22 tests: 18 passed and 4 skipped.
- No Go package changed.

| Commit | What |
|---|---|
| 41001aa4 | A closed dialog marked aria-modal holds no live list's news; the Vitest |

### p35's lists and the bar's fit

**Finding (check-all of c29fdf58):** p35-app-bar's three tests at :58, :84 and :113 failed on desktop, phone and WebKit: the bar has Docs after Board (B2a, `d4ef8b29`), and p35's expected lists never had it. The design documents' pages draw the bar as Needs me, Decide, Arcs, Board, Docs, Team, Config (`docs/design/blend/docs.html`, `design-docs-phone.html`), and the bar matches them, so the test was stale. p35's nav lists (three) and Menu's list (Docs before Templates, as `AppBar.tsx` says) now hold Docs.

**Checks** (SQLite, `--workers=1`, the binary of the live answer fix): p35, p23 and 158 on desktop, phone and WebKit, 23 passed. The red run is the check-all's.

**The bar no longer fits at 1,100.** A probe measured the bar as 158 does at 1,100, 1,101, 1,110, 1,140 and 1,280 pixels, on a board, Docs and an arc page, as an operator who is the workspace's admin. No item's box wraps or overlaps the next, and Server admin ends 20 pixels before the bell. But at 1,100 to 1,110 the switcher's box gives way to 2 pixels before Needs me while its tile and chevron draw on, over Needs me's words; at 1,140 its box is whole again, 16 pixels clear. 158 reads boxes, so it passes. Docs takes about 50 pixels the switcher had. Not redesigned: left to the coordinator.

| Commit | What |
|---|---|
| fc8a3dad | p35's lists hold Docs |

## Combined candidate: the demos name their first workspace

**Finding (check-all of 8c95fc86, run 2):** every step before the demos passed; then the slice 1 demo on SQLite failed at its step 3: `setup.complete` answered `400 validation_failed`, "body: workspace_key is required; workspace_name is required". Setup names the first workspace (R364), and the ten demos sent the account alone. Run 1 never reached the demos.

**Premise.** `setup.complete`'s body requires `workspace_key` and `workspace_name` for every client (`SetupCompleteBody` in `internal/api/identity.go`), checked by `workspace.create`'s rules through the workspace maker (`internal/identity/account.go`). Every demo starts the server with `--demo`, which makes Project A (PA) before setup. Naming PA at setup is refused as a key taken (`400 validation_failed` naming `workspace_key`; TestSetupKeyTakenWithDemo), and the operator becomes PA's admin with role owner through setup's loop over workspaces without an admin, then the named workspace is made. The soak's setup already names BASIC, Basic (`tools/soak/world.go`).

**Change.** Each demo's setup sends `workspace_key` "BASIC" and `workspace_name` "Basic", so its world holds BASIC and PA, the workspaces its steps read: slice 1's memberships and audit, slice 2a's audit and the slice 2b follow-up's narrowing step name BASIC, and every demo works in PA. One line in each of the ten demos; no Go code changed, and the soak is unchanged.

**Checks**, check-all's demo, soak and names steps in its order, each gated on the load, at c1ae87a3:

| Run | SQLite | PostgreSQL |
|---|---|---|
| slice 1 demo | passed | passed |
| slice 2a demo | passed | passed |
| slice 2b demo | passed | passed |
| slice 2b follow-up demo | passed | passed |
| slice 2c demo | passed | passed |
| slice 4 demo | passed; with `--storage s3`, passed | passed |
| slice 2d demo | passed | passed |
| slice 3 demo | passed | passed |
| arcs demo | passed | passed |
| documents demo | passed | passed |
| soak, 1,000 rounds (check-all's `soak`) | passed: 20,746 requests, 10,320 commits | passed: 20,705 requests, 10,409 commits |

- Slice 1 reports lead as admin with role owner of BASIC and PA after setup, as its step 3 checks.
- The names check, as check-all runs it: skipped with check-all's warning, since no list is available to the tree (no `.private-names`, no `BATON_NAMES_FILE`). The diff adds only the two field names and "BASIC", "Basic".
- The red run is check-all run 2's slice 1 step 3. No demo failed for another reason.

| Commit | What |
|---|---|
| c1ae87a3 | The ten demos name BASIC, Basic at setup |

Recorded Tue 10 Nov 2026 03:39:57 GMT.
