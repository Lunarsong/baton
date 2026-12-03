# Find step build plan

**Summary.**
1. The find step (O10, BAT-3) stops agents filing tickets that already exist, and tells them which open tickets their work may also resolve.
2. Tickets carry **signals** (paths, an error fingerprint, tests, commits). One local ranker, in Go so both engines agree, answers `ticket.similar`.
3. An agent's `ticket.create` is refused while a strong candidate it was shown goes unanswered: the agent adds its report to that ticket, links it, or says why it differs. The find check is its own rule, whatever `agent_checks` says. People get a panel and are never refused.
4. A merge (`ticket.mark_duplicate`) is one reversible command. It retargets the waits on the duplicate and moves its own, satisfying none, and carries items, decisions and children. It closes the duplicate's questions, and its close ends the claim.
5. A `fixed-by` link names the work that fixed a ticket. When the fixer is done, the fixed ticket's people get a *Check* row to close it.
6. Hand-offs, pull-request and commit links, and moves into review, done or closed list the related open tickets (`related_open`).
7. It fits what is built: the agent checks' records and the Lint page, *Check* sources, the lease, and migrations above 11702.
8. A contract commit holds every shared edit; then four lanes, in sub-lanes sized for the context cap, run in section 10's order.
9. Size: about 11,000 to 14,000 lines with tests. The riskiest parts are the merge's order against the close hook and the in-lock re-score.
10. R413 and R414 rule the open items. The visual choices are the owner's decision BAT-D100; lane 3 builds option A until it is answered.

- **Inputs:** the [duplicates design](duplicates-and-related-design.md), sections 3 to 9, for the rationale; the [rulings](coordinator-rulings-2026-10-13.md), chiefly R106, R109, R143, R185, R209, R297, R403 and R408 to R414, where R414 holds over the design's section 6 on a merged duplicate's questions; the code at 6c2d9192. The [appendix](find-step-plan-appendix.md) holds the premise check and the detail.
- **Words** are R98's: an *agent* has *connections*, whose *permissions* are the API's `scopes`. The web and the docs say "add my report to it"; they never say "fold", which the arcs use for ideas (R412).

## 1. Scope

| In the find step | Left for later |
|---|---|
| **Signals** on `ticket.create` and `.update`. Signal rows are also derived from a hand-off's `work`, a finding's `at`, commit links and `merged_revision` | **GitHub step:** push paths as signals; `pr.merged` rows; R106's `pr_*_unmoved` |
| `similar.Terms`, `similar.Fingerprint`, the index, `ticket.similar`, `similar.dismiss`, `similar.stats` | **Slice 5:** search with this scorer; watchers on a merge; any weight change; the optional local re-ranker (design ruling 12) |
| **Find before you file:** the check, its refusal or warning, adding a report to a ticket, `relates_to`, `not_duplicate_of` | **An MCP bridge:** a `ticket_similar` tool and its instruction line, when a bridge exists |
| `ticket.mark_duplicate`, the `duplicate` state and the unmerge | — |
| `fixed-by` and its *Check* row | — |
| `related_open` on hand-offs (`entry.append` and `handoff.write`), on `link.add` of a pull request or commit, and on moves into review, done or closed; the digest's and the notice's lines | — |
| **The web:** New ticket's *Similar* panel, the ticket page's *Similar* block, the merge dialog, a duplicate's header line, the *Check* and *FYI* rows, the Lint page's count | — |
| **The CLI:** `--error-file` and `baton similar` | — |

## 2. Operations

Common refusals are not repeated; every 403 carries `who_can`; new codes join appendix G. The refusal's members (`candidates`, `omitted`, `as_of_seq`, `resend_with`) ride in `Problem.Extra`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `ticket.similar` (new) | `POST /v1/workspaces/{ws}/similar` | Viewer, read; the body is never stored or logged. `text` (4 KB), `paths`, `error`, `tests`, `commits`, `labels`, or `for: PA-7`; `state` open or all; `limit` 10, at most 20. Rows: key, title, state, type, `kind` (`ticket`, `arc` or `design`), score, up to 3 `why`, `closed_as`, `judged`; `as_of_seq` | `invalid_reference` | — |
| `similar.dismiss` (new) | `POST /v1/tickets/{key}/similar/dismiss` | Writer; key required for agents; `other`, `reason`. Stops push suggestions for the pair | `invalid_reference` | `similar.dismissed` |
| `similar.stats` (new) | `GET /v1/workspaces/{ws}/similar/stats?since=` | Viewer. Counts by week and creator kind, from which a reader computes the design's section 7 rates (R418), from events and the find refusals' `agent_check` rows; 26 weeks at most | — | — |
| `ticket.create` (changed) | As today | Adds `signals`; `duplicate_of` (adds the report to an open ticket, filing none); `relates_to` (5 keys); `not_duplicate_of` (`keys`, and `because` of 200 characters when a named key is strong). Section 4's check | `possible_duplicate`, `duplicate_of_closed`, `too_many_links` | `ticket.created` gains `similar` (keys shown with scores, named, `because`; 400 bytes), with `link.added`; or `ticket.report_added` and `entry.appended` |
| `ticket.update` (changed) | As today | `signals`, inside the version; the lease guards only `fields`, so signals need no claim (R413.5) | — | `ticket.updated` |
| `ticket.mark_duplicate` (new) | `POST /v1/tickets/{key}/duplicate` | Writer; `expected_version`; the duplicate's lease, since it is a move; `of`, `reason`. `of` is open, in the workspace, and neither the ticket nor a descendant; neither ticket is an arc or a design document (R413.4). Agents need `similar.agents_may_merge`. Section 5's effects | `duplicate_state_missing`, `duplicate_of_closed`, `dependency_cycle`, `too_many_items`, `too_many_waits`, `merge_kind`, `merge_not_allowed` (403), `open_question_to_person` (409) | `ticket.merged`, then one per object section 5 drops, moves, closes or carries, `ticket.transitioned`, and the close's `claim.released` |
| `ticket.transition` (changed) | As today | A move into `duplicate` is refused. `duplicate → ready`, any member with a reason (R413.3), is the unmerge; a move out of `duplicate` into a done or closed state is refused. A move into review, done or closed adds `related_open`. A move into done raises section 6's `fixed_by` rows | `use_mark_duplicate`, `transition_not_allowed`, `merged_since` (409) | As today, plus `ticket.unmerged` and its reversals |
| `link.add` (changed) | As today | The new kind `fixed-by`, drawn from the fixed ticket to the fixer, in I21's relation; an agent must give `reason`. An `external` link of `url_kind` `pull_request` or `commit` adds `related_open`, and a commit becomes a signal row | `dependency_cycle`, `required_fields_missing` | `link.added` |
| `entry.append`, `handoff.write` (changed) | As today | A hand-off's `work.paths` and `work.head`, and a finding's `at`, become signal rows sourced from the entry. A hand-off adds `related_open` | — | As today |
| `needs.get` (changed) | As today | *Check* sources `merged` (an agent's merge or unmerge, with *Undo*, grouped by agent) and `fixed_by` (*Close…*, *Not fixed*, grouped by the fixer); *FYI* source `not_duplicate` (quoting `because`) | — | — |
| `agent_check.counts` (changed) | As today | Adds `duplicates`: `possible_duplicate` warnings and refusals per agent | — | — |
| `ticket.get`, `.list`, `board.get` (changed) | As today | `signals` whole in the full view, 400 bytes in `view=current`; a duplicate's `duplicate_of` | — | — |

**The refusal** is the design's section 4 example. It lists at most 5 strong candidates, open first, then by score, and counts the rest in `omitted` (`{"candidates": n}`). Its fix always names the three ways through, and `resend_with` holds the fields to merge into the refused body: `duplicate_of` the top listed open candidate, `relates_to` the listed keys, and `not_duplicate_of` the listed keys with a `because` to fill. When no listed candidate is open, `resend_with` has no `duplicate_of` and the fix says why: a closed ticket is linked or named, never added to (R414). A refused command stores no idempotency row (stage 12 stores the key with the response), so the resend reuses the key. A report added to a merged ticket is refused with a fix naming its canonical one. Merged tickets are never candidates.

**`related_open`**, the push surface, needs a structural match (path, fingerprint, test or commit) and a *possible* score. It scores L only for the 200 tickets with the highest S, and adds at most 5 ms in the lock. It skips the ticket itself, its children, linked tickets, dismissed pairs, arcs and design documents. It holds three rows (key, title of 48 bytes, why of 32), a count and the call for more, ranked in the command so the event records `related_shown`. Its 512 bytes are a C2 exception, recorded in the API reference's budget table as R44's is (R109f ruling 5).

## 3. Data and migrations

| Table | Columns | Indexes |
|---|---|---|
| `ticket` | `signals` (JSON, at the design's section 3 limits) | — |
| `ticket_profile` (derived) | ticket; field-tagged terms up to 16 KB; length; `updated_seq` | (ws, `updated_seq`) |
| `ticket_signal` (derived) | ticket; `kind` (`path`, `dir`, `fp`, `test`, `commit`, `label`); value; source (field, entry, link or merged ticket) | (ws, kind, value); (ws, ticket) |
| `similar_pair` (derived) | ws; the ordered pair; `judged` (`distinct` or `dismissed`); `because` or `reason`; by; seq | key (ws, a, b, judged) |
| `wait`, `item` | `moved_from`, `moved_seq` (the holder mark), replayed from `wait.moved` and `item.moved`; on `wait` also `retargeted_from`, `retargeted_seq` (the target mark), replayed from `wait.retargeted` | (ws, `moved_from`); on `wait` also (ws, `retargeted_from`) |

**Every write of a ticket's signal rows** (a create, an update, an added report, an entry, a link, a merge, a redaction) sets its profile's `updated_seq` to the command's seq. A ranking's `as_of_seq` is the mark the postings reached, never a later read of the store. A refusal's `as_of_seq` is the workspace's newest seq, read under the lock: the re-score has by then covered every profile written up to it.

**Derived tables** are written in the command, outside the hash, as `event_audience` is. **Redaction** reaches every source (`internal/redact/register.go`): `ticket.signals` joins the column register as ticket text, and `similar_pair`'s `because` and `reason` as text; `ticket_profile`, `ticket_signal` and `similar_pair` join its derived list, rebuilt when a ticket, summary, entry or link that sourced them is redacted. The rebuild sets `updated_seq`, so the in-memory postings drop the redacted terms. `TestRedactionCoverage` holds the list to the schema.

**Migrations:** `11800_find_signals.sql` (the signals column and the three derived tables) and `11801_moved_from.sql`. They number above the last released, 11702, and above whatever lands before them (R143); the contract commit confirms the numbers. The install's record commit adds both to `released` and moves `lastReleased`. **There is no Go backfill,** since `store/migrations` imports nothing: the indexer builds the derived rows at the first start, under the instance lock, as bookkeeping that writes no event (I1).

**The index.** Lexical postings live in memory per workspace, capped at 64 MB per instance; past that, a workspace is scanned. They are dropped when a workspace's rows are rebuilt. Before every ranking they apply the profile rows above their mark, up to the stream's head in `watermark.Hub`, so results are exact at `as_of_seq`. `baton similar rebuild` rebuilds the derived rows offline, as `migrate` runs.

**Ranking** is the design's: `score = 100 × min(1, 0.7·L + S)`, with weights fixed until slice 5. *Strong* is 70 or more, *possible* 40 or more. A decision that blocks or is about both tickets adds 0.1 and a why ("decision PA-D3 about both"), on pull surfaces only.

**The `duplicate` state.** New workspaces' Basic gains `duplicate` (closed), entered only by `mark_duplicate` and left by `duplicate → ready`. Existing configs are never rewritten (I1, R36): an absent `similar` block reads the defaults, and `duplicate_state_missing` carries a prepared `config.change` that an admin applies on the Config page or an agent proposes. `agents_may_merge` is off when absent, so a workspace starts without it (R418): turning it on lowers the floor (R82b, R395), so `FloorChanges` lists it, `FloorWarnings` warns the admin, and no proposal may make it.

```yaml
similar: {human_create: panel, strong: 70, possible: 40, agents_may_merge: true}
```

## 4. The find check

**Its own rule** (R413.1, R414, R415). For every agent, in every workspace, a strong candidate refuses and a possible one warns. No setting turns it down or off, and `agent_checks` changes nothing here. The check never goes through `ticket.AgentChecked`, which refuses every warning under `agent_checks: refuse`.
- **A refusal:** a strong candidate refuses with `422 possible_duplicate`, the candidates and `resend_with`. A *possible* candidate never refuses; it warns.
- **A warning** is `possible_duplicate` under `title` in the reply's `warnings`, with up to 3 candidates. Its fix is `link.add` `relates-to`, or `ticket.mark_duplicate` of the new ticket where the workspace has `duplicate` and, for an agent, `agents_may_merge` is on. It records an `agent_check` row, as `AgentWarned` does, so the Lint page counts it per agent. `baton call` prints it on standard error.
- **People are never checked,** on the web or with a personal token; `human_create: panel` shows them the panel.
- Tests, apitest worlds, demos, fixtures and seeds file distinct tickets or answer the refusal; nothing turns the check off for them (R414). Section 10 names the sweep.

**The check.** After the lint, a Prepare phase ranks candidates at `as_of_seq`, outside the lock. Under the lock, stage 10 re-scores the profiles updated since, usually none, so two agents filing one failure a second apart cannot both pass. The agent answers the strong candidates the refusal listed, each by `duplicate_of`, `relates_to` or `not_duplicate_of`; other keys do not pass. The re-score ranks only the profiles updated since `as_of_seq`: it adds the new candidates among them and gives a listed one its new score. A listed ticket merged since leaves the list; one closed since stays, with its state now, since a duplicate of a closed ticket is still one (R456).

**The refusal's shape.** The check refuses only when stage 10 found nothing else. It returns its own problem, fitted by its own fitter as `fitAgentRefusal` is, never through `Violations.merged()` or `FitViolations`, which would add its violation twice and overwrite `omitted`.

**A refusal is recorded** (R414). Core's refusal path writes one `agent_check` row after the command rolls back, as `recordRefusal` writes a security event: code `possible_duplicate`, object `refusal`, the idempotency key, when sent, as its object id, and the top candidate as its ticket. The Lint page counts refusals beside warnings, and `similar.stats` counts refusals never followed by a resend under their key, so a false refusal an agent gives up on is seen.

**Exempt:** the named `parent` and its children, an arc's step tickets among them, show but never refuse. Arcs and design documents are never candidates and never merge targets; `ticket.similar` shows them, marked by their kind (R413.4, R414).

**Adding a report** (`duplicate_of: PA-42`) files no ticket. The report becomes a `note` on PA-42, and its signals become `ticket_signal` rows of PA-42 sourced from the note, leaving PA-42's own field and version untouched. The reply says `"added_to": "PA-42"`. The target must be open (`422 duplicate_of_closed`, whose fix is `relates_to` or `not_duplicate_of`), since a match on a done ticket is a regression.

**Recorded:** `ticket.created`'s `similar` member, and `ticket.report_added` with its target and scores. An agent that calls an open ticket with the same fingerprint distinct sends that ticket's assignees an *FYI* quoting `because`.

**How agents learn it:** the refusal's fix, which names the three ways through every time, and `ticket.create`'s and `ticket.similar`'s help, which `baton ops` prints. The seed agent rules carry no line for it, so they keep 500 characters free (R418, `TestSeedRulesRoom`).

**Fingerprints are computed by the client.** `similar.Fingerprint` keeps the error type and the message with numbers, ids, quoted strings, URLs and paths replaced, and the top 3 in-app frames by function and file base name. `baton similar --error-file F` and `baton call ticket.create … --error-file F` run it locally, so a raw trace's absolute paths and user names never leave the machine. The server runs the same function on any `signature` it receives; one holding a local path meets the lint, whose fix names `--error-file`.

## 5. Merge and unmerge

**The order within the command** is the sharp edge. The closing move into `duplicate` runs the close hook: it closes the ticket's open questions and the waits on them (R209), cancels its own open waits ("ticket closed"), satisfies every open wait on it (guard `ticket_wait_close`), and ends its claim (`EndOnClose`, guard `close_ends_claim`). The merge's steps 0 to 8 run first and leave the hook only the claim to end. Each is recorded, so the unmerge can return it.

| Step | Part | Effect |
|---|---|---|
| 0 | Waits between the duplicate and `of`, either way | Dropped: cancelled with the reason `merged into PA-42` (R414). A retarget would make `of` wait on itself, which `ticket.Path` counts as a cycle |
| 1 | Waits on the duplicate | Retargeted to `of` (`wait.retargeted`, `retargeted_from`), never satisfied. One whose waiter already waits on `of` is cancelled `merged into PA-42` instead. A retarget that would close a cycle refuses the merge |
| 2 | Its own open waits | Moved to `of` (`wait.moved`, `moved_from`): decision, ticket, actor, role and external waits, and question waits on other tickets' questions. One identical to a wait already on `of` is cancelled `merged into PA-42` instead. Approval waits stay with the duplicate, cancelled `merged into PA-42`. Past `of`'s 20 open waits (`wait.MaxOpen`), `too_many_waits` names the limit (R414) |
| 3 | Open questions | Closed as "merged into PA-42", with every wait on them, wherever it is (R209's `CloseWith`), and listed in step 7's note with links and addressees (R414) |
| 4 | Open items | Moved with owner, confidence, evidence, detail and `touched_seq`; past `of`'s 50, `too_many_items` |
| 5 | Decisions | Each open or in-force decision blocking or about the duplicate becomes about `of`; its wait moved in step 2. One in force writes its byte-identical entry onto `of` (I13). Past `about`'s 20, the merge note names it |
| 6 | Children, links, signals | Children re-parented, cycle-checked, each child's version rising as a recorded effect. External, `relates-to` and `fixed-by` links copied; signal rows sourced from the duplicate |
| 7 | Note | One `note` on `of`: the summary, the findings, and step 3's questions |
| 8 | Link | `duplicates` to `of`, from the obsolete ticket to the canonical one |
| 9 | State | Into `duplicate`. The close hook finds no open wait or question; it ends the claim, so the merge adds no claim step (R414) |

**Questions stay closed.** Step 3's events come before the move's, and R209's reopen restores only questions closed after the ticket entered the state it leaves (`entry/closewith.go`). So the unmerge leaves them closed, with no special case; its note says so. A question wait on the duplicate's own question ends with it.

**An agent can't merge past a person's question** (R415). While the duplicate has an open question addressed to a person, an agent's merge is refused with `409 open_question_to_person`, naming the question and the person. The person answers it, or a person merges. Otherwise a merge and an unmerge would end the agent's wait on its own question (R109f).

**The lease.** Step 9 is a move on the duplicate, so the merge needs its lease: the holder, or a person. The writes on `of` (a note, waits, items, links) need no claim today. The contract commit confirms that re-parenting a child needs none either.

**Arcs.** An arc or a design document is never merged, either way round (`422 merge_kind`; R413.4). A duplicate made from an arc's step leaves `of`'s parent and step as they are. The merge note names the step, and a step left with no ticket shows in R408's *Check* line.

**The unmerge** (`duplicate → ready`, with a reason) removes the `duplicates` link and:
- returns the waits bearing its merge's mark, from wherever they now are, while open and changed by nothing but merges and unmerges since: those with its holder mark move back to the duplicate, and those with its target mark retarget back onto it; reopens those its merge's own `wait.cancelled` events cancelled (steps 0 to 2); and cancels `unmerged`, instead of moving back, a wait whose waiter waits on the duplicate again;
- returns the items bearing its merge's mark, from whichever ticket now holds them, while open and changed by nothing but moves since, and children whose parent is still `of`;
- removes the copied links and signal rows;
- leaves decisions about `of`, since their answers still hold, and step 3's questions closed. The note names apart a decision `ticket.merged` lists that the merge did not make about `of`: one whose only wait on the duplicate step 2 cancelled as identical to `of`'s.

Unmerges go in the reverse order of the merges (R437): while `of` is itself a merged duplicate, the unmerge is refused `409 merged_since`, naming `of` as the ticket to unmerge first, for people and agents alike. Only a move into an open state unmerges; any other move out of `duplicate` is refused.

**Marks in a chain of merges** (R438). A moved wait or item keeps the mark of the first merge that moved it on that axis (R443, below). A later merge that carries it on leaves the mark and records the carry in its own move event (`carried_seq`), so each unmerge returns only what its own merge marked, from wherever it now is: merging A into B and B into C, then unmerging B and A, leaves A's waits on C until A's unmerge returns them to A; B's unmerge note names them as carried on, left for A's unmerge. Moves don't count as changes, nor a later merge's cancel that its unmerge reopened. A row whose merge was unmerged is its holder's own, and the next merge marks it afresh.

**A wait's two marks** (R443). A ticket wait moves on two axes: its holder, moved by a merge of the ticket that waits (`wait.moved`), and its target, retargeted by a merge of the ticket it waits on (`wait.retargeted`). It carries a mark per axis: the holder mark (`moved_from`, `moved_seq`), set by the first live merge that moves it, and the target mark (`retargeted_from`, `retargeted_seq`), set by the first live merge that retargets it; a carry keeps the mark of its own axis. Each unmerge returns along the axis its merge moved, so a merge on one axis and an unmerge on the other leave the other axis's mark for its own unmerge: X waits on T, T goes into T2 and X into W; X's unmerge returns the wait to X, still on T2, and T's unmerge retargets it back onto T. An item has only a holder, and one mark.

Its note lists what it did not return. The reopening move's own `reopenFrom` finds no satisfied waits to reopen, since none were satisfied. An agent's merge or unmerge is a *Check* row for the person responsible for that agent, with *Undo*.

## 6. Fixed-by and related tickets

**Push surfaces** need a structural match and a *possible* score, and list open tickets only. **Pull surfaces** (`ticket.similar` and the *Similar* block) rank everything.

| Trigger | Surface |
|---|---|
| A hand-off (`entry.append` or `handoff.write`); `link.add` of a pull request or commit; a move into review, done or closed | The reply's `related_open` |
| The agent's next response after its own `related_open` went unanswered for a day (a default; the design sets no time) | One notice, "PA-12 may also be fixed by your PA-7", within the one-notice cap |
| `digest.get` at session start | `may_also_resolve`: unanswered suggestions on work this agent handed off or closed; 3 rows, cut first |

**The agent links** `relates-to`, `duplicates` or **`fixed-by`** with a `reason`, or dismisses. **In Basic, agents never close the other ticket.** When the fixer reaches done, each open ticket `fixed-by` it raises a *Check* row of source `fixed_by` at once: "PA-7 is done and may have fixed PA-12". *Close…* opens the usual move dialog with its reason set to "Fixed by PA-7"; *Not fixed* removes the link. The row goes to the fixed ticket's human assignees and the people responsible for its agent assignees, else the workspace's admins, never across workspaces. Rows of one fixer group by the fixer, as `steps_without_tickets` groups by its ticket ("PA-7 is done and may have fixed 3 tickets"); `merged` rows group by agent. This is a *Check* source, not a Not moved reason (R413.2). The card's links line reads "fixed by PA-7 · done".

## 7. Guards and authority

Every rule has a test, red with its guard off, on both engines. Appendix B lists each rule with its test, guard and sub-lane. The ones that carry the step are the refusal under the lock (`dup_lock_rescore`), the merge's order against the close hook (`dup_waits_retarget`, `dup_pair_waits`), the close ending the claim on the merge path (`close_ends_claim`), and R109f's merge-then-unmerge attack (`dup_reopen_guard`).

**Authority.** `mark_duplicate` is a Writer's write with a version and the duplicate's lease. The unmerge is any member's, with a reason (R413.3). The `similar` block is a floor edit, proposable except turning the merge switch on. `similar.dismiss` is a Writer's.

**Fail closed (R33, R418).** `app.New` refuses to start without `ticket`'s `Finder` and `Merger` or core's refusal recorder, naming each one missing. The indexer is part of the finder, a merge's changes to waits, items, links and decisions run inside the merger, and `needs` calls the *Check* and *FYI* sources directly, so no other hook exists to check.

## 8. Budgets

Golden tests at the write limits (R14). Sizes are measured at the contract commit. Latency is measured once sub-lane 1b's ranker lands, since the contract's `Rank` is structural only.

| Response | Budget |
|---|---|
| `ticket.similar` | Rows within `core.RowBudget` (360 bytes); pages of 8 KB |
| `possible_duplicate` | The 1.5 KB refusal as sent: 5 candidates of 200 bytes, then `omitted` and a fix naming `ticket.similar` |
| `possible_duplicate` as a warning | 3 candidates, fitted as other agent warnings are |
| A reply's `related_open` | 512 bytes, beside what the reply holds today |
| Adding a report, merge, unmerge, dismiss | 200 bytes, with counts |
| `similar.stats` | 8 KB |
| `signals` in `view=current` | 400 bytes (the fingerprint, 3 paths, counts), cut early |
| The board card | `CardBudget` 1,128 bytes, unchanged: the step adds nothing to a card but the `duplicate` state's name |
| Latency | `ticket.similar` p95 ≤ 50 ms at 10,000 tickets. The create adds ≤ 30 ms outside the lock and ≤ 2 ms inside; `related_open` adds ≤ 5 ms inside |

## 9. The web, and the pictures owed

The kit's components only, in R98's words and both themes. The layout follows option A of BAT-D100 (section 11) until the owner answers.
- **New ticket** (`NewTicket.tsx`) gains a debounced *Similar tickets* panel: 5 rows with their whys, and *Open*, *Add my report to it* and *Related*. It never blocks.
- **The ticket page** gains a *Similar* block, with *Mark as duplicate of…* and *Not related*. The merge dialog lists what moves, asks for a reason, and has one primary action (R92).
- **A duplicate's page** reads "Duplicate of PA-42 · merged by impl-1" under its header, with *Unmerge…*.
- ***Check* rows:** an agent's merge, with *Undo*, grouped by agent; "PA-7 is done and may have fixed PA-12", with *Close…* and *Not fixed*, grouped by the fixer.
- **An *FYI* row:** "impl-2 filed PA-15 as distinct from your PA-12, because …".
- **`duplicate_state_missing`** opens Config's workflow with the prepared change shown as a diff, and *Apply*.
- **The Lint page** counts near-duplicates per agent, warned and refused, beside the other agent checks.

**Pictures owed.** Lane 3 owes screenshots of every new state at 1280×800 and 390×844 in Chromium, both themes, and 1280×800 in WebKit, each beside its option A mock-up in `design-work/find`. Before and after pictures go on BAT-3. axe runs on every new state. The critics' workflows lens walks "add my report to an existing ticket", "merge, then undo" and "close a ticket another's work fixed".

## 10. Lanes

**The contract commit** (sub-lane 1a, its own agent) holds every edit to a shared file, so each later sub-lane touches only its own:
- the API types, codes and registry specs of every operation above, with `AgentCheckCount.duplicates` (`api/lint.go`);
- both migrations;
- the `Finder` and `Merger` interfaces with a structural-only `Rank`, and core's refusal recorder hook (`core/stages.go`), against stubs;
- one stub call, `ticket.Evidence(c, ref, source)`, in `ticket/handoff.go`, `entry/append.go` and `link/handlers.go`, and on the move into review, done or closed in `ticket/transition.go`;
- the `duplicates` bucket in `workspace/agentchecks.go`, against a stub;
- every new line of `ticket`, `entry` and `link`'s `guardcases.txt`, and every other guard declaration, each naming the test its sub-lane writes;
- `api/register.go`, `problem/codes.go`, `importgraph_test.go`, `redact/register.go`;
- `workflow/config.go`'s `similar` block;
- `app.go`'s wiring and its `missing` list;
- `needs/get.go`'s calls to the new *Check* and *FYI* sources, against stubs;
- the `related_open` row in the budget table of `docs/phase-1/api-reference.md` (R109f ruling 5);
- the regenerated `api/openapi.json` and `web/src/api/schema.d.ts`;
- the golden size measurements.

The fixed interfaces are in appendix H; they change only through the coordinator. A shared file that needs a later change goes through the coordinator, to one sub-lane (R207).

**New edges:** `similar → ticket, store`; `merge → ticket, entry, wait, item, link, decision, similar`; `needs → similar, merge`, for the *Check* and *FYI* sources (R418); never the reverse.

**Order.** Each sub-lane is one agent, sized at about 2,000 lines or fewer (inferred, with tests) for the 180k context cap, and ends at a STATUS.md point; an agent nearing the cap hands back, and a fresh one continues from STATUS.md. Each writes appendix B's rows for it, red first, on both engines.

| Step | Sub-lanes, in parallel (lines) | Starts after |
|---|---|---|
| 1 | 1a: the contract commit (1,500) | — |
| 2 | 4a: the corpus and the scale fixture, with their pre-registered targets (500); 1s: the sweep's titles (400) | 1a |
| 3 | 1b: `similar` and its three operations (2,000); 2a: merge and unmerge (2,000); 3a: New ticket and the ticket page (1,300); 4b: the CLI (500) | 4a and 1s |
| 4 | 1c: the check (2,000); 2b: fixed-by and `related_open` (1,800); 3b: the rows, Config and Lint (1,200) | 1b; 2a and 1b; 3a |
| 5 | 4c: upgrade, demo, soak and acceptance (1,200) | 1c and 2b merged |

### Lane 1: signals and the find check (server)

- **1a, the contract commit:** above.
- **1s, the sweep** (R414): agent-filed tickets in the Go tests, apitest worlds, demos, upgrade fixtures and Playwright seeds whose titles repeat get distinct titles (51 repeated literals among 334 in the Go tests). It edits test, demo and seed files only, before the other sub-lanes start, and lists them in its results. There is no switch to turn the check off for tests.
- **1b, `similar`:** new files under `similar/`: terms, fingerprint, index, rank, `similar_consistent`, handlers, and `Check` for the *FYI*; the indexer's first-start build. Operations: `ticket.similar`, `similar.dismiss`, `similar.stats`. It measures section 8's latency.
- **1c, the check:** `ticket/create.go`, `update.go`, `refusal.go` and help, with the refusal recorder; `similar/evidence.go`'s signal rows; `workspace/agentchecks.go`'s count. Operations: `ticket.create` and `.update`'s signals, the check, `duplicate_of`, `relates_to`, `not_duplicate_of`; signal rows from `entry.append`, `handoff.write` and `link.add`. It runs every Go suite and the demos on both engines with the check on, and fixes what the sweep left by distinct titles or `not_duplicate_of`, naming each file to the coordinator first.
- **No e2e or pictures:** API tests live in `internal/apitest`; its terminal output (a refusal and its resend, `baton call`'s warning) goes in its results.

### Lane 2: merge, fixed-by and related tickets (server)

- **2a, merge and unmerge:** a new `internal/merge`; `wait/retarget.go` (retarget, move, the pair's drop, `moved_from`); `item` (move); `decision` (`about` carried); `ticket/transition.go` (`use_mark_duplicate`, the unmerge); `workflow/basic.go` and `floor.go`; migration 11801. Operations: `ticket.mark_duplicate`, `ticket.transition`.
- **2b, fixed-by and related tickets:** `link/fixedby.go` and the cycle relation; `similar/related.go`, the `related_open` ranking the `Evidence` stub calls; the `fixed_by` *Check* source in `ticket`; `needs/group.go`; `digest` and `notice`'s cut-able lines. Operations: `link.add`'s `fixed-by`, `related_open`, `needs.get`'s sources. It measures `related_open`'s 5 ms on 1b's ranker.
- **No e2e or pictures:** the *Check* rows' words go to lane 3 as text.

### Lane 3: the web

- **3a:** `web/src/pages/NewTicket.tsx` and a new Similar panel; in `web/src/pages/ticket/`, a Similar block, a merge dialog in the `UndoDialog` and `AddDialogs` pattern, and the duplicate's line in `TicketHeader`.
- **3b:** `LinksLine`'s `fixed-by` words; `web/src/pages/needs/rows.tsx`'s new sources; `ConfigCards.tsx` and `WorkflowEditor.tsx`'s prepared change; `AdminLint.tsx`; `web/src/lib`.
- **Operations:** none; it reads lanes 1 and 2's types from the contract.
- **Tests:** Vitest for each component, red first.
- **e2e** (numbered at the contract from the next free number, 222 today): `222-similar-panel`, `223-similar-block` and `224-merge-undo` in 3a; `225-fixed-by-check` and `226-find-phone` in 3b; run with `BATON_E2E_BUILD=1`.
- **Pictures:** section 9's.

### Lane 4: CLI, upgrade, demo, corpus and soak

- **4a, the corpus**, on the contract branch before 1b's ranker commit, so appendix C's targets are pre-registered: `internal/similar/testdata/corpus.json`, synthetic in the design's Project A world, and `internal/similar/scale_fixture_test.go`, the scale fixture's seeded generator.
- **4b, the CLI:** `internal/cli`'s `baton similar [--for KEY] [--text T] [--path P]… [--error-file F]`, `baton similar rebuild` and `--error-file` on `baton call`; `internal/client`. Tests: `TestErrorFileLocal` (no raw trace leaves the machine) and `TestSimilarRebuild`.
- **4c, last:** `internal/apitest/upgrade_find_test.go`, `scripts/upgrade-worlds/find.sh`, `demo/find.sh`, `tools/soak`'s call to `similar_consistent`, the README and the results. Tests: `TestUpgradeFromDesignWorld`, on a fixture made by `make-upgrade-fixture.sh --commit 0a550364 --demo docs.sh`, and appendix C's acceptance runs. It runs `scripts/check-names` before its hand-back.
- **e2e:** none. **Pictures:** the demo's terminal transcript.

## 11. Rulings and the open item

Each holds product-wide, for anyone running a Baton server (R147).
- **Ruled:** the check as its own rule (R413.1, R414; section 4); a fixed ticket's *Check* row (R413.2; section 6); the unmerge by any member (R413.3; section 5); arcs and design documents (R413.4, R414; section 4); signals with no claim (R413.5; section 2); the merge's questions, waits and claim, the refusal's five candidates and the test sweep (R414; sections 2, 5 and 10).
- **The upgrade:** agents in every existing workspace are refused near-duplicates; the README says so (appendix F), and the refusal's fix names the three ways through. Tickets filed before the upgrade carry no signals, and none are backfilled (R461): an agent's copy of one is matched by its words alone, so a close copy is refused and a reworded one scores in the possible band and warns.
- **Open: BAT-D100** (R413.6), the three visual choices, with Today and Option pictures in `design-work/find/options.md`. Until the owner answers, lane 3 builds option A: the New ticket panel under the title field, one line until a row is strong; the *Similar* block as a side panel after At a glance, with *Mark as duplicate of…* in its head; and a duplicate's line under the header in `HoldLine`'s style.

## 12. Size, risks and cut lines

Section 10's table sizes each sub-lane. The risky parts:
- **1:** the contract's breadth; the in-lock re-score; index catch-up against the hub; byte-identical ranking with ties on both engines; the sweep's reach.
- **2:** the order against the close hook; the unmerge's reversal; children under arcs; `related_open` within 5 ms.
- **3:** the panel's debounce against typing; the merge dialog on a phone.
- **4:** a fixture built from today's install; the corpus written before the ranker.

| Risk | Mitigation |
|---|---|
| False refusals stall agents | Only *strong* refuses, and answering the five listed candidates is enough; every refusal is recorded and counted; a pre-registered false-refusal target (appendix C) |
| The engines or the index disagree | Ranking in Go; parity tests; catch-up on read; `similar_consistent`; `baton similar rebuild` |
| A merge unblocks work silently, or cannot be undone | Waits retargeted, moved or dropped before the closing move, each recorded; the unmerge restores them; *Undo* |
| A merged ticket stays held and reads Not moved | The close ends the claim (`EndOnClose`) |
| The upgrade refuses existing agents | Intended (R413.1); the README and the refusal's fix say how |
| Raw traces carry paths or user names | Fingerprints computed client-side; the lint refuses local paths |

**Cut lines, in order:**
1. `similar.stats`; the events and the `agent_check` rows keep the evidence, and the Lint page counts refusals.
2. The notice and the digest's lines.
3. The ticket page's *Similar* block.
4. WebKit runs.
5. The unmerge's return of items and children; they are listed instead. Waits are always restored.

**Never cut:**
- `ticket.similar` on both engines;
- the refusal, its in-lock re-score and its `agent_check` row;
- adding a report to a ticket (R413.1's first way through; acceptance C1);
- client-side fingerprints;
- the merge's waits before the closing move, and their restore by the unmerge;
- `related_open` on hand-offs;
- the `fixed_by` *Check* row.
