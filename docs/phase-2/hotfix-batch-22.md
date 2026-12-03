# Hotfix batch 22: review mentions, a schema refusal's words, arcs' Review rows, the API reference's present state, the board head's long names (BAT-99, BAT-101, BAT-113, BAT-114, BAT-112)

Product-wide (R147): every operator's review.submit, Needs me, refusals on the web, board heads and the API reference.

Premise recorded Sun 8 Nov 2026 06:11:31 GMT.

## Premise

Confirmed at 59cabd75, before any change. Only what this batch changes.

- BAT-99. `review.submit`'s apply (`internal/entry/review.go:105-149`) emits `review.submitted` and one `entry.appended` per finding with no audience, no `mentions` in either payload (`reviewSubmittedPayload`, `review.go:35-42`) and no `entry_mention` row. `entry.append` reads the body's mentions (`internal/entry/append.go:470-474`), addresses its event to them (`:491-501`) and records them (`:539`, `mentioned.record`, `internal/entry/mention.go:92`). FYI reads `entry_mention` (`entry.MentionRows`, `internal/entry/replies.go:182`; `internal/needs/get.go:639`). The bell does not carry mentions for any entry: `notification.list` reads six named events (`internal/needs/notify.go:47-55`), and the bell's empty text sends everything else to the digest (`web/src/components/Bell.tsx:39`). So "as entry.append does" is FYI and the addressed-to-me wake; the brief's "bell" is not what entry.append does, and this batch adds no bell rows. `ReviewSubmitOut` (`internal/api/claim.go:183`) has no warnings, so the unknown_mention warning is left out (it would change the API).
- BAT-101. A schema refusal of several violations says "`<field>` and N more fields, each in violations" (`internal/httpapi/errors.go:275`) with the fix "Correct every field listed in violations and resend." (`:283`); `uiText` (`web/src/lib/problem.ts:102`) has no rule for either, and `ProblemNotice` draws the violations directly under the detail (`web/src/components/ProblemNotice.tsx:79-91`). A proposal's `review_required` carries `who_can` (`internal/ticket/propose.go:105-110`), and no test reads it.
- BAT-112, under R313 (premise at 57285d50, Sun 8 Nov 2026 06:45:14 GMT). `Check` (`internal/ticket/behind.go:288-331`) gives every behind reason's row one due time, `BehindCheckAfter` (24 h, `:28`), set once above the workspace loop (`:315`) and applied to the newest mark (`:326-331`). `claimedUnmoved`'s mark is the newer of the claim's taking and the ticket's entry into its state (`internal/item/behind.go:82-118`), and the claim is live only while its lease and its session are (`liveCond`, `:57`). The workspace's idle limit is `TimingSet().IdleLimitS` (`internal/workflow/claims.go:54`), 7,200 s when absent, read as the other claim timings are (`internal/ticket/claimflags.go:80`). The plan: inside the loop, a flag whose newest reason is `claimed_unmoved` falls due half the idle limit after its mark; every other reason keeps `BehindCheckAfter`. Standard: a test on both engines, red at 57285d50, that the row is absent a minute before half the idle limit and present at it while the claim is live, and that a shorter `idle_limit_s` moves it; the mutant puts the due back at `BehindCheckAfter`.
- BAT-113. `reviewSpace` (`internal/ticket/reviewneeds.go:99`) reads the review states from the workspace config's ticket workflow (`reviewRoles(&cfg)`, `:108`) and judges every ticket by them, whatever its type; `bySession` and `writers` take the same config (`:179`, `:175`). `Config.ForType` (`internal/workflow/arcs.go:45`) is the arc type's workflow. The arc seed's review steps are approval states (`Approvers: arcs`, `arcs.go:73,75`), not `review_by_other` edges, so an arc gets a Review row only when its workflow has a review edge.
- BAT-114. The reference names a `subscription` table (`docs/phase-1/api-reference.md:747`), secrets encrypted with a key-encryption key and SMTP credentials (`:775`), SMTP traffic (`:1229`), a `/metrics` endpoint (`:1236`) and a redaction event that lists exports (`:699`). None is in the code: no `subscription` table or SQL, no key-encryption key, no SMTP, no `/metrics` route, no export command and no tombstone (greps over `internal` and `cmd`, below).
- The board head (`web/src/pages/Board.tsx:847`) compares `c.state.length` with `LONG_NAME` (`:1314`) while the head shows `stateLabel(cfg, c.state)` (`:862`).

Verification standard: each behaviour change has a test red without it and green with it, Go on both engines, Vitest for the web rules; mutants restored and proved with cmp.

## BAT-112: the timings behind R313

R312 set the Check row's due time to the board badge's own timing. The `claimed_unmoved` badge has none: `claimedUnmoved` (`internal/item/behind.go:82-118`) marks a ticket as soon as a live agent claim sits outside an active state, with no comparison with the time, and the web adds none (`web/src/lib/behind.ts`). The first lane stopped there, as its brief said, with the timings the workspace has, and R313 set the row at half the idle limit. The timings:

- `BehindCheckAfter`, 24 h: when every behind reason's Check row falls due (`internal/ticket/behind.go:28`, applied at `:315-326`).
- `HandoffUnmovedAfter`, 8 h: `handoff_unmoved`'s own wait (`internal/ticket/behind.go:25`, `:269`).
- `UntouchedAfter`, 30 min: `items_untouched`'s own wait (`internal/item/behind.go:32`).
- A session lasts 24 h (`internal/auth/identify.go:45`).
- The config's timings (`internal/workflow/claims.go:19-24`): `lease_s` 900, `idle_limit_s` 7,200, `run_gap_s` 7,200, `human_claim_s` 28,800, `stale_active_s` 86,400, `stale_review_s` 259,200.

## The fixes

- BAT-99 (`internal/entry/review.go`). `review.submit` reads the mentions of the review's body and of each finding's text with `mentionsOf`, as `entry.append` does: each event is addressed to the members it names and its payload names their handles (`review.submitted` gains `mentions`), and each entry records them in `entry_mention` after it is stored, so FYI shows them. The bell is unchanged: it carries no mention for any entry.
- BAT-101. `proposal.create` declares `review_required` (`internal/api/register.go`; `api/openapi.json` and `web/src/api/schema.d.ts` regenerated). Before, a proposal whose only problem was its review was answered 500, "proposal.create returned review_required, which its Errors does not declare"; so `who_can` reached no one. On the web, one `uiText` rule says "each in violations" and "listed in violations and resend" as "listed here" (`web/src/lib/problem.ts`): "key and 10 more fields, each listed here." and "Correct every field listed here."
- BAT-113 (`internal/ticket/reviewneeds.go`). `reviewSpace` reads the review states of the ticket workflow and of the arc workflow (`ForType`), selects each ticket's type, and judges each ticket by its own type's states, roles, `bySession` and `writers`.
- BAT-114. The reference loses the `subscription` table row, the `secret` field type's encryption (E5 now says what the server has: secret inputs the lint skips, and the `bt_` prefix), SMTP among outbound traffic, the redaction event's exports with export tombstones, and `/metrics` with its System page. `design.md` described none of them as a later slice (it names subscriptions in its data model, `:112`, and encrypted integration secrets, `:355`, with no slice), so section 17 gains a slice 5 list of all five, in the design's words.
- BAT-112 (`internal/ticket/behind.go`, R313). `Check` reads each workspace's idle limit through `TimingSet`, and a flag whose newest reason is `claimed_unmoved` falls due half of it after the badge's mark (an hour with the default, so before a silent holder's renewals stop); every other reason keeps `BehindCheckAfter`. A held ticket behind for more reasons falls due at the earliest of its reasons' due times, and its row names that reason (the review's change, below); any other ticket takes its newest reason's wait. On the web, the row no longer says "Not moved for a day" for a held ticket: it says how long the ticket has stood in its state, in minutes under an hour (`refusedWords`, `web/src/lib/needs.ts`); without a state it says "Not moved: claimed, unmoved". The pictures found this: the first after-picture said "Not moved for a day" five minutes after the claim.
- The board head. `longColumnName(cfg, state)` (`web/src/lib/board.ts`) measures `stateLabel`, the name the head shows, against `LONG_NAME`, which moves there from `Board.tsx`.

BAT-114, each claim against the code (greps over `internal`, `cmd` and the SQL):

| Claim | Where | In the code | Done |
|---|---|---|---|
| `subscription` table | reference `:747` | no; no table, no SQL | row removed; design slice 5 |
| key-encryption key for `secret` values | E5, `:775` | no; only `lint:"secret"` inputs (`internal/api/identity.go:84`, `internal/api/connection.go:303`) | E5 rewritten; design slice 5 |
| SMTP credentials and traffic | `:775`, `:1229` | no | removed; design slice 5 |
| `/metrics` and its System page | `:1236` | no route, no page | removed; design slice 5 |
| the redaction event's exports, export tombstones | `:699` | no export command, no tombstone | removed; design slice 5 |
| `bt_` prefix on generated tokens | E5 | yes (`internal/lint/secrets.go:109`) | kept |

## Tests and their red runs

| Test | Card | Red run (before the fix) | Grade |
|---|---|---|---|
| `TestReviewMentions` (`internal/entry/review_submit_test.go`) | BAT-99 | both engines: 0 `entry_mention` rows, 0 audience rows, both FYIs empty | keep |
| `TestMoveProposalNeedsReview`, its who_can step (`internal/proposal/move_test.go`) | BAT-101 | both engines: 500, review_required undeclared | keep (merged into the test) |
| `TestNeedsReviewArc` (`internal/needs/arcreview_test.go`) | BAT-113 | both engines: rows PA-2 and PA-3 in in-review; want PA-1 in checking and PA-3 | keep |
| `uiText`, the schema refusal case (`web/src/lib/problem.test.ts`) | BAT-101 | the summary came back unchanged | keep |
| `longColumnName (the board head)` (`web/src/lib/board.test.ts`) | board head | no `longColumnName` | keep |
| `TestClaimedUnmovedCheckRow` (`internal/item/behind_test.go`) | BAT-112 | both engines at 57285d50: "PA-1 has no Check row 1h0m0s after its claim" (`lane/red-112.log`) | keep |
| the Not moved row's words, claimed cases (`web/src/lib/needs.test.ts`) | BAT-112 | 2 failed: "Not moved for a day: claimed, unmoved" where 5 min and the stateless words were wanted (`lane/red-needs-words.log`) | keep (merged into the existing cases) |
| spec 170, `170-board-head-long-label.spec.ts`, desktop at 1280 | board head | against 59cabd75's UI, which judged the name by its key: "1 for you", want "1 of 3 for you" (`lane/pw170-red.log`) | keep |

## Mutants

Each was applied by a script, run against its killer, restored and proved identical with `cmp`.

| Mutant | Killer | Result |
|---|---|---|
| review.submit's two `record` calls dropped | `TestReviewMentions` | killed, both engines |
| `reviewSpace` judges every ticket by the ticket workflow | `TestNeedsReviewArc` | killed, both engines |
| a proposal's `review_required` without `who_can` | `TestMoveProposalNeedsReview` | killed, both engines |
| `longColumnName` measures the key | `board.test.ts` | killed |
| the claimed row's due back at `BehindCheckAfter` (`claimedDue := BehindCheckAfter.Milliseconds()`) | `TestClaimedUnmovedCheckRow` | killed, both engines (`lane/mut112.log`) |

## Checks

At 128b8523, one at a time, each gated on the host's load.

| Check | Result |
|---|---|
| `gofmt -l internal cmd` | none |
| `go build ./...`, `go vet ./...` | clean |
| `scripts/check-api-drift.sh` | no drift; 157 operations, each with a reference row |
| `TestImportGraph` | ok |
| entry, ticket, api, needs, proposal and httpapi, both engines | ok |
| guard-check (Go) | not owed: no guardcases changed |
| web typecheck | clean |
| Vitest, `--maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build` | built |
| web guard-check | 188 cases as expected |

After BAT-112, at 35250af0, the same way (Sun 8 Nov 2026, from 07:29:58 GMT):

| Check | Result |
|---|---|
| `gofmt -l internal cmd` | none |
| `go build ./...`, `go vet ./...` | clean |
| `scripts/check-api-drift.sh` | no drift; 157 operations, each with a reference row |
| `TestImportGraph` | ok |
| ticket, item, needs and notice, both engines | ok |
| guard-check (Go) | not owed: no guardcases changed |
| web typecheck | clean |
| Vitest, `--maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build` | built |
| web guard-check | 188 cases as expected |
| Playwright against a binary built with the UI at 35250af0: 170, 49, 53, 104, 157, 161, 162, 163, p01 and p33, desktop and phone, `--workers=2`, SQLite | 56 passed (170 is desktop only) |

## Captures

Ten pictures, five before-and-after pairs, all the lead's view (the owner's, as a workspace admin), in the made-up Project A, Slate light, at 1280 wide; each pair was read side by side. "Before" is a binary built from 59cabd75's versions of the batch's source files, "after" the branch's head. They sit with the lane's scratch, with an index; the scratch spec that took them is not committed.

- BAT-99, Needs me's FYI: before, one row for rev-1's review; after, a second, "mentioned you", for its finding "@lead, the gift card rounds half down." The bell is unchanged, as R313 rules.
- BAT-101, the New ticket page refused (the page's request answered with the server's own 400 for six wrong fields): before, "assignees and 5 more fields, each in violations." and "Correct every field listed in violations and resend."; after, "each listed here." and "Correct every field listed here.", over the same six fields.
- BAT-112, Needs me's Check, with an idle limit of 600 s, five minutes after impl-1 claimed a backlog ticket: before, "Nothing to check"; after, "impl-1 holds PA-7 but has not moved it", "claimed, unmoved: in backlog for 5 min while held". The first after-picture said "Not moved for a day: claimed, unmoved", which 35250af0 fixed.
- BAT-113, Needs me's Review, an arc moved by another person into its own review step: before, only the ticket in in-review; after, the arc too, "in arc-review 1 min · for anyone here, from pat".
- The board head, a short key labelled "Backlog, not yet triaged", one card of three owed: before, the count "3" beside the label and "1 for you"; after, "1 of 3 for you" in the note.

## Commits

| Commit | What |
|---|---|
| fd366745 | BAT-99: review.submit's mentions; this record's premise |
| 9b206ecf | BAT-101: proposal.create declares review_required; the schema refusal's words on the web |
| 22031dd5 | BAT-113: Review rows by each ticket's own workflow |
| c33a2cc2 | BAT-114: the API reference's present state; slice 5's design |
| 128b8523 | The board head measures the label it shows |
| 8b1c19ee | This record: fixes, red runs, mutants, checks and BAT-112's stop |
| 57285d50, b0eb6c08 | Merges of phase-2-build (R312, R313) and hotfix-batch-19 (the Playwright worlds after R302) |
| fe5f081e | BAT-112: the claimed row falls due at half the idle limit; its test; this record's premise for it |
| c0ade872 | Spec 170: the board head at 1280 with a long label |
| 35250af0 | BAT-112: the claimed row's words say how long it has stood held, never "for a day" |
| c54539c6 | This record: BAT-112's fix, tests, mutant, the checks after it, the captures |
| 4eeeb9d1 | Review: a held flag's Check row falls due at the earliest of its reasons' due times and names that reason |
| 1fc1368b | Review: the uiText rule's reach pinned |
| b7045945 | Review: TestReviewMentions pins a replay and an unknown handle |
| 82f6a3b5 | Review: its section; TestNeedsReviewArc's comment |
| c7f61622, 216a6fc3 | Fold: merges of phase-2-build (R314, R315) |
| c36eaf37 | Fold: review.submit warns on an unknown @handle |
| 85d8d33f | Fold: markdown.test.ts compares the full body with a quarter (R315) |
| cd0476f8 | Fold: BAT-115, support/rewrite.ts in every fetch-and-rewrite handler; spec 171 |
| 63f1b087 | Fold: its section |
| 8a75e5a1 | Fold check: a replayed review.submit answers with the stored warnings |
| d1f203e6 | Fold check: markdown.test.ts's ratio floors the quarter's time at 1 ms |
| 6607b081 | Fold check: spec 171 pins that `rewrite` lets a route go only when its answer is gone |
| b2ea3c73 | Fold check: its section |
| 764c4bcd | Merge of phase-2-build (b0a2f46b): the installed af72d1cb (hotfix-batch-19's later commits, the soak's fix for the session bound), the release guard's pin of 11200, records |
| ef291d94 | BAT-116: the CLI's words for a session a lost start left, from `auth.Unseen` and `auth.SessionLife`; `TestUnstoredSessionLeftWords` |
| 450b989d | BAT-116: the soak checks the session bound after every round |
| a00baf7a | BAT-116: its section |
| 84255fa2 | BAT-116's fold: merge of phase-2-build (e3817a72, rulings R317 and R318) |
| ee7fcda2 | BAT-116's fold: the soak's run moves into `run(options)`; `TestSessionBoundReached`, 10 rounds at a 75% cancel rate on both engines |
| b7050862 | BAT-116's fold: a start lost in transport says a session may have started; `TestLostStartSessionLeftWords` |
| d6b692a6 | BAT-116's fold: `TestSessionBoundReached` runs with a 5 s write time-out and no stalls |
| ea8ad8b6 | BAT-116's fold: its section |
| a39e21c9 | BAT-116's fold: the record's run of the refactored soak `main` |
| d53fcfc6 | BAT-116's fold: the session limits move to `internal/api`, so the CLI imports no feature package (found by design docs B1a) |
| 19ea6ab6 | BAT-119: decision.raise and a question-changing decision.amend warn `question_cut`; `TestDecisionQuestionCut`; the golden sizes' raise acknowledgements less it |
| 5f6062a0 | BAT-119: a raise or amendment refused for a long question says where the rest goes; `TestLongQuestionFix` |
| 348c65d0 | BAT-119: `baton ops` says the question is one line ending with "?", the background in `fields.context` |
| 71059e81 | BAT-119: its section |
| 62b6fe9c | Second review: decision.record pinned against `question_cut` and against the long question's fix |
| 2be3948b | Second review: a set-up fault in tools/soak is `run`'s error, not the test binary's exit; `TestSetupFaultIsRunsError` |
| this commit | Second review: its section; the API reference's decision.record row; the commits table's hashes |

## Review

Reviewed Sun 8 Nov 2026 (from 08:01:45 GMT) at c54539c6, against 59cabd75, leaving out the merges (phase-2-build's rulings and hotfix-batch-19's Playwright worlds).

**Direction.** Each card does what its summary and R312/R313 say, for any operator (R147): a review's @handles reach FYI and the addressed-to-me feed, the bell unchanged (R313); a schema refusal of several fields reads in plain words, and `proposal.create` declares `review_required`, so its `who_can` reaches the caller; Needs me reads each ticket's review states in its own type's workflow; the API reference names only what the server has (R114), and design.md's section 17 (`:443`, under "17. Phase 2 slices") keeps the five as slice 5's plan, in its own words; the board head measures the label it shows. BAT-112 met R313 but for a held ticket with a newer reason, which the coordinator ruled on and this review applied.

| # | Finding | Severity | Done |
|---|---|---|---|
| 1 | BAT-112: a held flag followed its newest reason, so a newer reason (an agent's note, `working_unmoved`) put its row back a day out. | major (ruled) | Applied at 4eeeb9d1: a flag with `claimed_unmoved` among its reasons falls due at the earliest of its reasons' due times. Its row names that reason, with its change, actor and span: the ruling sets the time, and a row timed by the claim but named by the note would say "Not moved for a day" an hour after the claim, the words 35250af0 took out. Naming it is the reviewer's reading, for the coordinator to confirm. The row's id becomes that change's event; Check's acknowledgement marker is a time first (`check_at`, then `check_id`; `afterCheck`, `internal/needs/get.go:594`), so the id only orders rows due at the same millisecond. |
| 2 | BAT-112: an `idle_limit_s` changed mid-claim moves the row's due time. | accepted (ruled) | As the other claim timings do: each reads the workspace's current config through `TimingSet` when it is read. |
| 3 | BAT-101: the rule's reach. Every server text with "in violations" is the schema refusal's (`internal/httpapi/errors.go:275`, `:284`, `:405`; `internal/proposal/target.go:198`) or a grant's broken limits (`internal/identity/grant.go:574`, "each listed in violations." becomes "each listed here."); every other one says "violations lists N of the M", which an earlier rule rewrites first. `ProblemNotice` draws `violations` under the detail for any code, so "listed here" is true for each. A mutant that widened the rule to any "violations" passed all 1,307 Vitest tests. | minor | Applied at 1fc1368b: the grant's text, and a quoted title that keeps its "violations"; red under the widened mutant. |
| 4 | BAT-99: an unknown @handle in a review is no mention, as in `entry.append`, but `entry.append` also warns `unknown_mention` (`internal/entry/append.go:642`) and `review.submit` cannot: `ReviewSubmitOut` has no warnings. A replay is answered from the idempotency record and runs nothing again (`internal/core/idempotency.go:89-109`). | low; the warning is an API change | Pinned at b7045945 (no red run: it pins what the code does). The warning stays for the coordinator. |
| 5 | BAT-113: `TestNeedsReviewArc`'s comment said the ticket workflow "takes review_by_other out of in-review", where it ticks it on. | text | Applied in this commit. |
| 6 | Pictures: `sheet-a.png`'s BAT-101 panel is the first crop, without the refusal; `sheet-c.png` and the 07:22 pictures are the pair. | low | Noted. |

Verified without a finding:
- BAT-113: the query's arguments are the viewer, the workspace, then each review state once, the ticket workflow's and then the arc workflow's not among them, so `placeholders(len(args)-2)` counts the states (`internal/ticket/reviewneeds.go:122-140`). An arc and a ticket in `in-review` follow their own workflows (`TestNeedsReviewArc`). A workspace with no arc workflow reads the seed, which has no review edge (`internal/workflow/arcs.go:83-94`), so its Review rows are as before.
- BAT-114, each removed sentence, by grep over `internal`, `cmd` and `internal/store/migrations`: no `subscription` table, `cursor_seq` or SQL (only test fixtures' note text says "subscription"); no key-encryption key; no SMTP; no `/metrics`; no tombstone; no export command. E5's new words hold: passwords and a connection's proof carry `lint:"secret"` (`internal/api/identity.go:84`, `internal/api/connection.go:303`), and generated tokens carry `bt_` (`internal/lint/secrets.go:27`).
- The board head: `longColumnName` measures `stateLabel`, which the head draws (`web/src/pages/Board.tsx:861-862`); `board.test.ts` covers a long label on a short key, the reverse and no label; spec 170 was red against 59cabd75's UI and passed at the head.
- The pictures: the lead's view in Project A, Slate light; each after-picture shows its card's change.
- The lane's evidence: red runs on both engines (sqlite and postgres subtests) for `TestReviewMentions`, `TestMoveProposalNeedsReview`, `TestNeedsReviewArc` and `TestClaimedUnmovedCheckRow`; five mutants killed and restored with `cmp`; Vitest 148 files, 1,307 tests; Playwright 56 passed.

Tests this review added:

| Test | Red run | Grade |
|---|---|---|
| `TestClaimedUnmovedCheckRowEarliest` (`internal/item/behind_test.go`) | both engines at c54539c6: "PA-1's Check row 1h0m0s after its claim is <nil>; want impl-1's, for claimed_unmoved" | keep |
| `uiText`'s reach (`web/src/lib/problem.test.ts`, merged into the BAT-101 case) | under the widened mutant: "Fix the lint listed here" | keep |
| `TestReviewMentions`' replay and unknown handle (merged) | none: it pins present behaviour | keep |

Mutants, each applied by a script, run against its killer, restored and proved identical to the commit with `cmp`:

| Mutant | Killer | Result |
|---|---|---|
| the earliest-due rule back to the newest reason's (`f.Reasons[i] == f.Newest && x.At+due < at`) | `TestClaimedUnmovedCheckRowEarliest` (`TestClaimedUnmovedCheckRow` passed) | killed, both engines |
| `reviewSpace` judges an arc by the ticket workflow (`tcfg, own = &cfg, states`) | `TestNeedsReviewArc` | killed, both engines |
| a finding's mentions dropped, the body's kept (`mentionsOf(c, "")`) | `TestReviewMentions` | killed, both engines |
| the uiText rule widened to any "violations" | none of 1,307 Vitest tests; after 1fc1368b, `problem.test.ts` | survived, then killed |

Checks, at b7045945, each gated on the host's load (the comment fix in `arcreview_test.go`, committed with this section, came after the needs package's run):

| Check | Result |
|---|---|
| `gofmt -l internal cmd` | none |
| `go build ./...`, `go vet ./...` | clean |
| `scripts/check-api-drift.sh` | no drift; 157 operations, each with a reference row |
| ticket, item, entry and needs, both engines | ok (ticket 560 s, item 150 s, entry 234 s, needs 232 s) |
| web typecheck (`npm run typecheck`) | clean |
| `problem.test.ts` | 14 tests passed |

## Fold

Folded Sun 8 Nov 2026 (to 08:49 GMT) after the review, on R314 and R315, which replaced R314's best of five for the parse-time cases. Each step gated on the host's load.

**1. review.submit warns on an unknown @handle (R314).** `ReviewSubmitOut` has `warnings` (`internal/api/claim.go`), the same `problem.Violation` list as `entry.append`'s. `reviewApply` (`internal/entry/review.go`) adds `unknown_mention` on `body` for the review's text and on `findings[N].text` for each finding's, one per text that names a handle of no member; the warning's method takes the field (`internal/entry/mention.go`), `entry.append` passing `body`, and keeps the `mention_warning` guard. `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated. The API reference's `review.submit` row lists no answer fields, so the warning went into its notes, as `entry.append`'s row has it.
- Test: `TestReviewMentions` (`internal/entry/review_submit_test.go`), changed with it: the review whose body names `@nobody` and whose finding names `@lead` is warned once, on `body`; a second review whose body names only `@dev-2` and whose second finding names `@ghost` and `@nobody` is warned once, on `findings[1].text`. Red on both engines before the fix: "review.submit warns []; want one unknown_mention on body naming @nobody" (sqlite and postgres). Grade: keep.
- Mutant: the warnings dropped from the answer. Killed by `TestReviewMentions`, both engines; restored and proved identical with `cmp`.

**2. BAT-115: route handlers end quietly when their answer is gone.** `web/e2e/support/rewrite.ts`'s `rewrite(route, edit, options)` fetches the answer, hands its JSON to `edit` and fulfils with what `edit` returns or, when it returns nothing, the JSON as `edit` left it. An answer disposed ("Response has been disposed"), a fetch ended ("Request context disposed") or a page closed ("Target page, context or browser has been closed") lets the route go (`route.fallback()`) before the answer is read, and ends the handler when the fulfil finds it gone; any other error still fails the test, an `expect` in `edit` among them. Every handler that fetched and rewrote an answer uses it (grep of `route.fetch` over `web/e2e`; no other remains):

| Handler | Answer |
|---|---|
| `support/claims.ts`, `serveBadges`'s four | board, the idle and stale tickets' snapshots, `/v1/needs` (the case seen, in spec 100 on PostgreSQL) |
| `123-needs-busy.spec.ts`, `busy` | `/v1/needs` |
| `150-arcs.spec.ts` | `/v1/proposals` |
| `152-focus-proposal.spec.ts` | `/v1/proposals/{key}`, with its `expect` |
| `161-card-badge-fits.spec.ts`, `unmovedCard` | board |
| `162-slice3-details.spec.ts`, three | notifications, `/v1/needs` twice |

- Test: spec 171 (`web/e2e/171-route-answer-gone.spec.ts`), desktop and phone. A small server holds the answer, reached through `route.fetch`'s `url`; the test closes the context while it is in flight, as a test's fixture does when it ends while Needs me refreshes, then waits so the handler's end lands in it. Red with the guard removed (both of the helper's catches rethrowing): "route.fetch: Request context disposed." Green with it, on both projects. A navigation within the page, as the brief put it, disposes nothing: Playwright 1.64 keeps fetched answers on the context's request context until the context closes or is disposed, so the spec closes the context. The answer read after the fetch ("Response has been disposed", the case seen) is in the same guarded block. Grade: keep.
- Mutant: the guard removed. Killed by spec 171 (the red run above); restored and proved identical with `cmp`.

**3. markdown.test.ts compares the parser with itself (R315).** Each pathological case times the full 16 KB body and a quarter-size body of the same unit, each the best of three runs, and fails when the full body takes more than 8 times as long, with 1 s on the full body as a backstop (`web/src/lib/markdown.test.ts`). The nested lists' quarter is the first quarter of the same lines.
- Ratios from one run, at a load of about 15 (full ms, quarter ms, ratio): nested quotes 0.32, 0.28, 1.16; nested lists 1.24, 0.68, 1.83; open brackets 24.76, 6.75, 3.67; emphasis runs 6.19, 1.86, 3.34; link openers 3.26, 1.04, 3.14; backticks 1.57, 0.49, 3.23; reference definitions 1.59, 0.62, 2.55; table 7.01, 1.81, 3.88; autolinks 3.61, 1.36, 2.65; three-byte script 0.07, 0.02, 3.21. Three quarters run under half a millisecond (nested quotes, backticks, three-byte script), where the timer's grain weighs most.
- Mutant: the `host_mark` rule's pattern unanchored (`if (!m || m.index !== 0) return false` keeps what it matches), so each `[` scans the rest of the body: quadratic on open brackets. Killed by the ratio: "open brackets: 383.00 ms on the full body against 27.23 ms on a quarter: expected 14.07 to be less than 8", and link openers at 12.13; the 1 s cap did not fire, and every other test passed. Restored and proved identical with `cmp`. Grade: keep.

Checks at cd0476f8:

| Check | Result |
|---|---|
| `gofmt -l internal cmd` | none |
| `go build ./...`, `go vet ./...` | clean |
| `scripts/check-api-drift.sh` | no drift; 157 operations, each with a reference row |
| app (with `TestImportGraph`), entry, api, httpapi and needs, both engines | ok (app 18 tests, 284 s; entry 50, 303 s; api 21, 35 s; httpapi 32, 229 s; needs 42, 319 s) |
| web typecheck (`npm run typecheck`) | clean |
| Vitest, `--maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build`; `npm run guard-check` | clean; 188 cases as expected |
| Playwright, desktop and phone, `--workers=1`, sqlite: specs 100, 123, 150, 152, 161, 162 and 171 | 33 passed, 4 skipped |
| Playwright, spec 100 on PostgreSQL, desktop and phone | 2 passed |

## Fold check

Checked Sun 8 Nov 2026 (to 09:03 GMT) at 63f1b087, against 82f6a3b5, leaving out the two merges of phase-2-build. Each run gated on the host's load.

**Direction.** The fold does what R314 and R315 say: `review.submit` warns `unknown_mention` in a `warnings` field of the same shape as `entry.append`'s (`problem.Violation`, `omitempty`), additive, under the `mention_warning` guard; every route handler that fetches and rewrites an answer lets the route go when the answer is gone, and only then; the parse-time cases compare the full body with a quarter of it, failing above 8, with 1 s as a backstop. The lane's evidence reconciles: red runs on both engines for `TestReviewMentions`, spec 171 red without the guard, Vitest 148 files and 1,307 tests, Playwright 37 declared = 33 passed + 4 skipped.

| # | Finding | Severity | Done |
|---|---|---|---|
| 1 | Item 1: a replay answers from the idempotency record, so its `warnings` were left inferred. | low | Applied at 8a75e5a1: `TestReviewMentions` decodes the replay and wants `replayed` and the first answer's warnings. Red on both engines with the replay dropping the stored `warnings`: "a replay answers replayed true, warnings []; want true and the first answer's [{Code:unknown_mention Field:body ...}]". Grade: keep (merged into the test). |
| 2 | Item 2: spec 171 shows the guard exists, not that it is narrow: with `answerGone` true for every error, it still passed. | low | Applied at 6607b081: a second test in spec 171 calls `rewrite` on a route whose fetch fails, which falls back on "Response has been disposed" and rejects on any other error. Red under that mutant: "expect(received).rejects.toThrow()". Grade: keep. |
| 3 | Item 3: a quarter parsed in under a millisecond can swing the ratio on the timer's grain. | coordinator's ruling | Applied at d1f203e6: the ratio divides by the quarter's time or 1 ms, whichever is more. It can only lower a ratio, so it has no red run; the mutants below show it keeps the quadratic case failing. |
| 4 | Item 2's count: `route.fetch` stood in eleven handlers at 82f6a3b5 (`support/claims.ts` four, spec 162 three, specs 123, 150, 152 and 161 one each), and all eleven call `rewrite`; no other `route.fetch` or `.fetch(` remains in `web/e2e`. The Fold section's table lists the eleven. | text | Noted. |

Ratios from one run with the floor, at a load of about 8 (full ms, quarter ms, ratio with the floor, ratio without): nested quotes 0.15, 0.17, 0.15, 0.92; nested lists 0.72, 0.36, 0.72, 1.98; open brackets 17.57, 4.32, 4.07, 4.07; emphasis runs 3.67, 1.11, 3.31, 3.31; link openers 2.14, 0.60, 2.14, 3.57; backticks 1.17, 0.35, 1.17, 3.34; reference definitions 1.24, 0.53, 1.24, 2.33; table 4.30, 1.50, 2.87, 2.87; autolinks 2.50, 0.72, 2.50, 3.45; three-byte script 0.05, 0.02, 0.05, 3.32. Six quarters run under 1 ms.

Mutants, each applied by a script, run against its killer, restored and proved identical with `cmp`:

| Mutant | Killer | Result |
|---|---|---|
| the replay drops the stored `warnings` | `TestReviewMentions` (the replay check) | killed, both engines |
| a known handle warned too (`out.unknown` takes every member mentioned) | `TestReviewMentions` | killed, both engines: "warns [... @dev-2, @nobody name no member of PA ...]" |
| `rewrite` lets the route go on every error (`answerGone` always true) | spec 171's new test; the in-flight test passed | killed |
| the `host_mark` rule unanchored (quadratic on open brackets), with the floor | the ratio | killed: open brackets 156.09 ms against 13.90 ms, 11.23; link openers 12.36 |
| the floor raised to 100 ms, with `host_mark` unanchored | none | survived: 23 tests passed |

The last mutant survives by design, and reasoning bounds the floor, not a test: with a floor of F, the ratio fails only when the full body takes over 8F. At 1 ms it holds any full body over 8 ms to the ratio, and a quadratic parse whose quarter runs under 1 ms finishes the full body in under about 16 ms. At 100 ms it would let anything under 800 ms through, within 200 ms of the 1 s backstop, so the ratio would add almost nothing, and the 156 ms quadratic passed. The test's comment states the floor.

Checks at 6607b081 (the server binary is the fold's, built at cd0476f8: nothing since touches the server):

| Check | Result |
|---|---|
| `gofmt -l internal cmd` | none |
| `scripts/check-api-drift.sh` | no drift; 157 operations, each with a reference row |
| entry, both engines | ok, 50 tests, 30 s |
| web typecheck (`npm run typecheck`, `e2e` included) | clean |
| `markdown.test.ts` | 23 tests passed |
| Playwright spec 171, desktop, sqlite | 2 passed |

## BAT-116: a lost start's session, and the soak's bound check

Product-wide (R147). First, phase-2-build (b0a2f46b) was merged (764c4bcd), with no conflict; `go build`, `go vet ./...` and `scripts/check-api-drift.sh` (157 operations) passed on the merge.

**Premise**, confirmed on the merge:
- `internal/cli/session.go:32`'s `sessionLeft`, said after a session start whose success could not be read (`:252`), and its copy at `internal/cli/edge.go:119`, said after an edge's page, told that the session "ends within 24 hours"; `session.go:631`, after a start that could neither store nor end its session, said it stays live "until it expires within 24 hours". The server ends a session unseen for `auth.Unseen`, 30 minutes (`internal/auth/identify.go:48`, checked at `:498-511`), and its sweep spares one that holds a live claim (`internal/identity/session.go:27`, guard `sweep_spares_holders`); `auth.SessionLife`, 24 hours (`identify.go:45`), is the latest. The token is lost, so `baton session end` cannot end it; session.revoke, by its human or an admin, can.
- session.start refuses at `api.MaxConnectionSessions`, 8 (`internal/api/connection.go:336`), counting a connection's sessions not ended and not past their limit (`internal/identity/session.go:73-74`), under PostgreSQL's lock on the connection's row (`:68-72`, check at `:132`). The soak's round checks (`tools/soak/main.go:303-324`) read nothing of it.

**The fix.**
- `internal/cli/session.go`: `leftEnds` says "it ends once unseen for 30 minutes, unless it holds a claim, and at 24 hours at the latest; its human or an admin can end it sooner with session.revoke", built from `auth.Unseen` and `auth.SessionLife`. `sessionLeft` and the unstored token's error use it; `edge.go` uses `sessionLeft` in place of its copy.
- `tools/soak/ops.go`: `checkSessionBound`, in every round's snapshot, counts each connection's sessions as session.start counts them, at the round's time, and reports each connection past the bound as a violation. The soak's header says so.

**Tests and the red run.** `TestUnstoredSessionLeftWords` (new; keep: the only test of the words after a start that can neither store nor end its session) and `TestEdgeMessages` (its session start case now built from the same words) both failed on the old words (`hotfix-31-work/b116/red-cli.txt`) and pass with the fix.

**The mutant and its killer.** session.start's bound raised to 99 (`t.live >= 99`, `internal/identity/session.go:132`), on PostgreSQL, seed 1:
- At the gate's load (`-cancel-pct 25`, 1,000 rounds) it survived: 69 cancelled starts in 1,000 rounds left no connection past 8. The soak's default load does not reach a ninth live session on a connection, so its 1,000 rounds alone would not catch a bound that let one through.
- At `-cancel-pct 75` the new check killed it at round 2, alone: three connections held 13, 14 and 10 live sessions. The same load on the real server passed 100 rounds, the bound refusing 13 starts and the check silent.
- Restored with `git checkout`; `cmp` against the saved copy and against HEAD, both silent.

**Runs.**

| Run | Result |
|---|---|
| internal/cli and tools/soak, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 33 s and 3 s; without PostgreSQL, 104 top-level tests passed |
| soak, SQLite, 1,000 rounds, seed 1 | passed: 18,510 requests, 1,000 round checks; the bound refused one start |
| soak, PostgreSQL, 1,000 rounds, seed 1 | passed: 18,497 requests, 1,000 round checks |

## BAT-116's fold

R318. First, phase-2-build (e3817a72: rulings R317 and R318, docs only) was merged (84255fa2), with no conflict.

**Premise**, confirmed on the merge:
- No Go test in tools/soak ran a soak: the whole run lived in `main` (`tools/soak/main.go:156-410`). The bound's refusal is counted in the report's case counts as "session.start at the connection's bound: too_many_sessions" (`tools/soak/ops.go:288`); the round check `checkSessionBound` (`ops.go:342-362`) reports a connection past the bound as "session bound: …".
- `internal/cli/session.go:256`, a session start with no answer (`res == nil`), said only "starting a session at <server>: <error>".

**1. The gate tests the bound.**
- `tools/soak/main.go`: the run moves into `run(options) (Report, error)`. `defaults()` holds the flags' defaults, which `main` parses into; `main` makes the PostgreSQL database, writes the report and exits as before. A run that cannot start returns an error; a fault in the world's set-up (`world.go`) still exits the process, which fails the test. `options.remapAtCap`, true by default, lets a test skip the timed remap of 1,000 tickets after the rounds.
- `tools/soak/bound_test.go`, `TestSessionBoundReached` (new; keep: the gate's only run that reaches the bound). Through `testenv.ForEach` and `testenv.DSN`, on both engines: 10 rounds at a 75% cancel rate, seed 1, commits not durable (as the package's other app tests), a 5 s write time-out, no stalls and no timed remap. It asserts that no round check reported "session bound:", that the bound refused at least one start, and that the run passed.
- The settings: at 20 rounds SQLite took 28.7 s, so 10. A first three-run attempt at the soak's 500 ms write time-out lost its second run in set-up, before any round: under -race an auth.login ran past the time-out, 503 busy (`hotfix-31-work/b116fold/flake-setup-500ms.txt`). Stalls last up to twice the write time-out, so they went with it; neither is part of the bound.
- Red: there was no such test before; the mutant below is its red run.

**The mutant and its killer.** session.start's bound raised to 99 (`t.live >= 99`, `internal/identity/session.go:132`). `TestSessionBoundReached` failed on both engines, on all three counts: SQLite stopped at round 2 with two connections at 10 live sessions, PostgreSQL at round 3 with 9, 10 and 9; neither refused a start; neither run passed (`hotfix-31-work/b116fold/mutant99-final.txt`; the test's first version failed the same way, `mutant99.txt`). Restored with `git checkout`; `cmp` against the saved copy and against HEAD, both silent.

**Three green runs**, in a row: `go test -race -count=3 -v -run '^TestSessionBoundReached$' ./tools/soak` under `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, from 11:32 GMT (`hotfix-31-work/b116fold/green3.txt`).

| Run | SQLite | PostgreSQL | Starts refused (SQLite, PostgreSQL) |
|---|---|---|---|
| 1 | 23.5 s | 12.0 s | 4, 3 |
| 2 | 53.2 s | 31.2 s | 4, 3 |
| 3 | 26.9 s | 7.4 s | 4, 5 |

Run 2 ran while the machine's load rose from 12 to 39; at a load near 12 each engine stays under 30 s. Across every green run of the 10-round test the bound refused 2 to 6 starts on SQLite and 3 to 5 on PostgreSQL.

**2. A start lost in transport.** `internal/cli/session.go:256` adds `sessionLeft`, the words a lost answer says: "; a session may have started with no record here: it ends once unseen for 30 minutes, unless it holds a claim, and at 24 hours at the latest; its human or an admin can end it sooner with session.revoke". `TestLostStartSessionLeftWords` (new; keep: the only test of a start with no answer) has the fake close the connection once the start's request arrives. Red on the old words (`hotfix-31-work/b116fold/red-cli.txt`: the error ended at "EOF"), green with the fix.

**Runs.**

| Run | Result |
|---|---|
| tools/soak and internal/cli, `go test -race`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 35 s and 123 s |
| `gofmt -l .` | silent |
| `go vet ./...` | silent |
| `scripts/check-api-drift.sh` | none; 157 operations |
| `go run ./tools/soak -rounds 1 -non-durable -out …`, the refactored `main` | exit 0, "1 rounds passed", the report's pass true, the timed remap at the cap run; `-workers 3` exits 2 with "at least 6" as before |

**3. The import graph (found by design docs B1a).** `TestImportGraph` failed on the branch: "internal/cli imports auth". ef291d94 made `internal/cli/session.go` and `sessionleft_test.go` read `auth.Unseen` and `auth.SessionLife` for the words above, and the graph lets the CLI import `api` but no feature package. The two durations move to `internal/api/sessionlife.go` as `api.SessionLife` (24 hours) and `api.SessionUnseen` (30 minutes), which both may import; `internal/auth` keeps its names, `SessionLife` and `Unseen`, as those constants, so the server's code is unchanged, and the CLI reads `api`'s. The CLI's words are the same: `TestUnstoredSessionLeftWords` and `TestLostStartSessionLeftWords` pin them.
- Red: `go test -run '^TestImportGraph$' ./internal/app` on a39e21c9, "internal/cli imports auth". Green after the move: `TestImportGraph` ok; internal/auth, internal/cli and internal/api ok on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`); `gofmt -l` and `go vet` on the three packages silent.

## BAT-119: a decision's question cut short

**Premise**, confirmed at a39e21c9:
- `internal/api/decision.go:287`: decision.raise's question is `maxLength:"300"`; Baton refuses a longer one and never cuts it (decision.amend's at `:362`, decision.record's at `:590`). Huma counts the limit in characters (runes), not bytes.
- `fields.context` (`decision.go:300`) is Markdown of at most 4,096 bytes, with pictures; the decision's page shows it under the question (`web/src/pages/Decision.tsx:468`).
- Nothing warned of a question that looks cut: a raise's warnings were `pictures_missing`, `captions_out_of_order`, `pictures_linked`, `bare_attachment` and the agent check `pictures_not_in_decision`.
- `internal/problem/codes.go` lists refusal codes, each with a status and a fix; a warning that never refuses is declared in the package that sends it, as `decision.WarnPicturesMissing` is. So `question_cut` is `decision.WarnQuestionCut`, not a codes.go entry.
- A schema refusal's fix is built in `internal/httpapi/errors.go`'s `schemaProblem`, which did not know its operation.
- The CLI has no command that raises a decision and prints no agent guide; `baton ops decision.raise` prints each field's description.

**1. The question_cut warning.** `internal/decision/questioncut.go`: decision.raise, and decision.amend when it changes the question, answer with `question_cut` on `question` when the question does not end with "?" (or "？" or "؟"; closing quotes or brackets may follow it, and trailing spaces), and say it looks cut when it is at its 300 characters and ends mid-word (a letter or a digit). Its detail ends with `api.QuestionFix`: "Shorten the question to one line under 300 characters, ending with "?", and move the background into fields.context (Markdown, up to 4,096 bytes, with pictures), with an option's pictures in its images." It warns people and agents alike, comes after the fitted reply, whole, as `bare_attachment` does, and never passes through the agent checks, so `agent_checks: refuse` keeps it a warning. A reclassification, which copies the question, and decision.record do not warn. Guard `decision_question_cut`, two rows in `internal/decision/guardcases.txt`. The API reference's decision.raise and decision.amend rows, and both replies' `warnings` descriptions, name it.

**2. The long question's refusal.** A decision.raise or decision.amend whose one field at fault is a question over 300 characters is refused, `400 validation_failed`, with the same words and "Then resend.". `huma.NewErrorWithContext` passes the operation to `schemaProblem`. With other fields at fault too, the refusal keeps its "Correct every field listed in violations" fix, so every schema refusal still fits its 1.5 KB envelope (`TestEverySchemaRefusalFits`); a deviation from the brief, which did not say.

**3. The CLI's help.** decision.raise's and decision.amend's question read "One line under 300 characters, ending with "?"; the background and pictures go in fields.context", and their context "Markdown; at most 4,096 bytes: the question's background, with its pictures". `baton ops decision.raise` prints both.

**Fixtures.** An instrumented SQLite run of `go test ./...` logged every question the check saw: 37 distinct, 17 of them warned.
- `TestGoldenSizes2b` (`internal/decision/size_test.go`): its filler questions at the 300-character limit in each script, raised and amended, warn, rightly: filler at the limit that ends mid-word or with no mark looks cut, and the worst case must stay for every read that shows the question. Its two raise acknowledgements failed the 512-byte budget (822 and 836 bytes) with the warning in; they are now measured less `question_cut` by `wantAckCut`, which also asserts that it is there.
- `internal/apitest/resume_test.go:158`: a question filled with 漢 to 300 characters; it warns rightly, for the same reason, and the test reads no warning.
- `web/e2e/39-decision-keys.spec.ts`: its two questions now end with "?"; the spec reads neither the warning nor the text (not run here).
- Not raises: the decision rows of `internal/apitest/testdata/slice2b-world.json`, web labels and unit-test data, `tools/namescan`. The seed raises no decision. Of the upgrade worlds only `scripts/upgrade-worlds/4.sh` raises one, and its question ends with "?" (`:109`); 2c.sh's questions are entries. Every demo question ends with "?" but `demo/slice-2b.sh`'s `--keep` filler at the limit (`:701`, 300 "Q"s), which warns rightly and whose raise reads only the exit code. (Second review.)

**Red runs** (in `hotfix-31-work/b119/`): `TestDecisionQuestionCut` before the check was wired, ten "no question_cut" failures, five cases on each engine (`red-item1.txt`); `TestLongQuestionFix`, the raise's and the amendment's fix "Correct question and resend." on both engines (`red-item2.txt`); `TestOpsDescribesAnOperation` on the old descriptions, lacking both lines (`red-item3.txt`).

**Mutants**, each restored from a saved copy and proved with `cmp`:
- The warning's check dropped (`questionCut` returns nil at once): `TestDecisionQuestionCut` failed on both engines (ten "no question_cut"), and `TestGoldenSizes2b`'s `wantAckCut` with it (`mutant1.txt`).
- The mid-word branch dropped: `TestDecisionQuestionCut` failed on "at the limit, mid-word" and "an amendment cutting the question", which got the plain words (`mutant2.txt`).

**Tests.** `TestDecisionQuestionCut` (new; keep: the only test of the warning). `TestLongQuestionFix` (new; keep: the only test of the refusal's fix, with its two controls). `TestOpsDescribesAnOperation`, two lines (keep). `wantAckCut` in `TestGoldenSizes2b` (keep).

## Second review

A review of b2ea3c73..71059e81 (BAT-116 and its fold, the import-graph fix, BAT-119), less the merged phase-2-build documents. Evidence in `hotfix-31-work/review2/`.

**Direction.** Each change does what its card and R318 and R320 say, for any operator (R147): the CLI's words come from the server's own limits, the gate's own tests reach the session bound, `question_cut` warns people and agents alike, and the long question's refusal says where the rest goes. Comments and the API reference say only what is true now (R114).

**End checks**, which the BAT-119 lane left at its cap:

| Check | Result |
|---|---|
| `go test -race -count=1 -timeout 40m ./...`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), as the gate runs it | 52 ok, 11 with no tests, none failed; internal/decision 1,000.6 s, internal/httpapi 413.6 s, internal/cli 229.5 s, internal/api 34.0 s, internal/auth 11.1 s, tools/soak 36.2 s |
| `scripts/guard-check.sh ./internal/decision`, both engines | 160 cases, every one as expected; `decision_question_cut` fails `TestDecisionQuestionCut` on both; the two ok* cases are `supersede_once`'s, older than this batch |
| `gofmt -l .`; `go vet ./...` | silent |
| `scripts/check-api-drift.sh` | none; 157 operations |
| `go test -run '^TestImportGraph$' ./internal/app` | ok |

**Findings.**
1. `question_cut`'s edges hold. "?" with closing quotes or brackets after it, and trailing spaces, passes; so do "？" and "؟". At exactly 300 characters a question ending in a letter or a digit looks cut, at 299 it only lacks its mark, and at 300 ending "?" it passes. A question that ends "?" but stops mid-word ("…hav?") draws nothing: no rule tells it from a whole word. Low, for a follow-up: "?" then a space then a quote, "?**", the CJK closers 」 and ）, and "‽" or "❓" draw the warning; it is a warning only. `questionMax` repeats the schema's `maxLength` with nothing pinning the two.
2. It never refuses: it never passes through `ticket.AgentChecked`, and `TestDecisionQuestionCut` runs under `agent_checks: refuse` with every raise 201. Raise and amend send it. decision.record did not, untested; it is now pinned (below). decision.reclassify's reply has no `warnings` (`api.DecisionReclassifyOut`).
3. The budget, low, the coordinator's call: `question_cut` comes after `fitRaise` and `fitAmend`, whole, as `bare_attachment` does, and the API reference says so. A question ending "?" draws none, so its reply is unchanged. One with no mark adds about 330 bytes (inferred from the detail's length), which takes an acknowledgement past R44's 512 bytes when it was over about 180 without it; `TestGoldenSizes2b` measures the acknowledgement less it.
4. The refusal's fix holds. Every huma adapter's context returns its operation; a nil context or operation gives "", which names none. Only a refusal whose one violation is `question`'s `maxLength` on decision.raise or decision.amend changes. decision.record, the other operation with a 300-character question, keeps the schema's fix; that was untested and is now pinned (below).
5. The import graph holds: `api.SessionLife` and `api.SessionUnseen` are the one source, `auth.SessionLife` and `auth.Unseen` are those constants, and the values, so the CLI's words, are unchanged.
6. BAT-116's fold holds. Under the gate's full parallelism tools/soak took 36.2 s for both engines; alone, `TestSessionBoundReached` took 26.2 s, the bound refusing 4 starts on each engine. `defaults()` equals the old flags' defaults (a 500 ms write time-out, 1 stall per mille, durable commits, 25% cancelled), and `remapAtCap`, true by default, keeps the old condition on the timed remap; check-all passes only `-engine`, `-rounds` and `-out`, so its soak is unchanged.
7. Applied at 2be3948b: a set-up fault in tools/soak's `world.go`, `remap.go` or `workflow.go` called `os.Exit(2)`, taking the whole test binary down in the gate. While `run` builds the world, `fatal` now panics a `setupFault`, which `buildWorld` recovers and returns; `run` closes the server and the app and returns it, and `main` exits 2 on it as before. A fault outside the set-up still ends the process. `TestSetupFaultIsRunsError` (new; keep: the only test of it) sets the `setupFault` hook in `options`; red with the building flag never set, when the test binary exited 2 with "soak: set-up: a fault" (`red-setup.txt`); green with tools/soak whole under `-race` on both engines (`green-soak.txt`, 34.2 s). `go run ./tools/soak -rounds 1 -non-durable` passes, and `-workers 3` exits 2 as before. The BAT-116's fold section's "still exits the process" no longer holds.
8. Text: the API reference's decision.record row said its `warnings` are decision.raise's, which took in `question_cut`; it now says never `question_cut`. The BAT-119 section's sentence on the upgrade worlds was inferred; it now names 4.sh's question and the demos'. The commits table's two "this commit" rows name their hashes, and a39e21c9 has its row.

**Pins**, applied at 62b6fe9c, each the killer below: `TestDecisionQuestionCut` records a decision whose question has no mark and wants no `question_cut`; `TestLongQuestionFix` wants decision.record's long question to keep the schema's fix. Both green on both engines.

**Mutants**, each restored with `git checkout` and proved with `cmp` against the saved copy and HEAD (`mutants.sh`, `mutants.out`):

| Mutant | Killer |
|---|---|
| `"` dropped from `questionClosers`, so a question ending "?" and a quote warns | `TestDecisionQuestionCut`, "a question in quotes", both engines |
| The refusal's fix for every operation (`questionOps[op]` dropped) | survived the lane's `TestLongQuestionFix`; killed by its "a record" row, both engines |
| decision.record warns `question_cut` | survived the lane's `TestDecisionQuestionCut`; killed by its "a record" case, both engines |
