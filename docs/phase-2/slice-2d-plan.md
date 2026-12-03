# Slice 2d build plan

> **Amended on 2026-10-31 for R143: re-anchored on 2c's confirmed code and slice 4.** This plan was written on 2026-10-12 from the code at caa6ff5, for a place after the GitHub step. Since then the rename step, the look step (the blend), the hosting step and 2c (confirmed by R166, merged at 4a1d7ea) have landed, and slice 4 is built and in review on `slice-4`. R143's order puts 2d after slice 4 and before slice 3, the find step, the proposals step and the GitHub step. The record is [the results' *Plan re-anchor*](slice-2d-results.md#plan-re-anchor). This amendment makes the plan buildable on that code; the edits in place are marked *(re-anchored 2026-10-31)*:
> - **Build order.** 2d's contract starts on slice 4's tip: `slice-4` is merged into `slice-2d` first, and 2d runs light checks only, as slice 4 did on 2c's tip (R153). Before 2d's `check-all`, `phase-2-build` is merged in with slice 4 confirmed and merged. The reason: slice 4 changes the packages 2d's contract changes (`workflow/config.go`, `workspace`, `ticket`'s view, `api`, `registry`, the migrations), its `refs` sit in the view 2d's snapshot reuses, and it builds 2d's kit parts `Reorder` and `Diff`. 2d's contract may not change slice 4's fixed interfaces; a change it needs goes to the coordinator.
> - **The GitHub step lands after 2d,** so every line that leaned on it moves to that step's own re-anchor (R145's rule): links' live pull-request status (section 2), retargeting `github.rules` on a state removal (section 6), the mirror update on a remap (section 11), its migrations in the pins (section 3) and its upgrade world (section 7). The find step and the proposals step also land after 2d.
> - **What 2c built that 2d now reads:** waits with the approval wait and `wait.*`; items with `touched_seq`, `done_when` and `item.list?owner=me`; links, parents and children; Needs me (`needs.get`), `owed.list` and the read markers; `baton wait --addressed-to-me`; the current-state view's waits, items and links blocks; `config.validate` on `change`'s path; `approval_no_exit` as its own code; turning `awaits_human` on for an occupied state. Section 2 and section 4 name each at file and line.
> - **What 2c deferred to 2d:** turning `awaits_human` off on an occupied state (2c refuses it; 2c plan, ruling 28), and O11's F3 and F4 (R87): `item.settle` with the `settle_items` guard, and the caller's items first in the snapshot and the digest. R106's three reasons and R105's `about` decisions are 2d's too (rulings-to-plans, section 7).
> - **Slice 4's surfaces 2d touches:** the lint on every new string (the registry's lint classes), `refs` in every budget (R156), the redaction registry for any new table, slice 4's `templates` and `attachments` config sections, which the editor passes through untouched, and its `Reorder` and `Diff`.
> - **Migrations 08200 onward,** above slice 4's 08100 to 08104 (R143; R84b's "10000 onwards" is superseded). Playwright 68 to 75 (R84c).
> - **Section 6 builds to the design round's pages,** `workflow-editor*.html`, `ticket-2d.html` and `digest.html` in `docs/design/blend/`, and to the kit as the look step and slice 4 built it, not to calm.
> - **Rulings 13 to 17** (section 12) are new and need the coordinator.

**Summary.** Slice 2d lets an agent stop at any moment and another session resume from one bounded read, and gives admins a real workflow editor. `snapshot.get` serves 2a to 2c's current-state view with `budget=`. `handoff.write` stops work in one command. A session-start digest of at most 6 KB rides on `session.start`. The visual workflow editor (R31) previews every change through `config.validate`, remaps occupied states with recorded events, saves only on the floor, and lets a human approve an agent's proposed change from its diff. Three builders: agent resume; workflow server and integration; UI.

- **Status:** proposed on 2026-10-12, under the owner's authority to continue; re-anchored on 2026-10-31. It is built after slice 4 (R143), starting on slice 4's tip. It was planned during a CPU hold, so no code was run, and every byte and time figure is **inferred from code, not run**.
- **Inputs:** the brief (snapshot, digests, workflows, "resumes the work from the hand-off snapshot alone"). Design 4 to 7, 10.3 and 17. Appendix A2, A3, A7, A10, C1 to C5, E2, F1 and F4. The [2a](slice-2a-plan.md), [2b](slice-2b-plan.md), [follow-up](slice-2b-followup-plan.md) and [2c](slice-2c-plan.md) plans with their rulings. The [owner-sync](owner-sync.md) log: R31, O7, O8, and the slice 1 feedback asking for a proper editor to customise the board workflow. The code at caa6ff5 (2b confirmed). Bare numbers are the design's sections; letters are the appendix's.

## 1. Scope

| In 2d | Left for later |
|---|---|
| `snapshot.get` with `budget=`. One builder serves it and `view=current` | **Slice 3:** claims in the snapshot (C1's 2,350-byte row, reserved here). `release` and `park` on `handoff.write`. The digest's claim parts and WIP. A7's claim-based ready groups |
| `handoff.write`: a hand-off, a summary edit and a move, as one command | **Slice 5:** the digest as MCP instructions (A11) |
| The session-start digest (C3), and `ticket.list?ready_for=me` | |
| The workflow editor (R31): labels and fixed keys, column order, WIP, moves and guards, required fields, `awaits_human` on occupied states (deferred by 2c), `state_map`, the preview, floor-only saves, agent proposals | Field definitions, types, priorities and labels stay on the JSON page, renamed *Advanced* |
| The authority editor, promised by the 2b plan and the README, as the editor's last tab | |
| *(re-anchored 2026-10-31)* O11's F3 and F4 (R87): `item.settle` with the `settle_items` guard; the caller's open items first in the snapshot and `my_open_items` in the digest | **Slice 3:** F5 and F6, `items_behind`, orphaned items, `snapshot.get?since_seq` |
| *(re-anchored 2026-10-31)* R106's `behind` flag with 2d's three reasons (`working_unmoved`, `items_settled_unmoved`, `handoff_unmoved`), the digest's behind rows first; whether 2d also builds the shared flag is ruling 13 | **The find step, the GitHub step and slice 3:** their own reasons |
| | *(re-anchored 2026-10-31)* **The GitHub step**, which now lands after 2d: links' live pull-request status, retargeting `github.rules` on a state removal, the mirror update on a remap |

## 2. Operations

The common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428) are not repeated. Every 403 carries `who_can`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `snapshot.get` | `GET /v1/tickets/{key}/snapshot?budget=` | read. F4's flat document: `as_of_seq`, `used_bytes`, `budget`, ticket, summary, `claim` (`{"active":null,"last":null}` until slice 3), last hand-off, waits, decisions, items, questions, findings, evidence, links (2c's parent, children and links, as `api.CurrentLinks` holds them; the GitHub step adds live status when it lands), `next_transitions` for the caller, flags (with R106's `behind`), activity, slice 4's `refs` for the text shown (R156), `omitted`. The caller's open items come first in items (F4). *(Re-anchored 2026-10-31: the view's builder is `currentView` and `fitView` in `internal/ticket/view.go`, which already holds the waits, items and links blocks and `fields_missing`.)* `budget` from R61's cap to 65,536 bytes; default 16,384 | Schema refusal outside the range | — |
| `ticket.get?view=current` (changed) | As 2a | The same builder at 16,384 bytes. 2a's nested shape is kept (v1 is additive) | — | — |
| `handoff.write` | `POST /v1/tickets/{key}/handoff` | write; key. `stopped_at`, `next`, `work` (C1); optional markdown `body`; optional `summary` and `transition`, each with its own `expected_version`. Applied in that order in one command, so this call satisfies `requires_handoff` and `requires_summary_edit`. It supersedes the current hand-off, and it becomes `handoff_required`'s `fix_call` | Those of `entry.append`, `summary.update` and `ticket.transition`, all at once | `handoff.written`, then `summary.updated`, then `ticket.transitioned` |
| `item.settle` *(re-anchored 2026-10-31; F3)* | `POST /v1/tickets/{key}/items/settle` | write; key. Up to 50 entries of `{id, to: keep\|done\|dropped\|moved, reason, evidence, ticket}`, one command. `keep` re-owns to the settler's acting role until slice 3; `moved` drops the item here and adds it on the named ticket with `source_item`. `handoff.write` may carry the same list, applied first. The edge guard `settle_items` (Basic seed: in-progress → in-review) refuses `422 items_unsettled` with a `fix_call` to `item.settle`; humans on the web pass | 2c's `not_item_owner`, `evidence_required`, `ticket_closed`, `too_many_items`; new `items_unsettled` | 2c's `item.updated` per item, and `item.added` on the target of a move |
| `digest.get` | `GET /v1/digest?since=PA:1088` | read; session tokens. Section 5's parts. The window per workspace is ruling 6's; `since=` overrides it | — | — |
| `session.start` (changed) | As slice 1 | The reply adds `digest`, read after the commit. If that read fails: `digest_omitted: true`, and the session stands | — | As before |
| `ticket.list` (changed) | As before | `ready_for=me` (ruling 5), and `behind=me`: the caller's tickets marked *Not moved*, the call the digest's behind part names (R170) | — | — |
| `config.change` (changed) | `PUT /v1/workspaces/{ws}/config` | Floor, admin, web, as before. Adds `state_map` (removed state → kept state). In the same command it remaps each ticket in a removed state, and it adds or cancels approval waits for `awaits_human` changes on occupied states. A no-op records nothing | `config_invalid` (below) | `config.changed` (adds `state_map`, `remapped`, the follow-up's `proposal`); `ticket.state_remapped` per ticket; `wait.added`, `wait.cancelled` |
| `config.validate` (changed) | As before | `change`'s code path, with `state_map`. Adds `changes`, keyed by state key and move rather than array index; `effects` per state (tickets remapped, approval waits added or cancelled, a column pushed past WIP, tickets that will show "fields missing"); and `warnings`. No lock | — | — |
| `config.get`, `board.get` (changed) | As before | States and columns carry `label`; states carry `description` | — | — |
| `proposal.create` (unchanged) | The follow-up's | Operation `config.change`; the body may carry `state_map` | The follow-up's | The follow-up's |

**New `config_invalid` violations,** each naming the state, its ticket count and a `fix_call`, with `who_can` naming the admins:

- `state_in_use` (R31): an occupied state removed with no map entry.
- `remap_invalid`: the map names a kept or unknown source, a removed or unknown target, or the state itself.
- `remap_terminal`: a map across the line between open and terminal (done, closed) categories.
- `remap_too_large`: over 1,000 tickets in one command.
- `category_in_use`: an occupied state's category moved across that line.
- `dead_end_in_use`: an occupied open state with no move out.

*(Re-anchored 2026-10-31.)* Two of these exist in 2c's code under other forms. `approval_no_exit` is already a 422 code of its own (`internal/problem/codes.go:95`; `configRefusal`, `internal/workspace/config.go:181`; guard `approval_no_exit`, `internal/workflow/guards.go:25`), so it is not new and keeps its code. A removed occupied state is already refused as a `config_invalid` violation with its count by `statesInUse` (`internal/workspace/config.go:291`, guard `states_in_use`); 2d names it `state_in_use`, adds the `fix_call` and lets a `state_map` entry satisfy it. Each violation's `field` today is an array index (`workflow.states[%d]…`, `internal/workspace/config.go:171`); 2d keys them by state and move.

**Warnings never refuse:** an unreachable state, an empty dead end, a WIP limit below a column's count, or required fields added to an occupied state.

**`ticket.state_remapped`** (about 400 bytes) carries `from`, `to`, `config_version`, `fields_missing` (10 names and a count), the wait ids added and cancelled, and `over_wip`. Its actor is the admin, or the approving human, naming the proposal and its proposer. Only `config.change` emits it (a registry test checks this). 2c's audience covers the ticket's assignees.

## 3. Data model and migrations

| Change | Where |
|---|---|
| `State.label` (40 characters; when absent, the key is shown); `State.description` (markdown, 500 characters, R52's `format: markdown`) | Config JSON; absent fields read as empty (R36), so nothing is rewritten |
| `session_seq` (`session_id`, `workspace_id`, `seq`) | A touch table: bookkeeping outside `execute`, like E2's |
| Limits: 50 states and 500 moves (from-to pairs) | `workflow.Validate` |

**Migrations 08200 onward** *(re-anchored 2026-10-31)*: `08200_session_seq.sql`, and `08201_item_source.sql` adding `item.source_item` for F3's `moved`. Neither writes an event (I1). The release guard today pins 00001 to 08007 with `lastReleased` 8007 (`internal/store/migrations/05_released_test.go:55`), on `phase-2-build` and on `slice-4` alike; slice 4 pins 08100 to 08104 and sets 8104 at its confirmation (slice 4 plan, section 13, step 7). 2d's contract takes the guard as it finds it on slice 4's tip and leaves 082xx unpinned; 2d's confirmation pins them and sets `lastReleased` to its highest. If slice 4 is confirmed without pinning, 2d's contract reports it to the coordinator rather than pin another step's files.

**`session_seq` is not `session_seen`.** `session_seen` (00001) holds a session's last-seen time; `session_seq` holds, per session and workspace, the last sequence its digest and `event.read` delivered. It joins E2's touch tables beside `read_marker` (`docs/phase-1/api-reference.md:602`), and slice 4's redaction registry lists it as exempt bookkeeping, as it lists `session_seen.*` and `read_marker.*` (`internal/redact/register.go` on `slice-4`), or `TestRedactionCoverage` fails.

**Checks.** Ticket replay learns `ticket.state_remapped`, and entry replay learns `handoff.written`. New checks, in `workspace.Checks` (`internal/workspace/check.go:29`):

- `ticket_state_known`: every ticket's state is in its workspace's config.
- Each remap follows a `config.changed` of its `config_version` in the same command.

The third check the plan listed, one open approval wait per ticket in an `awaits_human` state, is 2c's (`internal/wait/check.go:102`); 2d keeps it passing through remaps and toggles.

## 4. Guards and authority

| Rule | Test · guard |
|---|---|
| An occupied removed state needs a map entry; without one, nothing changes | `TestRemoveOccupiedStateNeverStrands` · `state_map_required` |
| One `ticket.state_remapped` per ticket, in the change's command; the ticket's version rises; `state_entered_*` kept (ruling 7) | The same test · `remap_events` |
| A remap never closes or reopens a ticket | `TestRemapNeverClosesOrReopens` · `remap_terminal` |
| A remap into an `awaits_human` state adds an approval wait, and out of one cancels it; toggling `awaits_human` on an occupied state does the same | `TestAwaitsHumanOnOccupied` · `awaits_human_effects` (replaces 2c's `awaits_human_occupied`, and takes in 2c's `TestAwaitsHumanOnAddsWaits` · `awaits_human_on_waits`, as 2c's ruling 28 asks). *Re-anchored 2026-10-31:* "on" is built: `workspace.UseAwaitsHumanOn` (`internal/workspace/awaits.go:30`) returns a count, and `turnedOn` feeds it (`internal/workspace/config.go:143`). "Off" is refused by `awaitsHumanOff` (`internal/workspace/config.go:157`). 2d widens the existing hook to cancel as well as add, and turns the refusal into the effect |
| *(Re-anchored 2026-10-31; F3)* Every open item the mover owns has `touched_seq` at or after the later of `state_entered_seq` and the ticket's newest substantive change, or the edge refuses; `moved` is one command on both tickets | `TestHandoffSettlesItems` · `settle_items`; `TestSettleMoveAtomic` · `settle_move` |
| A remap does not enforce required fields; the ticket is flagged "fields missing for its state" (R31) | `TestRemapFlagsFieldsMissing` · `remap_fields_flagged` |
| A label change is never a remap; moves by key still work | `TestRenameIsLabelOnly` · `state_key_fixed` |
| Saves are floor-only. An agent, a personal token and a member each get the follow-up's refusals; an agent sending `proposal` gets `human_only` before the proposal is read | `TestWorkflowSaveFloor` · `config_floor` |
| `handoff.write` is all or nothing | `TestHandoffWriteOneCommand` · `handoff_atomic` |

**Fail closed (R33).** `ticket` and `wait` implement the remap and the approval effects, and `app` wires them into `workspace`, so neither package imports the other. `app.New` refuses to start without them. `config.change` refuses any `state_map` or occupied `awaits_human` edit rather than skip their effects (`TestRemapHookRequired` · `remap_hook`). `identity` refuses to start without its digest function.

**Races.** Occupancy is counted under the workspace lock. A racing move either commits first and is remapped, or comes second and is refused with `transition_not_allowed`. The soak races both orders.

## 5. Budgets

At the write limits (R14), golden tests run in Latin, a three-byte script, quote-heavy text and a six-byte escape:

| Response | Budget | How it holds |
|---|---|---|
| `snapshot.get` | Default 16,384; range from R61's cap to 65,536 | The never-cut set is never cut. Then C2's order: evidence, links and next transitions (4 targets, 400 bytes), items, questions, findings, each counted under `omitted`. Superseded keys stay in 2b's decisions block. *(Re-anchored 2026-10-31:)* slice 4's `refs` list only what the shown text, pictures and evidence cite, in bare form, and are cut with the text that cites them (R156, CM4-G2); `omitted.items` names `item.list?owner=me` (F4; `internal/api/item.go:164`) |
| **The never-cut set** | **2c's R61 figure, unchanged** | 2d adds no never-cut part. The envelope (about 120 bytes) is charged to the cut side; `claim`'s placeholder to slice 3's reserve. `TestGoldenSizes2d` asserts never-cut ≤ R61's figure and ≤ cap − 2,350, in all four texts, at 2,000 entries |
| Digest | 6,144 bytes | *(Re-anchored 2026-10-31, R170:)* The parts run in this order, so that an agent finishes what it has before it takes new work: answers to its questions and decisions; its behind tickets; what it owes (waits and items); its open items; the ready list. Each list part shows up to 5 rows, then a count and its call. When the digest is over its budget of 6,144 bytes, it is cut from the end, and each part keeps at least its first row, its count and the call that lists the rest, so nothing is cut silently. The header comes before the parts and the client warning after them; neither is cut. The first part holds answers to my requests, decisions waiting on me and decisions superseded on my tickets; R105's `about` decisions sit in the superseded list. Rows are at most 160 bytes; the header holds `as_of_seq` and `since` for 10 workspaces, then a count. The calls that list the rest: `ticket.list behind=me` for my behind tickets (R106; map conflict 18), which `ticket.list` gains for this, `item.list?owner=me` for `my_open_items` (F4) and `ticket.list ready_for=me` for the ready list. `ready_for_me` rows carry why each ticket is ready and what blocks it (R75). The contract measures `behind=me`, the ready rows' bytes and the never-cut floor (the header, the client warning, and each part's first row, count and call). Slice 3's claim parts and WIP are reserved (about 2,300). The rows reuse 2c's reads: `needs.get` (`internal/needs/get.go`) for decisions waiting on me, `owed.list` for owed counts |
| `session.start` reply | 1 KB plus the digest | C2's new-session acknowledgement |
| `handoff.write`, `config.change` acknowledgements | 200 bytes | Counts of remapped tickets and of waits added and cancelled |
| `config.validate` | `changes`: 40 rows of 200 characters; `full=true` for all | `effects`: a count and 20 keys per state |
| Refusals | 1.5 KB | One violation per state; `who_can` is cut last |

**R61, respected.** If 2c raised the cap to 14 KB, the floor is 14 KB and the default stays 16 KB, leaving about 2 KB for the cut parts at the limits. If the contract finds 2d over R61's figure, 2d shrinks its own envelope and never reopens 2c's number.

*(Re-anchored 2026-10-31.)* 2c did raise it: `NeverCutBudget` is 14 KB (R150; `internal/ticket/view.go:22`) and `ViewBudget` 16 KB (`internal/ticket/view.go:18`). The never-cut set measured 10,703 bytes at 2c's contract, and 10,433 with three attachments as status evidence at slice 4's (slice 4 results, contract measurements), against 11,986 beside slice 3's 2,350. So `SnapshotMin` is 14,336, and at the default 16,384 a set at its measured size leaves about 5.6 KB for the cut parts, not 2 KB; at the floor, about 3.6 KB. `refs` are never in the never-cut set (R156). R105's `about` decisions join the decisions block only within its existing rows and bytes (ruling 15).

## 6. UI

*(Re-anchored 2026-10-31.)* **The look is the blend, not calm.** Every screen below builds to the design round's pages in `docs/design/blend/`: `workflow-editor*.html` for the editor, its tabs, dialogs and phone layout; `ticket-2d.html` for the hand-off composer, *Copy agent snapshot*, item settling and "fields missing"; `digest.html` for the digest as `baton session start` prints it. A drawn page is a layout spec (R121a): the build and its review check fidelity side by side. Where this section and a page differ, the page governs and the build records the gap. The parts come from the kit as built: `web/src/ui/` (`Dialog`, `Picker`, `Select`, `Tabs`, `Table`, `MarkdownEditor`, `StickyActions`, `StateChip` and the rest), `SettingSwitch` in `web/src/components/`, the decide page's authority table in `web/src/pages/decide/Authority.tsx`, and slice 4's `Reorder` and `Diff` in `web/src/ui/`. The JSON page is today's `/w/:ws/admin/config` (`web/src/App.tsx:51`).

**The workflow editor** lives at `/w/:ws/admin/workflow`, linked from the board header. Admins edit; members see it read-only. The JSON page becomes *Advanced*. It has four tabs (a `Select` on a phone) and a sticky bar: "4 changes · Review and save".

- **States and columns.** A **board preview strip** shows the columns as the board will, each with its label, "n/limit" WIP and an approval mark. Selecting a column highlights its allowed targets; human-only ones carry an icon *and* the text "human only". One row per state, in board order:
  - *Display name*;
  - the key: a read-only chip once saved, derived from the name until then;
  - category, WIP, and *Awaits a human* (`SettingSwitch`);
  - *Description* (`MarkdownEditor`);
  - the initial-state radio and the ticket count.

  Reorder with *Move up* and *Move down*, or Alt+↑ and Alt+↓, announced through `aria-live`; there is no drag-only path. *Remove* on an occupied state opens a `Dialog`, "3 tickets are in In review. Move them to…", which offers only allowed targets and writes the `state_map`.
- **Moves.** On a desktop, a from-by-to `<table>` with headers. Each cell is a labelled checkbox ("Allow In review → Done") with a human-only badge, and *Rules* opens the edge `Dialog`: label, human only, allowed roles (`Picker`), reason, summary edit, hand-off, no open findings, items, questions and waits. On a phone, a section per state. A rule shared by several moves asks "Edit all 3, or split this one?" The editor changes only what was touched.
- **Required fields.** Per state, a `Picker` of the ticket and summary fields, with the effect shown: "2 tickets will show fields missing".
- **Authority** (cut first). 2b's `AuthorityTable` becomes editable: the kinds (strictest first, the same reorder control), raise rules and `answers_need_web`. *(Re-anchored 2026-10-31, R170:)* `others_may_answer` is read only here, showing its value with a link to Config's switch under Decision authority, its one control (R86 X-35), on desktop and phone.

**Review and save.** Each edit runs `config.validate` after 400 ms. *Review* lists the changes marked + and − with text, then the effects with keys, then the warnings. *Save* stays disabled while any violation stands; each one links to its row. The confirm dialog restates the effects ("Moves 3 tickets to In progress; adds 2 approval waits"), then sends the whole config with `expected_version` and `state_map`. A config that moved meanwhile is diffed again, never saved blind. A no-edit save is byte-identical, so sections the editor does not show pass through untouched, slice 4's `templates` and `attachments` sections among them (`internal/workflow/config.go` on `slice-4`). *(Re-anchored 2026-10-31:)* the GitHub step lands after 2d, so no `github.rules` exist when 2d is built; retargeting a rule that names a removed state is that step's to build into this review at its own re-anchor. Slice 4's templates name no workflow state (a template's `state` is its own, active or retired), so a remap leaves them alone. Drafts are kept per workspace in `localStorage`, wrapped in try/catch.

**Proposals.** An *Approve* row for a `config.change` proposal opens it in the editor's review (R64), reached from `/p/:key`, which stays the one detail page for a proposal (R86; `web/src/App.tsx:50`). It shows the proposed config read-only, its diff against the current config from `config.validate`, and the follow-up's stale banner. *(Re-anchored 2026-10-31, R91 and R92:)* one primary *Approve* in the send bar, with undo and *Send now*, sending the stored body with `proposal`; *Deny…*, a secondary that asks the reason, then sends through the same bar labelled *Deny*; *Copy into my draft*, a plain secondary, which leaves the proposal pending. The editor shows a banner while a proposal waits.

**Elsewhere.**

- One `stateLabel` helper labels the board, cards, the move dialog, the ticket header, Needs me and filters.
- Column headers show the state's description.
- Remapped cards show "fields missing".
- The hand-off composer gains *Also edit the summary* and *Also move to…*, sent as one `handoff.write`. *(Re-anchored 2026-10-31, F3:)* it lists the writer's open items with *Keep*, *Done*, *Drop* and *Move* per item, sent in the same command. *(Re-anchored 2026-10-31, R170:)* the `settle_items` guard checks only the mover's own open items (section 4); other people's open items on the ticket are listed in the move's confirm, and under the composer's *Also move to…*, as information, and never block the move.
- The ticket menu gains *Copy agent snapshot*.
- *(Re-anchored 2026-10-31, R169 and R170:)* `ready_for=me` has no page of its own on the web. It lives in the digest's ready part and in the line under a hand-off that says who picks the ticket up next, as `ticket-2d.html` and `digest.html` draw them; agents also read it with `ticket.list ready_for=me`.
- *(Re-anchored 2026-10-31, R106 and R170:)* a behind ticket's card and header carry the mark "Not moved" with its reason: worked on but not moved, items settled but not moved, or handed off but not moved. 2c's "Summary behind" keeps its words, so one card never shows the same word for two things; `behind_flag` stays the API's name.

**The kit** *(re-anchored 2026-10-31)*: slice 4 builds `web/src/ui/Reorder.tsx` and `web/src/ui/Diff.tsx` to this section's spec, and 2d uses them. `Diff` takes `changes` with paths, which `workflow.Diff`'s keyed `Change` feeds. A change 2d needs in either goes through the coordinator to slice 4's lane while slice 4 is open. Every page uses the look step's target sizes and theme tokens; focus returns after each dialog; axe checks each tab.

**Acceptance includes the screenshot pass:** every tab and dialog, full, empty, with violations, the remap dialog, proposal mode and stale. Each at 1280×800 and 390×844 in Chromium and at 1280×800 in WebKit, in the look step's looks (the themes and palettes its specs set), each beside its drawn page. Then the critic loop on the owner's lenses (ease of use, coherency, polish, workflows with "change the workflow" walked end to end, phone, accessibility), at most 3 rounds.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`). Facts are asserted as rows, sequences and moves.

| Acceptance fact | Test · guard |
|---|---|
| **An agent resumes from the snapshot after its session ends.** `impl-1` on box-a builds PA-42 (a decision in force, an item, a finding, an external wait), sends `handoff.write`, and ends its session. On box-b, and in an `impl-2` variant, the new digest lists PA-42 under `ready_for_me` along with lead's answer. A client limited to `session.start`, `digest.get`, `snapshot.get` and writes ticks the item and edits the summary, citing PA-D7. It then makes the hand-off's named move first time, with the snapshot's versions and fields. Repeated at 2,000 entries, every field at its limit | `TestResumeAfterSessionEnds` · `snapshot_handoff`, `snapshot_versions`, `digest_ready` |
| **Removing an occupied state never strands a ticket.** With no map, `state_in_use` with its count, and nothing changes. With a map, every ticket is in a kept state, with one event each, and `ticket_state_known` passes. A racing move is tested in each order | `TestRemoveOccupiedStateNeverStrands` · `state_map_required`, `remap_events`; `e2e/68-workflow-editor` |
| An agent dry-runs, proposes with a map, and is refused saving directly; lead approves the identical body | `TestAgentProposesWorkflowChange` · `proposal_mismatch`; `e2e/69-workflow-proposal` |
| *(Re-anchored 2026-10-31)* The hand-off settles the writer's items, and the next session sees its own items first | `TestHandoffSettlesItems` · `settle_items`; `TestSnapshotMyItemsFirst` · `items_mine_first`; `TestBehindReasons` (2d's three reasons) · `behind_flag` |

| Behaviour | Test · guard |
|---|---|
| Snapshot | `TestSnapshotBudget` (12, 16 and 64 KB and R61's floor; cut order and counts) · `snapshot_budget`; `TestViewIsSnapshot` · `view_snapshot_same`; `TestNextTransitionsForCaller` · `next_for_caller` |
| Hand-off | Section 4's; `TestHandoffSatisfiesRequiresHandoff` · `handoff_order` |
| Digest | `TestDigestWindowPerSession` (live sessions never share a window) · `digest_window`; `TestSeenSeqOnlyWidens` · `seen_seq`; `TestReadyForMe` · `ready_for`; `TestBehindForMe` (`ticket.list behind=me` lists the caller's own tickets with the flag, and no one else's) · `behind_for` |
| Editor server | Section 4's; `approval_no_exit` is 2c's, tested by `TestApprovalWaitLifecycle` (re-anchored 2026-10-31), and 2d adds only the editor's link to its row; `TestOccupiedDeadEnd` · `dead_end_in_use`; `TestConfigDiffKeyed` · `diff_keyed`; `TestValidateMatchesChange` · `validate_same_path` |
| UI (Vitest) | `ui_roundtrip` (a no-edit save is byte-identical); `ui_shared_rule_split`; R52's test finds `State.description` |

**Golden sizes** (`snapshot_fit`, `digest_fit`) cover section 5's rows.

**Upgrade** *(re-anchored 2026-10-31)* (`TestUpgradeFromSlice4World`, both engines, beside 2c's `TestUpgradeFrom2cWorld`) uses a fixture made at slice 4's confirmed commit, as slice 4's was made at 2c's. The migrations 08200 and 08201 apply with no event. Labels read as keys. The Basic and `--demo` configs, and an owner-shaped fixture, pass the new violations. The first digest after the upgrade has a window.

**Playwright** *(re-anchored 2026-10-31; R84c: 2d takes 68 to 75)*: `68-workflow-editor`, `69-workflow-proposal`, `70-workflow-phone`, `71-workflow-keyboard` (reorder, the moves table, dialogs, axe), `72-handoff-composer` (with item settling), `73-state-labels`; 74 and 75 stay free for the critic loop's fixes.

**The soak** races state removals against moves. It also covers approvals after occupancy changes, `awaits_human` toggles, and hand-offs with moves, running section 3's checks each round.

## 8. The demo

`demo/slice-2d.sh [--engine sqlite|postgres] [--keep]` is set up as 2c's, with `lead`, `pat`, `impl-1` on box-a and box-b, `impl-2` and `coord-1`. Each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `impl-1` on box-a works PA-7 (checkout flow): lead answers a decision; `impl-1` adds an item and a wait, then `handoff.write` with a summary edit | One command; events in order |
| 2 | `impl-1` ends its session; box-b starts one | The digest (≤ 6 KB) lists PA-7 and lead's answer |
| 3 | box-b reads the snapshot at the default budget, at the floor, and at `budget=100` | ≤ 16 KB, holding the hand-off and the verbatim answer; never-cut kept; a schema refusal |
| 4 | box-b ticks the item, edits the summary and moves PA-7, from the snapshot alone | Each succeeds first time |
| 5 | `impl-2` resumes PA-8, which `impl-1` handed off | Listed in its `ready_for_me`; resumed |
| 6 | `coord-1` dry-runs removing `in-review`, which holds PA-9 and PA-10 | `state_in_use`, count 2, a `fix_call` |
| 7 | `coord-1` proposes it, mapped to `in-progress`, then saves directly | PA-P1; `human_only` |
| 8 | lead approves PA-P1 | `config.changed` names PA-P1 and `coord-1`; two remaps by lead; `ticket_state_known` |
| 9 | lead relabels `in-progress` "Doing"; `impl-1` moves by the key; lead sets `awaits_human` where a ticket sits | No remap; 200; `wait.added` by lead |
| 10 | lead maps an open state to `done`; `audit verify` | `remap_terminal`; "demo passed" |

`--keep` leaves a pending workflow proposal and a ticket flagged "fields missing".

## 9. README

The README's status becomes "slice 2d". New sections cover:

- resuming from the snapshot, with `baton call handoff.write`, `snapshot.get` and `budget=`;
- the digest (`baton session start` prints it; `digest.get --since`);
- the workflow editor: labels versus keys, reordering, removing a state with a map, `awaits_human`, and approving an agent's proposal;
- upgrading: back up, `migrate --plan`, `migrate`, `audit verify`.

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Agent resume** | `internal/api`, `problem`, `registry`, `core`, `ticket`, `entry`, `identity`, `feed`, `cli`, `client`, `app`, `decision/digest.go`, `apitest` (but B3's files); *(re-anchored 2026-10-31)* `item` (F3's `item.settle`, F4), the `behind` reasons (ruling 13), and `session_seq`'s exempt entry in `internal/redact/register.go`; new `internal/digest` and `internal/seen`; the migrations 08200 and 08201; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** specs, types, codes, `State.label` and `description`, the hooks as fail-closed stubs, the migration and pins, H4 re-run with R61's figure recorded, regenerated OpenAPI and types. It also adds the four new operations (`snapshot.get`, `handoff.write`, `item.settle`, `digest.get`) to both the CLI's and the client's tables, which derive from `api.Specs()` (the follow-up's pin; R173), and names the seam where `session.start` reads the digest after its command commits (`core.Write`'s `After`, R173). **Then** snapshot, hand-off, digest, `session_seq`, `ready_for=me` and their tests |
| **B3 Workflow server and integration** | `internal/workflow`, `workspace`, `wait`, `check`; `upgrade_test.go`, `testdata/`; `scripts/`; `tools/soak`; `demo/slice-2d.sh`; `README.md`; the results | After the contract: validation, diff, effects, remap and approval effects, checks, fixture and upgrade test. After B1: soak, demo, integration run, results |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// core (B1): the after-commit step (R173). It runs once the command has
// committed, outside its transaction and lock, only reads, and never fails
// the command; a replay does not run it. session.start is its one user.
type Write[I, T, O any] struct {
	// … the phases as before, then:
	After func(ctx context.Context, c *ReadCmd, in *I, out *O)
}

// ticket (B1): one builder for both reads. The caller is core.Actor (R173).
func Snapshot(ctx context.Context, q store.Queryer, ws int64, key string, caller *core.Actor, budget int) (*api.Snapshot, error)
const SnapshotDefault, SnapshotMax, ClaimsReserve = 16 << 10, 64 << 10, 2350
var SnapshotMin = NeverCutBudget // R61's cap
func Remap(c *core.Cmd, from, to workflow.State, cfgVersion int64) ([]api.Remapped, error)
// 2c's WaitSource gains, implemented by wait (B3):
//   Remapped(c *core.Cmd, t *Ref, from, to workflow.State) (added, cancelled []string, err error)

// workspace (B3): app wires these; fail closed.
func UseRemapper(r func(c *core.Cmd, from, to workflow.State, v int64) ([]api.Remapped, error))
func UseAwaitsHuman(a func(c *core.Cmd, state string, on bool) (added, cancelled []string, err error))
// Re-anchored 2026-10-31: this widens 2c's UseAwaitsHumanOn (internal/workspace/awaits.go:30,
// which returns a count) and replaces it; app's wiring and the fail-closed error
// (errNoAwaitsHumanHook, internal/workspace/config.go:139) move with it. The contract
// declares it beside UseAwaitsHumanOn, which nothing replaces yet; B3 builds it, moves
// the wiring and removes the old hook in one change, so one hook remains (R173).

// workflow (B3): pure.
type StateMap map[string]string
type Change struct{ Path, Before, After string } // "states.in-review.label"
func Diff(old, new Config) []Change
func StateProblems(old, new Config, m StateMap, occupied map[string]int) []problem.Violation
func Warnings(cfg Config, occupied map[string]int) []problem.Violation

// identity and digest (B1). identity owns SessionRef and the hook; session.start's
// After reads the digest through it, and an error or a digest over 6,144 bytes
// answers digest_omitted (R173).
type SessionRef struct{ SessionID, ActorID string }
func UseDigest(f func(ctx context.Context, q store.Queryer, s SessionRef) (*api.Digest, error))
// seen (B1): the session_seq touch table, called by feed and digest.
func Saw(sessionID string, ws, seq int64) // coalesced; flushed with the touch tables
```

**New edges:** `digest → ticket, decision, needs, wait, seen, identity` and `feed → seen`, never the reverse: `identity` owns `SessionRef` and never imports `digest` (R173); `seen` imports only `store`. `app` registers `digest` last and wires the hooks. Later migrations go above this one, through B1.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| A remap strands or silently closes work | A required map; the open/terminal line; `ticket_state_known`; racing moves in the soak |
| A large remap holds the lock | 1,000 per command, timed in the soak at the cap |
| The new violations refuse the owner's next save | The upgrade test runs them on an owner-shaped fixture; each violation links to its fix |
| The snapshot squeezes slice 3's claims | No new never-cut part; the reserve is asserted |
| The editor drops sections it does not show | The round-trip test; whole-config saves |
| Claims meet remaps | For slice 3's plan: a remap out of an active category with a live claim needs its own rule |
| A mirrored ticket's state changes by remap | *(Re-anchored 2026-10-31:)* the GitHub step lands after 2d, so its mirror does not exist yet. Its own re-anchor queues a mirror update on `ticket.state_remapped`, as on a move |
| *(Re-anchored 2026-10-31)* Slice 4 is still in review when 2d starts | 2d builds on slice 4's tip with light checks only, and merges `phase-2-build` with slice 4 confirmed before its `check-all` (R153's pattern); a fix slice 4 makes later arrives through that merge |

B1's contract is the critical path. **Cut lines, in order:**

1. The Authority tab (the read-only table stays).
2. State descriptions.
3. *Copy agent snapshot*.
4. The preview strip's move highlighting.
5. WebKit runs of the new specs.

## 12. Rulings needed

Each has the default this plan builds.

1. **Re-anchor (as R56).** B1 first reconciles with 2c's and the GitHub step's results and code at the GitHub step's confirmed commit, then pins their migrations and records R61's figure. *(Re-anchored 2026-10-31:)* B1 reconciles with 2c's and slice 4's results and code on slice 4's tip, takes the release guard as it finds it, and records R61's figure as slice 4 measured it (10,433 to 10,703).
2. **Never cut.** 2d adds no never-cut part. The budget floor is R61's cap. The envelope is charged to the cut side, and slice 3's reserve holds (section 5).
3. **One builder.** `snapshot.get` (F4's flat shape) and `view=current` (2a's shape) agree at 16 KB.
4. **`handoff.write` now,** with `release` and `park` added in slice 3. Each part records its own event. `entry.append` of type `handoff` stays, unchanged.
5. **The digest** goes in `session.start`'s reply (1 KB plus 6 KB) and in `digest.get`. Claims and WIP come in slice 3. Until then, `ready_for_me` lists only tickets with no open wait, in any category, since no agent can start work that waits on an event, a person or a decision (R180, R182). It lists the work in hand first: active tickets assigned to me or whose last hand-off's acting role is mine; then the new work: ready-category tickets assigned to me, or unassigned and matching my role (R179's CB1-G10).
6. **The window store.** `session_seq` is a fifth bookkeeping exception to I1 (E2). The digest and `event.read`'s last delivered event raise it. It is flushed every 30 s and at session end, so a lost flush only widens the window.
7. **Keys and labels.** `name` is the fixed key, `label` is for display only, and the API speaks keys. A remap raises the ticket's version but keeps `state_entered_at` and `state_entered_seq`, so done tickets keep the board's 7-day rule and no guard asks for new work. It is neither a substantive change nor a "summary behind" signal.
8. **Remap limits.** Maps go state to state, never across the open/terminal line, at most 1,000 tickets per command. A remap past a column's WIP limit is allowed and recorded as `over_wip`, because a proposal's body carries no human confirmation. A map entry for a state already emptied is a no-op.
9. **Occupied-state edits.** `awaits_human` changes add or cancel approval waits in the command. `approval_no_exit` and `dead_end_in_use` refuse; the other problems warn.
10. **The preview is `config.validate`,** on `change`'s code path, with keyed `changes`, `effects` and `warnings`.
11. **Editor scope.** States, moves, required fields and authority. Field definitions, types, priorities and labels stay on *Advanced*. The GitHub step's rules keep that step's own form; the editor only retargets them when a state is removed. Limits: 50 states, 500 moves, 500-character descriptions.
12. **Proposals** reuse the follow-up's: they are approved from the editor's review, never edited on approval, and *Copy into my draft* covers changes.

*Added on 2026-10-31 at the re-anchor; each needs the coordinator and has the default this plan builds.* Ruling 11's GitHub sentence moves to the GitHub step, which lands after 2d.

13. **R106's shared `behind` flag.** R109d gave the flag (`ticket.Behind` with a registry of reasons, the board mark, the 24-hour *Check* row and `behind_flag`) to the find step as the first to land, and the map's conflict 15 to the GitHub step; under R143 2d lands before both. *Default:* 2d builds the shared flag with its three reasons, shown in the view's and snapshot's flags, on the board card and as the digest's first cut-side rows, with the *Check* row through 2c's Check source. The find step, the GitHub step and slice 3 add their reasons to its registry.
14. **`State.description` and redaction.** The config is linted whole as text (`internal/api/workspace.go:147`), but slice 4 exempts `workspace.*` from redaction ("an admin's settings", `internal/redact/register.go` on `slice-4`). A description is free markdown, and its earlier values stay in `config.changed` events, which R160's reach to earlier values does not cover. *Default:* keep the exemption; the lint refuses secrets at write, and an admin edits a description away. The alternative makes the config a redaction target in 2d.
15. **R105's `about` decisions in the snapshot.** The map puts decisions in force that are `about` the ticket in the never-cut decisions block; today the block reads only blocking waits and decision entries (`internal/decision/current.go:36` to 60). *Default:* they join the block within its existing rows and bytes, so the never-cut figure does not rise (ruling 2); the contract measures it, and if they do not fit they go to the cut side.
16. **Migrations 08200 onward,** a hundred above slice 4's 08100, as slice 4 took 08100 above 2c's 08000 (R143's rule).
17. **The build order.** 2d's contract starts on slice 4's tip with light checks, and `phase-2-build`, with slice 4 confirmed and merged, is merged in before 2d's `check-all` (R153's pattern). The alternative, waiting for slice 4's confirmation, costs the review rounds' time and gains nothing, since slice 4's fixed interfaces are built and ruled (R157 to R168).

## Coordinator rulings (2026-10-12)

**R72.** All 12 rulings in section 12 are accepted with their defaults, as sharpened by R73 to R76.

| # | Ruling |
|---|---|
| R73 | **The editor is the owner's ask, so it is not cut before the agent side.** The cut list puts the authority tab first, then the keyboard reordering. The workflow editor's states, moves, required fields, preview and remap are never cut. |
| R74 | **The editor gets the critic loop.** Its screens join the polish batch's capture and critic panel (ease of use, coherency, polish, workflows, phone, accessibility) before 2d is confirmed. The workflows critic walks these tasks end to end: rename a state, add a column, make a move human-only, remove an occupied state with a map, and approve an agent's proposed change. |
| R75 | **The session-start digest is checked by an agent's eyes.** One acceptance test starts a session as an agent client would, with only `session.start` and the digest. It asserts that the digest alone names the next ticket to take, why, and what blocks it, at 6 KB on the write-limit world. |
| R76 | **`session_seq` is the fifth bookkeeping write.** Design section 1's list of writes outside `execute` gains it in the contract commit, and the import-graph and I1 tests name it. |

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [consistency review](plan-consistency-review.md) and the [tracking evaluation](agent-tracking-evaluation.md).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. **Rulings since this plan:** R91 to R109, mapped in [rulings-to-plans.md](rulings-to-plans.md).
