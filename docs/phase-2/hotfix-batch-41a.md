# Hotfix batch 41a: arc plans' rules, guide and warnings

## 41a

Branch `hotfix-batch-41a`, from 740c6573 (candidate-40: the installed build, 40a and 40b). R408 part 1 (BAT-188, BAT-D98 B): the rules, the guide and the warnings for arc plans. The spec is the design lane's arc-step-tickets options, A and B and its "Warn or refuse" table, with its terminal pictures. Parts 2 (the arc page) and 3 (the Check line) are other lanes'.

### Premise (checked at 740c6573)

1. **session.start and the agent rules.** `SessionStartOut.AgentRules` (internal/api/connection.go:376-379) is a list by workspace, filled for an agent alone by `agentRules` (internal/identity/session.go:372-376, agentrules.go:19) within 8,192 bytes; the CLI prints it with `agentRulesText` (internal/cli/digest.go:226, session.go:299). The seed rules are 1,979 characters of the 2,000 (internal/workflow/config.go:101-119; options.md's 1,913 predates R407's kinds line), so the step line has 21 characters to spare.
2. **item.add's warnings.** `ItemAddOut.Warnings` (internal/api/item.go:91) and `ItemUpdateOut.Warnings` (item.go:147) carry `item_numbered` and `item_code_words` from `plainWarnings` (internal/item/plain.go:150), set at internal/item/handlers.go:168 (add) and :573-586 (update), on every item of every ticket, never refused. An agent check that may refuse goes through `ticket.AgentChecked` (internal/ticket/ask.go:232), which also records each code in `agent_check` for the Lint page; that page's reader counts any code it does not know as an ask (internal/workspace/agentchecks.go:52-59).
3. **The transition reply.** `TicketTransitionOut` already has a `warnings` list (internal/api/ticket.go:311-314, `unknown_mention`, R390; set at internal/ticket/transition.go:473). The brief's "it has no warnings list" is out of date: the new codes join that list. `TicketCreateOut` has one too (api/ticket.go:52-54); `TicketUpdateOut` has none (api/ticket.go:233-236), so it gains one.
4. **The agent checks switch.** `Config.AgentChecks`, warn or refuse (internal/workflow/config.go:80-84), read by `Config.AgentChecksRefuse` (config.go:122) and, per write, by `ticket.AgentChecksRefuse` (internal/ticket/ask.go:211).
5. **The CLI's ops help.** `baton ops NAME` prints the registry's Summary (internal/api/register.go) and each field's `doc` from the embedded OpenAPI description (internal/cli/ops.go:91-170). `baton call` prints the JSON answer whole and prints no warning lines of its own (internal/cli/call.go:236-246).
6. **Config's Agents card.** `AgentsForm` (web/src/pages/ConfigCards.tsx:991-1052) edits `agent_rules` in a MarkdownEditor, whose `footer` slot is a row inside the frame under the text (web/src/ui/MarkdownEditor.tsx:139). No API returns the seed rules. config.get's reply (internal/api/workspace.go:143-149) already carries one read-only default beside the config, `arc_workflow_effective`.
7. **Plan review.** The arc workflow's `plan-review` (internal/workflow/arcs.go:108) and `checking` both have the arcs approvers; plan review's approving edge leads into an active state (Building), Checking's into Done (workflow/approval.go:33-50).
8. **A step's place.** The arc page numbers the live steps, open and done, by position, leaving dropped ones out (web/src/lib/arcPage.ts:149-151). `ticket.StepTickets` (internal/ticket/arcfields.go:353) gives each step id's tickets in one read.

**Plan.** (1) `arc_guide` on session.start's answer, an agent's alone, from `workflow.ArcGuide`, outside the 2,000 characters; the CLI prints it under "How arcs work:". (2) The plain test, one example pair, `fields.position` and `state=all` in item.add's and ticket.create's help; the seed rules' step line says to open the tickets while shaping. (3) config.get's `agent_rules_default`, read only, beside `arc_workflow_effective`; the Agents card's "Use the default agent rules" in the editor's footer fills the field. (4) step_measure, done_when_pull_request and outside_tracker on an arc's step (item.add, item.update) and outside_tracker on a ticket's title (ticket.create, ticket.update). (5) plan_long, steps_alike and steps_without_tickets on an arc's move into plan review. (6) With agent checks at refuse, an agent's done_when_pull_request and outside_tracker are 422 refusals. (7) `baton step ticket`. (8) gen-api, the reference rows, the codes on each op.

**Verification standard.** Each behaviour has a test that is red without it; the brief's suites, whole, on both engines; the warnings' false positives counted on the seed and demo plans.

### Commits

| Commit | What |
|---|---|
| 7cb1cbde | The premise, above |
| 407c5e6f | Item 1: an agent's session.start answer carries `arc_guide`, how arcs work, beside its agent rules and outside their 2,000 characters; `baton session start` prints it under "How arcs work:" |
| a7efd7bb | Item 2: item.add's and ticket.create's help say the plain test, one example pair, `fields.position` and `state=all`; the seed rules' step line ends "open them while shaping" |
| 99da0a18 | Item 3: config.get's `agent_rules_default`, read only; the Agents and claims card's "Use the default agent rules" fills the field, to edit before saving |
| d5ca6b62 | Items 4 to 6: `step_measure`, `done_when_pull_request` and `outside_tracker` where an arc's step or a ticket's title is written; `plan_long`, `steps_alike` and `steps_without_tickets` on the move into plan review; an agent's `done_when_pull_request` and `outside_tracker` refused where agent checks say refuse |
| 49647f3c | Item 7: `baton step ticket ARC STEP --title T [--goal G] [--type X]` |
| de8f1304 | Item 6's agent test: item.add, item.update and ticket.update refused for an agent at refuse, and nothing stored |
| 7bc56686 | Item 8: `baton call` prints a success's warnings on standard error; the ops' help, the agent checks' doc, the Agents card's checks text and the reference rows name the new codes |
| d6cf6000 | e2e 143's capture of the Agents card runs under `BATON_SCREENS`, as the other captures do |
| c507ba46 | `TestGoldenSizes` counts session.start's `arc_guide` outside its acknowledgement, as it counts the agent rules, and holds it within 1 KB (it is 593 bytes) |
| 4746252c | e2e 143's edit of the default rules drops their first line and adds one: the default rules are 1,985 characters, so adding a line alone went over 2,000 and Save stayed disabled |

### Rulings (coordinator, this batch)

- **`baton step ticket` does not say "it starts once the plan is approved".** The command line has no server fact for where the arc stands against its approval: which arc states come before it is the workflow's, and the command would guess. `arc_guide` says it to every agent at session start ("they start once the plan is approved"). The command prints `made PA-N from PA-3's step 2 “…”, parent PA-3`.
- **`steps_without_tickets` is one concept in two places.** It names this batch's warning on the move into plan review and 41c's Check source; both count an arc's live steps with no ticket made from them, so they share the code name on purpose.
- **Accepted as recorded:**
  - An agent's 422 refusal writes nothing to `agent_check`: nothing is stored. The batch's new codes (`step_measure`, `done_when_pull_request`, `outside_tracker`, `plan_long`, `steps_alike`, `steps_without_tickets`) do not reach `agent_check` yet, warned or refused, since only `ticket.AgentChecked` records there; the Lint page counting them is a follow-up (corrected at the fold, N5).
  - Where the workspace's first state needs a goal and `--goal` is not given, `baton step ticket` sends the step's text as the goal and says so on standard error ("the step's text is PA-N's goal. Fix: pass --goal to give its own").
  - The seed rules' step line gains "; open them while shaping" (1,985 characters of the 2,000); to fit it, the claim line drops "for the next agent". Superseded at the fold: 1,483 characters, see Fold, S1.

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l .` | ok; vet silent; gofmt lists nothing (`logs/static-stage.log`); after c507ba46, `go vet ./internal/identity` and `gofmt -l .` again clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | no change to api/ or web/src/api; no drift, 186 operations |
| `go test -count=1 -timeout 45m`, each package whole, both engines in one run (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | item 264.5 s, ticket 1,396.6 s, workflow 0.8 s, workspace 407.0 s, api 9.8 s, app 621.6 s, cli 197.7 s: ok. identity: `TestGoldenSizes` red (below), then ok in 1,397.8 s at c507ba46. tools/namescan: red on 40a's `lean_on` (below). (`logs/go-summary.log`, `logs/go-*.log`) |
| `scripts/guard-check.sh ./internal/item ./internal/ticket`, under with-postgres | 289 cases in 2 packages, every case as expected; item 103 and ticket 520 tests pass with no guard off. `arc_step_checks`, `arc_plan_checks` and `arc_step_refuse` each turn `TestArcPlanChecks` red on both engines, and `arc_step_checks` turns `TestStepWarningsRule` red (`logs/guard.log`) |
| Typecheck, tsconfig.json and tsconfig.node.json | clean, before and after 4746252c |
| Vitest, whole, `--maxWorkers=2` | 194 files, 1,747 tests passed (`logs/vitest.log`) |
| `npm run build`; `go build` | ok; `baton version` gives commit d6cf6000, with the record and size_test.go modified; web/dist/.keep kept |
| e2e on that binary: 143, 12, 204, 212 and 174, desktop and phone, SQLite, one worker, `BATON_SCREENS` set | 26 passed, 2 failed: 143's new test on both projects, Save disabled over 2,000 characters (`red-e2e-143-over-limit.log`). After 4746252c, 143 whole: 6 passed (`logs/e2e-143.log`) |

**Red in the checks, and what was done:**

- **identity `TestGoldenSizes`** (`red-identity-sizes.log`): "session.start: a 1535-byte acknowledgement, over 1024", on both engines. The test took the digest and the agent rules out of session.start's measure, but not the new `arc_guide`. c507ba46 takes it out the same way and holds it within 1 KB.
- **e2e 143's new test**: the default rules are 1,985 characters, and the test added a line to all of them, so the field went over 2,000 and Save waited, as the card means it to. 4746252c drops the first line before adding one.
- **tools/namescan `TestAllowlistCoversTextFields`**: "Card.lean_on" and "TicketRow.lean_on", 40a's field in the base (740c6573), are neither mapped nor listed as never stored. candidate-40's check fixes it at 34edacfa (two allowlist lines), so 41a leaves it alone. 41a's own new text fields are not listed: the allowlist covers them.

**143's new test on the build at 740c6573** (`red-e2e-143.log`, its UI served by it): red at `expect(before.agent_rules_default).toContain(...)`, with the field undefined.

### False positives (`false-positives.log`)

- **The seed** (internal/seed/data.go): no arc in it has plan steps, so there is nothing to count.
- **The e2e arcs** (web/e2e/support/arcs.ts): 9 steps, 6 with text alone and 3 with a Done when. `step_measure`, `done_when_pull_request` and `outside_tracker` flag none of them. The plan warnings cannot fire there: its plans hold 1 to 3 steps, and their Done whens are unalike.
- **The design's two plans** (`TestStepWarningsRule`): the outcome plan's 6 steps, none flagged. Today's 12 pull-request steps: `step_measure` 3 and `done_when_pull_request` 12, all true positives.

### Red runs

- **Item 1** (`red-item1.log`): `TestSessionStartAgentRules`, session.start's `arc_guide` was "", and `TestSessionStartPrintsAgentRules`, no "How arcs work:" after the agent rules.
- **Item 2** (`red-item2.log`): `TestPlanStepHelp`, 10 missing sentences across item.add's and ticket.create's help; `TestSeedRulesOpenWhileShaping`, no "open them while shaping".
- **Item 3**: `red-item3-go.log`, `TestConfigGetAgentRulesDefault` with `agent_rules_default` ""; `red-item3-web.log`, ConfigCards.test.tsx found no `agent-rules-default` button.
- **Items 4 to 6** (`red-item4-6.log`): `TestArcPlanChecks`, no warning on an arc's pull-request step, on item.update's Done when naming an issue, or on the move into plan review.
- **Item 6, agents** (`red-item6-agent.log`), two mutants: item's step refusal skipped, item.add answered 201 with the warning; ticket.update's title refusal off, 200 with the warning. Restored: ok.
- **Item 7** (`red-item7.log`), two mutants: no goal fallback, 422 `required_fields_missing`; places counting dropped steps, step 2 named the dropped step. Restored: ok.
- **Item 8**: `red-item8-call.log`, `TestCallPrintsWarnings` with no `printWarnings`, standard error empty; `red-item8-web.log`, the Agents card's checks text as before, 1 of 30 failed.

### Tests added or changed

| Test | Grade | Red |
|---|---|---|
| `TestSessionStartAgentRules` (identity): an agent's session.start carries `arc_guide` | keep | red-item1.log |
| `TestSessionStartPrintsAgentRules` (cli): "How arcs work:" follows the agent rules | keep | red-item1.log |
| `TestPlanStepHelp` (api): the plain test, the example pair, `fields.position` and `state=all` in both ops' help | keep | red-item2.log |
| `TestSeedRulesOpenWhileShaping` (workflow) | keep | red-item2.log |
| `TestConfigGetAgentRulesDefault` (workspace): the seed rules beside a workspace's own | keep | red-item3-go.log |
| ConfigCards.test.tsx, Use the default agent rules fills the field unsaved; a member has no button | keep | red-item3-web.log |
| `TestArcPlanChecks` (ticket): the step, title and plan warnings where written; guards `arc_step_checks`, `arc_plan_checks`, `arc_step_refuse` | keep | red-item4-6.log; the guard check |
| `TestStepWarningsRule` (ticket): the rule on the design's two plans | keep | the guard check (`arc_step_checks`) |
| `TestAgentStepRefused` (ticket): an agent's step and title refused at refuse, nothing stored; `step_measure` stays a warning | keep | red-item6-agent.log |
| `TestStepTicket` (cli): by place and by id, once; a place past the plan and a dropped step refused; the goal fallback and `--goal` | keep | red-item7.log |
| `TestCallPrintsWarnings` (cli) | keep | red-item8-call.log |
| ConfigCards.test.tsx, the checks text names the new codes | keep (changed) | red-item8-web.log |
| problem_test.go's code count, 109 to 111 | keep (a count) | none: it pins the list |
| e2e 143, an admin fills the agent rules with the default ones, edits them and saves | keep | red-e2e-143.log (the build at 740c6573) |
| `TestGoldenSizes` (identity), session.start's `arc_guide` measured on its own | keep (changed) | red-identity-sizes.log |

### Pictures

In `shots/`, with INDEX.md. Graphite dark; each change has a magenta outline and a label.

- **An agent's terminal** (`term-41a.png`). Real output of this branch's server and command line, run in the cli test harness on SQLite, for plan-1, a coordinator agent in PA. It shows:
  - `baton session start --json=false`, with "How arcs work:" after the agent rules (outlined);
  - `baton call item.add` of step 4, "Cache each balance for 30 seconds", whose Done when starts "Its pull request is merged and", with `step_measure` and `done_when_pull_request` on standard error;
  - `baton call ticket.transition` into plan review, with 12 steps, and `plan_long`, `steps_alike` and `steps_without_tickets`;
  - `baton step ticket PA-1 4 --title "Cache gift card balances" --json=false`, answering `made PA-2 from PA-1's step 4 “Cache each balance for 30 seconds”, parent PA-1`.

  The token line shows the configuration folder as ~/.config/baton, in place of the test's temporary folder.
- **The lead's Config, Agents and claims card, editing, in a workspace with no rules of its own** (`pair-cfg-1280`, `pair-cfg-390`). Today is a build at 740c6573; Built is this branch.
  - Built adds "Use the default agent rules" in the editor's footer, with its line "Fills in the rules new workspaces start with, how arcs work among them; you can edit them before you save." (New).
  - The agent checks line names the arc step and tracker warnings (Changed).
  - At 390 the button's line wraps under it.

### Self-attack, settled

- **The arc guide pushing session.start past its budget.** It is measured on its own (593 bytes, within 1 KB), and the rest of the answer still fits 1 KB.
- **A warning that fires on good plans.** The counts above find none on the e2e arcs or the design's outcome plan; the seed has no plan steps.
- **The default rules leaving no room.** Before the fold they ran to 1,985 characters, so an admin who filled them in could add 15 before Save waited, and 143 edited within the limit. Settled at the fold: they run to 1,483 characters, leaving 517 free (Fold, S1).

## Fold (review 41a round 1: S1, S2 and the nits)

Commits: ecc206e0 (S1, N6), 10ee844e (S2), de38d3d8 (N1 to N3), and this record with N5's correction.

### S1: the default agent rules leave room

- The default agent rules run to 1,483 of 2,000 characters, so 517 are free; the ruling's floor is 500 (at most 1,500 used). The fold's check put back "with callouts where they help" on the mock-up line (BAT-148's ruling placed it in the seed rules and in ticket.update's `fields` text), pinned by `TestSeedRulesMockup`. The other trimmed phrases reach an agent where it writes: "the page numbers the steps" and "file names, flags, code and approach" in item.add's help and the step fields' docs, the question's one line in decision.create's. `TestSeedRulesRoom` holds `n <= AgentRulesMax-500`.
- Settling a finished step with its evidence and moving a rewritten plan's tickets moved into the arc guide (`workflow.ArcGuide`), which every agent reads at session start. They are how Baton works, not a workspace's choice. The guide's evidence sentence joined the settle line, and the guide runs to 820 of its 1,024 bytes.
- The rest is trimmed from seedtrim3.py's drafts, keeping every rule:
  - the decision's question and context lines are one line, as are the recommendation and the kind;
  - the options line, the plan-step line and the mock-up line are shorter;
  - "The arc page shows each step's state" is gone: it describes the page, not a rule.
- "open them while shaping", which had no plural noun, reads "Open each step's tickets while shaping."
- Pins:
  - TestSeedRulesSettleSteps's settle and rewrite phrases moved to TestArcGuide (11 phrases);
  - its `fields.from_item` and arc-as-parent phrases, with TestSeedRulesOpenWhileShaping, are TestSeedRulesStepTickets;
  - e2e 143 pins the new sentence, and its edit is a plain add again.
- Workspaces created earlier keep their stored rules. Only the default changes: new workspaces, and `config.get`'s `agent_rules_default`, which the Config button fills in.
- N6: TestGoldenSizes caps `arc_guide` with its own `arcGuideBudget`. The API reference's `session.start` row and the field's doc give the 1,024-byte cap.

### S2: refused at the server

- `ticket.create` with `fields.from_item` (so `baton step ticket` too):
  - a done or dropped step is refused `422 invalid_reference` on `fields.from_item`, with the fix "Reopen the step first: item.update (PATCH /v1/tickets/PA-N/items/ID) with state open. Or name an open step of PA-N.";
  - a step of an arc in a done or closed state (Done, Dropped) is refused `422 ticket_closed`, as `item.add` is: "PA-N is done, a done state: a closed arc's steps take no new ticket."
- `ticket.update`'s `from_item` move: a step of a done or dropped arc is refused `422 ticket_closed`. Its refusal of a done or dropped step, already there, adds "Or reopen the step first: item.update with state open."
- `ticket_closed` joins both operations' errors (gen-api). Guards `from_item_open` and `from_item_arc_closed`, with 4 guard cases.

### Nits

- N1: run again, `baton step ticket` prints "already made PA-N from …" when the answer is replayed.
- N2: the type is in the idempotency key (the hash takes it, length-prefixed), so another `--type` makes a ticket of its own. The help, README and API reference say a rerun by the same agent within 7 days, with the same title, goal and type, makes no second ticket. A key made before this fold differs, so a rerun across the upgrade makes one more ticket.
- N3: under `--json`, `baton call` and `baton step ticket` leave warnings to the answer; as text, they still print them on standard error. The step's-text-as-goal notice stays on standard error: it is the command's own, not a server warning.
- N4, accepted: the field docs, the generated schema and the API reference name Jira's and Linear's address forms; the guide names no product.
- N5, corrected: the Rulings line above said the Lint page counts the warnings agents were given. The batch's new codes do not reach `agent_check`, and the Lint page counting them is a follow-up.
- N7, accepted: the pictures stand as recorded. Since the arc mechanics live in the arc guide, the Config button's line reads "Fills in the rules new workspaces start with; you can edit them before you save." (the fold's check; the design's own line also said "how arcs work among them").

### For the candidate-41 merge (S3, not in this fold)

- S3(b), ruled: where the first state needs a goal, both paths fill it from the step the same way 41a does (the step's text as the goal), so 41b's `item.make_tickets` does not refuse those tickets `required_fields_missing`.
- S3(d): this fold's refusals live in `fromItemCheck`, which `ticket.create`'s Load runs. Whether 41b's `make_tickets` reaches them through `create.Apply`, or keeps its own open-step and closed-arc checks, is for the merge lane to confirm.

### Red runs and mutant

- `red-fold-s1.log`: TestSeedRulesRoom (1,985 characters, over 1,500), TestSeedRulesStepTickets (the new sentence), TestArcGuide (4 moved phrases).
- `red-fold-s2.log`, both engines: ticket.create from a done step 201, and from a done arc's step 201. `red-fold-s2-cli.log`: TestStepTicket's done step exits 0.
- `red-fold-nits.log`: TestCallPrintsWarnings (warnings on standard error under `--json`), TestStepTicket ("made PA-2" on a rerun; another `--type` refused `422 idempotency_key_reused`; a warning on standard error under `--json`).
- Mutant (`logs/fold-mutant-s2.log`): `arcClosed` refusing only the done category lets a dropped arc through; TestFromItemArcClosed is red on both engines. The restore was checked with `cmp`.
- The fold's check's mutant (`candidate-work/review41/a/fold/mut1.log`): `fromItemCheck` asking about the step's state before the arc's survived, so a done step of a closed arc was told to reopen the step. TestFromItemArcClosed now also makes a ticket from a done step of the closed arc and wants `ticket_closed`: red on both engines against the mutant (`mut1-red.log`), green restored (`mut1-green.log`, `cmp` against HEAD).

### Tests

| Test | Grade | Red run |
|---|---|---|
| TestSeedRulesRoom (workflow) | keep | red-fold-s1.log |
| TestSeedRulesStepTickets (workflow) | keep; merges SettleSteps' step phrases and OpenWhileShaping | red-fold-s1.log |
| TestArcGuide (workflow), 4 more phrases | keep | red-fold-s1.log |
| TestFromItemStepClosed (ticket) | keep | red-fold-s2.log |
| TestFromItemArcClosed (ticket) | keep | red-fold-s2.log, mutant |
| TestStepTicket (cli): done step, rerun, `--type`, JSON warnings | keep | red-fold-s2-cli.log, red-fold-nits.log |
| TestCallPrintsWarnings (cli), both modes | keep | red-fold-nits.log |
| TestSeedRulesMockup (workflow), the fold's check | keep | candidate-work/review41/a/fold/red-s1-mockup.log |
| ConfigCards Vitest, the button's line, the fold's check | keep | candidate-work/review41/a/fold/red-hint.log |

### Picture

- `hotfix-85-work/shots/term-fold.png`: an agent's terminal, `baton session start`, Today (24295fd4) beside Built (the fold). See that folder's INDEX.md.

### Checks

- Static, at de38d3d8: `go build ./...`; `go vet ./...` clean; `gofmt -l .` lists nothing; `scripts/check-api-drift.sh` "API drift: none" (186 operations).
- Go, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 40m -p 4`), at de38d3d8 (`logs/fold-go.log`): internal/item, ticket, workflow, workspace, identity, api, app and cli all `ok`.
- Guard check, `scripts/guard-check.sh ./internal/item ./internal/ticket` on both engines, at 0e769f8d: "293 cases in 2 packages; every case as expected" (`logs/fold-guard.log`). A first run was stopped by a quiet window and rerun whole.
- Web, at 0e769f8d: typecheck clean; Vitest 194 files, 1,747 tests passed.
- Playwright, 143, 12 and 204, desktop and phone, SQLite, one worker, on a binary built at 0e769f8d: 24 passed (`logs/fold-e2e.log`).
- Logs are in `hotfix-85-work/logs/fold-*`.

## Install

Installed with hotfix-batches 41a, 41b, 41c and 41d (candidate-41) as 3c51a1b8 at 2026-11-15 03:27. The full check passed at 14097541, in candidate-41 runs 1 to 4: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,242 cases), 1,323 browser tests on SQLite and 1,323 on PostgreSQL, the screens (228), every demo on both engines, the soak on each engine and the names check. One test needed fixing: the names scan's allowlist lacked item.make_tickets' key, which is stored as the idempotency row's target and each made ticket's parent (14097541). Three failures from the busy machine each passed alone: the panic-after-cancel count on PostgreSQL (10 of 10 with the race detector), one guard case (the redaction plan's occurrence needs, on PostgreSQL), and e2e 158's widest-bar test on WebKit (14 of 14).

It was rehearsed on a copy of live data (no migration, events unchanged, audit ok, ready) and installed with a stopped backup.
