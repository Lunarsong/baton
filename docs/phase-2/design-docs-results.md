# Design documents: the build's record

The record of the design-documents build (BAT-19), package by package, against the [plan](design-docs-plan.md) and its [appendix](design-docs-plan-appendix.md), on the tree with hotfix-batch-22 and rulings to R321.

## B1a. The contract

**State (2026-11-08):** landed and reviewed, in two lanes and a review. The first lane landed the specs, codes, names and API reference and stopped at the plan's fallback; the second landed the migrations 11300 to 11304, `internal/doc` with its stub files, `internal/workflow/design.go`, the app's wiring with the ref hook's fail-closed stub, the import graph's entries and the `internal/apitest` helper; the review finished R321 (`document_version` insert-only), the guard checks, the typecheck and this record. One finding goes to the coordinator before wave 2 (the review's finding 1).

### Premise rechecks

| Plan's claim | Where | State |
|---|---|---|
| "a new `internal/api/doc.go`" | `internal/api/doc.go:1-43` is the package's doc comment | drifted: the operations' types are in `internal/api/document.go` |
| `arc_type.upgrade` is system only | `internal/api/register.go:66` | holds |
| `proposal.withdraw` takes `arcs_propose` for `focus.change`, else `propose` | `internal/api/register.go:581-585` | holds |
| `claim.take` has no type refusal | `internal/api/register.go:957-964` | holds |
| R300's format names | `internal/httpapi/errors.go:114-128` | holds |
| `lastReleased` is 11200 | `internal/store/migrations/05_released_test.go:77` | holds |
| arcs bind and run `arc_type.upgrade` at start | `internal/focus/handlers.go:37, 45` | holds, within a line |
| the import graph's features and edges | `internal/app/importgraph_test.go:85-100` | holds |
| B1a "hands back after the specs, codes and API reference" | `internal/app/app.go:403` binds a "not built yet" stub to every unbound operation (`httpapi.BindStubs`) | holds: the specs are green without `internal/doc` |
| every new pattern gets its name | `internal/api/common.go:136`'s `Patterns`, which `TestPatternsMatchTags` reads | holds, with the list to extend |
| not in the plan's file list | `internal/httpapi/huma.go:156, 231` | each new input type needs its typed mount |
| `scripts/check-api-drift.sh` holds the reference to the registry | `scripts/check-api-drift.sh:37` read names with one dot | drifted: `doc.agent.set`, `doc.comment.resolve` and `doc.comment.reopen` have two; the grep now reads any number |

### What landed

- **Seventeen routed operations** in `internal/api/register.go`, with their types in `internal/api/document.go`: `doc.list`, `doc.read`, `doc.create`, `doc.save` (Proposable), `doc.propose`, `doc.restore`, `doc.history`, `doc.comment`, `doc.comment.resolve`, `doc.comment.reopen`, `doc.refs`, `doc.stale`, `doc.ask`, `doc.agent.set`, `doc.import`, `doc.export`, `doc.prefs`. `design_type.upgrade` joins the system specs. Every path names `{ws}`, so each locks or reads that workspace.
- **Changed specs:** `claim.take` and `claim.takeover` declare `409 doc_not_claimable` (R319); `proposal.withdraw`'s summary says it takes write for `doc.save`.
- **Six codes** in `internal/problem/codes.go`, each with its fix: `422 doc_invalid`, `422 doc_section_unknown`, `409 doc_changed`, `409 doc_not_claimable`, `403 own_proposal`, `403 not_an_agent`.
- **Four format names** (R300): a section id (`h12`), a section's number or id, a comment id (`dc_` and a ULID), an ask id (`da_` and a ULID).
- **The API reference:** seventeen rows in section A2, six in section B, and `proposal.withdraw`'s row; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated.
- **The floor:** `doc.restore`, `doc.ask`, `doc.agent.set` and `doc.prefs` are web-only, so they join `internal/auth/testdata/floor.json`; `doc.save` joins the floor test's operations proposable off the floor.

- **The migrations** (both engines, from a world at 11200 with arcs' tables): `11300_document.go` (`document`, `document_version`, `document_ref` indexed by workspace, kind and name, `document_ask` indexed by ticket and `closed_seq`), a Go migration so that its triggers make `document_version` insert-only on each dialect (R321: every UPDATE and DELETE refused, and TRUNCATE on PostgreSQL; guard `document_version_triggers`); `11301_document_comment.sql`, indexed by ticket and section; `11302_membership_doc_comments.sql` (`''` by default); `11303_document_comment_mention.sql`, indexed by actor; `11304_design_type_upgrade.go`, which marks a workspace whose config names the type `design`, with tickets of it, and no `design_type`, as `11102` does for arcs. None writes an event. `lastReleased` stays 11200 until the step's confirmation.
- **Columns beyond section 3's lists:** `document`, `document_version`, `document_comment` and `document_ask` carry `version` and who and when (`TestEveryMutableTableHasVersion`); `document_version` has an `id`, which redaction's tables map needs. `document_ref`, `document_comment_mention` and `design_type_upgrade` join `internal/store/store_test.go`'s unversioned list (R321 accepts both).
- **Redaction's classes (R320):** a version's text, its sections' headings and its note, a comment's quote and body and an ask's note are places a redaction reaches, registered with textstore through `internal/redact/register.go`; ids, references, mentions and the import's path and commit are exempt with why. `internal/redact/locate.go` maps the three objects to their tables. Redaction's targets for documents are B1c1's (R321): until then `redaction.apply` refuses a document's objects.
- **`internal/doc`:** `doc.go` (the A5 types, `notBuilt`, and the read and write stubs), `handlers.go` (binds all eighteen operations, and runs `design_type.upgrade` at start for each marked workspace, refusing to start while one waits), and the stub files of section 10: `core.go` (`Split` refuses every text; `Diff` and `Names` find nothing), `proposed.go` (`approve`), `comments.go`, `stale.go` (`closeAsks`, the reference hook's `UseRefChanges` and `RefChanges`), `transfer.go`, `upgrade.go`. Every handler answers 500 internal, "not built yet".
- **`internal/workflow/design.go`:** `Config.DesignType()`, `design` when `design_type` is absent. Nothing validates `design_type` yet: B3a does, with `design_type_taken` and `design_type_in_use` (R321).
- **`internal/app`:** `doc.Module()` and the doc-hooks module, whose reference hook refuses every call; `app.New` refuses to start without a hook (`TestDocRefHookRequired`, guard `doc_ref_hook`). The import graph adds `doc`, with `doc → ticket, attach, proposal` (`mdref` and `lint` are every feature's).
- **`internal/apitest`:** `World.DesignTicket` makes a ticket of the design type through `config.change` and `ticket.create`.

**Premise drift, ruled by R320 and R321.** A2 had a title in `{doc}`, `doc.prefs` as `PUT /v1/workspaces/{ws}/doc-prefs`, and no `request_closed` on `doc.save` or `human_only` on `doc.propose`; A5 listed `ask.go`, `refs.go` and `approve.go`. R320 settled each as built (key-only paths; `doc.prefs` as bookkeeping, `POST /v1/doc-prefs` with the workspace in its body; both refusals; section 10's stub list), and the appendix and reference say so. R320 also accepted `internal/httpapi/huma.go`'s typed mounts and `check-api-drift.sh`'s reading of names with two dots; R321 accepted `store_test.go`'s unversioned list, `locate.go`'s tables and the extra columns, gave `design_type`'s validation to B3a and redaction's targets to B1c1, and asked for `document_version`'s triggers, which the review landed. `internal/auth/testdata/floor.json`, `internal/api/floor_test.go` and `internal/workflow/config.go` are B1a's by their purpose (the floor rows, `design_type` in the config).

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestRegistryDeclarations` (the plan map's seventeen rows, `proposable`, `creates201`, `versioned`) | keep | the first run before the rows, by count |
| `TestSystemSpecs` (`design_type.upgrade`) | keep | the same |
| `TestFloorPinned`, `TestFloorSetOnlyGrows` (four floor rows; `doc.save` off the floor) | keep | `floor_test.go:99`: "doc.save is proposable but not on the floor" |
| `TestEveryCodeHasStatusFixAndRetryRule` (104 codes) | keep | "104 codes" against 98 |
| `TestIdentifierFieldsHavePatterns`, `TestPatternsMatchTags` | keep | four fields without a pattern; four patterns not in `api.Patterns` |
| `TestEveryOperationMounted`, `TestWrongCredentialsGenerated`, `TestNoSchemaLinkInResponses`, `TestEveryTextFieldRefusesAbsolutePath` | keep | each red until the typed mounts and examples |
| `check-api-drift.sh` both ways | keep | red until each new operation had its row |
| `TestDesignDocumentsMigrations` (11300 to 11304 from 11200, down and up again) | keep | "the database is at 11303" with 11304 moved aside; the review's mutant below |
| `TestEveryMutableTableHasVersion` (the document tables) | keep | red before the version and who/when columns (`ea5cd5f1`) |
| `TestRedactionCoverage` (the new text columns) | keep | the review's mutant below |
| `TestDocRefHookRequired` · `doc_ref_hook` | keep | guard-check: red on both engines with the guard off |
| `TestImportGraph` (`doc`'s entries) | keep | "apitest imports workflow" before the helper read the config through the API (the lane's account; no log kept) |
| `TestDesignTicket` | keep | `ticket.create` 400 on a malformed idempotency key, before `caafb6f2` |
| `TestDocumentVersionsInsertOnly` · `document_version_triggers` (review) | keep | before the triggers, each UPDATE and the DELETE passed on both engines, and TRUNCATE on PostgreSQL |
| `TestStubsRefuse` (review) | keep | with both stubs answering success, red for each |

### Checks

On the reviewed head, after the merges of R321 and hotfix-batch-22:
- `scripts/gen-api.sh`: the regenerated `api/openapi.json` and `web/src/api/schema.d.ts` equal the merged ones (no diff). `scripts/check-api-drift.sh`: none, 174 operations, each with its row.
- `gofmt -l .`: 0 files. `go vet ./...`: clean. `npm run typecheck` in `web/`: clean.
- Both engines: `internal/store`, `internal/store/migrations`, `internal/doc`, `internal/workflow`, `internal/redact`, `internal/api`, `internal/httpapi` and `internal/apitest` ok.
- `scripts/guard-check.sh ./internal/app`: every test in the package passes with every guard on (55, `TestImportGraph` among them, none skipped on PostgreSQL); 36 cases as expected, `doc_ref_hook` failing `TestDocRefHookRequired` on both engines.
- `scripts/guard-check.sh ./internal/store/migrations`: 17 tests pass with every guard on; 10 cases as expected, `document_version_triggers` failing `TestDocumentVersionsInsertOnly` on both engines.
- Earlier lanes, before the merges: `internal/problem`, `internal/auth`, `internal/cli` and `internal/proposal` ok on both engines; `TestImportGraph` then failed on "internal/cli imports auth", hotfix-batch-22's, which its merge fixed (R320).

### Commits

| Commit | What |
|---|---|
| `12e626bb` | Every operation's spec, the new codes and names, the API reference, the regenerated files |
| `fcb101bb` | The record's B1a section, the first lane's |
| `e345ef7f` | Merge of phase-2-build: R320 |
| `f625205f` | R320 in appendix A2 and A5 and the reference: key-only paths, `doc.prefs` as bookkeeping, one stub list, the two refusals |
| `e1d72322` | Migrations 11300 to 11304, `internal/doc`'s stubs, `design_type`, the ref hook's fail-closed start, the import graph, the apitest helper, redaction's classes |
| `ea5cd5f1` | The document tables' version and who/when columns; the unversioned list |
| `caafb6f2` | The apitest helper's idempotency key and the created ticket's key |
| `c5b4ce49`, `f37d010a` | Merges of phase-2-build (R321) and hotfix-batch-22 (the import-graph fix, BAT-119) |
| `0c77dab0` | Review: R321, `document_version` insert-only by 11300's triggers, with `TestDocumentVersionsInsertOnly` and its guard cases |
| `e1666a50` | Review: `TestStubsRefuse` |
| `fa638278` | Review: `document.repo_path`'s exemption says how it is linted |
| `7c498cae` | Review: the B1a section completed, and the review below |
| `30c8d0cb` | Fold: R322, `document_version`'s triggers let redaction's marker through |
| `4dc2439e` | Fold: R322, `document`'s and `document_ask`'s indexes, 11304 marks every workspace with design tickets, the membership check on members |
| (this record) | Fold: the record's one-word fix, and the fold below |

### B1a review

**Direction:** B1a builds what section 10 gives it, the contract every later package fills, and nothing of a later package's: its files outside section 10's list are the ones R320 and R321 accepted, plus the floor's rows and `design_type` in the config, which are the contract's by purpose. `internal/redact/register.go` and `internal/app`'s hook file are B1c1's and B1c2's to change later, as section 10 says; B1a wrote them first, as R320 and the plan's fail-closed start ask.

**The contract against the plan.** Every operation in A2 has its spec, and the rows and specs agree: routes, credentials (`doc.restore`, `doc.ask`, `doc.agent.set` and `doc.prefs` web only; `doc.propose` an agent's session), scopes, declared refusals (A2's further refusals, R320's two, and `doc_not_claimable` on both claims), events, and A3's budgets in the summaries. `gen-api` reproduces the merged files. The migrations hold section 3's tables, each mutable one versioned; every stored text is registered or exempt with why. Every handler stub refuses, and the start refuses without the reference hook or while a workspace waits for its design type.

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | `World.DesignTicket` makes its ticket through `config.change`, adding the design type to the config's types, and `ticket.create`. B1a3's `doc_type_create` refuses exactly that `ticket.create`, and its own tests (`TestDocOffBoard`, `TestDocNotClaimable`, `TestDesignOneState`) need a design ticket before `doc.create` exists; B1a3 does not own the helper. B3a's `design_type_taken` may refuse the config the helper writes too | medium, blocks B1a3 | to the coordinator: give B1a3 `internal/apitest/design.go` and `design_test.go`, or a fold makes the helper independent of `ticket.create` before wave 2 |
| 2 | `document_version`'s triggers refuse every UPDATE, while its text, headings and note are classed as places a redaction reaches, which the rows redactor updates. Redaction of a version needs an exception for the marker, as 08104 gives `template_version`, in 11300, which only B1a writes | low now (`redaction.apply` refuses a document's objects, R321) | to the coordinator, for B1c1: who writes the marker's exception, and its shape |
| 3 | `Diff` and `Names` answer nothing found, a success's shape; A5's signatures carry no error. Nothing calls them before B1b fills `core.go` in wave 2 | low | B1b's; no change |
| 4 | `doc.save` is Proposable, so `proposal.create` passes its registry check for it, then fails at `decodeStored`'s default with 500: fails closed. `api.ProposableOperations` does not name it | low | B1a2's table |
| 5 | No index serves `document` by workspace (`doc.list`) or by agent, or `document_ask` by agent (`doc.stale`). At the plan's sizes a scan holds; an index later is a new migration | low | recorded |
| 6 | 11304 marks as 11102 does: a workspace whose config dropped the type `design` but kept tickets of it is not marked, and those tickets would read as documents with no `document` row | low | B3a's upgrade test may cover it |
| 7 | `TestDesignDocumentsMigrations` checks `membership.doc_comments` on a world with no membership, so that check reads nothing | low | recorded |
| 8 | No test caught a stub answering success: the stack's sweeps refuse before the handler | low | applied at `e1666a50`: `TestStubsRefuse` |
| 9 | `document.repo_path`'s exemption said "linted as an identifier"; the field is linted as text | text | applied at `fa638278` |
| 10 | R321: `document_version` was not insert-only | finish item | applied at `0c77dab0` |

**Mutants,** each restored and the file compared with `cmp` against the commit:
- 11304 marking a workspace with no design ticket (its `EXISTS` dropped): killed by `TestDesignDocumentsMigrations`, "marked [1 3], want [1]", on both engines.
- `document_ask.note` unregistered with textstore: killed by `TestRedactionCoverage`, "document_ask.note is neither a place a redaction reaches nor exempt", on both engines.
- The read and write stubs answering success (`new(O), nil`): survived `internal/api`, `internal/httpapi`, `internal/apitest` and `internal/app`'s sweeps on both engines; killed by `TestStubsRefuse`, added for it.

### B1a fold

**State (2026-11-08):** R322's five items, on `18850ba8`, landed in `30c8d0cb` and `4dc2439e`.

- **Redaction through `document_version`'s triggers** (finding 2). 08104 knows a redaction's UPDATE by its shape: every column but the redactable ones unchanged (`sqliteSame`; `to_jsonb(NEW)` less those columns on PostgreSQL), each redactable text unchanged or the marker whole (`LIKE 'redacted by %'`, at most 120 bytes), and a JSON column's tree unchanged but a string under a text key, which may become the marker. 11300 does the same for redaction's three places in a version (`internal/redact/register.go`): `text` and `note` whole, and `sections`' `[].heading`. Every other column, section, key and value stays; DELETE, and TRUNCATE on PostgreSQL, stay refused. On SQLite the whole condition sits in `IFNULL(…, 0)`, so a NULL refuses: without it, clearing the note passed (the mutant below). PostgreSQL gets its own `document_json_marker_only`, since 08104's template function accepts wider text keys; `documentDown` drops both new functions. The guard stays `document_version_triggers`, which drops every trigger.
- **Indexes** (finding 5): `document_workspace` and `document_agent` on `document`, and `document_ask_agent` on `document_ask (agent_actor_id, closed_seq)` beside `document_ask_ticket`. 11300 is unreleased, so it changed in place.
- **The membership check on members** (finding 7): the test's world has six memberships in five workspaces before 11300 to 11304 apply, and each reads `doc_comments` `''` after every up.
- **11304 and a config that dropped the type** (finding 6): **marked.** 11304 marks a workspace with tickets of the type `design` and no `design_type`, whatever types its config names; it no longer reads `types`. Unmarked, such a workspace's `design_type` would default to `design`, so its old tickets would read as documents with no `document` row: off the board, unclaimable, and with no way back, since `ticket.update` refuses a change to or from the design type (R323). Marked, `design_type.upgrade` gives it the first of `design-2`, `design-3` and so on that names none of its types, and its tickets stay as they are, as the plan's upgrade test asks of any workspace "that already has tickets of type `design`". A stored config with no types is marked for the same reason. 11102 still marks only a config naming `arc`; arcs are released and unchanged.
- **The record's one-word fix:** B1a's State line says two lanes and a review.

| Test | Grade | Red run |
|---|---|---|
| `TestDocumentVersionsInsertOnly` · `document_version_triggers` (15 refused changes, TRUNCATE on PostgreSQL, 4 redactions accepted, one with its JSON keys reordered) | keep | before the change, each of the four redactions refused on both engines ("UPDATE refused"); the mutant without `IFNULL`: "the note cleared" passed on SQLite |
| `TestDesignDocumentsMigrations` (the three indexes, members, PD and PE marked) | keep | before the change, "0 of document's and document_ask's indexes by workspace and agent, want 3" and "marked [1], want [1 4 5]" on both engines; the mutant of 11302's default as `'under'`: "0 memberships read their comments beside each section, want all 6" on both engines |

**Checks** on `4dc2439e`:
- Both engines: `internal/store`, `internal/store/migrations`, `internal/app` and `internal/redact` ok.
- `scripts/guard-check.sh ./internal/store/migrations`: 17 tests pass with every guard on, none skipped on PostgreSQL; 10 cases as expected, `document_version_triggers` failing `TestDocumentVersionsInsertOnly` on both engines.
- `gofmt -l`: none. `go vet ./...`: clean. `scripts/check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok.
- Both mutants above restored and compared with git.

**For the coordinator:** 08104's SQLite update triggers build the same condition without `IFNULL`, so `decision_answer`'s nullable texts set to NULL likely pass on SQLite. Inferred from this fold's mutant; not run against 08104.

## B1a2. The approval table

**State (2026-11-08):** landed in one lane, from `design-docs-build` at `18850ba8`; reviewed, merge (below).

### Premise rechecks

| Plan's claim | Where | State |
|---|---|---|
| the hard-coded `focusChange` exception | `internal/proposal/hook.go:245-254` | holds |
| withdraw takes the create's scope | `internal/proposal/life.go:37` (`api.ProposalScope`) | holds |
| "proposer gone" reads the proposing scope | `internal/proposal/what.go:429, 493` | holds |
| `Owed` lists focus.change for an agent at `arcs_approve` | `internal/proposal/needs.go:47-66` | holds |
| the reads' focus.change cases | `internal/proposal/read.go:113, 134, 199, 210, 229, 372` | holds; `:199` (R262) stays a named case |
| proposal.create answers 500 for doc.save (review finding 4) | `internal/proposal/create.go:169`, `what.go:90` | drifted: over HTTP the operation's enum refuses doc.save with 400 first; the 500 is `proposal.get` of a stored doc.save (the red run below) |
| `focus_test.go` and `agentapprove_internal_test.go` pass unchanged | `agentapprove_internal_test.go:30`, `focus_test.go:494` | drifted: both sweep every proposable operation and want focus.change alone, and doc.save has been proposable since B1a. Each sweep's one line learns doc.save; their focus.change assertions are as they were |
| R322: `api.ProposableOperations` names doc.save | `internal/api/proposal.go:18` | not done: `TestEveryTextFieldRefusesAbsolutePath` (`internal/apitest/s7_test.go:413`) sends proposal.create for each listed operation, and the operation's enum (`internal/api/proposal.go`'s `ProposalCreateBody`, in `api/openapi.json`) refuses doc.save first, so `internal/apitest` failed on both engines. Either change is outside this package's files |

### What landed

- **`internal/proposal/table.go`:** `OpRule` (appendix A5) and its two rows: `focus.change` as built (`arcs_propose`, `arcs_approve`); `doc.save` at write, approved by `arcs_approve`, refusing its proposer. `Rule` reads the table for everything below.
- **The approval (`hook.go`):** an agent's session at a row's level passes the floor; below it, `arcs_permission_required` with `needed: approve`, naming the people with write for doc.save. `403 own_proposal` refuses the proposing agent from any of its sessions, whatever its level, before the proposal's state or body is read.
- **The reads (`read.go`):** a person with write approves doc.save (`memberApproved`); an agent at the row's level reads it and `proposal.list` lists it; `may_approve` is false for its proposer.
- **Needs me (`needs.go`):** doc.save's Approve rows for people with write and for agents whose live connection holds the row's level, never for the agent that proposed it.
- **Withdraw and "proposer gone" (`life.go`, `what.go`):** write for doc.save. A stored doc.save decodes, with its line ("Save PA-40's next version over version 1: …").
- **proposal.create (`create.go`):** refuses doc.save `422 not_proposable`, naming doc.propose, should its enum ever take it. `api.ProposalScope` gives doc.save write, as the table does.

### Tests

| Test · guard | Grade | Red run |
|---|---|---|
| `TestApprovalTable` · `approval_table`, `doc_proposal_write` (no engine) | keep | guard-check, each guard off |
| `TestDocProposalApprovers` · `approval_table` | keep | on the base: review-1's approval 403 `human_only` |
| `TestOwnProposalRefused` · `own_proposal` | keep | on the base: lead-a's approval 403 `human_only` |
| `TestDocProposalWithdraw` · `doc_proposal_write` | keep | on the base: `proposal.get` of the stored doc.save, 500 |
| `TestAgentApprovesOnlyFocusChange`, `TestAgentApprovesFocusOnly` (one line each) | keep | not red: their focus.change rows are unchanged |

The tests make a doc.save proposal by rewriting an agent's focus.change proposal in place, since doc.propose is B1b2's, so they run no replay check, and they approve a doc.save naming `PA-40`, which no document backs: doc.save's stub has no Load, so the approval reaches the hook.

**Mutants** (SQLite), each restored and compared with `cmp`: `agentApproves` held to focus.change, killed by `TestApprovalTable` and `TestDocProposalApprovers`; the own check dropped from the approval's main path, killed by `TestOwnProposalRefused`; doc.save's withdraw scope set to propose, killed by `TestApprovalTable` and `TestDocProposalWithdraw`; its propose scope set to propose, killed by `TestDocProposalWithdraw`; `Owed`'s own-proposal clause dropped, and `mayApprove`'s, each killed by `TestOwnProposalRefused`.

### Checks

- `gofmt -l .`: 0 files. `go build ./...`, `go vet ./...`: clean. `scripts/check-api-drift.sh`: none, 174 operations.
- Both engines: `internal/proposal`, `internal/api`, `internal/needs`, `internal/digest`, `internal/apitest` and `internal/app` (`TestImportGraph` among them) ok.
- `scripts/guard-check.sh ./internal/proposal`: 82 cases, every one as expected.

### Commits

| Commit | What |
|---|---|
| `304dafc8` | The approval table, its readers, the guards and tests |
| `80a7de3b` | `api.ProposableOperations` left as it was (the drift above) |
| `09f680de` | The B1a2 section |
| `887116ee` | Review: the R325 and focus.change pins (findings 2 to 4) |
| `32d5fedf` | Review: the text follow-ups, `gen-api` (finding 5) |
| (this record) | The B1a2 review |

### B1a2 review

**Verdict: merge.** **Direction:** it builds what R316 C and R319 ask and no more. One table, `approvalTable` read through `Rule`, decides who approves `doc.save` and `focus.change`: the approval's floor (`agentApproves`) and `own_proposal` (`refusesOwn`) in `hook.go`, withdraw's scope in `life.go`, "proposer gone" (`proposerScope`) in `what.go`, `may_approve`, the session reads and `proposal.list` in `read.go`, and Needs me's Approve rows in `needs.go`. `focus.change`'s row is the scopes as built with no own refusal (R316), and `focus_test.go` and `agentapprove_internal_test.go` pass with only their sweep lines changed (R325). R262's cases for a person's own focus change stay named (`webFocusOnly`, `ownWebFocus`, `proposerGone`'s person branch). `own_proposal` compares the proposal's actor with the approver's, so every session of the proposing agent is refused, and no person is, since only `doc.save`'s row refuses its proposer.

**Security.** No path was found that lets an agent approve its own `doc.save`, or approve one below `arcs_approve`. The approval checks the floor against the session's scopes, which `Recheck` reloads under the lock (`internal/auth/identify.go`), so a connection that lost `arcs_approve` is refused on its next call; `focus.change` has always worked this way (inferred from the code; no test lowers a connection before a `doc.save` approval). `own_proposal` refuses on both the floor's path and the main path. Needs me's clause on `proposed_by` holds outside the admin gate. `may_approve` checks `refusesOwn` for people (`canApprove`) and for agents (`mayApprove`). A second session of the proposer is refused (mutant 1).

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | Security: no path found that lets an agent approve its own `doc.save`, approve below `arcs_approve`, or approve after losing it | none | recorded |
| 2 | R325: `create.go`'s `not_proposable` for `doc.save` can't be reached over HTTP, but the Go level reaches it: core never reads the `enum` tag, and the registry marks `doc.save` Proposable. With `doc.save` in the enum, `proposal.create` answers 422 `not_proposable`, not a stored proposal that bypasses `doc.propose`'s checks | low | kept as defence; applied at `887116ee`: `TestCreateRefusesDocSave` |
| 3 | Only `TestApprovalTable`'s struct comparison caught `RefuseOwn` on `focus.change`'s row (mutant 3); no behaviour test held R316's "focus.change keeps no own-proposal refusal" | low | applied at `887116ee`: in `TestOwnProposalRefused`, lead-a's own focus proposal passes to the body check |
| 4 | `TestDocProposalApprovers` checked only that `proposal.create` of `doc.save` answers under 500 | low | applied at `887116ee`: it now expects 400 `validation_failed` (R325) |
| 5 | The lane's text follow-ups: the sweep test's name, `Consume`'s comment, `ProposerGone`'s doc tag (on `ProposalRow` and `ProposalView`). Also `proposal.list`'s summary and its reference row named only focus changes | text | applied at `32d5fedf`: `TestAgentApprovesOnlyTableOperations`; `gen-api`, drift none |
| 6 | The two `ok*` cases are `code_reissued` · `TestCollectAfterReissue` on both engines. The case dates from 2026-10-13, and at `18850ba8` the guard off fails the same way, 500 at `attribution_test.go:79`: that 500 is what the guard prevents | none, older than B1a2 | recorded |
| 7 | `Owed`'s doc comment has an overlong line, and `proposerGone`'s comment breaks mid-sentence | text | for the next fold of `internal/proposal` |
| 8 | Older than B1a2, for an agent that holds admin or viewer access, if one can: `Owed` lists an admin agent at `arcs_approve` every pending proposal (its `only` gate), and `mayApprove` says yes at any access while `doc.save` needs write | low (inferred) | to the coordinator |
| 9 | The record's checks list `internal/needs` and `internal/digest` as passing, but they ran at `304dafc8`, before `80a7de3b`. The final head never ran them, nor `internal/focus` | text | rerun here: ok |

**Red runs** (SQLite, each mutation restored and checked against HEAD with `cmp`): `create.go`'s check dropped, then `TestCreateRefusesDocSave` got 400 `validation_failed` from the Load; `RefuseOwn` on `focus.change`'s row, then `TestOwnProposalRefused:199` got 403 `own_proposal`; `doc.save` in the operation enum, then `TestDocProposalApprovers:158` got 422 `not_proposable`.

**Mutants** (SQLite, unfiltered packages, each restored and checked with `cmp`):
- `own_proposal` checked by session, not agent (`hook.go`'s two calls also require `r.ProposedSession == c.Actor.SessionID`): killed by `TestOwnProposalRefused` at `:177`, the second session (422, not 403). The first session was still refused.
- Needs me's Approve rows for an agent at edit (`needs.go`'s check `scopeHeld(scopes, "arcs")`): killed by `TestDocProposalApprovers` ("edit-1's Approve rows hold PA-P1") and `TestFocusApproverOwed`. `internal/needs` passed.
- `focus.change`'s row given `RefuseOwn`: killed only by `TestApprovalTable`, whose struct comparison caught it, so finding 3. `internal/focus` passed.

**Checks:** both engines at `32d5fedf`: `internal/proposal`, `internal/focus`, `internal/api`, `internal/app`, `internal/needs`, `internal/apitest` and `internal/digest` ok, under `BATON_REQUIRE_PG=1`, where a missing cluster fails rather than skips. `scripts/guard-check.sh ./internal/proposal`: 82 cases, every one as expected, 2 `ok*` (finding 6). `gofmt -l`: 0. `go build ./...` and `go vet ./...`: clean. `scripts/check-api-drift.sh`: none, 174 operations. `TestImportGraph`: pass.

## B1a3. Off the board

**State (2026-11-08):** built in two lanes, on its own branch from `design-docs-build` at 18850ba8, with R323's rulings; reviewed, merge (B1a3 review, below). Documents leave the board, ready lists and claims; the design type moves in a one-state workflow; `ticket.create` and `ticket.update` refuse it; `doc_off_board` names a document that shows up where it shouldn't.

### Premise rechecks

| Plan's claim | Where | State |
|---|---|---|
| `ForType`, `ArcType` and the default arc type | `internal/workflow/arcs.go:17, 33, 45-52` (plan: 16, 33, 40-50) | holds, within lines |
| the board leaves the arc type out (`board_leaves_arcs`) | `internal/ticket/board.go:39-44` | holds |
| `create.go`'s type check takes any type when the config lists none | `internal/ticket/create.go:355-366` | holds |
| `ready_for=me`'s reading | `internal/ticket/ready.go`'s `readyAll` (states by name, `ForType` per row); `internal/focus/ready.go:19-33` is the focus's filter on it | drifted: the reading is `internal/ticket/ready.go`'s, which the change takes; `internal/focus/ready.go` is unchanged |
| `focus/claimcheck.go`'s `ClaimCheck` refuses a claim | `internal/focus/claimcheck.go:46-66`; `internal/claim/arcs.go:33-36` | drifted: the hook was asked for an agent's claim alone. R323: `checkArcs` asks it for a person's claim too |
| `check/arcs.go` beside `arc_off_board` | `internal/check/arcs.go:37`; the package may not import `internal/workflow` (`:20-21`) | holds; `doc_off_board` reads `design_type` from the config's JSON, as `arc_off_board` reads `arc_type` |
| apitest's `Built("doc.create")` tells the handler from the stub | `internal/doc`'s handlers bind every operation's stub at the registry | drifted: `Built` is true already. R323: `DesignTicket` always inserts directly |
| `ticket.update` changes a type freely, apart from the arc type | `internal/ticket/update.go:134` | holds; R323 adds the design type |

### What landed

- **The design workflow** (`internal/workflow/arcs.go`): `ForType` gives the design type, by its configured name, one state, `document`, in the backlog category, with no moves (R316 B; guard `design_one_state`). `OffBoard` and `OffBoardTypes` name the arc type and the design type.
- **Off the board and the ready lists** (`internal/ticket/board.go`, `internal/ticket/ready.go`): `board.get` and `ready_for=me` leave out every ticket of the design type, even in a state whose name the ticket workflow shares (guard `lists_leave_docs`).
- **No document from `ticket.create` or `ticket.update`** (`internal/ticket/create.go`, `update.go`): `checkType` takes the ticket's type before an update, and refuses the design type 422 `invalid_reference` on `type`, with the fix naming `doc.create` and `doc.import`, even from a config that lists no types; `ticket.update` refuses a change to the design type or from it, with the same refusal and fix (R323; guard `doc_type_create`).
- **Nobody claims a document** (`internal/focus/claimcheck.go`, `internal/claim/arcs.go`): `ClaimCheck` asks `docClaim` first, for anyone's claim and whether or not a focus is set, and refuses 409 `doc_not_claimable` (R319; guard `doc_not_claimable`). `checkArcs` asks the hook for a person's claim too (R323), so `claim.take` and `claim.takeover` refuse a person's claim on a document as an agent's. With no hook registered, a person's claim now fails closed as an agent's does.
- **`doc_off_board`** (`internal/check/arcs.go`): `DocOffBoard(board, ready)` names a document among a workspace's `board.get` cards, among the caller's `ready_for=me` list, or with any claim row (guard `doc_off_board`).
- **`DesignTicket`** (`internal/apitest/design.go`): always inserts the ticket's rows directly (R323), since `doc.create`'s stub is bound and `Built` cannot tell it from the handler, and the world skips the ticket check group for the rows it inserts.

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestDesignOneState` (ticket) | keep | guard-check: `design_one_state` off |
| `TestDocTypeNotCreatable` (ticket) | keep | guard-check: `doc_type_create` off |
| `TestDocTypeNotChangeable` (ticket) | keep | before the change, both engines: a document's update to `task` answered 200 |
| `TestDocNotClaimable` (ticket) | keep | before R323's change, both engines: a person's `claim.take` on a document answered 200 |
| `TestDocOffBoard` (check) | keep | guard-check: `doc_off_board` off, and `lists_leave_docs` off |
| `TestDesignTicket` (apitest) | keep | the first lane's, not recorded; its rows are the helper's own |

**Guards,** each case in its package's `guardcases.txt`, on both engines:
- `design_one_state` (declared in `internal/workflow`): `TestDesignOneState`, in `internal/ticket/guardcases.txt`.
- `doc_type_create`: `TestDocTypeNotCreatable` and `TestDocTypeNotChangeable`, in `internal/ticket/guardcases.txt`.
- `doc_not_claimable` (declared in `internal/focus`): `TestDocNotClaimable`, in `internal/focus/guardcases.txt`.
- `doc_off_board`, and `lists_leave_docs` (declared in `internal/ticket`): `TestDocOffBoard`, in `internal/check/guardcases.txt`.

`scripts/guard-check.sh ./internal/ticket ./internal/check ./internal/focus ./internal/claim`: every test in each package passes with every guard on, none skipped on PostgreSQL (ticket 451, claim 103, check 57, focus 39); 303 cases, 301 as expected. `design_one_state`'s two cases passed with the guard off: `TestDesignOneState` checked `ForType` at the top level, outside the engine subtest whose result guard-check reads, and the subtest's own reads still pass with the config's workflow, since a document's state is in no move of it. The `ForType` checks moved into each engine's subtest, and the case, rerun by hand with the `guardtest` binary, fails on both engines with the guard off ("ForType("design"): {Initial: States:[] Transitions:[]}, want the one state document in backlog with no moves") and passes with it on. Every other new case fails as expected on both engines.

**Mutants,** each run against its killer on SQLite, restored with `git checkout` and compared with `cmp` against the saved file (same, each time):

| Mutant | Killed by | Its failure |
|---|---|---|
| `ForType`'s design case never taken | `TestDesignOneState` | `ForType("design")` read the config's workflow |
| `checkType` refuses only a change from the design type | `TestDocTypeNotCreatable` | `ticket.create` type "design" answered the config's type list, not `doc.create` |
| `checkType` refuses only a change to the design type | `TestDocTypeNotChangeable` | a document's update to `task` answered 200 |
| `ticket.update` passes no `from` to `checkType` | `TestDocTypeNotChangeable` | the same |
| `board.get` keeps documents | `TestDocOffBoard` | "board.get: [PA-1 PA-2], want PA-1 and not the document PA-2" |
| `ready_for=me`'s documents clause emptied | `TestDocOffBoard` | "ready_for=me: [PA-1 PA-2], want PA-1 and not the document PA-2" |
| `ClaimCheck` skips `docClaim` | `TestDocNotClaimable` | an agent's `claim.take` on a document answered 200 |
| `checkArcs` skips a person's claim again | `TestDocNotClaimable` | a person's `claim.take` on a document answered 200 |
| a takeover of a live claim skips the hook (`internal/claim/end.go`) | `TestDocNotClaimable` | an agent's `claim.takeover` of the live claim answered 200 |
| `doc_off_board` leaves claimed documents unnamed | `TestDocOffBoard` | "a claim on PA-2: <nil>, want it named" |

### Checks

guard-check and `go vet ./...` on `cad3f0e4` with the guard cases added; the callers, `gofmt` and `go vet ./internal/ticket` again on `0cae5957`:
- `gofmt -l .`: 0 files. `go build ./...` and `go vet ./...`: clean. `scripts/check-api-drift.sh`: none, 174 operations, each with its row.
- Both engines (`BATON_REQUIRE_PG=1`, `scripts/with-postgres.sh`): `internal/workflow`, `internal/apitest`, `internal/api`, `internal/httpapi`, `internal/needs` (BAT-113's Review rows, unchanged) and `internal/app` (`TestImportGraph` among them) ok; `internal/ticket` (the arcs' tests among them), `internal/claim`, `internal/check` and `internal/focus` whole inside guard-check, above.
- The six design tests on both engines after R323's change: `TestDesignOneState`, `TestDocTypeNotCreatable`, `TestDocTypeNotChangeable`, `TestDocNotClaimable`, `TestDocOffBoard`, `TestDesignTicket` pass.

### Commits

| Commit | What |
|---|---|
| `3cf72ebf` | The design workflow, the board and ready lists, `ticket.create`'s refusal, `ClaimCheck`'s, `doc_off_board`, `DesignTicket` by direct insert, five tests |
| `cad3f0e4` | R323: a person's claim refused, `ticket.update` keeps the design type, `TestDocTypeNotCreatable`'s stored config |
| `0cae5957` | The guard cases; `TestDesignOneState` checks `ForType` inside each engine's subtest |
| (this record) | The record's B1a3 section |

### Follow-ups

- **B3a's, by R323:** `internal/workspace/remapcheck.go`'s `ticket_state_known` judges a non-arc ticket against the ticket workflow, so a document in its one state fails it in a real world; it should read each ticket's workflow with `ForType`. `InStates` and the config remaps (`internal/ticket/remap.go`, `internal/workspace/config.go`) should leave the design type out where they match ticket states by name. B1a3 leaves the three files alone.
- **`DesignTicket` always inserts directly** (R323, accepted): a world built through the real operations still gets its documents from the helper, until a test needs `doc.create`'s own rows.

### B1a3 review

**Verdict: merge.** No finding blocks B1a3. Findings 1, 2 and 4 go to the coordinator for owners.

**Direction:** fits. B1a3 builds section 10's row and R323's five points in the files they name, and nothing of another package's: `internal/ticket/reviewneeds.go`, the remap files, `internal/doc` and `internal/proposal` are untouched. Nobody finds a document on the board, in a ready list or in a claim, and the design type has one state and no moves. R316 B holds for every reader that takes `ForType` per ticket: the digest's next move (`internal/ticket/digest.go:99`), a claim's ticket category (the third mutant below reached `ticket_closed` through it), the claim flags' category, and arcs' `children_open` (`internal/ticket/arcs.go:98`). It doesn't hold for readers that match ticket states by name (finding 1).

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | Readers that match ticket states by name count or flag a document whose state a ticket workflow shares: a workflow with a `document` state of its own, or a `design` ticket left in a ticket state (finding 2). (a) Needs me's Review rows: the query has no type filter (`internal/ticket/reviewneeds.go:140`), and every row but an arc's is judged by the ticket workflow's review states, not `ForType` (`:165-168`), so such a document is a Review row and goes stale. (b) `InStates`: the claim flags (`internal/ticket/claimflags.go:60`; the stale flag at `:97` is set whatever the row's `ForType` category), the behind flags (`internal/ticket/behind.go:186`, `internal/item/behind.go:66`), `focus.change`'s ready preview (`internal/focus/handlers.go:727`) and the arc limits' work count (`internal/focus/claimcheck.go:395`). (c) A column's WIP limit on a move counts every ticket by state name (`internal/ticket/transition.go:48`); the board's column counts come from its cards and leave documents out. The digest and the feed match no state by name. None of these reaches a document in `document` under the seeded workflows | medium: a real store reaches it through finding 2 | (b) is B3a's, by R323. (a) and (c) are named by no ruling, and (a) is in B1a3's never-touches list: to the coordinator, to assign with (b) |
| 2 | 11304 marks a workspace only when its config's types list `design` (`internal/store/migrations/11304_design_type_upgrade.go:46`). A stored config that lists no types, which takes any type, or one that dropped `design` but kept tickets of it, is left unmarked, and its `design` tickets become documents in ticket states: off the board, unclaimable, with no moves, `ticket.update` refusing to retype them, and in finding 1's readers. A live claim on one stays with its holder, who may still renew or release it, since only `claim.take` and `claim.takeover` ask the hook (`internal/claim/take.go:194`, `end.go:364` and `:428`). A takeover answers `doc_not_claimable`, which `TestDocNotClaimable`'s moved claim pins, so no new test. `doc_off_board` reads claims in every state, so one old claim names the document while its row lasts | medium | the B1a fold's, beside R322's "dropped the type" item: mark the no-types case too, and decide whether `doc_off_board` reads live claims only |
| 3 | `ticket.update` on a document that sends its own type passes the design check, since from and to agree, then meets the types list, which refuses it with "Use one of the config's types" when the design type isn't listed (`checkType`, `internal/ticket/create.go`) | low (INFERRED from the code) | to the coordinator, with the plan's question of whether `ticket.update` changes a document at all |
| 4 | A document made a child of an arc (the parent link checks no type, `internal/link/handlers.go:201`) reads as backlog through `ForType`, so `children_open` holds its arc open and arcs' Progress counts it unfinished | low (INFERRED from the code) | to the coordinator: whether a document takes a parent |

**The brief's questions:**
- **Arcs unchanged:** the arcs' tests pass as before: `internal/ticket` whole on the final head (guard-check below); `internal/check`, `internal/claim` and `internal/focus` whole inside the lane's guard-check, on code the final head keeps; `internal/apitest` (the arcs upgrade world among them) and `internal/needs` in the lane's caller runs.
- **The fail-closed change:** the hook is always registered. The arc-hooks module's Provide registers it (`internal/app/app.go:90`), `app.Modules()` lists that module, and `app.New` refuses to start without it (`:320`, guard `arc_hook`, `TestArcHookRequired`). Every real path starts through `app.New`: `baton serve` (`internal/cli/serve.go:37`), the CLI's admin commands (`internal/cli/admin.go:92`), apitest's worlds (`internal/apitest/apitest.go:230`) and the soak (`tools/soak/main.go:279`); the demo scripts drive `baton serve`. Every Provide runs before any Start, so the first start's seed has it. Only `TestArcHookRequired` unsets it, and that test claims nothing and runs alone, since no test in `internal/app` is parallel. A person's claim can't meet a 500 there.
- **`ticket.update`'s design check:** string comparisons only, when the update sets `type`, with no query; an ordinary change passes as before (finding 3 is the one edge). The claim hook's `docClaim` adds one read, the ticket joined to its workspace by key, and a parse of the config, to every `claim.take` and `claim.takeover`.
- **A claim on a document from before this package:** yes, finding 2.
- **`design_one_state`, rerun whole:** guard-check below.

**Mutants,** each run against its killer on SQLite, restored with `git checkout` and compared with `cmp` against a saved copy (same, each time):

| Mutant | Killed by | Its failure |
|---|---|---|
| WIP counting a document in its column: `OffBoardTypes` names the arc type alone | `TestDocOffBoard` | "board.get: [PA-1 PA-2], want PA-1 and not the document PA-2"; a column's count is its cards. The move's WIP limit (finding 1 (c)) has no document clause to mutate, and no test pins it |
| Needs me's stale rows naming a document: `ClaimCheck` lets a person's claim through before `docClaim` | `TestDocNotClaimable` | "claim.take: 200 … want a problem document". A held document is what the claim flags and the digest would name; Needs me's own tests have no document case, so they pin it only through the claim |
| `claim.takeover` answering `ticket_closed`: the design state's category `done` | `TestDocNotClaimable`, `TestDesignOneState` | "claim.take: 422 ticket_closed … PA-2 is document, so it cannot be claimed", before the hook is asked |

**Checks** on `0e3e188f`, whose code is `0cae5957`'s:

| Run | Where | Result |
|---|---|---|
| `scripts/guard-check.sh ./internal/workflow ./internal/ticket`, both engines | this review | every test passes with every guard on (ticket 451, workflow 85, none skipped on PostgreSQL); 229 cases, every case as expected, `design_one_state`'s two among them, each failing with the guard off |
| `internal/claim`, `internal/check`, `internal/focus` whole, both engines | the lane's guard-check on `cad3f0e4`; their code is unchanged since | 103, 57 and 39 passed, none skipped on PostgreSQL |
| `internal/workflow`, `internal/apitest`, `internal/api`, `internal/httpapi`, `internal/needs`, `internal/app`, both engines | the lane, on `0cae5957` | ok |
| `gofmt -l .`, `go vet ./...`, `scripts/check-api-drift.sh`, `TestImportGraph` | this review | 0 files; clean; none, 174 operations; ok |

**Commits:**

| Commit | What |
|---|---|
| (this record) | The B1a3 review; the section's state reads reviewed |

## B1b. Documents

**State (2026-11-08):** built in one lane, not yet reviewed. One finding goes to the coordinator (finding 1).

### Premise rechecks

| Plan's claim | Where | State |
|---|---|---|
| `core.go` holds the six operations' stubs, `Split`, `Diff` and `Names` | `internal/doc/core.go:1-32` | holds |
| `handlers.go` binds the six to `core.go` | `internal/doc/handlers.go:24-29` | holds: the bindings are unchanged, the variables keep their names |
| `Diff` returns `[]SectionChange` | `internal/doc/doc.go:27` held `SectionID` only | drifted: B1b adds `Heading`, `Change` and `Words` to `doc.go`'s type, and `Diff` and `Names` return `([]T, []problem.Violation)`, as `Split` does (R322) |
| the six specs | `internal/api/register.go:1061-1096` | holds |
| the tables | `internal/store/migrations/11300_document.go:33-92`, `11301_document_comment.sql` | holds |
| approval through `doc.save` with `proposal` | `internal/doc/proposed.go:14` (`approve`) | holds: `doc.save` with `proposal` returns `approve`'s answer |
| a ticket is made by `ticket.create` alone | `internal/ticket/create.go:204` | holds: `doc.create` writes the ticket's, summary's and links' rows itself, as no exported function makes a ticket |

### What landed

- **`split.go`:** `Split` (ATX headings outside code; `doc_invalid` for text before the first heading, an empty heading, a section over 16 KB, over 64 sections, a text over 256 KB). Ids are kept for the same heading (a move; a split's first part), then for a renamed section of the same level between two kept ones; a new section takes the next id above every id any version used. `Diff` by section (added, removed, renamed, changed, moved) and by word, `[-removed-]{+added+}`. `Names`: ticket and decision keys anywhere, and in a code span a file, an operation or a workflow state. Both answer `doc_invalid` violations when the sections do not fit the text.
- **`store.go`:** the document's row, insert-only versions (`body_hash` sha256), and `document_ref` rebuilt on every save; a name keeps its `seen_seq` when its section's text did not change. A key of an arc is kind `arc`; a state no workflow has is dropped.
- **`core.go`:** `doc.create` (a person or an agent; an agent is the document's agent; `about` as relates-to links; `doc.created`, `doc.saved`), `doc.save` (a person on the web; an agent without `proposal` refused `human_only`), `doc.restore` (the version named copied whole, ids included, `restore_of`), `doc.read` (outline fitted to 4 KB by cutting headings; a section with 10 open comments and its names with states, fitted to 24 KB), `doc.list` (50 rows or 16 KB a page), `doc.history` (50 a page; `from` and `to` give the diff).
- **Needs updating** is not built here: `StaleSections` in `core.go` is the hook B1c2 sets from `stale.go`. While it is nil, `needs=updating` answers 500 not built, and the outline's and the list's flags are absent.

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestSectionIdsKept` · `doc_section_ids` | keep | guard-check: fails with the guard off (engine none, a pure test); mutant below |
| `TestRestoreKeepsVersions` · `doc_versions_chain` | keep | guard-check, both engines: "the restore answered version 4, want 8" |
| `TestAgentSaveRefused` · `doc_human_save` | keep | guard-check, both engines: "doc.save: 200 … want a problem document" |
| `TestDocSizes` (outline of 64 sections, a 16 KB section, a list page of 54 documents, 50 versions of 20 KB, `doc.saved`) | keep | none recorded |
| `TestSplitRefuses`, `TestDiffAndNames`, `TestDiffAndNamesSayParseFailed` | keep | none recorded: written with the code |

**Mutants,** each restored and compared with `cmp`: the heading match dropped from `assign`, killed by `TestSectionIdsKept` ("a move: ids "h2 h4 h3""); the human check skipped in `doc.save`, killed by `TestAgentSaveRefused` on both engines. A third, the restore copying the current text, did not build and was not rerun; `doc_versions_chain`'s guard-check stands for it.

### Checks

`gofmt -l .`: 0 files. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. Both engines: `internal/doc` ok (14 tests); `TestImportGraph`, `TestDocRefHookRequired` ok. `guard-check.sh ./internal/doc`: 5 cases as expected.

### Findings

| # | Finding | Verdict |
|---|---|---|
| 1 | `World.Check` fails on a document's ticket: "a ticket without exactly one ticket.created" and "a ticket row that its events do not rebuild". `doc.create` emits `doc.created` and `doc.saved`, as its spec declares, and no `ticket.created` | R324: `doc.create` records `ticket.created` and the links' `link.added`; landed in the B1b fold, below |
| 2 | Names read a key's kind and a state's existence at save; a later change of type or workflow shows at the next save | R324: accepted; recorded in the B1b fold |
| 3 | `doc.list`'s `q` matches a heading through `document_version.sections`' JSON with `LIKE`, which a word in the JSON's keys also matches | R324: `q` matches the title and the text; landed in the B1b fold |

### Commits

| Commit | What |
|---|---|
| `0b2db2a1` | `Split`, `Diff`, `Names`, the store and the six operations, with their tests and guard cases |
| (this record) | The B1b section |

### B1b fold (R324)

**Premise rechecks.** `internal/doc/core.go:144` (before the fold): `doc.create` recorded `doc.created` first and wrote the ticket's, summary's and links' rows with its seq: holds. `internal/ticket/check.go:26-35` wants one `ticket.created` per ticket and rebuilds each row from the ticket events, its `updated_seq` the last event naming it (`lastNaming`, `:386`): holds. `internal/link/check.go:29-32` wants one `link.added` per link, its `created_seq` that event's seq: holds. `internal/app/importgraph_test.go:103` lets `doc` import `ticket`, never `link`: holds, so `doc` writes `link.added`'s type and payload itself. `core.go:475` matched `q` against `v.sections`: holds. No test called `w.Check`; there was no exclusion to remove, only calls to add.

**What landed.**
- `doc.create` records `ticket.created` (type design, `ticket.create`'s payload: key, number, title, type, priority, state, empty labels, assignees and fields, no summary fields; version 1), then a `link.added` per `about` entry (ticket, kind `relates-to`, target; both tickets in `ticket_ids`; addressed to the target's assignees; the link's `created_seq` is its seq, and the target's `updated_seq` moves to it), then `doc.created` and `doc.saved`. `ticket.created` carries no links, so each link has its own event. Every `doc.saved` names the ticket, so it moves the ticket's `updated_seq` (`ticket.Touch`). `register.go`'s `doc.create` events, `api_test.go`'s row, A2's row and the reference's row say so; `api/openapi.json` regenerated.
- `doc.list`'s `q` matches the title and the text, never the stored sections' JSON. `DocListIn`'s `q`, `doc.list`'s summary, A2's row and the reference's row say "title or text"; both API files regenerated.
- **A document's state and its keys' kinds are read at save time,** accepted (R324): a later change to the workflow or the types shows on the next save.
- `World.Check` runs at the end of every document test: `TestRestoreKeepsVersions`, `TestAgentSaveRefused`, `TestDocSizes` and `TestListQ`, on both engines.

**Tests.**

| Test | Grade | Red run |
|---|---|---|
| `TestRestoreKeepsVersions`, now with `w.Check` | keep | both engines, before the change: "a ticket without exactly one ticket.created: 1 found"; "a ticket row that its events do not rebuild: … no events rebuild it" |
| `TestListQ` (new): `q=heading` and `q=start` find nothing; `q=guest` (title) and `q=account` (text) find the document; `w.Check` over a document `about` a ticket | keep | both engines, before the change: "q=heading finds 1 documents, want 0", "q=start finds 1", "q=account finds 0 documents, want 1"; "a link without exactly one link.added: 1 found"; "a link row that its events do not rebuild" |
| `TestAgentSaveRefused`, `TestDocSizes`, now with `w.Check` | keep | the same two ticket checks fail without the change; green with it |

**Mutants,** each applied with `sed`, restored from a copy and proved with `cmp`; each killed, on both engines for the database tests:

| Mutant | Killer | Failure |
|---|---|---|
| `doc.restore` copies the current version, not the one named | `TestRestoreKeepsVersions` | "version 8's text "# Intro\nVersion 7.\n", want version 4's" |
| `doc.list` drops the 16 KB page budget | `TestDocSizes` | "a page of doc.list is 20696 bytes with 50 rows … want at most 16 KB" |
| `Split` accepts text before the first heading | `TestSplitRefuses` | "a heading missing: Split accepted it" |
| `Diff` calls a renamed section changed | `TestDiffAndNames` | "changes map[h1:changed h2:changed h3:added]" |
| `Names` drops decision keys | `TestDiffAndNames` | "names "h3:ticket:PA-40 h3:operation:doc.save …", want "h3:ticket:PA-40 h3:decision:PA-D7 …"" |
| `doc.create` leaves the linked ticket's `updated_seq` | `TestListQ` | "a ticket row that its events do not rebuild: … updated_seq is 1, its events say 3" |

**Checks.** `gofmt -l .`: 0 files. `go build ./...`, `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. Both engines: `internal/doc` (9 tests), `internal/ticket`, `internal/check`, `internal/apitest`, `internal/api`, `internal/httpapi` ok; `TestImportGraph` and `TestDocRefHookRequired` (both engines) ok. `guard-check.sh ./internal/doc`, both engines: 5 cases, every case as expected.

**Found.** `doc.import`'s spec (A2's row, the reference's) records `doc.created` and `doc.saved` per version and no `ticket.created`; R324's rule applies to it too when it is built.

**Commits.**

| Commit | What |
|---|---|
| `5d731c43` | `doc.create` records `ticket.created` and `link.added`; `doc.saved` moves the ticket's `updated_seq`; `q` matches title and text; `w.Check` in every document test; specs and API files |
| (this record) | The B1b fold section |

### B1b review

**Verdict:** merge. One small item applied (finding 1); findings 2 to 5 are design items for the coordinator, none blocking.

**Direction.** It fits. P2: one text per version, the ids in `document_version.sections`, the text plain markdown. P3: `rebuildRefs` reads the names on every save, and `document_ref` can be rebuilt from the current version. P4: `Diff` by section, then by word inside one. R201: an agent's `doc.create` makes it the document's agent (`TestAgentSaveRefused`), and its `doc.save` without `proposal` is refused `human_only` (`RequireHuman` takes a person's web session only); `doc.restore` is `web` alone in its spec.

**Reconciled, not rerun.** The lane's guard-check (5 cases, both engines), its mutants and its red runs stand. Its "14 tests" counts PASS lines, and the fold's "9 tests" counts top-level tests: the same suite.

**Findings**

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | A text whose 64 sections each name the same 512 tickets (223 KB) made `doc.create` answer 500 on SQLite: `tickets()` sent one SQL variable per mention, 32,769, over SQLite's 32,766 | medium | Applied: each number is asked once. Only keys with the workspace's prefix reach the list, and a 256 KB text holds about 30,000 distinct ones with a two-letter key, so it holds, narrowly. `TestDocManyNames`, red on SQLite before |
| 2 | `doc.read` of a section isn't held to 24 KB when its text escapes: a 16 KB section of `"` reads 32,865 bytes. The budget cuts comments and names, never the text, and `TestDocSizes` measures plain words | low | Coordinator: is A3's 24 KB the JSON reply or 16 KB of raw text? |
| 3 | A trimmed section reply doesn't say so for names: a section naming 1,942 decisions returns 167, with no count of the rest. Comments show their total in `section.open_comments` | medium | Fold: a `names_more` count in `DocReadOut` (`internal/api/document.go`, gen-api, the reference's row) |
| 4 | `doc.history`'s diff has no budget: two 245 KB versions rewritten whole give a 491,741-byte reply. A3 lists none | low | Coordinator: a budget, cut by section with a count, or one section at a time |
| 5 | A section removed and another added at the same place, at the same level, between two kept ones, is a rename: the new one keeps the old id, so the old section's comments and names would sit on it. The design pages (`doc-history.html`, `doc-proposal.html`) draw sections changed, added and unchanged, never renamed or moved, so they don't settle it | low | Coordinator (with B1c1's comments): a rename only when the text is close, or accept |
| 6 | `doc.list` budgets a row before its arcs are added, so 50 rows about 20 arcs each can pass 16 KB; the outline's heading cut stops at 8 characters, so 64 rows with comment counts or update flags can pass 4 KB (measured today at 3,789 bytes with 64 long headings, 20 tickets and 20 decisions) | low | Inferred from the code, not measured; with B1c1 and B1c2, which add the counts and flags |

**Brief items.**
- **Section ids.** Kept across a rename, a move and a split's first part; never reused after a removal or after a restore then a new section (`TestSectionIdsNeverReused`, through `doc.save` and `doc.restore`). `FuzzSplitDiff` (seeds: headings in fenced and tilde code, an unclosed fence, setext, HTML and comments, indented code, CRLF, closing #s, seven #s, 64 headings at the outline's budget, names in code spans): sections tile the text with unique ids, a new id is above every earlier one, and `Diff` and `Names` answer without a violation. Setext headings and headings inside HTML blocks are not sections, by design.
- **Events and rebuild (R324).** The ticket, its summary and each `about` link come from `ticket.created` and `link.added`, and `World.Check`'s ticket and link groups check them in every document test. `document`, `document_version` and `document_ref` are `internal/doc`'s own tables: `doc.saved` carries no text, so the replay can't rebuild them. B3a's `doc_versions_chain`, `doc_section_ids` and `doc_refs_match` will check them; no check reads them today.
- **Concurrency.** Writes in a workspace run one at a time under its lock, and `CheckVersion` compares `expected_version` with the current version read under it, so of two writes from one version the second is a 409 `version_conflict`. `UNIQUE (ticket_id, number)` and the insert-only triggers stand behind it. `TestDocSaveRace`: a save beside a save and beside a restore, three rounds each, on both engines.
- **Security.** `doc.read`, `doc.history` and `doc.list` in a workspace the caller isn't in are 404s, and another workspace's list never shows the document (`TestDocWorkspaceScope`). The read scope is the registry's (`Scope: registry.Read` on the three specs).

**Mutants,** each applied by exact replace, the whole `internal/doc` suite run on both engines, restored from a copy and proved with `cmp`:

| Mutant | Killer | Failure |
|---|---|---|
| `Split` ignores the ids earlier versions used (`assign(secs, prev, maxID(prev))`) | `TestSectionIdsKept`, `TestSectionIdsNeverReused` | "after a removal, ids "h1 h2 h3", want h1 h2 h4" |
| `doc.save` splits without the used ids (`splitFrom(text, prev, 0)`) | `TestSectionIdsNeverReused` (no lane test) | "version 3's ids "h1 h2 h3", want "h1 h2 h4"" |
| `doc.list` reads every workspace's documents | `TestDocWorkspaceScope` (no lane test) | "PB's doc.list shows [{Key:PB-1 Title:Secret plans …}]" |
| `doc.save`'s `expected_version` check dropped | `TestDocSaveRace` (no lane test) | "from version 1: answers 200 and 200" |
| `tickets()` asks a number per mention again | `TestDocManyNames` | "doc.create: 500 … too many SQL variables" (SQLite) |

**Tests added** (all keep): `TestSectionIdsNeverReused`, `TestDocWorkspaceScope`, `TestDocSaveRace` and `TestDocManyNames`, each red under its mutant above; `FuzzSplitDiff`, a property target with no mutant of its own.

**Checks** at `a063bbf0`, both engines, top-level tests passed (skipped): `internal/doc` 14 (0), `internal/ticket` 145 (1, `TestReadyAtScale`), `internal/check` 6 (0), `internal/apitest` 33 (0; one SQLite subtest of a PostgreSQL-only test), `internal/api` 21 (0), `internal/httpapi` 33 (0). `FuzzSplitDiff`, 60 seconds: 243,393 runs, 106 new inputs, no failure. `guard-check.sh ./internal/doc`: 5 cases as expected, 37 passed. `gofmt -l .`: 0 files. `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph` (64 packages) and `TestDocRefHookRequired` (both engines) ok.

**Follow-ups, not findings.** `doc.create` takes an empty text and makes a document with no section: intended? `doc.list` filters `needs=updating` after paging, so a page can be empty with a `next`: B1c2's when it sets `StaleSections`. `usedIDs` reads every version's sections on each save.

| Commit | What |
|---|---|
| `a063bbf0` | `tickets()` asks each number once; `TestSectionIdsNeverReused`, `TestDocWorkspaceScope`, `TestDocSaveRace`, `TestDocManyNames`; `FuzzSplitDiff` |
| (this record) | The B1b review section |

### B1b fold 2 (R326)

**Premise rechecks** (before the fold). `internal/doc/core.go:383-428`: `sectionParts` spent the 24 KB on comments and names and never cut `out.Text`: holds. `internal/doc/core.go:550-590`: `readHistory` returned every section's diff with no budget: holds (494,401 bytes for P4's shape). `internal/doc/split.go:101-150`: `assign` renamed by place and level alone, and `Split` had no previous text to compare bodies with: holds. `internal/api/document.go:94-107`: `DocReadOut` had no count of the names left out: holds (166 of 1,942 names, nothing more).

**What landed.**
- **A section's text is never cut.** `sectionParts`' comment, A3's row, the `text` field's doc, `doc.read`'s summary and the reference row say so: the text is whole, comments and names fill the rest of 24 KB, and JSON escaping can carry the reply past it.
- **doc.history's diff fits 32 KB.** Past it the diff is cut at a section, keeping at least one, with `truncated`, `sections_more` (the sections left out) and a `fix`. The fix names a new input, `section`: with `from` and `to`, one section's diff, by its id in either version (400 without `from` and `to`, 404 for an id in neither). A3 has the row; the summary, gen-api's two files and the reference row follow.
- **A rename keeps half its body.** `Split` takes the previous version's text: a heading changed at the same place, between two sections kept, keeps its id only when at least half its body's words (after the heading line, counted with repeats, in any order) are in the new body. Otherwise it is a section removed and one added, and `Diff` shows it so. A body with no words keeps its id on a heading change. A5's `Split` line names the new argument.
- **names_more.** `doc.read`'s section counts the names it left out; the budget reserves room for the field.

**Deviations.** `Split`'s fixed signature (A5) gains `prevText`: R326 needs the previous body, and no caller outside `internal/doc` exists in any wave 2 tree. `doc.history` gains `section`, so the fix names a read that exists. The four items are one commit, since they share `core.go` and one test file.

**Tests** (all keep). Red runs on `1108fa08` with the new API fields only:

| Test | Red |
|---|---|
| `TestDocHistoryBudget` (P4's shape: 60 sections, 245 KB, rewritten whole) | "494401 bytes, truncated false, 60 sections and 0 more" |
| `TestDocNamesMore` (P3's shape) | "a section naming 1942 decisions gives 166 names and names_more 0" |
| `TestSectionRenameNeedsBody` (a delete and an add between two kept sections; a rename with its body mostly kept) | "ids "h1 h2 h3", want h1 h4 h3", "map[h2:renamed]"; the rename half passes before and after, as it should |
| `TestSectionIdsKept`, a delete-and-add case | Red under the second mutant |
| `TestDocSectionTextWhole` (P2's shape: 16 KB of quotes reads whole) | None: the text was never cut. A guard for R326's first point |

**Mutants,** each applied by exact replace, the whole `internal/doc` suite run on both engines, restored and proved with `cmp`:

| Mutant | Killer | Failure |
|---|---|---|
| The history cut removed | `TestDocHistoryBudget` | "494401 bytes, truncated false" |
| A rename by place and level again, any body | `TestSectionRenameNeedsBody`, `TestSectionIdsKept` | "a delete and an add: ids "h1 h2 h3", want "h1 h4 h3"" |
| `names_more` always 0 | `TestDocNamesMore` | "1942 decisions gives 166 names and names_more 0" |

**Checks** at `f8571525`, both engines, top-level tests passed (skipped): `internal/doc` 18 (0), `internal/api` 21 (0), `internal/httpapi` 33 (0). `FuzzSplitDiff`, 60 seconds: 2,243,880 runs, 720 new inputs, no failure. `guard-check.sh ./internal/doc`: 5 cases as expected, 49 passed. `gofmt -l .`: 0 files. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: 64 packages, ok.

**Not here.** R326's fifth point, re-measuring `doc.list`'s page and the outline, is B1c1's and B1c2's.

| Commit | What |
|---|---|
| `f8571525` | R326's four points: the text never cut, the diff's 32 KB and `section`, the half-the-words rename, `names_more`; gen-api, A3, A5 and the reference rows; four tests and a case |
| (this record) | The B1b fold 2 section |

## B1b2. Proposed edits

**State (2026-11-08):** built in one lane, from `design-docs-build` at `9b74d8bf`, then folded for R330 (the B1b2 fold, below), which builds `edited` and settles the six items; reviewed (the B1b2 review, below), which applies R334's two items and two of its own, and leaves two findings to the coordinator.

### Premise rechecks

| Plan's or brief's claim | Where | State |
|---|---|---|
| `proposed.go` holds `doc.propose`'s stub and `approve`, which `doc.save` runs with `proposal` | `internal/doc/proposed.go:11-16`; `core.go:194-222` | holds: `saveDoc` skips `RequireHuman` and the version check when `proposal` is set, and calls `approve(c, in)` from Apply, without its target, so `approve` loads it again |
| the approval table and the hook decide who approves | `internal/proposal/hook.go:62-207`, `table.go:60` | holds: the floor (`arcs_permission_required`, `needed: approve`), `own_proposal`, `request_closed`, "proposer gone" and the body's hash all run at stage 7, before Apply; `c.Proposal()` (`internal/core/proposal.go:119`) gives Apply the key and the proposer |
| `edited`: a person's edit of the proposal is the one exception to `proposal_mismatch` (R201) | `hook.go:172`; `internal/api/document.go:138` | drifted: the hook refuses every body whose hash differs, and `ProposalBody` leaves `edited` out of the hash, so an edited approval is 422 `proposal_mismatch` before `approve` runs. Both files are outside B1b2. Not built |
| the approval reuses the store's `saveVersion`, so the version names the proposer and the approver | `internal/doc/store.go:235, 307-363` | drifted: `saveVersion` writes `saved_by` as the caller and never `approved_by`, `approver_session_id` or `proposal_id`, `newVersion` has no field for them, and versions are insert-only (11300). `proposed.go`'s `saveApproved` writes the version itself, with `store.go`'s helpers |
| `doc.propose` writes a proposal | `internal/proposal/create.go:229-262` | drifted: `internal/proposal` exports no way to write one. `writeProposal` writes the row and `proposal.created` as `proposal.create` does, with the package's exported names; the replay check (`check.go:197`) rebuilds it |
| `doc.propose` closes the asks it answers | `internal/doc/stale.go:23` | drifted: `closeAsks` answers not built, so calling it would fail every proposal until B1c2. Not called |
| `doc_agent_approve` guards the agent's approval | appendix A6 | drifted: the floor is the hook's, under `approval_table` and `proposal_floor`, and `proposed.go` has no check of its own to guard. No new guard; the test is listed under those two |
| `doc_agent_check` guards `TestDocAgentChecks` and B1c1's `TestDocCommentChecked` | appendix A6; `internal/guard/guard.go:47` | holds, with a hazard: a guard declared twice panics. B1b2 declares it in `proposed.go` (`guardAgentCheck`); B1c1 must use that one |
| an agent check refused under `agent_checks: refuse` | `internal/api/register.go:1082-1087` | drifted: `doc.propose`'s spec does not declare `ask_as_question`, so the refusal answers 500. Not tested; the record keeps it |

### What landed

- **`doc.propose`** (an agent with write): the version read must be the current one, else 409 `doc_changed`, naming the sections it changes that were saved since. The text splits into sections (`doc_invalid`), changes at least one, and `sections` names exactly the ones it changes (`doc_invalid` with the list). The proposal stores `doc.save`'s body as its approval sends it, `{expected_version: read, text}`, hashed with `core.ProposalHash`; the reason is checked and becomes the version's note. A person's web session is refused by the spec's credentials (403 `access_required`) before the handler's `human_only`.
- **The approval** (`doc.save` with `proposal`): after the hook, a document saved since the version read gives 409 `doc_changed` when a section the proposal changes was saved meanwhile, else 409 `version_conflict`, and the proposal stays pending. Otherwise the next version is the text as proposed, saved by the proposer, approved by the approver from its session, naming the proposal by key; `doc.saved` carries `approved_by` and `approver_session_id`, and core adds `proposal` and `proposed_by`.
- **Agent checks (R316 E, R319):** an agent's reason is checked as an entry's note is (`ticket.AskWarning`, `AgentChecked`), recorded in `agent_check` as object `doc_proposal` with the document's ticket. A document's text is not checked. An approving agent sends the body as proposed, so it writes no note of its own to check.
- **R325's helper:** `internal/proposal/doctable_test.go`'s `docProposal` proposes with `doc.propose`; `TestDocProposalWithdraw` ends with `w.Check`, so the replay check runs on a real doc.save proposal.

### Tests

| Test · guard | Grade | Red run |
|---|---|---|
| `TestAgentApprovesDocEdit` · `approval_table`, `proposal_floor` | keep | on the base: `doc.propose` 500 not built; guard-check, each guard off, both engines |
| `TestApprovalRecordsSession` · `doc_approval_session` | keep | on the base: the same 500; guard off: "version 3: By:lead ApprovedBy: ApproverSessionID:" |
| `TestDocProposalMismatch` · `proposal_mismatch` | keep | on the base: the same 500; guard off: another body's approval answers 200 |
| `TestDocAgentChecks` · `doc_agent_check` | keep | on the base: the same 500; guard off: "agent_check rows for PA-P1's reason: 0, want 1" |
| `TestDocChangedRefused` | keep | on the base: the same 500; mutants 2, 4 and 6 |
| `TestDocProposalApprovers`, `TestOwnProposalRefused`, `TestDocProposalWithdraw` (the moved helper) | keep | guard off (SQLite): `approval_table` 403 `human_only`; `own_proposal` 422 `proposal_mismatch`; `doc_proposal_write` "reads proposer gone" |

**Mutants** (SQLite, the five tests above, each restored and proved with `cmp`): the version's author the approver, killed by `TestApprovalRecordsSession`; the overlap check off, so every moved approval is `version_conflict`, killed by `TestDocChangedRefused`; the agent check recorded as `doc_comment`, killed by `TestDocAgentChecks`; `sections` unchecked, killed by `TestDocChangedRefused`; the reason not the note, killed by `TestApprovalRecordsSession`; a proposal on any version, killed by `TestDocChangedRefused`.

### Checks

`gofmt -l .`: 0 files. `go build ./...`, `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. Both engines: `internal/doc`, `internal/proposal`, `internal/app` (`TestImportGraph`), `internal/api`, `internal/apitest` and `internal/needs` ok. `guard-check.sh ./internal/doc`, both engines: 15 cases, every one as expected; every test passed, 64, none skipped.

### For the coordinator

1. `edited` needs the hook to accept a person's web approval of `doc.save` with `edited` whatever the body (`internal/proposal/hook.go`), or core to hash it differently: B1a2's or a ruling's.
2. `newVersion` could carry the author, approver, session and proposal, so `saveApproved` folds into `saveVersion` (`store.go`, B1b's).
3. `doc.propose`'s spec declares `ask_as_question`, and `doc.comment`'s will too (`register.go`, gen-api, the reference row); until then `agent_checks: refuse` answers 500.
4. `closeAsks` becomes a hook B1c2 sets, as `StaleSections` is, so `doc.propose` can call it before B1c2 merges.
5. B1c1 uses `guardAgentCheck` rather than declaring `doc_agent_check` again.
6. `DocAck` and `DocProposeOut` have no warnings, so a kept agent check is recorded but not told to the agent.

### Commits

| Commit | What |
|---|---|
| `e4daf651` | `doc.propose`, the approval, agent checks on a reason; the helper moved to `doc.propose`; five tests and their guard cases |
| (this record) | The B1b2 section |

### B1b2 fold (R330)

**Premise rechecks** (at `9c0107af`). `internal/proposal/hook.go:172` compared every approval's hash with the proposal's, and `Consume` sees the hash alone, not the input: holds. `internal/api/document.go:136-140`: `ProposalBody` left `edited` out, so an edited body was a plain mismatch: holds. `internal/doc/store.go:235, 307-363`: `newVersion` had no author, approver, session or proposal, and `saveVersion` wrote `saved_by` as the caller: holds. `proposed.go:316-377`: `saveApproved` copied `saveVersion`, and wrote the approver's session for a person too: holds. `proposed.go:169-178`: `checkAgent` dropped the warnings `AgentChecked` kept: holds. `register.go:1087`: `doc.propose` did not declare `ask_as_question`: holds, but the refusal already answered 422 rather than the 500 the B1b2 section says. `stale.go:21`: `closeAsks` answers not built, uncalled: holds. Appendix A6 and the plan's row named `doc_agent_approve`: holds.

**What landed.**
- **Edit before approving.** `DocSaveIn.ProposalBody` hashes an approval sent with `edited` as `{"edited": true}` alone, with the path. The hook, for a proposal of `doc.save` only, takes a hash equal to that one (`core.ProposalHash` of the same path) as an edited approval. A person's web session passes the body check; any other approver gets 422 `proposal_mismatch`, "an agent's approval sends the body exactly as proposed". A redacted proposal is refused as before, edited or not. `approve` then saves the person's text against the version they read. `proposal.approved` carries `edited: true`, through a new `Edited` field on `core.ProposalRef`.
- **One version writer.** `newVersion` gains `Author`, `Approver`, `Session` and `Proposal`. `saveVersion` writes them, with `doc.saved`'s `approved_by` and `approver_session_id` (both omitted when empty). `saveApproved` and its payload type are gone. With `doc_approval_session` off, `approve` leaves the four fields empty.
- **What an approval records.** An agent approver's version records its session; a person's records the person and no session id.
- **Warnings.** `DocAck` and `DocProposeOut` carry `warnings` in `entry.append`'s shape, and `doc.propose` returns the kept `ask_as_question`. `doc.save` checks no agent words today: an agent's approval must hash to the proposal, which stores no note. `doc.propose` declares `ask_as_question`. gen-api, the two reference rows and `DocSaveBody.edited`'s doc follow.
- **The asks hook.** `doc.CloseAsks` is nil until set; `doc.propose` calls it, when set, with the document's ticket and the proposal's sections, after the proposal is written. It lives in `proposed.go`, since `stale.go` is B1c2's, and `stale.go`'s `closeAsks` stub is untouched for B1c2 to set it from.
- **A6.** `TestAgentApprovesDocEdit` sits under `approval_table` and `proposal_floor`, in A6 and the plan's B1b2 row. A6's `proposal_mismatch` row adds `TestDocEditedApproval`.

**Deviations.** `internal/core/proposal.go` gains `ProposalRef.Edited`: the hook's `Approved` receives only the `ProposalRef`, and R330 grants `hook.go` and `DocSaveIn` alone. The other routes were a migration adding a column to `proposal`, or reading `doc.saved`'s payload back from the hook.

**Tests.** Red runs on `9c0107af`, with the new fields and `CloseAsks` declared but unused, on both engines:

| Test · guard | Grade | Red |
|---|---|---|
| `TestDocEditedApproval` · `proposal_mismatch` (new) | keep | lead's edited approval: "doc.save: 422 proposal_mismatch" |
| `TestApprovalRecordsSession` · `doc_approval_session` (lead's row: no session) | keep | "version 3: … ApprovedBy:lead ApproverSessionID:s_01…" |
| `TestDocAgentChecks` · `doc_agent_check` (warnings; `agent_checks: refuse`) | keep | "doc.propose's warnings: [], want ask_as_question on reason" |
| `TestProposeClosesAsks` (new) | keep | "the asks hook was called with [], want once with the document's ticket and h2" |
| `TestDocProposalMismatch` · `proposal_mismatch` (an exact approval records no `edited`) | keep | green before and after: the exact approval is unchanged |

**Mutants** (SQLite, each restored and proved with `cmp`):

| Mutant | Killer | Failure |
|---|---|---|
| `edited` accepted from an agent | `TestDocEditedApproval` | "doc.save: 200 …, want a problem document" |
| `edited`'s exception applied to `focus.change` (a person's focus approval taken as edited) | `TestAgentProposesFocus` (`internal/proposal`) | "focus.change: 200 …, want a problem document" |
| A person's approval recording a session | `TestApprovalRecordsSession`, `TestDocEditedApproval` | "version 3: … ApprovedBy:lead ApproverSessionID:s_01…" |

The literal form of the second mutant, dropping the hook's `doc.save` test, survives, as it must: a `focus.change` approval's path and body never hash to `doc.save`'s edited body, so it is equivalent.

**Checks** at `00453f0c`, both engines: `internal/doc`, `internal/proposal`, `internal/api`, `internal/httpapi` and `internal/apitest` ok (24, 55, 21, 33 and 33 top-level tests). `guard-check.sh ./internal/doc ./internal/proposal`: 99 cases, every one as expected. Two of them, `code_reissued`'s on `TestCollectAfterReissue`, fail first on a 500; they are outside this fold's files. `gofmt -l`: 0 files. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok.

| Commit | What |
|---|---|
| `00453f0c` | R330: `edited` in `DocSaveIn`'s hash and the hook, `ProposalRef.Edited`; one version writer; an agent's session alone; warnings and `ask_as_question`; `CloseAsks`; A6, the plan's row, gen-api and the reference rows; two tests new, three changed |
| (this record) | The B1b2 fold section |

### B1b2 review

**Direction: fits.** `doc.propose` is an agent's, with write, on the current version, naming the sections its text changes. The approval is `doc.save` with `proposal`: exact for an agent at the arcs permission's edit and approve, exact or `edited` for a person on the web. A document saved since gives `doc_changed` or `version_conflict`, and the proposal stays pending. The version names the proposer as its author, the approver, an agent approver's session and the proposal. That is R201's approval and Edit before approving, R316 D and E, R319, R325, R330 and the appendix's ruling 10.

**Findings.**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | R334 | `edited: true` without `proposal` was a plain save, the flag dropped | applied at `34fb93db`: `doc.save`'s Load answers 400 `validation_failed` on `edited`, "edited goes with a proposal". `TestDocProposalMismatch`, red: "doc.save: 200 … version 3" |
| 2 | R334 | `DocSaveBody.note`, A2's and A6's rows and the plan's scope and B1b2 rows said an agent's save note is checked | applied at `8b064f7c`: an approval without a note takes the proposal's reason, which `doc.propose` checks. `edited`'s doc and the reference row say it goes with `proposal`. gen-api; drift none |
| 3 | medium | An approval refused `doc_changed` told the approver to "propose the edit anew with doc.propose": a person cannot, and an approving agent is not the proposer | applied at `6efc5be3`: "Deny PA-Pn, and the proposer proposes again against version N; or, as a person on the web, edit it before approving on version N", as `version_conflict`'s approval fix says. `TestDocChangedRefused`, red on the old fix |
| 4 | low | No test held two pending proposals of one document, so an edited approval taken for another proposal of the document survived | applied at `014598c4`: `TestDocEditedApproval` makes a second proposal first; it stays pending, and the version names the one approved |
| 5 | medium, for the coordinator | `doc.history` cannot tell an approval with edits. `DocVersionRow` has `by`, `approved_by` and `proposal`, `proposal.get` reads `approved` either way, and only `proposal.approved`'s payload says `edited`. The history page as drawn shows "approved by" alone, so nothing drawn is lost, but the editor's text reads under the proposer's name. "Approved with edits by …" needs `edited` on the version row: a `document_version` column, or `doc.history` reading `proposal.approved` | a design item, for B2b or a fold |
| 6 | low, for the coordinator | A person's edited approval with a stale `expected_version`, where none of the proposal's sections moved, gets `version_conflict` in core's approval words, "PA-Pn was made against version N … Deny it, and the proposer proposes again", though the person made that edit and should read again | not applied: core's `CheckVersion` (`internal/core/cmd.go`) |

**The questions.**
- **No agent approves its own proposal.** `Consume` runs the floor, `own_proposal`, the operation, open, proposer gone, the path's parameters, then the body's hash and `edited`, then the approver's kind. `own_proposal` compares the proposal's actor with the approver's, so every session of the proposer is refused, a second one included (`TestOwnProposalRefused`), before `edited` is looked at. Another agent's `edited` is 422 `proposal_mismatch` (`TestDocEditedApproval`).
- **What binds an edited approval.** The document, by the path: the parameters check, and the marker hashed with the proposal's own `ws` and `doc`. The proposal, by the key the request names, which must be pending. The marker is the same for every edited approval of a document, so a replay is the same request, answered from its idempotency row or refused `request_closed`, or a new approval naming another proposal, which the person may approve anyway. Core's idempotency hash covers the whole body, so a reused key naming another proposal is not served the first answer.
- **The marker.** A stored `doc.save` body is always `{expected_version, text}` (`text` has no omitempty, and `doc.propose` alone writes `doc.save` proposals, R325), so its canonical JSON is never `{"edited": true}`. An edited approval is not held to the proposal's `expected_version`: `approve` checks the person's own against the document, as ruling 10 has it. An exact approval still hashes the proposal's.
- **`doc_changed` and `version_conflict`** both leave the proposal pending (`TestDocChangedRefused`), and both now tell the approver what to do (finding 3).
- **`core.ProposalRef.Edited`** (R334): core's `stampProposal` reads `Key` and `ProposedBy` alone, the test hooks in `internal/core` and `internal/identity` build the struct by field name, and only `hook.Approved` reads `Edited`.

**Mutants** (SQLite, each restored and proved with `cmp`):

| Mutant | Killer | Failure |
|---|---|---|
| An edited approval consumed for another pending proposal of the same document | `TestDocEditedApproval`, with finding 4's pin (on the fold's test it survived) | "PA-P1 is approved after lead's edited approval of PA-P2, want pending" |
| The approver's session recorded for a person | `TestApprovalRecordsSession`, `TestDocEditedApproval` | "version 3: … ApprovedBy:lead ApproverSessionID:s_01…" |
| `doc.propose` accepting a stale `read` | `TestDocChangedRefused` | "doc.propose: 422 doc_invalid", where 409 `doc_changed` is due |

**Checks** at `8b064f7c` (`9870bab4` after it changes whitespace alone), both engines: `internal/doc` 24, `internal/proposal` 55, `internal/core` 65, `internal/api` 21, `internal/httpapi` 33 and `internal/apitest` 33 top-level tests, every one passed, matching each package's declared tests and the fold's counts; apitest's one skipped subtest is SQLite's, which has no roles. `guard-check.sh ./internal/doc ./internal/proposal`: 99 cases, every one as expected; `code_reissued`'s two on `TestCollectAfterReissue` still fail first on a 500, outside this package's files. `gofmt -l`: 0 files. `go build ./...`, `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok.

| Commit | What |
|---|---|
| `34fb93db` | R334: `edited` without `proposal` is 400 `validation_failed` |
| `6efc5be3` | `doc_changed` tells the approver to deny, or to edit before approving |
| `014598c4` | An edited approval closes only the proposal it names: the two-proposal pin |
| `8b064f7c` | R334: the note's docs; `edited` and `doc_changed` in the reference row; gen-api |
| `9870bab4` | gofmt of the edited-approval test |
| (this record) | The B1b2 review section |

## B1c1. Comments

Two lanes: the first built the operations and FYI's reading; the second took R329's rulings, the guards, redaction and the re-measure.

### Premise rechecks
- `internal/doc/comments.go` held five stubs, bound in `handlers.go:33-37` (doc.prefs a bookkeeping read): holds.
- `internal/api/register.go:1097-1113`: doc.comment declared only `doc_section_unknown`, while `ticket.AgentChecked` (`internal/ticket/ask.go:227`) answers `ask_as_question` under `agent_checks: refuse`: drifted; one Errors entry added (R329 accepts it), and `doc.comment_reopened` joins its events for R329's reopening reply.
- `internal/api/document.go:243`: DocCommentOut had no `warnings`: drifted; added (R329).
- `internal/doc/store.go:291`: link.added carries keys only (ticket, kind, target), never the title; ticket.created (`core.go:157`) and doc.created (`core.go:181`) carry it, both with object_id the ticket's id: holds, the brief's "keys that link.added carries" read as no title there.
- `internal/redact/occur.go:154`: eventRows had no case for `document` or `document_comment`; `locate.go`'s default case gave a version only its own id, while doc.saved names the ticket: drifted, both fixed.
- `internal/app/importgraph_test.go:103`: doc may import ticket, attach and proposal only, so the unknown_mention warning is built in doc, in entry's words; needs reads mentions as SQL: holds.
- `guard.Declare` panics on a duplicate (`internal/guard/guard.go:47`): the comment guard is `doc_comment_agent_check` (R329).

### What landed
- doc.comment, resolve, reopen, doc.agent.set and doc.prefs. An agent's comment is checked as an entry is: kept with `ask_as_question` in agent_check and in the answer's `warnings`, or refused 422 under `agent_checks: refuse`. `@handles` naming members are recorded in document_comment_mention, address the event and reach FYI (read with doc.read); one naming no member is `unknown_mention` in `warnings`.
- A reply to a resolved thread reopens it: doc.comment_reopened beside doc.commented. doc.agent.set naming the agent the document has records nothing and answers the event that named it.
- Redaction: the target enum takes document_version, document_comment and document_ask. A version's and an ask's carriers include the document's events; eventRows maps a document's events to its ticket and versions and a comment's to its row. A version whose text is the marker (its hash no longer the stored body_hash) reads with the first section holding the marker and the rest empty, so doc.read, history and names still fit.
- R326's re-measure: doc.list reads its rows, adds each row's arcs, then ends the page before the row that would pass 16 KB. fitOutline cuts 8 characters at a time to 8, then one at a time to the ellipsis alone: the outline of 64 sections with counts, a 195-character title and 20 arcs read 4,493 bytes at the old floor and 4,045 now.

### Tests (both engines)
| Test | What | Red run |
|---|---|---|
| TestDocCommentChecked | kept with warnings, agent_check row, a person unchecked, refused under refuse | guard off: `warns []`; mutant `Kind != KindAgent`: three failures |
| TestDocCommentMention | FYI row read with doc.read; own handle and stranger reach no one; unknown_mention | guard off: `warns []`; mutant `id == c.Actor.ID`: no FYI row |
| TestDocCommentThreads | reply joins its thread; resolve/reopen twice is request_closed; a reply reopens; agent.set no-op; prefs | mutant skipping the reopen: open count 1, one reopened event, 409; mutant always recording: two doc.agent_set |
| TestDocCommentSizes | outline within 4 KB with counts; 10 comments on a section; a 16 KB section's comments within 24 KB; doc.list within 16 KB with arcs | old floor: 4,493 bytes; rows measured without arcs: 18,595 bytes, no next page |
| TestRedactDocument | a quoting comment, the title, a version's text and note, a comment's body; then no table holds a word | no enum: 400; no eventRows case: no needs on doc.saved; no carrier: note's plan counts 0 events; the reader before its fix: doc.read 500 |

### Guards and mutants
`doc_comment_agent_check` and `doc_mention` are in `internal/doc/guardcases.txt` on both engines; guard-check: 9 cases, every case as expected. Eight mutants, each restored and proved with cmp: one per guard as above, the reopen and the no-op killed by TestDocCommentThreads, three in redaction (enum, eventRows, locate) killed by TestRedactDocument, and doc.list's measure killed by TestDocCommentSizes.

### Checks
gofmt none; go build and go vet ./... clean; check-api-drift none (174 operations); TestImportGraph ok. doc, needs, redact, api and httpapi on both engines: all pass (go test -json results, tests and engine subtests together: doc 61, needs 173 and 1 skip, redact 136, api 25, httpapi 79).

### Findings
- At the ellipsis alone the case above is 51 bytes under 4 KB; up to 20 decision names, two-digit counts on every section or B1c2's stale flags can still carry an outline past 4 KB. A3's outline budget for 64 sections needs a rule beyond the headings: for the coordinator.
- A plan's occurrences on a document's objects leave `ticket` empty: the row occurrence's ticket lookup knows no document_version or document object. Small; for a fix lane.
- B1c2 also changes doc.list's page loop (needs-updating flags) in `core.go`: the two meet at merge.

### Commits
| Commit | What |
|---|---|
| `caff8ec3` | doc.comment, resolve, reopen, doc.agent.set and doc.prefs; agent checks; mentions reach FYI |
| `17bc97a5` | R329: warnings, a reply reopens, the agent no-op, doc_comment_agent_check; gen-api, the reference rows and the guard cases |
| `719f483c` | Redaction of a document's version, comment and title end to end |
| `f0c6aa75` | R326: doc.list measures a row with its arcs; the outline's floor |
| `169057d7` | The B1c1 section |

### B1c1 review

**Verdict: merge,** with findings 1 and 2 for a fold lane; finding 1 lands before the design-documents build reaches main.

**Direction: fits** BAT-D47's storage, R316 E and F, R319 and R329's six points. A comment sits on a section of the current version with a quote; `reply_to` joins the thread's first comment on its section; a thread resolves and reopens once each, request_closed the second time, and a reply to a resolved thread reopens it. Agent checks read a comment's body only, never the document's text. An `@handle` naming a member is recorded, addresses doc.commented and reaches the named member's FYI, person or agent, through the same `checkRows` path as a note's. The gap is D47's remembered choice (finding 2).

#### Findings
| # | Severity | Finding | Tier | Route |
|---|---|---|---|---|
| 1 | Medium | Redaction leaves a document's names. A code span in a version's text (a path, a file name, an operation, a state) is stored in `document_ref.name`, which redaction never reaches: the table is exempt as derived and is rebuilt only on a save. doc.read's names and doc.refs still show the word. | VERIFIED: a probe adding `` `docs/<word>.md` `` to TestRedactDocument's saved text ends with the word in `document_ref.name` after the version's text is redacted (restored, cmp) | Fix lane: redacting a version's text or headings rebuilds or clears its document's refs, with the probe as the test |
| 2 | Medium | D47's remembered choice has no reader. doc.prefs writes `membership.doc_comments`, but no operation returns it (doc.prefs echoes the request; doc.read's head, member reads and session.start carry nothing), and B2a never touches `schema.d.ts`. | VERIFIED: grep finds the column written by doc.prefs alone | Coordinator: which read carries it (doc.read's head is the natural one), then a fold |
| 3 | Low | A proposal's stored body (a doc.save proposal holds the whole text) is registered (`proposal.body`, every string) and found by the plan's row scan, but no test pins the scan's proposal rows: mutant c passes TestRedactedProposal. doc.propose isn't built in this base. | Covered: INFERRED from the registration and the scan | Whoever merges after B1b2: TestRedactDocument proposes the text with doc.propose and requires the plan to list the proposal's body, ending with no table holding the word |
| 4 | Low | loadVersion reads every body_hash mismatch as a redaction. A corrupt version (its text changed outside redaction) answers 200 with its text whole in the first section and the rest empty, like a redacted one. Redaction takes whole fields only (locate.go refuses a span) and 11300's triggers admit only the marker whole, so the reader can require the marker and answer an internal error otherwise. | INFERRED from the code | Fix lane: the marker's prefix and bound as 11300's triggers hold them (doc does not import redact) |
| 5 | Note | fitOutline cuts 120 down by 8 to 8, then by 1 to 1, where every longer heading is the ellipsis alone. A one-character heading is never cut; a two-character heading grows a byte at the floor. At the floor the outline names no section; R333 gives B1c2 the drop order and `sections_more`. | INFERRED from a trace; TestDocCommentSizes measures the floor | B1c2, as R333 rules |

Security: doc.comment, resolve and reopen declare Access Writer, so a viewer reads comments and never writes them (VERIFIED, mutant a). Every load reads the path's workspace: loadDoc, the reply's and the thread's lookups by workspace and ticket, so no write reaches another workspace's document (INFERRED). Mentions resolve through the workspace's membership (VERIFIED, mutant b). doc.agent.set is web-only and takes an agent member of the workspace, through the same membership join (INFERRED). FYI rows read the comment's body and the ticket's title at read time, and the digest's docs line is counts; no stored digest or search copy exists, so redacting the comment and the title covers both (INFERRED).

#### Applied
| Commit | What | Red run |
|---|---|---|
| `999dce5d` | R333: `placeKey` names a document's ticket for its events and its versions', comments' and asks' rows; TestRedactDocument requires it of every occurrence on a document's objects | Before the change: two occurrences naming ticket "" |
| `7acc3622` | TestDocCommentMention mentions `@sam`, a member of PB only: unknown_mention, no mention recorded | Mutant b: three mentions recorded, `@sam` not warned |
| `89b8423c` | R333: the plan's B1c1 row and A6 name `doc_comment_agent_check` (A6 keeps one row, each guard beside its test); doc.prefs' comment | Text |

#### Mutants
| Mutant | Killer |
|---|---|
| a: doc.comment's Access is Viewer | TestRegistryDeclarations and TestOpenAPIMatchesCommit (internal/api); no doc test |
| b: `mentioned` reads handles without the workspace's membership | TestDocCommentMention, with `7acc3622` |
| c: the plan's row scan skips proposal rows | None: TestRedactedProposal and TestRedactDocument pass (finding 3) |

Each restored and proved with cmp.

#### Checks
doc 61, needs 173 and 1 skip, redact 136, api 25, httpapi 79 on both engines (go test -json, tests and engine subtests), as the lane's. guard-check ./internal/doc: 9 cases, every case as expected. gofmt none; go vet ./... clean; check-api-drift none (174 operations); TestImportGraph ok.

#### Commits
| Commit | What |
|---|---|
| `999dce5d` | R333: a plan's occurrences on a document's objects name its ticket |
| `7acc3622` | TestDocCommentMention: a member of another workspace only |
| `89b8423c` | R333: the plan's row and A6 name doc_comment_agent_check |
| (this record) | The B1c1 review |

### B1c1 fold

R335's first three points; its fourth, the proposal's stored body, waits for the merge after B1b2.

#### Premise rechecks
- `internal/doc/store.go:381`: `rebuildRefs` writes `document_ref` from one version's text, only on a save; `internal/redact/register.go:140` exempts the table as derived: holds. `document_ref` holds the current version's names alone (`11300_document.go:22`).
- The import graph (`internal/app/importgraph_test.go:91,103`) lets redact import neither doc nor doc redact: app is where they meet, through `internal/app/dochooks.go`. `redact.Observe` is not the way: its names join every plan's `observers` as copies outside Baton.
- `internal/api/document.go:107`: `DocReadOut` already answers `comments`, the section's comments: drifted from the ruling's field name, so the layout is `comment_layout` (for the coordinator).
- `internal/doc/comments.go:340`: doc.prefs stored `''` for beside, the same as never chosen: drifted from "absent when never set", so beside is now stored as `beside`, and the plan's column row says so.
- `internal/doc/store.go:123`: loadVersion read every body_hash mismatch as a redaction: holds (review finding 4). `11300_document.go:134,144`: the triggers admit a text only unchanged or `redacted by …` within 120 bytes, `api.RedactionMarkerMax`.

#### What landed
- redaction.apply records each `document_version` row it rewrites and, after its event, hands them to `doc.RebuildRedacted` (`redact.UseNamesRebuild`, set by app's doc hooks; a redaction rewriting a version with none set refuses). For each document whose current version was rewritten, the version is read through loadVersion and its names rebuilt by `rebuildRefs` at the redaction's seq; a name that survives keeps its seq. An earlier version's redaction leaves the names be, since they are the current version's.
- doc.read's head carries `comment_layout` (`beside` or `under`) from the reader's membership, with or without a section, absent when they never chose. gen-api, the reference rows for doc.read and doc.prefs, and the plan's column row follow.
- loadVersion reads a mismatch as redacted only when the text starts `redacted by ` within 120 bytes; any other is `500 internal`: "PA-1 version 1 is damaged: its text is neither the one saved nor a redaction's marker."

#### Tests (both engines)
| Test | What | Red run |
|---|---|---|
| TestRedactDocument | the saved text holds `` `docs/<word>.md` ``; after the redactions no table holds the word, `document_ref` included; the redacted version's first section reads the marker with no names | before the change: `Quillbornhaven is still in [document_ref.name]` |
| TestDocReadLayout | lead chose beside, pat under, kim never: each reads their own, with and without a section, kim's absent from the body | before the change: lead and pat read `""`, four failures |
| TestDocVersionDamaged | the text set to a marker in the database reads 200 with it; changed otherwise (the update trigger dropped) answers 500 internal naming PA-1 version 1 | before the change: 200, the changed text whole in the first section |

All three keep.

#### Mutants
| Mutant | Killer |
|---|---|
| a: the names' rebuild skipped | TestRedactDocument |
| b: the layout always absent | TestDocReadLayout |
| c: any mismatch read as redacted | TestDocVersionDamaged |

Each restored and proved with cmp; each package's whole suite run on SQLite, the killer the only failure.

#### Checks
doc 67, redact 136, api 25, httpapi 79 on both engines (go test -json, tests and engine subtests). guard-check ./internal/doc: 9 cases, every case as expected. gofmt none; go build and go vet ./... clean; check-api-drift none (174 operations); TestImportGraph ok.

#### Commits
| Commit | What |
|---|---|
| `65580757` | R335 1 to 3: redaction rebuilds a document's names; doc.read's `comment_layout`; a damaged version answers 500 |
| (this record) | The B1c1 fold |

## Wave 3 merge, part 1

B1c1 (comments, with its review and fold) merged onto design-docs-build, which held B1b2 (proposed edits, with its fold and review).

### Conflicts and how each was resolved
| File | Resolution |
|---|---|
| `internal/doc/store.go` | Both sides kept: B1b2's single version writer (`newVersion` with author, approver, session and proposal, R330) and `nullable`, beside B1c1's `commentLayout` and `RebuildRedacted`. `loadVersion` merged without a conflict and carries both: B1b2's approver, session and proposal columns, and R335's rule that only redaction's marker reads as redacted, any other mismatch a damaged version. |
| `internal/doc/guardcases.txt` | Every row of both sides: B1b2's `approval_table`, `proposal_floor`, `doc_approval_session`, `proposal_mismatch` and `doc_agent_check`, and B1c1's `doc_comment_agent_check` and `doc_mention`. |
| API reference | `doc.prefs` and `doc.read` from B1c1 (`comment_layout`, the damaged version's 500); `doc.propose` from B1b2 (`warnings`, `422 ask_as_question`). |
| The plan | Each package's row from its own side: B1b2's names `approval_table`, `proposal_floor` and both `proposal_mismatch` tests; B1c1's names `doc_comment_agent_check`. |
| The appendix, A6 | B1b2's wording (a comment and a proposal reason are checked; the note is not, R334) with B1c1's two guards: `TestDocAgentChecks` · `doc_agent_check`; `TestDocCommentChecked` · `doc_comment_agent_check`. |
| This record | Package order: B1b2 with its fold and review, then B1c1 with its review and fold. |
| `api/openapi.json`, `web/src/api/schema.d.ts` | Git merged them without a conflict; `scripts/gen-api.sh` rewrote them from the merged registry with no change. |

Three edits the merge forced outside those files:
- `comments.go`'s guard variable is `guardCommentAgentCheck`: both packages declared `guardAgentCheck`, which no longer built. The guard names were already apart (R329).
- `doc_agent_check`'s description names proposal reasons alone, since comments have their own guard.
- `comments_test.go` compares two `DocAck`s with `reflect.DeepEqual`: B1b2's `DocAck` carries `warnings`, a slice, so `!=` no longer compiled.

### R335, item 4: a proposal's stored body
TestRedactDocument now has an agent propose version 2's text with `doc.propose` before the person saves it, so `proposal.body` holds the redacted words too. After the redactions, the test reads the proposal's stored body back and checks that it holds the marker, besides the check that no table holds the words.

Red: with the proposal rows out of redaction's plan, `Quillbornhaven is still in [proposal.body]`, and the stored body still reads the text. The plan reaches a proposal's body two ways, as a row that holds the words and as the row `proposal.created` needs. Each mutant alone left the test green, so the mutant removes both: the row scan skips `proposal`, and `proposal.created` names no rows. Restored, and proved with cmp. Keep.

### Checks
doc 88, proposal 189, redact 136, needs 173, api 25, httpapi 79, apitest 102 and app 55 pass on both engines, none failing (go test -json, tests and engine subtests; two skips by design: TestNeedsPartTimes, and TestRuntimeRoleCannotEditEvents on SQLite).
guard-check ./internal/doc ./internal/proposal: 103 cases, every case as expected; doc_comment_agent_check and doc_mention among them on both engines. The two ok* cases are code_reissued's, as before the merge.
gofmt none; go build and go vet ./... clean; check-api-drift none (174 operations); TestImportGraph ok.

### Commits
| Commit | What |
|---|---|
| cfd0d11d | The merge, with the conflicts resolved as above and gen-api |
| a779a3c9 | R335 item 4: TestRedactDocument's proposal |

## B1c2. Needs updating

**State (2026-11-08):** built in two lanes from B1b2's head `34ff7c6a`, with R333's outline and R336's four rulings; not yet reviewed.

### Premise rechecks

| Plan's or brief's claim | Where | State |
|---|---|---|
| `stale.go` holds fail-closed stubs for `doc.refs`, `doc.stale` and `doc.ask` | `internal/doc/stale.go` | holds; replaced whole |
| B1b2 declares the asks hook, and `doc.propose` calls it | `internal/doc/proposed.go:28-32, 106` | holds: `CloseAsks(c, ticket, sections)` after the proposal is written; `init` in `stale.go` sets it (R334) |
| B1b leaves the `StaleSections` hook in `core.go` for the outline, the list and `needs=updating` | `internal/doc/core.go` (`StaleSections`, `listDocs`) | holds; `init` sets it |
| app starts fail-closed without the reference hook | `internal/app/app.go:328` | holds; it now also refuses without the digest's and the notice's docs line |
| a module with no operations still has its `Bind` run, so the hook reads the registry | `internal/app/app.go:80, 403-404` | holds: `docHooks()` is in the module list and every non-nil `Bind` runs; `TestNeverKnownNameUnchanged`'s mutant (below) is killed only because the registry is there |
| the store keeps a name only when it resolves | `internal/doc/store.go:193-229` (`classify`) | drifted for operations: `classify` drops a state the workflows lack, but keeps any dotted name, and the hook read an operation missing from a known family as gone (R336). Fixed at save |
| a proposal records the sections it covers | `internal/doc/proposed.go:216-255` | drifted: the row holds `doc.save`'s body (`expected_version`, `text`) and params `{doc, ws}`, not the sections; they are read back by diffing the text against the version read, as `doc.propose`'s rules did |
| B1c1 rewrites `doc.list`'s page loop to measure each row with its arcs (R326, R333) | `docs-b1c1`'s `internal/doc/core.go:525-551` | holds; ported here with the flags inside it |
| the agent indexes exist | `internal/store/migrations/11300_document.go:52, 103` | holds: `document_agent` and `document_ask_agent` |

### What landed

- **`doc.refs`, `doc.stale`, `doc.ask`** in `stale.go`. `doc.refs` lists the sections naming a thing in each current version; a key finds both a ticket and an arc. `doc.stale` lists, for an agent, Baton's asks in the documents it is the agent of and the open asks people sent it; for a person, every section needing an update. Both give 20 sections within 3 KB and count the rest in `sections_more`; a `doc.stale` row carries 5 changed names, then a count. `doc.ask` is a person's, naming an agent member and sections of the current version.
- **Needs updating** is computed on read with no row: a section needs an update when a name it holds changed after the section last saw it (`document_ref.seen_seq`). Flags count changed names only (R336).
- **The reference hook** (`internal/app/dochooks.go`): a ticket's move into done or closed; an arc's sending back, its move out of a review state (checking to done included, R336) or into done or closed; a decision's answer; a state's last `config.changed` once no workflow has it; an operation missing from a family the registry still has (`doc.Gone`); a file never.
- **What counts as gone (R336):** a save keeps out of the names an operation that does not resolve then (`rebuildRefs`, through the hook), as `classify` already does for states, unless the section is unchanged and kept it. A typo in a known family never marks its section.
- **Asks a proposal closes:** `closeAsks` closes the proposer's open asks that share a section with the proposal (R334, R336).
- **Baton stops asking once the agent has answered (R336):** the sections a pending, unexpired `doc.save` proposal of the document's agent changes leave Baton's ask, `doc.stale`, the docs line and the notice until the proposal is approved, denied, withdrawn or expires. The outline keeps flagging them: the section still needs its update.
- **The docs line** (`DocsLine`, 80 bytes): "docs: Baton asks you to update N sections in PA, PB (doc.stale)", then "in N workspaces" past 80 bytes. It first asks the two agent indexes whether the actor is any document's agent or holds an open ask, and reads nothing more if not (R336). The notice carries it on every reply while sections are due, holding a claim or not (R316 G, guard `doc_notice`); the digest carries it as `docs`, cut after focus when the digest is over budget.
- **The outline always fits 4 KB (R333):** after the headings reach their floor, `fitOutlineMore` drops the head's decisions, then its other names (both counted in `names_more`), then comment counts, then flags, then ends at a section with `sections_more` and a fix to read the rest by section.
- **`doc.list`** measures each row with its arcs and its needs-updating count inside the 16 KB page; `needs=updating` filters inside the loop, and the cursor is the last row examined.
- gen-api; the reference rows for `doc.read`, `doc.refs`, `doc.stale`, `doc.list` and `digest.get`.

### Tests

| Test · guard | Grade | Red run |
|---|---|---|
| `TestRefsMarkSections` · `doc_refs_match` | keep | guard-check, guard off, both engines: "after PA-D1's answer the outline flags …, want h2 alone" |
| `TestBatonAsksDocAgent` · `doc_agent_ask` | keep | guard-check, guard off, both engines: "plan-1's doc.stale = []" |
| `TestDocNoticeWithoutClaim` · `doc_notice` | keep | guard-check, guard off, both engines: "plan-1's reply carries notices …" |
| `TestDocStaleSizes` | keep | mutant M2 |
| `TestBatonStopsAskingWhileProposed` | keep | before R336's change: "while its proposal waits plan-1's doc.stale = [PA-1/h2/ PA-1/h3/], want h3 alone" and the notice still "2 sections" |
| `TestNeverKnownNameUnchanged` | keep | before R336's change: "the outline flags map[h2:true], want none" |
| `TestDocsLineCheapWithoutDocs` | keep | before R336's change: "write-2's docs line = "" … after 3 queries, want none after 1" |
| `TestOutlineAlwaysFits` (internal) | keep | mutant M4 |
| `TestDocListFlagsFit` | keep | on the old loop: "a page is 16904 bytes with 49 rows, want at most 16 KB" |
| `TestProposeClosesAsks` (B1b2's, changed) | keep | restores the hook it replaces, so later tests keep `closeAsks` |

Every one ends with `w.Check`, but the internal outline test, which has no world.

**Mutants** (SQLite, each restored and proved with `cmp`):

| Mutant | Killer | Failure |
|---|---|---|
| M1 `closeAsks` returns at once | `TestBatonAsksDocAgent` | "after its proposal plan-1's doc.stale = [PA-1/h2/ PA-2/h3/lead]" |
| M2 `doc.stale`'s 3 KB cut off | `TestDocStaleSizes` | "doc.stale: 3585 bytes, 20 sections and 20 more" |
| M3 the digest never sets `docs` | `TestDocNoticeWithoutClaim` | "plan-1's digest's docs line is """ |
| M4 the outline's comment-count step does nothing | `TestOutlineAlwaysFits` | "the worst outline is 4042 bytes with 56 sections and 8 more" |
| M5 a pending proposal's sections not left out | `TestBatonStopsAskingWhileProposed` | "while its proposal waits plan-1's doc.stale = [PA-1/h2/ PA-1/h3/]" |
| M6 an unresolved operation kept at save | `TestNeverKnownNameUnchanged` | "the outline flags map[h2:true]" |
| M7 the docs line's first query always passes | `TestDocsLineCheapWithoutDocs` | "after 4 queries, want none after 1" |
| M8 the flags left out of a row's measure | `TestDocListFlagsFit` | "a page is 16904 bytes with 49 rows" |

### Checks

At `94c78a77`: `gofmt` clean; `go build ./...`; `go vet ./...` clean; `check-api-drift` none (174 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`): `guard-check.sh ./internal/doc` ran every `internal/doc` test with every guard on (95 passed, none skipped on PostgreSQL), then 23 cases, every one as expected; `internal/notice`, `internal/digest`, `internal/identity` and `internal/app` ok. `internal/httpapi` on both engines was not run in this lane.

### For the coordinator

- **At merge after B1c1:** `listDocs`' loop conflicts; keep B1c2's, which holds B1c1's measure-with-arcs with the flags inside it (R333). `api/openapi.json` and `web/src/api/schema.d.ts` conflict too: rerun `scripts/gen-api.sh` rather than merge them by hand.
- **B3a's `doc_refs_match` check** rebuilds a document's names: it must drop an operation that does not resolve, as `rebuildRefs` now does, or report every typo as a mismatch.
- **One reading of R336's cheap notice:** the first query also asks the open-asks index, since a person's ask can reach an agent that is no document's agent (R336's third choice).
- **The notice's cost** for an agent that is a document's agent: membership, then per workspace the documents, the open asks, the names and the hook, plus its pending `doc.save` proposals when sections are due.

### Commits

| Commit | What |
|---|---|
| `adeefad0` | `doc.refs`, `doc.stale`, `doc.ask`, `closeAsks`, the ref hook, the docs notice and the digest's docs line; the hooks set; `fitOutlineMore`; gen-api |
| `95fbf9fa` | R336: Baton stops asking once the agent has proposed; a name is gone only if it resolved at save; the cheap docs line; `w.Check` in every stale test |
| `45d40cc9` | R333: `doc.list` measures flags inside B1c1's loop; `TestOutlineAlwaysFits`, `TestDocListFlagsFit` |
| `3674560a` | Guard cases for `doc_refs_match`, `doc_agent_ask` and `doc_notice` |
| `94c78a77` | The API reference's rows |
| (this record) | The B1c2 section |

### B1c2 review

**Verdict:** merge. Three tests applied (findings 5 and 6); findings 1 and 2 are design items for a fold before design documents go to main; 3, 4 and 7 are for the coordinator.

**Direction.** It fits BAT-D50 (B), R316 G and R336. A section is flagged when a name it holds changed after it last saw it: a ticket closed, an arc sent back, out of review or ended, a decision answered (an override writes `decision.answered`, then `decision.overridden`, `internal/decision/answer.go:852-857, 881`), a state gone from the workflows, an operation gone from a family the registry has. Baton asks the document's agent through `doc.stale`, the digest's docs line and the notice, which reaches it on any reply with no claim. A person asks with `doc.ask`, a proposal closes the asks it answers, and the sections a pending proposal of the agent changes leave the ask until it is decided.

**Reconciled, not rerun.** The lane's red runs, guard cases and mutants M1 to M8 stand, and so do its PostgreSQL runs of `internal/notice`, `internal/digest`, `internal/identity` and `internal/app` at `94c78a77`, since `1916bb15` changes only this record. `internal/httpapi`, which the lane did not run, is run here.

**Findings**

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | The notice ignores a proposal's expiry. `answered()` filters `expires_at` only when `core.NowOf(ctx)` finds a clock, and the notice's context is the HTTP request's (`internal/httpapi/huma.go:919`, `internal/app/app.go:135`), which carries none. Once an agent's proposal expires undecided, `doc.stale` and the digest name its sections again, but every reply's notice still leaves them out. Run: after `proposal.Life`, the notice said "1 section" while `doc.stale` listed h2 and h3 | medium | Fold: give `notice.For` the engine's clock (app wraps the context with `deps.Clock` through a helper core exports), and have `answered()` refuse without a clock, as `claim.nowOf` does, rather than skip the filter. Then add the notice's assertion to `TestBatonAsksAgainAfterExpiry` |
| 2 | The notice's cost grows with the names in the agent's documents. Measured with a query counter around `DocsLine` on SQLite: one workspace with 10 documents of the agent, naming 30 decisions and 2 tickets, is 38 queries; 39 when all are answered; 45 with 3 proposals pending. Each workspace adds 4 queries, 1 per decision, 1 or 2 per ticket and 2 per arc it names, and 2 reads and a text diff per pending proposal, so 3 such workspaces are about 110 queries on every reply (inferred from the loop over workspaces) | medium | Fold: batch the hook by kind (tickets, their transition events and decisions' answer events, each one query with an `IN` list), about 8 queries a workspace, and keep the line per actor until a workspace it holds documents in writes an event |
| 3 | Not flagged, and not in the plan's list (section 3: "a ticket closed or merged … a decision answered again"): a ticket's or an arc's reopen (run: after PA-1 was reopened through the workflow's reopen edge, a section saved after its close was not flagged), and a decision reopened, withdrawn, superseded or moot. A ticket edited but not moved is rightly not flagged. Moving from done to closed flags again a section that already saw done | low | Coordinator: should a reopen count? If so, `ticketChanged` takes the last move into or out of a done or closed state, for both branches |
| 4 | `answered()` diffs each pending proposal against its own `expected_version`, so two proposals on one document cover the union of their sections, which is right. A proposal made on an older version keeps covering its sections; a person can still approve it with edits (R330), so it stands under R336 | low | No change |
| 5 | The hook's ticket branch had no test: no test moves a ticket, an arc or a state, and mutant R3 below survived the lane's tests | medium | Applied at `cda46d88`: `TestTicketCloseMarksSection`. The arc and state branches remain untested: a fold adds one test each |
| 6 | `doc.list`'s tail cursor (needs=updating leaves a full page's rows out) was untested | low | Applied at `cda46d88`: `TestDocListUpdatingTail` |
| 7 | Budgets hold A3: the outline 4 KB at 64 sections (`TestOutlineAlwaysFits`), a `doc.list` page 16 KB (`TestDocListFlagsFit`), `doc.stale` and `doc.refs` 3 KB with 20 then a count (`TestDocStaleSizes`), the docs line 80 bytes. Untested: the line's "in N workspaces" form, and a `doc.stale` row's 5 names then a count | low | Fold: one test each |

**Applied** (`cda46d88`, `internal/doc/stale_review_test.go`):

| Test | Grade | Red run |
|---|---|---|
| `TestBatonAsksAgainAfterExpiry` | keep | mutant R1 |
| `TestTicketCloseMarksSection` | keep | mutant R3 |
| `TestDocListUpdatingTail` | keep | mutant R4 |

**Mutants** (SQLite, the stale, list and propose tests; each applied by exact replace, restored from a copy and proved with `cmp`):

| Mutant | Killer | Failure |
|---|---|---|
| R1 `answered()` ignores expiry | `TestBatonAsksAgainAfterExpiry` (the lane's tests let it live) | "after its proposal expires plan-1's doc.stale = [PA-1/h3/], want h2 and h3 again" |
| R2 `asked()` reads every document, not the agent's (Baton's ask and the notice reach an agent that is not the document's) | `TestBatonAsksDocAgent` | "write-2's doc.stale = [PA-1/h2/ PA-2/h2/], want nothing: it is no document's agent" |
| R3 the hook misses a ticket's close | `TestTicketCloseMarksSection` (the lane's tests let it live) | "after PA-1's close the outline flags map[], want h2 alone" |
| R4 `listDocs` drops the tail cursor | `TestDocListUpdatingTail` | "the first page = 0 rows, next "", want none and a cursor" |

The brief's mutant "a ticket's reopen missed" was not run: the hook already misses it, and the plan does not count it (finding 3). R3 takes its place.

**Checks.** Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`): `internal/httpapi` ok at `1916bb15`; at `cda46d88`, `guard-check.sh ./internal/doc` ran every test with every guard on (104 passed: the lane's 95 and the review's 9, none skipped on PostgreSQL), then 23 cases, every one as expected; `guard-check.sh ./internal/notice`, 30 passed, then 19 cases, every one as expected. At `cda46d88`: `gofmt` clean; `go vet ./...` clean; `check-api-drift` none (174 operations); `TestImportGraph` ok.

**Commits**

| Commit | What |
|---|---|
| `cda46d88` | The review's three tests |
| (this record) | The B1c2 review |

### B1c2 fold (R339)

**Premise rechecks** (at `dd9969bc`; each holds). The notice was read on the HTTP request's context (`internal/app/app.go:135`), and `answered()` skipped the expiry filter when `core.NowOf` found no clock (`stale.go:290`); `claim.nowOf` refuses instead (`internal/claim/claim.go:28`). The hook read one query per decision (`dochooks.go:127-136`) and one or two per ticket (`ticketChanged`, `dochooks.go:144`), and `DocsLine` recomputed every workspace on every reply. A ticket not in done or closed read unchanged (`dochooks.go:163-166`), an arc counted only a move out of review or into done or closed (`dochooks.go:186`), and a decision only its answers (`dochooks.go:50`). `internal/core` is outside B1c2's row: R339 and the review name the helper it exports.

**What landed**
- **The notice reads the engine's clock.** `core.WithClock` wraps a context the way a command's and a read's are wrapped. app reads the notices on `core.WithClock(ctx, d.Clock)`. `answered()` refuses a context with no clock through `doc`'s `nowOf`, as `claim.nowOf` does, so a proposal past its expiry stops covering its sections in the notice too.
- **The notice stays cheap.** The ref hook reads by kind with `IN` lists: the workspace, its config changes (only when a state is gone), the tickets, their moves, and the decisions' events, one query each, whatever the documents name. `doc.DocsLines` keeps each agent's notice line until a workspace it is a member of records an event (the membership query carries each workspace's newest `seq`, read before the line), its workspaces change, or its first pending `doc.save` proposal expires, which records no event. app makes one for each server. The digest still reads `doc.DocsLine` uncached, once per session.
- **Reopening counts as a change.** `ticketsChanged` takes a ticket's or an arc's last move into or out of a done or closed state, so a reopen flags a section that saw the close. An arc keeps its sending back and its move out of review. `decision.withdrawn`, `decision.superseded` and `decision.reopened` join the answer events (`decisionEvents`).

**Query counts** (SQLite, counted around the docs line: an agent with 10 documents in each of 3 workspaces, each document naming 2 decisions and 2 tickets of its own, and one answered decision in each workspace):

| | Before | After | Bound |
|---|---|---|---|
| First line | 143 | 24 (3, then 7 a workspace) | 30: 3 and 9 a workspace |
| The kept line, no event since | 143 | 2 | 2 |
| After an answer in one workspace | 143 | 24, the new line | 30 |

**Tests** (`internal/doc/stale_fold_test.go`, and the review's `TestBatonAsksAgainAfterExpiry`). Red runs are SQLite with the tests at the base behaviour.

| Test | Grade | Red run |
|---|---|---|
| `TestBatonAsksAgainAfterExpiry` (now with the notice before and after the expiry) | keep | base: "after its proposal expires plan-1's docs notice = "… 1 section in PA …", want 2 sections" |
| `TestDocsLineQueryBound` (also "in 3 workspaces", and no kept line after an event) | keep | base: 143 queries first and again with no event since, bounds 30 and 2; F1, F10 |
| `TestDocsLineKeptUntilExpiry` (no clock refused; no kept line past an expiry) | keep | base: "docs line with no clock = "… 1 section …", want it refused"; F4, F6 |
| `TestTicketReopenMarksSection` | keep | base: "after PA-1's reopen the outline flags map[], want h2 alone"; F2 |
| `TestDecisionReopenMarksSection` (withdrawn, superseded, reopened) | keep | base: "after PA-D1 is withdrawn the outline flags map[]"; F3 fails all three cases |
| `TestArcAndStateMarkSections` | keep | covers branches that already worked: F7, F8 |
| `TestDocStaleRowCapsNames` | keep | covers the 5-name cap that already worked: F9 |

`TestDocsLineCheapWithoutDocs` now gives the line a clock.

**Mutants** (SQLite, the stale tests; each applied by exact replace, restored from a copy and proved with `cmp`):

| Mutant | Killers |
|---|---|
| F1 the kept line served after an event (heads ignored) | `TestDocsLineQueryBound` ("after an answer in LONGKEYBB … 3 sections … after 2 queries"), `TestBatonAsksAgainAfterExpiry`, `TestDocNoticeWithoutClaim`, `TestBatonStopsAskingWhileProposed` |
| F2 a ticket's reopen missed (`ended(move.From)` dropped) | `TestTicketReopenMarksSection` |
| F3 a decision's withdrawal, supersession and reopening missed | `TestDecisionReopenMarksSection`, all three cases |
| F4 `answered()` judges without a clock (`nowOf` returns 0) | `TestDocsLineKeptUntilExpiry` |
| F5 app reads the notice with no clock | `TestBatonAsksAgainAfterExpiry`, `TestDocNoticeWithoutClaim`, `TestBatonStopsAskingWhileProposed` |
| F6 the kept line served past a proposal's expiry | `TestDocsLineKeptUntilExpiry`, `TestBatonAsksAgainAfterExpiry` |
| F7 an arc's name ignored | `TestArcAndStateMarkSections` |
| F8 a gone state ignored | `TestArcAndStateMarkSections` |
| F9 no 5-name cap | `TestDocStaleRowCapsNames` |
| F10 no "in N workspaces" form | `TestDocsLineQueryBound` |

**Checks.** Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`) at the fold's code commit: `internal/doc`, `internal/notice`, `internal/digest`, `internal/app` and `internal/httpapi` ok; `guard-check.sh ./internal/doc` 122 passed, 0 skipped on PostgreSQL, then 23 cases, every one as expected; `guard-check.sh ./internal/notice` 30 passed, then 19 cases, every one as expected. `gofmt` clean; `go vet ./...` clean; `check-api-drift` none (174 operations); `TestImportGraph` ok.

**Commits**

| Commit | What |
|---|---|
| `9a16bc10` | R339: `core.WithClock` and the notice's clock; `answered()` refuses without one; the hook by kind with `IN` lists; `doc.DocsLines`; reopens and decision withdrawals, supersessions and reopenings; the tests |
| (this record) | The B1c2 fold |

## B1d. Import and export

**State (2026-11-08):** built in one lane, with R337's rulings, reviewed (B1d review, below) and folded with R340's items (B1d fold, below). Three items are the merge's (below).

### Premise rechecks

| Plan's claim | Where | State |
|---|---|---|
| `transfer.go` holds the two stubs | `internal/doc/transfer.go:7-10` | holds |
| doc.import's spec records `ticket.created` and `link.added` (R324) | `internal/api/register.go:1135-1144` | drifted: the row named `doc.created` and `doc.saved` only, as the B1b fold flagged; the row, the reference row and gen-api now name all four |
| `DocImportBody` and `DocImportCommit` | `internal/api/document.go:334-356` | holds; R337 removes `stage` |
| a version's commit can be stored | `document_version` is insert-only (migration 11300's triggers); `newVersion` had no commit | drifted: `newVersion` carries `ImportCommit`, written at insert by `saveVersion` with `body_hash` (R333) |
| a version's author is a person | `readHistory` joins `saved_by` to `actor` (`internal/doc/core.go:621`) | holds: a commit's handle is not an actor, so `saved_by` is the importer and the handle, date, commit and message are the note |
| the server names a history's lint match by commit and line | core's stage 4 (`internal/core/stages.go:978-997`) lints every `lint:"text"` field, `history[i].text` included, before `Load`, with no line | drifted: the CLI names commit and line (R337), as `attach_local_lint` does |
| `stage` holds an import | no table, no dialog | R337: the field leaves the spec |
| doc.history's row names a version's commit | `DocVersionRow`, `internal/api/document.go:200` | drifted: R337 adds `import_commit` |
| B3a's resplit of each version against the one before | not in this base | owed at merge |

### What landed

- **`transfer.go`, doc.import:** the file as version 1, or with `history` each commit's text as a version, oldest first, each split against the one before above every id an earlier one used, as doc.save and B3a's `doc_section_ids` do. A version that does not split is `422 doc_invalid` naming its commit. Its ticket and about links are `ticket.created` and `link.added`, as doc.create's (R324). Every version goes through `saveVersion`, `body_hash` included (R333), with `import_commit` set and the commit's handle, date and message as its note.
- **doc.export:** the current version's markdown, verbatim, and the attachments it cites.
- **R337:** `stage` left `DocImportBody`, so a body carrying it is refused `400 validation_failed` as an unexpected property; the register.go summary, A2, A7's ninth decision and the reference row drop it. `DocVersionRow` carries `import_commit`, read by doc.history; its summary, A2's row and the reference row name it. The `History` field's description says the server refuses on `history[i].text` and `baton doc import` names commit and line. gen-api follows.
- **`baton doc import FILE --workspace KEY`** (`internal/cli/doc.go`): the repository path and commit; with `--history` each commit that changed the file, oldest first. It refuses outside a repository, a file its last commit does not hold, past 200 commits or a 1 MB body. It lints every version with Baton's default rules before sending, and names a server lint refusal's `history[i].text` by commit and line (`doc_import_lint`).
- **`internal/client`:** `ImportDoc` and `ExportDoc`.
- **Accepted by R337:** the lint naming is the CLI's; with `history`, `text` must equal the last commit's text; a version's `created_at` is the import time, the commit's date in its note.

**At merge (R337):** `store.go`'s version insert keeps B1b2's columns and adds `import_commit`; createDoc and newDocument (`transfer.go`) share one ticket-making function, made by whichever merges second; B3a's `doc_section_ids` check runs on an imported history in a test (every import test ends in `w.Check`, which runs it once B3a's checks join it). `core.go`'s `readHistory` gained one column, beside any other lane's change to it.

**Not here:** uploading a file's pictures and rewriting their links (the CLI sends the text as it is; doc.export lists the attachments the text cites).

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestImportVersionOneAndHistory` (section 7's import fact) | keep | the stub (500 not built); R337: "doc.history's version 9: import_commit "", want "000a009"" before `readHistory` read it |
| `TestImportSectionIds` | keep | the stub; mutants below |
| `TestImportRefusals` (a commit that does not split, `text` past the last commit, 201 commits, a 256 KB version, a 1 MB body, `stage`) | keep: pins the edge limits, partly core's | the stub; R337: `stage` answered "not built yet", not an unexpected property, before it left the schema |
| `TestExportRoundTrip` | keep | the stub |
| `TestDocImport` (CLI, with and without `--history`, outside a repository, an uncommitted change) | keep | none recorded: written with the command |
| `TestImportHistoryLinted` · `doc_import_lint` | keep | the guard off: the server's 422 named neither commit nor line |
| `TestImportServerLintNamed` · `doc_import_lint` (a workspace rule the defaults lack, on commit 2) | keep | the mutant below: "design.md at commit 1c965be, line 7", the last commit |

**Mutants,** each restored and compared with `cmp`: the ids used by earlier versions not carried, killed by `TestImportSectionIds`; each version split fresh, not against the one before, killed by `TestImportVersionOneAndHistory` and `TestImportSectionIds`; no `import_commit` stored, killed by `TestImportVersionOneAndHistory`; `serverLint` mapping `history[i]` to the last version (`doc_import_lint`), killed by `TestImportServerLintNamed`, which `TestImportHistoryLinted` and `TestDocImport` survive, as the local lint answers first there.

### Checks

`gofmt -l .`: 0 files. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok. Both engines: `internal/doc` ok (21 tests), `internal/cli` ok (100), `internal/client` ok (27), `internal/api` ok (21). `guard-check.sh ./internal/cli`: 54 cases, every case as expected; `doc_import_lint`'s four (two tests, both engines) fail with the guard off.

### Commits

| Commit | What |
|---|---|
| `849cd860` | doc.import and doc.export, `import_commit` in `saveVersion`, the R324 events, the reference row and gen-api; four tests |
| `d45f6f8b` | `baton doc import`, the client's `ImportDoc` and `ExportDoc`, `doc_import_lint` and its guard cases; two tests |
| `7209469a` | R337: no `stage`; doc.history's `import_commit`; gen-api |
| `9c0734b9` | `TestImportServerLintNamed` and its guard cases |
| (this record) | The B1d section |

### B1d review

**Verdict:** merge. One test applied (finding 3). The pictures (finding 1) need a ruling and the merge commit (finding 2) a fold; neither blocks the merge.

**Direction.** It fits BAT-D53, R201 and R337: `doc.import` takes the file as version 1, or with `history` each commit as a version, oldest first; only the CLI brings a history (`--history`), and the web will send version 1 alone (B2c); every version is linted at stage 4, and `baton doc import` names a match by commit and line. `doc.export` gives the current text as stored and the attachments it cites, inside the plan's cut line 3 ("the text first, pictures as links"). One promise is unkept: the import's pictures (finding 1).

**Reconciled, not rerun.** The lane's runs of `internal/client` (27 tests) and `internal/api` (21) on both engines, its guard-check of `./internal/cli` (54 cases) and its four mutants with `cmp` stand. `internal/doc` and `internal/cli` were rerun because they hold this review's mutants and test, and `internal/httpapi`, which the lane did not run, was run.

**Findings**

| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | **The plan promises the import's pictures.** A2's `doc.import` row: "The text, its pictures (uploaded first), the repository path and commit"; A7's ninth decision: "`baton doc import` reads the file, its pictures and its commits"; `docs.html` view 2: "The dialog lists the sections found from the headings and the pictures it will upload as attachments", drawn as "5 sections · 2 pictures". Cut line 3 cuts only `doc.export`'s pictures. The CLI sends the text as it is. As written it can't be built: `attachment.upload` is `POST /v1/tickets/{key}/attachments` and an attachment's `ticket_id` is NOT NULL, so nothing can be uploaded before `doc.import` makes the ticket. Today a local link such as `![flow](images/flow.png)` is no `attachment:` reference, so the web's image rule (`web/src/lib/markdown.ts`) draws a text link, "image: flow", to a relative address that opens nothing: not a broken image. The spec still says otherwise: `doc.import`'s summary in `register.go` and `DocImportBody.text`'s doc say the pictures are uploaded first | medium | Coordinator: (a) the CLI imports, uploads each picture to the new key with `attach_local_lint`, rewrites the links and saves one more version, about 120 lines and a test, one lane; (b) `doc.import` takes the pictures in its body, a contract change; or (c) cut it beside cut line 3, and correct the summary, the field's doc, A2, A7 and the page's caption |
| 2 | **A file last changed by a merge can't bring its history.** `git log --follow` lists no merge commit, so when the file's last change was a conflict's resolution, no listed commit holds its text, and `--history` refuses "differs from its last commit … Fix: commit it", though it is committed. Reproduced: commit `d.md`, change it on a branch and on main, merge with a conflict, resolve and commit; the log lists the three other commits only | medium | Fold, about 15 lines with a case in `TestDocImport`: when the file is as `HEAD` holds it, end the history with `HEAD` as its last version, else name the merge in the refusal |
| 3 | **The CLI's local lint was unpinned.** With `lintVersions`' report ignored, `TestImportHistoryLinted` and `TestImportServerLintNamed` pass, since `serverLint` maps the server's `history[i].text` and offset to the same commit and line. Only the local lint answers for a history too large to send | low | Applied at `97b3cb2e`: `TestImportLintedBeforeSent` and its two guard cases. Red with the local lint dropped: "exit 2: baton: the import is 1452741 bytes, over the 1048576 a request carries" |
| 4 | **The limits.** 256 KB a version matches A3 ("A version stored: 256 KB at most") and section 3's limits row; 200 commits matches section 3's row (A3 has no import row); 1 MB is httpapi's body limit, in no plan table. The body binds first: a 20 KB document brings about 48 commits, though A3 measures 50 versions of one, and past that the only fix offered is to import without `--history`. The CLI's refusals of 201 commits and 1 MB name the limit and a fix; the server's 201 commits and 256 KB are `400 validation_failed` on the field (`TestImportRefusals`). A commit past 256 KB reaches the CLI as the server's 400 on `history[i].text`, not named by commit (`serverLint` maps `redaction_lint` only) | low | Coordinator: a way to bring the newest commits that fit, or a larger body for `doc.import` alone |
| 5 | `fileHistory` runs `git show` for every commit before it checks the 200, so a file of 5,000 commits reads 5,000 texts to be refused | low | Fold: count the commits first |
| 6 | `doc.export` lists a cited picture whose attachment is withdrawn or redacted: its query reads the file name by id alone. The content is not in the export; the caller gets a file it can't fetch | low (inferred from the code) | Fold, with cut line 3's pictures |
| 7 | Without `--history`, `repo_commit` is `HEAD` even when the file has uncommitted changes, so version 1's note names a commit that doesn't hold its text | low | Coordinator: refuse, or leave the commit out |

**Brief items.**
- **Events and rebuild (R324).** `newDocument` is `createDoc`'s block with its names changed, plus `repo_path` and `repo_commit` on the document row: `ticket.created`, each `link.added`, `doc.created`, then a `doc.saved` per version. Every import test that stores a document ends in `World.Check`. `repo_path` and `repo_commit` are on no event; R324 asks events only for rows outside `internal/doc`'s tables, and nothing rebuilds `document` from events.
- **`body_hash` (R333).** Every version goes through `saveVersion`, and `TestImportVersionOneAndHistory` reads each back and compares its sha256 (mutant 3).
- **The split order.** `importVersions` splits each commit against the one before, above the highest id any earlier version used, as `saveVersion` does and as B3a's `resplit` re-splits (the previous version and the ids used before it). `TestImportSectionIds` pins a removal and a section added above. B3a's check on an imported history is the integration fold's (R338).
- **Security.** `doc.import` is `Scope: registry.Write`, `Access: registry.Writer`; `doc.export` is `Scope: registry.Read`, `Access: registry.Viewer`. Export reads `document_version.text`, which a redaction rewrites in place (`internal/redact/register.go`: the text, the sections' headings and the note), and nothing else holds the text: `doc.saved` carries section ids and the note, and the idempotency row the reply. So the mutant "export gives a redacted version's original text" has no source to read, and was not built. In this base `RedactionTarget`'s objects (`internal/api/redaction.go`) have no `document_version`, so no version can be redacted through the API here; B1c1, merged ahead of B1d, adds it. Owed at the integration fold: a test that `doc.export` of a redacted version gives the marker.

**Mutants,** each applied by exact replace, its killers run on SQLite, restored from a copy and proved with `cmp`:

| Mutant | Killer | Failure |
|---|---|---|
| `baton doc import`'s local lint dropped | `TestImportLintedBeforeSent`; `TestImportHistoryLinted` and `TestImportServerLintNamed` survive | "exit 2 … over the 1048576 a request carries" |
| `fileHistory` keeps git's order, newest first | `TestDocImport`, `TestImportHistoryLinted` | "--history: exit 2 … differs from its last commit" |
| `saveVersion` stores an empty `body_hash` for an imported version | `TestImportVersionOneAndHistory` | each of the nine versions: "want … its text and its sha256" |
| `importVersions` walks the history newest first | `TestImportVersionOneAndHistory` | "doc.history's version 9: import_commit "000a001", want "000a009"" |

**Test added:** `TestImportLintedBeforeSent`, keep; red under the first mutant.

**Checks** at `97b3cb2e`, both engines: `internal/doc` ok (21 tests), `internal/cli` ok (101), `internal/httpapi` ok (33). `guard-check.sh ./internal/doc ./internal/cli`: 61 cases in 2 packages, every case as expected, the new test's two among them. `gofmt -l .`: 0 files; `go vet ./...`: clean; `check-api-drift.sh`: none, 174 operations; `TestImportGraph`: ok.

| Commit | What |
|---|---|
| `97b3cb2e` | `TestImportLintedBeforeSent` and its two guard cases |
| (this record) | The B1d review section |

### B1d fold

R340's items for this fold. Export's name for a redacted attachment waits for the integration fold, where redaction's document targets are merged.

**What landed**

- **A file last changed by a merge imports** (`fileHistory`, `internal/cli/doc.go`). `git log --follow` lists no merge, so when `HEAD`'s copy of the file differs from the newest listed commit's, `HEAD` ends the history, with its own handle, date and message. A commit after the merge that leaves the file alone is then the last version's commit, as R340 has it ("the history ends with HEAD").
- **The 200 commits are counted before any `git show`:** `fileHistory` reads the log, adds `HEAD` when it ends the history, refuses past 200, and only then reads each commit's text.
- **Without `--history`, a file with uncommitted changes records no `repo_commit`** (`repoOf`, by `git diff --quiet HEAD`), so version 1's note names the path alone. With `--history` such a file is refused, as before.
- **The pictures' text:** `doc.import`'s summary in `register.go`, `DocImportBody.text`'s doc and the reference row say pictures are not imported yet and a local image link shows as a link; gen-api follows. B1d2 changes them when it brings the pictures.
- **A3** has a row for `doc.import`'s request: 1 MB, 256 KB a version and 200 commits, the body binding first. `baton doc import`'s help names the merge and the uncommitted file.

**Tests**

| Test | Grade | Red run, on the code before the fold |
|---|---|---|
| `TestImportAfterMerge`: a conflict resolved and committed as the merge; four versions, the last with the merge's commit and note | keep | "exit 2: … design.md differs from its last commit, af1a423" |
| `TestImportCommitsCountedFirst`: 201 commits made by `git fast-import`, with `GIT_TRACE` counting `git show` | keep | "git show ran 201 times before the refusal" |
| `TestDocImport`, a case: an uncommitted change imported without `--history` | keep, merged into the test | "version 1's commit "7b46c68", note "Imported from a repository: design.md at 7b46c68"; want no commit" |

The tests' git runner is `gitCmd` and `gitT`, which `gitRepo` uses, and `commitDesign` commits one text.

**Mutants,** each applied by exact replace, the six import tests run on SQLite, restored from a copy and proved with `cmp`:

| Mutant | Killer | Failure |
|---|---|---|
| `HEAD` not added when a merge changed the file last | `TestImportAfterMerge`; the other five pass | "exit 2: … differs from its last commit, ecff68e" |
| the 200 check after the shows | `TestImportCommitsCountedFirst` | "git show ran 201 times before the refusal" |
| `repoOf` gives `HEAD` for a file with uncommitted changes | `TestDocImport` | "version 1's commit "dd0388b" … want no commit" |

**Checks** at `fdb017e2`: both engines, `internal/doc` ok (22 tests), `internal/cli` ok (103), `internal/client` ok (27). `guard-check.sh ./internal/doc ./internal/cli`: 61 cases in 2 packages, every case as expected. `gofmt -l .`: 0 files; `go build ./...` and `go vet ./...`: clean; `check-api-drift.sh`: none, 174 operations; `TestImportGraph`: ok.

| Commit | What |
|---|---|
| `3c339e71` | The merge's `HEAD`, the commits counted first, no commit for an uncommitted file; two tests and a case |
| `fdb017e2` | The pictures' text, gen-api, the reference row and A3's row |
| (this record) | The B1d fold section |

## B3a. Checks and the upgrade

**State (2026-11-08):** built in five lanes and reviewed, verdict merge (B3a review, below). With the follow-ups R323 and R327 rule to B3a, and R331's widening of the parent rule.

### Premise rechecks

| Row's or ruling's claim | Where, at `9b74d8bf` | State |
|---|---|---|
| `ticket_state_known` matches a ticket's state by name | `internal/workspace/remapcheck.go:44` (`cfg.StateByName`) | holds; R323 makes it `ForType(typ)` |
| a config edit's state counts and its state map match tickets by state name, documents included | `internal/workspace/config.go` (`ticketsByState`, also called from `preview.go`), `internal/ticket/remap.go` | holds |
| the readers that match ticket states by name go through `InStates` | `internal/ticket/model.go:65`, called at `claimflags.go:60`, `behind.go:186`, `internal/item/behind.go:66`, `internal/focus/handlers.go:727`, `claimcheck.go:395` | holds |
| Needs me's Review rows and a move's WIP count match states by name | `internal/ticket/reviewneeds.go:42`, `transition.go:48` | holds, and drifted by one: `columnKeys`, the list in a `wip_limit_reached` refusal, counts the same way and changes with them |
| link.add's parent branch can tell a document | `internal/link/handlers.go:196` | drifted: `ticket.Ref` (`internal/ticket/entries.go:29`) carries no type and link reads no config, so `ticket.DocParent` reads both ends |
| link.add is the way to make a parent | `internal/ticket/parent.go:88` (`SetParent`) | drifted: ticket.create's `parent` (`create.go:120`, `:205`) sets one too, and R331 gives it the same refusal. ticket.update has no parent field, and doc.create writes none |
| ticket.update sending a document a type reaches `checkType` | `internal/ticket/update.go:133`, `:252`; `create.go:375` | drifted: `diffUpdate` drops a type equal to the ticket's, so a document sent its own type never reached `checkType`, whose test was `(from == d) != (typ == d)` |
| `design_type.upgrade` is B1a's stub | `internal/doc/upgrade.go:12`, `:18` | holds: a store with a marked workspace did not start |
| the fixture's commit holds the arcs demo, with migrations to 11200 | `af72d1cb` | holds. The brief named 11201, which this tree lacks: it is hotfix batch 24's, not yet merged, so the test names no first migration |
| the checks can declare guards of their own names | `internal/doc` declares `doc_versions_chain` and `doc_section_ids` | drifted: the names are taken, and the checks declare no guard (R329) |
| the checks register with the app | `internal/doc/handlers.go:16` (`Module`) | holds: one line there, outside the row |

### What landed

- **`design_type`'s config pair** (`internal/workspace/designconfig.go`, guard `design_type_config`, called from `checkConfig`). `design_type_taken` refuses a design type that one of types or the arc type names, and its detail names the first free `design-2`, `design-3` and so on. A config with no `design_type` whose types already named `design` keeps them until the upgrade sets its design type (the legacy exemption). `design_type_in_use` refuses a new design type name while any ticket has the old one.
- **R323's remaps:** `ticketsByState` (guard `occupied_leaves_docs`) and the state map in `ticket/remap.go` (guard `remap_leaves_docs`) leave the design type out, and `ticket_state_known` reads `ForType(typ)`.
- **R327's readers:** `InStates` (guard `states_leave_docs`) leaves documents out of every category, so the claim flags, both behind flags (their backlog included) and focus's state matches skip them. Needs me's Review query, a move's WIP count and its refusal's list leave the design type out. The Review loop has no `ForType` branch: its query already keeps documents out, so the branch would never run. `claimflags.go:97` judges the category only of rows `InStates` returned, which hold no document.
- **R327 and R331's parent rule:** `ticket.DocParent` (`internal/ticket/parent.go`, guard `doc_no_parent`; 422 `invalid_reference`, whose fix names relates-to) runs in link.add's parent branch for both ends and in ticket.create's rules for `parent`. `checkType` refuses any type sent to a document, its own included, and `updateRules` calls it whenever the type sent is the design type.
- **`design_type.upgrade`** (`internal/doc/upgrade.go`), as `internal/focus/upgrade.go` does for the arc type: at start, as the system, each marked workspace gets the first free design type name in one `config.changed`, and its mark goes. Its tickets keep their types. `internal/app/app.go` sets `doc.UseConfigWriter` beside focus's, outside the row.
- **`TestUpgradeFromArcsWorld`** and `internal/apitest/testdata/arcs-world.json`, made by `scripts/make-upgrade-fixture.sh --commit af72d1cb --demo arcs.sh --world scripts/upgrade-worlds/design.sh`. The new world script adds workspace DT, whose types name `design` and `design-2`, and DU, which made a `design` ticket and then dropped the type. The fixture spec's `next` is `[]int64{}`, not nil, because `upgradedWorld` compares the pending list's empty slice with it; naming no first migration lets 11201 pass once batch 24 merges, and the test asserts 11300 to 11304 appear in order among the migrations past 11200.
- **The four checks** (`internal/check/docs.go`, group `GroupDocs`; `internal/doc/checks.go` gives them the name reader and a re-split, and `Module` gains `Checks`, outside the row): `doc_versions_chain` (versions 1 to the current one, no gap and none past it), `doc_section_ids` (each version's ids as a split against the version before it gives them), `doc_refs_match` (the index against the current text's names, both ways) and `doc_approval_not_own` (no version approved by its own proposal's proposer). The two text checks skip a version whose text a redaction replaced.
- **The fixture script's world step** reports the world script's own exit status. It read `$?` after the basename substitution had reset it, so a failing world script was reported as "exited 0".

### Rulings and follow-ups

- **`doc_refs_match`'s leniency is accepted:** an arc's key and a ticket's are one kind, and the index may lack a state the text cites, as saving drops a state no workflow has.
- **Every version writer splits against the previous version,** as `core.go` does, because `doc_section_ids` re-splits each version against the one before it. B1d (doc.import's history) and B1b2 (approvals) owe this, or the check fails on the versions they write.

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestDesignTypeConfig` · `design_type_config` (`internal/workspace/designtype_test.go`) | keep | guard off; two mutants below |
| `TestDocsLeftOutOfStateRemaps` · `occupied_leaves_docs`, `remap_leaves_docs` | keep | each guard off. It runs `ticket_state_known` itself, since `World.Check` skips the config group in a world built by `New` |
| `TestInStatesLeavesDocs` · `states_leave_docs` | keep | guard off |
| `TestReviewRowsLeaveDocs`, `TestColumnWIPLeavesDocs` · `states_leave_docs` (`internal/ticket/docreaders_test.go`) | keep | the two files at their parent: `:107` (Review rows `[PA-1 PA-2]`), `:129` (409 `wip_limit_reached`) |
| `TestDocNeverParent` · `doc_no_parent` (`internal/ticket/design_test.go`) | keep | before the code: `:158` (link.add 201) |
| `TestDocTypeNotChangeable`'s new case, a document sent its own type | keep, a case | before the code: `design_test.go:127` (ticket.update 200) |
| `TestDesignTypeUpgrade` (`internal/doc/upgrade_test.go`) | keep | on the stub: `:84` "2 workspaces wait for their design type" |
| `TestUpgradeFromArcsWorld` (`internal/apitest/upgrade_design_test.go`) | keep | on the stub: `:51` "the app does not start on the upgraded database" |
| `TestDocChecks` (`internal/check/docs_test.go`) | keep | before `Module`'s `Checks` line: "after corrupting doc_versions_chain the failing checks are [], want [doc_versions_chain]"; each direction of `doc_refs_match` by itself, through the mutants below |

### Guards and mutants

The new guards' rows sit in the declaring package's `guardcases.txt`: `design_type_config` and `occupied_leaves_docs` in workspace; `remap_leaves_docs`, `states_leave_docs` and `doc_no_parent` in ticket, where `remap_leaves_docs`' rows name the workspace test. `doc_type_create` keeps its rows. The checks declare no guard.

Mutants, each restored and compared with `cmp`, all killed:

| Mutant | Killer |
|---|---|
| `remapcheck.go`: `ForType(typ).StateByName` back to `cfg.StateByName` | `TestDocsLeftOutOfStateRemaps` (`designtype_test.go:135`) |
| `ticketsByState` (`occupied_leaves_docs`): the design type's argument `""` | `TestDocsLeftOutOfStateRemaps` (`:105`, `state_in_use` with only the document in the state) |
| `remap.go`'s state map (`remap_leaves_docs`): the design type's argument `""` | `TestDocsLeftOutOfStateRemaps` (`:124`, the document moved to backlog) |
| `designTypeInUse`: `\|\| n == 0` to `\|\| true` | `TestDesignTypeConfig` (`:76`, config.change 200) |
| `designTypeTaken`: the legacy exemption's condition to `false` | `TestDesignTypeConfig` (`:67`, 422 `design_type_taken`) |
| `transition.go`'s `columnKeys` filter off | `TestColumnWIPLeavesDocs` (`docreaders_test.go:143`) |
| ticket.create's `DocParent` call off | `TestDocNeverParent` (`:161`) |
| link.add checking the target only | `TestDocNeverParent` (`:158`) |
| `updateRules`' design type branch off | `TestDocTypeNotChangeable` (`:127`) |
| `checkType` back to `(from == d) != (typ == d)` | `TestDocTypeNotChangeable` (`:129`) |
| `freeDesignType` ignoring types | `TestDesignTypeUpgrade` (`:91`, design-2) |
| the upgrade's early return for a set `design_type` off | `TestDesignTypeUpgrade` (`:95`) |
| the mark's `DELETE` matching nothing | `TestDesignTypeUpgrade` (`:87`) |
| `doc_section_ids`: `case resplit != nil:` to `case false:` | `TestDocChecks` |
| `doc_approval_not_own`: `=` to `<>` | `TestDocChecks` |
| `doc_refs_match`: "the text cites a name the index lacks" off | `TestDocChecks` (`docs_test.go:197`). It survived the test's first form, whose one corruption, PA-1 renamed PA-9, trips both directions |
| `doc_refs_match`: "the index holds a name the text does not cite" off | `TestDocChecks` (`:199`) |

### Checks

At `2aeede37`, the last commit with code or guard rows:

- `guard-check.sh` under `with-postgres.sh`, both engines: `./internal/workspace` 62 cases, `./internal/ticket` 202, `./internal/check` 28, `./internal/doc` 5, `./internal/link` 10, every case as expected. Its run with every guard on is each package's whole suite on both engines, with no PostgreSQL subtest skipped: workspace 141 passed, ticket 463, check 60, doc 52, link 9.
- Whole suites on both engines: `internal/focus`, `internal/item`, `internal/claim` and `internal/app` ok.
- The touched packages' callers on both engines (every package that imports, or whose tests import, `apitest`, `app`, `check`, `doc`, `link`, `ticket` or `workspace`, beyond those above): 23 packages ok, from `internal/api` to `tools/soak`; `internal/deps` has no tests.
- `gofmt -l .`: 0 files. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: 64 packages, ok.
- The fixture script's fix: `bash -n` clean, and its world step's form, run with a world that exits 3, reports "exited 3". The script has no check of its own, and the fixture was not remade.

### Commits

| Commit | What |
|---|---|
| `9fcdcb82` | `design_type`'s config pair, and R323's remaps leave documents out |
| `b512ce7a` | `InStates` leaves documents out of the ticket workflow's states |
| `9531a68d` | `InStates` leaves documents out of every category, the behind flags' backlog included |
| `369bcb1c` | `TestInStatesLeavesDocs` says what its backlog assertion pins |
| `c36df571` | `TestDocsLeftOutOfStateRemaps` runs `ticket_state_known` itself |
| `7a83dd03` | Needs me's Review rows, a column's WIP count and its refusal's list leave documents out |
| `9a32d858` | No path makes a document a parent or a child, and ticket.update sends a document no type |
| `92e05d1f` | `design_type.upgrade`, and a store with marks starts |
| `eb9d72c4` | `TestUpgradeFromArcsWorld`, its fixture and world script |
| `3649ef41` | The four document checks |
| `92a07e33` | The fixture script reports a failing world script's own exit status |
| `013b5cf0` | `TestDocChecks` fails `doc_refs_match` on each direction by itself |
| `2aeede37` | `remap_leaves_docs`' guard rows move to `internal/ticket` |
| `f4527a78` | The B3a section |
| `44da3ffd` | Review: turning `awaits_human` on or off leaves documents alone |
| (this record) | The B3a review |

### B3a review

**Verdict:** merge, with finding 1 applied. Findings 2 and 3 are design items for a fold. Finding 4 is owed when B3a meets B1c1's code, so it goes to the integration fold (R338). None of them blocks the merge.

**Direction.** It fits. The four checks, `design_type`'s pair and `design_type.upgrade` are the row's. The readers and parent paths follow R323, R327 and R331. The edits outside the row (`internal/doc/handlers.go`'s `Checks` line, `app.go`'s config writer) are recorded.

**Reconciled, not rerun.** The lane's guard-check logs stand at `2aeede37`, both engines, every case as expected: workspace 62, ticket 202, check 28, doc 5 and link 10. So do its PostgreSQL suites: focus, item, claim and app, plus 23 caller packages. `f4527a78` changes only this record, so that evidence holds for the head.

**The judged points**

- **The upgrade is safe and idempotent.** Each marked workspace is one system command: the mark's `DELETE` and the `config.changed` share a transaction. A workspace with no mark, or one whose `design_type` is already set, writes nothing. A second start writes no event (`upgrade_test.go:109`). The old tickets keep their type, state and version (`:104`; `upgrade_design_test.go:129`). `TestUpgradeFromArcsWorld` covers DT (`design-3`), DU (`design-2`), and PA and BASIC (none). The app starts on the upgraded store (`:51`), and the test then files DT-5 as `design-3`. The fixture holds no local path, email, host or handle. Its only person-like names are the demo's Basic, Lead and Pat.
- **`doc_section_ids` should pass on B1d's imported histories and B1b2's approvals.** B1d's `importVersions` splits each commit against the one before it and carries the highest id forward (`docs-b1d:internal/doc/transfer.go:97-110`). B1b2's approval splits against the current version with `usedIDs` (`docs-b1b2:internal/doc/proposed.go:284`). Those are the inputs `resplit` rebuilds. `approvalMoved`'s split (`:324`) only computes overlap and stores nothing. This is from reading the code, not a run; R338's integration fold runs it on an imported history.
- **Parent links.** `parent_id` is written only by ticket.create's insert, which runs `DocParent` on the parent first (`create.go:167`), and by `SetParent` (`parent.go:125`). `SetParent` is called by link.add, after `DocParent` checks both ends (`link/handlers.go:201`), and by link.remove, which clears the parent.
- **`doc_refs_match`'s leniency** is the coordinator's, and is accepted.

**Findings**

| # | Finding | Severity | Done |
|---|---|---|---|
| 1 | A reader still matched ticket states by name: `wait.AwaitsHuman` (`internal/wait/add.go`) left out arcs but not documents. Say a ticket workflow has a state named `document`, and `awaits_human` is turned on for it. Then the document in the design workflow's state of that name got an approval wait, and `World.Check`'s approval-wait check failed. | medium | applied at `44da3ffd`: guard `awaits_human_leaves_docs`, `TestAwaitsHumanLeavesDocs` (`internal/ticket/docreaders_test.go`). It is red on the parent at `:182` ("2 added; … the document PA-2 "document open"") and `:185` (the world check). It is green on both engines, and red on both with the guard off. |
| 2 | `design_type` can name a type that stored tickets have while types don't list it. Take a `spec` ticket, then drop `spec` from types: `design_type: "spec"` is accepted (200, probe on SQLite). That ticket now reads as a document with no `document` row, and setting the old name back is refused `design_type_in_use`. `design_type_taken` reads only types, and `design_type_in_use` counts only the old name's tickets. `freeDesignType` reads only types too, so the upgrade can pick a dropped name that tickets still have. DU's shape reaches this case. The arc pair has the same shape (from reading `arcTypeTaken` and `arcProblems`). | medium | for a fold: refuse a new design type name, and skip it in `freeDesignType`, when any ticket has it |
| 3 | `design_type`'s name isn't checked the way a type's name is. `"   "` and a name of 41 characters are both accepted (200, probe). `arc_type` is checked by `workflow.Validate`'s `v.name` (`validate.go:261`); `design_type` has no such call. | low | for a fold: one `v.name` call in `internal/workflow`, outside the row, and the field's doc tag |
| 4 | R335, ruled after B3a's briefs, says a version is redacted only when its text is redaction's marker, and that `doc_versions_chain` reports a damaged one. B3a's `redactedText` counts any text that doesn't open with `#` as redacted. That includes a saved text with blank lines before its first heading, which `splitFrom` accepts (`split.go:52`). Both text checks skip such a version. No check compares `body_hash`. Once redaction rebuilds names (R335), `doc_refs_match`'s comment that a redacted document "keeps the index its save built" is no longer true. | medium | for the integration fold: use B1c1's marker test (`internal/doc/store.go:127` there), have `doc_versions_chain` or a sibling check report a hash mismatch, and correct the comment |
| 5 | A few lookups of one ticket's state still read the ticket workflow for a document: ticket.get's `category` (`model.go:102`, `read.go:180`), `fields_stay_filled` (`update.go:162`) and `emptiedRequired` (`summary.go:481`). They judge one document against a ticket state of the same name. No set of tickets is miscounted. | low | a follow-up: `ForType` in `space.category` and in the two required-field reads |
| 6 | `designTypeTaken`'s comment says the legacy exemption lasts until the upgrade sets `design_type`. But 11304 marks only workspaces that have design tickets (R327). A workspace whose types name `design` but which has no design tickets keeps the exemption with no end. | low | text, for the fold that takes finding 2 |

**The other readers.** I grepped `InStates`, `StateByName`, category matches and state filters in SQL across `internal/`. The rest either read `ForType` (`wait/check.go`, `workspace/read.go:157`, `focus/check.go:325`, `ticket/rollup.go:89`, `entries.go:72`), count through `ticketsByState` (`config.go:229`, `:244`, `preview.go`), or read arcs, moves or seeds, which no document reaches.

**Mutants,** each restored and checked with `cmp` and a clean `git diff`, all killed:

| Mutant | Killer |
|---|---|
| The upgrade runs twice: the mark kept (`DELETE` to a no-op `UPDATE`), the set-`design_type` return off, and `freeDesignType` skipping the current name | `TestDesignTypeUpgrade`: `:109`, a second start wrote 2 events; also `:87`, `:95` and `:100` |
| `AwaitsHuman` counting documents again (the design type's argument `""`) | `TestAwaitsHumanLeavesDocs` (`:182`, `:185`) |
| `design_type` set to an existing type accepted (`inTypes := false`) | `TestDesignTypeConfig` (`:51`, config.change 200) |

**Checks at `44da3ffd`:** `TestAwaitsHumanLeavesDocs`, `TestColumnWIPLeavesDocs`, `TestTicketWorkflowEditsLeaveArcs`, `TestAwaitsHumanOnOccupied`, `TestAwaitsHumanOnAddsWaits` and `TestApprovalWaitLifecycle` pass on both engines (12 subtests). With `awaits_human_leaves_docs` off, `TestAwaitsHumanLeavesDocs` fails on both. `internal/wait`'s whole suite is ok on SQLite. Its PostgreSQL run takes about 12 minutes, so it is left to the merge's suites. `gofmt -l .` finds 0 files, and `go vet ./...` is clean. `check-api-drift.sh` finds no drift across 174 operations, and `TestImportGraph` passes over 64 packages.

## Wave 3 merge, part 2

B1c2 (needs updating, with its review and fold), then B1d (import and export, with its review and fold), then B3a (checks and the upgrade, with its review) merged onto design-docs-build, which held B1b2 and B1c1 (part 1).

### Conflicts and how each was resolved
| Merge | File | Resolution |
|---|---|---|
| B1c2 | `internal/doc/core.go` | doc.list's page loop is B1c2's, which already holds B1c1's measure-with-arcs: one loop sets each row's needs-updating count, skips a row without one under `needs=updating`, reads its arcs, and measures the row with both inside the same 16 KB budget (R333). B1c1's separate arcs loop, which measured before the flags were set, is gone. readDoc's `comment_layout` (B1c1) and the outline's cut order (B1c2) merged without a conflict. |
| B1c2 | `internal/app/dochooks.go` | One module with both: B1c2's `Bind` keeping the registry, its reference hook, the digest's docs line and the notices' per-agent kept line (R339), and B1c1's `redact.UseNamesRebuild(doc.RebuildRedacted)` (R335). `problem` left the imports, since the built hook no longer refuses. |
| B1c2 | `internal/api/document.go` | `DocReadOut` carries B1c1's `comment_layout` and B1c2's `sections_more` and `fix`, with B1c2's `names_more` wording, which covers the outline's head as well as a section. |
| B1c2 | `internal/doc/guardcases.txt` | Every row of both sides: B1c1's `doc_comment_agent_check` and `doc_mention`, and B1c2's `doc_refs_match`, `doc_agent_ask` and `doc_notice`. |
| B1c2 | API reference | Row by row: `doc.list`, `doc.refs` and `doc.stale` from B1c2; `doc.prefs` and `doc.save` from the branch (B1c1's `comment_layout`, B1b2's `edited` without `proposal` and the approval's note); `doc.read` is B1c2's outline wording with B1c1's two sentences, the comment layout and the damaged version's 500. |
| B1c2 | `internal/doc/store.go` | No conflict. rebuildRefs keeps B1c2's resolve filter (R336), and B1c1's `RebuildRedacted` goes through rebuildRefs, so a redaction's rebuilt names pass the same filter. |
| B1d | `internal/doc/store.go` | `newVersion` keeps B1b2's author, approver, session and proposal, and adds B1d's `ImportCommit`. saveVersion, still the one writer, inserts B1b2's columns and `import_commit` (through `nullable`). doc.import's versions are written through it, so each stores body_hash as its text's sha256 (R333). |
| B1d | `internal/doc/core.go` | No conflict: readHistory reads `import_commit` beside B1b2's approver, session and proposal columns. |
| B1d | API reference | `doc.history` and `doc.import` from B1d (an imported version's `import_commit`; no `stage`, R337; pictures not imported yet, R340); every row B1b2, B1c1 and B1c2 changed from the branch. |
| B1d | The appendix, the plan, `internal/cli/guardcases.txt` | No conflict: B1d's A2 rows, A3's import limits and the plan's item 9 sit beside the other packages' lines. |
| B3a | `internal/app/app.go` | No conflict: B1c2's notice clock (R339) and docs-line start check, and B3a's `doc.UseConfigWriter`. |
| All | This record | Package order: B1b2, B1c1, part 1's merge, B1c2, B1d, B3a, each with its review and fold, then this section. Each package appended its sections only, so each merge kept the branch's record and added the package's sections. |
| All | `api/openapi.json`, `web/src/api/schema.d.ts` | Git merged them without a conflict each time; `scripts/gen-api.sh` rewrote them from the merged registry with no change. |

Not in this merge: the ticket-making function createDoc and doc.import share (R337) is the integration fold's (R338), so createDoc and `newDocument` stay as each package left them. R341's points beyond B3a's review are the integration fold's too.

### Checks
Suites at `b1b16342`, both engines (go test -json under `BATON_REQUIRE_PG=1`; top-level tests, then engine subtests): api 21 (4), apitest 34 (71), app 19 (36), check 8 (52), claim 35 (68), cli 103 (140), client 27 (30), core 65 (110), digest 7 (12), focus 21 (18), httpapi 33 (46), link 3 (6), needs 41 (132), notice 10 (20), proposal 55 (134), redact 26 (110), ticket 154 (312), wait 24 (54) and workspace 40 (101) pass. Three skips by design: TestNeedsPartTimes, TestReadyAtScale, and TestRuntimeRoleCannotEditEvents on SQLite.

doc: 53 pass and one fails, **TestNeverKnownNameUnchanged**, on both engines: World.Check's `doc_refs_match` reports "its text cites operation ticket.frobnicate in h2, which its index lacks". The two packages meet here. B1c2's rebuildRefs leaves out an operation that never resolved (R336), and B3a's check wants the index to hold every name the text cites. R341 gives the fix, the check reading names through rebuildRefs' resolve filter, to the integration fold, so the merge leaves it for that fold.

guard-check ./internal/doc, proposal, ticket, check, workspace, notice, cli and wait: 532 cases, every case as expected. Four are `ok*`: `code_reissued` (as in part 1) and `wait_targets` · TestWaitTargetsChecked, both on both engines, each a 500 with the guard off, from code no wave 3 package touches. Of the eight packages' runs with every guard on, seven pass. doc's fails on TestNeverKnownNameUnchanged alone, as above.

gofmt none; go build and go vet ./... clean; check-api-drift none (174 operations) after each merge; TestImportGraph ok.

### Commits
| Commit | What |
|---|---|
| b6903043 | The merge of B1c2, with the conflicts resolved as above and gen-api |
| 3bcac971 | The merge of B1d |
| b1b16342 | The merge of B3a |

## Integration fold

Wave 3's integration fold (R338, R340, R341) on design-docs-build, from `47aa0e6c`: eight items, three follow-ups the fold found, gen-api, then every check. Each red is the item's test run with the item's change put back, or with a mutant where the behaviour already held, on SQLite unless it says otherwise. Each green is on both engines.

### Items
| # | What landed | Red | Green |
|---|---|---|---|
| 1 | `doc_refs_match` reads a text's names through the save's resolve filter (R336, R341): `check.DocUnresolved`, given by `doc.storedUnresolved`, so an operation or state that never resolved is in neither the index nor the check's expectation. DocRefsMatch's comment on redacted documents follows R335 (a redaction rebuilds their names). B1c2's guard is `doc_refs_marks_sections` (`stale.go`, `guardcases.txt`, appendix A6), so it and B3a's check no longer share a name. | At `47aa0e6c`, both engines: TestNeverKnownNameUnchanged, "cites operation ticket.frobnicate in h2, which its index lacks" | TestNeverKnownNameUnchanged, TestRefsMarkSections, TestDocChecks |
| 2 | doc.history shows an approval made with edits (R338): `document_version.edited` (11300, unreleased, changed in place), set by `approve` through `newVersion`, read by readHistory into `DocVersionRow.Edited`; the plan's row, the reference row, gen-api | Mutant, the approval's `Edited` not carried: TestDocEditedApproval, "Edited:false … want Edited:true" | TestDocEditedApproval, TestApprovalRecordsSession, TestDocHistoryBudget, TestImportVersionOneAndHistory, TestRedactDocument |
| 3 | An edited approval with a stale `expected_version` is refused in the document's words (R338): CheckVersion's case for an edited proposal, whose fix reads the version, carries the edits into it and approves again | The case disabled: TestEditedApprovalStaleWords gets "PA-P1 was made against version 1…" | doc, core and proposal, `-run Version\|Conflict\|Approv` |
| 4 | One ticket-making function (R337): `newDocument` in `transfer.go` records `ticket.created` and the `about` links' `link.added` for doc.create and doc.import. World.Check now ends TestDocSectionTextWhole, TestDocNamesMore and TestDocHistoryBudget; every other create and import test already did, but TestDocVersionDamaged, which damages a version on purpose. | Mutant, `ticket.created` carrying another title: World.Check, "a ticket row that its events do not rebuild", in TestRestoreKeepsVersions (create) and TestImportVersionOneAndHistory (import) | doc and check, whole |
| 5 | B3a's `doc_section_ids` on an imported history and after an approval with edits (R337, R341): no code change. TestImportVersionOneAndHistory and TestDocEditedApproval end in World.Check, which runs the four checks; both pass | Mutant A, the import splitting each commit from scratch: TestImportVersionOneAndHistory fails only at World.Check's `doc_section_ids`, "version 2 holds [h2 h3]; its splitter derives [h1 h2]". Mutant B, an edited approval storing two sections' ids swapped: TestDocEditedApproval fails only there, "[h1 h3 h2]; … derives [h1 h2 h3]" | both tests |
| 6 | B3a's review items (R341): `design_type` and `arc_type` refuse a name stored tickets have, even one `types` no longer lists, and `freeDesignType` skips such names; `design_type`'s name is checked as a type's (not blank, at most 40 characters); B3a's checks read a version as redacted only by redaction's marker; `summary.update` judges a single ticket by its own workflow, as ticket.get and ticket.update already did; the legacy exemption's comment | Each change put back alone: TestDesignTypeConfig gets 200, not 422 (design and arc); a blank and an over-long `design_type` pass; TestDesignTypeUpgrade "design-3, want design-4"; TestDocChecks "failing [] want [doc_refs_match]" for a text with a blank line before its heading; TestDocJudgedByOwnWorkflow "required_fields_missing". Mutant, ticket.get's read without the arc workflow: category "review", want "backlog" | workspace, doc, ticket, redact, check's TestDocChecks |
| 7 | doc.export names a redacted attachment `redacted`, never by its original name (R340): exportDoc reads `redacted_seq` and a name that is redaction's marker. TestExportNamesRedacted: five pictures, two sharing bytes whose content is redacted, one whose name alone is, one whose bytes alone are marked, and one left. TestAboutLinksMade: doc.create and doc.import with `about` each leave one link | Item 7 put back: the export names three pictures by the marker and one `draft.txt`. Mutants: `redacted_seq` not read, `draft.txt`; the marker name not read, plan.txt by the marker. The links' loop over no keys: "PA-2 holds 0 links to PA-1, want 1", and PA-3 | both tests, and doc's and redact's export, restore and import tests |
| 8 | Text (R338): appendix A7's line E and the plan's section 12 say agent checks read proposal reasons, comments and their own notes; the reference's doc.save row gains the 409 `version_conflict` for a stale edited approval | (text) | (text) |

### Follow-ups the fold found
| What landed | Red | Green |
|---|---|---|
| `design_type_taken`'s free name skips the types stored tickets have, as `design_type_in_use`'s refusal of a held name and `freeDesignType` do: designTypeTaken reads the workspace's ticket types when it refuses. TestDesignTypeConfig: with a ticket of the type design-2 and `types` newly naming design, the refusal offers design-3 | Mutant, held names not skipped: "such as \"design-2\"" | TestDesignTypeConfig, TestArcTypeNamedByTypes, TestDesignTypeUpgrade |
| The type refusals agree in number: "1 ticket has the type \"spec\" and would be read as a document", and as an arc; the in-use counts the same | Mutants, always plural: TestDesignTypeConfig at the design refusal, then at the arc one | the same |
| `doc_versions_chain` reports a damaged version, a text that is neither the one saved (its sha256 is not body_hash) nor redaction's marker (R335); the plan's section 3 says so. TestDocVersionDamaged runs the check on the marker (passes) and on the damage (reports "version 1: damaged") | Mutants: the damage not read, "<nil>, want version 1 damaged"; the marker read as damage, "1 found: … version 1: damaged" | TestDocVersionDamaged, TestDocChecks |

Tests: TestExportNamesRedacted, TestAboutLinksMade, TestEditedApprovalStaleWords keep; the follow-ups' cases are merged into TestDesignTypeConfig and TestDocVersionDamaged.

### Checks
Suites at `2d920ae6`, the 20 packages and workflow, both engines (`go test -v` under `BATON_REQUIRE_PG=1`; top-level tests passed, then SQLite and PostgreSQL subtests passed): doc 56 (49, 49), proposal 55 (49, 49), redact 27 (27, 27), needs 41 (37, 37), notice 10 (10, 10), digest 7 (4, 4), ticket 155 (137, 137), check 8 (8, 8), workspace 40 (37, 37), wait 24 (24, 24), link 3 (3, 3), focus 21 (7, 7), claim 35 (34, 34), cli 103 (19, 19), client 27, core 65 (52, 52), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32), app 19 (18, 18) and workflow 50: 834 top-level tests, every package ok. Skipped by design: TestNeedsPartTimes and TestReadyAtScale (the scale runs), and TestRuntimeRoleCannotEditEvents' SQLite subtest (PostgreSQL's roles). The same packages pass on SQLite alone, with no cluster.

guard-check ./internal/doc, proposal, ticket, check, workspace, notice, cli and wait: 532 cases in 8 packages, every case as expected, and every package passes with every guard on. Four are `ok*`, as at the merge: `code_reissued` · TestCollectAfterReissue and `wait_targets` · TestWaitTargetsChecked, both on both engines, each a 500 with the guard off, from code wave 3 doesn't touch.

gofmt none; go vet ./... clean; check-api-drift none (174 operations) after gen-api; TestImportGraph ok on both runs.

### Commits
| Commit | What |
|---|---|
| 746f58b9 | Item 1 |
| 4fc460c4 | Item 2 |
| bdc9aa33 | Item 3 |
| ad9cc41b | Item 4 |
| 26d0018a | Item 6 (item 5 needed no code) |
| 4334e0a6 | Item 8 and the doc.save row |
| bdc178ef | Item 7 and TestAboutLinksMade |
| 7f56d4fb | `doc_versions_chain` reports a damaged version |
| 6f1fbf6a | The free name skips held types; "1 ticket has" |
| 2d920ae6 | gen-api for `design_type`'s doc tag (item 6) |

## Server review

The review of design documents' server side, waves 1 to 3 as merged and folded (BAT-19, R341's step 4): `a4dbc75b..c69a54ef` over `internal`, `cmd`, `scripts` and `api`, read across the packages, where they meet.

**Verdict: ready for the screens and the acceptance work.** No finding blocks. Finding 1 is an install order for the coordinator; findings 2 to 5 go to a fold or the acceptance run.

**Direction.** The server does what the owner decided. BAT-D47: `membership.doc_comments`, set by `doc.prefs` and carried as `doc.read`'s `comment_layout`; drawing beside or under is the screens'. BAT-D48 is the web's; the server gives `doc.history`'s diff by section and by word. BAT-D49: create, save, approval, restore and import each write a version through the one writer. BAT-D50: Baton's ask is read from the names index for the document's agent, on the notice, the digest and `session.start`; Ask for an update… is a person's on the web. BAT-D51: `doc.list`, newest change first, with `arc`, `author`, `needs=updating` and `q`. BAT-D52: an agent approves with `doc.save` and `proposal` at Edit and approve, never its own proposal from any session, and denial stays a person's. BAT-D53: `doc.import` with optional history. The one gap is the import's pictures (R340, B1d2), and `doc.import`'s summary says they are not imported yet.

### Findings
| # | Finding | Severity | Verdict |
|---|---|---|---|
| 1 | **Install order with batch 24's 11201.** Both merge orders give one tree with no conflict (`git merge-tree` each way gives the same tree), and on a store at 11200, 11201 runs before 11300 to 11304, which touch other tables (11300's triggers already read a NULL as false). But the store refuses a migration out of order: the goose provider is made without `WithAllowOutofOrder` (`internal/store/migrate.go:40-42`), so a store that ran 11304 refuses a later build that adds 11201 | medium | Coordinator: batch 24 installs before design documents, as TestUpgradeFromArcsWorld's comment assumes; otherwise 11201 needs a number above 11304 |
| 2 | `doc_refs_match` doesn't judge a document whose current text is redaction's marker, so a redaction that leaves the old names in `document_ref` passes every check: mutant M2 passes doc's suite and World.Check, and only TestRedactDocument's table scan kills it | low | Fold: for a marker text, the check expects an index holding only what the marker cites |
| 3 | `doc.ask`'s note is carried in `doc.update_asked`'s payload, whose object is the document. Redaction registers `document_ask.note`, but no test redacts an ask's note and checks that event; TestRedactDocument covers versions, comments, the title and a proposal's body | low | Fold: an ask in TestRedactDocument |
| 4 | No replay or check covers `document_comment`, `document_ask`, `document_comment_mention` or `document.agent_actor_id` against `doc.commented`, `doc.update_asked` and `doc.agent_set`. Versions and the names index are checked (`doc_versions_chain`, `doc_section_ids`, `doc_refs_match`, `doc_approval_not_own`), and a document's ticket and links rebuild from their events (R324) | low | Fold: a replay check of comments and asks, as entries and waits have |
| 5 | `doc.list` at 200 documents (plan, section 11) has no measurement in this record | low | Acceptance run: `doc.list` at 200 documents on PostgreSQL |

**Security across packages** (read at the lines named):
- **One writer.** The only `INSERT INTO document_version` is `saveVersion` (`internal/doc/store.go`), which create, save, approval, restore and import call. `document.current_version` is set there; `core.go` sets it otherwise only with the guard `doc_versions_chain` off.
- **No agent approves its own edit.** The proposal hook refuses `own_proposal` below the floor and above it, by the actor every session of the agent shares (`internal/proposal/hook.go`, `refusesOwn`); Needs me's Approve rows leave the proposer out (`needs.go`); `doc_approval_not_own` checks stored versions. An agent saves only with `proposal` (`RequireHuman`); `edited` is a person's; `proposal.create` refuses `doc.save` (R325); restore, ask and `doc.agent.set` are web only.
- **Viewers and non-members.** Reads take viewer access, writes writer access, and `doc.prefs` the caller's own membership, 400 outside it.
- **Redaction** reaches a version's text, headings and note, a comment's quote and body, an ask's note, the title through the ticket, a proposal's stored body and the events through the event pass, and rebuilds the names index (R335). `document.repo_path` is exempt, linted in the request. Findings 2 and 3 are its gaps in the checks and tests.

**The upgrade.** TestUpgradeFromArcsWorld passes on both engines at `c69a54ef`. Finding 1 is the order with 11201.

**Budgets and cost.** A3's reads are measured by TestDocSizes, TestDocCommentSizes, TestOutlineAlwaysFits and TestDocHistoryBudget, which pass at the fold. The docs line's query bound (24 queries for the first line, 2 for the kept one, at 10 documents in each of 3 workspaces) doesn't depend on the engine. On PostgreSQL, TestDocsLineQueryBound passes in 3.1 s and TestDocsLineCheapWithoutDocs in 3.2 s, each with its world built. A reply's own share isn't timed apart, so its cost on PostgreSQL is inferred from the query counts. `doc.list` reads the page's needs-updating flags in one call to the hook (finding 5).

**Text.** R114 holds in the plan, the appendix, the reference's document rows and the comments touched. The one "not yet" is `doc.import`'s pictures (R340).

### Applied
| What | Red | Green | Commit |
|---|---|---|---|
| TestDocChecks' `version()` hashes a given text as saved, and `corrupt()` asserts that each corruption changes its own check's finding alone, even when an earlier one already trips that check | The stronger test with the old helper, SQLite: "corrupting doc_section_ids changed the findings of [doc_section_ids doc_versions_chain]" | check, both engines | d189e8a6 |
| `arcTypeTaken`'s free name skips the types stored tickets have, as `designTypeTaken`'s does (R341); TestDesignTypeConfig's case | TestDesignTypeConfig, SQLite: "such as \"arc-2\" … want one arc_type_taken offering arc-3" | workspace, both engines | d7a2f1d8 |

### Mutants
Each was restored from its copy, `cmp` found them equal, and the tree was clean after. Runs on SQLite.

| # | Where two packages meet | Mutant | Killers |
|---|---|---|---|
| M1 | B1b2's `doc.propose` and B1c2's asks | `doc.propose` calls `CloseAsks` with no sections | TestProposeClosesAsks, TestBatonAsksDocAgent |
| M2 | B1c1's redaction and the names index | `RebuildRedacted` returns at once | TestRedactDocument alone ("Quillbornhaven is still in [document_ref.name]"); doc's suite and World.Check pass (finding 2) |
| M3 | A save or an approval and B1c2's needs updating | `rebuildRefs` keeps a changed section's seen mark | TestRefsMarkSections, TestTicketCloseMarksSection |

`closeAsks` is called by `doc.propose`, not by an approval (R330, R336), so M1 sits there.

### Checks
- check and workspace, both engines (`go test -v` under `BATON_REQUIRE_PG=1`): 48 top-level tests pass, none fail, 73 SQLite and 73 PostgreSQL subtests.
- TestUpgradeFromArcsWorld, TestDocSizes, TestDocCommentSizes, TestDocsLineQueryBound and TestDocsLineCheapWithoutDocs on both engines: pass.
- gofmt none; go vet ./... clean; check-api-drift none (174 operations); TestImportGraph ok.
- The integration fold's runs, reconciled from its logs rather than rerun: 834 top-level tests in 21 packages, 571 SQLite and 572 PostgreSQL subtests, no failure in either log; the skips are the three by design; drift none at 174.

### Commits
| Commit | What |
|---|---|
| d189e8a6 | TestDocChecks' `version()` and `corrupt()` |
| d7a2f1d8 | `arcTypeTaken`'s free name skips held types |

## B2a. Docs and a document's page

**State (2026-11-08):** built in six lanes on `docs-b2a` from `47aa0e6c` (every server package of waves 1 to 3 merged). Product-wide (R147). Every end check passes on a binary built with the UI at `13314785`. What waits for B1e's reads (R343) is listed under "For the lane after B1e".

### Premise rechecks

| Plan's or brief's claim | Where | State |
|---|---|---|
| doc.read without `section` gives the head and outline; with it, the section's text from its heading line, its open comments and its names | `internal/doc/core.go:354, 372, 404-424` | holds: the page reads the head, then each section (`readWhole`) |
| A section's comments, open and resolved | `internal/doc/core.go:408-411` | drifted: doc.read lists open comments only, at most 10 a section, and still lists a resolved thread's replies. The page drops a reply whose thread is not listed; the Resolved tab waits for B1e's doc.comments |
| The outline's `open_comments` | `internal/api/document.go:55` | holds: open threads, so the head's button, the meta line and the Open tab agree |
| doc.prefs | `internal/api/register.go:1146-1148` | holds: Access Self, Floor, so a viewer may save where comments sit (182 tests it) |
| Names with their state | `internal/doc/core.go:441`; `internal/doc/store.go:232-241` | holds for tickets and arcs: they show as chips. Decisions keep the peek button; operations, states and files stay text |
| A section per heading | `internal/doc/split.go:96` | holds: the capture world's text opened with "# Guest checkout" and so had 6 sections against the design's 5; the world's text now starts at "## The problem", with no server change |
| A picture's address | `web/src/lib/attachments.ts:88-94`; `AttachmentRow` | drifted: attachment.list's rows name no ticket, so the page gives each its document's ticket |
| Linked here is inbound | `head.arcs`; link.list; doc.refs is outbound | holds for arcs and linked tickets; a decision whose Look first names the document has no inbound read (B1e) |
| A comment's mention in FYI | `web/src/lib/needs.ts:360` | drifted: a `doc_comment` row linked to its ticket's entry; it now opens the document at the comment (R329) |

### What landed

- **Lane 1** (`d4ef8b29`, `16439251`): the routes `/w/:ws/docs` and `/w/:ws/docs/:key`; Docs in the app bar after Board; the docs client (`web/src/lib/docs.ts`); Docs as one list, newest change first, with search, the Arc, Author and Needs updating filters and the empty state. A phone's filter menus stay on its screen.
- **Lane 2** (`bfbe72a6`): a document's page: the head with Comments: Beside or Under, folded (hidden below 1,100 pixels, saved through doc.prefs, read from `comment_layout`), About, the outline, sections with their pictures and Needs updating marks, comments beside, under and folded with threads, Reply, Resolve and Reopen; a viewer reads and never writes; refusals in the house style; FYI's comment mention opens the document at the comment.
- **Lane 3** (`0477e127`, `c5300a4e`, `9572eb50`): All comments from the head, a column beside the text, under it below 1,100 pixels and a Dialog on a phone, with its open threads by section; a section's pictures load; a viewer's choice of where comments sit is saved.
- **Lane 4** (`6cb1dfa4`): a resolved thread's replies leave with it; the docs screens in `zz-screens`; Docs' empty state box, the document's crumbs, and Reply and Resolve with their icons.
- **Lane 5** (`fdd68dd1`): a section's tickets and arcs as chips with their state (`web/src/lib/docNames.ts`, Markdown's `names`); Linked here; the outline marks the section on screen; the capture world's text.
- **Lane 6** (`e7318462`, `13314785`): Linked here shows a failed read as the house's notice with Try again, keeping the arcs doc.read named; the narrow outline row's icon.
- **Left out:** New document, Edit and More (R342), History (B2b), Import… (B2c). Linked here lists no decisions; there were none to take out.

### Tests

| Test | Grade | Red run |
|---|---|---|
| 180-docs (3 desktop, 3 phone), with axe | keep | lane 1: red against the UI with no route |
| 182-doc-comments (9 desktop, 8 phone), with axe | keep | lane 2: red with no route. Lane 3: the picture (naturalWidth 0) and a viewer's prefs (400). Lane 5: chips, Linked here and the outline mark, 6 failed. Lane 6: the failed read, 2 failed (desktop and phone: the notice not found) |
| 183-all-comments (3 desktop, 2 phone), with axe | keep | lane 3: 5 failed (no All comments). Lane 4: after Resolve, "Expected: 2 Received: 3" on desktop and phone |
| `docs.test.ts` (19) | keep | lane 3: five tests that had never run red, each red through a mutant. Lane 4: "groups replies…", 1 failed with the fix removed. Lane 6: `readWhole` dropping names, `chipNames` keeping tickets only, `linkedHere` reading a link from the wrong end: each 1 failed, 18 passed |
| `docNames.test.ts` | keep | lane 5: red on a real bug first (a regular expression's `lastIndex` kept after `test`), fixed |

### Pictures

The lead's view (pat's for the read-only document, a viewer) in Project A, Slate light and Graphite dark, at 1280 x 800 and 390 x 844, each beside its design view (docs.html, doc.html, design-docs-phone.html), retaken on the final UI and read: Docs full and empty; a document with comments beside, under and folded; All comments; the read-only document. They are not committed.

| Difference | Cause |
|---|---|
| No Resolved tab or "1 resolved comment"; no comment "on version 4" with its old text; a thread resolved in this visit stays in Open, marked resolved, with Reopen | B1e (doc.comments) |
| The meta line without "saved by lead 2 h ago" | B1e (saved_by, saved_at) |
| About shows keys only, not their states | B1e |
| Needs updating without what changed, the agent Baton asked, or its buttons | B1e |
| Chips without the design's `.changed` edge | B1e (what changed) |
| Linked here names keys without titles; a linked ticket reads "Links to this document", not "Links to section 3" | head.arcs and link.list send keys, and a link joins tickets, not a section |
| Linked here has no decision row | B1e (decisions whose Look first names the document) |
| No New document, Edit, History, More or Import… | R342, B2b, B2c |
| All comments on a phone is the house Dialog, not a bottom sheet; the house + button floats over the comment column and, on a phone, the text | accepted as the house's |
| The outline below 1,000 pixels opens in place; a phone's filter menus sit under the tools row | accepted (R343) |
| The crumb reads "PA · Project A" | the house's workspace label |
| A picture has no caption or frame; a section with threads also shows a Comment button | the house Markdown; lane 2's choice |

### Checks

On a binary built with the UI at `13314785` (CGO_ENABLED=0), 2026-11-08, each gated on load:
- the web typecheck: clean;
- Vitest, the full run, `--maxWorkers=2`: 150 files, 1330 tests passed;
- `npm run build`: passes its bundle check (8 files, nothing inline, nothing from another origin);
- the web guard-check: 188 cases as expected;
- Playwright, 180, 182, 183, 47, 105 and p01, desktop and phone, `--workers=2`: 44 passed (24 desktop, 20 phone);
- WebKit, 180, 182 and 183 at 1280, through a scratch config (deleted): 15 passed.

### For the lane after B1e

1. All comments' Resolved tab, "Resolved by", Reopen on older threads, and a `#comment` link past a section's first 10 open comments (doc.comments).
2. The meta line's "saved by" (saved_by, saved_at); About's keys with their states; Needs updating's what changed, with its buttons; the chips' `.changed` edge.
3. Linked here's decisions whose Look first names the document.

### Commits

| Commit | What |
|---|---|
| `d4ef8b29` | Docs, with Docs in the app bar |
| `16439251` | Docs' filter menus on a phone; 180 flags a section |
| `bfbe72a6` | A document's page with its comments; FYI opens a comment |
| `0477e127` | All comments |
| `c5300a4e` | A section's pictures load; a viewer's choice is saved |
| `9572eb50` | All comments leaves room under its last thread |
| `6cb1dfa4` | A resolved thread's replies leave with it; the docs screens; the empty state, crumbs and icons |
| `fdd68dd1` | Chips, Linked here and the outline mark |
| `e7318462` | Linked here's failed read |
| `13314785` | The narrow outline row's icon |
| (this record) | The B2a section |
| `9f8960fe` | Review: closing All comments' column gives focus back to the head's button |
| `b9d339b7` | Review: 183 asserts the Comments choice hides at 1,050 pixels |
| `e8a21104` | Review: that focus goes back without scrolling the page |
| (this review) | The B2a review |

### B2a review

**Verdict:** merge, with findings 1 and 2 applied. Findings 3 and 4 go to a fold lane; 5 and 6 are recorded here. None blocks the merge.

**Direction.** It fits. D47: comments sit beside by default (`commentPlace` returns the choice, else beside); the choice is saved through doc.prefs and read back as `comment_layout`; below 1,100 pixels both the stylesheet and `commentPlace` put comments under and hide the choice; a phone is always under; All comments opens from the head. R329: FYI's `doc_comment` row opens `/w/:ws/docs/:key#comment-<id>`, and the page opens at that comment, unfolding its section. A viewer reads and never writes (182's and 183's viewer tests).

**Reconciled, not rerun.** `a9cda95b` changes only this record, so the lane's checks on the UI at `13314785` hold for its head. The counts agree: 180 has 3 desktop and 3 phone tests, 182 has 9 and 8, 183 has 3 and 2, which is 28; the end check's 44 adds 47, 105 and p01. WebKit's 15 is 3, 9 and 3. No spec skips a test.

**The pictures.** Read beside their design pages: at 1280 in Slate light, the document beside, All comments, under and folded with one opened, the viewer's page and Docs full; Graphite dark at 1280 (the document beside at full scale, the composite's middle); and at 390, the phone composite and All comments' sheet in Graphite dark. The 390 sheets one by one and Docs empty at 1280 were seen only inside the composites. Every difference is in the lane's table except findings 5 and 6.

**Findings**

| # | Finding | Severity | Done |
|---|---|---|---|
| 1 | Closing All comments' column from its close button left focus on the page's body, since the button leaves with the panel. The phone's sheet, the house Dialog, gives focus back. | medium | applied at `9f8960fe` and `e8a21104`: focus goes back to the head's All comments, without scrolling the page. 183's second test closes the column from the keyboard and asserts it; red on the lane's binary ("Received: inactive"), green on one built with the change |
| 2 | Nothing tested the choice hiding between 700 and 1,099 pixels: a mutant that shows it there passed 182 and 183 on desktop and 182 on the phone | low (test) | applied at `b9d339b7`: 183 asserts it hidden at 1,050; red against the mutant, green on the lane's binary |
| 3 | When the last section is short, the outline never marks it: scrolled to the end, or opened at `#<last section>`, it marks the one before. The last section's top stops at 529 pixels of 800 at 1280 (537 at 390), below the 40 % line. Marking the last section at the page's end would break a link to the section before it, which 182 asserts, so the rule needs a choice | medium | fold lane |
| 4 | A failed attachment.list read is silent: a section's pictures would not load, and nothing says why, where Linked here shows the house notice with Try again (INFERRED for a document with pictures: the probe's routed failure on one without them showed no notice) | low | fold lane, with where the notice sits |
| 5 | On a phone, All comments sits beside the title and wraps it to two lines; design-docs-phone.html puts the title on one line and the head's buttons in a row under it | low | left: the house Page's actions slot; the row comes with History and Edit (B2b, B2d) |
| 6 | The pictures never show the meta line's agent ("plan-1, Agent") or a comment's quote, which the page draws (`Doc.tsx`, the meta line and `c.quote`): the capture world's document has no agent and its comments no quote | low | recorded here |

**Accessibility, measured on the lane's binary.** On a phone every control in the page is at least 44 pixels, except the crumb "Docs" (34 wide, the house's crumbs) and chips inside a sentence (inline links). Desktop controls keep the house's heights (28 to 36). Tab reaches Reply, Resolve, the chips and the Comments choice. A screen reader hears "All comments, 3 open", the chip as its key and state ("PA-9 wont-fix"; `toHaveAccessibleName` passed, so nothing changed), and a "Show comments" group of Beside and "Under, folded". axe runs clean in each of 180, 182 and 183.

**Behaviour.** `threads()` drops a reply whose thread doc.read does not list, and a reply to a reply joins its thread. The chips match whole names only, never inside a link, code, a button or a slot already made.

**Mutants** (each restored, the file then compared with `git show HEAD:` by `cmp`, equal)

| Mutant | Killed by |
|---|---|
| The comment column under the text at 1280: `.margin` one column, its threads in column 1 | 182, "A document reads as its sections…", desktop: "the thread sits beside the text" (1 failed, 8 passed) |
| The Comments choice shown from 700 to 1,099 pixels | nothing before `b9d339b7` (182 and 183 desktop, 12 passed; 182 phone, passed); after it, 183's "Below 1,100 pixels…" at `doc-comment-mode` |
| `CODE` left out of the names' skip list | `docNames.test.ts`, "makes a slot of each whole name…" (1 failed, 2 passed) |

**Checks,** on the tree at `b9d339b7`: the web typecheck, clean; Vitest on `docs`, `docNames`, `needs` and Markdown, 7 files and 126 tests passed; `npm run build` passes its bundle check; Playwright 180, 182 and 183, desktop and phone, `--workers=2`, on a binary built with that UI: 28 passed. At `e8a21104`: the typecheck, clean; 182 and 183, desktop and phone, on a binary rebuilt with it: 22 passed.

## B1e. What the screens read

**State (2026-11-08):** built from `c69a54ef` (the server side, merged and folded) with R343's four reads, doc.read's own fix, and a sixth item the coordinator added: the decisions whose looks name the document. Not yet reviewed.

### Premise rechecks

| Claim | Where | State |
|---|---|---|
| doc.read lists a resolved thread's replies as open comments | `internal/doc/core.go:354` (`sectionParts`): any comment whose own `resolved_seq` is NULL; resolve marks the first comment alone (`comments.go:246, 282`) | holds; fixed (item 5) |
| DocComment has no `resolved_at` | `internal/api/document.go:81-90`; `11301_document_comment.sql:18` keeps `resolved_seq`, an event's seq | holds: the time is the resolving event's `at`, joined, with no migration |
| doc.read's head has no saver | `DocReadOut`; `loadVersion` (`store.go:106-110`) already reads the saver's handle and `created_at` | holds |
| About gives keys alone | `about` (`core.go:220`) | holds; states read with `tickets`, as a section's names read them, and `decision.state` |
| doc.stale words a change by kind alone | `say` (`stale.go:435`): a ticket "closed" after a reopen too, an arc "'s plan moved" | holds; the reference hook (`internal/app/dochooks.go:69`) gives a seq per name, so the words are read from the event at that seq |
| decisions can be found by their looks without a migration (item 6) | `08007_decision_about_looks.sql`: `decision.looks` is JSON text, with no index | holds: a `LIKE` on the workspace's decisions finds the candidates and the look's path decides; no index, no migration |

### What landed

- **`doc.comments`** (`threads.go`), `GET /v1/workspaces/{ws}/docs/{doc}/comments`, read scope, a viewer included: the threads oldest first, `state` open or resolved (both when absent), `section` by id; each thread is its first comment with its section, `resolved_by` and `resolved_at`, and its replies under it, never as threads of their own. A page holds whole threads within 24 KB, at most 100; a first thread too long alone has its replies cut and counted in `replies_more`. `thread` reads one thread named by any of its comments, and `cursor` then pages its replies, one at least a page. `commentRows` is the one comment reader, which doc.read's section uses too.
- **doc.read's fix:** a section's comments are its open threads' (`COALESCE(root.resolved_seq, dc.resolved_seq) IS NULL`), so the open count and the comments listed agree.
- **Who saved:** the head's `saved_by` and `saved_at` are the version read's, the current one unless `version` names another; an approved edit's saver is its proposer.
- **About's states:** `states`, by key, for each arc, ticket and decision of the head that has one.
- **What changed:** with `section`, `needs_updating` carries the section's changed names from `changedNames`, the reading doc.stale and the outline's flags use, each worded by `changes`, which doc.stale now uses too: a ticket or arc `done`, `closed` or `reopened` (from the move's states), an arc `sent_back` or `plan_approved` (out of review), a decision `answered`, `answered_again` (an answer before the one that changed it), `withdrawn`, `superseded` or `reopened`, a state or operation `gone`; 5 names, then `changed_more`. `asked` is the document's agent, whom Baton asks for a section needing an update (behind `doc_agent_ask`, as doc.stale's ask), and stays while the agent's proposal waits, as the design's Needs updating box says it. doc.stale's words change with it: "PA-1 reopened", not "PA-1 closed".
- **Linked here (item 6):** without `section`, `linked` lists up to 10 decisions whose looks have the path `/w/{ws}/docs/{doc}` (any host, with or without a `#section`), by number, each with its key, question cut to 80 bytes, and state.
- **The 4 KB outline:** `fitOutlineMore` drops the states first, then `linked` (counted in `names_more`), then as before.
- The A2 rows for `doc.read` and `doc.comments`, A3's rows, the reference rows, the `huma.go` mount, `api_test.go`'s table, and gen-api (175 operations).

### Tests

Red: the new tests on SQLite with the API types, the registry row and a `doc.comments` stub returning no threads, before the code. Green: both engines. Each ends with `w.Check`.

| Test | Grade | Red run |
|---|---|---|
| `TestDocCommentsThreads` | keep | "h2 counts 1 open threads and lists [the reply, the open thread], want … alone"; "resolved threads [], want [first<reply]" |
| `TestDocCommentsPages` | keep | "page 0 is 14 bytes with 0 threads, want some within 24 KB" |
| `TestDocReadSavedBy` | keep | "the head reads version 2 saved by "" at 0" |
| `TestDocAboutStates` | keep | "About's states map[], want map[PA-1:wont-fix PA-2:idea PA-D1:open]" |
| `TestDocNeedsUpdatingSays` | keep | "PA-2's h2 needs updating: none, want [{decision PA-D1 answered}] asked "plan-1""; "doc.stale says [PA-D1 answered PA-1 closed …], want … PA-1 reopened" |
| `TestDocLinkedDecisions` | keep | its first run failed in the test (looks sent outside `fields`, 400); its red is mutant M8, on both engines |

`answered_again` has no test: no operation answers a decision twice in a test world without a supersession, which reads `superseded`.

**Mutants** (each restored and proved with `cmp` against HEAD; each killer failed on both engines):

| Mutant | Killer | Failure |
|---|---|---|
| M1 doc.comments lists replies as threads | `TestDocCommentsThreads` | "open threads [reply, b, c], want [b c]" |
| M2 `saved_by` missing | `TestDocReadSavedBy` | "saved by "" at …" |
| M3 About's states missing | `TestDocAboutStates` | "About's states map[]" |
| M4 doc.stale's words apart from `changes` | `TestDocNeedsUpdatingSays` | "doc.stale says [PA-D1 closed PA-1 closed …]" |
| M4b Needs updating's words apart from `changes` | `TestDocNeedsUpdatingSays` | "[{decision PA-D1 changed}]" |
| M5 doc.read's section without the thread's state | `TestDocCommentsThreads` | "lists [reply, b], want [b] alone" |
| M6 a look matched by path prefix | `TestDocLinkedDecisions` | links PA-D3, whose look names another document |
| M7 `asked` never set | `TestDocNeedsUpdatingSays` | "asked "", want … "plan-1"" |
| M8 `linked` never read | `TestDocLinkedDecisions` | "the head links []" |
| M9 `resolved_at` not read | `TestDocCommentsThreads` | "resolved by "lead" at 0" |
| M10 a page never ends at a thread | `TestDocCommentsPages` | "page 0 is 50020 bytes with 10 threads" |

What changed cannot be computed apart from doc.stale's reading as built: both reads call `changedNames` and `changes`; M4 and M4b separate the wording on each side, and each is killed.

### Checks

At `2f606bd4`: `gofmt` none; `go build ./...`; `go vet ./...` clean; `check-api-drift` none (175 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`; top-level tests, then SQLite and PostgreSQL subtests passed): doc 62 (55, 55), needs 41 and 1 skipped by design (39, 39), redact 27 (27, 27), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32); none failed. `guard-check.sh ./internal/doc` on both engines: 179 tests passed with every guard on, none skipped on PostgreSQL, then 27 cases, every one as expected. The worst outline (64 sections with counts, a 195-character title, 20 arcs) is 4,088 bytes, its About states dropped.

### For the coordinator

- **The 4 KB outline is 8 bytes from its edge** in `TestDocCommentSizes`' world: a saver's handle 9 characters longer than `lead` drops `linked` and then the head's names, as the rule says, and that test's "20 arcs" would fail. R333's rule holds; the test world is the edge.
- **The arc chip's title** ("PA-40 Guest checkout · Building", `doc.html:86`) is not in the head: `states` gives the state alone, as R343 says.
- **`linked` scans** the workspace's decisions with `LIKE` on each outline read, with no index; a look table or an index would be B1a's migration if decisions grow many. A look's host is not matched: a read cannot know this server's address.
- **Needs updating** does not carry the agent's waiting proposal ("its edit PA-P14 waits for review") or a person's open ask; `answered` in `stale.go` reads the first, if the page needs it.

### Commits

| Commit | What |
|---|---|
| `2f606bd4` | doc.comments, who saved, About's states, what changed, linked decisions; doc.read's fix; gen-api; the reference and A2, A3 rows |
| `7acc3563` | The B1e section |

### B1e fold

The coordinator's three calls on B1e's findings (2026-11-08), each red first on both engines, each test ending with `w.Check`.

**What landed**

- **The arc chip's title:** the head's `titles`, by key, each arc's title cut to 80 bytes, as `doc.html` draws "PA-40 Guest checkout · Building". A ticket's chip draws its state alone, so tickets have no title there. `tickets` reads the title with the state, with no second query. The outline drops the titles first, then About's states, as R333's order allows.
- **The waiting proposal:** a section's `needs_updating.proposal` is the key of the document's agent's pending edit that changes the section, the latest when several do. It comes from `answered`, the reading doc.stale's asks use, which gives each section the latest proposal's number; `asked` leaves out a covered section as before. It is read whenever the document has an agent, whatever `doc_agent_ask` says: a waiting edit is a fact about proposals, not an ask. `needsUpdating` takes the workspace key to name it.
- **The outline test:** `TestDocCommentSizes` checks what R333 promises: the outline within 4 KB with all 64 sections, the parts its world has (titles, states, arcs, counts) dropped in order, never one kept after a later one went, and `names_more` 20 exactly when the arcs go. It reads the outline saved by `lead`: 4,088 bytes, titles and states dropped. Then the document's agent and a saver have 40-character handles, the longest a handle may be, and the reader's comment layout is set: 4,057 bytes, the arcs dropped too and counted, the counts kept.
- gen-api (175 operations); the reference's `doc.read` row, A2's `doc.read` row and A3's outline row.

**Tests**

| Test | Grade | Red run, both engines, before the code with the API fields in place |
|---|---|---|
| `TestDocAboutStates`, the titles check | keep, merged into the test | "About's titles map[], want map[PA-2:Receipts]: the arc's alone" |
| `TestDocNeedsUpdatingSays`, the waiting proposal: h2's names it, h3's, which the edit leaves alone, does not | keep, merged into the test | "PA-2's h2 needs updating &{… Asked:plan-1 Proposal:} with plan-1's "PA-P1" waiting, want the proposal "PA-P1"" |
| `TestDocCommentSizes`, the drop order and the 40-character head | keep, rewritten | the old "20 arcs" check against the 40-character head: "0 arcs, want 20". The new checks pass on the code before the fold too, since R333's rule held; only the old check's world was at its edge |

**Mutants,** each applied by perl, restored from a copy and proved with `cmp` against `HEAD`; each killer failed on both engines:

| Mutant | Killer | Failure |
|---|---|---|
| F1 the arc title missing | `TestDocAboutStates` | "About's titles map[PA-2:], want map[PA-2:Receipts]" |
| F2 the waiting proposal missing | `TestDocNeedsUpdatingSays` | "… Proposal:} with plan-1's "PA-P1" waiting, want the proposal "PA-P1"" |
| F3 the outline over 4 KB with a long handle: fitted to 4 KB and 140 bytes | `TestDocCommentSizes`, the 40-character read; the `lead` read passes at 4,088 bytes, so the old test missed it | "the outline is 4201 bytes with 64 sections, 0 left out: want all 64 within 4 KB" |
| F3b the names never dropped | `TestDocCommentSizes`, the drop order | "keeps titles, states, arcs, counts [false false true false]: a part kept after a later one dropped" |

**Checks** at `0399f29a`: gen-api; `gofmt` none; `go build ./...`; `go vet ./...` clean; `check-api-drift` none (175 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`; top-level tests, then SQLite and PostgreSQL subtests passed): doc 62 (55, 55), needs 41 and 1 skipped by design (39, 39), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32); none failed. `guard-check.sh ./internal/doc` on both engines: 179 tests passed with every guard on, none skipped on PostgreSQL, then 27 cases, every one as expected.

| Commit | What |
|---|---|
| `0399f29a` | The arc titles, the waiting proposal, the outline test; gen-api; the reference, A2 and A3 rows |
| `e8bb3364` | The B1e fold section |

### B1e fold check

**B1e fold check** (2026-11-08) reconciled the fold's runs (doc 62, needs 41 and 1 skipped, api 21, httpapi 33, apitest 34 on both engines, none failed; guard-check 27 cases) and found the fold fits the coordinator's three calls. The arc titles: `cut` backs up to a rune's first byte, and the outline drops the titles before About's states, both before R333's parts. No test had a multibyte title at the edge, so `TestDocAboutStates`' arc title is now 89 bytes with its 80th byte inside an "é", read back as 79 bytes. The waiting proposal: `answered` read every pending doc.save proposal by the agent in the workspace and diffed each one against its read version on every section read. It now takes the document's ticket from `needsUpdating` and skips another document's proposals before loading their read version, so only this document's are diffed. doc.stale's asks pass no ticket and read every document's, as before. What remains per read is one row and one document lookup for each of the agent's pending doc.save proposals. The narrowing changes no answer, since the map was already keyed by ticket, so its test has no red run before it; the mutants below are its red runs. `TestDocNeedsUpdatingSays` now has two edits of h2 waiting, of which the latest is named, and the agent's edit of another document's h3, which the document's h3 does not name. The outline test: `TestDocCommentSizes` checks R333's promise (all 64 sections within 4 KB, the parts dropped in order, `names_more` with the arcs) and not where the fit stops, so a handle's length changes only what it logs.

| Mutant | Killer, failed on both engines | Failure |
|---|---|---|
| M1 the title cut mid-rune, `t.Title[:80]` | `TestDocAboutStates` | "About's titles map[PA-2:Receipts éé…é�], want map[PA-2:Receipts éé…é]" |
| M2 the oldest proposal named, `ORDER BY number DESC` | `TestDocNeedsUpdatingSays` | "PA-2's h2 needs updating … Proposal:PA-P1 … want the proposal "PA-P3"" |
| M3 another document's proposal named: no ticket filter, the map keyed by section alone | `TestDocNeedsUpdatingSays` | "PA-2's h3 needs updating … Proposal:PA-P2 … want the proposal """ |

Each mutant was applied by perl, restored from a copy and proved with `cmp` against `HEAD`. Checks at `e0b84537`: `gofmt` none; `go vet ./internal/doc/` clean; internal/doc on both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`): 62 top-level tests, 55 SQLite and 55 PostgreSQL subtests passed, none failed or skipped.

| Commit | What |
|---|---|
| `e0b84537` | The waiting proposal reads this document's proposals alone; the title cut at a rune, the latest of two, another document's |
| (this record) | The B1e fold check section |

## B1d2. Pictures on import

**State (2026-11-09):** built in two lanes on the server review's base (R340, product-wide): the server first, then the CLI, the text and the checks. Reviewed: ready to merge, with two findings for a fold before the install (B1d2 review, below). Folded (R352): the bound is the repository, 100 pictures an import, and a commit may name none (B1d2 fold, below).

### Premise rechecks

| Claim | Where | State |
|---|---|---|
| A2's `doc.import` row: "its pictures (uploaded first)" | `design-docs-plan-appendix.md:68` | drifted by R340: the pictures come in the same request; the row says so |
| A7's ninth decision: `baton doc import` reads "its pictures" | appendix, A7 item 9 | holds; it now says they are sent with the import as attachments |
| The reference row: "pictures are not imported yet" | `docs/phase-1/api-reference.md:178` | replaced |
| `attachment.upload` decodes, limits, thumbnails and registers redaction in one path | `internal/attach/upload.go`, `prepareUpload` | holds; split into the turn and `prepareFile`, so `PrepareFile` and `Prepared.InsertOn` serve the import. `internal/attach` passes on both engines after the split |
| `TestDocImport`'s fixtures cite a local picture | `internal/cli/doc_test.go` | none does: its expected line changes only by the count of pictures sent |
| The `x-baton` raw member's doc | `internal/httpapi/huma.go:723` (the brief's `:708` moved) | named `multipart` and `file` only; now `json_or_multipart` too |

### What landed

- **The server (`37632df3`):** `doc.import` is JSON or multipart (`registry.RawJSONOrMultipart`): the JSON as the `body` part, then a `file` part for each picture, its filename the path the text cites. Prepare checks each picture through `attach.PrepareFile`; Rules rewrites every version's local links to the `attachment:` ids minted there; Apply stores each on the new document's ticket with `InsertOn`. A cited picture not sent keeps its link, with a `picture_missing` warning; one no version cites is refused `422 doc_invalid`; a picture holds 25 MB, and a request's pictures 25 MB together (`413 too_large` naming the picture and the limit). With history, `DocImportCommit.pictures` names the SHA-256 each commit cites under each path. The client's `ImportDoc` sends the form; `mdref.Images` and `LocalPath` read the links for both sides.
- **`baton doc import` (`d39005de`):** reads each local picture the text cites, beside the file, or with `--history` from each commit (`git cat-file blob`), and sends each path's distinct content once, each commit naming the content it cites. A picture not found is named on standard error ("design.md cites images/gone.png, which is not at images/gone.png, so it is not sent."); a picture over 25 MB, or pictures over 25 MB together, are refused before anything is sent. It prints the server's warnings, and its line reads "PA-40 version 1, 2 pictures sent".
- **The text (`42526db0`):** A2's row, A3's new pictures row (25 MB each and together, beside the JSON's 1 MB), A7's ninth decision, the reference row and the `x-baton` raw doc. gen-api: the OpenAPI lists `doc.import`'s `application/json` and `multipart/form-data` bodies after pruning.
- **Prepare (`9b8b992a`):** the texts' cited paths are read at the first picture, so a JSON import parses no version in Prepare.
- **`TestOpsAgreesWithOpenAPI` (`734c6674`):** with two media types, it compares `baton ops`' fields with the JSON body's, not whichever the map gave last.

**The coordinator's calls, recorded:** `internal/cli` may import `mdref` (one link parser for the CLI and the server; `importgraph_test.go`); each commit's pictures are mapped by content hash; the 25 MB together sits in A3 beside the 25 MB each; a JSON import citing local pictures now warns `picture_missing`, as they were not sent; the lazy reading of cited paths was small, so it was taken.

**Follow-ups:**
- A commit made before a rename reads its pictures beside the file's path now, not its path then.
- With history, a commit that lacks a picture another commit sends cites that one: a path sent once needs no `pictures` entry, and the CLI has no way to name "none" for one commit.
- `formError`'s `errors.As` on a `MaxBytesError` from the form's reader is untested: the form's cap is 1 MB + 25 MB + 64 KB, and the pictures' own cap refuses first.
- The CLI holds the pictures in memory, 25 MB at most.

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestImportPictures` | keep | mutants a and b |
| `TestImportPicturesHistory` | keep | mutants a and b |
| `TestImportPictureRefusals` (missing warns, uncited refused, one over 25 MB, two over 25 MB together) | keep | mutant a; the together case, mutant d |
| `TestImportPictureRedacted` | keep | mutant b |
| `TestDocImportPictures` (CLI: one of two sent and the other named; with `--history`, two contents for three commits, each version citing its own; over 25 MB refused) | keep | the pre-change `doc.go` in place: "without --history: exit 0: "PA-1 version 1\n"", nothing sent or named; mutant c |
| `TestDocImport`, `TestImportAfterMerge` | keep; the expected line gains ", 0 pictures sent" | the line changed with the command |
| `TestOpsAgreesWithOpenAPI` | keep; fixed | after gen-api: "baton ops doc.import --json body fields [about history ...]" against the form's `body` and `file` |

The server lane recorded no red runs as it wrote its tests; the mutants stand as theirs.

### Mutants

Each restored and compared with `cmp`.

| # | Mutant | Killed by |
|---|---|---|
| a | Links not rewritten: `rewriteLinks` resolves each link but keeps none | TestImportPictures, TestImportPicturesHistory, TestImportPictureRefusals |
| b | Pictures stored on no ticket: `insertPictures` returns at once | TestImportPictures ("0 attachments, want 2"), TestImportPicturesHistory, TestImportPictureRedacted |
| c | The CLI sending none: `ImportDoc` called without the pictures | TestDocImportPictures ("attachments map[]") |
| d | The pictures-together limit reported as one picture's | TestImportPictureRefusals |

### Checks

`gofmt -l`: none. `go build ./...` and `go vet ./...`: clean. `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok. Both engines, every package ok: `internal/attach` (29 tests), `internal/doc` (59), `internal/cli` (104; on SQLite `TestOpsAgreesWithOpenAPI` failed once, before its fix, then passed eight runs), `internal/client` (27), `internal/mdref` (9), `internal/registry` (10), `internal/redact` (27), `internal/api` (21), `internal/httpapi` (33), `internal/apitest` (34). guard-check for `internal/doc` and `internal/cli`, both engines: 83 cases in 2 packages, every case as expected.

### Commits

| Commit | What |
|---|---|
| `37632df3` | The server: the multipart import, its pictures as attachments, the links rewritten; the client; four tests |
| `d39005de` | `baton doc import` sends the pictures its text cites; `TestDocImportPictures` |
| `42526db0` | A2, A3, A7's ninth decision, the reference row, the raw doc; gen-api |
| `9b8b992a` | Cited paths read at the first picture; the together case |
| `734c6674` | `TestOpsAgreesWithOpenAPI` reads the JSON body |
| (this record) | The B1d2 section |

### B1d2 review

The review of `22e4b226..80b3d9ff`, security first: what the CLI reads from disk, and what the server stores.

**Verdict: merge.** The CLI followed symbolic links out of the document's folder and sent their targets' bytes; that is fixed below, with a test for each escape. Findings 6 and 7 go to a fold before the install.

**Direction.** R340 holds. The pictures come in the import's own request; each is checked by `attachment.upload`'s path (`PrepareFile`) and stored on the new document's ticket (`InsertOn`); every version's links are rewritten to them in the same command; redaction treats them as any attachment; each commit names its pictures by content hash (the coordinator's call).

**The bound is the file's folder.** The brief allows the folder or its repository. `LocalPath` keeps the tighter one, the folder, and the CLI now reads through it too: a picture in a sibling folder is named and not sent. Widening it to the repository would be a product call.

#### Findings

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | high | `baton doc import` followed symbolic links. `LocalPath` bounded the path as written, but `os.Stat` and `os.ReadFile` followed a link inside the folder to a file outside it (relative or absolute), or a linked folder, and sent the target's bytes | Applied at `30b46344`: the pictures are read through `os.Root` at the file's folder, and each such picture is named and not sent. A link that stays inside the folder still works; an absolute link is refused even then (`os.Root`'s rule). The line names the picture and ends with `os.Root`'s own words, "path escapes from parent"; plainer words are a text item for a fold |
| 2 | medium, on the Windows builds | `LocalPath` refused `\` only as the first character and checked `:` before unescaping. `images\..\..\x.png` passed, and on Windows leads out of the folder; `%5c` and `C%3a/` passed once unescaped | Applied at `a9927220`: unescaped first, then a backslash or a colon anywhere is refused. The server reads links with the same function, so both sides agree |
| 3 | low | A picture cited outside the folder (`../x.png`, an absolute path) was skipped without a word | Applied at `30b46344`: "design.md cites ../x.png, which is not a path inside its folder, so it is not sent." |
| 4 | holds | The server takes a picture by its bytes, as `attachment.upload` does: decode knows PNG, JPEG, GIF and WebP by their signatures, refuses an SVG `415` as markup, and reads a text named `.png` as a text, which `IsImage` refuses `415`. No test sent a non-picture | Applied at `2ffbe841`: `TestImportPictureRefusals` sends a text and an SVG as `images/a.png` |
| 5 | holds | The limits bind before the bytes are held. `MaxBytesReader` holds the form to `DocImportFormMax` (1 MB, 25 MB and 64 KB) before it is parsed; the JSON part is read under 1 MB; each picture streams to staging under 25 MB (`prepareFile` sets `Max`), and the pictures together under 25 MB (`capped`) | — |
| 6 | medium | Nothing caps how many pictures one import sends. Within 25 MB, a request can send thousands of small pictures, each staged, decoded, promoted, and then inserted in one command under the workspace's lock. The upload rates count bytes, not files | A fold, before the install: a count limit, in A3 beside the 25 MB (the number is the coordinator's) |
| 7 | medium | With `--history`, the commit that first cites a picture may not hold it yet: the picture comes in a later commit. If it changes after that, the path is sent twice, the first commit names neither, and the server refuses the whole import `422 doc_invalid`: "The form sends images/flow.png 2 times, and history[0].text names none of them." (a probe test, run once and removed). If it never changes, the first version shows the later picture, though the CLI said it was not sent (the lane's second follow-up) | A fold, before the install: a commit can name "none" for a path, and its link stays as written |
| 8 | low | With `--history`, a committed symbolic link is read as its blob, which is the link's text, and sent; the server refuses the import `415`. git follows no link, so nothing outside the commit is read | A fold, later: skip such an entry and name it |

The lane's other follow-ups don't block the install. A commit made before a rename warns `picture_missing` for pictures it can't find. `formError`'s path is untested, but the pictures' own caps refuse first. The CLI holds at most 25 MB of pictures in memory.

#### Applied

| Commit | What | Red run |
|---|---|---|
| `a9927220` | `LocalPath` unescapes before it checks, and refuses a backslash or a colon anywhere | `TestLocalPath`: `images\..\..\flow.png`, `images%5c..%5c..%5cflow.png` and `C%3a/flow.png` accepted |
| `30b46344` | The CLI reads pictures through `os.Root` at the file's folder, and names each picture cited outside it | `TestImportPicturesStayInFolder`: the targets of `images/key.png` (relative link), `images/abs.png` (absolute link) and `linked/secret.png` (linked folder) sent; nothing named for the six |
| `2ffbe841` | `TestImportPictureRefusals` sends a text and an SVG named as a picture | green on the lane's code; mutant 3 is its red run |

Tests: `TestLocalPath`, keep (`LocalPath` had no test of its own). `TestImportPicturesStayInFolder`, keep: it calls the CLI's reader directly, with no server, for each escape, and with `--history` against a commit that holds the links and the file outside. The two cases in `TestImportPictureRefusals`, keep.

#### Mutants

Each restored with `git checkout` and compared with `cmp` against a copy.

| # | Mutant | Killed by |
|---|---|---|
| 1 | A `..` path accepted: `LocalPath`'s checks for `..` and `../` off | `TestLocalPath` (five cases); `TestImportPicturesStayInFolder`, as `--history` then sent `../outside/secret.png` from the commit's tree (without history, `os.Root` still refused it) |
| 2 | A symbolic link out of the folder followed: `os.Stat` and `os.ReadFile` on the joined path | `TestImportPicturesStayInFolder` (the three targets' bytes sent) |
| 3 | A non-picture stored as a picture: the `IsImage` check off | `TestImportPictureRefusals` (`201` for the text; decode still refuses the SVG) |

#### Checks

The lane's checks are reconciled from its record, not rerun. `gofmt -l` and `go vet` on `internal/mdref`, `internal/cli` and `internal/doc`: clean. `cmd/baton` builds for Windows (`GOOS=windows`). Both engines, every package ok, the top-level tests counted: `internal/cli` 105 (the lane's 104 and `TestImportPicturesStayInFolder`), `internal/doc` 59, `internal/attach` 29, `internal/mdref` 10 (the lane's 9 and `TestLocalPath`); the 103 tests that run once per engine passed on each, none skipped. No guard was added, so guard-check was not rerun.

#### Commits

| Commit | What |
|---|---|
| `a9927220` | `LocalPath` refuses a backslash or a colon once unescaped; `TestLocalPath` |
| `30b46344` | `baton doc import` reads pictures only inside the file's folder; `TestImportPicturesStayInFolder` |
| `2ffbe841` | An import's picture is one by its bytes; two cases in `TestImportPictureRefusals` |
| (this record) | The B1d2 review |

### B1d2 fold

The coordinator's calls on the review's findings 6 and 7 and its text item (R352), each red first, the server's cases on both engines.

#### Premise rechecks

| Claim | Where | State |
|---|---|---|
| The CLI's bound is the file's folder | `internal/cli/doc.go`, `importPictures` (`os.OpenRoot(filepath.Dir(file))`) | held; now the repository |
| The server takes no picture named above the text's folder | `mdref.LocalPath` refused a leading `..`, and `preparePictures` and `citedPaths` read names with it | held: `../images/a.png` was refused `422 doc_invalid` ("no version's text cites") |
| Nothing counts an import's pictures | `preparePictures`; the CLI's `add` | held |
| The review's 422 (finding 7) | its probe, as `TestImportPictureNamedNone`'s first case | reproduced on both engines: "The form sends images/flow.png 2 times, and history[0].text names none of them." |
| A commit's `pictures` values take `""` | `DocImportCommit.Pictures`: no pattern on the values | held |

#### What landed

- **The bound (`403adac0`):** `baton doc import` reads a text's pictures inside the git work tree the file is in (`git rev-parse --show-toplevel --show-prefix`), or the file's folder outside one, through `os.Root` at that bound. A cited path joined to the file's folder that leaves it, and `os.Root`'s refusal of a link out of it, are named "design.md cites ../x.png, which is outside the repository (or the folder), so it is not sent." With `--history` the bound is the repository: a path that leaves it is named the same, and git reads each commit's tree, which follows no link. `mdref.LocalPath` keeps a path that climbs above the text's folder (`../images/flow.png`), so the server names a picture by it; it still refuses an absolute path, a backslash, a colon, and `.` or `..` alone. Whoever reads the path bounds it; the server reads no disk.
- **100 pictures (`403adac0`):** `api.DocImportPicturesCount`. The server refuses the 101st file part `413 too_large`, "The form sends more than the 100 pictures an import sends, at images/p100.png; nothing was stored.", before it prepares that part; the first 100, staged, are released, and nothing is inserted on a ticket. The CLI refuses before it sends ("design.md cites more than the 100 pictures an import sends, at …").
- **A commit that names none (`403adac0`):** a commit's `pictures` entry `""` names none of the path's pictures. Its version's link stays as written, with one `picture_missing` naming the commit's field ("history[0].text cites images/flow.png, which its commit does not hold; its link stays as written."). The CLI sends `""` for each picture a commit does not hold. A commit with no entry for a path sent twice is still refused `422`, as a JSON client that names no content is in error.
- **The text (`0e4acd53`):** A3's pictures row (100 at most, counted before any is stored; the bound), the reference row (100; `../`; `""` names none), `DocImportCommit.pictures`' doc and the command's help. gen-api: the field's description only.

**Behaviour changed beside the calls:** a JSON import (no pictures) whose text cites `../x.png` now warns `picture_missing`, as for any local picture not sent. `TestLocalPath`'s four climbing cases now expect the cleaned path; the review's mutant 1 (a `..` path accepted) is superseded by the bound, which `TestImportPicturesStayInBound` checks.

**Follow-ups:** a commit citing more than 100 local paths, most of them missing, now sends more than the 100 `pictures` entries `maxProperties` allows, and is refused `422`. `os.Root` doesn't export its escape error, so the CLI matches its words, "path escapes from parent"; if they change, such a picture is named "cannot be read" instead, and still not sent. The review's finding 8 (a committed link's text sent with `--history`) stays later.

#### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestImportPicturesStayInBound` (CLI; replaces `TestImportPicturesStayInFolder`): outside a repository and in one, with and without `--history`; `sub/plan.md`'s `../images/ok.png` named in the folder, sent in the repository; each escape named in the new words | keep | before the change: every escape named in the old words, and `../images/ok.png` not sent in the repository; mutant M1 |
| `TestImportPicturesAtMost100` (CLI): 101 refused before sending, 100 read | keep | before: "101 pictures: <nil>"; mutant M2b |
| `TestImportPicturesAtMost100` (server, both engines): the 101st refused `413` naming 100, no document or attachment stored; 100 imported | keep | before: 201; mutant M2a |
| `TestImportPictureAboveFolder` (server, both engines): `../images/a.png` stored and its link rewritten | keep | before: `422 doc_invalid`, "no version's text cites" |
| `TestImportPictureNamedNone` (server, both engines): no entry for a path sent twice still `422`; `""` imports, version 1 keeps its link, one `picture_missing`, versions 2 and 3 their own | keep | before: the review's `422`; mutant M3 |
| `TestDocImportLatePicture` (CLI, both engines): with `--history`, a picture the first commit lacks and two later contents; exit 0, "version 3, 2 pictures sent" | keep | before: exit 2, the server's `422`; mutant M3 |
| `TestLocalPath` | keep; four cases changed, four added | before: the climbing cases returned "" |

#### Mutants

Each restored with `git checkout` and compared with `cmp` against a copy.

| # | Mutant | Killed by |
|---|---|---|
| M1 | The bound back at the folder: `pictureBound` ignores git | `TestImportPicturesStayInBound` ("repository, sub: sent [], want "../images/ok.png"") |
| M2a | The server's 100 off | server `TestImportPicturesAtMost100` (201) |
| M2b | The CLI's 100 off | CLI `TestImportPicturesAtMost100` ("101 pictures: <nil>") |
| M3 | A commit that names none refused again: `""` read as no entry | `TestImportPictureNamedNone` (422), `TestDocImportLatePicture` (exit 2) |

#### Checks

`gofmt -l`: none. `go vet ./...`: clean. `go build`; `GOOS=windows go build ./cmd/baton`: ok. gen-api, then `check-api-drift.sh`: none, 174 operations. `TestImportGraph`: ok. Both engines (`BATON_REQUIRE_PG=1`), every package ok, the top-level tests counted: `internal/cli` 107, `internal/doc` 62, `internal/mdref` 10, `internal/attach` 29; 103 tests run once per engine, passed on each, none skipped. No guard was added, so guard-check was not run.

#### Commits

| Commit | What |
|---|---|
| `403adac0` | The bound is the repository; 100 pictures an import; a commit may name none; the tests |
| `0e4acd53` | A3, the reference row, the field's doc; gen-api |
| (this record) | The B1d2 fold |

### B1d2 fold check

The check of `e9c691c3..0af809fb`, security first. **Verdict: merge.** **Direction:** R352's four calls landed as ruled, and the coordinator's call holds: a commit names none with an explicit `""`, and a request with no entry for a path sent twice stays refused (`TestImportPictureNamedNone`, from the fold's record). **`LocalPath` now lets `..` through, and nothing climbs with it.** Its four callers are the CLI's `citedPictures` and the server's `citedPaths`, `preparePictures` and `rewriteLinks`. The server reads no disk by a cited name: it stores each picture under `path.Base` (now pinned: `../images/a.png` is stored as `a.png`), downloads encode that name, the import rewrites each link to `attachment:<id>`, and redaction goes by attachment. In the CLI, `os.OpenRoot` at the bound is the only reader, with `--history` reading through `git cat-file` on the commit's tree; no `os.Stat`, `os.Open` or `os.ReadFile` on a joined path is left in the import. **The bound, probed with a test removed after it:** a repository reached through a link reads `../images/` inside it; a text at the repository's top reads its own folder's pictures; a git work tree inside another is its own bound, so the outer one's pictures are named outside; outside any repository the bound is the folder. Each skip reads "cites X, which is outside the repository (or the folder), so it is not sent." **The 100:** the server counts the 101st part before it prepares it (now pinned: a 101st that is not a picture is still refused `413`); the CLI counts each distinct path and content on first sight, so `--history` counts contents (from the code, no test sends 100 with history), and it reads the 101st file before refusing, which is still before anything is sent. **Finding (low, design, not blocking):** a repository's own `.git/config` can move its work tree up (`core.worktree`), and the bound follows: a probe with `core.worktree = ../..` sent a file beside the repository. A clone doesn't carry that file, but an extracted archive can. A candidate for the coordinator: trust the top only when it holds `.git` (a folder, or the file a submodule or worktree leaves), otherwise fall back to the folder. **Applied at `0c45461b`** (three assertions in existing tests, graded merge; each one's red run is its mutant, which the fold's tests let through): `TestImportPicturesStayInBound` reads a text through a link from outside the repository into `doc/sub`, with other bytes beside the link; `TestImportPictureAboveFolder` checks the stored name; `TestImportPicturesAtMost100`'s 101st part is not a picture. **Mutants,** each restored and compared with `cmp`: M1, `os.ReadFile` on the joined path in place of the root's read, survived the fold's tests and is killed by `TestImportPicturesStayInBound` ("sent the bytes outside the bound"); M2, storing under the climbing name (`path.Clean(where)` for `path.Base(where)`), survived and is killed by `TestImportPictureAboveFolder` ("stored as ../images/a.png"); M3, the 100 counted after preparing, survived and is killed by `TestImportPicturesAtMost100` (`415`, want `413`). **Checks:** the fold's runs reconcile (declared = ran, no test disabled): `internal/cli` 107, `internal/doc` 62 and `FuzzSplitDiff`, `internal/mdref` 10 and `FuzzRefs`, `internal/attach` 29, none skipped. Rerun after the assertions, both engines: `internal/cli` 107, `internal/doc` 63, `internal/mdref` 11 top-level, ok; 77 tests run once per engine, passed on each, none skipped. `gofmt -l`: none; `go vet` on `internal/cli` and `internal/doc`: clean.

| Commit | What |
|---|---|
| `0c45461b` | Pin the root's read, the base name, and the count before preparing |
| (this record) | The B1d2 fold check |

## B2a-2. The page reads B1e, and a section's Needs updating

Package B2a-2 (R349, BAT-19): web only, product-wide (R147). Two lanes built it on `docs-b2a2`, from `4ebc8303` (the server with B1e merged, plus B2a). The coordinator's calls are R351.

### Premise
B1e gives what the page needed and B2a could not draw: doc.read's `saved_by` and `saved_at`, About's `states` and `titles`, a section's `needs_updating` (what changed, whom Baton asked, the waiting `proposal`) and `linked` decisions; doc.comments' `state=resolved` and `thread=`; doc.ask. Three things doc.html draws have no server side (found by lane 1, R351): Mark as still right (no operation in internal/api/register.go's doc rows), who changed a named thing and when (needs_updating's changes carry neither), and the section a decision's Look first points to (doc.read's `linked` names none). Those come from the server in B1g and are wired in B2c; nothing here draws a button that does nothing. The Ask dialog's list (the workspace's agent members, from member.list) matches whom doc.ask accepts: internal/doc/stale.go's askUpdate takes a member whose kind is agent and refuses anyone else with `not_an_agent`. Nothing in this package touches Docs' list, so 180 is unchanged.

### What landed
- **All comments:** Open and Resolved tabs; Resolved lists every resolved thread (doc.comments, every page) under its section with "Resolved by X, when" and Reopen; Reopen only on a resolved thread; a thread resolved during the visit stays in place with Reopen and is listed in Resolved (each act reloads doc.read and the resolved threads); "1 resolved comment" in a section's column; a `#comment` link past a section's first ten open threads reads that thread (doc.comments `thread=`) and opens the document at it.
- **The meta line and About:** "Version N, saved by X, when" (the last saver); About's keys with their states, an arc with its title, and the changed edge on a key that changed since the section was saved.
- **Needs updating** (doc.html): what changed, with each name; that Baton asked the document's agent, or that it has none; the waiting edit's key linked to `/w/:ws/docs/:key?proposal=KEY` with Review KEY; Ask for an update…, which asks first in its dialog (doc.ask) and is offered to those who may write; the chips' changed edge.
- **Linked here:** the decisions whose Look first names the document, as "Look first: this document", linking to the decision.
- **B2a review's two items:** the outline marks the last section at the page's end, and a section a link opened stays marked until a scroll moves the page; a failed read of the document's pictures says so once in the head, with Try again.

### Tests
| Test | Grade | Red run |
|---|---|---|
| lib/docs.test.ts: savedWords, changedByName, aboutRows, staleSentence, proposalHref, linkedHere's decisions, threadPages, resolvedWords, sectionOnScreen (24) | keep | against `4ebc8303`'s lib: 6 failed (not a function; linkedHere without `to`) |
| 182: the meta line names dev-2, who saved version 2 of lead's document; About's states, the arc's title, the changed edge; geometry | keep | old UI: no `doc-saved` (line 237) |
| 182: Linked here lists the decision whose look names the document (extended) | keep | old UI: 2 rows, not 3 |
| 182: the pictures' failed read, then Try again shows the picture; the picture test checks no notice | keep | old UI: no `doc-pictures-error` |
| 182: a short last section marked at the page's end; a link's section stays marked while the pictures' list comes 1.2 s after the jump | keep | old UI: section 4 marked, not 5 (line 388) |
| 183: Resolved with Resolved by dev-2 and Reopen; Reopen sends it back to Open; a thread resolved here stays in place and joins Resolved | keep | old UI: no "1 resolved comment" |
| 183: a `#comment` link past a section's first ten | keep | old UI: the comment is not on the page |
| 187: the mark, the banner's link and Review, the changed edge, geometry | keep | old UI: no mark sentence |
| 187: Ask for an update…; its list equals member.list's agents, and doc.ask refuses each person (403 `not_an_agent`) | keep | old UI: no "no agent to ask" |
| 187: a viewer reads the mark and Review, and is offered no button | keep | old UI: no mark sentence |

Red runs: the new and extended tests against `4ebc8303`'s UI (built from its web/src, served by the test UI server in front of a binary with B1e): 18 failed (9 tests, desktop and phone), the 20 unchanged passed. The same files at the head: 38 passed.

### Mutants
Each was applied to the page, built, run, restored, and proved with `cmp` against `HEAD`.

| Mutant | Killer |
|---|---|
| The banner without the proposal's link | 187's first test: "Expected /w/PA/docs/PA-8?proposal=PA-P1, Received ''" |
| Saved by names the creator (version 1's saver) | 182's meta test, desktop and phone: Received "Version 2, saved by lead just now" |
| Reopen on an open thread | 183's Resolved test, desktop and phone: the page's Reopen buttons, expected 0, received 2 |

### Pictures and differences
`docs reads screens` in web/e2e/zz-screens.spec.ts shows lead's view (the owner's role) of plan-1's document, with a section that needs updating and plan-1's edit waiting, About, and All comments' Resolved tab. It shoots Slate light and Graphite dark at 1280 × 800 and 390 × 844, each beside doc.html and design-docs-phone.html. The differences, each with its cause:

| Difference | Cause |
|---|---|
| No Mark as still right | B1g gives the operation, B2c wires it (R351) |
| The mark names what changed, not who changed it, when, or an answer's old words | B1g (R351) |
| Linked here reads "Look first: this document", not a section | B1g (R351) |
| The phone meta line is the wide one on two lines; About lists every key where the phone design folds to "+3" | B2c's phone run (R351) |
| No History, Edit or "…" in the head | B2b and the editor package |
| The page's round "+" button sits over the comment column in a shot taken at that scroll | the app shell's fixed button, unchanged here |

### Checks
At `083d8422`, each gated on the load: the web typecheck clean; Vitest 150 files, 1,335 tests passed; `npm run build` with check-bundle clean; guard-check 188 cases as expected. Playwright on 180, 182, 183, 187 and p01, desktop and phone, `--workers=2`, against a binary rebuilt with the UI: 48 passed. WebKit at 1280 on 182 and 187, through a scratch config deleted before commit: 15 passed.

### Commits
| Commit | What |
|---|---|
| `4ecb360b` | The page reads B1e: saved by, About's states, Needs updating with Ask for an update…, the Resolved tab, linked decisions; the last section and a link's mark; the failed pictures read |
| `1f3848a5` | 187-needs-updating |
| `68cd1c12` | 182, 183 and 187: saved by, About, Linked here's decision, the failed pictures, the last section and a link's mark; Resolved and Reopen, a comment past ten; a viewer's mark and the Ask list |
| `083d8422` | The B2a-2 screens |
| `8371cbe9` | The B2a-2 section |
| `72fc381b` | The review's applied items (below) |
| (this record) | The B2a-2 review |

### B2a-2 review
Verdict: merge, with the applied items. Reviewed `4ebc8303..8371cbe9` and the pictures in both looks at 1280 and 390, beside doc.html and design-docs-phone.html. The lane's checks reconcile: Playwright 48 declared, 48 ran, none skipped; WebKit 15; Vitest 150 files, 1,335 tests; guard-check 188 cases.

**Direction.** The package builds R349 as R351 narrowed it: no button that does nothing, and B1g's three parts named as differences. One call is the coordinator's: the mark offers Ask for an update… beside Review on a document that has an agent. doc.html draws Review and Mark as still right there, and design-docs.md keeps Ask… for a document with no agent to ask; R349 lists Ask… among the mark's parts. Once B2c adds Mark as still right, the row holds three buttons, and on a phone two already fill it.

**Findings.**
| Finding | Severity | Done |
|---|---|---|
| A `#comment` link to a resolved thread reads it through doc.comments; Reopen succeeded but the page kept that copy, so it still read "Resolved by …" with Reopen | medium | applied at `72fc381b`; red at `8371cbe9`: 183's link test, "Expected open, Received resolved" |
| Resolve or Reopen after another person did it first: the server's 409 words showed in the head, but the thread kept its old buttons | medium | applied at `72fc381b` (a 409 rereads doc.read and the resolved threads); red: 183's race test, the thread still on the page |
| Focus fell to the page's body after Resolve or Reopen | medium (keyboard) | applied at `72fc381b` for a thread that stays in place (focus moves to its other button); red: a probe at `8371cbe9` read `BODY` after each. Left for a fold: Reopen in the Resolved tab, where the thread leaves the list |
| A failed read of the resolved threads said so inside the tab, but the tab read "Resolved 0" | low | applied at `72fc381b` (the tab reads "Resolved"); red: 183's failed-read test, no tab named "Resolved" |
| About's states are the server's keys ("idea", "backlog"), as are the chips' (B2a); doc.html writes display names ("Building", "Done", "In progress") | low, design | for a fold: R31's stateLabel for tickets, the arc page's stateWords for arcs, and the design's casing for decisions |
| No Try again after a failed resolved read; a section's "N resolved comments" goes silently; past DOC_PAGES pages threadPages' `more` is ignored, so the count is short without saying so | low | for a fold |
| A `#comment` link whose thread can't be read (gone, or the read fails) opens the document without a word | low | for a fold |
| Linked here's arc row reads "PA-7", where doc.html writes the arc's title beside the key; doc.read now gives titles | low | for a fold (B2a's row) |
| The tabs move by Tab, not by the arrow keys; both are reachable | low | noted |
| 183's Resolved test draws no geometry for the thread's foot (Resolved by at the left, Reopen at the right); 182 and 187 assert the design's geometry (the meta line, About, the mark under the heading, above the text, within 680 pixels) | low | noted |
| The differences table's Linked here row is not in the pictures: the screens world has no decision; 182's test shows "Look first: this document" | text | corrected here |

**What was checked and holds.**
- The app shell's "+" covers nothing at the page's end: with the page scrolled to its foot, no button, link, comment or Resolved line lies under it at 1280 or 390, nor at the docked panel's end (a probe at `8371cbe9`). The room under the page (88 pixels) and under the panel (80) clears it; on a phone All comments is a sheet above it.
- A `#comment` link to a resolved thread past the first ten shows it resolved, in place, with Resolved by and Reopen (183, now pinned).
- With no document agent, the mark says so and offers Ask for an update…; the dialog picks the first agent (187), and with no agent in the workspace it says so and Ask is off.
- The waiting edit's link: this tree has no proposal page yet (B2b), so the link opens the document; an edit decided a moment ago still reads "waits for review" until the page reads again. B2b's page should say an edit was decided.
- Targets: the tabs, Reopen and Ask for an update… are 32 pixels with a mouse and 44 on a phone (`--control-h-sm`); the names in the mark's sentence are inline links. The mark is `role="status"` without a name, as doc.html has it. Ask's dialog opens on its first field, and Cancel returns focus to Ask for an update…. axe is clean on each page 182, 183 and 187 open.

**Mutants.** Each was applied, built, run, restored, and proved with `cmp` against `HEAD`.
| Mutant | Killer |
|---|---|
| The Resolved tab lists the open threads | 183's Resolved test, desktop and phone: expected 1 thread, received 2 |
| Ask for an update… sent with no agent named | 187's Ask test, desktop and phone: the dialog stays open (line 134) |
| The changed edge on every key of About | lib/docs.test.ts's About test; 182's About test, desktop and phone: the arc's row has `data-changed` (line 243) |

**Checks**, at `72fc381b`, each gated on the load: the web typecheck clean; Vitest lib/docs.test.ts 24 passed; `npm run build` with check-bundle clean; Playwright 182, 183 and 187, desktop and phone, `--workers=2`, against a binary rebuilt with the UI: 42 declared, 42 passed.

## B1f. An approval applied onto a later save

**State (2026-11-09):** built from `4ebc8303` (design-docs-build after B1e's merge) as R350 sets it (BAT-19). Server only, product-wide. Reviewed: merge (B1f review, below).

### Premise rechecks

| Claim | Where | State |
|---|---|---|
| An approval read from an older version is refused `version_conflict` even when the save between changed other sections | `internal/doc/proposed.go` `approve` (`:272`) calls `approvalMoved` (`:312`), which answers `doc_changed` only on an overlap and otherwise falls to `c.CheckVersion` (`internal/core/cmd.go:365`) | holds; `TestDocChangedRefused` pinned it |
| Relaxing the check alone would undo the other save | `writeProposal` (`proposed.go:217`) stores the base version's whole text as the body; `approve` saved `in.Body.Text` | holds |
| History can carry the field without a released migration | `11300_document.go` is on neither main nor phase-2-build | holds: `applied_onto` is added in place, and to `documentVersionKept`, the redaction trigger's unchanged columns |

### What landed

- **`applyOnto`** (`apply.go`): the proposal is split against its base, and its changes are found by section id with `Diff`: changed text, a changed heading, added, removed, and moved (a section outside the longest common order of the kept ones). Sections the proposal changes take its text; the rest keep the current version's, in the current version's order, sections added by the saves included. A section the proposal adds or moves goes after the section before it in the proposal, or first when none is. When any of those sections, or a section an added or moved one follows, changed between the base and the current version, it answers the overlap and `approvalMoved` answers `doc_changed` with the approver's fix, as before. A section that ends without a newline is followed on a new line.
- **The save:** `approve` splits the result against the current version, as any save does, so ids, names, links and `body_hash` are rebuilt by `saveVersion`; the proposal, approver and session are recorded as before. The proposal's stored body and the hook's hash check are unchanged.
- **History:** `document_version.applied_onto` holds the version an approval was applied onto, and `doc.history`'s row carries `applied_onto` (`DocVersionRow`), absent on every other version.
- **A person's edited approval keeps R338's answers** (`doc_changed` on an overlap, else `version_conflict` in the document's words): its text is the person's, on the version they read, and `TestEditedApprovalStaleWords` pins it. R350 applies the proposal's stored body; the page's Edit before approving starts from what approving would save.
- **Guard `doc_approval_merge`:** off, an approval saves the proposal's whole text over the later save; `guardcases.txt` runs `TestApprovalAppliedOnto` on both engines.
- **Text:** the plan's Races line, its section 4 count of A6's rules (twenty) and a B1f row in section 10; A2's `doc.save` and `doc.history` rows; A6's row; the reference's `doc.save` and `doc.history` rows; the `doc.save` and `doc.history` summaries; gen-api (175 operations). A7 lists no refusal of this kind.

### Tests

Red: the new and changed tests on SQLite, with `applied_onto` in the API and the history read, before `applyOnto`.

| Test | Grade | Red run |
|---|---|---|
| `TestApprovalAppliedOnto` (new; seven cases on one world, a document each, then `w.Check`) | keep | "another section saved": `409 version_conflict`, "PA-P1 was made against version 1; PA-2 is at version 2" (the first case stops the run). "Its own section saved" and "a removed section edited" were `doc_changed` before too; "an added section's place removed" was `version_conflict` before (inferred from `approvalMoved`: the overlap of `[h5]` and `[h3]` is empty) |
| `TestDocChangedRefused` (changed) | keep | `409 version_conflict` on the approval after the Receipt-only save |
| `TestApplyOnto` (new, internal: two added together, a move, a moved section or its place saved, a section ending without a newline) | keep | passed at its first run, with the code; its red runs are mutants M3, M4 and M5 |

**`TestDocChangedRefused`'s change (R350):** the approval after a save that changed only Receipt now applies: version 3 holds the proposal's Flow and version 2's Receipt, and the proposal is approved. The `doc_changed` half follows on versions 3 and 4 (its fix names version 4), and the history holds 4 versions.

**Mutants** (each applied with perl, restored from a copy and proved with `cmp` against `HEAD`; SQLite):

| Mutant | Killer | Failure |
|---|---|---|
| M1 the merge drops the later save: `approvalMoved` returns the proposal's whole text | `TestApprovalAppliedOnto`, `TestDocChangedRefused` | "another section saved: version 3 reads … Sent by email …", in four cases |
| M2 `doc_changed` skipped when the proposal's section changed | `TestApprovalAppliedOnto`, `TestDocChangedRefused` | both fail |
| M3 an added section placed at the end | `TestApprovalAppliedOnto` ("an added section keeps its place"), `TestApplyOnto` | both fail |
| M4 no newline before a section after one ending without it | `TestApplyOnto` | fails |
| M5 a placed section's predecessor not checked | `TestApprovalAppliedOnto`, `TestApplyOnto` | both fail |

### Checks

At `060381c7`, each gated by the load wait: `gofmt -l` none; `go vet ./...` clean; gen-api, then `check-api-drift` none (175 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`, tests and subtests counted): internal/doc 183 passed, internal/proposal 189, internal/api 25, internal/httpapi 79, internal/apitest 105 passed and 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, a PostgreSQL test); no failure. `guard-check ./internal/doc`: 29 cases, every case as expected, `doc_approval_merge` failing `TestApprovalAppliedOnto` on both engines. Beyond the brief, for the migration's new column: internal/store/migrations 17 passed and internal/redact 139 on both engines; internal/store and internal/check passed on SQLite.

### B1f's read

R354 asks for a read that says what approving a proposed edit would save, so the web's review and the server never disagree about a section renamed or moved.

- **Its own operation, `doc.approval`** (`GET /v1/workspaces/{ws}/docs/{doc}/proposals/{proposal}`), not `doc.read` with `proposal`. It takes `proposal.get`'s rule and credentials (web and sessions, not a connection token, which `doc.read` admits), and its text is a whole version of up to 256 KB, not a section within 24 KB. Access is the workspace's viewer, as `doc.read`'s, and then `proposal.Readable`, the rule `proposal.get` itself now calls, so the two cannot drift.
- **The same code as the approval:** `approvedOnto` (applyOnto, with guard `doc_approval_merge` inside it), `unsplit` (the approval's `doc_invalid`) and `approvalChanged` (its `doc_changed` and fix) are shared by `approve` and the read.
- **It answers** the version read, the version approving applies onto (the current one), the text whole and never cut, and each section it changes as the history's diff from that version names it (id, heading, change, no words). When approving is refused, the text is absent, `refused` carries the code, detail and fix word for word, `sections` are the edit's changes against the version read, and `blocked` names each section with the latest version since that changed it and who saved that. `since` lists the versions saved since, newest first, 10 at most with `since_more`, each with who saved it and the ids of the sections it changed. The walk back stops once both are filled.
- **Budgets:** the text is at most a version's 256 KB, since a longer one does not split and approving it is refused `doc_invalid`; sections are 64 at most; versions since, 10. Appendix A3 has the row.
- **Readings:**
  - A closed proposal reads `409 request_closed` in the approval's words.
  - A change is named in the diff's words, so a heading changed reads `renamed`.
  - An operator outside the workspace is not reached: `OperatorReach` belongs to the proposal stream, and the read shows the document's text.
  - A proposal whose own text no longer splits against its version, as a redaction of its body leaves it, reads `version_conflict` in the approval's words (`core.StaleApproval`), as approving it on a document saved since answers.

**Tests** (both engines): `TestApprovalReadAgrees` covers an unrelated save, the proposal's own section saved, a renamed section, a moved section and nothing saved since. The read's text is what approving then saves, its version the one applied onto, and its sections the history's diff. The refusal matches `doc_changed` word for word, with the blocking section's version and saver. A person, the proposer and an agent approver read the same, and an approved proposal reads `request_closed` as approving again does. `TestApprovalReadRefused`: edit-1, at edit only, gets `proposal.get`'s 404 detail, and so does the proposal read under another document. Red runs are the mutants: M1 turned the first test red, and M2 the second.

**Mutants** (each restored and proved with `cmp`):
- M1, the read's text without applyOnto (the proposal's whole text), is killed by `TestApprovalReadAgrees`, "an unrelated save";
- M2, the read without `proposal.Readable`, is killed by `TestApprovalReadRefused`.

**Checks** at `4cd43222`, each gated by the load wait: `gofmt -l` none; `go vet ./...` clean; gen-api, then `check-api-drift` none (176 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`, tests and subtests counted): internal/doc 189 passed, internal/proposal 189, internal/api 25, internal/httpapi 79, internal/apitest 105 passed and 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, a PostgreSQL test); no failure. `guard-check ./internal/doc`: 29 cases, every case as expected, the package's 189 tests passing with no guard off.

### Commits

| Commit | What |
|---|---|
| `060381c7` | applyOnto, the approval onto a later save, `applied_onto` in the history, guard `doc_approval_merge`, the text and gen-api |
| (this record) | The B1f section |
| `4cd43222` | B1f's read: `doc.approval`, `proposal.Readable`, the approval's shared code, its tests, the reference row, A2 and A3, gen-api |
| (this record) | The B1f's read subsection |
| `31977dbd` | B1f review: applyOnto's probes and two approvals on one base, pinned |
| `56b89d13` | B1f review: `doc.approval` answers an unsplittable proposal as approving does (`core.StaleApproval`), red first |
| (this record) | The B1f review subsection |
| `1d56c0d7` | B1f fold: `since` and `blocked` name the approver, the merged text's over-limit words, `DocApprovalOut.sections`' description, red first on both engines |
| `a58466d4` | B1f fold: the reference's `doc.approval` and `doc.save` rows, A2, A3 and gen-api |
| (this record) | The B1f fold subsection |

### B1f review

**State (2026-11-09):** reviewed `4ebc8303..09fef926`. **Verdict: merge.** Direction: it fits R350 and R354 and the accepted readings (a closed proposal reads `request_closed`, a changed heading `renamed`, no operator reach, a person's edited approval not applied onto a later save, a move removed then added). No high finding.

**Findings**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | medium | The read answered 500 for a proposal whose own text no longer splits against its version, where approving it on a document saved since answers `version_conflict`. It is reachable: redaction rewrites a pending proposal's body (`redact/register.go`, `proposal.body`, every string), which leaves its text a marker with no heading | applied at `56b89d13`: `core.StaleApproval` holds the words for `CheckVersion` and the read; `TestApprovalReadUnsplit` was red (500) first; the API doc, the reference row and A2 say it |
| 2 | medium (test gap) | No test approved two proposals read from one version. A mutant that applies the second onto the first's base, dropping the first's change, passed every lane test | applied at `31977dbd`: `TestTwoApprovalsOneBase` kills it (MR1) |
| 3 | low (design, for the coordinator) | `since` and `blocked` name a version's `saved_by`, its author: a version made by approving a proposal is named after its proposer (plan-1), not its approver (review-1), and the rows carry no approver, so the page cannot say "review-1 approved plan-1's edit as version 2". It matches `doc.history`'s `by` | not applied: a field in `DocSavedSince` and `DocBlock` is a fold lane's |
| 4 | low (text) | A result past 64 sections or 256 KB (a proposal's addition onto a save's) answers `doc_invalid` with `unsplit`'s fix, "its text no longer splits into sections", though the proposal's text splits and the merged one does not. Nothing is lost; it is a third answer beside applying and `doc_changed` | not applied: the words need the version applied onto at both call sites; a fold item |

**applyOnto, tried:** each case applies with both changes or answers `doc_changed`. The title changed by both names h1; a section the proposal removes and a save moved names it; a section added after one another save added after lands before it, both kept (the approval splits the proposal with the document's highest id used, so the two never share an id). Two approvals on one base apply the second onto the first's version. `TestApplyOntoKeepsEverySave` runs 4000 seeded cases of saves and a proposal that edit, rename, remove, add and move sections, the title included: 2642 applied, 1358 conflicts, and no applied case lost a save's section, a proposal's change, or kept a removed section. Past 64 sections or 256 KB, see finding 4.

**Integrity:** the hook and the proposal's stored body are untouched by the diff; the version records the proposal, approver, session and `applied_onto` (`TestApprovalAppliedOnto`, `TestTwoApprovalsOneBase`). A closed proposal's read stops at `proposal.Readable` before its body is parsed, so a redacted approved proposal reads `request_closed`. `proposal.Readable` and `proposal.get` share `reads`; the read and the approval share `approvedOnto`, `unsplit` and `approvalChanged`. `since` and `blocked` read the saver through the join `doc.history` uses (inferred: a redacted actor reads the same in both). **Migration 11300:** `applied_onto` is in `documentVersionKept` (SQLite's trigger); PostgreSQL's compares every column but text, note and sections; the down migration drops the tables; 11300 is above `lastReleased` (11201 on phase-2-build).

**Tests added**

| Test | Grade | Red run |
|---|---|---|
| `TestApplyOnto`: three rows (the title by both, a removed section moved since, added after a section another save added after) | keep | MR4: the first two fail |
| `TestApplyOntoKeepsEverySave` (internal, seeded) | keep | MR4: iteration 16 loses the proposal's h5 |
| `TestApplyOntoOverLimits` (internal) | keep | none: it pins finding 4's present answer |
| `TestTwoApprovalsOneBase` (both engines, `w.Check`) | keep | MR1 |
| `TestApprovalReadUnsplit` (both engines; the body written past the API, so no `w.Check`) | keep | 500 before `56b89d13` |

**Mutants** (each applied with perl, run on SQLite, restored from a copy and proved with `cmp` against `HEAD`):

| Mutant | Killer | Not killed by |
|---|---|---|
| MR1 the second of two approvals on one base drops the first's change (`approvedOnto` applies onto the version read when the current one is an approval's) | `TestTwoApprovalsOneBase` | `TestApprovalAppliedOnto`, `TestApprovalReadAgrees`, `TestDocChangedRefused` |
| MR2 `applied_onto` left empty (`AppliedOnto: onto * 0`) | `TestApprovalAppliedOnto` (four cases), `TestTwoApprovalsOneBase` | |
| MR3 `since` names the proposer, not the saver | `TestApprovalReadAgrees` (four cases) | `TestTwoApprovalsOneBase`: its proposer is the version's author |
| MR4 the overlap check off in `applyOnto` | `TestApplyOnto`, `TestApplyOntoKeepsEverySave` | |

**Reconciled:** the lane's counts (internal/doc 189, internal/proposal 189 on both engines at `4cd43222`) stand; its first M1 run in the package round failed to build, and its rerun killed it as recorded.

**Checks** at `56b89d13`, each gated by the load wait: `gofmt -l` none; `go vet ./...` clean; gen-api, then `check-api-drift` none (176 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`, tests and subtests counted): internal/doc 197 passed (the lane's 189 and 8 new), internal/proposal 189, internal/store/migrations 17, internal/core 175 (for `StaleApproval`); no failure or skip. No guard rule added, so no guard-check.

### B1f fold (R357)

**State (2026-11-09):** the coordinator's three calls on the review's findings 3 and 4 are in, each red first on both engines.

**What landed**
- `since` and `blocked` carry `approved_by` beside `saved_by` for a version saved by approving a proposal, read through the version's join of its approver, the one `doc.history` uses; it is absent for a version saved directly (finding 3).
- `unsplit`, which the approval and `doc.approval` share, answers a proposal applied onto version N whose merged text passes 256 KB or 64 sections with `doc_invalid`, field `text`: "The merged text, KEY applied onto version N, is B bytes, over the 256 KB a version holds." (or "has S sections, over the 64 a document holds."), and the fix "Deny KEY, and ask PROPOSER for a smaller edit against version N." A text that does not split for another reason keeps the earlier words (finding 4). A person's edited approval never reaches these words, since it is not applied onto a later save.
- `DocApprovalOut.sections` says it is empty when the edit's own text does not split against `read` (refused `version_conflict`, or `doc_invalid` with nothing saved since); `refused` names the merged text over the limit.
- The reference's `doc.approval` and `doc.save` rows, A2's `doc.save` and `doc.approval` rows and A3's `doc.approval` budget say the same; no A7 row names `doc_invalid`. gen-api for `approved_by` and the descriptions.

**Not tested:** "a redacted approver stays redacted" holds through the shared join, and actor handles are not a redactable field (`redact/register.go` leaves out `actor.*`), so no test pins it.

**Tests**

| Test | Grade | Red run |
|---|---|---|
| `TestTwoApprovalsOneBase`, extended: the approver in `since` and `blocked`, and a direct save by a person, where `blocked` and `since` name version 4 by lead with no approver and version 3 with its approver | keep | failed on both engines before `1d56c0d7`: no approver |
| `TestApplyOntoOverLimits` (internal), extended: the exact words, the fix, and the earlier words for a text that is not merged | keep | failed on the detail and the fix, with `unsplit`'s new signature and the earlier words |

**Mutant** (applied with perl, run on SQLite, restored from a copy and proved with `cmp` against `HEAD`):

| Mutant | Killer |
|---|---|
| MF1 `since` without the approver (`ApprovedBy: ""` in `DocSavedSince`) | `TestTwoApprovalsOneBase`: `since` reads no approver for versions 3 and 2 |

**Checks** at `a58466d4`, each gated by the load wait: `gofmt -l` none; `go vet ./...` clean; gen-api, then `check-api-drift` none (176 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`, tests and subtests counted): internal/doc 197 passed, internal/proposal 189, internal/api 25, internal/httpapi 79, internal/apitest 105 and 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`: SQLite has no roles); no failure.

## B1g. Mark as still right, who changed a named thing, and Linked here's section

**State (2026-11-09):** built on `4ebc8303` (design-docs-build's head) for R351. Server only; product-wide. Reviewed: one finding, folded as R356 rules (B1g review, B1g fold).

### Premise rechecks

| Claim | Where | State |
|---|---|---|
| No operation marks a section still right; only a save that changes the section clears its mark | the doc operations, `internal/api/register.go:1061-1150`; `seen_seq` is written by `rebuildRefs` alone (`internal/doc/store.go:468-527`) | holds |
| needs_updating's changes carry kind, name and change alone | `DocChange`, `internal/api/document.go:95-99` | holds |
| `linked` names no section | `linked` matched the look's path only (`internal/doc/core.go:302-331`) | holds |
| Baton's ask has no row; `closeAsks` closes the proposer's asks | `stale.go:26-30`, plan section 3; `stale.go:61-63` | holds |

### What landed

- **`doc.still_right`** (`internal/doc/mark.go`), `POST /v1/workspaces/{ws}/docs/{doc}/still-right`: a person with write on the web, the version read, a section of it. It moves the section's changed names' `seen_seq` to the seq the reference hook gives each, so the mark, Baton's ask (the same reading) and the docs line clear, and a later change to a name marks the section again. It closes every agent's open asks to update the section (`closeAsksOf`; `closeAsks` keeps its proposer filter, so the approval path in `proposed.go` is untouched), records `doc.marked_still_right` with the section and the names cleared (20, then a count), and leaves a pending proposal pending. Refusals: `422 doc_section_unknown`, `409 doc_not_marked` (new: the section does not need updating), and the common ones. Guard `doc_still_right` in `guardcases.txt`; no agent-check entry, as the operation takes no agent text.
- **Who changed it:** each Needs updating change carries `by` (the handle on the event at the hook's seq), `at` and, for a decision answered, `answer` (its text, else its option's label, cut to 80 bytes) and, answered again, `replaced`, the answer before it. An operation gone has no `by` or `at`: no event dates it. `doc.stale`'s rows keep their words alone, so its 3 KB budget is unchanged.
- **Linked here's section:** each `linked` decision names the section its look's `#section` points to, when the version read has that section; a `#comment-…` address names none.
- **No table and no migration:** `document_ref` is derived and mutable, so the mark moves `seen_seq` in place.
- **The text:** the API reference's `doc.still_right` and `doc.read` rows; the plan's operations list, codes, section 3 and section 6 rows; appendix A2, A3, A6 and A7.

**A known limit: an operation gone.** The reference hook gives an operation the registry no longer has `Gone`, always (`internal/app/dochooks.go:112`), because no event records its going. The mark sees such a name at `Gone`; marking it at the event current when marked would never clear it, since `Gone` is above every seq. So if the operation comes back and goes again, the section is not marked again for it until a save changes the section's text (`rebuildRefs` keeps an unchanged section's `seen_seq`, and a changed section drops a name still gone or sees a returned one at the save). The cost: operations go only at a server upgrade, so this needs two more upgrades with the section untouched. Dating the going needs a record of the registry's operations at each start and a hook change in `internal/app`. No test exercises an operation gone in `internal/doc`.

### Tests

Red: SQLite, with `HEAD`'s `stale.go` and `core.go` and a stub `mark.go`, then restored. Green: both engines. Each ends with `w.Check`.

| Test | Grade | Red run |
|---|---|---|
| `TestDocStillRight` | keep | "h2 needs updating … By: At:0 Answer:" |
| `TestDocStillRightRefused` | keep | "500 … not built yet; want 428" |
| `TestDocStillRightLeavesProposal` | keep | "500 …; want 200" |
| `TestDocLinkedDecisions` (extended) | keep | "PA-D1 … []", want "[h2]" |
| `TestDocNeedsUpdatingFits` | keep | "answered_again by \"\" at 0, answer 0 bytes" |

### Mutants

Each applied by perl, run on both engines, restored and proved with `cmp` against `HEAD`; each failed on SQLite and PostgreSQL.

| Mutant | Killer |
|---|---|
| M1 the mark sets every name at `Gone`, so no later change marks it again | `TestDocStillRight`: "after the answer given again the outline flags map[], want h2 marked again" |
| M2 the asks left open (`closeAsksOf` dropped) | `TestDocStillRight`: "after the mark doc.stale = [PA-1/h2/lead], want nothing"; "lead's ask closed at 0" |
| M3 `by` names the document's saver (the actor join on the latest version's `saved_by`) | `TestDocStillRight`: "By:plan-1 … want … By:rev-1" |

### Checks

At `4ca02790`, each gated on the load: `gofmt` none; `go vet ./...` clean; `gen-api` changed nothing; `check-api-drift` none (176 operations); `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`; top-level tests, then SQLite and PostgreSQL subtests passed): doc 66 (59, 59), needs 41 (39, 39; `TestNeedsPartTimes` skipped), store 9 (6, 5), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32; `TestRuntimeRoleCannotEditEvents` skips SQLite); none failed. `guard-check ./internal/doc`: 29 cases, every one as expected, `doc_still_right` failing `TestDocStillRight` on both engines. No migration, so no migrate run.

### Commits

| Commit | What |
|---|---|
| `ac04ad44` | doc.still_right, who changed a named thing and the answer it replaced, Linked here's section; gen-api; the reference rows |
| `2b19dd48` | mark.go names the limit for an operation gone |
| `4ca02790` | The plan and appendix text |
| `8c50f43d` | The B1g section |
| `ac379a8d` | Review: another document's ask stays open after the mark (pinned) |
| `44ca1cb1` | Review: the mark's event names what it cleared; a person of another workspace is refused (pinned) |
| `9fbfaa95` | The B1g review |
| `1fefa014` | Review: the redaction probe ran on SQLite |
| `24752a54` | Fold: each change's seq and `through` on the read; the mark clears through it, with `changed_since`; the redaction, ticket-moved and worst-case budget tests; gen-api |
| `cec7a0e8` | Fold: the reference, A2, A3 and A6 rows |
| `46404e44` | The B1g fold |
| `99488ebe` | Fold: the plan's section 3 |
| `94ebe4ec` | Fold check: a later change to another name is warned of alone, and `through` counts the name left out (pinned) |
| (this record) | The B1g fold check |

### B1g review

**B1g review** (2026-11-09) reviewed `4ebc8303..8c50f43d` against R351 and R355. **Direction:** it fits R351 (a web-only, writer, versioned operation with its guard, code and reference row; no table, since `document_ref` is derived; `linked` reads the version read) except for one thing. The mark clears what has changed when it lands, not what the person read. **Verdict:** merge after a fold for finding 1. Everything else stands.

| # | Finding | Severity | What was done |
|---|---|---|---|
| 1 | **A change landing between the read and the mark is cleared too.** `doc.still_right`'s body names only the section and `expected_version`. A decision answered again doesn't move the document's version, and `Apply` reads the changed names at the mark and sets each to the hook's current seq (`mark.go:56-61, 89-90`). A probe (lead reads h2, "answered by rev-1: Email"; lead answers again; the mark with version 1) answered 200 and cleared h2 on SQLite: "the answer given after the read was cleared by the mark: flags map[], want h2 still marked". R351's "clears for the changes it named" and the plan's section 3 ("to the changes it names") don't hold. | high | Design item for a fold. The body names what the reader saw (each change's seq, or the read's last event), and the mark clears a name only up to it, so a later change keeps the section marked, or it refuses and the person reads again. It needs gen-api, the reference row and the probe as its red test. |
| 2 | Nothing pinned that the mark closes only this document's asks. `closeAsksOf` without its `ticket_id` filter passed every internal/doc test at `8c50f43d` (SQLite). | low | Applied at `ac379a8d`: `TestDocStillRightLeavesProposal` asks about another document's h2 and checks the ask stays open. Red: the mutant failed it on both engines (`mark_test.go:198`, "another document's ask closed at 11, want open"). |
| 3 | The event's names (what the mark cleared) and a person of another workspace were not tested. | low | Applied at `44ca1cb1`: `TestDocStillRight` reads the payload's names, with seq and `names_more`. Red: the names left out failed it on SQLite ("names":[],"names_more":1). `TestDocStillRightRefused` sends the mark as an admin of another workspace only and gets 404. That pins the registry's answer, so it has no red run. |
| 4 | No test checks a redacted answer in Needs updating. | low | Fold item. A probe redacted both answers' text with `redaction.apply`. On SQLite, `answer` and `replaced` then read as redaction's marker, and a scan of all 55 tables found no copy of the text: 3 before the apply (`event.payload`, `decision.search_text`, `decision_answer.text`) and none after. The fold can adopt the probe as a test. |
| 5 | `by` and `at` for a ticket moved are not tested (`TestDocNeedsUpdatingSays` reads only the change). `TestDocNeedsUpdatingFits` uses the longest handle (40, the pattern's limit) and answers (80 bytes), but 5-byte decision keys and a 15 KB section, against `MaxSectionBytes`' 16 KB. | low | Fold item, optional. At worst, five changes add about 2.5 KB to the parts that never give way. Comments, then names, still give way, so the read fits (inferred). |

**The judge items.** (1) A viewer and an agent's session get 403, a person of another workspace 404, a missing version 428 and a stale one `version_conflict`. Clearing only what was named fails (finding 1). (2) `closeAsksOf` filters on the document's ticket and the section, so only this document's asks close (now pinned). The pending proposal stays (`TestDocStillRightLeavesProposal`), and the event names what it cleared (now pinned). (3) An answer given again and a decision answered for the first time carry who, when and the answers (`TestDocStillRight`). A ticket moved takes the event's actor and time. An operation gone, at `Gone`, gets neither, and a state gone takes the `config.changed` event's. Both are read from `changes()`, not tested. (4) `linked` gets the read version's sections (`core.go:398`). `TestDocLinkedDecisions` names h2, and names nothing for a section gone or a `#comment-…` address. (5) Redaction holds (finding 4). (6) The Gone limit is said plainly in `mark.go:84-88`, the plan's section 3 and the B1g section, as R355 accepts it.

| Mutant | Killer | Result |
|---|---|---|
| R1 a change between the read and the mark cleared too | none | It is `HEAD`'s behaviour (finding 1), so it can't be applied apart. The probe fails at `HEAD` and becomes its killer once the fold lands. |
| R2 another document's ask closed (`closeAsksOf` without `ticket_id = ?`) | `TestDocStillRightLeavesProposal`, `mark_test.go:198` | Survived at `8c50f43d`; killed on both engines after `ac379a8d` |
| R3 a redacted answer shown in `replaced` | none | Can't be built. Redaction leaves no copy of the text for a mutant to read (finding 4's scan). |

Each mutant was applied by perl, restored from a copy and proved with `cmp` against `HEAD`. The lane's runs at `4ca02790` were reconciled, not rerun: store, api, httpapi, apitest, guard-check, gen-api and drift. Checks at `44ca1cb1`: `gofmt` none; `go vet ./internal/doc` clean. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`): internal/doc 66 top-level tests, 59 SQLite and 59 PostgreSQL subtests passed; internal/needs 41 passed and 1 skipped (`TestNeedsPartTimes`), with 39 and 39 subtests. None failed. No rule was added, so no guard-check ran.

### B1g fold

**B1g fold** (2026-11-09) folds the review's finding 1 as R356 rules, and its items 4 and 5.

| Item | What landed |
|---|---|
| R356 1, the race | The section read gives each change's `seq`, the event the reference hook dates it by (an operation gone has none), and `through`, the highest seq of the section's changes, those counted in `changed_more` too, so a change before the read is never named as one after it (`needsUpdating`, `stale.go`). `doc.still_right` requires `through`, as `redaction.apply` requires `as_of_seq`: without it, `400 validation_failed` names the field. It clears the names whose change is at or below `through`, and an operation gone at any `through`, since `Gone` is above every seq and nothing dates a later change to it. A change after `through` keeps the section marked. The answer is 200 with one `changed_since` warning under `through`, naming each later change with who made it and its seq (20, then a count; `mark.go`). The event's payload adds `through` and names only what was cleared, so a mark that clears nothing records `"names":[]`. The open asks still close. |
| R356 2, a redacted answer | The review's probe is `TestDocNeedsUpdatingRedacted`, on both engines. It doesn't end with `w.Check`: after `redaction.apply` on both answers' text, the check reports "a decision row that its events do not rebuild" (`decision.overridden` at version_after 3 after version 1), with `HEAD`'s code too. That is a finding for redaction, outside this fold. |
| R356 3, a ticket moved and the budget at its worst | `TestDocNeedsUpdatingSays` reads h3's ticket reopened: by lead, at the second move's time, with its seq and `through`. `TestDocNeedsUpdatingFits` now uses a section of exactly `MaxSectionBytes` (16 KB) and 22-byte decision keys (18-digit numbers), with `seq` and `through`. The read is 24,270 bytes, the comments giving way, and the parts that never give way come to 18,767 bytes: 19,061 with 10-character workspace keys and 19-digit seqs. |
| The text | The API reference's `doc.read` and `doc.still_right` rows; the plan's section 3; appendix A2's two rows, A3's section row and A6's rule row; `DocAck`'s warnings and the registry's summary; then gen-api and check-api-drift. |

| Test | Grade | Red run |
|---|---|---|
| `TestDocStillRightRace` (new, the review's probe) | keep | "the answer given after the read was cleared by the mark: flags map[], want h2 still marked"; "the mark warned [], want changed_since under through" |
| `TestDocStillRight` (each change's seq and `through`) | keep | "Seq:0 … Through:0 …, want … Seq:6 … through its seq" |
| `TestDocStillRightRefused` (without `through`) | keep | None: the schema is the change, and the check pins the registry's answer |
| `TestDocNeedsUpdatingRedacted` (new, the review's probe) | keep | None: it pins `HEAD`'s behaviour; the review's R3 can't be built |
| `TestDocNeedsUpdatingSays` (a ticket moved) | keep | "Seq:0 … Through:0 …, want PA-1 reopened by lead … the last move's seq 11"; `by` and `at` pin `HEAD`'s |
| `TestDocNeedsUpdatingFits` (the worst case) | keep | "seq 0 through 0; want a 22-byte key … a seq at most through" |

Red: both engines, with `HEAD`'s `mark.go` and `stale.go` and the new API kept, then restored and proved with `cmp`.

| Mutant | Killer |
|---|---|
| M1 `through` ignored (compared with `Gone`, so every change is cleared and nothing warned) | `TestDocStillRightRace`, `mark_test.go:221`: "the answer given after the read was cleared by the mark" |
| M2 the warning dropped (a later change kept marked, unnamed) | `TestDocStillRightRace`, `mark_test.go:225`: "the mark warned [], want changed_since under through" |
| M3 the seq left off the read | `TestDocStillRight` (`mark_test.go:101`), `TestDocStillRightRefused`, `TestDocStillRightRace` (`:214`), `TestDocNeedsUpdatingFits` (`:384`), `TestDocNeedsUpdatingSays` (`reads_test.go:253`) |

Each was applied by perl, failed on SQLite and PostgreSQL, was restored with `git checkout` and proved with `cmp` against `HEAD`. M2 reads "a later change cleared with no warning" as the warning dropped, since a later change cleared with no warning is M1.

**Checks** at `24752a54`, each gated on the load: `gofmt` none; `go vet ./...` clean; gen-api wrote `api/openapi.json` and `web/src/api/schema.d.ts`, committed; `check-api-drift` none (176 operations), again at `cec7a0e8`; `TestImportGraph` ok. Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`; top-level tests, then SQLite and PostgreSQL subtests one level down): doc 68 (61, 61), needs 41 and 1 skipped (37, 37), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32); none failed. `guard-check ./internal/doc`: 29 cases, every one as expected, 197 tests passing with no guard off; `doc_still_right` fails `TestDocStillRight` on both engines.

### B1g fold check

**B1g fold check** (2026-11-09) checked `1fefa014..99488ebe` against R356 and the coordinator's call that `through` is the highest seq of all the section's changes, those counted in `changed_more` too. **Direction:** it fits. The read takes `through` over every change before the cut to five (`stale.go`), the schema requires it, and the mark clears at or below it and answers 200 with `changed_since` for the rest. **Verdict:** merge. Applied at `94ebe4ec`: `TestDocStillRightRaceOtherName`, and `TestDocNeedsUpdatingFits` pins `through` at the answer counted in `changed_more`.

| The race, probed on SQLite | What happened |
|---|---|
| One name changed before the read and again after it | `TestDocStillRightRace`: the section stays marked, and `changed_since` names the answer given again. |
| Another name changed after the read | The name read is cleared, and the event names it alone. `changed_since` names the other alone ("answered by rev-1 (seq 8)"), and the section stays marked for it. Nothing pinned that the warning leaves out a cleared name, so `TestDocStillRightRaceOtherName` does now. |
| An operation gone after the read, marked through the read | Cleared with no warning, and the event names it at seq `Gone`. The reference row and appendix A2 say so ("an operation gone, which has no seq, at any"): nothing dates the going. This is the Gone limit R355 let stand, met in the race. |
| A `through` above the workspace's last seq | Accepted: 200, every current change cleared, no warning, and the event records that `through`. |
| A `through` from another document's read | Accepted the same way. Seqs are workspace-wide, so it cleared an answer given again after this section's read, with no warning. |

The last two come only from a client that doesn't send its own read's `through`, and the mark then does what it did before the fold, so neither blocks. Refusing a `through` above the workspace's last seq would be cheap. One from another document's read can't be told apart. That is a coordinator call, not applied. **The warning** names each later change with who made it and its seq, and the event lists only what was cleared (both pinned now). **The budget:** `needsUpdating` is filled before `sectionParts` measures, and comments give way before names (`core.go`). This run matches the fold's numbers: the read is 24,270 bytes, and the parts that never give way 18,767, or 19,061 at their longest.

| Test | Grade | Red run |
|---|---|---|
| `TestDocStillRightRaceOtherName` (new) | keep | Mutant C, both engines: "the mark warned [… PA-D1 answered by rev-1 (seq 6); PA-D2 answered by rev-1 (seq 7) …], want changed_since naming PA-D2 … alone" |
| `TestDocNeedsUpdatingFits` (`through`) | keep | Mutant D, both engines: "want 5 names and 1 more, through the last answer's seq, the one left out" |

| Mutant | Killer |
|---|---|
| A `through` compared with `<` (the change at `through` stays marked) | `TestDocStillRight`, `mark_test.go:114`; also `TestDocStillRightRace` (`:239`) and `TestDocStillRightRefused` (`:192`) |
| B the event names what it didn't clear (`refs` for `cleared`) | `TestDocStillRightRace`, `mark_test.go:234` |
| C the warning names the cleared change too (`changedSince` given every name) | Survived at `99488ebe`; `TestDocStillRightRaceOtherName`, `mark_test.go:266`, after `94ebe4ec` |
| D `through` taken over the five names shown | `TestDocNeedsUpdatingFits`, `mark_test.go:411` |

Each was applied by perl, failed on SQLite and PostgreSQL, was restored with `git checkout` and proved with `cmp` against `HEAD`. **Checks** at `94ebe4ec`, each gated on the load: `gofmt` none; `go vet ./internal/doc` clean; internal/doc on both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`): 69 top-level tests, 62 SQLite and 62 PostgreSQL subtests, none failed. The fold's other runs were reconciled, not rerun: needs, api, httpapi, apitest, guard-check, gen-api and drift. The API didn't change here. **Found:** the event names an operation gone at seq 9223372036854775807 (`Gone`), more than a JavaScript number holds exactly. That comes from B1g, not the fold.

## B2b. A proposed edit and History

Built in four lanes, on the server side and B2a, with the coordinator's calls R348 and R350 between them.

### Premise rechecks

| Brief's claim | State |
|---|---|
| doc.history lists every version with who, approver, session, restore and `edited`, and diffs two by section and word, cut at 32 KB | holds (DocVersionRow, DocHistoryOut); the words are `strings.Fields` joined, so paragraphs and markdown don't survive |
| Undo restores the previous version with doc.restore | replaced (R348): Approve counts down in the house SendBar with Undo and Send now (useUndoSend), and nothing is sent until it ends |
| The server diffs a proposal | no: a proposal's body is `{expected_version, text}`; the browser splits sections and diffs words (lib/docProposal, a port of split.go's) |
| Approving from the web | `doc.save` was missing from PROPOSAL_ROUTES; added, with its test |
| A version saved since approves when the proposal's sections are untouched (doc-proposal.html:139-141) | the server refuses any later version (version_conflict, `core/cmd.go`'s check; TestDocChangedRefused), and the stored text would undo the other save. R350: the server applies the proposal onto the current version (B1f, another branch) and the page diffs what approving would save |
| A reader sees the design's reader bar | no: proposal.get answers 404 unless the person may approve or deny, and doc.comment takes write. R350: not built; 184 pins the reader's view |
| The banner a pending proposal shows on the document | waits for the page's B1e reads (R348); not B2b's |

### What landed

- **History** at `/w/:ws/docs/:key/history`: every version with who saved it, the approver and an agent's session, restores and "approved with edits"; two versions compared by section and word with the cut's fix; Restore… asking first, its focus returning to its trigger after Cancel; Older versions. The document's head gains History.
- **A proposed edit** at `/w/:ws/docs/:key?proposal=KEY`: Side by side from 700 pixels and In the text below, the choice kept in the browser (BAT-D48); What approving does in the design's card, and the names the edit adds; Approve through the house countdown with Undo and Send now; Deny… asking why; refusals in the page's words (doc_changed and version_conflict with their fix, own_proposal). Edit before approving is drawn off on a wide screen (B2d's, R344).
- **A version saved since** (R350): `applyOnto` applies the proposal's sections (matched to its own version's by heading, in order) onto the current version: a changed section is replaced, a removed one taken out, an added or moved one placed after the section before it in the proposal; sections it leaves alone keep the current version's words. The page diffs that against the current version, so another person's save never shows as the proposal's change, and names who saved which version and which sections ("lead saved version 2, which changes section 3 only"). When a section the proposal changes, removes or adds next to changed since, a danger notice and the bar say it no longer applies, and Approve is off before anything is sent. The rule mirrors B1f's brief; until B1f merges the server answers version_conflict.
- **On a phone** the send bar puts its buttons under its two lines, as design-docs-phone.html draws: an opt-in SendBar prop (`under`), so the bars decision-phone.html draws keep their words beside the buttons.

### Tests

| Test | Grade | Red run |
|---|---|---|
| lib/docHistory (+7) | keep | mutants M1-M5, each 1 failed |
| lib/docProposal: split, words, proposedDiff, editView, names (10) | keep | 184 and 185 red on a UI without the page |
| lib/docProposal: applyOnto (4) and savedSince (1) | keep | against a stub that keeps the proposal's whole text (the page before R350): 4 failed, 11 passed |
| approvals.test.ts: doc.save's route | keep | throws without the row |
| 184-doc-proposal: the views and their geometry, the choice kept, axe; a reader told it isn't theirs | keep | with 185, 8 failed on the UI without the page (184's 2, desktop and phone); the reader's test pins the server's rule (no red) |
| 185-approve-undo-deny: the countdown, Undo, Send now; Deny…; the proposal's own section saved since (doc_changed while open, then said before Approve); another section saved since (named, left out of the diff, Approve on) | keep | the last two: 4 failed (desktop and phone) on the UI before R350 |
| 185: another section saved since, then Send now: a new version with both changes | keep, `test.fail()` until B1f merges, then a plain test | fails as expected (version_conflict) |
| 186-history-restore | keep | red, desktop and phone, on a UI without the route; Restore's focus and Older versions pin behaviour |

### Mutants (each restored and proved equal with `cmp`)

| Mutant | Killed by |
|---|---|
| Undo still sending | 185, "Approve counts down…" (state approved, expected pending) |
| The countdown skipped | 185, "Approve counts down…" (no "in N s") |
| In the text by default at 1280 | docProposal.test.ts's editView test; 184 desktop (data-view inline) |
| The later save dropped (approving saves the proposal's whole text) | the stub run above: 4 failed |
| The proposal's own section's change since not stale | docProposal.test.ts, "is stale when…" (1 failed, 14 passed) |
| An added section placed at the end | docProposal.test.ts, "places a section it adds…" (1 failed, 14 passed) |

### Pictures

The owner's view (lead, who may write), Project A, Slate light and Graphite dark, 1280x800 and 390x844, each beside its design page, with 14 differences named with their causes. The main ones: the countdown keeps the house words ("Sending in N s", R350); the send bar's summary is one string; What approving does lists the version saved only (Clears needs updating waits for B1e's reads); a proposal no longer applying says "which changes section 2", not which sentence, and has no "Ask plan-1 to propose again" (no such operation); the reader's bar isn't built (R350); History's words are one flat line, Restore… sits in a row's menu, and the restore dialog doesn't name the keys a version brings back.

### Checks

On the tree at `0861efb6`, each after the load gate: the web typecheck, clean; Vitest, 152 files and 1,352 tests passed; `npm run build` passes its bundle check; guard-check, 188 cases as expected; Playwright 180, 182 to 186 and p01, desktop and phone, `--workers=2`, on a binary built with that UI: 54 passed (two of them 185's expected failure); WebKit on 184 to 186 at 1280: 11 passed (one the expected failure).

### Commits

| Commit | What |
|---|---|
| `cd5c4e33` | History, two versions compared, Restore… asking first |
| `cdd77130` | The proposed edit, compared in the browser, approved through the house countdown |
| `4d7d63f0` | 184 pins a reader's view |
| `eca6b939` | What approving saves, onto a version saved since (R350); the phone bar's buttons under its lines; the design's card |
| `0861efb6` | The send bar 18 below the review |
| this record's | The B2b section |
| `b8853849` | design-docs-build merged in (B1f with `doc.approval`, and B2a-2) |
| `41758859` | The page reads what approving saves from the server (R354, R357); 185's new cases |
| this record's | The B2b lane 5 subsection |

### B2b lane 5: the server's read

**State (2026-11-09):** R354 and R357. design-docs-build (`f68b5253`) merged at `b8853849`, keeping both sides: the record holds design-docs-build's sections, then B2b's, and `Doc.tsx` imports both the History and Agent icons. gen-api changed nothing; `check-api-drift` none (176 operations).

**Premise rechecks**

| Claim | Where | State |
|---|---|---|
| `doc.approval` answers the text approving saves, its sections by id, `since`, `blocked` and `refused` | `internal/doc/approval.go` `readApproval`; `DocApprovalOut` | holds; when refused, `text` is absent and `sections` are the edit's against `read` |
| The server names a renamed section as one | `Diff` and `assign` (`split.go`, R326) | holds; lane 4's page matched by heading and drew it removed and added |
| A plain move reads the same on lane 4's page and the server | lane 4's longest increasing run; the server's `lcs` | holds: 185's moved case passed on lane 4's page |
| A closed proposal reads `request_closed` | `proposal.Readable`, `closed` (`internal/proposal/hook.go`) | holds: "KEY is STATE: it can no longer be approved, denied or withdrawn." |

**What landed**
- **The diff:** while the proposal waits, the page reads `doc.approval` after the proposal and the current version, and compares the current version with its `text`, section by section as its `sections` name them (`approvalDiff`: the saved text split and walked in order, the unchanged sections matched to the version's, the words compared in the browser, a renamed section's heading with its words). Another person's save never shows, and a renamed or moved section reads as the server names it.
- **The line for versions saved since** is `since`'s (`sinceWords`): each saver and an approved edit's approver ("plan-1’s edit, approved by lead, saved version 2, which changes section 3 only"), with `since_more` as earlier versions.
- **When approving would be refused,** the danger notice names who saved each blocking section from `blocked` (`blockedWords`) and ends with `refused.fix` word for word; another refusal shows its detail and fix. Approve is off and the bar says why. The refused edit's diff is against its own version, as `sections` then names; a decided proposal's is the proposal against its version, matched by heading (`proposedDiff`).
- **A proposal decided a moment ago:** when `proposal.get` read it pending and `doc.approval` answers `request_closed`, the page reads the proposal again and says "PA-P1 was decided a moment ago." with the server's words; Approve is off and the outcome shows.
- lib's `applyOnto` and `savedSince` and their tests are gone (nothing else used them), and with them the page's read of History for the savers.

**Tests.** Red runs on a binary of the merged server with lane 4's UI, 185 desktop: 4 failed, 5 passed.

| Test | Grade | Red run |
|---|---|---|
| 185 "The proposal’s own section saved since…" (changed: the fix in the server's words) | keep | received "…plan-1 can propose it again against version 2." |
| 185 "Another section saved since, then Approve and Send now" (`test.fail()` removed; its `doc.export` lines run and pass) | keep | none in this lane: it passed on lane 4's page once B1f's server merged, the change it waited for |
| 185 "A version saved by approving another edit is named with its proposer and its approver" (new) | keep | received "plan-1 saved version 2, which changes section 3 only" |
| 185 "A renamed section reads as one section, renamed, as the server names it" (new) | keep | 2 sections, expected 1 |
| 185 "A moved section reads as the server names it" (new) | keep | none: passed on lane 4's page; it pins the agreement, the page's sections equal to `doc.approval`'s |
| 185 "A proposal someone else decided a moment ago…" (new; the page's first proposal read is held while another member denies) | keep | no "decided" notice, Approve on |
| `docProposal.test.ts`: `approvalDiff` (4 cases), `sinceWords` and `blockedWords` (2) (new; `applyOnto`'s 5 deleted) | keep | M2 |

Green: 184 and 185, desktop and phone, 22 passed, before the end checks.

**Mutants** (each applied with perl, run on 185 desktop over a rebuilt UI, restored from a copy and proved with `cmp` against `HEAD`):

| Mutant | Killer |
|---|---|
| M1 the page diffs the proposal's whole text (`proposedDiff(sections, body.text)`) instead of `doc.approval`'s | 185 "Another section saved since…" and "A renamed section…" |
| M2 the approver left out of the since line (`whoSaved(g.by, undefined, …)`) | 185 "A version saved by approving another edit…"; `docProposal.test.ts` `sinceWords` |
| M3 Approve on when `refused` is set (`stops` out of `canSend`) | 185 "The proposal’s own section saved since…": Approve enabled after the reload |

**Pictures** (lead's view, the owner's; Slate light and Graphite dark at 1280 and 390, beside `doc-proposal.html`; the picture index amended): the blocked notice retaken (`stale-*-own`), the approver in the since line (`moved-*-approved`) and a renamed section (`renamed-*-heading`). Differences: the notice's last sentence is the server's fix, which names Edit before approving (B2d's, drawn off), not the design's "plan-1 can propose it again"; the refused edit's diff is against the version it was read from; the design draws no rename.

**Checks** at `41758859`, on a binary built with that UI, each after the load gate: the web typecheck, clean; Vitest, 152 files and 1,358 tests passed; `npm run build` passes its bundle check; guard-check, 188 cases as expected; Playwright 180, 182 to 187 and p01, desktop and phone, `--workers=2`: 81 passed and 1 failed, 183 phone "A link to a comment past its section’s first ten…" (`toBeInViewport`, ratio 0). Alone it failed 2 of 3 at two workers, then passed 6 of 6 at one worker and 8 of 8 at two; on lane 4's UI it passed 17 of 17. This lane changed nothing on the document's page, so it reads as a timing flake under load, for the coordinator. WebKit on 184 to 186 at 1280: 15 passed. internal/doc on both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -json`, tests and subtests counted): 218 passed; none failed or skipped.

### B2b review

**Verdict: merge,** with the four items applied below. **Direction:** the package follows its rulings: the house countdown (R348), the server's read of what approving saves and who saved since (R350, R354, R357), History from doc.history's rows (R338), and the reader told the proposal isn't there (R350). The findings are fidelity and coverage, not direction.

**Findings**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | medium | On a phone, Show the edit's two choices were 28 pixels tall, where design-docs-phone.html draws them about 48 and targets are 44; the picture index didn't name it | applied at `9567538f`: 44 at 699 pixels and below, and 184's phone case asserts it (red: "a 44-pixel target", received 28) |
| 2 | medium | 183's phone flake was the page's, not the test's. The document's page scrolled to a `#comment` link's comment in an animation frame queued just after the state that draws it, so a frame that came before React's render found nothing and never scrolled. No wait in the test could fix it: the scroll had already missed | applied at `fcd3c7ec`: the page scrolls from an effect once the comment is drawn. Red: a probe running frames before the render (183's case) failed desktop and phone (viewport ratio 0); green after, and 183 phone `--repeat-each=4` at two workers, 24 passed. 183 gains that case, "…scrolls to it when a frame comes before the render" (every frame runs before the render): red on the page before `fcd3c7ec`, 2 failed (desktop and phone, ratio 0); 183 then 15 passed |
| 3 | low | `DocRefusal.code`'s enum lacked `version_conflict`, which doc.approval answers and `DocApprovalOut.refused` names | applied at `e5f8022e`, with gen-api; check-api-drift none (176 operations) |
| 4 | low | No test undid at the countdown's last moment: PendingSend's test undid with 2 seconds left, so mutant M1 below survived it | applied at `21cfaa52`: Undo at 9,999 ms still stops the send |
| 5 | low, design | Deny…'s reason isn't in the design's card with the bar ("Why deny PA-P14?" over the bar, with Cancel); the page shows a field above the bar with the house's "Don’t deny", and Deny… moves focus to Don’t deny, not the field. Not in the picture index | for a fold, with a picture |
| 6 | low, design | While it counts down, the bar drops the line naming what it sends (the design's "PA-P14 · version 7 of …"): SendBar's waiting state shows only "Sending in N s". The house's component, beside R350's words | for the house's send bar, not B2b's |
| 7 | low, design | History is a wide page (a 24-pixel gutter); doc-history.html draws the house page's width, as the proposed edit's page has it. Not in the picture index | for a fold, with a picture |
| 8 | low | After a refused send, the page writes its own fix ("Deny it and ask plan-1 to propose it again, or edit it before approving."), while the notice before sending is the server's fix word for word; Edit before approving stays off until B2d | for a fold |

**Behaviour,** shown by a scratch probe (deleted) on desktop and phone, besides the lane's tests: Approve moves focus to Undo, and Undo back to Approve; Undo while the bar says "in 1 s" sends nothing (still pending, version 1); a double Send now saves one version and shows no error; another section saved while the countdown runs is kept, with the edit, in the version Send now saves. Restore…'s dialog takes focus on its title, and after Restore focus returns to "More for version 1" (186 pins it after Cancel). The since line, the blocked notice, a proposal decided a moment ago, the 32 KB cut with its fix and the reader's "isn't here" are the lane's 184 to 186 cases, reconciled, not rerun apart. At 390 every control measured is 44 tall (Approve, Deny…, Undo, Send now, Compare, a version's pick and its More); at 1280 they keep the house's sizes. The diff's insertions and deletions carry "Put in:" and "Taken out:" for screen readers, pinned by 184 and 186. axe is clean on each page in 184, 185 and 186.

**Tests against the design:** 184 asserts the geometry the design draws: side by side on one line at 1280 with the proposal on the right, the side right of the diff, in the text at 390, stacked when toggled on a phone, the choice kept across a reload, and now the phone's 44-pixel toggle. 186 asserts the list beside the diff and Compare's place. 185 asserts words and states; the phone bar's buttons under its lines (R350) are shown in pictures only.

**Pictures:** read at full scale beside their design pages: the proposed edit as it opens (1280 Slate light, 390 Slate light), approving (1280), Deny (1280 Slate light, 390 Graphite dark), a version saved since (approved, and the proposal's own), History (1280) and Restore (1280 Graphite dark). The rest are as the picture index says (not reread). Differences it doesn't name are findings 1, 5, 6 and 7, plus History's version picks drawn as the house's checkbox, where the design draws a radio dot. Finding 1's before and after pictures, the proposed edit at 390, are in the review's scratch.

**Mutants** (applied with perl, run in proxy mode over a rebuilt UI, restored from copies and proved with `cmp` against the head):

| Mutant | Killer |
|---|---|
| M1 Undo at the last second still sends (PendingSend's undo refuses with under a second left) | `decisions.test.ts`, "sends only when the 10 s window ends, and undo stops it" (the last-moment lines from `21cfaa52`) |
| M2 Restore without asking (Restore… restores at once) | 186 "Restore… asks first…", desktop and phone |
| M3 the diff's deletions with no screen-reader words (Marked's "Taken out:" removed) | 184 "A proposed edit shows…" (desktop); 186 "History lists…", desktop and phone |

**Checks,** each after the load gate. The lane's Playwright count reconciles: 82 = 81 passed + 1 flaky, 42 desktop and 40 phone by the specs' tests and tags. Here, after the applied items: the web typecheck, clean; Vitest on decisions, docProposal, docHistory and approvals, 4 files and 128 passed; `npm run build` passes its bundle check; gen-api, then check-api-drift, none; Playwright 183 to 186 with the probes, desktop and phone, `--workers=2`, on a binary rebuilt with the UI: 55 passed (43 of 183 to 186, and 12 probes); 183 phone four times over at two workers: 24 passed. The probes on the head before the items: 10 passed, 2 failed (finding 2's).

| Commit | What |
|---|---|
| `e5f8022e` | DocRefusal.code names version_conflict |
| `fcd3c7ec` | A `#comment` link scrolls once its comment is drawn |
| `9567538f` | Show the edit is a 44-pixel target on a phone |
| `21cfaa52` | Undo at the countdown's last moment still stops the send |
| this record's | The B2b review subsection, with 183's case for a frame before the render |

## B2c. Needs updating's server parts, the review's fold items, the Import dialog, the arc's Design row, the phone run

Package B2c (R349, R351, R355, R356; BAT-19): web only, product-wide (R147). Built on `docs-b2c` from `2a056b56` (the server with B1d2, B1e, B1f and B1g, plus B2a and B2a-2). It takes more than one lane; lane 1 landed item 1 and two of item 2's fold items, and stopped at a whole item.

### Premise

- The page had no Mark as still right: the mark offered Review and Ask for an update…, and Ask showed to every writer (`Doc.tsx`'s `Stale`), where R355 shows it only on a document with no agent.
- The mark's words were passive and named no one (`staleSentence`); the server now gives each change `by`, `at`, `answer`, `replaced` and `seq`, the section `through`, and `doc.still_right` (section, through, expected_version; 200 with `changed_since` under through when a change came after the read).
- Linked here said "Look first: this document" for every decision and named an arc by its key alone, where doc.read gives `linked[].section` and `titles`.
- About and the chips said the server's state keys ("idea", "backlog").
- No Import dialog on Docs and no Design row on the arc page yet.
- **For the coordinator:** docs.html's Import dialog draws "at 3be42a0", "Bring its history as versions · 9 commits" and "Import 9 versions". A browser's file picker gives a file's name and bytes, with no repository, so the web can't fill doc.import's `repo_path`, `repo_commit` or `history`. The pictures can come from a picker of several files or a folder. Item 3 needs a ruling on what the web dialog shows for history.

### What landed (lane 1)

- **Mark as still right** (doc.html): offered to a person who may write, beside Review, or beside Ask for an update… on a document with no agent. It sends the section, the read's `through` and the version read. On `changed_since` the page reloads, the mark names the later change, and a line says "Since you read it, PA-8 was closed by lead, so this section still needs updating." When the mark clears, focus moves to the section's heading.
- **Who changed it, and when:** "This section names PA-D7, which lead answered again 1 h ago: a link in the receipt email, where the answer was the order number and email." A change with no one behind it (an operation gone) keeps its words ("which is gone"). doc.html writes one verb; the lane chose the others: marked done, closed, reopened, sent back, "whose plan X approved", answered, answered again, withdrew, superseded.
- **Ask for an update…** only on a document with no agent (R355).
- **Linked here** names the section a decision's look points to ("Look first: section 3"), else the document, and an arc by its key and title ("PA-40 Guest checkout").
- **State words** (R355): About and the chips say a ticket's state by its workflow's label (R31's `stateLabel`) and an arc's in the arc page's words (`stateWords`); a decision's as the server words it.

### What landed (lane 2)

- **158-app-bar-arcs:** built at `2a056b56`, the UI fails 158's first test the same way, desktop and phone: the app bar has Docs after Board, B2a's entry. 158's expected list now has it.
- **Focus after a Reopen in the Resolved tab:** the thread leaves the list, and focus moves to the Resolved tab, which says the new count.
- **A failed resolved read:** the Resolved tab claims no count, and the list says "The resolved comments could not be read." in the house notice with Try again. Past 20 pages (`threadPages`' `more`), the tab says "Resolved 400+" and the list "Showing the first 400 resolved threads."
- **A `#comment` link that can't be read:** a thread not in this document says "The comment this link points to is not in this document."; a failed read says "Opening the linked comment: …", in the page's error line.
- **The waiting edit, decided:** the mark reads the edit's state from `proposal.get` when it shows one. Once decided it says who decided it and when ("its edit PA-P1 was denied by lead just now."; approved and withdrawn alike; "expired before anyone reviewed it."), keeps the key's link, and offers no Review button. The state is read when the mark first shows: a decision made while the page stays open shows on the next read.

**Item 4 stopped on its premise.** The arc pages draw the Design row as the last row of the Approach panel (`arc-shaping.html:306`, `arc-building.html:309`, `arc-checking.html:399`), and the arc page has no Approach panel in any phase. The nearest host, the Summary panel, shows only in Shaping and Plan review; Building and Checking have none. Where the row sits there is for the coordinator. `doc.list` gives no section count, so "5 sections" can't be filled; Show its sections is the plan's fourth cut line.

**Not done here, for the next lane (STATUS.md):** item 4 (`189-arc-design-row`, once the host is ruled), item 3 (`181-import`, per R359), item 5 (`188-docs-phone`), the brief's other two mutants, the pictures, and the end checks.

### What landed (lanes 3 to 5)

- **The arc page's Design row** (R360; lane 3): the last row of the summary in Shaping and Plan review, and of the brief from Building on. It lists each design document about the arc (`doc.list`'s `arc`) by title, linked, with who wrote it, its open comments and its Needs updating count when it has one. No section count and no Show its sections (R360).
- **The Import dialog** (R359; lanes 3 and 4): Import… on Docs takes one markdown file and its pictures from a picker of several files, lists the sections it found from the headings (each with its pictures), and imports the file as version 1. The pictures are checked before anything is sent: at most 100, 25 MB each and together (R340, R352), each refusal in the house notice. "Path in the repository" is optional and prefilled with the file's name, and a line says how to bring the history: `baton doc import --history` in the repository, or ask the document's agent. Lane 5 drew the section list as docs.html's plain `.import-sec`, and gave the dialog the house dialog's 460 px, its size nearest docs.html's 560 (the coordinator's call); on a phone it fills the screen.
- **About on a phone** (lane 4): it folds to two names, the changed ones first, then the arc and the decisions, with +N, which unfolds the rest in place; three or fewer show whole. The arc reads its state without its title, and About's label is hidden on a phone and kept for screen readers (accepted by the coordinator).
- **The meta line on a phone** (lane 5, the coordinator's call): one line, as design-docs-phone.html draws it ("plan-1 · version 7 · 10 min ago"): the version's saver, the version and when. The agent's tag and the counts stay on a wide screen; on a phone the open count is on the head's All comments and the section count on the outline row. The name is the saver, not the document's agent: in the design both are plan-1 (version 7 was saved by plan-1, design-docs-phone.html:130), and the line carries the save time.
- **The phone run** (lane 4): Docs, the document, the outline sheet and All comments as a sheet each pass axe at 390 with no sideways scroll.

### Tests

| Test | Grade | Red run |
|---|---|---|
| lib/docs.test.ts: who changed each name and when, the answer and the one replaced; `sinceRead` | keep | "which was answered again", want "which lead answered again 1 h ago: …"; `sinceRead` not a function |
| lib/docs.test.ts: Linked here's section and the arc's title | keep | the rows had no title and "this document" |
| lib/docs.test.ts: `stateSaid` and About's rows in words (a label that differs from the key made words) | keep | "stateSaid is not a function" |
| 187: the mark names who closed the ticket, offers Mark as still right and no Ask on a document with an agent (extended) | keep | old UI: "which was closed" |
| 187: a viewer reads who changed it (extended) | keep | old UI: "which was closed" |
| 187: Mark as still right sends through and the version; a change after the read keeps the mark and says so; marked again it clears, focus on the heading | keep | old UI: "which was closed", no button |
| 182: Linked here's section and the arc's title (extended) | keep | old UI: no link named "PA-7 Guest checkout" |
| 182: About's arc and a chip's ticket state in words (extended) | keep | old UI: "Guest checkout · idea", "backlog" |
| lib/docs.test.ts: the waiting edit decided, by whom and when, and `decided` (lane 2) | keep | the sentence still "waits for review" |
| lib/docs.test.ts: `resolvedLabel`, no number on a failed read and a plus past the pages read (lane 2) | keep | "resolvedLabel is not a function" |
| 183: Reopen in the Resolved tab leaves focus on the tab (extended, lane 2) | keep | old UI: the tab not focused |
| 183: a failed resolved read, then Try again lists the resolved thread (extended, lane 2) | keep | old UI: no Try again |
| 183: a link to a comment not in the document, then a failed thread read, each says so (lane 2) | keep | old UI: no error line |
| 187: the waiting edit, decided, says who denied it and when, and offers no Review (lane 2) | keep | UI at `21da7cd6`: "… its edit PA-P1 waits for review." |
| 189: the Design row in each phase's host, with the arc's documents only (lane 3) | keep | UI at `b92946d1`: 2 failed, desktop and phone, no row |
| lib/docImport.test.ts: the sections from the headings outside code, each picture cited once, the chosen files matched by name, the count and size refusals, one markdown file (lanes 3 and 4) | keep | written with the lib; the count check's mutant fails it (below) |
| 181: Import… brings a file in as version 1 with its pictures, the path given and a line for its history; the dialog refuses more than 100 pictures and a choice with no markdown file (lanes 3 and 4) | keep | UI at `64517173`: 5 failed, no Import… button |
| lib/docs.test.ts: `aboutFold`, two names, the changed ones first, all when three or fewer (lane 4) | keep | `c8eac281`'s lib: 2 failed |
| 188: About folds to two names and +3 and unfolds in place, a wide screen shows every name, and the docs pages pass axe at 390 (lane 4) | keep | UI at `c8eac281`: 3 failed (5 names, not 2; no +3 more) |
| lib/docs.test.ts: `savedLine`, the meta line as one line on a phone (lane 5) | keep | "savedLine is not a function" |
| 188: the meta line is one line, "lead · version 1 · …", with no counts (extended, lane 5) | keep | UI at `42f425da`: "Version 1, saved by lead just now" |
| 182 and 183: on a phone, the meta line's one line and no count in it (branched, lane 5) | keep | none of their own: the meta line's change turned them red on a phone |

Red runs: the lib tests against `2a056b56`'s lib (2 failed, then 1 for the state words); the e2e against the UI before each change, served by the test UI server in front of a binary built from the tree: item 1's four tests and the state words' two failed, desktop and phone.

### Mutants

Lane 1's two were applied by perl to `Doc.tsx`, built, run, restored and proved with `cmp` against `HEAD`.

| Mutant | Killer |
|---|---|
| Mark as still right sent without `through` | 187's Mark as still right test: the request's `through` "undefined", want "number" |
| Ask for an update… shown on a document with an agent | 187's first test: Ask buttons, expected 0, received 1 |
| The Import dialog sending its pictures with no count check (lane 4, `docImport.ts`) | docImport.test.ts "refuses more than 100 pictures…"; 181's refusal test on desktop (the refusal's words missing) |
| The Design row listing every document, not the arc's (lane 4, `ArcDesignRow.tsx`) | 189 on desktop: 3 documents, want 2 |

Lane 4's two mutants were restored and proved with `cmp` against copies of the files taken before, and the UI rebuilt after.

### Pictures

Lead's view (the owner's), in the made-up Project A, Slate light and Graphite dark, as viewport shots at 1280×800 and 390×844, each beside its design page: the mark with who and when and Mark as still right (doc.html), the Import dialog (docs.html), the Design row in Shaping and Building (arc-shaping.html, arc-building.html), and the phone pages (design-docs-phone.html). Differences, each with its cause:
- The mark: a ticket closed, not a decision answered again, so no answer and no replaced one, and no Review since no edit waits (data). Mark as still right is the mark's one button when there's no Review or Ask. The head has no History, Edit or More (B2b and B2d build them).
- The Import dialog: 460 px against 560 (the house dialog's nearest size); From names the file, not a path and commit; the path field and the history line take the place of the history tickbox; no "The repository keeps" choice (R359; `doc.import` has no such field).
- The Design row: in the summary or the brief, not Approach; no section count and no Show its sections; the Needs updating count shows (R360).
- On a phone: About shows two names and +2 where the design shows +3 (the screens world has four names); the head has no History or Edit (B2b, B2d).

### Checks

At `6e333b21`, each gated on the load: the web typecheck clean; Vitest 150 files, 1,338 tests passed; `npm run build` with check-bundle clean; guard-check 188 cases as expected. Playwright on 150 to 159, 180, 182, 183, 187 and p01, desktop and phone, `--workers=2`, against a binary rebuilt with the UI: 132 passed, 2 failed, both `158-app-bar-arcs` ("The app bar has Arcs after Decide…", one more link than expected), in the app bar, which this lane didn't touch. WebKit at 1280 on 182 and 187, through a scratch config deleted before commit: 16 passed. 181, 188 and 189 aren't written yet.

Lane 2, at `60e0a3f8`, each gated on the load: the web typecheck clean; Vitest 150 files, 1,340 tests passed; `npm run build` clean. Playwright on 150 to 159, 180, 182, 183, 187 and p01, desktop and phone, `--workers=2`, the UI served by the test UI server in front of a binary built from `2a056b56`'s server code (lane 2 changed no server code): 139 passed, none failed. The end checks (guard-check, WebKit, the binary rebuilt with the UI) wait for the package's end.

The package's end checks, lane 5, at `1e477e6d`, each gated on the load: the web typecheck clean; Vitest 151 files, 1,348 tests passed; `npm run build` with check-bundle clean; guard-check 188 cases as expected. Playwright on 150 to 159, 180 to 183, 187 to 189 and p01, desktop and phone, `--workers=2`, against a binary rebuilt with the UI (served directly): 147 passed, none failed. WebKit at 1280 on 181, 187 and 189, through a scratch config deleted before commit: 8 passed. An earlier focused run (181 to 183 and 188) had one failure, 183's link to a comment past the first ten on a phone ("not in the viewport") under a loaded host; alone four times and in the end run it passed.

### Commits

| Commit | What |
|---|---|
| `34d37ed9` | Mark as still right through the read, who changed each name and when, Ask only without an agent, Linked here's section and arc title; 182 and 187 |
| `6e333b21` | About and the chips in state words; 182 |
| `67ac4a90` | The B2c section, lane 1 |
| `21da7cd6` | 158's app bar lists Docs after Board |
| `60e0a3f8` | Focus after a Reopen in the Resolved tab, Try again and an honest count after a failed resolved read, a word when a `#comment` link can't be read, the waiting edit decided; 183 and 187 |
| `b92946d1` | The B2c section, lane 2 |
| `64517173` | The arc page's Design row (R360); 189 |
| `c8eac281` | The Import dialog (R359); docImport and 181 |
| `99bb834a` | About folded on a phone; the docs pages at 390; 188 |
| `a1834cea` | The screens pass's docs b2c screens |
| `42f425da` | The Import dialog's section list as docs.html draws it |
| `46adf607` | The meta line as one line on a phone; 188 extended, 182 and 183 branched |
| `1e477e6d` | The Import dialog at the house dialog's 460 px, filling a phone's screen |
| (this record) | The B2c section, lanes 3 to 5 |

### B2c review

**Direction:** fits. Each item does what its ruling says (R349, R351, R355, R356, R359, R360), the new UI sits in its own components (ImportDialog, ArcDesignRow), and Doc.tsx's edits stay in the mark, About, Linked here and All comments. **Verdict: merge**, with the two items applied below; the rest are for a fold lane or the coordinator, and none blocks.

**Evidence reconciled, not rerun:** the lane's end run at `1e477e6d`, 147 Playwright tests declared, 147 ran and passed, none skipped; Vitest 151 files, 1,348 tests; the typecheck clean; WebKit 8 passed. The binary the lane built with the final UI served the review's runs.

**Findings**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | Medium | Choose again… kept the first choice's path: empty after a choice with no markdown file, or the first file's name after a refused one, so version 1 could name the wrong file. The dialog kept its state across choices. | Applied at `93b23d00`: each choice opens a fresh dialog. 181 checks the path after Choose again…, and that the new dialog takes focus on it (a guard on the remount, green, its red not run); the path check was red against the lane's UI on desktop and phone (`""`, want `second.md`). |
| 2 | Low | On a phone the history line's `baton doc import --history` broke inside the flag ("--" on one line, "history" on the next). | Applied at `4b06a623`: the command doesn't wrap. 181 checks it is one line box at 390; red on the phone (2 boxes). Pictures before and after. |
| 3 | Low | A file with no headings, or text before its first heading, shows "0 sections" and an enabled Import as version 1; the server then refuses it ("The text starts without a heading…"). The dialog knows before sending. | For a fold lane: a refusal before sending, matching the server's split (no heading, 64 sections, 256 KB). |
| 4 | Low | A path with `..` or a leading `/` is taken by the dialog and by doc.import, and version 1's note says "Imported from a repository: ../../outside/notes.md". Nothing reads a disk by it: the web never reads `repo_path` back, and the CLI works out its own. | For the coordinator: doc.import refusing a path outside the repository, and the dialog with it. |
| 5 | Low | A non-picture named `.png` is refused by the server, after Import, as "Images/bad.png is not a picture: … Send only the pictures the text cites.": the path's first letter is capitalised and the fix doesn't fit the case. | For the server's owner (doc.import's words). |
| 6 | Low | On a phone About's names and +N are 24 px tall; design-docs-phone draws them so, and the plan asks for 44-pixel targets. 188 doesn't measure them. The Design row's document link has no phone rule either, and 189 doesn't measure it. | For the coordinator: the design or the rule. |
| 7 | Low | About's fold shows every changed name, so three changed names show three before +N, where the accepted rule says two (aboutFold; its test stops at two changed). | For the coordinator: keep (a changed name never hides) or cap. |
| 8 | Low | The Design row shows nothing when doc.list fails: no word and no Try again, where Linked here has both. | For a fold lane. |
| 9 | Low | Test gaps: no test that an arc with no documents shows no Design row (the code returns nothing), and none of a 409 on Mark as still right (the page's shared 409 path reloads). | For a fold lane. |
| 10 | Low | Differences the pictures' index doesn't name: the mark's name links are accent-coloured and underlined where doc.html's `.key` is muted mono 12 px without an underline (B2a's style); on a phone the document page shows the breadcrumbs, which design-docs-phone doesn't draw (the app shell's, every page); a 26.0001 MB picture reads "27 MB" (the refusal rounds up). | Named; none is this package's to fix. |

Checked and right: Mark as still right sends the read's `through` and the version; on `changed_since` it shows "Since you read it, … so this section still needs updating." beside the newer change; a 409 reloads the document (read in the code, untested); when the mark clears, focus goes to the section's heading; a viewer sees no button. A picture over 25 MB is refused before sending ("The picture images/big.png is 27 MB, over the 25 MB limit…"), with Import disabled. The dialog reads only the markdown file chosen and sends only the pictures it cites. The Design row lists only the arc's documents in each phase, with the Needs updating count. About's +3 is named "+3 more" and moves focus to the first name it unfolds. Axe passes on each page in 181, 187, 188 and 189.

Tests: 188 measures About and the meta line as one line, and the docs pages for no sideways scroll; 189 checks the row is the panel's last row in each phase; 181 and 187 check words, focus and the request, not layout. The Import dialog's width and the Design row's line aren't measured.

**Mutants**, built once into the UI, run, restored by copy and proved with `cmp`, `git diff --quiet` on `src`, and the UI rebuilt after:

| Mutant | Killer |
|---|---|
| Mark as still right ignoring `changed_since` | 187 "Mark as still right clears what lead read…", desktop and phone: no "Since you read it" line |
| The Import dialog accepting a picture over 25 MB (the limit doubled) | docImport.test.ts "refuses more than 100 pictures, one over 25 MB…": "51 MB, over the 50 MB limit"; no e2e test sends a big picture |
| About's +N unfolding with no focus move | 188 "About folds to two names with +3…" on a phone: the first unfolded name not focused |

**Checks**, each gated on the load: Playwright 181, 187, 188 and 189, desktop and phone, against the lane's binary: 19 ran, 16 passed, 3 failed, the review's two new checks before the fixes. After them, the UI rebuilt and served in front of that binary: 181 on desktop and phone, 4 passed. The mutants' run (181, 187, 188): 11 passed, 6 failed, the three kills and the new checks. Vitest on docs.test.ts and docImport.test.ts: 37 passed. The web typecheck clean; `npm run build` clean.

| Commit | What |
|---|---|
| `4b06a623` | The Import dialog's history command on one line on a phone; 181 |
| `93b23d00` | Choose again… opens a fresh Import dialog; 181 |
| (this record) | The B2c review |
| (the next commit) | 181: focus in the fresh dialog after Choose again… |

## B2d. How a person writes a document

Package B2d (R344, the owner's BAT-D79 answer B with the mix; BAT-19): web only, product-wide (R147). Six lanes built it on `docs-b2d`, from `8d8614fa` (design-docs-build with B2a and B2a-2). The spec is doc-edit-b.html (a section in place, its conflict, New document) and doc-edit-a.html (the whole text), brought from docs-editor-design at `67927f0a`; each page's box of what its option gives and costs stays on the page and is not built.

### Premise
- doc.save (`PUT /v1/workspaces/{ws}/docs/{doc}`) takes the whole text, a note and `expected_version` (428 without), refuses a stale one with 409 `version_conflict`, and takes no title (api/openapi.json's DocSaveBody). doc.create takes title, text and about, and answers 201 with the document and version 1.
- doc.read with `section` gives the section's raw text from its heading line (internal/doc/core.go:412); `version=` reads an older version (core.go:345-347). A section is every ATX heading outside code (internal/doc/split.go:27); text before the first heading is `doc_invalid`.
- The house editor for long Markdown is web/src/ui/MarkdownEditor.tsx (doc-edit.css names it). The ask before discarding is the house one (web/src/ui/Dialog.tsx:219-228); the head's "…" menu is web/src/ui/Popover.tsx.
- Playwright 170-172 and 180-189 were taken; B2d takes 190-192, recorded in the plan's Playwright line.

### What landed
- **A section in place** (190, lib/docEdit): a section's Edit turns it into the house editor where it sits, its comments and Needs updating mark beside it, its heading and text editable. Save section saves through doc.save with a note; Cancel asks first when anything changed, and Keep editing takes the focus. Add a section, after each section, writes a new one where it was asked. Another Edit or Add a section while an editor has changes asks first. The outline tags the section being written (Editing) and a new one (New). A picture put in while writing is saved with the section; one taken out before the save is withdrawn.
- **A conflict:** on `version_conflict` the page reads the new version. When only other sections changed, it sends again with this section applied onto it. When this section changed too, it shows theirs beside yours, words put in underlined and words taken out struck through, the sentence both changed, Keep theirs and Carry mine over; nothing is lost.
- **The whole text** (192, lib/docMerge): Edit the whole text from the head's More (asking first when a section has changes) opens the house editor on the whole text, the sections found so far beside it as links: the one the caret is in is marked (`aria-current`), and one clicked takes the caret to its heading. Save saves through doc.save with a note; Cancel asks first. A refused save shows each section they changed beside what you read, what each side changed ("Nothing overlaps." or the sections both changed), Copy my text, and Carry mine over to version N: the editor opens on version N with yours put onto it (your sections matched by heading, theirs by id; where both changed one, both bodies between markers), your text not saved kept below. Save refuses while markers remain.
- **New document** (191): the title, a first section and its text, with a link to write or paste the whole text instead, which carries the typing; Cancel asks first; Create document makes version 1 through doc.create.
- **The phone layout** of each, as the pages draw it; every test runs on desktop and phone.
- **Not here:** Edit before approving on the proposed-edit page waits for B2b's page.

### Tests
| Test | Grade | Red run |
|---|---|---|
| 190: editing a section and saving it; Add a section; Cancel asks first; another section changed (sent again); the same section changed (both shown); axe while writing, in the ask and in the refusal | keep | against `8d8614fa`'s UI: 10 failed, desktop and phone, each a timeout on Edit section N or Add a section |
| 190: another Edit or Add a section while an editor has changes asks first, and the outline's Editing and New tags | keep | against `e32834ea`'s UI: 2 failed, no "Editing" on the outline's third row |
| 190: a picture put in while writing is saved with the section, and a second one taken out is withdrawn | keep | against `e32834ea`'s UI: 2 failed, no file input without the uploader |
| 190's conflict test: "Both changed the first sentence." | keep (in the test) | against `e32834ea`'s UI: 2 failed, the sentence not found |
| 191: New document from the empty state makes version 1; Cancel asks first, and the whole-text link carries the typing | keep | against `f1f9c457`'s UI: 2 failed, no New document link |
| 192: More, the whole text and Save; Cancel asks first; a section with changes asks before leaving | keep | against `f1f9c457`'s UI: 4 failed with the refused-save test (since rewritten, below), no "More for this document" |
| 190, 191 and 192's Cancel tests: Save's (Create document's) button is gone once the ask opens | keep (in the tests) | against `068e1463`'s UI: 3 failed, Expected false, Received true |
| 192: a refused save shows their section beside what you read; Carry mine over keeps lead's order with dev-2's text | keep | against `38ca198b`'s UI: `doc-whole-theirs` not found |
| 192: Save refuses while Carry mine over's markers remain, and saves once they are taken out | keep | none: the guard came with Carry mine over; M11 proves the test |
| 192: the sections beside the text are links, the caret's marked, a click takes the caret to its heading (1280; a phone draws no list) | keep | against `324fafca`'s UI: 1 failed, the marked row's text |
| lib/docEdit.test.ts: headings, composeSection, applyChange, rebase, carryOver, saveChange, wordMarks, bothChanged, headingsOf | keep | the new module: cannot find it; bothChanged: not a function; "e.g. the": expected undefined to be +0; an edit of a removed first section carried over: expected false to be true (it landed last) |
| lib/docMerge.test.ts: sectionsOf, headingStarts, mergeWhole (moved sections with theirs changed; different sections, their new one and their removal; both changed, marked; the same change once; a section I renamed that they changed) | keep | headingStarts: not a function; the merge's cases proved by M10 and M12 |

### Mutants
Each was applied, run, restored with `git checkout`, and proved with `cmp` against `HEAD`.

| Mutant | Killer |
|---|---|
| M1 A conflict sent again with the old version's text (the other person's save lost) | docEdit.test "sends again with the new version, its text carrying the other save"; 190's other-section conflict: Expected substring "PA-41 and PA-42 build it." |
| M2 Cancel discards without asking | 190 "Cancel asks first": the alertdialog not found |
| M3 Add a section placed at the end instead of where it was asked | docEdit.test "adds a section after the one it was asked after, not at the end" and its neighbour (2 failed); 190 "Add a section": the headings' order |
| M4 Another Edit or Add a section switches without asking | 190 "another Edit …": "Discard your text?" not found |
| M5 A carried-over first section lands at the end | docEdit.test "carries an edit of a removed first section over as the first section, not the last" |
| M6 A save that doesn't mark what it sent, so leaving withdraws what the section cites | 190's picture test with two pictures: kept attachments 0 (the one-picture test let it live) |
| M7 Edit the whole text leaves a section with changes without asking | 192 "Edit the whole text while a section being written has changes asks first": the alertdialog not found |
| M8 New document's Cancel leaves without asking | 191 "Cancel asks first …": Keep editing not found |
| M9 A refused whole-text save sent again onto the new version (dev-2's save lost) | 192's refused-save test: no alert |
| M10 Carry mine over takes mine where only theirs changed (dev-2's save lost) | docMerge "keeps the order mine moved sections to, with the text they changed meanwhile" |
| M11 Save goes through while the markers remain | 192 "Save refuses while Carry mine over's marks remain …": the notice is a status, not an alert |
| M12 Carry mine over drops their changed section that mine renamed | docMerge "keeps both texts of a section mine renamed that they changed": their "## Building it" missing |
| The ask's row without its key (192's axe flake, below) | 190, 191 and 192's Cancel tests (the red run above) |

### Flakes, each with its cause
- **192's axe check** failed twice in fifteen runs, the same violation each time: Keep editing's words at 4.37:1 on a fading blue. The ask took the {Cancel, Save} row's place in the same JSX, so React reused Save's button for Keep editing, and the button's 120 ms background transition faded Save's blue under the words; axe sometimes ran mid-fade. A probe running axe straight after the click found it in 5 of 18 asks before the fix and 0 of 18 after. The ask's row now has a key of its own (`38ca198b`).
- **190's picture test** failed once, on the phone, in an end-check run of 82 tests (Received length 2): the save's withdrawal of the picture taken out lands after the section closes, and the test read the pictures before it. The test now waits for it (`c8f3ff09`); the product's order is unchanged.

### Pictures and differences
`docs writing screens` in web/e2e/zz-screens.spec.ts shows lead's view (the owner's role) of a made-up Project A document: the head, section 3 in place, its conflict when dev-2 saved section 3 meanwhile, the whole text with the caret in section 3, its refused save and the view after Carry mine over, and New document. It shoots Slate light and Graphite dark at 1280 × 800 and 390 × 844, as viewport shots, each beside its design view: doc.html for the head, doc-edit-b.html for a section, its conflict and New document, doc-edit-a.html for the whole text and its refused save. doc-edit-a.html draws no view after Carry mine over. Read side by side, the pictures gave three fixes: the whole text's and New document's titles at the document's size, a hovered row in the list keeping its colour (`d115aff2`), and New document's first-section field at a section heading's size (`b44b5698`). The differences, each with its cause:

| Difference | Cause |
|---|---|
| The whole text's title is the page's heading, not a Title field | doc.save takes no title |
| A refusal names who saved and the version, not the approved proposal and its approver | doc.read gives `saved_by`, and no proposal or approver |
| Where both changed a section of the whole text, the markers go around the two bodies under one heading; a renamed heading reads as one section out and one in | sections are matched, not lines, and yours by heading (the coordinator's call) |
| The section conflict strikes through words taken out as well as underlining those put in | wordMarks marks both, read as "Taken out:" and "Put in:" |
| On a refused whole-text save, "Your text, not saved" is a read-only box without Write and Preview | it is kept to copy; Carry mine over is where it is written into version N |
| The house editor draws icons for inline code and code block, where the pages draw `</>` and `{ }` | MarkdownEditor's own tools, the same ones in the same order |
| Add a section after every section; doc-edit-b.html's first view draws none | its second view's caption: it sits after each section |
| New document has a link to write or paste the whole text | the package asks for it |
| New document takes no pictures until it exists | doc.create makes the document's ticket |
| No History in the head | B2b's |
| On a phone All comments is its icon and count | design-docs-phone.html draws the icon and count |
| The breadcrumb starts with the workspace, so on a phone the whole text's "Edit" wraps to a second line | the house breadcrumb |
| The page's round "+" button sits over the lower right, over Create document on a phone | the app shell's fixed button, unchanged here |
| The whole text's editor runs below the 800 px fold, What changed and Save under it | the pages' frames are mock-ups of the whole page, not a window |
| No Needs updating mark or picture in section 3, version 1, no agent in the byline, other comments | the test world's data |

### Checks
At `b44b5698`, gated on the load: the web typecheck clean (exit 0, no pipe); `npm run build` with check-bundle clean; Vitest, all of it, `--maxWorkers=2`: 152 files, 1,363 tests passed; guard-check 188 cases as expected. Playwright on 180, 182, 183, 187, 190, 191, 192 and p01, desktop and phone, `--workers=2`, against the UI rebuilt: 82 declared, 81 passed, 1 skipped (192's list of sections on a phone, which draws no list). WebKit at 1280 on 190 to 192, through a scratch config deleted before commit: 15 passed. The screens: 4 passed.

### Commits
| Commit | What |
|---|---|
| `3ad40ed6` | The writing pages as the spec |
| `e32834ea` | A section in place: Edit, Add a section, Save section with a note, Cancel asks first, a conflict sent again or shown beside yours (190, docEdit) |
| `eac4911c` | Switching editors asks first, a carried-over first section lands first, the outline's tags, the sentence both changed, pictures in the section editor |
| `f1f9c457` | 190's picture test takes a second picture out before saving |
| `31b0b912` | A sentence ends at a stop that a capital or the end follows |
| `068e1463` | The whole text from the head's More, and New document (191, 192) |
| `38ca198b` | The ask draws buttons of its own (192's axe flake) |
| `324fafca` | A refused whole-text save shows their changes beside yours; Carry mine over (192, docMerge) |
| `80c2c7dc` | The whole text's sections as links; pins for Save refused while markers remain and a renamed section |
| `d115aff2` | The writing screens; the titles' size; a hovered row's colour |
| `c8f3ff09` | 190's picture test waits for the withdrawal |
| `b44b5698` | New document's first-section field at a section heading's size |
| (this record) | The B2d section |

### B2d review
Verdict: merge, with the applied items, once a fold adds the guard on leaving (below). Reviewed `8d8614fa..76863d6d` and every sheet in both looks at 1280 and 390, beside doc-edit-a.html, doc-edit-b.html, doc.html and design-docs-phone.html. The lane's checks reconcile: Playwright 82 declared, 81 passed, 1 skipped (192's list of sections, which a phone doesn't draw); WebKit 15; Vitest 152 files, 1,363 tests; guard-check 188 cases; the typecheck clean. The lane's last full Vitest ran without the load gate, after the gate gave up.

**Direction.** The package builds R344 as ruled: B is the way a person writes (Edit and Add a section in place, Save section with a note, a conflict sent again or shown side by side), the whole text is one step away under More, and New document is B's short page with the link to the whole text. Both save through doc.save; the diff touches only the web and the docs, so nothing in the server changes.

**Findings.**
| Finding | Severity | Done |
|---|---|---|
| Leaving by a link, the browser's back button, a reload or closing the tab while an editor has changes discards the text without asking, on a section, the whole text and New document. A probe typed into section 2, then went back and clicked a crumb: no ask either time, and the text was gone after Forward. The app's router (BrowserRouter) has no blocker, and no page guards a draft. | high | for a fold: a guard for the three editors that asks before an in-app link or Back leaves, and warns on reload or close (as the decide page's send bar does for a send in flight) |
| A refused save (a section's, or the whole text's) replaced the editor, so Save's button went and the focus fell to the page's body | medium (keyboard) | applied at `44393887`: the focus goes to what was refused. Red at `76863d6d`: 190's and 192's refused-save tests, "Expected: focused, Received: inactive", desktop and phone |
| New document's "Write or paste the whole text instead" was an 18-pixel target on a phone and with a mouse | low | applied at `9c64163a`: 32 pixels with a mouse and 44 on a phone or touch, as the house's link buttons, with negative margins so the line stays. Red: 191's Cancel test, "Expected: >= 32, Received: 18", desktop and phone |
| 190 to 192 pin the design's structure, words, order, focus, axe and no sideways scroll, but no geometry: nothing checks that a section's comments stay beside its editor at 1280 and under it on a phone, or that the whole text's list sits to its right | low | for a fold: a bounding-box check in 190's first test and 192's list test |
| A save whose network fails keeps the text and the editor, with "Not saved" (probe, desktop and phone); no test pins it. Pictures withdrawn on leaving rest on the uploads hook, which 190 doesn't exercise, and the whole text's pictures have no test | low | for a fold |

**The two looked at closely.**
- The quick-action "+" over Create document on a phone: at rest it covers the button's right end, and the button's left part can still be tapped. The page has 83 pixels to scroll (927 against 844), the room the app shell keeps under every page for the button (Layout.module.css), and scrolled to the end Create document sits clear of it (probe: no overlap). The house behaviour; no change.
- "Edit" wrapping in the phone breadcrumb: the house crumbs wrap by design (Crumbs.module.css) and start with the workspace, as every page passes it; doc-edit-a.html's phone draws three crumbs without the workspace. The house's; no change.

**Pictures.** The differences in the B2d section's table stand, each with its cause; reading every sheet found no other difference. The fixes change nothing drawn: the screens shot again after them are pixel for pixel the same as lane 6's for the section's conflict, the whole text's refused save and New document, at 1280 and 390, in both looks.

**Accessibility (probe, desktop and phone).** Focus after Save section and after Cancel or Discard goes back to the section's Edit; the ask focuses Keep editing; Carry mine over focuses the section's heading or the whole text. Each button the probe measured on a phone is 44 pixels tall (Edit, Add a section, Cancel, Save section, Keep editing, Discard, Keep theirs, Carry mine over, Copy my text, Create document); with a mouse they are 32 to 36. The house editor's tools were not measured. The section's text is labelled "Section N's text" and the heading "Heading"; the outline's Editing tag is inside the row's link, so its name says it. axe ran clean in every state 190 to 192 open.

**Mutants.** Each was applied, run, restored, and proved with `cmp`.
| Mutant | Killer |
|---|---|
| Leaving by a link discards without asking | none: the behaviour is in the product today (the first finding); there is no guard to break |
| Carry mine over on the whole text drops a section they added | docMerge "puts in both sides changes to different sections, their new section after the one it follows, and drops one they took out" (1 failed of 28); restored with `git checkout`, identical to `HEAD` |
| A section's save withdraws a picture it cites (`keepCited('')`) | 190's picture test, desktop and phone: kept attachments 0, expected 1, with the UI rebuilt; restored and identical to the reviewed file |

**Checks.** At `9c64163a`, gated on the load, the UI rebuilt for the run: Playwright 190 to 192, desktop and phone, `--workers=2`: 30 declared, 29 passed, 1 skipped (192's list on a phone). Vitest on docMerge, docEdit and docs: 3 files, 52 tests passed. The web typecheck clean. The screens (`docs writing screens`): 4 passed.

**Commits.**
| Commit | What |
|---|---|
| `44393887` | A refused save takes the focus to what was refused (190, 192) |
| `9c64163a` | New document's whole-text link as a 32 and 44-pixel target (191) |
| (this record) | The B2d review |

### B2d fold
R361 rules on the review's first finding: nothing a person typed is lost by leaving the page. This fold adds a shell-level guard, product-wide, and the tests the review found missing. It touches only the web.

**Premise.** The app's router is BrowserRouter (web/src/App.tsx), which has no route blocker. The only leave handling was the decide page's send bar (web/src/pages/decide/SendBar.tsx:33), which warns on closing the tab while a send waits; the send runs on after the page goes, so leaving within the app must not ask "Discard your text?" there. The send bar keeps its own handling, and the decide specs were not run. The router keeps each entry's place in `history.state.idx` and handles a pop on the window's `popstate` (react-router's history.js `handlePop`). The three editors know when they have changes (SectionEdit.tsx, WholeText.tsx and NewDoc.tsx: `changed`). Their own Cancel, Discard and Save leave by `navigate()`, which the guard does not catch. New document's "Write or paste the whole text instead" is a link that carries the typing along.

**What landed.**
- **The registry** (web/src/lib/drafts.ts): an editor holds a draft while it has changes (`useDraft(changed)`), and lets it go when the changes are gone or the editor closes, as after a save. While a draft is open, the window has a `beforeunload` handler, so a reload or a closed tab gets the browser's own leave prompt; with no draft open it has none. `leavesBy` says which clicks leave the page: a plain click on a same-origin link that opens here and goes to another path or query. A place on the same page, another site, a new tab, a download and a link marked `data-keeps-draft` (New document's whole-text link) don't leave.
- **The guard** (web/src/components/LeaveGuard.tsx, in App.tsx under BrowserRouter): it catches a link's click in the capture phase, before the link's own handler. It catches Back and Forward on `popstate` in the capture phase, before the router's handler. A pop has already moved the address, so the guard puts the page's place back with `history.go(-delta)` and swallows that pop. While a draft is open, either one asks "Discard your text?" in the house dialog's frame and band: a modal `<dialog>`, `role="alertdialog"`, Keep editing focused. Keep editing or Esc stays on the page, with the text, and puts the focus back where it was. Discard lets the drafts go and goes on: it follows the link, or makes the pop again. A fragment link's new entry (with no `idx`) is given the next place, so a later Back still knows how far it goes.
- **The editors:** the section editor, the whole text and New document each call `useDraft(changed)`.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| drafts.test.ts (Vitest, 5): the registry, the prompt only while a draft is open, `useDraft` letting go on no changes and on closing, `leavesBy` | keep | M2 and M3 below |
| 190, 191, 192 "leaving … asks first, by a link, Back, Forward, a reload or closing the tab" (e2e/support/leaving.ts). Each editor in turn: a crumb link, then Back, then Forward. Each asks first, Keep editing (or Esc) stays with the text and the address, and axe is clean on the ask. A reload and a closed tab get the `beforeunload` dialog. Discard on Back leaves. 190 then saves a section, and a link leaves at once. | keep | against `535807c2`'s UI: 6 failed (3 tests, desktop and phone), the ask not visible |
| 190 "a picture … is withdrawn when the person leaves without saving": leaving by a link, then Discard, withdraws it | keep | against `535807c2`'s UI: no ask (2 failed). With the withdrawal turned off (`withdrawOnLeave: false`), "Expected: 0, Received: 1", desktop and phone |
| 190 "a save whose network fails keeps the text and the editor, with the notice": the PUT aborted, "Not saved", the editor and the text stay, no new version; once the network is back, Save section saves | keep | with the editor closed in save's catch: "Not saved" not found, desktop and phone |
| 190's first test: the comment beside the editor at 1280 (left of it at or past the editor's right edge, overlapping it vertically) and under it on a phone | keep | with `.margin` one column: "Expected: >= 961, Received: 335" (desktop) |
| 192's list test: the list of sections to the text's right at 1280 and at 1000 px | keep | with `.page` one column: "Expected: >= 931, Received: 52" |
| 192 "a picture put in the whole text is saved with it, and one taken out before the save is withdrawn" | keep | with the whole text's uploader taken away: the file input not found, desktop and phone |

The four pins, red in one run (red-pins.log, 8 failed), were restored and proved identical to the fold's commit with `cmp`.

**Mutants.** Each was applied, built, run, restored, and proved identical to the commit with `cmp`.
| Mutant | Killer |
|---|---|
| Back discards without asking (the guard lets every pop through) | 190, 191, 192's leaving tests at the Back step (leaving.ts:51, the ask not visible): 6 failed, desktop and phone |
| The registry left set after a save (`useDraft` without its clean-up), so a later leave asks with nothing to discard | drafts.test.ts `useDraft` (1 failed of 5); 190's leaving test after Save section, "toHaveURL" failed: the link asked instead of leaving, desktop and phone |
| `beforeunload` not set while a draft is open | drafts.test.ts "asks the browser to prompt … only while a draft is open" and `useDraft` (2 failed of 5); 190, 191, 192's leaving tests at the reload (leaving.ts:63, no dialog): 6 failed |

**Checks.** At the fold's commit, each gated on the load. The web typecheck: clean. Vitest `--maxWorkers=2`: 153 files, 1,368 tests passed. `npm run build`: clean. guard-check: 188 cases as expected. Playwright 180, 182, 183, 187, 190 to 192 and p01, desktop and phone, `--workers=2`, the UI rebuilt: 95 declared, 94 passed, 1 skipped (192's list on a phone). WebKit at 1280 on 190 to 192 (a scratch config, deleted): 21 passed, including Back, Forward and the `beforeunload` dialog.

**Not here.** R361 names links, Back and Forward. A control that leaves by `navigate()` in its handler, rather than by a link, is not caught. That covers the shell's keyboard shortcuts for a new ticket, home, the board and Decide, the quick-action "+" and the workspace switcher (Layout.tsx, AppBar.tsx). They can leave an editor's page without asking. A finding for the coordinator: they could ask through the registry before they navigate. A draft's ask on the proposed-edit page waits for B2b's Edit before approving, which will hold a draft with `useDraft`.

**Commits.**
| Commit | What |
|---|---|
| `6ba9a7ea` | The leave guard, the registry, and the tests: leaving each editor, geometry, a failed save, pictures |
| (this record) | The B2d fold |

## B1h. The server's remaining items before acceptance

**State (2026-11-09):** built in three lanes on `docs-b1h`, from design-docs-build at `ef37ca78`, for R345, R355, R356 and R362 (BAT-19). Server and CLI only; product-wide. Reviewed (B1h review, below): merge, with one fold item before acceptance. Folded for R363 (B1h fold, below).

### Premise

Each item was confirmed open before it was built: the Server review's findings 2 to 5 (R345), the B1d2 check's probe of `core.worktree` (R355), the B1g fold check's `through` and `Gone` notes (R356), and `doc.import`'s `repo_path`, which version 1 links to (R362). For 6d: `listDocs` (`internal/doc/core.go:522`) reads a page of 51 rows, asks `StaleSections` once for the page's ids (`:583`), reads each row's arcs (`:600`) and ends the page before 16 KB (`listBudget`, `:43`) or 50 rows (`pageRows`, `:45`). Nothing had measured it at 200 documents (Server review, finding 5).

### What landed

**Lanes 1 and 2:**
- **`repo_path` stays inside the repository** (`internal/doc/transfer.go`): a `..` segment, a leading `/`, a backslash or a colon is refused 422 `doc_invalid` on `repo_path`. Any `..` segment is refused, even one that stays inside (the coordinator's call).
- **The picture refusal's words:** "The file images/a.png is not a picture: …", with the fix "Send a picture: PNG, JPEG, GIF or WebP." A path keeps its case.
- **The CLI's bound trusts git's top only when it holds `.git`** (a folder, a file, or a symlink), so a repository's own `core.worktree` can't widen it. Otherwise the bound is the file's folder.
- **`doc.still_right` refuses a `through` above the workspace's last seq**, 400 `validation_failed` on `through`, in the house style.
- **An operation gone is named without a seq.** Its change omits `seq`, and `through` never counts it, so no payload or answer carries 9223372036854775807. No event records an operation's going, so no seq dates it, and the largest int64 is a number JavaScript can't hold exactly. The section read already omitted it.
- **`doc_refs_match` judges a redacted document on its marker** (`markerSections`, shared by `loadVersion` and `storedNames`): an index left holding the names a redacted text cited fails the check.
- **The text:** the API reference's `doc.import` and `doc.still_right` rows, and the same two rows of appendix A2.

**Lane 3:**
- **The coordinator's two small calls.** `picture_missing`'s details open with a word ("The picture images/gone.png is cited, …"), because the web's `uiText` capitalises a detail's first letter. `gitTop` (`internal/cli/doc.go`) is the one trusted top: `pictureBound` and `repoOf` both use it, so `repoOf` names no `repo_path` when git's top lacks `.git`.
- **6b, an ask's note redacted end to end:** in `TestRedactDocument`, the plan counts the ask's row and its `doc.update_asked` event, the row reads the marker, and the event's payload is the redaction's.
- **6c, `doc_rows_replay`** (`internal/doc/replay.go`, in `doc.Checks`): it replays each workspace's `doc.commented`, `doc.comment_resolved`, `doc.comment_reopened`, `doc.update_asked`, `doc.created` and `doc.agent_set` by seq, and rebuilds `document_comment` (seqs, section, reply, quote, body), `document_comment_mention` (handle to actor), `document_ask` (ticket, agent, sections, note) and `document.agent_actor_id`. These are safe without a replay, each for a recorded reason: a redacted event's payload, and a row whose text reads the marker, are the redaction record's; an ask closes at no event of its own, so `closed_seq` is checked only above `created_seq`; a handle never changes, so handle to actor is stable.
- **6d, `doc.list` at 200 documents:** `TestDocListAt200` (below). It answers the Server review's finding 5.

**6d's measure.** 200 documents, each about three arcs and naming a decision, half of them answered, so each page computes Needs updating on read. The times are through the apitest client on this host, under the load gate, from one `-v` run with every engine:

| Engine | Walk | Rows, pages | Largest page | First page | Slowest | All pages |
|---|---|---|---|---|---|---|
| SQLite | plain | 200, 5 | 15,503 bytes | 4.5 ms | 4.8 ms | 20.8 ms |
| SQLite | `needs=updating` | 100, 4 | 9,750 bytes | 3.0 ms | 3.1 ms | 11.8 ms |
| PostgreSQL | plain | 200, 5 | 15,503 bytes | 6.3 ms | 6.3 ms | 21.2 ms |
| PostgreSQL | `needs=updating` | 100, 4 | 9,750 bytes | 3.0 ms | 4.2 ms | 13.3 ms |

Every page is within A3's 16 KB. The plan sets no time budget, so the test logs the times and doesn't assert them.

### Tests

Red runs on SQLite; green on both engines in the checks below. Each ends with `w.Check`.

| Test | Grade | Red run |
|---|---|---|
| `TestImportRepoPathInside` | keep | 201 for "../outside/notes.md". It sends "/notes.md", since redaction's lint refuses "/etc/…" first |
| `TestImportPictureRefusals` | merge | both details opened with "images/a.png" |
| `TestImportPictureNamedNone`, `TestDocImportPictures` | merge | details opened with "images/gone.png" and "history[0].text" |
| `TestImportBoundNeedsGit` (with `RepoOf`) | keep | "../secret.png sent the bytes beside the repository" (the B1d2 check's probe); `repo_path` "repo/design.md" with git's top lacking `.git` |
| `TestDocStillRightRefused` | merge | 200 for a `through` past the last seq |
| `TestDocStillRightGoneOperation` | keep | the payload held `"seq":9223372036854775807` |
| `TestDocChecks`, the redacted-names case | merge | "failing checks are [], want [doc_refs_match]" |
| `TestRedactDocument`, an ask's note | merge | `document_ask.note` unregistered: 422 "note keeps no text a redaction reaches" |
| `TestDocChecks`, five replay cases and rows as written | merge | unwired: "corrupting doc_rows_replay changed the findings of []" |
| `TestDocListAt200` | keep | M6: "page 2 is 18002 bytes with 50 rows, want at most 16 KB" |

### Mutants

Each restored and proved with `cmp`, run on SQLite.

| Mutant | Killer |
|---|---|
| M1 a `..` repository path accepted (`seg == ".."` to `"..."`) | `TestImportRepoPathInside` |
| M2 `core.worktree` widening the bound (`holdsGit` removed) | `TestImportBoundNeedsGit` |
| M3 a redacted name left in a document's names unseen (the marker skip restored) | `TestDocChecks` |
| M4 `document_ask.note`'s register row removed | `TestRedactDocument` |
| M5 the replay's seq comparison flipped | 8 tests across internal/doc and internal/redact, through `w.Check` |
| M6 `listBudget` at 32 KB | `TestDocListAt200` |

### Checks

At `d96654fb`, each gated on the load. This is the first PostgreSQL run of any B1h item, and `doc_rows_replay` flagged no good row there. `gofmt -l` across the tree's 1,028 Go files: none. `go vet ./...`: clean. `TestImportGraph`: ok. `gen-api` changed nothing; `check-api-drift` none (177 operations). guard-check for internal/doc and internal/cli on both engines: 87 cases, every case as expected. `GOOS=windows go build ./cmd/baton`: ok.

Both engines (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 40m`; top-level tests passed, then SQLite and PostgreSQL subtests passed): doc 87 (77, 77), redact 27 (27, 27), check 8 (8, 8), mdref 11, attach 29 (26, 26), cli 108 (21, 21), api 21 (2, 2), httpapi 33 (23, 23), apitest 34 (31, 32; `TestRuntimeRoleCannotEditEvents/sqlite` skipped, since SQLite has no roles). No failures.

### Commits

| Commit | What |
|---|---|
| `4ae58303` | `doc.import` refuses a repository path that leaves the repository (R362) |
| `6448945b` | The picture refusal opens with a word and its fix fits a non-picture |
| `70e1a7ee` | `baton doc import` trusts git's top only when it holds `.git` (R355) |
| `066c5e25` | `doc.still_right` refuses a `through` past the workspace's last event |
| `d85c067f` | `doc.marked_still_right` names an operation gone without a seq |
| `0ac129f0` | `doc_refs_match` judges a redacted document on its marker (R345) |
| `974c54a7` | The reference and appendix rows for `repo_path`, `through` and a gone operation's name |
| `d3ff4dee` | `picture_missing` opens with a word, and `repo_path` trusts the bound pictures do |
| `861aa07e` | `TestRedactDocument` redacts an ask's note end to end (R345) |
| `5f8c2992` | `doc_rows_replay` rebuilds comments, mentions, asks and agents from their events (R345) |
| `d96654fb` | `doc.list` measured at 200 documents on both engines (R345) |
| (this record) | The B1h section |

### B1h review

Verdict: merge into design-docs-build, with the two applied items. F1 below goes to a fold lane and is due before acceptance (B3b, where R355 places the bound). Reviewed `ef37ca78..bccb268b`. The lanes' checks reconcile: their logs at `d96654fb` (only the record changed after it) show 162, 129 and 67 top-level tests passed over the nine packages, none failed, and one skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, since SQLite has no roles), as the record counts.

**Direction.** The package builds what R345, R355, R356 and R362 rule for the server and the CLI, and nothing past them. It is product-wide: no rule depends on whose server it runs on.

**Findings.**

| Finding | Severity | Done |
|---|---|---|
| F1. The CLI's bound trusts any top that holds `.git`, not only the file's own repository's. A repository's `core.worktree` naming another of the person's repositories, a sibling reached by a relative path, moves git's top there; that top holds `.git`, so it bounds the pictures. A probe with `dl/evil`'s `core.worktree` at `../../../work/project` sent `work/project/secret.png` for a text citing `secret.png`; a `.git` file whose gitdir sets `core.worktree` does the same. Pointed at an ancestor that is a repository, the bound is what that repository gives any folder without its own `.git`, so only a sibling widens it. The fix: trust the top only when its `.git` is git's own (it resolves to `git rev-parse --absolute-git-dir`, or a `.git` file's `gitdir:` line names it), which tightens R355's words | medium: a file outside the repository is read and sent. B1h narrows the hole the B1d2 check found; it opens none | for a fold lane, red first with the probe's layout |
| F2. `through`'s refusal was pinned only at `1<<40`, so a bound one too high passed, and nothing pinned a `through` at exactly the last seq | low (test) | applied at `ffe4e7fd`: one past the workspace's `event_seq` is refused 400, and `event_seq` itself is taken. Red: MR3 |
| F3. The only `..` that stays inside in `TestImportRepoPathInside` was `docs/..` | low (test) | applied at `c765fdb0`: `docs/../notes.md`. Red: MR1 |
| F4. A redacted `doc.commented` leaves its comment's section, reply and mentions unchecked: a probe deleting a redacted comment's mention rows stayed clean. Its payload is gone, so nothing rebuilds them; the recorded reason covers it | low | recorded |
| F5. The `through` guard skips the refusal when reading the workspace's `event_seq` fails (`err == nil && …`, `internal/doc/mark.go:56`) | low | for a fold, if wanted: return the error |

**The six asked for.**
1. **The paths.** `repoPathLeaves` refuses a `..` in any segment, a leading `/`, a backslash and a colon (so a drive letter or a UNC path). Nothing decodes `repo_path`: it reaches only version 1's note (`internal/doc/transfer.go:155-158`), so `%2e%2e` is a file's name, which git allows, not a step out. The CLI reads through `os.Root`, so a link inside the bound can't lead out of it. A `.git` symlink counts as a top (the coordinator's call), and the top is still the folder holding it. A nested work tree holds its own `.git` and bounds itself. The one escape is F1.
2. **`doc_rows_replay`.** A probe with 30 comments (replies, quotes, mentions, resolved and reopened), six asks, the document's agent and one redacted comment was clean on both engines before and after the redaction, and `w.Check` passed. Deleting a live comment's mentions failed it. `TestDocChecks`' five cases cover a changed body, mention, resolution, ask's agent and document's agent.
3. **`through`** one past the last seq is refused and at it is taken, on both engines (F2).
4. **Gone.** `DocChange.seq` is omitted for it, `through` is the largest seq of the changes (`internal/doc/stale.go:679`) and never counts it, and `doc.marked_still_right` names it without a seq. `TestDocStillRightGoneOperation` checks the read and the payload. Gone stays only in `document_ref.seen_seq`, which no answer carries.
5. **The redaction check.** `doc_refs_match` judges a redacted current version on its marker, and `TestDocChecks`' redacted case is a redaction that leaves old names (M3). `TestRedactDocument`'s `w.Check` runs `doc_rows_replay` after redacting comments and an ask's note, on both engines.
6. **`doc.list` at 200.** Every page is within 16 KB (the largest 15,503 bytes). The plan sets no time budget, the times are one run's through the apitest client, and the index the plan's risk row names (`document_ref_name`, on workspace, kind and name) exists.

**Mutants**, each on both engines, restored, with `cmp` the same and `git diff` clean:

| Mutant | Killer |
|---|---|
| MR1 `repoPathLeaves` cleans the path before reading its segments (`path.Clean(p)`) | `TestImportRepoPathInside`, at `docs/../notes.md`: 201 for a path it refuses |
| MR2 `doc_rows_replay` ignores mentions | `TestDocChecks`, the mention case |
| MR3 `through` taken one past the last seq (`> head+1`) | `TestDocStillRightRefused`, the applied one-past case |

**Checks** at `ffe4e7fd`, gated on the load: gofmt and go vet on the changed files, clean. internal/doc, internal/cli, internal/redact and internal/check with `with-postgres.sh` and `BATON_REQUIRE_PG=1`: 230 top-level tests passed (doc 87, cli 108, redact 27, check 8), with 180 SQLite and 180 PostgreSQL subtests, none failed or skipped. No guard rule was added.

**Commits.**

| Commit | What |
|---|---|
| `c765fdb0` | `TestImportRepoPathInside` refuses a `..` that stays inside with a name after it |
| `ffe4e7fd` | `TestDocStillRightRefused` refuses one past the last event and takes the last |
| (this record) | The B1h review |

### B1h fold

**State (2026-11-09):** R363's two calls, red first, on `docs-b1h` from `b32f24ae`: the review's F1 and F5. Server and CLI only; product-wide.

**Premise.** Confirmed at `b32f24ae`: `gitTop` (`internal/cli/doc.go:341`) took `git rev-parse --show-toplevel` and trusted that top when it held `.git`; `pictureBound` (`:327`) and `repoOf` (`:399`) both used it, and `--history`'s picture paths follow `path.Dir(repo_path)` (`:288`). `doc.still_right`'s `through` rule (`internal/doc/mark.go:56`) skipped the refusal when the read of the workspace's `event_seq` failed.

**What landed.**
- **The bound is found on disk** (`repoTop`): the nearest folder, from the file's own folder (its links followed) upwards, that holds a `.git` entry (a folder, a file, or a link); without one, the file's folder. No git call finds it, so `core.worktree` never moves it. Following the folder's links first keeps a repository reached through a link bounded by that repository.
- **`repo_path` is the file's path in that bound**, named only when git tracks the file at the same path. When a repository's config moves its work tree, git names the file at another path, so no commit holds the text at the bound's name: neither `repo_path` nor `repo_commit` is named, and `--history` refuses ("not in a git repository"). Otherwise the two names agree, so `--history`'s picture paths, which follow `repo_path`, are the bound's.
- **`through` fails closed:** a last seq not read adds `problem.Internal` in stage 10, as `internal/wait` does, so the mark is refused 500 `internal`.
- No API reference or appendix row names the bound or a failed read, so none changed, and the CLI's help still reads true.

**Tests.** Red at `b32f24ae`'s code with the tests in place.

| Test | Grade | Red run |
|---|---|---|
| `TestImportBoundSibling` (a `.git` folder, and a `.git` file whose gitdir sets `core.worktree`), the review's probes | keep | both modes: "secret.png sent the sibling's bytes", and the file's own `ok.png` was "not at" the sibling |
| `TestStillRightThroughFailsClosed` (internal: stage 10 run directly, since no request makes the read fail) | keep | both engines, with no workspace row and with a cancelled read: "the mark answered <nil>, want 500 internal" |
| `TestImportBoundNeedsGit` | keep | its assertions unchanged and green before and after; its comments give R363's reason |

**Mutants.** Each restored from a snapshot and proved with `cmp`, with `git diff` clean.

| Mutant | Killer |
|---|---|
| M1 the bound taken from `git rev-parse --show-toplevel` again, trusted when it holds `.git` (the reviewed code) | `TestImportBoundSibling`, both modes, the only failure among the bound and import tests |
| M2 the `through` check letting a failed read through (`err == nil &&` restored) | `TestStillRightThroughFailsClosed`, on both engines |

**Checks** at `12b00113`, each gated on the load. `gofmt -l` across the tree's 1,029 Go files: none. `go vet ./...`: clean. `TestImportGraph`: ok. `GOOS=windows go build ./cmd/baton`: ok. internal/cli and internal/doc with `with-postgres.sh`, `BATON_REQUIRE_PG=1` and `-timeout 40m`: 197 top-level tests passed (cli 109, doc 88), with 99 SQLite and 99 PostgreSQL subtests; none failed or skipped. No words changed, so gen-api and check-api-drift were not run.

**Commits.**

| Commit | What |
|---|---|
| `5ca56d2d` | `baton doc import`'s picture bound is found on disk (R363) |
| `12b00113` | `doc.still_right`'s `through` check fails closed (R363) |
| (this record) | The B1h fold |

## B2e. Edit before approving, and the reviews' remaining web items

Package B2e (R344, R361, R362; BAT-19): web only, product-wide (R147). Three lanes built it on `docs-b2e`, from `ef37ca78` (design-docs-build with B2a to B2d, their reviews and folds). No server code changed. The spec is doc-proposal.html (Edit before approving, Deny's card, the countdown's second line), doc-history.html and design-docs-phone.html.

### Premise
- `doc.save` takes `edited` (DocSaveBody.edited); the proposal hook hashes an edited body as `edited` alone, so the body check is skipped. On the current version an edited approval saves the person's text; on an older one, approvalMoved answers doc_changed where sections overlap a save since, else version_conflict, whose fix says to carry the edits in and approve again (R354). History already said "approved with edits by …".
- SendBar had the opt-in `sending` second line, unused by the proposal page; the page wrote its own fix where the server's was at hand; the leave guard asked only on link clicks and history pops, not on navigate() in code (Layout's shortcuts, the quick-action "+", the workspace switcher).

### What landed
- **Edit before approving** (1280; the phone page draws Deny… and Approve only, design-docs-phone.html:124, accepted): opens the house editor on what approving saves, or, when the edit no longer applies, on the proposal carried onto the current version with marks where both changed; Approve stays off with "Take out the marks first" until they go. Saving approves with `edited` through the same countdown; a save meanwhile keeps doc_changed or version_conflict with the server's fix and Carry my edits over; Cancel with edits asks "Discard your edits?"; the edits are a draft the leave guard covers.
- **B2b review's items:** the countdown keeps its second line ("PA-P1 · version 2 of …", "…, with your edits"); a refused send shows the server's fix; Deny's reason sits in the design's card over the bar, with Cancel, and Deny… moves focus to the field; History at the house width.
- **B2c review's items:** the Import dialog refuses before sending a file with no first heading (by split.go's rule, fenced code included), more than 64 sections or 256 KB, and a repository path with a `..` segment or a leading `/` (R362); About folds at two names, changed ones first (three show two and +1, accepted); About's names, its +N and the Design row's link take 44-pixel targets on a phone, the chip drawn by a ::before so the line does not move; the Design row's failed read says so, with Try again.
- **B2d's leftovers:** lib/drafts `leaveThen` asks before the shell's shortcuts, the quick-action "+" and the workspace switcher navigate; a picture put into the whole text above its first heading lands after that heading's line.

### Tests
Red runs: lane 1 at the head's UI before each change: 185 sending-what and the server's fix (4 failed, desktop and phone), 190's "+" and the shell's key (2 failed), 184/185 Edit before approving (3 failed). Lane 2 at `7dc94372`'s UI: 185 Deny… focus and 186 house width; at `d17fcd89`'s UI: 5 failed (181 refusal and path, 188 phone 44 px, 189 failed read). 192's picture above the first heading red at `d0c873c7`'s UI. Lane 3: the new 185 test, Edit before approving a proposal that no longer applies (marks, "Take out the marks first", then approved with edits as version 3), red at `ef37ca78`'s UI (no Edit before approving) and green after. Green only, pinning lane 1's code: 185's Cancel "Discard your edits?", 190's switcher case, 187's 409 on Mark as still right, 189's arc with no documents. Vitest: approvals withEdits, drafts leaveThen, docImport, docs aboutFold, docEdit pictureAt.

Five phone tests in 190 (3), 191 and 192 expected the desktop's "Version N, saved by lead"; B2c's `46adf607` made the phone's line "lead · version N · just now". They fail at `ef37ca78`'s UI too (5 failed, phone), so the merge is the cause; e2e/support/saved.ts says the line as each viewport does (10 passed at `ef37ca78`'s UI after). 182's phone check of About's changed mark read the element's box-shadow, which lane 2 moved to the chip's ::before (red on the phone at `21ff85bb`, green after).

### Mutants
Each restored and proved with cmp or `git diff --quiet`. M1, the edited approval sent without `edited`: killed by approvals.test.ts withEdits and 185 "Edit before approving opens…" (desktop). M2, `leaveThen` always going (the "+" leaves without asking): killed by drafts.test.ts leaveThen and 190's quick-action test, desktop and phone. M3, About's fold showing three names: killed by docs.test.ts "folds About on a phone to two names…".

### Pictures and differences
Lead's view, Slate light and Graphite dark, viewport shots, Chromium at 1280 and 390 and WebKit at 1280 and 390, by `docs b2e screens` and `docs b2c screens` in zz-screens.spec.ts, each beside its design view; Edit before approving at 1280 only. Read side by side:
- Deny's card (doc-proposal.html:149-160): one frame, the field over the bar with Deny, Cancel and Deny, as drawn. The app adds the house field's counter; Deny is the house danger button where the design draws the primary; at 1280 the card spans the page under the side column.
- The countdown's second line is as drawn; the first line is the house SendBar's "Sending in N s" where the design writes "Approving in N s".
- Edit before approving: no view draws the open editor; it is the house editor where the diff was, and at 1280 it fills the first screen, so the bar sits below it.
- History: the house width, as doc-history.html; the crumbs start at the workspace.
- About on a phone: two names and +N in one line, unmoved by the 44-pixel targets, as design-docs-phone.html. No design view draws the arc's Design row at 390; its link reads as the house's ref link.

### Checks
At `28ddede0`, gated on the load, against a binary built with web/dist embedded (BATON_E2E_UI=direct): the web typecheck clean; Vitest, all of it, `--maxWorkers=2`: 156 files, 1,409 tests passed; `npm run build` with check-bundle clean; guard-check 188 cases as expected. Playwright, desktop and phone, `--workers=2`: 150 to 159 and p01, 84 passed; 180 to 192, 148 passed, 1 skipped (192's sections-beside-the-text links, desktop only), 1 failed (182's phone mark, above), then 182 again 23 passed. WebKit at 1280 on 184, 185, 190 and 192 through a scratch config (deleted): 33 passed, 1 failed: 185 "Deny… asks why…", "Cancel leaves focus on Deny…" (received inactive). WebKit does not focus a button on a mouse click, so Cancel by mouse leaves focus on the page; Chromium keeps it. It is this package's (lane 2's d17fcd89), left for the coordinator.

### Commits
| Commit | What |
|---|---|
| `a94a9f4a` | The countdown keeps its second line; a refused send shows the server's fix |
| `fecc3e9c` | Controls that leave by navigate() ask first while a draft is open |
| `7dc94372` | Edit before approving |
| `d17fcd89` | Deny's reason in the design's card with Cancel and focus; History at the house width |
| `d0c873c7` | B2c's review items: Import refusals, About at two names, 44-pixel targets on a phone, the Design row's failed read |
| `6907134b` | A picture above the whole text's first heading lands after the heading |
| `0844cf5d` | Tests: Cancel's "Discard your edits?" and the workspace switcher's ask |
| `4384264a` | The phone's one-line meta line in 190, 191 and 192 |
| `9e6a6e0b` | A test for Edit before approving a proposal that no longer applies |
| `21ff85bb` | The screens pass for B2e's views |
| `28ddede0` | 182 reads About's changed mark where a phone draws it |
| `69e9b5a0` | The B2e section |

### B2e review
Verdict: merge, with the applied items. Reviewed `ef37ca78..69e9b5a0` and every sheet in both looks at 1280 and 390, beside doc-proposal.html, doc-history.html and design-docs-phone.html. The lane's checks reconcile: Playwright 150 to 159 and p01, 84 declared, 84 passed; 180 to 192, 150 declared, 148 passed, 1 skipped, 1 failed (182's phone mark, fixed at `28ddede0`, 23 passed after); WebKit 34 declared, 33 passed, 1 failed (Cancel's focus, below); Vitest 156 files, 1,409 passed; guard-check 188 cases as expected.

**Direction.** The package builds what R348, R354, R361 and R362 rule. Edit before approving sends the person's text with `edited` on the version the editor read, through Approve's countdown; a save meanwhile keeps doc_changed or version_conflict with the server's fix and Carry my edits over; History says "approved with edits by lead". The leave guard's `leaveThen` covers the "+", the shell's keys and the workspace switcher, and goes at once with no draft open. B2c's items are the dialog's half of the path rule, the refusals split.go would make, About at two names, the 44-pixel targets and the Design row's Try again. Edit before approving is left off the phone, as design-docs-phone.html draws it.

**Findings.**
| Finding | Severity | Done |
|---|---|---|
| WebKit doesn't focus a clicked button, so after Cancel in Deny's card focus fell to the page | medium (keyboard) | applied at `474ff763` (the coordinator's call): Cancel focuses itself before it becomes Deny…. Red: WebKit 185 "Deny… asks why…", "Cancel leaves focus on Deny…", received inactive |
| Deny's card drew Deny as the danger button; doc-proposal.html draws the primary | low | applied at `474ff763` (the coordinator's call). Red: 185 "Deny… asks why…" desktop and phone, data-variant "danger" |
| With Edit before approving open at 1280, the editor fills the first screen and "Approve … with your edits" sat below it | medium | applied at `474ff763` (the coordinator's call): the bar is sticky while the editor is open, as the decide page's is. The frame around the bar (Deny's card otherwise) is `display: contents`, so a sticky bar sticks to the page rather than to its own box. Red: 185 "Edit before approving opens…", desktop and WebKit, the bar's foot at 954 for an 800-pixel screen |
| 185's first two Edit before approving tests checked the version's flags but not its text, so a page sending the text the editor opened on, rather than the person's, passed both | medium (test) | applied at `474ff763` and `d15fa849`: 185 reads the saved version back (the person's text; and after Carry my edits over, the person's edit and the save made meanwhile). The review's M1 fails both now |
| Two spaces the lane's edits dropped (DocProposal's refusal line, a docImport comment) | text | applied at `e33ecf8b` |
| Keep editing in the bar's "Discard your edits?" removes the button that had focus, so focus falls to the page. The house editors' asks (the whole text, a section) do the same | low (keyboard) | for a fold that covers every editor's ask: focus back to the editor. Not applied here, though small, so the three asks change together |
| The leave ask's Keep editing after the "+" returns focus to the menu item that was focused when it asked, which the closed menu has removed (read from LeaveGuard, not run) | low (keyboard) | for the same fold |
| lib/docImport's heading pattern takes a line of seven or more #'s alone as a heading where split.go's does not ("####### Title" is neither's), so such a first line passes the dialog's first-heading check and the server refuses it. The pattern predates B2e | low | for B3b |

**Pictures.** The review shot `docs b2e screens` again with the applied items (Chromium and WebKit, 1280 and 390, both looks, 8 passed) and made the 14 sheets with the lane's compose tool. Deny's card now matches doc-proposal.html:149-160 except the house field's counter, and at 1280 the card spans the page under the side column. Edit before approving shows the bar at the screen's foot over the editor. Differences the lane's index doesn't name:
- on a phone the quick-action "+" sits over the countdown bar's lower-right corner and the reason field's corner in Deny's card, because the bar is in the page's flow there. No control is covered;
- the countdown's and History's other differences are as the index says. The leave ask's band covers the "Section 2 of version 2" label (B2d's ask).

**Mutants.** All three were run in one build, restored by copy, proved with cmp and `git diff --quiet HEAD -- src/`, and the UI was rebuilt.
- M1, the page sending the text the editor opened on, not the person's (DocProposal passes `edit.start`): killed by 185 "Edit before approving opens…" ("the person's text, not the proposal's"), 185 "An edited approval on a document saved meanwhile…" and 185 "Edit before approving a proposal that no longer applies…", on desktop. No Vitest kills it: the mutant is in the page, not lib.
- M2, the workspace switcher navigating without `leaveThen`: killed by 190 "the quick-action "+" and the shell's key…" on desktop, at the switcher step (the phone's bar shows no switcher).
- M3, the Import dialog taking a path with `..` (repoPathRefusal's check gone): killed by docImport.test.ts "takes a path in the repository…" and 181 "the dialog refuses a file with words before its first heading, and a path that leaves the repository…", on desktop and phone.

**Checks** at `e33ecf8b`, gated on the load, against the lane's server binary with the rebuilt web/dist served by the test UI server (B2e changes no server code). The web typecheck was clean, and `npm run build` with check-bundle was clean. Vitest on the touched files (approvals, docEdit, docImport, docs, drafts): 5 files, 111 passed; RequestCard.test.tsx: 14 passed. Playwright on desktop and phone, `--workers=2`:
- 181, 184, 185, 188 to 192: 84 declared, 81 passed, 1 skipped (192's desktop-only links), 2 failed. Both failures were 190 on the phone: baton serve was not ready within 20 s at fixture setup, with empty output (the host, not the test). 190 again on the phone: 11 passed.
- The decide page's Deny tests (42, 43, p04 and 159), for DenyChoice's focus: 44 declared, 40 passed, 4 skipped by tag.
- WebKit at 1280 on 184, 185, 190 and 192 through a scratch config (deleted): 34 passed.

| Commit | What |
|---|---|
| `474ff763` | Cancel in Deny's card leaves focus on Deny… in WebKit; Deny is the primary; the bar docks while Edit before approving is open; 185 reads the saved text |
| `d15fa849` | 185 checks a carried-over edited approval's text |
| `e33ecf8b` | Two dropped spaces |
| (this record) | The B2e review |

## B3b. Acceptance

**State (2026-11-09):** built on `docs-b3b`, from design-docs-build at `5c33e5fc`, for the plan's sections 7 to 9 (R345, R365, R366, BAT-19), in six lanes, with the end checks green at `971fc92b`. Product-wide. Lane 1 built the first two acceptance facts; lanes 2 to 6 an agent's mentions and `fyi.read`, the soak's document part, the demo, the README, the web's small items, the other mutants and the end checks.

### Premise (lane 1)

Neither acceptance test existed. Each step they chain was already tested on its own in `internal/doc` (`TestBatonAsksDocAgent`, `TestDocNoticeWithoutClaim`, `TestApprovalRecordsSession`, `TestDocProposalMismatch`) and `internal/proposal` (`TestOwnProposalRefused`). "A second session started with `--name`" is a second `session.start` on the agent's connection (`Client.SecondSession`). "Answers again" is a person's override of an agent's answer: a person's answer can't be answered again, since only a later reversal supersedes it (`transition_not_allowed`).

### What landed (lane 1)

- **`TestDocCreateToApprovedUpdate`** (`internal/apitest`, both engines). plan-1 creates "Guest checkout: the design" about an arc, naming a decision review-1 has answered in section 3. Version 1 is plan-1's, and plan-1 is its agent. pat comments on section 3 naming `@plan-1`, and the comment records the mention. lead answers the decision again, so section 3 needs updating (`answered_again` by lead, replacing Email, plan-1 asked). plan-1, holding no claim, has the section in `doc.stale` as Baton's ask, and hears "docs: Baton asks you to update 1 section in PA (doc.stale)" on its next reply and in its digest. plan-1 proposes an edit of section 3. Its approval is refused `own_proposal` from its first session and from a second, and the proposal stays pending. review-1 (`arcs_approve`) approves: version 2, by plan-1, approved by review-1 with its session. Section 3 no longer needs updating.
- **`TestPersonApprovesProposal`** (`internal/apitest`, both engines). lead reads plan-1's proposed edit side by side (`doc.approval`: the proposed text, on version 1). Reading it saves nothing: one version, the proposal pending, which is all the API can show of Undo sending nothing. A text other than the proposal's, without `edited`, is refused `proposal_mismatch` and saves nothing. The proposal's text saves version 2 through `doc.save` with the proposal: by plan-1, approved by lead, with no session (R330).
- Their guard cases, in `internal/apitest/guardcases.txt`.

### Tests (lane 1)

| Test | Grade | Red run (each guard off, `-tags guardtest`, both engines) |
|---|---|---|
| `TestDocCreateToApprovedUpdate` | keep | `doc_agent_ask`: section 3's `asked` is empty. `doc_notice`: plan-1's reply carries no notice. `own_proposal`: plan-1's first approval is refused `arcs_permission_required` instead, since plan-1 holds write only, as the plan's cast does. `doc_approval_session`: version 2 reads as review-1's own, with no approver or session |
| `TestPersonApprovesProposal` | keep | `proposal_mismatch`: lead's other text is saved as version 2 (200) |

### Mutants (lane 1)

- **M1, plan-1's own approval accepted from its second session** (`internal/proposal/hook.go`: both own-proposal refusals only when the approving session is the proposing one). Killed by `TestDocCreateToApprovedUpdate` (the second session is refused `arcs_permission_required`, not `own_proposal`) and `TestOwnProposalRefused`. Restored by copy, proved with `cmp` and `git diff --quiet HEAD -- internal/proposal`.

### Lane 1's notes

- **An agent's FYI.** `needs.get`'s FYI rows were a person's only (`checkRows`, `internal/needs/get.go`), so plan-1 heard nothing of pat's mention, though the mention was recorded. R365 settled it (lane 2), and R366 gave an agent its own way to clear one (lane 4).
- The acceptance tests' helpers repeat `internal/doc`'s test helpers, since the brief places them in `internal/apitest`.

### Checks (lane 1)

Gated on the load. `go vet ./internal/apitest` clean; `gofmt -l` clean. The two tests on both engines under `scripts/with-postgres.sh`: 4 subtests, 4 passed. Each of the five guard cases off: red on both engines.

### Premise (lanes 2 to 6)

- **R365:** a document comment's mention of an agent reaches the agent's FYI and digest, with the comment's link and `doc.read`, from the rule a person's FYI rows use. `internal/needs/docmention.go` held that rule's SQL for a person's rows; lane 2 reused it.
- **R366:** `read_marker.set` is on the human-only floor (bookkeeping, `registry.validateBookkeeping`), so `fyi.read` is a write of its own in `internal/needs`. `markers()` reads each workspace's `fyi` marker, and `Mentions` drops the rows at or below it, so moving the marker clears a mention with no change to the read side.
- **The web reads no digest.** Nothing in `web/src` calls `digest.get`, so the digest's mentions have no place in the web to show. A person's mentions are their FYI rows on Needs you, as before.

### What landed (lanes 2 to 6)

- **An agent hears a mention (R365, lane 2).** An agent's FYI in `needs.get` is the document comments that mention it, each with its section, its link on the web and `doc.read`; the digest's mentions part lists them, newest first. A reply in the thread clears one. Guard `fyi_agent_mention`. `TestDocCreateToApprovedUpdate` asserts that plan-1 hears pat's comment and that its reply clears it.
- **The CLI's digest (lane 3)** prints "Comments that mention you", each with the call that opens its section (`baton call doc.read PA-3 section=h3`), or "none".
- **The soak (lanes 3 and 4).** `tools/soak/docs.go` races people's saves and their approvals of agents' proposed edits (through `doc.save` with what `doc.approval` shows), agents' proposals to section 3, and comments, every other one naming an agent. Each round runs `check.GroupDocs` at its snapshot, and a run fails when any round did not ("the document checks ran in N of M rounds"). `TestDocChecksFindAPlantedFault` plants a broken version chain and wants `doc_versions_chain` reported.
- **fyi.read (R366, lane 4).** `POST /v1/workspaces/{ws}/fyi/read`: an agent's session, viewer access, scope read, keyed. It moves the calling agent's FYI marker forward to `seq`, at most the workspace's head, and records `fyi.read` (object `fyi`, the agent's id, `seq` and `previous_seq`); a `seq` at or behind the marker records nothing. Guard `fyi_read_forward`. In `TestDocCreateToApprovedUpdate` plan-1 reads its FYI, and the mention leaves its FYI and digest.
- **The follow-ups (lane 5).** `CheckRow.ID`'s text and the digest's mentions name `fyi.read` for an agent beside `read_marker.set` for a person. The API reference's A10 lists the document events (`doc.created`, `doc.saved`, `doc.commented`, `doc.comment_resolved`, `doc.comment_reopened`, `doc.update_asked`, `doc.marked_still_right`, `doc.agent_set`) and `fyi.read`.
- **`demo/docs.sh [--engine sqlite|postgres] [--keep]` (lanes 5 and 6),** set up as `demo/arcs.sh` is, walks appendix A4's eight steps, each asserted with jq, and check-all runs it on SQLite and on PostgreSQL after the arcs demo. Setup raises two decisions and review-1 answers each first, so lead's answer in step 3 is an answer given again. Step 3 looks for plan-1's notice only in its next reply's notices. With `--keep`, lead also overrides the second decision and plan-1 proposes again, so the server stays up with a section that needs updating and a proposal pending.
- **The demo's differences from A4,** accepted by the coordinator and written into A4 itself, so it describes the demo as it runs: keys and versions are read from the replies; step 1 imports the design with `baton doc import`, since `doc.create` takes no picture; step 2 clears plan-1's FYI and digest mention with `fyi.read`; the approval saves version 2, and the restore is of version 1, as version 3; step 7's file is refused by the CLI's lint before anything is sent (exit 5, "at commit <sha>, line 5: home-path"), not by the server.
- **The README (lane 5).** The status names the design documents step, with plain words on documents, sections and versions; comments; proposing and approving an edit, and who may approve; Needs updating and the document's agent; importing and exporting (the web's Import… and `baton doc import --history`); `baton call doc.read`, `doc.refs` and `doc.stale`; and the demo. Upgrading lists the migrations the step adds (11200, 11300 to 11304), the first start that fills `design_type`, and `TestUpgradeFromArcsWorld`.
- **The web's small items (lane 6).** Keep editing in Edit before approving's "Discard your edits?", and in the whole text's and a section's "Discard your text?", removes the button that had focus; each now puts focus back in the editor's text. The leave ask's Keep editing after the quick-action "+" already left focus on the "+" (the menu's close gives it focus before the ask), so 190 pins it. The Import dialog's heading pattern is `split.go`'s: one to six #'s, so a bare line of seven is no heading, and a closing run of #'s counts only after a space.
- **A person's mention row keeps its title (lane 6).** The end checks found `TestDocCommentMention` (`internal/doc`) red on both engines since lane 2: the link R365 added to every document comment's mention row put a person's row past the row's 360 bytes, so its document's title was cut to 12 bytes ("Guest che…"). The lanes since had run their own tests, not the whole `internal/doc` package. A probe in a scratch copy, the link left out, turned it green. The web reads no link from a row, and R365 asks for the link on an agent's mention, so `Mentions` (an agent's FYI and the digest) adds it and a person's row leaves it out. A link on every row with a 12-byte title, or a larger row, are the other ways, for the coordinator to choose instead.

### Tests (lanes 2 to 6)

| Test | Grade | Red run |
|---|---|---|
| `TestDocCreateToApprovedUpdate`, an agent's mention | keep | guard `fyi_agent_mention` off, both engines |
| `TestDocCreateToApprovedUpdate`, `fyi.read` | keep | before `fyi.read`, SQLite: `no operation "fyi.read" is declared`; guard `fyi_read_forward` off, both engines |
| `TestDigestText`, `TestSessionStartPrintsDigest`, `TestSessionStartPrintsAgentRules` (`internal/cli`) | keep | at lane 2's `internal/cli/digest.go`: 3 failed |
| `TestDocChecksFindAPlantedFault` (`tools/soak`) | keep | M4, both engines |
| The soak's end verdict | keep | M2 |
| `demo/docs.sh` | keep | M3 |
| `docImport.test.ts`, "reads a heading as split.go does" | keep | at lane 5's `docImport.ts`: 1 failed, 7 passed |
| Focus back in the editor: 185 "Edit before approving opens…", 190 "Cancel asks first…", 190 "another Edit or Add a section…", 192 "Cancel asks first…" | keep | at lane 5's UI, desktop: 4 failed, each `toBeFocused` "received inactive" |
| Focus on the "+": 190 "the quick-action “+”…" | keep | green only: it passed at lane 5's UI too, and pins what already worked |
| `TestDocCommentMention` (`internal/doc`) | keep | red at `05ec6aec`, both engines (the end checks); green at `971fc92b` |

### Mutants (lanes 3 to 5)

M3 and M4 were restored from a copy and proved with `cmp`; M2 was restored, and the soak holds the call as committed.
- **M2, the soak's document checks skipped** (the round's `checkDocs` call removed). Killed by the soak's end verdict, SQLite, 40 rounds.
- **M3, the demo's refusal step passing on a 200** (`doc.comment`'s access lowered to viewer, so the reader's comment is accepted). Killed by `demo/docs.sh`, SQLite: "FAIL step 8: reader's comment: expected 403, got 201".
- **M4, the soak's document checks counted without running them** (`checkDocs` counts the round without `check.Run`). Killed by `TestDocChecksFindAPlantedFault` on both engines: "report []; want doc_versions_chain".

### Checks (the end, lane 6)

Each gated on the load. At `971fc92b`: `gofmt -l` no files; `go vet ./...` clean; `TestImportGraph` ok; check-api-drift none (178 operations); the web typecheck clean. On both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m`), each package whole: `internal/needs` 41 tests, 132 subtests passed, 1 skipped (`TestNeedsPartTimes`, as written); `internal/doc` 88 tests, 163 subtests passed; `tools/soak` 10 tests, 6 subtests passed; `internal/apitest` 36 tests, 75 subtests passed, 1 skipped (`TestRuntimeRoleCannotEditEvents` on SQLite, as written). `scripts/guard-check.sh` on `internal/apitest`, `internal/needs` and `internal/doc`: every test passed with every guard on, then 173 cases, every one as expected, none marked `ok*`; `fyi_agent_mention` and `fyi_read_forward` each red on both engines. `demo/docs.sh` passed its eight steps on SQLite and on PostgreSQL.

At `05ec6aec` (`971fc92b` changes nothing in the web but the generated schema's text, which the typecheck above covers): `npm run build` with check-bundle clean; Vitest, all of it, `--maxWorkers=2`: 156 files, 1,410 tests passed. Playwright against a binary with that build embedded (`BATON_E2E_UI=direct`, two workers), 185 and 190 to 192, desktop and phone: 66 passed, 1 skipped (192's sections beside the text on the phone, a desktop-only test). WebKit at 1280, through a scratch config (deleted), on the five focus tests: 5 passed.

The end checks first ran at `05ec6aec`: `internal/needs`, `tools/soak` and `internal/apitest` passed, and `internal/doc` failed only `TestDocCommentMention` on both engines (above). They stopped there, and all ran again at `971fc92b`.

### Found

- A10's list of event types still lacks the `proposal.*`, `agent.*`, `grant.*`, `lint_*` and `view.*` events and `focus.changed`. The coordinator holds them for a card of their own.
- `TestDocCommentMention` sat red from lane 2 until the end checks, since each lane ran only its own tests. The end checks' whole-package runs found it.

### Commits

| Commit | Lane | What |
|---|---|---|
| `b7170725` | 1 | The first two acceptance facts, with their guard cases |
| `142fac9b` | 1 | B3b's record, lane 1 |
| `86d071c0` | 2 | An agent hears a document comment that mentions it, in its FYI and digest (R365) |
| `605f37dd` | 3 | The CLI's digest prints the comments that mention you |
| `e8c51223` | 3 | The soak races a document's saves, proposals, approvals and comments, and runs the documents' checks every round |
| `321cfa35` | 4 | `fyi.read` (R366) |
| `a8f09244` | 4 | The soak's document checks find a planted fault |
| `e6214a87` | 5 | `CheckRow.ID`'s and the digest's text name `fyi.read`; A10 lists the document events |
| `bbfd21b1` | 5 | `demo/docs.sh` and its two check-all steps |
| `0617d97f` | 5 | The README |
| `0a0a41f7` | 6 | Keep editing puts focus back in the editor; the Import dialog reads a heading as `split.go` does |
| `05ec6aec` | 6 | The demo's step 3 looks for the notice in the reply's notices; A4 describes the demo as it runs |
| `971fc92b` | 6 | A person's mention row keeps its title; the link rides an agent's mention |
| (this record) | 6 | B3b's record, lanes 2 to 6 |
