# Hotfix batch 25: a review never falls to a person by default, and review_required names the reviewer's scope (BAT-123, BAT-122)

Each card is product-wide (R147): it holds for any operator's server.

## Premise

Confirmed at 27a95236:
- `internal/ticket/reviewneeds.go:30-34` (the doc) and `:173-180`: a ticket in a review state whose review edges name no role, with no assignee but who wrote it, waited on every person who acts in the workspace (`case len(roles) == 0 && person`, `actsAsPerson` at `:264`), owed by `any_human`; an agent never got it (`case i < 0: continue`). That is R230's fallback, the one R346 removes.
- One reader: `ticket.Review` has one caller, `internal/needs/get.go:174`, and Needs me's counts, the app bar's among them (`needs.get?fields=counts`), come from the same rows. The digest's owed part reads `wait.Owed` and `proposal.Owed` (`internal/digest/digest.go:344-360`), never Review; `internal/notice` and `ticket.list ready_for=me` (`internal/ticket/ready.go`) never read review states. So the one change in `Review` makes every reader agree.
- No `review_submit` scope and no reviewer preset exist: the scopes are read, write, decide, propose, provision, attach, claim and the arcs levels (`internal/registry/spec.go:297-343`), and `review.submit` needs `write` (`internal/api/register.go:994`). `review_submit` is the phase-1 MCP tool's name and `reviewer` a phase-1 MCP profile (`docs/phase-1/api-reference.md:74`, `:350`); no profile exists in the product. So this batch reads "holds review_submit" as "holds `write`", the scope `review.submit` needs.
- `review_required`'s fix: `reviewFix` (`internal/ticket/review.go:108`), from `transition.go:509` and `propose.go:106`. A caller whose connection lacks `write` reaches it only through `proposal.create`, since `ticket.transition` and `claim.take`'s `move_to` need `write` themselves.
- `scope_missing` on a connection already says "Ask … to add write to connection …, on the web: Team, then <agent>, then its connections" (`internal/core/stages.go:827`).

## BAT-123 (R346): who a review falls to

`reviewSpace` now sends the fallback through `fallsTo`:
- **Assigned, or a role the review edges name:** unchanged, for a person or an agent.
- **Under `"session"`:** the agents that wrote the ticket, which review through a second session (R305). When only a person did the work, no one.
- **Under `true`:** `reviewingAgents`, the agents with a live connection (not revoked, not expired, listing the workspace) that holds `write`, members above viewer and not disabled, but those that wrote it. People (a member above viewer, never the writer) get it, owed by `any_human` (R233), only when no such agent is left.
- An assignee outside the writers still takes the ticket in place of the fallback. People's Approve rows and "Move without that review" are unchanged.
- Guards: `review_people_default` (off: R230's people fallback), `review_agents`, `review_session_writer`, and `review_people` and `review_any_human`, kept with `review_people` narrowed to the last fallback.

## BAT-122: review_required names the scope

When the caller's own connection lacks `write`, `reviewFix` adds "the reviewer's connection needs the write scope, which review.submit needs and yours lacks (an admin adds it on the web: Team, then the agent, then its connections)". Under `"session"` it then leaves out the caller's own second session, which could not submit one. `review.submit`'s own 403 already says how an admin adds `write` on Team; the test pins it. Guard `review_fix_scope`. No `review_submit` scope and no reviewer preset exist, so neither is built: the words name `write`, the scope `review.submit` needs, and how an admin adds it (R353).

## Red runs

In the lane's evidence folder (`red.log`), before the change, both engines:
- `TestNeedsReviewPeople`, rewritten for R346: under true, pat saw all three tickets (want its assignment alone), lead saw impl-1's (want none), and coord-1, rev-1 and impl-1 saw none. Under "session", impl-1 did not see the ticket it wrote (want it), and pat and lead saw it.
- `TestNeedsReviewArc`, now read by coord-1, an agent that may review: no rows.
- `TestMoveProposalNeedsReview`: plan-1's fix (read and propose) named no scope. Its `review.submit` 403 check passed already.
- Playwright 47 with the old `needsWorld`: "Expected: 1, Received: 0" Review rows for lead (`pw-oldworld.log`). Spec 32 failed on the bar's "Needs me, 7" before its world named lead (`pw-more.log`).

## Mutants

Each was applied, run on both engines and restored from a saved copy. Each restore was proved with `cmp`, and the tree with `git diff --quiet` (`mutants.sh`, `mutants.out`):

| Mutant | Killer |
|---|---|
| the people fallback restored (`return person, true` under true) | `TestNeedsReviewPeople/true`, both engines: pat sees all three, lead sees impl-1's |
| "session" rows sent to people | `TestNeedsReviewPeople/session`, both engines: impl-1 sees none, pat and lead see it |
| review_required's fix without the scope words | `TestMoveProposalNeedsReview`, both engines |

## Tests

- `TestNeedsReviewPeople` (rewritten, each kind under each engine; keep, merged: the one test of who a review falls to: the owner-like lead sees no row for an agent's unassigned ticket; the writing agent under "session"; reviewing agents under true; people when no agent is left, owed by any_human; an assigned person; a role holder).
- `TestNeedsReviewArc` (changed: coord-1 reads the rows; keep).
- `TestMoveProposalNeedsReview` (extended with plan-1; keep).
- Playwright worlds: `needsWorld` and spec 32 now name lead as the reviewer of the demo's ticket in review (`demoReviewer`). Spec 105's world has no other agent that may review, so its row still waits on anyone here, as R346 keeps. Only its comments change.

## Checks

Each gated by the load wait (16):

| Check | Result |
|---|---|
| `gofmt -l .`, `go build ./...`, `go vet ./...` | silent |
| `scripts/check-api-drift.sh` | none; 157 operations |
| `go test -run '^TestImportGraph$' ./internal/app` | ok |
| `go test -count=1 -timeout 40m`, both engines (`BATON_REQUIRE_PG=1`): ticket, needs, digest, notice, focus, entry, api, httpapi, apitest, proposal | 10 ok, none failed |
| `scripts/guard-check.sh ./internal/needs ./internal/ticket ./internal/proposal`, both engines | 347 cases in 3 packages, every one as expected (needs 177, proposal 178, ticket 439 tests pass with every guard on); the two `ok*` cases (`code_reissued`) are not this batch's |
| `npm ci`, `npm run typecheck` (web) | clean |
| Playwright, desktop and phone, `BATON_E2E_BUILD=1` (UI and binary rebuilt), SQLite: 47, 48, 105, 130, 172, p01, and 32, 42, 123, 160, which also read Review | 50 passed, 8 skipped (screen captures without `BATON_SCREENS`) |

## Agents read their reviews (R353)

R346 sends a review with no role and no assignee to agents. R353: it must reach them where agents read.

**Premise**, confirmed at 062fb92d:
- The digest's owed part read `wait.Owed` and `proposal.Owed` alone (`internal/digest/digest.go:344-360`), and its ready part `ticket.ReadyMine` (`:384`). `ticket.list ready_for=me` read `ReadyMine` too (`internal/ticket/read.go:393`), whose `readyAll` reads ready- and active-category states only (`internal/ticket/ready.go:167`). `ticket.Review`'s one caller was Needs me (`internal/needs/get.go:174`). A review that fell to an agent showed only on the web's Needs me.
- No notice or notification exists for a Review row, to a person or an agent. `notification.list`'s kinds are claim_taken_over, claim_broken, answer_overridden, escalated, arc_paused, arc_sent_back, item_due (decisions only, `internal/needs/notify.go:290`) and sign_in_failed. The session notices (`internal/notice/notice.go`) name no review. So the digest is how an agent hears of one, as R353 allows, and no notice is built.

**The fix:**
- `ticket.ReviewsMine` lists Needs me's Review rows for the caller in a workspace, from the same `reviewSpace`, each saying what to do. When the caller wrote or held the ticket (an agent under `"session"`, R305), the row says "review it through a second session". Any other row says "review it with review.submit".
- The digest's owed part adds them after the waits and proposals, and its count counts them.
- `ticket.ReadyForMe` answers `ticket.list ready_for=me` and fills the digest's ready part. It lists `ReadyMine`'s tickets with the reviews placed after the work in hand and before the new work (rank groups 0, 1 and 2). A review's row carries no "what blocks".
- `ReadyMine` itself is unchanged, so a claim refusal's fix (`nextReady` in `internal/focus`) never offers a review to claim: a claim would make the second session a writer.
- The digest is cut to its budget as before, from the end, each part keeping its first row.
- `owed.list` still lists only waits and proposals, as R226 keeps it, so the owed part's call is `needs.get` when the part holds a review, and `owed.list` otherwise (applied in review, below).
- A ticket that only a person worked on falls to nobody under `"session"`, as R346 reads.
- Guard `ready_review`. The API doc strings for the owed and ready parts, `ready_for` and `why` say so (gen-api, then check-api-drift). The README's reviews, digest and Ready for me paragraphs and the API reference's `ready_for_me` and digest rows say so too.

**Tests.** `TestNeedsReviewPeople` (keep) checks the three readers against Needs me at each of its steps, under true and `"session"`: an agent's digest (owed and ready parts) and everyone's `ticket.list ready_for=me`. A person signed in on the web reads no digest. It covers these cases:
- under `"session"`, impl-1, the writing agent, gets solo through a second session;
- under true, coord-1 and rev-1 get theirs with review.submit;
- lead and vic, people who are neither, get none;
- each row's words.
`TestUpgradeFromSlice3World` (keep) reads slice 3's ready list as before, and beside it the reviews Needs me lists.

**Red run** (before the code): `TestNeedsReviewPeople` failed on both engines, with 54 readers disagreeing with Needs me, such as "coord-1's ready_for=me under true: [], want Needs me's [PA-1 PA-3]".

**Mutants**, each run on both engines, restored and proved equal to the commit with `cmp`:

| Mutant | Killer |
|---|---|
| the digest's owed without the Review rows | `TestNeedsReviewPeople`, true and session, both engines ("impl-1's the digest's owed under true: [], want Needs me's [PA-3]") |
| `ready_for=me` (and the digest's ready part) without them | `TestNeedsReviewPeople`, true and session, both engines ("pat's ready_for=me under true: [], want Needs me's [PA-2]") |
| the digest's owed lists every ticket in review, those that don't fall to the agent included | `TestNeedsReviewPeople`, true and session, both engines ("coord-1's the digest's owed under true: [PA-1 PA-2 PA-3], want Needs me's [PA-1 PA-3]") |

**Checks:**

| Check | Result |
|---|---|
| `gofmt -l`, `go build ./...`, `go vet ./...` | clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | regenerated; no drift, 157 operations |
| `go test -run TestImportGraph ./...` | ok |
| `go test -count=1 -timeout 40m`, both engines (`BATON_REQUIRE_PG=1`): digest, ticket, needs, notice, entry, api, httpapi, apitest, focus, item, claim | 11 ok (apitest after its upgrade test read the reviews) |
| `scripts/guard-check.sh ./internal/digest ./internal/needs ./internal/ticket`, both engines | 284 cases in 3 packages, every one as expected, the four `ready_review` cases failing as they should (digest 19, needs 177, ticket 439 tests pass with every guard on, none skipped on PostgreSQL) |
| Playwright | not run: no web reader changed (only the generated `schema.d.ts`) |

## Review

**Direction:** the batch builds R346 and R353 as ruled, and BAT-122's words as R353 reads them. Verdict: merge, with the items applied below.

**Who sees a Review row** (`TestNeedsReviewPeople`, green on both engines after the review): under true, the owner-like admin, lead, sees none while an agent that may review is left; coord-1 and rev-1, agents that may review, see an agent's ticket; the writing agent never sees its own; pat, an assigned person, and rev-1, once the edge names its role, see theirs; people see it, owed by any_human, only when no agent is left. Under `"session"`, the writing agent alone. Every ticket in review has a reviewer who sees it, but for a ticket worked only by a person under `"session"` (R353 accepts it) and finding 4.

| # | Severity | Finding | Verdict |
|---|---|---|---|
| 1 | medium | The digest's owed part named `owed.list` as its call while it held reviews, which `owed.list` never lists, so an agent sent there for the rest of its owed rows found no review. | Applied at 38807b3a: the part names `needs.get`, which lists the owed rows and Review, when it holds a review; `owed.list` otherwise. The API reference says so. Red before the change, both engines: "impl-1's digest's owed part names "owed.list", want "needs.get"". |
| 2 | low | No test pinned `reviewingAgents`' expired connection. Revoked, a connection that doesn't list the workspace, and a viewer membership are left out in the same query and are untested too. | Applied at 38807b3a: exp-1, with write on an expired connection, counts as no reviewer. The other three stay a follow-up. |
| 3 | low | Nothing pinned that a claim refusal's fix (`nextReady`) never offers a review. | Applied at 38807b3a: `TestAtLeastReserves` puts a review that falls to the refused agent under the arc it may claim in. |
| 4 | low | Under `"session"`, a ticket whose writing agents can no longer review (disabled, or gone from the workspace) waits on nobody (`fallsTo`); the record named only a person's own work. | For the coordinator: who reviews then. |
| 5 | low | Cost: `reviewSpace` reads `blocksLine` for each row and `ReviewsMine` drops it; the digest reads `reviewSpace` twice a workspace; `ticket.list ready_for=me` now reads it too, and `TestReadyAtScale` (R232's budget) holds no ticket in review. | Fold item: skip `blocksLine` for `ReviewsMine`, and measure ready_for=me with tickets in review. |
| 6 | nit | A person's `ticket.list ready_for=me` says "review it with review.submit". No web page reads ready_for=me. | Accepted. |

**The rest of the brief:**
- Each row says what to do: an agent's own work under `"session"` through a second session, any other with review.submit (the test's `do`, VERIFIED). The owed and ready parts keep 5 rows and `fit` cuts from the end, so many reviews add to the counts only (INFERRED from `part` and `fit`).
- A ready_for=me cursor from the previous binary has no version. Its rank 1, then new work, now reads as the reviews' group, so its next page lists the new work again from the start. On that page alone it may skip reviews numbered at or below the cursor's when its order was 0; a fresh read lists them. No refusal (INFERRED from `read.go`'s cursor).
- BAT-122 for an agent whose connection lacks write: under `"session"` the fix names another agent or a person, not its own second session, and says the reviewer's connection needs write and where an admin adds it. It reads right.

**Mutants**, each on both engines, restored and proved equal with `cmp`:

| Mutant | Killer |
|---|---|
| an expired connection counted as a reviewer | `TestNeedsReviewPeople/true`, both engines ("lead's Review once only impl-1 may review: [], want [PA-1]") |
| a claim's next-ready fix offers a review (`nextReady` reads `ReadyForMe`) | `TestAtLeastReserves`, both engines ("the fix_call is /v1/tickets/PA-7/claim; want claim.take on PA-6 or the ready list") |
| the owed part names `owed.list` when it holds reviews | `TestNeedsReviewPeople`, true and session, both engines |

**Checks** at 38807b3a, each gated by the load wait (16):

| Check | Result |
|---|---|
| `gofmt -l`, `go vet` on digest, needs and ticket | clean |
| `go test -count=1 -timeout 40m`, both engines (`BATON_REQUIRE_PG=1`): ticket, needs, digest, apitest | 4 ok |
| Playwright 47, 48 and 105, desktop and phone, `BATON_E2E_BUILD=1` (UI and binary rebuilt), SQLite | 15 passed |
| guard-check | not run: no rule added |

Reconciled, not rerun: the first lane's 10 suites and 347 guard cases, the second's 11 suites (apitest after its upgrade test read the reviews) and 284 guard cases, and both lanes' mutants, each restored with `cmp`.

## Fold (R358)

The coordinator's calls on findings 2, 4 and 5 (R358), each red first on both engines.

1. **Under `"session"`, a ticket whose writing agents can no longer review falls as under true.** An agent can no longer review when it is not one of `reviewingAgents`: disabled, gone from the workspace, or with no live connection to it that holds `write`. When an agent wrote the ticket (`agentWrote`, from the writers' kinds) and none of its writers may review, `fallsTo` sends it to the workspace's other agents that may review, and to its people, owed by any_human, only when none is left. While a writer may review, the ticket waits on the writers that may; a ticket only a person worked still waits on nobody (R353). Needs me, the digest and ready_for=me all read `reviewSpace`, so they agree. Guard `review_session_gone`.
   - `TestNeedsReviewPeople/session` drops impl-1, solo's writer, out three ways in turn: its connection lacks `write`, it is disabled, it is gone from PA. Each time coord-1 and rev-1 see solo in Needs me, the digest's owed and ready parts and ready_for=me, and impl-1, while it can still read, sees none. Then, with no agent left that may review, solo falls to pat and lead, owed by any_human.
   - Red with the tests on 3de22d47, `/session` alone on both engines: "coord-1's Review once impl-1 lacks write: [], want [PA-1]", "rev-1's Review once impl-1 is disabled: [], want [PA-1]", "lead's Review once no agent left may review solo: [], want [PA-1]".
2. **`baton wait` points where reviews are listed.** `owedHint` reads needs.get's counts (`fields=counts`, at most 1 KB) and names `baton call needs.get, which lists your reviews` when Review counts one, and `baton call owed.list dir=by party=me` otherwise or when the counts can't be read. The first run's note and the refusal of a cursor from before a restore use it; the help text and the README say so. `TestWaitOwedHint` runs both against a fake server that answers needs.get's counts. Red before the change: "2 reviews owed, a first run: exit 8: ... read what you already owe with baton call owed.list dir=by party=me", and the same for the epoch refusal.
3. **The three untested exclusions.** The people step of `TestNeedsReviewPeople`, now under both kinds, adds rvk-1 (its connection revoked), oth-1 (its connection lists PB alone, its PA membership kept) and vw-1 (PA's viewer), each holding `write`, beside exp-1 (expired). If any counted as a reviewer, solo would not reach pat and lead. They pin behaviour already right, so their red run is the viewer mutant below.
4. **The review rows once per read.** `reviewSpace` reads a row's cost (`blocksLine`) only for Needs me's `Review`; `ReviewsMine` reads none. The digest reads `ReviewsMine` once a workspace, for its owed part, and places the same rows in its ready part with `WithReviews`, the placement `ReadyForMe` uses for ticket.list ready_for=me. `TestReadyAtScale` (`BATON_MEASURE=1`) holds a ticket in review, under review_by_other true, that falls to the agent, and fails unless the agent's ready_for=me lists it.

| `TestReadyAtScale`, warm ready_for=me reads, median | with the review ticket, before | after |
|---|---|---|
| SQLite, agent | 11.4 ms | 11.2 ms |
| SQLite, person | 18.9 ms | 18.2 ms |
| PostgreSQL, agent | 10.1 ms | 8.9 ms |
| PostgreSQL, person | 11.1 ms | 10.4 ms |

Every read is within R232's 200 ms.

**Mutants**, each on both engines, restored and proved equal with `cmp`:

| Mutant | Killer |
|---|---|
| a disabled writer still counted as the reviewer (`reviewingAgents` keeps disabled agents) | `TestNeedsReviewPeople/session`, both engines ("coord-1's Review once impl-1 is disabled: [], want [PA-1]") |
| wait's hint names `owed.list` when a review is owed | `TestWaitOwedHint` ("2 reviews owed, a first run: ... with baton call owed.list dir=by party=me") |
| a viewer membership counted as a reviewer | `TestNeedsReviewPeople/true` and `/session`, both engines ("lead's Review once no agent left may review solo: [], want [PA-1]") |

**Tests:** `TestNeedsReviewPeople`'s new steps, keep; `TestWaitOwedHint`, keep; `TestReadyAtScale`'s ticket in review, keep.

**Checks** at the fold's second commit, each gated by the load wait (16):

| Check | Result |
|---|---|
| `gofmt -l .`, `go vet ./...` | clean |
| `go test -count=1 -timeout 40m`, both engines (`BATON_REQUIRE_PG=1`): ticket, needs, digest, cli, apitest | 5 ok |
| `check-api-drift` | none; 157 operations |
| `TestImportGraph` | ok |
| `scripts/guard-check.sh ./internal/needs ./internal/ticket`, both engines | 277 cases in 2 packages, every one as expected, `review_session_gone`'s two among them |
| README and API reference | their words follow the checks, text only |

## Fold check

The fold fits the coordinator's call: under `"session"`, while any writer may review, the writers that may are the ticket's reviewers and the others see no row; once none may, it falls as under true; a ticket only a person worked waits on nobody (R353). The check reconciled the fold's runs (its mutants failed on both engines, guard-check ended at 277 cases as expected) and applied two items:
- **A writer's own connection expiring, and a writer re-added to the workspace,** pinned in `TestNeedsReviewPeople/session`. The drop table gains "has an expired connection" (only the writer's connection, which the fold's steps never expired), and after "is gone from PA" impl-1 is added back: solo waits on impl-1 alone again, and coord-1 and rev-1 lose it. The re-added step pins the call as built, with no red run.
- **`baton wait`'s hint when the counts can't say.** The fold named `owed.list` when the counts read failed. needs.get's owed part holds what `owed.list dir=by party=me` lists and the reviews besides, so the hint now names `needs.get` unless the counts answer and count no review. That covers a failed read and a busy server that leaves Review in `unread`, whose counts read 0. `TestWaitOwedHint` gains both. Red on the fold's `wait.go`: "-1 reviews owed, a first run: exit 8: ... read what you already owe with baton call owed.list dir=by party=me", and the same for the epoch refusal and for the unread case.

**Mutants**, each restored and proved equal with `cmp`:

| Mutant | Killer |
|---|---|
| an expired writer still counted (`reviewingAgents` keeps expired connections) | `TestNeedsReviewPeople/session`, both engines ("coord-1's Review once impl-1 has an expired connection: [], want [PA-1]"), and `/true`'s people step |
| the hint ignoring a second workspace's reviews (needs.get's `ticket.Review` reads the first workspace alone) | none in `./internal/needs`, both engines: it survives. The hint reads needs.get's counts with no workspace, and `scopeOf` makes them span every workspace, so the hint is right by construction, but nothing pins reviews from a second workspace in the counts |
| `blocksLine` dropped from Needs me (`Review` reads no cost) | `TestNeedsReview`, both engines ("impl-1's ticket in pat's Review: ... Cost: ...") |

**Readings, not tested:** a ticket written by an agent and a person falls as under true once the agent can't review, and the person writer is left out before `fallsTo`. An arc in its review step takes the same path through its own workflow (`ForType`, `bySession`). The digest's ready part keeps R232's order through `WithReviews`, shared with ready_for=me. `TestReadyAtScale`'s review row is asserted only under `BATON_MEASURE=1`.

**Follow-ups:** a pin for needs.get's Review count over two workspaces. needs.get's `unread` enum in the API omits `review`, which the owed part's sections include.

**Checks:** `gofmt -l` and `go vet` on the changed packages, clean. `go test -count=1`, both engines: needs, digest and cli ok. The ticket package has no change since the fold's run.

## Commits

| Commit | What |
|---|---|
| ed6a4062 | R346 and BAT-122: `fallsTo`, `reviewingAgents`, `reviewFix`'s scope words, the guards, the tests |
| 3b09c83d | guard cases by kind, the API reference and README, `needsWorld` names lead |
| 6dc93258 | spec 32's world, `demoReviewer` |
| 062fb92d | this record |
| 7cb14264 | R353: `ReviewsMine`, `ReadyForMe`, the digest's owed and ready parts, guard `ready_review`, the tests, the API docs, README and API reference |
| bd018bef | R353's section of this record, and BAT-122's words on `write` |
| 38807b3a | review: the owed part names `needs.get` when it holds a review; pins for an expired connection and a claim's fix |
| 3de22d47 | the review's section of this record |
| 88366e36 | fold (R358): `fallsTo` under `"session"` once no writing agent may review, guard `review_session_gone`, the three exclusions' pins, the review rows' cost read for Needs me alone, the digest reading its reviews once, `TestReadyAtScale`'s ticket in review |
| b2a4d4fa | fold (R358): `baton wait`'s hints name needs.get when a review is owed, `TestWaitOwedHint` |
| 9a7cc9d0 | the fold's section of this record, the README's and the API reference's words |
| b746e922 | fold check: `TestNeedsReviewPeople/session` pins a writer's expired connection and a writer re-added to the workspace |
| 268161be | fold check: `baton wait`'s hint names needs.get when the counts can't say, `TestWaitOwedHint`'s failed read and unread Review |
| this commit | the fold check's section of this record |
