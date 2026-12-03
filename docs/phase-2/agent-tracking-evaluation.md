# Agents keeping track: evaluation plan and design (O11)

**Summary.** Agents lose track mainly because nothing asks for an update when it matters, the list dies with the context, and "done" needs no proof. Baton already stores the list well, as items with owners and versions, but it does not yet ask for it. This plan adds hand-off settlement, drift flags, notices, evidence for done, TODO cues and easier commands, each in a slice, and an experiment to measure whether Baton beats a markdown file before anything becomes a default.

- **Status:** written 2026-10-13 for the owner's question O11 (raised 2026-10-12), during a CPU hold. Nothing was run; every byte, token and time figure is **inferred, not measured**. Proposals marked *amends 2c* or *amends 2d* change accepted plans and need a coordinator ruling.
- **Inputs:** [owner-sync](owner-sync.md); design 4, 5, 7, 10.3, 14, 15 and appendix A2, A4, A11, C1 to C5 ([design](../phase-1/design.md), [appendix](../phase-1/api-reference.md)); the [2c](slice-2c-plan.md), [2d](slice-2d-plan.md), [3](slice-3-plan.md), [4](slice-4-plan.md) and [5](slice-5-plan.md) plans; [brief coverage](brief-coverage.md). Duplicate and related *tickets* belong to O10's design (`duplicates-and-related-design.md`); this file covers an agent's own list. Bare numbers are design sections, letters the appendix's.

## 1. Why agents lose track

The ranking is a judgement of how often each mechanism occurs and what it costs. The top three each have support from more than one source. Each mechanism maps to a metric in section 4, so the experiment re-ranks them.

| # | Mechanism | Evidence |
|---|---|---|
| M1 | **Updates are optional.** Nothing asks for an update when a step finishes, before compaction or at hand-off | Manus rewrites `todo.md` throughout a task of about 50 tool calls to keep the goal in "recent attention" ([Manus](https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus)). Codex's plan tool demands exactly one step in progress ([Codex](https://github.com/openai/codex)). Recall falls with length and position ([Lost in the Middle](https://arxiv.org/abs/2307.03172), [context rot](https://research.trychroma.com/context-rot)) |
| M2 | **Compaction or a new session drops the list,** or keeps a lossy paraphrase of it | "Overly aggressive compaction can result in the loss of subtle but critical context" ([Anthropic](https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents)). Long-running harnesses rebuild state from a progress file and git ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)). Claude Code now leaves its task tools off for newer models, which track steps without a written list ([docs](https://code.claude.com/docs/en/agent-sdk/todo-tracking)). Design 7's example, #132 |
| M3 | **Done without evidence** | Agents "mark a feature as complete without proper testing" ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)). MAST counts premature termination and missing or incorrect verification as failures ([Cemri et al.](https://arxiv.org/abs/2503.13657)). Models rarely correct themselves without outside feedback ([Huang et al.](https://arxiv.org/abs/2310.01798)). Strong models pass impossible tasks by changing the tests ([ImpossibleBench](https://arxiv.org/abs/2510.20270)) |
| M4 | **Several copies of the list, none authoritative** | Beads "replaces messy markdown plans" ([Beads](https://github.com/steveyegge/beads)). **Baton has its own copy of the problem.** A list can live in four places: the summary's next step, `[ ]` marks in notes (R65), a hand-off's `next` and items. A fifth is the harness's own list |
| M5 | **Hand-offs lose state** | MAST: loss of history, withheld information. "Share context, and share full agent traces" ([Cognition](https://cognition.com/blog/dont-build-multi-agents)) |
| M6 | **Agents don't re-read before acting** | Vending-Bench runs derail when an agent misreads its own status, and not when its context fills ([Vending-Bench](https://arxiv.org/abs/2502.15840)). MAST: ignoring other agents |
| M7 | **Discoveries made mid-task are never captured** | The weakest evidence. The experiment seeds discoveries to measure it |
| M8 | **Items are vague or too big, with no test for done** | MAST's specification failures. The harnesses article lists the verification steps for each feature |
| M9 | **Whole-file rewrites corrupt prose lists** | JSON was chosen because the model is "less likely to inappropriately change or overwrite" it than Markdown ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)) |
| M10 | **Parallel agents overwrite each other** | "Conflicting decisions carry bad results" (Cognition); FM9 |
| M11 | **Lists outlive their task** | Beads summarises closed work ("memory decay") so that it stops costing context |

## 2. What Baton already does, per mechanism

| # | Existing or planned feature (slice) | Verdict |
|---|---|---|
| M1 | "Summary behind" and `requires_summary_edit` (2a); "checkpoint behind" (C1); a hand-off to release (3). Items get `no_open` (2c), but the Basic seed puts it on no edge, and nothing flags or asks about items | **GAP** for items; covered for the summary |
| M2 | The list is server state that survives any context. The digest (2d) gives only *counts* of owed items. The snapshot (2d) cuts items third (C2). Baton cannot see a harness compact its context | **Partly** |
| M3 | I19 asks for evidence only on `verified`. An item can be ticked done with nothing. `review_by_other` (3) checks the ticket, not its items | **GAP** |
| M4 | Items are the designed list, but nothing ties the other four places to them | **Partly** |
| M5 | `handoff.write` (2d); the snapshot; `holder` items (3). A departing principal keeps owning its items, and nothing makes it settle them | **Partly**; GAP for items |
| M6 | `expected_version` with `409` and `events_since` (4.3). Notices (3) cover claims and decisions only. No cheap "what changed since my last read" | **Partly** |
| M7 | `item.add` at any time, with no lease (2c). On MCP it is in the `work` group, not core. Cue extraction exists only for importers (14) | **Partly** |
| M8 | Items are capped at 200 characters; templates (4). No done criterion | **GAP** |
| M9 | Items are rows changed one at a time, with versions (2c) | **Covered**, if agents use them (F8) |
| M10 | Versions (I10), claims (3), idempotency keys (4.4). A re-added item becomes a second row, though an identical wait is returned instead (2c ruling 14) | **Covered**; duplicates partly |
| M11 | Closing a ticket cancels its own waits (2c), not its items, which stay in owed lists | **GAP** |

**One-authority rule (adopted with F6).** Items are the list. The summary's `next_step` names the item in progress. A hand-off's `next` may name item ids. Note checkboxes and free-text `next` lines are *cues* until someone makes them items. The harness's own list is a scratch copy, refreshed from `baton todo` (F8).

## 3. Features to close the gaps

No feature calls a model or connects out. Near-duplicate matching uses normalised text; embeddings could only ever be an optional local plug-in, and none is needed. **New operations join the `work` group, not core** (O1: 13,974 of 14,336 bytes in the spike). The one exception is F6's `since_seq`, an integer with no description on core's `snapshot_get` (about 40 bytes, inferred), measured by `TestCoreProfileFits` at slice 5's contract, under its trim order if it does not fit. Common refusals are as in each plan.

**F1. Item hygiene.** *2c, amends 2c.* Closes M8, M10 and M11.
- Items gain `done_when` (200 characters) and `touched_seq`, which any update or settle raises.
- An identical open item, compared after folding case and spaces, is returned with `existing: true` and no event, as 2c does for waits. A token-set overlap of 0.8 or more adds `similar` (2 ids at most) to the 200-byte acknowledgement and never refuses.
- **Entering a done or closed state drops every open item** in the same command, with the reason "ticket done" or "ticket closed". Each drop is an `item.updated` event that the owners see under *FYI*. A reopen restores them, as 2c restores waits. A workspace that wants a refusal instead puts `no_open: items` on its done edge.
- **Tests:** `TestIdenticalItemReturned` · `item_identical`; `TestCloseDropsItems` · `close_drops_items`; `TestSimilarItemHint` · `item_similar`.
- **Why 2c:** the item table is created there, so the columns cost no later migration.

**F2. Evidence for done.** *2c, amends 2c.* Closes M3.
- `no_open.items` takes a new value, `"unverified"`, which also counts as open any done item without evidence or with confidence `assumed`. An agent's done without evidence is stored as `assumed` and shown as "done · no evidence".
- The move is refused with `409 blocked`, naming the items; the fix is `item.update` with `evidence`.
- The Basic seed puts it on in-review → awaiting-approval. Seeds reach new workspaces only; the owner's demo gets it through a workflow proposal the owner approves (O4, 2d).
- **Tests:** `TestUnverifiedDoneBlocks` · `items_unverified`. **Why 2c:** the `no_open` evaluator for items becomes real there.

**F3. Settling items at hand-off.** *2d, amends 2d.* Closes M5 and M1.
- **A new operation,** `item.settle` (`POST /v1/tickets/{key}/items/settle`): write scope, key, and up to 50 entries of `{id, to: keep|done|dropped|moved, reason, evidence, ticket}`, applied as one command.
  - `keep` re-owns the item to `holder` (slice 3; until then, the settler's acting role).
  - `moved` drops it here with "moved to PA-57" and adds it on PA-57 with `source_item`.
  - Refusals: `not_item_owner`, `evidence_required`, `ticket_closed`, `too_many_items`.
- **A new edge guard,** `settle_items`: every open item the mover owns (principal, acting role, or `holder` from slice 3) needs `touched_seq` at or after the later of `state_entered_seq` (2a) and the ticket's newest substantive change (7.6) before this command. So items listed with no work since pass, while work done without looking at the list does not. In 2d this is a maximum over existing rows; if the builders find that too costly, the guard waits for slice 3's `substantive_at` and `item.settle` still ships in 2d. Otherwise: `422 items_unsettled`, listing ids and text cut to 80 characters (what fits in 1.5 KB, `omitted` the rest), with a `fix_call` to `item.settle` setting each to `keep`, so the agent reads its whole list once. Humans on the web pass, as with `requires_handoff`.
- **The Basic seed** puts it on in-progress → in-review. Slice 3 also applies it to `release: true` from active states (`items.settle_on_release`, default true).
- **MCP and UI:** `item_settle` joins `work`; the hand-off composer offers *Keep*, *Done*, *Drop* and *Move* per item.
- **Tests:** `TestHandoffSettlesItems` · `settle_items`; `TestSettleMoveAtomic` · `settle_move`. **Why 2d:** the hand-off is built there.

**F4. Items where agents read.** *2d, amends 2d.* Closes M2.
- **The snapshot** orders the caller's open items first, with `done_when`. Items stay in C2's cut place, and `omitted.items` names `item.list?owner=me`. There are no new never-cut bytes (R61).
- **The digest** gains `my_open_items`: up to 3 rows of 160 bytes, cut first, within the roughly 1,200 bytes of cut room after slice 3's reserve.
- **Tests:** `TestSnapshotMyItemsFirst` · `items_mine_first`; `digest_fit`.

**F5. Drift checks.** *Slice 3,* which brings `substantive_at`, holders and notices. Closes M1 and M5.
- **`items_behind`,** computed on read like "summary behind": the holder owns open items, has made two substantive changes (7.6) since their newest `touched_seq`, and 30 minutes have passed. It shows on C4's flags line, the board, the snapshot and the digest.
- **`items_orphaned`:** open items whose owner holds no claim on a ticket someone else holds. They appear in the owner's digest and the holder's snapshot. After a takeover, items owned by the old holder's principal show as orphaned until settled.
- **A *Check* row** goes to the responsible human when an item stays untouched while its ticket changes state twice.
- **Tests:** `TestItemsBehind` (fake clock) · `items_behind`; `TestOrphanedItems` · `items_orphaned`.

**F6. Asking at the right moment.** *Slice 3.* Closes M1, M2, M6 and M7.
- **Notices** (A4, 200 bytes) gain `items_behind` ("PA-42: 3 items untouched across 2 commits · item_settle"), `items_changed` (someone else changed the items or summary of a held ticket) and `cues`. Every response carries notices, so the first call after a compaction brings the reminder without Baton seeing the compaction.
- **`snapshot.get?since_seq=N`** adds `changed: {summary, items, waits, decisions}`, at most 300 bytes with 5 ids and then a count, charged to the cut side.
- **`item.cues`** (`GET /v1/tickets/{key}/items/cues`) runs design 14's deterministic extractor over the summary notes, the current hand-off and later notes: unticked `[ ]`, lines starting `TODO`, `FIXME` or `next:`, and `next` lines naming no item. Rows give source, line, text and any matching open item. Slice 5's importer reuses it. A `next` line may instead be an item id (`i_11`), which the snapshot resolves.
- **Tests:** `TestNoticeItemsChanged` · `notice_items_changed`; `TestSnapshotSinceSeq` · `snapshot_since`; `TestCuesDeterministic` · `cues_extract`, under the outbound dial hook; `notices_fit`.

**F7. Done criteria from templates.** *Slice 4,* which builds templates. Closes M8.
- A template's `checklist` field (slice 4 ruling 11) seeds items with `done_when`. For example, the bug-report seed gets "Reproduced · done when a failing test names the bug" and "Fixed · done when that test passes in CI".
- **`item_vague`,** a hint that never refuses, goes to an agent's item with no `done_when` that starts with "look into", "investigate", "clean up" or "improve". The setting `items.require_done_when` (agents; off) gets its default from the experiment.
- **Tests:** `TestTemplateSeedsItems` · `template_items`; `TestVagueItemHint` · `item_vague`.

**F8. Ergonomics.** *Slice 5,* which generates the CLI and the bridge. Closes M9 and M7.
- **The CLI** gains `baton item add|update|settle|cues`, and **`baton todo`**, which prints my open items across tickets as a checklist with ids (from `owed.list`, at most 2 KB).
- **`baton todo import FILE --plan`, then `--apply`,** turns a local markdown checklist into items. It is idempotent by the key `todo:<ticket>:<line hash>` and linted, so absolute paths are refused.
- **The bridge enables `work` itself** when the digest shows owned open items, sending `tools/list_changed`. This costs no core bytes; a group may take up to 8 KiB.
- **The MCP instructions** (a 2 KiB contract) gain about 300 bytes: items are the list; settle before a hand-off; tick with evidence; write `TODO:` in a note when busy.
- **The README** shows read-only harness hooks. For example, Claude Code's `SessionStart` hook, with sources `startup` and `compact`, runs `baton todo` as added context ([hooks](https://code.claude.com/docs/en/hooks)).
- **Tests:** `TestCoreLoopOverMCP` · `core_profile_fits` (bytes unchanged); `TestBridgeEnablesWork` · `bridge_work_auto`; `TestTodoImportIdempotent` · `todo_import`.

**Cut lines, in order:** the similarity hint; `item_vague`; `baton todo import`; the stale-item *Check* row; `cues` notices (the read stays). **Never cut:** F1's close and identical rules, `unverified`, `item.settle` with `settle_items`, `items_behind`, `items_changed`, `since_seq`, `baton todo`, and the bridge's auto-enable.

## 4. The experiment

**Pre-registered hypotheses,** filed as a Baton ticket from the seed *measurement* template, so the pass rules provably predate the runs (7.10):
- **H1:** arm B beats arm A on drift, orphaned items and recovery.
- **H2:** arm C beats arm B on false-done and missing items.
- **H3:** B and C each cost at most 1.15 times A's tokens per completed subtask.

**Tasks.** Six scripted tasks on Project A's checkout flow, each with 8 to 12 subtasks. Each subtask has a hidden check the driver runs. Each task also seeds two discoveries (failing checks outside the current subtask) and one scope change (a subtask cancelled by message in A, by a decision answer in B and C).

**Arms.** The same model, harness and prompt, with tracking instructions of equal length and the harness's own todo tool off. **A:** a local `TODO.md`. **B:** Baton's items, summary and hand-off through the CLI, with an MCP variant (core plus `work`) after slice 5. **C:** B plus section 3's features.

**Induced events,** each at a fixed subtask, the same in every arm:

| Subtask | Event |
|---|---|
| 3 | The harness's own compaction |
| 4 and 8 | Discoveries surface |
| 5 | `kill -9`, then a fresh session with only the repository and the tracker |
| 6 | A second agent works a sibling subtask on the same list or ticket |
| 7 | The scope change |
| 9 | A hand-off to another principal, who finishes |

**Metrics,** from Baton's event log (item events by sequence and time), the driver's copies of `TODO.md` taken at the same moments, and the hidden checks:

| Metric | Definition | Mechanism |
|---|---|---|
| Drift | Share of (item, sample) pairs whose listed state disagrees with the check, sampled at each event and every 10 tool calls | M1, M6 |
| False-done | Items marked done while their check fails, at that moment and at the end | M3 |
| Missing | Subtasks, discoveries or the scope change with no matching item (or drop) at hand-off and at the end | M7, M8 |
| Duplicates | Two open items matched to one subtask at once | M4, M10 |
| Recovery | After the kill, tool calls and tokens until the first action that advances an unfinished subtask; rework is edits to passing subtasks' files in the next 20 calls | M2 |
| Orphaned | The first agent's open items for unfinished subtasks that the second never touches | M5 |
| Lost updates | A state overwritten without being read (diffs in A, versions in Baton) | M9, M10 |
| Leftovers | Open items at the end; bytes of closed items read | M11 |
| Cost | Tokens, time, tracker calls, refusals by code (path `redaction_lint` refusals are expected friction in B) | H3 |

**Matching items to subtasks.** A deterministic matcher runs first, against each subtask's alias list. Then a rubric judge, blind to the arm, scores the rest on normalised `(text, state, owner)` rows. A person double-scores 20%, and the agreement is reported.

**Sample size.**
- **Pilot:** 2 tasks × 3 runs, arms A and B (12 runs), to estimate variance.
- **Full run:** 6 tasks × 4 runs × 3 arms (72 runs), about 290 item observations per arm. That is enough to see false-done fall from 20% to 8% (α 0.05, power 0.8, design effect 2). This planning figure is fixed after the pilot.
- **Analysis:** per-run rates paired by task, a Wilcoxon signed-rank test, and Holm's correction across metrics.

**Cost.** Each run is capped at 400k tokens, then scored as it stands and flagged. The full run is at most about 29M tokens, about 3.5 times slice 1's roughly 8M, which hit the weekly limit twice. **The owner chooses:** spread it over weeks, or run the bulk on a smaller model and confirm with 12 runs on the main one. A run cut by a usage limit is discarded and re-run, never counted as a restart.

**Running it safely on this machine.** Each run uses a fresh container from a clean image, as slices 3 and 5 do, with Baton inside on loopback and its own data directory, never the 8080 demo. Each run has its own enrolment, with tokens revoked afterwards. The only egress is the harness's model API. At most 2 runs go at once (4 agent processes). The driver waits while a hold marker exists, and reads Baton only after a run, never writing to it. Agents never push.

**When it can run.**

| After | What runs |
|---|---|
| Any time | Arm A |
| 2c | **The pilot,** A against B through `baton call`, with items and `view=current` |
| Slice 3 | The full A and B runs (snapshot, digest, hand-off, claims, notices); C with F1 to F6 |
| Slice 5 | The complete arm C and the MCP variant; the report is evidence for slice 5's acceptance |

## 5. What the acceptance run should show

Each fact runs on both engines and fails with its guard off:

1. **Resume:** in S4's variant after S3's `kill -9`, a session with history reads blocked finds its items through the digest and snapshot, settles them, and its first item change succeeds first time; re-adding an identical item returns it, with no event (`items_mine_first`, `item_identical`).
2. **Carry-over:** an agent that adds items, then writes evidence without touching them, gets `422 items_unsettled` and a `fix_call` when it leaves in-progress. After `item.settle`, kept items belong to `holder` and head the next snapshot; a moved item exists once on each ticket (`settle_items`, `settle_move`).
3. **Evidence:** a done item without evidence blocks an `unverified` edge (`409 blocked`) until evidence is attached (`items_unverified`).
4. **Drift:** on a fake clock, two commits and 30 minutes with items untouched set `items_behind` (flags line, snapshot, digest), and the holder's next response carries the notice within 200 bytes (`items_behind`, `notices_fit`).
5. **Close:** won't-fix drops open items with the reason, recorded; a reopen restores them (`close_drops_items`).
6. **Parallel:** two sessions ticking different items both succeed; on the same item, one gets `409 version_conflict` (`TestParallelItemTicks`).
7. **Cues:** a note saying `TODO: check the email receipt` yields one cue, with no outbound connection (`cues_extract`).
8. **MCP:** the core list, with `since_seq`, stays within 14,336 bytes, and the bridge enables `work` for an agent with items (`core_profile_fits`, `bridge_work_auto`).
9. **The experiment report** is filed on its pre-registered ticket, with the pass rules, every run's metrics and the exclusions. *Recommended:* it is reported, not a release gate, and it sets defaults such as `items.require_done_when`. That choice is the owner's.

**Owner decision (O11, 2026-10-13):** every arm, the pilot included, runs on Opus 5.5; no smaller model is used. The runs are staged: the 12-run pilot after 2c, arms A and B after slice 3, and arm C after slice 5. Each stage is sized to the week's remaining usage, with the owner asked before any stage over 5M tokens. Results are reported, not a release gate.
