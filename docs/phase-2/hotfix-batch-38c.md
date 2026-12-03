# Hotfix batch 38c: a decision kind goes to the people who decide it

BAT-184, ruling R406 part 3 as R407 settles it (Goes to alone; Weighs in comes with sharing). Product-wide: it works the same on any operator's server. The design round's Config picture (design-work: decision-audience, cfg-3) is the layout spec; Goes to is drawn in its place and Weighs in is left out.

## 38c

### Premise (at 72860666)

- A decision kind's config is `workflow.DecisionKind` (`internal/workflow/config.go:167-201`): name, answerable_by, roles, delegable, auto_default, min_deadline, ratification, ratification_blocks, ratified_by, ratification_stands_after. It names no one a raise of the kind asks.
- Raise reads whom it asks with `addresseesOf` (`internal/decision/raise.go:111`), checks each with `checkAddressee` (`raise.go:141`: a member who can write, a role a writer holds, any_human with a human), computes the effective authority over the list (`effective`, `internal/decision/authority.go:128`) and refuses an addressee who may not answer the kind with `addresseeMayNot` (`raise.go:186`, called at `raise.go:592`; the predicate is `addresseeMay`, `authority.go:551`). The cap is 10 (`internal/api/decision.go:295`, maxItems). Amend checks the same at `internal/decision/lifecycle.go:486` and reclassify at `lifecycle.go:967`; reclassify's reply has no warnings (`api/decision.go:670`).
- The raise reply's warnings never refuse (`api/decision.go:352`); context_missing (`internal/decision/contextmissing.go`) is the model of a warning code declared in the decision package and sent after the fitted reply.
- config.change, config.validate and a proposal of config.change share one check path, `checkConfig` (`internal/workspace/config.go:56-87`), which ends with the authority checks (`internal/workspace/authority.go:76`, `workflow.AuthorityProblems`, `internal/workflow/authority.go:232`). The workspace package does not import the decision package; the decision package registers its parts into lower packages from its Module's Provide (`internal/decision/decision.go:51-60`, as `ticket.UseDecisions`).
- The human-only floor (`internal/workflow/floor.go`, R398) reads who may answer a kind; Goes to never widens that, since each entry must already be able to answer, so it lowers no floor. A proposal of config.change runs the same `checkConfig` (`internal/workspace/config.go:114`).
- The web's Decisions card is `DecisionsForm` (`web/src/pages/ConfigCards.tsx:1080`): a kind's row has Who answers, Agents with the role, People with the role, Earliest deadline, Ratification and Delegable; problems reach the row by `decision_kinds[i]` (`web/src/lib/configCards.ts:420`).
- New workspaces' agent rules are `workflow.SeedAgentRules` (`internal/workflow/config.go:105-116`), 1,913 of `AgentRulesMax` 2,000 characters, checked by `internal/workflow/seedrules_test.go`.

### Plan

- `DecisionKind.GoesTo` (`goes_to`): at most 10 handles and role:<label> entries, unique, in the addressees' pattern; any_human matches the pattern, and config.change refuses it: "Goes to names people and roles; any_human is not one."
- The decision package's `GoesToProblems` is the check config.change makes of each kind's goes_to, registered into the workspace package (`workspace.UseGoesToCheck`) by internal/app's workflowHooks, as workspace's other config.change hooks are (decision may not import workspace), and run from `checkConfig`: an entry must be a member who can write, or a role a writer holds, and must answer the kind under `addresseeMay`, the predicate raise's `addresseeMayNot` uses, with the words it uses. Every entry is checked on every save.
- Raise adds the kind's goes_to entries after the request's own, in turn, skipping one already asked, the raiser, one past the cap of 10, one that no longer reaches anyone or may not answer, and one that would leave anyone already asked unable to answer: an entry joins only when, under the authority the request would have with it, it may answer (`addresseeMay`) and everyone the list asks so far who could answer still can (the member addressed, or a holder of the role addressed, as a person the kind admits or an agent that could answer as addressed). A person makes the request human-only, so an agent's request to an agent that may answer it gets no person, while a request to a person gets the goes_to people; every addressee of the list it ends with may answer, so the fill never makes a raise refused. A request to any_human, which asks every person, gets none. A new warning, goes_to_added on addressees, names who was added. Amend (when the kind or whom it asks changes) and reclassify (in place, or the successor of an answered decision) do the same; reclassify's reply gains warnings, and decision.reclassified carries the addressees when it adds to them.
- Web: a Goes to field in the kind's row after People with the role, a comma list as the row's other fields.
- Docs: the raise op's kind and warnings docs; one seed rule line.

### Verification standard

- Each behaviour has a Go test that fails with its guard off (guardcases.txt) and passes on: config refuses an entry that is no member, a role nobody holds, or one that may not answer, naming the entry and the kind's role; raise adds and warns; skips without refusing; amend and reclassify add.
- Vitest for the row; Playwright 204 (Config cards) and 211 (several addressees), desktop and phone.

### Decisions taken (declared)

- **Every raiser gets the fill.** R406, R407 and the design say "the agent's" raise, but reclassify, which only a person may make, follows the same rule; so a raise of the kind, an amendment that changes the kind and a reclassification add goes_to whoever makes them. The raiser is never added to its own request.
- **goes_to names people and roles.** A bare handle must be a person: an agent's handle is refused ("goes_to names people and roles"). A role is judged as raise judges an addressee (`addresseeMay`).
- **Every entry is checked on every save**, as `AuthorityProblems` checks every kind; a raise skips an entry that has since become unable to answer, never refusing.
- **A name listed twice is kept once** (`workflow.Normalise`), not refused; the web keeps each name once as typed.
- **The floor**: Goes to never widens who may answer, so it lowers no floor and has no amber line of its own; the row's floor line is unchanged. Changing goes_to is a config change, so proposals and the human-only floor apply as to any other.
- **The warning** is `goes_to_added` on `addressees`, in `warnings` of decision.raise, decision.amend and decision.reclassify (whose reply gains `warnings`): "Added lead and role:designer to whom it asks: a 'scope' decision goes to them too (the kind's goes_to in the config)."
- **The web field** is a comma list as the row's other fields; the role picker's list (Team) is a dialog combobox of roles alone and does not fit a row of people and roles, so only its comma-list parsing is shared.

### Commits

| Commit | What |
|---|---|
| 68ca8bfc | `DecisionKind.goes_to`; raise, amend and reclassify add it with `goes_to_added`; config.change refuses an entry that may not answer (`decision/goesto.go`, `workspace.UseGoesToCheck`); decision.reclassified carries the addressees it adds; the seed rule line; Go tests and guard cases |
| aa2752a4 | gen-api (openapi.json, schema.d.ts) and the API reference rows of raise, amend, reclassify and config.change |
| 288e5fbb | Config's Decisions card: Goes to in the kind's row, with its Vitest |
| 04551579 | internal/app's workflowHooks registers `decision.GoesToProblems` with `workspace.UseGoesToCheck`, as workspace's other config.change hooks are: decision may not import workspace (TestImportGraph was red with the decision Module registering it) |
| 6a3ffbf9 | e2e 212: lead sets scope's Goes to in Config (an agent there is refused on the row), and design-1's raise of scope asks lead and role:designer, with goes_to_added |

### Checks (at 6a3ffbf9)

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l .` | clean; gofmt lists nothing |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | gen-api leaves no diff; no drift, a row for each of the 182 operations |
| `internal/config`, `workspace`, `workflow`, `decision`, `needs`, `api`, `apitest`, `app` and `tools/namescan` whole, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m -p 4`, PostgreSQL 17), at 04551579 | 8 of 9 packages pass; `apitest` fails only `TestUpgradeFromLookWorld` ("pat does not owe approval PA-7", PA-8), on both engines, which fails the same at the base 72860666 (see Found). The first run, at a12e880e, failed `app`'s `TestImportGraph` too ("internal/decision imports workspace"), fixed in 04551579 |
| web typecheck; Vitest whole (`--maxWorkers=2`) | clean; 189 files, 1,719 tests pass |
| Playwright 212, 204 (Config cards, its Decisions tests) and 211, desktop and phone, one worker (`BATON_E2E_WORKERS=1`), on a server built at 04551579 | SQLite: 18 passed; PostgreSQL: 18 passed |

Self-attack items settled by the whole-package runs: no test assumed a raise's addressees before the fill, and none assumed nil `Addressees` on a reclassified successor (it now always holds whom the successor asks): `decision`, `needs` and `apitest` pass apart from the look world's test above, which fails at the base too.

### Red runs

- Guard cases (`scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision`): every guard on, the package passes on both engines; then 180 cases, every case as expected. The six new ones fail with their guard off, on each engine: goes_to_added, `TestGoesToRaise` ("scope to pat: asks [pat], want [pat lead role:designer]") and `TestGoesToKindChange` ("amended to scope: asks [lead]"); goes_to_checked, `TestGoesToConfig` (config.change answers 200 where it must refuse). The two cases marked ok* (supersede_once, a 500 first) are not this batch's.
- Manual mutants, each its focused test on SQLite, the file restored from a copy and the tree checked clean after each:
  - the fill: raise's `withGoesTo` call dropped: `TestGoesToRaise` fails, "scope to pat: asks [pat], want [pat lead role:designer]";
  - the config refusal: `GoesToProblems`'s may-not-answer check dropped: `TestGoesToConfig` fails, config.change answers 200 where it must refuse pat on product-direction;
  - the wiring: app's `workspace.UseGoesToCheck` line dropped: `TestGoesToConfig` fails the same way;
  - the kind-change fill: amend's `withGoesTo` call dropped: `TestGoesToKindChange` fails, "amended to scope: asks [lead]".
- e2e 212 on a server built at the base 72860666: fails at its first step, the Goes to field is not found.
- Vitest: the Goes to test fails with ConfigCards.tsx at its parent (lane 1).

### Pictures

In the lane's evidence folder (`shots/`, with `INDEX.md`), not committed. Today is a server built at 72860666, the branch's base, and Built one built at 04551579 (its Config shots retaken at 1bcdc905 by the review, with the forced break), with the same world: the design round's, with a design kind (a copy of scope) whose goes_to Built sets to lead and role:designer. design-1 raises a design decision asking lead. Graphite dark, lead's view, with what changed outlined:
- `pair-today-built-cfg-{1280,390}.png`, Config's Decisions card, editing: Built's kind row gains Goes to, "lead, role:designer", after People with the role.
- `pair-design-built-cfg-{1280,390}.png`: the design round's cfg-3 against Built.
- `pair-today-built-agent.png` and `pair-design-built-agent.png`, design-1's view: the real reply, Today with no warning and addressees lead, Built with addressees lead and role:designer and the warning "Added role:designer to whom it asks: a 'design' decision goes to them too (the kind's goes_to in the config)."; the kind's field doc and the seeded rule line.

Fidelity to the design: Goes to sits where drawn, after People with the role, as wide as drawn, a plain comma list; at 390 the row stacks as the design's does. Weighs in is not built (R407: it comes with sharing). The kind's first line ends after Goes to (a forced break), so Earliest deadline, Ratification and Delegable share the second line as the design draws them, at 1280 and 390, with Weighs in absent; the review retook `pair-design-built-cfg-{1280,390}.png` with it. In the agent's view the build puts the new words on the `kind` field doc where the design put them on `addressee`, and its seeded line reads "Give each decision its kind, whose goes_to adds people and roles." (the design: "the kind names who decides and who weighs in", with a second sentence). The agent-view pictures, taken before the fold, show the line's earlier words, "a kind's goes_to adds the people who decide it".

### Found

- `internal/apitest`'s `TestUpgradeFromLookWorld` fails on both engines here and at 72860666, the base (run there on SQLite): pat no longer owes approvals PA-7 and PA-8 of the loaded look world. Not this batch's; for candidate-38's check.

## Fold (review 38c)

Review 38c round 1's findings 1-3 and 5-8, under the coordinator's rulings; finding 4 the review applied (0c21c3de). Evidence (logs, the red run) is in the fold's evidence folder, `fold1/`, not committed.

### Premise (at 7a1f0b6b)

- Finding 1: `withGoesTo` (`internal/decision/goesto.go:46-77`) judged each entry alone, under the authority of the whole list, by `addresseeMay` on the entry; nothing judged those already asked, so a person in goes_to could make the request human-only and raise then refused the request's own addressee (probe P3). Confirmed.
- The ruling names `addresseeMay`. It passes any addressee that names no person (an agent, a role only agents hold: `authority.go:551`), so under the authority with a person added it still passes ops-1 in P1 and cannot give the ruling's outcome there. The fold judges those already asked by `addresseeMay`'s member check, `answersAsAddressed` (the member addressed, or a holder of the role addressed, as a person the kind admits or an agent that could answer as addressed), and the entry itself by `addresseeMay` as before. On every case the ruling names, the outcome is the ruling's.
- Finding 3: amend filled only when the kind changed (`lifecycle.go:458`). Finding 8: `goesToFault` said "any_human is not a member of the workspace." Finding 7: the seed rules were 1,992 of 2,000 characters. Confirmed.

### Dispositions

| Finding | Disposition | Commit |
|---|---|---|
| 1 (blocker) and 2 | An entry joins only when, under the authority the request would have with it, it may answer and everyone the list asks so far who could answer still can; otherwise it is skipped, with no warning. An agent's request to an agent that may answer gets no person; a request to a person gets the goes_to people; a raise is never refused for goes_to | 411aaf5f |
| 3 | An amendment that changes whom it asks, the kind kept, runs the same fill | 411aaf5f |
| 4 | Applied by the review | 0c21c3de |
| 5 | Kept: goes_to's field doc says a role only agents hold is allowed, within who may answer the kind, set only by an admin or an approved proposal; the doc and the API reference rows also say how the fill skips, and amend's goes_to_added says it comes when whom it asks changes | 19337465 |
| 6 | The Plan's skip is now true and described as the rule is; its first bullet says any_human matches the pattern and config refuses it | this record's commit |
| 7 | The seed line reads "Give each decision its kind, whose goes_to adds people and roles." | 67e3e118 |
| 8 | goes_to refuses any_human: "Goes to names people and roles; any_human is not one." | 411aaf5f |

### Decisions taken (declared)

- **Already asked is the list so far**: the request's own addressees and the entries added before, judged in goes_to's order, so every addressee of the list the fill ends with may answer as raise judges them. Only an addressee who could answer before the entry must still answer with it; one who already could not (an amendment may keep such an addressee) blocks no entry. An earlier entry naming a role only agents hold makes a later person entry skip.
- **The re-addressed amendment's warning**: impl-1 amends a scope request asking pat, lead and role:designer to ask pat alone; the fill gives back pat, lead and role:designer, so the stored list is unchanged, and goes_to_added names lead and role:designer, added to the list the amendment sent.
- **The any_human words** are the ruling's, "Goes to names people and roles", where the agent entry's message says "goes_to names people and roles".
- **The seed rules** are 1,933 characters, 67 under the 2,000, for part 4's Weighs in line (that a line fits in 67 is INFERRED). Changed lines, meaning kept, characters before and after: decision kinds 78 to 67; asking a person 129 to 125 ("never in a note, hand-off or summary"); proposals 150 to 137 ("with proposal.create, not in chat"); pictures in the decision 137 to 133 ("the pictures and detail"); each option's images 228 to 224 ("a mock-up, screenshot or diagram"); a plan's steps 238 to 232 ("the ticket made from it"); an arc's mock-up 146 to 140 ("name it in its pictures"); moving tickets 184 to 173 ("release it for the next agent").

### Checks (at 67e3e118)

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l .` | clean; gofmt lists nothing |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | no drift, a row for each of the 182 operations |
| `internal/decision`, `workspace`, `workflow`, `needs`, `api` and `app` whole, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m -p 4`, PostgreSQL 17) | all 6 pass (gotest.log) |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision` | the package passes with every guard on, both engines; 180 cases, every case as expected, the two ok* (supersede_once, a 500 first) not this batch's (guard.log) |
| Vitest, `ConfigCards.test.tsx` | 28 passed (vitest.log) |
| Playwright 212, desktop and phone, one worker, SQLite, UI and server built from the tree | 2 passed (e2e212.log) |

### Red runs

- `goesto.go` and `lifecycle.go` put back as at 7a1f0b6b, with the fold's tests, both engines (goesto-red.log): `TestGoesToKeepsAnswerers` fails, "technical to ops-1: asks [ops-1 lead]", "ops-1 answers: 403 human_only_decision" and "technical to role:implementer: 422 no_eligible_answerer"; `TestGoesToKindChange` fails, "re-addressed to pat: asks [pat]"; `TestGoesToConfig` fails on the any_human row ("any_human is not a member of the workspace."). With the fold all four pass (goesto-green.log).
- The row "technical to pat asks [pat lead]" is a control, green before the fold: it keeps the fill from skipping people. A mutant skipping a person entry whenever the kind admits agents fails it alone ("technical to pat: asks [pat]", SQLite, focused); the files were restored from copies after each swap.
- `TestSeedRulesDecisionKind` asserts the new line's words, which the old line lacks.

## Install

Installed with hotfix-batches 38c, 38d and 39b (candidate-39) as 94e0790a at 2026-11-14 08:54. The full check passed at 0f59cd4c and f96da5db, in candidate-39 runs 1 to 5: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,323 lines), 1,295 browser tests on SQLite and 1,295 on PostgreSQL, the screens (228), 21 demos, the soak on each engine and the names check. Load failures each passed alone: the guard check's slow-request line and e2e 198's request count, which sits at its limit. Two tests needed fixing:
- e2e 44 read the approval's config.changed from one page of config events, which the 16 KB page limit now cuts off before it; it reads the event by its seq (4fedfd19).
- The polish screens held the answer behind "1 new entry" with the pointer, which the answered-question bar moves off the timeline; they hold it with the focus in the composer (7671667d).

It was rehearsed on a copy of live data (migration 11701 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
