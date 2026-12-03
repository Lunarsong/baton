# Arcs results

The arcs step's record (BAT-16): the contract, its measurements, the builders' work and the checks, each with what it found.

## Contract

2026-11-02, B1's compiling contract commit (plan section 10), on `arcs-build` at b5a2adc8: slice 3's contract and measurements (9a5dd697) with `phase-2-build` merged in.

### Premise note

The brief's premise holds, with the re-anchor below. Every file:line was read at b5a2adc8.

| Premise | What was read | Confirmed |
|---|---|---|
| Slice 3's claim interfaces are stubs | `internal/claim/claim.go:22` to `:80`: `Live`, `Require`, `EndForSessions`, `ExtendAll`, `EndOnClose`, `HolderOf` and `Unblocked` each answer 500 "declared, but not built yet"; `Audience` adds no one. App's `claim-hooks` module wires them (`internal/app/app.go:77` to `:84`), and `app.New` refuses to start without them (`:216`, guard `claim_hooks` at `:403`). `claim.take` and the other claim operations answer 500 until built (`internal/api/register.go`, slice 3's specs) | Yes |
| The highest migration | `internal/store/migrations/`: 11000 (`claim`), 11001 (`saved_view`), 11002 (`session_notice`) last, unpinned; `lastReleased` is 8201 (`internal/store/migrations/05_released_test.go:63`), 08201 the last pinned (`:59`) | 11002 |
| The 11100 block is free above slice 3's | No migration numbers 11003 to 11199; R201 puts the design-documents step at 11200 to 11202, above arcs | Yes |
| The Team grid's column code | `web/src/lib/approvals.ts:63`: `SCOPE_ORDER` is six permissions, `read`, `write`, `attach`, `decide`, `propose`, `provision`, each a `Box` (`web/src/pages/team/Grid.tsx:357` to `:364`). Slice 3's `claim` column is not in the web yet (its B2 adds it), so the Arcs column, the eighth, is the arcs step's B2 item; the contract changes no web file but `schema.d.ts` | Yes |
| Slice 3's measured budgets | `CardBudget` 1,076 and `ClaimCardBytes` 316 (`internal/ticket/fit.go:26`, `:33`, 141222dd); `RowBudget` 360 and `ReadyRowBudget` from it (`:24`, `:25`): R200's 400 is not built yet; `ClaimsReserve` 2,350 (`internal/ticket/snapshot.go:17`); `ConnectionRowMax` 413 (`internal/api/connection.go:75`) | Yes |

**The plan beside the code (ruling 1's re-anchor).**

| The plan says | The code and rulings at b5a2adc8 | The contract |
|---|---|---|
| Ruling 5: the focus holds Capacity; `config.change` refuses `limits.workspace` from the first focus version (sections 1 and 2) | **R186 narrows ruling 5:** capacity stays slice 3's `limits.workspace` (`internal/workflow/claims.go:10`), changed in Config; the focus shares it out and shows it read-only | `focus.get` reports `capacity` read from config; `focus.change`'s body has no capacity; `config.change` is unchanged. The fixed `Focus` keeps `Capacity` as a read-side member |
| `UseArcLimits(check func(c *core.Cmd, t *ticket.Ref, who core.Caller) *problem.Problem)` (section 10) | No `core.Caller`: the caller is `*core.Actor` (`internal/core/types.go:52`), already `c.Actor` (`internal/core/cmd.go:35`) | The parameter is `who *core.Actor` (AC-G1) |
| `workflow.Config`'s one `Workflow` (`internal/workflow/config.go:12`) | Holds; slice 3 added `limits` and `timings` (`:69`, `:70`) | `arc_workflow` and `arc_type` join beside them |
| `membership`'s `access` and `role_labels` (`00002_workspace.sql:26`) | At `:29`, `:30` | `membership.arcs` is a new column (11101) |
| `ConnectionRow` and `ConnectionRowMax` (`internal/api/connection.go:74` to `:101`) | `ConnectionRowMax` 413 at `:75` with slice 3's `claim`; the row at `:85` | Measured again with the arcs permission |
| A state's approval: `awaits_human` and `approval_no_exit` | `State.AwaitsHuman` (`internal/workflow/config.go:356`); `approval_no_exit` from `ApprovingEdges` (`internal/workflow/approval.go:67`); an approval wait's party is `any_human` or `role:<label>` (`internal/wait/owing.go:239` to `:270`) | `State.Approvers` (`arcs`) and the party `arcs_approvers`, declared and refused until built |
| `wip_limit_reached` gains `scope: arc` | The code has no typed `scope` member yet (`internal/problem/codes.go:54`; slice 3's builders type it) | Left to slice 3's builders, then B1 extends it |
| A workspace's type `arc` | The seed's types are `task` and `bug` (`internal/workflow/basic.go:80`), so `ticket.create` with type `arc` is refused `invalid_reference` unless an operator declared it | Nothing to refuse at the contract; ruling 9's `arc_type` declared |

**The plan stands on slice 3's contract.** Every piece the arcs plan takes from slice 3 (its table under *Order*) is a declared stub or a config section at 9a5dd697; no fixed interface of 2c, slice 4, 2d or slice 3 changes.

**Plan:** (1) the codes, the three focus operations, the parameters and members arcs add to existing operations, each refused until built (R173); (2) the fixed interfaces as fail-closed stubs, with `app.New` refusing to start without the arc hook (`arc_hook`); (3) config's `arc_workflow`, `arc_type` and a state's `approvers`, the arc workflow's seed, and the `arcs_approvers` party, refused until built; (4) the arcs permission's three connection permissions and `membership.arcs`, refused until built, and migrations 11100 and 11101, unpinned, with redaction reaching the focus's text; (5) section 5's budgets. **Verification standard:** each behavioural change with a test red without it; `go build`, `go vet`, `gofmt`; the packages touched on both engines through `scripts/with-postgres.sh`; `go test ./tools/namescan/`; the typecheck; `scripts/check-api-drift.sh`.

### Commits

| Commit | What |
|---|---|
| dde26509 | Codes; `focus.get`, `focus.change` and `focus.validate` declared and refusing until built; the arcs parameters on `ticket.list`, `ticket.transition` and `member.update` refused until built; the output members declared absent (`Card.arc`, `Card.paused`, `BoardColumn.paused`, the snapshot's `arc` and `rollup`, `ticket.get`'s `rollup`, the digest's `focus`); the three arcs scopes; `internal/focus`, `ticket.NearestArc`, `claim.UseArcLimits` as fail-closed stubs; the `arc-hooks` module and guard `arc_hook`; the arc workflow's seed and config's arcs sections refused until built. Its `api/openapi.json` and `schema.d.ts` predate the workflow config edits, so this commit alone is not drift-clean |
| 94d1921a | The arcs permission on connections refused until built; migrations 11100 (`focus`) and 11101 (`membership.arcs`), unpinned; config's arcs sections in OpenAPI. Drift-clean from here |
| c87e950f | `TestRegistryDeclarations` pins `focus.change` at the `arcs` scope and versioned, `focus.validate` at `arcs_propose`; the focus operations' `ws` lint classes; `PatternDate`; `arc_type` takes `PatternName`; the connection's scopes doc names the arcs levels; the names scan's allowlist maps the focus fields and the `focus` table |
| 12b692f0 | The `focus` table keeps `version`, `created_*` and `updated_*`, as every mutable table does (`TestEveryMutableTableHasVersion`) |
| be9639eb | `ticket.transition`'s `place` is one string, `now:<rank>`, `next` or `later` (`PatternArcPlace`), below |
| e11d6d2a | R204's items, below: `arc_type` checked as a type's name; `focus.changed`'s payload typed and in the names scan; `focus.get`'s `changed_at` and `changed_by` read from `updated_at` and `updated_by`; the fail-closed test sending valid calls |

### Checks

At be9639eb unless named. `go build ./...`, `go vet` of the packages touched, `gofmt -l` (empty) and `scripts/check-api-drift.sh` (none) are clean. `go test -count=1` on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`: `problem`, `registry`, `core`, `workflow`, `workspace`, `wait`, `app`, `identity`, `auth`, `client`, `cli` at c87e950f and `redact`, `store` and `store/migrations` at 12b692f0, all ok (package results, not test counts); `api`, `httpapi`, `ticket`, `tools/openapi` and `tools/namescan` at be9639eb, ok (`TestAllowlistCoversTextFields`: 292 text fields). `claim` and `focus` have no test files. `npm ci` and `npm run typecheck` in `web` pass with the ten-scope enum.

### R90 triage

Every red on the first run was the contract's own, fixed in it: `TestRegistryDeclarations` (focus.change not in the versioned list, the arcs scopes not in its scope rule), `TestEveryWriteStringClassified`, `TestNoSchemaLinkInResponses` and `TestStubsReachedAndNotBuilt` (the focus operations' `ws` had no lint class), `TestPatternsMatchTags` (the release date and `arc_type` patterns), `TestAllowlistCoversTextFields` (the focus fields unmapped), `TestEveryMutableTableHasVersion` (the focus table's columns), and `TestEverySchemaRefusalFits` (the `place` object, below). No red was the environment's or another lane's.

### `ticket.transition`'s place and the 1.5 KB refusal

`TestEverySchemaRefusalFits` breaks every field at once. With `place` as an object (`section`, `rank`) its violation is 222 bytes ("expected required property section to be present; 60 unexpected properties: …"), and the refusal listed 8 of 10 violations in 1,431 bytes, leaving `summary` and `to` out: **over**. As one string with a pattern its violation is 130 bytes, and the refusal names all 10 in **1,457 bytes, 79 to spare**; without `place` it is about 1,326. The plan's words, "now with a rank, next, or later", read as `now:3`, `next`, `later`. ticket.transition's body is now near its envelope: a further field of more than 79 bytes of violation needs a ruling on R14's envelope first.

### Tests and their red runs

| Test | Red run (each through `go test -overlay`, the copy in the coordinator's work directory) | Grade |
|---|---|---|
| `ticket` `TestArcsParametersRefusedUntilBuilt` | At e11d6d2a, each refusal removed alone: `ticket.list` with `arc` answers 200; `ticket.transition` backlog to ready with `place` answers 200 (`version` 2); `member.update` of a person to viewer with `arcs` answers 200. Each call is valid in every other way, and the test sends it again without the parameter for 200 (R204) | Keep |
| `ticket` `TestArcsPermissionRefusedUntilBuilt` | `arcsNotBuilt` answering nil: `connection.add` with an arcs level answers 201 | Keep |
| `workspace` `TestArcsConfigRefusedUntilBuilt` | `Validate` without `ArcsNotBuilt`: `config.change` with the arcs sections answers 200 | Keep |
| `workspace` `TestArcsConfigRefusedUntilBuilt`, `arc_type`'s cases (e11d6d2a) | With the old pattern on `arc_type`: `config.change` with "Arc Ä 2" answers 400 `validation_failed`; `Validate` without the name check: an `arc_type` of 41 characters and a blank one meet only `arcs_not_built` | Keep |
| `tools/namescan` `TestAllowlistCoversTextFields`, `focus.changed` (e11d6d2a) | Without the `focus.changed` payload entry: the four focus text fields "stored at event focus.changed changes[], which the allowlist does not name"; without `focus` in `ObjectIDText`: `FocusChangeIn.?ws` at `object_id focus` | Keep (an existing test, extended) |
| `workflow` `TestArcWorkflowSeed` | At e11d6d2a: Checking awaiting a person in place of the approvers: "state 5: … AwaitsHuman:true Approvers:"; Reopen without its reason: "done>building: a person's move with a reason, got true {HumanOnly:true … RequiresReason:false" | Keep |
| `app` `TestArcHookRequired` | `BATON_GUARD_OFF=arc_hook -tags guardtest`: "without the arc limits: app.New started" | Keep |
| `api` `TestRegistryDeclarations` (focus.change's pins) | `focus.change` at `write` and not versioned: "scope write, want arcs", "versioned false, plan says true" | Keep (an existing test, extended) |

### Plan gaps for the coordinator

- AC-G1 `UseArcLimits` takes `*core.Actor`: there is no `core.Caller`.
- AC-G2 Capacity is read-only in the focus (R186).
- AC-G3 `focus.body` is exempt from redaction while nothing writes it; the builder registers it (object `focus`, path `release.name`) before `focus.change` is built.
- AC-G4 Enrolment and grant enums keep no arcs levels until built.
- AC-G5 `focus.change` is not proposable until built; its proposal places (`proposal.body`'s focus paths, `proposal.params ws`) join the names scan's allowlist then.
- AC-G6 `approval_no_exit` for an `approvers` state and the approving-edge rule for it are the builder's.
- AC-G7 Member rows carry no `arcs` yet; the builder adds it.
- AC-G8 Migrations 11100 and 11101 are unpinned, as the brief says; the plan said pinned.
- AC-G9 `focus.validate` is declared beside the two the brief named (plan section 2 has three).
- AC-G10 Contract choices: the release name at most 40 characters, `now_max` 0 to 20, Writer access for `focus.change` and `focus.validate`.
- AC-G11 `arc_type` takes `PatternName` (a letter first); `workflow.Config.Types` has no pattern, so `arc_type` is stricter than the types it names.
- AC-G12 `focus.changed`'s payload is not typed; the names scan's allowlist has no entry for it beyond `proposal` until the builder defines it.
- AC-G13 `place` is a string (above), not the object the plan implies.
- AC-G14 The `focus` table's last change is `updated_at` and `updated_by`; `focus.get` still answers `changed_at` and `changed_by`.

### R204's items

2026-11-03, at e11d6d2a, as R204 rules the gaps above.

- **AC-G11:** `arc_type` has no pattern or length of its own in the schema. `Validate` checks it, when set, as it checks each of `types`: not blank, at most 40 characters, refused beside `arcs_not_built`. It is not checked to be one of `types`: ruling 9's upgrade picks a name no ticket's type uses, and the default, `arc`, is in no stored config's `types` (AC-G15).
- **AC-G12:** `focus.ChangedPayload` in `internal/focus` has `version`, then `changes` keyed by arc as `focus.validate` words them, at most 20, then `changes_count`, and `proposal`. `focus.EventChanged` names the event and `focus.ObjectFocus` its object, whose `object_id` is the workspace's key, as `config.changed`'s is. The names scan's allowlist names `focus.changed`'s `changes[]`, and `focus` among the object types whose id is user text. `TestAllowlistCoversTextFields` maps the release name and the arc keys to `changes[]`, and the workspace key to `object_id focus`.
- **AC-G14:** `focus.get`'s `changed_at` and `changed_by` are documented as read from the focus row's `updated_at` and `updated_by`.
- **AC-G13 and AC-G10** stand as built: `place` is `now:N` (N from 1 to 20), `next` or `later`, and the release name is at most 40 characters.
- **The fail-closed tests:** `TestArcsParametersRefusedUntilBuilt` sends `ticket.transition` from backlog to ready (the ticket has a goal) and `member.update` of a person to viewer, each with its arcs parameter, then sends each again without it and gets 200. `TestArcWorkflowSeed` has its red runs. Both are in the table above.
- **AC-G3** stays the builder's.

**Checks at e11d6d2a.** `go build ./...`, `go vet` of `workflow`, `workspace`, `focus`, `api`, `ticket` and `tools/namescan`, and `gofmt -l` (empty) are clean. `scripts/gen-api.sh` regenerated `arc_type`'s schema without its pattern and length, and the docs of `changed_at` and `changed_by`; `scripts/check-api-drift.sh` reports none. `npm run typecheck` in `web` passes. `go test -count=1 -p 2` passes on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1` for `workflow`, `workspace`, `ticket`, `api`, `httpapi`, `tools/namescan` and `tools/openapi` (package results). The red runs went through `go test -overlay` on SQLite. **R90 triage:** none of these runs went red on their first try.

**Gaps for the coordinator from R204's items:**

- AC-G15 `arc_type` and `types`: whether `arc_type` may name one of `types`, or must name none, is not checked. Ruling 9's "first free" reads as none; the builder or a ruling decides.
- AC-G16 Focus replay (plan section 3's check, "each `focus.changed` rebuilds the stored body") needs every change, but the payload keeps 20, then a count (section 5's 2 KB). To replay, the payload would carry the whole body, about 3 KB at 50 arcs (INFERRED from `focus.get`'s rows below), past 2 KB. Either the check reads the body from elsewhere, or the budget rises.

## Contract measurements

2026-11-03, at e11d6d2a. The method is slice 3's. Each measurement is a scratch test in a copy of the tree made with `git archive e11d6d2a`, outside the worktree. The tests use the contract's own types (`api.SnapshotArc`, `api.ArcRollup`, `api.Card`'s `arc` and `paused`, `api.BoardColumn`'s `paused`, `api.FocusGetOut`, `api.Digest`'s `focus` and `focus.ChangedPayload`) and the packages' own cuts (`fitShape` as `TestCardTitleAtWriteLimits` cuts, `fitRowTo` and `cutBytes`), in 2d's four texts: Latin, a three-byte script, quote-heavy text and a six-byte escape (`\u0001`). An arc's key is measured at its pattern's limit of 29 characters (`ABCDEFGHIJ-` and 18 digits), and at the anchors' 17 (`ABCDEFGHIJ-999999`). The connection row comes from identity's `TestGoldenSizes -v` on both engines. In the copy, the arcs refusal is off and `arcs_propose` is added to the widest row, confirmed.

**Premise.** The budgets were read at e11d6d2a: `CardBudget` 1,076 and `ClaimCardBytes` 316 (`internal/ticket/fit.go:26`, `:33`), `ReadyRowBudget` 434 (`fit.go:25`), `WhyBytes` 83 (`internal/ticket/ready.go:30`), `ConnectionRowMax` 413 (`internal/api/connection.go:75`), `SnapshotMin` and `ClaimsReserve` (`internal/ticket/snapshot.go:17` to `:20`), `MaxStates` 50 (`internal/workflow/diff.go:43`) and the goal's 300 characters (`internal/api/summary.go:18`). The anchors reproduced first, in the same run. The card is 1,076 bytes with 61 title characters. The ready row keeps 68 title characters from 434. The claims block beside the floor is 14,238 to 14,316 of 14,336. Slice 3 recorded the connection row at 411 and it was not rerun without an arcs level.

| Budget | Its cap | Measured at the write limits | Verdict |
|---|---|---|---|
| A child's arc block in `snapshot.get` | About 300, cut side | 815 (Latin) to 3,815 (six-byte) uncut: the goal line at the goal's 300 characters, the no-gos cut to 120 bytes, and done_when at 300 characters (ASSUMED: its limit is not typed yet). With the goal and done_when also cut to 120 bytes it is 455. It fits 300 with each free text cut to 68 to 77 bytes. The fixed part is 95 bytes (83 with a 17-character key) | **Over unless cut (CMA-G1).** The floor is untouched: the block is cut whole, and the floor with slice 3's claims stays 14,238 to 14,316 |
| An arc's `rollup` | About 600, cut side | 622 with five blocked children at their longest (29-character keys, owed by `role:` and 40 characters) and no states. 762 with the seed's 8 states. 3,071 to 12,571 with 50 states of 40 characters | **Over (CMA-G2)** |
| A board card | 1,076 (R184's ruling 22) | `arc` adds 38 bytes at 29 characters (26 at 17) and `paused` adds 14. At 1,076 the title keeps 9 characters (21 at 17). It keeps 61 from **1,128** (+52), or from 1,116 (+40) with 17-character keys | **Over (CMA-G3).** Ruling 22's method gives 1,128; not raised here |
| A board column | About 12 more | `paused` is 15 bytes at 99,999 (12 at one digit) | **As estimated** (no column budget to hold) |
| `ready_for=me` rows | `why` within `WhyBytes` 83, the row 434 | "; Now #20, " with a 29-character key is 40 bytes ("; Next #50, " 41), and the longest why with it is 123. At 434 the row keeps its 68 title characters by cutting `why` to 83, which drops the place. Both are kept from 474 (462 with 17-character keys) | **Over: the place does not fit inside `why` (CMA-G4)** |
| `focus.get` | 8 KB | 50 arcs, 20 in Now at their longest (`at_least` and `at_most` 20, 10,000 agents) and 30 paused: 3,706 to 3,906. 20 in Now and 30 in Next: 3,166 to 3,366. The header alone: 328 to 528. A Now row is 82 bytes, a Next row 40, a Paused row 58, an exception 32. With 50 paused arcs of 20 exceptions each, as the schema allows: 35,777 to 35,977 | **Within, if `focus.Validate` counts exceptions among the 50 arcs (CMA-G5)** |
| The digest's focus line | 200, cut side | The release's 40 characters, five keys and a count: 211 (Latin) to 411 (six-byte) with 29-character keys, 151 to 351 with 17. With 29-character keys the release must be cut to 29 bytes for five keys. With 17, Latin and quote-heavy fit whole, and three-byte and six-byte need the release cut to 89 bytes | **Over unless the release name is cut (CMA-G6)** |
| A `connection.list` row with `arcs_propose` | 413 (`ConnectionRowMax`) | **424** on both engines, the widest row: all seven permissions and `arcs_propose`, its version past 9 | **Over by 11 (CMA-G7).** The plan makes `ConnectionRowMax` this measurement; not raised here |
| `focus.changed` | 2 KB | 20 arc changes ("…: next #50 to now #20", 53 bytes each): 1,155. 19 of them with the release's change, both names at 40 characters: 1,198 to 1,598 | **Within** |
| `ticket.transition`'s refusal with `place` | 1,536 | 1,457, all 10 violations named (recorded above) | **Within**, 79 to spare |

**R90 triage.** Every red in these runs came from the measurement itself: identity's size test failing at 424 in the copy. The copy's first run also stopped at `connection.update`'s `confirmation_required`, because the copy had not yet confirmed `arcs_propose` there. Neither red came from the environment or from another lane.

**Findings for the coordinator** (none raised here):

- CMA-G1 The arc block needs a cut rule: each free text cut to about 68 bytes holds 300, or 120 bytes each needs about 455. done_when's write limit is the builder's to type.
- CMA-G2 The rollup: five blocked children at their longest pass 600 before any state, and states keyed by name grow with the child workflow (up to 50 states). Options: cut the blocked keys and `owed_by`, count by category, or set a budget with the states past a number counted.
- CMA-G3 The card: ruling 22's method gives 1,128 (+52, where the plan said about 40) at the key pattern's limit, and 1,116 at 17 characters. A raise of `CardBudget` needs the coordinator's ruling and an owner-sync row, as slice 3's did.
- CMA-G4 The ready row: the place passes `WhyBytes` by 40 to 41 bytes. `WhyBytes` and `ReadyRowBudget` could rise to 474 or 475, `TicketRow` could gain an `arc` member of its own, or the place could cut the role.
- CMA-G5 `focus.get` holds 8 KB only if exceptions count among the 50 arcs. `focus.Validate`'s rule should say so, since the schema alone allows 36 KB.
- CMA-G6 The digest's focus line needs a cut rule for the release name: 29 bytes at the key's limit, or fewer keys by bytes.
- CMA-G7 The connection row is 424 bytes, against 413.

### R206's items

2026-11-03, at 7b0e9e08, as R206 rules the findings above and AC-G15 and AC-G16. The contract takes the three parts that shape the interface; the budgets and cut rules are the builders'.

**Premise, confirmed at d7f92b1b.** `focus.Validate` was the fail-closed stub alone (`internal/focus/focus.go:88-90`). `arc_type` was checked only as a type's name (`internal/workflow/validate.go:239-241`), with the arcs refusal listed first (`:76`). `focus.ChangedPayload` had `changes` (not left out when empty) and `changes_count` (`focus.go:57-62`). The names scan allowed `changes[]` alone in `focus.changed` (`tools/namescan/allowlist.go:268`). The API reference (`docs/phase-1/api-reference.md`) named no focus, arc or `focus.changed`.

- **CMA-G5, `too_many_arcs`.** `focus.MaxArcs` is 50. `Validate` counts Now, Next, the paused arcs and each paused arc's exceptions. Past 50 it reports `too_many_arcs` on `focus`, naming the count, the limit and the fix ("take N out of Next, Paused or the exceptions"), and its not-built refusal beside it, so the focus is still refused (422 `focus_invalid`). `FocusChangeBody`'s comment and `FocusPause.except`'s doc say that exceptions count. The lists keep their own `maxItems`.
- **AC-G15, `arc_type_taken`.** `workflow.ProblemArcTypeTaken`. `Validate` reports it on `arc_type` when `arc_type` is set, passes the type-name checks and is one of `types`, after `arcs_not_built`, in the 422 `config_invalid` refusal. `arc_type`'s doc says so, and OpenAPI and `schema.d.ts` are regenerated. **Contract choice:** an absent `arc_type` is not checked against `types`. It reads as `arc`, and checking it would refuse every stored config that has a type named `arc`, which ruling 9's upgrade handles by setting `arc_type`.
- **AC-G16, the two forms.** `focus.ChangedPayload` is `version`, `changes`, `body` and `proposal`. A change of up to `focus.MaxListedChanges` (20) lists every change in `changes`. A change of more leaves `changes` out and carries `body`: the whole resulting focus, as `json.RawMessage`, byte for byte the focus row's `body`. Both are left out of the JSON when empty, so an event never carries both. `changes_count` leaves the event, because the listed form now lists every change; `focus.validate`'s `changes_count` stays, since that dry run is never replayed. **Replay** rebuilds each version from the one before it. It applies `changes` in order, or takes `body` whole when the event carries it. The names scan's `focus.changed` entry adds `body.release.name`, `body.now[].arc`, `body.next[].arc`, `body.paused[].arc` and `body.paused[].except[]`, the focus row's own paths. The API reference's A10 has a paragraph on `focus.changed`: its object, both forms, their budgets (2 KB listed, within `focus.get`'s 8 KB as a body) and the replay.

| Test | What it pins | Red run (go test -overlay, SQLite) | Grade |
|---|---|---|---|
| `TestValidateCountsExceptions` (`internal/focus/focus_test.go`, new) | 50 arcs with 20 exceptions: the not-built refusal alone. 51: `too_many_arcs` first, naming 51, 50 and the fix | Red with the exceptions not counted, and red with the check removed: `[focus_not_built], want too_many_arcs beside focus_not_built` | Keep |
| `TestChangedPayloadForms` (same file, new) | The listed form's and the body form's JSON exactly, with neither form carrying the other | Red with `changes` not left out when empty: `"changes":null` in the body form | Keep: it pins the never-both encoding the replay reads |
| `TestArcTypeTaken` (`internal/workflow/arcs_test.go`, new) | `arc_type` set to one of `types`: `arcs_not_built,arc_type_taken`. `arc-2`: the arcs refusal alone. Absent with a type named `arc`: nothing on `arc_type` | Red with d7f92b1b's `validate.go`: `"arcs_not_built", want arcs_not_built,arc_type_taken` | Keep |
| `TestAllowlistCoversTextFields` (`tools/namescan`, four places added) | The release name and the arc keys mapped to `focus.changed`'s body paths | Red before the allowlist entry: 5 places "which the allowlist does not name" | Keep (an existing test) |

**Checks at 7b0e9e08.** `go build ./...`, `go vet` of `focus`, `workflow`, `workspace`, `api` and `tools/namescan`, and `gofmt -l` (empty) are clean. `scripts/gen-api.sh` regenerated `arc_type`'s and `except`'s docs, and `scripts/check-api-drift.sh` reports none. `npm run typecheck` in `web` passes. `go test -count=1 -p 2` passes on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1` for `focus`, `workflow`, `workspace`, `api`, `tools/namescan` and `tools/openapi` (6 of 6 packages). **R90 triage:** outside the planned red runs, no run went red.

**Owed by the builders, each measured again when built (R206):**

- CMA-G1 A child's arc block in `snapshot.get`: the goal line, the no-gos and done_when each cut to 120 bytes; the block's budget 460, on the cut side, cut whole when the snapshot is over its budget. The floor is unchanged.
- CMA-G2 An arc's rollup: children counted by state category, never by state name; blocked children listed up to five, with `owed_by` cut to 40 characters, then counted. The budget is 800.
- CMA-G3 `CardBudget` rises to 1,128, so a card with its arc and `paused` keeps 61 title characters.
- CMA-G4 `why` names the place: `WhyBytes` rises to 124, and the ready row's budget (`ReadyRowBudget`) to 474.
- CMA-G6 The digest's focus line: 200 bytes, the release name cut to 29 bytes with an ellipsis when needed, Now's keys up to five, then counted.
- CMA-G7 `ConnectionRowMax` rises to 424.
- AC-G16's builder part: `focus.validate`'s wording of each change carries what replay needs to apply it to the version before, and the focus replay check reads both forms.

## B1 Server

2026-11-04, on `arcs-build` from 450a9b4b, after merging the local branch `slice-3` at c8abfc4e (slice 3's B1 and B3 built; its integration and UI lanes still running).

### Premise note

The merge is cb4a0a66. Every file:line below was read there.

| What the merge changed for the plan | Where |
|---|---|
| Slice 3's claim interfaces are built, so the contract's stubs of them are gone: `claim.Source` serves ticket's lease (`internal/claim/claim.go:38` to `:52`), and `claim.take` and `claim.takeover` are real handlers (`internal/claim/take.go:53`, `internal/claim/end.go:261`). Brief step 2 needed no code: the only stubs left are the arcs step's own (`focus.Validate`, `focus.Where`, `focus.ClaimCheck` at `internal/focus/focus.go:107` to `:137`; `ticket.NearestArc` at `internal/ticket/arcs.go:14`) | |
| `claim.UseArcLimits` is wired by app (`internal/app/app.go:84` to `:88`, guard `arc_hook`), but `claim.take` does not ask it yet: the limits are counted after the command in `checkWIP` (`internal/claim/take.go:176`, `:288`), which is where the arc check joins | B1's claims part |
| Capacity is slice 3's `limits.workspace` (`internal/workflow/claims.go:9`), as R186 rules | `focus.get`'s `capacity` |
| The pause notice rides slice 3's notices, derived on read for a session's held tickets (`internal/notice/notice.go:86`, `:159`, `heldTickets` at `:279`) | B1's notices part |
| `ready_for=me`'s order is `ReadyMine` (`internal/ticket/ready.go:52`) | The focus order and "Only Now is offered" |
| `ticket.list`'s `changed_since` is built; `arc` stays refused until built (`internal/ticket/read.go:258`), through a `notBuilt` kept in `internal/ticket/arcs.go:22`, since slice 3 removed ticket's own | `NearestArc` and `ticket.list`'s `arc` |
| Config's not-built refusal is the arcs sections' alone (`internal/workflow/validate.go:77`) | |
| Slice 3's migrations run to 11007; the arcs step's 11100 and 11101 stay above them | |
| `ticket.transition`'s body gained slice 3's `confirm_review`, and with the contract's `place` its every-field-wrong refusal is over the envelope (B1-G1) | |

**Plan:** each B1 part of the plan's section 10 row, in this order, each committed with its tests: the focus (`Validate`, `Where`, `focus.get`, `focus.change`, `focus.validate`); the arcs permission on members and connections; `NearestArc`; the arc type and its moves; the claims' arc refusals; the notices and the rollup; the digest's focus line; the CLI and client. **Verification standard:** each behavioural part with a test red without it; `go build`, `go vet`, `gofmt`; the packages touched and `internal/app` on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `tools/namescan`; `scripts/check-api-drift.sh` after any declaration.

### The merge

`git merge --no-ff slice-3`: eleven files conflicted. Nine were resolved by hand, keeping both sides' declarations; `api/openapi.json` and `web/src/api/schema.d.ts` were taken from either side and regenerated by `scripts/gen-api.sh` (`scripts/check-api-drift.sh`: none).

| File | Both sides kept |
|---|---|
| `internal/api/register.go` | `ticket.transition`'s events, slice 3's `ticket.unblocked` and claim events, and its errors, the contract's `children_open` and `arcs_permission_required` |
| `internal/api/resume.go` | The snapshot's `arc` and `rollup` beside slice 3's `changed` |
| `internal/api/ticket.go` | The card's `arc` and `paused` beside slice 3's holder, flags and `self_reviewed`, and its `CardHolder` and `BoardAgent` |
| `internal/app/app.go` | The `arc-hooks` module beside slice 3's `view`, `notice-hooks` and `restart` |
| `internal/app/guardcases.txt` | `arc_hook` beside `notice_hooks` and `clock_behind` |
| `internal/app/importgraph_test.go` | `focus` beside `view`, `restart` and `ratelimit` |
| `internal/ticket/read.go` | Slice 3's built `changed_since`, after the arcs `arc` refusal |
| `internal/workflow/validate.go` | The arcs refusal alone: slice 3's `ClaimsNotBuilt` is gone |
| `tools/namescan/allowlist_test.go` | The focus entries beside slice 3's server and clock entries |

**Checks at cb4a0a66.** `go build ./...`, `go vet ./internal/...` and `gofmt -l` (empty after formatting `resume.go`) are clean. `go test -count=1 -p 2` on SQLite and on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): `api`, `app`, `ticket`, `workflow`, `claim`, `focus`, `workspace`, `tools/namescan`, `tools/openapi`, `wait`, `core` and `identity` ok on both (12 of 13 packages); `httpapi` fails one test on both, `TestEverySchemaRefusalFits` (B1-G1).

**R90 triage.** The one red is the merge's: neither side alone fails it. At be9639eb `ticket.transition`'s refusal named 10 violations in 1,457 bytes (above); slice 3's `confirm_review` adds an eleventh. Measured with `core.RefusalBudget` lifted in a `go test -overlay` copy, the uncut refusal is **1,540 bytes**, 4 over 1,536; the cut leaves `summary` and `to` out (1,431 bytes). The violations: `idempotency_key` 147, `summary` 154, `place` 125, `key` 124, `fields` 99, `expected_version` 87, `confirm_open_waits` 85, `confirm_review` 81, `reason` 79, `confirm_wip` 78, `to` 74. A `maxLength` on `place` does not recover it (tried in an overlay: still two left out).

### Commits

| Commit | What |
|---|---|
| cb4a0a66 | The merge of `slice-3`, above |
| 0757e45c | This section's premise note, the merge's record and B1-G1 |
| 60dab30b | The focus's pure part: `Validate`'s seven violations and its warning, `Where`, the change wording (`Changes`), its replay (`Apply`), `Payload`'s two forms, and the focus row's body (`Encode`, `Decode`) |
| 1921405f | `ticket.NearestArc`, computed on read |
| 63caa45e | The focus's handlers: `focus.get`, `focus.change`, `focus.validate`; a person's arcs level in `who_can`; the release name held as a setting (AC-G3) |
| a33ff90e | R218's arcs B1-G1: `place`'s pattern `^(now:\d{1,2}\|next\|later)$`, the rank's range checked in code |
| bc1806ab | R218's arcs B1-G2: `Pause.At`, and `Where` running a pause's exceptions at it |
| 26290ea0 | R218: `focus.validate` omits `leaving_ready` and `joining_ready` |
| 4aa01b7e | A person's arcs permission through `member.update`, and member rows carrying it (AC-G7) |
| b953b4fd | An admin's resent `edit` keeps the level stored and records nothing |
| 0f14f796 | Part 2b: a connection's arcs level, at most one, confirmed; guard `arcs_grant_admin`; enrolment's enums and ticks (AC-G4) |
| 76783ae4 | R220's arcs B1-G10: the levels are ordered, so `enrolment.approve` takes a lower level as narrowing; an operator who is not the admin is refused approving a level |
| 6ee428c5 | The arc type: filed in Idea, moving in the arc workflow, a type change into or out of it refused (B1-G11); guard `arc_off_board` |
| b6b51def | An arc's moves and the arcs permission: human-only moves need a person at edit, approvals a person at edit or an agent at edit and approve; guard `arcs_agent_approve` |
| 05dfbb13 | R221: the arc workflow on every read (`ForType`, `InStates`); an approval needs no claim (guard `arc_approval_unclaimed`); guard `board_leaves_arcs`; the type field's doc; `arc_state_not_initial` removed |
| c964d489 | Children open: an arc into Checking or Done with its children closed, each by its own workflow; guard `children_open` |
| 0552bce7 | R222: an arc's approval refused while no claim source is registered; workspace.list's open count, the I17 and F1 checks and session.end through `ForType` |
| c76dbe62 | arcMove's person branch: a person at edit who is not an admin sends a plan back and approves one (test only) |
| 6b862610 | The place hook (R221 G12): a plan's approval with `place` and a reopen write the focus version in the move's command through `ticket.UsePlacer`; an invalid place refuses the approval 422 `focus_invalid`; guards `approve_place_atomic`, `reopen_place` |
| 29f838a8 | An approval's place over the capacity is refused `minimums_over_capacity`; a paused arc's approval takes its exceptions out of the focus (tests only) |
| 9ad3c86a | An agent's approval and acceptance are recorded with the agent and its session, and a person sends each back (test only) |
| 06eb20c4 | An arc's moves back are a person's at edit: an agent is refused `human_only`, a blank reason `required_fields_missing`; the person-branch case folded in (test only) |
| 9e0b5365 | The approval wait owed by the arcs approvers in Plan review and Checking: Needs me and the digest follow, a send-back cancels it and an approval satisfies it; `approval_no_exit` on `approvers`; guard `arc_approval_owed`; plan gap B1-G15 |
| 2398caa6 | The ticket workflow's edits leave arcs: `awaits_human` both ways, a state map and its WIP count, and the occupied states' count; guards `awaits_human_leaves_arcs`, `remap_leaves_arcs`, `occupied_leaves_arcs` |
| 5e330c46 | A ticket reference reads its state's category in its own workflow, so `wait.add` on a dropped arc is refused `ticket_closed`; guard `ref_reads_own_workflow` |
| 8129b5c5 | `addressed_to=me` reads the events owed to the arcs approvers; guard `audience_arcs_approvers` |
| 764da3e9 | `OwedBy.Party`'s doc names `arcs_approvers` (gen-api) |
| 2d4a58a9 | BAT-D14: an agent's idea is quiet, pinned by a test (no server change); plan gap B1-G16 |
| fffa8dee | R224 (B1-G16): an arc's `ticket.list` row names its filer with its kind (gen-api) |
| 7e4daf3b | Part 3a: claim's arc refusals through `UseArcLimits` (`paused`, `sent_back`, `not_in_now`, `full`, `reserved`) with a `fix_call`; five guards and tests |
| 34e8840d | R227: `not_approved`; `places_free` counts agents' claims; the `fix_call` judged without the refused claim; a takeover's arc refusal tested (gen-api) |
| 02cfa411 | Part 3d: warnings `arc_no_ready_work` and `capacity_below_held` from agents' claims; the body's focus walked as set, so `holders_told` counts (gen-api) |
| 6d3cf563 | R229 (B1-G20): a planner's claim on an arc counts under that arc |
| 6754e484 | Part 3b, first half: the ready list's arc rule through `ticket.UseReadyFilter`, wired by app, fail closed (B1-G18) |
| b8012ca0 | R231: the ready list's shaping check reads the session's scopes |
| 5e714664 | R231: the claim check keeps each ready ticket's standing by its nearest arc; `TestReadyAtScale` |
| 1c350432 | R232: the ready list and the claim check read the workspace's parent links once (`ticket.ArcTree`) and walk each nearest arc in memory |
| 270161d2 | R232: an agent with no scope list may not shape |
| a4054637 | R234 (B1-G21): the digest's actor carries its session token's scopes, so the digest and `ready_for=me` agree |
| 835eed49 | R234: the claim's reserved check walks the arc tree, read once |
| afec193a | Part 3b, second half: `ready_for=me` in focus order inside each group, each `why` naming its place; `ticket.list`'s rank and cursor |
| 811d43f4 | Part 3c: `focus.validate` counts the unheld work leaving and joining agents' ready lists |
| cc733701 | R236: the rank's subquery names its workspace; the ready counts' docs say "may list" |
| d06e4628 | Part 4a: the pause notice |
| d230e358 | R237: every holder is told of a pause, a person in the bell; `holders_told` counts holders, not claims |
| 85a13b73 | Part 4b: an arc's `no_gos` and a child's `from_item` (R238, B1-G24); the rollup's and the arc block's docs follow CMA-G1 and CMA-G2 |
| b18ed82c | Part 4b: an arc's rollup with its plan flags (CMA-G2; R238, B1-G25) |
| 4882a1eb | R239: an arc's parts cut first in `ticket.get`'s current view and the snapshot, named in `omitted`; config refuses `no_gos` and `from_item` (B1-G26) |
| 8f4bced8 | R239: an arc's `quiet` reads the latest event on the arc or a child (B1-G27) |
| 21ad7dc1 | R240: one omitted key `arc` for both arc parts, the arc parts cut before refs, the arc block measured at its widest place |
| 080791fe | Part 4c: a child's arc block in `ticket.get` and `snapshot.get`, its place through a focus hook app wires, fail closed (CMA-G1) |
| f848d526 | Part 4d: a pause's exceptions guarded; paused work out of the column's count and its WIP limit, and raising no claim flags, through a fifth focus hook app wires |
| b4d73135 | R245, CMA-G3: `CardBudget` 1,128, the card's size test with `arc` and `paused` at their widest |
| 4a99aca1 | R245, B1-G28: the arc block cuts the goal first, then the no-gos from the last line back, each cut marked |
| 83586360 | R245, B1-G29: no arc block place before any focus is set |
| 5927537c | R245: a WIP refusal's `tickets` leave paused tickets out |
| 19fa7067 | R245: `HeldBy` fails closed on a missing arc tree |
| b6310247 | R245: paused work measured at 2,000 tickets |
| e468a624 | `errNoArcPlace`'s comment: a block names no place only before any focus is set |
| 2eabd7e8 | R245: the send-back notice, `ticket.sent_back`, an agent's notice and a person's bell row; guard `sent_back_notice`; plan gap B1-G30 |
| 77988de9 | R245: a WIP refusal's tickets read with a limit, the rest counted under `omitted.tickets`, cut to the budget |
| b0aa0dd8 | The ticket I-check's `updated_seq` leaves `ticket.sent_back` out, as it leaves `ticket.unblocked` |
| eec68645 | The integrity walk: an arc by real moves passes every check and audit verify's after each stage; `apitest.World.Audit` |
| dffc1a7a | The walk's comment names what it checks |
| 21d5c9f1 | R252: the focus's checks in its module, the focus replay, `focus_valid` and `arc_state_known`; `ticket_state_known` leaves arcs to `arc_state_known`; plan gaps B1-G32 and B1-G33 |
| eda7118d | Part 5: the digest's focus line through `digest.UseFocusLine`, wired by app's arc-hooks, fail closed at start; CMA-G6's cut; cut first and whole in the digest's fit; plan gap B1-G34 |
| 90457897 | Part 6: the CLI's digest prints the focus line |
| bc8343a0 | R255: an approval's or a reopen's `focus.changed` names its arc and place, and `focus_after_approval`; what other writes cause is a warning a change keeps, left out of `focus_valid` and shown by `focus.get` and `focus.validate`; an empty Now reads "Now: loose work" |
| 3404d15a | Part 7 (R218 B1-G6): hotfix-batch-7a's registry rule, ported unchanged: a proposable operation is a write a web session sends, and one a token reaches too declares `human_only` |
| 9630238c | Part 7: `focus.change` proposable off the floor; the hook's one exception, an agent at edit and approve approving `focus.change`; `proposal.create`'s `focus.change` at the arcs permission's propose only (guard `focus_propose_only`); the approval's focus row and `focus.changed` name the proposal; the proposal's line, staleness and Approve rows |
| dcf54783 | Part 7's guard case: `proposal_mismatch` switched off fails `TestAgentProposesFocus`, as plan section 7 names it |
| 09fc6e54 | The merged tree: `TestAgentApprovesFocusOnly` names a real item for slice 3's proposable `item.update`, which is not a floor write, so the hook refuses it `human_only` |
| 94ab2928 | R256 B1-G35: `proposal.create` reads the operation before its scope (`registry.ScopedInput`); `focus.change` takes `arcs_propose` or above, the rest `propose`; `proposerGone` reads the same |
| b35d2d8a | R256 B1-G36: `proposal.list` and `proposal.get` show an agent at edit and approve the `focus.change` proposals it may approve, and no others |
| efcfc60a | R256 B1-G37: `focus` registers its proposed check; `proposal.create` refuses a focus `focus.change` would refuse, `focus_invalid` |

### Part 1a: the focus's pure part

`internal/focus/validate.go` and `change.go`, beside the fixed `Focus`, `Place`, `Pause`, `Validate` and `Where`, whose signatures are unchanged. Added beside them: `NowMaxOf` and `DefaultNowMax` (3), `Listed`, `Changes`, `Apply`, `Payload`, `ChangedBudget` (2,048), `Encode` and `Decode`, and the violation codes as constants.

- **Validate** reports `arc_unknown`, `not_an_arc`, `arc_listed_twice`, `too_many_in_now`, `minimums_over_capacity`, `at_least_over_at_most` and `exception_not_inside`, each with the arc's place as its field (`now[1].arc`, `paused[0].except[0]`) and a detail naming the arc and a fix; `too_many_arcs` (R206) alone when the count passes 50. A closed arc still listed is the warning `arc_closed` (ruling 11). An exception counts as listed, so an arc both in Now and an exception is `arc_listed_twice`. Capacity 0 is no limit. The warnings needing the store (an arc in Now with no ready work, capacity below the claims held) are the handler's.
- **Where** ranks Now's arcs by place; an exception runs in Now after Now's arcs, in the pauses' order (B1-G2); Next and Paused by place; work under no arc is loose at `loose_at + 1`, before the arc of that rank; an unlisted arc is later, and the caller walks up to the next arc above (`Listed`), since a smaller arc follows the arc it sits in. Before any focus is set (version 0), everything is loose work in Now (section 7's upgrade).
- **The change wording** (R206's builder part): one line per change, each with its whole new value, so replay applies it to the version before: `release: "Release 1.4" "2026-12-01" to none`, `now_max: 3 to 4`, `loose_at: 0 to 1`, and per arc `PA-10: now #2 (at least 1, at most 2) to now #1 (at least 2)`, `next #1`, `paused #1`, `except #1 of PA-30` or `later`. Every arc whose place, rank or limits change is listed, so the lists rebuild from the places alone.

| Test | Red run (`go test -overlay`, mutants in the work directory) | Grade |
|---|---|---|
| `TestValidateRules` (new): each violation's code and field, a fix in each detail, the closed arc's warning, now_max's default and capacity 0 | `exception_not_inside` never reported: "exception_not_inside: problems [] warnings [], want exception_not_inside@paused[0].except[0]" | Keep |
| `TestWhere` (new): every section and rank, exceptions after Now, loose at `loose_at`, no focus as loose | The contract's `Where` (no section): "Where("PA-20") = #0, want now #1" | Keep |
| `TestChangesReplay` (new): replay byte for byte through five versions with a quoted release holding " to ", the wording of one arc's change, no change words nothing, and `Payload`'s forms at 20, 21 and 20 long changes | Arcs dropped from the focus not worded: "step 3: an exception names an arc that is not paused" | Keep |
| `TestValidateCountsExceptions` (the contract's, changed): 50 arcs pass with no problem now that the rest is built; 51 report `too_many_arcs` alone | Its red runs are the contract's, above | Keep |

**Checks at 60dab30b.** `go build ./...`, `go vet` of `focus` and `app`, `gofmt -l` (empty). `go test -count=1 -p 2` of `focus`, `app` and `tools/namescan` on SQLite and on PostgreSQL through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`: 3 of 3 packages ok on each; `focus` has 5 tests. **R90 triage:** two reds on the first run, both the tests' own: replay compared `now_max` read through its default against a stored 0 (the wording now carries the stored value, and the handler stores `now_max` explicitly), and the 2 KB case's focus was within 2 KB (the case now moves 19 exceptions with 29-character keys into Now).

### Part 1b: NearestArc and the focus's handlers

- **NearestArc** (`internal/ticket/arcs.go`) walks a ticket's parent links up to the first ticket of the config's arc type, closed or not; an arc's own is the arc above it. A key of another workspace or of no ticket is 404 `not_found`. The walk stops at 100 links.
- **focus.get** reads the row (version 0 and everything loose while none is set; `now_max` 3), the capacity from `limits.workspace` (R186), and the agents' live claims, each counted under the first arc the focus lists up its ticket's nearest arcs: `agents` per Now arc, `finishing` per paused arc, `minimums_waiting`, `places_free`. A person's claim counts in `places_free` and nowhere else. No cut: R206 measured the page within 8 KB.
- **focus.change** checks the version (0 while none is set), then `Validate` against the named tickets and their parents; a problem is 422 `focus_invalid` with every violation, `who_can` naming the people at edit and a `fix_call` to `focus.get`. A no-op answers `unchanged` and records nothing. Otherwise it writes `focus.changed` (`Payload`'s listed or body form) and the row, inserted at version 1 or updated at the expected version. `now_max` is stored explicitly. An arc entering Now with no at least takes 1 (B1-G3). Warnings: Validate's, and `capacity_below_held` (capacity under the claims held now).
- **The arcs permission for people:** an admin reads as edit, anyone else as `membership.arcs`. `focus.change` needs edit and `focus.validate` propose or above, else 403 `arcs_permission_required` with `needed` and `who_can`. `core.WhoCanQuery` gains `Arcs`, the level a person needs. An agent's level is the registry scope, refused `scope_missing` at stage 2a (plan section 2's common refusal). Guard `focus_edit_only`.
- **focus.validate** is `focus.change`'s check, storing nothing: violations, the changes (20, then `changes_count`), warnings, and the effects `holders_told`, `places_used` and `minimums_waiting`.
- **AC-G3, as the config's:** `focus.body` stays exempt from the redaction's row pass, and `redact`'s hold queries gain `focus`. A redaction of a `focus.changed` event whose text the focus row still holds is held, and `focus.change` edits the release name first.
- `TestArcsParametersRefusedUntilBuilt` loses its three focus lines.

| Test | Red run | Grade |
|---|---|---|
| `TestNearestArc` (new, `ticket`): two up, the nearest of two, an arc in an arc, an arc at the top, loose, unknown key, another workspace's key | The contract's stub: "no arc: NearestArc(PA-3) = "", 500 internal: ticket.NearestArc is declared, but not built yet." | Keep |
| `TestFocusChangeAndGet` (new): no focus, validate then change, get, the event's replay to the row, a no-op, a stale version, `not_an_arc` and `arc_unknown` at their places with `who_can`, a closed arc's warning | `focus.Module` unbound: "focus.get: 500 … its handler is not built yet"; at least not raised on entering Now: "focus.validate: … PA-1: later to now #1 (at least 0, at most 2)" | Keep |
| `TestFocusChangeNeedsEdit` (new): none, propose only and edit for a person; an admin; agents at `arcs_propose`, no level and `arcs` | Guard `focus_edit_only` off: "focus.change: 200 … want a problem document" | Keep |
| `TestFocusGetCounts` (new): an agent under a Now arc, an agent under a smaller arc inside a paused arc, a person's claim not counted | Walk up removed: "Paused:[{Arc:PA-2 Except:[] Finishing:0}]" | Keep |
| `TestOccurrenceEventHeldByItsObject`, case `focus` (new, `redact`) | Hold query removed: "the plan lists 1 events, none holding focus PA's body in edit_first" | Keep |

The arc type is set in the test rows, since `ticket.create` files no arc until the arc type part is built. Mutants and overlays are in the work directory (`ov/na`, `ov/h1`, `ov/h2`).

**Checks at 63caa45e.** `go build ./...`, `go vet` of `focus`, `ticket`, `core`, `redact` and `app`, `gofmt -l` (empty). `go test -count=1 -p 2 -timeout 30m` of `focus`, `ticket`, `core`, `redact`, `app`, `api` and `tools/namescan`: on SQLite 6 of 7 packages ok; on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) 6 of 7 ok. No declaration changed, so the API was not regenerated. **R90 triage:** the one red on both engines is `redact`'s `TestRedactionCoverage`: "claim.idle_stop is neither a place a redaction reaches nor exempt". It is slice 3's: migration 11004 adds the column, and `register.go` names it neither at the merge's slice-3 commit nor at slice-3's head (280c0f17). The merge's checks did not run `redact`. Slice 3's fix is to register or exempt it. It is left to slice 3.

**Not built in this part:** `focus.validate`'s `leaving_ready` and `joining_ready`, and the warning for an arc in Now with no ready work, which need the ready list's focus order (the claims part). The proposal path is B1-G6.

### R218's items

**Premise note.** R218 (on `phase-2-build`) rules arcs B1-G1, G2 and G6, the omitted counts and AC-G3. Confirmed at 79d9e941: `place`'s pattern is the constant `PatternArcPlace` (`internal/api/common.go:154`) and a copy in the tag (`internal/api/ticket.go:253`), and `ticket.transition` refuses `place` as not built (`internal/ticket/transition.go:138`); `Pause` has no rank (`internal/focus/focus.go:42`), and `Where` runs exceptions after Now's arcs (`internal/focus/validate.go:137`); the plan's `focus.change` body names a pause by `arc` and `except` alone (arcs plan, section 2); `FocusEffects` shows `leaving_ready` and `joining_ready` as 0 (`internal/api/focus.go:136`). AC-G3 stands as built.

- **Arcs B1-G1.** `place`'s pattern is `^(now:\d{1,2}|next|later)$`. `ticket.transition` reads it first (`parsePlace`, `internal/ticket/arcs.go`): a rank outside 1 to 20 (`api.ArcPlaceRankMax`, as `now_max`'s most), or with a leading zero (`now:05`), is 400 `validation_failed` on `place`, the schema's refusal, before the not-built refusal. `TestEverySchemaRefusalFits` is green: the every-field-wrong refusal names all 11 violations within 1,536 bytes.
- **Arcs B1-G2.** `Pause.At` is the arc's rank in Now when it was paused. It is derived, never sent: `pausedAt` gives the At an arc kept while paused in the version before, its rank in that version's Now when this change pauses it, else 0. `focus.change` (`fromBody`) and replay (`Apply`) derive it alike, so the change wording does not name it and replay still rebuilds the row byte for byte; the body form and the row store it as `at`. `Where` lays Now's rows out as slots: a pause's exceptions run before the arc now at its At, those of one slot in the pauses' order; At 0, or past Now's arcs, runs them after Now's arcs, as built. Loose work goes first in the slot before the arc at `loose_at + 1`. `focus.get`'s paused rows show `at` (a declared output field, beside the plan's `arc` and `except`, so a client can draw the exceptions where they run).
- **leaving_ready and joining_ready** are `*int`, omitted while not counted.

| Test | Red run | Grade |
|---|---|---|
| `TestTransitionPlaceRank` (new, `ticket`): `now:0`, `now:00`, `now:05`, `now:21`, `now:99` refused 400 on `place`; `now:1`, `now:20`, `next`, `later` pass it | Shorter pattern, no code check: "ticket.transition: 500 internal … place is declared, but not built yet; want 400 validation_failed" | Keep |
| `TestEverySchemaRefusalFits` (`httpapi`, unchanged) | Red at 79d9e941: 1,540 bytes (above) | Keep |
| `TestWhere`, case "with At" (added): exceptions at At 2, at 0 and at 9, loose in At's slot, the paused arc's rank | `pausedAt` stubbed to 0 and the old `Where`: "with At: Where("PA-39") = now #5, want now #2" and four more | Keep |
| `TestPausedAt` (new): from Now, kept while paused, from Next, unlisted | Stub returning 0: "pausedAt(PA-20) = 0, want 1" | Keep |
| `TestChangesReplay` (changed): steps pausing from Now (At 1), from Next (none), keeping At while paused, and pausing from Now's #2 | Stub: "step 2: replay … want … "at":1" | Keep |
| `TestFocusChangeAndGet`, pause from Now (added): `focus.get` shows `at` 1, and none for an arc paused from outside Now | No `at` on the row: "a pause from Now: [{Arc:PA-1 … At:0 …}]" | Keep |
| `TestFocusChangeAndGet`, the omitted counts (added) | As built: "focus.validate's effects: {… "leaving_ready":0 …}" | Keep |

**Checks at 26290ea0.** `go build ./...`, `go vet` of `api`, `focus`, `ticket`, `httpapi` and `app`, `gofmt -l` (empty). `scripts/gen-api.sh` after each declaration; `scripts/check-api-drift.sh`: none. `go test -count=1 -p 2 -timeout 30m` of `api`, `focus`, `ticket`, `httpapi`, `app`, `tools/namescan` and `tools/openapi`: 7 of 7 ok on SQLite, and 7 of 7 ok on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`; `ticket` alone, then the rest). `redact`'s `TestRedactionCoverage` (`claim.idle_stop`) is slice 3's under R218 and was not rerun.

### Part 2a: a person's arcs permission

- **member.update's `arcs`** (none, propose or edit) is stored in `membership.arcs` ('' for none) for a person; on an agent's membership it is 400 `validation_failed` on `arcs`, since an agent's level is its connection's. The operation stays admin-only (its `Access`), so the edit level alone does not give the permission (BAT-D40). The same level again records nothing; `member.updated` carries `arcs` and `was.arcs`, each absent for none.
- **Member rows (AC-G7):** `member.list` and `member.get` carry `arcs` as the level the focus reads: an admin's edit, a person's stored level, absent for none and for an agent. The row's cut is unchanged; `size_test` passes.
- `TestArcsParametersRefusedUntilBuilt` loses `member.update`'s line.

| Test | Red run | Grade |
|---|---|---|
| `TestArcsPermissionAdminOnly` (new, `workspace`): a member, and a person at edit, refused 403; an admin gives edit and propose, the same level again records nothing, none removes it; the rows' levels; an agent's membership refused on `arcs` | The not-built refusal: "an admin's level: "", want edit" and "member.update: 500 … arcs is declared, but not built yet" | Keep |
| `TestMembers` (changed): the admin's row reads `arcs: edit` | — | Keep |

**Checks at 4aa01b7e.** `go build ./...`, `go vet` of `workspace` and `ticket`, `gofmt -l` (empty); `gen-api`, drift none. `go test -count=1 -p 2 -timeout 30m`: on SQLite `workspace`, `ticket`, `focus`, `proposal`, `api`, `app`, `tools/namescan`, `tools/openapi` 8 of 8 ok; on PostgreSQL `workspace`, `focus`, `proposal`, `api`, `app` 5 of 5 ok (`ticket`'s change is a test line removed; it ran on PostgreSQL at 26290ea0).

### Part 2b: an agent's arcs permission

The coordinator accepted B1-G8 (`focus.get`'s paused rows show `at`), loose work first in its slot ahead of exceptions, and member rows showing an admin as edit; all three stand as built.

- **An admin's resent edit (member.update):** an admin holds edit by its access, and its row shows it. An `edit` sent for a member who stays an admin keeps the stored level, so resending the row's `edit` over a stored '' records nothing.
- **A connection's level:** `connection.add`, `.update` (and so `.update_batch`, whose items are `connection.update` commands) store `arcs_propose`, `arcs` or `arcs_approve`, at most one (400 `validation_failed` on `scopes`, naming the levels held). Each is a power its `confirm` lists, as `decide` is (R95(a)). `session.get` shows the level among the connection's scopes.
- **Guard `arcs_grant_admin` (arcs B1-G7):** a change to a connection's arcs level, given, raised, lowered or removed, needs an admin of every workspace the connection lists (403 `access_required`, `who_can` naming that workspace's admins). An operator's reach (`callerScope.covers`) still changes the connection's other scopes, and not its level. It runs at `Authorize` in `connection.add`, `connection.update` and `enrolment.approve`. `member.update` needs no path of its own: it is admin-only by its stage, and an operator is no admin there.
- **Enrolment (AC-G4):** `enrolment.request`'s `scopes`, and `enrolment.approve`'s `scopes` and `confirm`, gain the three levels; a request holds at most one (400 on `scopes`), and an approval granting one needs its own tick, as `decide`'s does (guard `scope_ticks`). Grants keep none: an agent never gives the permission (plan section 4), so `grant.create` and `provision.connection_add` refuse the levels by their enums.
- `apitest.Powers` lists the levels, so a world's agent can hold one.

| Test | Red run | Grade |
|---|---|---|
| `TestArcsPermissionAdminOnly` (`workspace`, one case added): an admin's resent `edit` over '' keeps version 1 | "an admin's resent edit: {… Version:2} EventSeq:3" | Keep |
| `TestConnectionArcsLevels` (`ticket`; was `TestArcsPermissionRefusedUntilBuilt`): each level 422 without its confirm and 201 with it, two levels 400 on `scopes` on add and update, update to `arcs_approve` with confirm, `session.get` shows it | The not-built refusal: "connection.add: 500 internal … arcs_propose is declared, but not built yet; want 422" | Keep |
| `TestArcsPermissionAdminOnly` (new, `identity`; guard `arcs_grant_admin`): an operator who is not PB's admin refused 403 adding, giving, removing and changing a level, and allowed to narrow other scopes under one; PB's admin gives it | Not built: "connection.add: 500 internal … arcs is declared, but not built yet; want 403". Guard off: "connection.add: 201 …, want a problem document" | Keep |
| `TestEnrolmentArcsLevels` (new, `identity`): two levels 400 on `scopes`; `arcs_approve` asked, its tick needed, granted with it | Before the enums: "enrolment.request: 400 … scopes[2]: expected value to be one of …; want 201". The two-levels case passed by the enum before, and by `oneArcsLevel` now | Keep |

**Checks at 0f14f796.** `go build ./...`, `go vet` of `identity`, `api`, `workspace`, `apitest` and `ticket`, `gofmt -l` (empty); `gen-api`, drift none. `go test -count=1 -p 2 -timeout 30m`: on SQLite `identity`, `workspace`, `ticket`, `api`, `httpapi`, `app` 6 of 8 ok, with `redact` and `apitest` red as below; on PostgreSQL `identity`, `workspace`, `ticket`, `api`, `httpapi`, `app` 6 of 7 ok, with `redact` red as below; `tools/namescan` and `tools/openapi` ok. With `-tags guardtest` and `arcs_grant_admin` off, `TestArcsPermissionAdminOnly` (`identity`) fails, as its guard case expects.

**R90 triage.** `redact`'s `TestRedactionCoverage`, "claim.idle_stop is neither a place a redaction reaches nor exempt", on both engines, is slice 3's (R218), and its only failure. `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail at `ticket.transition`, 422 `review_required` (slice 3's reviews, reached by the upgrade worlds' moves); they fail alike with the `apitest` this part changes put back, so they are slice 3's merge, not this part. A follow-up for slice 3.

### R220: the ordered levels

R220 rules B1-G9 as built (only an admin of every workspace the connection lists gives an arcs level) and B1-G10: the levels are ordered, edit and approve including edit and edit including propose.

- **Narrowing (`enrolment.approve`):** a granted arcs level at or below one the request asked for is narrowing (identity `arcsWithin`), so `arcs` approved for an `arcs_approve` request is 200 and grants `arcs`. A level above the one asked stays 422 `not_narrowing` on `scopes`.
- **An operator who is not the admin:** approving a request that asks for a level in a workspace the operator is no admin of is 403 `access_required` while the approval grants the level (guard `arcs_grant_admin`); the same approval without the level is 200.

| Test | Red run | Grade |
|---|---|---|
| `TestEnrolmentArcsLevels` (`identity`, two cases added): `arcs_approve` asked and `arcs` approved, 200 granting `arcs` and not `arcs_approve`; `arcs_propose` asked and `arcs` approved, 422 on `scopes` | With the committed `enrolment.go` overlaid (`go test -overlay`): "enrolment.approve: 422 … not_narrowing … The request did not ask for the scopes arcs.; want 200" | Keep |
| `TestArcsPermissionAdminOnly` (`identity`, one case added): the operator, no longer PB's admin, approving a PB request with `arcs` is 403, and without it 200 | Guard off (`-tags guardtest`, `arcs_grant_admin`): "enrolment.approve: 200 …, want a problem document" | Keep |

**Checks at 76783ae4.** `go build ./...`, `go vet` of `identity`, `gofmt -l` (empty). `go test -count=1 -p 2 -timeout 30m` of `identity` and `app`: 2 of 2 ok on SQLite and 2 of 2 ok on PostgreSQL; `tools/namescan` ok. `apitest`'s two upgrade-world reds are slice 3's (R220) and were not rerun.

### The arc type

The first step of the arc type and its moves. Premise, checked in the code: every ticket path read the config's workflow (`create.go`'s `Workflow.Initial`, `model.go`'s `category`, `workflow.Evaluate`'s `Edge` and `StateByName` on `cfg.Workflow`), and `checkType` refused any type the config does not list, so an arc could be neither filed nor moved.

- **The arc workflow:** a ticket of the config's arc type reads the arc workflow in place of the config's (ticket `space.withArc`), wherever a ticket write loads it (`loadTarget`: `ticket.transition`, `ticket.update` and the rest), in `ticket.create` once the type is known, and in `ticket.get`, whose `next_transitions` are the arc workflow's. An arc starts in its first state, Idea.
- **The type:** `checkType` admits the arc type, a type of its own apart from the config's list (ruling 9). A type change into or out of it is 422 `invalid_reference` on `type` (B1-G11).
- **Off the board (guard `arc_off_board`):** `board.get` leaves tickets of the arc type out, so an arc in Done never lands in a column that shares the name.
- Not in this step: the moves' permissions, `children_open`, `place` and Reopen's place, and the approval wait owed by the arcs approvers. `workflow.ArcsNotBuilt` still refuses `arc_workflow`, `arc_type` and `approvers`: the arc workflow's validation is B3's, and the approval wait is not built.

| Test | Red run | Grade |
|---|---|---|
| `TestArcMovesInArcWorkflow` (new, `ticket`): an arc is created in Idea, `ticket.get` offers To shape, it moves there and not to the config's `ready`; a type change to or from `arc` is 422 on `type` | With the committed `ticket` files overlaid: "ticket.create: 422 … The config has no type \"arc\"." With only `checkArcType`'s call removed: "ticket.update: 200 …, want a problem document" | Keep |
| `TestArcNotOnBoard` (new, `ticket`; guard `arc_off_board`): an arc in `done` is not among the board's cards, and a ticket is | Guard off: "board cards map[PA-1:true PA-2:true]: want PA-2 and not the arc PA-1" | Keep |

**Checks at 6ee428c5.** `go build ./...`, `go vet` of `ticket`, `gofmt -l` (empty); no declaration changed, so no `gen-api`. `go test -count=1 -p 2 -timeout 30m` of `ticket`, `focus`, `app` and `httpapi`: 4 of 4 ok on SQLite, and 4 of 4 ok on PostgreSQL (`ticket` alone, then the rest); `tools/namescan` ok.

### An arc's moves and the arcs permission

- **At `Authorize`** (ticket `arcMove`, after the edge's human-only and role checks): on a ticket of the arc type, a human-only move (Shape this, the moves back, Reopen, Drop) needs a person at edit (an admin, or `membership.arcs` edit), and a move out of a state whose `approvers` is `arcs` (Approve plan, Accept) a person at edit or an agent whose connection holds `arcs_approve`. Otherwise 403 `arcs_permission_required` with `needed` `edit`, or `approve` for an agent, and `who_can` naming the people at edit. The moves are found from the workflow's shape (`human_only`, the source state's `approvers`), not its labels. An agent's human-only move stays 403 `human_only`.
- An agent's approval, like any agent's write in a review state, needs its claim on the arc (slice 3's lease); a person's does not.

| Test | Red run | Grade |
|---|---|---|
| `TestAgentApprovesAtEditAndApprove` (new, `ticket`; guard `arcs_agent_approve`): in Plan review an agent at `arcs` approving is 403 `needed` approve; a member below edit approving or sending back is 403 `needed` edit; an agent at `arcs_approve` with its claim approves (200) and is refused the human-only send back (`human_only`); the lead, an admin, sends it back | With the committed `transition.go` overlaid, and with the guard off: "ticket.transition: 409 claim_required … needs your session's claim on it" where 403 was wanted | Keep |

**Checks at b6b51def.** `go build ./...`, `go vet` of `ticket`, `gofmt -l` (empty). `go test -count=1 -p 2 -timeout 30m` of `ticket`, `app` and `focus`: 3 of 3 ok on SQLite and 3 of 3 ok on PostgreSQL (`ticket` alone); `tools/namescan` ok.

### R221: the arc workflow on every read

**Premise, at be5f1701.** Only single-ticket paths gave an arc its workflow: `space.withArc` (`internal/ticket/model.go:45`) swaps the space's workflow, at `loadTarget`, `ticket.create` and `readTicket` (`read.go:80`, which the snapshot and the current view go through). Every read over many tickets built its state list from the config's workflow alone, so an arc in a state the config lacks, or shares by name, was judged by the wrong workflow: `ticket.list`'s `category` (`read.go:501`); `ready_for=me` (`ReadyMine`, `ready.go:66` and `:101`, with `takerRole` and `categoryOf`); behind's three reasons (`statesIn` and `behindScope`, `behind.go:155`) and item's two (`behindIn`, `internal/item/behind.go:66`); the claim flags (`readClaimFlags`, `claimflags.go:58`, its category map keyed by state name); and the digest's what-blocks (`WhatBlocks` and `nextMove`, `digest.go:73`, evaluating with the config's workflow).

**Plan.** One helper, `workflow.Config.ForType(type)`, is the config a ticket of that type reads: the arc type's in the arc workflow, every other type's in the config's. `withArc` calls it. `ticket.InStates` builds on it the condition on ticket `t` that its state is in the categories given within its own workflow, `(t.type <> arc AND t.state IN (config's)) OR (t.type = arc AND t.state IN (arc's))`, and each read above uses it, judging a row by `ForType(row's type)`. Verification: a `ticket.list` with `type=arc&category=ready` and an agent's `ready_for=me` list an arc in To shape, a ready state only the arc workflow has; red without the helper.

**Built (05dfbb13).** As planned. `withArc` keeps the stored config beside the arc's (`space.forType`), so a path holding an arc's space still judges its children by their own workflow. Item's `behindIn` calls `ticket.InStates`. The snapshot and the current view already read through `readTicket`'s `withArc`.

### R221: an approval needs no claim, the names, the type's doc

- **The approval's exemption (guard `arc_approval_unclaimed`):** `ticket.arcApproval` marks a move out of an arc's state whose `approvers` is `arcs`. That move skips the lease (stage 9) and counts as holding the claim for `requires_claim`; `arcMove` has already let only a person at edit or an agent at edit and approve make it. `TestAgentApprovesAtEditAndApprove` no longer takes a claim before approving.
- **Names:** the ticket guard `arc_off_board` is `board_leaves_arcs`. `api/ticket.go`'s create `type` says it takes the config's types or the arc type, and update's that a change to or from the arc type is refused; regenerated (gen-api; drift none).
- **`arc_state_not_initial` removed:** nothing declared it (`internal/problem/codes.go`, the code count 92).

| Test | Red run | Grade |
|---|---|---|
| `TestArcWorkflowOnEveryRead` (new, `ticket`): `ticket.list type=arc&category=ready` lists an arc in To shape, and an agent's `ready_for=me` lists it "ready, unassigned" | With the seven read files of be5f1701 overlaid: "type=arc&category=ready lists []; want [PA-1]" and "ready_for=me: PA-1's why []" | Keep |
| `TestArcApprovalNeedsNoClaim` (new, `ticket`; guard `arc_approval_unclaimed`): while a planner's session holds an arc in Plan review, an agent at edit and approve approves it; while another holds one in Checking, the lead accepts it | Guard off: "409 not_holder … PA-1 is claimed by planner-1's session" | Keep |
| `TestArcNotOnBoard`, guard renamed `board_leaves_arcs` | Guard off: fails as before | Keep |

### Children open

- **At Load and Rules** (ticket `openChildren`, guard `children_open`): an arc's move into a state that is done, or has an edge into a done state (Checking, Done in the seed, found from the workflow's shape), lists the arc's direct children whose state, in each child's own workflow, is neither done nor closed. Any such child makes the move 409 `children_open`, reported alone after a missing edge: the first 10 keys in `children`, the count in `open`, and a `fix_call` `GET /v1/workspaces/{ws}/tickets?parent={arc}`.

| Test | Red run | Grade |
|---|---|---|
| `TestCheckingNeedsNoOpenChild` (new, `ticket`; guard `children_open`): an arc in Building with a child in Backlog, one in Won't fix and a smaller arc in Dropped is refused Checking, naming the Backlog child alone, with the fix_call; with that child Done it moves | Guard off: "200 … want a problem document". Mutant, the children judged by the arc's config (`sp.Config.ForType`): "children [PA-2 PA-3]" and the closed child kept open | Keep |

**Checks at c964d489.** `go build ./...`, `go vet` of the packages touched, `gofmt -l` (empty), `scripts/check-api-drift.sh` (none). `go test -count=1 -p 2 -timeout 30m`: SQLite 7 of 7 ok (`ticket`, `item`, `workflow`, `problem`, `digest`, `app`, `httpapi`, at 05dfbb13 but for `problem`'s count; `ticket`, `app` and `problem` again at c964d489); PostgreSQL 7 of 7 ok (`ticket` alone, then the six others); `tools/namescan` ok.

### R222: the approval fails closed, and the remaining readers

- **The approval exemption fails closed** (ticket.transition's Version phase): a move `arcApproval` exempts from the lease is refused with the lease's own `errNoClaims` (500) while no claim source is registered.
- **The remaining readers judge an arc by the arc workflow,** each reading the ticket's type and `ForType`: workspace.list's `open_tickets` (workspace `openTickets`), the I17 check (wait `openOnClosed`), the F1 check (item `openOnClosed`) and session.end's unhanded claims (claim `Unhanded`).
- children_open's reach, into a done state or a state with an edge into one, stands as built (R222).

| Test | Red run | Grade |
|---|---|---|
| `TestArcApprovalFailsClosed` (new, `ticket`): with the claim source removed, the lead's approval of an arc in Plan review is refused 500 and the arc keeps its version | Before the change: "without a claim source: 200 …; want refused" and "PA-1 is at version 2 after a refusal; want 1" | Keep |
| `TestArcReadersUseArcWorkflow` (new, `ticket`): an arc in Dropped (closed in the arc workflow, unknown to the config's) leaves workspace.list's open count and makes its open wait and open item fail I17 and F1; an agent's claim on an arc in Shaping refuses session.end with `handoff_required` | Before the change, all four: "counts 1 open tickets, want 0"; I17 and F1 "passes with the open one on a dropped arc"; session.end "200 …, want a problem document" | Keep |

**Checks at 0552bce7.** `go build ./...`, `go vet` of the packages touched, `gofmt -l` (empty). `go test -count=1 -p 2 -timeout 30m`: SQLite 6 of 6 ok (`ticket`, `item`, `wait`, `workspace`, `claim`, `app`); PostgreSQL 6 of 6 ok (`ticket` alone, then the five others); `tools/namescan` ok. No API change, so no gen-api.

### arcMove's person branch

Two mutants of `arcMove`'s `access == "admin" || arcs == core.ArcsEdit`, run on `ticket`'s arc tests: dropping the admin side failed five tests; dropping the edit side, so that only an admin passes, survived, since every person who moved an arc was the admin lead. `TestAgentApprovesAtEditAndApprove` gains the missing case.

| Test | Red run | Grade |
|---|---|---|
| `TestAgentApprovesAtEditAndApprove` (extended): dev-1, a member at edit and not an admin, sends a plan back with a reason and approves one | The admin-only mutant: "403 … arcs_permission_required … Moving PA-1 to shaping needs the arcs permission at edit" | Keep |

**Checks at c76dbe62.** `go vet ./internal/ticket`, `gofmt -l` (empty). `ticket` ok on SQLite and on PostgreSQL. A test-only change: no other package is touched.

### The place hook (R221 G12)

- **The hook.** `ticket` declares `Placer` and `Placement` (`internal/ticket/place.go`), registered with `ticket.UsePlacer`; `focus.PlaceArc` provides it, and app's arc-hooks module wires it beside `claim.UseArcLimits`. `app.New` refuses to start without it, under guard `arc_hook`. `TestImportGraph`'s comment names both hooks; no import edge is added, since `ticket` never imports `focus`.
- **Which moves place an arc,** read from the arc workflow's shape: a plan's approval (out of the arcs approvers' state into an open one, not a human-only move back) at its `place`; Reopen (out of a done state into an open one) at the top of Next (R188). `place` on any other move is refused 400 `validation_failed` on `place`, as the rank's range is.
- **Judged when the move loads, refused in Rules, written in Apply** (the coordinator's ruling): `PlaceArc` builds the focus focus.change would store, through `check`, so the focus's own `Validate` and focus.change's default apply: an arc entering Now takes at least 1, and one already there keeps its at least and at most. A focus that the place makes invalid refuses the move 422 `focus_invalid` with its violations, and neither the arc nor the focus moves (guard `approve_place_atomic`). A valid one writes the focus version and `focus.changed` right after the ticket's row, so the event's seq is the move's plus one. A place the arc already has writes nothing.
- **Where it goes:** `now:N` past Now's end goes last; `next` goes last in Next; `later` takes it out of the focus. The loose-work row keeps the arcs ahead of it, and an arc put in its slot goes after it. A pause keeps its `at`; leaving a pause's exceptions, the arc leaves that list.
- **No placer:** a move that places an arc is refused 500 (`errNoPlacer`), never made without its focus version (R33).
- **The contract:** ticket.transition declares `focus.changed` among its events and `focus_invalid` among its refusals (gen-api; check-api-drift: none). focus.change's own write is now `write`, shared with `PlaceArc`. `TestTransitionPlaceRank` approves an arc's plan at a stale version for the ranks in range (refused 409 only), and `TestArcsParametersRefusedUntilBuilt` loses its `place` case.

| Test | Red run | Grade |
|---|---|---|
| `TestApproveAndPlaceOneCommand` (new, `ticket`): `now:1` on no focus writes version 1 with the arc at least 1 and `focus.changed` at the move's seq plus one, and the event's changes rebuild the stored body; Now full refuses the next approval 422 `focus_invalid` (`too_many_in_now`), both left as they were; `next` puts arcs last in Next; no `place`, no version; `place` on a send-back or a task's move is 400 on `place`; no placer, 500 and unchanged | Before the change (overlay of `transition.go` and `create.go`): "500 … ticket.transition's place is declared, but not built yet"; guard `approve_place_atomic` off: "200 …, want a problem document" | Keep |
| `TestReopenTopOfNext` (new, `ticket`): Reopen puts a done arc at Next #1 ahead of the arc there, `focus.changed` next to the move, its child untouched; again at Next #1, no version; from Now, out of Now to Next #1; Reopen with `place` is 400 | Before the change: the `place` case, "500 … not built yet"; guard `reopen_place` off: "after the reopen: … Version:1 …" | Keep |
| `TestPlaced` (new, `focus`): seven places over a focus with a loose row at 1 and a pause with an exception and `at` 2 | A mutant without the loose row's shifts: 5 of 7 cases fail | Keep |
| `TestArcHookRequired` (extended, `app`): limits set and no placer, refused "no focus placer is registered" | Before the change (overlay of `app.go`): "without the focus placer: app.New started"; guard `arc_hook` off: "without the arc limits: app.New started" | Keep |

**Checks at 6b862610.** `go build ./...`, `go vet` of `ticket`, `focus`, `app` and `api`, `gofmt -l` (empty); `scripts/gen-api.sh`, then `scripts/check-api-drift.sh`: none. `go test -count=1 -p 2 -timeout 30m`: SQLite 7 of 7 ok (`ticket`, `focus`, `app`, `api`, `httpapi`, `tools/namescan`, `tools/openapi`); PostgreSQL 5 of 5 ok (`ticket` alone, then `focus`, `app`, `api`, `httpapi`). **R90 triage:** the first SQLite run failed `TestTransitionPlaceRank` and `TestArcsParametersRefusedUntilBuilt`, both sending `place` on a task's move, which is now refused on `place`; both tests changed as above.

### The place's capacity, a paused arc's approval, and an agent's approval session

- **B1-G13's choices stand** (accepted by the coordinator): `place` on any other move is refused 400; `now:N` past the end goes last; the loose row keeps what was ahead of it; focus.change's warnings are dropped from ticket.transition's answer.
- **A paused arc's approval:** the arc leaves its pause for its place, and the pause's exceptions leave the focus with it, each recorded "`<arc>`: except #1 of `<paused arc>` to later". An exception is a smaller arc that runs while the arc around it is paused; once that arc is in Now its children run under it, and an exception cannot outlive its pause (`rebuild` refuses one whose arc is not paused). The coordinator may overrule this with B1-G13's other choices.
- **An agent's approval session** is recorded by core on every event: the actor's `session` and the row's `actor_session_id` (`core.ActorJSON`, `appendEvent`), which ticket.get's `changed.by.session` carries. See B1-G14.

| Test | Red run | Grade |
|---|---|---|
| `TestApprovePlaceOverCapacity` (new, `ticket`): capacity 1 with an arc in Now at least 1; an approval at `now:2` is 422 `focus_invalid` with `minimums_over_capacity now`, the arc and the focus as they were; `next` then takes it | Before the place hook (the `ov-place` overlay of `transition.go` and `create.go`): "500 … ticket.transition's place is declared, but not built yet" | Keep |
| `TestApprovePausedArc` (new, `ticket`): an arc paused with an arc inside it excepted, approved at `now:1`: Now holds it ahead of the arc there, no pause is left, and the changes read `paused #1 to now #1 (at least 1)`, `now #1 (at least 1) to now #2 (at least 1)` and `except #1 of … to later`; both versions replay to the stored body | The same overlay: "500 … not built yet" | Keep |
| `TestAgentApprovalRecordsSession` (new, `ticket`): an agent at edit and approve approves a plan, then accepts an outcome; each event's actor names it and its session, as do `actor_session_id` and ticket.get's `changed.by`; the lead sends the plan back and reopens the outcome | A mutant of `core.ActorJSON` without the session: "the plan's approval: actor map[… handle:coord-2 …]" and "ticket.get's changed.by {… Session: …}", both moves | Keep |

**Checks at 9ad3c86a.** `go vet ./internal/ticket`, `gofmt -l` (empty). At 29f838a8, `ticket` whole: ok on SQLite and on PostgreSQL. At 9ad3c86a, the three tests above on PostgreSQL, focused (`-run`): ok. Tests only: no other package is touched.

### The moves back

`TestArcMovesBackHumanOnly` takes the person-branch case from `TestAgentApprovesAtEditAndApprove`, which keeps dev-1's approval: dev-1, at edit and not an admin, now makes each move back here.

| Test | Red run | Grade |
|---|---|---|
| `TestArcMovesBackHumanOnly` (new, `ticket`; guard `requires_reason`): from Plan review to Shaping, Building to Shaping and Done to Building, an agent at edit and approve with a reason is 403 `human_only`, the lead with no reason 422 `required_fields_missing` on `reason`, the arc unchanged; dev-1 at edit then makes the move | Guard `requires_reason` off: "ticket.transition: 200 …, want a problem document" | Keep |
| `TestAgentApprovesAtEditAndApprove` (trimmed): dev-1's send-back moves to the test above | — | Keep |

**Checks.** `go vet ./internal/ticket`, `gofmt -l` (empty); `ticket` whole on SQLite: ok; on PostgreSQL, focused on `TestArcMovesBackHumanOnly`, `TestAgentApprovesAtEditAndApprove` and `TestAgentApprovalRecordsSession`: ok. Built ahead of `TestArcApprovalOwedByApprovers`, whose approval wait spans the wait, core, workflow, Needs me and digest packages and could not start and commit inside this lane's budget (its sites are listed in STATUS.md).

### The approval wait owed by the arcs approvers

**Premise, confirmed at 7586366c.** Every approval wait opened and closed on `awaits_human` alone: `wait.Moved` and `Remapped` (`internal/wait/add.go:341-427`), whose config for `edgeLabel` and `openApproval` is the workspace's (`loadConfig`, `:388`). Who owes one was read by its target state from the ticket workflow (`owingApproval`, `internal/wait/owing.go:241`), so an arc's state, unknown there or named as a ticket's is, read as any human or as that ticket state's approvers; the stored party `arcs_approvers` resolved to no one (`:135`), and `core.validAudience` refused it (`internal/core/events.go:278`). The I-check judged an arc's state by the ticket workflow (`internal/wait/check.go:102`), and `approval_no_exit` checked `awaits_human` alone (`internal/workflow/approval.go:62`), whose approving edges are human-only: Plan review's approving edge is not one, and its send-back is. `ticket.transition` already hands `Moved` the arc workflow's states (`withArc`, `internal/ticket/model.go:48`).

**Plan.** A state with `approvers` opens a wait stored `owed_by arcs_approvers` and addressed to them; who owes it is read from that party, per wait: admins and people at edit, and agents with a live connection to the workspace holding `arcs_approve`. Its approving edges are the moves out that are not human-only, into a state that is not closed, done included (Checking's Accept). A move along one satisfies the wait, whoever makes it (`arcMove` has let only an approver make it); a send-back or a drop cancels it, "left by <edge>". The wait, `edgeLabel` and the I-check read the arc's own workflow. `ArcsNotBuilt` is not lifted: see B1-G15.

**Built.** `workflow.State.OpensApproval`; `ApprovingEdges` and `approval_no_exit` (on `workflow.states[i].approvers`) for a state with `approvers`; `Evaluate`'s `no_open_waits` passes the wait the move out closes, and config.change's `approval_no_exit` refusal and the stored configs' list name such a state, as they do one that awaits a human. `core.validAudience` takes `arcs_approvers`. In `wait`: a member's arcs level and, for an agent, whether a live connection to the workspace holds `arcs_approve`; `owes` and `storedParty` read `arcs_approvers` from them; `resolve` reads an approval wait stored `owed_by arcs_approvers` from its row (guard `arc_approval_owed`), only a person while no agent approver can act. Needs me and the digest read `wait.Owed`, so both follow. `Moved` and `Remapped` read the ticket's own config (`configFor`), and the I-check each ticket's own workflow.

| Test | Red run | Grade |
|---|---|---|
| `TestArcApprovalOwedByApprovers` (new, `ticket`; guard `arc_approval_owed`): the lead submits a plan; one open wait owed by `arcs_approvers`; Needs me's approve count is 1 for the lead and for dev-1 at edit, 0 for ops-1 at propose; the digest lists the arc as owed to an agent at edit and approve and not to one at edit; a send-back cancels the wait, the next submission opens a new one, an agent's approval satisfies it, and Checking's Accept into Done satisfies its own | Before the change (overlay `ov-owed`, the eight files at 7586366c): "after the plan's submission: "", want one open wait". Guard off: "ops-1's Needs me: approve 1, want 0" and "the digest of an agent at edit and approve does not list PA-1" | Keep |
| `TestArcApproversNeedExit` (new, `workflow`; guard `approval_no_exit`): the seed's Plan review and Checking approve by Approve plan and Accept alone; without either, `approval_no_exit` on that state's `approvers`; a drop that is not only a person's, into a closed state, is not an approval | Before the change: "plan-review's approving edges [send back]", and no `approval_no_exit`. Guard off: no `approval_no_exit` | Keep |

**Checks.** `go build ./...`, `go vet` of `wait`, `workflow`, `core`, `workspace` and `ticket`, `gofmt -l` (empty). On SQLite: `wait`, `workflow`, `needs`, `digest`, `core`, `ticket`, `app`, `workspace` and `tools/namescan` ok. On PostgreSQL: the same packages, `ticket` alone: ok. No API type changed, so no regeneration.

### The ticket workflow's edits leave arcs; a dropped arc is closed; the arcs approvers' feed

**Premise, confirmed at 40843db4.** config.change's effects pick tickets by state name alone, so a ticket workflow state named as an arc state is (Done is in both seeds; Building or Checking once an admin adds one) reaches arcs: `wait.AwaitsHuman` turned on selects every ticket in the state (`internal/wait/add.go:529`), and turned off cancels every open approval wait whose target is the state (`:516`, `Cancel` with no ticket list), an arc's `arcs_approvers` wait in Checking included; `ticket.Remap` moves every ticket in the removed state (`internal/ticket/remap.go:67`) and counts the target column's WIP the same way (`:84`). The counts that gate them come from `workspace.ticketsByState` (`internal/workspace/config.go:294`), which feeds `state_in_use`, the state map's and the toggles' checks and `config.changed`'s `remapped`, so an arc alone in a state the ticket workflow drops demands a state map. `ticket.ReadRef` judges the category from the ticket workflow (`internal/ticket/entries.go:61`), so a dropped arc (Dropped is the arc workflow's alone) reads no category and `wait.add` is not refused as closed. `feed.audience` (`internal/feed/filter.go:125`) never yields `arcs_approvers`, so `addressed_to=me` misses an arc approval wait's events. `api.OwedBy.Party`'s doc (`internal/api/wait.go:62`) omits `arcs_approvers`.

**Plan (the coordinator's rulings, B1-G15 kept).** Every by-name selection of config.change's effects keeps arcs out (`t.type <> arc type`, as `InStates` splits them, `internal/ticket/model.go:66`), so the ticket workflow's changes touch only the tickets that read it: `AwaitsHuman` both ways, `Remap` and its WIP count, and `ticketsByState`, which the rulings do not name, since it gates the other two. `ReadRef` reads the ticket's type and judges its state through `ForType`. `audience` adds `arcs_approvers` for a member who is not a viewer and is an admin or a person at edit, or an agent whose connection holds `arcs_approve`, as `arcMove` judges the caller. Each gets a guard and a test red before the change.

**Built.** As planned. `AwaitsHuman` turned off cancels the approval waits of the non-arc tickets in the state only (`Cancel` with their list). `api.OwedBy.Party`'s doc names `arcs_approvers` (gen-api; check-api-drift clean).

| Test | Red run | Grade |
|---|---|---|
| `TestTicketWorkflowEditsLeaveArcs` (new, `ticket`; guards `awaits_human_leaves_arcs`, `remap_leaves_arcs`, `occupied_leaves_arcs`): the ticket workflow gains Building and Checking; turning `awaits_human` on adds waits to its two tickets and none to an arc in Building; off cancels the ticket's in Checking and keeps the arc's `arcs_approvers` wait there; removing Building with a map moves the ticket and leaves the arc; removing Checking, where only an arc is, needs no map | Before the change (overlay `ov-c12-names`, the four files at 6bd1c9c4): "on: the arc in Building has approval waits "building open", want none" and "off: the arc in Checking's approval waits "checking cancelled arcs_approvers"". Guard off, each: the first; "the arc in Building is backlog, last event ticket.state_remapped"; 422 `state_in_use` on `checking` | Keep |
| `TestWaitOnDroppedArcClosed` (new, `ticket`; guard `ref_reads_own_workflow`): `wait.add` on a dropped arc is 422 `ticket_closed` | Before the change and guard off: "wait.add: 201" | Keep |
| `TestArcApprovalAddressedToApprovers` (new, `ticket`; guard `audience_arcs_approvers`): after a plan's submission, `addressed_to=me` reads the approval wait's `wait.added` for a person at edit and an agent at edit and approve, and not for a person at propose or an agent at edit | Before the change and guard off: "dev-1's addressed_to=me reads the arc's approval wait: false, want true", and the same for coord-2 | Keep |

**Checks.** `go build ./...`, `go vet` of `ticket`, `wait`, `feed`, `workspace` and `api`, `gofmt -l` (empty). On SQLite: `wait`, `feed`, `workspace`, `api`, `ticket`, `app` and `tools/namescan` ok. On PostgreSQL: `ticket` alone, 87 tests passed; then `wait`, `feed`, `workspace`, `api` and `app`, 120 tests passed; none failed or skipped.

### BAT-D14: an agent's idea is quiet

**Premise, confirmed at 92a1b436.** The plan's `ticket.create` row has anyone with `write` file an arc, an agent's idea quiet; the exploration's Idea row reads "Ideas an agent files never reach Needs me", and the demo's step 2 "the idea in no Needs me". `ticket.create` takes the arc type for any caller with `write` and starts it in the arc workflow's first state (`internal/ticket/create.go:259`, `:327`), with no arcs permission asked. Needs me's rows come from waits, entries, decisions, items, proposals and enrolment requests, and its Check and FYI rows from the events `fyiSources` and the sources name (`internal/needs/get.go:45`), none of them `ticket.created`, whose audience is the assignees alone (`internal/ticket/create.go:179`). The quiet list and the 30-day fold are the Arcs page's, which splits ideas by `created_by.kind` (`internal/api/ticket.go:102`).

**Built.** No server change: a test pins it.

| Test | Red run | Grade |
|---|---|---|
| `TestAgentIdeaQuiet` (new, `ticket`; BAT-D14): an agent with `read` and `write` alone files an arc, in Idea, filed by an agent; neither the lead's nor a person at edit's `needs.get` and `owed.list` (`dir=by`) name it, where both name an arc in Plan review | None: no change. The arc in Plan review is the probe's positive control | Keep |

**Checks.** `go vet` of `ticket`, `gofmt -l` (empty); the test on SQLite and PostgreSQL: ok.

### R224: the arcs read names each arc's filer

**Premise, confirmed at 0edb994e.** The Arcs page reads its arcs from `ticket.list` with `type=arc`: `focus.get`'s rows carry only the arc's key, and the ideas no focus lists come from the list alone. `TicketRow` had no `created_by` (`internal/api/ticket.go:157`); only `ticket.get`'s view had it, read from the ticket's `ticket.created` event (`internal/ticket/read.go:83`), since the ticket's own `created_by` column is an actor id.

**Built.** An arc's list row carries `created_by`, its handle and kind, read in one query per page from the arcs' `ticket.created` events (the `event_object` index), as `ticket.get` reads it. A row of another type carries none, so no other list row grows. The row's cut takes the handle as it takes a card's actor names. gen-api; drift clean.

| Test | Red run | Grade |
|---|---|---|
| `TestArcRowsNameFiler` (new, `ticket`): `ticket.list` lists an agent's arc with `impl-1/agent`, a person's with `<lead>/human`, and a task with none | Red with `read.go` from 0edb994e by overlay: `PA-1 (arc) lists created_by ""; want "impl-1/agent"` | Keep |

**Checks.** `go build ./...`, `go vet` of `ticket` and `api`, `gofmt -l` (empty). On SQLite: `ticket`, `api`, `app` and `tools/namescan` ok. On PostgreSQL: `ticket` and `app` ok.

### Part 3a: claim's arc refusals

**Premise, confirmed at 48467e9f.** `focus.ClaimCheck` refused every call (`internal/focus/focus.go:103`), and app wired it (`internal/app/app.go:87`), but nothing in `claim` called `ArcLimits()`; `checkWIP` ran at `internal/claim/take.go:176` and both takeover paths (`internal/claim/end.go:354`, `:415`).

**Built.** `checkArcs` runs after `checkWIP` at all three, for an agent's claim only, and refuses with no check registered. `focus.ClaimCheck` (`internal/focus/claimcheck.go`) reads the focus, the config and the agents' live claims once, then refuses `wip_limit_reached` with `scope: arc`, the arc, `reason`, `who_can` (people at edit) and a `fix_call`, in this order: `paused`; `sent_back`, when the ticket's nearest arc is at or before the arc workflow's first approval state; `not_in_now`, under an arc in Next or one the focus does not list; `full`, past the arc's at most; `reserved`, when Capacity less the agents' claims would not cover every other arc in Now with ready work and fewer agents than its at least, naming the first by rank. Planner work, a claim on an arc itself, is refused only `paused` or `reserved`. With no focus set nothing is refused. The `fix_call` is `claim.take` on the first of the agent's ready tickets, among its first 20, that the check would let it take, else its ready list.

| Test (`ticket`, both engines) | Red run | Grade |
|---|---|---|
| `TestClaimUnderPausedArc`: an agent's claim under a paused arc is refused `paused`; a person's is taken | `take.go` from 48467e9f by overlay: all five fail (`200 ... want a problem document`); guard `arc_paused_refuses` off: fails | Keep |
| `TestSendBackToShapingHolds` (its claim part): an arc in Now set back to Shaping refuses `sent_back`; back in Building, taken | Overlay as above; guard `sent_back_holds` off: fails | Keep; parts 3b and 4 extend it |
| `TestClaimOutsideNow`: under an arc in Next or unlisted, `not_in_now`; a planner's claim on the arc in Next is taken | Overlay; guard `ready_only_now` off: fails | Keep |
| `TestAtMostFull`: at most 1, the second agent is refused `full` | Overlay; guard `arc_full` off: fails | Keep |
| `TestAtLeastReserves` (section 7's fact): Capacity 3, the third claim under the first arc is refused `reserved` naming the second, whose ready ticket it then takes | Overlay; guard `arc_minimum` off: fails | Keep |
| `TestFocusGetCounts` (changed, `focus`): its claims are taken before the pause, since a paused arc now refuses them | Was red with the check: `wip_limit_reached ... paused` | Keep |

**Checks.** `go build ./...`, `go vet` of `focus`, `claim` and `ticket`, `gofmt -l` (empty). On SQLite: `ticket`, `claim`, `focus`, `app`, `httpapi`, `lint`, `tools/checknames` and `tools/namescan` ok; `redact` fails only `TestRedactionCoverage`'s `claim.idle_stop` (slice 3's, R218). On PostgreSQL: `ticket` alone ok; then `claim`, `focus`, `app` and `httpapi` ok.

### R227: claim's arc refusals, its two changes

**Premise, confirmed at 436984c6.** `refusal` returned `sent_back` for any nearest arc `planHeld` holds (`internal/focus/claimcheck.go:162-170`), so an arc never approved and one sent back read alike; `getOut` set `places_free` from every live claim (`internal/focus/handlers.go:328`), where `reserved` counts agents' only; `claimCheck` read the counts after the refused claim was written and `nextReady` judged each candidate as one more (`refusal(key, false)`), so the refused claim counted twice; no test reached `checkArcs` on `claim.takeover` (`internal/claim/end.go:357`, `:421`).

**Built.** Work under a held arc is refused `not_approved` ("its plan is not approved yet") unless the arc ever moved into a state past its plan's approval and not closed, read from its `ticket.transitioned` events; then `sent_back`, which keeps its own wording. Guard `sent_back_holds` covers both. `held.taken()` is the places agents' claims take; `reserved` and `places_free` both read it, and `places_free`'s doc says a person's claim is shown, not counted. Before the `fix_call`'s search, the refused claim leaves the arc `claims` counted it under (`listedArc`, not the arc the refusal names).

| Test (`ticket`, both engines) | Red run | Grade |
|---|---|---|
| `TestNeverApprovedHolds`: under an arc in Shaping and one in Plan review, never approved, `not_approved` naming each | `claimcheck.go` and `handlers.go` from 436984c6 by overlay: `reason "sent_back"`; guard `sent_back_holds` off: `200 ... want a problem document` | Keep |
| `TestSendBackToShapingHolds` (changed): the plan is approved and sent back to shaping by their moves, then `sent_back` | Mutant `approvedOnce` always false: `reason "not_approved"` | Keep |
| `TestFixCallWithoutRefusedClaim`: Capacity 3, three arcs at least 1; the second claim under the first is refused `reserved`, and its `fix_call` claims the ready ticket under the second or third, then taken | Overlay as above: `the fix_call is .../tickets?ready_for=me` | Keep |
| `TestPlacesFreeAgreesWithClaimCheck`: Capacity 4, a person's claim and an agent's under PA-10, PA-20 at least 2 with ready work: `places_free` 3, a second agent's claim taken, then 2 and a third's refused `reserved` | Overlay as above: `places_free 2 ... want 3`, then 1 for 2 | Keep |
| `TestTakeoverUnderPausedArc`: an agent's forced takeover under an arc paused since is refused `paused`, and the holder's claim stays active | `end.go`'s live-path `checkArcs` cut by overlay: `200 ... want a problem document`; guard `arc_paused_refuses` off: the same | Keep |

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); gen-api, drift none. SQLite (`go test -json`): `ticket`, `claim`, `focus`, `app`, `httpapi` 357 passed; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace`, `proposal`, `notice` 570 passed; 0 failed. PostgreSQL: `ticket` 300 passed; `claim`, `focus`, `app`, `httpapi` 220; `identity`, `digest`, `needs`, `feed` 571; `wait`, `workspace`, `proposal`, `notice` 299; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### Part 3d: the focus's warnings

**Premise, confirmed at 697db6b3.** `check` (`internal/focus/handlers.go:354`) added only `capacity_below_held`, from every live claim, though `FocusChangeOut.warnings`' doc and the plan (section 2: "an arc in Now with no ready work, Capacity below the agents holding claims now") name both. `check` walked the body's focus at version 0, which `Where` reads as no focus, so its `held` put every agent's claim under loose work: `holders_told` and `minimums_waiting` in `focus.validate`'s and `focus.change`'s effects read 0 claims under any arc.

**Built.** `arc_no_ready_work` on `now[i].arc` for an arc in Now, not closed, with no ticket under it that `arcState.readyArcs` finds (ready or active, of no arc type, unheld, no open wait; an arc's own shaping is not ready work, as for `reserved`), only when the focus has no problems. `capacity_below_held` counts `held.taken()`, agents' claims only (R227; the plan's wording). `check` walks the body's focus at the next version.

| Test (`ticket`, both engines) | Red run | Grade |
|---|---|---|
| `TestNoReadyWorkWarns`: two arcs in Now, one with a ready ticket two levels down; the other warned on `now[1].arc` alone, then nothing once its ticket is ready | Mutant, the warning skipped: `warnings []`; mutant, version 0 walk: both arcs warned | Keep |
| `TestCapacityWarningCountsAgents`: a person's claim and two agents'; Capacity 2 warns nothing, Capacity 1 warns `capacity_below_held`; pausing the arc tells 2 holders | `handlers.go` from 697db6b3 (plus the new constant) by overlay: `[capacity_below_held capacity]` at Capacity 2, `tells 0 holders` | Keep |

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); gen-api, drift none. SQLite (`-json`): the five 361 passed, the eight 570; PostgreSQL: `ticket` 306, `claim`, `focus`, `app`, `httpapi` 220, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### R229: a planner's claim counts under its arc

**Premise, confirmed at 5fc91469.** `claims` (`internal/focus/handlers.go:237`) counted every agent's claim under `listedArc`, which walks from the ticket's nearest arc, so a claim on an arc in Now counted under the arc above it or as loose work; `refusal` (`internal/focus/claimcheck.go:166`) judged the same claim with the arc itself, and the fix_call's decrement (`claimcheck.go:117`) took it from `listedArc`'s arc. `check`'s `arc_no_ready_work` looked at ready work alone.

**Built.** `claimedArc`: a claim on an arc the focus lists counts under that arc, any other under `listedArc`'s. `claims`, `refusal` and so `focus.get`, `focus.validate`'s and `focus.change`'s effects and warnings, and the claim check all count by it. `held` records the arc each claim counted under, and the refused claim is taken from that arc. `arc_no_ready_work` is not given for an arc a planner's claim counts under. Slice 3's `checkWIP` is unchanged (B1-G19 is slice 3's).

| Test (`ticket`, both engines) | Red run | Grade |
|---|---|---|
| `TestPlannerCountsUnderArc`: an arc in Now being shaped, its child in backlog; before the planner's claim, 0 agents, `minimums_waiting` 1 and `arc_no_ready_work`; after, 1 agent, 0 waiting, no warning | `handlers.go` and `claimcheck.go` from 5fc91469 by overlay: `0 agents, minimums_waiting 1`, `warnings [arc_no_ready_work now[0].arc]`; mutant, the warning not skipped: the warning alone | Keep |
| `TestPlannerFixCallWithoutRefusedClaim` (guard `arc_minimum`): Capacity 3, the shaped arc at least 0, Search at least 1, Refunds at least 2; the planner's claim is refused `reserved` for Search, and its fix_call claims Search's ready ticket | Mutant, the refused claim taken from `listedArc`'s arc: the fix_call claims a Refunds ticket (the planner's claim counted twice); guard off, SQLite and PostgreSQL: the claim taken | Keep |

The PostgreSQL guard-off lines added for R227 fail as they should: `sent_back_holds` `TestNeverApprovedHolds` and `arc_paused_refuses` `TestTakeoverUnderPausedArc`, the claim taken on both engines.

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the five 365 passed, the eight 570; PostgreSQL: `ticket` 312, `claim`, `focus`, `app`, `httpapi` 220, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

A planner's claim on a smaller arc the focus does not list counts under the listed arc above it, as any claim there does, and so also keeps that arc from `arc_no_ready_work`: shaping a smaller arc is work under it. This is a choice; the ruling names the arc claimed itself.

### Part 3b, first half: the ready list's arc rule

**Premise, confirmed at 6d3cf563.** `ReadyMine` (`internal/ticket/ready.go:52`) listed every ready and active ticket for an actor whatever the focus; `ticket.list` `ready_for=me`, the digest's ready part and the claim check's fix_call (`internal/focus/claimcheck.go:333`) read it. `ticket` cannot import `focus`, so the rule comes through a hook app wires (R227's B1-G18), as `UsePlacer` does (`internal/ticket/place.go:30`).

**Built.** `ticket.UseReadyFilter` and `ArcReadyFilter`; `ReadyMine` applies the filter last and, with none registered, is refused (`errNoReadyFilter`, 500). `app` wires `focus.ReadyFilter` in `arcHooks` and will not start without it (guard `arc_hook`). `Ready.Held` marks the caller's session's own tickets. `focus.ReadyFilter`, for an agent:
- keeps the tickets its session holds, its work in hand, wherever they sit;
- leaves out an arc in To shape (a ready state at or before its plan's approval) unless the agent's connection holds `arcs_propose`, `arcs` or `arcs_approve` (R222), at any focus version;
- once a focus is set, leaves out what `standing` holds from every agent, the first half of the claim check's `refusal` split out: `paused`, `not_approved`, `sent_back` and `not_in_now`, planner work excepted as for the claim.

Choices, not settled by the plan: a person's ready list is unfiltered, since a person's claim is never refused (slice 3's ruling 3); work under a full or reserved arc stays listed, since those turn on counts and the claim's refusal names the next ready ticket; the filter counts no claims, so the fix_call's search through `ReadyMine` keeps R227's count without the refused claim.

| Test | Red run | Grade |
|---|---|---|
| `TestReadyOnlyNow` (`ticket`, both engines; guards `ready_only_now`, `arc_paused_refuses`): an agent's list holds Now's work and loose work, not Next's, a paused arc's or an unlisted arc's; a person's holds all five; a ticket the agent holds under Next stays; with no filter, 500 | Mutant, no filter: all five listed; mutant, held judged too: the held ticket dropped; mutant, no fail-closed: 200; guards off, both engines: Next's and Later's, or the paused arc's, listed | Keep |
| `TestSendBackToShapingHolds`, extended (guard `sent_back_holds`): the task listed under the approved plan, gone once the plan is sent back | Mutant, no filter: listed after the send-back; guard off, both engines: listed | Keep |
| `TestArcWorkflowOnEveryRead`, extended (R222): an agent at read and write is not offered the arc in To shape; one at `arcs_propose` is | Mutant, the level rule skipped: the arc listed for the agent below propose | Keep |
| `TestArcHookRequired`, extended (`app`; guard `arc_hook`): no start without the ready filter | Mutant, the start check removed: `app.New started` | Keep |

**Checks.** `go build ./...`, `go vet` of `focus`, `ticket` and `app`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the five 367 passed, the eight 570; PostgreSQL: `ticket` 315, `claim`, `focus`, `app`, `httpapi` 220, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok. Not measured: `ready_for=me` at 2,000 tickets with the filter's walk per ticket (ruling 8).

**Left for the second half:** `ready_for=me` in focus order inside ruling 20's groups, `why` naming the place ("; Now #1, PA-20", CMA-G4: `WhyBytes` up by 41 bytes), and `ticket.list`'s cursor over that order.

### R231: the shaping check reads the session; `ready_for=me` at 2,000 tickets

**Premise, confirmed at 6754e484.** `mayShape` (`internal/focus/ready.go:134`) read `scopes` from the agent's `connection` row. Stage 2a judges the token's scopes, `core.Actor.Scopes` (`internal/core/stages.go:620`), which a session copies from its connection token when it starts (`internal/identity/session.go:303`). `connection.update` rewrites the connection row and its token, ends the live sessions when it removes a scope, and leaves them when it adds one (`internal/identity/connection.go:622`). `standing` (`internal/focus/claimcheck.go:187`) walked every ticket's arcs on its own, and `NearestArc` reads and decodes the workspace's config on each call (`internal/ticket/arcs.go:158`).

**Built.** `mayShape` reads `a.Scopes`, the session's: `arcs_propose`, `arcs` or `arcs_approve` there offers an arc in To shape, and a level added on the connection reaches the agent's next session. A token with no scope list carries no limit, as stage 2a reads it; an agent's token always has one. `standing` judges work that is not an arc by its nearest arc alone (`under`), and `arcState` keeps that answer by nearest arc for the read or the command, so a ready list judges each nearest arc once. An arc's own standing is not kept.

**Measured** (`TestReadyAtScale`, `BATON_MEASURE=1 go test -count=1 -v -run '^TestReadyAtScale$' ./internal/ticket`, and the same inside `scripts/with-postgres.sh`): 2,000 tickets in PA, 70 arcs nested three deep (10, each with 2, each with 2), 1,930 ready tickets under the 40 deepest; the focus lists the 10 top arcs, 3 in Now and 7 in Next; five warm reads after one, median.

| `ticket.list ready_for=me` | SQLite | PostgreSQL |
|---|---|---|
| A person, unfiltered | 6.9 ms | 7.6 ms |
| An agent, before (6754e484) | 367.8 ms | 785.9 ms |
| An agent, with `standing` kept by nearest arc (5e714664) | 84.5 ms | 178.7 ms |

The budget is slice 3's read budget, p99 at most 200 ms (`docs/phase-2/slice-3-plan.md:184`): ruling 8 names "its budget" with no figure, so this is INFERRED. These are single reads on an idle machine, not a p99 under load. PostgreSQL's 179 ms leaves 21 ms. What remains is `NearestArc` per ticket, three queries and a decode of the config; reading the workspace's parent links once and walking them in memory would take most of it, and is not built (R231 names the cache alone).

| Test | Red run | Grade |
|---|---|---|
| `TestShapingReadsSession` (`ticket`, both engines): an agent at read and write is not offered the arc in To shape; `arcs_propose` added on its connection, the same session still is not; its next session is | `ready.go` from 6754e484 by overlay: `the session started before arcs_propose was added lists PA-1` | Keep |
| `TestReadyAtScale` (`ticket`, `BATON_MEASURE=1` only): the measurement above; asserts no time | Not a behavioural test | Keep |
| `TestReadyOnlyNow`, as built: one agent's list over Now, Next, a paused arc, an unlisted arc and loose work, each a different nearest arc | Mutant, `under`'s answers kept under one key: `[PA-5 PA-6 PA-7 PA-8 PA-9]; want [PA-5 PA-9]` | Keep |

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the five 369 passed, the eight 570; PostgreSQL: `ticket` 318, `claim`, `focus`, `app`, `httpapi` 220, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### R232: the walk in memory; an agent with no scope list may not shape

**Premise, confirmed at 34634a9a.** `standing` (`internal/focus/claimcheck.go:188`) called `ticket.NearestArc` for each ticket, which reads the workspace row, decodes its config and walks the parent links one query a step (`internal/ticket/arcs.go:156`); `judge` walked `listedArc` and read each nearest arc's `Ref` the same way. `mayShape` (`internal/focus/ready.go:127`) let an agent with no scope list shape.

**Built.**
- `ticket.ArcTree`, read once by `ReadArcTree`: every arc and every ticket with children (id, number, type, state, parent), one query, with the arc type passed in, so the config is not decoded again. `Above(parent)` is `NearestArc` of a ticket with that parent; `Nearest(key)` that of a ticket in the tree; `Arc(key)` an arc's id and state.
- `arcState` reads the tree on first use, for the ready list and for the claim check alike. `standing` takes the ticket's parent id (`readyRows` and `refusal` read `parent_id` with the type), and `judge`'s walk to a listed arc and its read of the nearest arc's state run in the tree. `claims` (focus.get and the counts) keeps `NearestArc`: it walks the agents' live claims, at most the workspace's capacity. `readyArcs` (the reserved check) walks the tree too, by R234 (below).
- Deviation from the ruling's words: R232 names the workspace's arcs; the tree also holds every ticket with children, since a link up may pass through a parent that is no arc (`TestNearestArc`'s "two up"), and a read of the arcs alone answers "" there.
- `mayShape` fails closed: only `arcs_propose`, `arcs` or `arcs_approve` in the session's scopes offers an arc in To shape. A person's list is not filtered, so this never touches a person.

**Measured** (`TestReadyAtScale`, `BATON_MEASURE=1 go test -count=1 -v -run '^TestReadyAtScale$' ./internal/ticket` inside `scripts/with-postgres.sh`, which runs both engines; the fixture as in R231; five warm reads after one, median; single reads on an idle machine, not a p99 under load):

| `ticket.list ready_for=me` | SQLite | PostgreSQL |
|---|---|---|
| A person, unfiltered | 6.8 ms | 7.1 ms |
| An agent, before (34634a9a) | 85.4 ms | 168.7 ms |
| An agent, the walk in memory (1c350432) | 9.1 ms | 9.2 ms |

| Test | Red run | Grade |
|---|---|---|
| `TestNearestArc`, extended (`ticket`, both engines): at each step `ArcTree.Above` of the ticket's parent and `Nearest` of a ticket with children agree with `NearestArc`, through a parent that is no arc | Mutant, the tree read of the arcs alone (overlay): `two up: the tree's Above(PA-3's parent) = ""; want "PA-1"` | Keep |
| `TestMayShapeFailsClosed` (`focus`, unit): no scope list, an empty one, and read and write do not shape; `arcs_propose`, `arcs`, `arcs_approve` do | `ready.go` from 1c350432 by overlay: `mayShape with scopes [] = true; want false` | Keep |
| `TestReadyOnlyNow`, `TestShapingReadsSession`, the claim refusal tests, as built: the filter and the claim check through the tree | Not new; green on both engines | Keep |

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the thirteen 940 passed; PostgreSQL: `ticket` 318, `claim`, `focus`, `app`, `httpapi` 221, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### R234: the digest's actor carries its session's scopes; the reserved check walks the tree

**Premise, confirmed at e5a32b0a.** `identity.SessionActor` (`internal/identity/digest.go:59`) filled no `Scopes`, so `digest.Read` judged every agent with none, and `mayShape` (`internal/focus/ready.go:130`) failed closed; the identifier fills a request's `Scopes` from its credential row, none for a web session (`internal/auth/identify.go:456`). `readyArcs` (`internal/focus/claimcheck.go:354`) walked each unheld ready ticket through `listedArc`, the database one query a step.

**Built.**
- `SessionActor` reads the session's credential (`session.credential_id`) and takes its scopes as the identifier does: a session token's list, an empty column an empty list, and none for a web session. The digest's ready part and `ticket.list` `ready_for=me` now judge an agent alike: an agent at `arcs_propose` or higher is offered the arcs in To shape in both, an agent below it in neither.
- `readyArcs` reads the workspace's `ArcTree` first, then each unheld ready or active ticket's parent (loose work, with no parent, left out by the query), and walks `Above(parent)` and `listed` in memory, stopping once each wanted arc has ready work.

**Measured** (`TestReadyAtScale`, `BATON_MEASURE=1`, both engines in one run inside `scripts/with-postgres.sh`; the fixture as in R231, then Capacity 1 and Now holding the first arc at least 0 beside an arc at least 1 with no work, so each claim's reserved check looks through all of the ready tickets and finds none; five warm `claim.take` calls after one, each released before the next; median, max; single calls on an idle machine, not a p99 under load; slice 3's write budget is p99 at most 250 ms):

| `claim.take`, an agent, the reserved check through every ready ticket | SQLite | PostgreSQL |
|---|---|---|
| Before, each ticket walked through the database (a4054637) | 222.3 ms, max 224.5 | 577.5 ms, max 4,199 |
| The walk in the tree (835eed49) | 4.2 ms, max 4.3 | 10.6 ms, max 13.3 |

`ready_for=me` in the same runs: an agent 9.2 / 8.8 ms, a person 7.1 / 6.9 ms (SQLite / PostgreSQL), as under R232.

| Test | Red run | Grade |
|---|---|---|
| `TestDigestShapingAgrees` (`ticket`, both engines): an agent at read and write, and one at `arcs_propose`, each with an arc in To shape and a loose ready ticket; the digest's ready part and `ready_for=me` list the same tickets, the arc for the second alone | At a4054637's parent, SQLite: `coord-1 at [read write arcs_propose]: the digest's ready part [PA-2], ready_for=me [PA-1 PA-2]` | Keep |
| `TestAtLeastReservesUnderSmallerArc` (`ticket`, both engines): ready work under a smaller arc the focus does not list counts for the arc in Now above it, so the second claim under the first arc is refused `reserved`, naming the second | Mutant, `readyArcs` taking `Above(parent)` without `listed` (overlay): `claim.take: 200 ... want a problem document` | Keep |
| `TestReadyAtScale`, extended: `claim.take` through the reserved check at 2,000 tickets | Measurement only (asserts no time) | Keep |

**Checks.** `go build ./...`, `go vet` of `identity`, `digest`, `focus` and `ticket`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the thirteen 944 passed; PostgreSQL: `ticket` 324, `claim`, `focus`, `app`, `httpapi` 221, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### Part 3b, second half: focus order, and the place in `why`

**Premise, confirmed at 43a927b0.** `focus.ReadyFilter` (`internal/focus/ready.go:31`) returned a person's list as read and an agent's in `readyAll`'s order, each group by key, read no row of a held ticket, and left `why` as `readyAll` wrote it. `ticket.list` (`internal/ticket/read.go:362`) ranked `ready_for=me` by a 0/1 `CASE` (in hand, new), then by key, with the cursor's `Rank` 0 or 1 (`read.go:503`). `WhyBytes` was 83 (`internal/ticket/ready.go`), `ReadyRowBudget` derived from it, 457 (`internal/ticket/fit.go:27`). `standing`'s planner branch takes `Where(f, "")` for an arc no listed arc is above, which is loose work in Now (`internal/focus/claimcheck.go:224`), where `judge` puts work under such an arc in Later.

**Built.**
- Once a focus is set, the filter gives each ticket, held ones included, its place: the section and arc `standing` judges, the rank `Where` gives. `Ready.Order` (`placeOrder`) orders Now's rows by rank, loose work before the arc at its rank, then Next's, the paused, then Later; the filter sorts stably inside each of `ReadyMine`'s three groups (held, active, ready), so key order breaks ties. Each `why` ends with its place: "; Now #1, PA-20", "; Now #2, loose work", "; Next #1, PA-30", "; Paused, PA-5" or "; Later, PA-40". An arc no listed arc is above is Later, for the order and the words, as `judge` places work under one; the claim check is unchanged.
- A person's list is in focus order with its places too; only an agent's is filtered (R231). The plan's `ticket.list` row names focus order and each row's place for every caller. Before a focus is set every list is as it was: key order, no place.
- `ticket.list` ranks each row by one number, `readyRank`: the group (in hand 0, new 1) times `ReadyOrders` plus `Order`. The rank is a column of a subquery over `ticket`, a `CASE` naming each rank's ids but the highest's (its `ELSE`), so each id is bound once; with one rank, the number alone. The cursor carries `Rank` (the group, as before) and a new `Order` (`"o"`), so a cursor from the old form reads the same. The branch for "a cursor in hand with no work in hand left" goes: the rank compares whole.
- `WhyBytes` gains `WhyPlaceBytes`, 41: "; Next #50, " and a 29-character key (CMA-G4); 124 in all. A role in a `why` is cut to `NameBytes` where `readyAll` writes it (`whyRole`), so the row's cut of `why` from its end never drops the place. Roles are Latin and at most 40 characters by the config's pattern, so this cuts nothing today.
- Deviation from R206's number: `ReadyRowBudget` is derived, and is **498**, not 474. R206's 474 was the contract's 434 plus the place's 40 bytes; slice 3's lease member had raised the base to 457 before this part, and 457 plus 41 is 498. `TestReadyRowAtWriteLimits` measures 498 as the smallest budget that keeps a plain row's 68 title characters.
- The digest's ready part reads `ReadyMine`, so it takes the order and the places as they come. `ticket.list` merges held and active as "in hand", ordered by place and key, where `ReadyMine` (and so the digest) puts held before active; that difference is slice 3's and is left as it is.

**Measured** (`TestReadyAtScale`, `BATON_MEASURE=1`, both engines in one run, the fixture as in R231; median of five warm calls, single calls on an idle machine):

| At 2,000 tickets | SQLite | PostgreSQL |
|---|---|---|
| `ready_for=me`, an agent, before (835eed49) | 9.2 ms | 8.8 ms |
| `ready_for=me`, an agent, in focus order (afec193a) | 10.2 ms | 8.7 ms |
| `ready_for=me`, a person, before | 7.1 ms | 6.9 ms |
| `ready_for=me`, a person, in focus order | 17.1 ms | 9.8 ms |
| `claim.take`, an agent, through the reserved check | 3.8 ms | 11.7 ms |

A person's list is now judged once a focus is set (every ready ticket's place), which is the rise; it stays far inside the 200 ms read budget.

| Test | Red run | Grade |
|---|---|---|
| `TestReadyInFocusOrder` (`ticket`, both engines): work filed in key order against focus order reads in focus order with its places, in one page and in pages of one row, and in the digest's ready part; work in hand leads; a planner's arc in Next comes before an arc no focus lists, read "Later"; a person's list is in focus order with its places; before a focus, key order and no place | At 43a927b0's sources (overlay), SQLite: `ready_for=me in pages of 1: ["PA-3: ready, unassigned, role implementer" ...] want ["PA-5: ...; Now #1, PA-1" "PA-4: ...; Now #2, loose work" "PA-3: ...; Now #2, PA-2"]`, and the digest, the work in hand, the planner and the person likewise. Mutant, the Later rule removed: `["PA-7: ...; Now #2, loose work" "PA-8: ...; Next #1, PA-8"]` | Keep |
| `TestReadyRowAtWriteLimits`, extended: the longest why carries the longest place, `WhyPlaceBytes` is its length, the budget is the smallest that keeps the title, and a role in a three-byte script keeps the place | Mutant, `WhyBytes` without the place: `the smallest ... is 457` and the why cut to 83 bytes. Mutant, `whyRole` not cutting: the three-byte role's why ends `漢漢漢` with no place | Keep |

**Checks.** `go build ./...`, `go vet` of `focus` and `ticket`, `gofmt -l` (empty); no declaration changed, so no gen-api (the cursor is opaque). SQLite (`-json`): the thirteen 946 passed; PostgreSQL: `ticket` 327, `claim`, `focus`, `app`, `httpapi` 221, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### Part 3c: `focus.validate`'s ready lists' counts

**Premise, confirmed at d06d1251.** `api.FocusEffects` declares `leaving_ready` and `joining_ready` as `*int`, omitted while the server does not count them (R218; `internal/api/focus.go:134`). `effects` (`internal/focus/handlers.go:483`) filled neither, and `TestFocusChangeAndGet` asserted both omitted.

**Built.**
- `readyMoves` reads the work an agent's `ready_for=me` may list, each unheld ticket in a ready or active state with no open wait, once, and judges each by `standing` under the focus before and the body's focus after (an `arcState` each, sharing one `ArcTree`). A ticket offered before and held from every agent after is leaving; the reverse is joining. Before any focus is set nothing is held back, as `ReadyFilter` skips the focus then. A held ticket stays in its holder's list and is not counted. The To shape rule turns on an agent's scopes, not the focus, so it moves nothing here.
- A valid change gives both counts, 0 included; a change with problems omits them. The fields' docs say so (gen-api; `check-api-drift` clean; `web` typecheck passes).

| Test | Red run | Grade |
|---|---|---|
| `TestValidateReadyMoves` (`ticket`, both engines): before any focus, setting Now and Next leaves one ticket (Next's), joins none; swapping them moves one each way, the held ticket left out; a change with problems omits both | At d06d1251's `handlers.go` (overlay): `before any focus: leaving -1, joining -1`. Mutant, held tickets counted: `swapping Now and Next: leaving 2, joining 1`. Mutant, the focus before judged at version 0: `before any focus: leaving 0, joining 2` | Keep |
| `TestFocusChangeAndGet` (`focus`), flipped: a valid change's counts are given | At d06d1251's `handlers.go`: `focus.validate's effects: {...}` with neither count | Keep (an existing test) |

**Checks.** `go build ./...`, `go vet` of `focus`, `ticket` and `api`, `gofmt -l` (empty). SQLite (`-json`): the thirteen 948 passed, with `api` and `tools/openapi` 970; PostgreSQL: `ticket` 330, `claim`, `focus`, `app`, `httpapi` 221, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### R236: the rank's subquery names its workspace

**Premise, confirmed at a0ea13a0.** `ticket.list`'s ranked read computed `ready_rank` in `(SELECT t.*, <rank> AS ready_rank FROM ticket t) t`, with no workspace predicate inside (`internal/ticket/read.go:414`); the outer `WHERE` names the workspace. `FocusEffects`' two counts said "agents' ready lists" (`internal/api/focus.go:139`).

**Built.**
- The subquery reads `FROM ticket t WHERE t.workspace_id = ?`, its workspace bound after the rank's ids. The rows and their order are unchanged, so no test is red without it; `TestReadyAtScale` records the times.
- `leaving_ready` and `joining_ready`'s docs say "may list", each ticket counted once (gen-api; `check-api-drift` clean).

`TestReadyAtScale` (`BATON_MEASURE=1`, medians of five warm reads, ms; two runs before):

| Read | SQLite before | SQLite after | PostgreSQL before | PostgreSQL after |
|---|---|---|---|---|
| `ready_for=me`, agent | 10.8, 10.7 | 10.7 | 9.4, 9.7 | 9.7 |
| `ready_for=me`, person | 18.4, 18.2 | 18.1 | 11.0, 11.0 | 10.9 |
| `claim.take`, agent | 4.6, 4.5 | 4.5 | 18.8, 11.1 | 14.6 |

The predicate changes no time here: the fixture's 2,000 tickets are all in one workspace, so the CASE already ran over the same rows. It bounds the CASE on a server with many workspaces. A probe on SQLite (overlay, the rank a constant): the person's read is 13.5 ms without the CASE, the agent's 10.0, so the CASE costs about 4.6 ms of the person's 18. The rest of the rise from 7 ms is outside the SQL, in `ReadyMine` and the places the focus now gives a person's every row (part 3b's second half). `claim.take` on PostgreSQL varies run to run (11.1 to 18.8 on unchanged code).

**Checks.** `go build ./...`, `go vet` of `ticket` and `api`, `gofmt -l` (empty). SQLite (`-json`): `ticket`, `api`, `tools/openapi` 247 passed; PostgreSQL: `ticket` 330; 0 failed.

### Part 4a: the pause notice

**Premise, confirmed at cc733701.** A pause writes one event, `focus.changed`, whose payload (`focus.ChangedPayload`, `internal/focus/focus.go:66`; not among section 10's fixed interfaces) carries the change's lines or its whole body. `focus.validate`'s `holders_told` counts the agents' claims under each arc the change moves to Paused from elsewhere (`effects`, `internal/focus/handlers.go:486`), from `claims` walked against the focus after the change, where a pause's excepted smaller arc counts its own work. Slice 3's notices derive on read from a workspace's events after the session's `notice_seq` (`notice.For`, `internal/notice/notice.go:86`; R184's ruling 16), matching a session id in the payload as the claim events do.

**Built.**
- `focus.change` writes `told` on `focus.changed`: by each arc the change pauses, the sessions behind `holders_told`'s claims under it, each once (`holders_told` counted claims, so a session holding two tickets there counted 2 and was told once; R237 changes this, below). A place on a plan's approval or a reopen passes through the same function and pauses nothing. `told` is bounded by the agents' claims, so by Capacity, and sits beside the 2 KB change lines (B1-G4's budget is the lines' or the body's).
- `notice.For` reads `focus.changed` among its events and tells each listed session, once, "PA-30 paused: finish this step, then hand off." (the plan's words, ended with a period as slice 3's notices are). It sorts with the held-ticket notices, after the lost claims. Guard `pause_notice`.
- A holder under the excepted smaller arc, or under an arc still in Now, is not told; nor is anyone when a later change leaves the arc paused. A person's claim is shown, not counted (R227), so a person holding paused work was not told (R237 changes this, below).

| Test | Red run | Grade |
|---|---|---|
| `TestPauseNotifiesHolders` (`ticket`, both engines): three agents hold work under an arc, its excepted smaller arc and a second arc in Now; the pause tells the first once, the others nothing; a later change leaving the arc paused tells no one | Mutant, no holders told (overlay): `impl-1 after the pause: notices []; want ["PA-1 paused: …"]`. Mutant, an arc already paused told again: `impl-1 after a change that leaves its arc paused: notices ["PA-1 paused: …"]; want none`. Guard `pause_notice` off, SQLite and PostgreSQL: the first message | Keep |

**Checks.** `go build ./...`, `go vet` of `focus`, `notice`, `ticket`, `gofmt -l` (empty). SQLite (`-json`): the thirteen 950 passed; PostgreSQL: `ticket` 333, `claim`, `focus`, `app`, `httpapi` 221, the eight 870; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### R237: every holder is told, a person in the bell

**Premise, confirmed at b290e736.** `claims` skipped a person's claim before walking it (`internal/focus/handlers.go:297`), so `told` and `holders_told` saw agents only; `holders_told` summed `held.agents`, the agents' claims (`effects`, `handlers.go:516`). The bell is `notification.list` (`internal/needs/notify.go:76`), derived on read from four claim and decision events matched to the person's actor id; it read no `focus.changed`.

**Built.**
- `claims` keeps a person's live claims apart, unwalked, so the claim check costs no more; `check` walks them as an agent's would (`claimedArc`) into the persons under each arc. `focus.changed` carries `told_people` beside `told`: by each arc the change pauses, the persons (actor ids) holding claims under it, each once and sorted. It is bounded by the workspace's persons.
- `notification.list` reads `focus.changed` and gives a listed person one row, kind `arc_paused` (declared; gen-api, drift clean), its ticket the arc: "PA-30 paused: finish this step, then hand off." One change pausing two arcs the person holds work under gives one row naming both. A change the person made is not shown to them, as the bell's other rows are not. The row derives from the event, so a person who released the claim before reading still sees it, once; a later change leaving the arc paused adds none.
- `holders_told` counts what `told` and `told_people` list: one per agent's session or person under each arc paused, not one per claim. Its doc says so.
- Guard `pause_notice` moves from `notice.For` to `told`, where both channels start, and its meaning names both.

| Test | Red run | Grade |
|---|---|---|
| `TestPauseNotifiesHolders` (`ticket`, both engines), extended: impl-1 holds three tickets under the arc, dev-1 one there, dev-2 one under the excepted smaller arc; `holders_told` is 2; dev-1's bell has the one `arc_paused` row, before and after a later change leaving the arc paused; dev-2's has none | Overlay of b290e736's code: `holders_told 3; want 2`, `dev-1's bell after the pause: []`. Mutant, the bell ignoring `told_people`: `dev-1's bell after the pause: []`. Mutant, persons not walked: `holders_told 1; want 2` and the bell empty. Guard `pause_notice` off, SQLite and PostgreSQL: `holders_told 0`, impl-1's notice and dev-1's bell empty | Keep |
| `TestCapacityWarningCountsAgents` (`ticket`), its last check: pausing the arc tells two agents and the person, 3 | b290e736's code: `pausing PA-1 tells 2 holders; want 3`. Mutant, `holders_told` from claims: the same | Keep |

**Checks at d230e358.** `go build ./...`, `go vet` of `focus`, `notice`, `needs`, `api`, `ticket`, `gofmt -l` (empty). SQLite (`-json`): the thirteen 950 passed; PostgreSQL: `ticket` 333, the other twelve 1,091; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### Part 4b: an arc's no_gos, a child's from_item, and the rollup

**Premise, confirmed at 6e94b3cf.** `ArcRollup` and `SnapshotArc` were declared (`internal/api/focus.go:146-177`) and nothing set `TicketGetOut.Rollup` or `Snapshot.Rollup`/`Arc`. A ticket's fields are the config's alone: `checkFields` refused any other name 422 (`internal/ticket/fields.go:146`), and no field type is a list of lines. An item keeps its `done_when` (`08000_item.sql:21`). No column records an arc's approval; the arc's `ticket.transitioned` events do.

**Built.**
- `fields.no_gos` and `fields.from_item` are the server's own fields, checked before the config's whatever it defines under those names. `no_gos` is an arc's: at most 10 lines of at most 120 bytes, none blank or holding a line break, written at creation and changed by `ticket.update`; on another type it is 422 `invalid_reference`. `from_item` is set at creation only (400 `validation_failed` on an update or a move): an item's id whose ticket is the nearest arc above the new ticket, through its parent, else 422 `invalid_reference`. Both ride the ticket's fields, so `ticket.get` shows them and the field events record them; no migration. The body's `fields` docs name them (gen-api; drift clean).
- `ticket.get`, both views, and `snapshot.get` give an arc its `rollup`; a ticket of another type has none. Its children are its direct ones, as Checking's open children are. `states` counts them by state category in each child's own workflow. `blocked` lists the children with an open wait in key order, each with who owes its oldest open wait (an actor's handle, else the stored role or target) cut to 40 characters, five, then `blocked_count`. `made_before_approval` counts children created (their `ticket.created` seq) before the plan's first approval, the arc's first move out of a state the arcs approvers approve along an edge asking no reason; with no approval yet every child counts. `added_after_plan` counts those created after it that name no `from_item`. With a child open, `hill` is uphill while an open child waits on a person, or a child has an open question or a decision open or delegated about it; downhill otherwise. `quiet` is true when the newest of the arc's and its children's last changes (`updated_seq`'s event) is 24 hours old or more. Guard `child_before_plan` zeroes both flags.
- In the snapshot the arc parts are cut first, each whole, the arc block before the rollup, with no count under `omitted`, and `floorSize` leaves them out, so the floor is unchanged.
- The largest rollup, six categories at five digits, five blocked children with 29-character keys owed by 40 characters, and every count at five digits, is 684 bytes, within CMA-G2's 800.

| Test | Red run | Grade |
|---|---|---|
| `TestArcNoGosAndFromItem` (`ticket`, both engines): an arc created with two no-gos and edited to ten; eleven, and a 121-byte line of 61 characters, refused; `no_gos` on a task refused; a child and its own child made from the arc's item keep `from_item`; another arc's item, an item with no arc above, a non-id refused at creation; an update of `from_item` refused | 6e94b3cf's code: the arc's creation 422, the config defines no field `no_gos`. Mutants (overlay, `ov-c22-fields/`): another arc's item accepted, `201`; `from_item` accepted on an update, `200` | Keep |
| `TestChildBeforeApprovalFlagged` · `child_before_plan` (`ticket`, both engines): one child before the approval is made before it; after it, one child from the plan item counts in neither flag and one without counts as added after the plan; three children by category, downhill, none blocked; a wait owed by a person lists the child owed by `dev-1`, uphill; quiet a minute past 24 hours and not a minute before, through the snapshot's builder at a given time; ticket.get and snapshot.get agree | 6e94b3cf's code: no rollup. Mutants (`ov-c22-rollup/`): every child after the approval counted as added (`made_before_approval 0, added_after_plan 2`); `from_item` ignored (`1, 2`); a person's wait not uphill (`hill "downhill"`). Guard `child_before_plan` off, SQLite and PostgreSQL: `made_before_approval 0, added_after_plan 0` | Keep |
| `TestRollupBudget` (`ticket`): the largest rollup within 800 bytes, 684 | A measurement; red past 800 | Keep |

**Checks at b18ed82c.** `go build ./...`, `go vet` of `ticket`, `api`, `gofmt -l` (empty); gen-api, drift clean. SQLite (`-json`): the thirteen 955 passed; PostgreSQL: `ticket` 340, the other twelve 1,091; 0 failed. `lint`, `tools/checknames`, `tools/namescan`, `api`, `tools/openapi` ok.

### R239: the arc parts cut first and named, quiet's events, the config's names

**Premise, confirmed at 99c15fb7.** `fitView` (`internal/ticket/view.go:223-236`) measured the whole response, so an arc's rollup sat inside `ViewBudget` and pushed out 2a's rows, never cut itself; `snapshotAt` cut `s.Arc` then `s.Rollup` first with no count, and `flatten` reset the snapshot's `omitted` from the view's on every measure (`snapshot.go:413`). `TicketGetOut` had a `rollup` and no arc block, which section 2's `ticket.get` row names. A ticket's `updated_seq` is the latest event naming it in `ticket_ids` apart from a claim's events and `ticket.unblocked` (`check.go:199`, `lastNaming` at `:383`); a wait's and an entry's events raise it (`wait/add.go:312`, `entry/append.go:444`), so of the events R239 names only those two kinds left `quiet` unmoved. `workflow.Validate`'s field loop (`validate.go:194`) refused no name but the summary prefix.

**Built.**
- `ticket.get` gains `arc`, a child's arc block, beside `rollup` (gen-api; drift clean); the block is filled with part 4's arc block, next.
- `fitCurrent`, the one cut of the view and the snapshot, cuts the arc block, then the rollup, first, each whole, and counts each under `omitted` as `arc` and `rollup`, 1 each. `flatten` carries both into the snapshot, so its own cut is gone. `floorSize` counts both names at their largest while the parts are there. At the floor in the quote-heavy text the parts no cut reaches, with both names, are 14,335 bytes of 14,336.
- `quiet` reads the latest event on the arc or a direct child: the `updated_seq` event, the events of each claim on them (through `claim_ticket` and `event_object`), and `ticket.unblocked` on them. At 2,000 tickets, `ticket.get` of an arc with 48 children: SQLite median 12.9 ms after, 13.7 before; PostgreSQL 6.7 after, 7.2 before (`TestReadyAtScale`, `BATON_MEASURE=1`).
- `workflow.Validate` refuses a field named `no_gos` or `from_item` on `fields.<name>`: "\"no_gos\" is the server's own field; give the field another name". The names live in `workflow`; `ticket`'s constants are theirs. `workflow` is B3's package; the change is the ruling's.

| Test | Red run | Grade |
|---|---|---|
| `TestArcPartsCutFirst` (`ticket`, internal): at the write limits in 2d's four texts, the view and the snapshot at 16,384 and 14,336 bytes with the largest arc block and rollup equal byte for byte the same response with no arc parts and both names under `omitted`; with room both stay, uncounted; each snapshot within its budget | 99c15fb7's `view.go` (overlay, `ov-c23-cut/`): the view keeps both parts and cuts three more findings; the snapshot keeps both, unnamed. Mutant without the names: both cut, `omitted` lacks them | Keep |
| `TestArcQuietReadsEveryEvent` (`ticket`, both engines): quiet after 25 hours; an entry on the child ends it; 25 hours on, a claim taken on the child ends it | 4882a1eb's `rollup.go` (`ov-c23-quiet/`): the claim leaves the arc quiet; the entry passes on both, as `updated_seq` already follows it | Keep |
| `TestConfigRefusesServerFields` (`workflow`): both names refused on `fields.<name>`, a third field beside them not | 99c15fb7's `validate.go` (`ov-c23-cfg/`): 0 violations | Keep |
| `TestReadyAtScale` (`ticket`, `BATON_MEASURE=1`) logs the rollup's read | A measurement | Keep |

**Checks at 8f4bced8.** `go build ./...`, `go vet` of `ticket`, `workflow`, `api`, `gofmt -l` (empty); gen-api, drift clean. SQLite (`-json`): the thirteen and `workflow`, 1,038 passed; PostgreSQL: `ticket` and `workflow` 424, `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754, `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` 337; 0 failed. `lint`, `tools/checknames`, `tools/namescan`, `api`, `tools/openapi` ok.

### R240: one key for the arc parts, the refs kept before them, the floor's margin

**Premise, confirmed at 42d4e029.** `fitCurrent` counted the cut arc parts under two keys, `arc` and `rollup` (`internal/ticket/view.go:255-262`). `read.go:99-100` and `snapshot.go:189-190` run `fitCurrent`, then `fitRefs`, which lists the summary's refs and cuts them last first (`refs.go:148-165`): a view that fit without its refs kept its arc parts and cut its refs. `largestArcBlock`'s place was "Paused, <key>".

**Built.**
- `cutArcParts` (`view.go`) is the one cut of the arc parts: the arc block, then the rollup, each whole while over budget, both counted under `omitted`'s one key `arc`, the parts cut (1 or 2). `fitCurrent` runs it before C2's order, as before. `fitRefs` lists the refs and calls `cutRefs` (`refs.go`), which runs it again before cutting a ref, so a view, or a snapshot, whose refs push it over its budget loses its arc parts first. With `guard_view_fit` off it cuts nothing, as `fitCurrent` does.
- `largestArcBlock` puts the place at its widest, "Next #50, <key>"; the block is cut at the floor, so the floor is unchanged by it.

**The floor's margin, short of 64 bytes in two texts.** At `SnapshotMin` (14,336), with the one key, measured by `TestArcPartsCutFirst`'s log:

| Text | The answer at the write limits, cut | To spare | The parts no cut reaches with the claims' reserve | To spare |
|---|---|---|---|---|
| Latin | 14,276 | 60 | 14,305 | 31 |
| Three-byte | 14,246 | 90 | 14,272 | 64 |
| Quote-heavy | 14,324 | 12 | 14,321 | 15 |
| Six-byte | 14,263 | 73 | 14,275 | 61 |

The first column is what R239's record called the floor (14,335 there with two keys). The second is `floorSize` with `ClaimsReserve`, as `reserveClaims` judges the floor. Without any arc part the quote-heavy answer leaves 20 bytes and its floor 27, so no wording of the arc parts' key reaches 64 there. The test logs the margins and asserts the snapshot within its budget; it does not assert 64. The budget is unchanged.

| Test | Red run | Grade |
|---|---|---|
| `TestArcPartsCutFirst` (`ticket`, internal), extended: both parts cut counted as `arc` 2 and no `rollup`, the view and the snapshot equal byte for byte the same response with `arc` 2 and no arc parts; two refs at a view filled with its arc parts cut the arc block and keep the rollup and both refs; logs each text's margin | Mutants (overlay, `ov-c24-r240/`): the rollup counted under its own key, red in all four texts (the Latin view 16,166 bytes for 16,155, each snapshot with `rollup` 1); `cutRefs` without the arc cut, red in all four, both refs cut, `refs` 2, the arc parts kept | Keep |

### Part 4c: a child's arc block

**Premise, confirmed at 21ad7dc1.** `TicketGetOut.Arc` and `Snapshot.Arc` were declared and unfilled: `read.go:88` and `buildCurrent` (`snapshot.go:131`) set the rollup alone. `ticket` reaches the focus only through hooks `app`'s arc-hooks module wires (`app.go:84-90`), fail closed at start (`app.go:274`). The focus words a ready row's place in `placeText` (`focus/ready.go:131`), from `Where`, which places a pause's exceptions in Now. `cutArcParts` (R240) already cuts the block whole and names it under `arc`.

**Built.**
- `arcBlock` (`internal/ticket/arcblock.go`) walks up a ticket's parents to the arcs above it, nearest first. With none, there is no block: a loose ticket, or an arc with no arc above; an arc's own block is the one of the arc it sits in. The block is the nearest arc's key; its goal's first line; its `no_gos`, one to a line; the done-when of the plan item the ticket was made from (`fields.from_item`), left out when it was made from none; and the place of the work under the arc. `ticket.get`, both views, and `snapshot.get` carry it, the same on each.
- The place comes through a new hook, `ticket.UseArcPlace`, which the arc-hooks module wires with `focus.ArcPlace`: of the arcs above the ticket, the first the focus lists, worded as a ready row's `why` words it ("Now #1, PA-20", "Next #2, PA-30", "Paused, PA-5"; an exception at its place in Now), else "Later, <nearest>". It fails closed: without the hook, a ticket with an arc above it is not read (500) and a loose ticket still is; `app.New` refuses to start without it, under guard `arc_hook` as the other three hooks are.
- `fitArcBlock` cuts each text to 120 bytes and holds the block within 460 (CMA-G1; R238). At its widest, a 29-character key, three texts at 120 bytes and the place "Next #50, <key>" (R240), the block is 486 bytes, 26 over. The hold cuts the done-when, then the no-gos, then the goal, each to what the budget leaves: the done-when to 94 bytes in the Latin and quote-heavy texts, 93 in the three-byte, 90 in the six-byte; the block 460, 459, 460 and 456 bytes. With a five-character key nothing past the 120-byte cut is cut. `SnapshotArc`'s docs say so (gen-api; drift clean).

| Test | Red run | Grade |
|---|---|---|
| `TestChildArcBlock` (`ticket`, both engines): a child made from a plan item, one made from none, a smaller arc and a child under it, a loose ticket and the arc; the block on `ticket.get`, its current view and `snapshot.get`, equal; the place with no focus, in Now, Next and paused; under a smaller arc the focus does not list, the place of the arc above; none on the arc and the loose ticket; without the hook, 500 under an arc, 200 for the loose ticket | 21ad7dc1's `read.go` and `snapshot.go` (overlay, `ov-c25-block/`): every block `<nil>`. Mutant, `ArcPlace` without the walk up (`ov-c25-walk/`): only the deep child, `Place:Later, PA-4; want Paused, PA-1`. Mutant, a missing hook answered with no place (`ov-c25-open/`): `ticket.get` and `snapshot.get` 200 | Keep |
| `TestArcBlockBudget` (`ticket`, internal): the widest block in 2d's four texts within 460, the goal and no-gos at 120, the done-when cut; a short key cuts nothing | Mutant, no hold (`ov-c25-hold/`): 486 bytes in all four texts | Keep |
| `TestArcHookRequired` (`app`, both engines), extended: `app.New` refuses to start without the arc place, and the module registers it | Mutant, no check of the arc place (`ov-c25-app/`): `without the arc place: app.New started` | Keep |

**Checks at 080791fe.** `go build ./...`, `go vet` of `ticket`, `focus`, `app`, `api`, `gofmt -l` (empty); gen-api, drift clean. SQLite (`-json`): the thirteen 969 passed; PostgreSQL: `ticket` 356; 0 failed. PostgreSQL's other two groups did not run: `waitload.sh 16` gave up twice at loads of 138 and 236 from other sessions; they run with part 4d's.

### Part 4d: a pause's exceptions, paused work out of the column's count, and no flags on it

**Premise, confirmed at 080791fe.** A pause's exceptions run in Now through `Where` (`focus/validate.go:180`), which `Listed`, the claim check's walk and the ready filter all read; no guard named the exception. `board.get` counted every card in its column (`board.go:166`) and set neither `Card.Arc`, `Card.Paused` nor `BoardColumn.Paused`, all declared by the contract. A column's WIP limit counts `facts`' `InState`, every ticket in the state (`transition.go:46`), for `ticket.transition`, its preview and the digest. `readClaimFlags` (`claimflags.go:52`) flagged paused work as any other.

**Built.**
- Guard `pause_exception` in `Where`: switched off, a pause holds the smaller arcs it excepts too.
- A fifth hook, `ticket.UseHeldBy`, wired by the arc-hooks module with `focus.HeldBy`, fail closed as the others are (`app.New` refuses to start without it; a workspace with an arc is not read for these counts without it). Given the arc tree and some arcs, it answers which arcs' work a pause holds, walking each up to the first arc the focus lists as the claim check does. `pausedWork` (`internal/ticket/arcpaused.go`) judges work by its nearest arc, and an arc by itself, since its own work is planner work that pauses with it.
- `board.get`: each card names its nearest arc (`arc`) and is marked `paused` when a pause holds it; a column's `count` leaves paused cards out and `paused` counts them. A column's WIP limit leaves paused tickets out too, read only when a column has a limit. Guard `paused_out_of_wip`.
- The stale, unheld, stranded and idle flags skip paused work, on the board and in `ticket.list`'s `flag=`; parked, which is no alarm, stays. Guard `paused_not_flagged`.

| Test | Red run | Grade |
|---|---|---|
| `TestPauseKeepsException` · `pause_exception` (`ticket`, both engines): a pause excepting one smaller arc; an agent's `ready_for=me` lists the work under it and under an arc inside it, and takes both; under the paused arc and another smaller arc in it, refused `paused` naming the paused arc | Guard off, SQLite: `ready_for=me under a pause excepting PA-2: []`, the claim under it refused `paused` | Keep |
| `TestPausedOutOfColumnCount` · `paused_out_of_wip` (`ticket`, both engines): in-progress at a WIP limit of 1 held by paused work takes a loose ticket; the column counts 1 with 1 paused; the paused card names its arc; a third ticket refused `wip_limit_reached` | Guard off, SQLite: the loose ticket's move 409. Mutant, the board's count unchanged (`ov-c25-count/`): `count 2, paused 1` | Keep |
| `TestPausedNotFlagged` · `paused_not_flagged` (`ticket`, both engines): a ticket under a paused arc and the paused arc itself are not unheld in `flag=` or on the board; a loose ticket is | Guard off, SQLite: `flag=unheld: [PA-1 PA-2 PA-3 PA-4]`. The first build, judging an arc by the arc above it: `[PA-1 PA-2 PA-4]`, the paused arc flagged | Keep |
| `TestArcHookRequired` (`app`), extended with the paused work | Mutant, no check of it (`ov-c25-app2/`): `without the paused work: app.New started` | Keep |

**Checks at f848d526, light only, under the coordinator's load note.** `go build ./...`, `go vet` of `ticket`, `focus`, `app`, `gofmt -l` (empty); drift clean. SQLite (`-json`), one package at a time: the thirteen 975 passed (`ticket` 252, `identity` 240, `feed` 88, `workspace` 71, `proposal` 61, `claim` 55, `wait` 52, `httpapi` 49, `app` 35, `needs` 31, `focus` 14, `notice` 14, `digest` 13); 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok. PostgreSQL at 68b06b08 (the same code; `-json`, three groups, each passing test counted once per engine run): `ticket` 365; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` 337; 0 failed. The three guards off on PostgreSQL, each red in its `postgres` case: `pause_exception`, `ready_for=me under a pause excepting PA-2: []` and the claim refused; `paused_out_of_wip`, the loose ticket's move 409 `wip_limit_reached`; `paused_not_flagged`, `flag=unheld: [PA-1 PA-2 PA-3 PA-4]` and PA-3's card flagged `unheld`.

### R245, CMA-G3: the card's budget

**Built.** `CardBudget` is 1,128 (`fit.go:29`): `arc` at its widest, a 29-character key, and `paused` add 52 bytes to a card, and 1,128 keeps the 61 title characters a card keeps with every other member at its longest. `TestCardTitleAtWriteLimits` sets both on its card, asserts the 52 bytes, and that the card with slice 3's claim members as well keeps 61 title characters, its arc and paused.

| Test | Red run | Grade |
|---|---|---|
| `TestCardTitleAtWriteLimits` (`ticket`, internal), extended | The old budget, 1,076 (overlay `ov-c26-card/`): `1076 bytes with 9 title characters` | Keep |

**Checks at b4d73135.** `go vet ./internal/ticket`, `gofmt -l` (empty). SQLite (`-json`): `ticket` and `wait` 304 passed, 0 failed. The thirteen on both engines run with the rest of R245.

### R245: the arc block's hold, its place before a focus, the WIP refusal's tickets, HeldBy, and paused work at scale

**Premise, confirmed at 334fe13c.** `fitArcBlock` (`arcblock.go:128`) cut the done-when, then the no-gos, then the goal, with `cutBytes`, which leaves no mark. `focus.ArcPlace` (`focus/ready.go:150`) answered "Later, <nearest>" at version 0, where `ReadyFilter` adds no place (`ready.go:70`, `s.f.Version > 0`). `columnKeys` (`transition.go:599`) listed every ticket in the full column, paused ones too, while the count beside it (`facts`, `transition.go:63`) left them out. `focus.HeldBy` built its `arcState` with no config (`ready.go:177`), so a nil tree reached `st.arcs()` and `st.cfg.ArcType()` on a nil config: a panic under a pause, and no error before one.

**Built.**
- B1-G28: `fitArcBlock` cuts each text to 120 bytes, then, while the block is over 460, the goal's line and then the no-gos, from the last line back (the joined lines cut from their end), each to what the budget leaves it. A cut text ends in "…", `core.CutText`'s mark, the 120-byte cut included; a text is not cut below the mark. The key, the done-when and the place are never cut to hold the block; the done-when keeps R238's 120-byte cut. At its widest the goal is cut to 94 bytes in Latin and 93 in the three other texts; the block is 460 or 459. Through the API the goal alone always holds the block (at most 26 over), so the no-gos' cut is reached only by an internal call with a key longer than its pattern. `SnapshotArc`'s docs say so (gen-api; drift clean).
- B1-G29: `ArcPlace` answers no place before any focus is set, by the same test of the version as `ReadyFilter`; the block leaves `place` out then. `place`'s doc says so.
- A WIP refusal's `tickets` read the paused work as the count does, under the same guard `paused_out_of_wip`, and leave paused tickets out.
- `HeldBy` with no tree fails closed with an error before reading the focus.
- `TestReadyAtScale` measures, with two of Now's three arcs paused and in-progress at a WIP limit of 1,000, `board.get` and a person's move into in-progress (warm medians): `board.get` 27.2 ms on SQLite and 22.0 ms on PostgreSQL; the move 13.9 and 16.5 ms. Beside them in the same run: `ready_for=me` for an agent 10.8 and 10.0 ms, `claim.take` 4.4 and 10.1 ms.

| Test | Red run | Grade |
|---|---|---|
| `TestArcBlockBudget` (`ticket`, internal), rewritten: at the widest in four texts, within 460 with the goal cut and marked, the no-gos, done-when, place and key whole; a short key cuts nothing; a block 20 bytes over once the goal is cut to its mark cuts the last no-go, marked, and keeps the first and the done-when | 334fe13c's `arcblock.go` (overlay `ov-c26-g28/`): every text, `goal` at 120 bytes, done-when cut to 94, 93 or 90 bytes; the long block's done-when cut to 0 | Keep |
| `TestChildArcBlock` (`ticket`, both engines), the no-focus case: no place | 83586360's parent `ready.go` (`ov-c26-g29/`): `Place:Later, PA-1` | Keep |
| `TestPausedOutOfColumnCount` (`ticket`, both engines), extended: the third ticket's refusal names the loose ticket alone | 5927537c's parent `transition.go` (`ov-c26-wip/`): `tickets [PA-3 PA-4]; want [PA-4]` | Keep |
| `TestHeldByFailsClosed` (`focus`, both engines): `HeldBy` with no tree, before a focus and under a pause, errs and does not panic | 19fa7067's parent `ready.go` (`ov-c26-heldby/`): before a focus `error <nil>`; under a pause `panicked true, ... nil pointer dereference` | Keep |
| `TestReadyAtScale` (`ticket`, both engines, `BATON_MEASURE=1`), extended | A measurement; asserts no time | Keep |

**Checks at b6310247.** `go build ./...`, `go vet` of `ticket`, `focus`, `api`, `gofmt -l` (empty); gen-api, drift clean. SQLite (`-json`): the thirteen 977 passed, 0 failed. PostgreSQL (`-json`, three groups): `ticket` 365; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` 340; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok. A WIP refusal reads the paused work again after `facts` has, and walks the full column without a limit in SQL: only on a refusal, not measured.

### R245: the send-back notice

**Premise, confirmed at 3c2c4e31.** An arc's move writes `ticket.transitioned` alone (`internal/ticket/transition.go:375`), with no holders; the claim check holds work by its nearest arc once that arc is back at or before its plan's approval (`internal/focus/claimcheck.go:279`, `planHeld` `:447`, `pastPlan` `:501`). The pause notice rides `focus.changed`'s `told` and `told_people` (`internal/focus/handlers.go:741`), read by `notice.For` (`internal/notice/notice.go:270`) and `notification.list` (`internal/needs/notify.go:222`). The bell reads its event kinds newest first, at most `notifyScan` (200) rows in its 7-day window (`notify.go:150`), so carrying the holders on `ticket.transitioned` would put every move in that window and push the bell's other rows out.

**Plan.** A move of an arc from a state past its plan's approval into one at or before it (Building → Shaping) writes `ticket.sent_back` in the same command, after `ticket.transitioned`: its `key`, and `told` and `told_people` in focus.changed's shape, by the arc, the sessions of the agents' live claims and the persons holding live claims on tickets whose nearest arc it is, each once and sorted. A planner's claim on the arc itself is not under it. With no holder, nothing is written. `notice.For` and `notification.list` read it as they read the pause, with the words "PA-30 went back to shaping: finish this step, then hand off." and the bell's kind `arc_sent_back`. Guard `sent_back_notice`.

**Built at 2eabd7e8.**
- `ticket.transition` writes `ticket.sent_back` (`internal/ticket/sentback.go`) after the arc's row is written, when the move sends its plan back (`sendsBack`: from an open state past the approval, by the arc workflow's order, into one at or before it, as the claim check's `planHeld` reads it) and someone holds work under it: the live claims (active, unexpired, in a live session) on tickets whose nearest arc in the arc tree is the arc. A claim on a ticket under a smaller arc inside it is the smaller arc's, as the claim check holds it; a claim on the arc itself is planner work, not under it. Each session and person once, sorted; bounded as the pause's lists are.
- `notice.For` reads `ticket.sent_back` beside `focus.changed` and tells each listed session once, "PA-30 went back to shaping: finish this step, then hand off.", at the pause notice's rank. `notification.list` reads it as a sixth kind and gives a listed person one row, kind `arc_sent_back` (declared; gen-api, drift clean), its ticket the arc, not to the person who made the move.
- `ticket.transition` declares the event; the names scan lists its `key`.
- The ticket I-check's `updated_seq` (`lastNaming`, `internal/ticket/check.go:385`) leaves `ticket.sent_back` out, as it leaves `ticket.unblocked`: it names the arc beside its move but changes nothing on it, and the move's row keeps the move's seq. No test runs the I-check over a send-back: the test worlds place arcs in their states directly, which the replay refuses. The ticket package on SQLite, 259 passed.

| Test | Red run | Grade |
|---|---|---|
| `TestSendBackNotifiesHolders` (`ticket`, both engines): impl-1 holds two tickets under the approved arc, impl-2 one under a smaller arc inside it, impl-3 one under another arc in Now, dev-1 one under the arc and dev-2 the arc itself; the send-back tells impl-1 once and gives dev-1 one `arc_sent_back` row, no one else; a send-back from Plan review after that tells no one again | 3c2c4e31's `transition.go` (`ov-c27-sb-head.json`): `impl-1 after the send-back: notices []` and dev-1's bell empty. 3c2c4e31's `notify.go` (`-bell`): dev-1's bell empty. Mutant, any move into a held state (`-m1`): impl-1 told again and dev-1's bell two rows. Mutant, the smaller arc's work counted under the arc (`-m2`): impl-2 told. Guard `sent_back_notice` off, SQLite and PostgreSQL: impl-1's notices and dev-1's bell empty | Keep |

### R245: the WIP refusal's tickets bounded

**Premise, confirmed at 2eabd7e8.** `columnKeys` (`internal/ticket/transition.go:600`) read the full column with no limit in SQL, skipping paused tickets until it had `maxColumnKeys` (10); the refusal (`:578`) listed them with no count of the rest; `dropOne` (`refusal.go:419`) cut no `tickets`, and `merge` (`refusal.go:142`) kept the first refusal's `omitted` alone.

**Built at 77988de9.**
- `columnKeys` reads at most `maxColumnKeys` rows past the paused tickets in the state (`LIMIT 10 + paused there`, `pausedWork`'s `in`), so the ten unpaused it lists are the same.
- The refusal counts the column's other tickets, its count less those listed (the count leaves paused work out, as the list does), under `omitted.tickets`, and its fix names `ticket.list` with `state=` for them all, as `items_unsettled` names `item.list`.
- `fitRefusal` cuts `tickets` from the end, keeping one, as it cuts the other lists, each counted under `omitted.tickets`; `merge` sums the merged refusals' `omitted` counts, so a full column's beside unsettled items both stay.

| Test | Red run | Grade |
|---|---|---|
| `TestWIPRefusalTicketsBounded` (`ticket`, both engines): a column of 13 at its limit, a paused ticket first by number; the next move's refusal names the first ten unpaused, `omitted.tickets` 3, 883 bytes | 2eabd7e8's `transition.go` and `refusal.go` (`ov-c27-col-head.json`): `omitted map[]`. Mutant, the limit without the paused count (`-limit`): nine tickets, `omitted.tickets` 4 | Keep |
| `TestColumnTicketsFit` (`ticket`, internal): a refusal past the budget keeps the first tickets and counts the rest beside the 5 it counted; merged with `items_unsettled`, `omitted` holds both | 2eabd7e8's code (`-head`): `tickets 10 of 10, omitted map[tickets:5]` and `merged omitted map[items:2]` | Keep |

**Checks at 77988de9, for both.** `go build ./...`, `go vet` of `ticket`, `notice`, `needs`, `api`, `gofmt -l` (empty); gen-api, drift clean. SQLite (`-json`): the thirteen 984 passed, 0 failed. PostgreSQL (`-json`, three groups): `ticket` 374; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` 340; 0 failed. `lint`, `tools/checknames`, `tools/namescan` ok.

### The integrity walk: an arc by real moves, checked at each stage

**Premise, confirmed at b0aa0dd8.** The ticket I-check replays each ticket row from its events and reports a state written behind them ("state is", `internal/ticket/check_test.go:49`). The arc tests file arcs and set their states in the row (`arcIn` and `setState`, `internal/ticket/arcplace_test.go:20-36`), so no arc test ran the checks: the ticket tests that call `Check` are `check_test`, `review2a_test`, `transition_test`, `update_test` and `slice2a_test`, none with an arc. `baton audit verify` is `app.AuditVerify` (`internal/app/local.go:130`): every stream's chain, then every check `AuditChecks` returns. A world built by `New` inserts its identity, member and config rows, so their groups fail audit verify as they would `Check` (`SkipForNew`, `internal/apitest/apitest.go:70`). No check of the app reads the focus row: the focus module declares none (B1-G31).

**Plan.** One test walks an arc by real moves only. After each stage it runs `Check` and audit verify's checks, and asserts the events the stage writes, so no stage passes empty. `apitest.World.Audit` runs `app.AuditVerify` on a read-only open, skipping the groups `Check` skips. As no check reads the focus, the test also replays the focus from its `focus.changed` events at each stage. `arcIn` stays as it is: no test runs the checks after it.

**Built at eec68645.**
- `TestArcWalkVerifies` (`internal/ticket/arcwalk_test.go`), in 11 stages:
  - lead files the arc in Idea, moves it to To shape and puts it in Next;
  - a planner agent at `arcs_propose` claims it and moves it to Shaping; lead adds two plan items; the planner submits the plan;
  - lead approves it with `place` `now:1`;
  - lead files two children from the plan items (`from_item`) and walks them to Ready; impl-1 claims one;
  - lead sends the plan back to shaping, which writes `ticket.sent_back`, since impl-1 holds work under it;
  - the planner resubmits, and lead approves again;
  - focus.change pauses the arc, then resumes it in Now;
  - impl-1 walks both children to Done;
  - lead moves the arc to Checking, then Done.
- After each stage the test runs `World.Check`, `World.Audit` and the focus replay. All pass on both engines, so nothing needed a fix.
- `apitest.World.Audit`, with `skipped`, the skip set `Check` and `Audit` share.
- The walk runs the I-check over a send-back, so PostgreSQL's `ticket` package at eec68645 covers b0aa0dd8's clause.

| Test | Red run | Grade |
|---|---|---|
| `TestArcWalkVerifies` (`ticket`, both engines) | b0aa0dd8's clause reverted (`ov-c28-sb.json`, `lastNaming` counting `ticket.sent_back`): "after the plan sent back to shaping", `updated_seq is 18, its events say 19`, from both `Check` and `Audit`. Mutant, the focus row stored without its paused arcs (`ov-c28-focus.json`, `write` in `internal/focus/handlers.go`): "after paused: the focus.changed events rebuild version 3, {"now_max":3,"paused":[{"arc":"PA-1","at":1}]}; stored version 3, {"now_max":3}"; neither `Check` nor `Audit` reports it | Keep |

**Checks at eec68645.** `go build ./...`, `go vet` of `ticket`, `apitest`, `focus`, `gofmt -l` (empty); no declaration changed. SQLite (`-json`): the thirteen 986 passed, 0 failed; `apitest` 49 passed, 2 failed. PostgreSQL (`-json`, three groups): `ticket` 377; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` and `apitest` 416; failed only `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` on both engines, R220's known reds. `lint`, `tools/checknames`, `tools/namescan` ok.

### R252: the focus's checks

**Premise, confirmed at 04dd1cb4.**
- `focus.Module` registered no checks (`internal/focus/handlers.go:33`). `App.Checks` and `AuditChecks` take every module's `Checks` (`internal/app/app.go:389`, `internal/app/local.go:51`), so registering them there reaches both `Check` and audit verify.
- `ticket_state_known` judged every ticket against the ticket workflow (`internal/workspace/remapcheck.go:18-41`), arcs included. A probe on a `NewReal` world (`ov-c29-probe.json`, not committed) answered `PA-1 is in "idea", which the workspace's config does not have` for a freshly filed arc. So audit verify reported every arc on a real server. Worlds built by `New` skip the config group, so the walk never ran this check.
- `ticket.transitioned` records no place (`internal/ticket/payload.go:51`), and a command has no id. A command's `at` is the clock or the stream's `last_now`, whichever is later (`internal/core/write.go:435`), so two commands of one actor may share it. See B1-G32.

**Built at 21d5c9f1.**
- `internal/focus/check.go`: `Checks()`, group `focus`, registered in `focus.Module`, so `World.Check`, `World.Audit` and `baton audit verify` run them:
  - **focus replay:** each workspace's `focus.changed` events write versions 1, 2, 3 and so on. Each is applied to the version before (`Apply`), or read whole when it carries the body (`Decode`). The last version's focus, version and proposal must equal the row, byte for byte. A row with no events is reported, as are events with no row. A workspace with a redacted `focus.changed` is left to the redaction's own record.
  - **`focus_valid`:** each stored focus, read with its workspace's capacity as `focus.change` reads it, passes `Validate` but for its warnings. Guard `focus_valid`.
  - **`arc_state_known`:** each arc's state is a state of its arc workflow (`ForType`). Guard `arc_state_known`. `ticket_state_known` now leaves arcs to it.
  - **`focus_after_approval`:** not built (B1-G32).
- `TestArcWalkVerifies` no longer runs its own replay: the check does it.
- `arc_off_board`, plan section 3's fifth check, is not among R252's four. It is not built.

| Test | Red run | Grade |
|---|---|---|
| `TestArcWalkVerifies` (`ticket`, both engines) | The focus mutant rebuilt on 21d5c9f1's `handlers.go` (`ov-c29-focus.json`, `write` stores the row without its paused arcs). "after paused" fails twice. From `Check`: `check "a focus row that its focus.changed events do not rebuild (focus replay)": PA: the focus.changed events rebuild version 3, {"now_max":3,"paused":[{"arc":"PA-1","at":1}]}, proposal ""; the row holds version 3, {"now_max":3}, proposal ""`. From audit verify: the same line as `audit: check …` | Keep |
| `TestFocusChecks` (`ticket`, both engines): the checks, found among the app's, pass on a focus written by an approval's `place` and by `focus.change`, and `ticket_state_known` passes the arcs. Each check then reports its violation, one at a time and undone after: the row's body changed (replay); the body naming a task (`not_an_arc at next[0].arc`); an arc set to `in-progress` | 04dd1cb4's `handlers.go` and `remapcheck.go` (`ov-c29-head.json`): `no focus replay check`. 04dd1cb4's `remapcheck.go` alone (`ov-c29-tsk.json`): `ticket_state_known on a focus written by real moves: PA-1 is in "building", which the workspace's config does not have`. Guards `focus_valid` and `arc_state_known` off, SQLite and PostgreSQL: `<nil>; want …` | Keep |

**Checks at 21d5c9f1.** `go build ./...`, `go vet` of `focus`, `ticket`, `workspace`, `gofmt -l` (empty); no declaration changed. SQLite (`-json`): the thirteen 988 passed, 0 failed; `apitest` 49 passed, 2 failed. PostgreSQL (`-json`, three groups): `ticket` 380; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 754; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` and `apitest` 416; failed only `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` on both engines, R220's known reds. The packages whose checks run in audit verify or `Check`: `attach`, `check`, `cli`, `decision`, `entry`, `item`, `link`, `redact`, `restart`, `template`, `view`, SQLite 597 passed, PostgreSQL 834 passed; failed only `redact`'s `TestRedactionCoverage` (`claim.idle_stop`, R218's known red) on both engines. `lint`, `tools/checknames`, `tools/namescan` ok.

### Part 5: the digest's focus line

**Premise, confirmed at 21d5c9f1.**
- `api.Digest.Focus` is declared, "at most 200 bytes", with the plan's example (`internal/api/resume.go:272`); nothing filled it.
- `digest` may import `ticket`, `decision`, `needs`, `wait`, `seen` and `identity`, and `focus` only `ticket` (`internal/app/importgraph_test.go:90`). So neither imports the other, and the line goes through a hook in `digest`, as `ticket.UseArcPlace` does.
- `focus.load` reads the stored focus, version 0 before any is set (`internal/focus/handlers.go:50`). `focus.get` asks no arcs level, so a member's digest reads every focus of its workspaces.
- The arc parts are cut first and whole (`cutArcParts`, `internal/ticket/view.go:354`; R239, R240), and the plan puts every arc part of the digest on the cut side (section 12, ruling 3).

**Built at eda7118d.**
- `focus.Line` (`internal/focus/line.go`): the release's name, Now's arcs by rank and the paused arcs, each by key, as in "Release 1.4: PA-20, PA-10 now; PA-30 paused". Each list names five and counts the rest ("PA-1, … PA-5 and 2 more now"); no arc in Now reads "nothing now". Over 200 bytes, encoded less the quotes as `core.CutText` measures, the release is cut to 29 bytes with "…", then the paused arcs are counted from the last ("PA-30 and 4 more paused", then "5 paused"), then left out. Guard `focus_line_fit`. At its widest (a 40-character release, twenty arcs in Now and fifty paused, every key at its 29 characters) the line is 200 bytes in Latin and quote-heavy text and 198 in a three-byte script and six-byte escapes, with the paused arcs left out.
- `digest.UseFocusLine` (`internal/digest/focus.go`), wired by app's arc-hooks with `focus.DigestLine`. `app.New` refuses to start without it (guard `arc_hook`), and `digest.Read` refuses a digest without it (`internal/digest/digest.go:275`).
- `digest.Read` reads each workspace's line in the header's order and joins them whole with " | " while they fit in 200 bytes, the rest counted ("1 more workspace"). See B1-G34.
- `fit` cuts the focus line first and whole, before any row (`internal/digest/digest.go:542`), under guard `digest_fit`.

| Test | Red run | Grade |
|---|---|---|
| `TestDigestFocusLine` (`ticket`, both engines): an agent's `digest.get` names no focus before one is set, then "Release 1.4: PA-2, PA-1 now; PA-3 paused" in Now's rank; `session.start`'s digest the same | Without the fill (`ov-c30-nofill.json`): `digest.get's focus: ""; want "Release 1.4: PA-2, PA-1 now; PA-3 paused"`, and the same for `session.start` | Keep |
| `TestFocusLine` (`focus`): the words, none at version 0, "nothing now", five named and the rest counted in both lists | Every Now key named (`ov-c30-keys.json`): the seven-arc case fails | Keep |
| `TestFocusLineAtLimits` (`focus`; guard `focus_line_fit`): the widest line in four texts within 200 bytes, the release cut to 29 with "…", Now's five and "and 15 more now"; a line within its budget not cut; the paused arcs counted from the last, then left out | Guard off: "the line is 385 bytes, over 200" (Latin), 465 (three-byte), 425 (quote-heavy). The keys mutant: the widest line cut mid-key | Keep |
| `TestDigestFitCutsFocusFirst` (`digest`): a digest within its budget keeps the line; one byte over loses the line and keeps its three ready rows | Without the cut (`ov-c30-nocut.json`): "a digest one byte over keeps the focus …" | Keep |
| `TestJoinFocus` (`digest`): lines joined whole while they fit, the rest counted, the first alone when the count does not fit | Joining every line (`ov-c30-join.json`): three of six cases fail | Keep |
| `TestArcHookRequired` (`app`, both engines): a sixth hook, the focus line | Without the start check (`ov-c30-nostart.json`): "without the focus line: app.New started" | Keep (an existing test) |

**Checks at eda7118d.** `go build ./...`, `go vet` of `digest`, `focus`, `ticket`, `app`, `gofmt -l` (empty); no declaration changed, so no gen-api. SQLite (`-json`): the thirteen 998 passed, 0 failed; `apitest` 49 passed, 2 failed. PostgreSQL (`-json`, three groups): `ticket` 383; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 756; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` and `apitest` 422; failed only `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` on both engines, R220's known reds. `lint`, `tools/checknames`, `tools/namescan` ok. R252's walk mutant (`ov-c29-focus.json`) also fails `TestArcWalkVerifies` on PostgreSQL, through `Check` and audit verify, as on SQLite. **R90 triage:** outside the planned red runs, no run went red.

### Part 6: the CLI and client

**Premise, confirmed at 33693b7c.** The client's operation table (`internal/client/ops.go`, `loadOps`) and the CLI's registry (`internal/cli/call.go:57`, `operations`) are built from the API contract, and `TestCLIAndClientTablesAgree` pins that the two agree. So `baton call focus.get`, `focus.change` and `focus.validate`, and `ticket.list`'s `type` and `arc`, route with no code of their own: `baton ops` lists the three focus operations with their paths. The CLI's own words for the digest (`digestText`, `internal/cli/digest.go:22`) named no focus.

**Built at 90457897.** `digestText` prints "Focus: <line>." after the claims lines when the digest has a focus line.

| Test | Red run | Grade |
|---|---|---|
| `TestDigestText` (`cli`): the digest in words, with the focus line after the claims lines | 33693b7c's `digest.go` (`ov-c30-cli.json`): the words lack "Focus: Release 1.4: PA-20, PA-10 now; PA-30 paused." | Keep (an existing test) |

**Checks at 90457897.** `go build ./...`, `go vet ./internal/cli`, `gofmt -l` (empty). `cli` (`-json`): SQLite 173 passed, PostgreSQL 181 passed; `app`: SQLite 35, PostgreSQL 52; 0 failed. `tools/namescan`, `lint` ok. The other packages of the thirteen did not change.

### R255: the approval's focus event, what `focus_valid` judges, and the focus line

**Premise, confirmed at 7688ab46.**
- `PlaceArc`'s write and `focus.change`'s both go through `write` (`internal/focus/handlers.go:739`), with `Payload(next, before, after, "")`, so the two events read alike. In `ticket.transition`'s `Apply` the place is written right after the move's `ticket.transitioned` and `sentBack` (`internal/ticket/transition.go:376-414`), and `sentBack` records nothing on an approval or a reopen, so the approval's `focus.changed` is at the move's seq + 1 (`TestApproveAndPlaceOneCommand` holds it).
- `Validate` reports `minimums_over_capacity` and `exception_not_inside` as problems (`internal/focus/validate.go:98,108`); `focus.change`, `focus.validate` and the approval's `PlaceArc` read them through `check` (`handlers.go:463`); `focus_valid` reported them on a stored focus. `TestApprovePlaceOverCapacity` (R221 G12) refuses an approval whose place puts Now's minimums over capacity.
- The focus line's empty Now read "nothing now" (`internal/focus/line.go:76`).

**Built at bc8343a0.**
- **B1-G32.** `ChangedPayload` gains `arc` and `place`, both omitted when empty. `PlaceArc`'s write sets them: the arc and the place it got, as `Changes` words it ("now #1 (at least 1)", "next #1", "later"). `focus.change`'s own events leave them out. They are set after `Payload`'s 2 KB measurement, as `told` is; together they add at most about 70 bytes.
- **`focus_after_approval`** (`internal/focus/check.go`, registered with the focus's checks; guard `focus_after_approval`): for every `focus.changed` with an arc or a place, the event at the seq before, in its workspace, is `ticket.transitioned` with that arc's key. Its move is judged with the workspace's arc workflow: out of the arcs approvers' state, or out of a done state, into an open one. A state the workflow no longer has is left to `arc_state_known`, and a redacted event to the redaction's record. Nothing is read from what comes before a `focus.changed` with no place (B1-G32's failed first build).
- **B1-G33, read as follows.** `Validate` is unchanged, and both codes stay `focus_invalid` problems for a change that causes them, as plan section 2 and R221 G12 say. `focus.Carried` moves to the warnings what other writes cause:
  - `minimums_over_capacity` when the stored focus's minimums are over capacity already and the change's are no higher;
  - `exception_not_inside` for an exception the stored focus lists under the same paused arc.

  `check` applies it, so `focus.change` and `focus.validate` warn and do not refuse such a focus. An approval's `PlaceArc` applies it too: an arc entering Now raises the minimums, so it is still refused. `focus_valid` leaves both out. `focus.get` gains `warnings`, the two codes on the stored focus, at most 50 rows, so it stays within 8 KB. The one consequence: after an admin lowers `limits.workspace`, an unrelated `focus.change` is no longer refused; raising the minimums still is. The other reading, both codes as warnings in `Validate`, would reverse R221 G12 and plan section 2's list. It is left to the coordinator.
- **The focus line:** an empty Now reads "Now: loose work" (`focus.LineLoose`). With a release and paused arcs: "Q3: Now: loose work; PA-30, PA-31 paused"; in the CLI's digest, "Focus: Now: loose work." The line grows 4 bytes; the fit is unchanged and `TestFocusLineAtLimits` holds.
- gen-api: `focus.get`'s `warnings`, and `focus.change`'s `warnings` doc naming the two codes; drift none.

| Test | Red run | Grade |
|---|---|---|
| `TestApproveAndPlaceOneCommand` (`ticket`, both engines): the approval's `focus.changed` names its arc and "now #1 (at least 1)" | `ov-c31-noplace.json` (`PlaceArc` writes no arc or place): SQLite `c31-red-noplace.log`, PostgreSQL `c31-red-noplace-pg.log` | Keep (an existing test) |
| `TestReopenTopOfNext` (`ticket`, both engines): the reopen's names its arc and "next #1"; `focus.change`'s neither | The same mutant: "the reopen's <nil>, <nil>" | Keep (an existing test) |
| `TestFocusChecks` (`ticket`, both engines): `focus_after_approval` passes a focus written by an approval and by `focus.change`; a copy of `focus.change`'s event carrying the approval's arc and place, appended last (events are append-only), is reported, "not that arc's move" | Guard `focus_after_approval` off: SQLite `c31-guardoff-focus_after_approval.log`, PostgreSQL `c31-guardoff-pg-focus_after_approval.log` | Keep |
| `TestFocusCarriedWarnings` (`ticket`, both engines): after an admin lowers capacity below Now's minimums and a parent move takes the exception out, `focus_valid` passes; `focus.get` warns both; `focus.validate` of a body keeping both is valid and warns; `focus.change` takes it; raising the minimums or a new exception outside its arc is refused | `ov-c31-validnc.json` (`focus_valid` without `Carried`): `exception_not_inside at paused[0].except[0]`; `ov-c31-getnw.json` (`focus.get` without warnings): "focus.get's warnings: map[]"; `ov-c31-checknc.json` (`check` without `Carried`): fails, while `TestApprovePlaceOverCapacity` passes | Keep |
| `TestFocusLine` (`focus`): "Now: loose work", alone and with a release and paused arcs | 7688ab46's `line.go` (`ov-c31-line.json`): "nothing now" | Keep (an existing test) |

**Checks at bc8343a0.** `go build ./...`, `go vet` of `focus`, `ticket` and `api`, `gofmt -l` (empty); gen-api wrote `focus.get`'s `warnings`, drift none. SQLite (`-json`, the thirteen and `apitest`): 1,049 passed; failed only `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` (R220). PostgreSQL (`-json`, three groups): `ticket` 386 passed; `identity`, `digest`, `needs`, `feed`, `wait`, `workspace` 756; `proposal`, `notice`, `claim`, `focus`, `app`, `httpapi` and `apitest` 422, failing only the same two (R220). `lint`, `tools/checknames`, `tools/namescan` ok. Script and logs: `c31-checks.sh`, `c31-*.json`.

### Part 7: the proposal path (R218, B1-G6)

**Premise, confirmed at 4bd645c2.**
- The registry took a proposable operation only on the floor (`validateProposable`, `internal/registry/registry.go:336`), and `focus.change` is a Writer operation at the `arcs` scope, so it was not proposable; core hands an approval to the hook only for a proposable operation (`internal/core/proposal.go:199`).
- The hook refused every approver but a human's web session before it read the proposal (`internal/proposal/hook.go:59`, guard `proposal_floor`).
- `focus.change`'s `Authorize` refused a `proposal` 500 internal (R173; `internal/focus/handlers.go:707`), and `write` stored `proposal = ''` while core stamps the proposal's key on an approval's events (`handlers.go:754`), so focus replay would have failed on an approval.
- `proposal.create` needs the `propose` scope at stage 2a, before its body is read (`internal/api/register.go:553`).
- hotfix-batch-7a's rule (995c0dbc, on phase-2-build) makes `item.update` proposable off the floor. On this branch neither `item.update` nor `ticket.transition` (batch 12) is proposable: the ten admin operations are, all on the floor.

**The coordinator's ruling (the brief of 2026-11-05):** an agent whose session holds `arcs_approve` may approve a proposal of `focus.change`, as R218 says, and no other operation; `proposal_floor` stays as it is for every other operation.

**Built.**
- **3404d15a:** batch 7a's registry rule, ported unchanged, so the merge reconciles nothing there: a proposable operation is a write a web session sends, and one a token reaches too declares `human_only`.
- **9630238c:**
  - `focus.change` is proposable: `ProposalKey` and `ProposalBody` (the body keeps `expected_version`, so a proposal is stale once the focus moves), `ProposableOperations` and `proposal.create`'s operation enum, and the spec's `request_closed`, `invalid_reference` and `human_only`. `TestFloorSetOnlyGrows` lists `focus.change` as the one proposable operation off the floor.
  - **The exception** is `agentApproves` (`internal/proposal/hook.go:218`): the operation is `focus.change`, the approver an agent, and its session's scopes hold `arcs_approve`. The floor check reads it at `hook.go:59`, and everything else there is unchanged. An agent at a lower level approving `focus.change` is refused 403 `arcs_permission_required` with `needed: approve`, naming the people at edit; every other refusal is `human_only`, as before.
  - A person approves at edit: `focus.change`'s own `Authorize` (`allowed`, at edit) runs before the hook, so R173's refusal is gone and nothing else changed there.
  - **The approval's focus:** `write` stores the consumed proposal's key in the row and in `focus.changed`, as core stamps it, so focus replay rebuilds the row. `PlaceArc`'s write does the same, so an approved `ticket.transition` will at the merge.
  - **`proposal.create` of `focus.change`** needs the arcs permission at propose only or above (`mayProposeFocus`, `internal/proposal/create.go:39`; guard `focus_propose_only`): an agent's token holding `arcs_propose`, `arcs` or `arcs_approve`, a person's membership at propose or edit, or an admin. Below it: 403 `arcs_permission_required`, `needed: propose`, declared on `proposal.create` (gen-api).
  - **The proposal reads as the focus it sets:** "Set PA's focus: Now none; Next PA-1, PA-2; paused none", each section named to five, then counted. It is stale once the focus's version moves (version 0 while none is set). A person at edit (an admin, or a member at edit) may read and approve it (`canApprove`), finds it under Approve (`Owed`), and is named in a deny's `who_can`. `proposal` reads `api`'s body, so it imports no `focus` and the import graph is unchanged.

| Test | Red run | Grade |
|---|---|---|
| `TestValidateProposable` (`registry`, the case added from batch 7a): a proposable operation a token reaches is valid with `human_only`, refused without it, refused when no web session reaches it | 4bd645c2's `registry.go` (`ov-c32-reg.json`, `c32-red-reg.log`): "a proposable operation is a floor write" | Keep (batch 7a's, merges as one) |
| `TestAgentProposesFocus` (`proposal`, both engines; the plan's acceptance test): coord-f at propose only validates, is refused `focus.change` (`scope_missing`) and proposes; coord-1 without an arcs level is refused `needed: propose`; the line; dev (member at edit) sees it under Approve and reads it, ann (no arcs level) neither; lead's changed body `proposal_mismatch`; ann's approval `arcs_permission_required`; dev approves; the row and `focus.changed` name the proposal; a second proposal is stale after a change; `Check` | `ov-c32-noprop` (row and payload without the key): the row's proposal "" and focus replay's check fails, SQLite and PostgreSQL (`c32-red-noprop.log`, `c32-red-noprop-pg.log`); `ov-c32-canapprove` (admins only): dev's `proposal.get` 404; `ov-c32-needs`: dev's Approve row missing; `ov-c32-stale`: not stale; guard `focus_propose_only` off: coord-1's proposal is 201 (both engines); guard `proposal_mismatch` off: lead's changed body is applied (`c32-guardoff-proposal_mismatch.log`) | Keep |
| `TestAgentApprovesFocusOnly` (`proposal`, both engines): edit-1 (`arcs`) is refused approving with `needed: approve`, the proposal pending and the focus unchanged; appr-1 (`arcs_approve`) approves; appr-1 is refused `config.change` with its pending proposal and each other proposable operation with it, `human_only`, and the config is unchanged | guard `proposal_floor` off: edit-1's approval is 200 (`c32-guardoff-proposal_floor.log`, `c32-guardoff-pg-proposal_floor.log`); `ov-c32-level` (`arcs` for `arcs_approve`): the same; `ov-c32-noprop`: focus replay | Keep |
| `TestAgentApprovesOnlyFocusChange` (`proposal`, in-package): for every proposable operation of `api.Specs()` and four approvers that are not a human's web session (agents at edit and approve, edit and propose only, and a person's token holding `arcs_approve`), `agentApproves` holds for `focus.change` with the agent at edit and approve alone | `ov-c32-widen` (the operation's name dropped): ten operations reported (`c32-red-widen.log`); `ov-c32-level`: `focus.change` at edit reported | Keep: it kills the widening mutant, which the end-to-end test cannot with core's checks on, because core refuses an agent every floor operation at stage 2a before the hook. With `floor_op`, `cred_kind` and `access_level` switched off, the hook alone refuses appr-1's `config.change` approval, and under `ov-c32-widen` it is applied (`c32-guardoff-floor3-widen.log`: "config.change: 200"); the loop's other operations then stop on their own validation before the hook (`c32-guardoff-floor3.log`), so no guard case is recorded for it |

The other proposable operations' refusals in `TestAgentApprovesFocusOnly` are core's stage 2a (`human_only` for a token on a floor write), not the hook's. The hook's own refusal of them is held by `TestAgentApprovesOnlyFocusChange`, which reads `api.Specs()`, so `item.update` and `ticket.transition` join it at the merge with phase-2-build. `TestFocusChangeNeedsEdit` keeps a person's edit level and an agent's scopes.

**Checks at 9630238c, before the closing checks.** `go build ./...`, `go vet` of `proposal`, `focus`, `api` and `registry`, `gofmt -l` (empty); gen-api and drift none. SQLite: `proposal`, `focus`, `api`, `registry`, `core`, `needs` ok; `apitest` (`-json`) 49 passed, failing only R220's two. PostgreSQL: the three new tests pass (`c32-new-pg.log`).

**The step's closing checks, at dcf54783** (script `c32-checks.sh`):
- `go build ./...`, `go vet ./...`, `gofmt -l` (empty).
- **The whole Go suite** under `scripts/with-postgres.sh`, so every database test ran on both engines (`-json`, `c32-all.json`): 3,665 passed, 5 skipped (none for want of PostgreSQL but `TestRuntimeRoleCannotEditEvents/sqlite`, a PostgreSQL role test). Five tests failed, none of this step's:
  - `apitest`'s `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` (R220) and `redact`'s `TestRedactionCoverage`, `claim.idle_stop` (R218);
  - `auth`'s `TestFloorPinned`: `me.signins` is on the floor but not in `testdata/floor.json`. Slice 3's (e41e85cc, before the merge); the `slice-3` branch's `floor.json` lists it now;
  - `seed`'s `TestDemoSeedsProjectA`: the demo seed's PA-6 is refused `review_required`, slice 3's `review_by_other`. The `slice-3` branch fixed the seed at d42c6d5e, after the merge.
- **`scripts/guard-check.sh`** of the twenty touched packages with guard cases (`c32-guard.log`): 1,116 cases, every one as expected, part 7's six rows included. With every guard on, eighteen packages pass whole; `apitest` and `redact` fail only the known reds above. Six existing cases are marked `ok*`, failing first on a 500 (`read_detach`, `text_validation`, `code_reissued` twice, `wait_targets` twice), none of this step's.
- gen-api wrote nothing new; drift none.

### R256: B1-G35 to B1-G37

2026-11-05, on the merged tree: B3's merge of `slice-3` (2cdf8cd5) into `arcs-build` at e3775be3. A lane a session limit stopped had left B1-G35's edits uncommitted; this continuation verified them, finished the three and committed each.

**Premise, confirmed at e3775be3.**
- `proposal.create` declares `propose` (`internal/api/register.go:560`), which stage 2a checks before the body names its operation (`internal/core/stages.go`, `preauthorize`).
- A session read only its own actor's proposals (`internal/proposal/read.go`, `listProposals` and `getProposal`), while the hook lets an agent at edit and approve approve `focus.change` (`agentApproves`, `internal/proposal/hook.go`).
- `focus` registered no proposed check (`core.UseProposedCheck`; R158), so a focus proposal met the focus's rules only when approved.
- The merge: `TestAgentApprovesFocusOnly` passed before it (`c32-all.json`) and failed after it. Slice 3's `item.update` is proposable (BAT-65) and not a floor write, so its example's ticket PA-7 was not found before the hook ran.

**Built.**
- **B1-G35** (94ab2928): `registry.ScopedInput` lets an input name the scope its call needs, and core checks that one at stage 2a. `ProposalCreateIn` names `arcs_propose` for `focus.change`, which `arcs` and `arcs_approve` imply, and `propose` for every other operation. The handler's level check (`proposesFocus`) refuses a person below propose only, and an agent with no scope list. `proposerGone` reads the scope the operation needs, so a focus proposer that holds an arcs level alone still stands behind its proposal.
- **B1-G36** (b35d2d8a): `proposal.list` and `proposal.get` read a session's proposals through `sessionReads`. That is its actor's own proposals, and, for an agent at edit and approve, the `focus.change` proposals in workspaces it is a member of. The predicate `approvesFocus` is the hook's own.
- **B1-G37** (efcfc60a): `focus` registers its proposed check, the focus's rules run against the focus now. `proposal.create` declares `focus_invalid` and refuses a focus that `focus.change` would refuse, with the same violations, each field under `body.`.
- The merge (09fc6e54): the test names an item that appr-1 owns, so `item.update` reaches the hook, which refuses it `human_only`.

**Tests, each red on both engines without its change.**

| Test | Grade | Red run |
|---|---|---|
| `TestFocusProposerNeedsNoPropose`: coord-a, at `arcs_propose` without `propose`, proposes a focus, and dev approves it; its `config.change` proposal is `scope_missing`, naming `propose` | keep | Stage 2a's change reverted: `scope_missing` naming `propose`, want 201 (`c34-g35-red.log`) |
| `TestAgentProposesFocus`, changed: coord-1, with `propose` and no arcs level, is `scope_missing` naming `arcs_propose` | keep | The same run: `arcs_permission_required`, want `scope_missing` |
| `TestProposesFocusLevel`: the handler's level check, ten cases | keep | Guard `focus_propose_only` off fails it |
| `TestFocusApproverReads`: appr-1 lists and reads coord-f's focus proposal, and only that one; its `config.change` proposal is 404. edit-1 reads neither, and coord-f lists both | keep | Before the change: appr-1 lists none, and `proposal.get` is 404 (`c34-g36-red.log`) |
| `TestFocusProposalChecked`: a focus proposal that lists an arc twice and names an unknown arc is `focus_invalid`, with `focus.change`'s violations, and nothing is stored | keep | Before the change: 201, stored (`c34-g37-red.log`) |
| `TestAgentApprovesFocusOnly`, changed for the merge | keep | The merged tree: 404 `not_found`, want `human_only` (`c33-g35-green.log`) |

Guard cases: `focus_propose_only` now runs on `TestProposesFocusLevel` (engine none). Stage 2a refuses coord-1 before the handler's check, so the API test no longer reaches that check. `propose_scope` covers `TestFocusProposerNeedsNoPropose`, and `proposed_rules` covers `TestFocusProposalChecked`.

**Checks at efcfc60a** (script `c34-checks.sh`):
- `go build ./...`, `go vet ./...` (clean) and `gofmt -l` (empty).
- `proposal`, `focus`, `core` and `api` under `scripts/with-postgres.sh`: 124 tests passed, none failed or skipped; 80 of them ran on both engines.
- `scripts/guard-check.sh` of `proposal` and `focus`: 69 cases, every one as expected. The two marked ok\*, `code_reissued` on `TestCollectAfterReissue`, were marked so before (`c32-guard.log`).
- gen-api and drift: none.

**Left open.** `proposal.withdraw` and `proposal.collect` still need `propose`, so a proposer at an arcs level alone cannot withdraw its focus proposal. R256 names `proposal.create` alone. The digest's Approve rows stay a person's.

### R257 to R264: B1's server items from 51034dc2

2026-11-05 and 2026-11-06, on `arcs-build` from 51034dc2 to 6d6ad3f2. R257's first two items (b182df37, 0c4e25b9) come just before 51034dc2 and are recorded here with the rest of that ruling. Each log named below is in B1's scratch directory.

**Built.**
- **R257, withdraw's scope** (b182df37): `proposal.withdraw` and `proposal.collect` need the scope their proposal's create needed (`api.ProposalScope`: `arcs_propose` for `focus.change`, else `propose`), checked in Load once the proposal is read (`needCreateScope`). `proposal.collect` declares `invalid_reference`.
- **R257, the owed focus proposals** (0c4e25b9, c052eb43): `proposal.Owed` lists the `focus.change` proposals that an agent whose live connection holds `arcs_approve` may approve. The digest's owed rows read it, and the import graph allows `digest` to import `proposal`.
- **R257 G1** (51034dc2): `auth.session`'s and `auth.login`'s memberships carry the person's arcs level there, an admin's `edit`.
- **R257 G3** (cf16390f): `focus.get` carries `history`, the focus's last three versions, newest first.
- **R258's reds** (d5695468): `TestPauseNotifiesHolders` and `TestSendBackNotifiesHolders` claim with `move_to` an active state, and `TestEveryTextFieldRefusesAbsolutePath`'s agent holds `arcs_propose`. `ticket.Unheld` leaves paused work out, with its test.
- **The history in sentences** (d10970d1): each version's change in sentences, as arcs.html's Focus versions words it, cut within 120 bytes. `api.FocusVersion` names the proposal whose approval wrote the version, and its proposer.
- **A pause's holds** (cc2521f5): `focus.changed` records, for each new pause, the open smaller arcs it holds (at most 20, `MaxHolds`), and the history says "PA-30 paused, with Hold, holding PA-36 and PA-37".
- **R259, B2-G13** (f825dfd5): `proposal.create` accepts a person's web session for `focus.change`, at the arcs permission's propose only level, and refuses it for any other operation with stage 1's `access_required` (guard `web_proposes_focus_only`). A person's focus proposal stands while their membership is at propose only or above.
- **R259, B3-G7** (19bea517): `Carried`'s `exception_not_inside` warnings are one per paused arc, at `paused[i].except`, with the arc, the count and the first five keys. `focus.get` is cut to 8 KB and sets `truncated`: the warnings go from the last, counted in `warnings_more`, then the history from the oldest.
- **R260 with R262** (37d04661): migration 11102 marks a workspace that holds tickets of type `arc`, whose config's types name `arc`, and that has no `arc_type` (table `arc_type_upgrade`, in the store's unversioned list). At start, before serving, the system-only `arc_type.upgrade` gives each marked workspace the first free name of `arc-2`, `arc-3` and so on, writes its `config.changed` through `workspace.WriteConfig`, the one writer that `config.change` also calls, and clears the mark, in one transaction.
- **R262 with R264** (6d6ad3f2): a person reads their own focus proposal on the web in any state, through `proposal.get` and `proposal.list` (`webReads`, `ownWebFocus`), and withdraws it while it is open. `proposal.withdraw` accepts a web session for that alone. For a proposal of any other operation it refuses the web session with `access_required`, "proposal.withdraw does not accept a web session." (the same guard). Deny is unchanged: `mayReadAndDeny` decides it.

**Deviations that R264 lets stand.**
- D1, the narrower mark: migration 11102 also needs the config's types to name `arc`. A database already at 11100 or 11101 that holds real arcs under the default name keeps them as they are.
- D2, three edits outside the brief, each forced by a test that guards the whole build: `app.go` wires the config writer into `focus`, which may not import `workspace`; `httpapi` mounts the system operation's types; and `TestSystemSpecs` lists it.
- D3: `focus.validate` keeps one problem per exception, so a refusal points at each one. Only `Carried`'s warnings are grouped, and `validate_test.go:49` stays as it is.

**The start's `config.changed`, as checked.** `TestUpgradeFromSlice3World` expects one `config.changed` by the system for AT and no mark left, then runs `World.Check` and `World.Audit` on the upgraded world: the config replay (the stored config equals the last `config.changed`) and the audit pass. No test reads that event in the feed, the digest or the notices.

**Gap for the review (R262): a person's proposal of any other operation reads as proposer gone.** `proposerGone` (`internal/proposal/what.go`) gives a person's proposal a path of its own only for `focus.change` (line 432: the membership's arcs level). Every other operation reaches line 445, where `liveConnectionHolds` looks for a live connection of the proposer's. A person holds personal tokens, never connections, so `held` is false and line 446 returns proposer gone. No person makes such a proposal today: a personal token's scopes are `read`, `write`, `decide` and `attach` (`TokenCreateIn`, `internal/api/connection.go`), never `propose`, and the web refuses every operation but `focus.change`. Found, not fixed.

**Tests, each red without its change.**

| Test | Grade | Red run |
|---|---|---|
| `TestFocusProposerWithdraws` (`proposal`): coord-a, at `arcs_propose` alone, withdraws its focus proposal; impl-1 is `scope_missing` naming `arcs_propose` | keep | Load's scope check reverted (`c35-i3-red.log`) |
| `TestFocusApproverOwed` (`proposal`): appr-1 finds the focus proposals it may approve under Approve, in `needs.get` and in its digest's owed rows | keep | `Owed` without focus proposals (`c35-i4-red-owed.log`); the digest's owed without `Owed` (`c35-i4-red-digest.log`) |
| `TestSessionCarriesArcsLevel` (`identity`) | keep | No arcs level on the membership (`c35-i1-red.log`) |
| `TestFocusGetHistory` (`focus`) | keep | No history (`c35-i2-red.log`); the lines before the sentences (`c36-i2-red.log`) |
| `TestChangeLine` (`focus`): the sentences; holds, runs on and a second pause; a re-rank ignores holds | keep | Does not build against the field-name `ChangeLine` (`c36-i2-red-changeline.log`); holds left out (`c37-holds-red.log`) |
| `TestAgentProposesFocus`, its history checks (`proposal`) | keep | The proposal left out of the history (`c36-proposal-red.log`) |
| `TestPauseNotifiesHolders`, `TestSendBackNotifiesHolders`, `TestEveryTextFieldRefusesAbsolutePath`, changed (R258) | keep | The tests at their parent: six failures, both engines (`c36-r258-red.log`) |
| `TestUnheldLeavesOutPaused` (`ticket`) | keep | `Unheld` given no paused work to leave out (`c36-unheld-red.log`) |
| `TestPauseRecordsHolds` (`focus`) | keep | Holds nil in Apply (`c37-holds-red.log`) |
| `TestPersonProposesFocusOnWeb` (`proposal`) | keep | bo refused `access_required`, not `arcs_permission_required` (`c38-g13-red.log`); the person's path off in `proposerGone` (`c38-g13-gone-red.log`) |
| `TestCarriedGroupsExceptions`, `TestFitGet` (`focus`) | keep | One warning per exception and no cut (`c39-g7-red.log`) |
| `TestUpgradeFromSlice3World` (`apitest`), its skip and `checksOwingRuling9` removed | keep | No migration (`c40-r260-red-before.log`); the start's upgrade off: no `config.changed`, one mark left (`c40-r260-red.log`) |
| `TestPersonWithdrawsFocusOnWeb` (`proposal`): ann reads, lists and withdraws her own focus proposal on the web; another's she neither reads nor withdraws (`not_raiser`); an agent's `config.change` is `access_required`; her deny is refused; withdrawn and approved stay readable and `request_closed` | keep | ann's get of her own proposal 404, both engines (`c41-r262-red.log`); guard `web_proposes_focus_only` off |

**Checks.**
- At cf16390f: `go vet ./...` clean; `proposal`, `focus`, `core`, `api`, `digest`, `needs` and `app` on both engines, 174 passed and 1 skipped (`needs`' `TestNeedsPartTimes`); `identity`, 137 passed.
- At d10970d1: `focus` 16, `proposal` 33 and `ticket` 131 passed, 1 skipped, both engines. At cc2521f5: `focus` 17 and `ticket` 131 passed, 1 skipped (`-timeout 40m` under load).
- At f825dfd5: `proposal` and `api`, 54 passed, both engines. At 19bea517: `focus` whole, `TestFocusCarriedWarnings` and `TestArcGoldenSizes`, both engines; gen-api.
- At 37d04661: `store/migrations`, `focus`, `store`, `cli`, `workspace` and `app` on both engines, 194 passed; `api`'s two failures were D2's two edits, made in that commit. At 6d6ad3f2: `proposal` and `api`, 55 passed, both engines; gen-api with the change.
- At 6d6ad3f2 (script `c41-checks.sh`): `go build ./...`, `go vet ./...` clean and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift.
- `scripts/guard-check.sh` of every package B1 changed from 51034dc2: `proposal`, `focus`, `api`, `workspace`, `store`, `ticket`, `app`, `check`, `identity`, `httpapi` and `apitest`. Each package's tests pass with every guard on, no PostgreSQL subtest skipped, and all 705 cases are as expected, `web_proposes_focus_only` on both its tests. The four marked ok\* are `code_reissued` on `TestCollectAfterReissue` and `request_single_use` on `TestRequestCodeSingleUse`, each on both engines, as in earlier runs.
- `apitest`, `httpapi`, `ticket` and `wait` on both engines with `-timeout 40m`: 216 tests passed and 1 skipped (`ticket`'s `TestReadyAtScale`), none failed. Their engine subtests: 191 passed on SQLite and 192 on PostgreSQL; `TestRuntimeRoleCannotEditEvents` runs on PostgreSQL alone.
- `tools/namescan` whole: `TestNoHistoryNotes` passes. `TestAllowlistCoversTextFields` failed at 37d04661 on `ArcTypeUpgradeIn.?ws` (`c41-namescan-red.log`). b019a384 lists it as never stored, as `server.restart`'s is, and the package passes.

### brief-cont42: `ticket.list`'s `arc`, B2-G22, and an arc's feed

2026-11-06, on `arcs-build` at c1dab47c and e86745d3. Each log named below is in B1's scratch directory.

**Premise, confirmed at ceb2d840.**
- `ticket.list`'s `arc` is meant to list an arc's tickets: plan section 2 says `arc=PA-20` lists "the tickets whose nearest arc it is", and the parameter's doc says "Only the tickets whose nearest arc is this one" (`internal/api/ticket.go:143`). It was not built. `listTickets` refused it 500 `internal`, "ticket.list's arc is declared, but not built yet" (`notBuilt`, `internal/ticket/arcs.go:331`; R173, fail closed), and `TestArcsParametersRefusedUntilBuilt` pinned that. The arc page's empty Plan and tickets was that 500 as the page read it (inferred).
- `ArcBlockedChild` carried `key` and `owed_by` alone (`internal/api/focus.go:204`). A decision wait stores no `owed_by`, and its target is the decision's id (`internal/decision/raise.go:641`), so a child waiting on a decision showed that id, `d_…`, as `owed_by` (the red run below). The rollup at its largest was 684 of its 800 bytes. A 30-character decision key beside a 40-character `owed_by` on five rows comes to 904.

**Built.**
- **`arc`** (c1dab47c): `arcFilter` reads the workspace's `ArcTree` once. It lists the tickets whose parent is the arc, or a ticket with children whose nearest arc is the arc (`ArcTree.Holders`). An arc inside it is listed, and that arc's own tickets list under it alone. A key that is no arc of the workspace lists nothing, as `parent` does for a key it cannot read: a ticket that is no arc, no ticket, or another workspace's key. The cursor's print keeps `arc` when it is sent. `notBuilt` and its test are gone, since `arc` was the last arcs parameter refused as not built. The operation's summary is unchanged: the parameter's doc already says what it filters.
- **B2-G22** (e86745d3): `ArcBlockedChild.decision` is the key of the decision the child waits on. Each row shows one wait:
  - the child's oldest open decision wait, even past an older wait on a person, with `owed_by` empty;
  - else who owes its oldest open wait, as before.
- One or the other keeps the rollup at its largest within 800 bytes: 684 with `owed_by` rows, 704 with decision rows. `owed_by` stays a required string. Leaving it out instead made it optional in the schema, which broke the web typecheck at `web/src/lib/arcPage.ts:111` (B2's). gen-api runs with the change, and the web's `tsc` is clean.
- **An arc's feed** (the brief's item 3): not changed. Recorded as B1-G38 under "Plan gaps for the coordinator".

| Test | Red run | Grade |
|---|---|---|
| `TestListByArc` (new, `ticket`): an arc's children, a child's child through a ticket that is no arc, and an arc inside it listed, that arc's ticket not; paged two at a time; the arc inside it; `parent` beside it; with `type`; a ticket that is no arc, no ticket, another workspace's key | Before the change: "ticket.list: 500 … ticket.list's arc is declared, but not built yet", both engines (`c42-arclist-red.log`) | Keep |
| `TestRollupBlockedByDecision` (new, `ticket`): a child owed by dev-1; one with an older wait on dev-1 and a later decision wait; one waiting on a decision alone | With the field declared and `rollupWaits` unchanged: "PA-3 OwedBy:dev-1 …, PA-4 OwedBy:d_01M6QGVJ… Decision:", both engines (`c42-g22-red.log`) | Keep |
| `TestRollupBudget` (changed): the largest rollup with decision rows too | A size bound, not a behaviour: 704 bytes against 800 | Keep |
| `TestArcsParametersRefusedUntilBuilt` | Its last case was `arc`, now built | Deleted |

**Checks.**
At e86745d3 (script `c42-checks.sh`):
- `go build ./...` and `go vet ./...` clean, and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift.
- `scripts/guard-check.sh` of the packages changed, `ticket` and `api`: 186 cases, every one as expected (`c42-guard.log`).
- `apitest`, `httpapi` and `ticket` on both engines with `-timeout 40m`: 193 tests passed and 1 skipped (`ticket`'s `TestReadyAtScale`), none failed (`c42-suites.json`). Their engine subtests: 168 passed on SQLite and 169 on PostgreSQL.
- The web's `tsc -p tsconfig.json` after gen-api: clean (`c42-tsc.log`).

### brief-cont43: what a blocked child waits on

2026-11-06, on `arcs-build` at e48ab498 and 5d6efbab. Each log named below is in B1's scratch directory.

**Premise, confirmed at 68c0a72f.**
- In the e2e arcs world, lead adds a wait on "Gift card terms page" to "Gift card emails" (`web/e2e/support/arcs.ts:114`). `wait.add` stores a ticket wait's `owed_by` as the one who asked (`internal/wait/handlers.go:208`). The rollup read `COALESCE(a.handle, w.owed_by, w.target)` with a join to the actor `owed_by` names (`internal/ticket/rollup.go:197`), so the row read "lead". It also counted the wait as one on a person (the actor is human), so the hill went uphill on it.
- An approval wait stores no `owed_by` unless the arcs approvers approve its state (`internal/wait/add.go:510-516`). The same `COALESCE` fell to the wait's target, the state's name, so a child in `awaiting-approval` read `owed_by: "awaiting-approval"`. `wait.list` names who owes it from the approving edges (`approvalParty`, `internal/wait/owing.go:338`): `any_human`, or `role:<label>` of the first role they allow.

**Built** (e48ab498).
- A ticket wait's row reads the key of the ticket it waits on as `owed_by`, never the one who asked. It holds no person, so it no longer makes the hill uphill. The web's hill reason already reads a ticket key there as holding no one (`web/src/lib/arcPage.ts:159`).
- An approval wait with no stored party reads who approves from the child's own workflow, as `wait.list` names it: `any_human`, or `role:<label>`. One the arcs approvers approve reads `arcs_approvers`, as stored. Its hill is unchanged: an approval wait still does not count as a wait on a person.
- Every other wait reads as before.
- `ArcBlockedChild.owed_by`'s doc names what it holds; gen-api runs with the change, and the web's `tsc` is clean (`c43-tsc.log`).
- The rollup at its largest is unchanged, 684 bytes with `owed_by` rows and 704 with decision rows, of 800. A ticket key is at most 29 characters, and a party is cut to 40, as before (`TestRollupBudget`).
- The rollup and `wait.list` now differ on a ticket wait by design. `wait.list` says the waited-on ticket's assignees owe it, or the one who asked when it has none (`resolve`, `internal/wait/owing.go:426`). The rollup names the ticket and no person.

**The coordinator's note: a decision holds the arc uphill** (5d6efbab).
- With e48ab498, spec 154's building test went red on desktop and phone. The e2e Building arc is held by an open decision, PA-D1, and its hill read "Nothing waits on a person: only building is left." `arc-building.html` draws that arc uphill.
- The cause: the rollup counted a wait on a person only when the wait's stored party was a human actor. A decision wait stores none, and the decision is not "about" the ticket it blocks, so `rollupAsks` did not count it either. Before e48ab498 the arc was uphill only because lead's ticket wait counted as one on lead.
- Now an open child waiting on an open decision counts as waiting on a person, its addressee: a handle, a role or any human. That is the hill doc's "a pending decision". A ticket wait still holds no person, and an approval wait counts as before.
- The arc page's "waits on you" for a decision that asks the viewer is the web's, through the row's `decision` key (`waitsOnMe`, `web/src/lib/arcPage.ts:74`). No server change was needed for it.
- Spec 154 after the change (`npm run build`, then `--project desktop --project phone --workers=2`; `c43-spec154.log`): the building test passes on desktop and phone, and so does checking and done. Plan review passes on desktop but fails on phone, at B2's uncommitted foot-room check (`web/e2e/154-arc-page.spec.ts:66-67`, 1132 against 721). That is B2's layout work in progress, not the rollup. A first run failed plan review on desktop with a trace file's ENOENT, because B2's concurrent run shared `test-results`. The second run wrote to B1's own output directory.

| Test | Red run | Grade |
|---|---|---|
| `TestRollupBlockedByDecision` (changed): a child waiting on an open decision alone, before the waits on dev-1, makes the arc uphill | At e48ab498: "PA-4 waiting on PA-D1 alone: … hill downhill", both engines (`c43-dechill-red.log`); green `c43-dechill-green.log` | Keep |
| `TestRollupNamesWhatItWaitsOn` (new, `ticket`): a child waiting on another ticket reads that key, and the hill stays downhill; a child in `awaiting-approval`, whose approving edges allow `owner`, reads `role:owner`, as `wait.list` names its wait | With `rollupWaits` as at 68c0a72f: "blocked [{Key:PA-3 OwedBy:lead}], hill uphill" and "{Key:PA-4 OwedBy:awaiting-approval}", both engines (`c43-waits-red.log`); green `c43-waits-green.log` | Keep |

**Checks.**
At 5d6efbab (script `c43-checks.sh`; a first run at e48ab498 was stopped after its guard-check, once the coordinator's note came):
- `go build ./...` and `go vet ./...` clean, and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift.
- `scripts/guard-check.sh` of `ticket`: 182 cases, every one as expected (`c43-guard.log`).
- `apitest`, `httpapi` and `ticket` on both engines with `-timeout 40m`: 194 tests passed and 1 skipped (`ticket`'s `TestReadyAtScale`), none failed (`c43-suites.json`). Their engine subtests: 169 passed on SQLite and 170 on PostgreSQL.
- The web's `tsc -p tsconfig.json` after gen-api at e48ab498: clean (`c43-tsc.log`). 5d6efbab changes no contract.

**Found, not fixed.** A question wait stores no `owed_by` either, so its rollup row still reads its target, the question entry's id, through the last fallback. Recorded as B1-G39, and built under brief-cont44.

### brief-cont44: whom a question wait asks (B1-G39)

2026-11-06, on `arcs-build` at b6145935. Each log named below is in B1's scratch directory.

**Premise, confirmed at c3a85141.** `wait.add` stores no `owed_by` for a question wait (`internal/wait/handlers.go:214-234`). The rollup read `COALESCE(a.handle, w.owed_by, '')` and fell to the wait's target, the question's entry id (`internal/ticket/rollup.go:246`). Its actor kind was empty, so it never counted as a wait on a person. Whom a question asks is its entry's `addressee`: a handle, `role:<label>` or `any_human` (`owingQuestion`, `internal/entry/wait.go:67`).

**Built** (b6145935).
- A question wait's row reads whom the question asks, as `wait.list` names who owes it: the handle, `role:<label>` or `any_human`, cut to 40 characters like any party.
- It counts as a wait on a person, for the hill, when it asks a human's handle, any human, or a role a person holds: a human member, neither disabled nor a viewer, who holds the role. The roles are read in one query after the rows, and only when a question to a role is open and nothing else has made the arc uphill.
- A question to an agent, or to a role only agents hold, holds no person.
- This differs from `blocked_on=human`, which counts no question to a role (`owingQuestion`). The hill asks whether a person is needed; a role a person holds may need one.
- A child's own open question still makes its arc uphill whomever it asks (`rollupAsks`), as before.
- `ArcBlockedChild.owed_by`'s doc names whom the question asks; gen-api ran with it, and the web's `tsc` is clean (`c44-tsc.log`).
- The rollup at its largest is unchanged, 684 bytes with `owed_by` rows and 704 with decision rows, of 800 (`TestRollupBudget`): a question's party is cut to 40 characters as every party is.

| Test | Red run | Grade |
|---|---|---|
| `TestRollupNamesWhomAQuestionAsks` (new, `ticket`): five arcs, each with a child waiting on a question on a ticket outside it, to `impl-1` (an agent), `role:implementer` (held by the agent alone), `dev-1`, `role:owner` (lead's) and `any_human`; each row reads the addressee, and the hill is downhill for the first two and uphill for the rest | With `rollupWaits` as at c3a85141: each row read the entry's id ("OwedBy:e_01M6QYDF0XT2J7QZS15PW4CA0Z"), and the three to people read downhill, both engines (`c44-question-red.log`); green with `TestRollup` and `TestArc` (`c44-question-green.log`). A mutant counting every role question as a person failed it at `role:implementer` (`c44-mutant-anyrole.log`) | Keep |

**Checks.**
At b6145935 (script `c44-checks.sh`):
- `go build ./...` and `go vet ./...` clean, and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift (`c44-drift.log`).
- `scripts/guard-check.sh` of `ticket`: 182 cases, every one as expected (`c44-guard.log`).
- `ticket` on both engines with `-timeout 40m`: 134 tests passed and 1 skipped (`TestReadyAtScale`), none failed (`c44-suites.json`). Their engine subtests: 120 passed on SQLite and 120 on PostgreSQL.
- The web's `tsc -p tsconfig.json` after gen-api: clean (`c44-tsc.log`).
- Spec 154 after `npm run build` (`--project desktop --project phone`, its own `--output` directory, `c44-pw-results`): 6 passed of 6, plan review, building, and checking and done on each (`c44-spec154.log`).

### brief-cont45: `connection.add_workspace` at an arcs level (B2-G28)

2026-11-06, on `arcs-build` at 171afea0. Each log named below is in B1's scratch directory.

**Premise, confirmed at 502e22b9.** `connection.add_workspace`'s confirm took decide, propose and provision (`internal/api/connection.go:274`, `ConnectionAddWorkspaceBody`), so an arcs level there was refused 400. Its rules confirm every power the connection holds (`unconfirmed`, `internal/identity/addworkspace.go:107`), and `powers` lists the three arcs levels (`internal/identity/connection.go:194`), so leaving the level out was refused 422. A connection at a level could not be extended. `connection.add` and `update_batch` take the levels in confirm (`connection.go:26`, `:242`).

**Built** (171afea0).
- `connection.add_workspace`'s confirm takes `arcs_propose`, `arcs` and `arcs_approve`, and its doc says the arcs level is among the powers listed. Without it the request is refused 422 `confirmation_required`, naming the level in `needed`.
- The level then applies in the new workspace. `connection.add` and `connection.update` let only an admin of every workspace give a level, operators included (`arcsAdmin`, guard `arcs_grant_admin`), as plan section 4 has it: an admin gives or removes the arcs permission. `add_workspace` let an operator who is not the workspace's admin extend, which became a way round that once confirm took the levels: with the enum alone, lead, an operator and not AT's admin, gave `arcs` in AT (`c45-red-enumonly.log`). Its operator branch now runs `arcsAdmin` for the new workspace and is refused 403 `access_required`. An admin of the workspace was already the only other person allowed, so nothing changes for them.
- gen-api ran; `confirm`'s type in `web/src/api/schema.d.ts` takes the three levels, and the web's `tsc` is clean (`c45-tsc.log`).
- With it, Add agent's extension needs no cast and spec 159's extend test no `test.fixme`; B2 dropped both at c8b39b55.

| Test | Red run | Grade |
|---|---|---|
| `TestAddWorkspaceAtAnArcsLevel` (new, `identity`): coord-1's connection at `arcs` on PA; ann, admin of PA and AT, is refused 422 naming `arcs` without it; lead, an operator not AT's admin, is refused 403; ann extends it with `arcs` confirmed, and it holds AT and PA, with its scopes unchanged | At 502e22b9 with the test alone: 400 `validation_failed` on `confirm[0]` for lead and ann, both engines (`c45-red-base.log`). With the enum fix and no `arcsAdmin`: lead's extension 200, then ann's 409, both engines (`c45-red-enumonly.log`). Green with `TestAddWorkspace` and `TestArcsPermission`, 18 PASS lines (`c45-green.log`). The 422 row passed at 502e22b9 too: the server already confirmed the levels | Keep |

Guard cases: `TestAddWorkspaceAtAnArcsLevel` fails with `arcs_grant_admin` off and with `connection_confirm` off, on each engine (`internal/identity/guardcases.txt`).

**Checks.**
At 171afea0 (script `c45-checks.sh`):
- `go build ./...` and `go vet ./...` clean, and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift (`c45-drift.log`).
- `scripts/guard-check.sh` of `api` and `identity`: 244 cases, every one as expected, the four new ones among them (`c45-guard.log`). Two are marked `ok*`, `request_single_use`'s `TestRequestCodeSingleUse` on each engine, as before this change.
- `api`, `identity` and `apitest` on both engines with `-timeout 40m`, none failed (`c45-suites.json`): `api` 20 tests passed, `identity` 138 and `apitest` 31. Their engine subtests: `api` 2 and 2, `identity` 137 on SQLite and 137 on PostgreSQL, `apitest` 28 and 29, with `TestRuntimeRoleCannotEditEvents` skipped on SQLite (a PostgreSQL role).
- The web's `tsc -p tsconfig.json` after gen-api: clean (`c45-tsc.log`).
- Recorded at f966031f: the commits since 171afea0 touch `web/` and this document alone, so these checks stand.

**For the coordinator.** brief-cont45 asked for the enum alone; the `arcsAdmin` call narrows who may extend a connection at a level. The API reference's row for `connection.add_workspace` (`docs/phase-1/api-reference.md:105`) says an operator may, and names no arcs rule, as it names none for `connection.add`; it is unchanged here. Add agent's extension of such a connection by an operator who is not the workspace's admin now meets the 403; spec 159 extends as the workspace's admin.

### brief-cont48: who_can names a workspace's admins to an operator (R276, B2-G29)

2026-11-06, on `arcs-build` at 41d0a24a. Each log named below is in B1's scratch directory.

**Premise, confirmed at bc14cbdb.** `Engine.WhoCan` named actors only when the caller was a member of the query's workspace, or the system (`internal/core/cmd.go:551-556`; the brief's `:486` is `WhoCanQuery`). `arcsAdmin` asks for that workspace's admins in a web session (`internal/identity/connection.go:246`), so lead, an operator who created AT for ann, was refused a connection at an arcs level there with `who_can.actors` empty, on `connection.add_workspace` and on `connection.add` alike.

**Built** (41d0a24a).
- A human operator who is not a member of the workspace learns its admins who pass the rule, by handle, whatever the operator's credential, as a member does; anyone else outside it still learns no names. Guard `whocan_operator_admins`: off, the operator learns every member who passes, an agent included.
- Nothing else widens: `who_can` is a refusal's field alone, and `member.list` keeps its rule (membership).
- The API reference's error section (`docs/phase-1/api-reference.md:315`), `problem.WhoCan`'s comment and `WhoCanQuery.Workspace`'s say the rule. No contract moved: the OpenAPI document carries none of these comments (drift below).

| Test | Red run | Grade |
|---|---|---|
| `TestWhoCanOperatorNamesAdmins` (new, `core`): lead, an operator, leaves PB, whose admin is adm and whose agent is impl. To lead, in a web session or a session token, `who_can` names adm alone, for any rule and for `arcsAdmin`'s; a rule no admin passes names nobody; adm, a member, learns adm and impl; dev, outside PB and no operator, nobody | At bc14cbdb with the test alone: the three operator cases name nobody, both engines (`c48-red-core.log`). With `whocan_operator_admins` off: adm and impl, and impl for an agent's rule, both engines (`c48-guardoff-core.log`) | Keep |
| `TestOperatorLearnsArcsAdmins` (new, `identity`): lead creates AT for ann; extending coord-1's connection at `arcs` into AT, and adding one there at `arcs`, are each refused 403 `access_required` with `who_can.actors` [ann] | At bc14cbdb with the test alone: `actors []` on both refusals, both engines (`c48-red-identity.log`). Green with `TestArcsPermissionAdminOnly`, `TestAddWorkspace*` and core's `TestFloorOpsRefuseTokens` (`c48-green-core.log`, `c48-green-identity.log`) | Keep |

Guard cases: `TestWhoCanOperatorNamesAdmins` fails with `whocan_operator_admins` off, on each engine (`internal/core/guardcases.txt`).

**Checks.**
At 41d0a24a (script `c48-checks.sh`):
- `go build ./...` and `go vet ./...` clean, and `gofmt -l` empty; `scripts/check-api-drift.sh`, no drift (`c48-drift.log`), so no gen-api and no web `tsc` were owed.
- `scripts/guard-check.sh` of `core` and `identity`: 336 cases, every one as expected, the two new ones among them (`c48-guard.log`). Five are marked `ok*`, failing first on a 500 or a panic: `read_detach` on each engine, `text_validation` on PostgreSQL and `request_single_use` on each engine, guards this change does not touch (`read_detach` on SQLite, `text_validation` and `request_single_use` were marked so at c32 and c45).
- `core`, `identity`, `workspace` and `apitest` on both engines with `-timeout 40m`, none failed (`c48-suites.json`): `core` 60 tests passed, `identity` 139, `workspace` 34 and `apitest` 31. Their engine subtests: `core` 47 and 47, `identity` 138 and 138, `workspace` 31 and 31, `apitest` 28 on SQLite and 29 on PostgreSQL, with `TestRuntimeRoleCannotEditEvents` skipped on SQLite (a PostgreSQL role).

**For the coordinator.**
- Spec 159 runs against the server: with 41d0a24a an operator outside ATLAS is told "Ask ada, Atlas's admin, to add plan-1.", and B2's c22eaf1e expects that, outside ATLAS and as a member alike. The commits between 41d0a24a and this record touch `web/` and this document alone, so the checks above stand.
- The operator learns the admins on any of their credentials, a token included, as a member does. Naming the operators themselves stays a web session's alone (`whocan_operators`), a different rule, unchanged.

### The plan's parts: built or owed

B1's row of plan section 10, and the brief's list of it, at 9630238c.

| Part | State | Where recorded |
|---|---|---|
| The compiling contract: specs, types, codes, fail-closed hooks, migrations and pins, section 5's measurements | Built | "Commits", the contract's rows |
| The focus: `focus.get`, `focus.change`, `focus.validate`, `Validate`, `Where`, the release, capacity, pauses and their exceptions; section 3's four checks | Built | Parts 1a, 1b, 3c, 3d; R218; R252; R255 |
| The arc type and its moves on `ticket.transition`, with their refusals; the place in one command; the moves back; the approval wait | Built | "The arc type" to "BAT-D14" |
| The arcs permission on memberships and connections, an agent's four levels, ordered | Built | Parts 2a, 2b; R220 |
| `claim.take` and `claim.takeover`'s arc refusals through `UseArcLimits`; the ready list's focus order | Built | Parts 3a, 3b; R227 to R236 |
| `NearestArc` | Built | Part 1b |
| The notices (pause, send-back), the rollup, an arc's no-gos and a child's arc block | Built | Parts 4a to 4d; R237 to R245 |
| The digest's arc parts and focus line | Built | Part 5; R255 |
| The CLI and client | Built: the generated tables carry every arcs operation; the digest's words print the focus line | Part 6 |
| The proposal path | Built, B1-G35 to B1-G37 as R256 rules them | Part 7; R256 |
| Plan section 7's acceptance walks `TestArcIdeaToDone` and `TestPauseHoldsWork` | Owed: not built on this branch. `TestArcWalkVerifies` walks an arc through its workflow, and `TestAtLeastReserves` and `TestAgentProposesFocus` are built | Not B1's row by name: section 7's tests, beside B3's integration run |
| Golden sizes, the soak, the upgrade test from slice 3's world, the demo | Owed by B3 (plan section 10) | — |
| The pages and Playwright specs | Owed by B2 | — |

### Plan gaps for the coordinator

- B1-G38, found on the brief of cont42 (item 3, from the arc page's build): an arc's feed carries no event on its tickets. A child's events name only the child in `ticket_ids` (`internal/ticket/create.go:194`, `internal/ticket/transition.go:380`, and so for every event on a ticket). `feed.list`'s `ticket` matches an event's object or its `ticket_ids` (`internal/feed/filter.go:191`), so the feed filtered to an arc never moves for a child's event. The arc page reads the workspace's feed instead and keeps the events on the arc or its tickets (`touchesArc`, 72234a30). Not changed: the brief leaves the feed as it is. Options for the review:
  - keep it, with the page filtering the workspace's feed;
  - name the nearest arc in a child's events' `ticket_ids`. The bell (`internal/needs/notify.go`), the notices (`internal/notice/notice.go`) and the event checks read `ticket_ids` too, so each would see a child's events as the arc's;
  - a feed filter for an arc's tickets, matching what `ticket.list`'s `arc` lists.
- B1-G35, ruled by R256 and built (section "R256: B1-G35 to B1-G37"): `proposal.create` alone reads its operation's scope at stage 2a, the third option below. Found building part 7: `proposal.create`'s scope. Plan section 2 says a focus proposal needs the arcs permission at propose only or above, "not `propose`", and the demo's step 1 gives coord-1 `arcs_propose` alone. Built: the arcs level is checked (`mayProposeFocus`), but `proposal.create` keeps the `propose` scope, which core checks at stage 2a before the body names its operation (`internal/api/register.go:553`), as phase-2-build has it. So a focus proposer holds `propose` and an arcs level, and an agent with `arcs_propose` alone is refused `scope_missing` naming `propose`. `proposal.withdraw` and `proposal.collect` need `propose` too, and a proposal's proposer is gone once it holds no live connection with `propose` (`proposerGone`). Options:
  - keep it: a focus proposer holds `propose` too, and the plan's line and the demo's step 1 say so;
  - `proposal.create`, `proposal.withdraw` and `proposal.collect` take a lower scope at stage 2a, and the handler asks `propose` for every other operation through `NeedScope` (recorded as stage 2a's), and an arcs level for `focus.change`, with `proposerGone` reading the same. A token without `propose` then learns whether the workspace exists before its refusal, and the contract's scope for the three changes;
  - a registry field naming the scope an operation's body needs instead, read by core at stage 2a.
- B1-G36, ruled by R256 and built: `proposal.list` and `proposal.get`; the digest's Approve rows stay a person's. Found building part 7: who finds a focus proposal waiting. An agent at edit and approve may approve one (R218), but a session reads only its own proposals (`proposal.list`, `proposal.get`: `internal/proposal/read.go`), and Approve's rows are a person's. So such an agent approves a proposal whose key and body it learns elsewhere. Options: keep it; or `proposal.list`, `proposal.get` and the digest's Approve rows show a `focus.change` proposal to an agent at edit and approve in its workspace.
- B1-G37, ruled by R256 and built: `focus` registers its check, the second option. Found building part 7: a focus proposal is checked by the focus's rules only when it is approved. `proposal.create` runs an operation's own rules through a registered check (R158: `template.edit`, `lint_allow.add`), and `focus.change` registers none, since `proposal.create` declares no `focus_invalid`; the proposer dry-runs through `focus.validate`, as the plan's acceptance test does. Options: keep it; or `focus` registers its check and `proposal.create` declares `focus_invalid`.
- Recorded: plan section 4's row "Approve a focus proposal: an agent, never" is superseded by R218 and the coordinator's ruling of 2026-11-05 (an agent at edit and approve, `focus.change` alone). The plan stays as written.
- For B2: the Approve page's operation list (`web/src/lib/approvals.ts`) and the focus proposal page (plan section 6) read `focus.change` proposals; `proposal.get` gives their body.

- B1-G34, accepted as built by R255, found building part 5: four choices the plan and CMA-G6 leave open, built as follows.
  - **Several workspaces:** `Digest.Focus` is one string. Each workspace's line is joined whole with " | " while it fits, the rest counted. Options: keep it; only the first workspace with a focus; or a list of lines, which changes the fixed `Digest`.
  - **The cut's order:** the line is cut whole, first, whenever the digest is over its budget, as the arc parts are (R239, R240). A digest at its budget loses the line before a fifth row. Options: keep it; or cut it last, after every part is at its first row.
  - **The paused arcs:** five named, then counted, as Now's are. Over 200 bytes they are counted, then left out, after the release is cut. Options: keep it; count them before the release is cut; or leave paused arcs out of the line.
  - **The bytes:** measured encoded, less the quotes, as `core.CutText` measures, which CMA-G6's measurement used. The digest's own budget is measured by `canon.Marshal`.

- B1-G32, ruled by R255 (the first option) and built at bc8343a0 (above, "R255"). Found building R252: `focus_after_approval` was not built, because events could not tell an approval's `focus.changed` from `focus.change`'s:
  - `ticket.transitioned` records no place;
  - `focus.changed`, the fixed `ChangedPayload`, records neither the arc nor the move;
  - a command has no id, and separate commands of one actor may share `at`. In a test world every command does.

  The first build failed `TestArcWalkVerifies` at its second stage. It held that a `focus.changed` right after an arc's move, with the same `at` and actor, must follow an approval or a reopen and name the arc. Lead's move from Idea to To shape and lead's `focus.change`, two commands, read as one.

  Options:
  - the approval's `focus.changed` carries its place and arc, as the plan's section 2 row lists "`focus.changed` with `place`". That is a field on the fixed `ChangedPayload`. Then every `focus.changed` with a place must follow its arc's approval or reopen at the seq before;
  - the arc's id goes in that `focus.changed`'s `ticket_ids`. The ticket I-check's `updated_seq`, the feed, notices and waits read those;
  - `place` goes on `ticket.transitioned`. Then a move with a place and no `focus.changed` after it is seen, except a place that changes nothing;
  - leave it to `TestApproveAndPlaceOneCommand` and the guard `approve_place_atomic`, as now.
- B1-G33, ruled by R255 (the third option, with `focus.get` and `focus.validate` showing both as warnings) and built at bc8343a0 as `focus.Carried` (above, "R255"); the coordinator confirms that reading or rules both codes warnings in `Validate`, which reopens R221 G12. Found building R252: `focus_valid` reads today's capacity and parent links, and two writes change them with no focus write:
  - `config.change` may lower `limits.workspace` below Now's minimums;
  - a parent move may take an exception out of its paused arc.

  Nothing refuses either (no focus read in `workspace`'s `config.change` or in `internal/ticket/parent.go`), so a stored focus can then fail `focus_valid`. Built as the plan says, with the current capacity and tree.

  Options:
  - keep it;
  - `config.change` and the parent move refuse a write that makes the focus invalid, through a hook from `focus`;
  - `focus_valid` leaves `minimums_over_capacity` and `exception_not_inside` out, as it leaves warnings out.
- Accepted by the coordinator (brief of 2026-11-05, R252): a WIP refusal reads paused work twice, once for the column's count (`internal/ticket/transition.go:67`) and once for its tickets (`columnKeys`, `:621`).

- B1-G31, ruled by R252 and built at 21d5c9f1 (above), all but `focus_after_approval` (B1-G32). As found by the integrity walk: no check of the app reads the focus row. Plan section 3 names a focus replay ("each `focus.changed` rebuilds the stored body"), `focus_valid`, `arc_state_known` and `focus_after_approval`; none is on arcs-build, and plan section 10 gives `check` to B3. A focus row written behind its events passes `Check` and audit verify (the focus mutant above). `focus.Apply` rebuilds a version from the one before (AC-G16's builder part), so the replay is a short loop over `focus.changed`, as `TestArcWalkVerifies`'s `replayFocus` is. Options: B3 builds the four in `check`; or B1 builds them in `focus`'s module, as `ticket` and `item` keep their own replays.
- B1-G30, accepted by the coordinator (brief of 2026-11-05): the event `ticket.sent_back`; Plan review back to Shaping tells no one; holders judged by their nearest arc; nothing written when no one holds work. As built (R245's send-back notice, above): the holders ride a new event, `ticket.sent_back` (an assumed name), written in `ticket.transition`'s command beside `ticket.transitioned`, which the plan's section 2 row does not list. Carrying them on `ticket.transitioned` instead would put every move in the bell's read, newest first and at most 200 rows in 7 days, and push its other rows out. Built choices to confirm: the notice goes with a move from past the plan's approval to at or before it, so Plan review back to Shaping tells no one; holders are judged by the nearest arc, as the claim check holds work, so work under a smaller arc inside is not told; nothing is written when no one holds work there; the bell kind is `arc_sent_back` (accepted). Options: keep it; or carry the holders on `ticket.transitioned` with the bell reading moves apart from its other kinds.
- B1-G28, ruled by R245 and built (above): the goal cut first, then the no-gos from the last line back, each marked; the done-when and the place never cut to hold the block. Built choices to confirm: the mark is "…" (`core.CutText`), on the 120-byte cut too; "from the last" cuts the joined lines from their end rather than dropping whole lines; the no-gos' cut is unreachable through the API, since the goal alone holds the block. As recorded: at its widest the block is 486 bytes, 26 over CMA-G1's 460, with each text cut to 120. The order of the hold, the done-when first, then the no-gos, then the goal, is this lane's choice. Options: keep it; cut the goal first, since the arc's own snapshot carries the goal whole; cut the three texts evenly; or raise the budget to 486, which needs a ruling.
- B1-G29, ruled by R245 and built (above): no place before any focus is set. As recorded: the arc block's place before any focus is set (version 0), built as "Later, <arc>": the focus lists no arc. The ready filter adds no place before a focus is set, and the claim check refuses nothing then, so the two reads of one ticket differ. Options: keep it; leave `place` out at version 0; or "Now #1, loose work", as `Where` places everything then. `TestChildArcBlock` asserts the first.

- B1-G26, ruled by R239 and built (above): config.validate refuses a field named `no_gos` or `from_item`. As recorded: the two ride the ticket's `fields` with no column, and the server's check wins for either name.
- B1-G27, ruled by R239 and built (above): `quiet` reads the latest event on the arc or a child; a cut arc part is named in `omitted`; direct children, and every child before an approval made before it, accepted. As recorded, part of it in error: an entry or a wait does raise its ticket's `updated_seq`; a claim's events and `ticket.unblocked` are the ones that do not.

- B1-G24, ruled by R238; `no_gos` and `from_item` built (part 4b, above), the arc block next. As recorded: its sources. The no-gos have no typed storage: the New arc page has a field for them (`docs/design/arcs/new-arc.html:173`), and the exploration puts the brief in the summary's goal line and notes (`docs/explorations/goals-and-arcs.md:25`). A child's `done_when` "from the plan" has no source either: plan items are the arc's items, each with `done_when`, and nothing links an item to the child made from it (`EvidenceRef` holds a web address, an entry or an attachment, `internal/api/common.go:181`).
- B1-G25, ruled by R238 and built (part 4b, above). As recorded: `made_before_approval` is a child created before the plan's first approval; `added_after_plan` needs the plan's children told apart from children added later, and nothing records which children the planner made from the plan. `TestChildBeforeApprovalFlagged` · `child_before_plan` waits on it.
- B1-G23, accepted by R238 as built (R237, above): the bell row's kind `arc_paused` is an assumed name; one change pausing two arcs gives a person one row naming both; a person is not shown a pause they made.
- B1-G22, accepted by R236: `ReadyRowBudget` 498; a person's `ready_for=me` in focus order with its places, unfiltered; the places' words "loose work", "Paused, PA-5" and "Later, PA-40" with no rank. The rank's subquery names its workspace (above).
- B1-G21, ruled by R234 and built (above): the digest's actor carries its session token's scopes. As recorded: `digest.Read` built its actor with `identity.SessionActor`, which filled no `Scopes`, so after R232 no agent's digest offered an arc in To shape while its `ready_for=me` did.

- B1-G19, ruled by R229: the workspace's claim limit counts agents' claims only, and slice 3 fixes `checkWIP` in its full check. As recorded: slice 3's `checkWIP` counts every live claim, a person's too, against `limits.workspace` (`internal/claim/take.go:293`), so with a person's claim held, `places_free` can show a place that `checkWIP` refuses. Left as built here (slice 3's code); `TestPlacesFreeAgreesWithClaimCheck` keeps every claim it expects taken within Capacity counting a person's.
- B1-G20, ruled by R229 and built (above): a planner's claim on an arc counts under that arc. As recorded: `claims` keyed each claim by `listedArc`, so an arc in Now being shaped showed `agents: 0`, its at least in `minimums_waiting`, and `arc_no_ready_work`, with a planner holding it.
- B1-G17, ruled by R227: work under an arc never approved is refused `not_approved`, apart from `sent_back` (built above); planner work refused `reserved`, an agent below propose claiming an arc in To shape, and `not_in_now` naming an unlisted ticket's nearest arc are accepted; places count agents' claims only, everywhere (`places_free` built above; B1-G19 for the rest).
- B1-G18, ruled by R227: the ready list's arc rule is a second `ticket` hook, wired by app, that fails closed as `UsePlacer` does. Part 3b.
- B1-G16, ruled by R224: an agent's idea stays quiet as built, with no server part. The quiet list and its 30-day fold are the Arcs page's (B2), from each arc row's `created_by` and its kind on `ticket.list` `type=arc`, built above. A person an agent names as an idea's assignee hears of it as of any ticket.

- B1-G15, ruled: `approvers` stays the arc workflow's alone, as built, and `ArcsNotBuilt` keeps refusing it in a ticket workflow until arcs' integration lane (B3) validates the arc workflow. As recorded: `ArcsNotBuilt` still refuses `arc_workflow`, `arc_type` and a state's `approvers`. The seed's Plan review and Checking are the only states with `approvers`, so the wait needs no lift. `arc_workflow`'s validation is B3's. A ticket workflow's state with `approvers` would open a wait owed by the arcs approvers whose approving move nothing gates (`arcMove` judges arcs alone), and config.change's effects on an occupied state (`wait.AwaitsHuman`, the preview's counts) follow `awaits_human` alone. Options: keep refusing `approvers` in the ticket workflow and lift it with `arc_workflow` (B3); or gate every ticket's approving move out of such a state as `arcMove` does an arc's, and build config.change's effects for it.

- B1-G1, G2 and G6 are ruled by R218; G1 and G2 are built (above). B1-G9 and G10 are ruled by R220; G10 is built (above). The coordinator accepts B1-G13 as built; B1-G14, so `agent_approval_session` is not declared, since core records the session on every event; and a paused arc's exceptions leaving the focus with its approval, as built.
- B1-G11 `arc_state_not_initial` is declared, but no operation lists it, and `ticket.create` has no state, so an arc is always filed in Idea and the code has no path. The one path that could leave an arc outside its workflow is `ticket.update`'s type change into or out of the arc type; built, fail closed: 422 `invalid_reference` on `type`. Options: keep that; or refuse it with `arc_state_not_initial` (declared on `ticket.update`); or allow a change into the arc type from the config's first state, landing in Idea.
- B1-G12 `place` and Reopen's place write a focus version in the same command, but `focus` imports `ticket`, so `ticket` reaches the focus only through a hook that `app` wires, fail closed as `claim.UseArcLimits` is. Section 10's edges name only `claim`'s hook; the plan for the next step adds `ticket`'s. Ruled by R221 and built (above).
- B1-G14 Guard `agent_approval_session` (plan section 4) has no code path of its own: an agent's approval is recorded with its session because every event is (`core.ActorJSON`'s `session`, `appendEvent`'s `actor_session_id`), and a guard there would switch off that record for every event. Not declared; `TestAgentApprovalRecordsSession` covers the record. Options: keep it so; or name a code path the guard should own.
- B1-G13 What the plan leaves open about `place`, built as follows: `place` on any move but a plan's approval, Reopen and Accept included, is 400 `validation_failed` on `place`; `now:N` past Now's end goes last, and `next` goes last in Next; the loose-work row keeps the arcs ahead of it, so `now:1` with the loose row first goes after it; focus.change's warnings (`capacity_below_held`, `arc_closed`) are dropped, since ticket.transition's answer has no warnings. Overrule any of these.
- B1-G9 Guard `arcs_grant_admin`'s path differs from B1-G7's sketch. A grant-provisioned connection cannot reach an arcs level in code: `grant.create`'s and `provision.connection_add`'s enums refuse the levels before any handler runs, so a guard there switches nothing off. The one non-admin route is an operator's reach, so the guard refuses that (plan section 4: "An admin, who holds edit"). Overrule if an operator should give it.
- B1-G10 `enrolment.approve`'s narrowing compares scopes as strings, so a request for `arcs_approve` approved at `arcs` is 422 `not_narrowing`, though each level includes those before it (ruling 6). Not built: an approver drops the level and adds it later through `connection.update`.
- B1-G7 Guard `arcs_grant_admin` has no code path of its own yet: every operation that gives the arcs permission (`member.update`, `connection.add`, `.update`, `.update_batch`, `enrolment.approve`) is admin-only by its `Access` stage, and a grant's scopes never name it (its enum, as with `propose` and `provision`; plan section 4, "Give or remove: an agent, never"). Built: the stages; `TestArcsPermissionAdminOnly` covers `member.update`. The guard is planned on the connection part, where a grant-provisioned connection would be refused an arcs level.
- B1-G8 `focus.get`'s paused rows carry `at` (R218's `Pause.At`), an output field beside the plan's `arc` and `except`, so a client draws the exceptions where they run.
- B1-G1 `ticket.transition`'s every-field-wrong refusal is 1,540 bytes, 4 over R14's envelope, with slice 3's `confirm_review` and the contract's `place` (the contract's record above says a further field needs a ruling on the envelope). Options: raise the envelope for this operation; shorten `place`'s pattern by 4 bytes or more (for example `^(now:\d{1,2}|next|later)$`, with the rank's range checked in code, which R204's "stand as built" would need to allow); or let this operation's refusal cut `to` and `summary`. Left red; no B1 part adds a field to `ticket.transition`'s body until it is ruled.
- B1-G2 An exception "sits where its parent was in Now" (BAT-D35), but the fixed `Pause` keeps no rank for the paused arc. Built: an exception runs in Now after Now's own arcs, in the pauses' order. Keeping the parent's rank needs a rank on `Pause` (a fixed interface) or the client listing the exception in Now itself, which `arc_listed_twice` refuses today.
- B1-G3 At least is "1 when the arc enters Now" (BAT-D38), but the body's `at_least` omits 0, so 0 and absent are one value. The handler's plan: an arc entering Now with `at_least` 0 takes 1; an arc already in Now keeps what is sent.
- B1-G4 The change wording carries each arc's whole new place, at least and at most (up to about 115 bytes a line at the key pattern's limit), so 20 changes can pass 2 KB. `Payload` carries the body when the listed form passes 2 KB, as well as past 20 changes (R206 ruled the count alone).
- B1-G5 The plan's example wording, "PA-30: now #2 to paused", is `PA-30: now #2 (at least 1) to paused #1` as built, since replay needs the limits and the rank.
- B1-G6, ruled by R218 and the coordinator's ruling of 2026-11-05, built at 3404d15a and 9630238c (above, "Part 7"). As recorded: `focus.change`'s `proposal` cannot be built as declared. The registry's `Proposable` is a floor write (`validateProposable`, `internal/registry/registry.go:336`: only a human's web session approves), but `focus.change` is a Writer operation with the `arcs` scope, so an agent at edit sends it directly (R204). Built: a `focus.change` naming a proposal is refused 500 internal, "focus.change's proposal is declared, but not built yet" (R173), never stored as a direct change. Options: let a proposable operation be a non-floor write whose approval alone needs a person's web session; or approve a focus proposal through an operation of its own. `proposal.create`'s `focus.change` and `TestAgentProposesFocus` wait for it.
- R262's proposer-gone gap, found and not fixed: a person's proposal of any operation but `focus.change` reads as proposer gone (`internal/proposal/what.go`, lines 445 and 446), recorded in "R257 to R264: B1's server items from 51034dc2" above.
- These gap ids are this section's. The rulings file's B1-G1 to B1-G5 belong to an earlier step's builder.

## B2 UI

2026-11-05, on `arcs-build` at 46e04abe: the arcs server (B1) merged with slice 3.

### Premise note

Every file:line was read at 46e04abe; `web/` paths are relative to `web/src/`. The schema is `api/schema.d.ts`.

**What slice 3's web gives the arcs screens.**

| Piece | Where | What the arcs step adds |
|---|---|---|
| Routes | `App.tsx:40` to `:75`: no arcs route; the ticket route `/t/:key` (`:69`) | `/w/:ws/arcs`, `/w/:ws/arcs/focus`, `/w/:ws/arcs/new`; the ticket page laid out for type `arc` |
| The app bar | `components/AppBar.tsx:208` to `:236`: Needs me, Decide, Board, Team, then the admin pages | *Arcs* after *Decide*, a workspace page as *Board* is (`:217`) |
| The board's lanes | `lib/lanes.ts:14`: `LaneMode` is none, holder, team, assignee or label; `pages/Board.tsx:58` | *Lanes: arc* from the card's `arc` (`Card`, schema `:2786`); "paused" from `Card.paused`; "n paused" heads from `BoardColumn.paused` (`:2748`) |
| Needs me's sections | `pages/Needs.tsx:1` to `:7`, rows in `pages/needs/rows.tsx` | Arc rows under Approve, Decide, Answer, Check and FYI |
| Team's grid | `lib/grid.ts:23`: seven scopes, `claim` the third; `pages/team/Grid.tsx:343` to `:370`, the column heads | The Arcs column, eighth; its cell's level and popover; the member dialog's None, Propose only or Edit |
| The workflow editor's tabs | `pages/WorkflowEditor.tsx:69` to `:75`: five tabs | Arc steps as `arc-steps-compare.html`'s option B draws them |
| The proposal page and Approve's operations | `pages/Proposal.tsx`; `lib/approvals.ts` | `focus.change` proposals, read through `proposal.get` |
| The bell | `components/Bell.tsx:27` | Built first (2aa46987): the `arc_paused` and `arc_sent_back` rows' marks. The merged tree's web typecheck failed without them, and Vitest's `MARKDOWN_FIELDS` test failed without `arc_workflow`'s state descriptions |

**What each screen reads and writes.**

| Screen | Reads | Writes |
|---|---|---|
| Arcs | `focus.get`; `ticket.list` `type=arc`, every state; `ticket.get` per arc for its `rollup`, `parent` and `changed`; `board.get`'s held cards for Agents now; `event.read` `types=focus.changed` for Focus versions; `proposal.list` for a waiting focus proposal; `focus.get` of the viewer's other workspaces, read only | — |
| Change focus | `focus.get`; `ticket.list` `type=arc`; `focus.validate` for *Before you save* | `focus.change` with `expected_version`; at propose only, `proposal.create` with operation `focus.change` |
| Focus proposal | `proposal.get` (its body); `focus.get`, for the diff | `focus.change` with `proposal`; `proposal.deny` with a reason |
| New arc | `ticket.list` `type=arc` for *Part of* | `ticket.create` type `arc`, then *Shape this* as `ticket.transition` to To shape |
| The arc page and Plan review | `ticket.get` (`rollup`, `next_transitions`); `focus.get` for the place; `ticket.list` `arc=` for its children; `item.list` for the plan; the ticket's events for an agent's approval and its session | `ticket.transition` with `reason`, and with `place` on an approval |
| Needs me | `needs.get`: an arc's approval row has `owed_by: arcs_approvers` and its `state` | — |
| Arc steps | `config.get`'s `arc_workflow` (schema `:3237`) | `config.change`, `config.validate` |
| Team | `member.list`'s `arcs`; connections' `arcs_propose`, `arcs`, `arcs_approve` | `member.update` `arcs` (`:7520`); the connection's permissions |

**Gaps between the pages and the API.** None stops the build; each is built as said.
- B2-G1 The viewer's arcs level: the session's `Membership` (`:7574`) has no `arcs`. The web reads `member.get` for the viewer once per workspace, an admin reading as edit (BAT-D40), and the server's 403 `arcs_permission_required` stays the authority.
- B2-G2 Every arc's rollup: `rollup` is on `ticket.get` alone (`TicketGetOut`, `:9802`), and `TicketRow` (`:9846`) has no rollup, `parent` or time of change. The Arcs page reads `ticket.get` for each arc it lists, six at a time, at most the focus's 50 and the list's page. Plan section 1 leaves one rollup line per arc to slice 5.
- B2-G3 Focus versions: no read lists them newest first. `event.read` reads forward from `after` with `types=focus.changed`; the page keeps the newest three it read and counts the rest.
- B2-G4 Capacity: `focus-change.html` draws *Agents at once* as a choice, and R186 narrows ruling 5: capacity stays `limits.workspace`, shown read-only with a link to Config (`FocusGetOut.capacity`: "Changed in config, never here"). Built to R186: the page is the layout, the ruling the behaviour.
- B2-G5 New arc's brief: the form's Idea is the title, Why it matters the summary's goal, No-gos `fields.no_gos` (`:9732`), Part of the parent link, and Labels the labels. Needs, Done when, Nice-to-haves, Ideas to explore and Rough size have no typed home, so they go in the summary's notes as headed sections, as the exploration keeps the brief in the goal line and notes.
- B2-G6 Needs me's rows (`OwedRow`, `:7805`) carry no ticket type. An arc's approval row is told by `owed_by: arcs_approvers`; its other rows, under Decide, Answer, Check and FYI, are told by their ticket's type, read with `ticket.get` per distinct ticket.
- B2-G7 Playwright's names: plan section 7 and its ruling 12 name the specs `a01` to `a10`; the brief numbers them 150 to 179, since slice 4's screenshot pass names its images `a01-…`. Built to the brief, each spec keeping the plan's name: `150-arcs`, and so on.
- B2-G8 The arc workflow in force: `config.get` returns the stored config, and `arc_workflow` is absent while the default is in force (R36; `workflow.Config.ArcWorkflowOf`, `internal/workflow/arcs.go:55`). No read carries the default: `TicketView` has no state label and `Target` no approvers. So the web cannot tell the plan's approval from the outcome's (R257), nor label a state, nor draw Arc steps from the default. Built: `lib/arcs.ts` holds a copy of the seed (`ARC_WORKFLOW_DEFAULT`, from `arcs.go:69`) and `arcWorkflowOf` is the one reader, so the switch is one edit. Asked of the server: `config.get` carries the effective arc workflow in a field `config.change` does not take back, so nothing is rewritten. Spec 150 passes on the copy and never asks the server for the effective workflow.

**Plan.** Section 6's screens in the brief's order, each committed with its Vitest, its Playwright spec and its captures: the Arcs page; Change focus; the focus proposal; New arc; the arc page in each state and Plan review; Needs me's arc rows; Arc steps and the board's arc marks; Team's Arcs column; the app bar's Arcs. Shared pieces (the arc mark, the place in words, the hill, the arcs refusal) come with the first screen that draws them.

**Verification standard.** At each screen: the web typecheck; the whole Vitest suite with `--maxWorkers=2`; the build with its bundle check; `guard-check`; the specs added or touched on desktop and phone with `--workers=2`; and axe on each page. Captures of each screen and dialog, full, empty and refused, at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit, in Slate light and Graphite dark, each read beside its design page.

### Screen 1, the Arcs page

Built at 343bcbca, opened in a browser with spec `150-arcs` at 5bde0251, captured at 3ea69f2d; the kept differences closed at 01f429ea and e17bf6ef.

What the page reads now, each behind one function in `pages/arcs/data.ts`:
- the arcs level from the session's membership (`useArcsLevel`, R257 G1; B2-G1 closed);
- the arc workflow in force from `config.get`'s `arc_workflow_effective` (`arcWorkflowOf` in `lib/arcs.ts`); the web's copy of the default is gone (B2-G8 closed);
- whether a plan waits on the viewer from the workflow's approval states, the first of them the plan's and the rest the outcome's, never a state's name (`approvalOf`, R257);
- Live from the board's feed, at the arcs list's sequence number (`useArcsFeed`);
- the loose row from `board.get`'s ready cards with no arc, neither paused nor held;
- Agents now from the board's held cards and the arcs held themselves (`TicketRow.holder`), each with its time from `ticket.snapshot`'s claim, so a planner shaping an arc is listed;
- the plan line from the plan's open items (`item.list`) and the planner who last held the arc;
- Focus versions from `focus.get`'s history, its change in sentences as they come, and "coordinator's proposal PA-P7, approved by lead" when a proposal's approval wrote the version (`versionByWords`), then "N versions in all".

Differences from `arcs.html` kept, each for its reason: the plan line has no milestones (B2-G9); *Who may change it* lists the members' levels, so an agent at propose shows only when one holds it; no "All N versions" link, as no page lists them; no "Next free agent" lines in Agents now, as no read gives the next offer; the proposal banner says the change, not the proposer's reason, as `proposal.list` rows carry none.

- B2-G9 The plan line's milestones: an item has no milestone, so the line says "will create 7 tickets" without "in 2 milestones". Accepted by the coordinator.

**Tests and their red runs.**

| Test | Red run | Grade |
|---|---|---|
| `lib/arcs.test.ts`, the words of a paused arc, the loose row, at work and the plan line | 2 failed before the `lib/arcs.ts` edits (01f429ea) | keep |
| `lib/arcs.test.ts`, the arc workflow in force from `config.get` | failed on the old `arcWorkflowOf`, which returned the default copy (e17bf6ef) | keep |
| `lib/arcs.test.ts`, "7 planned" | failed with "None yet" before `ticketsWords` took the plan's items | keep |
| `lib/arcs.test.ts`, the version's writer | not run red: the test and `versionByWords` landed together; spec 152 owes the approved proposal's line in a browser | keep |
| `150-arcs`, full, empty and refused, desktop and phone, with axe | "2 at work, 1 of them shaping" and "3 planned" each failed on the bundle built before its change | keep |

**Checks at e17bf6ef.** Typecheck clean; Vitest 111 files, 1,007 tests; the build and its bundle check pass; `guard-check` 184 cases as expected; `150-arcs` 6 of 6 on desktop and phone; the arcs screens 12 of 12 (full, empty and refused, two looks, three projects).


### Screen 2, Change focus (`/w/:ws/arcs/focus`)

- **Reads and writes.** focus.get (the version compared with, its history line), the arcs list, ticket.snapshot for holders; focus.validate 400 ms after each edit at that version; focus.change with `expected_version`. The draft is kept in this browser (`baton.focus-draft:<ws>`, with its version and start).
- **The changes (ruling (a)).** Drawn from the draft against the version compared with (`changeItems` in `web/src/lib/focusDraft.ts`): one item per change as `focus.Changes` counts them (release, Arcs in Now, the loose row, each arc whose lane, rank, limits or holder moved, each arc dropped), each a removed and an added row. focus.validate supplies the effects, problems and warnings. Spec 151's "full" reads the page's own focus.validate response and checks `changes` plus `changes_count` equals the items drawn (3).
- **A stale save (ruling (b), R190, FM-2).** A save meeting 409 `version_conflict`, or a check meeting a newer version, keeps the draft, reads the focus as it now is, says who saved that version and its history line, and compares the draft with it; the person reviews and saves again. Nothing is merged: a value the other session changed shows in The changes as the draft would set it. Spec 151's "stale": pat (edit) saves Arcs in Now 4 between the draft and Save.
- **Gaps.** B2-G13: proposal.create refuses a web session (403 `access_required`), so a person at arcs propose sees Propose and its reason but cannot send it; the UI cannot work around it (server: accept a web session for focus.change proposals, or the page hides Propose). B2-G14: "Pause planner work" has no field in focus.change; not drawn. B2-G15: the loose row's at most has no field; drawn as "No minimum, no cap". B2-G16: `now_max` 0 means the default 3 on the server, so Arcs in Now offers 1 to 20.
- **Kept differences from focus-change.html.** No "next free agent is offered" or digest line in What agents will see (no read gives them); the loose row's own change item when an arc leaves above it (the server counts `loose_at`, so the design's "4 changes" reads 5 here); Due is the browser's date field; a Move menu and Reorder buttons, no drag (plan section 6).
- **Tests.** `focusDraft.test.ts` (keep): changeItems, moveNow, setExcept, moveLoose, sameDraft. Spec 151 (keep), desktop and phone 8/8: full, smaller arcs, stale, levels. Red runs: the 409 branch's code changed, "stale" fails at "Version 4 was saved while you drafted" (not found); the loose row's item dropped, "full" fails at fc-change count 3, received 2.
- **B2-G13 since (R259, f825dfd5).** proposal.create takes a person's web session for a focus change: spec 151's "levels" clicks Propose for ria at propose and finds her pending focus.change with her reason and body, the focus version unchanged.

### Screen 3, the focus proposal (`/w/:ws/arcs/focus?proposal=KEY`)

- **Reads and writes.** proposal.get with `full` (its body, reason, proposer, state); focus.get (the focus as it is, its history); focus.validate on the proposal's body at the current version (If you approve: hand-offs, what agents will see, problems); the arcs list; member.list (Who approves, as Focus versions reads it). Approve is the proposal Send bar's undo, then focus.change by its own route (`PUT /v1/workspaces/{ws}/focus` with the stored body and `proposal`); Deny takes a reason through the same undo. Change… copies the proposed focus into Change focus's draft and leaves the proposal open. A person at arcs none is refused on the page.
- **The body as the whole focus.** A stored proposal's body drops its empty lanes, so the page reads it as focus.change does (`proposedFocus` in `web/src/lib/focusDraft.ts`): a lane it leaves out is empty, Arcs in Now is 3 when absent. The change is drawn from it against the focus as it is (`changeItems`), with Now's rows as context and what stays as it is.
- **A person's own web proposal (R262).** Its proposer sees "Your proposal is open" and Withdraw…, with an optional reason, in place of Approve and Deny. proposal.get and proposal.withdraw take the person's web session for it (6d6ad3f2). Spec 152's withdraw test runs: ria at propose files through the API's web session, sees Withdraw… and neither Approve nor Deny, axe, Cancel returns focus to Withdraw…, Withdraw makes the proposal withdrawn and leaves the focus's version. Red against a server built from 6d6ad3f2^ (BATON_BIN): fp-withdraw not found, as the page cannot read the proposal. Captured as arcs-26-focus-proposal-own.
- **Accepted deviations (brief of 6 Nov).** The title is the one change in words (`proposalHead`), since proposal.what is the server's "Set PA's focus: ..." line. "Its last proposal" is the focus's newest version written by approving a proposal (`versionByWords`), not the proposer's last. Now if you approve is a read-only copy of the Arcs page's Now rows (ranks, tags, progress, the release line), with a shared NowLane as a follow-up.
- **Plan gaps.** B2-G17: "The next free agent comes here" (the arc row's line, and What agents will see's first item) has no read behind it: no read gives the next offer. Not drawn. B2-G18: "What it leaves as it is" (blocked work and its waiting decisions) has no read behind it on a focus proposal. Not drawn. No server work asked.
- **Kept differences from focus-proposal.html.** No proposer avatar beside "proposed it"; panel icons on The change and If you approve, and the change count as a badge; the Now rows carry no holders' avatars or chevron and no "Not part of the release" divider (the copy reads no claims); the change's own rows follow the server's places, so an arc from Next reads "− Next / + Now 2". Change…'s hit area overlaps the line beside it: kept, a choice for the review.
- **The refresh in place.** Spec 152's "full" starts on the Arcs page, opens the proposal through its banner, approves and waits out the undo (no Send now), then returns through the outcome's Back to Arcs link, never page.goto: the Arcs page read before shows the arc in Now and the version's line naming the proposal. Red with the approval's invalidation removed (`onActed` invalidating nothing): the outcome reads the old version, "Approved: focus version 3 is saved" for 4.
- **The place column (f0cf3197).** The change's places sit in a subgrid of the list, sized to the longest, so "Arcs in Now" stays on one line beside its sign; spec 152 checks it, red with 7025c3f3's CSS (two lines, desktop and phone). The WebKit capture (arcs-26, 1280) reads the same: the places in one column, each on one line.
- **Tests.** `focusProposal.test.ts` (keep, 5): the head and what stays, a move's head, focus.change's own approval route at edit only, a stored body read whole, own proposal. Spec 152 (keep), desktop and phone 10/10: full through Approve and Focus versions' "proposal KEY, approved by lead", deny with a reason and focus back on Deny after Cancel, Change…, levels (none refused, eve at edit approves and is named) and stale. Red runs: with 9312e19f^'s `approvals.ts`, "full" fails at fp-outcome, the page saying "focus.change is not an operation Baton approves from a proposal"; with 9312e19f's page (the body laid over the focus), "full" fails at the change's "+" rows, count 0.

### Screen 4, New arc (`/w/:ws/arcs/new`)

- **Reads and writes.** config.get (the arc type, the labels, the arc workflow in force); the arcs list, for Part of (open arcs, by category); focus.get, for Where it goes (the parent's place in words, the capacity). ticket.create with the config's `arc_type`; Shape this then makes `ticket.transition` to the arc workflow's move out of its first state that is human only and asks no reason, into a state that is not done or closed (To shape), found by its shape (R233), never by its label.
- **The brief (B2-G5, R257).** The Idea's name is the title; Why it matters the summary's goal (300); No-gos `fields.no_gos`, one per line with a typed "- " or "•" dropped and blank lines left out, at most 10 of 120 bytes, refused on the page before anything is filed; Needs, Done when, Nice-to-haves (their "~" kept), Ideas to explore and Rough size the notes, each under "## Heading" in the form's order, within the notes' 2,000 (`lib/arcBrief.ts`, with `parseBrief` to read them back on the arc page); Part of the parent; Labels the labels.
- **Who files.** Anyone who may write files an arc; Save as idea leaves it in Idea. Shape this is drawn at arcs edit only, since the move is 403 `arcs_permission_required` below it; below edit the foot says so and Save as idea is the one button. A viewer is refused on the page. The four the planner needs (Idea, Needs, No-gos, Done when) are the design's rule, kept by the page before Shape this; the server asks none of them. A Shape this the server refuses after the arc is filed leaves it in Idea and says why.
- **The draft** is kept in this browser per workspace, 400 ms after each change, with "Draft saved at HH:MM", and forgotten once the arc is filed or the form emptied.
- **Plan gap B2-G19.** Where it goes' "Goes to: The planner role" and "Planners: plan-1 and plan-2 are free" have no read behind them: the arc workflow's states carry no role, and no read lists the agents free to shape. Not drawn. No server work asked.
- **Kept differences from new-arc.html.** Labels are the kit's CheckList of the config's labels, not chips with Add label (a label is declared in the config); Capacity has no "Change focus can pause planner work" (B2-G14); Draft saved sits on its own line under the lede; no Arcs item in the app bar until screen 9.
- **Beside the phone picture (new-arc 390).** Two fixes: on a phone Save as idea and Shape this stay pinned at the foot of the screen while the form scrolls (the kit's StickyActions; the foot gives way, so the pinned row's box is the whole column), and each box grows to what is written, at least its rows, so a narrow box shows all of it (the Needs box had hidden its first line, the No-gos box scrolled 22 pixels).
- **Tests.** `arcBrief.test.ts` (keep, 5): the notes' sections and their reading back, unknown headings, the no-gos' lines, 10 lines and 120 bytes counted as bytes, the four before Shape this. Spec 153 (keep), desktop and phone 6/6: full (from the Arcs page's New arc, the draft across a reload, Where it goes inside the arc in Now 1 and 1 of the 6 places, axe, Shape this to To shape with title, parent, labels, no_gos, goal and notes read back, the draft gone after), the four before Shape this with a no-go over 120 bytes and Save as idea to Idea, and the levels (a member at none files through Save as idea with no Shape this; a viewer refused, axe). Red run: `noGosLines` keeping the typed bullets fails "full" at `fields.no_gos` and the Vitest's no-gos case. "full" also checks the filed arc's type against the config's `arc_type` (arc when it names none), that no box scrolls, and on a phone that Shape this sits inside the screen at the top: red with 73728157's bundle (na-nogos scrolls 22 pixels, desktop and phone) and with the foot's `display: contents` removed (Shape this's foot at 2012 for a screen of 844).

### Screen 5, the arc page (`/t/:key` for the config's arc type), part a: Building

- **What it reads.** `Ticket.tsx` branches on `t.type` against the config's `arc_type` (arc when it names none) to `pages/arcs/ArcPage.tsx`. ticket.get gives the arc, its `rollup` and `as_of_seq`; config.get's `arc_workflow_effective` the steps and the approvers states; item.list the plan; ticket.list with `parent=KEY`, then each ticket's ticket.get, the tickets with `from_item`, `created_by` and `created_at`; focus.get the place and the release; the board and ticket.snapshot's claims the agents on the arc and the planner; the arc's own events (event.list `ticket=KEY`) who approved the plan. It writes only the summary, through Edit brief.
- **Beside arc-building.html (1280, Slate light, arcs-41).** The header is the design's: crumbs through Arcs, the title, Edit brief (E) and the menu; the ticket's facts, hold line and Move are not drawn there, and Edit brief is offered outside the arc workflow's approvers states and before Done. The arc's line ends with the live mark. How it is going has the hill's reason under it, from the rollup's own rule: an open decision a ticket waits on first ("PA-D1 is open, so part of item 1 is still being worked out."), then the first ticket that waits on a person, with its plan item ("PA-13 waits on you, so part of the plan is still being worked out."), else "A ticket has an open question or a decision pending…", or "Nothing waits on a person: only building is left." Plan and tickets' head reads "Approved by lead · Fri 6 Nov · 0 planned, 6 added": the arc's first move out of the workflow's first approvers state along an edge with no reason, as `rollup.go`'s `planApproval` finds it (BAT-D44; the actor as `actorShort` writes it, so an agent shows with its host). A ticket's state is its label, or its name in words ("in-progress" reads "In progress"). Added after the plan reads "Added by lead · Fri 6 Nov".
- **Differences, each with the read that is missing.** Tell plan-1 is not drawn: no operation gives a person's words to an agent as a notice on its next call (`internal/notice` derives notices from claim, focus, send-back and answer events only) (B2-G21). Approach is not drawn: no field or entry holds the planner's approach (B2-G20). Design is not drawn: the plan's section 6 says no Design row until BAT-19. Next free agent (B2-G17 again), Effort and Budget stay plan gaps for the review, undrawn.
- **Kept, for the review.** Waits and Decisions stand at the top of the side, as on every ticket, where the design has none when nothing waits; Details lists the ticket workflow's fields not yet set; the activity's composer, Attachments and History follow the brief, as on a ticket. Edit brief opens the summary's editor in the brief's place (the brief is the summary's goal and notes); no-gos are edited in Details. With Move not drawn, the arc's moves come with part b's actions; the keyboard's M still opens the move picker.
- **Live.** The arc page refreshes its tickets, plan, holds, focus and rollup when the workspace's feed moves (`useArcsFeed` with a scope, at most once a second): an event naming the arc or one of its tickets, a ticket filed, or the focus changed. The ticket page's own feed (`event.list ticket=KEY`) never moves for a child: every child, claim and transition event names only its own ticket in `ticket_ids`. A finding for B1, not a server ask.
- **The arc's tickets.** ticket.list with `arc=KEY` works (c1dab47c, the arc's tickets by nearest arc). The page reads `parent=KEY`, the arc's own tickets, which Plan and tickets lists; a smaller arc's tickets stay on its own page.
- **Tests.** `arcPage.test.ts` (keep, 4 more): state words, who approved the plan (a send-back and the outcome's approval are not it), the hill's reason, which events move the page. Spec 154 (keep), desktop and phone 2/2: the header, the live mark, the reason, "Approved by lead · <day>", "Added by lead · <day>", "In progress" in words, then impl-2 files a ticket under the arc and it shows with "Added by impl-2", "1 planned, 7 added" and "7 tickets" without a reload, then Edit brief opens the editor. Red runs: with edd25f99's bundle at the crumbs ("Project A Board PA-7"); with the arc page's feed never started, at "Added by impl-2" (not found in 15 s).
- **Captures.** arcs-41 (full), arcs-42 (the screen), arcs-43 (an arc to shape, with no plan), arcs-65 (a viewer: no Edit brief), at 1280 and 390 in Chromium and 1280 in WebKit, Slate light and Graphite dark.

### Screen 5, the arc page, part b: Plan review, Checking, Done, the parent arc, Shaping, and the decision that holds the arc

- **Premise.** The default arc workflow's states and edges (`internal/workflow/arcs.go:73-93`); the move into Checking refused `children_open` while a ticket under the arc is open (`internal/ticket/arcs.go:72-112`, openChildren and needsChildrenClosed); Reopen's place, the top of Next (`internal/ticket/place.go:62-85`, guard `reopen_place` at `guards.go:39`). `ArcBlockedChild.decision` (e86745d3): a blocked child's oldest open decision wait, by the decision's key, with `owed_by` empty.
- **What it reads and writes.** Where the arc is comes from the arc workflow's shape (`arcPhase`: shaping, plan review, building, checking, done, closed), and the moves from it too (`lib/arcActions`), never from state names. Each move is one ticket.transition with `expected_version`: Send back… and Reopen… with a reason, Approve plan with the place Then put it in chose (guard `approve_place_atomic`), Accept outcome. Then put it in's choice lasts while its arc is in Plan review on the page. Checking and Done read each plan item whole through item.get for its evidence. A decision a ticket waits on is read once through its card (decision.get `view=card`), keyed by the rollup's decision keys.
- **The decision that holds the arc.** In Building, the first open decision a ticket of the arc waits on that asks the viewer (their handle, or a role they hold) is the call under the arc's line, as arc-building.html draws it: its key and question, "impl-2 asked you on Fri 6 Nov. PA-26 waits on your answer; until then nothing is chosen for you." (or the decision's own default), and Answer… to its card, the page's one primary. The hill's reason names an open decision first ("PA-D1 is open, so part of item 1 is still being worked out."), else the first ticket that waits on a person. Stuck reads "PA-26 waits on PA-D1 you", the ticket's row "<its state>, blocked by PA-D1" with Waits on you, the arc's line counts it ("1 waits on you"; a ticket that waits on another ticket is owed by that ticket, e48ab498), and the release line reads "6 tickets open; PA-D1 has waited on you since Fri 6 Nov." A decision that asks someone else is named in the reason and Stuck, with no call (assumed: the design draws only the viewer's).
- **Beside the pages (lead's view, 1280, Slate light).** arcs-41 and 42 beside arc-building.html: the call matches in place, words and its one primary. arcs-44 beside plan-review.html: the header, the steps, the arc's line with "Plan waits on you", the call with Send back… and Approve plan, When you approve with Then put it in, and The plan as a draft, in the design's order. arcs-47 beside arc-checking.html: the steps, "Outcome waits on you", the call with Send back… and Accept outcome, the outcome with Met and its evidence, Added after the plan and the leftovers. arcs-66 (sam, a member below arcs edit, Graphite dark): the call says who approves, with no buttons and no mark. arcs-50 beside arc-shaping.html: the world's shaping arc has no plan item or brief yet, so the page shows the strip, the arc's line, Brief and the side.
- **Layout, as the pages draw it.** When you approve sets its label at the left, the steps in numbered tiles in the middle and Then put it in's choices stacked at the right, where the main column is wide (1200 pixels and up, or 700 to 999 with no side column); narrower, the choices follow the steps. On a phone the approval's buttons are pinned at the screen's foot under "Approve the plan?" and "3 tickets, then Later · asks you to confirm" (or "Accept the outcome?"), on the Send bar's ground, and the call keeps "No ticket exists yet."; the toasts rise above the bar. In Checking and Done each item lists Done when, Evidence and its Tickets in one label column, Added after the plan lists its tickets the same way, and "Leftovers, settled" is its own panel after the outcome. The confirmations follow the design's dialog: the arc's title as the subject, a mark before each line, and the closing line about people under the list.
- **The paused arc and its smaller arc (6949d55f, arcs-49 beside arc-parent.html).** From focus.get's paused entry (`FocusPausedRow`: arc, at, except) and the board's holders on the arc's tickets: the main column opens with "Paused, with Hold" (who finishes a step under it and hands off, its ready tickets out of agents' lists, each smaller arc held with it or kept running as the pause's exception, and Change focus… at the arcs permission's edit level); the strip carries the "Paused · Hold" chip and "Was Now 2" from `at`; How it is going reads Held, "Nothing new starts on it until it is back in Now." and "ready, held" in place of the hill; the side's Focus adds Before, and Agents on this arc lists who is finishing with "Then none…". A smaller arc's row has its title, its state, "Held with PA-14" (or its place), its tickets from its rollup, who made it and when, and its planner or "No planner yet". Not drawn, no read: the panel's "since today 10:30 · focus version 12 · by lead" (B2-G23: the paused row carries no time, version or person, and focus.get's history is sentences, not parsed); "lead pressed Shape this today at 10:34" on the smaller arc's row (B2-G24). Both are plan gaps for the review, with no server work asked. How it is going hides the hill where the arc is held, as arc-parent.html draws it (Held in its place): the coordinator's ruling, which stands.
- **A smaller arc's mark and Add a smaller arc (c3a85141).** A smaller arc that waits carries the mark a ticket's row does: "To shape, blocked by PA-D2" when a decision holds it, and Waits on you when the wait is the viewer's. Both rows read it through `lib/arcPage` `childWait`, so the two marks cannot drift. The Smaller arcs panel counts its arcs in its head and offers Add a smaller arc, as arc-parent.html draws it, to anyone but a viewer, since New arc refuses only a viewer. The button opens New arc at `?parent=KEY`, and New arc chooses that arc as Part of, over the kept draft's. Part of alone, as the link chose it, is kept as no draft, so "Draft saved" waits for the first word written. A key that names no open arc leaves Part of on No other arc, because the select lists only open arcs.
- **Kept, for the review with its pictures.** Send back to shaping… in Building and Reopen… once Done sit under the strip as arc-steps-compare.html row 3's small button. The plan's head wraps on a phone. Waits at the side lists the approval's own wait ("Approval to leave plan-review"). Done draws the outcome as Checking does, with no How it is going: assumed, since no design page draws Done. Send back…'s "plan-1 gets your words exactly as written." stands under the box, as every text box's hint does, where the design sets it above. Then put it in's choices keep the 44-pixel targets at 1280, where the design draws them smaller.
- **Plan gaps (no read gives the data).** What rev-1 said; Settled while shaping; Size and Effort; "in M milestones" (B2-G9); the chips' "before loose work"; Checking's re-run line ("Re-run by rev-1 at 12:58") and per-line "Met: PA-11, in run 9512"; Against your brief's verdicts; Reviewed against the plan (the reviewer); Its tickets, Effort and Budget at Checking's side; Shaping's "N points wait on you" call, What plan-1 is unsure about, Tell plan-1 (B2-G21) and Approach (B2-G20); the pause panel's since, focus version and by (B2-G23); the smaller arc's "lead pressed Shape this at…" (B2-G24).
- **Tests.** `arcPage.test.ts` (keep): `arcPhase`; whom a decision asks, the decision keys and the call's decision with every ticket on it; a decision counted as waiting on me; the hill naming the decision first. `arcActions.test.ts` (keep): the moves from the shape. `arcs.test.ts` (keep): the release line with the decision's wait. Red with 81e537ab's libs: "PA-22 waits on , so…" for "PA-D3 is open…", 1 for 2, `asksViewer` not a function, ", 1 blocked". Spec 154 (keep), desktop and phone 6/6: plan review (Send back… with a reason, the choice starting over, Approve plan into Now 2 in one move, "Plan waits on you"); building with a decision from impl-2 to lead on the planned ticket (the call, Answer…'s link, the reason, Stuck, the release line, the row, "2 wait on you"); checking and done (`children_open` naming the open ticket, the outcome, "Outcome waits on you", Accept outcome, Reopen… to Building at the top of Next, the smaller arc). Red runs: the decision checks with 81e537ab's bundle (no `arc-decision`); "Plan waits on you" and "Outcome waits on you" with bdfedb36's bundle; the outcome with 33c51bbc's bundle; the choice with 33c51bbc's bundle (Now 2 still chosen). Spec 152: a person's own proposal is neither their Arcs banner nor a row on their Approve page, red with `othersProposals` unfiltered ("1 more proposal waiting"). The screens spec's refused words, red with cda9b3f4's bundle.
- **Captures.** arcs-44 Plan review, 45 Approve plan's confirmation with Now 2 chosen, 46 Send back… with words, 47 Checking, 48 Done with Reopen…, 49 the parent arc, 50 Shaping, 66 refused; arcs-41 to 43 retaken with the decision's call; at 1280 and 390 in Chromium and 1280 in WebKit, Slate light and Graphite dark. arcs-44 to 50 retaken with the layout above.
- **Read beside the pages, the layout pass (lead's view).** arcs-44 beside plan-review.html (the three columns and the numbered tiles), arcs-45 and 46 beside its two dialogs, phone arcs-44 beside plan-review-phone.html (the pinned foot), arcs-47 beside arc-checking.html (Tickets in each item, Leftovers, settled), arcs-48 (Reopen… on Done), arcs-49 beside arc-parent.html (the pause panel and the smaller arc's row, still to fix). Graphite dark at 1280: arcs-41, 43, 44, 46, 47, 49. WebKit at 1280: arcs-41, 44, 47, 48, 50. Phone: arcs-41, 44 dark, 45, 47, 48 dark, 49, 50 dark. Each draws the light Chromium layout, with no theme or engine fault.
- **Retaken at c3a85141, and read (lead's view unless named).** arcs-41 to 50, 65 and 66 in all three projects, and arcs-67, Plan review at 900 pixels wide. arcs-41 Graphite dark and WebKit beside arc-building.html, and phone arcs-41 light and dark, 43 and 65 (vic, a viewer): each draws the light layout, the call, "1 waits on you" and the hill's reason. arcs-65 now waits for Live before its shot; it had read Connecting…. arcs-49 in WebKit, phone and Graphite dark beside arc-parent.html: the pause panel's lines flow as sentences, and Smaller arcs carries its count and Add a smaller arc. arcs-67 beside plan-review.html: from 700 to 999 pixels the side column sits below the main, and When you approve keeps its three columns, its label, the steps and Then put it in, as at 1280.
- **Spec 153 and 154's checks for the two fixes (keep).** Spec 154's parent test raises a decision from impl-2 to lead on the smaller arc. It checks "To shape, blocked by PA-D…" and Waits on you on the arc's row (red with 074d1a05's bundle at line 295), then follows Add a smaller arc to New arc with the arc chosen as Part of and no draft kept (red with the link's key ignored, line 302). Spec 153's Save as idea test opens New arc at `?parent=PA-999` and files the arc with no parent (556b7f66, red with the key sent as it came, line 107). `arcPage.test.ts` (keep, 1 more): `childWait` for a decision, a wait I owe, and a wait on a ticket.
- **The layout's checks.** `arcActions.test.ts` (keep, 1 more): the pinned foot's line. Spec 154 (keep): at 1280 Then put it in's choices sit right of the steps, stacked at one x; on a phone the pinned bar ends at the screen's foot under "Approve the plan?3 tickets, then Later · asks you to confirm", and the call reads "No ticket exists yet."; in Checking the first item lists its tickets under Tickets, and the leftovers are a panel of their own outside the outcome. Red with 0879fcf2's bundle at each: the choices' x, the call's line, no `arc-item-tickets`. On a phone, scrolled to the end, the page's last control and last line sit above the pinned bar (red with the body's foot padding at 0: the last line at 793 under the bar's top at 721). The parent test checks the pause panel, the chip, "Was Now 2", Held, Before, "Then none…" and the smaller arc's row (red with 540a56f0's bundle at the chip). `arcPage.test.ts` (keep, 2 more): `readyHeldWords` and `smallerPausedWords`.
- **Found for B1 (e48ab498).** An arc whose one blocked child waits on an open decision reads hill `downhill`, so the page says "Nothing waits on a person: only building is left." while PA-D1 is open. Read from the code, not diagnosed: `rollupWaits` counts a person only for a wait whose actor is human, a decision wait's is the agent that raised it, and `rollupAsks` finds none; before e48ab498 the world's ticket wait owed to lead made the arc uphill. Spec 154's building test passed "1 waits on you" and stopped at the hill's reason, on desktop and phone. With B1's 5d6efbab it passes whole ("PA-D1 is open, so part of item 1 is still being worked out."), 6/6 on desktop and phone; arcs-41 to 43 and 65 retaken with it.
### Screen 6, Needs me's arc rows (`/`, needs-me-phone.html)

**Premise, at 9c01912b.** `needs.get`'s approval row carries the ticket's title as `what`, its state, and who moved it there as `by` (`internal/wait/needs.go:129` to `:134`), and `owed_by` only with `dir=to` (`:160`), so Needs me's own rows never read `arcs_approvers`: B2-G6's way of telling an arc's approval is wrong for `needs.get` (spec 155's first run, red below). A focus proposal's row reads `what` "focus.change: <reason>" (`internal/proposal/needs.go:81`). `ticket.get` gives a ticket its nearest arc's key (`SnapshotArc`), not its title. No Check source names a quiet arc (`CheckRow.source`; `internal/needs` reads no arc).

**Built.**
- Under Approve, an approval row waiting in a state of the arc workflow that its approvers leave, on a ticket that reads as the config's arc type, is an arc's row: "Plan for KEY title" with "plan-1 will create 3 tickets · sent 08:25" (the open plan items, as the arc page counts them), or "Accept the outcome of KEY title" with "In Checking since 08:25". It opens the arc's page, not the ticket review step. The type is read because a ticket workflow may name a state the same; a ticket's approval keeps its row (the capture's PA-6).
- A focus proposal's row: its one change as its own page heads it ("PA-18 Gift cards in the phone app to Now 2", `proposalHead` over `proposal.get`'s body and `focus.get`), then its key, "focus change", the proposer and when, and its reason on a line of its own. It opens `/w/:ws/arcs/focus?proposal=KEY`.
- A decision's or a question's row whose ticket is under an arc adds "holds PA-30 in Checkout that takes gift cards" (for a question, "on PA-30 in …"): `ticket.get` of the ticket, then of its arc for the title.
- Once an arc's row shows, the list ends with "Updates from the tickets under these arcs stay on each arc’s page."
- `lib/arcNeeds.ts`, with its Vitest; `useArcItems` takes no key to read nothing.

**Plan gaps (no read gives the data), for the review.**
- B2-G25 The quiet arc's Check row ("PA-47 Order history export is quiet", Acknowledge): no Check source names a quiet arc, and Acknowledge moves a server marker, so the web cannot make the row. A server part: a `quiet_arc` Check source from the rollup's `quiet`, to the arc's planner's people or the arcs editors. Not drawn.
- Not drawn, as on the arc page: "rev-1 found it ready", "rev-1: matches the plan" and "2 leftovers settled" (no reviewer's verdict on any read); "in 2 milestones" (B2-G9); "Release 1.4" on the outcome row. The budget card is a later step's.
- Kept differences: each row keeps the product's workspace tile and Go chevron, not the asker's face; the decision row keeps the product's meta (cost, kind, asker) above the arc's line; sections keep the product's heads and empty lines.

**Tests.** `lib/arcNeeds.test.ts` (keep, 5): the arc approval by its state among the approvers' states, the focus proposal by its words, the heads, the plan line, the links, when by the clock or the day, the arc's words. Spec 155 (keep), desktop and phone 4/4: lead's Approve holds the plan row (words, line, link to the arc page in Plan review) and the focus proposal row (head, key, proposer, reason, link to its page); Decide's row names the arc; the foot; axe; the outcome row after `toChecking`, opening the arc in Checking; sam, a member at arcs none, has no arc row and no foot, with axe. Red: with the row told by `owed_by: arcs_approvers` (B2-G6 as first written), lines 44 and 77, `data-arc-row` absent on desktop and phone. Needs me's specs 47, 48, 73, 109 and 123 still pass, desktop and phone (15 passed, 4 skipped).

**Captures.** arcs-68 Needs me with the arc rows (full), 69 its first screen, 70 sam at arcs none (a ticket's approval and the decision, no arc row), in all three projects and both looks. Read (lead's view): phone Slate light arcs-68 beside the design's two phone frames (the plan, the focus proposal, the outcome and the decision's arc line in the design's words; the gaps above); Graphite dark at 1280 and WebKit at 1280 Slate light: the same rows, the foot, no theme or engine fault.

**Checks at the commit.** Typecheck 0; full Vitest 118 files, 1,053 tests; build and bundle check; guard-check 184 cases as expected; spec 155 desktop and phone 4/4; the screens test, 6 passed.

### Screen 7, Arc steps and the board, part a: the board (arc-steps-compare.html's board)

**Premise, at 3bcd0a5a.** `board.get` lists a paused arc's cards with `paused`, names each card's nearest arc in `arc`, and leaves paused cards out of a column's `count`, counting them in `paused` (this file's B1 section, "`board.get`: each card names its nearest arc…"). The web counts a column from its laid-out cards (`pages/Board.tsx`, `columnTop`'s `totals`), so a paused card was counted. Lanes are `lib/lanes.ts`'s `LaneMode` (none, holder, team, assignee, label). No board read names an arc's title or step: `Card.arc` is the key alone.

**Built.**
- Each card under an arc names it below its title, the arc's mark and key ("Arc PA-14" to a screen reader); a ticket with no arc has no line. A paused arc's card says "Paused", and "Paused · finishing" while someone holds it.
- A column's count leaves its paused cards out and its note says "1 paused" beside "1 for you"; the column's region name and the phone's state tab say it too ("ready 6 · 1 for you · 1 paused").
- *Lanes: arc*, second in the Lanes choice: a lane per arc in the focus's order (`everyArcOrder` over `focusLanes`), named by the arc's mark, key and title, then its step, "Building · paused" when a pause holds it, and a last lane "No arc", "Loose work". A card in an arc's lane has no arc line. The board reads the arcs (`useArcs`) and the focus only in Lanes: arc; until they arrive a lane shows its key.
- Kept difference: the design puts "4 paused" in the column's head beside the count and cuts the name to fit ("I." for In progress); the build keeps the name whole and says it on the column's note line, where "n for you" sits.

**Not built in part a.** Part b, the Arc workflow tab of the workflow editor (option B: Ticket workflow, Arc workflow with Steps, Moves and Required fields, Authority), is next.

**Tests.** `lib/lanes.test.ts` (keep, 2 added): lanes by arc in the focus's order with No arc last; an arc the focus does not name after those it does. Spec 156 (keep), desktop and phone 2/2: the paused card's arc line and Paused, a loose card with neither, "1 paused" in Ready's head (desktop) or its tab (phone) with the count one less than the cards drawn, "Paused · finishing" on the held card, Lanes: arc's heads (the arc in Now, then the paused arc with "Building · paused", then No arc, Loose work), no arc line in an arc's lane, axe twice. Red: with 3bcd0a5a's bundle, line 36 (`card-arc` not found). Specs 04, 101 and 102 still pass, desktop and phone.

**Captures.** arcs-71 the board with the arc marks (full), 72 Lanes: arc (full), in all three projects and both looks. Read (lead's view): 71 and 72 at 1280 Slate light beside the design's two boards (the arc line, Paused and Paused · finishing, "n paused", the lane heads and No arc in the design's words; the head's place above); phone Slate light 71 (Ready's tab with "1 paused"); WebKit Graphite dark 72: no theme or engine fault.

**Checks at the commit.** Typecheck 0; full Vitest 118 files, 1,055 tests; build and bundle check; guard-check 184 cases as expected; specs 156, 04, 101 and 102 desktop and phone, 10 passed; the screens test, 6 passed.

### Screen 7, part b: the Arc workflow tab, and "n paused" in the column's head

**"n paused" (9e0cdd9a), as the coordinator ruled.** It sits in the column's head beside the count, as the design draws it, kept whole, so the name ends in an ellipsis where the column is too narrow ("in-p… 2/6 ‖ 1 paused"); the note line no longer carries it. The region name and the phone's tab are as built. Spec 156 checks it in the head and not on the note (red with c0e881cb's bundle, line 47). arcs-71 retaken; 1280 Slate light read beside the design's head.

**Premise, at 9e0cdd9a.** config.get carries the arc workflow in force, `arc_workflow_effective`, beside the config, whose `arc_workflow` is absent while the default is in force. The editor's draft is the config (`lib/workflowDraft.ts:27`); `dirty` compares whole configs (`sameConfig`, `:346`), so an arc edit would light the Save bar. The rest would not carry one cheaply: config.validate's changes list `arc_workflow` as one section, its JSON before and after (`internal/workflow/diff.go:150-160`), so the bar would count every arc edit as one change and the review would show raw JSON, not "the changes to both"; the arc workflow has no state map (`internal/workspace/arcconfig.go:31-36`), so a removed step's `map` entry would be read as the ticket workflow's; and `rebaseDraft` walks `cfg.workflow`'s states alone (`lib/rebase.ts:138-156`).

**Built: the tab, read only, as the coordinator ruled.** Arc workflow, a tab before Authority, shows the arc workflow in force: "Arc workflow · 8 steps · 16 moves", then Steps (each step with its kind, the arcs approvers where they approve, and where an arc starts), Moves (from a step in a row to a step in a column, a tick for a move, a lock for a human-only one; each move a button that opens its rules below: its label and who makes it) and Required fields. The tab opens Moves on the plan's approval, Plan review → Building. Who comes from `arcMove` (`internal/ticket/arcs.go:22-52`): a human-only move, "A person at edit level, with a reason; never an agent"; a move out of a step the arcs approvers approve, the design's "A person at edit level, or an agent at edit and approve: the arcs permission decides"; any other, "Anyone who may move tickets", with ", once they claim the arc" where it needs a claim. The tab draws no board map and no ticket state. It says to change the arc workflow in Advanced (JSON). `sendable()` is unchanged: the draft never holds the default arc workflow, so a save never pins it.

**Not done: editing the arc workflow on the tab,** for the reasons in the premise; for the review.

**Kept differences, for the coordinator.** The tabs are flat (States and columns, Moves, Required fields, Arc workflow, Authority, Limits and timings) where the design nests 2d's three under Ticket workflow: specs 68 and 84 and the p-specs pick those tabs by name. Limits and timings stays beside Authority (not in the drawing). A move is a 44-pixel target, so the table is wider than the design's; a move not allowed is an empty cell, not an empty box; Who is per move, not one fixed sentence.

**Tests.** `lib/arcSteps.test.ts` (keep, 3): the moves by the steps' order, a shared rule once per step it leaves; who makes each move by its guards and the approvers; the tab opening on the plan's approval, not the human-only send back. Spec 156's second test (keep), desktop and phone: the head's counts, the eight steps with Plan review's approvers, no board map, Moves opening on Plan review → Building with its label and who, Done → Building's lock, "Reopen" and "with a reason", Required fields' eight rows, axe three times. Red: with c0e881cb's bundle, line 78 (no `wf-arc-head`); then axe's heading-order with the rules' heading an h3 under the page's h1 (fixed to h2).

**Captures.** arcs-73 the Arc workflow tab on Moves (full), in all three projects and both looks. Read (lead's view): 1280 Slate light beside the design's B editor: the steps, ticks and locks in the design's places, Plan review → Building open below with Approve plan and the design's Who; the differences above.

**Checks at the commit.** Typecheck 0; full Vitest 119 files, 1,058 tests; build and bundle check; guard-check 184 cases as expected; spec 156 desktop and phone, 4 passed; specs 68 and 84 desktop and phone, passed beside 156's first run (31 passed, 156's new test the 2 failed, axe, since fixed); the screens test, 6 passed.

**The coordinator's rulings on part b.** The flat tabs stand: a kept difference for the review, with arcs-73. Editing the arc workflow on the tab stays not done for the review; its reason is config.validate's Diff, which lists `arc_workflow` as one opaque JSON section.

**The tab's head (the coordinator's fix).** The ticket draft's line, "No changes. This is version N, the workflow the board uses now.", no longer shows above the Arc workflow tab (`WorkflowEditor.tsx`, `!dirty && !onArc`); there the tab's head says once where the arc workflow changes: "To change them, edit arc_workflow in Advanced (JSON)." The other tabs keep the line. Spec 156's second test checks no `wf-unchanged` on the tab and the sentence once (red with c468c853's bundle at line 81: the line showed). Checks: typecheck 0; full Vitest 119 files, 1,058 tests; build and bundle check; guard-check 184 cases as expected; specs 156, 68 and 70 desktop and phone, 30 passed (21 skipped by project); the screens test retook arcs-71 to 73 (6 passed). arcs-73 read in all six looks: no "No changes" line, the sentence once; the phone lists the moves as 44-pixel rows.

### Screen 8, Team's Arcs column, part a: the grid's column (`/team?view=connections`)

**Premise, at 0f416860.** Team's Connections grid lists connections only, each an agent's, against seven permissions (`lib/grid.ts:23`, `pages/team/Grid.tsx:358`, `:424`). An agent's arcs level is one of three connection scopes, `arcs_propose`, `arcs` and `arcs_approve`, at most one held (schema's `ConnectionRow.scopes`; plan ruling 6); connection.update confirms each one given (B1's 0f14f796). A person's level is `membership.arcs`, set by `member.update`'s `arcs` (none, propose or edit). **A defect found:** the grid's set order kept the seven scopes alone (`sorted`, `lib/grid.ts:89`), and a save sends the set whole, so any save on a row at an arcs level took the level away.

**Built.** The set order keeps the arcs scopes after the seven, so a save keeps a level it does not change. The eighth column, arcs: each cell reads its level in words, "Propose", "Edit", "Edit and approve", or "–" for none, as a 44-pixel button named "arcs for plan-1 on box-p: propose only"; it opens the four levels, team-arcs-permission.html's for an agent, None, Propose only, Edit and Edit and approve, each with the page's words, as one radio group; a pick marks the cell pending ('+' for a higher level, '−' for a lower, the grid's soft ground) and gives focus back to the cell. A level change is one change in the save bar's count; the review and a refused row's signs name it as the page's chip ("+ arcs · edit", "− arcs · propose only"), and the save confirms the level it gives, which the review's "Give … this permission?" states (POWER_WORDS for the three). A row the viewer may not change shows the words alone. The phone gives the cell a row of its own under the boxes, its levels opening from its left edge.

**Not done (part b):** the column's top box and Change permissions… offering the levels (the plan's "Edit and approve only when every ticked row is an agent": every grid row is an agent's), and the member dialog's None, Propose only or Edit for a person (`MemberDialogs.tsx:100`, `member.update`'s `arcs`).

**Kept differences, for the review.** team-arcs-permission.html draws the levels on the People and agents list, people's rows too, with a row's disclosure; the plan puts them in the connections grid (section 4, ruling 6), as built. The page calls an agent's level "apart from … its connections' permissions"; it is a connection scope, so each connection holds its own. The column head is "arcs", lower case, as the other heads are the scopes' names.

**Tests.** `lib/grid.test.ts`, "the arcs level" (keep, 3): a save keeps the level through another change; a level change is one change, names its chips and confirms the new level; none is a lower level, and the level held again drops the pending change. Red: with `sorted` keeping the seven alone, all three. Spec 157 (keep), desktop and phone: the head, three levels in words, the four levels with Propose only picked, a pick to Edit with focus back on the cell, attach on a row at Edit and approve, the review's chips and confirm words, the batch's sets and confirm (plan-1 `arcs` confirmed; plan-2 keeps `arcs_approve`), the rows after the save, axe three times. Red with c468c853's bundle, the column not built, on desktop at line 29, past its fixture: "expect(locator).toHaveText(expected) failed … element(s) not found" for `grid-arcs-head`. The Vitest's red covers the kept level.

**Checks at the commit.** Typecheck 0; full Vitest 119 files, 1,061 tests; build and bundle check; guard-check 184 cases as expected; specs 157, p37 and 102 desktop and phone, 8 passed; the screens test, arcs-74 and 75 in three projects and two looks, 6 passed.

**The connection page's Edit permissions** keeps the level; the next section has it and the web's other writers of a whole set.

### Screen 8: the arcs level where the web sends a connection's whole set

**Premise, at b5f53820.** Each web writer that sends a connection's scope set whole, read for a level held:
- **Edit permissions** (the connection page, `pages/team/Connections.tsx`, `PermissionsDialog`): **keeps the level.** It offers the six of `SCOPE_ORDER`, but its set starts as the connection's whole set, `CheckList` toggles the box clicked alone (`components/CheckList.tsx:39`), and `scopeChange` sorts without filtering (`lib/approvals.ts:784`), so a save sends the level held, unconfirmed as it is held. Shown by its Vitest: the keep green at b5f53820, red with a mutant that sends `SCOPE_ORDER`'s scopes alone. **Built:** the dialog names the level held under the boxes, "arcs · Edit: this dialog keeps it. Change it in Team's arcs column.", and its toast names it last as the grid's chip does, "box-p now has read, write, attach, arcs · edit.", where it read "arcs, read, write, attach".
- **The grid** (`pages/team/Grid.tsx`, connection.update_batch): the defect part a fixed.
- **Add agent** (`pages/team/AddAgent.tsx`): keeps the level in its set both ways. **Found, not fixed: refused** (read in the code, not run). Extending a connection at a level (connection.add_workspace) confirms its powers with `connectionConfirm`, which lists decide, propose and provision alone (`lib/approvals.ts:444`); the server confirms every power held, the levels too (`internal/identity/addworkspace.go:107`, `connection.go:194`), so the add is refused 422 `confirmation_required`. A separate connection started from one at a level carries the level, which its boxes never show, and is refused the same way. Its fix shows the level among the powers Add confirms (`AddAgent.tsx:122`): B2-G26. **Since built (R273),** in "Screen 8: an arcs level among the powers confirmed" below.
- **An enrolment's approval** (`pages/approve/RequestCard.tsx`, `approveBody`): keeps a level asked in the grant. **Found, not fixed: refused** (read in the code, not run). The card lists the asked scopes of `SCOPE_ORDER` alone, so the level is never shown, never narrowed (R220 lets the approver narrow it) and never ticked (`consequences` and `heldPowers` read the three powers alone): approving a request that asks for a level, or one that extends a connection at a level, is refused 422. B2-G27. **Since built (R273),** in the section below.
- **Add connection** (`Connections.tsx`), My tokens and the grants send a new set, where no level is held; tokens and grants refuse the levels by their enums.

| Test | Red run | Grade |
|---|---|---|
| `pages/team/PermissionsDialog.test.tsx`, "keeps the level held through a save of another permission" (jsdom; the body sent) | Green at b5f53820 (the level is kept); red with the mutant: "expected [ 'read', 'write', 'attach' ] to deeply equal ArrayContaining{…}" | Keep |
| The same file, "names the level held, and the save's words name it last" | At b5f53820: "expected undefined to be 'arcs · Edit: this dialog keeps it. Ch…'" | Keep |
| The same file, "names no level for a connection without one" | Passes at b5f53820, as it must; it holds the line to a level held | Merge into the one above if the file grows |

**Checks at the commit.** Typecheck 0; full Vitest 120 files, 1,064 tests; build and bundle check; guard-check 184 cases as expected. No spec: the Vitest renders the dialog and reads the body it sends.

**Plan gaps.** B2-G26: Add agent's extend and separate ways at an arcs level need the level among the powers it confirms. B2-G27: the enrolment card needs the asked level shown, narrowable to a lower one and ticked. Both are refusals, not losses; each needs its place on the page settled. **Both since built (R273),** in the next section.

### Screen 8: an arcs level among the powers confirmed (R273; B2-G26, B2-G27)

**Premise, at f7087603.** `connectionConfirm` (`web/src/lib/approvals.ts:444`) lists decide, propose and provision alone. Add agent's powers (`pages/team/AddAgent.tsx:122`) and both its confirms (`:151` extending, `:169` separate) read it or the same three; the card lists `SCOPE_ORDER` (`pages/approve/RequestCard.tsx:375`), and `consequences` and `heldPowers` (`approvals.ts:254`, `:239`) read the three. The server confirms every power the connection holds, the levels too (`internal/identity/addworkspace.go:107`, `connection.go:409`, `enrolment.go:1602`).

**Built.**
- The levels' names and order (`ARC_SCOPES`, `LEVEL_WORDS`, `levelOf`) live in `lib/approvals`, which `lib/grid` re-exports. `powerName` names a level as its chip, "arcs · Edit"; `sortScopes` puts a level last; `powersGiven` is `connectionConfirm`'s powers, then the level, and the grid's save uses it too.
- **Add agent (B2-G26):** its confirmation lists the level with decide, propose and provision ("arcs · Edit: plan-1 may change the focus itself, …") and sends it in confirm, both ways.
- **The enrolment card (B2-G27):** Asks for names the level ("read, write, arcs · Edit"). Under Permissions, an "arcs" row offers None and each level up to the one asked, starting at the one asked; the level chosen says its consequence, and Approve confirms it. None says "arcs · Edit was asked for. It is not granted unless you choose a level under Permissions." The Send bar names the level; a lower one is narrowed, not "not granted". A request extending a connection at a level asks its tick, as decide's.
- `PermissionConfirm` names each power by `powerName`, so the grid's confirmation says "arcs · Edit" too.

**Where the card starts (INFERRED from R273).** R273 has the level shown "ticked", narrowable down, and `initialGrant` keeps it, so the card starts at the level asked. The server's comment (`enrolment.go:1597`) says the powers "start unticked on the card", as decide, propose and provision do (`ui_decide_unticked`). Starting at None instead is `initialGrant`'s filter alone.

**Found: B2-G28, a server gap, since fixed (171afea0; "Plan gaps" below).** connection.add_workspace's contract takes decide, propose and provision in confirm (`internal/api/connection.go:274`; `ConnectionAddWorkspaceBody`) and refuses an arcs level there with 400, while the server confirms the levels (`addworkspace.go:107`) and refuses without them with 422. No client extends a connection at a level. connection.add and update_batch take the levels (`connection.go:26`, `:242`). Add agent sends the level past the type, with a comment saying why; spec 159's extend test is `test.fixme` until the contract takes the levels. Its run with the fix: 400, `[200, ['decide', 'arcs']]` received `[400, …]`. **Fixed by B1 at 171afea0** (the contract takes the levels; schema.d.ts regenerated): Add agent sends `powersGiven`'s confirm with no cast, and the extend test runs, green on desktop and phone.

**A proposal at a level (the follow-up, fixed).** At 502e22b9, `approvalRequest` (`web/src/lib/approvals.ts:508`) confirmed a connection.add or update proposal with `connectionConfirm`, so one giving a level was refused 422; the server takes a confirm listing more than it needs (`unconfirmed`, `internal/identity/connection.go:256`), and connection.add and update take the levels in confirm (`internal/api/connection.go:26`, `:242`). It now confirms `powersGiven`'s, the level last. The card already said the level's consequence (`POWER_WORDS`); its chip still names the scope ("arcs"), not "arcs · Edit".

| Test | Red run | Grade |
|---|---|---|
| Spec 159, "Add agent confirms the arcs level a separate connection keeps, with the other powers" (desktop, phone, axe) | With f7087603's bundle: connection.add `[201, …]` received `[422, ['arcs_propose', 'decide', 'read'], ['decide']]` | Keep |
| Spec 159, "the enrolment card shows the arcs level asked, narrows it …" (desktop, phone, axe) | At f7087603: the first approval `[200, ['new_agent', 'arcs']]` received `[422, ['new_agent']]` | Keep |
| Spec 159, "Add agent confirms the arcs level of a connection it extends" (desktop, phone) | At f7087603: 422, confirm `['decide']`; with the web's fix before 171afea0: 400 (B2-G28) | Keep |
| `lib/approvals.test.ts`, "starts at the arcs level asked, confirms it, and sends a lower level as narrowed" | At f7087603's lib: "expected [ 'arcs', 'read', 'write' ] to deeply equal [ 'read', 'write', 'arcs' ]" (the order; the confirm after it reads the same `consequences`) | Keep |
| Spec 159, "a proposal that gives a connection an arcs level says what it allows, and its approval confirms the level" (desktop, phone, axe) | With 502e22b9's bundle: the approval `[200, ['arcs']]` received `[422, undefined]` | Keep |
| `lib/approvals.test.ts`, "sends confirm with a connection proposal's approval", its level case | At 502e22b9's lib: "expected [ 'decide' ] to deeply equal [ 'decide', 'arcs' ]" | Keep |

**Checks.** Typecheck 0; full Vitest 120 files, 1,064 tests before the new case, its file 40 after; build and bundle check; guard-check 184 cases as expected; specs 159, 115 and 157 on desktop and phone, --workers=2: 12 passed, 2 skipped (the fixme). No captures yet of the card's arcs row or Add agent's confirmation. With the proposal's fix: typecheck 0; full Vitest 120 files, 1,065 tests; build and bundle check; guard-check 184 cases as expected; specs 159 and 97 on desktop and phone, --workers=2: 9 passed, 2 skipped (the fixme). With the cast and the fixme dropped, after 171afea0: typecheck 0; build and bundle check; guard-check 184 cases as expected; specs 159 and 115 on desktop and phone, --workers=2: 14 passed.

**Captures.** arcs-76 (Add agent's confirmation, extending), 77 and 78 (the enrolment card's arcs row as asked and at None) and 79 (a proposal giving a level), in every look; read as the shots' INDEX.md says. No design page draws them: R273 puts the level among the powers already drawn. Add agent's checklist above its confirmation lists the six permissions without the level, so a connection made the separate way keeps a level the dialog shows only in its confirmation.

**Plan gaps.** None open here: B2-G28 is fixed (171afea0).

### Screen 8: the proposal's chip and Add agent's checklist name the level

Recorded Fri  6 Nov 2026 10:35:20 GMT, at c8b39b55.

**Premise.** The proposal card's permission chip printed the scope (`pages/approve/ProposalCard.tsx:228`), so a level read "arcs" where the grid's chip and Add agent's confirmation read "arcs · Edit" (`powerName`, `lib/approvals.ts:83`). Add agent's checklist ticks the connection's set, the level in it (`pages/team/AddAgent.tsx:308`), but draws the six boxes alone (`:357`), so the level the add keeps showed only in the confirmation.

**The fixes.** The chip reads `powerName`. Under Add agent's boxes, when the set holds a level: "arcs · Edit, as box-p holds it: it applies in Atlas too. Change it in Team's arcs column." extending, and "…: the separate connection keeps it. …" for a separate connection, as the connection page's Edit permissions names a level it keeps.

| Test | Red run | Grade |
|---|---|---|
| Spec 159, the extend and separate tests' checklist line (desktop, phone) | With c8b39b55's bundle: `add-agent-arcs` not found | Keep (merged into the two tests) |
| Spec 159, the proposal test's chip (desktop, phone) | With c8b39b55's bundle: expected "arcs · Edit", received "arcs" | Keep (merged into the test) |

**Checks.** Typecheck 0; build and bundle check; guard-check 184 cases as expected; specs 159 and 97 on desktop and phone, --workers=2: 11 passed. No Vitest renders either component. Captures arcs-76 and 79 predate the fix.

### Screen 8, part b: a person's arcs permission (People and agents)

Recorded Fri  6 Nov 2026 12:17:45 GMT, at f966031f.

**Premise.** team-arcs-permission.html draws a person's level in the opened member row under People and agents, below Access's Edit and Remove (`:253` to `:278`), and an Arcs column after access in the table (`:226` to `:249`). The web's People table had no Arcs column (`pages/Team.tsx`, the columns), and a person's detail lists the memberships alone (`pages/team/Detail.tsx`). The server: member.update takes `arcs` (none, propose or edit) for a person and refuses it for an agent (`internal/workspace/member.go:285`); a body with `expected_version` and `arcs` alone is a change (`:281` refuses only a body with none of access, roles and arcs), and a body without `arcs` keeps the level stored, so the member dialog's save of access and roles leaves it as it is. An `edit` sent for an admin keeps the stored level (`:307`), and member.list reads an admin as edit (`:44`, `arcsLevel`). A save of the level held changes nothing (`:330`); the web never sends one, as Save is off until the choice differs.

**Built.**
- **The Arcs column** after Access (176 pixels, as the page's): a person's level as the page's chip, "arcs · edit" in the accent, "arcs · propose only" edged; an admin's "arcs · edit" with "as admin"; "–" for none, said "No arcs permission". Under All workspaces each of a person's levels sits beside its workspace's tile. On a phone the level has the row's third line and none hides it, last seen and the connections moving up, as the page draws it at 390. `arcsHeld` in `lib/team`.
- **The opened row** of a person, for an admin of the workspace: an Access head ("in PA, which an admin here changes"), the membership with Edit and Remove, then "Arcs permission" with the page's note and its panel (`pages/team/ArcsPermission.tsx`): None / Propose only / Edit as one radio group (native radios, so the arrow keys move the choice), "Not saved" once the choice differs from the level held, the levels' list with the page's words and the chosen one marked, what saving does on the soft ground (blend.css's `.conseq`), the hint "Nothing changes until you save. qa's access stays member.", Cancel and Save. Save sends `expected_version` and `arcs` alone, toasts, refetches the members and gives focus to the level chosen; Cancel goes back to the level held, focus on it. A version conflict refetches the list, as the member dialog's does. An operator's account link follows the panel, as the page puts it last.
- **An admin's membership** shows "arcs · edit" and "lead holds edit as an admin of PA. An admin gives the arcs permission and holds it at edit while their access is admin.", with no choice: nothing is sent.

**Kept differences and inferences, for the review.**
- The plan sets a person's level "also … in the member dialog" (section 4, section 6's Team row). The coordinator's correction puts it in the opened row as the page draws it; the member dialog keeps access and roles.
- An agent's row: its Arcs cell shows one chip for each level its live connections hold (in the scope's workspace when one is chosen), lowest first (INFERRED; the page draws one level per agent, and a level is a connection's). Its detail has no panel: the level is set in the Connections grid (part a's kept difference).
- Under All workspaces, one panel for each of a person's workspaces the viewer administers, each named "qa's arcs permission in PA" with its workspace's tile (INFERRED; the page is scoped to one workspace). A viewer who administers none sees the cell alone.
- The consequence for Propose only and None (INFERRED, in the words of the levels): "Saving lets qa propose a change to the focus as a diff, which someone at edit level approves, changes or denies. qa cannot change the focus or move an arc." and "Saving takes the arcs permission from qa: qa still sees Arcs and works an arc's tickets, but cannot propose or change the focus." Edit's is the page's; "such as PA-P9" names a waiting focus proposal when one waits (`useFocusProposals`, read only while Edit is chosen and unsaved), and is left out otherwise.
- The levels are 2 pixels under the small control's height on a wide screen, as the page draws `.seg`, and 44 on a phone or a touch screen.

| Test | Red run | Grade |
|---|---|---|
| Spec 157, "a person's arcs permission: the Arcs cell, and the opened row's levels saved with member.update" (desktop, phone, axe): the cells for an admin, none and an agent; an admin's words; the panel at None with Save off; Edit picked, Not saved, the list's mark, the consequence; Cancel back to None with focus; the arrow keys; Save's body (`arcs`, `expected_version` alone), the cell after, focus, and member.list's level | With f966031f's bundle, desktop: "expect(locator).toHaveText(expected) failed … element(s) not found" for lead's `team-arcs-cell` (line 75) | Keep |
| `lib/team.test.ts`, "the Arcs cell" (2): a person's level per workspace, an admin's as admin, none; an agent's levels from its live connections, in the scope, lowest first | At f966031f's lib, `arcsHeld` does not exist | Keep |

**Checks.** Typecheck 0; full Vitest 120 files, 1,067 tests; build and bundle check; guard-check 184 cases as expected; spec 157 on desktop and phone, --workers=2: 4 passed. Captures arcs-81 and 82 in every look, read as the shots' INDEX.md says.

### R274: Add agent's extension refused at an arcs level, in words

Recorded Fri  6 Nov 2026 12:32:04 GMT, at 3f226051.

**Premise.** Add agent extends a connection with connection.add_workspace (`pages/team/AddAgent.tsx:146`), and a refusal shows in the dialog's ProblemNotice (`:240`) as the server words it. An operator is offered the extension in any workspace (`:262`, `mayExtend`), and the server's operator branch runs arcsAdmin for the new workspace (`internal/identity/addworkspace.go:71`), which refuses 403 access_required with who_can naming its admins (`internal/identity/connection.go:247`). who_can names actors only to a member of the workspace (`internal/core/cmd.go:486`), and member.list needs membership (`internal/api/register.go:236`), so an operator who is not a member cannot learn the admins' names. The red run's notice, as an operator outside ATLAS: "Adding ATLAS to plan-1's connection c_…36Q1 changes the arcs permission in ATLAS; only an admin of every one of them gives or removes it.", "Who can: A human with a web session and access admin.", "Use a web session.": a connection ID, no name, and a fix that does not apply.

**The fix.** A refused extension of a connection holding a level is reworded (`levelRefusal`, `lib/addAgent.ts`): "Only an admin of Atlas gives an arcs level there: plan-1's connection on box-p holds arcs · Edit, which would apply in Atlas too." Its fix names the admins as who_can does: "Ask ada, Atlas's admin, to add plan-1."; "ada, bo or cy, Atlas's admins"; with nobody named, "Ask an admin of Atlas to add plan-1.". The status and code stay under Details. Any other refusal shows as before.

**For the coordinator (B2-G29).** R274 asks the fix to name the workspace's admins. The web can only when the operator is a member of the workspace; outside it (the usual case: Server admin's "Who works here?" after creating a workspace with another admin) the server names nobody, and the fix asks "an admin of Atlas". Naming them there needs who_can to name a workspace's admins to an operator, who may list every person already (person.list). **Since ruled (R276) and built:** who_can names them to an operator (41d0a24a), and the fix names them ("R276" below).

| Test | Red run | Grade |
|---|---|---|
| Spec 159, "Add agent says in words that only the workspace's admin extends a connection at an arcs level, naming them" (desktop, phone, axe): as an operator outside ATLAS, then a member of it; the 403, the notice's sentences, the connection still in PA alone | At 3f226051's bundle, desktop: the notice's sentences were the server's three above | Keep |
| `lib/addAgent.test.ts`, the refusal's words with one admin, three and none | At 3f226051's lib, `levelRefusal` does not exist | Keep |

**Checks.** Typecheck 0; `lib/addAgent.test.ts` 7 passed; build and bundle check; guard-check 184 cases as expected; spec 159 on desktop and phone, --workers=2: 10 passed. The full Vitest runs with the next step.

### Screen 8: the connection card's level, and the Access head for every viewer

Recorded Fri  6 Nov 2026 12:36:48 GMT, at 27814c14.

**Premise.** A connection's card under Team printed each permission as its scope (`pages/team/Connections.tsx:232`), so a level read "arcs_propose" where the grid's chip and the confirmations say "arcs · Propose only" (`powerName`, `lib/approvals.ts:83`). A person's opened row showed its Access head only to an admin of one of the person's workspaces (`pages/team/Detail.tsx:71`, gated on the arcs panels shown); team-arcs-permission.html draws the head above the membership for the row, whoever reads it.

**The fixes.** The card's permissions read `powerName`. The Access head shows on every person's opened row that has a membership; the arcs panel's choices stay an admin's alone (`arcs.canSet`), so another viewer sees the head and the membership, and no panel.

| Test | Red run | Grade |
|---|---|---|
| Spec 157, the person test: plan-1's card reads "arcs · Propose only" (desktop, phone) | With 27814c14's bundle, desktop: received "arcs_propose" | Keep (merged into the test) |
| Spec 157, the person test: as qa, a member, the opened row has the Access head and no arcs panel (desktop, phone) | With the head's old gate built, desktop: `team-access-head` not found (line 132) | Keep (merged into the test) |

**Checks.** Typecheck 0; full Vitest 120 files, 1,068 tests; build and bundle check; guard-check 184 cases as expected; spec 157 on desktop and phone, --workers=2: 4 passed; spec 159 with the step's bundle, desktop and phone: 10 passed.

### Screen 9, the app bar's Arcs

Recorded Fri  6 Nov 2026 12:55:31 GMT, at bc14cbdb.

**Premise.** The bar's nav ran Needs me, Decide, Board, Team, Config (`components/AppBar.tsx:213` to `:228`), and Menu's list Decide, Board, Templates (`:308`). The plan's row (arcs-plan.md:165) puts Arcs after Decide, "a workspace page as Board is", and arcs.html draws the bar so (`docs/design/arcs/arcs.html:151`). The Arcs page shows to any member of its workspace (`App.tsx:51`, no gate; `pages/Arcs.tsx:66` keeps only Change focus to a level), so the item is gated as Board is (`here`), not on the level. On a phone, Needs me's control could wrap: `.needsShort` had no `nowrap` and shrank with the switcher (`AppBar.module.css:272`); at 1,100 the nav shrank under its links (`min-width: 0`, `:72`) and Server admin ran under the bell, before Arcs too.

**The change.** Arcs after Decide in the nav and second in Menu, current on the Arcs page, Change focus and New arc (no `end`). Needs me's control never wraps or shrinks (`flex: none`, `nowrap`), with 8-pixel sides below 480 so a longer key's tile fits; the nav keeps its width, and the switcher's button follows its box (`max-width: min(260px, 100%)`), so its name gives way.

**Kept difference, since built.** The arc pages (arc-building.html and the others) mark Arcs current on an arc's own page; at this step the bar read the path alone and marked nothing on a ticket's page. Built at f3b3d7ee ("Arcs current on an arc's own page", below).

| Test | Red run | Grade |
|---|---|---|
| Spec 158, "The app bar has Arcs after Decide, current on the Arcs page, Change focus and New arc" (desktop, phone, axe): the nav's order, Menu's on a phone, current on the three paths | At bc14cbdb's build: no Arcs in the list (desktop and phone) | Keep |
| Spec 158, "No item of the app bar wraps, on a phone or where the whole nav shows": five pages, each item one line, at most 44 high, none over the next, no page scroll; at 1,280 and 1,100 on desktop | At bc14cbdb's build: phone, /team?ws=ATLAS, "Needs me, 2" wrapped; desktop at 1,100, Server admin over the bell | Keep |
| Spec 158, "A member at no arcs level has Arcs in the bar, as Board, and the page without Change focus" | At bc14cbdb's build: no Arcs link | Keep |
| Spec p35's four nav lists name Arcs | — (the lists' update) | Keep |

**Captures.** arcs-83 to 85, read beside arcs.html's bar (shots/INDEX.md).

**Checks.** Typecheck 0; full Vitest 120 files, 1,068 tests; build and bundle check; guard-check 184 cases as expected; spec 158 on desktop and phone, --workers=2: 6 passed; the bar's specs (p35, p10, 48, 02, 123, 20, 32, p21) on desktop and phone: 25 passed, 4 skipped, 4 failed, each at p35's nav lists without Arcs; p35 after its lists, desktop and phone: 5 passed.

### R276: a refusal names the admins to an operator; Add agent's separate way (B2-G30)

Recorded Fri  6 Nov 2026 13:12:57 GMT, at 5ce58647.

**Premise.** B1's 41d0a24a (R276) names a workspace's admins in who_can to an operator outside it, so spec 159's extension test, as an operator outside ATLAS, now gets "Ask ada, Atlas's admin, to add plan-1." where it expected "an admin of Atlas" (`e2e/159-arcs-level-add.spec.ts:71`). R276 also asks Add agent's separate way (member.add, then connection.add, `pages/team/AddAgent.tsx:166` to `:185`) to word connection.add's arcs-level refusal as the extension does, and the brief asked that a refused separate add not leave the agent a member with no connection.

**What the code shows: the separate way's premise does not hold.** The separate way reaches connection.add's arcsAdmin only as an admin of the workspace, who passes it:
- member.add is `registry.Admin` (`internal/api/register.go:244`) with no operator reach: the access stage needs `access == "admin"` in the workspace (`internal/core/stages.go:905` to `:911`), and `operatorReach` (`:740`) holds only for the specs marked so, the proposal ones (`register.go:578`, `:588`);
- arcsAdmin lets in the same admins (`internal/identity/connection.go:240`, `cs.admin` from the caller's memberships, `rows.go:205`).
So a member who is not an admin is refused at member.add (403 access_required, "member.add needs admin access to ATLAS"), and an operator outside the workspace gets 404: "Workspace ATLAS was not found." and "Check the key or id." (the probe, desktop: the dialog's notice in the failure's page snapshot, and `run-159-r276-red.log` timing out while waiting for connection.add, never sent). The half-done state cannot come of a level refusal: whoever member.add lets in, arcsAdmin lets in, barring a demotion between the two calls.

**Done.** Spec 159's operator case expects the names (R276), and the comments in `lib/addAgent.ts` and `AddAgent.tsx` say who_can names the admins to an operator too. Not done: the separate way's level wording and undoing the membership, both unreachable as above.

**For the coordinator (B2-G30).** An operator outside a workspace cannot add an agent there by the separate way at all, at a level or none: member.add has no operator branch, as connection.add_workspace has (`internal/identity/addworkspace.go:71`), and the dialog says "Workspace ATLAS was not found." of the workspace the page shows. Two shapes, the coordinator's call: (a) member.add gains an operator branch (server), which makes connection.add's arcsAdmin reachable and brings back R276's separate-way wording and the undo; (b) Add agent offers the separate way only to an admin of the workspace and, to an operator who is not one, says before Add that only an admin adds a member there (a design item the pages don't settle; the operator learns no names before a refusal). **Since ruled (R278): shape (b),** built in the next section.

| Test | Red run | Grade |
|---|---|---|
| Spec 159, the extension refused at a level (desktop, phone, axe): the operator outside ATLAS gets "Ask ada, Atlas's admin, to add plan-1." | 5ce58647's spec against the tree, desktop: received ada's name where it expected "an admin of Atlas" (`run-159-r276-old-spec.log`). Without 41d0a24a the server names nobody (B1's TestOperatorLearnsArcsAdmins, red at bc14cbdb) | Keep |
| A separate-way refusal test in spec 159 and its `levelRefusal` case in `addAgent.test.ts` | At 5ce58647, desktop: member.add answered 404 and connection.add was never sent | Delete: they assert an answer the server never gives |

**Checks.** Typecheck 0; `lib/addAgent.test.ts` 7 passed; build and bundle check; guard-check 184 cases as expected; spec 159 on desktop and phone, --workers=2: 10 passed.

### R278: Add agent's separate way is the workspace admin's alone (B2-G30)

**Premise.** member.add is registry.Admin with no operator reach (`internal/api/register.go:244`), and stage 2a refuses anyone outside a workspace with 404 before the access check (`internal/core/stages.go:702`), so the separate way (member.add, then connection.add, `pages/team/AddAgent.tsx`) works for the workspace's admin alone. The dialog offered it to an operator who is not one (`mayExtend` lets an operator extend any connection, and the way follows the ticks). Names before Add: who_can rides only on a refusal (ProblemDocument, a decision, an entry move), member.list and member.get are refused alike to anyone outside the workspace, and person.list's rows carry no access. So the dialog names the admins where it holds them: the new workspace's step (Server admin, "Who works in …?") knows the admin just chosen, and a member of the workspace reads them from member.list. An operator outside reads none before a refusal, and is told "an admin of Atlas" (R278 asks for the admins named; this is the gap, for the review).

**The change.**
- `lib/addAgent.ts`: `adminOnly` words it, with the connection's host when the ticks changed ("A separate connection needs plan-9 added as a member, and only an admin of Atlas adds a member there: leave the permissions as box-w holds them, or ask ada, Atlas's admin, to add plan-9.") and without one when no connection the viewer may give holds it ("Only an admin of Atlas adds a member there, and plan-9 has no connection you may give Atlas: ask … to add plan-9."). `levelRefusal` and it share `askWho`. `halfAdded` words a cancelled half add.
- `AddAgent.tsx`: to anyone but the workspace's admin (`isAdmin(ws)`), a part on the separate way shows those words in place of the host label, and Add is disabled; the extension stays offered. The admins come from the opener (`admins`, the create step's) or member.list to a member. member.add's version is kept; Cancel, Escape, Skip or the close button after a separate add made the membership and not the connection shows "plan-10 is now a member of Beta with no connection: its connection was not made. Remove it from Beta, or keep it for another try.", focused, with Keep and Remove from Beta (member.remove with that version). Either way the team, the members and the agents are read again.
- `ServerAdmin.tsx`: the create dialog hands on the admin it named, and step 2 passes it as `admins`.

| Test | Red run | Grade |
|---|---|---|
| `addAgent.test.ts`, adminOnly and halfAdded: the words with no admin, one and two, with and without a host; one agent and two | `adminOnly is not a function`, `halfAdded is not a function` before the helpers (`vt-r278-red.log`) | Keep |
| Spec 159, the separate way the admin's alone (desktop, phone, axe): the operator outside ATLAS unticks write and is told "an admin of Atlas", no host label, Add disabled; as a member of ATLAS, told ada; ticked again, the extension goes through | a414fbb7's build (`red/dist-a414`), desktop: the host label field was there (`run-159-r278-red.log`) | Keep |
| Spec 159, a cancelled half add (desktop, phone, axe): BETA's admin takes the separate way, connection.add refused (a routed 422), Escape says plan-10 is a member with no connection, Remove ends the membership | Same build: Escape closed the dialog and the words were not there | Keep |

**Checks.** Typecheck 0; build and bundle check; guard-check 184 cases as expected; the full Vitest --maxWorkers=2, 120 files, 1,070 passed; spec 159 on desktop and phone, --workers=2, 14 passed; specs 115, 101 and p18, which drive Add agent, on desktop and phone, 20 passed. Captures: arcs-86 to 88 (shots/INDEX.md), at 0f87eadd.

**For the review: the names gap stands (the coordinator, after R278).** An operator outside a workspace is told "an admin of Atlas" before Add, where R278 asks for the admins named. No read names a workspace's admins to someone outside it before a refusal (who_can rides on refusals alone; member.list and member.get refuse anyone outside; person.list's rows carry no access). A read that names them before Add is a plan gap for the review, with no server work asked in this step.

**Found, not fixed: Add agent's cancel loses an earlier agent's result** (read in the code at 14:02 GMT, not run; older than the arcs step). Add saves each chosen agent in turn and keeps each one's result in `done.current` (`pages/team/AddAgent.tsx:191` to `:237`); `onDone(result)` runs only after every agent's way succeeds (`:238`). When a later agent's way throws, the earlier agent's extension or code is kept for a retry, but Cancel, Escape, Skip or the close button go through `close` (`:139` to `:143`), which stops only for a half add and otherwise calls `onClose`: the caller is never told of the extension made or the code issued (`onDone` never called; that nothing else shows the code is inferred, not run). A fix lane's item.

### Arcs current on an arc's own page

Recorded Fri  6 Nov 2026 13:40:35 GMT, at 0f87eadd.

**Premise.** The arc pages (arc-building.html and the others) draw Arcs current on an arc's own page; the bar marks Arcs by the path alone (`components/AppBar.tsx:219`, a NavLink to `/w/<ws>/arcs`, and Menu's at `:321`), so on `/t/<key>` (`App.tsx:72`) nothing is current, an arc included. The bar is drawn by the layout (`components/Layout.tsx:107`) outside the route's page, and only the ticket page knows the ticket's type: it reads the ticket at `pages/Ticket.tsx:199` and the config at `:92`, and lays an arc out when `t.type` is the config's `arc_type` (`:522` to `:524`), after its early returns (`:357`, `:358`). A NavLink sets `aria-current` only when its own path matches, so it cannot be marked from outside.

**Plan.** The layout keeps the arc whose page shows and hands the ticket page its setter through a context; the ticket page sets its key once it knows the type is the arc type, and clears it as it goes (it remounts per ticket, `Ticket.tsx:78`). The bar's two Arcs items become Links current on the Arcs page, under it, or on `/t/<that key>`, as Decide's are (`AppBar.tsx:215`, `:317`). The path check keeps a plain ticket opened from an arc from showing Arcs current before the arc's page clears it. Verified by spec 158 (an arc ticket marks Arcs current, desktop and phone, with axe; a plain ticket marks nothing), red with 0f87eadd's build.

**The change (f3b3d7ee).** `components/arcPage.ts`: `ArcPageContext` (the layout's setter), `useArcPage(key)` (says the key while the caller shows it) and `onArcPage(path, key)`. `Layout.tsx` holds the key and provides the setter round the outlet; `Ticket.tsx` calls `useArcPage` beside `t`, with arcProps' condition (the config's arc type, a workspace, the config read). `AppBar.tsx`: Arcs, in the nav and in Menu, is a Link current on `/w/<ws>/arcs`, under it, or on the arc's own path, as Decide is on a decision's page.

| Test | Red run | Grade |
|---|---|---|
| Spec 158, "Arcs is current on an arc's own page, and nothing is on a plain ticket's" (desktop, phone, axe): the arc's page marks Arcs current, its href /w/PA/arcs, Board not; its task, reached in the app and opened afresh, marks no item | 0f87eadd's build (`red/dist-0f87`), desktop and phone: aria-current "" where "page" was expected (`run-158-arc-red.log`); the other three tests passed | Keep |
| `components/arcPage.test.tsx`: useArcPage says the key, unsays it at a change and at unmount, says nothing for a plain ticket; onArcPage holds on the arc's path alone | A mutant that never unsays and ignores the path: both failed (`vt-158-red.log`) | Keep |

The path check and the unsaying overlap: either alone keeps a plain ticket from marking Arcs once its page settles, so spec 158 does not tell them apart; the Vitest does.

**Captures.** arcs-89 (the bar on /t/PA-<n>, an arc) and arcs-90 (phone, Menu open), read beside arc-building.html's bar (`:178`, Arcs `aria-current="page"`) (shots/INDEX.md).

**Checks.** Typecheck 0; build and bundle check; guard-check 184 cases as expected (`guard-158.log`); the full Vitest --maxWorkers=2, 121 files, 1,072 passed; spec 158 on desktop and phone, --workers=2, 8 passed (`run-158-arc.log`).

### Under All workspaces, a person's arcs panels per workspace (spec 157)

Recorded Fri  6 Nov 2026 13:50:57 GMT, at 54855c87.

**Premise.** Screen 8 part b built one panel for each of a person's workspaces the viewer administers (`pages/team/Detail.tsx:53` to `:66`, `canSet` is `isAdmin(ws)` at `pages/Team.tsx:614`), each named "qa's arcs permission in PA" with its tile once the person has more than one membership (`ArcsPermission.tsx:55`, `showWs`), and no spec drove it: spec 157 ran in one workspace. No web change.

| Test | Red run | Grade |
|---|---|---|
| Spec 157, "under All workspaces, a person's opened row has a panel for each workspace the viewer administers, each with its tile and saved alone" (desktop, phone, axe): qa in PA, ATLAS (lead admin) and BETA (ada admin, lead a member): two panels, named in ATLAS and in PA with their tiles, none for BETA; Edit saved in ATLAS sends the PATCH to ATLAS, PA stays None, member.list reads edit, none, none | A mutant offering a panel in every workspace (`canSet: (ws) => !!ws`), desktop: 3 panels where 2 were expected (`run-157-all-red.log`) | Keep |

**Checks.** Typecheck 0; build and bundle check after the mutant's undoing; guard-check 184 cases as expected; specs 157 and 158 on desktop and phone, --workers=2, 14 passed (`run-157-158.log`).

### Arcs on an arc in a second workspace (spec 158)

Recorded Fri  6 Nov 2026 13:56:12 GMT, at f28e4baf.

**Premise.** The bar's Arcs links to `/w/<ws>/arcs` (`components/AppBar.tsx:171`), where `ws` is the layout's: the path's workspace before the one used last (`components/Layout.tsx:45`, `:54`). `wsFromPath` reads a ticket path's key (`lib/current.ts:11` to `:12`, `wsOfTicket`), so on `/t/ATLAS-1` the bar is ATLAS's whatever lead used last. No spec drove it: spec 158's arc was in PA, the workspace used last. No web change.

| Test | Red run | Grade |
|---|---|---|
| Spec 158, "On an arc in another workspace than the one used last, Arcs is that arc's workspace's" (desktop, phone): lead's remembered workspace is PA (`baton.workspace:lead`); on an arc in ATLAS, Arcs links to /w/ATLAS/arcs and is current, Board to /w/ATLAS/board; Arcs opens ATLAS's Arcs page, current there (6b0fd591) | A mutant whose `wsFromPath` ignores a ticket path (`red/dist-wsmut`), desktop and phone: href "/w/PA/arcs" where "/w/ATLAS/arcs" was expected (`run-158-ws-red.log`); green at the head (`run-158-ws.log`, 2 passed) | Keep |

### B2: what the review should know

Recorded Fri  6 Nov 2026 14:02:24 GMT, at 6ed70849. Screens 1 to 9 are built, each in its section above with its tests, red runs, captures and checks.

**The plan gaps, by number.**
- Closed by server work and built: G1 (R257, the level on me.get's memberships), G3 (R257, focus.get's history), G8 (`arc_workflow_effective`; the web's copy of the default is gone), G13 (R259, f825dfd5), G22 (the blocking decision's key, e86745d3; drawn at bdfedb36), G26 and G27 (R273), G28 (171afea0), G29 (R276, 41d0a24a), G30 (R278's shape (b); its names remainder below).
- Accepted as built: G2 (each arc's rollup read six at a time, R257), G4 (capacity read-only with its link to Config, R186), G5 (New arc's brief in the goal, notes, `fields.no_gos` and the parent), G7 (specs 150 to 159 with the plan's names), G9 (no milestones on the plan line), G15 (the loose row's at most as text), G16 (Arcs in Now offers 1 to 20). G6 was ruled as `owed_by: arcs_approvers`, but needs.get gives Needs me's own rows no `owed_by`, so screen 6 tells an arc's rows by the ticket's type (Screen 6's premise and its red run).
- Open, not drawn, for the review (no read gives the data; no server work asked unless named): G14 (Pause planner work), G17 (the next free agent), G18 (What it leaves as it is, on a focus proposal), G19 (Goes to the planner role; the planners free), G20 (the planner's Approach), G21 (Tell plan-1), G23 (the pause panel's since, focus version and by), G24 (the smaller arc's "pressed Shape this at…"), G25 (the quiet arc's Check row: a server part, a `quiet_arc` Check source), and R278's names before Add (below).
- No section, ruling or commit of the arcs step names B2-G10 to G12: the numbering goes from G9 (screen 1) to G13 (screen 2). The B2-G10 to G12 in slices 2c and 2d are those slices'.

**The kept differences, each in its screen's section.** Screen 1: no milestones, Who may change it lists people only, no "All N versions" link, no next free agent in Agents now. Screen 2: no next free agent or digest line in What agents will see; the loose row's own change item; Due as the browser's date field; Move and Reorder in place of drag. Screen 3: no proposer avatar beside "proposed it"; the panels' icons and the count as a badge; no holders on the Now rows; Change…'s hit area overlapping the line beside it. Screen 4: Labels as the config's checklist, no Goes to or Planners rows, no "Change focus can pause planner work", Draft saved on its own line. Screen 5: Waits and Decisions at the top of the side; Send back to shaping… and Reopen… under the strip; the plan gaps above. Screen 6: the workspace tile and Go chevron in place of the asker's face. Screen 7: the column keeps its name whole and says "n paused" on its note line, where the design cuts the name; the workflow editor's tabs flat (ruled to stand); a move a 44-pixel target; editing the arc workflow on its tab not done. Screen 8: the levels in the connections grid (plan section 4), not on the People and agents list; a person's level in the opened row, not the member dialog; "arcs" lower case in the column head. Screen 9: none left (Arcs on an arc's own page is built). R278: the half add's focused words draw the focus ring as a box round the paragraph.

**The captures not read beside their pages** (shots/INDEX.md; each the same page as one read in another look):
- screen 5: Graphite dark 42, 45, 48, 50; WebKit 42, 43, 45, 46, 65; phone 42, 46;
- screen 6: arcs-69 and 70 in every look; arcs-68 phone dark and WebKit dark;
- screen 7 part a: 71 and 72 at 1280 Graphite dark; phone 72 both looks and 71 dark; WebKit 71 both looks and 72 light;
- screen 8 part a: phone 74 and 75 below the head; 74 at 1280 both looks; WebKit 75 both looks and 74 light;
- R278: 1280 Graphite dark 87 and 88; phone 86 dark and 87 light; WebKit 86 dark, 87 both looks, 88 light;
- Arcs on an arc's own page: arcs-89 WebKit Graphite dark.
INDEX.md names none unread for screens 1 to 4, screen 8's R273 and part b captures, and screen 9's.

**The open follow-ups.**
- R278's names gap: an operator outside a workspace is told "an admin of Atlas" before Add; a read naming the admins before Add is a plan gap (R278's section).
- Add agent's cancel loses an earlier agent's extension or code (found, not fixed; R278's section).
- Editing the arc workflow on the Arc workflow tab (screen 7 part b; not done, for the review).
- A workspace key of 8 to 10 letters on a 390-pixel phone may not fit the bar beside Needs me, the bell and Menu: ATLAS fits with 5 pixels to spare (found, not measured past five letters).
- G25's server part, and the plan gaps above.

**The full web checks at 8054cdef** (Fri 6 Nov 2026 14:08:05 GMT). Typecheck 0 (`tc-final.log`); build and bundle check (`build-final.log`); guard-check 184 cases as expected (`guard-final.log`); the full Vitest --maxWorkers=2, 121 files, 1,072 passed (`vitest-final.log`); every arcs spec on desktop and phone, --workers=2: 150 to 154, 36 passed (`run-arcs-150-154.log`), and 155 to 159, 38 passed (`run-arcs-155-159.log`), 74 in all, none failed or flaky.

## B3 Integration

### Premise note

Recorded Thu  5 Nov 2026 21:45:00 GMT, at 46e04abe.

- Confirmed: the merge e3775be3 takes slice-3's head 2cdf8cd5 into arcs-build at 0a8d20ca, with 24 conflicts, each resolved keeping both sides. B1's five commits 09fc6e54 to 46e04abe follow it. `ArcsNotBuilt` (`internal/workflow/arcs.go:112`) still refuses `arc_workflow`, `arc_type` and a state's `approvers`, and `Validate` calls it first (`internal/workflow/validate.go:77`). config.change's occupied counts leave arcs out (`ticketsByState`, `internal/workspace/config.go:296`). No check named `arc_off_board` exists.
- Plan: the merge's checks, then plan section 10's B3 row in this order: the arc workflow's validation, the checks, the fixture and upgrade test, the acceptance walks, the golden sizes, the soak, the demo, the README and the integration run.
- Verification standard: gofmt, build, vet, API drift and the whole Go suite on both engines through `scripts/with-postgres.sh` (BATON_REQUIRE_PG=1), in three groups. Each behavioural change has a test that is red without it.

### The merge

e3775be3 merges slice-3 (2cdf8cd5) into arcs-build (0a8d20ca): 565 files, 24 conflicts, each resolved keeping both sides. The API files were regenerated with gen-api at the merge; API drift is clean. One fix rides the merge: `ticket.Unheld` (`internal/ticket/claimflags.go:134`) leaves out paused work, as the arcs side holds. It has no test of its own yet (B1's package; see the reds below).

The first run of the whole suite, at e3775be3 while B1's three items were still uncommitted in the tree, was red in four tests. `TestAgentApprovesFocusOnly` was fixed by B1 at 09fc6e54 and is green at 46e04abe. The other three are below.

### The merge's checks at 46e04abe

| Check | Result |
|---|---|
| `gofmt -l` | Empty |
| `go build ./...`, `go vet ./...` | Clean |
| `scripts/check-api-drift.sh` | None: `api/openapi.json` and `web/src/api/schema.d.ts` match the registry |
| `internal/app`'s import graph | Passes (in group 2) |
| Group 1 (identity, ticket, decision, core), both engines | 4 packages: 3 pass, 1 fails; 393 top-level tests pass, 2 fail, 1 skipped |
| Group 2 (app, redact, apitest, proposal, feed, claim, httpapi, entry, attach), both engines | 9 packages: 8 pass, 1 fails; 263 pass, 1 fails |
| Group 3 (every other package), both engines | 39 packages pass, 11 have no tests; 502 pass, 4 skipped |
| In all | 1,158 top-level tests pass, 3 fail, 5 skipped |

### Reds and their triage

All three are in B1's packages, so this lane records them and does not edit them.

- `internal/ticket` `TestPauseNotifiesHolders` and `TestSendBackNotifiesHolders`, both engines (`arcnotice_test.go:72` and `:162`): "impl-2 before the pause: notices ["PA-5: not moved since you worked on it in backlog: move it, or release it."]; want none". Caused by the merge: the tests' agents take claims on children in the backlog state and never move them, and slice 3's `claimed_unmoved` (`internal/item/behind.go:87`) flags an agent's claim outside an active state at once, so `notice.For` carries the behind notice before the pause. The fix is in the tests: the holders claim with `move_to` an active state, as slice 3's agents do, or `heard` reads only the pause and send-back notices.
- `internal/apitest` `TestEveryTextFieldRefusesAbsolutePath`, both engines (`s7_test.go:464`): `proposal.create` of `focus.change` is refused 403 `scope_missing`, "needs the arcs_propose scope", before the lint reads `release.name`. Caused by R256's B1-G35 (94ab2928): the test's connection holds `propose` and no arcs level. The fix is in the test: the connection it sends `focus.change` proposals with holds `arcs_propose`.

### The arc workflow's validation (B1-G15's ruling)

Built at 0b584f6e, recorded Thu  5 Nov 2026 21:52:41 GMT.

- `ArcsNotBuilt` is gone. `Validate` runs the workflow's checks on `arc_workflow` when a config sets it, each problem named under `arc_workflow` (`arcWorkflowProblems`, `internal/workflow/arcs.go`); a state's `approvers` there is `arcs` or left out. `arc_type` is checked as a type's name is, with `arc_type_taken` as before.
- `approvers` stays the arc workflow's alone: a ticket workflow's state that sets it is refused `approvers_arc_only` (an assumed name).
- While arcs are filed, config.change and config.validate refuse (`arcProblems`, `internal/workspace/arcconfig.go`): a new arc type's name, `arc_type_in_use`; an arc workflow that removes a state arcs are in, `state_in_use`, or closes or dead-ends it, `category_in_use` and `dead_end_in_use`, each named under `arc_workflow`; and one that changes such a state's approvers, `approvers_in_use`. `arc_type_in_use` and `approvers_in_use` are assumed names.

| Test · guard | Red run |
|---|---|
| `TestArcWorkflowValidated` (workflow) · `arc_workflow_valid`, `approvers_arc_only` | Before the change: every case `arcs_not_built`; with each guard off, red |
| `TestArcsConfigValidated` (workspace, both engines; replaces `TestArcsConfigRefusedUntilBuilt`) · `arc_state_in_use`, `arc_workflow_valid`, `approvers_arc_only` | Before the wiring: arc_type arc-3 saved with an arc filed; with each guard off, red |
| `TestArcTypeTaken`, `TestArcApproversNeedExit` | Changed: no `arcs_not_built`; the approvers' exit is checked on `arc_workflow` |

Checks: `go test ./internal/workflow ./internal/workspace` on both engines through with-postgres, ok; API drift none; gofmt and vet clean.

### arc_off_board (R258's B3-G3)

Built at a6248a23, recorded Thu  5 Nov 2026 22:18:10 GMT.

- Premise: plan section 3 names five arcs checks; R252 gave B1 four, and no check named `arc_off_board` existed (`git grep arc_off_board` was empty at 3872ff09). The board leaves arcs by its own guard, `board_leaves_arcs` (B1's).
- `check.ArcOffBoard(board check.Board)` (`internal/check/arcs.go`, group `arcs`, guard `arc_off_board`) reads every workspace's `board.get` through the caller's client and names an arc among its cards. The arc type is read from the stored config, `arc` when it sets none: check may not import workflow (accepted, brief of 5 Nov).
- It needs a live server, so the soak, the integration run and the walks run it. It is not in `app.Checks()` or `baton audit verify`, which read the store alone (B3-G4, accepted).

| Test · guard | Red run |
|---|---|
| `TestArcOffBoard` (check, both engines) · `arc_off_board`, `board_leaves_arcs` | With `arc_off_board` off, a board that shows the arc passes; with `board_leaves_arcs` off, the check names the arc on `board.get` as built. Four cases in `internal/check/guardcases.txt` |

### The fixture and TestUpgradeFromSlice3World

Built at a33a0e2b, recorded Thu  5 Nov 2026 22:18:10 GMT.

- The fixture `internal/apitest/testdata/3-world.json` is slice 3's world at migration 11007, made by `scripts/make-upgrade-fixture.sh --commit 2cdf8cd5 --demo slice-3.sh --world scripts/upgrade-worlds/arcs.sh`: slice 3's demo kept, then a workspace AT whose config names the types `arc` and `arc-2`, with AT-1 of type `arc`, AT-2 of `arc-2` and AT-3 a task. Slice 3 is not confirmed: if its confirmed commit differs in code from 2cdf8cd5, the fixture is made again.
- `TestUpgradeFromSlice3World` (`internal/apitest/upgrade_arcs_test.go`, both engines) loads it and asserts plan section 7's upgrade: `migrate --plan` lists 11100 and 11101; the migrations write no event; the chains, every check, `arc_off_board` and `audit verify` pass; with no focus every ticket is loose work in Now, and a fresh implementer and reviewer session each read the `ready_for=me` slice 3 gave (`[PA-3]`, pinned from the world script's output); no ticket changes type; members read no arcs level and admins edit; every connection keeps its permissions.
- The first start of the upgraded world adds slice 3's `server.restarted`, as any start with live claims does; the migrations add none (accepted, brief of 5 Nov). The loader turns 0 and 1 into booleans for PostgreSQL's BOOLEAN columns (`upgrade_test.go`).
- Owed to B1's ruling 9 migration (R258's B3-G2): the subtest "arc type of a world that named arc" skips, and `checksOwingRuling9` logs `arc_state_known` on AT-1 as owed. The migration's lane drops both.

| Test | Red run |
|---|---|
| `TestUpgradeFromSlice3World` (apitest, both engines) | With `board_leaves_arcs` off, `arc_off_board` names AT-1 and the test fails |

Checks: `go test ./internal/check -run TestArcOffBoard` and `./internal/apitest -run 'TestUpgradeFrom'` (2d's, 4's and slice 3's) on both engines through with-postgres, ok; gofmt and vet clean.

### The acceptance walks

Recorded Thu  5 Nov 2026 22:28:14 GMT.

- Premise: plan section 7's `TestArcIdeaToDone` and `TestPauseHoldsWork` did not exist (`git grep` empty); B1's `TestArcWalkVerifies` walks one arc through its workflow, and the guards the walks owe are B1's (`approve_place_atomic` and `children_open` in `internal/ticket/guards.go`, `pause_notice` in `internal/focus/handlers.go`, `pause_exception` and `arc_paused_refuses` in `internal/focus/claimcheck.go`).
- Both walks are in `internal/check/arcwalks_test.go`, beside `TestArcOffBoard`: check is B3's package, and the walks run `arc_off_board` (B3-G4). Every ticket moves by real operations; after each stage the walk runs the app's checks, `baton audit verify` and `arc_off_board` through lead's `board.get`.
- `TestArcIdeaToDone`: an arc already building at Now #1 with one ready ticket; lead files the arc and presses *Shape this*; plan-1 claims it into shaping outside Now and writes seven plan items; rev-1 reviews it READY; with Now full (`now_max` 1) lead's approval at `now:2` is refused 422 `focus_invalid` and neither the arc nor the focus moves; with room it is approved at Now #2; plan-1 makes seven children from the items, is refused Checking 409 `children_open`, waits on each child and parks the arc; impl-1 and impl-2 take each one from the top of their `ready_for=me`, Now #1's ticket first, then the children in key order, and build it to done; plan-1 finds the arc ready again, claims it and moves it to Checking; rev-1 reviews; lead accepts.
- `TestPauseHoldsWork`: PA-30 in Now with the smaller arc PA-38 under it, both approved by real moves; impl-1 claims PA-31 into in-progress; lead pauses PA-30 with PA-38 excepted; impl-1's next reply carries "PA-30 paused: finish this step, then hand off." and it hands off with release; impl-2's claim on PA-32 is refused `wip_limit_reached` (scope arc, reason `paused`, PA-30), its ready list leaves out PA-31 and PA-32 and offers PA-39, under PA-38, which it claims; on resume PA-31 leads the work nobody holds.
- Reading of "PA-31 leads the unheld group": `ticket.list` lists held and handed-off work together in place and key order, then new work (Part 3b), so the walk asserts PA-31 first among the tickets impl-2 does not hold, ahead of PA-32.

| Test · guard | Red run | Grade |
|---|---|---|
| `TestArcIdeaToDone` (check, both engines) · `approve_place_atomic`, `children_open` | Off, the refused approval answers 200 (`arcwalks_test.go:233`); off, the early move to Checking answers 200 (`:255`) | Keep |
| `TestPauseHoldsWork` (check, both engines) · `pause_notice`, `pause_exception`, `arc_paused_refuses` | Off, impl-1's reply carries no notice (`:328`); off, PA-39 is not offered while PA-30 is paused (`:336`); off, impl-2's claim under PA-30 answers 200 (`:334`) | Keep |

Checks: `scripts/guard-check.sh ./internal/check` through with-postgres (BATON_REQUIRE_PG=1): every test passes with every guard on, and 18 cases in 1 package, every case as expected; gofmt and vet clean.

### The coordinator's additions in workspace: the arc workflow in force, and workspace.get's arcs level

Recorded Thu  5 Nov 2026 22:32:28 GMT.

- `config.get` carries `arc_workflow_effective` (`api.ConfigGetOut`), the arc workflow in force: `Config.ArcWorkflowOf()`, the config's `arc_workflow` or the default when it sets none. It is beside `config`, not in it, so `config.change` never takes it back: a body that sends it is refused 400 and stores nothing.
- `workspace.get`'s membership carries the caller's arcs level (`internal/workspace/read.go`), by the rule member rows use (`arcsLevel`): an admin's edit, a person's stored level, absent for none, and an agent's none, its level being its connection's. `api.Membership.Arcs`'s doc names workspace.get beside auth.session and auth.login.
- The two `internal/api` lines are B1's package; the coordinator assigned the change here. gen-api regenerated `api/openapi.json` and `web/src/api/schema.d.ts`; B2 can drop its copy of the default arc workflow.

| Test | Red run | Grade |
|---|---|---|
| `TestConfigGetArcWorkflowEffective` (workspace, both engines) | Without the field filled: `arc_workflow_effective` empty, want the default (`arcsread_test.go:42`) | Keep |
| `TestWorkspaceGetArcsLevel` (workspace, both engines) | Without the level: lead's arcs "", want edit; ann's "" at propose (`:85`, `:93`) | Keep |

Checks: `go test ./internal/workspace ./internal/api ./internal/registry` on both engines through with-postgres, ok; gen-api, then API drift none; gofmt and vet clean.

### The golden sizes (plan section 5)

Recorded Thu  5 Nov 2026 22:56:34 GMT.

- Premise: six of section 5's rows were asserted by B1's tests at their write limits; four were measured by none: `focus.get` at 50 arcs, the arc scope's `wip_limit_reached` and `focus_invalid` against the 1,536-byte envelope (`core.RefusalBudget`), the column's `paused` count and the pause notice. Identity's `TestGoldenSizes` built its widest connection row without an arcs level, so `ConnectionRowMax` stood at 413 against CMA-G7's 424.
- `TestArcGoldenSizes` (`internal/check/arcsizes_test.go`, both engines) builds each world by real moves and reads the answer over HTTP. What a test cannot write is widened after: arc keys at the pattern's 29 characters, the workspace key at 10, handles at 40, `who_can` at `core.MaxWhoCan`'s five, counts at five digits. `focus.get` is widened through its own type, after checking that the answer marshals back to the bytes sent; the release's name is 40 six-byte escapes and each version's change 120 bytes of them. `focus_invalid` is sent keys of 29 characters, so the server's own cut is measured.

| Row | Budget | Test | Measured | Verdict |
|---|---|---|---|---|
| `focus.get`, 20 in Now and 30 paused, a release and three versions | 8,192 | `TestArcGoldenSizes` | 1,963 sent; 6,589 at the write limits | Within |
| `focus.get`, 46 exceptions that parent moves took out of their paused arcs, capacity below Now's minimums | 8,192 | `TestArcGoldenSizes` | At 9cc8b7ad: 4 warnings, one per paused arc and the minimums' (19bea517); 1,971 sent with `PA-n` keys; 6,014 at the write limits; not cut | Within; over 8 KB is an error (9cc8b7ad) |
| `focus_invalid`, 50 unknown arcs of 29 characters | 1,536 | `TestArcGoldenSizes` | 1,528: 7 violations listed, 43 counted under `omitted` (core's `violations_fit`); one violation with five 40-character `who_can` actors 870 | Within |
| `wip_limit_reached`, scope arc, reason `sent_back` (the longest) | 1,536 | `TestArcGoldenSizes` | 525 sent; 816 at the write limits | Within |
| A board column's `paused` | About 12 more | `TestArcGoldenSizes` | `,"paused":1` 11 bytes, 15 at 99,999; the paused card is out of `count` | As estimated |
| The pause notice | A reply's notices, `httpapi.NoticeBudget` 200 | `TestArcGoldenSizes` | 45 bytes sent; its member at a 29-character key 85 (`paused`), 99 (`went back to shaping`) | Within |
| A `connection.list` row with an arcs level | `ConnectionRowMax` | Identity's `TestGoldenSizes`, its widest row with `arcs_propose` | 424 bytes at version 12, both engines | **Raised to 428** (889d4b45): 424 and R182's four bytes for a six-digit version |
| The digest's focus line | 200, cut side | B1's `TestFocusLineAtLimits` (`focus/line_test.go`) | Not rerun | Asserted |
| A child's arc block | About 300, cut side | B1's `TestArcBlockBudget` (`ticket/arcblock_internal_test.go`) | Not rerun | Asserted |
| An arc's `rollup` | About 600, cut side | B1's `TestRollupBudget` (`ticket/rollup_test.go`) | Not rerun | Asserted |
| A board card with `arc` and `paused` | `CardBudget` | `TestCardTitleAtWriteLimits` (`ticket/size2c_internal_test.go`) | Not rerun | Asserted |
| `ready_for=me` rows with the place | `ReadyRowBudget` | `TestReadyRowAtWriteLimits` (`ticket/size2d_internal_test.go`) | Not rerun | Asserted |
| `focus.changed` | 2 KB | `TestChangesReplay` (`focus/validate_test.go:177`) | Not rerun | Asserted |

| Test · guard | Red run | Grade |
|---|---|---|
| Identity's `TestGoldenSizes`, its widest row with `arcs_propose` | At 413, both engines: `connection.list (ended): row 10 is 424 bytes, over 413` | Keep |
| `TestArcGoldenSizes` · `violations_fit` | Off: `focus_invalid: 7755 bytes, 50 violations listed and 0 counted` | Keep |
| `TestArcGoldenSizes` · `pause_notice` | Off: `impl-1's notices after the pause: []` | Keep |
| `TestArcGoldenSizes` · `paused_out_of_wip` | Off: `in-progress: count 1, paused 0, 1 cards` | Keep |
| `TestArcGoldenSizes`, the two `focus.get` rows and `wip_limit_reached`'s bytes | No red at the head: each measures a budget the code meets. The exceptions row is red with 19bea517's grouping and cut both off (below) | Keep |

- Fri  6 Nov 2026 04:50:04 GMT: B1's 19bea517 gives one `exception_not_inside` warning per paused arc and cuts `focus.get` to 8 KB, setting `truncated`. 9cc8b7ad makes the exceptions row an error: over 8 KB sent, or over it at the write limits when not cut. Its runs on SQLite with `go test -overlay` (`b3/c8-overlay`): with the cut alone off, the world is 1,971 bytes and the test stays green, since the grouping keeps it within 8 KB and the cut never engages; with 19bea517's `validate.go` and the cut both off, 47 warnings and 8,540 bytes sent, not cut, red at the size line (`arcsizes_test.go:176`) and at the warning count; with the grouping off and the cut on, 8,097 bytes with `truncated` set, green at the size line and red only at the count. At 9cc8b7ad both engines pass through with-postgres.
- Checks: identity's whole package on both engines through with-postgres, 137 tests passed; gen-api drift none; `scripts/guard-check.sh ./internal/check` through with-postgres: 54 tests passed with every guard on, 0 PostgreSQL skipped, and 24 cases, every case as expected; gofmt and vet clean.

### The soak with arcs (plan section 7)

Recorded Thu  5 Nov 2026 23:33:07 GMT.

- Premise: `tools/soak` (B3's) knew nothing of arcs: no arc, no focus change, and its round checks (`tools/soak/main.go:300-320`) ran neither the focus's checks each round nor `arc_off_board`. Arcs must be approved before claims under them pass (`internal/focus/claimcheck.go:47-62`, `not_approved`), so the soak's arcs are approved by real moves first. `tools/soak` may not import `internal/focus` (`internal/app/importgraph_test.go:109`), so the focus's checks are taken from `app.Checks()` by their group, `focus`.
- The world (`tools/soak/arcs.go`, `arcsBuild`): lead files five arcs in PA and takes each through Shape this, a claim into Shaping, a plan item, Plan review and the approval with a place: A1 at `now:1`, A2 at `now:2`, A3 at `next`, A4 inside A1 with no place, and A5 at `later`, which goes on through Checking to Done with no children. Eight PA pool tickets go under A1 to A4 by `link.add`'s `child-of`. The approvals write the focus, so `focus_after_approval` reads a team's history.
- The races: lead's web slots change PA's focus at the version they read (`focusChange`, weight 8 among a person's operations): a pause (A1 half the time with A4 excepted), a resume, a reorder, a move between Now and Next, an arc's at least (0 to 1) and at most (0 to 2), or the loose-work row's place, each valid by construction, so the answer is 200 at the next version (or the same, `unchanged`) or `version_conflict`. dev-1, a member at no arcs level, is refused `arcs_permission_required` with `who_can`. The agents' claims, takeovers and hand-offs on the pool run beside them; a `claim.take` refused `wip_limit_reached` with scope `arc` must name one of the soak's arcs and one of the claim check's six reasons.
- The round checks add `checkArcs`: the focus's four checks (focus replay, `focus_valid`, `arc_state_known`, `focus_after_approval`) each round, not only every `-full-check-every` rounds, and `check.ArcOffBoard` reading every workspace's `board.get` through a lead web session of its own, signing in again on a 401.
- Two judges learned arcs: I17 judges an arc's state by the default arc workflow (every state open but Done and Dropped), since the planner who shaped an arc keeps its claim while it builds (first run: "I17: PA-13 is building, with an active claim"); and a person's `claim.takeover` of a claim their own session holds is answered unchanged with that claim (`internal/claim/end.go:343`), which the judge read as a plain claim leaving the claim read active (first run: "claim.takeover of PA-4's claim …: answered (previous \"\"), but the claim is active"). That second gap predates arcs; the arcs' long-held claims made it show.

| Run | Rounds | Requests | Arcs' case checks | Result |
|---|---|---|---|---|
| SQLite, seed 7, `-full-check-every 100` | 1,000 round checks, 11 full | 20,557 in 578 s | `focus.change` applied 63, raced 1, member refused 82; claims refused under an arc: `paused` 47, `not_in_now` 43, `full` 1; own-claim takeover 2; 44 `focus.changed` | Passed: no violation, no unexpected answer, no undeclared code, no internal error |
| PostgreSQL through `scripts/with-postgres.sh`, seed 7, `-full-check-every 100` | 500 round checks, 6 full | 11,297 in 180 s | `focus.change` applied 40, member refused 36; claims refused under an arc: `not_in_now` 11, `paused` 9; 29 `focus.changed` | Passed: no violation, no unexpected answer, no undeclared code, no internal error |

- Not reached by the soak: `reserved`, `not_approved` and `sent_back` (the soak sends no arc back, and its at least is 0 or 1 on at most three arcs, under a capacity of 6). `TestAtLeastReserves`, `TestPauseHoldsWork`, `TestArcIdeaToDone` and B1's claim check tests hold them.

| Test · guard | Red run | Grade |
|---|---|---|
| The soak's `checkArcs` · `board_leaves_arcs` | `BATON_GUARD_OFF=board_leaves_arcs go run -tags guardtest ./tools/soak -engine sqlite -rounds 5`: "round 1: an arc among a workspace's board.get cards (arc_off_board): PA-17, an arc, is among PA's board.get cards", SOAK FAILED; the same run without the guard off passed 5 rounds | Keep |
| The soak's I17 for arcs and own-claim takeover judges | The first runs above, before each judge (SQLite, 200 rounds, seed 1) | Keep |

- Checks: `gofmt -l tools/soak` empty; `go vet ./tools/soak` clean.

### demo/arcs.sh (plan section 8)

Recorded Fri  6 Nov 2026 00:06:21 GMT.

- Premise: no `demo/arcs.sh` at cc2521f5; the model is `demo/slice-3.sh` (its options, trap, helpers, setup and enrolment are taken whole), and the move sequence is the acceptance walks' (`internal/check/arcwalks_test.go`). The seed makes PA-1 to PA-6, so the plan's PA-10, PA-20, PA-30, PA-38 and PA-40 are read from the server's replies, never assumed; a run gives PA-7 (Now #1), PA-10 (Next, then Now #4), PA-13 (Now #2, then paused), PA-16 inside it and PA-18 (the plan's PA-40).
- The world before step 1: PA's `limits.workspace` 5; lead takes four arcs through Shape this, a claim into Shaping, a plan item and the approval with a place, as the soak does; ready work under each; impl-2 at work under the checkout arc. Capacity 5 is what makes step 9 refuse as `reserved`: Now's at least sum to 5, and with three agents' claims held impl-3's claim leaves 1 place for the 2 the proposal keeps.
- Steps 1 to 11 as plan section 8's table, each asserting with `jq`; step 4's one command records `ticket.transitioned`, `focus.changed` and the review wait's `wait.satisfied`; in step 7 impl-1 takes the arc's first child once it is back at Now #2, so that the arc is not short at step 9 and the refusal names the proposed arc. `--keep` leaves coord-1's second proposal waiting and the arc paused with its exception, and waits for a signal (checked: started, read, stopped with SIGTERM, its temporary directory gone).
- `scripts/check-all.sh` runs it on both engines after slice 3's demo.
- Runs at d3b3ec3f: SQLite passed; PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) passed. Red runs, with the binary built `-tags guardtest` from a copy of the script: `BATON_GUARD_OFF=arc_minimum` fails step 9 ("impl-3's claim under PA-7: expected wip_limit_reached, but it succeeded"); `BATON_GUARD_OFF=children_open` fails step 11 ("plan-1's early move to Checking: expected children_open, but it succeeded").

### The README (plan section 9)

Recorded Fri  6 Nov 2026 00:06:21 GMT.

- c8b3b213: the status names the arcs step and links its plan and results; "What the arcs step adds" covers arcs and the focus, filing, shaping, approving and accepting, the focus at work, Change focus, Hold and the pause dialog, the arcs permission for people and agents, `focus.get`, `focus.change` and `focus.validate`, and the demo; slice 3's bullets become "What slice 3 built, and still works". Upgrading lists 11100 and 11101, says what the arcs upgrade keeps, and names `TestUpgradeFromSlice3World` with `3-world.json` at 11007. Present state only (R114); `tools/namescan` and `tools/checknames` pass on it.
- 44afbea1: `TestNoHistoryNotes` (R114a) was red on `internal/workspace/arcconfig.go:18` ("names the arc type anew ... the old name"), B3's comment from 0b584f6e; reworded, and green.
- 60cf66d0 (Fri  6 Nov 2026 04:50:04 GMT): upgrading names 11100 to 11102, and what the first start does in a workspace 11102 marks (its types name `arc`, it holds tickets of it, its config names no `arc_type`): the first free of `arc-2`, `arc-3` as its `arc_type`, one `config.changed` as the system, the mark cleared (R260, R264's D1). `grep -c 11102 README.md` 0 before, 2 after. `TestNoHistoryNotes` flags no line of the README; at 60cf66d0 it is red on two lines of B2's 33c51bbc, `web/src/lib/focusDraft.ts:294` and `web/src/lib/othersProposals.test.ts:4` ("since R262").

### The integration run (plan section 10's B3 row)

Recorded Fri  6 Nov 2026 04:29:16 GMT.

- On committed code: a detached worktree at arcs-build's 10d35ba7 (`10d35ba751ac8ed9ded0ba1e818231aeaacbfa1b`), outside the shared tree, its `web/node_modules` linked to the shared tree's; the Go suite's three groups, the guard check and the PostgreSQL demo and soak through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17); gofmt, build, vet, drift, `TestImportGraph` and the SQLite demo and soak without it; each step gated on load 16. 02:07 to 04:28 GMT; the guard check took 109 minutes.

| Check | Result |
|---|---|
| `gofmt -l` | Empty |
| `go build ./...`, `go vet ./...` | Clean |
| `scripts/check-api-drift.sh` | None |
| `TestImportGraph` (`internal/app`) | Passes |
| Group 1 (identity, ticket, decision, core), both engines | 4 packages pass; 397 top-level tests pass, 1 skipped |
| Group 2 (app, redact, apitest, proposal, feed, claim, httpapi, entry, attach), both engines | 9 packages pass; 268 pass |
| Group 3 (every other package), both engines | 39 packages pass, 11 have no tests; 512 pass, 4 skipped |
| In all | 1,177 top-level tests pass, none fail, 5 skipped, each asking for its variable or a built bundle (`TestReadyAtScale`, `TestBundle`, `TestRecordedPages`, `TestWriteOpenAPI`, `TestNeedsPartTimes`). Subtests skipped: `TestUpgradeFromSlice3World`'s `arc_type_of_a_world_that_named_arc` on both engines (owed, below) and `TestRuntimeRoleCannotEditEvents/sqlite` (SQLite has no roles) |
| `scripts/guard-check.sh`, every package | 1,747 cases in 43 packages, every case as expected; one MISMATCH, owed (below); 11 cases marked `ok*` |
| Web: typecheck, Vitest, build, guard-check | Clean; 1,015 tests in 113 files pass; the build and its bundle check pass; 184 cases as expected |
| `demo/arcs.sh`, SQLite and PostgreSQL | Both pass (`scripts/check-all.sh` runs it) |
| The soak, 200 rounds, SQLite and PostgreSQL | Both pass: SQLite 21 s, 3,696 requests; PostgreSQL 23 s, 3,677 requests; no violations, no unexpected errors |

- **Owed, B1:** the guard check's one MISMATCH is "every test in ./internal/apitest: 94 passed, 1 PostgreSQL skipped", with every guard on. The skip is `TestUpgradeFromSlice3World/postgres/arc_type_of_a_world_that_named_arc` (`internal/apitest/upgrade_arcs_test.go:201`), owed until B1's arc_type migration (ruling 9, R258's B3-G2) lands on arcs-build; it has not at 10d35ba7. The brief of 5 Nov (cont5) rules it owed, not a failure to fix.
- **The `ok*` rows** are slice 3's older guards (`slice-3-results.md`, check-all run 2): `code_reissued`, `request_single_use`, `supersede_once` and `wait_targets` on both engines, `text_validation` on PostgreSQL and `image_meta_caps` twice. Slice 3 counted twelve: this run's `read_detach` on PostgreSQL failed first on its own assertion (an uncancelled write's 503), not on a 500.
- No other red. The same run at d3b3ec3f, before the README, had one more: `tools/namescan` `TestNoHistoryNotes` on `internal/workspace/arcconfig.go:18`, B3's comment, fixed at 44afbea1.
- **After the run** (Fri  6 Nov 2026 04:37:15 GMT): B1's 37d04661 (migration 11102) landed on arcs-build while it ran and replaced the owed case. `internal/apitest` at 59f00353, both engines: 31 top-level tests pass, `arc_type_of_a_world_that_named_arc` passes on SQLite and PostgreSQL, and the one skip is `TestRuntimeRoleCannotEditEvents/sqlite`. So the MISMATCH should clear; the guard check was not run again at that commit.
- **The guard check of `internal/apitest` again** (Fri  6 Nov 2026 04:53:56 GMT): at arcs-build's bdfedb36 (`bdfedb36d000abf42384d0b4bfd26973261a8785`), in the detached worktree wt-arcs-int (removed after), `scripts/guard-check.sh ./internal/apitest` through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), 04:46 to 04:53 GMT: every test in `./internal/apitest` with every guard on, 96 passed, 0 PostgreSQL skipped; 51 cases, every case as expected; exit 0. The MISMATCH is cleared (log `b3/c8-guard.log`).

### The final integration run (ea8c06ad)

Recorded Fri  6 Nov 2026 23:54:21 GMT.

- On committed code: a detached worktree at arcs-build's ea8c06ad (`ea8c06adc0ac91b169c2fbfe3ffec3cf795586f7`), review round 1's fold check, outside the shared tree; its `web/node_modules` from a fresh `npm ci`, not linked. The Go suite's three groups, the guard check, the PostgreSQL demo and soak through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17); the rest without it; each step gated on load 16. 21:22 to 23:49 GMT; the guard check took 95 minutes, Playwright 23 minutes. Logs `b3/int10-*`. A run at 7844ce2b stopped when its worktree was removed during the guard check; nothing of it is recorded.

| Check | At ea8c06ad | At 10d35ba7 |
|---|---|---|
| `gofmt -l`; `go build ./...`, `go vet ./...`; `scripts/check-api-drift.sh`; `TestImportGraph` | Empty; clean; none; passes | The same |
| Group 1 (identity, ticket, decision, core), both engines | 4 packages pass; 406 top-level tests pass, 1 skipped | 397 pass, 1 skipped |
| Group 2 (app, redact, apitest, proposal, feed, claim, httpapi, entry, attach), both engines | 9 packages pass; 273 pass | 268 pass |
| Group 3 (every other package), both engines | 39 packages pass, 11 have no tests; 518 pass, 4 skipped | 512 pass, 4 skipped |
| In all | 1,197 top-level tests pass, none fail, 5 skipped, the same five as before, each asking for its variable or a built bundle. One subtest skipped: `TestRuntimeRoleCannotEditEvents/sqlite` (SQLite has no roles) | 1,177 pass; `arc_type_of_a_world_that_named_arc` skipped on both engines (owed then) |
| `TestUpgradeFromSlice3World`'s `arc_type_of_a_world_that_named_arc` | Runs and passes on SQLite and PostgreSQL (`int10-G2.json`) | Skipped |
| `scripts/guard-check.sh`, every package | 1,767 cases in 43 packages, every case as expected, no MISMATCH; `./internal/apitest` with every guard on 96 passed, 0 PostgreSQL skipped; 11 cases marked `ok*`, slice 3's older guards as listed above | 1,747 cases; one MISMATCH, owed |
| Web: typecheck, Vitest, build, guard-check | Clean; 1,076 tests in 122 files pass; the build and its bundle check pass; 184 cases as expected | 1,015 tests in 113 files; 184 cases |
| Playwright, desktop and phone, `--workers=2`, against a binary built there with its UI (`web/dist` embedded) | 871 tests: 769 passed, 1 failed (below), 101 skipped by their own conditions (48 desktop, 53 phone) | Not run |
| `demo/arcs.sh`, SQLite and PostgreSQL | Both pass | Both pass |
| `demo/arcs.sh` with a guard off: a copy of ea8c06ad's script built with `-tags guardtest`, `BATON_GUARD_OFF=arc_minimum`, SQLite | Red as it should be: "FAIL step 9: impl-3's claim under PA-7: expected wip_limit_reached, but it succeeded" (`int10-demo-guardoff-arc_minimum.log`) | Not run |
| The soak, 500 rounds | SQLite passes: 2 min 35 s, 9,294 requests, no violations, no unexpected errors. PostgreSQL red once (below), then passes: 1 min 50 s, 9,216 requests, no violations, no unexpected errors | 200 rounds; both pass |

- **Red, Playwright, intermittent; owner the coordinator (the ticket page's composer, not arcs code).** `e2e/29-ticket-keys.spec.ts:13` on desktop failed at line 90: the note typed after `a` and posted with Ctrl+Enter was not drawn as a note. The page drew it as lead's answer to impl-1's question, already answered, "a reply to a question already closed", collapsed (`int10-e2e-29-fail/error-context.md`). Earlier in the spec `r` had replied to that question and `.` opened an entry's menu, which the spec closes with Escape and does not wait on. The spec alone against the same binary, ten times on desktop and ten on phone: 20 passed (`int10-e2e-29-rerun.log`). Arcs-build's changes to `web/src/pages/ticket/Composer.tsx` and `Ticket.tsx` touch the hand-off and the arc page, not the reply or the inline composer. A card: whether a reply's answer type can reach the inline composer, or only the spec's timing.
- **Red, the PostgreSQL soak, intermittent; owner the coordinator (core's write path, not arcs code).** The first PostgreSQL soak stopped at round 404 of 500: one `link.add` retry answered 500 `internal`, detail "timeout: context deadline exceeded", pgx's wording for a statement stopped by its context, where the case wants a refusal or a 503 (`int10-soak-postgres.log`). The soak's other 19 write time-outs answered 503 busy. `internal/core/write.go`'s `classify` makes a deadline error a 503 only when the write's own deadline has passed, so a deadline from another context falls to `internal` (inferred: the server logged nothing for the request). `internal/core/write.go` and `internal/link` are unchanged on arcs-build. Run again at once, the same seed 1: 500 rounds pass (`int10-soak-postgres-rerun.log`). The soak's own runs (above) passed 500 rounds on PostgreSQL with seed 7.
- No other red.

### Plan gaps for the coordinator (B3)

- B3-G1: plan section 2's config.change row says `arc_workflow` is validated "with 2d's remap and `state_map`". The body's `state_map` is the ticket workflow's, and a map for arcs is a field of `config.change`'s body (`internal/api`, B1's). Built fail closed: a state arcs are in is kept, with its category and approvers, until they leave it. Options: keep it; or an `arc_state_map` field and the remap hook for arcs.
- B3-G2: ruling 9's upgrade, "where a workspace already has tickets of type `arc`, the upgrade sets `arc_type` to the first free of `arc-2`, `arc-3`", is not built: no migration or code sets `arc_type` (`git grep 'arc-2'` finds only `validate.go`'s refusal text). Such a workspace's tickets of type `arc` read as arcs after the upgrade. It is a migration (B1's), and `TestUpgradeFromSlice3World` asserts it.
- B3-G3: plan section 3's `arc_off_board` check is not built; R252 gave B1 the other four. It is the next of B3's checks.
- B3-G4: `arc_off_board` reads `board.get` through a live server, so it is not in `app.Checks()` or `audit verify`; the soak, the integration run and the walks run it. Accepted (brief of 5 Nov), with the arc type read from the stored config.
- B3-G5: an upgraded world's first start writes slice 3's `server.restarted`; plan section 7's "no event" holds for the migrations. Accepted (brief of 5 Nov).
- Ruled in R258: B3-G1 accepted; B3-G2 built by B1; B3-G3 built at a6248a23.
- B3-G6: "PA-31 leads the unheld group" is read as PA-31 first among the tickets impl-2 does not hold. Accepted (brief of 5 Nov).
- B3-G7: `focus.get` has no cut. With 46 exceptions that parent moves took out of their paused arcs it carries 47 warnings and is 8,540 bytes with `PA-n` keys, 14,380 at the write limits, over 8 KB; `truncated` is never set (`internal/focus/handlers.go:444`'s "at most 50 ... keeps focus.get within 8 KB" does not hold). It is B1's package. Options: group `exception_not_inside` into one warning per paused arc naming the keys that fit, as core's `KeyList` does; or cut the warnings past what fits, counted, and set `truncated`. `TestArcGoldenSizes` logs it as owed and holds a cut answer to 8 KB.
- B3-G8: `ConnectionRowMax` is 428: the 424 bytes measured at version 12, as CMA-G7 measured, and the four bytes for a six-digit version that the constant's method (R182) adds. CMA-G7's ruling names 424; with 424 a row past version 99 would be over.
- Ruled (brief of 5 Nov, cont5): B3-G7 is B1's, grouped exception warnings and a cut on `focus.get` that sets `truncated`; B3-G8 accepted, `ConnectionRowMax` stays 428 by the constant's method.
- B3-G9: plan section 8's step 8 has coord-1's direct `focus.change` refused `arcs_permission_required`. An agent's arcs level is its connection's scope, checked at stage 2a, so a connection at `arcs_propose` is refused `403 scope_missing` with `scope: arcs` before the handler; `arcs_permission_required` is a person's refusal. The demo asserts `scope_missing` (`arcs`). Either the plan's step reads `scope_missing`, or B1 maps a missing arcs scope to `arcs_permission_required`.
- B3-G10: plan section 8's cast gives the arcs permission to coord-1 alone, but a planner sees an arc in To shape in its ready list only at `arcs_propose` or above (R222, R231; `focus.ReadyFilter`), so the demo's plan-1 holds `arcs_propose`, as the walks' planner does.
- Ruled in R279: B3-G9 and G10, the server's answers stand, and the demo asserts both; recorded under "Review round 1: the fold" below.

## Review round 1: the fold

### B3: the tests and the record (R279)

Recorded Fri  6 Nov 2026 14:43:04 GMT.

- **Premise.** At 7844ce2b `TestPauseHoldsWork` filed pa31 before pa32 (`internal/check/arcwalks_test.go:315` and `316`), so key order alone put pa31 first, and the test passed under reviewer C's mutant (`review-1/C/m1`: `readyRank` without the work-in-hand group), as rerun here before the fix (`b3/fold1-s1-mutant-before.log`). `demo/arcs.sh` asserted the agent's answer at step 8 (`scope_missing`, `arcs`) and no line of it named `arcs_permission_required`. `focus.change` refuses a person below edit in its Authorize, under the guard `focus_edit_only` (`internal/focus/handlers.go`).
- **C-S1, built at 43c41d99.** `TestPauseHoldsWork` files pa32 before pa31, so only the work-in-hand group puts pa31 first among the tickets impl-2 does not hold. Red under C's mutant (`go test -overlay` with `review-1/C/m1/overlay.json`, SQLite): on resume impl-2's ready list is `[PA-3 PA-4 PA-5]`, pa32 (PA-3) first (`b3/fold1-s1-red.log`). Green at the head on SQLite and PostgreSQL.
- **C-S3, B3-G9 and G10, built at a8e67ad3: a departure from plan section 8's words.** The server's answers stand (R279): an agent's `focus.change` without the arcs scope is refused `403 scope_missing` (`scope: arcs`) at stage 2a, before the handler, and a person below edit is refused `403 arcs_permission_required` (`needed: edit`). The demo asserts both: in step 1, before lead gives pat edit, pat's `PUT /v1/workspaces/PA/focus` with the focus as it stands is refused `arcs_permission_required`, needed `edit`; in step 8 coord-1's direct change is refused `scope_missing` (`arcs`). Plan section 8's step 8 names `arcs_permission_required` for coord-1, and its cast gives the arcs permission to coord-1 alone; the demo's plan-1 also holds `arcs_propose`, since a planner sees an arc in To shape in its ready list only at propose or above (R222, R231). Red with `BATON_GUARD_OFF=focus_edit_only` and a `-tags guardtest` build, from a copy of the script: "FAIL step 1: pat's focus change without the arcs permission: expected 403, got 200" (`b3/fold1-demo-red-focus_edit_only.log`).
- **C-N3: cut line 5 is taken** (plan section 11: "WebKit runs of the new specs"). Specs 150 to 159 run on desktop and phone (74 passed at 8054cdef, "The full web checks at 8054cdef" above); WebKit is captured, at 1280, and its specs are not run.
- **Checks.** `internal/check` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): 6 top-level tests pass, none skipped, `TestPauseHoldsWork` on both engines (`b3/fold1-check-both.log`). `demo/arcs.sh` passes on SQLite and PostgreSQL (`b3/fold1-demo-sqlite.log`, `b3/fold1-demo-postgres.log`). `tools/namescan`'s `TestNoHistoryNotes` passes. The runs built the shared tree with B2's uncommitted web edits beside them; no Go package and no demo step reads `web/src`.

### B2: the screens (R279)

Recorded Fri 6 Nov 2026 15:07:45 GMT. Item 1 of B2's fold in part; the rest is listed at the end.

- **Premise.** At 7844ce2b the arc page opened Shaping and Plan review with the approval's call and the plan, and drew no summary, review, settled decisions or size; the Arcs banner read "proposes a change to the focus" over proposal.list's `what` (`web/src/pages/Arcs.tsx:100-102`); Who may change it read member.list's people alone (`Arcs.tsx:485-486`); Change focus drew arc titles as accent links (`FocusChange.tsx:275`); reviewer B measured Agents now's links at 124x19 and the arc page's plan links at 224x22 on a phone (`review-1/B/probe/notes-phone.txt`). entry.get carries a review's verdict, so B-B2 has no server part.
- **B-B1, B-B2, Settled while shaping and Size's count, built at 3b11f2ca.** In Shaping and Plan review the arc page's first panel is the summary: Goal, Status and Next step, then "Summary by" its writer, the time and "revision" with the summary's version (`ArcSummary`). Plan review's side has "What" the reviewer "said", with Ready or Not ready, from entry.get on the newest review entry, since entry.list carries no verdict. It also has Settled while shaping, from decision.list on the arc (answered), each answer read from its card, and Size's Tickets, one per open plan item. Checking's side has "Reviewed against the plan" with Matches the plan or Does not match the plan, from a review written after the plan's approval. Spec 154's new test, desktop and phone with axe: red at 8054cdef's build, with no `arc-summary` (`b2/run-154-r279-red.log`), and 8 passed at 3b11f2ca (`b2/run-154-r279.log`).
- **B-S2, B-S3, B-S4 and B-S5, built at 8579dcfb.**
  - B-S2: the banner heads the proposal as its page and Needs me do (`proposalHead`, through Needs me's `useFocusHead`, now exported), "plan-1 proposes PA-7 Checkout that takes gift cards to Next", and its line is the proposal's reason from proposal.get, then "Nothing changes until you approve it." While the proposal, the focus and the titles load, it reads "proposes a change to the focus".
  - B-S3: Who may change it adds each agent whose live connection holds an arcs level, `arcs` or `arcs_approve` under arcs · edit and `arcs_propose` under propose only ("plan-1, plan-2 propose changes"). A kept difference: connection.list gives a workspace's connections to its admins and operators, so a member who is not an admin sees the people alone (INFERRED from connection.list's contract, `internal/api/connection.go:47-55`; not run as a member).
  - B-S5: Change focus draws an arc's title plain and bold in the text colour, as the Arcs page does; its link covers the arc cell.
  - B-S4: each row's link is stretched over its row, as Needs me's is: Agents now's held ticket (its "for" time stays above the link, keeping its tooltip), Change focus's arc cell (at least 44 tall), and the arc page's ticket rows and smaller-arc rows. Set in Config is padded to 44 by 44. The test, `expect44` (`web/e2e/support/arcs.ts`), measures each target's hit area, its own box or its stretched `::after`'s, and presses its corners and centre.
  - Tests, each kept: spec 150's full (Agents now's targets, Who may change it) and refused (the banner's head and reason), spec 151's full (the title's look, every arc cell and Set in Config as targets), spec 154's building (every plan ticket as a target), and spec 152's R262 test, which now reads the banner's head. Red at 3b11f2ca's build, 10 failed (`b2/run-fold1b-red.log`): "PA-8 Gift card totals" 124x19; "Gift card total on the order" 224x22 on the phone and 545x22 at 1280; the banner's "a change to the focus"; the title underlined. Green at 8579dcfb: specs 150, 151, 152 and 154 on desktop and phone, 32 passed (`b2/run-fold1b.log`); typecheck 0 (`b2/tc-fold1b.log`); build and bundle check (`b2/build-fold1b.log`). The smaller-arc rows are stretched and not measured: spec 154's paused parent test does not call `expect44`.
- **B-S8: the unnumbered gaps, numbered after B2-G30.**
  - B2-G31, What rev-1 said, and Reviewed against the plan on Checking: built at 3b11f2ca.
  - B2-G32, Settled while shaping: built at 3b11f2ca.
  - B2-G33, Size: its Tickets built at 3b11f2ca. "Your size", Effort and Budget are not drawn: rough size has no typed home, and reviewer B proposes Effort and Budget for Later.
  - B2-G34, Against your brief, and Checking's re-run and Met lines: a card, as R279's "The undrawn facts" below.
- **The second part, recorded Fri  6 Nov 2026 15:30:19 GMT.**
- **B-B3, built at 760b569d.** Needs me tells an arc's plan or outcome by needs.get's `owed_by`, `arcs_approvers` (`arcApprovalState`, `web/src/lib/arcNeeds.ts:16`), with no state name and no ticket read, and a focus proposal by its `operation`, `focus.change`, with the proposer's reason from `reason` (`focusReason`, `:20-21`). The row's head reads proposal.get, and its line draws needs.get's reason, cut to fit. The Arcs banner already read proposal.list's operation and proposal.get's reason (8579dcfb). Reviewer C's arcNeeds.ts:20-24 case is in `arcNeeds.test.ts`: red with 5813e8d6's `arcNeeds.ts`, 3 failed (the reason taken from `what` read "For the rel…"; a focus proposal's row told by its operation alone opened no page) (`b2/vt-bb3-red.log`), green after, 6 passed (`b2/vt-bb3.log`); typecheck 0 (`b2/tc-bb3.log`); specs 150 and 155 on desktop and phone, 10 passed (`b2/run-bb3.log`).
- **B2-G24, built at 5058d56d.** A smaller arc's row on its paused parent's page says "<by> pressed Shape this today at HH:MM", from the smaller arc's own `ticket.transitioned` events (`/v1/workspaces/{ws}/events?ticket=…&types=ticket.transitioned&full`): `shapePressed` (`web/src/lib/arcPage.ts:170`) takes the newest move by a person, with no reason, out of the arc workflow's initial state into an open state. Its test in `arcPage.test.ts`: red without it, "shapePressed is not a function" (`b2/vt-g24-red.log`), green after, 18 passed (`b2/vt-g24.log`).
- **B-N1, B-N2 and B-N3, built at 5058d56d.**
  - B-N1: on a phone the arc lane's head keeps a gap after its step, so "paused" no longer runs into the count (`.laneStep`, `web/src/pages/board/Board.module.css`). It is seen in the captures; no test measures it.
  - B-N2: the at-none shots of Arcs and Needs me (arcs-60, arcs-70) are taken once every visible live mark reads Live, as the other arcs shots are (`web/e2e/zz-screens.spec.ts`).
  - B-N3: Needs me keeps a focus place with its number on one line, "to Now 2" with a no-break space (`keepPlace`, `web/src/pages/needs/rows.tsx:366`), and spec 155 asserts the no-break space.
- **Screen 3's Change…, built at 5058d56d, its test at 45ccdc00.** Change… on the focus proposal is a plain link in its sentence on a desktop and, on a phone, a 44-pixel target that its line grows to hold, with no negative margin, so it covers no other line's words (`web/src/pages/arcs/FocusProposal.module.css`). Spec 152's Change… test measures it: its box stays inside its sentence's, and on a phone `expect44` passes.
- **B-N3's and screen 3's red and green runs.** A build with 5058d56d's parent's `rows.tsx` and `FocusProposal.module.css` (`b2/build-fold1d-red.log`): specs 152 and 155 failed 4 of 14 on desktop and phone (`b2/run-fold1d-red.log`), Change…'s top 11 pixels above its sentence's (462 against 473 on the desktop) and "to Now 2" with a plain space. At 45ccdc00's build (`b2/build-fold1d.log`) the same specs passed, 14 (`b2/run-fold1d.log`). At 5058d56d specs 152, 154, 155 and 159 passed on desktop and phone (`b2/run-fold1c.log`, 34 passed; spec 155 with its new pattern, 4 passed, `b2/run-155-fold1c.log`); typecheck 0 (`b2/tc-fold1c.log`).
- **G23, the pause panel's since, focus version and by: waits on B1's fields.** focus.get gives no typed read of when a pause began, at which version or by whom. A history row (FocusVersion) carries `at`, `by`, `version`, `proposal`, `proposer` and `change`, and its change is sentences; a paused row (FocusPausedRow) carries `arc`, `at` (its rank), `except` and `finishing` (`web/src/api/schema.d.ts`). Finding the version that paused an arc would mean reading `change`'s words, which R257 forbids. B1 adds the three to FocusPausedRow, and the pause panel draws them once they land.
- **The captures, retaken at 45ccdc00's build** (the arcs screens at 1280 and on a phone, both looks, 60 passed, `b2/shots-fold1d.log`; WebKit's are from 8054cdef's build), recorded Fri  6 Nov 2026 15:39:09 GMT. Read beside their design pages:
  - Screen 1 (arcs-01, 1280 light, beside arcs.html): the banner heads the proposal "plan-1 proposes at least 2 agents on PA-7 Checkout that takes gift cards", with the proposer's reason as its line (B-S2), and Who may change it lists "plan-1, plan-2 propose changes" under arcs · propose only (B-S3), as designed.
  - Screen 2 (arcs-14, beside focus-change.html): arc titles plain and bold (B-S5), as designed.
  - Screen 5 (arcs-50 beside arc-shaping.html, arcs-44 beside plan-review.html): the summary panel comes first in Shaping and Plan review, and Size reads Tickets 3. The screens' seed writes no summary, no review and no settled decision, so the panel reads "No summary written yet." and the captures draw neither What rev-1 said nor Settled while shaping; spec 154's B-B1 and B-B2 test draws them.
  - Screen 6 and the board on a phone: "to Now 2" stays on one line (arcs-69, B-N3); arcs-70 in Graphite dark reads Live (B-N2); the arc lane's head reads "Building · paused", then "1 here · 2 in all" after a gap (arcs-72, B-N1).
  - Screen 3 on a phone (arcs-21): the read covers the page above Details, not Change…'s line, which spec 152 measures. Found there: the page's title, "Gift cards in the phone app to Now 2", leaves "2" alone on its second line, the wrap B-N3 keeps out of Needs me; not fixed in this fold.
- **The full web checks at a87c3d2c** (the web as at 45ccdc00, beside B1's uncommitted gen-api output in `web/src/api/schema.d.ts`): typecheck 0 (`b2/tc-fold1d.log`); the full Vitest --maxWorkers=2, 121 files, 1,074 passed (`b2/vitest-fold1d.log`); build and bundle check (`b2/build-fold1d-final.log`); guard-check 184 cases as expected (`b2/guard-fold1d.log`); specs 150 to 154 on desktop and phone, 38 passed (`b2/run-fold1d-150-154.log`), and 155 to 159, 38 passed (`b2/run-fold1d-155-159.log`), 76 in all, --workers=2, none failed or flaky.
- **G23, built at b395457a on B1's fields (806472f1).** The pause panel's head reads "since today 10:30 · focus version 12 · by lead", as arc-parent.html draws it, from focus.get's paused row's `paused_at`, `paused_version` and `paused_by`, never from sentences; with `paused_at` absent no line is drawn (`pausedSince`, `web/src/lib/arcPage.ts`; testid `arc-paused-since`). Its Vitest case was red without it (not a function, `b2/vt-g23-red.log`) and green after (19 passed, `b2/vt-g23.log`); spec 154 asserts the line against focus.get's paused row: red with the earlier build on desktop and phone (`b2/run-154-g23-red.log`, 2 failed, the line not found), green after (`b2/run-154-g23.log`, 8 passed); typecheck 0 (`b2/tc-g23.log`).
- **"until version", built at 12fe5ef6 (R281's G23).** The Focus panel's Before on a paused arc reads "Now 2, until version 3", as arc-parent.html's "Now 1, until version 12", from the paused row's `paused_version`; its place alone when the field is absent (`beforeWords`, `web/src/lib/arcPage.ts`). Red without it (not a function, `b2/vt-before-red.log`; spec 154 with 88b163c1's build, "Now 2" received, desktop and phone, `b2/run-154-before-red.log`), green after (20 passed, `b2/vt-before.log`; 8 passed, `b2/run-154-before.log`).
- **Screen 3's title, built at dfa5ce38.** The focus proposal page's title keeps a place with its number together ("to Now 2" with a no-break space; `keepPlace` moves to `web/src/lib/focusDraft.ts`, which Needs me's row also uses), so a phone no longer wraps "2" alone (the finding above). Spec 152 asserts the title: red with b395457a's build on desktop and phone (`b2/run-152-title-red.log`), green after (10 passed, `b2/run-152-title.log`); spec 155, 4 passed (`b2/run-155-title.log`); typecheck 0 (`b2/tc-title.log`).
- **The part b captures carry content, at 1be40b34.** The screens' seed writes plan-1's summary, a decision lead answered while shaping and rev-1's Ready review on Plan review (arcs-44), rev-1's review on Checking (arcs-47) and plan-2's summary on Shaping (arcs-50), so the panels screen 5's note said the captures lacked are drawn. Part b passed on the desktop screens in both looks (`b2/shots-content-try.log`, 2 passed); typecheck 0 (`b2/tc-shots.log`).
- **R281, may_approve for every proposal, at 88b163c1 and 84ec3f56.** The web offers Approve on a proposal only when its view's `may_approve` is true; absent means false.
  - 88b163c1: `proposalApproveProblem` (`web/src/lib/approvals.ts`) reads `may_approve` alone, never roles, scopes or a body's words: the proposal page's first draft and Send bar and the workflow editor's review read it, and a batch card's Approve is disabled without it (`web/src/pages/approve/ProposalCard.tsx`). Guard `ui_proposal_approver` is re-expressed on it (off: Approve offered whatever `may_approve` says); guard-check 184 cases as expected (`b2/guard-r281.log`). Spec 159's new case, an operator outside PA reading coord-4's proposal to give impl-4 the arcs scope there: red with dfa5ce38's build on desktop and phone (`b2/run-159-r281-red.log`, 2 failed, "You can’t approve it; you can deny it." not found), green after (`b2/run-159-r281.log`, 16 passed). `ProposalCard.test.tsx` (the batch card's Approve disabled at false and absent): red `b2/vt-r281-red.log`, green `b2/vt-r281.log` (44 passed). Typecheck 0 (`b2/tc-r281.log`).
  - 84ec3f56: the Approve tab's queue lists a proposal only when its row's `may_approve` is true (`approveQueue`); one the viewer may only deny stays reachable on its own page. The focus proposal page's Waits on you, Change… and Approve read `may_approve`, not the arcs level; at edit level without it the page offers Deny… alone, with "You can’t approve it; you can deny it." (`web/src/pages/arcs/FocusProposal.tsx`). approveQueue's case was red without it (`b2/vt-queue-red.log`, PA-P2 and PA-P3 listed), green after (54 passed, `b2/vt-queue.log`). Spec 152's new case strips `may_approve` from proposal.get for ivy at edit level, and spec 159's case now checks that proposal.list gives ops the row without `may_approve`, that ops's Approve tab reads "Nothing waits for your approval." and that PA's admin's lists it: red with 12fe5ef6's build on desktop and phone (`b2/run-r281b-red.log`, 4 failed: fp-approve found; the row listed), green after with spec 44's batch test (`b2/run-r281b.log`, 35 passed).
  - The workflow editor's review (`web/src/pages/workflow/ProposalReview.tsx:199-211`): its Deny… choice sits inside the Send bar, which renders only while `proposalState` is pending, an expired pending one counting as expired, so a decided proposal offers neither choice. Read; no change.
  - Needs me's Approve section is needs.get's rows, which carry no `may_approve`: `internal/proposal/needs.go`'s `Owed` lists every pending proposal of a workspace to its admin, and some of those `mayApprove` refuses (a connection's arcs level across workspaces they do not all administer; agent.create to a person who is not an operator). Filtering on the web would leave needs.get's counts, the digest and the board's `owed_by_me` counting rows the page hides, so the fix is the server's: for the coordinator, and built at 7daa43c4 (B1, below).
- **The captures, retaken at 84ec3f56's build** (part b, the focus proposal and Needs me at 1280, on a phone and in WebKit, both looks, 18 passed, `b2/shots-r281.log`), read beside their design pages: arcs-49 (Chromium and WebKit) beside arc-parent.html reads "since today 16:17 · focus version 3 · by lead" and Before "Now 2, until version 3"; arcs-21 beside focus-proposal.html shows Waits on you, Change… and Approve to lead, whose view carries `may_approve`; on a phone, arcs-68 beside needs-me-phone.html keeps "to Now 2" together in the focus proposal's row under Approve, and arcs-44 beside plan-review-phone.html opens with plan-1's summary. `b2/shots/INDEX.md` says what the seed now writes.
- **The full web checks at 84ec3f56:** typecheck 0 (`b2/tc-final2.log`); the full Vitest --maxWorkers=2, 122 files, 1,076 passed (`b2/vitest-final2.log`); build and bundle check (`b2/build-final2.log`); guard-check 184 cases as expected (`b2/guard-final2.log`); specs 150 to 159, 44 and 97 on desktop and phone, --workers=2, 90 passed, none failed or flaky (`b2/run-final2.log`). The other specs that open the Approve tab, which approveQueue now narrows (42, 46, 47, 56, 98, 115, p04, p28 and p33), on desktop and phone: 42 passed, 8 skipped by their device tags, none failed (`b2/run-queue-reach.log`).

### B1: the server (R279)

Recorded Fri  6 Nov 2026 15:07:34 GMT.

- **Premise.** At 7844ce2b a proposal row on needs.get carried its operation and reason only in `what`, as `<operation>: <reason>` (`internal/proposal/needs.go:80`), and an approval row carried `owed_by` only with dir=to (`internal/wait/needs.go`, `owedRow`), so the web told a focus proposal and an arc's approval by words and state names. `fitRow` cut every row's `owed_by` to 12 bytes at the write limits (`internal/needs/needs.go`).
- **B-B3 and C-S2, built at e04bb68e.** needs.get's proposal rows carry `operation` and `reason`, and its approval rows `owed_by` in either direction: `arcs_approvers` for an arc's plan or outcome, the role or `any_human` otherwise. `fitRow` never cuts an approval's `owed_by` or a proposal's `operation`; it cuts a proposal's `reason` as a question's newest entry (40 bytes, then 12), and beside a reason `what` keeps 24 bytes rather than 60, since the web draws the reason in its place (as `fitCheck` does beside a takeover's reason). Every row at the write limits still fits 360 bytes in each script: a proposal row keeps 24 to 34 bytes of `what` and, in Latin, 40 of its reason. Red before the change: `TestNeedsGoldenSizes` (an approval's `owed_by` cut to `arcs_appr…`; a proposal row at 2,059 bytes), `TestFocusApproverOwed` (operation and reason empty) and `TestArcApprovalOwedByApprovers` (lead's approval row `approve ` with no party), on SQLite and PostgreSQL (`b1/f1/s1-red-*.log`, `b1/f1/s1-red2-*.log`); green on both (`b1/f1/s1-green.log`). gen-api wrote the two fields' docs; the web's typecheck is clean (`b1/f1/s1-tsc.log`).
- **B-B2's server part: none.** entry.get returns a review entry's `verdict` (`internal/entry/read.go:283`, read from its fields column at `internal/entry/model.go:96`), and `TestReviewSubmit` reads it through entry.get (`internal/entry/review_submit_test.go:36`).
- **A-F2, built at 8717bb86.** Approving a plan and accepting an outcome take a person on the web: `arcMove`'s person branch calls `RequireHuman` before it reads the person's arcs level (`internal/ticket/arcs.go`), so a CLI session that a personal token started is refused `403 human_only` and the arc stays; agents at `arcs_approve` keep their path. `TestPersonApprovesPlanOnWeb` (reviewer A's probe 3) is red at the head (SQLite), where lead's CLI session moved the arc out of Plan review with 200 (`b1/f1/a2-red.log`), green on SQLite and PostgreSQL beside `TestAgentApprovesAtEditAndApprove` (`b1/f1/a2-green.log`), and red with `arcs_agent_approve` off on both (`b1/f1/a2-guardoff.log`; guard rows added). `internal/ticket` and `internal/check` pass whole on SQLite (`b1/f1/a2-pkgs-sqlite.log`).
- **A-F3, built at 52b9ba1f.** Reviewer A's probes 1 and 2 join identity's tests (`internal/identity/arcs_test.go`). `TestProposalApprovalArcsAdmin`: approving coord-1's proposal of its own connection at arcs in PB refuses lead, an operator who is not PB's admin (`403 access_required`), and takes ann, PB's admin. `TestArcsAdminOfEveryWorkspace`: lead, PA's admin but not PB's, is refused a connection at arcs on PA and PB. Both pass at the head; the second is red under reviewer A's mutant M1, where an admin of any one workspace passes (`review-1/A/logs/m1-probe2.log`, 201). Both are green on SQLite and PostgreSQL (`b1/f1/f3-green.log`) and red with `arcs_grant_admin` off on both (`b1/f1/f3-guardoff.log`); guard rows for both, the first's beyond R279's words.
- **A-F4, built at 857a86cc.** `canApprove` applies arcsAdmin's rule: an operator's reach approves a `connection.add` or `connection.update` proposal only when its arcs level is unchanged (`arcsChanged`, against the connection's stored scopes for an update); else only an admin of every workspace it lists (`internal/proposal/read.go`). In normal mode an operator reads and denies every proposal (`ActsOnAnyProposal`), and the server sends no approvability flag: the offer to approve is the web's `proposalApproveProblem` (`web/src/lib/approvals.ts`), so the rule is a pure helper for the web to mirror. `TestArcsChanged` is red under a mutant that never sees a change (3 of 6 cases, `b1/f1/f4-mutant.log`) and green; `internal/proposal` passes whole on both engines (`b1/f1/f4-proposal.log`). For the web: `connection.add` reads `body.scopes` (any of arcs_propose, arcs, arcs_approve) and `body.workspaces`; `connection.update` has no field for the connection's scopes before the change, other than `what`'s words, which goes to the coordinator.
- **G23 (the coordinator's addition), built at 806472f1.** focus.get's paused rows carry `paused_at`, `paused_version` and `paused_by`, from the focus version that paused the arc and kept it paused since: focus.get walks `focus.changed` back from the newest, over change lines or whole bodies, at most 1,000 versions, and a redacted version leaves them absent (`pausedSince`, `internal/focus/history.go`). `TestPausedSince` is red at the head with the fields declared and unfilled (`b1/f1/g23-red.log`) and green on both engines (`b1/f1/g23-green.log`); `TestSinceStep` holds the walk's cases; `internal/focus` passes whole on both (`b1/f1/g23-focus.log`). At the write limits the fields widen 30 paused rows by about 3 KB, so `TestArcGoldenSizes` measures focus.get's widest answer after its cut, `FitGet`, which takes the history from the oldest: 8,160 of 8,192 bytes (`internal/check/arcsizes_test.go`, B3's file). gen-api; the web typechecks.
- **ticket.transition's summary, at 2105f290.** It says a person's approval of an arc's plan or acceptance of its outcome needs a web session, as human-only edges do; gen-api; no drift (`b1/f1/reg-drift.log`).
- **may_approve (R281), built at e9e1d1a4.** proposal.get and proposal.list rows carry `may_approve`, whether the caller may approve a pending proposal, from the rule its approval runs (`mayApprove`, `internal/proposal/read.go`): a person on the web whom `canApprove` passes, with arcsAdmin's rule for a connection's arcs level, or, for a focus.change, an agent at `arcs_approve` that is a member of the proposal's workspace. An operator's reach to read and deny any proposal is not it. The field is absent when false and is set before the row's and card's cut, so the rows keep their budgets; it is for the web to read in place of A-F4's mirror. `TestMayApprove` (`internal/proposal/mayapprove_test.go`): ops, an operator outside PA, reads false on an arcs-level connection.update and true on a narrowing one, lead true on both, and each approval agrees. Red at the head (the field absent, `b1/f1/r281-may-red.log`) and under a mutant reading the operator's reach (`b1/f1/r281-may-red-mutant.log`); `internal/proposal` green whole on both engines (`b1/f1/r281-proposal.log`). gen-api; the web's typecheck is clean (`b1/f1/r281-tsc.log`).
- **whoCanApprove (R281), built at d03db794.** A refused deny's `who_can`, for a connection.add or connection.update, keeps only those of the proposal's workspace's admins whom `canApprove` passes: an admin of every workspace the connection lists, or an operator unless it changes an arcs level. `TestWhoCanApproveArcs` (same file): pat's refused deny of coord-1's proposal of impl-2's connection, on PA and PB at arcs, names ann, the admin of both, and not lead, PA's admin and an operator. Red at the head (`who_can` named ann and lead, `b1/f1/r281-who-red.log`), green on both engines (`b1/f1/r281-who-green.log`); `internal/proposal` whole on SQLite (`b1/f1/r281-who-pkg-sqlite.log`). The filter ran after WhoCan's five-name cap, so past five admins it could name fewer than could approve; the fold check moved it before the cap at 60e84cc9 (below).
- **A-F5 (R279, R282), built at 0bde2868 and 9b9320de.** A viewer holds no arcs permission. member.update refuses, on arcs (`400 validation_failed`), a level sent for a viewer or with access viewer; making a person who holds a level a viewer, with arcs left out, clears it, and member.updated records access viewer and arcs none with the access and level they were, so whoever demotes a person is not stopped by a level they may not see (guard `viewer_arcs`, `internal/workspace/member.go`). The web's member dialog sends `{access, roles}` as before. `TestViewerHoldsNoArcs` (`internal/workspace/arcs_test.go`): vic, a viewer, is refused propose and edit; bob at propose made a viewer with arcs propose is refused and unchanged; bob made a viewer answers 200 with arcs none, and the event's `was` holds member and propose. At 0bde2868 it was red at its head (a viewer given propose answered 200, `b1/f1/af5-red.log`), green on both engines (`b1/f1/af5-green.log`) and red with `viewer_arcs` off (`b1/f1/af5-guardoff.log`). At 9b9320de it is red at 0bc0e81d on both engines (the demotion refused 400 on arcs, `b1/f1/r282-red.log`), green on both (`b1/f1/r282-green.log`), and red with `viewer_arcs` off on both (`b1/f1/r282-guardoff.log`); the guard rows stand. Neither `demo/` nor `tools/soak` demotes a level holder to viewer (grep for member.update: only `demo/arcs.sh`'s arcs edit and `demo/slice-2b-followup.sh`'s proposal of admin access).
- **A-F1(a), built at 0bc0e81d.** config.change and config.validate refuse types that newly name the arc type while `arc_type` is absent: `arc_type_taken` on `arc_type`, naming the first free `arc-2`, `arc-3` and so on to set as `arc_type` (`arcTypeTaken`, `internal/workspace/arcconfig.go`, after `workflow.Validate` under guard `config_validate`). A config whose old types already named the arc type with `arc_type` absent, as the upgrade leaves a workspace whose tickets used it (R264's D1), keeps them. `TestArcTypeNamedByTypes` (reviewer A's probe 4, `internal/workspace/arctypetaken_test.go`; in workspace, where the check is, not ticket): red at the head (config.change took arc into types, 200, `b1/f1/af1-red.log`), green on both engines (`b1/f1/af1-green.log`), red under a mutant without the old config's exemption (`b1/f1/af1-red-noexempt.log`) and with `config_validate` off (`b1/f1/af1-guardoff.log`); guard rows added. `ProblemArcTypeTaken`'s comment in `internal/workflow/arcs.go` (B3's package) says so.
- **C-N1, built at 278c4729.** Guard rows for `focus_propose_only` on `TestPersonProposesFocusOnWeb` (`internal/proposal/guardcases.txt`): with the guard off, bo, a member below propose only, proposes a focus change from the web (201), red on SQLite and PostgreSQL (`b1/f1/cn1-guardoff.log`).
- **C-S5, at ef29daae.** The API reference's section B gains `arcs_permission_required`, `children_open` and `focus_invalid`, and `wip_limit_reached` its arc scope with the six reasons. With R281, A3's powers say an arcs level's proposal is approved by the same rule, `who_can` names only those it passes and proposal rows carry `may_approve`, and A10 says focus.get's paused rows carry `paused_at`, `paused_version` and `paused_by`, with its cut at the write limits. Text; no build.
- **The Owed filter (R281, the coordinator's addition), built at 7daa43c4.** needs.get's Approve rows agree with `may_approve`: of a workspace's pending proposals, `Owed` keeps for a person only those `mayApprove` passes (`approvable`, `internal/proposal/needs.go`), so an admin of the proposal's workspace no longer finds, nor counts in needs.get, the digest or `owed_by_me`, a connection's arcs level across workspaces it does not all administer, or an agent.create unless an operator. `TestOwedProposalsMayApprove` (`internal/proposal/mayapprove_test.go`): coord-1's proposal of impl-2's connection on PA and PB at arcs is an Approve row and a count for ann, the admin of both, and for neither dan, PA's admin only, nor lead, PA's admin and an operator. Red at the head (dan and lead each had the row and a count of 1, `b1/f1/owed-red.log`), green on both engines (`b1/f1/owed-green.log`).

### The fold check (review round 1)

Recorded Fri  6 Nov 2026 21:16:06 GMT.

- **whoCanApprove's cap, at 60e84cc9 (R281).** whoCanApprove keeps its approvers before who_can's cap of five, so admins the approval refuses never crowd out one it takes: `WhoCanQuery` gains `Keep` (`internal/core/cmd.go`), applied to the workspace's members before the cap, and whoCanApprove passes canApprove's rule for a connection.add or connection.update (`internal/proposal/read.go`). `TestWhoCanApproveArcs` adds five admins of PA alone whose handles come before ann's: red at 7daa43c4 on SQLite and PostgreSQL (`who_can` named nobody, `foldcheck-1/who-cap-red.log`), green on both (`foldcheck-1/who-cap-green.log`).
- **The Owed filter's agent.create, at f5cc4367.** The check's mutant, `approvable` reading every person as an operator (`foldcheck-1/mut-owed/`), passed `TestOwedProposalsMayApprove` as 7daa43c4 left it, and needs, identity and apitest, on SQLite (`foldcheck-1/mut-owed/run-sqlite.log`, `run-sqlite-2.log`). The test now pins an agent.create, an operator's to approve: lead, an operator, has its Approve row and dan, PA's admin, does not. Red under the mutant on SQLite, dan's Needs me listing PA-P2 (`foldcheck-1/mut-owed/killer-red.log`; at 752439cc the one failure in `internal/proposal`, `foldcheck-1/mut-owed/head-sqlite.log`), green at the head on SQLite and PostgreSQL (`foldcheck-1/owed-agentcreate-green.log`).
- **The Arcs banner, at 752439cc (R281).** The Arcs page's focus proposal banner shows a proposal whose `may_approve` is true, not one the arcs level edit implies, and never the viewer's own (R262), as before (`web/src/pages/Arcs.tsx`). Spec 150's refused test opens ivy, at edit, with proposal.list's rows less `may_approve`: red against 84ec3f56's build on desktop and phone, the banner drawn (`foldcheck-1/run-150-banner-red.log`), green after (2 passed, `foldcheck-1/run-150-banner-green.log`).
- **The checks at 752439cc.** On SQLite and PostgreSQL through `scripts/with-postgres.sh`: proposal, needs and workspace (`foldcheck-1/pkgs-1.log`), identity and focus (`foldcheck-1/pkgs-2.log`), ticket and check (`foldcheck-1/pkgs-3.log`, `BATON_REQUIRE_PG=1`), each passing. The web: typecheck 0 (`foldcheck-1/tc.log`), the full Vitest, 122 files, 1,076 passed (`foldcheck-1/vitest.log`), build and bundle check (`foldcheck-1/build.log`), and specs 150 to 159 on desktop and phone, 80 passed, none failed or flaky (`foldcheck-1/run-150-159.log`). The full both-engine run and the guard check are the integration run's.

### Cards after arcs

R279's cards, each with its goal. The coordinator files them on the board.

- **The arc page's Activity tells the arc's story** (B-S6): Activity shows an arc's moves, approvals, pauses and its children's progress, never "No entries yet" on an arc that has moved, and Details lists only the fields an arc's moves ask for.
- **Editing the arc workflow on its tab** (B-S7, C-S4): the workflow editor's Arc steps tab edits `arc_workflow`, as plan section 1 and BAT-D18 B put it; Advanced (JSON) stands until then.
- **The undrawn facts** (B2-G14, G17, G18, G21 and G25, Against your brief, and Checking's Met and re-run lines): each gets the read or field behind it, and its page draws it as designed.
- **Add agent names the admins before Add, and its cancel keeps what it had**: an operator outside a workspace sees its admins' names before pressing Add (R278's names gap), and cancelling Add agent keeps an earlier agent's extension or code.
- **The API reference's 20 older codes**: section B gains a row for each code `internal/problem/codes.go` declares that it lacks (reviewer C's count, besides the three arcs codes C-S5 adds).
- **R262's proposer-gone gap**: a person's proposal of any operation reads its proposer as present while they hold the standing it needs, as a `focus.change` proposal does (`internal/proposal/what.go`).
- **B1-G38, an arc filter for the feed**: the feed filtered to an arc carries its tickets' events, not only the arc's own.
- **The phone bar with long workspace keys**: a workspace key of 8 to 10 letters fits a 390-pixel phone's bar beside Needs me, the bell and Menu, measured.

## The merge with slice 3's final head

Recorded Sat  7 Nov 2026 14:40:09 GMT.

- arcs-build (cdc8e95d) merged slice 3's final head, 22649da8, at bbb77ac8, and then phase-2-build's R296 at 9d3ae403. The merge base is 2cdf8cd5, the slice 3 commit arcs was built on: arcs-build had 301 commits since, slice 3 334, and 56 files outside `docs/` changed on both sides. 28 files conflicted; each kept both sides' behaviour. The rulings doc is slice 3's text whole, then R296.

### The conflicts

| File | arcs wanted | slice 3 wanted | Kept |
|---|---|---|---|
| api/openapi.json, web/src/api/schema.d.ts | arcs' contract | slice 3's | regenerated with scripts/gen-api.sh; drift none |
| docs/phase-1/api-reference.md | arcs_permission_required, focus_invalid rows | not_author, enrolment_denied, grants_disabled, grant_exceeded; items_unsettled .. confirmation_required rows (R294) | every row of both |
| internal/api/proposal.go (2) | focus.change proposable | ticket.transition proposable (BAT-42) | both in ProposableOperations and the operation enum |
| internal/api/api_test.go, floor_test.go | focus.change in the proposable list and off the floor | ticket.transition in both | both in each list; comments name both tests |
| internal/api/ticket.go | Place (an arc's plan approval) | Proposal, ProposalKey, ProposalBody | both fields, slice 3's methods; ProposalBody leaves Place (a move into or out of a state that awaits a person is not_proposable) |
| internal/api/register.go (3) | ticket.transition's arc words, focus.changed, ticket.sent_back, children_open, arcs_permission_required, focus_invalid; proposal.approve's arcs codes | the proposal sentence, proposal.approved; required_fields_missing on proposal.approve | the union |
| internal/needs/needs.go (3) | fitCheck cuts and drops a proposal's reason | it cuts and drops a You asked answer's text | both cuts and both drops; comment names both |
| internal/notice/notice.go | evFocus, evSentBack | evRemapped | all three |
| internal/proposal/hook.go | the floor lets an agent at edit and approve approve focus.change (agentApproves, floorRefusal) | a move's refusal names its edge's role holders (R251) | arcs' condition and floorRefusal; then, for any but focus.change, slice 3's MoveRoles who_can; floorRefusal's access is approverAccess |
| internal/proposal/needs.go (4) | Approve rows filtered by approvable (mayApprove, R281); an agent's focus.change rows | move rows filled in words (R244), dropped where the person may not make the move (R246) | arcs' found/numbers/approvable (canApprove's ticket.transition case runs mayMakeMove); then the fill on the kept moves by number; a member's filter is memberApproved plus focus.change; approvable returns the kept numbers; owedMove's at dropped (move.go) |
| internal/proposal/read.go (5) | canApprove's focus.change; webReads, sessionReads; whoCanApprove's arcs branch and connection Keep; rowOf with the actor | canApprove's ticket.transition; memberApproved, approverAccess; whoCanApprove's MoveRoles | both cases; one whoCanApprove (agent.create, focus.change, then Access approverAccess with Roles MoveRoles and the connection Keep); arcs' rowOf signature |
| internal/proposal/target.go | FocusChangeIn's expected version | TicketTransitionIn's | two cases |
| internal/proposal/what.go (4) | the focus body, line and version | the move body, line and version | both in each switch |
| internal/store/store_test.go | arc_type_upgrade table | entry_mention table | both |
| internal/ticket/entries.go (2) | ReadRef reads the type (ref_reads_own_workflow) | ReadRef refuses a key naming another workspace (R246) | both: type scanned, w.key filtered; comment names both |
| internal/ticket/ready.go | takerRole on the ticket type's workflow | held work skipped by skipHeld (ready_unheld, ready_groups guards) | cfg.ForType(typ) with skipHeld |
| tools/soak/claims.go | an inline check of a takeover of one's own claim | endVerdict's "unchanged" kind, on the answer's unchanged (TestEndVerdict) | slice 3's endVerdict; arcs' inline block dropped (the same case, judged by the server's unchanged flag) |
| web/e2e/zz-screens.spec.ts | the arcs helpers | badgeWorld, serveBadges | both imports |
| web/src/components/Layout.tsx (3) | ArcPageContext and arcPage state | AskDialog, ChooseWorkspace, asking/choosing, AskContext | both imports and states; AskContext around ArcPageContext around the outlet |
| web/src/lib/approvals.ts (2) | proposalApproveProblem from the server's may_approve (R281); arcs level in approvalRequest's comment | a client rule per operation, a move's for a member | arcs' may_approve form (the server's canApprove now has the move's case); both comments |
| web/src/lib/approvals.test.ts | focus.change route | ticket.transition route; a 3-argument member test | both routes; slice 3's 3-argument lines dropped (the rule is the server's, covered by its may_approve test and proposal's tests) |
| web/src/pages/Ticket.tsx (2) | the arc page's own blocks for an arc | ProgressPanel after the summary | arcs' branch; progressPanel in the non-arc branch at both widths (the arc page follows its mock-up) |
| web/src/pages/approve/Flow.tsx, ProposalCard.tsx, requests.ts | isArcScope, levelOf, powerName, proposalApproveProblem, othersProposals | moveConfirms, MoveProposal, confirmWords, MoveConfirm, Checkbox | union of imports |
| web/src/pages/needs/rows.tsx (4) | ArcOwedRow, UnderArc, useFocusHead, ArcRowSeen; cfgRead | askedMeta, AnswerLine, LatestLine's cut, review lines | every hook before the arc row's early return; askedMeta and rowMeta with lines, UnderArc, LatestLine with cut, AnswerLine; both component sets |

- Not conflicted but fixed at the merge: `web/e2e/support/arcs.ts` imported `TO_APPROVAL` from `support/needs`, which slice 3's merge moved to `support/decision`; it imports it from there.

### The deny, and who reads a proposal (R251, R285, R296)

- **f954e0f1.** After the merge, a person's deny of their own focus change, which they read on the web (R262) but may not deny, answered 404: slice 3's R251 made every refused deny the 404 of an unknown key. Now who may not read a proposal gets not_found, and who reads it but may not deny it gets access_required with who could (`internal/proposal/life.go`). The rule is R251's and R285's, as R296 confirms; f954e0f1's message cites R251 alone, and the deny's comment cites both. `TestPersonWithdrawsFocusOnWeb` was red with the 404 before it.
- Two arcs tests follow slice 3's rules (R296): `TestWhoCanApproveArcs`, where pat, who may not read the connection proposal, gets the 404 with no who_can; and `TestAgentApprovesFocusOnly`, which sends `ticket.transition`, now proposable, on a ticket that exists.
- whoCanApprove's connection filter (R281) stays (R296): no deny refusal reaches it now, and approve refusals do.
- **f8b69b32, a session's deny of its own proposal.** `TestSessionDeniesOwnProposal` (`internal/proposal/floor_test.go`): coord-1's session proposes a config change, reads it, and denies it; `proposal.deny` is a floor operation, so the floor refuses it 403 human_only before the deny's read check, the proposal stays pending, and coord-1 withdraws it. Red with the binary built `-tags guardtest`: `BATON_GUARD_OFF=floor_op` gives 403 access_required from the credential check; `BATON_GUARD_OFF=floor_op,cred_kind` gives the 404, though the session reads its own proposal. Passes on SQLite and PostgreSQL. Grade: keep.
- For the coordinator: the deny's read check asks `webReads` alone, so a session that reads its own proposal would get the 404 if the floor admitted sessions. While `proposal.deny` is a floor operation no session reaches it.

### The arc page (R296)

- The arc page keeps its mock-up, with no claim progress panel: the ticket page draws slice 3's `ProgressPanel` for every ticket but an arc, at both widths. Whether an arc an agent holds should show slice 3's progress notes is BAT-103.

### The migrations

- The pins stay: `05_released_test.go` keeps 00001 to 08201, 08202, 08203 and 11000 to 11007, with `lastReleased` 11007. Arcs' 11100, 11101 and 11102 stay unpinned; the coordinator pins them at release. `TestNoMigrationBelowReleased` and `TestReleasedMigrationsUnchanged` pass.
- The upgrade tests' plan checks apply exactly what is pending, arcs' migrations included: from 2d's world 08202, 08203, 11000 to 11007, then 11100 to 11102; from the 08203 world 11000 to 11007, then 11100 to 11102; from slice 3's world 11100 to 11102.
- **Slice 3's world remade (85cd1862, R296).** `internal/apitest/testdata/3-world.json` is made again by `scripts/make-upgrade-fixture.sh --commit 22649da8 --demo slice-3.sh --world scripts/upgrade-worlds/arcs.sh`, after slice 3's check-all on 22649da8 passed: migration 11007, 175 events, and the same ready lists as before (PA-3 for a fresh implementer and reviewer). Its dump now holds `entry_mention`, with no row: `TestUpgradeFromSlice3World` was red on it ("the upgrade fixture has a table entry_mention that the loader does not insert") until `slice3World` loads that table, then passed on SQLite with `arc_type_of_a_world_that_named_arc`.

### The checks

| Check | Result |
|---|---|
| `gofmt -l`; `go build ./...`; `go vet ./...`; `scripts/check-api-drift.sh`; `TestImportGraph` | Empty; clean; clean; no drift; passes |
| Web typecheck; `npm run build` with its bundle check; Vitest `approvals.test.ts` | Clean; passes; 42 pass |
| The conflicted packages (api, needs, notice, proposal, store, ticket, tools/soak), SQLite and PostgreSQL through `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 40m` | 7 packages pass; 267 top-level tests pass, none fail, 2 skipped by their own conditions (`TestNeedsPartTimes`, `TestReadyAtScale`) |
| Their callers (app, attach, check, claim, decision, digest, entry, focus, httpapi, item, link, wait), the same way | 11 packages pass, httpapi fails; 306 pass, 1 fails: `TestEverySchemaRefusalFits` (below) |
| The migrations and the upgrade tests (`internal/store/migrations`, `internal/apitest`), the same way | Both pass; 37 top-level tests pass, none fail or skip. `TestUpgradeFrom2dWorld`, `TestUpgradeFrom08203World` and `TestUpgradeFromSlice3World` pass, its `arc_type` case on SQLite and PostgreSQL |
| The full Vitest, `--maxWorkers=2` | 141 files, 1 fails; 1,277 tests, 7 fail, 1,270 pass. The 7 are in `AskedRows.test.tsx` (below) |
| The web guard-check | Fails: the same 7 tests, with every guard on |
| `demo/arcs.sh`, SQLite and PostgreSQL | Passes on both |
| The soak, 500 rounds, seeds 1 and 7, SQLite and PostgreSQL | All four pass: 11,227 to 11,287 requests and 6,049 to 6,242 commits each; no internal error, undeclared code or unknown commit outcome |
| Playwright, desktop and phone, `--workers=2`, on a binary built with the UI at a4f48c6c: arcs' 150 to 159; the ask dialog's 124, 127 and 131; Needs me's rows, 47, 123, 128, 129 and 135; Approve's 42, 44, 69, 83 and 140; the ticket page's 25 and 29 | 171 pass, 2 fail, 24 skipped. The 2 are `140-move-proposal.spec.ts` on desktop and phone (below) |
| Playwright's screens, `zz-screens.spec.ts` on screens and screens-phone | 132 pass |

- **Red: `TestEverySchemaRefusalFits`, a merge interaction; owner the coordinator (R295's texts).** `ticket.transition`'s body now holds arcs' `place`, slice 3's `confirm_review` and phase-2-build's `proposal`. A body with every field wrong gives 12 violations in a 1,427-byte refusal, nothing omitted, over the 1,382 bytes (1,536 less 10%) R295 allows. The violations, with their details' lengths in characters: key 48, confirm_open_waits 16, confirm_review 16, confirm_wip 16, expected_version 5, fields 17, idempotency_key 35, place 37, proposal 49, reason 14, summary 96 (60 unexpected properties, three named), to 13. R295 says the schema check's texts get shorter, but not which; naming one unexpected property instead of three saves about 44 bytes of the 45 needed, with no spare. The merge left the texts as slice 3 made them. It fails on either engine, so check-all fails at this test.

### R300's two fixes

Recorded Sat  7 Nov 2026 17:31:24 GMT.

- **A schema refusal names a known format, not its pattern (1cfaae39).** A violation of a ticket key, a proposal key, a decision key, a workspace key, a handle, an attachment id, an entry id or an idempotency key says what the field must be, for every operation, a multipart upload's path included. The ticket key gives its example, "must be a ticket key, like PA-7", as R300 words it; the others name their format alone. With "like PA-P7" on the proposal key, ticket.transition's worst body would be 1,388 bytes by its violations' lengths, over 1,382. The 128-character pattern names an idempotency key only on `idempotency_key`, since an evidence key and an id share it; a batch's key keeps its pattern, which says its 125. A pattern with no name keeps "must match P". The naming runs after `oneLimit`, which reads the pattern for its limit, and before the entries are grouped, so "50 entries (0, 1, 2 and 47 more): must be a workspace key".
  - The test: `TestEverySchemaRefusalFits` lists the formats it knows, fails a refusal that gives a known format's pattern, and requires each name to be said by some operation; its size failure prints the refusal. `TestSchemaRefusalFits` follows the workspace key's words.
  - Red: the callers' run above (1,427 bytes over 1,382), and the two tests on the code before the fix: `TestSchemaRefusalFits` on the workspaces wording; `TestEverySchemaRefusalFits` on each known format's pattern in every operation's refusal, on each name unsaid, and on ticket.transition's 1,427 bytes. Green with the fix.
- **An arc row's reads run only for an arc row (7a571c90).** In the merged rows, the hooks above the early return already read nothing for a row that isn't an arc's: the config is read for an approval or a review row, the ticket and members for a review row, and the focus head inside the arc's own row. The extra read was the line naming a ticket's arc, which read the ticket for every decision and question row, slice 3's You asked rows included, and took the tests' mocked ticket read, so Accept saw a free ticket and moved it. It now shows only on an owed row, where the design draws it (Decide); 155's and the screens' checks of it are owed rows.
  - Red: the full Vitest above, 7 failing in `AskedRows.test.tsx`. Green: that file's 13 pass.

### The checks after the fixes (7a571c90)

| Check | Result |
|---|---|
| `gofmt -l`; `go build ./...`; `go vet ./...`; `scripts/check-api-drift.sh` | Empty; clean; clean; no drift |
| `internal/httpapi`, SQLite and PostgreSQL through `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 40m` | Passes; 30 top-level tests pass, none fail or skip, 22 subtests on each engine. No other package pins a violation's words |
| The full Vitest, `--maxWorkers=2` | 141 files, 1,277 tests pass |
| The web guard-check | 187 cases as expected |
| Playwright, the same 25 specs, desktop and phone, `--workers=2`, on a binary rebuilt with the UI at 7a571c90 | 171 pass, 2 fail, 24 skipped: `140-move-proposal.spec.ts` on desktop and phone, as before |

### Red for the coordinator: 140-move-proposal, a merge interaction with no ruling

- **What fails.** On Needs me, Approve's row for an agent's move proposal reads "Move PA-7 from backlog to wont-fix: Same crash…", cut, where the spec wants the whole reason (R244: the row says the move in words, with its reason). It fails the same on desktop and phone, in the runner's run and after the fixes, so it is not load.
- **Why.** Slice 3's move row writes the reason into `what` after the move's words and adds the ticket's title. Arcs' proposal rows also carry `operation` and `reason` (B-B3), so the reason is there twice. Measured with that row's fields: 374 bytes against the 360-byte row budget, so `fitRow` cuts it, keeping 24 bytes of `what` because a row with a reason draws the reason in its place. Without arcs' two fields the row is 286 bytes and is not cut. The web draws `reason` in place of `what` only for a focus proposal, so a move row loses its reason.
- **The choices:** keep 24 bytes only where the web draws the reason (a focus proposal), or drop the move row's `reason` field since its `what` says it; or the move row's `what` stops at the move and the web draws `reason` after it, which changes the words the spec pins. The merge leaves it for a ruling.

### R304's fix: a move proposal's row carries no separate reason

Recorded Sat  7 Nov 2026 17:48:51 GMT.

- **The fix.** R304 rules the second choice. `fill` in `internal/proposal/move.go` leaves `reason` off a move proposal's row, whose `what` says the move and its reason, so the row fits its 360 bytes and `fitRow` cuts nothing. Focus proposals' rows, and every other proposal's, keep `reason`. needs.get's `reason` says it is absent on a move proposal's row; `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated with it.
- **The test.** `TestMoveProposalRowWhole` (`internal/needs`): coord-1 proposes spec 140's move, with its title and reason, and lead's Approve row for it is at most 360 bytes, not truncated, with its `what` whole and no `reason`.
  - Red on 03c238bd, before the fix, on both engines: the row is 360 bytes and truncated, its `what` "Move PA-1 from backlog to wont-fix: Same crash…" and its `reason` whole, as spec 140 saw. Green with the fix.

| Check | Result |
|---|---|
| `gofmt -l`; `go build ./...`; `go vet` of the three packages; `scripts/check-api-drift.sh` | Empty; clean; clean; no drift |
| `internal/needs` and `internal/proposal`, SQLite and PostgreSQL through `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 40m` | Both pass; `internal/needs` has 34 top-level tests pass and 1 skip, `TestNeedsPartTimes`, which runs only with `BATON_NEEDS_TIMES=1` |
| The full Vitest, `--maxWorkers=2` | 141 files, 1,277 tests pass |
| Playwright on a binary rebuilt with the UI, desktop and phone, `--workers=2`: 140, and the specs on Needs me's proposal rows (152, 155, 159, 115, 44, 46, 47, 56, p28) | 66 pass, 8 skipped (the screens' captures, which run only with `BATON_SCREENS`), none fail |

### check-all on 3e3da92b, and the focus events' test helper

Recorded Sat  7 Nov 2026 18:50:55 GMT.

- **The failure.** check-all on 3e3da92b passed its first three steps and failed the fourth, the API suite on the real operations (`BATON_APITEST_REAL=1`): `TestApproveAndPlaceOneCommand` on both engines, and `TestApprovePausedArc` on SQLite with a nil interface conversion. Both fail the same way on ea8c06ad, arcs before the merge, so neither the merge nor R304 caused them.
- **The cause.** The tests' helper `focusEvents` (`internal/ticket/arcplace_test.go`) returned every event on the workspace object, not only `focus.changed` as its comment says. A world built through the real operations writes the workspace's `config.changed` events first, so the tests read those as focus versions. The product is unchanged.
- **The fix.** `focusEvents` keeps only the events of type `focus.EventChanged`.
  - Red on 3e3da92b, `BATON_APITEST_REAL=1`, both engines: `TestApproveAndPlaceOneCommand` fails on both, and `TestApprovePausedArc` panics on SQLite. Green with the fix.

| Check | Result |
|---|---|
| `gofmt -l internal/ticket`; `go vet ./internal/ticket` | Empty; clean |
| The two tests, `BATON_APITEST_REAL=1` and `=0`, both engines | All pass |
| `internal/ticket`, SQLite and PostgreSQL through `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 40m` | Pass (375 s) |
| check-all's fourth step alone, its own command: the ten packages with `BATON_APITEST_REAL=1`, both engines | All ten pass |

### The commits

- bbb77ac8: the merge of slice 3's final head, 22649da8.
- f954e0f1: the deny's read check.
- 9d3ae403: the merge of phase-2-build, R296.
- f8b69b32: `TestSessionDeniesOwnProposal`.
- 85cd1862: slice 3's world remade at 22649da8.
- a4f48c6c: this record, to the first checks.
- 1beeab37: the merge of phase-2-build, R297 to R301 (documentation only).
- 1cfaae39: a schema refusal names a known format (R300).
- 7a571c90: a You asked row reads no ticket for the arc line (R300).
- aed17d2b: the runner's checks, R300's fixes and the commits in this record.
- 03c238bd: the merge of phase-2-build, R302 to R304 (documentation only).
- 3e3da92b: R304's fix and its record.
- 4cd44aa7: the focus events' test helper, and this record.

### check-all on 4cd44aa7

Recorded Sat  7 Nov 2026 22:18:30 GMT.

- **check-all passed (rc=0) on 4cd44aa7** in 11,397 s, Playwright on two workers. Every step is ok:
  - gofmt and go vet, `go test -race` on both engines, the API suite on the real operations on both engines, fuzz, guard check, API drift, and the web's checks;
  - Playwright on SQLite and on PostgreSQL, 950 passed and 137 skipped each, and the screens, 198 passed;
  - every demo on both engines, arcs' among them, and the soak on both engines.
- The names check was skipped: no list is available in the check tree.
- phase-2-build merges arcs-build at 4cd44aa7, and its code outside docs is the same as 4cd44aa7's.
