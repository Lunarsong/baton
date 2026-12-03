# Duplicates and related tickets: design

**Summary.** O10: agents file tickets that already exist, and fix tickets they never knew existed. Baton answers both locally, without embeddings or outbound calls. Tickets carry **signals** (paths, an error fingerprint, test names, commits). One ranker combines field-weighted BM25 with exact structural matches, behind `ticket.similar`. An agent's `ticket.create` is refused while a strong candidate is unnamed: the agent folds its report in, links it, or says why it differs. People get a soft panel. Hand-offs, pull-request links and closes list the open tickets the work may also resolve. `ticket.mark_duplicate` merges without unblocking anything. Events record what was shown and what the agent said, so the rates come from the log.

- **Status:** proposed on 2026-10-13 under O10. Written during a CPU hold: every byte, time and memory figure is **inferred, not run**.
- **Inputs:** the brief; design 1, 2, 5, 7, 10, 15; appendix A2, A5, B, C1 to C3; [owner-sync](owner-sync.md) (O1, O8, O10); the [2c](slice-2c-plan.md), [GitHub](github-plan.md), [2d](slice-2d-plan.md), [3](slice-3-plan.md), [4](slice-4-plan.md) and [5](slice-5-plan.md) plans and rulings; [brief coverage](brief-coverage.md); the code at 7b94a06.
- **Not here:** agents losing track of todo lists is O11's evaluation (`agent-tracking-evaluation.md`).

## 1. Why agents file duplicates and miss related work

1. **Filing is free; searching is optional.** A required "I have searched" checkbox gets ticked without a search.
2. **One phrasing.** An agent searches in its own words; Claude Code's own issue bot runs five parallel searches with different keywords per new issue.
3. **The strongest evidence is not text:** the same error, test or file.
4. **Races.** Five agents hit one red CI run within a minute; each searches before the others file.
5. **Fixed work hides.** A match on a done ticket is usually a regression, which deserves a new, linked ticket.
6. **Nothing compares a change with open tickets.** `Fixes #12` closes only what its author already knows.

## 2. Prior art, and what Baton takes

| Prior art | What it does | Baton takes |
|---|---|---|
| GitHub issue forms' required ["I have searched the existing issues"](https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/syntax-for-issue-forms) | Self-attestation nobody checks | The step, checked: the agent names the keys Baton found |
| GitHub's ["Duplicate of #N"](https://docs.github.com/en/issues/tracking-your-work-with-issues/administering-issues/marking-issues-or-pull-requests-as-a-duplicate) (undoable) and [closing keywords](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue) | Marks duplicates; closes issues the author names | A recorded, reversible merge; `fixed-by` suggested, not remembered |
| [wow-actions/potential-duplicates](https://github.com/wow-actions/potential-duplicates) | Title edit distance on new issues; a label and comment | Check at creation; text is one signal of several |
| Claude Code's [dedupe command](https://github.com/anthropics/claude-code/blob/main/.claude/commands/dedupe.md) and [auto-close script](https://github.com/anthropics/claude-code/blob/main/scripts/auto-close-duplicates.ts) | Five sub-agent searches; at most 3 candidates in a comment; auto-closed after 3 days unless the author objects | Every signal in one call; refuse *before* filing, not comment after |
| Linear's [similar issues](https://linear.app/blog/using-ai-to-detect-similar-issues) (2023-11-29: pgvector embeddings in the composer, triage and support) and [Triage Intelligence](https://linear.app/docs/triage-intelligence) (accept or dismiss, with reasoning) | Suggestions, accepted or dismissed | The composer panel; recorded dismissals; embeddings only as an optional local re-ranker (ruling 12) |
| Jira's [`duplicates / is duplicated by`](https://support.atlassian.com/jira-software-cloud/docs/link-issues/); [marketplace apps](https://marketplace.atlassian.com/apps/1212706/find-duplicates-detect-similar-issues-find-related-issues) that detect similar issues | A link type; a creation panel | 2c's `duplicates` link; the panel |
| BM25 ([Robertson and Zaragoza](https://doi.org/10.1561/1500000019)); BM25F with structured fields for bug reports ([Sun et al., ASE 2011](https://ieeexplore.ieee.org/document/6100061)); [Runeson et al., ICSE 2007](https://doi.org/10.1109/ICSE.2007.32) (about two thirds found from text); [Zhang et al., TOSEM](https://arxiv.org/abs/2212.00548) ("a simpler technique outperforms recently proposed sophisticated techniques") | Field-weighted lexical ranking plus non-text fields | BM25F over title, summary and entries, plus structural signals; no model |
| [Sentry's grouping](https://docs.sentry.io/concepts/data-management/event-grouping/), [Socorro's signatures](https://socorro.readthedocs.io/en/latest/signaturegeneration.html), [ReBucket](https://doi.org/10.1109/ICSE.2012.6227111) | Group crashes by type, normalised message and in-app frames, no line numbers | The error fingerprint; Sentry's repeat count becomes the fold |
| The [GitHub MCP server](https://github.com/github/github-mcp-server)'s `search_issues` | A search the agent may skip | The check rides on `ticket_create` itself |

## 3. Signals and the related-ticket query (part 2)

**Signals** are a new `signals` object written by `ticket.create` and `ticket.update`: linted (I12), versioned, needing no lease (evidence, 4.1).

| Signal | Limit | Also derived from |
|---|---|---|
| `paths` (repository-relative; `./`, `a/`, `b/` and backslashes normalised) | 20 of 200 characters | Hand-off `work.paths`; a finding's `at`; the GitHub step's push paths |
| `error`: `signature`, `fingerprint` | 500 characters; 16 hex | — |
| `tests` (top-level names) | 10 of 200 characters | — |
| `commits` (7 to 40 hex) | 10 | Hand-off `work.head`; commit links; `merged_revision` |
| Labels | As configured | — |

**Fingerprints are computed by the client.** `similar.Fingerprint` follows Sentry and Socorro. It keeps the error type and the message with numbers, ids, UUIDs, quoted strings, URLs and paths replaced by placeholders. It adds the top 3 in-app frames as function and file base name, without line numbers, skipping runtime, library and vendored frames; `--- FAIL: TestX/sub` gives `TestX`. The fingerprint is 16 hex characters of the signature's SHA-256. The CLI (`--error-file`) and the MCP bridge run it locally, so a raw trace's absolute paths and user names never leave the machine. The server runs the same function on any `signature` it receives; one holding a local path meets the lint, whose fix names `--error-file`.

**Terms.** `similar.Terms`, which slice 5's search reuses: NFKC and case folding; identifiers split (`applyGiftCard` gives `apply`, `gift`, `card` and the whole); a short stop list; numbers of 3 or more digits kept; character pairs for scripts without spaces; no stemming (slice 5's `simple`).

**Ranking:** `score = 100 × min(1, 0.7·L + S)`.
- *L* is BM25F (k1 1.2, b 0.75) over title ×3, goal ×2, status, next and notes ×1, and current entries ×0.5 (their first 1 KB each), divided by the query's score against itself. Collapsed entries do not count, so superseded statements stop matching.
- *S* adds 0.6 for the same fingerprint, 0.3 for a test or commit, 0.2 per shared path up to 0.4 (a shared directory alone 0.1), and 0.05 per label up to 0.1.
- **Bands:** *strong* is 70 or more, *possible* 40 or more. Text alone is strong only when nearly identical, and a shared path alone never is.

**Index.** Two derived tables, written in the command outside the hash as 2c's `event_audience` is: `ticket_profile` (field-tagged terms up to 16 KB, title and summary first, then the newest current entries; length; `updated_seq`) and `ticket_signal` (kind `path`, `dir`, `fp`, `test`, `commit` or `label`; value; ticket; source), indexed on (ws, kind, value). Structural matches are plain SQL on both engines. Lexical postings live in memory per workspace: built from `ticket_profile` on first use, advanced after each commit (not in `core.Observe`, which runs inside the command), dropped on restore. One process per database (I22) keeps them exact; the ranking is Go, so the engines agree. Memory is capped at 64 MB per instance; past that, a workspace is scanned. `baton similar rebuild` rebuilds; the `similar_consistent` check and the soak compare with a rebuild; `app.New` refuses to start without the indexer (R33).

| Operation | HTTP | Rules | Out |
|---|---|---|---|
| `ticket.similar` | `POST /v1/workspaces/{ws}/similar` (a read; the body is neither stored nor logged) | read; `text` (4 KB), `paths`, `error`, `tests`, `commits`, `labels`, or `for: PA-7`; `state=open\|all`; `limit` 10 (at most 20) | Rows of key, title, state, category, score, up to 3 `why` ("same error fingerprint", "path checkout/totals.go"), `closed_as`, `judged` ("distinct, impl-2"); `as_of_seq` |
| `similar.dismiss` | `POST /v1/tickets/{key}/similar/dismiss` | write; key; `other`, `reason`. Stops push suggestions for the pair | `similar.dismissed` |

## 4. Find before you file (part 1)

**The `similar` block** (workspace config; admins' floor edits; no proposal turns `agents_may_merge` on):

```yaml
similar: {human_create: panel, strong: 70, possible: 40, agents_may_merge: false}
```

An agent's ticket with a strong candidate is refused until the agent names it, and a possible one warns, in every workspace (R413.1, R415); no setting turns this down or off. People are never refused, on the web or with a personal token.

**`ticket.create` gains** `signals` and three answers:
- `duplicate_of: PA-42` **folds**: no ticket is created; the report becomes a `note` on PA-42, its signals become `ticket_signal` rows of PA-42 sourced from the note (PA-42's own field and version untouched), and the reply says `"folded":true` with PA-42's key. The target must be open (`422 duplicate_of_closed`, whose fix is `relates_to`), since a match on a done ticket is a regression.
- `relates_to` (up to 5 keys) files and links in one command.
- `not_duplicate_of: {keys, because}` files; `because` (200 characters) is required when a named key is strong.

**The check.** After the lint, outside the lock, candidates are ranked at `as_of_seq`. Under the lock (stage 10), profiles updated after it are re-scored, usually none, so two agents filing one failure a second apart cannot both pass. While a strong candidate goes unanswered, the create is refused; *possible* ones are shown only. **Exempt:** the named `parent` (siblings shown, never refusing), `import.apply` and the integration's principal.

```http
POST /v1/workspaces/PA/tickets   [s_R2]
{"idempotency_key":"PA:file:totals-gift","title":"Checkout total wrong with gift card after discount",
 "signals":{"error":{"signature":"AssertionError: total <n> != <n> | applyGiftCard totals.go | Total totals.go","fingerprint":"9f2c41d0a7b3e811"},"tests":["TestCheckoutTotals"]}}
422 {"code":"possible_duplicate","detail":"1 ticket strongly matches.","as_of_seq":1188,
 "candidates":[
  {"key":"PA-42","title":"Checkout flow: wrong total when a discount code and a gift card a…","state":"in-progress","score":91,"why":["same error fingerprint","test TestCheckoutTotals"]}],
 "omitted":0,"fix":"Add your report to PA-42, or say why it differs: resend under the same idempotency key with one of resend_with.",
 "resend_with":[{"duplicate_of":"PA-42"},{"not_duplicate_of":{"keys":["PA-42"],"because":"…"}}],"retryable":false}
```

**`resend_with` is new:** a create body runs to about 4 KB, so a full `fix_call` cannot fit 1.5 KB; it lists fields to merge into the refused request. **A refused command commits nothing,** so the resend uses the same idempotency key without `idempotency_key_reused`. The fold comes first, so an agent following the first fix does not file. Candidates fit at the write limits: at most 5 rows of 200 bytes (title 72, state 40, two reasons of 32), fewer if needed, then `omitted` and a fix naming `ticket.similar`.

**Recorded:** `ticket.created` gains `similar: {mode, shown (5 keys and scores), named, because}` (400 bytes); `ticket.folded` names its target and scores. An agent that calls an open ticket with the same fingerprint distinct sends that ticket's assignees an *FYI* quoting `because`.

**Agents:** the MCP instructions gain one line ("Before filing, call `ticket_similar`; `ticket_create` refuses near-duplicates until you fold, link or name them"). `ticket_similar` joins the `tickets` and `find` groups, so **core gains 0 bytes** (O1).

**UI:** the create dialog's debounced *Similar tickets* panel (5 rows with why; *Open*, *Add my report to it*, *Related*), never blocking; a collapsed *Similar* block on the ticket page with *Mark as duplicate of…* and *Not related*.

## 5. Fixed without knowing (part 3)

**Push surfaces** need a structural match (path, fingerprint, test or commit) and a *possible* score; they list open tickets, never the ticket itself, its children, tickets already linked or dismissed pairs. **Pull surfaces** (`ticket.similar`, the *Similar* block) rank everything.

| Trigger | Surface |
|---|---|
| A hand-off entry (2d's `handoff.write` inherits it); `link.add` of a pull request or commit; a move into review, done or closed | The acknowledgement gains `related_open`: 3 rows (key, title 48 bytes, why 32), a count and the call for more, within 512 bytes (as R44) |
| The GitHub step's `pr.merged` | *Check* for the humans responsible for the merged ticket's agents ("PR 88 merged for PA-7; may also resolve PA-12: path checkout/totals.go"); *FYI* for PA-12's assignees |
| 2d's digest | `may_also_resolve`: unanswered suggestions on work this principal handed off or closed; 3 rows of 160 bytes, cut first within 6 KB |
| Slice 3's notices | "PA-12 may also be fixed by your PA-7" (200 bytes) |

**The agent links** `relates-to`, `duplicates` or the new **`fixed-by`**, with an `evidence` entry, or dismisses. **In Basic agents never close the other ticket:** done needs a human's approval. When PA-7 reaches done, each open ticket `fixed-by` it is a *Check* row with *Close* (the usual move and guards) and *Not fixed* (removes the link). The command's event records `related_shown` (3 keys) for section 7.

## 6. Merging duplicates (part 4)

`ticket.mark_duplicate` (`POST /v1/tickets/{key}/duplicate`; `of`, `expected_version`, `reason`): write and version; under slice 3 the lease, so the holder or a person; `of` open, in the workspace, not itself; agents need `agents_may_merge`. **One command**, recorded as `ticket.merged` (ids, 5 per kind, then counts):

| Part | Effect |
|---|---|
| Link | `duplicates` to `of`, under I21's check |
| **Waits on the duplicate** | **Retargeted to `of`** (`wait.retargeted`), never satisfied: 2c satisfies waits on a closing ticket, which would unblock work silently. A retarget closing a cycle refuses the merge |
| Its open waits | Added to `of` unless identical; decision waits by the system; question waits stay with their question |
| Open items | Moved (`item.moved`) with owner, confidence and evidence; past `of`'s 50, `too_many_items` refuses the merge |
| Decisions | In force or open, they add `of` to their tickets (`decision.ticket_added`); words untouched (I13) |
| Children, links, signals | Re-parented (cycle-checked); external and `relates-to` links copied; signals as `ticket_signal` rows sourced from the duplicate. `of`'s version and each child's rise as recorded effects, as 2d's remap does (its ruling 7) |
| Summary, findings | Quoted in a `note` on `of` |
| Open questions | Closed with it as merged into `of`, with the waits on them, and listed in that note (R414). An agent's merge is refused while one is addressed to a person (R415) |
| State | Into `duplicate` (closed), ending the claim (I17); watchers combined (slice 5) |

**The `duplicate` state.** Basic's only closed state, `wont-fix`, is human-only. New workspaces' Basic gains `duplicate` (closed, from every open state), entered only through `mark_duplicate` (`422 use_mark_duplicate` otherwise). Existing configs are never rewritten (I1, R36): `mark_duplicate` refuses with `422 duplicate_state_missing`, naming the admins and a prepared `config.change` applied on the web in one step (later, 2d's editor); agents may propose it.

**Reopening** is the seed edge `duplicate → ready`, open to any member with a reason (`ticket.unmerged`). It removes the link, returns waits still open on `of` and items still open and unchanged, and lists the rest. An agent's merge or unmerge is a *Check* row for its responsible human, with *Undo*.

## 7. Measuring it (part 5)

`similar.stats` (`GET /v1/workspaces/{ws}/similar/stats?since=`; slice 5 folds it into `stats.get`) computes, by week and creator kind, from events alone:

| Rate | Meaning |
|---|---|
| **Duplicate rate** | (merged + folded) / (created + folded) |
| **Escape rate** | merged / (merged + folded): duplicates that got past filing |
| Escapes **shown and overridden** compared with **never shown** | The first means sharpening the agents' instructions; the second means tuning the ranker |
| **False-block rate** | Creates passed by `not_duplicate_of` whose named key was not linked to or merged with them within 30 days |
| **Missed-related rate** | Open tickets later linked to a ticket S, or closed within 7 days of S's close while sharing a structural signal with it, that S's `related_shown` never listed |
| **Ignored-related rate** | Listed, but neither linked nor dismissed within 7 days |
| Time to merge | Median hours from a duplicate's creation |

**The acceptance run should show** (pre-registered, both engines):
1. **The burst:** five agents hit one failing test within 10 s, giving one ticket and four folds.
2. **A labelled corpus** in Project A: 300 tickets, 40 duplicate and 30 related pairs, half with error text, a quarter with paraphrased titles. Recall@5 is ≥ 0.9 for duplicates sharing a fingerprint or test and ≥ 0.6 for text alone (Runeson found about two thirds). Strong-band precision is ≥ 0.9, and rankings are byte-identical on both engines.
3. **Fixed without knowing:** `impl-1`'s hand-off of PA-7, touching `checkout/totals.go`, lists PA-12; it links `fixed-by`; `lead` closes PA-12 from *Check*.
4. `similar.stats` reproduces every rate from the run's log.

A missed target is reported as missed; weights change only in slice 5.

## 8. Data, budgets, tests

**Migrations** `<n>_similar.sql` (`ticket.signals`, `ticket_profile`, `ticket_signal`, and `similar_pair` for distinct and dismissed pairs, derived from events outside the hash) and `<n+1>_similar_backfill.go` (no event, I1).

| Response | Budget |
|---|---|
| `ticket.similar` | Rows of 360 bytes; pages of 8 KB |
| `possible_duplicate` | 1.5 KB in all four test texts |
| Acknowledgements: `related_open` · fold · `warn` | 512 · 200 · 200 bytes |
| Never-cut set (R61) · core `tools/list` (O1) | Unchanged · +0 bytes; if output schemas are listed, slice 5's contract measures `related_open` |
| Latency | `ticket.similar` p95 ≤ 50 ms at 10,000 tickets; the create adds ≤ 30 ms outside the lock, ≤ 2 ms inside |

Every database test runs on both engines and fails with its guard off:

| Rule | Test · guard |
|---|---|
| Refused until each strong candidate is folded, linked or named; other keys do not pass | `TestCreateNeedsReview` · `dup_require_review`, `dup_names_strong` |
| Two concurrent filings of one fingerprint: the second is refused under the lock | `TestDuplicateRace` · `dup_lock_rescore` |
| A fold creates no ticket and never targets a done one; people, the parent and imports are exempt | `TestFold`, `TestDupExemptions` · `dup_fold`, `fold_open_only`, `dup_humans_panel`, `dup_exempt_parent`, `dup_import_skip` |
| One ranking on both engines, own workspace only; fingerprints ignore lines, addresses and absolute paths | `TestSimilarParity`, `TestFingerprintStable` · `similar_parity`, `similar_scope`, `fp_normalise` |
| Budgets above | `TestGoldenSizesSimilar` · `similar_fit` |
| `related_open` needs a structural match and skips dismissed pairs | `TestRelatedOpen` · `related_push_structural`, `related_dismissed` |
| A merge retargets waits, moves items, adds decisions, or changes nothing; reopening reverses what is unchanged | `TestMergeCarries`, `TestUnmerge` · `dup_waits_retarget`, `dup_items`, `dup_cycle`, `dup_atomic`, `dup_reopen` |
| The index equals a rebuild each soak round | `similar_consistent` |

**Demo** `demo/find.sh` runs section 7's items 1, 3 and 4, plus a merge and its *Undo*.

## 9. Where it lands (part 6)

| Part | Slice | Why there |
|---|---|---|
| Signals, `Terms`, `Fingerprint`, index, `ticket.similar`, dismiss, stats; find before you file | **A find step right after 2c** | It needs only built tables, plus 2c's links for `relates_to` |
| Merge, `duplicate` state, reopen, `fixed-by`; `related_open` on hand-off entries, PR links and closes | Find step | It moves 2c's waits and items and uses 2c's cycle check; after 2c is confirmed, no two builders share 2c's packages, and 2c is already large |
| Push paths as signals; `pr.merged` rows | **GitHub step** | Pull-request events carry only a `changed_files` count; GitHub's documented [push payload](https://docs.github.com/en/webhooks/webhook-events-and-payloads#push) lists each commit's added, modified and removed paths (up to 2,048 commits). The adapter's `push` row, today head only, gains up to 100 paths per delivery, then a count, for tickets linked to the branch, from webhooks only (its ruling 10): a change at that step's contract, which checks the field names (R71) |
| `handoff.write`'s acknowledgement; the digest's part | **2d** | 2d builds both |
| Holders as audience; the notice; merges under the lease | **Slice 3** | Claims and notices |
| Redaction of the profile, signals and memory index; the bug template mapping fields to signals | **Slice 4** | `textstore` and templates |
| Retrieval through `search_doc` (whole entries, archived tickets) with the same scorer; watchers on merge and fold; MCP groups; acceptance items | **Slice 5** | The ranking upgrade; the corpus recall may not fall |

Placing the find step before the GitHub step delays O8 by one step. After it, push paths would arrive with nothing reading them. Either is sound; ruling 1 is reversible.

**Cut lines, in order:** `similar.stats` (the events keep the evidence); the ticket page's *Similar* block; reopen's automatic reversal (it lists instead); the fold. **Never cut:** `ticket.similar` on both engines, the refusal and its in-lock re-score, client-side fingerprints, wait retargeting, `related_open` on hand-off.

## 10. Rulings needed

Each has the default this design builds.

1. **A find step after 2c, before the GitHub step** (O10's default; reverse: after it).
2. **Modes:** agents `require_review`, people `panel`; strong 70, possible 40; weights fixed until slice 5.
3. **`422 possible_duplicate`** with `candidates` and the new problem field `resend_with`; resent under the same key.
4. **A fold** appends a note to an open ticket and creates none.
5. **`fixed-by`** joins I21's relation with `supersedes` and `duplicates`.
6. **A seed `duplicate` state,** entered only by merging, left by `duplicate → ready`; existing workspaces get a prepared config change.
7. **Merges retarget waits;** reopening reverses what is unchanged.
8. **Push surfaces need a structural match;** fingerprints are computed client-side.
9. **Derived tables in the command, postings in memory after commit,** one normaliser with slice 5.
10. **Acknowledgements with `related_open` take up to 512 bytes** (as R44); `ticket_similar` stays out of core.
11. **The GitHub adapter's `push` row carries paths** (section 9), a change at that step's contract.
12. **Embeddings are never required.** An optional local re-ranker is an operator-configured executable over standard input and output, with no network, re-ordering the top 50 within 200 ms; lexical order stands on any failure. Not before slice 5.
13. **New codes:** `possible_duplicate`, `duplicate_of_closed`, `duplicate_state_missing`, `use_mark_duplicate`.

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [consistency review](plan-consistency-review.md); R84a and R87 place this step.
