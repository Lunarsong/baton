# Hotfix batch 35a: warnings on create and move; new moves and the floor

BAT-168 and BAT-174 (R396). Product-wide: both hold on any operator's server.

## Premise (at b0ffe8f2)

### BAT-168: warnings on create and move

- `internal/ticket/create.go:204` read a new ticket's summary mentions with `ments, _, err := newMentions(...)`: the unknown_mention warnings `newMentions` returns (`internal/ticket/summarymention.go:71`) were dropped, and `api.TicketCreateOut` had no warnings field.
- `internal/ticket/transition.go:351` recorded a move's summary edit with `if _, _, err := emitSummary(...)`: the warnings `emitSummary` returns (`internal/ticket/summary.go:299`) were dropped, and `api.TicketTransitionOut` had no warnings field.
- summary.update keeps them: `internal/ticket/summary.go:625` sets `out.Warnings`, under the field's own name (`notes`), since its body has the summary fields at the top.
- The web: summary.update's warnings show nowhere. `web/src/pages/ticket/SummaryEditor.tsx:113-119` toasts "Summary saved" and reads no `warnings`; `web/src/pages/NewTicket.tsx` and `web/src/components/MoveFlow.tsx` read none either, and no page reads unknown_mention from a reply (the composer offers members as @ is typed). So "show it as summary.update does" shows nothing: the web changes only by the regenerated `schema.d.ts`.

### BAT-174: new moves and the floor (R396)

- `internal/workflow/floor.go:52-95` (`FloorChanges`) compared only the from-to pairs the config in force has: a pair it lacked was never counted, so a proposal could add a state with an open move into wont-fix, or an open move out of done, where every existing move is human_only.
- `internal/template/use.go:166` (`Version.HumanOnly`) read only the version field's `writable_by`; it has no callers.
- `internal/template/handlers.go:169` (the template check in `validate`) refused a template field without `writable_by: human` only when the config's field of that name said `writable_by: human`, not when `human_only_fields` named it. The write path already reads both (`ticket.withTemplate` merges the template's fields into the config, and `Config.FieldHumanOnly` reads `human_only_fields`).

## The change

- **BAT-168.** `ticket.create` and `ticket.transition` answer with `warnings`: unknown_mention for each summary field whose @handles name no member, named as the body names it (`summary.notes`, `summary.goal`; `underSummary` in `summarymention.go`). The write is kept. The move's warnings are set after `pending_guards` is fitted, outside the acknowledgement's budget, as other replies send theirs. Doc text on both fields; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated.
- **BAT-174, the floor.** `FloorChanges` counts a from-to pair the config in force lacks, not human_only, whose target state every existing move into is human_only, or whose source state every existing move out of is. A state with no moves in (or out) today has none only a human makes, so a move into the initial state, or any move of a new state that touches no such state, lowers nothing. The detail names the state: "the new move from on-hold to wont-fix would let agents move a ticket into wont-fix, which only a human does now". The guard `proposal_config_floor`'s description names it.
- **BAT-174, templates.** The template check refuses a field without `writable_by: human` (422 template_invalid on `fields[N].writable_by`) when the config's field says `writable_by: human` or `human_only_fields` names it, whether or not the config defines the field. `Version.HumanOnly` takes the config and reads both.

## Commits

- `3ef8eb40` ticket.create and ticket.transition answer with unknown_mention warnings (BAT-168)
- `d46136bf` Floor: a new open move into or out of a state only people move a ticket into or out of lowers it (BAT-174, R396)
- `55d5b3a2` Templates honour human_only_fields: the template check and Version.HumanOnly read it beside writable_by (BAT-174, R396)

## Checks

- Red first, each on SQLite before its change:
  - `TestStepMentionTold` (apitest, extended): ticket.create's warnings `[]`, ticket.transition's warnings `[]`; green after `3ef8eb40`.
  - `TestFloorChanges` (workflow, eight new cases and a detail check) against `floor.go` at b0ffe8f2: four "no floor change found" and the details empty; green after.
  - `TestConfigProposalCannotLowerFloor/move_into_people_only` and `/move_out_of_people_only` (proposal) against `floor.go` at b0ffe8f2: proposal.create 201; green after. `/new_move_human_only` stays proposable.
  - `TestTemplateKeepsHumanOnly` (template): the `keep-named` field without `writable_by` saved 200; `TestVersionHumanOnly`: `HumanOnly(sign_off) = false`; green after.
- Packages whole on SQLite and PostgreSQL (`scripts/with-postgres.sh`, PostgreSQL 17): internal/api (23 tests), internal/ticket (163), internal/apitest (41), internal/workflow (53), internal/proposal (62), internal/template (10): all ok.
- `scripts/guard-check.sh ./internal/proposal ./internal/template`: 144 cases, every one as expected, among them the four new `proposal_config_floor` cases and the two new `template_valid` cases. The two `code_reissued` cases marked ok* (a 500 first, in TestCollectAfterReissue) are as before this batch.
- `scripts/check-api-drift.sh`: no drift, 181 operations. `go vet ./...`: clean.
- Web: `npm run typecheck` clean; Vitest (`--maxWorkers=2`) 1613 tests in 174 files passed. No Playwright run: no page changed.

## Notes

- A state with no moves in, or none out, counts as having none only a human makes (R396's "the target is reached only by people today"): a new open move into the initial state, which no move reaches, lowers nothing (`TestFloorChanges`, "an open move into a state no move reaches").
- Only unknown_mention joins the create's and the move's warnings; ask_as_question stays summary.update's.

## Review

Verdict: install. Direction fit: the batch does what BAT-168, BAT-174, R395 and R396 ask, read non-vacuously as the coordinator ruled (a state no move enters, or leaves, is not reached only by people); the web's half of BAT-168 was rightly reported as a premise mismatch rather than built.

### Findings

- **should, a new card (design, before this batch): `workflow.initial` is no part of the floor.** A config.change setting the initial state to approved, a state only people move a ticket into, finds no floor change (a probe of `FloorChanges`: 0 changes), so every agent's ticket.create then puts a ticket where only a human could. R396 names moves; whether the initial state counts as an entry is the coordinator's call.
- **should, a new card (before this batch): handoff.write sends no warnings.** `internal/ticket/handoff.go:141-156` takes only the entry's id and the summary's version, and `:200` only the move's summary and event_seq; `api.HandoffWriteOut` has no warnings field. A hand-off whose body, summary edit or move names an unknown @handle is silent, as create and move were before BAT-168.
- **should, a new card (product-wide): the web shows no unknown_mention.** No page reads it from any reply (entry, comment, summary.update, and now create and move). The composer offers members as @ is typed, but a handle typed whole past the offer stays text and no one is told; one quiet notice after any save whose reply carries unknown_mention would close it everywhere at once. It does not block this batch.
- **nit: `template.Version.HumanOnly` has no caller.** It reads both as R396 asks, pinned by `TestVersionHumanOnly`.

Judged sound, no finding:
- The warnings' paths follow the one convention every reply uses: a warning names the field as the request body does (decision.raise's `fields.context` and `options[B].explanation`, review.submit's `findings[N].text`). summary.update's body has the summary fields at the top (`notes`); create's and move's have them under `summary` (`summary.notes`).
- The move's warnings sit outside the acknowledgement's budget, as every reply's do (R382, R384; claim.take's). The fit runs first (`transition.go`: effects at 450, `fitPending` at 460, warnings at 462); create's effects fit a separate value.
- One report per from-to pair: dropping human_only from approve and adding an open move from in-review to approved in one proposal reports each pair once. Renaming wont-fix to closed reports R395's seven removals, plus R396's new move from awaiting-approval to closed, which opens a state only people move a ticket out of (a rename is a removal and an addition). A new open move out of wont-fix, which reopen (human_only) leaves, is refused.

### Applied

- `edbc1580` `TestTemplateKeepsHumanOnly` covers human_only_fields naming a name the config defines no field for: `priority`, a ticket attribute (config validation allows only a defined field or an attribute there). Red: with the check reading `cfg.FieldHumanOnly` (which needs a defined field) in place of human_only_fields, the template's `priority` without writable_by saved 200, on SQLite and PostgreSQL; green after.

### Mutants (each restored, compared byte for byte)

- `FloorChanges` ignoring a new move into a people-only state (the condition reads only the source): killed by `TestFloorChanges` (engine-free; "a new state with an open move into wont-fix", "an open move into approved", the detail check) and `TestConfigProposalCannotLowerFloor/move_into_people_only` on SQLite and PostgreSQL.
- `Version.HumanOnly` reading writable_by only: killed by `TestVersionHumanOnly` (engine-free; `HumanOnly(sign_off) = false`).
- ticket.create's warnings dropped: killed by `TestStepMentionTold` on SQLite and PostgreSQL ("ticket.create's warnings []").
- The template check reading human_only_fields only for a field the config defines: killed by `TestTemplateKeepsHumanOnly` (`keep-attribute`) on SQLite and PostgreSQL.

### Red on both engines

- `floor.go` as before the batch: `TestConfigProposalCannotLowerFloor/move_into_people_only` and `/move_out_of_people_only` failed on SQLite and PostgreSQL (proposal.create 201).
- `handlers.go` as before the batch: `TestTemplateKeepsHumanOnly` failed on SQLite and PostgreSQL (`keep-named` saved 200).
- The move's warnings dropped: `TestStepMentionTold` failed on SQLite and PostgreSQL ("ticket.transition's warnings []").

### Checks

- internal/template whole on SQLite and PostgreSQL (PostgreSQL required): ok, 10 tests.
- The batch's own results reconciled, not rerun: the six packages ok on both engines (declared tests 23, 163, 41, 53, 62 and 10, as recorded); guard-check 144 cases as expected; API drift none over 181 operations; go vet clean; typecheck clean and Vitest 1613 tests in 174 files passed.

## Fold: R399

R399 binds the review's three should findings. Product-wide: each holds on any operator's server.

### Premise (at a585b069)

- **The initial state.** `internal/workflow/floor.go:49-243` (`FloorChanges`) compared moves, fields, states and kinds; `workflow.initial` was read nowhere in it. `intoOnly` (`floor.go:103-114`) already holds, from the config in force, each state every move into which is human_only.
- **handoff.write.** `internal/ticket/handoff.go:141-156` took the entry part's id and event_seq and the summary part's version, and `:200` the move's summary and event_seq; every part's warnings were dropped. `api.HandoffWriteOut` (`internal/api/resume.go:216`) had no warnings field. `Part.Fields` (`internal/core/part.go:50`) renames refusals only, so a warning keeps its part's field: the entry's `body` is the hand-off body's own name, the move's summary warnings are named `summary.goal` already (`underSummary`), and summary.update's `notes` is renamed by `summaryField`.
- **The web.** No page read unknown_mention from any answer. The writes that can name a handle, and where their answers land: entry.append (`web/src/pages/ticket/Composer.tsx:199`, `web/src/components/AskDialog.tsx:130`), handoff.write (`Composer.tsx:172`), summary.update for a summary or a description (`web/src/pages/ticket/SummaryEditor.tsx:114`), item.add and item.update for a step's detail (`web/src/pages/ticket/AddDialogs.tsx:176`, `:288`), ticket.transition with a summary edit (`web/src/components/MoveFlow.tsx:126`), ticket.create (`web/src/pages/NewTicket.tsx:221`, and New arc's, with the why as `summary.goal` and the brief as `summary.notes`, `web/src/pages/arcs/NewArc.tsx:169`) and doc.comment, a comment or a reply (`web/src/pages/docs/Doc.tsx:938`, `:1049`, through `act` at `:241`). The other moves (`ArcActions`, `ShapeThis`, `NewArc`, Needs' asked rows) send no summary, so they can name no handle; nor does the Ask dialog's ticket.create (`AskDialog.tsx:107`), which sends a title, labels and assignees, none of them read for handles. New ticket's summary edit after its pictures are stored (`NewTicket.tsx:257`) repeats text the create already warned on, so it shows no second notice.

### The change

- **The initial state** (R399, after R395 and R396). `FloorChanges` counts a change of `workflow.initial` to a state every existing move into is human_only (`intoOnly`, read from the config in force; a state no move enters has none), or to a state that awaits a human in the proposed config: a new ticket starts there, so an agent's ticket.create would put one where only people move a ticket. The detail names it: "a new ticket would start in approved, which only a human moves a ticket into now"; "… in awaiting-approval, which awaits a human". The guard `proposal_config_floor`'s description names it.
- **handoff.write** answers with `warnings`: unknown_mention on `body` (the hand-off's text) and under each summary field its summary edit, or its move's, changes (`summary.notes`, `summary.goal`). Only unknown_mention is relayed; the parts' other warnings (summary.update's ask_as_question, entry.append's question_open and bare_attachment) stay their own commands'. Sent outside the acknowledgement's budget, as create's and the move's are. `api/openapi.json` and `web/src/api/schema.d.ts` regenerated.
- **The web.** `noteUnknownMentions` (`web/src/lib/mentions.ts`) reads a save's answer and, when it carries unknown_mention, shows one quiet notice (an info toast): "@ghost is not a member here, so nobody was told."; several handles, from every such warning, are named once each in one notice. Every write listed above routes its answer there.

### Commits

- `7a18d486` floor: changing workflow.initial to a people-only or awaits-human state lowers it, with its tests and four guard cases.
- `eba3aaa0` handoff.write: answer with unknown_mention warnings on body and summary fields; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated.
- `106ab78d` web: one quiet notice after a save whose answer names an unknown handle; the helper's Vitest and e2e 210.
- `b390611d` (the fold check's) web: New arc's save routes its answer to the notice; e2e 210's arc test.

### Checks

- **Red first.** `TestFloorChanges` at a585b069: the two lowering cases fail, the two others pass. The proposal test binary built before the floor change, on both engines: `initial_people_only` and `initial_awaits_human` fail on SQLite and PostgreSQL (proposal.create answers 201), `initial_agents_reach` passes on both. `TestStepMentionTold` before the handoff change: fails on SQLite and PostgreSQL (`handoff.write's warnings []`). `mentions.test.ts` with mentions.ts as at a585b069: 3 failed, 27 passed (`unknownMentionNotice is not a function`).
- **Go, both engines** (`scripts/with-postgres.sh go test -count=1`): workflow, proposal, ticket, api, entry and apitest, each ok. `gofmt -l` clean; `go build ./...` and `go vet ./...` clean.
- **Guards.** `scripts/guard-check.sh ./internal/proposal` on both engines: 122 cases, every one as expected, among them the four new `proposal_config_floor` cases (`initial_people_only`, `initial_awaits_human`, each engine). Its two `ok*` lines are `code_reissued` (`TestCollectAfterReissue`), which this fold does not touch.
- **API.** `scripts/gen-api.sh`, then `scripts/check-api-drift.sh`: no drift, 181 operations.
- **Web.** typecheck clean. Vitest: `mentions.test.ts` 30 passed; the full run (`--maxWorkers=2`) 174 files, 1616 tests passed. `npm run build` with check-bundle passed, and a binary with the UI built.
- **Playwright** (`--workers=1`, desktop and phone, SQLite): 210, 129, 205 and 142, 20 passed and 4 skipped (142's screen captures, which run only with BATON_SCREENS). 210 passed on both projects.

### Fold check

Verdict: install. The fold does what R399 asks and nothing else; New arc's ticket.create, a save R399's "any save" covers that the fold had not routed, is applied at `b390611d`.
- **Mutants** (each restored, compared byte for byte): `FloorChanges` ignoring a people-only initial state, killed by `TestFloorChanges` and `TestConfigProposalCannotLowerFloor/initial_people_only` on SQLite and PostgreSQL; ignoring an awaits-human one, killed by `TestFloorChanges`; the summary edit's warnings left as `notes`, and the move's dropped, each killed by `TestStepMentionTold` on SQLite and PostgreSQL; Composer's note dropping the notice, killed by e2e 210's note test (desktop).
- **New arc, red then green.** e2e 210's arc test against a build without the routing: the answer carried `unknown_mention summary.goal` and no notice showed. With `b390611d`: typecheck clean, `npm run build` and a binary with the UI built, and 210 and 153 (New arc) on desktop and phone, 10 passed.

## Install

Installed with hotfix-batches 35a with 35f (35af), 35d and 35e as 1b1a6839 at 2026-11-12 18:55: the full check passed at 94c7f73c (candidate-36 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check with 2,096 cases, 1,269 browser tests on SQLite and 1,265 on PostgreSQL whose five failures each passed alone, the screens, 21 demos, the soak on each engine and the names check); rehearsed on a copy of live data and installed with no migration, events unchanged.
