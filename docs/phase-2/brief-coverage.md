# Brief coverage: a traceability matrix

**Summary.** This file traces every requirement of the brief, the decision addendum and the owner's later decisions to where it is designed, which slice builds it, and the evidence. Slices 1, 2a and 2b cover most of the identity, workflow, summary, entry and decision requirements, with a named test for each. The slice 2b follow-up is built and its tests pass, but it is not yet confirmed. Most of what remains is planned for slices 2c to 5 and the GitHub step, and only 2c of those has a plan file. **Eight brief requirements are in no plan:**

- OpenID Connect;
- a configurable age for leaving the board;
- archiving that stays searchable;
- S3-compatible storage;
- swimlanes by team;
- saved views;
- notifications in the UI;
- the timestamp form of "changed since".

Several more are planned but thin, and the most important is `ready_for=me`, which acceptance step S4 needs and which no plan took. For the acceptance run, S5, S6, the text half of S7, S8 for today's blocks, and the addendum's three scenarios already pass as tests. S1 to S4 wait on slice 3's claims and slice 2d's snapshot. The fresh install waits on slice 5. The names check is waived.

- **Status:** written on 2026-10-12 on `phase-2-build` at 1438e7c, while the follow-up's review was paused for another session's timing run. Nothing was run for this audit: it reads documents and code only.
- **Inputs:** the brief (`PROMPT.md`, untracked) and its addendum (`PROMPT-addendum-decisions.md`); the [owner-sync log](owner-sync.md); the [design](../phase-1/design.md) and [appendix](../phase-1/api-reference.md); every plan and results file in this directory; the code (`internal/`, `web/`, `cmd/`, `scripts/`, `demo/`, `tools/`). Bare numbers are the design's sections, letters the appendix's. "e2e/NN" is a Playwright spec in `web/e2e/`.

## How to read the matrix

**Slice** says where the requirement is built:

| Value | Meaning |
|---|---|
| `1`, `2a`, `2b` | Done and confirmed |
| `2b-fu` | Built, not yet confirmed: the slice 2b follow-up. Its integration run passed at fbf7aa0 ([results](slice-2b-followup-results.md), section 8), but its independent review was cut off |
| `polish` | The polish batch ([UI audit](ui-polish-audit.md)) |
| `2c` | The accepted [2c plan](slice-2c-plan.md) |
| `GitHub step`, `2d`, `3`, `4`, `5` | Planned, but **no plan file exists yet**. Their scope is only what these name: the [slice 1 plan](slice-1-plan.md)'s section 2 ("Left out on purpose, by slice"), the later plans' "Left for later" columns, owner-sync, the README's slice table, and design 17's slice rows where a row names the item |
| `acceptance` | The acceptance run |
| `—` | None |

**Status** is one of four values:

| Status | Meaning |
|---|---|
| built and tested | Code plus a named test, most with a guard case that fails without the behaviour. For `2b-fu` rows, confirmation is what is outstanding, not tests |
| built | Code, a document or a process step exists, but no test pins it |
| planned | Named for a slice by a plan file or owner-sync, or explicitly by design 17's slice table |
| MISSING | In no plan. Designed at most |

**The strictness rule.** A requirement that only the design names, with no plan or slice row building it, is MISSING. Where coverage is partial, the requirement is split into rows. Rows marked *under-specified* are planned but thin, and each is listed under Gaps.

## 1. The brief

### Actors and identity

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-ID-1 | "Two kinds of actor: human and agent" | 2, 3; E1 | 1 | built and tested | `principal.kind`; `TestAccessLevels`, `TestFloorOpsRefuseTokens` |
| B-ID-2 | "Every write records the actor, its kind, the credential used and, for agents, the session that made it" | 1.1, I4; A10 | 1 | built and tested | `TestEventActorSurvivesRename` (guard `actor_copy`). The soak checks that every event names the sending session, principal, credential and machine ([slice 1 results](slice-1-results.md), section 4) |
| B-ID-3a | "…and the human who launched it": the responsible human | 3, deviations; A3 | 1 | built and tested | The responsible human is in every agent event's actor. `TestOnlyResponsibleHumanConfirms` |
| B-ID-3b | …the launcher itself, recorded only when proven | 3, deviations; A3 | 5 | planned | Slice 1 plan, section 3: `launched_by` "always null until `baton run --launcher`". Section 2 puts `baton run` in slice 5. *Under-specified* |
| B-ID-4 | The agent principal: "a name and a role label" | 3; A3 | 1 | built and tested | Membership role labels and one acting role per workspace: `TestSessionStartRoleNotHeld` (`acting_role`) |
| B-ID-5 | The machine: "a stable per-install id the client generates once and registers, plus a human-readable host label" | 3; A3 | 1 | built and tested | `TestSessionStartInstallIDMismatch` (`install_binding`), `TestEnrolHostLabelMustMatch`. 2b-fu adds `baton enroll --request` (`TestEnrollRequestPicksUpTheToken`) |
| B-ID-6 | The session or run: "an id per process or run, with its start time" | 3; A3 | 1 | built and tested | `TestConcurrentSessionsOnOneMachine` (several sessions at once on one machine, R29) |
| B-ID-7 | "optionally, the model and the agent harness version" | 3; A3 | 1 | built and tested | `session.start` takes `model`, `harness` and `harness_version`, shown "reported by client". Cut at the limits in `TestGoldenSizes` (identity) |
| B-ID-8 | "every claim records all of them" | 2, 4.1; A4 | 3 | planned | Slice 1 plan, section 2: "Slice 3: every `claim.*`" |
| B-ID-9 | "A claim is held by a session, not by the account. Two sessions of the same account cannot both hold one ticket" | 4.1, I5, I6; A4 | 3 | planned | Slice 1 plan, section 2. Acceptance S1 |
| B-ID-10 | "a session on machine A cannot renew machine B's lease without an explicit, recorded takeover" | 4.1, I6; A4, F3 | 3 | planned | Slice 1 plan, section 2. Acceptance S2 |
| B-ID-11 | "The UI shows 'agent X on machine Y, session Z' wherever an action is attributed" | 3; C5 | 1, then each slice | built and tested | Ticket activity lines and card lines ("changed … by impl-1 on box-b"), slice 1 plan section 6. `demo/slice-1.sh` steps 10 and 11 assert each event's host label and session |
| B-ID-12 | "Tokens can be issued per machine and revoked per machine" | 3; A3 | 1 | built and tested | `TestRevokeMachineEndsSessionsAndPolls` (`revoke_cascade`), `TestAdminRevokeRemovesOnlyOwnWorkspaces`; e2e/10-machines |
| B-ID-13 | "Human login: through the web UI, with local accounts" | 3; A3 | 1 | built and tested | e2e/01-setup, e2e/02-signin; `TestLoginBackOff`, `TestCookieWriteNeedsCSRFToken` |
| B-ID-14 | "OpenID Connect is optional" | 3; A2, G10 | — | MISSING | Slice 1 plan, sections 2 and 4: "later, unless cheap". No slice takes it |
| B-ID-15 | "scoped API tokens that a human issues and can revoke. A token is limited to named workspaces and permissions" | 3, 6; A3 | 1; 2b-fu | built and tested | `TestTokenScopeMissing` (`token_scope`), `TestOutOfScopeIsNotFound`, `TestRevokedPersonalTokenRefused`. In 2b-fu, `TestMachineUpdateScopes` |
| B-ID-16 | A token "records when and where it was last used" | A3, E2 | 1 | built and tested | `TestTokenLastUseRecorded` (`last_use`) |
| B-ID-17 | Human-only: "recording an owner decision". "An agent cannot write or forge them; the API refuses with a message that says who can" | 6, 8, I14; A6 | 2b | built and tested | `TestAgentCannotRecordOwnerDecision` (`record_floor`), `TestHumanOnlyRefusedWithWhoCan` |
| B-ID-18 | Human-only: "approving a merge, closing as won't-fix" | 5, 6; E4 | 1 (moves); 2b (the `merge` kind) | built and tested | `TestHumanOnlyTransitionRefusesTokens` (`floor_edge`), `TestPriorityHumanOnlyAfterCreate`; `demo/slice-1.sh` step 12 |
| B-ID-19 | Human-only: "editing templates" | 5, 6; A2 | 4 | planned | Slice 1 plan, section 2: "Slice 4: … `template.*`" |

### Core model

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-CORE-1 | "Workspaces. One per project or organisation, each with its own boards, workflow states, labels, templates and members" | 2, 6; E2 | 1 (templates: 4) | built and tested | Config and membership per workspace; `TestWorkspaceAdminTouchesNoOtherWorkspace`, `TestUndeclaredLabelRefused` |
| B-CORE-2 | "There is no shared global state between workspaces" | I18; deviations | 1 | built and tested | `TestOutOfScopeIsNotFound`: another workspace's object gets an unknown key's 404. The owner accepted one deviation with the design: principals, machines and credentials are instance-level |
| B-CORE-3 | Tickets have "a title, a type, a state, a priority, assignees (humans or agents), labels" | 2; E2 | 1 | built and tested | `TestTicketListFilters`, `TestUndeclaredLabelRefused`; e2e/03-create |
| B-CORE-4 | Tickets have "…watchers" | 2 ("Others"); C5 | 5 | planned | One word in slice 1 plan section 2's slice 5 list. No operation in A2, no event in A10, no UI. *Under-specified* |
| B-CORE-5 | "parent and child tickets" | 2, I21; A5 | 2c | planned | 2c plan, section 2 (`parent` on create and update) and section 4 (I21); R39 |
| B-CORE-6 | "typed links: blocks, blocked-by, duplicates, relates-to, supersedes" | 2, 5; A2 | 2c | planned | 2c plan, section 2: `link.add`, with `blocks` and `blocked-by` as ticket waits |
| B-CORE-7 | "links to external items (pull requests, commits, branches, builds, CI runs) as typed URLs" | 2; A2 | 2c | planned | 2c plan, section 2: `link.add` kind `external` with `url_kind` |
| B-CORE-8 | "…with optional live status through a pluggable integration" | 2, 10.1; G10 | GitHub step; 5 | planned | Owner-sync O8 (pull requests); 2c plan section 1 ("Slice 5: … links' live status"). No plan defines the adapter interface. *Under-specified* |
| B-CORE-9 | Workflows per workspace: "the states and the allowed transitions" | 5; E2 | 1 | built and tested | `config.change` and `config.validate`; `TestConfigInvalidReportsEveryProblem`, `TestTransitionNotAllowedListsTargets`; e2e/12-config |
| B-CORE-10 | "which transitions need a human" | 5 | 1 | built and tested | `human_only` edges: `TestHumanOnlyTransitionRefusesTokens` |
| B-CORE-11 | "the fields required per state, for example 'ready for review' requires a verification table and the head revision" | 5; E2 | 1; 2a (`summary.*`) | built and tested | Basic's `in-review` requires `head_revision` and `verification`: `TestRequiredFieldsAllReportedAtOnce`. In 2a, `TestReadyNeedsGoal` |
| B-CORE-12 | A ticket "can be blocked on another ticket" | 7.5; A5 | 2c | planned | 2c plan, section 2: `wait.add` kind `ticket` |
| B-CORE-13 | …"an owner decision" | 8; A5, A6 | 2b | built and tested | `TestDecisionWaitBlocks` (`no_open_waits`), `TestCloseCancelsWaitsAndMoots` |
| B-CORE-14 | …"a named person or role" | A5 | 2c | planned | 2c plan, section 2: kinds `principal` and `role` |
| B-CORE-15 | …"an external event such as a review, a CI run or a merge" | 10.1; A5 | 2c (closed by hand); GitHub step or 5 (inbound) | planned | 2c plan section 2 (`external`, `{ref, event, status}`) and ruling 8: closed by hand until slice 5's inbound endpoint |
| B-CORE-16 | "Every person, team and agent has an 'owed by me' list and an 'owed to me' list" | 7.4; A2, F21 | 2c | planned | 2c plan, section 2: `owed.list` with `party=me`, `principal:` and `role:`; `TestOwedByAndTo` |
| B-CORE-17a | Concurrency limits "per workspace, per role and per agent principal … enforced when a ticket is claimed" | 4.2, I9; F17 | 3 | planned | Slice 1 plan section 2: "Slice 3: WIP enforcement". The claim-based `wip` stays on the pending ledger (R34; `TestPendingGuardsSlice2b`) |
| B-CORE-17b | A column's limit (design 4.2), enforced on moves in | 4.2 | 2a | built and tested | `TestHumanConfirmsPastColumnWIP` (`column_wip`); e2e/31-wip |
| B-CORE-18 | Those limits "shown on the board": lanes and the Agents strip ("claims n/limit") | 9; C5 | 3 | planned | Slice 1 plan section 6: "the Agents strip, holder lanes … (slice 3)" |

### Anti-bloat

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-AB-1 | "Current state is a document, not a log": a living summary "edited in place and versioned, separate from the activity stream" | 7.1; C1 | 2a | built and tested | `summary.update`; `TestSummaryCannotEmptyGoal`, `TestSummaryBehind`; R30. The open items, blocked-on and holder parts of the view come with 2c and slice 3 |
| B-AB-2 | "Reading a ticket's current state never requires reading its history" | 7.1, 10.3; C1, C4 | 2a, 2b | built and tested | `view=current` within 16 KB at 2,000 entries: `TestGoldenSizes2b` and 2a's `view_fit`; e2e/25-summary-first |
| B-AB-3 | Typed entries: "note; status; question, and its answer; decision; evidence; review finding; correction, which points at the entry it corrects; hand-off" | 7.2; A2 | 2a (decision: 2b) | built and tested | `TestCorrectionPointsAtItsTarget`, `TestSameKeyEvidenceSupersedes`, `TestNewerHandoffSupersedes`, `TestOnlyAddresseeAnswerCloses`. Decision entries come only from answers: `TestDecisionEntryRefusedFromEveryCaller`, `TestDecisionEntriesOnChain` |
| B-AB-4 | Filters such as "only the owner's decisions" or "only open questions" | 7.2; A2 | 2a | built and tested | `TestEntryListFilters` (type, state, author kind, confidence); e2e/28-entries |
| B-AB-5 | "A requested decision carries the question, the options, a recommendation and a default" | 8; A6, F9 | 2b | built and tested | `decision.raise`; `TestRaiserCannotWeakenKind`; e2e/35-decision-raise |
| B-AB-6 | "The answer is quoted verbatim, attributed to the human who gave it, dated, and never paraphrased by the system" | 8, I13; A6 | 2b | built and tested | `TestPhoneChangeUnblocksVerbatim`, `TestLintRefusesNeverRewrites`, `TestAuditVerifyCatchesEditedAnswer` (guards `decision_entry_verbatim`, `answer_audit`) |
| B-AB-7 | "A decision can be superseded only by a later decision, which is shown as such" | 8, I13; A6 | 2b | built and tested | `TestTwoAnswersOneSupersedes` (`supersede_once`), `TestSupersedeHumanBackedIsReversal`, `TestReclassifyTakesAnswerOutOfForce` |
| B-AB-8 | "Humans have a 'decisions waiting on me' queue" | 8, 9; C5 | 2b | built and tested | `TestWaitingOnMe`; `/decide`; e2e/32-decide-queue |
| B-AB-9 | "An entry can be marked superseded or resolved, and then collapses by default" | 7.3 | 2a | built and tested | `TestSupersededEntryCollapsesNamingItsSuperseder` (`collapse_why`) |
| B-AB-10 | "Open questions and review findings have a state, and each finding links to the change that resolved it or to the recorded reason it was declined" | 7.3; A2 | 2a | built and tested | `TestResolveNeedsLink`, `TestDeclineNeedsReason`, `TestOpenFindingsBlock` |
| B-AB-11 | "Checklists of open items. Agents tick them" | 7.4; A2 | 2c | planned | 2c plan, section 2 (`item.*`); `TestItemsAcrossTickets` |
| B-AB-12 | "…humans can see them across tickets ('everything blocked on me')" | 7.4; C5 | 2c | planned | 2c plan, sections 2 and 6: `owed.list`, Needs me |
| B-AB-13 | "Hand-off snapshot. One call returns everything an agent needs to resume a ticket, in a compact, bounded form": summary, open items, decisions, latest evidence, claims, links, last hand-off | 10.3; C1, F4 | 2d (claims: 3) | planned | Owner-sync, slice 2 split: "2d the hand-off snapshot". Today's `view=current` holds the 2a and 2b subset |
| B-AB-14 | "the last hand-off entry, a structured 'where I stopped, what is next'" | 7, 10.3; C1 | 2a (the entry); 2d (`handoff.write`) | built and tested | Hand-off entries with `stopped_at`, `next` and `work`: `TestNewerHandoffSupersedes`, `TestHandoffGuard`. `handoff.write` (with release) is 2d's (2a plan, ruling 12) |
| B-AB-15 | "An agent may stop at any moment … and be resumed hours later by a different session on a different machine" | 4.1, 10.3; A4 | 2d, 3 | planned | Acceptance S4 |
| B-AB-16 | "Visible staleness. Tickets and claims with no activity past a threshold are flagged" | 7.6; C4, C5 | 3 | planned | Only the 2c plan names it, in section 1's deferral ("Slice 3: … stale … in *Check*"). No plan builds C4's flag line or C5's badges. *Under-specified* |
| B-AB-17a | "Done and decided tickets collapse after a … age" | 7.6 | 1 | built and tested | Done and closed tickets leave the board after 7 days: `TestBoardHidesDoneAfter7Days` |
| B-AB-17b | …"a configurable age" | 7.6 | — | MISSING | The age is a constant (`BoardKeep` in `internal/ticket/board.go`). No plan adds the timing to the config |
| B-AB-18 | "…and are archived, but stay searchable" | 7.6; A10 (`ticket.archived`) | — | MISSING | Design 7.6 only (30 days). No plan builds the archive job or its search |
| B-AB-19 | Digests: "what changed since I last looked" | 7.7; C3 | 5 | planned | Slice 1 plan section 2 (read markers, `digest.get`); 2c plan section 1 ("since I last looked", reusing 2c's marker) |
| B-AB-20 | "a daily rollup per workspace built from summaries, not from the timeline" | 7.7; C3 | 5 | planned | Design 17 slice 5 ("digests"). No plan names the rollup itself |
| B-AB-21 | "For agents: a compact machine-readable digest at session start" | 7.7, 11; C3, F1 | 2d | planned | Owner-sync, slice 2 split: "2d … the session digest" |

### Claims of confidence and evidence hygiene

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-EV-1 | "A statement, finding … can be tagged verified, inferred or assumed, and can carry its evidence link" | 7.8, I19 | 2a | built and tested | On the summary's status and on every entry, findings included: `TestVerifiedNeedsEvidence` (`verified_evidence`); 2a plan, ruling 11 |
| B-EV-2 | …"or checklist item" | 7.8 | 2c | planned | 2c plan, section 2: `item.add` with confidence and evidence (I19) |
| B-EV-3 | "Redaction lint … runs on every text field … before it is stored … It rejects the write with a message that names the match and the fix; it never silently rewrites" | 7.9; D1, D2, D4 | 1 | built and tested | `TestLintRefusesAndStoresNothing` (`lint_hook`); every D1 rule's fixtures and near-misses (`internal/lint/fixtures_test.go`); the registry test that no string input escapes the lint |
| B-EV-4 | "A configurable lint": workspace rules and allow-lists | D3 | 4 | planned | Slice 1 plan section 2: "Slice 4: … workspace lint rules and allow-lists" |
| B-EV-5 | "…and every text attachment" | D5 | 4 | planned | Slice 1 plan, sections 2 and 3 |
| B-EV-6 | Token rules, `known-key-prefix` included | D1 | 1; 4 | planned | Every token rule is built except `known-key-prefix`, which slice 1 plan section 3 puts in slice 4 |

### Agent ergonomics

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-AG-1 | "a documented, versioned HTTP API (OpenAPI)" | 10.1; A2 | 1 | built and tested | `api/openapi.json` generated from the registry; `scripts/check-api-drift.sh`; `TestHumaStatusesMapToCodes` |
| B-AG-2a | "a CLI with JSON output" | 11; A11 | 1 | built and tested | `baton call OPERATION` with JSON and A11's exit codes; `TestCLIAndClientTablesAgree` (2b-fu). Every demo drives the agents through it |
| B-AG-2b | One CLI command per operation, generated from the registry | 11; A1 | 5 | planned | Slice 1 plan, section 7 |
| B-AG-3 | "an MCP server exposing the same operations" | 11; A11, C2 | 5 | planned | Slice 1 plan section 2; O1; R8 and R9. Deviation: floor and admin operations are not tools (design deviations; question 2) |
| B-AG-4 | "All three are thin layers over one service layer" | 1.1, 11 | 1; 5 (MCP parity test) | built and tested | One registry generates the HTTP routes and the CLI's operation table; `TestCLIAndClientTablesAgree`. The MCP parity test (design 11) comes with slice 5 |
| B-AG-5 | "An agent session claims a ticket with a time-to-live and renews it by heartbeat" | 4.1; A4 | 3 | planned | Slice 1 plan, section 2 |
| B-AG-6 | "An expired claim is released automatically and the release is recorded" | 4.1, I7 | 3 | planned | Slice 1 plan, section 2. Acceptance S3 |
| B-AG-7 | "Humans can break a claim" | 4.1; A2 | 3 | planned | Slice 1 plan, section 2 |
| B-AG-8 | "Every mutable object uses optimistic versioning: a stale write is refused, with the current version returned" | 4.3, I10; F6 | 1 (rows); 3 (claims) | built and tested | `TestUpdateWithoutVersionIs428` (`version_required`); guard `row_version`; the soak's "at most one success per ticket and version" |
| B-AG-9 | "Creates take idempotency keys" | 4.4, I11; A8, F7 | 1 | built and tested | `TestAgentCreateNeedsKey` (`key_required`); guards `idem_lookup`, `idem_hash` and `idem_replay`; `TestNoStoredSecret` |
| B-AG-10 | "list and search return summaries by default. Fields and size bounds are selectable, and full bodies come on request" | 10.1; C2 | 1, 2a (search: 5) | built and tested | `ticket.get` takes `fields=`, `max_chars=` and `full=true`. Rows are at most 360 bytes: `TestGoldenSizes`, `TestListsAtLimits` |
| B-AG-11 | Query "my claimed tickets" | A7 | 3 | planned | Slice 1 plan section 2: `claimed_by=me` |
| B-AG-12 | Query "tickets in state X with label Y" | A2 | 1 | built and tested | `TestTicketListFilters` |
| B-AG-13 | Query "blocked on a human" | A2 | 2c | planned | 2c plan section 2: `ticket.list` with `waiting_on=human` (slice 1 plan's `blocked_on=human`) |
| B-AG-14a | Query "changed since T", by sequence | A7 | 1 | built and tested | `changed_since_seq`: `TestEntryAppearsInChangedSinceScan` |
| B-AG-14b | …by time (A7's `changed_since=`) | A7 | — | MISSING | Not in the API. No plan builds it |
| B-AG-15 | "subscribe to a workspace or a ticket by long-poll" | 10.1; A9 | 1 | built and tested | `event.read` with `ticket=`; `TestLongPollCommitBetweenReadAndWait`, `TestFifthLongPollRateLimited`; R13 |
| B-AG-16 | "…or server-sent events" | A9 | 3 | planned | Slice 1 plan, section 2 |
| B-AG-17 | "outgoing webhooks are available" | 10.1 | 5 | planned | Slice 1 plan section 2; design 17 |
| B-AG-18 | "An inbound endpoint lets CI or a code host post events that update or unblock tickets" | 10.1; A5 | GitHub step; 5 | planned | Slice 1 plan section 2 (slice 5); O8 (GitHub's signed webhooks, before 2d); 2c plan, ruling 8. *Under-specified*: no plan says which step builds the inbound endpoint |
| B-AG-19 | "Errors are machine-readable and state the fix" | 10.1; B | 1 | built and tested | RFC 9457 problems with `code`, `fix` and `retryable`. Registry tests check that every code has a fix and every 403 carries `who_can` (slice 1 plan, section 4). `TestEverySchemaRefusalFits` |

### Attachments and evidence

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-AT-1 | Attach "screenshots, logs, test result files, measurement data and diffs, on a ticket or on an entry" | 2; A2, D5 | 4 | planned | Slice 1 plan section 2 (`attachment.*`); design 17 |
| B-AT-2 | "Images can be pasted in the UI" | 9 | 4 | planned | Design 17's slice 4 demo: "Paste a screenshot" |
| B-AT-3 | Metadata: "who, when, and free key/value fields such as build revision, environment or reproduction parameters" | 2; E2 | 4 | planned | Slice 1 plan, section 2 |
| B-AT-4 | "images display inline" | 9; D5 | 4 | planned | 2b plan, section 1: "Slice 4: … inline images" |
| B-AT-5 | "side-by-side and before/after comparison of two attachments" | 9 | 4 | planned | Design 17, slice 4: "comparison" |
| B-AT-6 | "Storage: local disk" | 12; G9 | 4 | planned | Attachments are slice 4's. Storage is named only in G9 |
| B-AT-7 | "…or S3-compatible object storage" | 12; G9 | — | MISSING | G9 only. No plan or slice row names it |
| B-AT-8 | "type and size validation and deduplication by hash" | D5, G9 | 4 | planned | Slice 4 has no plan. Only D5 and G9 give the detail. *Under-specified* |
| B-AT-9 | "Attachments are served, never executed" | G9, G10 | 4 | planned | As B-AT-8. *Under-specified* |
| B-AT-10 | "Thumbnails are generated" | D5 | 4 | planned | Design 17, slice 4: "Thumbnails" |

### Templates

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-TP-1 | "Workspace-level templates cover ticket types and entry types" | 5 | 4 | planned | Slice 1 plan section 2 (`template.*`); 2a plan section 1 (template sections in the summary, R30) |
| B-TP-2 | The typical templates: bug report; design brief; review verdict (READY or NOT-READY, counts, numbered findings with file and line); measurement (the pass rule registered before any run); hand-off; pull request body; decision request | 5, 7.10 | 4 (the verdict's `review.submit`: 3) | planned | Design 5 lists the seeds. 2a plan ruling 12 moves `review.submit` to slice 3 |
| B-TP-3 | "required and optional structured fields plus markdown sections" | 5 | 4 | planned | Design 17, slice 4 |
| B-TP-4 | "Templates are versioned, and creating from a template validates the required fields" | 5 | 4 | planned | Design 17, slice 4 |
| B-TP-5 | "Humans edit templates, and agents with permission can propose new versions" | 5, 6; A2 | 4 | planned | Follow-up plan, section 1: "Slice 4: template proposals" |

### Human interface

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-UI-1 | "a Kanban board per workspace. Columns can be dragged between, within the workflow rules" | 9; C5 | 1 | built and tested | e2e/04-drag (a refused drop returns the card; missing fields are asked for), e2e/08-human-only |
| B-UI-2 | "Swimlanes by assignee … or label" | 9; C5 | 1 | built and tested | `web/src/lib/lanes.ts` (guard `ui_lane_count_once`); e2e/17-lanes |
| B-UI-3 | Swimlanes "by … team" | 2 (teams are role labels); C5 (role lanes) | — | MISSING | Slice 1 built the assignee and label lanes only, and holder lanes are slice 3's (slice 1 plan, section 6). No plan builds role lanes |
| B-UI-4 | "Concurrency limits shown per column" | C5 | 1, 2a | built and tested | Column heads read "3/6"; e2e/31-wip. Polish finding F09 adds warning tones |
| B-UI-5 | Ticket view: "the current-state summary at the top, then decisions" | 9; C4 | 2a, 2b | built and tested | e2e/25-summary-first, e2e/36-decision-ticket |
| B-UI-6 | "…then … open items and waits" | C4 | 2c (decision waits: 2b) | planned | 2c plan section 6; e2e/50-ticket-blocks (planned) |
| B-UI-7 | "…then a filterable activity stream" | 9 | 2a | built and tested | e2e/28-entries (filter chips) |
| B-UI-8 | "…and an attachments gallery" | 9 | 4 | planned | Implied by slice 4's attachments. Design 9 names the gallery |
| B-UI-9 | "Views: saved views and filters" | 15 (named only) | — | MISSING | Design 15's last row names "saved views", but no section designs them and no plan builds them. Filters exist for entries (2a), Decide (2b) and lanes (1) |
| B-UI-10 | "a personal 'needs me' view: decisions requested, approvals, questions addressed to me" | 9; C5 | 2b (decisions); 2c | planned | 2c plan section 6 (Needs me as `/`, R63). The decisions part is built and tested in 2b (e2e/32-decide-queue) |
| B-UI-11 | "Notifications: in the UI" | 9; C5 | — | MISSING | C5 designs immediate notices (overdue, urgent, escalations, overrides, lost claims). No plan builds them. 2c's Needs me count covers only the count |
| B-UI-12 | "…and optionally by email or a chat webhook" | 9; C5, G10 | 5 | planned | Named once, in 2b plan section 1 ("Slice 5: … email and chat"). Design 17's slice 5 row omits it, and it needs G10's outbound client. *Under-specified* |
| B-UI-13 | "Feel: fast" | C5 | 1, 2a | built and tested | e2e/16-big-board (500 cards usable within 1.5 s); e2e/25 (2,000 entries usable within 1 s) |
| B-UI-14 | "keyboard-friendly" | C5 | 1, 2a, 2b | built and tested | e2e/05-keyboard, e2e/29-ticket-keys, e2e/39-decision-keys |
| B-UI-15 | "Dark theme by default, light theme available" | 9; C5 | 1 | built and tested | e2e/13-theme; e2e/15-contrast (axe, both themes) |
| B-UI-16 | "Works on a phone for reading and quick replies" | 9; C4, C5 | 1, 2a, 2b; polish | built and tested | e2e/06-phone, e2e/30-ticket-phone and e2e/33-decision-card at 390×844. The polish batch has phone fixes F06, F14, F15 and F36 |
| B-UI-17 | "Live updates when agents change things" | 9; C5 | 1, 2b | built and tested | e2e/07-live (within 2 s); e2e/37-decision-live |

### Operations

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-OP-1 | "Install: self-hosted with one command, either a container image with docker compose or a single binary" | 12; G3 | 5 | planned | Slice 1 plan section 2: "the compose file and the timed fresh install". Today the README builds from source with Go and Node |
| B-OP-2 | "SQLite by default, PostgreSQL supported" | 12; G16 | 1 | built and tested | Every database test runs on both engines (`BATON_REQUIRE_PG=1`); check-all at fbf7aa0 |
| B-OP-3 | "A basic install needs no external services" | 12 | 1 | built | SQLite by default. The quick start ran from a clean clone ([slice 1 results](slice-1-results.md), section 1) |
| B-OP-4 | "Backup: full export and import (JSON plus attachment files), as a documented single command, and tested" | 12; G8 | 5 | planned | Slice 1 plan section 2: "export and restore"; design 17 |
| B-OP-5 | "importers for a folder of markdown issue notes" | 14 | 5 | planned | Slice 1 plan section 2 (`import.apply`); design 17 |
| B-OP-6 | "…and for an existing hosted tracker's issues and comments" | 14, 19 (question 5) | 5 | planned | The owner's Phase 1 answer: the generic JSON importer first, then one adapter |
| B-OP-7 | "Each maps what it can and reports what it could not" | 14 | 5 | planned | Design 17, slice 5 ("importers") |
| B-OP-8 | "an immutable audit log" | I2; E7, G6 | 1 (G6's PostgreSQL role: 4) | built and tested | A hash chain plus triggers: `TestEventsAppendOnly` (`event_triggers`); `baton audit verify`. Anchors kept outside the database are in no plan (gap 21) |
| B-OP-9a | "rate limits per token": sign-in, enrolment, long-polls, enrolment requests | A13 | 1; 2b-fu | built and tested | `TestLoginBackOff`, `TestFifthLongPollRateLimited`; `TestRequestThrottle` (2b-fu) |
| B-OP-9b | …A13's buckets of requests and writes per credential and per principal | A13 | 3 | planned | Slice 1 plan section 2: "per-credential rate limits beyond login, enrolment and long-polls" |
| B-OP-10 | "an authorization check on every endpoint" | 6; A2 | 1 | built and tested | The server refuses to start unless every spec declares its credentials, access and scope. The generated wrong-credential test; `TestFloorSetOnlyGrows` (2b-fu) |
| B-OP-11 | "sanitised markdown" | G10 | 2a | built and tested | e2e/26-markdown (hostile fixtures); R38 |
| B-OP-12 | "CSRF protection" | 3; A3 | 1 | built and tested | `TestCookieWriteNeedsCSRFToken`, `TestCookieWriteNeedsSameOrigin` |
| B-OP-13 | "HTTPS behind a documented reverse proxy" | 12; G4 | 5 | planned | The README's security notes: "documented in slice 5". G4's two tested configurations are in no plan. *Under-specified* |
| B-OP-14 | "no telemetry and no outbound calls except the integrations a workspace turns on" | 12; G10 | 1 | built | True today because the server has no outbound code; e2e/14-csp checks that the UI makes no request off its origin. G10's one allow-listing client and the connection sink are in no plan. *Under-specified* |

**Non-goals** (time tracking, sprints and burndown charts, billing, a chat system, code hosting, CI): none is built or planned. The manual GitHub workflow (O2) checks Baton itself. The GitHub step links Baton to a code host and hosts no code.

### Phases, slices and how to work

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-PH-1 | Phase 0: score candidates "with evidence", including "the licence, the hosting cost, and the quality of the API for agents"; recommend; stop for the owner | — | Phase 0 | built | `docs/phase-0/build-or-adopt.md` and `scorecards.md`. The owner chose to build new |
| B-PH-2 | Phase 1: a design document covering the twelve listed topics and "at most five questions only the owner can answer" | 1 to 19 | Phase 1 | built | `docs/phase-1/design.md` and its appendix. A sixth question came later, from the spike, and was answered on 2026-10-12 |
| B-PH-3 | The design is "reviewed by an independent reviewer agent", the review folded; stop for the owner | — | Phase 1 | built | `docs/phase-1/review-log.md`; approved on 2026-10-09 |
| B-PH-4 | Phase 2 "in vertical slices" 1 to 5 | 17 | 1 to 5 | planned | Recorded reorders: the long-poll moved to slice 1 (R13); confidence tags to 2a; typed links to 2c; slice 2 split into 2a to 2d (owner-sync) |
| B-PH-5 | Each slice ships "automated tests at unit and API level, including one that fails without each behavioural change" | 1.2 | 1, 2a, 2b, 2b-fu | built and tested | `scripts/guard-check.sh`: "844 cases in 23 packages; every case as expected" at fbf7aa0, plus the UI's 70 cases ([follow-up results](slice-2b-followup-results.md), section 8) |
| B-PH-6 | Each slice ships "a short demo script" | 17 | 1, 2a, 2b, 2b-fu | built and tested | `demo/slice-1.sh`, `slice-2a.sh`, `slice-2b.sh` and `slice-2b-followup.sh`, each passing on both engines in check-all |
| B-PH-7 | Each slice ships "an update to the README" | 17 | each | built | The README reads "Status: slice 2b follow-up" |
| B-HW-1 | "State assumptions explicitly, and separate what you verified from what you inferred" | — | each | built | Each results file has a "Verified by running" and an "Inferred, not verified" section |
| B-HW-2 | "Never claim something works without having run it, and show the output" | — | each | built | Results files quote their commands and output (for example the follow-up results, sections 4 and 8) |
| B-HW-3 | Owner-only decisions "in a short list at the end of each phase, each with a recommendation" | 19 | each | built | Design 19; [owner-sync](owner-sync.md); each plan's "Rulings needed" |
| B-HW-4 | "Commit in small, single-purpose commits" | — | each | built | The `phase-2-build` history (512 commits) |
| B-HW-5 | `PROMPT.md` "is not committed to the repository and should stay untracked" | — | — | built | `git status --ignored` lists the brief and the addendum as ignored, and `git log --all -- PROMPT.md` is empty |

### Acceptance

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| B-AC-1 | "A scripted scenario passes end to end. One human and three agents work one workspace concurrently. Two of the agents are the same account on two different machines" | 16; G14 | acceptance (script: 5) | planned | Design 17, slice 5: "Acceptance script". The soak already runs one agent on two machines beside web sessions |
| B-AC-2 | S1: "two sessions race to claim the same ticket, and exactly one wins" | 16, I5; G14 | acceptance (needs 3) | planned | G14: 200 rounds per engine |
| B-AC-3 | S2: "the session on machine B cannot renew machine A's lease without a recorded takeover" | 16, I6; G14, F3 | acceptance (needs 3; its MCP part needs 5) | planned | G14 |
| B-AC-4 | S3: "an agent dies mid-work, and its claim expires and the expiry is recorded" | 16, I7; G14 | acceptance (needs 3) | planned | G14 |
| B-AC-5 | S4: "another session resumes the work from the hand-off snapshot alone" | 16; G14, F4 | acceptance (needs 2d, 3) | planned | G14. Its variant needs `ready_for=me` (gap 7) |
| B-AC-6 | S5: "an agent's attempt to record an owner decision is refused" | 16, I13, I14; G14 | 2b | built and tested | `TestAgentCannotRecordOwnerDecision`; `demo/slice-2b.sh` step 2 |
| B-AC-7 | S6: "the human records the decision in the UI, and the agents see it through the change feed" | 16; G14 | 2b (long-poll); 3 (SSE) | built and tested | e2e/37-decision-live; `demo/slice-2b.sh` step 3 (the long-poll returned within 0.01 s, the hashes as sent). G14's SSE client waits for slice 3 |
| B-AC-8a | S7: "a write containing an absolute local path is refused by the redaction lint", in text | 16, I12; D1 | 1 | built and tested | `TestLintRefusesAndStoresNothing`; the `home-path` and `abs-path` fixtures; `demo/slice-2b.sh` step 8 |
| B-AC-8b | …in an attachment (G14: a text file, a gzip log, a UTF-16 log) | D5; G14 | 4 | planned | Slice 1 plan, section 2 |
| B-AC-9 | S8: "a ticket with 200 activity entries still shows its current state on one screen" | 16, I20; C4, G14 | 2a, 2b; again after polish, 2c, 3 | built and tested | e2e/25-summary-first (200 entries, every field at its limit, two scripts, both themes, 1280×800); e2e/36-decision-ticket. Waits, items and links come in 2c (e2e/50); the lease line in 3 |
| B-AC-10 | "A fresh install from the README to a working board takes under ten minutes on a clean machine" | 16; G3 | acceptance (needs 5) | planned | Slice 1 plan section 2: "the timed fresh install" |
| B-AC-11 | "No product, company or repository name appears anywhere in the code, docs or seed data, apart from Baton's own" | 16; G15 | 1 (the tool) | built and tested | `tools/checknames` (`TestPlantedMatchesReported`). **The check is waived by the owner** (2026-10-10) and has never run against a list. The rule as the owner clarified it covers only the products and projects that led to Baton |

## 2. The addendum

| Id | Requirement | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| AD-1 | "Any actor (agent or human) can raise a decision request addressed to a human, a role, or another agent" | 8; A6 | 2b | built and tested | `decision.raise`; `TestAgentAsksAgentHumanRatifies`; e2e/35-decision-raise |
| AD-2 | The request carries "the question; 2 to 6 options, each with a short explanation and its trade-off; the requester's recommendation; a default, with what happens if nobody answers by a deadline" | 8; A6, C1 | 2b | built and tested | `TestDeadlineTooSoon`, `TestDefaultAppliedAsSystem`, `TestHumanOnlyEscalates` |
| AD-3 | "context and evidence: links" | 8 | 2b | built and tested | Evidence links on raise (2b plan, section 2); e2e/33-decision-card's details |
| AD-4 | "…attachments, screenshots, a comparison" | 8; D5 | 4 | planned | 2b plan section 1: "Slice 4: attachments as evidence, inline images" |
| AD-5 | "the tickets it blocks" | 8; A6 | 2b | built and tested | `blocks`, each a decision wait: `TestDecisionWaitBlocks` |
| AD-6 | The answer records "the chosen option, or a 'change' or 'other' answer with free text; comments; who answered … when" | 8; A6 | 2b | built and tested | `TestPhoneChangeUnblocksVerbatim`; answer rows hold the full identity and `config_version` (2b plan, section 3) |
| AD-7 | "A human's words are kept verbatim" | 8, I13 | 2b | built and tested | `TestLintRefusesNeverRewrites`; guard `decision_entry_verbatim`; insert-only triggers on `decision_answer` |
| AD-8 | "a 'decisions waiting on me' queue for each human and each agent" | 8; C5 | 2b | built and tested | Humans: `/decide`, e2e/32. Agents: `decision.list?waiting_on=me` (`TestWaitingOnMe`). Another agent's queue in the UI comes with slice 3's Agents strip |
| AD-9 | "one-click answers plus a comment box" | 9; C5 | 2b | built and tested | e2e/33-decision-card (the real 10 s undo, R47) |
| AD-10 | "image and evidence previews inline" | 9; C5 | 2b (evidence links); 4 (images) | planned | Images need slice 4 (2b plan, section 1) |
| AD-11 | "batching, so many small decisions can be answered in one sitting" | 8; A2 | 2b | built and tested | `TestBatchItemsAreCommands`; e2e/34-decision-batch; R45 |
| AD-12 | "filters by project and urgency" | 8; A2 | 2b | built and tested | `decision.list` with `workspace` and `urgency`; e2e/32-decide-queue |
| AD-13 | "mobile-friendly" | 9; C5 | 2b; polish | built and tested | The 390×844 runs of e2e/32 to e2e/39. Polish findings F02 and F25 |
| AD-14a | Agents get "API, CLI … tools to raise a decision, receive answers (by polling or the change feed), and block or unblock tickets on them" | 8, 11; A9 | 2b | built and tested | `TestCompactAnswerEventsVerbatim` (the answer in the compact event); `baton call decision.*` |
| AD-14b | …"and MCP tools" | 11; A11 | 5 | planned | 2b plan section 1; O1 |
| AD-15 | "an answered decision becomes a typed entry on every ticket it blocks" | 8; A6 | 2b | built and tested | `TestDecisionEntriesOnChain` |
| AD-16 | "an agent can ask another agent or a role, such as the coordinator, a reviewer, or the agent owning another project" | 8; A6 | 2b | built and tested | `TestAgentAsksAgentHumanRatifies` (the role's first valid answer wins). An agent of another project must be added as a member (A6) |
| AD-17 | "the answer is attributed to that agent's identity" | 8; A6 | 2b | built and tested | As AD-16; `demo/slice-2b.sh` step 4 |
| AD-18 | "an agent's answer can be marked as needing human ratification" | 8; A6 | 2b | built and tested | `TestAgentAsksAgentHumanRatifies`, `TestRatificationStands` |
| AD-19 | "humans can override any agent answer, and the override is recorded" | 8; A6 | 2b | built and tested | `TestOverrideCollapsesOld` (`override_entries`) |
| AD-20 | "per-workspace rules say which kinds of decision only a human may answer" | 8; A6 | 2b (visual editor: 2d) | built and tested | `TestAuthorityConfigValidation`, `TestRaiserCannotWeakenKind`. The visual authority editor is 2d's (2b plan, section 1) |
| AD-21 | "the API refuses an agent's answer to those, with a message saying who can answer" | 8; A6, F11 | 2b | built and tested | `TestHumanOnlyRefusedWithWhoCan` (a case per seed kind) |
| AD-22 | "Delegation … The final choice must then be recorded with its reasoning and links. The human sees it as a resolved delegation" | 8; A6, F19 | 2b | built and tested | `TestDelegateFinalNeedsReasoning`, `TestNotDelegable`; `demo/slice-2b.sh` step 5 |
| AD-23 | "Decisions can be superseded only by later decisions, never edited silently" | 8, I13 | 2b | built and tested | As B-AB-7; `TestAuditVerifyCatchesEditedAnswer` |
| AD-24 | "Decisions are searchable: 'what did we decide about X, and why'" | 8; F22 | 2b (substring); 5 (full text) | built and tested | `TestSearchFindsWhy`. Full-text search is slice 5's (2b plan, ruling 10) |
| AD-25 | Acceptance: "An agent raises a decision, and the human answers 'change' with a comment from a phone. The blocked ticket unblocks, and the agent sees the verbatim comment" | 16 (A1); G14 | 2b | built and tested | `TestPhoneChangeUnblocksVerbatim`; e2e/33 at 390×844; `demo/slice-2b.sh` step 3 |
| AD-26 | Acceptance: "An agent asks another agent; the answer is then ratified by a human" | 16 (A2); F18 | 2b | built and tested | `TestAgentAsksAgentHumanRatifies`; `demo/slice-2b.sh` step 4 |
| AD-27 | Acceptance: "An agent tries to answer a human-only decision, and the API refuses it" | 16 (A3) | 2b | built and tested | `TestHumanOnlyRefusedWithWhoCan`, also for a `technical` request addressed to a human; `demo/slice-2b.sh` step 2 |

## 3. The owner's later decisions

One row per owner decision in [owner-sync](owner-sync.md), its two tables and its "Owner's own decisions". The coordinator's rulings inside the plans (R32 to R65) are cited by plan, not listed.

| Id | Decision | Designed | Slice | Status | Evidence |
|---|---|---|---|---|---|
| OD-1 | Phase 0: build new; Apache-2.0; no language constraint | Phase 0 | — | built | `LICENSE`; Go and React (design 13) |
| OD-2 | The product-name rule as clarified: name none of the products or projects that led to Baton, and never restrict names in Baton's UI, API or data | 7.9; D3 | 1 | built and tested | No lint rule matches product or project names (D3); the names check scans the repository only, never Baton's data |
| OD-3 | Phase 1: a web session for human-only and admin actions (question 2) | 3, 6, I14 | 1 | built and tested | `TestFloorOpsRefuseTokens` (`floor_op`) |
| OD-4 | Phase 1: the seed authority table (question 3) | 8 | 2b | built and tested | `TestUpgradeFromSlice2aWorld` (PA and BASIC read the seed); `TestAuthorityConfigValidation` |
| OD-5 | Phase 1: one server per database for version 1 (question 4) | 1.3, I22; G2 | 1 | built and tested | `TestSecondServerRefused` (guard `instance_lock`) |
| OD-6 | Phase 1: the generic JSON importer first (question 5) | 14 | 5 | planned | Slice 1 plan, section 2 |
| OD-7 | O1: a compact core MCP profile under 14 KiB, other tool groups on demand | 11, 19 (question 6); A11, C2 | 5 | planned | Slice 1 plan, rulings R8 and R9 (measure; check `tools/list_changed`) |
| OD-8 | O2: no automatic CI; a GitHub workflow started only by hand | — | 2b-fu | built and tested | `.github/workflows/check-all.yml` (`workflow_dispatch` only; actionlint clean). It has not run on GitHub; the button appears once `main` holds it (R58) |
| OD-9 | O3: `main` moves forward to each confirmed slice | — | 2a, 2b | built | `main` is at 4bb1cfe (slice 2b confirmed). The follow-up comes next |
| OD-10 | O4: the demo upgrades in place, after a backup | — | 2a, 2b | built and tested | `TestUpgradeFromSlice1World`, `…Slice2aWorld`, `…Slice2bWorld`. The demo was upgraded for 2a and 2b; the follow-up's upgrade is pending |
| OD-11 | O5: formatting options in every markdown field (bold, italic, headings, lists, checklists, links, code, quotes), shortcuts, Write and Preview; text stored as typed | 19 | 2b-fu | built and tested | `web/src/ui/MarkdownEditor.tsx`; e2e/40-markdown-editor (stored bytes equal typed bytes), e2e/41-editor-fields; UI guard `ui_editor_insert_only` |
| OD-12 | O5 and O7: "formatting as one reusable editor component" (R52) | — | 2b-fu | built and tested | UI guard `ui_editor_reuse`: every `format: markdown` field renders the shared editor |
| OD-13 | O6 and R50: answering for another addressee is a workspace setting, on by default | 8 | 2b-fu | built and tested | `TestOthersMayAnswerSetting`; e2e/46-authority-r50 |
| OD-14 | O7 (1): approval requests: a new agent asks to be let in, and a human approves on a proper page or a phone card | 3 | 2b-fu | built and tested | `TestPendingGrantsNothing`, `TestApproveNeedsTheCode`; e2e/42-approve-request, e2e/43-approve-phishing (R53, R54) |
| OD-15 | O7 (2): proposals, where an agent prepares an admin change and a human approves exactly what it does | 6 | 2b-fu | built and tested | `TestProposalBodyMustMatch`, `TestProposalApprovalRunsAsHuman`; e2e/44-proposal-diff |
| OD-16 | O7 (3): provisioning grants, off by default, within limits a human sets | 6 | 2b-fu | built and tested | `TestGrantCeiling`, `TestGrantNeverAdmin`; e2e/45-grants |
| OD-17 | O7's leftovers: *Check* rows for grant uses and refused pickups; MCP tools for proposals and grants; template proposals | — | 2c; 5; 4 | planned | Follow-up plan, section 1 |
| OD-18 | O8: pull requests as typed links with live status | 10.1 | GitHub step | planned | Owner-sync, 2026-10-12. No plan file and no design section. *Under-specified* |
| OD-19 | O8: GitHub's signed webhooks; auto-linking when a branch or PR title names a ticket key; per-workflow rules (PR opened moves to in-review, merged moves to done); "never passes a human-only step" | 5, 10.1 | GitHub step | planned | As OD-18. *Under-specified*: inbound rules against required fields and guards (gap 12) |
| OD-20 | O8: the mirror, off by default per workspace: one-way, publishing title, goal, status, state and a link; closing closes; no entries, decisions or attachments; "a redaction in Baton removes the text from the issue"; nothing comes back | — | GitHub step; 4 (redaction) | planned | As OD-18. Redaction itself is slice 4's |
| OD-21 | O8: "The GitHub credential is stored encrypted, and Baton calls GitHub only when a workspace turns this on" | E5; G10 | GitHub step | planned | As OD-18. Neither E5's encrypted secrets nor G10's client exists yet |
| OD-22 | The owner's slice 1 feedback: fix the dropdown padding | — | 1 | built and tested | e2e/23-selects. The UI audit confirms it in all three engines |
| OD-23 | …improve the ticket descriptions | 7.1; R30 | 2b-fu (editor); polish (F04, F05) | planned | Audit findings F04 (notes as markdown on the top screen) and F05 (goal and notes when creating a ticket) |
| OD-24 | …add a workflow editor (R31: fixed state keys, `state_map` for occupied states) | 5 | 2d | planned | Owner-sync, slice 2 split; 2a plan section 1; 2c plan section 1 (`awaits_human` edits) |
| OD-25 | The polish batch: critic panels on ease of use, coherency, polish, workflows, phone and accessibility, at most 3 rounds | — | polish | planned | [UI audit](ui-polish-audit.md), "Method for the batch"; 40 findings triaged |
| OD-26 | The order: the follow-up confirmed; the demo upgraded; the coordinator enrols through a request the owner approves; the polish batch; then 2c | — | 2b-fu → polish → 2c | planned | 2c plan, the coordinator's sequence; owner-sync, 2026-10-12 |
| OD-27 | The 2c plan accepted (R60 to R65), including R61: the never-cut cap is settled at 2c's contract step, and rises to 14 KB if needed, logged in owner-sync | C1 | 2c | planned | 2c plan, coordinator rulings |
| OD-28 | Slice 2 split into 2a, 2b, 2c and 2d, each shipping and restarting the demo | 17 | 2a to 2d | built | 2a and 2b shipped and were confirmed |
| OD-29 | R30: ticket descriptions are the living summary, rendered as sanitised markdown | 7.1 | 2a | built and tested | `TestSummaryCannotEmptyGoal`; e2e/27-summary-edit |
| OD-30 | Slice 2b done and confirmed; R59's round (the soak corrected; `decision.amend` and `decision.record` name the human decisions in force) | 8; A6 | 2b | built and tested | [2b results](slice-2b-results.md), section 12: 12 of 12 soak runs |
| OD-31 | R14: budgets hold at the write limits | C2, I20 | 1 | built and tested | `TestGoldenSizes`, `TestListsAtLimits`, `TestFeedPageAtIdentityLimits` |
| OD-32 | R26: a schema refusal's backstop points to `GET /v1/openapi.json` | B, C2 | 1 | built and tested | `TestEverySchemaRefusalFits` |
| OD-33 | R27: a `last_admin` refusal names the workspaces that fit and counts the rest | C2 | 1 | built and tested | `TestLastAdminCannotLeave` and slice 1's follow-up (budgets-01) |
| OD-34 | R28: session and machine lists use summary rows | C2 | 1 | built and tested | `TestGoldenSizes` (identity) |
| OD-35 | R29: no "one live run per install id" rule | 3 | 1 | built and tested | `TestConcurrentSessionsOnOneMachine` |
| OD-36 | A CLI time-out exits 1 | A11 | 1 | built | `internal/cli/exit.go`; A11's table |
| OD-37 | The CLI and the Go client keep their own tables, pinned by a test | — | 2b-fu | built and tested | `TestCLIAndClientTablesAgree` (guards `cli_routed_only`, `client_routed_only`) |
| OD-38 | A page on another loopback name redirects to the public URL; the origin check stays as strict | G3 | 1 | built and tested | e2e/22-loopback |
| OD-39 | The private names check is waived | G15 | — | built | The waiver is recorded. Every check-all run reports "skipped: list not available" |
| OD-40 | Rulings R1 to R25 | — | 1 | built and tested | [Slice 1 plan](slice-1-plan.md) and [results](slice-1-results.md), sections 7, 9 and 11 |
| OD-41 | The Go module path stays the neutral `baton` | — | 1 | built | `go.mod` |
| OD-42 | Continue through the phases and keep a decisions list for the next sync | — | each | built | [owner-sync](owner-sync.md) |

## 4. Gaps

Each gap is a MISSING or under-specified requirement, with the slice recommended for it. "Planned" in a later slice that has no plan file is not counted as a gap on that ground alone. The first slice to plan it should still say so.

### MISSING from every plan

1. **OpenID Connect** (B-ID-14). It is optional in the brief, and the slice 1 plan says "later, unless cheap". *Recommended:* ask the owner whether to drop it. Otherwise plan it in slice 5, which needs G10's outbound client anyway.
2. **A configurable age for leaving the board, and archiving that stays searchable** (B-AB-17b, B-AB-18). The 7 days is a constant, and no plan builds the 30-day archive or `ticket.archived`. *Recommended:* slice 3, as a scheduled job beside the reaper, with the timings in the workspace config and read-only archived tickets (the importers' `import_read_only` flag). Slice 5's search then includes them.
3. **S3-compatible storage** (B-AT-7). *Recommended:* slice 4's plan names it, with G9's S3-compatible container in the tests. Slice 5's export and restore are the way to move between disk and S3.
4. **Swimlanes by team** (B-UI-3). The design maps teams to role labels. *Recommended:* slice 3, with the holder lanes: the live claim's acting role, or else the assignees' role labels.
5. **Saved views** (B-UI-9). The design only names them, so they need a design first: a per-person view in a workspace (filters, lanes, sort), its operations and its budget. *Recommended:* slice 3, where the board gains holder and role lanes and 2c's "waiting on" filter, so a view can save them.
6. **Notifications in the UI** (B-UI-11). C5's immediate notices are in no plan: overdue, urgent or due within 24 hours, escalations, overrides of my answers, my claims taken over or broken. *Recommended:* slice 3, since lost claims are among the triggers, building on 2c's Needs me count and live sections.

### Under-specified: placed, but thin or orphaned

7. **`ready_for=me`** (A7). The slice 1 plan put it in "slice 2", but 2a, 2b and 2c did not take it, and 2d's list does not name it. Its first two groups (parked work, unheld work) need claims. S4's variant and 2d's session digest both read it. *Recommended:* slice 3. 2d's digest should say its ready list is empty until then.
8. **Watchers** (B-CORE-4). They are one word in slice 5's list, with no operation, event or UI. C5 says watching puts a ticket in my "since I last looked" list and my rollup. *Recommended:* slice 5's plan designs `watch` operations with the digests that read them.
9. **Staleness flags** (B-AB-16). The 2c plan defers only *Check*'s stale rows to slice 3. *Recommended:* slice 3's plan builds C4's flags line and C5's badges (stale, unheld, stranded, idle holder, no substantive change) from design 7.6's thresholds.
10. **Email and chat notifications** (B-UI-12). Only the 2b plan names them, once. They need the outbound client, grouping (one message per 15 minutes per channel) and quiet hours. *Recommended:* slice 5, beside webhooks, sharing G10's client.
11. **The inbound endpoint and live link status** (B-AG-18, B-CORE-8). These are split between the GitHub step, which comes before 2d, and slice 5's inbound events (design 10.1). *Recommended:* the GitHub step builds the generic signed inbound endpoint and the adapter interface. Slice 5 adds the CI adapters and the webhooks.
12. **The GitHub step** (OD-18 to OD-21). Owner-sync describes it, but no plan or design section does. Open questions:
    - **Moving to in-review.** "PR opened moves to in-review" meets Basic's guards: `head_revision`, a `verification` table, and `requires_summary_edit`, which binds agents, and the integration is an agent principal.
    - **Moving to done.** "Merged moves to done" can only start from `approved`, which is human-only (design 5).
    - **Redaction.** The mirror's "a redaction removes the text from the issue" depends on slice 4's redaction.
    - **Credentials and outbound calls.** E5's encrypted secrets and G10's outbound client are not built.

    *Recommended:* write its plan with a short design addendum, and have it reviewed for security before it is built (section 7).
13. **HTTPS behind a reverse proxy** (B-OP-13). G4's two tested configurations, and its checks (a 20 MB upload, a 5-minute SSE stream, an MCP session across connections), are in no plan. O2 rules out automatic CI. *Recommended:* slice 5, run through the manual workflow.
14. **No outbound calls, enforced** (B-OP-14). This is true today only because nothing calls out. G10's allow-listing client and G10's connection sink are in no plan, and the GitHub step makes Baton's first outbound call. *Recommended:* the GitHub step builds the client. Slice 5's acceptance run uses the sink.
15. **The fresh install** (B-OP-1, B-AC-10). G3 times it "in CI on clean virtual machines", which O2's manual-only workflow does not provide. Release builds, checksums, the image and where the binaries are published are undefined, and no Dockerfile or compose file exists. *Recommended:* slice 5's plan adds a `workflow_dispatch` release job and a timed install on a fresh runner, plus a human-timed run on a clean machine per operating system.
16. **Attachment handling** (B-AT-8, B-AT-9). Type and size checks, deduplication, serving without executing, and the gallery live only in D5 and G9. *Recommended:* slice 4's plan names each, with tests.
17. **The launcher** (B-ID-3b). Only slice 1 plan section 3 implies it, through `baton run --launcher`. *Recommended:* slice 5's plan names it with `baton run`.
18. **"Changed since" by time** (B-AG-14b). *Recommended:* slice 3, with `claimed_by=me`. Or remove it from A7, since `changed_since_seq` covers the need without trusting an agent's clock.

### Design commitments in no plan (not brief bullets)

19. **A backup before migrating** (G5): `VACUUM INTO` before an SQLite migration, the last three kept, and a refusal below 1.2 times the free space. The owner's in-place upgrades (O4) rely on manual backups. *Recommended:* slice 3, with the restart work.
20. **Passkeys** for floor actions. The recommendation in design question 2 was "with the passkey check on for role owner"; the plans say "later". *Recommended:* an owner decision.
21. **Anchors kept outside the database** (`baton audit verify --anchors`, G6, risks table) and G6's PostgreSQL runtime role. The slice 1 plan puts the runtime role in slice 4; the anchors are in no plan. *Recommended:* slice 5, with the daily rollup that publishes the anchor.
22. **Operations views:** `baton stats`, the optional `/metrics` and the operator System page (G11, G12). *Recommended:* slice 5.
23. **S8's 214-entry variant** written over 5 days (G14). *Recommended:* slice 3, since time-based collapse and claims both bear on it.
24. **Keychain storage** for machine tokens (A3). Later hardening, as A3 says. No action.
25. **The follow-up's open findings F1 and F2** ([follow-up results](slice-2b-followup-results.md), section 6). F1: an anonymous write needs the server's origin, so `enrolment.request` from a loopback alias is refused. F2: an approved operation's own events do not name the proposal. Both await the coordinator's ruling before the follow-up is confirmed.

## 5. The acceptance run

The acceptance run is the scripted scenario of the brief and design 16. Its cast is `lead`; `impl-1` on box-a and box-b; `rev-1` on box-c; and `impl-2` for S4's variant. It runs on both engines, with G14 saying what each step checks. Design 17 puts the script in slice 5.

| Item | How it will be demonstrated | What must exist first | Today |
|---|---|---|---|
| The scenario: one human and three agents at once in one workspace, two agents one account on two machines | One script drives the cast concurrently through S1 to S8 and A1 to A3, with Playwright for `lead`'s UI steps, on SQLite and PostgreSQL, behind G10's connection sink | Slice 5's acceptance script, and every row below | The soak already runs the "one account, two machines" shape with web sessions (slice 1 results, section 4). The demos run each slice's facts one at a time |
| S1: two sessions race to claim one ticket, exactly one wins | 200 rounds per engine: one success, the rest `409 claim_held`, no 500. It passes with either the lock or the unique index off, and fails with both off | Slice 3: `claim.take`, the claim guards and their cases | Proven only by the spike (10,000 rounds per engine). Production code has no claim package yet |
| S2: box-b cannot renew box-a's lease without a recorded takeover | `not_holder`; a healthy holder's takeover gets `claim_held` unless forced. Once the holder is idle, the takeover event holds both identities, and the old holder gets `claim_lost` and a notice. A claim taken through MCP under `baton run` renews through the CLI | Slice 3 (takeover, idle limits, notices); slice 5 (`baton run`, `baton mcp`) for the last check | Not built |
| S3: an agent dies; its claim expires; the expiry is recorded | A checkpoint and a progress note, then `kill -9`. Past expiry, exactly one `claim.expired` at the logical time. The idle limits, the 8-hour stop, and a 20-minute server stop keeping live claims | Slice 3 (the reaper, runs, restarts); 2d (`handoff.write` checkpoints) | Not built |
| S4: another session resumes from the snapshot alone | A fresh session on another machine, with history reads blocked, completes a next step that depends on the chosen option's label. Variants: no checkpoint; and `impl-2` finding released work through `ready_for=me` | 2d (`snapshot.get`, `handoff.write`); slice 3 (claims, unheld work); `ready_for=me` (gap 7) | Not built. `view=current` holds the 2a and 2b parts |
| S5: an agent's attempt to record an owner decision is refused | An agent's `decision.record`, a `decision` entry and a personal token's answers get 403 with `who_can`, or `422 reserved_entry_type` | Only the script | Shown: `TestAgentCannotRecordOwnerDecision`; `demo/slice-2b.sh` step 2 |
| S6: the human decides in the UI; agents see it in the feed | Long-poll and SSE clients get byte-identical text and comment within 2 s | SSE (slice 3) for the second client | Shown for the long-poll: e2e/37-decision-live; `demo/slice-2b.sh` step 3 |
| S7: an absolute local path is refused, in text or an attachment | Every text field, a text attachment, a gzip log and a UTF-16 log each get `422 redaction_lint` with the rule and fix; nothing is stored | Slice 4 (attachments and their lint) | Shown for text: `TestLintRefusesAndStoresNothing` and the lint fixtures |
| S8: 200 entries, current state on one screen | Every top-screen field at its limit, with at least 10 open findings, questions, evidence keys and links: the whole block unscrolled at 1280×800 in both themes; the API view the same size at 2,000 entries | 2c's waits, items and links (e2e/50); slice 3's lease line; R61's budget decision; a re-run after the polish batch | Shown for the 2a and 2b blocks: e2e/25-summary-first, e2e/36-decision-ticket |
| A1: a phone "change" answer with a comment unblocks; the agent sees it verbatim | At 390×844 an undo cancels; then the send closes the wait, and the feed, the entry and the view hold the exact words | Only the script | Shown: `TestPhoneChangeUnblocksVerbatim`; e2e/33 with the real 10 s undo; `demo/slice-2b.sh` step 3 |
| A2: an agent asks an agent; a human ratifies | A `technical` request to role reviewer with ratification; `rev-1` answers; `lead` ratifies | Only the script | Shown: `TestAgentAsksAgentHumanRatifies`; `demo/slice-2b.sh` step 4 |
| A3: an agent answering a human-only decision is refused | `403 human_only_decision` with `who_can`, also for a mislabelled `technical` request to `lead`. Reclassification and "Correct my answer" | 2c ("Correct my answer") | Shown except the correction: `TestHumanOnlyRefusedWithWhoCan`; `demo/slice-2b.sh` steps 2 and 9 |
| UI (design 16): keyboard only; the ticket usable in 1 s at 2,000 entries | The keyboard answers a decision, approves a ticket and moves a card. C5's speed targets | Only the script | Shown: e2e/05, e2e/29, e2e/39; e2e/25 (1 s); e2e/16 (1.5 s) |
| A fresh install under ten minutes | G3's two paths. Binary: download, verify the checksum, `baton serve`, the setup link, the first operator, the Basic board. Compose: `docker compose up -d`, then the same. Each is timed until Playwright sees the board and `/readyz` returns 200, on a clean machine | Slice 5: release binaries with checksums, an image, a compose file, the README rewritten for them, and a timing method O2 allows (gap 15) | Not possible as specified: source build only. The quick start ran once from a clean clone on macOS arm64, untimed |
| The names check | `scripts/check-names --require-bundle --history` with the owner's list | The owner's list in an untracked `.private-names` | **Waived by the owner** (2026-10-10). The tool is built and tested, and every run prints "skipped: list not available" |
| No outbound connections (G10) | The scenario runs behind a sink that records every DNS query and TCP connection, and fails on any | G10's client and the sink (gap 14) | Not built |

## 6. Risks to the acceptance run

| Risk | Why it matters | Mitigation |
|---|---|---|
| Slice 3 is the largest unbuilt mechanism, and it has no plan | S1 to S4, the claim-based WIP limits, the Agents strip and SSE all wait on it. The spike proved the lock, claims, versions and session-ending race, but its claim code was not ported | Plan it next after 2c and 2d, porting the spike's `core/claims.go` with its tests, as slice 1 ported the rest |
| The never-cut budget runs out | 2c's waits bring the modelled never-cut set to about 12,200 of 12,288 bytes, leaving nothing for slice 3's claims (about 2,350 bytes). R61 may force raising C1's cap to 14 KB, a contract change | Settle it at 2c's contract step, as R61 says, before S8's API half is re-run |
| S8's one-screen layout regresses | C4's left column has 3.5 of 36 lines to spare. Polish F04 proposes notes as a full-width description of about 8 lines, and later blocks add waits, items, links and a lease line | Re-run e2e/25 and e2e/36 after the polish batch, and redo C4's arithmetic if F04 lands. Ask the critics about S8 by name |
| `ready_for=me` fell between plans | S4's variant and the session digest need it | Gap 7: place it in slice 3, and say so in 2d's plan |
| The fresh install cannot be timed as designed | No binaries, image or compose file exist. G3's CI timing meets O2's manual-only rule. Only macOS arm64 has been used | Gap 15. Time on a fresh Linux runner through the manual workflow, and by hand on a clean machine of each operating system |
| The names criterion cannot pass, only be waived | The third acceptance bullet will read "waived". The GitHub step will name GitHub in code and docs, which the clarified rule allows but the brief's literal wording does not | Report it as the owner's waiver and clarification (OD-2, OD-39), or ask the owner for the list before the run |
| The GitHub step opens the first outbound path | Without G10's client the "no outbound calls" requirement has no enforcement. Inbound rules may meet guards they cannot satisfy. The mirror's redaction depends on slice 4 | Gaps 12 and 14. A design addendum and a security review before building |
| The MCP core profile may not fit 14 KiB | The 13,974 bytes were measured with the spike's schemas. The registry now holds 83 operations, and whether clients act on `tools/list_changed` is unchecked (R9) | Measure the real core profile early in slice 5, before the agents' part of the script depends on MCP |
| The follow-up is not confirmed | Its review was cut off by the CPU hold, F1 and F2 await rulings, and 2c and the polish batch both build on it | Finish the review and confirmation first, as the agreed order says |
| Builds stop at usage limits and shared-machine holds | Two weekly limits and a timing hold have paused builds. Timings come from one shared laptop | Each stage commits as it goes. Slice 3's Linux load test needs a place to run without automatic CI |
| No allow-list until slice 4 | A lint false positive in the scenario's texts or logs has no audited way through | Slice 4's allow-lists come before the acceptance run. Until then, fixtures fix the rule |
| The brief's deviations must be accepted at the run | Floor and admin operations are not scriptable; identity is shared across workspaces; the launcher is recorded only when proven; redaction changes the log | The design lists them as deviations, and the owner approved the design. Restate them beside the results |

## 7. Workers this audit suggests

- **The UI/UX critics are already scheduled** in the polish batch, with six lenses and at most three rounds (OD-25). Ask them to measure S8's one-screen budget after F04, and the difference between notes checklists and 2c's items (R65).
- **A design pass for the brief's missing pieces**, before slices 3 and 5 are planned: saved views, in-UI notifications, archiving, team lanes, watchers, `ready_for=me` (gaps 1 to 9).
- **A security review of the GitHub step**, before it is built: the outbound client, signed inbound webhooks, the encrypted credential, the mirror and its redaction, and the integration principal against human-only guards (gaps 12 and 14).
- **An install and operations reviewer before slice 5**: the fresh install on clean machines, the release path under O2, the reverse-proxy configurations, and export and restore (gaps 13, 15, 19, 21).
- **An early draft of the acceptance script**, against today's API: S5 to S8 and A1 to A3 run as one scenario now, with S1 to S4 as pending steps, so gaps between slices show before slice 5.

## Coordinator assignments (2026-10-12, ruling R77)

Every gap above now has a slice. Each slice's plan designs its items; none waits for the acceptance run.

| Gap | Slice | Note |
|---|---|---|
| `ready_for=me` on `ticket.list` | **2d** | The same function as the digest's ready-for-me list (2d ruling 5), so S4's resume step has it before slice 3 |
| A configurable age for leaving the board | **2d** | A board setting in the workflow editor, 7 days by default |
| Swimlanes by team, saved views | **3** | Board features in slice 3's UI work, beside the live feed |
| Notifications in the UI | **3** | Built on slice 3's notices |
| The time-based form of "changed since" | **3** | With the feed and `changed_since_seq` |
| S3-compatible storage | **4** | Beside disk storage for attachments |
| OpenID Connect | **5** | Optional sign-in. It never replaces the human-only floor: an OIDC session is a web session |
| Archiving that stays searchable | **5** | With full-text search |
| Under-specified rows | The slice named in each row | Each slice's planner must make its rows concrete |

**Risks.**
- **F04 and the one-screen rule.** The polish batch's description block stays inside C4's line budget. The S8 test with 200 entries must stay green (ruling in the polish script).
- **The never-cut budget.** R61 settles it at 2c's contract step.
- **The MCP core profile at 83 operations.** O1 is the owner's decision. Slice 5 measures the core profile and keeps it under 14 KiB by choosing its tools, not by dropping groups.
- **The install timing.** O2 is the owner's decision: CI runs only by hand. Slice 5 adds a timed fresh-install script that the acceptance run executes locally, and the manual workflow can run the same script.
