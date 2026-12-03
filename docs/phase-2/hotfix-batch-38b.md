# Hotfix batch 38b: a decision may ask several people and roles

BAT-184, ruling R406 part 2 (several addressees). Product-wide: it works the same on any operator's server. The design round's pictures (design-work: decision-audience, pair 4) are the layout spec.

## Premise (at 8d6b4f60)

- A decision asked one party: `decision.addressee` held a handle, `role:<label>` or `any_human`, and raise, amend, the authority rules (`internal/decision/authority.go`), Needs me's counting (`internal/decision/needs.go`, `queue.go`) and the replay check (`check.go`) each read that one value.
- A Decide row and the decision page said whom it was for by that one party (batch 38a).

## The change

Server:
- **Raise and amend take `addressees`:** a list of at most 10 handles and roles, the first answer settling it. `addressee` stays the first of them, so older clients keep working; an `addressee` alone is a list of one. Beside `addressees`, `addressee` must be its first (400), and `any_human` stands alone (400).
- **Each addressee counts it:** Needs me and `waiting_on=me` count the decision for each person, each role's holders and the delegate. A person among them makes it human-only, so an agent asked beside a person may not answer it and no default applies.
- **Authority reads the list:** with `others_may_answer` off only those named answer (a handle, or a role held); others are refused, naming the list. An amendment may narrow or widen the list, never letting agents answer a request only humans may.
- **An answer records whom it answered for:** the addressee entry naming the answerer, else the first (R49).
- **Reads:** `decision.get` gives `addressees` always; a card leaves it out when it asks one, and cuts it last to fit, counted under `omitted`. A `decision.list` row and a Needs me row give it only when it asks more than one; a Needs me row's `owed_by` is then the entry naming the caller, else the first. The quiet line's `others_of` counts each addressee.
- **Notifications** reach every addressee.
- **Migration 11700** adds `decision.addressees` (a JSON list) and makes each existing decision's addressee a list of one. The replay check compares the list with the events.

Web:
- A Decide and Needs me row says everyone it asks, the viewer's part first: "for you and designer", "for you, as designer, and lead", "for lead and designer".
- The decision page's asked line names a role with its holders: "asked you and designer (ines, omar, priya, theo)", up to five holders, else four and "N more".

Decisions taken:
- Storage is a TEXT JSON list beside `addressee`, which keeps the first; the backfill quotes the addressee as is (its pattern admits no quote or backslash).
- An amendment sending `addressee` alone, equal to the current first, changes nothing: older clients resend it.
- The migration takes 11700: the interactive pages batch, installed first, takes 11600.

Known gaps:
- The ticket rollup, a decision wait's `owed_by` and `decision.current`'s brief name only the first addressee.

## Pictures

In the lane's evidence folder (`shots/`, with `INDEX.md`), not committed. Today is a server built at c7a370d5, whose product code is 8d6b4f60's (between them only a batch record and e2e 210 change), and Built one built at f4bdcd3d, with the same world: e2e 211's, with omar, priya and theo also holding designer. Today can ask only one, so there design-1 asks lead. Graphite dark, with what changed outlined:
- `pair-today-built-dec-{1280,390}.png`, lead's decision page: Today "design-1 asked you", Built "design-1 asked you and designer (ines, omar, priya, theo)".
- `pair-today-built-needs-{1280,390}.png`, lead's Needs me row: Today "for you", Built "for you and designer". Needs me counts 1 on both.
- `pair-design-built-dec-{1280,390}.png`: the design round's pair 4 against Built.
- `ines-needs-built-1280.png`, ines's Needs me (through role:designer): Decide 1, "for you, as designer, and lead". Today she counts 0, with lead's decision on her quiet line.

Fidelity to the design: no layout difference. The asked line sits under the kind chips, in the design's muted text, and at 390 it wraps as the design's does. What differs is the world and the drawing: the kind chip reads scope (the design's world added a design kind), the key is PA-D1 (PA-D2), the decision has two options (three), Needs me counts 1 (4), and the outline's label reads "names everyone it asks" ("4: several addressees").

## Commits

| Commit | What |
|---|---|
| 8885321c | Server: `addressees` on raise, get and amend; migration; authority, Needs me's counting and the replay check read the list; tests and guard cases |
| 5d3a9446 | Web: the asked line and the Needs me row name everyone it asks; e2e 211 |
| 2d5b427c, 2bf6e338 | The migration takes 11700, and its test migrates to 11700 |
| 9d8af16a | A card keeps everyone it asks unless it is still over after every other cut, then counts them under `omitted` |
| 0346e5ad | Test: a reclassified decision's successor asks the stricter kind's role alone |
| 563af1e5 | The residue scan's allowlist names where addressees are stored |
| 0e7ca23a | e2e 211 opens the decision page at `/d/<key>`, and finds Decide gone once ines answers |

## Checks

| Check | Result | Red run |
|---|---|---|
| `internal/decision`, `ticket`, `identity`, `api`, `redact`, `store`, `store/migrations`, `app` and `tools/namescan` whole, both engines (`scripts/with-postgres.sh go test -count=1 -timeout 45m`, PostgreSQL 17) | all pass, at 563af1e5 | |
| `internal/needs` and `internal/wait` whole, both engines | pass, at 8885321c; nothing they build on changed after | |
| `go vet ./...` | clean, at 563af1e5 | |
| `scripts/gen-api.sh`, then `git diff` on `api/` and `web/src/api/` | no change | |
| `scripts/check-api-drift.sh` | no drift; a row for each of the 181 operations | |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision ./internal/needs` (new guards `addressees_human_only`, `addressed_each`, `addressee_first`, `any_human_alone`; `amend_authority` also lists `TestAmendAddressees`) | 283 cases in 2 packages, every one as expected, at 563af1e5. 2 are marked `ok*` (a 500 or a panic first); the run kept only its last 40 lines, so which two is not recorded | |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/api ./internal/redact` | 46 cases in 2 packages, every one as expected, none `ok*`, at 42dd65d7 | |
| `npm run typecheck` (`tsconfig.node.json` covers `e2e/`) | passes, at 563af1e5 and with e2e 211 as committed | |
| Vitest, all (`--maxWorkers=2`) | 176 files, 1,630 tests pass | `decisions.test.ts`, `needs.test.ts`: 2 failed against the lib files before 5d3a9446 |
| `npm run build` | built; check-bundle passes | |
| `npm run guard-check` (web) | 203 cases as expected | |
| e2e 211, desktop and phone | 2 pass, at 0e7ca23a | failed before 0e7ca23a on the spec's own route and empty state (Found) |
| e2e 210, 32, p21, p28, 47, 48, 128 and 172 (Needs me and Decide), desktop and phone (`--workers=2`) | 32 pass | |

## Tests added

- `internal/decision/addressees_test.go` `TestSeveralAddressees`, `TestAddresseesShape`, `TestAmendAddressees`; `internal/needs/audience_test.go` `TestNeedsMeSeveralAddressees`; `internal/store/migrations/11700_decision_addressees_test.go`: keep. Red before 8885321c by compile failure; the migration test is also red with its backfill line removed (each addressee `[]`, both engines).
- `internal/decision/cardfit_test.go` `TestCardKeepsAddressees`: keep. Red on the card fit before 9d8af16a: `bytes cut` lost the list, `still over` counted nothing.
- `internal/decision/addressees_test.go` `TestReclassifySeveralAddressees`: keep. It pins the successor's row, get and `decision.raised` (`["role:owner"]`) and the replay check; no code changed for it, so it has no red run.
- `tools/namescan/allowlist_test.go`, the `addressees` entries: keep. `TestAllowlistCoversTextFields` is red without them (the raise and amend bodies' `addressees` unmapped).
- `web/src/lib/decisions.test.ts`, `needs.test.ts` (the asked and for words): keep.
- `web/e2e/211-decision-several-addressees.spec.ts`: keep. Desktop and phone; not run against a build before R406.

## Found

- The card fit dropped the list whenever C1's overflow rule ran, even when cutting the texts to bytes was enough, and lost its count when nothing else had been counted. Fixed in 9d8af16a: cut last, counted.
- The residue scan's allowlist did not name `decision.addressees` or the events' `addressees[]`; `TestAllowlistCoversTextFields` failed. Fixed in 563af1e5; the allowlist's rule says adding an entry needs the coordinator.
- e2e 211 opened `/decide/<key>`, which is no page, and looked for an empty Decide section that Needs me does not draw. Fixed in 0e7ca23a.

## Merge of 38a's fold, and reclassify

### Premise (at fb7bda0d and 261bf4e9, merge base 8d6b4f60)

38a's fold checks, on raise and amend, that the one a decision asks may answer its kind (`addresseeMay`, `addresseeMayNot`: 422 `no_eligible_answerer`, guard `addressee_may_answer`), and makes the queue's escalated branches honour R50 (`othersRefused`). 38b replaced the one addressee with a list (`d.to()`): raise and amend check each addressee (`checkAddressee` per `addresseeField(field, i, n)`), `waitingFor` reads `namesAny()`, and `othersMay` finds a person among every addressee. The merge keeps 38a's rules for each addressee as 38b's own rules apply to each. Five files conflicted; two auto-merged spots read the single addressee and needed the same change. Line numbers are at 15524df8.

| Where | Conflict | Resolution |
|---|---|---|
| `internal/decision/authority.go:42-47` | both sides declared guards | All three kept: `addressees_human_only`, `addressed_each`, `addressee_may_answer` |
| `internal/decision/authority.go:560` (auto-merged) | 38a's `addresseeMay` passed one addressee to `agentCould`, which takes a list | `agentCould(a, []string{addressee}, ...)`; one addressee is checked at a time |
| `internal/decision/raise.go:186` | — | `addresseeMayNot` takes the field it names, so a refusal points at `addressee` or `addressees[i]` |
| `internal/decision/raise.go:582-592` | 38b's `eligible(t.auth, t.to, ...)` beside 38a's `addresseeMayNot(b.Addressee)` | 38b's eligibility check kept; then, when no addressee fault, each of `t.to` is checked, on `addresseeField("addressee", i, len(b.Addressees))`, as `checkAddressee` is in Load |
| `internal/decision/lifecycle.go:440, 455` | 38b's `t.to` and `field` beside 38a's `addressFault` | 38b's block kept; `addressFault` is any problem that block added (`addresseesOf`'s shape problems and each `checkAddressee`), as raise's `hasAddresseeFault` reads every `addressee*` field |
| `internal/decision/lifecycle.go:471-485` | 38b's eligibility on `t.to` beside 38a's `else if !addressFault && (re-addressed or stricter kind)` | 38b's check kept; then each of `t.to` is checked, except one the decision already asked when the kind is unchanged: 38a's "one left as it is keeps its addressee", read for each addressee. A stricter kind checks all of them |
| `internal/decision/queue.go:103` | 38b's `namesAny() \|\| slices.Contains(d.to(), anyHuman) \|\| escalated` beside 38a's `&& !othersRefused` | `namesAny() \|\| slices.Contains(d.to(), anyHuman) \|\| d.EscalatedAt > 0 && !othersRefused(...)` |
| `internal/decision/queue.go:69` (auto-merged) | 38a's delegated and escalated branch read `names(d.Addressee)`, the first alone | `namesAny()`: no one the decision asks is refused |
| `internal/decision/queue.go:131-140` (auto-merged) | `othersRefused` read `addressedToHuman(d.Addressee)` | It finds a person among every addressee of `d.to()`, as `othersMay` does (`authority.go`), so the queue and the judge agree on R50 for a list |
| `internal/decision/guardcases.txt:291-310` | both sides appended cases | Both kept |

The API files did not conflict; the merge needed no `gen-api`.

### Commits

| Commit | What |
|---|---|
| 662cdd40 | Merge of hotfix-batch-38a (261bf4e9), with the resolutions above. `TestRaiseAddresseeMayAnswer` gains raise and amend to lead and pat (422 on `addressees[1]`), raise to lead and role owner (201), and an amendment that keeps pat after scope became the owners' and adds dee (422 on `addressees[1]`) or lead (200). `TestNeedsMeWhoSeesWhat` gains a decision asked of role reviewer and pat, escalated with others_may_answer off: lead, pat and rae count it, sam does not |
| 15524df8 | D1: `decision.reclassify` of an open decision is refused, 422 `no_eligible_answerer` on `kind`, when one it asks may not answer the new kind (`lifecycle.go:957-965`, under `case d.pending()`, each of `d.to()` under the new kind's authority); `register.go:526` declares the code; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated. The guard `addressee_may_answer` covers it |

### Checks (at 15524df8)

| Check | Result | Red run |
|---|---|---|
| `go build ./...`, `go vet` (decision, needs, proposal, ticket, api), `gofmt -l internal tools cmd` | clean | |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | the 422 list of `decision.reclassify` gains `no_eligible_answerer`; no drift, a row for each of the 181 operations | |
| `internal/decision`, `needs`, `proposal`, `ticket`, `wait`, `api`, `app` and `tools/namescan` whole, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m`, PostgreSQL 17) | 8 packages pass | |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision ./internal/needs` | 285 cases in 2 packages, every one as expected; `addressee_may_answer` fails `TestRaiseAddresseeMayAnswer` on both engines. 2 marked `ok*`: `supersede_once`, `TestTwoAnswersOneSupersedes`, sqlite and postgres (a 500 first) | |
| Mutants, sqlite (`fold-merge/scripts/mutants.sh`) | each red: raise checks the first addressee alone (`raise_test.go:332`); amend checks the first alone (`:348`); amend checks a kept addressee (`:360`); `othersRefused` reads the first alone (`audience_test.go:226`, sam counts it) | as listed |
| D1, `TestRaiseAddresseeMayAnswer` | passes, both engines | red without the check on both engines: `raise_test.go:355`, reclassify gave 200; and as a mutant on sqlite |
| `npm run typecheck`; Vitest all (`--maxWorkers=2`) | pass; 176 files, 1,630 tests | |
| e2e 211 and 210, desktop and phone (`BATON_E2E_WORKERS=1`) | 4 pass | |

Tests: the additions to `TestRaiseAddresseeMayAnswer` and `TestNeedsMeWhoSeesWhat`: keep. Each is red on its mutant above.

## Fold (review 38b)

Review 38b round 1 (BAT-184) found F1 to F9 in this batch; F10 and F11 are outside this fold.

### Premise (at d1bb28ac)

Each finding confirmed by reading: F1 `arcPage.ts:241` `decisionCall` tested `asksMe(d.addressee)`, and `ArcPage.tsx:104` keyed `mine(d.addressee)`. F2 `needs.go:356` and `queue.go:234` `fitRow` never cut `Addressees`. F3 `current.go:266-272` set `by.Party = parties[0]` alone; the move dialog reads `wait.OwedBy` (`wait.go:573`) and the review step reads `WaitBrief.owed_by`, a string, from the current-state view. F4 `current.go:158` set `b.Addressee` alone. F5 `notify.go:491-515` reads the list, with no test. F6 `lifecycle.go:477-480` skipped a kept entry whenever the kind was unchanged. F7 `needs.ts:270` filtered `owed_by` out, so a row for every person that asks agents read "for you and impl-2". F8 `raise.go:583` named `addressee` whichever field was sent. F9 `DecisionCard.tsx:295` and `Decide.tsx:734` read the first addressee.

Shape kept: `parties` is on both `wait.OwedBy` (the move dialog's source) and `api.OwedBy` (`wait.get`); `wait.Named.Parties` stays unset for decisions, since `owes()` reads it to say who owes. `addressees_omitted` is on `OwedRow` and `DecisionRow`.

### Dispositions

| Finding | Disposition | Commit |
|---|---|---|
| F1 | Fixed: the arc page's call and its "you" read everyone a decision asks | 9109b918 |
| F2 | Fixed: both row fits first cut the list to the first it asks and the caller's part, and count the rest under `addressees_omitted`; the for-line adds "N more". At the label cap two kept entries still squeeze the question (Found) | 0bdc7185, 26fca7ed |
| F3 | Fixed: a decision wait's `owed_by.parties` names everyone it asks, the party first; the move dialog names each, and the review step names each from the view's brief of an open decision | 9eb2555a, 14772f96 |
| F4 | Fixed: `decision.current`'s brief of an open request that asks several lists them under `addressees` | 9eb2555a |
| F5 | Test added; `notify.go` already reads the list | 76fd9817 |
| F6 | Fixed: a kept entry is skipped only when the kind is unchanged and the amendment removes no one | fd12f37a |
| F7 | Fixed: a row every person may answer that asks agents reads "for you" | 26fca7ed |
| F8 | Fixed: the whole-list refusal names the field sent | fd12f37a, test 2fc06136 |
| F9 | Fixed: the kind title and the asked-by-you badge read the list | 54d20d55 |

Also: d8cb9947 the generated API description and types; a1ac5041 the Vitest tests for `owedWords` and `owedName`, and the review step reading a view with no decisions (typecheck); f4baa2a7 the owed test reads `ticket.get` with `view=current`, and the row-fit test has two cases; 2fc06136 the refusal test keeps the kinds strictest first.

### Checks (at 2fc06136)

| Check | Result |
|---|---|
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | `parties`, `addressees` (brief) and `addressees_omitted` added; no drift, a row for each of the 181 operations |
| `go build ./...`, `go vet ./...`, `gofmt -l internal cmd tools` | clean; gofmt lists nothing |
| `wait`, `ticket`, `api`, `app`, `tools/namescan` whole, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m`, PostgreSQL 17) | pass (at d8cb9947; later commits change only `decision` and `needs` tests and the web) |
| `internal/decision`, `internal/needs` whole, both engines, same command | pass. The first run failed two new tests: `TestSeveralAddresseesOwed` read `ticket.get` without `view=current` (a nil view, a panic), and `TestRowFitCutsAddressees` asked 40 bytes of question at the label cap. Fixed in f4baa2a7 |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision ./internal/needs` | 285 cases in 2 packages, every one as expected; 2 marked `ok*`, `supersede_once`, `TestTwoAnswersOneSupersedes`, sqlite and postgres (a 500 first), as before |
| `npm run typecheck` | pass after a1ac5041 (`owedName` read `decisions.decisions`, which may be null) |
| Vitest all (`--maxWorkers=2`) | 176 files, 1,638 tests pass |
| Lint | the web has no linter (no ESLint, Biome or oxlint, no lint script). The two helpers stay exported from their components, as `targetItem` is from `MoveFlow.tsx`; `decisions.test.ts` imports `./decisions` once |
| e2e 211, 210, 154, 155, p11-blocked-move, 32, 47, desktop and phone (`BATON_E2E_WORKERS=1`, UI rebuilt, SQLite) | 36 pass |

Red runs, each focused on SQLite: the file copied aside, one exact replacement, the one test run, the copy restored and compared; the tree clean after.

| Mutant | Test, red |
|---|---|
| F2: the list cut dropped from Needs me's fit | `TestRowFitCutsAddressees`: the row 495 bytes (budget 360), what empty |
| F2: the list cut dropped from `decision.list`'s fit | same test: the row 528 bytes (budget 400), question empty |
| F3: `by.Parties` not set | `TestSeveralAddresseesOwed`: the move's refusal and `wait.get` give no parties |
| F4: the brief's `addressees` not set | same test: the current-state brief gives none |
| F5: `addressed()` reads the addressee alone | `TestEscalationNotifiesEachAddressee`: rae gets no escalation notice |
| F6: the kept-entry check back to the kind alone | `TestRaiseAddresseeMayAnswer` (`raise_test.go:378`): narrowing to pat gives 200 |
| F8: the refusal names `addressee` always | same test (`:398`): field `addressee` for a list sent |
| F1: `decisionCall` asks the first alone | `arcPage.test.ts` |
| F7: the "for you" line removed | `needs.test.ts` |
| F2 web: the count dropped from the for-line | `needs.test.ts` |
| F9: `whoAnswersText` ignores a list | `decisions.test.ts` |
| F3 web: `owedWords` ignores `parties`; `owedName` gives the party alone | `MoveFlow.test.tsx`; `ReviewStep.test.tsx` |

### Tests added (fold)

- `internal/decision/addressees_test.go` `TestSeveralAddresseesOwed`: keep; red on F3 and F4.
- `internal/decision/raise_test.go`, the additions to `TestRaiseAddresseeMayAnswer`: keep; red on F6 and F8.
- `internal/needs/addresseesfit_test.go` `TestRowFitCutsAddressees`, labels of 20 (the whole question kept) and of 40 (within budget, some question kept): keep; red on both F2 mutants.
- `internal/needs/notify_test.go` `TestEscalationNotifiesEachAddressee`: keep; red on F5.
- `internal/ticket/size2c_internal_test.go`, the open brief's list in `TestGoldenSizes2c`: keep; a size bound with no mutant.
- `web/src/lib/arcPage.test.ts`, `needs.test.ts`, `decisions.test.ts` additions; `MoveFlow.test.tsx` `owedWords`; `ReviewStep.test.tsx` `owedName`: keep; each red above.

### Found (fold)

- Fixed at d665faec (ruling 1): at the role-label cap (40 characters) both row fits keep one entry of whom a decision asks at a last stage, the caller's part when listed and else the first, and count the rest. In `TestRowFitCutsAddressees` Needs me's row keeps the whole question (58 bytes; the row 344 of 360) and `decision.list`'s keeps 56 of its 58 bytes (the row 400 of 400), each with rae's role and 9 more.
- Fixed at 81f55f46: when Needs me's fit cuts `owed_by` to a prefix, the for-line (`forWords`) reads the viewer's whole entry from `addressees`, so it is not listed among the others.

## Fold (fold check 38b)

The fold check of 38b (at 87b791ac) confirmed both items above. Its checker applied 81f55f46 and 45c6938d; the coordinator's ruling 1 took the checker's patch for the first item as is, with a 60-byte floor for `decision.list`'s question, the same as Needs me's keep; the checker's nit on that patch is fixed at 45a9e93e.

### Commits

| Commit | What |
|---|---|
| 81f55f46 | Applied by the checker. `forWords` finds the entry in `addressees` that a cut `owed_by` starts, and reads it as the viewer's part; a case in `needs.test.ts` |
| 45c6938d | Applied by the checker. The Needs me tests import their helpers before the first block |
| d665faec | Ruling 1, the checker's patch. Needs me's fit ends with a cut of the list to one; `decision.list`'s cuts it to one when under 60 bytes are left for the question. `KeepAddressees` takes `one`; both `addressees` descriptions say so, and the generated files match |
| 45a9e93e | `decision.list` with no `waiting_on` passed an empty part to the row fit, so a cut row kept the first it asks, not the caller's. The page loop now reads the caller's part with `forOf`, reading a space's members once per page and only for a row that asks several |

### Checks (at 45a9e93e)

| Check | Result |
|---|---|
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | gen-api leaves no diff; no drift, a row for each of the 181 operations |
| `go build ./...`, `go vet ./...`, `gofmt -l internal cmd tools` | clean; gofmt lists nothing |
| `internal/decision`, `internal/needs`, `internal/api`, `tools/namescan` whole, both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m`) | pass |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/decision ./internal/needs` | 285 cases in 2 packages, every one as expected; 2 marked `ok*`, `supersede_once`, `TestTwoAnswersOneSupersedes`, sqlite and postgres, as before |
| `npm run typecheck` | pass |
| Vitest all (`--maxWorkers=2`) | 176 files, 1,639 tests pass |
| e2e 211 and 47, desktop and phone (`BATON_E2E_WORKERS=1`, UI rebuilt, SQLite) | 8 pass |

Red runs, both on `TestRowFitCutsAddressees`, both engines:

| Change | Red |
|---|---|
| d665faec, its test change with the code at 87b791ac (the checker's run) | labels of 40: each row kept two entries and 8 more, not rae's role and 9 more |
| 45a9e93e, its test change before the `read.go` change | the `decision.list` read with no `waiting_on`, at both label widths: the row kept the first role and 9 more |

### Tests added (fold check)

- `internal/needs/addresseesfit_test.go` `TestRowFitCutsAddressees`: labels of 40 want rae's role alone and 9 more (d665faec); the `decision.list` read runs with `waiting_on=me` and with no filter (45a9e93e). Merge (extends the test); red as above.
- `web/src/lib/needs.test.ts`, the cut `owed_by` case (81f55f46): keep.

### Found (fold check)

- With `waiting_on=actor:<handle>` naming another person or agent, `decision.list`'s fit keeps that one's part (`read.go`, `forOf` on the filter's party), while the `addressees` description says it keeps the one asked of the caller. Which the description should say is the coordinator's call.

## Install

Installed with hotfix-batches 38a, 38b and 39a and the parallel guard check (candidate-38) as 144f68db at 2026-11-13 18:45. The full check passed at 2fd42a49 and 0fbbfef6, in candidate-38 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,199 lines, 87 minutes), 1,283 browser tests on SQLite and 1,283 on PostgreSQL, the screens, 21 demos, the soak on each engine and the names check. The check found two tests that still expected the old rule, where any person owes an approval: the look world's upgrade test (fixed at 2fd42a49) and e2e 201 (fixed at 0fbbfef6); under R406 an approval is owed by whoever sent it. Rehearsed on a copy of live data (migration 11700 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
