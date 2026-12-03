# Hotfix batch 24: guiding an agent's decision, a NULL through the insert-only triggers, question_cut's closers (BAT-120, BAT-121, BAT-119's follow-ups)

Each card is product-wide (R147): it holds for any operator's server.

## Premise

Confirmed at eeb05bcd:
- `internal/decision/questioncut.go:33-38`: the marks were "?？؟" and the closers `"')]}»”’`; the question was trimmed of spaces first and closers second, so "? \"" did not end a question. `questionMax` (`:31`) repeated the schema's `maxLength:"300"` (`internal/api/decision.go:287`, `:368`, `:596`) with nothing tying them.
- `internal/store/migrations/08104_redaction.go:296-309`: SQLite's `decision_answer_no_update` fires `WHEN 1 AND NOT (...)`, and `sqliteMarkerOr` is `NULL` when the new value is `NULL` (`IS` gives 0, `LIKE` gives `NULL`), so the WHEN is `NULL`, not true, and the UPDATE passes. PostgreSQL's function tests the same condition in an `IF`, where `NULL` is false, so it refuses.
- The same file's other triggers, probed by the red run: SQLite's `event_no_update` (`:250-256`) passes a three-key payload missing `redacted_by`, `at` or `reason` (`json_type` of a missing path is `NULL`). Inside the answer trigger's pictures test, a caption or alt set to JSON `null` makes its row's `WHERE` `NULL`, so the row drops out of `NOT EXISTS` and the UPDATE passes, on both engines. `template_version_no_update` (`:162-164`) compares with `IS` and `NOT EXISTS` over `NOT NULL` columns, with its key test already in `IFNULL`; a doc or heading set to `null` is refused on both engines before and after.
- 08104 is released and pinned (`05_released_test.go:56`); the last released is 11200 (`:77`); no branch holds a 1120x migration; design documents' start at 11300.
- `internal/decision/pictures.go:52-77`: `pictures_missing` already warns when some options have pictures and others none ("give each option the same views, the current state where nothing changes"), on decision.raise (`raise.go:658`), decision.amend (`lifecycle.go:599`) and decision.record (`:1425`), people and agents alike, fitted to the acknowledgement. The card's `option_pictures_uneven` is the same condition, so it is not built (below).
- `internal/ticket/ask.go:227-251`: `ticket.AgentChecked` refuses every code it is handed when the workspace sets `agent_checks: refuse`, and otherwise records it in `agent_check`, the Lint page's counts (`internal/api/lint.go:194` lists the three counted codes).
- `internal/workflow/config.go:95`: the seed's agent rules were two lines; `AgentRulesMax` is 2,000. `internal/template/seeds.go:60`: the decision-request template's Background hint was "What led here, in a few lines."

## BAT-119's follow-ups

- `questionMarks` are "?？؟‽❓"; `questionClosers` add `*` (Markdown's emphasis), 」 and ）; spaces and closers are trimmed together, so "? \"", "?**", "？」", "？）", "‽" and "❓" end a question.
- `TestQuestionMaxIsTheSchemas` (`internal/decision/questionmax_test.go`, the package's own test) reads the `maxLength` of the question in `DecisionRaiseBody`, `DecisionAmendBody` and `DecisionRecordBody` by reflection and wants `questionMax`.

## BAT-121: migration 11201

`11201_insert_only_null.go`, above the last released (11200) and below design documents' 11300. On SQLite it replaces `decision_answer_no_update` and `event_no_update`, each condition wrapped `IFNULL((...), 0)` as `document_version`'s is, and each picture's caption and alt test inside the `NOT EXISTS` wrapped too. On PostgreSQL it replaces `decision_answer_update_marker_only()` with the caption and alt tests in `COALESCE(..., false)`; its trigger calls it by name, and the rest of the function is 08104's. Both keep `redaction_trigger`'s switch. `template_version`'s trigger is unchanged: no `NULL` reaches its WHEN. New guard `insert_only_null` (off: the old conditions), two rows in `internal/app/guardcases.txt`, and `redaction_trigger` gains two rows for the new test.

## BAT-120: guiding an agent's decision

- **context_missing** (`internal/decision/contextmissing.go`): an agent's decision.raise, and an agent's decision.amend that leaves the stored context empty (blank counts as empty, whether or not the amendment touched the context), answer with `context_missing` on `fields.context`: "The context is empty. Fill fields.context (Markdown, up to 4,096 bytes, with pictures): what led here, how things stand today with a screenshot, and what happens if nobody decides." A person's write is not warned. It comes after the fitted reply, whole, after `question_cut`. Guard `decision_context_missing`, two rows in `internal/decision/guardcases.txt`.
- **Not an agent check.** It does not go through `ticket.AgentChecked`, so it is not in the Lint page's Agent checks: that path refuses every code it counts under `agent_checks: refuse`, which would make this warning a 422, and the card says it never refuses; the counted codes are the ones that setting refuses (`lint.go:194`, `config.go:80`). Counting it without refusing would need a record-only path, a fourth code in the Lint reply and its page. `question_cut` is kept out for the same reason.
- **option_pictures_uneven is not built.** `pictures_missing` already warns on exactly its condition, for people and agents, with nearly its fix; a second code would warn every such agent raise twice. For the coordinator: enrich `pictures_missing` (sent whole for agents, its fix naming a picture of today for an option with no change), or define a distinct condition (options with differing numbers of views, say).
- **The seed's agent rules** gain four lines, 678 characters in all: the question is one sentence under 300 characters ending with "?"; the context holds what led here, how things stand today with a screenshot, and what happens if nobody decides; each option shows itself in its own images (a mock-up, a screenshot or a diagram), every option has the same views, and each caption says whose view it is; the decision recommends one option and says why. A workspace's own rules are not changed.
- **The template's Background hint**: "What led here, in a few lines, and how things stand today, with a screenshot."
- **The API reference**: decision.raise's row names `context_missing`; decision.amend's says when it is sent; both replies' `warnings` descriptions name it; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated.

**Fixtures.** Agent raises with no context, found by grep and the SQLite sweep:
- `internal/decision/pictures_warn_test.go`: its three agent raises read an exact warning list and the 512-byte acknowledgement; they now carry a context, since the test is of the pictures' warnings.
- `web/e2e/112-decision-viewer.spec.ts` and `web/e2e/122-bare-attachments.spec.ts` (`optionsFollowed`): exact warning lists; each raise now carries a context (not run here).
- Warned rightly, left as they are: the agent raises of `demo/slice-2c.sh` (4), `slice-2d.sh` (1), `slice-3.sh` (1), `slice-4.sh` (3) and `scripts/upgrade-worlds/4.sh` (1) have no context; they read only the exit code, but for `slice-4.sh:640`, which reads `warnings[0]`, `pictures_linked`, ahead of `context_missing`. `tools/soak` reads no warnings. The seed raises no decision.

## Red runs

In the lane's evidence folder:
- `TestDecisionQuestionCut`, the six new cases warned on both engines (`red-1.txt`).
- `TestInsertOnlyRefusesNull`, without 11201's file: on SQLite the text, comment and reasoning set to `NULL`, the caption and alt set to `null`, and both event payloads were accepted (7); on PostgreSQL the caption and alt (2) (`red-bat121.txt`). Each refusal runs in a transaction rolled back, so one that passes leaves the next case's row as it was.
- `TestDecisionContextMissing` with `decision_context_missing` off: the agent's raises with no and a blank context drew none, both engines (`red-bat120.txt`).
- `TestQuestionMaxIsTheSchemas`: red under the `questionMax` mutant only (below); the tie held at eeb05bcd.

## Mutants

Each restored from a saved copy and proved with `cmp` and `git diff --quiet` (`mutants.sh`, `mutants.out`):

| Mutant | Killer |
|---|---|
| `context_missing` sent to a person (the agent test dropped) | `TestDecisionContextMissing`, "a person's raise with no context", both engines |
| `option_pictures_uneven` silent when one option lacks pictures | not built (premise) |
| 11201's SQLite trigger without its `IFNULL` | `TestInsertOnlyRefusesNull`, SQLite: text, comment, reasoning, caption, alt, the event's payload |
| 11201's PostgreSQL function without its `COALESCE` | `TestInsertOnlyRefusesNull`, PostgreSQL: caption, alt |
| `questionMax` 299 | `TestQuestionMaxIsTheSchemas`, all three bodies |
| `*` dropped from the closers | `TestDecisionQuestionCut`, "a question in bold", both engines |

## Tests

- `TestDecisionContextMissing` (new; keep: the only test of the warning, under `agent_checks: refuse`).
- `TestInsertOnlyRefusesNull` (new; keep: the only test of a `NULL` through the triggers, with the redaction's marker as its control).
- `TestQuestionMaxIsTheSchemas` (new; keep: the tie).
- `TestDecisionQuestionCut`, six cases (keep).
- The seed's rules and the template's hint are text; no test reads them but the existing equality checks (`internal/identity/agentrules_test.go:48`, `internal/workspace/workspace_test.go:387`).

## Checks

Each gated by the load wait (16), at ac1166e5:

| Check | Result |
|---|---|
| `go test -count=1 -timeout 40m`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): internal/decision, store/migrations, app, api, workflow, template, apitest, httpapi, cli, identity, workspace | 11 ok, none failed; internal/decision 719.5 s, internal/identity 772.8 s, internal/apitest 546.9 s; not under `-race` |
| `scripts/guard-check.sh ./internal/decision ./internal/store/migrations`, both engines | 174 cases in 2 packages, every one as expected; `decision_context_missing` fails `TestDecisionContextMissing`, and `insert_only_null` and `redaction_trigger` fail `TestInsertOnlyRefusesNull`, on both; the two ok* cases are `supersede_once`'s, older than this batch |
| `gofmt -l .`; `go vet ./...` | silent |
| `scripts/check-api-drift.sh` | none; 157 operations |
| `go test -run '^TestImportGraph$' ./internal/app` | ok |
| `npm ci`, `npm run typecheck` (web) | clean |

## Commits

| Commit | What |
|---|---|
| cf367020 | BAT-119's follow-ups: the closers and marks; `TestQuestionMaxIsTheSchemas` |
| a83b3660 | BAT-121: migration 11201, `TestInsertOnlyRefusesNull`, guard `insert_only_null` |
| ac1166e5 | BAT-120: `context_missing`, the seed's agent rules, the template's hint, the API reference, fixtures |
| d77cc00d | this record |
| ce83d7dd | the API reference: decision.record never sends `context_missing` |
| 30adfa3f | review, R328: `pictures_missing`'s fix; an agent's sent whole after the fitted reply; the API reference's decision.raise row |
| 2e5641f7 | review: the seed's agent rules name a decision's context, and an option that changes nothing shows how things stand today |
| this commit | the review |

## Review

Reviewed `eeb05bcd..ce83d7dd`, against the brief and R328.

**Direction.** The three cards are built as asked, and the two calls the lane left open went as R328 rules: `option_pictures_uneven` is not a second code, and `context_missing` stays out of the agent-check counts. 11201 sits above the last released (11200) and below design documents' 11300. Nothing is off direction.

### Findings

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | medium | R328: `pictures_missing`'s fix did not say that an option that changes nothing shows a picture of how things stand today, and an agent's was fitted with the reply, so over the budget it lost its detail | applied at 30adfa3f (below) |
| 2 | low | The seed's agent rules: "Its context" followed a line about the question, so "its" read as the question's; and the pictures line left out the view of today that `pictures_missing`'s fix asks for | applied at 2e5641f7: "A decision's context holds…"; "…every option has the same views, an option that changes nothing shows how things stand today, and…"; 748 characters, 1,252 left for an admin's own |
| 3 | low | The API reference's decision.raise row named only closing quotes and brackets after "?", not the marks and closers cf367020 added, and said nothing of `pictures_missing` | applied at 30adfa3f |
| 4 | low | The lane's runs left out `internal/redact`, whose redactions are the writes 11201's triggers must still pass | in this review's `-race` run; slice 4's demo redacts an answer's comment and passes |
| 5 | low | "❓" followed by the emoji variation selector (U+FE0F), as some keyboards send it, still warns `question_cut`: a warning that should not be, never a missed one | not applied; for a later batch |
| 6 | low | No test fails if an agent's `pictures_missing` is fitted rather than sent whole: every reply that draws it in the tests fits the budget either way | not applied; a fold lane's test (an agent raise over the budget with uneven pictures) |

**R328, applied (30adfa3f).** `pictures_missing`'s detail is the options that have pictures and those with none, then `PicturesFix`: "Every option shows the same views, and an option that changes nothing shows a picture of how things stand today." For an agent, `agentWhole` takes it out of the warnings before `fitRaise` or `fitAmend` and appends it after, so it is sent whole and keeps its place before `pictures_linked` (spec 112 reads that order). A person's stays where it was and is fitted with the rest of the reply: it carries the new text when the reply fits, as it does in `TestDecisionPictureWarnings`' record, and loses its detail first when it does not, as before. decision.record is a person's (web session) only, so it keeps the fitted path. Red first: `TestDecisionPictureWarnings`, asserting the fix on an agent's raise ("B with none") and amendment and a person's record, failed on both engines with the old words; green after. Its budget check now leaves out every warning sent whole.

### The brief's questions

1. **11201.** Read whole. An SQLite or PostgreSQL database migrated to 11200, then to the end by a second provider, has exactly the objects a fresh migrate has: 119 in `sqlite_master`, and 17 triggers and functions in `pg_trigger` and `pg_proc`; 11201 changes `decision_answer_no_update` and `event_no_update` on SQLite and `decision_answer_update_marker_only` on PostgreSQL, nothing else (a scratch probe, not kept). No later migration touches the three. Redaction's marker passes for the answer's text, comment, reasoning, a picture's caption and alt, and the event's payload (`TestInsertOnlyRefusesNull`'s control, and slice 4's demo); `internal/redact` passes under `-race`. `TestReleasedMigrationsUnchanged` passes, and 11201 is not in its list.
2. **context_missing.** Agents only (`c.Actor.Kind`); never refused, under `agent_checks: refuse` too; appended after the fitted reply, after `question_cut`. An amendment warns on the stored context after it applies, so one that adds a context does not, and one that leaves it empty does. Blank is empty (`strings.TrimSpace`): a context of spaces shows nothing, so warning it is right, and the review's blank-context mutant shows the test holds it. Only the raiser amends, so a person's amendment of an agent's decision is never warned.
3. **The seed's rules.** Read as an agent: each line now names its subject; each says what Baton does (the question's 300 characters and its "?", the context, the options' images with captions, `recommendation` with its reason). No history (R114). 748 characters of 2,000.
4. **question_cut's closers.** "? \"", "?**", "？」", "？）", "‽" and "❓" end a question. Spaces and closers are trimmed together from the right only, and the 300-character mid-word test runs before it, so a cut question still warns; a question with no mark before its closers still warns. See finding 5.
5. **Specs 112 and 122**, against a baton built from this tree with its UI (`npm run build`, then `CGO_ENABLED=0 go build`), SQLite: 10 passed, 4 skipped. 112's four tests are `@desktop`, so the phone project leaves them out; 122's three ran on both; the four skipped are 122's screenshot tests, which run only in the screens pass.
6. **The demos.** The agent raises with no context draw `context_missing` last; `slice-4.sh:640` reads `warnings[0]` on a raise whose options show the same views, so it is still `pictures_linked`. No other demo, upgrade world or the soak reads a warning. `demo/slice-4.sh --engine sqlite`: passed, eleven steps.

### Mutants

Each restored from a saved copy and proved with `cmp`:

| Mutant | Killer |
|---|---|
| `pictures_missing`'s old words back | `TestDecisionPictureWarnings`: "B with none", "the amendment", "the record", both engines |
| `context_missing` not sent when the context holds only spaces (`TrimSpace` dropped) | `TestDecisionContextMissing`, "an agent's raise with a blank context", both engines |
| 11201's SQLite `event_no_update` without its `IFNULL` | `TestInsertOnlyRefusesNull`, SQLite: "an event's payload set to three other keys", "an event's marker without its reason" |
| A seed rule taking the seed past `AgentRulesMax` (2,081 characters) | `TestArcWorkflowValidated` (internal/workflow); `TestWorkspaceCreate` and `TestWorkspaceNotInSession` (internal/workspace) |

### Checks

The lane's results are reconciled from its evidence (its run was not under `-race`, and left out `internal/redact`); each check here was gated by the load wait (16).

| Check | Result |
|---|---|
| `go test -race -count=1 -timeout 40m`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), at 30adfa3f: internal/decision, store/migrations, app, api, workflow, template, redact | 7 ok, no race reported; internal/decision 823.2 s, internal/redact 461.3 s |
| The seed's readers after 2e5641f7: internal/workflow; `TestWorkspaceCreate`, `TestSessionStartAgentRules`, both engines | ok |
| `scripts/guard-check.sh ./internal/decision ./internal/store/migrations`, both engines, at 2e5641f7 | 174 cases in 2 packages, every one as expected; the two ok* are `supersede_once`'s, as before |
| The upgrade probe: 11200 then 11201, against a fresh migrate, both engines | identical: SQLite 119 objects, PostgreSQL 17 triggers and functions |
| Specs 112 and 122, desktop and phone, SQLite | 10 passed, 4 skipped (the screens pass's) |
| `demo/slice-4.sh --engine sqlite` | passed |
| `gofmt -l .`; `go vet ./...` | silent |
| `scripts/check-api-drift.sh` | none; 157 operations |
| `go test -run '^TestImportGraph$' ./internal/app` | ok |
| `npm run typecheck` (web) | clean |

**Verdict: merge.** Findings 5 and 6 are for a later batch; neither blocks.
