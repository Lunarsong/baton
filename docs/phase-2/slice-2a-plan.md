# Slice 2a build plan

**Summary.** Slice 2a makes the living summary the ticket's description (ruling R30): goal, status, next step and notes, rendered as sanitised markdown, edited in place, versioned and bounded. It adds typed entries, which are superseded or closed and then collapse to one line saying why, and it puts the summary and current state at the top of the ticket page. Four guards that slice 1 recorded as pending become real refusals. The owner's demo database upgrades in place, and a test proves it from a populated slice 1 database. Three builders: server; UI; upgrade, demo and integration.

- **Status:** proposed on 2026-10-11, under the owner's authority to continue.
- **Inputs:** design 1, 2, 5, 7, 9, 10 and 17; appendix A2, A5, B, C1 to C5 and E2; the [slice 1 plan](slice-1-plan.md) and [results](slice-1-results.md); the [owner-sync log](owner-sync.md); the code at 4ccd427. Bare numbers are the design's sections; letters are the appendix's.

## 1. Scope

| In 2a | Left for later |
|---|---|
| `summary.get`, `summary.update`; an optional `summary` on `ticket.create` and `ticket.transition` | **2b:** every `decision.*` operation, authority, ratification, override, delegation, deadlines; `decision` entries written by answers; the decisions block |
| `entry.append`, `entry.list`, `entry.get`, `entry.set_state`; supersede, resolve, withdraw, decline, collapse; filters by type, state, author kind and confidence | **2c:** items; waits (question waits for 2a's questions, approval waits for `awaits_human`); `owed.list`; "Needs me"; `link.*`, parents, the cycle check; `no_open` items and `no_open_waits` made real |
| `ticket.get?view=current`, the 2a subset of the snapshot document | **2d:** `snapshot.get` with `budget=`, `handoff.write`, the session digest, the workflow editor (R31) |
| "Summary behind" (7.1) on the view and board cards | **Slice 3:** `requires_claim`, `review_by_other`, WIP, the lease on summary edits; `review.submit` (ruling 12) |
| Confidence tags and I19's `evidence_required` (ruling 11) | **Slice 4:** attachments as evidence, template sections in the summary, redaction of entries |
| Section 4's guards; the summary-first ticket page; the upgrade test | **Slice 5:** search, read markers, MCP tools |

## 2. Operations

Every write runs 1.1's pipeline: lint on every string, keys required from agents on creates, `yours` per session in a version conflict (R15, F6). Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`) are not repeated.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `summary.get` | `GET /v1/tickets/{key}/summary` | read; whole, with version, editor, `behind` | — | — |
| `summary.update` | `PATCH /v1/tickets/{key}/summary` | write; version (the summary's); names only what changes, and a change of nothing records nothing; an agent's edit of an active ticket records `pending_guards: ["lease"]` | `409 version_conflict` (current: the compact summary), `428`, `422 required_fields_missing` (emptying a field the state requires), `422 evidence_required` | `summary.updated` (changed fields' new text) |
| `ticket.create` | as slice 1 | optional `summary`; the row starts at version 1 | `evidence_required` | `ticket.created` holds it |
| `ticket.transition` | as slice 1 | optional `summary` with its own `expected_version`, in the same command | section 4; `version_conflict` on the summary | `ticket.transitioned`, `summary.updated` |
| `ticket.get?view=current` | `GET /v1/tickets/{key}?view=current` | read; section 5 | — | — |
| `entry.append` | `POST /v1/tickets/{key}/entries` | write; key | `422 reserved_entry_type` (type `decision` from every caller, web included; a correction of a decision); `invalid_reference` (target missing, elsewhere, or of the wrong type); `evidence_required`; `not_member` or `no_eligible_answerer` (an addressee); `413 too_large` (body over 16,384 bytes) | `entry.appended` (whole, with `supersedes`) |
| `entry.list` | `GET /v1/tickets/{key}/entries` | read; `type`, `state` (`current` by default, `collapsed`, `all`, or a state), `author_kind`, `confidence`, `evidence_key`; newest first; cursor | — | — |
| `entry.get` | `GET /v1/tickets/{key}/entries/{id}` | read; whole, with `why`, the corrections and answers pointing at it, and who may move it | — | — |
| `entry.set_state` | `POST /v1/tickets/{key}/entries/{id}/state` | write; version | `403 not_author` with `who_can`; `422 transition_not_allowed` (listing the moves its type has); `required_fields_missing` (`resolution`, `reason`, `superseded_by`, `answer`); `reserved_entry_type`; `version_conflict`; `428` | `entry.state_set` |

**Entry types** (7.2, 7.3; ruling 5):

| Type | Fields beyond body, confidence, evidence | States | On append |
|---|---|---|---|
| note | — | current, superseded, withdrawn | — |
| status | — | as note | supersedes the previous current status |
| evidence | `evidence_key` | as note | supersedes the current evidence of its key (F5) |
| handoff | `stopped_at`, `next`, `work` (C1) | as note | supersedes the previous current hand-off |
| correction | `target`: a non-decision entry of the ticket | as note | supersedes its target, except an open finding or question, or a hand-off (review: a newer hand-off replaces one) |
| question | `addressee`: handle, `role:<label>` or `any_human` | open, answered, withdrawn, superseded | — |
| answer | `target`: a question of the ticket | as note | answers it if from whom ruling 5 names; otherwise a reply (`question_state: "open"`) |
| finding | `severity`, `at`, number F1, F2… per ticket | open, resolved (`resolution`: URL, revision or entry), declined (`reason`), withdrawn, superseded | — |
| decision | — | — | refused until 2b (I13) |

Moves: resolve (any writer); decline (the finding's author, a human, or a `grants.finding_decline` role); withdraw (the author); supersede (the author or a human, naming a newer entry of the ticket); answered (the asker accepting an answer). Bodies and fields never change (I13, E7). **Collapse:** stored states as above; a note or correction older than the last hand-off or 14 days collapses on read. Every collapsed row carries `why: {reason, by, at}`, `by` naming the entry that collapsed it.

## 3. Data model and migrations

| Table | Columns (beyond slice 1's conventions) | Indexes |
|---|---|---|
| `summary` | (`workspace_id`, `ticket_id`) key; `goal`, `status`, `status_confidence`, `status_evidence`, `next_step`, `notes`, `edited_at`, `edited_by` | — |
| `entry` | `id` (`e_`), `workspace_id`, `ticket_id`, `type`, `body`, `fields`, `confidence`, `evidence`, `evidence_key`, `addressee`, `target_entry_id`, `state`, `resolution`, `reason`, `superseded_by`, `finding_no`, `created_seq`, the author's principal, kind, session and machine (copied, I4), `closed_at`, `closed_by`; `decision_answer_id`, `template_version_id`, `imported_from` reserved | (ws, ticket, `created_seq`); (ws, ticket, type, state); (ws, `target_entry_id`); unique (ws, ticket, `evidence_key`) for current evidence (E6); unique (ws, ticket, `finding_no`) |
| `ticket` | adds `state_entered_seq` and `unsummarised_since`, outside the version (E3) | — |

**Migrations:** `05000_summary_entry.sql`; `05001_ticket_2a.sql` (the columns, `state_entered_seq` from each ticket's latest `ticket.created` or `ticket.transitioned` event); `05002_summary_backfill.sql` (an empty version-1 summary per ticket, created by the system actor). No events (I1). With the owner's database live, numbers only ascend past the last released (01001, then 05002): `TestNoMigrationBelowReleased`; `TestSlice1MigrationsUnchanged` pins slice 1's files by hash.

**Checks.** Entries replay `entry.appended` and `entry.state_set`; summaries replay `ticket.created` and `summary.updated` from an empty version-1 baseline; ticket's `updated_seq` check counts every event naming the ticket, since entries bump it. `baton audit verify` gains E7's insert-only check, in `internal/check`, which reads the entry table itself (no new import): entry bodies and fields byte-identical to their `entry.appended` payloads.

**The owner's demo** (O4): stop, back up, `baton migrate --plan`, then `migrate` and `audit verify` on a copy, then start on the original. Upgraded tickets already in a state that requires a goal (Basic's `ready`) have none; they show "fields missing for its state" (R31's wording) and are not blocked.

## 4. Guards

| Guard | 2a | Refusal | `who_can` | Test · guard |
|---|---|---|---|---|
| Required `summary.*` (Basic: `summary.goal` into `ready`) | Real for all; `summary.update` cannot empty it there | `422 required_fields_missing`, field `summary.goal`; `fix_call` adds `summary` to the move | Writers, the caller included | `TestReadyNeedsGoal` · `summary_required`; `TestSummaryCannotEmptyGoal` · `summary_stays_filled` |
| `requires_summary_edit` | Real, agents only: an edit in the call or since entering the state (ruling 2) | `422 summary_edit_required`; `fix_call` adds `summary` | Humans in a web session | `TestAgentLeavingActiveNeedsSummaryEdit` · `requires_summary_edit` |
| `requires_handoff` | Real, agents only: a current hand-off newer than `state_entered_seq` (ruling 3) | `422 handoff_required`; `fix_call` is `entry.append` type `handoff` | Humans in a web session | `TestHandoffGuard` (a test workflow; Basic has no such edge) · `requires_handoff` |
| `no_open` findings | Real, for the severities named | `409 blocked`, violation `no_open` listing what fits, `omitted` the rest, fix naming `entry.list?type=finding&state=open` | Resolve: writers. Decline: authors, humans, granted roles | `TestOpenFindingsBlock` · `no_open_findings` |
| `no_open` questions | Real | `409 blocked`, listing questions | Addressees and their roles; askers withdraw | `TestOpenQuestionsBlock` · `no_open_questions` |
| `no_open` items, `no_open_waits` | Vacuous until 2c | — | — | Pinned below |
| `awaits_human` | Pending until 2c | — | — | Pinned below |
| `requires_claim`, `review_by_other`, WIP, `lease` | Pending until slice 3 | — | — | Pinned below |

Stage 10 reports every broken rule at once, its code the first of `transition_not_allowed`, `required_fields_missing`, `summary_edit_required`, `handoff_required`, `blocked`. As A5 asks, each real guard's test creates the blocking object just after one move and checks that the next is refused. `TestPendingGuardsSlice2a` replaces `TestPendingGuardsSlice1` (guard `pending_ledger`), pinning exactly the ledger `requires_claim`, `review_by_other`, `awaits_human`, `wip`, `lease` and the vacuous `no_open.items`, `no_open_waits` (ruling 1).

## 5. Budgets

At the write limits (R14), golden-size tests in Latin, a three-byte script and quote-heavy text (C2):

| Response | Budget | How it holds |
|---|---|---|
| Summary and entry write acknowledgements | 200 bytes | `supersedes` names one entry at most; an answer's gives `question_state`, and `entry.get` gives `who_can` |
| `entry.list` row | 360 bytes | Fixed fields first; handles cut to 20 bytes and the evidence key to 40 (R14's order); the excerpt takes the rest: at least 40 where the fixed fields leave room, 21 bytes at the least for a closed entry whose fixed fields are all at their limits, which keeps its target and why (review, `TestRowWorstCases`); `truncated`; `entry.get` whole |
| `entry.list` page | 20 rows or 8 KB | As slice 1 |
| Refusals | 1.5 KB | `blocked` lists what fits; a summary conflict's `current` cuts each field to 160 characters and leaves notes out |
| `view=current` | 16 KB | Never cut: header and summary (2,100 bytes, C1), last hand-off (1,450), flags, activity counts. Cut in C2's order (evidence, next transitions, open questions, open findings), each counted under `omitted`. Later parts stay inside C1's 12 KB |
| Board card | 360 bytes | Adds `summary_behind` |
| Feed | As A9 | A `full=true` event with a 16 KB body fills its page alone ("at least one") |

The view's flags are `summary_behind` (with `since` and cause) and fields missing for the state; notes are cut to 200 characters; activity counts give total, current and collapsed by reason. **"Summary behind"** (ruling 4): the first state change or status, evidence or hand-off entry after the last edit sets `unsummarised_since`, an edit clears it, and 30 minutes later the ticket is behind.

**The top screen at 1280×800 (C4).** Left: header 3, summary 8, flags 1 (12 of 36 lines). Right: findings 4, questions 4, evidence 4, last hand-off 1 (13). Decisions (19, 2b), waits (5), items (6) and links (1) keep their lines, so S8 measures each block against its own cap, not only the column totals.

## 6. UI

**The ticket page** (`/t/:key`): (1) the top screen, C4's 2a blocks in two columns from 1,200 pixels, a *Move* button in the header, each capped row opening in place; goal, status and next step as inline markdown clamped to their caps, notes one line with *more*; (2) details: fields, labels, assignees and slice 1's edit form; (3) entries: the composer, then the stream; (4) history: slice 1's events, and summary revisions read from `summary.updated`.

**Markdown** (ruling 13): markdown-it with `html: false`, then DOMPurify with an allow-list as a second layer. Links only `http`, `https` and `mailto`, with `rel="noopener noreferrer nofollow"`; an image becomes G10's click-to-load link, "image: alt (host)", opened in a new tab, since the content security policy forbids loading it inline; code and tables scroll in their own box; a 16 KB pathological body renders within 100 ms.

**Editing the summary.** `e` or *Edit* gives four fields with *Write* and *Preview* tabs and characters left (C1); Cmd or Ctrl+Enter saves, Esc cancels, asking when changed. Conflicts work as in slice 1 (`e2e/19-conflict.spec.ts`): a live "changed while you were editing" notice, a refused save naming who, and *Reload*, which here keeps the draft of every field the user changed.

**Adding entries.** `a` or *Add* opens the composer for note, status, question, evidence, finding and hand-off, each with its fields; *Reply* on a question; *Correct* on any entry. *Verified* without evidence shows the fix inline. An entry's menu offers *Resolve*, *Decline*, *Withdraw* and *Supersede* to those allowed.

**The stream:** newest first; current entries in full, clamped to 8 lines with *Show all*; collapsed ones a line with `why` and *Expand*, runs of three or more grouped; filter chips (type, state, author kind, confidence); *Load older*; new entries behind "n new entries" (C5); links to the entries a line names. **Board** cards show "summary behind" with text and an icon.

**Keyboard** (suspended in text fields): `e`, `a`, `j`/`k`, `x` expand, `r` reply, `.` menu, `?` help. **Phone** (below 700 pixels): C4's phone order, findings, questions and evidence collapsed, composer and filters full screen, 44-pixel targets, no sideways scroll.

**Polish.** New parts use theme tokens in both themes; axe contrast covers the ticket view; new selects and menus use slice 1's `Select` and `Picker`, added to `e2e/23-selects.spec.ts`. **Acceptance includes a screenshot pass** as in slice 1 (results, section 12): every new state (summary empty, at limits, behind, editing, in conflict; each composer type; the stream current, collapsed, filtered, empty; each entry dialog) at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit, both themes, each spacing or dropdown fault fixed and listed.

## 7. Tests

Every database test runs on SQLite and PostgreSQL (`BATON_REQUIRE_PG=1`); each behaviour's test fails with its guard off, both engines' cases in the package's `guardcases.txt`. Section 4 lists the workflow guards; the entry guards:

| Guard | Test |
|---|---|
| `reserved_decision` | `TestDecisionEntryRefusedFromEveryCaller`: agent, CLI, web and admin callers; a correction or move on an inserted decision row |
| `collapse_why` | `TestSupersededEntryCollapsesNamingItsSuperseder`: absent by default; under `state=all`, one line whose `why.by` is the superseder |
| `correction_target` | `TestCorrectionPointsAtItsTarget`; another ticket's target `invalid_reference`, another workspace's identical to unknown |
| `correction_keeps_open` | `TestCorrectionNeverClosesFindingOrQuestion` |
| `evidence_key`, `status_supersede`, `handoff_supersede` | `TestSameKeyEvidenceSupersedes` (two racing appends leave one current), `TestNewerStatusSupersedes`, `TestNewerHandoffSupersedes` |
| `aged_collapse`, `summary_behind` | `TestNotesCollapseAfterHandoffOr14Days`, `TestSummaryBehind` (fake clock) |
| `question_close` | `TestOnlyAddresseeAnswerCloses` |
| `entry_authority`, `resolve_link`, `decline_reason` | `TestWithdrawSupersedeDeclineAuthority` (`403 not_author`, `who_can`), `TestResolveNeedsLink`, `TestDeclineNeedsReason` |
| `verified_evidence`, `entry_filters`, `entry_body_audit` | `TestVerifiedNeedsEvidence`, `TestEntryListFilters`, `TestAuditVerifyCatchesEditedBody` |
| `transition_summary`, `entries_bump_ticket` | `TestTransitionWithSummaryIsOneCommand`, `TestEntryAppearsInChangedSinceScan` |

**Golden sizes** (`entry_row_fit`, `view_fit`): rows, pages, acknowledgements, a refusal with 30 open blocker findings, and `view=current` at 2,000 entries, every field at its limit.

**Upgrade** (`TestUpgradeFromSlice1World`, both engines): migrate to 01001; load `internal/apitest/testdata/slice1-world.json`; migrate to the head. `scripts/make-upgrade-fixture.sh` makes the fixture: it builds slice 1's last commit in a temporary worktree, runs its demo plus about 40 tickets moved through every state, and dumps every table with `sqlite3 -json`; rows are inserted with parameters, so one text fixture serves both engines. Then every chain verifies, every check passes, each ticket has a version-1 summary and the right `state_entered_seq`, and a summary edit, an append and a refused then accepted move into `ready` extend the old chains.

**Playwright** (both engines; Chromium at 1280×800 and 390×844; WebKit): `25-summary-first` (S8: 200 entries, every top-screen field at its limit, Latin and a three-byte script, both themes; each block within its C4 cap, each column's bottom within 800 pixels; 2,000 entries usable within 1 s); `26-markdown` (G10's hostile fixtures: no script runs, no request leaves the origin, images become links); `27-summary-edit` (edit, preview, conflict, draft kept); `28-entries` (each type; a correction collapses its target naming it, and *Expand*; resolve, reply, answer, filters); `29-ticket-keys`; `30-ticket-phone`. The axe and policy checks extend to the ticket view.

**Soak:** adds contended summary updates, appends racing on one evidence key, `entry.set_state` races, moves needing a goal or summary edit, and `decision` appends; it checks one current evidence per key, every `superseded_by` naming a newer entry of the same ticket, and no `decision` entry.

## 8. The demo

`demo/slice-2a.sh [--engine sqlite|postgres] [--keep]` follows `demo/slice-1.sh`'s pattern and setup (serve `--demo`, lead by setup link, `impl-1` on box-a, `rev-1` on box-c); each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `impl-1` creates PA-7 with a goal, and PA-8 without one, then moves PA-8 to `ready` | `required_fields_missing` on `summary.goal`, `who_can`, `fix_call`; the fix succeeds with `summary.updated` |
| 2 | PA-7 to `ready`, then `in-progress` | `pending_guards` holds `requires_claim`, `wip` |
| 3 | Status e1, then correction e2 of e1 | e2's `target` is e1; e1 superseded, `why.by` e2; hidden by default, shown under `state=all` |
| 4 | Verified evidence without evidence, then with a link (e3), then again (e4) | `evidence_required`; e4 `supersedes` e3; `entry.get` e3 names e4 |
| 5 | `rev-1` adds blocker finding F1; `impl-1` moves to `in-review` with its fields, without and then with a summary edit | `summary_edit_required` with `who_can`; then 200 with two events |
| 6 | `impl-1` moves to `awaiting-approval`; declines F1; resolves it with revision `9c41e7a`; moves again | `409 blocked` naming F1, `who_can` naming rev-1; `403 not_author`; F1 collapsed; 200 with `review_by_other`, `awaits_human` pending |
| 7 | `impl-1` asks lead; `rev-1` replies; lead answers on the web | Open after the reply; answered after lead's |
| 8 | Two hand-offs; a `decision` entry from `impl-1` and from lead | The second supersedes the first; both `reserved_entry_type` |
| 9 | A status entry; `view=current`; `audit verify` | `unsummarised_since` set; at most 16 KB; counts by reason; "demo passed" |

`--keep` also fills PA-9 with 200 mixed entries, so the owner sees collapse at scale.

## 9. README

Status "slice 2a"; what the summary and each entry type are for; agent examples with `baton call summary.update` and `entry.append`; the markdown rules; upgrading a data directory (back up, `migrate --plan`, `migrate`, `audit verify`); the new keys; regenerating the upgrade fixture.

## 10. Work packages

The contract commit is the gate: the UI starts from its generated types, the third builder from its migrations.

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `workflow`, `ticket`, new `entry`, `seed`, `check`, `cli/audit.go`, `app`, `apitest` (but B3's files); `internal/store/migrations/05*`; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** section 2's types and specs, `not_author`, the `workflow` changes (ruling 9; `Facts` gains `SummaryEdited` and `HandoffSince`), migrations 05000 to 05002, the interfaces below as stubs, the import-graph edge, regenerated OpenAPI and types. **Then** sections 2 to 5, section 7's Go tests, and goals for `--demo`'s tickets |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |
| **B3 Upgrade, demo, integration** | `internal/apitest/upgrade_test.go`, `internal/apitest/testdata/`, `scripts/make-upgrade-fixture.sh`, `tools/soak`, `demo/slice-2a.sh`, `README.md`, `scripts/check-all.sh`, `docs/phase-2/slice-2a-results.md` | The fixture and upgrade test after the contract commit; soak, demo and `check-all.sh` steps after B1; the integration run and results |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// internal/ticket: B1 implements; entry calls it.
type Ref struct{ ID, Key, State, Category string; WS, Version, StateEnteredSeq int64 }
func LoadRef(c *core.Cmd, key string) (*Ref, error) // under the lock; 404 as an unknown key
func ReadRef(ctx context.Context, q store.Queryer, ws int64, key string) (*Ref, error)
func Touch(c *core.Cmd, ticketID string, seq int64, signal bool) error // updated_seq; unsummarised_since if signal
type EntrySource interface {
	Facts(ctx context.Context, q store.Queryer, ws int64, ticketID string, sinceSeq int64) (EntryFacts, error)
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentEntries, error)
}
func UseEntries(s EntrySource) // entry's Module().Provide calls it; ticket's tests keep made-up facts
```

`entry` imports `ticket`, never the reverse (ruling 8); `app` registers `entry` after `ticket`. Each package keeps its guards and `guardcases.txt`. Any further migration takes the next number above 05002, through B1.

## 11. Risks

| Risk | Mitigation |
|---|---|
| The upgrade fails on the owner's data | The fixture test on both engines; a rehearsal on a copy; a backup; slice 1's migrations pinned |
| Markdown as an injection path | Parser without raw HTML, allow-list sanitiser, a policy forbidding inline script and remote images; hostile fixtures |
| A pathological body stalls the page | 16 KB cap; the 100 ms render test |
| Corrections dodging `no_open` | Ruling 5 |
| Empty edits gaming `requires_summary_edit` | A change of nothing records no revision |
| Same-key evidence races | Conditional supersede under the lock, the unique index, the soak |
| Later blocks overrunning the top screen | Per-block caps tested now |
| B1 is the critical path | The contract commit unblocks B2 and B3; cut lines, in order: collapsed-row grouping, summary revision history, WebKit runs of the new specs |

## 12. Rulings needed

Each has the default this plan builds.

1. **The remaining pending set.** Default: the ledger is `requires_claim`, `review_by_other`, `awaits_human` (until 2c), `wip`, and `lease` on summary edits (recorded on `summary.updated`). `no_open` items and `no_open_waits` stay vacuous, as in slice 1, unrecorded, since no row can exist. The coordinator's list named neither `awaits_human` nor WIP.
2. **`requires_summary_edit`.** Default: an edit in the same call, or a revision since the ticket entered its state.
3. **`requires_handoff`.** Default: a current hand-off entry newer than the ticket's entry into its state; `fix_call` names `entry.append`, as `handoff.write` is 2d's.
4. **"Summary behind".** Default: 30 minutes after the first unreflected signal; the literal "a signal 30 minutes newer than the summary" never flags a summary that went stale soon after an edit.
5. **Entry semantics the design leaves open.** Default: a correction never closes an open finding or question. A question closes on an answer from its addressee, a holder of its role, or a human for `any_human` (with no addressee, anyone but the asker), or when the asker accepts one. An answer to a closed question is a collapsed reply.
6. **Error codes.** Default: a new `403 not_author` with `who_can`; entry uses of `transition_not_allowed`, `required_fields_missing`, `not_member`, `no_eligible_answerer` and `too_large`; `summary_edit_required` and `handoff_required` carry `who_can`.
7. **Contract beyond A2.** Default: `entry.get` (R14's whole read); `summary` on `ticket.create` (A2 gives one only to `ticket.transition`); `view=current` in 2a as the snapshot's subset, completed in 2d; `summary_behind` on cards.
8. **Import graph.** Default: a feature package `entry`, the edge `entry → ticket`, and `ticket` reading entry facts through `EntrySource`.
9. **Config additions.** Default: `severities`, most severe first, defaulting to blocker, major, minor, nit, with `no_open.findings` checked against it; `grants.finding_decline`, empty in the seed.
10. **New C1 limits.** Default: an entry body of 16,384 bytes of UTF-8 ("16 KB" read as bytes); at most 10 evidence references per entry or summary; URLs of 1,000 characters; a finding location of 200.
11. **Confidence tags in 2a, enforcing I19 now.** Default: entries and the summary carry tags from 2a, ahead of design 17's slice 4, and `verified` needs evidence (`422 evidence_required`); evidence is a URL or an entry until attachments.
12. **A2 operations the split does not place.** Default: `review.submit` in slice 3 with `review_by_other`; `link.*`, parents and the cycle check in 2c; `handoff.write` in 2d.
13. **The markdown library.** Default: markdown-it (`html: false`) and DOMPurify, two direct runtime packages with a short transitive list (the contract commit records it from the lockfile), rather than an AST-to-React renderer and its larger tree.

## Coordinator rulings (2026-10-11)

**R32.** All 13 rulings in section 12 are accepted as written, with their defaults.

**R33 to R39** bind every builder:

| # | Ruling |
|---|---|
| R33 | **The entry source fails closed.** `app.New` refuses to start without the registered `EntrySource`, so the 2a guards (goal before ready, `requires_handoff`, no open findings or questions) can never pass vacuously. A guard case shows a transition is refused, not passed, when the source is missing. |
| R34 | **Split `wip`.** A column WIP limit counts tickets moving in (design 4.2) and becomes real in 2a. Workspace, role and principal limits count claims and stay pending until slice 3. The pending-set test lists only the claim-based part. |
| R35 | **Never-cut arithmetic at the new limits.** A hand-off reaches the snapshot, the current view and the top screen only through its bounded fields (`stopped_at`, `next`, `work`), never its 16,384-byte body. Re-run the never-cut script (appendix H4) and the C4 line budget, and record the numbers. |
| R36 | **The workspace config upgrades too.** Existing workspaces, including the owner's PA and BASIC, get defaults for the new config fields (`severities`, `grants`) at upgrade. Guards that read them behave when a field is absent. The upgrade test asserts both. |
| R37 | **The upgrade fixture comes from a pinned slice 1 commit,** `4ccd427`, built with `git archive` or a separate worktree, never the working tree. |
| R38 | **Markdown is closed.** The image rule is disabled, or images are limited to the server's own origin. `javascript:`, `data:` and other non-http(s) links are refused. Links carry `rel="noopener noreferrer"`. This is tested through the real page and its content security policy, not just the renderer. |
| R39 | **Links and parent tickets are 2c's scope:** typed links, parent and child tickets, and the cycle check (I21). They are core-model items in the brief. |

## Changes after the independent review (2026-10-11)

The fixer applied the review recorded in the [results](slice-2a-results.md), section 10. These change the contract above; the results give each finding's disposition.

- **Paths.** `entry.get` and `entry.set_state` are served under their ticket's key (`/v1/tickets/{key}/entries/{id}`), so that each locks the workspace of the key's prefix; section 2 now says so.
- **Required text.** A required text (a summary field, a ticket field, a reason, an entry's body, a hand-off's `stopped_at`) is filled only when it shows something: white space and invisible characters (U+200B and the like) do not fill it. A summary edit of white space or invisible characters alone changes nothing.
- **The status's tag and evidence** may be required (`summary.status_confidence`, `summary.status_evidence`), and `summary.update` cannot clear them there; `status_confidence: "none"` clears the tag.
- **Column WIP (R34).** A human in a web session may move past a column's limit with `confirm_wip`, recorded as `confirmed_wip` on `ticket.transitioned` (design 4.2). Creating a ticket is not a move into the first column, so it is not refused.
- **Entries.** A question goes only to a member who can write; an answer to a closed question is a reply; a finding resolved by an entry names a newer one that stands; a correction keeps the current hand-off current; an open finding or question is superseded only by a newer one of its type; an asker cannot accept their own reply; a closed entry moves for no one.
- **Refusals.** `who_can` is the last thing a refusal over 1.5 KB cuts, counted under `omitted.who_can`.
