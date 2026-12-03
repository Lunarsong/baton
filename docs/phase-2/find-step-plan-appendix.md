# Find step build plan: appendix

The [plan](find-step-plan.md)'s detail: what the code holds today, each rule with its test and guard, the acceptance runs, the upgrade test, the demo, the README, the new codes and the fixed interfaces.

## A. The premise, checked against the code at 6c2d9192

Each claim the plan rests on, with where the code shows it.

| Claim | Today | Where |
|---|---|---|
| `ticket.create` takes `signals` beside `summary`, `parent`, `template` and `fields.from_item`, and replies with `warnings` | The body and the reply exist; `signals` is new | internal/api/register.go:392; internal/api/ticket.go:17-56 |
| The check ranks in Prepare and re-scores at stage 10 | Prepare runs after the lint, before the lock; Rules is stage 10, Apply 11, After post-commit. No ticket handler uses Prepare yet | internal/core/bind.go:17-43 |
| The refusal fits by its own fitter | `Violations.merged()` copies every problem's violation, its own included; `FitViolations` cuts only violations and sets `omitted` | internal/core/bind.go:241-270; internal/core/fit.go:112-140 |
| A refusal stores no idempotency row | Stage 12 stores the key with the response | internal/core/execute.go:277-285 |
| A refusal can be recorded after the rollback | Core's `recordRefusal` writes security events after a refused command, outside it | internal/core/execute.go:104-107; internal/core/stages.go:1285 |
| `Problem.Extra` carries the refusal's new members; a refusal fits 1.5 KB | Both hold | internal/problem/problem.go:20-45; internal/core/cmd.go:220-243 |
| Signals ride `ticket.update` with no claim | The update's lease guards only `fields`; `signals` beside `title` needs no exemption | internal/ticket/update.go:77-85 |
| `fixed-by` needs no migration | `link.kind` has no CHECK; the kinds live in Go | internal/store/migrations/08001_link.sql:2-3 |
| Link kinds and their body | `duplicates, relates-to, supersedes, external` plus the four wait and parent kinds; `reason`, no `evidence`; `url_kind` `pull_request`, `commit`, `branch`, `build`, `ci_run` | internal/api/link.go:69-73 |
| I21's relation | `duplicates` and `supersedes` today; `fixed-by` joins | internal/link/link.go:142-158; internal/link/check.go:37-60 |
| Signal rows from hand-offs and findings | `work.paths` 10 of 200, `work.head` 100, the pointer 300 bytes; a finding's `at` 200 | internal/api/entry.go:64-76, 100-101 |
| The evidence handlers, each shared by lanes 1 and 2 | `handoff.write`, built with `warnings` in its reply and no `related_open`; `entry.append`'s hand-off `work`; `link.add`'s insert | internal/ticket/module.go:69, handoff.go:55; internal/entry/append.go:374; internal/link/handlers.go:266-283 |
| *Check* and *FYI* sources | Each package's `Check`, called from `checkRows`; `CheckRow.Source` is an enum; `behind` and `stale` group by situation and agent, `steps_without_tickets` by its ticket | internal/needs/get.go:655-760; internal/api/needs.go:275; internal/needs/group.go:76-85 |
| Not moved's registry | `ticket.AddBehindReason`, five reasons; rows due after `BehindCheckAfter` (a day), `claimed_unmoved` at half the idle limit | internal/ticket/behind.go:22-63, 397-405; internal/item/behind.go:41-51 |
| The agent checks | `agent_checks` warn or refuse; `AgentChecked` records `agent_check` or refuses with nothing stored; `AgentWarned` records without refusing; `agent_check`'s `object_id` and `ticket_id` are required | internal/workflow/config.go:80-84; internal/ticket/ask.go:209-262; migration 11200 |
| The Lint page's counts | `AgentCheckCount` has a fixed field per code group, bucketed by a switch | internal/api/lint.go:205-213; internal/workspace/agentchecks.go |
| The close hook | A move into done or closed closes the ticket's questions and the waits on them (R209), cancels its own waits ("ticket closed"), satisfies the waits on it, and ends its claim (`EndOnClose`); the reopening move reopens items, questions and the waits on it | internal/ticket/transition.go:1118-1145; internal/wait/wait.go:656-683; internal/wait/add.go:477-495; internal/claim/reap.go:254-283 |
| A question closed before the move stays closed on reopen | R209's reopen restores questions closed after `LeftSeq`; each event has its own seq | internal/entry/closewith.go:38-46; internal/core/cmd.go:161-200 |
| A wait between two tickets cannot be retargeted onto one | `ticket.Path` counts `from == to` as a cycle | internal/ticket/cycle.go:36-38; internal/wait/add.go:186-200 |
| A ticket's open waits | At most 20 (`wait.MaxOpen`), else `too_many_waits` | internal/wait/wait.go:65-67, 155-168 |
| Basic gates moves on open waits | `no_open_waits` on `ready → in-progress`, `in-progress → in-review` and later | internal/workflow/basic.go:29-33 |
| Decisions about tickets | `decision_about` | migration 08007 |
| Basic's closed state and reopen | `wont-fix`, people only; `done, wont-fix → ready`, people only | internal/workflow/basic.go:36-37, 50, 67-69 |
| The floor | `FloorChanges` and `FloorWarnings` | internal/workflow/floor.go:27, 82 |
| Migrations | Released through 11702; nothing at 118xx | internal/store/migrations/05_released_test.go:92 |
| Derived tables | `event_audience` is written in the command, outside the hash | migration 08004 |
| Redaction | Every stored text is in the column register, held to the schema; derived tables are listed with their reason | internal/redact/register.go:15-50, 110-140 |
| Hooks and fail-closed | `ticket.UseX` hooks; `app.New`'s `missing` list | internal/ticket/waits.go:177-282; internal/app/app.go:153-187 |
| Import edges | `TestImportGraph`'s `features` and `betweenThem` | internal/app/importgraph_test.go:30-131 |
| Budgets | Core rows 360 and pages 8 KB; ticket rows 400; cards 1,128; R44's exception in the budget table | internal/core/fit.go:22-25; internal/ticket/fit.go:15-37; docs/phase-1/api-reference.md:598 |
| Arcs and design documents | Arcs have their own workflow, steps as items, tickets made from a step; a design document is a ticket of the design type | internal/workflow/config.go; migration 11300 |
| The web | New ticket is a page; the ticket page has side panels, `LinksLine` and `UndoDialog`; the board says Not moved in one line; Config is summary cards with a workflow editor; the Lint page counts agent checks | web/src/pages |
| The CLI | `admin`, `attach`, `audit verify`, `call`, `doc`, `download`, `enroll`, `lint file`, `migrate`, `ops`, `seed`, `serve`, `session`, `step ticket`, `wait`, `version`; no `similar` | internal/cli |
| Tests and numbers | Guards in each package's `guardcases.txt`; upgrade tests per step from `make-upgrade-fixture.sh --commit --demo`; Playwright specs run to 221; `scripts/check-names` scans every tracked file | scripts/guard-check.sh; internal/apitest/upgrade_*_test.go; web/e2e; scripts/check-names |
| Not built anywhere | An MCP bridge, `import.apply`, slice 5's search | — |

## B. Rules, tests and guards

Every database test runs on both engines and fails with its guard off. The contract commit declares each guard and its `guardcases.txt` line, naming the test below.

| Behaviour | Test · guard | Sub-lane |
|---|---|---|
| An agent is refused until each strong candidate the refusal listed is added to, linked or named; other keys do not pass; the re-score adds only candidates new since `as_of_seq` | `TestCreateNeedsReview` · `dup_require_review`, `dup_names_strong` | 1c |
| Twelve strong candidates, four of them closed: one resend naming the five listed keys files the ticket; with none open, `resend_with` has no `duplicate_of` | `TestRefusalPassable` · `dup_refusal_passable` | 1c |
| A refusal records one `agent_check` row after the rollback; the Lint page and `similar.stats` count it | `TestRefusalRecorded` · `dup_refusal_recorded` | 1c |
| Two filings of one fingerprint a second apart: the second is refused under the lock; so is a create racing a `ticket.update` that adds the fingerprint | `TestDuplicateRace`, in two packages: `ticket`'s · `dup_lock_rescore`; `similar`'s · `profile_seq` | 1c |
| A possible candidate warns and never refuses, and a strong one refuses; a warning files the ticket and records `agent_check`; `agent_checks: refuse` changes neither | `TestDupWarnings` · `dup_tiers`, `dup_warn_recorded`, `dup_own_rule` | 1c |
| Own workspace only; `ticket.similar`'s body is never stored or logged | `TestSimilarScope` · `similar_scope`, `similar_not_logged` | 1b |
| A signature holding a local path is refused, with a fix naming `--error-file` | `TestSignalsLinted` · `signals_lint` | 1c |
| Redacting a ticket, summary, hand-off entry or link rebuilds its profile and signal rows: `ticket.similar` neither matches nor shows the path; `because` and `reason` are redacted | `TestSimilarRedacted` · `similar_redact` | 1c |
| One ranking on both engines, byte for byte | `TestSimilarParity` · `similar_parity` | 1b |
| Fingerprints ignore line numbers, addresses, ids and absolute paths | `TestFingerprintStable` · `fp_normalise` | 1b |
| Terms: NFKC, case folding, split identifiers, character pairs | `TestTerms` · `terms_split` | 1b |
| The index catches up on read; a workspace over the cap is scanned | `TestIndexCatchUp`, `TestIndexOverCap` · `index_catchup`, `index_cap` | 1b |
| `similar.stats` reproduces every count from a log and the refusals' rows | `TestSimilarStats` · `stats_reproduced` | 1b |
| A refusal stores nothing but its `agent_check` row; the same key resends (core's for every refusal, so no guard; R436) | `TestResendSameKey` | 1c |
| Adding a report files no ticket and targets only an open one | `TestAddReport` · `dup_add_report`, `add_report_open_only` | 1c |
| People are never refused; a parent and its children show but never refuse | `TestDupExemptions` · `dup_humans`, `dup_exempt_parent` | 1c |
| The refusal as sent, and `ticket.similar` | `TestGoldenSizesFind` · `similar_fit` | 1a, 1c |
| A merge satisfies no wait on the duplicate | `TestMergeWaitsNotSatisfied` · `dup_waits_retarget` | 2a |
| A merge drops the pair's waits; moves the duplicate's own, refused `too_many_waits` past 20; closes its questions with one note on `of`; moves items; carries decisions and children; or changes nothing | `TestMergeCarries` · `dup_pair_waits`, `dup_waits_move`, `dup_questions_close`, `dup_items`, `dup_decision_about`, `dup_cycle`, `dup_atomic` | 2a |
| The merge's close ends the duplicate's claim | `TestMergeReleasesClaim` · `close_ends_claim` | 2a |
| An agent merges and unmerges a duplicate holding a decision wait, a ticket wait, an approval wait and a wait on `of`: it is still refused `409 blocked` on `ready → in-progress` (R109f) | `TestMergeUnmergeGuards` · `dup_reopen_guard` | 2a |
| An agent's merge of a duplicate with an open question to a person is refused `409 open_question_to_person`; a person's merge of it goes through (R415) | `TestAgentMergeOpenQuestion` · `dup_agent_question` | 2a |
| Unmerges go in the reverse order: while `of` is itself a merged duplicate, the unmerge is refused `409 merged_since`, naming `of` as the ticket to unmerge first, for an agent and a person alike (R437; the refusal is the rule, so no guard) | `TestUnmergeReverseOrder` | 2a |
| Only a move into an open state leaves `duplicate`: a move into a closed state, along an edge a config draws, is refused `transition_not_allowed` and returns nothing (R437; no guard) | `TestUnmergeOnlyToOpen` | 2a |
| Each unmerge returns what its own merge marked, from whichever ticket now holds it, while nothing but merges and unmerges changed it, so an agent is still refused `409 blocked` after a chain of merges and unmerges; a carried wait or item changed since stays and its unmerge's note names it; a later merge's unmerge note names what it carried on; a mark goes stale only with its own merge's unmerge, and the next merge marks the row afresh (R438; no guard of its own) | `TestFoldChainReturns`, `TestUnmergeChainThreeDeep`, `TestUnmergeChainChanged`, `TestMergeStaleMark`, `TestMergeMarkOtherUnmerge` | 2a |
| A ticket wait keeps a mark per axis, holder and target, and each unmerge returns along its own merge's axis: a merge of the waiting ticket then its unmerge returns the wait to it, still on the target another merge gave it, so an agent is still refused `409 blocked`; an unmerge of the ticket waited on retargets the wait back onto it, wherever its holder now is; the wait replay rebuilds both marks (R443; no guard of its own) | `TestMergeCrossAxisHolder`, `TestMergeCrossAxisTarget`, `TestMergeMarkReplayed` | 2a |
| The unmerge moves back and reopens the waits, returns what is unchanged, leaves the questions closed, and lists the rest | `TestUnmerge` · `dup_reopen` | 2a |
| The merge needs the duplicate's lease | `TestMergeLease` · the lease's own guard | 2a |
| Only `mark_duplicate` enters `duplicate`; arcs and documents are never merged nor candidates, and `ticket.similar` marks their kind | `TestDuplicateMergeOnly` · `use_mark_duplicate`, `merge_kind` | 2a |
| Agents merge only with the switch on, and no proposal turns it on | `TestAgentsMayMerge` · `merge_switch`, `floor_merge_switch` | 2a |
| `duplicate_state_missing`; its prepared change applies in one step | `TestDuplicateStateMissing` · `dup_state_missing` | 2a |
| Merge, unmerge and dismiss replies | `TestGoldenSizesMerge` · `similar_fit` | 2a |
| `fixed-by` joins I21's relation; agents give a reason; the done fixer raises the row | `TestFixedBy`, in two packages: `link`'s · `cycle_fixed_by`, `fixed_by_reason`; `ticket`'s · `check_fixed_by` | 2b |
| `related_open` needs a structural match; skips dismissed pairs, arcs and design documents; scores L for at most 200 tickets; adds ≤ 5 ms in the lock | `TestRelatedOpen` · `related_push_structural`, `related_dismissed`, `related_cap` | 2b |
| A command lists related tickets once: `handoff.write` with a move into review, done or closed lists them for its hand-off, with one `similar.related_shown` | `TestRelatedHandoffOnce` · `handoff_related_once` | 2b |
| `merged` rows group by agent, `fixed_by` rows by the fixer | `TestCheckFindGrouped` · the grouping's guard | 2b |
| A raw trace never leaves the machine | `TestErrorFileLocal` · `error_file_local` | 4b |
| `baton similar rebuild` matches the rows the commands wrote | `TestSimilarRebuild` · `similar_rebuild` | 4b |

**The soak:** racing creates of one fingerprint, merges against waits and links, and unmerges. Each round compares the index with a rebuild through `similar_consistent`, which 1b writes in `similar` and 4c calls from `tools/soak`.

## C. Acceptance, pre-registered on both engines

Every corpus and fixture is synthetic, in the design's Project A world, never drawn from a real workspace. Sub-lane 4a commits them, with these targets, on the contract branch before 1b's ranker commit. A miss is reported as missed (R90); the weights stay fixed, and a change goes to slice 5 as a recorded ruling. Signals meet no names restriction: `scripts/check-names` restricts nothing in Baton's UI, API or data, and 4c runs it over the tracked files.
1. **The burst** (`TestBurstReports`): five agents on five connections hit one failing test within 10 s. The result is one ticket and four reports added to it.
2. **The corpus** (`TestCorpusRecall`): 300 tickets, with 40 duplicate and 30 related pairs; half carry error text, and a quarter have paraphrased titles.
   - Recall@5 is at least 0.9 for pairs sharing a fingerprint or test, and 0.6 for text alone.
   - Strong-band precision is at least 0.9, and rankings are byte-identical on both engines.
3. **False refusals** (`TestFalseRefusals`): filed in order, at most 5% of the corpus's non-duplicate tickets meet any strong candidate. The same run on the scale fixture holds the same 5%, and reports the distribution of strong candidates per create beside the corpus figures. The scale fixture is 2,000 tickets from a seeded generator: a few hot paths, a shared test on 5 to 10% of them, and hand-offs from a shared `work.head`.
4. **Fixed without knowing** (`TestFixedWithoutKnowing`):
   - `impl-1`'s hand-off of PA-7, touching `checkout/totals.go`, lists PA-12;
   - `impl-1` links PA-12 `fixed-by` PA-7;
   - PA-7 reaches done, and `lead` closes PA-12 from *Check*.
5. **The counts:** `similar.stats` reproduces every count from the run's log and its refusals' `agent_check` rows.

## D. The upgrade test

`TestUpgradeFromDesignWorld` runs on both engines from a fixture that `make-upgrade-fixture.sh --commit 0a550364 --demo docs.sh` makes from the installed build. If another step installs first, the fixture moves to that install.
- `migrate --plan` lists the find step's migrations, with no event.
- The first start builds the derived rows; `similar_consistent` and the chains pass.
- A workspace without `duplicate` gets `duplicate_state_missing` with the prepared change.
- An agent's near-duplicate is refused, and a resend naming the listed candidates files it.

## E. The demo

`demo/find.sh [--engine sqlite|postgres] [--keep]` is set up as the other demos are (`lead`, `pat`, `impl-1`, `rev-1`), plus `impl-2` to `impl-5`, each on its own connection.

| Step | Action | Asserts |
|---|---|---|
| 1 | Five agents file one failing test within 10 s | PA-7; four reports added |
| 2 | `impl-2` files a paraphrase of PA-12; resends `not_duplicate_of` without `because`, then with it | `possible_duplicate` and its `agent_check` row; refused; PA-15 and an *FYI* |
| 3 | `rev-1` reads `ticket.similar` for PA-15; dismisses PA-12 | Whys; `similar.dismissed` |
| 4 | `impl-1` hands off PA-7 touching `checkout/totals.go`, links PA-12 `fixed-by`; PA-7 reaches done; `lead` closes PA-12 from *Check* | `related_open` lists PA-12; the row; then cleared |
| 5 | `impl-1` merges PA-9 into PA-8. PA-9 waits on PA-8 and on a decision, has an item, an open question and a claim, and PA-10 waits on it. Then `lead` undoes the merge | PA-9's wait on PA-8 dropped; PA-10 waits on PA-8, never satisfied; the decision wait, item and decision on PA-8; the question closed and listed in PA-8's note; the claim ended by the close. After the undo, the waits and the item are back and the question stays closed |
| 6 | A merge in PB, whose config lacks `duplicate`; `lead` applies the prepared change; again | `duplicate_state_missing`; merged |
| 7 | An arc is named as `of` | `merge_kind` |
| 8 | `similar.stats`; `audit verify` | The run's counts; "demo passed" |

`--keep` loads the corpus.

## F. The README

The README covers:
- signals and `--error-file`;
- a refusal and its resend;
- `ticket.similar` and `baton similar`;
- merging and reopening, and what an unmerge does not return;
- `fixed-by`;
- that the find check has no setting: a strong candidate refuses and a possible one warns, for every agent, and `agent_checks` does not change it (R415).

It says plainly that **after the upgrade, agents in existing workspaces are refused near-duplicates** (R36), and how to add `duplicate` to a workflow. It says as plainly that tickets filed before the upgrade carry no signals (R461): they are matched by their words alone, so an agent's close copy of one is refused, and a reworded copy warns rather than being refused. Upgrading: back up, `migrate --plan`, `migrate`, start, `audit verify`.

## G. New codes

- `possible_duplicate`, `duplicate_of_closed`, `duplicate_state_missing`, `use_mark_duplicate` and `merge_kind` (422);
- `merge_not_allowed` (403);
- `open_question_to_person` and `merged_since` (409).

## H. Fixed interfaces

They land in the contract commit and change only through the coordinator.

```go
// similar: pure, reused by slice 5's search.
func Terms(text string) []string
func Fingerprint(trace string) (signature, fingerprint string)
// similar: the derived tables' only writer, in the command, outside the hash;
// each write sets the profile's updated_seq to the command's seq.
func Index(c *core.Cmd, ticketID string) error
func Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (rows []api.SimilarRow, asOf int64, err error)
func Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error) // stage 10
// similar/related.go (2b, R448): related_open ranked before the lock, in the
// Prepare of entry.append (a hand-off), handoff.write, link.add (a pull request
// or commit) and ticket.transition (into review, done or closed), from the
// request's work and the ticket's signals.
func RankRelated(ctx context.Context, q store.Queryer, ws int64, key string, work ticket.RelatedWork) (*ticket.RelatedRanked, error)
// similar/evidence.go: signal rows from a hand-off, a finding or a link (1c),
// then the prepared related_open rescored under the lock (2b). Called by the contract's stubs.
func Evidence(c *core.Cmd, ref *ticket.Ref, source api.SignalSource, ranked *ticket.RelatedRanked) (related []api.RelatedRow, err error)
// ticket: Finder implemented by similar (AddReport is 1c's), Merger by merge (2a); wired by app.
type Finder interface {
	Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (rows []api.SimilarRow, asOf int64, err error)
	Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error)
	Index(c *core.Cmd, ticketID string) error
	RankRelated(ctx context.Context, q store.Queryer, ws int64, key string, work RelatedWork) (*RelatedRanked, error)
	Evidence(c *core.Cmd, ref *Ref, source api.SignalSource, ranked *RelatedRanked) (related []api.RelatedRow, err error)
	AddReport(c *core.Cmd, to *Ref, in *api.TicketCreateBody) (entryID string, err error) // the note's entry id
}
type Merger interface {
	Merge(c *core.Cmd, dup *Ref, in *api.TicketMarkDuplicateBody) (*api.TicketMarkDuplicateOut, error) // the reply
	Unmerge(c *core.Cmd, dup *Ref, reason string) error // the move from duplicate to ready
}
func UseFinder(f Finder)
func FinderHook() Finder // nil until app wires it; app.New refuses to start without it
func UseMerger(m Merger)
func MergerHook() Merger
// The contract's stub call: nothing with no finder, else the finder's rows, rescored from the
// command's prepared *RelatedRanked, as the reply's related_open.
func Evidence(c *core.Cmd, ref *Ref, source api.SignalSource) (*api.RelatedOpen, error)
// The Prepare phases' ranking (R448): RelatedPrepare(p, key, work) for a hand-off or link;
// a move's reads the ticket on the reader pool and ranks only into review, done or closed.
func RelatedPrepare(p *core.Pre, key string, work RelatedWork) (any, error)
// The recorder app registers with core: a possible_duplicate refusal as one agent_check row (1c).
func RefusalRecorder(st *store.Store) func(ctx context.Context, ws int64, actor *core.Actor, key string, p *problem.Problem)
// core: called after a refused write rolls back, outside the command.
func UseRefusalRecorder(f func(ctx context.Context, ws int64, actor *Actor, key string, p *problem.Problem))
```
