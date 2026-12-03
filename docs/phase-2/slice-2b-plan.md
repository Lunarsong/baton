# Slice 2b build plan

**Summary.** Slice 2b makes decision requests native (the owner's addendum; design 8). Any actor raises a question with options, a recommendation and a default; it blocks tickets through decision waits, now real rows. A human answers on a card that works on a phone or in a batch; Baton writes the answer byte for byte onto every ticket it concerns and unblocks them in the same command. Agents answer only what the authority rules allow, and are told who can. Nothing edits an earlier answer; a server-side job applies deadlines; the owner's 2a demo upgrades in place. Three builders: server; UI; feed, audit, upgrade, demo and integration.

- **Status:** proposed on 2026-10-11, under the owner's authority to continue.
- **Inputs:** the addendum; design 1, 6 to 10 and 17; appendix A2, A5, A6, A9, B, C1 to C5, E2, F9 to F11, F18 to F22; the [2a plan](slice-2a-plan.md) and [results](slice-2a-results.md); the [owner-sync log](owner-sync.md); the code at dbea7c1. Bare numbers are the design's sections, letters the appendix's.

## 1. Scope

| In 2b | Left for later |
|---|---|
| Every `decision.*` operation in A2, plus `decision.reopen` and a system-only `decision.deadline` (rulings 3, 9) | **2c:** other wait kinds, `wait.*`, `owed.list`; "Needs me" (*Check*, *FYI*); `addressed_to=me`; "Correct my answer" (C5); items from decisions; links, parents, cycles |
| Authority: raise rules, effective authority, the seed as config, admin edits as recorded config versions, `answers_need_web`, the `decide` scope | **2d:** decisions in the snapshot and digest; a visual authority editor |
| Ratification, override, delegation, reclassification, supersession, deadlines, escalation | **Slice 3:** notices to holders; `ticket.unblocked` for parked work |
| The `wait` table, kind `decision`; `no_open_waits` real for it; closing a ticket cancels its waits (I17) and moots decisions | **Slice 4:** attachments as evidence, inline images; redaction of answers |
| Baton-written `decision` entries (I13); the decisions block; Decide, cards, batch mode, raising, search | **Slice 5:** MCP tools (O1), full-text search, email and chat; **later:** passkeys, a ratification cap |

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, `428`) are not repeated. `…` is `/v1/decisions/{key}`, which locks the key's workspace (R40, section 4).

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `decision.raise` | `POST /v1/workspaces/{ws}/decisions` | write; key; 2 to 6 options; raise rules; addressee as 2a's questions; each of `blocks` (at most 20) gets a wait; superseding a human-backed decision stores `reversal` (F9); an `apply_default` that cannot apply is stored, and reported, as `escalate` | `not_member`, `no_eligible_answerer`, `deadline_too_soon`, `supersedes_or_unrelated_required`, `supersession_conflict`, `ticket_closed`, `too_many_waits`, `invalid_reference`, `evidence_required`, `too_large` | `decision.raised`, `wait.added` |
| `decision.amend` | `PATCH …` | the raiser; version; before the first answer; kind only stricter; `blocks` adds or cancels waits, the tickets it adds naming each human-backed decision in force as a raise's do (R59) | `not_raiser`, `field_immutable`, `decision_closed`, `supersedes_or_unrelated_required` | `decision.amended`, `wait.*` |
| `decision.withdraw` | `POST …/withdraw` | the raiser, or a human addressee on the web; reason; cancels waits; a reclassification's successor restores the old answer | `not_raiser`, `decision_closed` | `decision.withdrawn`, `wait.cancelled`, `entry.state_set` |
| `decision.reopen` | `POST …/reopen` | moot only; the raiser or a human; `blocks` an open ticket; a new deadline if passed | `transition_not_allowed`, `ticket_closed` | `decision.reopened`, `wait.added` |
| `decision.answer` | `POST …/answers` | `decide`; key; version; section 4 | `human_only_decision`, `human_only`, `not_addressee`, `self_answer`, `decision_closed`, `supersession_conflict`, `reasoning_required`, `not_delegable`, `transition_not_allowed` | `decision.answered`, `.superseded`, `.overridden`; `wait.satisfied`; `entry.appended`, `entry.state_set` |
| `decision.answer_batch` | `POST /v1/decisions/answers` | up to 50 items, each a `decision.answer` command (ruling 2) | per item | per item |
| `decision.record` | `POST /v1/workspaces/{ws}/decisions/record` | floor; the kind's authority; the recorder's words, `source`; entries on `tickets`; `supersedes` and `unrelated_to` name each human-backed decision in force on them, as a raise's do (R59) | `human_only`, `human_only_decision`, `supersedes_or_unrelated_required` | `decision.recorded`, `entry.appended` |
| `decision.reclassify` | `POST …/reclassify` | floor; the new kind's authority; stricter only; an answered one gets a successor in the caller's name, the marker, waits on open tickets (A6) | `human_only_decision`, `field_immutable`, `supersession_conflict`, `transition_not_allowed` | `decision.reclassified`, `.raised`, `wait.added`, `entry.state_set` |
| `decision.take` | `POST …/take` | `decide`; advisory, 15 minutes | — | `decision.taken` |
| `decision.get` | `GET …` | whole; `view=card` bounded | — | — |
| `decision.list` | `GET /v1/decisions` | no stream: the caller's workspaces; `waiting_on=me`, `principal:`, `role:`; `workspace`, `urgency`, `kind`, `state`, `q` | — | — |
| `decision.deadline` | none | system only | — | `decision.defaulted`, `.escalated`, `ratification.stood`, `wait.satisfied`, `entry.appended` |
| `ticket.transition` (changed) | as 2a | into done or closed: cancels open waits; a decision losing its last is moot | — | `wait.cancelled`, `decision.moot` |
| `config.change`, `member.*`, `machine.*` | as slice 1 | section 4; scope `decide` | `config_invalid`, `no_eligible_answerer` | — |

**An answer's effects, in one command:** the insert-only answer row, with the answerer's full identity and the config version judged under; the effective answer; A6's conditional supersession; satisfied waits closed; a `decision` entry on every ticket that waited on it or carries an entry of its chain, older ones collapsed (`superseded`, `overridden`, `reclassified`); ratification pending when asked.

**Waiting on me:** what the caller may answer, finalise or ratify; for an agent session, only what is addressed or delegated to its principal or acting role, never its principal's own. **The feed:** compact `decision.answered`, `.recorded` and `.defaulted` events carry the answer as `data`, verbatim, without `full=true` (A9).

## 3. Data model and migrations

| Table | Columns (beyond the conventions) | Indexes |
|---|---|---|
| `decision` | E2's, plus `on_deadline_sent`, `delegated_to`, `escalated_at`, `ratification_due`, the raiser's identity (I4); outside the version, `taken_by`, `taken_until`, `search_text` | unique (ws, `number`); unique (ws, `supersedes_id`) where answered or defaulted (E6); (ws, state, deadline) |
| `decision_answer` | E2's, plus `human_backed`, `config_version`, `seq` | (ws, decision, seq) |
| `wait` | E2 in full: `kind`, `target`, `condition`, `reason`, `owed_by`, `owed_to`, `state`, `satisfied_by_seq`, `cancel_reason`, `due_at`, `closed_at`, `closed_by`, `parked_by` | (ws, ticket, state); (ws, kind, target, state); unique (ws, ticket, kind, target) where open and kind `decision` |
| `workspace`, `entry` | `next_decision_no`; `entry.decision_id`, and 2a's reserved `decision_answer_id` filled | (ws, `decision_id`) |

**How 2c extends `wait`.** No CHECK constrains `kind`: kinds live in Go (`wait.Kinds`), so 2c appends its six, fills `condition`, `owed_by` and `owed_to` for them, and adds operations and partial indexes, changing no column. A decision wait stores only its target; who owes it is read from the decision, so the two never disagree.

**Decision entries:** `body` is the answer's text; `fields` holds the key, answer id, kind, option, comment and reasoning; the author is the answerer (system for a default). States: current, superseded, overridden, reclassified; `entry.set_state` still refuses them.

**Migrations:** `06000_decision.sql`, `06001_wait.sql`, `06002_entry_decision.sql`, `06003_answer_insert_only.go` (triggers refusing `UPDATE` and `DELETE` on `decision_answer`, as `00004` does for events). No data rewritten, no event (I1). The contract commit raises `lastReleased` to 5003 and pins 05000 to 05003 by hash (2a's open point). **Config** gains `decision_kinds` (a list, strictest first), `raise_rules` and `answers_need_web`; absent, they read as design 8's seed, so PA and BASIC get it at upgrade (R36).

**Checks.** Decisions and waits replay their events; `baton audit verify` adds two insert-only checks (E7): answers byte-identical to their events, decision entries to their answers (I13).

## 4. Guards and authority

**R40, at the contract step.** `registry.StreamDecision` (`registry.Decision("key")`); `core.SplitDecisionKey` (`^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$`, which no ticket key matches); a case in `locate` and in preauthorization's named-stream test. A non-member, a token without the workspace, an unknown number or prefix and a malformed key all get the 404 of "Decision PA-D7", from the same lookups. Guard `decision_stream`; `TestDecisionKeyLocatesItsWorkspace`: every decision write lands in PA's stream, and a non-member's read and answer get exactly that 404.

**Effective authority** is the kind's rule, made human-only by an addressee that is a human, `any_human` or role `owner` (A6); every answer, default and token rule reads it. `decision.answer` is not a floor operation: its handler applies the floor per kind.

| Kind | State | Who | Refused |
|---|---|---|---|
| `option`, `change`, `other` | open; delegated, by a human taking it back | Human-only: a human on the web with the kind's `roles`. Otherwise also an agent addressed or holding the role, never the raiser's principal | Agent: `403 human_only_decision`, `who_can`. Personal token: `403 human_only`. Agent not addressed: `not_addressee`; raiser's principal: `self_answer`. Losing racer: `decision_closed`, quoting the answer |
| `delegate` | open | Human, web | `not_delegable` |
| `final` | delegated | The delegate or its role; reasoning and evidence | `reasoning_required`, `self_answer` |
| `ratify` | answered, pending | Human, web, the kind's `ratified_by` (default: the asker's responsible human; a human asker ratifies their own) | `human_only_decision` |
| `override` | answered or defaulted, not human-backed | Human, web, with the effective authority | `human_only_decision` |
| `default` | open | The deadline job | — |

`not_addressee` binds agents only. `human_only_decision`, `not_addressee` and `self_answer` reach the security-event stream (A3).

**Raise rules.** An agent may raise any human-only kind and, of the agent-answerable ones, only `raise_rules.agent_kinds`; any other becomes `agent_default_kind`, as the reply says. **Config** (`config_invalid`): the order never loosens authority (A6); each human-only kind keeps a human who can answer; a kind in use stays; any non-negative `min_deadline` is accepted. Edits apply from the next answer.

**Deadlines** (`decision.deadline`, every 5 s, server clock). A conditional update under the lock (open, past deadline, not escalated) takes each, so a tick after a crash or restart applies it once. `apply_default` records a system answer with no words, only where the effective authority under the current config lets agents answer; otherwise the request escalates to the role's humans and the admins. `keep_waiting` records nothing. A non-blocking ratification stands after 7 days.

**Workflow guards.** `no_open_waits` is real for decision waits: `409 blocked` lists each and who owes it, and a human on the web may confirm past them, recorded; other kinds stay vacuous until 2c, and the pending ledger is unchanged. `app.New` refuses to start without the wait and decision sources (as R33).

## 5. Budgets

At the write limits (R14), golden tests in Latin, a three-byte script, quote-heavy text and a six-byte escape:

| Response | Budget | How it holds |
|---|---|---|
| Acknowledgements | 512 bytes (ruling 7) | Lists give 5 keys and a count |
| `decision.list` row; page | 360 bytes; 20 rows or 8 KB | Fixed fields first; the question takes the rest, `truncated` |
| Search row | 1 KB | Answer cut at 280 characters (A2), comment and reason at 140; who, when, chain, 5 tickets |
| **Decision card** (`view=card`) | 8 KB | Never cut: question; each option's key, label and trade-off; recommendation, default, addressee, kind, state, version. Cut in order, counted under `omitted`: context to 600 characters, evidence to 3, blocks to 5, explanations to 150, the answer and comment to 280. Then C1's overflow rule |
| Refusals | 1.5 KB | `decision_closed` quotes the answer cut and marked; `version_conflict`'s `current` gives the question and option labels (F20); `who_can` cut last |
| Batch reply | 80 KB | 50 results, each problem within 1.5 KB |
| **Decisions in `view=current`** | Never cut; 3,950 bytes (C1, re-measured in the review) | Open requests blocking the ticket, then those in force: 3 with text (question 160, option, answer and comment 200 each, answerer, date, `supersedes`), then 10 keys and a superseded count |
| Board card; feed | 360 bytes; A9 | Adds `open_waits`; an answer at its limits fills a page alone |

**R35 again.** B3 re-runs the H4 model with decisions; B1's `TestGoldenSizes2b` asserts 16 KB and the 12 KB never-cut bound at 2,000 entries and three in-force decisions, in all four texts. **On screen:** the decisions block keeps C4's 19 lines (left column 32.5 of 36); a card's question and options (label 1 line, trade-off 2) fit 390×844.

## 6. UI

**Decide** (`/decide`, `g d`, a count in the app bar): *Decide* and *Ratify*, overdue first, each row stating the cost of delay ("blocks PA-42 · escalates Fri 17:00"); filters by project, urgency and kind; search with verbatim answers. **Batch mode** stacks the page's cards: one *Send*, one 10 s undo, then each card's result (F20).

**The card** (C5): question, raiser, kind ("humans only" where so), urgency; options with label and trade-off; *Recommended* marked, never preselected; *Details* (explanations, context, evidence links under G10); *Change…*, *Other…*, *Delegate…*, a comment box; default, deadline, what it blocks. *Send* waits 10 s ("Sending in 8 s · Undo"). Results: sent; amended since read (*Send* disabled until re-read); already answered (verbatim, *Override* where allowed); refused by the lint, each match highlighted with its fix, the draft kept (I13); refused with `who_can`. Keys: `1`–`6`, `c`, `o`, `d`, Tab, Cmd or Ctrl+Enter, `u`, `j`/`k`.

**The decision page** (`/d/:key`): answers with identity (a `final` as a resolved delegation), the chain, waits; *Answer*, *Ratify*, *Override*, *Reclassify*, *Withdraw*, *Amend*, *Reopen*, *Raise a later decision*, each to those allowed. **Raising** (`/w/:ws/decide/new`, or *Ask for a decision* on a ticket): options, recommendation, default with deadline (earliest allowed shown) and action, addressee and kind with who can answer, urgency, evidence, blocks, ratification, `supersedes` when required.

**The ticket page:** the decisions block (open requests with *Answer* opening the card in place, then those in force); decision entries verbatim, collapsed ones saying why; decision keys in markdown opening the answer inline; the move dialog listing blocking decisions, with a human's *Move anyway (recorded)*. Board cards gain a "waiting on a decision" badge. Authority shows read-only; admins edit the config JSON.

**Phone and polish.** Below 700 pixels: one column, 44-pixel targets, a sticky *Send* bar, no sideways scroll. Theme tokens; axe contrast on Decide and the card; `Select` and `Picker` reused. **Acceptance includes a screenshot pass** of every new state at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit, both themes, each fault fixed and listed.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`). Acceptance is asserted as facts (rows, bytes, moves), not status codes:

| Fact | Test · guard |
|---|---|
| A1: a phone `change` with a comment unblocks the ticket (the move is made); the agent's long-poll and the entry hold text and comment byte for byte (combining marks, CRLF, U+200B, emoji) | `TestPhoneChangeUnblocksVerbatim` · `answer_closes_waits`, `verbatim_feed`; `e2e/33-decision-card` |
| A2: an agent asks an agent, then a role (first valid answer wins); a human ratifies | `TestAgentAsksAgentHumanRatifies` · `role_first_wins`, `ratify_floor` |
| A3: an agent's answer to a human-only request, a `technical` one addressed to `lead` included, is refused with `who_can` and changes nothing | `TestHumanOnlyRefusedWithWhoCan`, a case per seed kind · `effective_authority`, `addressee_human_only` |
| S5: an agent's `decision.record`, `decision` entry and token answer are refused; a token answer is never human-backed | `TestAgentCannotRecordOwnerDecision` · `record_floor`, `token_not_backed` |
| S6: the answer is in the feed within 2 s | `e2e/37-decision-live` · `verbatim_feed` |
| I13: a lint-refused answer stores nothing and is never rewritten; the phone card shows the fix | `TestLintRefusesNeverRewrites` · `answer_lint`; `e2e/38-decision-lint` |

| Behaviour | Test · guard |
|---|---|
| R40; scope; batch; system-only | `TestDecisionKeyLocatesItsWorkspace` · `decision_stream`; `TestDecideScopeRequired` (`write` alone is `scope_missing`) · `decide_scope`; `TestBatchItemsAreCommands` · `batch_items`; `TestSystemOpUnreachable` · `system_only` |
| Workflow | `TestDecisionWaitBlocks` · `no_open_waits`; `TestNewRefusesWithoutWaitSource` · `wait_source`; `TestCloseCancelsWaitsAndMoots` (I17) · `close_cancels_waits`; `TestPendingGuardsSlice2b` · `pending_ledger` |
| Raising, supersession | `TestRaiserCannotWeakenKind` · `raise_rules`; `TestDeadlineTooSoon` · `min_deadline`; `TestSupersedesOrUnrelated` · `supersedes_required`; `TestSupersedeHumanBackedIsReversal` · `reversal_kind`; `TestTwoAnswersOneSupersedes` · `supersede_once` |
| Answering | `TestSelfAnswerRefused` · `self_answer`; `TestNotAddressee` · `not_addressee`; `TestDelegateFinalNeedsReasoning` · `reasoning_required`; `TestNotDelegable` · `delegable`; `TestOverrideCollapsesOld` · `override_entries` |
| Lifecycle | `TestReclassifyTakesAnswerOutOfForce` · `reclassify_marker`; `TestWithdrawCancelsWaits` · `withdraw_waits`; `TestAmendOnlyTightens` · `field_immutable`; `TestReopenMoot` · `reopen_moot`; `TestHumanRecordsDecision` (entries on `tickets`, human-backed) · `record_entries`; `decision.take` refuses nothing, so has none |
| Entries | `TestDecisionEntriesOnChain` · `chain_entries`; `TestAuditVerifyCatchesEditedAnswer` · `answer_audit`; 2a's `reserved_decision` unchanged |
| Deadlines (fake clock) | `TestDefaultAppliedAsSystem` · `default_system`; `TestHumanOnlyEscalates` (an admin may then answer) · `escalate_not_default`; `TestDeadlineServerClock` · `deadline_clock`; `TestDeadlineRestartSafe` (across a restart, and two ticks racing) · `deadline_once`; `TestConfigChangeAppliesFromNextAnswer` · `config_version`; `TestRatificationStands` · `ratification_stood` |
| Queues, search, config | `TestWaitingOnMe` (humans, agents) · `waiting_on`; `TestSearchFindsWhy` (F22) · `decision_search`; `TestAuthorityConfigValidation` · `authority_config`; `TestLastAnswererKept` · `last_answerer` |

**Golden sizes** (`decision_fit`): every row in section 5, a batch of 50 refusals, `TestGoldenSizes2b`.

**Upgrade** (`TestUpgradeFromSlice2aWorld`, both engines): migrate to 05003, load `testdata/slice2a-world.json`, migrate to the head. `scripts/make-upgrade-fixture.sh --slice 2a` extracts dbea7c1 with `git archive`, never the working tree, runs its `demo/slice-2a.sh --keep`, adds tickets with every entry type and state, and dumps every table. Then `migrate --plan` lists 06000 to 06003; no event is written; every chain and check passes; PA and BASIC read the seed authority; and a raise, a refused move, `lead`'s answer and the move extend PA's chain from 2a's head. The slice 1 test runs to the new head.

**Playwright** (both engines; Chromium at 1280×800 and 390×844; WebKit): `32-decide-queue`, `33-decision-card`, `34-decision-batch`, `35-decision-raise`, `36-decision-ticket` (S8 with the block at its cap), `37-decision-live`, `38-decision-lint`, `39-decision-keys`. **Soak** adds raises, amends, racing answers, rival supersessions, batches, closes and the deadline job; each round checks one effective answer per decision, no open wait on a closed ticket, and entries byte-identical to answers.

## 8. The demo

`demo/slice-2b.sh [--engine sqlite|postgres] [--keep]`, set up as 2a's, the agents with `decide`; each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `impl-1` raises PA-D1 (`scope`, to owner) blocking PA-7, then moves PA-7 | `409 blocked` naming PA-D1, owed by `lead` |
| 2 | `rev-1` answers PA-D1, and PA-D2 (`technical` to `lead`, `apply_default`); `impl-1` appends a `decision` entry and calls `decision.record` | `human_only_decision` naming `lead`, twice; PA-D2 stored `escalate`; `reserved_entry_type`; `human_only` (A3, S5) |
| 3 | `impl-1` long-polls `types=decision.*`; `lead` answers PA-D1 `change` with a comment | Within 2 s, text and comment hash as sent; the entry matches; PA-7 moves (A1, S6) |
| 4 | `impl-1` asks role reviewer PA-D3 (ratification) and answers it; `rev-1` answers; `lead` ratifies | `self_answer`; unblocked; ratified (A2) |
| 5 | `lead` delegates PA-D4; `rev-1` sends `final` without, then with, reasoning; `lead` overrides | `reasoning_required`; resolved delegation; `overridden` |
| 6 | PA-D5 supersedes PA-D1 and is answered; a rival successor is answered | `reversal`; PA-D1's entry collapsed; `supersession_conflict` |
| 7 | A drill kind (2 s `min_deadline`); PA-D6 (`apply_default`) and PA-D7 (to `lead`) fall due while the server is stopped | After restart: PA-D6 defaulted once, by system, no words; PA-D7 escalated, still blocking |
| 8 | `lead` batches three: fine, amended since read, a home path | 201, `version_conflict`, `redaction_lint` storing nothing; the edit stored byte for byte (I13) |
| 9 | `lead` reclassifies PA-D3; both queues; a `q=` search | Successor in `lead`'s name, PA-8 blocked; verbatim chain |
| 10 | Close a ticket whose lone decision is open; `view=current`; `audit verify` | `decision.moot`; within 16 KB; "demo passed" |

`--keep` adds 30 decisions of every kind and urgency, one at every limit.

## 9. README

Status "slice 2b"; how decisions block; agent examples (`baton call decision.raise`, `types=decision.*`, `decision.answer`); Decide, cards and batches; authority and how admins change it; deadlines; the `decide` scope; upgrading from 2a (back up, `migrate --plan`, `migrate`, `audit verify`); regenerating the fixtures.

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `workflow`, `ticket`, `entry`, `workspace`, `identity`, `secevent`, `app`, `apitest` (but B3's files), new `wait` and `decision`; migrations `06*`; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** the R40 stream, batch and system-only specs, working, with guard tests; section 2's specs, types and codes; config types; migrations and pins; the interfaces below as stubs; import-graph edges; regenerated OpenAPI and types. **Then** sections 2 to 5 and section 7's Go tests |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |
| **B3 Feed, audit, upgrade, demo, integration** | `internal/feed`, `internal/check`, `internal/cli/audit.go`, `internal/apitest/upgrade_test.go` and `testdata/`, `scripts/make-upgrade-fixture.sh`, `tools/soak`, `demo/slice-2b.sh`, `README.md`, `scripts/check-all.sh`, `docs/phase-2/slice-2b-results.md` | After the contract: the feed's verbatim answers; the audit checks; the 2a fixture and upgrade test; the H4 re-run. After B1: soak, demo, `check-all.sh`, integration run, results |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// registry and core
func Decision(param string) Stream // StreamDecision
func SplitDecisionKey(key string) (ws string, n int64, ok bool)
// Spec.Batch names the item operation; Spec.SystemOnly has no route, tool or CLI command.

// internal/ticket: registered in Module().Provide; app fails closed without them.
type WaitSource interface {
	Open(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]workflow.Wait, error)
	Counts(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]int, error)
	CloseTicket(c *core.Cmd, t *Ref) error // in the move's command (I17)
}
type DecisionSource interface {
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentDecisions, error)
}
func UseWaits(s WaitSource)
func UseDecisions(s DecisionSource)

// internal/wait (imports ticket): the table's only writer.
var Kinds = []string{KindDecision} // 2c appends
func Add(c *core.Cmd, t *ticket.Ref, kind, target string, due *int64) (*Wait, error)
func Satisfy(c *core.Cmd, kind, target string) ([]Wait, error)
func Cancel(c *core.Cmd, kind, target string, ticketIDs []string, reason string) ([]Wait, error)
func OnCancelled(kind string, fn func(c *core.Cmd, w []Wait, reason string) error)

// internal/entry: the only writer of type decision.
func AppendDecision(c *core.Cmd, t *ticket.Ref, f api.DecisionEntryFields) (string, error)
func SetDecisionEntries(c *core.Cmd, decisionID, state, byEntry string) error // collapse or restore
```

Edges `wait → ticket` and `decision → ticket, entry, wait`, never the reverse; `app` registers ticket, entry, wait, decision, feed in that order. Later migrations go above 06003, through B1.

## 11. Risks

| Risk | Mitigation |
|---|---|
| An agent answers what only a human may | One effective-authority function; a test per seed kind and caller; the soak |
| A human's words altered | No normalisation; hostile-text byte tests; insert-only triggers; two audit checks |
| A deadline applied twice, early, or to a human-only request | Conditional updates under the lock; the server clock; fake-clock and restart tests |
| The upgrade fails on the owner's data | The dbea7c1 fixture on both engines; a rehearsal on a copy; a backup; 05000 to 05003 pinned |
| B1 is the critical path | The contract unblocks B2 and B3; cut lines, in order: `decision.take`, inline decision keys, search's chain view, WebKit runs of the new specs |

## 12. Rulings needed

Each has the default this plan builds.

1. **R40's stream.** Default: a new `StreamDecision` and `SplitDecisionKey`, not a looser `SplitTicketKey`; the 404 names "Decision PA-D7".
2. **The batch.** Default: `Spec.Batch` names `decision.answer`; core runs each item through `execute` as its own command, same credential, CSRF checked once, results in order.
3. **System-only operations.** Default: `decision.deadline` with `Spec.SystemOnly`, refused to every non-system actor, every 5 s; a deadline passed during downtime applies at the first tick, recording both times.
4. **The wait table.** Default: E2's full schema now, kinds in Go, package `internal/wait`; decision waits read who owes them from the decision; other kinds in 2c.
5. **The `decide` scope.** Default: a new scope, not implied by `write` (design 6); existing machines keep theirs until an admin adds it, on the record.
6. **Authority config.** Default: `decision_kinds` an ordered list; per kind `answerable_by`, `roles`, `delegable`, `auto_default`, `min_deadline`, `ratification` (`none`, `on_request`, `required`), `ratification_blocks` (false in the seed), `ratified_by`; absent, the seed (R36).
7. **Budgets and limits.** Default: acknowledgements 512 bytes, since C2's 200 cannot hold F9's and F10's lists; card 8 KB; search rows 1 KB; answer text, comment, reasoning and context 4,096 bytes each (as 2a's ruling 10); a reason 300 characters; 20 blocked tickets; urgency `low`, `normal`, `high`, `urgent`.
8. **States the design leaves open.** Default: a human with authority may take back a delegated decision by answering it; humans answer any request their authority covers; after escalation, the current admins may answer.
9. **Operations A2 does not place.** Default: `decision.reopen` for A6's "a human or the raiser can reopen it"; `decision.record` takes optional options, the answer, `source` and `tickets`.
10. **Search.** Default: each term a substring of a case-folded text Go keeps, on both engines; full-text in slice 5.
11. **The last answerer.** Default: a member change leaving a human-only kind unanswerable is `422 no_eligible_answerer`.
12. **What 2b leaves** (section 1). Default: `addressed_to=me`, "Correct my answer", *Check* and *FYI* in 2c; inline images in slice 4; MCP tools in slice 5 (O1); passkeys and a ratification cap later.

## Coordinator rulings (2026-10-11)

**R43.** All 12 rulings in section 12 are accepted, with their defaults, as sharpened by R44 to R49. Ruling 8's "a human answers any request their authority covers" is built as the default and also goes to the owner as question O6.

**R44 to R49** bind every builder:

| # | Ruling |
|---|---|
| R44 | **Acknowledgements (ruling 7) are 512 bytes for `decision.*` writes only.** Every other operation keeps C2's 200 bytes (1 KB for a secret, a command or a new session), and slice 1's size tests do not change. C2 gains the row; the decision golden tests assert it. |
| R45 | **The batch's reply.** `POST /v1/decisions/answers` answers `200` whenever the request itself is accepted (credential, CSRF, shape, 1 to 50 items, an `Idempotency-Key`); a request refused as a whole gets its own status. `results` lists each item in request order as `{index, key, status, ...}`: the answer's acknowledgement for a success, or its RFC 9457 problem within 1.5 KB. Each item is its own command with its own idempotency key, the batch's key plus `#` and the index, so a retried batch replays the items already applied and never answers them twice. An item ending `500 outcome_unknown` says so, and the items after it still run. Demo step 8 asserts `200` with items `201`, `409 version_conflict` and `422 redaction_lint`. |
| R46 | **Fixed numbers, named.** The deadline job ticks every 5 s (a server constant). `decision.take` lasts 15 minutes (a constant). A non-blocking ratification stands after the kind's `ratification_stands_after`, 7 days in the seed (a config field, ruling 6). A batch holds at most 50 items, and a request blocks at most 20 tickets (ruling 7). The README lists all of them. |
| R47 | **The undo window.** *Send* waits 10 s. Playwright may shorten the window through a test hook set before the page loads; no server setting or user preference changes it. `e2e/33-decision-card`, which carries A1, runs the real 10 s once; the other specs use the hook. |
| R48 | **The deadline job follows the session sweep's shape** (`internal/identity/session.go`). It reads candidates without the lock, then runs one `ExecuteAs(core.System(""))` command per due decision. That command re-checks "open, past its deadline, not escalated" under the lock, so a stale read or a second tick changes nothing. There is one command and its own events per decision, never one command for the tick, and a tick with nothing due takes no lock and writes nothing. `Spec.SystemOnly`, its guard `system_only` and `TestSystemOpUnreachable` are in the contract commit. |
| R49 | **Who answers a request addressed to someone else (ruling 8, owner question O6).** A human with the kind's authority may answer a request addressed to another human. The answer records both the answerer and the addressee, and the addressee's *Check* shows it once 2c builds *Check*. Agents stay bound by `not_addressee`. |

**R50 (the owner's answer to O6, 2026-10-12): R49 becomes a workspace setting, on by default.** The authority config gains `others_may_answer`, a boolean that reads as `true` when absent, so existing workspaces keep R49's behaviour. When an admin sets it to `false`, only the addressed human may answer a request addressed to one human; others get `403 not_addressee`, with `who_can` naming the addressee. Requests addressed to a role or to "any human" are unaffected. So are a delegate's `final`, admins answering after escalation, `ratify` and `override`. Agents stay bound by `not_addressee` either way. The setting is changed through `config.change` (the floor, recorded) and applies from the next answer. The authority view shows it. Test `TestOthersMayAnswerSetting`, guard `others_may_answer`. It is built in a follow-up after the slice 2b build is confirmed, so the run in flight is not disturbed.

**R59 (2026-10-12, after the confirmation).** The confirmation reproduced every acceptance fact on both engines. It did not reproduce a clean `check-all`, because the soak fails in some runs. Rulings for the one narrow round that follows:
- **The server is right; the soak changes.** An agent that holds the role a request was just delegated to may answer it, but only with `final`. `422 transition_not_allowed` tells it so. Refusing with `human_only_decision` first would be false, and would add a non-event to the security stream every time a delegation lands mid-race. `tools/soak` reads the request again after a refusal, as `judgeAnswer` does for `decision_closed`. It accepts `transition_not_allowed` when the request is now delegated to a role the agent holds.
- **`decision.amend`** adding tickets to `blocks` applies `supersedes_or_unrelated_required` as `decision.raise` does.
- **`decision.record`** gains optional `supersedes` and `unrelated_to`, with the same rule. A human recording a decision can contradict a human decision in force on those tickets, as a raise can.
- **`web/e2e/zz-screens.spec.ts`** is committed as an on-demand Playwright project (`screens`). The default run and `check-all` leave it out, so their counts no longer depend on the working tree.
- **The documents.** The results document says one thing throughout: r-18 landed and the rerun passed; 5 cases are `ok*`, not 4, and the PostgreSQL `read_detach` variant is slice 2a's known one. Section 5 of this plan reads 3,950 bytes for the decisions in force, per C1.
