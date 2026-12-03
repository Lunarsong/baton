# Hotfix batch 35af: batch 35f merged into 35a; the floor's parts meet

Batch 35f (BAT-173, R398) merged into batch 35a (BAT-168, BAT-174, R396, R399). Product-wide: it holds on any operator's server.

## Premise (at b86bcccf, the merge)

- The merge of hotfix-batch-35f (d61d8a72) into hotfix-batch-35a (1ca0d891) has no textual conflict: git merged `internal/workflow/floor.go`, `api/openapi.json` and `web/src/api/schema.d.ts` itself. Both batches' behaviour is in `floor.go`: 35f's human-only moves loop gives each change its words with `say` (`floor.go:131-140`); 35a's new open moves (`floor.go:168-177`, R396) and starting state (`floor.go:182-190`, R399) call `add` with no `say`.
- With no words of its own, a change warns in its refusal's words at its path (`floorWarning`, `floor.go:37-46`): a new move at `workflow.transitions`, a starting state at `workflow.initial`. Neither lands on a move in the Moves tab, and neither says what agents gain.
- The Moves tab (`web/src/pages/workflow/EditorTabs.tsx:240-282`) grouped the floor warnings by move and listed only those; a state's lost wait (`states.<name>`), a new starting state and a removed move whose state went too showed only in the confirm (35f review, finding 2).
- `WorkflowEditor.tsx:353` asked because of the floor with `|| floor.length > 0` beside `needsConfirm` (`web/src/lib/workflowDraft.ts:281`); no test read it, nor the JSON editor's floor lines (`AdminConfig.tsx:266-269`) or its "Save config?" confirm (`AdminConfig.tsx:294-317`), nor the Moves tab's lines and box marks (35f review, finding 1).
- `every_change_worded` (`internal/workflow/floorwarn_test.go:118`) set off neither of 35a's clauses.

## The change

- **Words.** Each of 35a's floor clauses says what agents gain, as 35f's do, at the place the editor shows it. A new open move, at its move (`moves.<from>-><to>`): "Agents may now move a ticket from in-review to approved. Only people moved a ticket into approved before." (or "out of done", or "out of done or into approved"). A new starting state, at `workflow.initial`: "Agents may now make a ticket that starts in approved. Only people moved a ticket into approved before.", or, for a state that awaits a person, "Agents may now make a ticket that starts in awaiting-approval, where tickets wait for a person's approval." The refusal's words (`Detail`) are unchanged.
- **The Moves tab** lists every floor warning above the moves, in config.validate's order: a move's, a new starting state's, a state's lost wait, and any other. A move's box keeps its mark and its words. So no floor warning shows only in the confirm. The lines sit above the Moves list, not on a state's row: the States tab is the desktop's only (`WorkflowEditor.tsx:515`), and a removed state has no row.
- **The workflow editor's ask** is part of `needsConfirm`: a save that lowers the floor always asks. The same rule as before, now with a test.

## Commits

- `b86bcccf` Merge hotfix-batch-35f into hotfix-batch-35a (R398 with R396, R399)
- `281e73e1` Floor: a new open move and a new starting state warn in plain words, on the move and at workflow.initial (R396, R398, R399)
- `3509bbca` Workflow editor: the Moves tab lists every floor warning above the moves, a state's lost wait and a new starting state too (R398 review, finding 2)
- `63b6612d` Workflow editor: needsConfirm asks when a save lowers the floor, and a test says so (R398 review, finding 1)
- `2b503ad9` AdminConfig test: the JSON editor's floor lines and its Save config? confirm (R398 review, finding 1)

## Checks

- Red first, each before its change:
  - Go, at the merge (`b86bcccf`) with the new tests, SQLite: `TestFloorWarnings` failed in its five new rows (a new move into, out of, and out of and into people-only states; the starting state one only people move into, and one that awaits a person: each warned at `workflow.transitions` or `workflow.initial` in the refusal's words) and in `every_change_worded` (the new move and the starting state had no words or place of their own); every other test in internal/workflow and internal/workspace passed, `go build ./...` and `go vet` clean. Green after `281e73e1`.
  - Vitest, `MovesTab.test.tsx` before `3509bbca`: 2 of its 4 failed (the list held the two move lines, not the starting state's or the state's wait; a starting state alone listed nothing). Green after.
- The tests of what 35f already did (review finding 1), each shown red by a mutant, restored by copy and compared byte for byte, the tree clean after: `needsConfirm` without the floor (the workflowDraft test, 1 of 24 red); the JSON editor's Save never asking (`AdminConfig.test.tsx`, the confirm case red); its lines never listed (the lines case red); the Moves tab's box mark gone, and its words gone from the box's name (`MovesTab.test.tsx`, the marks case red each time).
- Go, packages whole (`-count=1`): internal/api/..., internal/workflow, internal/workspace, internal/proposal. SQLite: 534 run, 408 passed, 126 skipped (the PostgreSQL subtests), none failed. PostgreSQL 17 (`scripts/with-postgres.sh`): 542 run, 542 passed. `go vet ./...` clean.
- `scripts/guard-check.sh ./internal/workflow ./internal/workspace ./internal/api ./internal/proposal`, both engines: 225 cases in 4 packages, every one as expected, among them `floor_warning` and the `proposal_config_floor` cases. The two `code_reissued` cases marked ok* (a 500 first, in TestCollectAfterReissue) are as before.
- `scripts/check-api-drift.sh` (regenerates with gen-api and compares): no drift, 181 operations.
- Web: `npm run typecheck` clean; Vitest whole (`--maxWorkers=2`) 176 files, 1630 tests passed; `npm run build` with check-bundle passed.
- Playwright (one worker, `BATON_E2E_WORKERS=1`; `--project=desktop --project=phone`), 204, 210 and 69, on a binary built from this tree with the UI just built: 22 passed, 8 skipped (69's four drawn-page captures in each project, which run only with BATON_SCREENS), none failed; 204's floor case passed on both.

## Notes

- The brief expected a conflict in `floor.go`'s moves loop; git found none (35f changed the human-only loop, 35a added the loops after it).
- The workflow editor's ask is pinned through `needsConfirm`, not by mounting the editor page: the page reads the config, the board, the members and the proposals, and the wiring is the one call.

## Fold check

Direction: fits R396, R398 and R399. Batch 35a's clauses still refuse an agent's proposal in the refusal's words: the refusal reads only a change's `Detail`, which the fold left as it was, and the fold changed nothing in `internal/proposal` or `internal/workspace`. Each now says what agents gain where the editor shows it: a new open move on its box in the Moves tab, a new starting state at `workflow.initial`. Batch 35f's order holds: `config.validate` lists the floor's warnings first. Every `add` in `FloorChanges` (24 of them) is followed by its `say`.

Where each clause shows, besides the confirm: a move's (a human-only move opened or removed, a new open move) on its box and in the list above the Moves grid; a new starting state, and a state's wait dropped or the state removed, in that list; a field's and `human_only_fields` on the Fields card; a decision kind's and `answers_need_web` on the Decisions card; `grants.finding_decline` on the Findings card; and every clause in the list above the JSON editor. `provisioning_grants` shows only in the JSON editor's list (open, below).

Evidence reconciled from the lane's logs, not rerun: Go on SQLite 534 run, 408 passed, 126 skipped (each one a `/postgres` subtest), none failed; on PostgreSQL 542 run, 542 passed; `TestConfigProposalCannotLowerFloor` passed its 22 subtests on each engine, 35a's six among them; the guard check 225 cases as expected; Vitest 176 files, 1630 tests; Playwright 30 declared, 22 passed, 8 skipped (69's drawn-page captures, which need BATON_SCREENS), on a binary the e2e setup built from the tree.

Mutants, each restored and proved the same as the commit with `cmp`:

| Mutant | Result |
|---|---|
| A new move into a people-only state loses its `say` | red: `TestFloorWarnings`, its row and `every_change_worded` |
| A new move out of and into people-only states loses its `say` | red: its row |
| The starting state's two wordings swapped | red: both starting-state rows |
| A new move's words at `workflow.transitions`, not on its move | red: the three new-move rows and `every_change_worded` |
| The workflow editor stops passing the floor to `needsConfirm` | survived the typecheck and Vitest whole (176 files, 1630 tests). Pinned by the check's change (below): the typecheck fails with it |

Applied by the check: `needsConfirm` takes the floor with no default, so a caller that leaves it out fails the typecheck (2de59ccc).

Open:
- The workflow editor's ask is pinned through `needsConfirm` and the typecheck, not by a test that mounts the editor: an empty list passed in the floor's place would pass both.
- On a desktop the editor opens on the States tab, where a starting state and a state's wait change; their lines show on the Moves tab and in the confirm, not on the States tab.
- The provisioning grants switch on the grants page saves `config.change` at once: turning it on lowers the floor with no line and no ask (batch 35f's, not this merge's).

## Install

Installed with hotfix-batches 35a with 35f (35af), 35d and 35e as 1b1a6839 at 2026-11-12 18:55: the full check passed at 94c7f73c (candidate-36 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check with 2,096 cases, 1,269 browser tests on SQLite and 1,265 on PostgreSQL whose five failures each passed alone, the screens, 21 demos, the soak on each engine and the names check); rehearsed on a copy of live data and installed with no migration, events unchanged.
