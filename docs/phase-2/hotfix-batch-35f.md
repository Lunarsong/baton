# Hotfix batch 35f: Config warns before lowering the floor

BAT-173, the owner's choice C on BAT-D91 (R398). Product-wide: every admin of any workspace on any server sees it.

## Premise (at 54a0abc8)

- `workflow.FloorChanges(cur, next)` (`internal/workflow/floor.go:46`) lists every way a config lowers the human-only floor, by a path in config.get's terms and a detail in a refusal's words ("would no longer be human_only"). Its one caller is the proposal floor (`internal/proposal/floor.go:89`); a person's own `config.change` never consults it (R82b).
- `config.validate` (`validateConfig`, `internal/workspace/preview.go:35`) builds its warnings at `preview.go:69` from `workflow.Warnings` and `RequiredFieldsAdded`, with both configs in hand. It warned of nothing that lowers the floor.
- The preview keys a move `moves.<from>-><to>` and a state `states.<name>` (`internal/workflow/diff.go`, `Diff`); `FloorChanges` names every move `workflow.transitions` and every state `workflow.states`, which do not say which.
- The web: a Config card's Save (`web/src/pages/ConfigCards.tsx`, `FormCard`) sent the config at once and checked nothing while the admin edited; the JSON editor (`AdminConfig.tsx`) validated only after a refusal or on Check; the workflow editor validates 400 ms after each edit (`WorkflowEditor.tsx:222`) and asks before some saves (`ConfirmDialog`, `web/src/pages/workflow/dialogs.tsx:415`), never about the floor.

## The change

- **Server.** `FloorChange` gains `Words` (what agents gain, in plain words) and `At` (where the editor shows it), set beside each clause. `workflow.FloorWarnings` makes one `floor_lowered` warning of each, and `config.validate` lists them first among its warnings, so a page cut short keeps them (guard `floor_warning`). A warning's `field` is the clause's path, except a move's, `moves.<from>-><to>`, and a state's, `states.<name>`, as the preview's changes key them, so the editor can put the line on the move. A clause with no words of its own warns in its detail as a sentence, at its path. The words, for example: "Agents with the role coordinator may now answer merge decisions. Only people could before."; "Agents may now write release_note. Only people could before."; "Holders of the role lead may now decline another's finding. Only its author or a person could before." The API doc (`ConfigValidateOut.warnings`, the reference's `config.validate` row) says so; `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated.
- **Cards.** Decisions, Fields and Findings check the draft with `config.validate` 400 ms after the last edit, for an admin with changes. Each `floor_lowered` warning shows as an amber line under the row it names (a kind, `decision_kinds.<name>`; a field, `fields.<name>`; the longest name that starts the path, as a name may hold a dot); the rest show at the foot of the list (Decisions' switches, Fields' attributes, Findings' roles). Save checks the draft again unless the last check was of the same config, and when the server would take the save and it lowers the floor, asks first: "Save decisions?", each thing agents gain, a note that a person may still make the change while an agent could not propose it, Cancel and Save anyway. Cancel keeps the draft; Save anyway saves. A save the server would refuse does not ask; its problems show as before.
- **JSON editor.** The same check 400 ms after the last keystroke lists each line above the editor; Save config asks the same way ("Save config?").
- **Workflow editor.** The Moves tab lists the lines for moves above the grid and marks each such move's box; the workflow's confirm lists every `floor_lowered` warning, its Save reads Save anyway, and a save that lowers the floor always asks.

## Pictures

In the lane's `shots/` with its INDEX.md, lead's view (Project A's admin), Graphite dark, at 1280 and on a 390 phone, on a binary at 319c1171: Today | After pairs of the Decisions and Fields cards (today from the design lane's pictures, taken before this batch in the same world), with what is new boxed and labelled; option C as drawn | built, for fidelity; and the single pictures, the amber line while editing and the confirm after Save.

- Layout as drawn: the line is its own band under the row, amber, with the warning mark; the confirm is the product's dialog with the card's name in its title, Cancel and Save anyway. On a phone that dialog is the product's bottom sheet, where C drew a centred card.
- Words: the confirm lists each line as the row says it ("Agents with the role coordinator may now answer merge decisions. Only people could before."), where C drew a shorter first sentence and a second line naming the role; its note says a person may still make the change.

## Commits

| Commit | What |
|---|---|
| d1a14db0 | `config.validate` warns `floor_lowered`: `FloorChange.Words` and `At`, `FloorWarnings`, guard `floor_warning`, the API doc and the regenerated files; `TestFloorWarnings`, `TestValidateWarnsFloorLowered` and their guard cases |
| 92822b09 | The cards, the JSON editor and the workflow editor show the lines and ask first; Vitest cases |
| 319c1171 | Asks only about a save the server would take; the amber line's list item has no note role (axe); spec 204's floor case and its Decisions and Findings saves, which now ask |
| (this record's commit) | This record |

## Checks

| Check | Result | Red run |
|---|---|---|
| `TestFloorWarnings` (no engine) | 17 cases, `every_change_worded`, `fallback` pass | red with `FloorWarnings` in place and no words set: the package failed; the run kept its last 30 lines, where an attribute, a human-only move, a state's wait, finding_decline, answers_need_web, provisioning_grants and `every_change_worded` failed, each warning in the refusal's words, a move at `workflow.transitions` and a state at `workflow.states` |
| `TestValidateWarnsFloorLowered`, both engines | pass | red with guard `floor_warning` off (`config.validate` as before): fails at the warning check on both engines. The first run before the wiring failed earlier, on the test's own config (merge looser than process), since made as strict as drawn |
| `go test` whole: `./internal/workflow`, `./internal/workspace`, `./internal/api`, `./internal/proposal`, both engines | all pass: 180 tests, 261 subtests, none skipped | |
| `scripts/guard-check.sh ./internal/workspace`, both engines | 64 cases as expected | `floor_warning` off fails `TestValidateWarnsFloorLowered` on both engines |
| `go vet ./...`; `scripts/check-api-drift.sh` | clean; no drift, 181 operations | |
| `npm run typecheck` | clean | |
| Vitest, the touched files | `ConfigCards.test.tsx` 25, `configCards.test.ts`, `dialogs.test.tsx` pass | red on the UI before the change: 4 failed (Decisions' line and confirm, Fields' line and confirm, `floorByRow`, the workflow confirm's list) |
| Vitest whole, `--maxWorkers=2` | 174 files, 1,618 tests pass (at 92822b09; 319c1171's role change is read by no Vitest case, and `ConfigCards.test.tsx` passed after its valid check) | |
| `npm run build`; a binary with the UI | ok, at 319c1171 | |
| Playwright `--workers=1`, desktop and phone: 204, 68, 69, 70, 71, 144 | on the binary at 319c1171: 52 passed, 29 skipped, none failed; the floor case passed on both | the run before 319c1171: 50 passed, 2 failed, the floor case on both, at its first axe check (`aria-allowed-role`: a list item with role note), until the role went |

## Notes

- After the merge with batch 35a: 35a adds a clause to `FloorChanges` (a new open move into or out of a state only people move a ticket into or out of, R396) with no `say` line, so its warning reads its detail as a sentence at `workflow.transitions`, and does not land on a Moves box. A `say` line beside each of 35a's three `add` calls (at `moves.<from>-><to>`, in plain words) puts it there. Expect a textual conflict in `floor.go`'s moves block.
- `ConfigValidateOut.warnings`' `field` for a move or a state is the preview's key, not the floor's path: the one deviation from "the path it names" (R398), so a line can sit on the move it names.

## Review

Direction: fits R398. config.validate warns `floor_lowered` for each clause of the floor check that refuses an agent's proposal, first, in plain words; the Decisions, Fields and Findings cards, the JSON editor and the workflow editor's moves show the lines; Save asks with Cancel and Save anyway, and the workflow's confirm lists them. A move's and a state's warning name the preview's key rather than the floor's path, so the line can sit on the move (said under Notes). Against option C, side by side at 1280 and 390: the line is its own amber band under the row with the mark, as drawn; the confirm keeps C's title and buttons, in the product's dialog (a close button and a rule; a bottom sheet on a phone) and with the row's sentence and a note in its body. The lane's pictures list these.

Evidence reconciled from the lane's logs, not rerun: Go 513 run, 513 passed, none skipped or failed, both engines; guard check 64 cases as expected; Vitest whole 174 files, 1,618 tests (at 92822b09; 319c1171 then changed `ConfigCards.tsx` and `AdminConfig.tsx`, and `ConfigCards.test.tsx` passes at the head); Playwright 81 declared, 52 passed, 29 skipped, none failed, on the binary at 319c1171.

Mutants, each restored and proved the same as the commit with `cmp`:

| Mutant | Result |
|---|---|
| A floor warning at the floor's path, not the editor's key (`floorWarning`) | red: `TestFloorWarnings`, a human-only move and a state's wait |
| The floor's warnings after the others (`validateConfig`) | survived: the test's config gave no other warning, so its order check passed vacuously. Pinned by the review's test (below): red on both engines with the mutant, green without |
| The cards' check 400 ms after an edit never reaches the row | red: the Decisions and Fields cases, at the line |
| Save trusts the last check after a later edit | survived the lane's 25 cases. Pinned by the review's case (below): red with the mutant, 26 pass without |

Applied by the review: `TestValidateWarnsFloorLowered` adds a state no move reaches, so another warning follows the floor's (782ebf70); a `ConfigCards.test.tsx` case, Save checks the draft again when an edit came after the last check (bf491eae).

Open:
- No test reads the JSON editor's lines or its "Save config?" confirm, the Moves tab's lines and marks, or the workflow editor asking because a save lowers the floor (only the confirm's list is tested).
- The Moves tab shows only warnings at a move: a state's lost wait (`states.<name>`) shows nowhere but the confirm.
- If config.validate fails, Save saves without asking (the cards and the JSON editor read a failed check as lowering nothing).
- The workflow editor's Review and save opens on a check of an earlier draft, so a save within about 400 ms of an edit may not ask (the editor's existing pattern).

At the merge with batch 35a: its three new-move clauses and two `workflow.initial` clauses have no words. Each needs a `say` after its `add`: the moves at `moves.<from>-><to>`, in plain words, so the line sits on the move's box; the starting state at `workflow.initial`, where it shows in the confirm and the JSON editor (the Moves tab drops it, as above). `every_change_worded` triggers neither clause, so it stays green over them: add a new open move into a people-only state and a change of `workflow.initial` to it, and `TestFloorWarnings` cases with their words and keys. Expect a conflict in `floor.go`'s moves loop.

## Install

Installed with hotfix-batches 35a with 35f (35af), 35d and 35e as 1b1a6839 at 2026-11-12 18:55: the full check passed at 94c7f73c (candidate-36 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check with 2,096 cases, 1,269 browser tests on SQLite and 1,265 on PostgreSQL whose five failures each passed alone, the screens, 21 demos, the soak on each engine and the names check); rehearsed on a copy of live data and installed with no migration, events unchanged.
