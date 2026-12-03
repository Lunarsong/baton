# Hotfix batch 19: agents ask where people answer (BAT-102, R297)

Product-wide (R147): every workspace's agents, its config, its Lint page and session.start.

Recorded Sat  7 Nov 2026 13:59:48 GMT.

## Premise

Confirmed at ea83cb4e (slice 3's head 22649da8 merged with phase-2-build), before any change. Only what this batch changes.

- **Entries and hand-offs.** `entry.append` writes both (`internal/entry/append.go`): a hand-off is type `handoff` (`internal/api/entry.go:22`), whose text may be only its fields `stopped_at`, `next` and `work` (`EntryAppendIn`, `internal/api/entry.go:245-258`). The reply's warnings are built last (`append.go:590-610`): question_open for an agent's note (R209, `internal/entry/questionopen.go:30-93`, agents only by `c.Actor.Kind != core.KindAgent`), then bare_attachment (`internal/ticket/bare.go:63-100`), then unknown_mention. Mentions resolve against the workspace's members at `internal/entry/mention.go:41-77`.
- **Summaries.** `summary.update`'s Apply (`internal/ticket/summary.go:577-593`); its reply, `SummaryUpdateOut` (`internal/api/summary.go:102-111`), has no warnings. The texts are goal, status, next_step and notes (`internal/api/summary.go:18-25`).
- **Decisions.** decision.raise's Apply adds pictures_linked and bare_attachment after `resolveDecision` writes the decision's `attachment_ref` rows (`internal/decision/raise.go:540-553`); decision.amend's do the same (`internal/decision/lifecycle.go:151`, warnings at `:313-322`). About-tickets are `decision_about` (`internal/decision/about.go:90-109`). An attachment's ticket, author and time are `attachment.ticket_id`, `created_by`, `created_at` (`internal/store/migrations/08100_attachment.sql:47-75`).
- **Codes.** Every code is listed in `internal/problem/codes.go`'s table; `problem.New` panics on one not listed (`:283-295`). A write's Apply that returns an error rolls its transaction back (`internal/core/write.go:569`), so a refusal after the rows are written stores nothing.
- **session.start.** Bound at `internal/identity/session.go:40`; after its command commits, `startDigest` reads the digest (`internal/identity/digest.go:84-103`, `DigestBudget`). `SessionStartOut` (`internal/api/connection.go:355-370`): the session's part is fitted to 1 KB; the digest has its own 6,144 bytes. The CLI prints the digest at `internal/cli/session.go:284`.
- **Config.** `workflow.Config` (`internal/workflow/config.go:12-60`), validated by `workflow.Validate` (`internal/workflow/validate.go:74`); a new workspace starts from `workflow.Basic()` (`internal/workflow/basic.go:38`). Stage 4 lints every lint-tagged string of a write's input (`internal/core/stages.go:1131-1150`), so a `lint:"text"` config field is linted as the config's other text is.
- **Lint page.** `web/src/pages/AdminLint.tsx` (`AdminLintPage`, `:200`; panels `MarksPanel` `:113`, `ScanPanel` `:434`); its design is `docs/design/blend/lint.html`.

### Plan

1. ask_as_question: a pure detector beside mdref's mention and code readers (`internal/mdref/ask.go`), its corpus `internal/mdref/testdata/asks.json`; the workspace-aware check in `internal/ticket/ask.go`, called from entry.append (note and hand-off) and summary.update, agents only.
2. pictures_not_in_decision after `resolveDecision` in raise and amend.
3. agent_checks warn or refuse; refuse returns the warning as a 422 refusal, and the rollback stores nothing.
4. agent_rules in the config, the seed, session.start and the CLI; the Config page.
5. Lint counts: each kept warning recorded in a new table, read per agent over 7 days.

### Verification standard

Each behaviour has a test red without its change. Go tests on SQLite and PostgreSQL; the four mutants of the brief each killed by a named test and restored with cmp.

## Parts built so far

1. **ask_as_question** (3f4c64cd, 7f570503). `mdref.Asks` (`internal/mdref/ask.go`) blanks code (mdref's own code ranges), block quotes, quoted words and web addresses, splits the rest into sentences, and keeps each one ending in "?", or saying it goes ahead unless told otherwise, that names a person by @handle or says "you" on a person's ticket; a sentence naming only agents asks an agent. The kind picks the fix: an answer to that person's open question, a decision with a default, a decision for choices ("or", a numbered list), else a question. `ticket.AskWarning` (`internal/ticket/ask.go`) gives it the workspace's people among the handles named, the ticket's person (an assignee, else the filer) and the people's open questions, agents only; entry.append calls it for a note and a hand-off (body, fields.stopped_at, fields.next), summary.update for goal, status, next_step and notes. The corpus is `internal/mdref/testdata/asks.json`, made-up texts in Project A.
2. **pictures_not_in_decision** (84eeb257), `internal/decision/missing.go`, after the decision's references resolve, in raise and amend.
3. **agent_checks.** `ticket.AgentChecked` refuses, 422 with each warning as a violation, when the config says refuse (the rollback stores nothing); otherwise it records the warning in `agent_check` (migration 11200, after arcs' 11100 to 11102, R298).
4. **agent_rules** in the config, at most 2,000 characters, linted as text; `workflow.Basic` seeds R297's two rules.

Tests, red runs and mutants: TestAsks was red as a build failure before `Asks` existed; TestAgentChecksRefuse was red (500, the code undeclared on entry.append) before register.go declared it. Each mutant below was killed and its file restored, `cmp` equal.

| Mutant | Killed by |
|---|---|
| the detector ignores code spans | TestAsks/a_question_in_a_code_span, you_in_a_code_span, a_question_in_a_fence |
| a person's note is warned | TestAgentNoteAsksAPerson, TestAgentHandoffAndSummaryAsk |
| the 6-hour window dropped | TestPicturesNotInDecision |
| refuse acts as warn | TestAgentChecksRefuse |

Not yet: session.start and the CLI, the Config page, the Lint counts, the docs, the shots and the checks.

## R298's changes

- **Migration 11200.** `agent_check` is `11200_agent_check.sql`, after arcs' 11100 to 11102; the release guard passes (above 11007), and the upgrade tests' `next` lists stay prefixes. Its columns (ids and a code) are exempt from redaction, `agent_check.*`; `TestRedactionCoverage` was red without it, five columns unclassified.
- **Counting the new warning.** `TestDecisionBareAttachmentIDs` counts `pictures_not_in_decision` after the three `bare_attachment` warnings, naming the picture its decision names bare. `TestDecisionPictureWarnings` counts it where a decision leaves impl-1's pictures uncited (two, then three), and checks the acknowledgement less that warning against 512 bytes, since it is sent whole after the budget, as `bare_attachment` is. Specs 112 and 122 count it the same way.
- **Refusals within 1,536 bytes.** Under `agent_checks: refuse`, `ticket.fitAgentRefusal` leaves out the violations after the first, from the last, counted under `omitted`, then cuts the first's detail only if it is still over. `TestAgentChecksRefusalFits` (a hand-off asking in its body, stopped_at and four next steps, three-byte script with escapes) was red without the fit at 8,149 bytes; `TestPicturesNotInDecisionRefused` (seven fresh pictures with long names) at 7,157 bytes.
- **Agent rules at session start.** session.start gives an agent `agent_rules`: each acting workspace's rules, whole, by workspace key, within 8,192 bytes; one that does not fit is listed with `cut: true` and the fix `baton call config.get ws=KEY gives its agent_rules whole`. `baton session start` prints them after the digest.

## R299 to R301's changes

- **Agent rules built cut-first (R301).** session.start lists every acting workspace with rules cut first, then gives each its rules whole, in workspace-key order, while the list still fits 8,192 bytes (ff2c207d). The list goes to agents' sessions only (R299). `TestGoldenSizes` measures it at 50 workspaces: the earlier whole-first build gave 10,581 bytes there. `TestSessionStartAgentRules` (PA whole, PB cut with the config.get fix, a person's session without rules) and `TestSessionStartPrintsAgentRules` (the CLI) were red by their mutants, each restored with `cmp`.
- **The warnings' bounds (R299, R301).** `ticket.FitAgentWarnings` (`internal/ticket/askfit.go`) keeps at most `most` warnings, then leaves out those after the first, from the last, while they come to over 1,024 bytes, the last kept saying how many more were found; only then is the first's detail cut. `ticket.AgentChecked` fits them to 3 once the write is kept (R307). Each ask's fix holds the asking sentence as the warning gives it, 160 characters at most, with no length limit of its own (R307); the warning quotes the sentence to 80 characters. The decision fixes drop `kind` (the config's `agent_default_kind` applies); the decision's idempotency key is `<ticket>:decision`, the decision with a default's the ticket's number and `:def` (R307). pictures_not_in_decision lists at most 6 pictures by their cite lines (names cut to 24 characters), the first also as an images entry, then "And N more: baton call attachment.list key=<ticket> lists them" (or "on N tickets ... those on the first"), fitted to 1,024 bytes.
- **Where they are sent.** After the fitted reply, as bare_attachment is, with no change: `internal/entry/append.go` appends the ask warnings after bare_attachment's; `internal/decision/raise.go` appends pictures_not_in_decision after `fitRaise` and bare_attachment's; `internal/ticket/summary.go` appends the ask warnings to its reply's.
- **Measured fix lengths** (`TestAskFixBounds`, a 160-character sentence, R307): at a handle like dev-1 and a key like PA-12, the question, answer, decision and decision-with-default fixes are 302, 341, 404 and 476 characters, their warnings 541 to 832 bytes; at the schema's longest values (a 40-character handle, a 10-character workspace key with an 18-digit number), 420, 389, 495 and 559, their warnings 729 to 985 bytes. One warning fits the 1 KB in ASCII; two decision warnings come to over it, so the 1 KB, not the 3, binds first. A sentence in a three-byte script with `<` and `&` (six bytes each, escaped) can take one warning over 1 KB alone; then its detail is cut, as R299's fit says, which R307 accepts.

Tests and red runs:

| Test | Red run |
|---|---|
| TestAskFixBounds (ticket, internal) | with ask.go at its earlier state: the ordinary fixes 302, 341, 424 and 504 characters, the longest 420, 550 and 630 |
| TestPicturesNotInDecisionBounded (decision, both engines) | with missing.go at its earlier state: one warning of 3,065 bytes, five pictures listed |
| TestAgentHandoffAsksBounded (entry, both engines) | with AskWarning's fit removed: five warnings |
| TestAgentChecksRefusalFits | changed: the rest are counted under omitted or as the last kept says, since the fit now counts them first |

| Mutant | Killed by |
|---|---|
| AskFixMax 3,000 | TestAskFixBounds |
| AskWarningsMax 99 | TestAskFixBounds (five short asks) |
| AgentWarningsBudget 1 << 20 | TestAskFixBounds |
| AskWarning without its fit | TestAgentHandoffAsksBounded |
| picturesListed 7 | TestPicturesNotInDecisionBounded |
| AskWarning fitting to 99, not 3 | survives: equivalent, since four ask warnings never fit 1 KB (each is over 250 bytes); the 3 is pinned by TestAskFixBounds |

Checks for this step: gofmt clean; go build ./...; go vet on ticket, decision, entry; ticket, entry, decision and mdref whole on both engines, ok. TestBareAttachmentIDs failed once on its own: a random attachment id in a web address matched the secret-entropy lint, a flake that passed on the rerun.

## The API reference and the Config page

- **The API reference** (`docs/phase-1/api-reference.md`): session.start's row and C2's "Session-start agent rules" (8,192 bytes, cut first, key order, agents only); entry.append's and summary.update's rows give ask_as_question with its bounds; decision.raise's gives pictures_not_in_decision; C2's "Agent-check warnings" (1 KB in all, 3, 6, no length limit of a fix's own, a refusal counting every one found); section B's two 422 codes; E2's config agent fields.
- **The Config page's agent rules** (`web/src/pages/AgentRules.tsx`), a panel between the JSON and the decision authority, in the Config page's panel style: the rules in a text area with its count of 2,000 characters, the checks in a select (Warn, Refuse) with what each does, and Save agent rules, which sends config.change with the whole config as read and those two fields changed. Save waits over 2,000 characters, with no change, and while the JSON holds unsaved edits; a member reads them with no foot. `AgentRules.test.tsx` (3 tests) was red by two mutants, each restored with `cmp`: the select's choice not sent (the save test), and the count no longer stopping Save (the limit test).

## R302, R303 and R307's changes

### Premise (confirmed in the code)
- **R307.1, a fix's own limit.** `internal/ticket/askfit.go:11-24` declares `AskFixMax` (300) and gives 400 and 425 in its header; `askFix` (`askfit.go:34-49`) cuts the asking sentence to fit it, else QUESTION or ANSWER stands in. Its callers are `internal/ticket/ask.go:136`, `:149` and `:156`; the decision fixes' idempotency key is `key + ":decision"` (`ask.go:151`). `TestAskFixBounds` (`internal/ticket/askfit_internal_test.go:23`) pins 300, 400 and 425.
- **R307.2, a refusal's count.** `AskWarning` returns `FitAgentWarnings(out, AskWarningsMax)` (`ask.go:122`), and its callers pass that fitted list to `AgentChecked` (`internal/entry/append.go:623`, `internal/ticket/summary.go:608`), which refuses with `len(vs)` found (`ask.go:213`), so a refusal of 6 says 3 at most, the last kept with "they show once these are fixed". `picturesNotInDecision` fits its one violation before `AgentChecked` too (`internal/decision/missing.go:127`; `raise.go:557`, `lifecycle.go:327`). `TestAgentChecksRefusalFits` (`internal/entry/ask_test.go:211`) accepts either form.
- **R307.3.** `TestBareAttachmentIDs` (`internal/entry/bare_test.go:76`) puts the log's random attachment id in `https://example.org/<id>`; a random id that holds a keyword of the secret-entropy rule (`internal/lint/entropy.go:34`) makes the address a secret-looking candidate.

### Plan
- R307.1: the fix is the command around the asking sentence as the warning gives it (160 characters at most, `askSentenceMax`); `AskFixMax` and `askFix` go. The decision with a default's idempotency key is the ticket number and a short suffix, distinct from the plain decision's.
- R307.2: `AskWarning` returns every warning; `AgentChecked` decides first, then fits: under refuse every violation goes to `fitAgentRefusal`, which counts the rest under `omitted`; otherwise it records them and returns them fitted for the reply.
- R307.3: a fixed attachment id in the example address.

### Verification standard
Each behaviour's test red on the head before the change and green after, on both engines (single tests while arcs' check-all runs); the 3-warning cap and the 1 KB are pinned, no per-fix number.

### R307's fix and tests
- **No length limit of a fix's own.** `AskFixMax` and `askFix` are gone from `internal/ticket/askfit.go`; each fix's command holds the asking sentence as the warning gives it (`ask.go`, `askSentenceMax`, 160). The decision with a default's idempotency key is `<number>:def`; the decision's stays `<ticket>:decision`, so the two never meet. The 3-warning cap and the 1 KB in all bind. `TestAskFixBounds` pins the sentence, the ticket, the addressee and both keys in each fix at ordinary and longest values, at most 3 warnings in at most 1,024 bytes with the first's command whole. Red on the head: the longest values' fixes had the sentence cut or given way to QUESTION, the default's key was `<ticket>:decision` (`hotfix-28-work/lane/r307/red-askfix.txt`).
- **A refusal counts everything it found.** `AskWarning` and `picturesNotInDecision` return every warning found; `AgentChecked` decides first and returns the fitted warnings only when the write is kept; under refuse, every violation goes to `fitAgentRefusal`. The four callers (`entry/append.go`, `ticket/summary.go`, `decision/raise.go`, `decision/lifecycle.go`) send what it returns. `TestAgentChecksRefusalFits` is strict again (the rest under `omitted`) and adds "6 found" in the headline and no violation with a warning's wording. Red on the head: a 1,443-byte refusal with no `omitted`, its last violation saying "more found there" (`red-refusal.txt`).
- **TestBareAttachmentIDs' fixed id.** Its address holds `at_00000000000000000000000000`. A probe of the quiet note (`r307/bare-probe.txt`, not committed): with random ids, 184 and 135 of 200,000 trip the secret-entropy rule; a fixed id of ordinary entropy still tripped 25, a keyword (PWD) in the random alt-text id within 20 characters of the address; the low-entropy id, 0, and it cannot, being under the rule's entropy threshold.
- Green, both engines: `TestAskFixBounds`, `TestAgentNoteAsksAPerson`, `TestAgentHandoffAndSummaryAsk`, `TestAgentHandoffAsksBounded`, `TestAgentChecksRefuse`, `TestAgentChecksRefusalFits`, `TestBareAttachmentIDs`, `TestPicturesNotInDecision`, `...Refused`, `...Bounded` (`r307/green.txt`).
- **agent_rules through config.change** (`TestConfigAgentRulesRoundTrip`, `internal/workspace/workspace_test.go`; both engines): a new workspace has the seeded rules and no checks; 2,000 characters and refuse are stored and read back whole; 2,001 characters is 422 config_invalid on agent_rules; agent_checks never is 400 validation_failed (the schema's enum); an email address in the rules is 422 redaction_lint; nothing refused is stored. A test of behaviour already built: its red run is a mutant, the limit off by one (killed, both engines); a second, the `lint:"text"` tag dropped, survived, and is equivalent: `lintFields` (`internal/core/stages.go`) lints a string with no class as text. Each restored and proved with cmp (`r307/roundtrip.txt`).
- **agent_rules is linted** (the coordinator's ruling): the test adds rules holding a local path and a token, each 422 redaction_lint on agent_rules. The mutant that skips the field, `lint:"secret"`, is killed (`hotfix-28-work/lane/r302/lint-mutant-secret.txt`); green on both engines (`r302/lint-green.txt`).

### R302's fix and tests
- **Basic ships with review_by_other off.** `workflow.Basic()` (`internal/workflow/basic.go`) and its header, and the worlds' fallback config (`internal/apitest/basic.go`), have no review_by_other on in-review to awaiting-approval. A workspace that has it keeps it: the seed changes no stored config (it runs on an empty database only), and no migration does. `TestBasicSeedMatchesDesign` pins the edge without it; red on the head (`r302/basic-red.txt`: the edge's guards differ), green after.
- **Tests of the rule turn it on.** `World.ReviewByOther(t, ws)` (`internal/apitest/reviewfirst.go`) ticks it on that move of a world's workspace, as an admin would; the BASIC world stays `workflow.Basic()`. Its users: `TestReviewByOther` (ticket), `TestNeedsReview` and `TestNeedsReviewPeople` (needs); `TestReviewByOther` (workflow) sets the guard on its own copy of Basic. Each was red after the flip and green with it (`r302/dependents-after-flip.txt`, `r302/dependents-green.txt`, both engines). `TestPendingGuardsSlice3`, `TestTicketMoveProposal` and `TestMoveProposalNeedsReview` pass either way. The README's Reviews line says an admin ticks the guard per move.

### R303's fix and tests
- **The move picker offers "Move without that review".** `reviewConfirmable` (`web/src/lib/approvals.ts`) is true when a move's refusal is review_required and nothing else, and its who_can names the viewer's handle; `MoveFlow` (`web/src/components/MoveFlow.tsx`) then opens "<key> needs a review first", saying why, with Cancel and "Move without that review", which sends the move again with `confirm_review: true`. Any other refusal shows as before. Agents never get it: the web is a person's, and the server refuses confirm_review from anyone but a person in a web session.
- Vitest (`approvals.test.ts`, "offers a move past a required review only to a person its who_can names"): red on the head, `reviewConfirmable is not a function` (`hotfix-28-work/lane/r303/vitest-red.txt`); green after (`r303/vitest-green.txt`, 46 of 46 in its two files). Typecheck clean.
- Playwright `141-move-past-review.spec.ts` (desktop and phone): the lead ticks the rule on PA (`withReviewByOther`, `web/e2e/support/claims.ts`), takes a ticket to in-review, is offered the move, cancels, then moves past on the record (`self_reviewed: true` in the event). `badgeWorld`'s self-reviewed ticket ticks the rule the same way. 141, 100, 113 and p29 passed on desktop and phone (`r303/pw-r302-r303.txt`, 10 passed); 141 again with 142 and 143 (`step7/pw141-143-green.txt`, 6 passed). No Playwright red run for 141; its red is the Vitest one.

## The Lint counts read and panel (R297)
- **The read.** `agent_check.counts` (`GET /v1/workspaces/{ws}/lint/agent-checks`, `internal/workspace/agentchecks.go`): each agent warned in the last 7 days, most warnings first, its `ask_as_question` and `pictures_not_in_decision` counts exact, with its 10 newest places; budget `core.PageBudget` 8 KB, fitted by `core.FitPage` under the `page_bytes` guard, with `cut` counting the agents left out. `TestAgentCheckCounts` on both engines (`step5/counts-green.txt`); red with the guard off, 11,177 bytes past 8,192 (`step5/counts-red-guard-off.txt`). Its decision place is a raised decision, so the `PA-D<n>` key is read through the join: red with the key unset, both engines (`step6/red-runs.txt`).
- **The panel.** The Lint page's Agent checks (`AgentChecksPanel`, `web/src/pages/AdminLint.tsx`), under Paths on hosts and built as that panel is: per agent, Asks in notes and Decisions without pictures, each count followed by its places as links (`checkPlace`: an entry to `/t/KEY#entry-ID`, a summary to `/t/KEY`, a decision to `/d/KEY`) and "and N more" past them; the agents cut are counted under the table; no agent warned is an empty state. `lint.html` has no section for it, so it follows the page's table panel (Allowed, Paths on hosts) at 1280, and the page's phone rules at 390.
- Vitest `AdminLintChecks.test.tsx` (3): red without the panel, `checkPlace is not a function` (`step6/red-runs.txt`); green (`step7/vitest-green.txt`). Playwright `142-lint-agent-checks.spec.ts`, desktop and phone: an agent's note asking @lead warns, and the Lint page counts it with a link to the note, which opens it; red against the binary without the panel (`step7/pw142-red.txt`), green after the rebuild (`step7/pw142-green.txt`).
- Playwright `143-config-agent-rules.spec.ts`, desktop and phone: an admin edits the agent rules and sets the checks to Refuse on the Config page; config.get returns both and a reload shows them. Red against a build whose save keeps the stored rules (`step7/pw143-red-mutant.txt`).

## The README and the Windows guide
- `README.md`: `agent_check.counts` beside `lint_mark.list`, and *When an agent needs a person*: the two rules, `agent_rules`, both warnings and their fixes, the 3-warning and 1 KB caps, `agent_checks: refuse`, a person never checked, the Lint page's counts.
- The Windows agent guide (outside the repo, not committed; `.bak-pre-b19` kept): a "When you need the owner" box above step 5's claim bullet.

## Captures
`hotfix-28-work/lane/shots/INDEX.md`: lead's view in Project A. The Lint page's Agent checks at 1280 and 390, Slate light and Graphite dark, beside `lint.html`'s Allowed panel; the Config page's agent rules at 1280; the move picker's "Move without that review" at 1280; the warnings the real calls returned, as text, in `warnings.json`.

## Part B: R305 and R306 (BAT-107, BAT-108, BAT-109)

### Premise (confirmed in the code)
- **review_by_other is a bool** (`internal/workflow/config.go:414`), read as one at `internal/workflow/evaluate.go:397` (the refusal) and `:475` (next_transitions' "review"), `internal/ticket/review.go:84` (`reviewGated`), `internal/ticket/transition.go:344` (the event's review), `internal/ticket/reviewneeds.go:64`, `internal/seed/module.go:147` and `internal/apitest/reviewfirst.go:39`. `reviewedByOther` (`internal/ticket/review.go:27-71`) counts a READY review whose author held no claim since the work began, by `claim.actor_id`. A claim records its session (`internal/store/migrations/11000_claim.sql:21`) and a review entry its author's session (`author_session_id`, written by review.submit at `internal/entry/review.go:156`), so "session" needs no schema change.
- **The config is reflected into the API's schema** (`ConfigChangeBody.Config workflow.Config`, `internal/api/workspace.go:163`), which huma checks before `workflow.Validate` (`internal/workflow/validate.go:74`) sees it, and workflow may import only problem (`internal/app/importgraph_test.go:45`). huma gives an interface type a schema that takes any value, so review_by_other's Go type is an interface, and the HTTP layer describes it as one of a boolean and "session" (`internal/httpapi/huma.go`, `boolOrWords`): the schema check refuses any other value over HTTP with 400 validation_failed naming the field, and `Validate` refuses it with the config's own 422 config_invalid wherever a config reaches it without that check.
- **The server already holds several live sessions on one connection.** session.start (`internal/identity/session.go:288-357`) ends none, and the connection view counts them (`internal/identity/connection.go:1279`, `LiveSessions`). One session per host is the CLI's: `<config>/session.json` (`internal/cli/configdir.go:35`), which `--replace` ends (`internal/cli/session.go:300`, `releaseHeld` at `:514`). Nothing bounds a connection's live sessions today.
- **The CLI's one session file.** `configDir` is `struct{ path string }` (`internal/cli/configdir.go:109`), made only by `Globals.configDir` (`:113`) and by `wait.go:250`'s literal; the constant `sessionFile` names the file at `configdir.go:35`, session start writes it at `session.go:255`, `--replace` ends what it holds through `releaseHeld` (`session.go:300`), and `baton call` reads it at `call.go:406`. A name carried by `configDir` reaches each of them. session.start's refusals are in its `Authorize` (`internal/identity/session.go:65`), where the bound goes, counted as the connection view counts live sessions (`connection_id = ? AND ended_at IS NULL`).
- **next_transitions lists the review but not the claim.** `workflow.Next` adds "review" (`evaluate.go:475`) and nothing for the claim the move refuses without (`:365-370`); `internal/ticket/read.go:99` builds the facts without `HoldsClaim`, which only the move sets (`transition.go:182-188`).

### Plan
- review_by_other takes true (another actor, as before) or "session" (another session); the review the move passes on is chosen by its edge's kind; the refusal's fix names the kind.
- session.start refuses a connection's live session past a named bound; the CLI keeps a named session beside `session.json`, and `baton call --session NAME` acts as it.
- next_transitions' needs gain "claim", for an agent, as the move judges it.
- Then answer_as_note, You asked's Accept on a reply, Ask's To, the Lint places, and the docs.

### Verification standard
Each behaviour's test red on the head before the change and green after, on both engines (single tests while arcs' check-all runs); the four mutants restored and proved with cmp.

### review_by_other's two kinds (R305)
- **The fix.** `Guards.ReviewByOther` is `any` with a doc tag, as `no_open.items` is; `ReviewKind()` reads it as `actor` (true), `session` ("session") or none (`internal/workflow/config.go`), and `Validate` refuses any other value under `workflow.transitions[i].guards.review_by_other` (`validate.go`). `reviewedByOther` (`internal/ticket/review.go`) finds one review per kind, the newest first: under true, by an actor that held no claim since the work began; under "session", by a session that held none (`claim.session_id`), a review naming no session judged by its actor. `Facts.ReviewedBySession` and `Facts.Reviewed(kind)` let the refusal and next_transitions judge the edge's kind; the move's event names the review of that kind (`transition.go`). The refusal's detail says "from a session that has not held" under "session"; `reviewFix` gives review_required's fix for both kinds, the "session" one naming a second session. The review's author, session and host were already on its entry view (`internal/entry/model.go:218`). The README's Reviews line says both kinds.
- **Tests.** `TestReviewBySession` (`internal/ticket/reviewsession_test.go`), both engines, a sub-test per kind: the claim holder's own review never counts and next_transitions still lists "review"; the refusal says which kind; the agent's second session's review names its session and host, is refused under true, and passes under "session", the event naming it. `TestReviewByOtherValues` (`internal/workflow/reviewby_test.go`): true and "session" read back as written with their kinds; "actor" and 1 are violations. `apitest`'s `ReviewByOtherAs` and `SecondSession` serve them. Red on the head: the "session" sub-test, a config the server could not read (500 on ticket.create; `hotfix-28-work/laneB/item1/red-ticket.txt`); the true sub-test pins the behaviour as it was. Green on SQLite (`item1/green-sqlite.txt`) and PostgreSQL (`item1/pg-and-mutants.txt`), with TestReviewByOther, TestTicketMoveProposal and TestMoveProposalNeedsReview.
- **Mutants** (`item1/mutants.txt`, each restored and proved with cmp): "session" acting as true (a session review counted only when its actor held none) and a claim-holding session counted, each killed by `TestReviewBySession/session`. A first pair that left a variable unused did not build and is not counted.

### next_transitions' claim (BAT-109)
- **The fix.** `workflow.Next` adds "claim" for an agent whose session lacks the live claim on a move Evaluate's requires_claim refuses without it (`evaluate.go`); `ticket.get` sets `HoldsClaim` from the caller's session (`internal/ticket/read.go`). The need keys are named in `Target.Needs`' doc (the API reference) and the README: `fields.<name>`, a summary section's name, `summary`, `handoff`, `items`, `reason`, `claim`, `review`.
- **Tests.** `TestNextTransitionsNeedClaim` (`internal/ticket/nextclaim_test.go`), both engines: the claim holder's session needs no claim, the same agent's second session does, a person never does. Red on the head (`item4/red.txt`: the second session's needs had no claim). `TestRequiredFieldsAllReportedAtOnce` and `TestRequiresSummaryEdit` now give their agent the claim, since their needs are about other things. Green: workflow and ticket on SQLite (`item4/green-sqlite.txt`, the whole ticket package), ticket's three on PostgreSQL (`item4/green-pg.txt`).
- **Mutant** (`item4/mutant-claim.txt`): next_transitions dropping the claim need, killed by `TestNextTransitionsNeedClaim`; restored, cmp.

### The coordinator's rulings on items 1 and 4
- **The tests left unrun.** `internal/needs` did not build after item 1 (`review_test.go` read review_by_other as a bool); it reads `ReviewKind()` now. needs, seed and apitest pass on SQLite and PostgreSQL (`hotfix-28-work/laneB/verify/sqlite.txt`, `pg.txt`, `needs-sqlite.txt`, `needs-pg.txt`); the web typecheck passes (`verify/typecheck1.txt`).
- **review_by_other's schema type.** `boolOrWord` (`internal/httpapi/huma.go`) describes each of `boolOrWords` as `oneOf` a boolean and its word, after every operation is registered, so the served and the generated description agree; `build` fails if the property is gone. `web/src/api/schema.d.ts` types it `boolean | "session"`; check-api-drift is clean. A value outside the two is now refused by the schema check (400 validation_failed, naming the field) before `Validate`'s 422 config_invalid, which stays for a config read without it. `TestReviewByOtherSchema` (httpapi, internal): the description's two kinds, and the schema check passing true, false and "session" and refusing "actor" and 1. Red without `boolOrWord` (`verify/schema-red.txt`).
- **Owed reviews under "session".** `reviewSpace` (`internal/ticket/reviewneeds.go`) leaves out a writer, except an agent when a review edge out of the ticket's state takes "session" (`bySession`): that agent owes the review through another session. A person who wrote the ticket stays left out. `TestNeedsReviewSession` (needs, both engines), a sub-test per kind: impl-1, which held and moved the ticket, owes it under "session" and not under true; lead, a person who wrote its own, owes neither. Red with the bare `wrote[a.ID]` test restored (`verify/needs-session-red.txt`, the "session" sub-test).
- **Comparisons of Guards** (VERIFIED by `verify/ruling5-grep.txt`): no `==` or `!=` on `Guards`, `Transition`, `Workflow`, `Config` or review_by_other, and none of them is a map key. `Guards` and `Transition` hold slices, so no `==` on them compiles. `ReviewKind`'s switch compares the interface with true and "session"; a value of another dynamic type, an uncomparable one included, compares unequal without a panic. `TestReviewByOtherValues` now has `["session"]` and `{"session":true}`: no kind, and refused.
- **The Workflow editor (item 3).** Under the move's review checkbox, a radio group offers "By another session" ("An agent may review its own work in a separate pass.") and "By another person or agent", built with the editor's `Opt` rows (`web/src/pages/workflow/dialogs.tsx`, `.review-by` in `Workflow.module.css`). Ticking the box chooses "session"; unticking omits the guard. `dialogs.test.tsx` (Vitest): ticking chooses another session and the other row writes true; unticking an edge that had true turns the rule off. Red on the head's dialogs.tsx (`verify/vitest-editor-red.txt`: no radio group). Its Playwright spec and capture are not yet built.
- **Deviation.** The lane before edited source with Python and sed; those edits stand. This lane's red variants were copies made with sed, `grep -v` or `git show`, each restored and proved with cmp.

### The coordinator's later rulings
- **Owed reviews leave out a person who did the work, under "session" too** (ruled). A person needs no claim, so no claim history tells their passes apart, and Needs me's Review never shows a person their own work. `reviewSpace` stands as built.
- **review_by_other's 400 validation_failed over HTTP** is accepted in place of a 422 for a value outside true, false and "session".
- **no_open.items** stays as it is. Follow-up: its Go type also takes any value, so the schema check does not hold it to a boolean.
- **Unticking removes the rule.** Spec 144 checks that the draft's change list shows it as a change.
- **The reruns** after the schema change, on 2e7e0618 (`hotfix-28-work/laneB/cont2/rerun1/`): ticket, workflow, workspace and proposal pass on SQLite and PostgreSQL.

### A second session on one connection (R305)
- **The fix.** session.start refuses a connection's session past `api.MaxConnectionSessions`, 8 live sessions, counted as the connection view counts them, with `422 too_many_sessions`, whose fix says to end one with `baton session end` and that a session unseen for 30 minutes ends by itself unless it holds a claim (`internal/identity/session.go`, guard `session_bound`). session.start's summary names the bound. The CLI keeps a named session beside the first: `configDir` carries the name and `sessionFile()` gives `session.json` or `session-NAME.json`, so start, `--replace`, `--rotate`, end, show, `baton call` and `baton wait` act on that name's file alone. The root takes `--session NAME` and `baton session` takes `--name NAME`, one setting; a name is `[a-z0-9-]{1,32}`, and any other is refused before anything is sent. The README's agent section and the Windows guide's step 5 (outside the repository, `.bak-pre-b19b` kept) say how a review lane submits `review.submit` from its own session.
- **Tests.** `TestSessionBoundPerConnection` (identity, both engines): the connection fills to the bound, one more is refused with the count and the fix, nothing more is live, and after one ends another starts; with guard `session_bound` off it fails (`cont2/item2-guard-off.txt`), and guardcases.txt names it for both engines. `TestNamedSessionBesideTheFirst` (cli): `start --name review` writes `session-review.json` and sends only the start, `session.json` stays; `call --session review` sends the review token and a plain call the first; a second start under the name is refused naming its session, `--replace` ends only it; `session end --name review` ends it and leaves the first; four bad names are refused with nothing sent. Red on the head: the server test got 201 for the ninth session (`cont2/item2-red-server.txt`), the CLI test `unknown flag: --name` (`cont2/item2-red-cli.txt`). Green: identity's two on SQLite and PostgreSQL (`cont2/item2-green-server-pg.txt`), cli and problem whole on SQLite (`cont2/item2-green-cli.txt`); check-api-drift clean, the web typecheck passes.
- **Found.** problem's `TestEveryCodeHasStatusFixAndRetryRule` wanted 91 codes; part A's two (ask_as_question, pictures_not_in_decision) made 93, so it failed on the head. It counts 94 now.
- **Follow-up.** `baton enroll` checks only the session under the name it is given; a named session stays live through an enrolment.
- **TestRegistryDeclarations** (api) failed on the branch: part A's `agent_check.counts` was declared but missing from the plan's section 2 list the test reads. It is listed beside `lint_mark.list`; item 2 adds no operation. Green (`cont2/registry-decl.txt`).

### The editor's review choice, in a browser (item 3)
- **Spec 144** (`web/e2e/144-workflow-review-choice.spec.ts`), desktop and phone: an admin opens a move's rules, ticks "A review by someone other than who did the work" and sees "By another session" chosen and the other not, with no sideways scroll; the review's change list names `review by other none → session` and the save (with its confirm) writes `"session"`; reopened, the box and the choice are ticked; unticking hides the choice, the change list names `review by other session → none`, and the saved move has no review rule. 2 passed (`cont2/pw-144c.txt`) against a binary built with the UI at abe56457 plus the spec. Its red is the Vitest run before the editor's change (`verify/vitest-editor-red.txt`); no binary from before ef3c4aea was built.
- **Captures** (`hotfix-28-work/laneB/shots/`, the owner's view as an admin, Slate light, 1280): the move's rules before the box is ticked and after, with "By another session" chosen. Spec 144 now opens in review → awaiting approval, the move the rule is for (the coordinator's ruling).

### The checks left unrun after item 2
On 01efc413 (`hotfix-28-work/laneB/cont3/`): identity whole passes on SQLite (58 s) and PostgreSQL (124 s); cli whole passes on PostgreSQL (50 s). Follow-up (the coordinator's ruling): `baton enroll` checks only the session under the name it is given, so a named session stays live through an enrolment; it is not built here.

### answer_as_note (R306, item 5)
- **The fix.** `ticket.AnswerAsNote` (`internal/ticket/answernote.go`, guard `answer_as_note_warning`): an agent's note on a ticket where a person's question is open, whoever it addresses and whichever agent writes, gets `answer_as_note` on `type`. Its fix is the `entry.append` line with type answer, the newest open question of a person as `fields.target`, the note as the body (cut at 160 characters, then saying so) and the key `KEY:answer:QID`; it names the asker, the question's id, time and words, and counts the other people's questions open. The command is `answerCommand`, which `ask_as_question`'s reply-to-an-open-question fix uses too. `internal/entry/append.go` puts it ahead of the note's `ask_as_question` warnings, so it is the refusal's code and the first warning kept within R299's three; it is the warning about the whole note, and the asks are about its sentences.
- **agent_check** records one row per distinct code a write is warned with (`AgentChecked`), so a note warned with both codes counts once under each. The Lint counts read `answers` as the third count (`agent_check.counts`, `AgentCheckCount.Answers`), and the panel shows it as "Answers sent as notes".
- **answer_as_note replaces question_open when both name the same question** (the coordinator's ruling). `questionOpen` and `AnswerAsNote` each return the question they name, and `append.go` drops `question_open` when they match, so the agent sees one warning, the answer command its fix, and that is the one the Lint panel counts (`question_open` is no agent check and is never recorded). `question_open` still warns where `answer_as_note` does not fire, an agent's question to the note's author, and where the two name different questions.
- **"By any agent" stands, as R306 says** (ruled). Under refuse, the refusal's fix says so beside the answer command: "Send the note as the answer, with the command the refusal gives, or, if it answers nothing, as a status, evidence or a finding; nothing was stored." The violation's detail is the warning's, word for word.
- **answer_as_note first in R299's three slots** is accepted (ruled).
- **An answer from someone other than the addressee leaves the question open** (`answerCloses`), as R209 designed (ruled); You asked's Accept on a reply (item 6, the web lane) closes it.
- **Tests.** `TestAgentNoteAfterAPersonsQuestion` (entry, both engines): impl-2's note after alice's question to impl-1 carries one `answer_as_note`, first, on `type`, naming the question and its words, whose fix is a write the server keeps (201) and leaves alice's question open; impl-1's asking note, with lead's newer unaddressed question and alice's to it open, carries `answer_as_note` naming lead's with one more, `question_open` naming alice's, and `ask_as_question`, and agent_check holds one row for each of the two agent-check codes; a person's note carries none, and an agent's note where only an agent's question is open carries no `answer_as_note`. `TestAnswerAsNoteRefused` (both engines): under refuse the note is refused 422 `answer_as_note`, its violation the warning's detail and its fix naming a status, evidence or a finding; nothing is stored; the same text as a status is kept, and the fix's answer is kept and answers the question. `TestNoteWarnsOfAQuestionOpen` now asks with an agent, rev-1, by handle and by role, for R209's own cases, and ends with lead's question to impl-1: one warning, `answer_as_note`, recorded as `answer_as_note` alone.
- **Red runs** (`hotfix-28-work/laneB/cont3/`, `cont4/`): both new entry tests on the head, no `answer_as_note` (`cont3/item5-red.txt`); `TestNoteWarnsOfAQuestionOpen` with `answer_as_note` wired and `question_open` not yet dropped, both warnings on the note (`cont4/replace-red.txt`); the Lint panel's Vitest on the head, no third column (`cont3/item5-vitest-red.txt`). Guard rows (guardcases.txt) go red with their guard off under the guardtest tag: `answer_as_note_warning` (both tests that read it), `agent_checks_refuse` for the refusal, and `question_open_warning` still (`cont4/guards.txt`).

### The Lint places, 10 of each code (item 8)
- **The fix.** `agent_check.counts` numbers each agent's places by code (`PARTITION BY actor_id, code`), so its row lists the 10 newest of each code and every count above 0 has a link; `answer_as_note` counts as `answers`, and agents are ordered by all three counts together.
- **Test.** `TestAgentCheckCounts` (workspace, both engines): impl-1's decision is older than its 11 newest asks and its answer sent as a note is the newest; its row counts 12, 1 and 1 and lists 12 places, 10 asks and one of each other code, newest first, the decision last with its key. Red on the head: 10 places, no answer (`cont3/item8-red.txt`).
- **Greens** on 214e4e8e's tree: entry, ticket, workspace, problem and api on SQLite (`cont4/sqlite-go.txt`) and PostgreSQL (`cont4/pg-go.txt`); check-api-drift clean after gen-api; the web typecheck passes; `AdminLintChecks.test.tsx` 3 passed (`cont4/vitest-lint.txt`).
- **In a browser.** Specs 142 (the third count is 0 for an agent with none; the captures add lead's question and impl-2's note after it) and 144 (in review → awaiting approval), desktop and phone: 8 passed (`cont4/pw-142-144.txt`) against a binary built with the UI at cd9a0d28 (`cont4/baton-e2e`).
- **Captures** (`hotfix-28-work/laneB/shots/` 04 to 08, the owner's view as lead, Slate light, at 1280): in review → awaiting approval's rules before the box is ticked and after, with "By another session" chosen; the Agent checks panel with "Answers sent as notes", impl-2's one linking its note; the whole Lint page.

| Commit | What |
|---|---|
| 9fa793c8 | part B's premise |
| 9d95ae9c | review_by_other true or "session" |
| cdfc0e6b | next_transitions' claim |
| 626a3819 | the record |
| 226055ce | review_by_other described as a boolean or "session" |
| 08c68117 | owed reviews under "session"; needs' test; uncomparable values |
| ef3c4aea | the Workflow editor's review choice |
| abe56457 | a second session on one connection |
| 01efc413 | spec 144; agent_check.counts in the plan's list |
| 214e4e8e | answer_as_note and the Lint panel's third count; 10 places of each code |
| cd9a0d28 | the API reference, the counts' summary and the record |
| 40b24e0a | specs 142 and 144 on the move the rule is for |
| (the merge) | hotfix-batch-19c, items 6 and 7 |

## Part B, items 6 and 7 (BAT-108, R306)

### Premise (confirmed in the code)
- **You asked shows no reply on an open question.** `entry.Asked` (`internal/entry/needs.go:232`) gives an open question's row no answer: it reads one only for an answered question (`:248`, `answerOf`). `askedRows` (`internal/needs/get.go:384-390`) lists an open row in the open run and never counts it. The web offers Accept, Reply and Reopen only where `answeredAsk` holds (`web/src/pages/needs/asked.tsx:87`, state answered with an answer), so an open question with replies shows none of them (`web/src/pages/needs/rows.tsx:262-275`).
- **The server already marks a question answered with a given reply.** entry.setState to answered names any entry of the ticket written since the question, by anyone but its asker and not withdrawn (`internal/entry/setstate.go:438-452`), and its asker may make that move (`:50-57`). The move writes the caller as `closed_by` (`:318-322`), and `askedIn`'s `e.closed_by <> e.author_id` (`internal/entry/needs.go`) leaves a question its asker marked answered out of You asked. No operation changes; only the row gains the reply.
- **A question read marker takes an open question too** (`internal/needs/marker.go:107-117`: any question of the caller's).
- **Ask's To starts at the assignee first.** `defaultAddressee` (`web/src/lib/addressees.ts:53-60`) takes the one assignee, then the agent that last edited the summary; `AskDialog` (`web/src/components/AskDialog.tsx:54`) gives it the ticket's assignees and `current.summary.edited.by`. The live claim holder is read with the ticket's snapshot (`useClaim`, `web/src/pages/ticket/HoldLine.tsx:34`; `SnapshotClaim.active`, `internal/api/resume.go:89`); ticket.get does not carry it.

### Plan
- `entry.Asked` gives an open question's row its reply under `answer`: the newest entry on its ticket since the question, not withdrawn, when it is by anyone but the asker (an asker's later entry is their reply, so none shows). The row stays open and uncounted. A question read marker at or past the reply's time leaves it out (`askedRows`).
- You asked's row shows "X's reply:" and Accept, Reply and Reopen. Accept marks the question answered with the reply (entry.setState, answer the reply's entry), then closes a question ticket as Accept does. Reply opens the ticket's composer naming who replied. Reopen sets the question's read marker at the reply: the reply leaves the row, which reads as an open question again, as an answered question's Reopen leaves it.
- `defaultAddressee` takes the live claim holder, then the agent that last edited the summary, then the one assignee; AskDialog reads the holder with `useClaim`.

### Verification standard
Each behaviour's test red on the head before the change and green after; the server's on both engines; the two mutants restored and proved with cmp.

### The fix and tests
- **An open question's reply.** `replyOf` (`internal/entry/needs.go`) gives an open You asked row the newest entry that answers on its ticket since the question: a note, an answer, a status, evidence, a finding or a hand-off (`replyKinds`), not the system's and not withdrawn, by anyone but the asker; none when the asker wrote last. Another question, a decision's entry, a correction or a review is passed over for the newest that answers. `askedRows` (`internal/needs/get.go`) leaves a reply out when the question read marker is at or past it. Guards `asked_open_reply` and `asked_reply_aside`; the row's `answer` doc names the kinds (`scripts/gen-api.sh`, check-api-drift clean). `TestYouAskedReply`: red on the head (`hotfix-28-work/laneC/item6/red-sqlite.txt`); its steps for another question and a decision's entry red on both engines with the head's `replyOf` (`item6/red-ruling2.txt`); green on both (`item6/green-ruling2.txt`).
- **An asker's reopen sets the answer aside, on the server.** When the asker moves an answered question back to open, `setAnswerAside` (`internal/entry/setstate.go`) moves the asker's question read marker, in the move's transaction, to when the answer it lets go was written, forward only, so the web, the API and the CLI behave the same. Another's reopen (whoever marked it answered, within 10 minutes) sets nothing aside for the asker. New guard `reopen_answer_aside` (`internal/entry/guards.go`; rows in `internal/needs/guardcases.txt`) covers the write; `asked_reply_aside` covers the read. `TestYouAskedReopen` reopens through entry.set_state: red on the head on both engines, the reopened row showing the old answer (`item6/red-reopen.txt`); green, `internal/needs` and `internal/entry` on both engines (`item6/green-reopen.txt`); red with the guard off on both (`item6/guardoff-reopen.txt`). Spec 128's Reopen, unchanged, was red on desktop and phone against the binary without it (`web/e2e-final.txt`: "replied" after the reopen) and is green now.
- **You asked's row** (`web/src/pages/needs/asked.tsx`, `rows.tsx`): "X's reply:" with when it came, Accept, Reply and Reopen. Accept marks the question answered with the reply at its version and sets no marker; Reopen on a reply moves the question marker to it; Reopen on an answered question sends the move only, the server setting the answer aside. `AskedRows.test.tsx`: red on the head (`web/vitest-red.txt`).
- **Ask's To starts at who works the ticket.** `defaultAddressee` (`web/src/lib/addressees.ts`): the live claim's holder, then the agent that last edited the summary, then the one assignee. `AskDialog` on the ticket page and the board's `TicketPeek` read the holder with `useClaim`. `addressees.test.ts` red on the head (`web/vitest-red.txt`); `TicketPeek.test.tsx` red on the head, expected impl-2 and received impl-1 (`web/peek-red.txt`).
- **Playwright** `145-asked-reply-ask-to.spec.ts`, desktop and phone: lead accepts impl-2's reply from You asked; Ask on a ticket an agent holds starts To at the holder.

### Mutants (each restored and proved with cmp)
- Accept on a reply marks the question's own text as the answer: killed by `AskedRows.test.tsx` "Accept marks the question answered with the reply, at its version, and sets no marker" (`web/mutant1.txt`).
- Ask's To order: killed by `addressees.test.ts` "is who works the ticket, the live claim's holder, ahead of the summary's agent and the one assignee" (`web/mutant2.txt`).
- The reopen sets the marker whoever reopens: killed by `TestYouAskedReopen`, "reopened by the one who answered" (`item6/mutant-reopen-asker.txt`).

### The coordinator's rulings on items 6 and 7
- **Reopen sets a reply aside**, with the question marker at the reply, as built.
- **A reply is an entry that answers**: a note, an answer, a status, evidence, a finding or a hand-off by anyone but the asker. A correction edits an entry and a review judges the ticket, so neither answers a question.
- **The board's ticket peek starts at the holder** too, as the ticket page does.
- **An answered question's reopen sets the answer aside on the server**, in the move's transaction, by the mechanism a reply's Reopen uses; another's reopen sets nothing for the asker. The web's answered Reopen makes no marker call (none was added). Covered by `reopen_answer_aside`.
- **TestRegistryDeclarations** (`internal/api`) fails on this branch on `agent_check.counts`, which the server lane adds to the plan's list; expected until the merge, the list untouched here.
- **Runs gated by load**: each suite and Playwright run started after `until waitload.sh 16; do :; done`, in the background, and was read when it ended.

### Checks
- gofmt clean; `go build ./...` ok; `go vet ./...` rc 0 at 6df8d76a (`laneC/vet2.txt`).
- `internal/needs` and `internal/entry` on SQLite and PostgreSQL: ok (`item6/green-reopen.txt`).
- Web (unchanged since f3a34c1c): typecheck rc 0 (`web/typecheck3.txt`); Vitest, 42 of 42 in AskedRows, addressees, AskDialog and TicketPeek (`web/vitest-green3.txt`); `npm run build` rc 0 at 6df8d76a (`web/build2.txt`).
- Playwright against `laneC/baton-final` (6df8d76a with the UI), SQLite, desktop and phone: 128, 145, 132, 135, 124, p01 and p33, 53 passed, 4 skipped, none failed (`web/e2e-final2.txt`); p01 on WebKit, 1 passed (`web/e2e-p01-webkit.txt`).

### Captures
`hotfix-28-work/laneC/shots/INDEX.md`: lead's view in Project A, Slate light, before (2e7e0618) and after (6df8d76a). You asked with impl-2's reply and its Accept, Reply and Reopen at 1280 and 390; Ask opened on a ticket impl-1 holds, To at impl-1, at 1280.

| Commit | What |
|---|---|
| 596ab7b2 | the premise |
| 223a67ca | You asked's reply with Accept; Ask's To at the holder |
| c5eb286e | a reply is an entry that answers |
| f3a34c1c | the ticket peek starts at the holder |
| 265ee472 | Playwright 145 |
| 6df8d76a | an asker's reopen sets the answer aside on the server |

## The merge with arcs

`git merge --no-ff phase-2-build` at dfe8982f (arcs, d6dd1d89, then the release guard's pin of 11100 to 11102 and two rulings) into this branch at 42edc480; the merge commit is b7ca35a7. Every conflict kept both sides' behaviour; none needed one side to change.

### The conflicts
| File | Resolution |
|---|---|
| `internal/problem/codes.go` | `too_many_sessions` (R305) beside arcs' `focus_invalid`, `children_open` and `arcs_permission_required`; the registry's rows merged without a conflict |
| `internal/problem/problem_test.go` | 98 codes: 91 at the merge base, this batch's 4 (`ask_as_question`, `pictures_not_in_decision`, `too_many_sessions`, `answer_as_note`) and arcs' 3; the comment names both |
| `internal/store/store_test.go` | `arc_type_upgrade` and `agent_check` both in the unversioned tables |
| `internal/workflow/config.go` | `agent_rules` and `agent_checks` beside `arc_workflow` and `arc_type`; `review_by_other` as `any` in the guards merged without a conflict |
| `internal/workspace/guardcases.txt` | both blocks: `page_bytes` (TestAgentCheckCounts) and `arc_state_in_use`, `arc_workflow_valid`, `approvers_arc_only` (TestArcsConfigValidated) |
| `web/src/lib/approvals.test.ts` | R303's `reviewConfirmable` test kept; arcs' "says the move in words, labelled", which moved its approve checks to R281's `may_approve` |
| `web/src/pages/needs/rows.tsx` | R306's `answeredAsk(r) \|\| replyAsk(r)` and arcs' `ArcOwedRow` return; the arc return is for rows not asked by the viewer, the reply for You asked rows, so neither reaches the other |
| `api/openapi.json`, `web/src/api/schema.d.ts` | regenerated with `scripts/gen-api.sh`; `check-api-drift.sh`: none |

### What merges silently, checked
- Migrations: `11200_agent_check.sql` sits above arcs' 11100 to 11102 and the release guard's `lastReleased` 11102, so it is unreleased and unpinned, as it should be until a release; `internal/store` passes on both engines.
- `ticket.transition`'s body carries R303's `confirm_review` and arcs' `place`: `TestEverySchemaRefusalFits` (R295's budget) passes on the merged tree.
- `review_by_other` on an arc's workflow: the arc workflow is validated by `Validate`, so its edges take `true` or `"session"` as a ticket edge's do, each problem named under `arc_workflow`. `ticket.transition` and `ticket.propose` read the ticket's config through `ForType`, so an arc's edge with the guard asks for a review, and a person's `confirm_review` passes it, beside `arcMove`'s arcs permission check.
- Needs' Review rows (`reviewSpace`) read the ticket workflow alone, as they do on phase-2-build, by state name and not by type: an arc whose workflow requires a review gets no Review row, and an arc in a state named as a ticket review state would get one. The seeds' state names do not meet; a follow-up for the coordinator, not a merge break.
- Ask and You asked rows next to arcs' rows: `internal/needs` on both engines and the full Vitest.

### What broke
- `markdownFields.test.ts` (R52): the schema marks `config.agent_rules` as Markdown, in `config.change` and `config.validate`, and `MARKDOWN_FIELDS` did not list it. It was red before the merge too: the test on 42edc480's own `api/openapi.json` and `markdownFields.ts` fails with the same two keys missing, so R297 left it, and the merge's full Vitest found it (1 failed of 1,293). The fix lists both keys under `none`, with why: the Config page's Agent rules panel edits the rules as plain text with their count, not with the Markdown editor, and no form sends `config.validate` for them. Red on the merge and on 42edc480's files, green after. Whether the panel should use the Markdown editor, as R52 asks of a form that binds a Markdown field, is the coordinator's call.
- Nothing else: every Go package below passed on both engines at the merge commit, with no change.

### Checks
On b7ca35a7, then the fix for the web checks; each gated by the load check at 16.
- gofmt clean; `go build ./...` and `go vet ./...` rc 0; `check-api-drift.sh`: none; `TestImportGraph` and `TestEverySchemaRefusalFits` pass.
- SQLite, `internal/` workflow, ticket, entry, needs, workspace, problem, api, apitest, store, identity, cli, claim, focus, proposal and decision: all ok, 1,670 passed and 628 skipped (tests and subtests), none failed.
- PostgreSQL, the same 15 packages in two runs: all ok, 971 + 1,349 passed and 2 + 1 skipped, none failed.
- Web: typecheck rc 0; Vitest with two workers, 1 failed of 1,293 on the merge (above), then 145 files and 1,293 tests passed; `npm run build` rc 0.

## Review round 1

Two reviews read the merged batch at d3a14d8c. Review A read part A (R297 to R303 and R307), and review B read part B (R305, R306, BAT-107 to BAT-109). Both found that the batch fits its direction and works for any operator. R310 rules on review A's findings.

### Review A's findings (part A)
- **B1, blocker:** the fix's apostrophe replacement changed nothing, so a fix whose sentence held an apostrophe broke inside a shell's single quotes. That was 3 of the 4 fix kinds on the review's probe; the default kind nearly always says "I'll".
- **S1:** "unless … says otherwise" warned on reports ("unless the config says otherwise").
- **S2:** sentences were split per line, so an ask soft-wrapped over two lines was missed (2 of 2 probes).
- **S3:** the decision's same-actor filter on pictures was unpinned: mutant M1 survived.
- **S4:** the Agent rules panel edited a Markdown field with a plain text box, against R52.
- **S5:** each fix's idempotency key repeated per ticket and addressee, so a second, different ask within the key's 7 days was refused `idempotency_key_reused`.
- **S6:** `agent_check.counts` fitted whole agents into its 8 KB, so one busy agent's places hid the counts of every agent after it.
- **Q1:** the detector missed 11 of 11 asks agents commonly write. R310 rules on it.
- **Nits:**
  - N1: a numbered list anywhere in a note made a yes/no question a decision.
  - N2: single and curly single quotes were not treated as quotes.
  - N3: "@impl-2 can you check what @alice reported?" warned as an ask of alice.
  - N4: "cites none of 1 pictures".
  - N5: a cited file that is not an image counted as a picture; the listed side took four image types, and the cited side took any.
  - N6: the reply's fix sent the asking sentence as the answer's body.
- **Mutants:**
  - M1 made the same-actor condition always true. It survived decision and workspace whole, and patch 06's lines in `TestPicturesNotInDecision` kill it.
  - M2 widened the agent-check window from 7 days to 70. `TestAgentCheckCounts` killed it.

### Review B's findings (part B)
- **F1, applied by the review at 5be2e141:** an agent approver on an arc in Plan review saw needs `["claim"]` for a move that goes through. `ticket.get` now counts the arc's approval as the move does. `TestArcApprovalNextNeedsNoClaim` was red before, and is green on both engines.
- **F2:** an answer whose target is another question showed as the reply on the asker's open question, with Accept.
- **F3, applied at d8c72c09:** `TestReviewByActorPastNewerSessionReview`. Under `true`, a newer review by the working agent's second session does not hide an older review by another actor.
- **F4, applied at 871f8482:** `TestYouAskedReopenMarkerForward` pins that the asker's reopen moves the question marker forward only.
- **F5:** adopt the review's arc probe as a test.
- **F6, nit:** `session.start` counted sessions past their limit until the per-minute sweep, `too_many_sessions`' fix did not name `--rotate`, and concurrent starts on PostgreSQL could pass 8.
- **F7, nit:** `Target.Needs`' doc said "by someone else" only.
- The review also found that reviewSpace and the session kind read an arc's workflow by state name. That is a separate card, BAT-113.
- **Mutants:**
  - BAT-107: `reviewedByOther`'s loop stopped at the first session-kind review. It survived the lane's tests; F3's test kills it.
  - BAT-108: `setAnswerAside`'s forward-only condition was removed. It survived needs and entry; F4's test kills it.
  - BAT-109: any live claim counted as the caller's. `TestNextTransitionsNeedClaim` killed it.

### The coordinator's rulings
For the fold:
- Review A's patches 01, 02, 03, 05 and 06 go in as written; patch 01 by `git apply`, since retyping it can turn the encoded apostrophe back into a literal one.
- R310's asks each go into the corpus with a near miss that must not warn. A sentence that opens with an agent's @handle is addressed to that agent (N3).
- S5: each fix's idempotency key ends in six hex characters of the asking sentence's hash.
- S6: every agent's counts stay within the 8 KB; places are trimmed first, the newest kept.
- N1: a numbered list makes a decision fix only when its items are the ask's options. N2: a quoted sentence never warns. N4: plurals are right. N5: only images count as pictures, on both sides. N6: the reply's fix sends the agent's note as the answer's body.
- F2, F5, F6 and F7 are done as the review proposes. F6 locks the connection's row on PostgreSQL; SQLite's one writer already serialises starts.
- The three commits the review applied are kept.

For the fold's continuation:
- AskWarning's own "?"/"unless" gate goes, so that the detector alone decides, through an exported pre-check (`mdref.MayAsk`).
- The cause of the failing "reply to that person's open question" row is found by bisecting and recorded (below).
- N1 is corrected: a numbered list makes a decision fix when its items are the options the ask chooses among, just before or just after it. "Two ways to go: 1… 2… Let me know which you prefer." is a decision. A list elsewhere in the note, such as steps done, is not.
- The "Yes:"/"No," self-answer rule and the single-quote rule stay, each with a near miss in the corpus.

For its second continuation:
- **The pointer is accepted,** for the cause below.
- **N1's choosing words and the heading reset are accepted.** A list just before the ask makes a decision only when the ask chooses (which, either, prefer, pick, choose). A heading between the list and the ask makes it a question; a corpus row pins that.
- **The entry test's `json.Marshal` quoting is accepted** while no answer-kind row holds an apostrophe; its comment says so.
- **The full suites run once,** in the check of batches 19, 20 and 21's merged candidate.

### The reply's ask and answer_as_note
`TestAgentNoteAsksAPerson` failed on five rows after R310's asks. Four of them ("let me know", "please confirm", "if nobody objects", and options before the ask) never reached the detector, because AskWarning only read texts holding "?" or "unless". The fifth, a reply to that person's open question, was green at 861a831a and red at bc73cbc3. N6 made the reply's fix carry the agent's note, and S5 added the hash. answer_as_note's warning (562 bytes) and the ask's warning together then passed the reply's 1 KB for agent-check warnings, so the reply kept answer_as_note alone, with "1 more found there". Two warnings that each carry the note cannot both fit in 1 KB.

Now, when an answer-kind ask names the question answer_as_note names, its warning names the person and the question's id: "It replies to alice's open question …: send it as the answer with the command the warning under type gives." Both warnings are given and recorded, answer_as_note first.

### The changes and their red runs
- a6efd7c1, B1 (patch 01): an apostrophe goes as `'`. `TestAskFixQuotes` was red before the patch, on the review's run.
- cf320834, S1 and S2 (patches 02 and 03): red on the review's probe of the "unless" reports and the soft-wrapped asks, and on their corpus rows.
- 59fdc6ca, S3 (patch 06): red under M1.
- 20530ec6, S4 (patch 05): the panel uses the one Markdown editor, and the manifest names the field's site. It has no red run of its own: the review's Vitest and typecheck were green before and after. Spec 41, at 7fcd9aae, now edits the rules in that editor.
- 861a831a, R310's asks, N1, N2 and N3: 14 corpus rows were red before. The review's probe matched 10 of its 25 texts before and 24 after; the 25th, options before the ask, is N1's corrected case in 922e5963.
- bc73cbc3, S5 and N6: `TestAskFixKeys` and `TestAskFixBounds`' key checks were red before.
- f15bc085, N4 and N5: the singular texts and the SVG checks were red before.
- d3951d7d, S6: red with 6 agents listed and 3 cut.
- 922e5963, the detector's one gate, the reply's pointer, N1 corrected, and the self-answer and quote near misses: `TestAgentNoteAsksAPerson` was red on five rows at d3951d7d, and N1's two decision rows were red before. Without the choosing words, "a list of work done, then a yes/no question" fails.
- b949324f, F2: red with question 1's row showing the answer to question 2. `TestYouAskedAnswerToAnotherQuestion`.
- a73f3b4b, F5: `TestArcReviewBySession` pins what already worked, so it has no red run.
- 2c96ce3c, F6: red with a session past its limit counted and the start refused with 422. `TestSessionBoundCountsUnexpired`. The row lock has no race test, because one would not fail reliably; the start's transaction holds the lock to its commit.
- f0a4d775, F7: the doc, with `gen-api.sh`; `check-api-drift.sh` reports none.
- 7544b0f3, the heading row and the test's comment: the row is red only under a mutant in which a heading after a list keeps the list's count.
- b893feb7: the web guard-check found two `ui_question_default` cases that matched no test once R306 renamed `defaultAddressee`'s tests. They now name its three tests, and each fails with the guard off.
- 7fcd9aae: spec 41 failed because the manifest names `config.change config.agent_rules` with its site and no form in the spec was visited for it. It now edits the rules on the Config page. Spec 143 adds a member's view: the rules in the same editor, read only, the checks disabled and no Save. It is red with the editor left editable.

### Checks
On 7fcd9aae, each gated by the load check at 16.
- Earlier in the fold: gofmt clean; `go build ./...` and `go vet ./...` rc 0; `check-api-drift.sh`: none. Both engines: mdref, entry, needs, identity, workspace, decision, problem and ticket all ok.
- `TestImportGraph` passes. Both engines: api 25 passed; cli and httpapi 300 passed; none skipped or failed. mdref and entry pass after the heading row.
- Web: typecheck rc 0; Vitest with two workers, 145 files and 1,293 tests passed; `npm run build` rc 0; guard-check, 188 cases as expected (2 matched no test before b893feb7).
- Playwright 41, 112, 122, 128 and 141 to 145, desktop and phone, two workers, against a binary rebuilt with the UI: 33 passed and 10 skipped, none failed. Before 7fcd9aae, spec 41 failed on desktop.
- Left to the merged candidate's check, by the ruling: the Go guard-check, the other Go packages, the whole Playwright run, the demos and the soak.

## Fold check and R311

The fold check read the fold at fece542a with its own probes: 27 agent reports worded apart from the corpus, a fix's command run through `/bin/sh`, a row-lock probe on PostgreSQL, and two mutants. R311 rules on what it found. This fold has no separate check round: the probes below and the combined check-all check it, as the coordinator chose.

### The fold check's findings
- **Asks the detector missed:** "Is that OK?", "Can I…?" and "…if there are no objections" warned nowhere, on a person's ticket.
- **A self-answered question warned:** "Do you need to restart your agents after this? Only the ones pinned to the old image tag, and none of yours are." Only Yes or No ended a question.
- **A fix's question lost its quotes:** `Should I rename "totals" to "sum" in the API?` reached the fix as "Should I rename to in the API?", because the sentence came from the text with its quotes and code blanked.
- **F6's row lock had no test.** The probe showed that a start on another connection isn't blocked by it, and that the row is free once the start commits. It also noted that while one connection's start waited on its row, a start on another connection waited too; R311 does not rule on that.
- **Three false warnings left as known limits** (below), and an inch mark pairing with another in the next sentence, which hides that sentence's ask.
- The fix's quoting held: an apostrophe and a lone double quote ran through `/bin/sh` with their JSON whole and the key's six hex characters. Both mutants, the detector's gate and the reply's pointer, failed their tests.

### R311
Three more asks warn on a person's ticket: "Is that OK?" (and "Is this OK?", "Is that all right?"), "Can I…?" and "Could I…?", and "…if there are no objections", each with a near miss in the corpus. A question's next sentence may answer it by opening with Only, None, Not, Just, All, Both, Neither or Either, as well as Yes or No. A fix sends the asking sentence as written. F6's row lock gets its test.

### The changes and their red runs
- 4ed58781, the asks and the sentence as written. `mdref.Asks` cuts each ask's sentence from the raw text by its place, which blanking keeps, so the warning, the fix's body and the key's hash all read the sentence as the agent wrote it. `ticket/ask.go` needed no change: `askDetail` already sends `Ask.Sentence`. 15 corpus rows: the three asks in five rows, with four near misses (a quotation, a self-answered "Can I…?", a code span, and "if there are no objections" in quotation marks); two questions answered by Only and by Not, and a near miss whose next sentence opens with Note; and three asks whose sentence the row gives as written: quotation marks, a quoted opening word, and a code span across a line break. `TestAsks` was red on 10 rows before, and `TestAskFixSendsTheSentenceAsWritten` on both its texts (the fix sent "Should I rename to in the API?" and "Should I run ` ` before the merge?").
- 7194251a, F6's test, `TestSessionStartLocksItsConnection`, PostgreSQL only, from the fold check's probe without its diagnostics. As the probe held the row FOR UPDATE, the test stayed green with F6's lock removed: the start's own writes wait on that lock without it. It holds a key share instead, which only a FOR UPDATE waits on. Red with F6's FOR UPDATE removed (A's start returned 201 while its row was held), and red with the lock widened to every connection's row (B's start failed with 503). Green three times in a row.

### The probes on the new code
- The detector probe: every row as R311 says. 25 of 27 pass, n02 (Only) and p11 to p14 among them, with p14's sentence whole; n11 and n12 still warn, the known limits.
- The quote probe and `shcheck.py`: the apostrophe and the lone double quote run through `/bin/sh` with the JSON whole, the body equal to the sentence and the key ending in six hex characters; the reply sends the whole note. The inch-mark text still finds no ask, a known limit.

### Known limits
Each is a warning at worst, and the agent's fix makes it a question.
- Reported speech: "Bob said he'd merge if nobody objects".
- An unquoted UI label quoted in prose: "now shows Please confirm your email".
- Inch marks pairing across sentences.

### Checks
On 7194251a, each gated by the load check at 16: gofmt clean; `go build ./...` and `go vet ./...` rc 0; `check-api-drift.sh`: none. Both engines: mdref (9 tests), ticket (146), entry (48) and identity (145) ok.

## The combined check-all's first run

Recorded Sun  8 Nov 2026 04:03:37 GMT.

- **check-all on the candidate d0df25bb (batches 19 to 21) failed at step 4,** the API suite on the real operations. TestReviewByOther failed on both engines: "workspace PA is at config_version 3; its events rebuild 2".
- **The cause is in a test helper.** apitest's ReviewByOtherAs wrote the workspace's config straight into the database and moved config_version on without a config.changed event. A world built through the real operations then fails the world check, which rebuilds each config from its events. The product is unchanged.
- **The fix:** in a world built through the real operations, the helper sends the change with config.change as lead, so it has its event. Otherwise it writes directly, as before.
  - Red: the check-all log (candidate-work/checkall/run1).
  - Green: the review tests of ticket and needs with BATON_APITEST_REAL=1 on both engines, and without it on SQLite.

## The Playwright worlds after R302

Recorded Sun  8 Nov 2026 06:39:36 GMT.

The combined check-all's second run failed at "Playwright on SQLite": 105-claim-line:79 (desktop and phone), 32-decide-queue:13 (desktop, phone and webkit), 42-approve-request:228 and 47-needs-me:22. The product is right; the worlds were stale.

### The cause
- `internal/workflow/basic.go:59-60`: the Basic workflow's move from in-review to awaiting-approval carries no review_by_other (R302).
- `internal/ticket/reviewneeds.go:62` lists a state in Review only when `reviewGated` (`internal/ticket/review.go:123`) finds an edge out of it that requires review_by_other.
- The demo seeds PA-5 in in-review (`internal/seed/data.go:82`) under the Basic workflow, so neither the demo's ticket nor a world's own ticket in review reached Needs me's Review or the bar's count.

### The fix
`web/e2e/support/workflow.ts` holds `withReviewByOther`, moved from `claims.ts`, and `reviewByOther`, which ticks the rule on a workspace's move from in-review to awaiting-approval through config.change, as an admin does. A world that reads a Review row, or a count that includes one, ticks it before it creates its tickets. No product code changed.

### Each spec
Changed:
- **needsWorld** ticks it on PA first, so the demo's ticket in review waits on lead. That covers 47 (`c.review` is 1), 48, 123 and the 2c screens. 48 and 123 read their counts as served, so they pass either way.
- **105** (Needs me's test): its own ticket in review must be a Review row.
- **32**: "Needs me, 7" and "1 to review" count the demo's ticket in review.
- **42** (the bar's count): "2 to approve · 1 to review" counts the same ticket. The test now takes the lead fixture.
- **zz-screens, claims screens**: they assert the Review section before the needs-review capture.
- **141** already ticked the rule. It imports `withReviewByOther` from its new place.

Left as they were:
- **154**: Plan review is an arc state, not Needs me's Review.
- **46, p21, 49**: the Approve tab's and the board's review step, not Needs me's Review. p21's title test, `^1 to ratify`, holds either way.
- **68**: the workflow editor's review sheet.
- **p33, p01**: they read no review.
- **48's first test and 54**: `demoDone` reviews only when the move needs one, so their count of 0 holds either way.
- **53, 140**: they read counts relative to an earlier read.
- **zz-screens, badge screens**: badgeWorld already ticks the rule.
- **zz-screens, arcs screens needs me**: asserts nothing about Review. Its capture now draws no Review row, which is R302's own effect.
- **The rest of the grep** (100, 118, 124, 125, 130, 132, 134, 136, 18, 41, p06, p10, p23): they name Needs me or a field called review, but read neither the Review section nor a count that includes it.

### Runs
On the lane's build of the web and a baton with the UI, each run gated by the load check at 16, on SQLite unless named:
- **Red**, on the unfixed tree: the four specs on desktop with one worker, 4 failed, each with the check-all's error.
- **Green**, the same four on desktop and phone: 7 passed (42's test is desktop only).
- **Webkit**: 32 and 141, 2 passed.
- **The specs named above**, plus 47, 123 and 141, on desktop and phone with two workers: 123 passed, 4 skipped.
- **zz-screens** (screens, 2c screens and claims screens) on screens and screens-phone: 20 passed.
- **PostgreSQL**, through `scripts/with-postgres.sh`: the four, 4 passed.
- **The web typecheck**: rc 0.
- **02-signin:7 on webkit** failed in the check-all only, still on `/login?next=…` when its 40-second wait ended. Here, with `--repeat-each=3` and one worker, it passed 3 of 3. It is a load-timing failure.

| Commit | What |
|---|---|
| 1ff56895 | the worlds tick review_by_other through config.change; `support/workflow.ts` |

## The slice 3 demo after R302

The candidate's check-all reached the slice 3 demo, whose step 9 expects impl-1's move after its own review to be refused review_required. The Basic workflow ships with review_by_other off (R302), so the move succeeded and the demo failed. In its setup, the demo now has lead tick review_by_other on PA's move from in-review to awaiting-approval through config.change, beside the 60 s lease, as an admin who wants the rule does. The header and the setup line say so.

- The slice 3 demo passed on SQLite and on PostgreSQL, step 9 reading "impl-1's own review of PA-9: the move review_required; after rev-1's review it moved".
- The arcs demo, which reviews before its moves, passed unchanged on both engines.
- The soak drops review_by_other itself (tools/soak/claims.go), so it is unaffected.

## The soak and the session bound

The candidate's check-all failed "soak on PostgreSQL" after 49 s, with no violations and one unexpected error: impl-2's session.start was refused too_many_sessions, box-c holding 8 live sessions, where the case allows only token_revoked. The soak passed in arcs' check-all, before R305's bound.

### The cause
- The soak cancels a quarter of its requests after 0 to 3 ms (`reqCtx`, `tools/soak/ops.go`). The server finishes a write whose client has gone, so a cancelled session.start still commits its session, and the slot never learns that session's token. `ensureSession` forgets the start and tries again, up to three times.
- A session nobody uses stays live until the unseen sweep ends it: 30 minutes of the fake clock after its start, at the next pass of the scheduled jobs. Each connection carries 3 agent slots, so 5 or 6 lost starts within half an hour fill it to the bound of 8.
- The evidence came from a diagnostic build, not committed. It recorded each lost start, and after every round it split each connection's live sessions into those a slot holds, those a slot held and dropped, and those never held. Each never-held session was matched to a lost start on its connection in the round it started (the fake clock moves only between rounds). On the head, 1,000 rounds each:

| Run | Result | Lost starts | Leaked live sessions | Never held and unmatched | Held, dropped, still live | Oldest leaked session seen live |
|---|---|---|---|---|---|---|
| PostgreSQL, seed 1 | failed in round 471, box-d at 8 | 24 | 24 | 0 | 0 | 36 fake minutes |
| PostgreSQL, seed 2 | passed; the most on one connection was 7 | 60 | 60 | 0 | 0 | 51 fake minutes |
| PostgreSQL, seed 3 | failed in round 331, box-d at 8 | 36 | 34 | 0 | 0 | 44 fake minutes |
| SQLite, seed 1 | failed in round 224, box-d at 8 | 19 | 19 | 0 | 0 | 32 fake minutes |

- In seed 1's failure, box-d held the 2 sessions its slots used, 3 from starts lost in round 428 and 3 from starts lost in round 470.
- So the cause is lost starts the server committed. A slot starts only when it holds no session, and no session a slot dropped stayed live, so no slot starts over a session it still holds. A real client doesn't either: the CLI refuses a start while `session.json` holds a live session (`internal/cli/session.go`). The server ended every other session as it should: no live session was outside the lost starts, and the sweep ended 10 to 42 unseen sessions a run. The fake clock passes 30 minutes, and the oldest leaked session seen live was 32 to 51 fake minutes old, the sweep waiting for the jobs' turn.
- Both engines leak. SQLite failed on seed 1 here, so its pass in the candidate's check-all was timing: cancels run on real time, and a seed doesn't replay which starts are lost.
- The bound fits real agents. The CLI loses a start only when its answer is lost, and then says a session may have started with no record, which its human or an admin revokes (session.revoke). A connection meets the bound only when such losses and the sessions its agents use reach 8 within half an hour.

### The fix
In `tools/soak/ops.go`, `ensureSession` takes too_many_sessions as a checked case. Lead lists the connection's live sessions (session.list with `connection=` and `live=true`) and revokes each that no slot holds through session.revoke, as an admin does for a start whose answer was lost. Then the slot tries again within its three tries. A slot's start that commits meanwhile may be revoked before the slot records it; its next request is answered session_ended, which every agent case allows. The soak's header says so. No Go code outside `tools/soak` changed, and the bound stays at 8.

### Runs
Each run was gated by the load check at 16, and PostgreSQL ran through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, as check-all runs it.
- **Red and green, at 60% cancels** (`-cancel-pct 60`, PostgreSQL, seed 1, 300 rounds): the head failed in round 2 with too_many_sessions. With the fix, 300 rounds passed: 16 starts were refused at the bound, lead listed 16 times and revoked 101 sessions.
- **The fix at 1,000 rounds**, each with no violations and no unexpected errors:

| Run | Result | Starts refused at the bound | Sessions lead revoked | Cancelled starts |
|---|---|---|---|---|
| PostgreSQL, seed 1 | passed | 0 | 0 | 62 |
| PostgreSQL, seed 2 | passed | 2 | 12 | 82 |
| PostgreSQL, seed 3 | passed | 0 | 0 | 84 |
| SQLite, seed 1 | passed | 2 | 12 | 61 |

- **Go tests**, through `scripts/with-postgres.sh`: `tools/soak` ok, `internal/identity` ok (98 s).

| Commit | What |
|---|---|
| 9fa186f5 | the soak answers too_many_sessions: lead revokes the sessions of lost starts, and the slot tries again; `tools/soak/ops.go`, the header in `tools/soak/main.go` |

## The combined check-all, runs 2 to 6, and the install

Batches 19, 20 and 21 were checked together as the candidate, then installed as af72d1cb. check-all stops at its first failing step, so after each fix the next run started from the step that failed. A step that had passed was not rerun when the code it checks had not changed since.

| Run | Tree | Steps | Result |
|---|---|---|---|
| 2 | 59cabd75 | all, up to Playwright on SQLite | Go -race on both engines, the API suite on the real operations, fuzz, guard check, API drift and the web steps passed. Playwright on SQLite: 972 passed, 9 failed. Eight were the Playwright worlds after R302; one was 02-signin on webkit under load, which passed 3 of 3 alone. |
| 3 | 0041beee (+ the worlds) | from API drift | Playwright on SQLite 981 passed; the recorded pages' name scan; screens 198 passed. Playwright on PostgreSQL: 980 passed, 1 failed: spec 100's route handler read a disposed answer (BAT-115). |
| 4 | 0041beee | from Playwright on PostgreSQL | Twice stopped by markdown.test.ts's 100 ms case under loads of 66 and 58 (R315). The web step had passed on this tree in run 3, and the third attempt skipped it, after `npm run build` and the web guard-check. Playwright on PostgreSQL: 981 passed. The demos passed through slice 2d on both engines. The slice 3 demo failed at step 9 (R302). |
| 5 | d844fbcc (+ the slice 3 demo) | from the slice 3 demo | The slice 3 and arcs demos passed on both engines, and the soak on SQLite. The soak on PostgreSQL failed: too_many_sessions, from sessions its cancelled starts left live. |
| 6 | 1fa1e5a4 (+ the soak) | tools/soak -race on both engines, the soaks, the names check | All passed: SQLite 1,000 rounds (20,530 requests), PostgreSQL 1,000 rounds (20,466 requests). The names check had no list, which is a warning, as before. |

The trial on a copy of the owner's data passed for af72d1cb. Migration 11200 applied, `baton audit verify` passed (8,086 events in 7 streams), and the server answered readyz. The install stopped the server and took the backup with 8,092 events on both sides. It migrated to 11200, verified the audit and started ready. The command-line builds are v0.2.0-dev.21.
