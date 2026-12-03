# Hotfix batch 5: done takes a merge or a result (BAT-46, R208)

**Summary.** A state's `required_one_of` takes field sets, and a move into the state needs every field of at least one set. A field type `reference` holds a revision, an http or https address, an entry or attachment id, or a tag name. The default template's done takes `[["merged_revision"], ["result_ref"]]`. For every operator's Baton (R147), kept clear of slice 3's areas.

## Premise

Confirmed at 35328e46.

**Where a state's required fields live.**
- Defined: `internal/workflow/config.go:340-343` (`State.RequiredFields`); the field types at `config.go:415-437` (`Field.Type`, `FieldText` … `FieldURL`).
- Validated: `internal/workflow/validate.go:19` (`FieldTypes`) and `:93-110` (each required field is defined, or a summary field, and listed once); `:205-232` (each field definition by type).
- A field's value is checked by type in `internal/ticket/fields.go:31-47` (`typeText`) and `:58-120` (`checkValue`); its refusal text in `internal/workflow/fields.go:23-41` (`TypeText`) and placeholder at `:91-102`. The template's field types are an enum at `internal/api/template.go:69`, and a template's field matches the config's type (`internal/template/handlers.go:164-167`).
- Enforced on a move: the evaluator, `internal/workflow/evaluate.go:280-304` (stage 10, one `required_fields_missing` violation per missing field), and its `next_transitions` needs at `:384-397`. The enforcement is in internal/workflow, not internal/ticket; internal/ticket words the refusal.
- Worded: `internal/ticket/transition.go:396-433` builds the API's refusal ("Moving K to S needs N fields.", `needsText` at `:740`, `resendText` at `:760`, the fix_call from `transitionFix` at `:680-736`); `internal/workflow/problems.go:20-60` is the evaluator's plain form.
- Seeded: `internal/workflow/basic.go:49` (done requires `merged_revision`) and `:76` (`merged_revision` is a revision). `workspace.create` copies `Basic()` into the new workspace's stored config (`internal/workspace/create.go:81`); nothing rewrites a stored config on upgrade. The seed routes its tickets with each state's `RequiredFields` (`internal/seed/module.go:107-117`).
- Drawn and edited: the editor's Required fields tab, `web/src/pages/workflow/EditorTabs.tsx:330-430` (`FieldsTab`, a chip per field and an "Add a field…" select, a phone branch at `:339-389` and a table at `:390-430`), wired at `web/src/pages/WorkflowEditor.tsx:464`; the draft's state patch at `web/src/lib/workflowDraft.ts:67` and its setting names at `:272` and `web/src/lib/rebase.ts:280`.

**How 2d's workflow diff and proposals carry a state's rules.** `workflow.Diff` (`internal/workflow/diff.go:93-104`) lists each state setting by name (`states.<name>.required_fields`, "a, b" before and after), which config.change's preview returns as `changes` (`internal/workspace/preview.go:71`). A proposal's diff is generic JSON paths (`internal/proposal/what.go:255-340`), so it carries any new member as is. `RequiredFieldsAdded` (`diff.go:404-427`) warns of occupied states whose required fields grow.

**How config.change validates.** `checkConfig` (`internal/workspace/config.go:56-59`) appends `workflow.Validate(cfg)`; config.change and its preview (`preview.go:55-60`) refuse `config_invalid` with those violations, so a new refusal in `Validate` reaches the editor's save and a proposal's apply.

**Other places that read `RequiredFields`.** The ticket view's `fields_missing` flag (`internal/ticket/view.go:32-49`), ticket.update's refusal to empty a required field (`internal/ticket/update.go:147-183`), the creation check in the initial state (`internal/ticket/create.go:285`), and config.change's state effects (`preview.go:246-259`, `missingCount`). R208 names the move only; these keep reading `required_fields` (see *Follow-ups*).

**The web's move dialog.** `MoveFlow` turns each `required_fields_missing` violation into an input (`web/src/lib/workflow.ts:146-172`, `missingFields`) and sends every input (`moveExtra`, `:198-210`), an empty one as `""`. An empty `""` fails a revision's or a reference's check, so a refusal that lists both sets' fields would make a person fill both; the dialog has to send only what is filled.

**The lint.** Stage 4 lints every string of a call's input (`internal/core/stages.go:700-725`), so a reference value is linted as any text is, with no change.

**Plan.** Part 1, the server: `required_one_of` and `reference` in the config, Validate's refusals, the move's check, the refusal's words and fix, `needs_one_of` in `next_transitions`, the diff line, the template, the API. Part 2, the editor: the sets with "or" between them and one control to add or remove a set; the move dialog sends only filled inputs. Part 3, the README and `baton ops`. Verification: each behaviour has a test red without it (a guard switched off, or the change reverted), the focused suites on SQLite and PostgreSQL, and the captures.

## Part 1: the server

**Cause.** A state's rule could only list fields that must all be filled (`required_fields`), so done always needed `merged_revision`, and work finished without a merge (a release built from a tag, a measurement, a report) could not reach done honestly (BAT-46).

**Fix.**
- `State.RequiredOneOf` (`required_one_of`): field sets, at most 4 sets of up to 4 ticket fields. `Validate` refuses more than 4 sets, an empty set, a set of more than 4, a field the config does not define (with a suggestion), a summary field (a set names ticket fields; `required_fields` names summary fields), and a field listed twice in a set (`validate.go`, `oneOf`).
- The field type `reference` (`FieldReference`): an http or https address of at most 2,000 characters, or a tag name of at most 100 letters, digits, `.`, `_`, `-` and `/`, which also covers a revision of 7 to 40 hex characters and an entry or attachment id (`workflow.ReferenceProblem`, called from `ticket.checkValue`). Its refusal names the forms (`workflow.ReferenceType`). The redaction lint reads it as any text, so a `file:///` address meets the lint first (`422 redaction_lint`). A template's field may be a reference (`api/template.go`).
- The move: when the ticket, with the move's fields laid over it, fills no set, each field the sets miss is a `required_fields_missing` violation whose detail names the sets ("done needs merged_revision, or result_ref"); a field `required_fields` already lists is listed once (`evaluate.go`). The refusal reads "Moving PA-4 to done needs merged_revision, or result_ref."; its fix shows each form (`Resend once with "fields": {"merged_revision":"…"}, or "fields": {"result_ref":"…"}.`), and its `fix_call` fills the set missing fewest, the first on a tie (`ticket/transition.go`, `needsWords`, `resendWords`; `workflow.SplitOneOf`, `NearestOneOf`, `OneOfForms`).
- `next_transitions`: a target whose sets the ticket does not fill lists them as `needs_one_of` (each set's missing fields as `fields.<name>`), and `needs` does not list them, so a client that fills every need is not told to fill both.
- 2d's workflow diff shows `states.<name>.required_one_of`, the sets in words before and after (`diff.go`); a proposal's diff carries the member as JSON paths with no change.
- The default template: done takes `required_one_of: [["merged_revision"], ["result_ref"]]` and no `required_fields`; `result_ref` is a `reference` field (`basic.go`). A stored config is never rewritten: `workspace.create` copies the template once. The seed routes a ticket with the fields its target's sets name too (`seed/module.go`).
- OpenAPI and `schema.d.ts` regenerated; the API reference's `ticket.transition` row and the `required_fields_missing` row.

**Guards.** `required_one_of` (the move's check), `required_one_of_valid` (Validate's refusals), `diff_required_one_of` (the diff line), in `internal/workflow/guards.go`; `reference_form` (the reference check) in `internal/ticket/fields.go`. Each has its cases in the package's `guardcases.txt`.

**Tests.**

| Test | What | Red run | Grade |
|---|---|---|---|
| `workflow.TestDoneTakesMergeOrResult` | done with merged_revision, with result_ref (sent or held), with neither: the violations, detail, fix, fix_call, `needs_one_of` | guard `required_one_of` off: "code \"\", want required_fields_missing" | keep |
| `workflow.TestOneOfSetsOfSeveral` | a set of three; a field also in `required_fields` listed once; the fix_call fills the nearest set | none (pins the wording beside the guard case above) | keep |
| `workflow.TestValidateRequiredOneOf` | 5 sets, an empty set, an unknown field with its suggestion, a summary field, a field twice, a set of 5 | guard `required_one_of_valid` off: "violations: …" (none reported) | keep |
| `workflow.TestReferenceForms` | each form accepted, a 6-hex string accepted as a tag; `file:`, a space, 101 characters, `ftp:`, a long address, `!`, `@` refused | none (pure function; its API case is below) | merge into the API case if a reviewer prefers one |
| `workflow.TestDiffShowsRequiredOneOf` | the diff's `states.done.required_one_of` line | guard `diff_required_one_of` off: "the diff's required_one_of line: <nil>" | keep |
| `ticket.TestDoneTakesMergeOrResult` | through ticket.transition and ticket.get, SQLite and PostgreSQL: merged_revision, result_ref as a tag and as an address pass; neither is 422 naming both, nothing changes | guard `required_one_of` off (sqlite): "done in next_transitions: {\"to\":\"done\",\"needs\":[]}", "200 … want a problem document" | keep |
| `ticket.TestReferenceFieldForms` | through ticket.update: each form taken, `abcdef` taken as a tag; `file:///…` 422 redaction_lint; `file:notes.txt`, a space, 101 characters 400 naming the forms | guard `reference_form` off (sqlite): "ticket.update: 200 … want a problem document" | keep |
| `workspace.TestExistingConfigKeepsItsDoneRule` | a workspace holding the earlier default keeps its stored config byte for byte through the migrations and config.get; a new workspace gets the new done rule | none: it pins that nothing rewrites a stored config, which no code did before or after | keep |

**Changed tests.** `workflow.TestBasicSeedMatchesDesign` pins the new done rule and `result_ref`; `workflow.TestValidateFindsEveryProblem` names `reference` among the types.

**Deviation.** The brief asks for a 6-hex string to be refused. Under R208's forms a 6-hex string is a tag name (letters and digits, at most 100), so it is taken; the tests pin that, and the refused forms are a `file:` address, a tag with a space, a 101-character tag, `ftp:`, `!` and `@`. The coordinator accepted this.

## Part 1, continued: the coordinator's rulings

The coordinator accepted a 6-hex string as a tag name, `needs_one_of` beside `needs`, and the fix_call filling the set missing fewest (the first on a tie). It changed two choices and had the places that read `required_fields` only built in this batch.

**Fix.**
- **An entry or attachment id is looked up.** A reference field whose value has an entry's id form (`e_` and 26 characters) or an attachment's (`at_` and 26) names one of the ticket's own; one that is not on the ticket (made up, or another ticket's) is `422 invalid_reference` naming the field, through ticket.update, ticket.transition and ticket.create (where the ticket has none yet). Other text of the prefix, such as `e_release`, is a tag name (`ticket.checkRefs`, read in each command's Load).
- **A one-of violation is typed.** A `required_fields_missing` violation of a state's sets carries `one_of`: each set's missing fields as `fields.<name>`, the shape of `next_transitions`' `needs_one_of`. `workflow.SplitOneOf` reads it instead of the detail. A field `required_fields` also lists stays a plain violation. OpenAPI and `schema.d.ts` regenerated; check-api-drift clean.
- **The sets apply where `required_fields` do.** The view's `fields_missing` flag lists each field of the sets when the ticket fills none (`ticket/view.go`; the board's card flag reads the same function). ticket.update refuses to empty the field that leaves the ticket filling none ("PA-4 is in done, which needs merged_revision, or result_ref; the update would empty it."), and emptying one of two filled sets is allowed (`ticket/update.go`). ticket.create in the initial state needs one set, worded and fixed as a move is (`ticket/create.go`). config.validate's `fields_missing` count counts a ticket that fills no set, also when only the sets change (`workspace/preview.go`). `required_fields_added` warns on `workflow.states.<name>.required_one_of` when the change tightens an occupied state's sets: sets where there were none, or an old set that holds no new set whole; adding a further set loosens the rule and warns of nothing (`workflow.RequiredFieldsAdded`, `oneOfTighter`).
- **The evaluator's plain form** keeps the ordinary resend wording when a listed field and a set are both missing: "Resend once with it; and with "fields": {…}, or "fields": {…}." (`workflow/problems.go`).
- `httpapi.groupEntries` keys its seen set on the four texts, since a violation with `one_of` is no longer comparable; a schema's violations carry no `one_of`.

**Guards.** `reference_lookup`, `fields_missing_one_of`, `initial_one_of`, `stay_filled_one_of` (`internal/ticket/fields.go`), `preview_one_of` (`internal/workspace/preview.go`), `required_one_of_warning` (`internal/workflow/guards.go`), each with its cases in its package's `guardcases.txt`.

**Tests.**

| Test | What | Red run | Grade |
|---|---|---|---|
| `ticket.TestReferenceLookedUp` | a made-up entry id and attachment id, another ticket's entry and attachment: 422 invalid_reference on `fields.result_ref`, through update, transition into done and create; nothing changes | guard `reference_lookup` off (sqlite): "ticket.update: 200 … want a problem document" | keep |
| `ticket.TestSetsApplyBeyondTheMove` | sets on backlog: the view flags a ticket filling neither; create needs one set (detail, `one_of`, fix_call fills merged_revision); update may not empty the only filled set, may empty one of two | `fields_missing_one_of` off: "a ticket filling neither set: … \"flags\":{}"; `initial_one_of` off: "ticket.create: 201 … want a problem document"; `stay_filled_one_of` off: "ticket.update: 200 … want a problem document" | keep |
| `workspace.TestPreviewCountsSets` | config.validate: sets on an occupied backlog count 1 ticket missing and warn on `required_one_of`; a further set warns of nothing | `preview_one_of` off: "backlog's fields_missing 0, want 1"; `required_one_of_warning` off: "warning <nil>" | keep |
| `workflow.TestDoneTakesMergeOrResult` (changed) | the violations carry `one_of` | `one_of` left unset in the evaluator: "violations: got … OneOf:[] want … OneOf:[[fields.merged_revision] [fields.result_ref]]" | keep |
| `workflow.TestOneOfSetsOfSeveral` (changed) | pins the detail and `p.Fix` with a listed field and a set both missing, and which violation carries `one_of` | the fix line reverted: `fix "Resend once with \"fields\": {\"wont_fix_reason\":\"…\"}, or …"` | keep |
| `ticket.TestReferenceFieldForms` (changed) | the entry and attachment ids it sends are the ticket's own; `e_release` is a tag | none (the lookup's red run is above) | keep |

## Part 2: the workflow editor and the move's dialog

**Premise.** The Required fields tab (`web/src/pages/workflow/EditorTabs.tsx`, `FieldsTab`) drew only `required_fields`: done, whose rule is now its sets, read "none", and on a phone it was folded into "4 states require none" (its filter read `required_fields` alone). `StatePatch` (`lib/workflowDraft.ts`) could not set `required_one_of`. The move's dialog (`components/MoveFlow.tsx`) asked for every field a refusal named, each required (`checkInput`), so a move into done needed both `merged_revision` and `result_ref`; `moveExtra` (`lib/workflow.ts`) sent every input, an empty one too, which the server refuses as a bad revision; `needsFromNext` read only `needs`, so a cut refusal's sets were never asked for; a `reference` field fell back to a plain text box (`fieldSpec`'s kinds). The design pages (`docs/design/blend/workflow-editor.html`, `workflow-editor-phone.html`) draw no sets, so the editor's own patterns are the basis: the kit's Picker chips and its "Add a field…" select.

**Fix.**
- **Required fields.** Under a state's picker, its sets: each set's fields as the picker's chips in a dashed outline, with its own "and…" while it has fewer than 4 fields; "or" between sets. One control beside the picker, "Add a set…", adds a set holding the field chosen; it offers ticket fields only (a set names no summary field), not a field that is a set on its own already, and goes at 4 sets. Removing a set's last field removes the set: `setOneOf` drops an empty set and, with none left, the member. "none" shows only for a state with neither. A phone gives a state with sets its own section. The tab's words say a set is enough. The review's line reads "done: field sets “merged_revision, or result_ref” → …" (`changeWords`, `rebase.ts`'s words), and a Validate problem in a state's `required_one_of` opens Required fields (`PART_TAB`).
- **The move's dialog.** A refusal's violation that carries `one_of`, or a cut refusal's `needs_one_of` from `next_transitions`, gives its fields the sets (`FieldSpec.oneOf`). The dialog draws the fields needed outright first, then each group's sets with an "or" rule between them; it says "This move needs Merged revision, or Result ref."; a field of a set is checked only when filled, and while no set is filled and sound each empty one says "One set is enough: Merged revision, or Result ref." (`checkInputs`, `dialogParts`). Only filled ticket fields are sent (`moveExtra`). The move picker's and a problem's allowed-moves words name the sets ("needs merged revision, or result ref").
- **A reference field's input**: one line, monospaced, checked as the server checks it (`referenceProblem`: an http or https address with a host, at most 2,000 characters, or a tag name of at most 100 letters, digits, `.`, `_`, `-`, `/`), wherever a field is edited (`FieldInput`); Reference is among a template's field types.

**Guards.** `ui_one_of_sets`, `ui_needs_one_of_when_cut`, `ui_move_sends_filled`, `ui_reference_form` (`lib/workflow.ts`), `ui_one_of_no_empty_set` (`lib/workflowDraft.ts`), each with its case in `web/ui-guardcases.txt`.

**Tests.**

| Test | What | Red run | Grade |
|---|---|---|---|
| `workflow.test.ts` missingFields (ui_one_of_sets) | either field is enough; a filled one is checked; a bad reference fills no set; the dialog's parts | guard off: "expected 'Required.' to be 'One set is enough: …'" | keep |
| `workflow.test.ts` needsFromNext (ui_needs_one_of_when_cut) | a cut refusal's sets from `needs_one_of` | guard off: "expected [] to deeply equal [ …(2) ]" | keep |
| `workflow.test.ts` moveExtra (ui_move_sends_filled) | of two sets, only the filled one is sent | guard off: "expected { merged_revision: '', …(1) } to deeply equal { result_ref: 'v1.4.0' }" | keep |
| `workflow.test.ts` checkInput (ui_reference_form) | each form taken; `file:`, a space, 101 characters, `ftp:`, a bare `https://`, `!` refused | guard off: "file:notes.txt: expected '' not to be ''" | keep |
| `workflowDraft.test.ts` setOneOf (ui_one_of_no_empty_set) | a set left empty goes; none left removes the member; the review's words | guard off: "expected [ [], [ 'result_ref' ] ] to deeply equal [ [ 'result_ref' ] ]" | keep |
| `workflowProblems.test.ts` problemAt: a field set | a problem in `required_one_of` opens Required fields | `PART_TAB` without it: 1 failed | keep |
| `pages/workflow/FieldsTab.test.tsx` | done's sets with "or" and no "none"; Add a set… beside the picker offers ticket fields only and adds a set; removing a set's last field removes it | against `EditorTabs.tsx` at d53347d5: 3 failed | keep |
| `e2e/84-required-one-of.spec.ts`, desktop and phone | the editor: sets with "or", a set added beside the picker and given a second field, one removed with its last field, saved; the dialog: neither filled says one set is enough, a bad reference refused, `result_ref` alone moves the ticket to done and `merged_revision` is not sent | against a baton built with 13442802's web: 4 failed | keep |
| `e2e/70-workflow-phone.spec.ts` (changed) | a state with sets counts as one that requires | against 13442802's web the changed case fails: done is folded away | keep |

## Part 3: the README, the API reference and `baton ops`

**Fix.**
- The README's agent walkthrough finishes a ticket: `merged_revision`, or `result_ref` for work with nothing to merge, its forms, and the refusal with neither (`one_of`, the fix_call, `invalid_reference` for an entry or attachment not on the ticket, `needs_one_of`).
- Its Upgrading section says an upgrade keeps each workspace's done rule, and how an admin adopts the new one: the field on the config page, then the two sets in the workflow editor, then the review and save; or an agent proposes it with `proposal.create`.
- The API reference: `required_fields_missing`'s `one_of`; the `reference` type's forms and its lookup on `ticket.transition`'s row; `invalid_reference` for a reference field's entry or attachment.
- `ticket.transition`'s and `handoff.write`'s `fields` say what a state's sets need, so `baton ops ticket.transition` shows it: "Fields the target state requires, set in the same command: each of its required_fields, and every field of one of its required_one_of sets (Basic's done: merged_revision, or result_ref)". OpenAPI and `schema.d.ts` regenerated; check-api-drift clean.

**Tests.** `e2e/84-required-one-of.spec.ts`, "an admin adopts the rule in a workspace made before it": the README's three steps on a workspace holding the earlier done rule, desktop and phone; against 13442802's web it fails (no Add a set…). Grade: keep.

## Follow-ups

- `problem.TestEveryCodeHasStatusFixAndRetryRule` (79 codes, the test counts 78) and `httpapi.TestEverySchemaRefusalFits` (enrolment.approve's refusal leaves 2 violations out) fail at 35328e46, before this batch; neither reads a file this batch changes.
- New ticket in a later state (`startNeeds`) and the ticket page's "required" mark (`pages/ticket/SidePanels.tsx`) read `required_fields` only: a start state past a state with sets does not ask for a set, and the server's refusal names them.
- The hand-off composer's move (`lib/handoff.ts`, `moveFields`) reads `next_transitions`' `needs` only, so a hand-off moving into a state with sets asks for none; the server's refusal names them.
- On a phone, a state's section in Required fields folds away as soon as its last required field is removed, before anything else is chosen there (as before this batch); the README's steps add the sets first.

## Status

Built, tested, captured and recorded: part 1 and the coordinator's rulings on it, part 2 (the editor's sets, the move's dialog, the reference input) and part 3 (the README, the API reference, `baton ops`).

## Captures

Before (13442802's web, unchanged since but for `schema.d.ts`'s types) and after: the workflow editor's Required fields tab, and the dialog of a move into done. Each in Slate light and Graphite dark at 1280 and 390, in the lane's `shots/` directory, with its `INDEX.md`; every file read.

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `FieldsTab.test.tsx`, its first run | Defect in the new test | Its selector `[role="group"] > span` matched the outer group's own children, the "or" and the sets with their selects' words | `:scope > [role="group"] > span` | Vitest whole: 799 passed |
| `e2e/84`'s dialog case, its first green run | Defect in the new test | `getByLabel('Result ref')` also matched the group named "One set is enough: Merged revision, or Result ref" | `exact: true` | 84 whole: 8 passed |
| `e2e/70`'s Required fields case on a phone | A test that pins the old behaviour | It counted sections for states with `required_fields` only; done now has its own | The case counts a state with sets; red against 13442802's web | 70 whole: 3 passed, 4 skipped |
| `e2e/84`'s adoption case on a phone, its first run | Defect in this change's README steps | Removing done's last field first folded its section away on a phone, so Add a set… was gone | The README and the case add the sets first, then remove the field | 84 whole: 6 passed, 4 skipped |
| `problem.TestEveryCodeHasStatusFixAndRetryRule`, `httpapi.TestEverySchemaRefusalFits` | Pre-existing, at 35328e46 | Recorded under Follow-ups; a separate lane fixes them | none here | each fails alone, as before |

## Checks

PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so every engine test ran on SQLite and PostgreSQL. Go counts are tests and subtests, each engine's run counted.

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `workflow`, `ticket`, `workspace`, `problem`, `httpapi`, `api`, `seed`; `gofmt -l internal cmd tools` (at 145ef71b) | clean; 0 files |
| `go test` of `internal/workflow`, `ticket`, `workspace`, `api`, `apitest`, `seed`, `problem`, `httpapi` and `./tools/namescan/`, both engines (at 145ef71b) | `workflow` 75 passed; `ticket` 195; `workspace` 102; `api` 22; `apitest` 79, 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, PostgreSQL's alone); `seed` 10; `namescan` 20, 1 skipped (`TestRecordedPages`); `problem` 2 passed, 1 failed and `httpapi` 66 passed, 1 failed: the two pre-existing failures above |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` (at 145ef71b) | regenerated; no drift |
| `npm run typecheck` (at 4dfd5173's tree; part 3 changed no web source, only `schema.d.ts`'s comments and `e2e/84`) | clean |
| Vitest, `--maxWorkers=2` (at 4dfd5173's tree) | 88 files, 799 tests passed |
| `npm run build`; `npm run guard-check` (at 4dfd5173's tree) | built, bundle checked; 150 cases as expected, every unit test passing with every guard on |
| Playwright, desktop and phone, `--workers=2`, against a baton built with part 2's web: `68`, `69`, `70`, `71`, `41`, `75`, `24`, `72`, `27`, `p11`, `82`, `84` | 70 passed, 49 skipped (other projects' and capture cases), 1 failed (70's case, above); then `70` whole 3 passed, and `84` whole 6 passed, 4 skipped (captures without `BATON_SCREENS`) |

## Commits

| Commit | What |
|---|---|
| `20581162` | Part 1: `required_one_of` and the `reference` type; done takes `merged_revision` or `result_ref`; the refusal, the diff, the default template; OpenAPI, `schema.d.ts`, the API reference; the tests |
| `13442802` | The record's follow-ups for the places that read `required_fields` only |
| `7754e5a6` | The coordinator's rulings on part 1: the lookup, the typed `one_of`, the sets wherever `required_fields` apply, the plain form's wording; the tests |
| `d53347d5` | The record's part on the rulings |
| `4dfd5173` | Part 2: the editor's sets with "or" and Add a set…, the move's dialog, the reference input; the guards, Vitest cases and `e2e/84` |
| `f299526a` | Part 2: `e2e/70`'s phone case counts a state with sets |
| `145ef71b` | Part 3: the README's finish and upgrade, the API reference rows, `ticket.transition`'s `fields` naming the sets; `e2e/84`'s adoption case |

## Review round 1

**The merge.** `183f8cfb` merges phase-2-build at `e86af9e6` (the suite fix and the design pages) into `8972ac5a`; `api/openapi.json` and `web/src/api/schema.d.ts` are gen-api's. `scripts/check-api-drift.sh`: no drift.

**The checks at `183f8cfb`.** PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, `go test -count=1 -p 4` in five groups of whole packages.

| Check | Result |
|---|---|
| `go test`, the 45 packages with tests, both engines | 3,284 passed, 0 failed, 3 skipped: `namescan` `TestRecordedPages`, `apitest` `TestRuntimeRoleCannotEditEvents/sqlite` (PostgreSQL's alone), `tools/openapi` `TestWriteOpenAPI` (runs under `scripts/gen-api.sh` only). `problem` 3 passed and `httpapi` 67 passed: the two failures the lane left are fixed by the merge |
| `npm run typecheck` | clean |
| Vitest, `--maxWorkers=2` | 88 files, 799 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 150 cases as expected |
| Playwright, desktop and phone, `--workers=2`: `68`, `69`, `70`, `71`, `41`, `75`, `24`, `72`, `27`, `p11`, `82`, `84`, against a baton global-setup built with that UI | 73 passed, 49 skipped (other projects' and capture cases), 0 failed: the lane's 70 and 1 failed (`70`, fixed in `f299526a`), and `84`'s adoption case on desktop and phone |

**Applied.**
- `c81a7b02`: ticket.create looked up an `e_…` or `at_…` reference before the template's fields joined the config, so a `reference` field that only the template defines took another ticket's entry at create. The lookup now runs after the template merge. `ticket.TestReferenceLookedUp` gains the case: red without the move (sqlite and postgres: "ticket.create: 201 … want a problem document"); the `ticket` package then passed 195, both engines. Grade: keep.
- `86c58c1b`: the move's dialog with a set of two fields beside a set of one (`workflow.test.ts`): one field filled leaves its set short and says so; the other set is sent alone, and an empty table is not sent. Red against `emptyValue` without its table branch ("expected 'Fill in at least one row.' to be 'One set is enough: …'"); Vitest's `workflow.test.ts` then passed 25, and at the review's head `npm run typecheck` was clean and guard-check had 150 cases as expected. Grade: keep.

**Mutants**, each restored and checked with `cmp`.

| Mutant | Killed by |
|---|---|
| The move's one-of check reads the ticket's held fields only, not the move's (`evaluate.go`, `overlay(t.Fields, m.Fields)` to `t.Fields`) | `workflow.TestDoneTakesMergeOrResult` ("with map[result_ref:v1.4.0]: refused …") and `workflow.TestOneOfSetsOfSeveral` |
| The entry lookup is not scoped to the ticket (`ticket_id = ?` to `(ticket_id = ? OR 1=1)`) | `ticket.TestReferenceLookedUp` (another ticket's entry through ticket.update: 200), both engines |
| The filled-only send counts an empty table as filled (`emptyValue` without its table branch) | none before `86c58c1b` (88 files, 799 passed); after it, `workflow.test.ts`'s two-field case. Dropping the condition whole is guard `ui_move_sends_filled`, which guard-check shows killed |

**Findings left for a fold.**
- should: the Required fields tab draws "Add a field…" and "Add a set…" on every state's row, 16 selects on Basic's eight states, and done's row adds two "and…" (the lane's captures: `shots/after/desktop/slate-light/20-fields.png` beside `shots/before/`). A calmer arrangement (Add a set… only on a row with sets or the selected one, or a set as a choice in the row's one picker) changes `FieldsTab.test.tsx`, `e2e/84`'s adoption steps, the README's Upgrading steps and the captures, so it is a design item, not applied.
- nit: handoff.write renames a refusal's violation fields to `transition.fields.…` (`core/part.go`, `rename`), but not their `one_of`, which keeps `fields.…`.
- nit: the dialog draws a field that two sets share in each of them (`dialogParts`), two inputs for one value; Validate allows such sets.
- nit: an entry or attachment id in lower case (`e_01jb…`) is not the id form, so it is taken as a tag name and not looked up.

## Review round 1 fold

Each finding is folded, each with a test that is red without it.

| Item | Change | Test, and its red run | Grade |
|---|---|---|---|
| The editor (should) | The Required fields tab draws "Add a set…" on a state with sets and on the selected state only (the state selected in the columns, or the row or, on a phone, the section the user focuses, which selects it). Every other row keeps its one "Add a field…". Add a set… and each set's "and…" offer no field of any set, since Validate now refuses a field in two sets (`EditorTabs.tsx`) | `FieldsTab.test.tsx`: three cases (Add a set… on done and the selected row only, every row keeping Add a field…; focusing a row selects it; no field of another set offered). Red before the change: 3 failed ("expected [ 'backlog', 'ready', …(6) ] to deeply equal [ 'done' ]", "expected [] to deeply equal [ 'in-review' ]", "expected [ '', 'environment', …(5) ] to not include 'result_ref'"); then 6 passed. `e2e/84`'s adoption case selects done in the columns before its Add a set…, as the README's Upgrading step 2 now says; the case as it stood, run against the new UI, failed on desktop and phone (`selectOption` timed out: done has no Add a set… until selected), and the new spec's cases passed | keep |
| handoff.write's `one_of` | `Part.rename` renames each `one_of` entry as it renames `field`: `transition.fields.<name>` (`core/part.go`). `one_of`'s description and the API reference's `required_fields_missing` row say so | `item.TestHandoffOneOfNamesTransition`: a hand-off's move into done filling neither set. Red: "one_of [[fields.merged_revision] [fields.result_ref]], want [[transition.fields.merged_revision] [transition.fields.result_ref]]", both engines | keep |
| A field in two sets | Validate refuses it at the later place, naming the field and both sets: `the field "result_ref" is in both required_one_of[0] and required_one_of[2]; name each field in one set only` (`workflow/validate.go`, guard `required_one_of_valid`). So the move's dialog never draws one value twice. `required_one_of`'s description and the API reference say no field is in two sets | `workflow.TestValidateOneOfSharedField`; `TestValidateRequiredOneOf`'s fixture, which has `result_ref` in sets 3 and 4, expects that violation too. Red: both failed ("violations: got … want …") | keep |
| A lower-case id | A reference of `e_` or `at_`, in any case, and 26 characters of the id alphabet in any case is an id, looked up as ids are stored (prefix lower case, the rest upper case), never a tag (`ticket/fields.go`, `idOf`). The value is kept as written. The README and the API reference say "in either case" | `ticket.TestReferenceLookedUp` sends lower- and mixed-case made-up ids and another ticket's entry and attachment in lower case (each refused), and the ticket's own entry in lower case (found). Red: "ticket.update: 200 … want a problem document", both engines | keep |

**The checks at the fold's head** (`92aa4b6e`; the record's commit after it changes text only), each run when the one-minute load was under 16.

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l` | clean |
| `go test -count=1 -p 4`, PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, the review's five groups of whole packages | the 45 packages with tests, 3,288 passed, 0 failed, 3 skipped (`namescan` `TestRecordedPages`, `apitest` `TestRuntimeRoleCannotEditEvents/sqlite`, `tools/openapi` `TestWriteOpenAPI`, as at the review). `workflow` 76, `item` 57, `ticket` 195, `core` 152 |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | regenerated (`one_of`'s and `required_one_of`'s descriptions); no drift |
| `npm run typecheck` | clean |
| Vitest, `--maxWorkers=2` | 88 files, 803 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 150 cases as expected |
| Playwright, desktop and phone, `--workers=2`: `68`, `69`, `70`, `71`, `41`, `75`, `24`, `72`, `27`, `p11`, `82`, `84`, against a baton global-setup built with the UI at the head | 73 passed, 49 skipped (other projects' and capture cases), 0 failed |

**Captures.** `e2e/84`'s capture case at the head, desktop and phone, Slate light and Graphite dark (`20-fields`, `21-move-to-done`), each read beside the batch's before. The Required fields tab: eight "Add a field…" pickers, "Add a set…" on backlog (selected on load) and done only, done's two sets with their "and…"; on a phone the same, with three states folded as requiring none. The move's dialog is as the batch left it.

| Commit | What |
|---|---|
| `a9dec722` | handoff.write's `one_of` names `transition.fields.<name>`; the test |
| `70539fa4` | Validate refuses a field in two sets; the tests |
| `ea17b558` | A lower-case entry or attachment id is looked up; the test; the README |
| `b85a84a2` | OpenAPI and `schema.d.ts`: `one_of`'s and `required_one_of`'s descriptions |
| `92aa4b6e` | The editor's Add a set… on a state with sets or the selected one; no field offered twice; `FieldsTab.test.tsx`, `e2e/84`'s adoption case, the README's Upgrading step 2 |
| this commit | The API reference's rows; this section |

## After the install: the adoption warning

**The defect.** On an installed server, config.validate of the README's adoption (done's `merged_revision` moved from `required_fields` into a set beside a `result_ref` set) warned `required_fields_added`: "done now needs merged_revision, or result_ref; its 23 tickets show the fields missing until one set is filled". All 23 tickets held `merged_revision`, and the change loosens the rule.

**The cause.** `oneOfTighter` (`internal/workflow/diff.go`, called from `RequiredFieldsAdded`) compared only the old and new sets. It ignored the old state's `required_fields`, so an old state with no sets counted as "any ticket qualifies", and any new sets warned.

**The fix.** `oneOfTighter` takes the old state. An old way to qualify is the old state's required fields with one of its sets, or the required fields alone when it has no sets; the one-of warning fires when some old way holds no new set whole. So the adoption warns of nothing; sets on a state that required nothing still warn, as does one set put in place of another, or a set in place of a required field it does not hold. The `required_fields` warning is unchanged.

| Test | What it checks | Red run | Grade |
|---|---|---|---|
| `workflow.TestOneOfWarnsOnlyWhenTighter` | `RequiredFieldsAdded` on done with 23 tickets: the adoption warns of nothing; sets on a done requiring nothing, `{result_ref}` in place of `{merged_revision}`, and `{result_ref}` in place of required `merged_revision` each warn with the exact detail | Without the fix: `merged_revision into a set beside result_ref: warning "\"done\" now needs merged_revision, or result_ref; its 23 tickets show the fields missing until one set is filled", want ""`. The three warning rows hold without the fix; with guard `required_one_of_warning` off (`-tags guardtest`) each is red: `warning "", want …` | keep |
| `workspace.TestPreviewAdoptsDoneRule` | A workspace whose done requires `merged_revision`, with 3 tickets in done holding it: config.validate of the adoption warns of nothing on done and counts done's `fields_missing` 0; `{result_ref}` alone in its place warns, naming the 3 tickets, with `fields_missing` 3 | Without the fix, on SQLite and PostgreSQL: "the adoption: done's fields_missing 0, warnings [{Code:required_fields_added Field:workflow.states.done.required_one_of … its 3 tickets …}]". With guard `required_one_of_warning` off, on both: "result_ref's set alone: done's fields_missing 3, warnings []" | keep |

`TestPreviewCountsSets`'s backlog case still warns. The README's Upgrading entry and `e2e/84`'s adoption case say nothing about the warning, so neither changes. Each test is a case of guard `required_one_of_warning` in its package's `guardcases.txt`.

**The checks** at the fix's commit, each run when the one-minute load was under 16, PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`. Go counts are tests and subtests, each engine's run counted.

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l internal cmd tools` | clean; 0 files |
| `go test -count=1` of `internal/workflow`, `internal/workspace`, `internal/api`, both engines | `workflow` 77 passed; `workspace` 105; `api` 22; 0 failed |
| `go test ./tools/namescan/` | passed |

| Commit | What |
|---|---|
| `79185138` | `oneOfTighter` counts the old state's required fields; the two tests; the guard cases |
| this commit | This section |
