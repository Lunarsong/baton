# Slice 3 build plan

**Summary.** Slice 3 makes work exclusive and resumable. A session claims a ticket with a lease and renews it by heartbeat; a claim ends only on the record. Idle limits stop stalled holders, restarts keep live claims, and the pending ledger empties. Holders replace assignees in owed lists and join them in the feed's audience. The feed gains an SSE stream over the multi-workspace read; sessions get notices, humans an in-app bell; the board gains holder and team lanes, the Agents strip and saved views. A pre-registered load test runs on macOS and Linux. Three builders: claims; UI; feed, notices and operations; then an integration lane.

- **Status:** proposed under the owner's authority to continue, and re-anchored on 2d as built (below). It is built after 2d is confirmed, on 2d's confirmed commit. Budgets are carried from 2d's measurements where 2d measured them; every other figure is **inferred from code, not run**, except C1's claims row (H4), which the contract measures again under R113's names.
- **Inputs:** the brief; design 1, 3 to 7, 9, 12, 16, 17; appendix A, B, C, E2, F, G; the [2a](slice-2a-plan.md), [2b](slice-2b-plan.md), [follow-up](slice-2b-followup-plan.md), [2c](slice-2c-plan.md), [slice 4](slice-4-plan.md) and [2d](slice-2d-plan.md) plans with their rulings and results; [owner-sync](owner-sync.md); [brief coverage](brief-coverage.md) with R77; the [O11 evaluation](agent-tracking-evaluation.md)'s F5 and F6; the spike's `spike/internal/core/claims.go` and its tests; the code at 33b23a4 (`phase-2-build`) and 2d as built.

## Re-anchored 2026-11-02

The plan was written on 2026-10-12, before slice 4, BAT-36 to BAT-38 and 2d were built. It is re-anchored on `phase-2-build` at 33b23a4 and on 2d as built, read on `slice-2d` at 297b555 during 2d's full check. The sections below are edited in place to say what holds now. The premise note, the names the code already has and the plan gaps (RA3-G1 to RA3-G9) are in [slice 3's results](slice-3-results.md), *Plan re-anchor*. Rulings 15 to 23 are new.

**Premise.** Nothing of slice 3 is built: no `internal/claim`, `notice`, `view`, `ratelimit` or `restart` package, none of the claim codes, no stream. The order is R143's: 2d, then slice 3, then the find step, the proposals step and the GitHub step.

**What exists now, and its shape.**
- **`handoff.write` (2d):** a hand-off, items settled, a summary edit and a move, each with its own `expected_version`, all or nothing (`internal/api/resume.go:96`). It declares `version_conflict` and `version_required` (R180). It has no `release` or `park`.
- **`snapshot.get` (2d):** the flat shape (R174), with `claim: {"active": null, "last": null}` (`SnapshotClaim`, `internal/api/resume.go:69`) and the 2,350-byte reserve kept by `reserveClaims` (`ClaimsReserve`, `internal/ticket/snapshot.go:17`, `:104`). At the floor of 14,336 the parts no cut reaches measured 11,843 to 11,985 bytes against 11,986 in the four texts, with CB1-G1's cut of free text to its Latin size.
- **The digest (2d):** R170's five parts (answers; behind; owed; my open items; ready), 5 rows each, 6,144 bytes, cut from the end (`internal/digest/digest.go`). Its floor measured 2,527 bytes. Slice 3's "about 2,300" is room 2d left, not a constant.
- **`ticket.list`:** `ready_for=me` lists work in hand first, then ready work, and leaves out any ticket with an open wait (`internal/ticket/ready.go`; R179 CB1-G10, R180, R182); its rows carry `why` within 434 bytes. `behind=me` and `changed_since_seq` exist.
- **`item.settle`** and `settle_items`; `items_unsettled` ranks after `handoff_required` (R183 FC8).
- **R106's behind flag:** a registry of reasons with `AddBehindReason` (`internal/ticket/behind.go:58`), 2d's three reasons, the "Not moved" mark, and the 24-hour *Check* row with source `behind`. R183: "worked on" means work, not conversation.
- **BAT-36's refused *Check* rows** say what was tried, on what and why, and link to where a person can act.
- **BAT-38's `connection.update_batch`** and Team's grid; a `connection.list` row is 405 bytes, measured with six permissions (R181, R182; `internal/api/connection.go:74`).
- **`session.get`** answers the connection's `scopes` and the session's `session_scopes` (R178); `session.start`'s reply stays within 1 KB.
- **The feed:** `event.read` is a per-workspace long-poll; `event.list` (2c's ruling 19) is the multi-workspace long-poll at `GET /v1/events?after=PA:n,PB:m`; a credential holds at most 4 open. Nothing streams.
- **The pending ledger** holds `requires_claim`, `review_by_other`, `wip` and `lease` (`internal/workflow/evaluate.go:193` to `:199`), pinned by `TestPendingGuardsSlice2c`.
- **The audience** is the assignees, through `core.UseAudience` (`internal/core/events.go:200`; `internal/ticket/module.go:33`).

**What slice 3 adds or changes.**
- Claims, leases, the reaper, idle limits, takeover and break, as sections 2 to 4 say, ported from the spike.
- `release` and `park` on 2d's `handoff.write` body; `session.end`'s hand-off rule.
- The claims block replaces `reserveClaims`'s reserve in the snapshot: the floor counts the block, never the block and the reserve. The digest gains its claim parts (ruling 18).
- `ready_for=me` follows A7's groups on top of 2d's order and R180's open-wait rule (ruling 20).
- Two behind reasons, `claimed_unmoved` (R106) and `items_untouched` (F5, R109d), and one behind notice per response with its `fix_call`. `working_unmoved` counts only the assignee's or the holder's writes (R109g #21).
- The `claim` permission beside `write`, implied by it at authorisation (R85c), on Team's grid, grants, enrolment and `session.get`.
- One stream operation over `event.list` (ruling 15).
- Needs me gains *Review*; *Check* gains stale and stranded work, forced takeovers and untouched items, each worded as BAT-36's rows are.

**Design round before the build.** No page in `docs/design/blend/` draws any of slice 3's surfaces. The round draws, in the blend, before B2 starts: the board with holder and team lanes, the card's holder, lease ring and badges, the Agents strip, and the *View* select and filter bar; the ticket's holder and lease line, *Claim*, *Release*, *Take over* and *Break claim*, the progress notes and the composer's *Release* and *Park*; the bell's list under the app bar's one count; Needs me's *Review* section and the new *Check* rows; Server admin's security section and the account's sign-in activity; the workflow editor's *Limits and timings* tab; and the digest's claim parts as `baton session start` prints them. Each at desktop and phone, in all four looks, with a plain-words page on claims, leases, parking and takeover. The pages go to the owner as pictures; a drawn page is then a layout spec (R121a).

**Stages, as 2d's.** The design round; a contract lane (a compiling contract); a measurements lane; the builders with continuation through `STATUS.md`; an integration lane; the full check's `check-all`; review rounds and their folds; a fresh confirmation (section 10).

## 1. Scope

| In slice 3 | Left for later |
|---|---|
| Claims (A4): take, renew with progress, release, takeover, break; the reaper; runs and idle limits; human claims on the web | **The find step:** `fixed_by_done` and its fold notes, on slice 3's claims |
| The ledger emptied: `requires_claim`, the lease, `review_by_other` with `review.submit` (2a ruling 12), claim-based WIP (R34) | **The proposals step:** `scope.request` listing `claim` beside `write` (R95(b)); its `restart_session` notice as one of slice 3's notices; the bell's scope and access requests |
| `release` and `park` on 2d's `handoff.write`; parked, unheld and stranded work; A7's groups in `ready_for=me` | **The GitHub step:** R85b's notice to the holder of a ticket a rule matched, and its *Check* row; `pr_merged_unmoved` and `pr_opened_unmoved` |
| Holders in owed lists, *Unblock* rows and the `holder` item owner; holders beside assignees in `addressed_to=me`'s audience (R109g #5); the digest's claim parts; C1's claims block | **Slice 5:** `baton run` and `baton mcp` (S2's MCP check); email and chat; webhooks; watchers; archive and search; `baton stats`; the digest as MCP instructions |
| An SSE stream over 2c's multi-workspace `event.list`; `claimed_by=`; time-based `changed_since=` (R77) | |
| Notices (A4), with failed sign-ins told to the account's owner (R21); one behind notice per response (R106); F6's item notices; UI notifications (R77) | |
| R106's `claimed_unmoved` and F5's `items_untouched` (R109d) in 2d's behind registry; F5's orphaned items; F6's `snapshot.get?since_seq` and `item.cues` (R87) | |
| Staleness flags (gap 9); *Review*; 2c's deferred *Check* rows: stale and stranded work, forced takeovers, untouched items | |
| Holder and team lanes and saved views (R77); the Agents strip | |
| The `claim` permission beside `write` (R85c) on Team's grid, grants, enrolment and `session.get` | |
| A13's rate limits; restarts; G1's clock checks; the security-event page; G5's backup (gap 19); the CLI's session rotation; the load test | |
| Earlier demos and Playwright specs claim before an agent's guarded writes (R85d) | |

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428, `rate_limited`) are not repeated; every 403 carries `who_can`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `claim.take` | `POST /v1/tickets/{key}/claim` | `claim` scope; `ttl_s` (60 to 7,200); `move_to` with `expected_version` (F2); WIP after the command | `claim_held`, `ticket_closed`, `wip_limit_reached`, `idle` | `claim.taken`; `claim.expired` or `.revoked`; `ticket.transitioned` |
| `claim.renew` | `POST /v1/claims/renew` | Holder; `tickets`; `progress` `{note, work, quiet_until}`; a plain renewal writes nothing | Per ticket: `not_holder`, `claim_lost`, `claim_expired`, `idle` | `claim.renewed` (progress only) |
| `claim.release` | `POST …/claim/release` | Holder; from an active state, a hand-off under this claim first; `park` | `not_holder`, `handoff_required` (`fix_call`: `handoff.write`), `park_needs_wait` | `claim.released` |
| `claim.takeover` | `POST …/claim/takeover` | A4's order: authority, expected id and version, holder health; `reason`, `force`, `resume` | `human_only`, `role_not_held`, `claim_changed`, `claim_held`, `idle`, `wip_limit_reached` | `claim.taken_over`, naming both identities |
| `claim.break` | `POST …/claim/break` | Floor; expected id and version; reason | `claim_changed` | `claim.broken` |
| `review.submit` | `POST /v1/tickets/{key}/reviews` | write; key; `verdict` (READY, NOT-READY), `body`, up to 20 numbered findings; one command | Entry refusals | `review.submitted`, `entry.appended` |
| `handoff.write` (changed) | 2d's `POST /v1/tickets/{key}/handoff` | The lease; `release` and `park` join its body beside `settle`, `summary` and `transition` (A4, F8), applied after the move; still all or nothing, with its version codes (R180) | `park_needs_wait`; claim refusals | Adds `claim.released` |
| `session.end` (changed) | Slice 1's | With a claim on an active ticket: refused unless `abandon: true` (recorded; stranded). Its spec declares no refusal today and gains these | `handoff_required` (`fix_call`: `handoff.write` with `release`) | `claim.revoked` |
| `ticket.transition`, `.update`, `summary.update` (changed) | As before | Stage 8: an agent's move, field or summary write on a claimed or active ticket needs the live claim. Into done or closed ends it (I17). `review_by_other` at stage 10. `claim_required` ranks with the refusals the mover can fix, before `items_unsettled` (R183 FC8's order) | `claim_required` (`fix_call`: `claim.take` with `move_to`), `not_holder`, `claim_lost`, `claim_expired`, `review_required` | Adds `claim.released` |
| `ticket.list` (changed) | As before | `claimed_by=`; `flag=`; `changed_since=` (ruling 11) beside 2d's `changed_since_seq`; `ready_for=me` in A7's groups (ruling 20), keeping 2d's order, `why` and R180's open-wait rule | `validation_failed` | — |
| `event.stream` (new) | `GET /v1/events/stream?after=PA:1131,PB:77` | 2c's `event.list` as a stream, with its filters (`addressed_to=me` among them); one workspace is the one-key case (ruling 15). A9: `id:` the cursor map; `Last-Event-ID` resumes; a comment every 15 s; closed within 1 s of a revocation; one of a credential's 4 open reads | `cursor_reset`, `rate_limited` | — |
| `view.list`, `.save`, `.delete` | `/v1/workspaces/{ws}/views[/{id}]` | Humans; version; `filter` (1 KB: filters, `changed_since`, lanes, sort); `shared` by admins | `too_many_views` | `view.saved`, `.deleted` |
| `notification.list` | `GET /v1/notifications` | Humans; C5's immediate set; `read_marker.set`'s existing scope `notify` | — | — |
| `security_event.list` | `GET /v1/security-events` | Operators, web; A3's stream, as `security_event` holds it | — | — |
| `snapshot.get?since_seq=` (changed) | 2d's | F6: `changed: {summary, items, waits, decisions}`, at most 300 bytes, 5 ids then a count, on the cut side | — | — |
| `item.cues` | `GET /v1/tickets/{key}/items/cues` | F6: design 14's deterministic extractor over the summary's notes, the current hand-off and later notes | — | — |
| `digest.get`, `snapshot.get`, `board.get`, `config.change` (changed) | As 2d | Claim parts in digest (ruling 18) and snapshot; holders, leases, flags and `agents` on the board; config (section 3), previewed by 2d's `config.validate` | `config_invalid` | As before |
| `connection.update_batch`, `.update`, `grant.create`, `enrolment.request` (changed) | As before | `claim` joins the permissions, listed beside `write`, which implies it at authorisation (R85c) | — | As before |

**System commands** (one each, as R48): the reaper every 15 s; `server.stopped`; `server.restarted` per workspace with live claims (A4); `clock.jumped` and the start-up clock check (G1); `ticket.unblocked` when a parked ticket's last wait closes.

**Notices** ride on every reply to a session token, `session.start`'s within its 1 KB (R178). Each reply carries at most one behind notice, about the most behind ticket, with a ready-made `ticket.transition` `fix_call` (R106); the `fix_call` sits in a field of its own when the 200 bytes cannot hold it (R109g #19).

**New codes:** appendix B's `409 claim_held`, `not_holder`, `claim_lost`, `claim_expired`, `idle`, `claim_changed` and `410 cursor_reset` (`docs/phase-1/api-reference.md:324` to `:329`, `:375`), none of them in `internal/problem/codes.go` yet; and this plan's `409 claim_required` and `422 review_required`, `park_needs_wait`, `too_many_views`. The CLI already exits 7 for `claim_lost`, `claim_expired`, `idle` and `not_holder` (`internal/cli/exit.go:47`). `wip_limit_reached`, `human_only`, `role_not_held`, `ticket_closed`, `handoff_required` and `rate_limited` exist. A13's 429s join the security-event stream, whose buckets are already one row per credential, code and minute (`internal/secevent/stream.go:50`).

## 3. Data model and migrations

| Table | Columns (beyond the conventions) | Indexes |
|---|---|---|
| `claim` | E2's columns in R113's names (`actor_id`, `connection_id`), including `work`, `quiet_until`, `run_started_at`, `run_active_at` (missing from the spike's table); `human`, `forced`, `resumed` | I5's unique (ws, ticket) where active; (ws, session, state); (state, `expires_at`) |
| `ticket` | `active_entered_at`, `substantive_at`, `substantive_by` (7.6), outside the version, if ruling 17 stores them; their "substantive" is 2d's one definition (R179 CB1-G3: a summary edit, an evidence or hand-off entry, the state's entry; never items, status entries or a remap, R176 B3-G1) | (ws, `substantive_at`) |
| `view` | `id` (`v_`), `owner`, `name`, `filter`, `shared` | Unique (ws, owner, name) |
| `session_seq` (2d's touch table, keyed by session and workspace) | `notice_seq` per workspace (ruling 16), flushed with `seq` by `seen`: a lost flush repeats a notice, never drops one | — |

**Config** gains `limits` (workspace, roles, agents), `timings` (A4's lease and idle limits, `run_gap`, staleness at 24 and 72 hours, a human's 8-hour claim) and `grants.claim_takeover`, absent fields reading as defaults (R36).

**Migrations,** from 11000 (R84b), above 2d's 08200 and 08201: `11000_claim.sql`, `11001_ticket_activity.sql`, `11002_view.sql`, `11003_session_notice.sql` (adds `notice_seq` to `session_seq`), `11004_activity_backfill.go` (fills `substantive_at` and `active_entered_at` from existing events, writing none, I1). 11001 and 11004 fall away if ruling 17 computes on read. No claim is invented (ruling 8). The release guard's `lastReleased` is 8105 (`internal/store/migrations/05_released_test.go:61`); the contract pins 2d's 08200 and 08201 by hash once 2d is released (R55), and the later steps (the find, proposals and GitHub steps) number above slice 3's (R143). **Checks:** claims replay their events; I5; one ending event per ended claim (I7); I9 per command; I17.

## 4. Guards and authority

| Rule | Test · guard |
|---|---|
| I5: the lock and the unique index, each alone sufficient | `TestClaimRace` · `claim_lock`, `claim_unique` |
| I6: only the holder renews, releases or writes under the claim | `TestOnlyHolderRenews` · `holder_check` |
| I7: expiry recorded once, at `expires_at`; an ended session's claim revoked | `TestExpiryOnce` · `expire_once`, `revoke_dead_session` |
| I8: runs and both idle clocks, A4's fake-clock script as written | `TestIdleRules` · `idle_progress`, `idle_no_change`, `run_continues` |
| I9: limits after the command, an ended claim left out | `TestClaimWIP` · `wip_workspace`, `wip_role`, `wip_agent` |
| I15 and the lease (4.1): summary, field, move and hand-off writes need the claim; notes, questions, evidence, findings and waits do not; humans never | `TestRequiresClaim` · `requires_claim`; `TestLeaseGuardsWrites` · `lease_writes` |
| `review_by_other`: a READY verdict from an actor with no claim since `active_entered_at` | `TestReviewByOther` · `review_by_other` |
| Takeover: authority, then `claim_changed`, then health; a human's claim only by a human; a `resume` whose old session is seen again is flagged forced | `TestTakeoverOrder` · `takeover_authority`, `takeover_health`, `takeover_resume_seen` |
| I17; session ends, revocations, sweeps and removals end claims in lock order | `TestEndsClaims` · `close_ends_claim`, `claim_end_lock_order` (identity's `end_lock_order`, `internal/identity/rows.go:21`, keeps guarding sessions' ends), `sweep_spares_holders` |
| Parking needs an open wait; the last close emits `ticket.unblocked`, and only then is the ticket ready (R180) | `TestParkAndUnblock` · `park_wait`, `unblocked_ready` |
| Restarts extend live claims; remaps never end or move one, and a remap is not work (R176 B3-G1) | `TestRestartExtends` · `restart_extend`; `TestRemapKeepsClaim` · `remap_claim` |
| The audience is the assignees and the holder together; owed-by, *Unblock* rows and the `holder` item owner take the holder in place of the assignees (R109g #5) | `TestHolderAudience` · `audience_holder`; `TestHolderOwes` · `owed_holder`, `item_holder` |
| R106's `claimed_unmoved` and F5's `items_untouched` join 2d's registry through `ticket.AddBehindReason`; `working_unmoved` counts only the assignee's or the holder's writes (R109g #21) | `TestBehindReasons` (extended) · `behind_flag`; `TestOneBehindNoticePerResponse` · `behind_notice` |
| F5's orphaned items: open items whose owner holds no claim on a ticket another session holds | `TestOrphanedItems` · `items_orphaned` |

**The ledger empties:** `TestPendingGuardsSlice3` replaces `TestPendingGuardsSlice2c` and pins `pending_guards` as `[]`: `requires_claim`, `review_by_other`, `wip` and `lease` (`internal/workflow/evaluate.go:193` to `:199`) become real, and `lease_pending` (`internal/ticket/summary.go:299`) goes with the lease. The field stays (v1 is additive). **Fail closed (R33):** `claim` implements `ticket`'s lease, `identity`'s claim ender, an audience function registered with `core.UseAudience`, and `wait`'s holder resolver; `app` wires them and refuses to start without any (`claim_hooks`). **Each guard named here** exists under its name with a test that is red without it, or the results map it to the guard that protects the same claim (R179 CB1-G15).

**The GitHub step's rules** land after slice 3 (R143). They never enter active states, so `requires_claim` never binds them; the lease does, and that step's re-anchor turns its refusals into its *Check* rows and R85b's notice.

**The soak races** claims, renewals against takeovers, the reaper against claims, session ends against claims (the spike's race), releases against takeovers, and parks against last waits closing.

## 5. Budgets

At the write limits (R14), in 2d's four test texts:

| Response | Budget | How it holds |
|---|---|---|
| Claims block, never cut | 2,350 bytes (`ClaimsReserve`, `internal/ticket/snapshot.go:17`): C1's row, 2,334 bytes in Latin under the old names (H4), measured again at the contract in the four texts with R113's names | Replaces `reserveClaims`'s reserve, never beside it. 2d measured the parts no cut reaches at the floor at 11,843 to 11,985 bytes against `SnapshotMin` − 2,350 = 11,986, so the block has no spare (RA3-G1). Its free text (progress notes, the work pointer, the end reason) is cut to its Latin size at the floor (R176 CB1-G1); an overrun cuts the block itself (progress notes 3 to 2, end reason to 60 characters), never 2c's or 2d's parts. `TestGoldenSizes3` and `TestSnapshotClaimsLine`, extended |
| Digest | 6,144 bytes (`DigestBudget`, `internal/identity/digest.go:20`) | 2d's floor measured 2,527 bytes; the room it left (about 2,300) holds `my_other_claims` and `lost_claims` (6 rows of 160 bytes, then a count) and a WIP line, placed by ruling 18 and measured in `TestDigestFitAtLimits` (inferred until then) |
| Notices | 200 bytes, inferred | Claim lost; idle warning with its stop time; decision superseded on, or answered `about` (R105), a held ticket; one behind notice (R106); F6's `items_untouched`, `items_changed` and cues; client version; then "+n". A behind notice's `fix_call` is measured; if it does not fit, it takes a field of its own (R109g #19) |
| `session.start`'s reply | 1 KB (R178) | Its notices fit within it; the digest stays its own read |
| Claim acknowledgements; `claim.renew` | 200 bytes; 1 KB, inferred | Renewed keys with one expiry; 4 failures, then a count |
| `claim_held`, `not_holder`, `idle` | 1.5 KB, inferred | `holder_health`; `who_can` cut last |
| Cards | 760 bytes (`CardBudget`, `internal/ticket/fit.go:24`; CM2D-G4) | At 760 a card at the write limits keeps 61 title characters beside `behind` and `fields_missing`. The holder, the lease and the flags as enums take more: ruling 22 |
| List rows; ready rows; `board.get`'s agents | 360; 434 (R182); 20 rows of 160, then a count, inferred | Holder and lease as enums; titles cut first; a `ready_for=me` row keeps its `why` |
| A `connection.list` row | 405 bytes (`ConnectionRowMax`, `internal/api/connection.go:74`), measured with six permissions | With `claim` a connection holds seven; the row is measured again by R181's method, and `ConnectionRowMax` becomes that measurement |
| `snapshot.get?since_seq`'s `changed` | 300 bytes, on the cut side | 5 ids, then a count (F6) |
| An `event.stream` frame | 2,048 bytes (`api.StreamFrameBudget`; R200, CM3-G7) | Measured at 50 workspaces: the `id:` line keeps the whole cursor map, since `Last-Event-ID` resumes from it |

**On screen,** C4 budgets the lease and flags line (left column, 32.5 of 36 lines). With 2d's "Not moved" notice under the header, the summary still starts within the first screen, first in the left column (R183 FC4); S8 (`e2e/25`) re-runs with the holder and lease line and the notice together.

## 6. UI

**The look is the blend.** Every screen below builds to the design round's pages in `docs/design/blend/`, drawn before B2 starts (the re-anchor section lists them). No page there draws a slice 3 surface yet. A drawn page is a layout spec (R121a): the build and its review check fidelity side by side, and where this section and a page differ, the page governs and the build records the gap. Phone first, only from the `web/src/ui` kit as built, theme tokens, 44-pixel targets; every signal has text or a shape beside colour.

- **Board.** The *Lanes* `Select` (`web/src/pages/Board.tsx:51`, today none, assignee and label, stored per browser) gains holder, the default for a workspace with claims, and team (the holder's acting role, else the assignees' role labels). Lane headers show "2/3 claims" in the warning tones. Cards show the holder ("impl-1 · box-b"), a lease ring with minutes as text, and badges: stale, unheld, stranded, idle holder, parked, self-reviewed, beside 2d's "Not moved" with its reason, so one card never shows one word for two things (R170). **The Agents strip:** a chip per agent ("impl-1 · 2/2 claims · 3 min ago") linking to its row on Team (R102); on a phone, one line ("4 agents · 5 claims").
- **Saved views.** A *View* `Select` and a filter bar with *Changed since* (a `Dialog` on a phone); *Save view*; admins may share; the URL carries it. Views are per workspace, so under the switcher's *All* the *View* select is disabled, saying "Pick a workspace to use saved views" (R109g #24).
- **Notifications.** A bell shares the app bar's one count (R83d, R102), which counts each waiting thing once; "Notifications, 3 new" is the list's heading, not a second badge. It opens C5's immediate set and failed sign-ins; rows act or link (a request or proposal links to its approve card and never approves in place, R92), and *Mark all read* clears them. A row that arrives live follows R175: it shows at once only when nothing would move under the pointer, else behind the "n new" pill (R183 FC5), with a polite `Toast`.
- **Ticket page.** The holder and the lease and flags line, under which 2d's "Not moved" notice keeps its place and the summary starts within the first screen (R183 FC4); *Claim*, *Release*, *Take over*, *Break claim* (each a `Dialog` with its reason) for those allowed; the newest progress notes and work pointer. The hand-off composer, which settles items and starts again after a hand-off (R183 B2-G15), gains *Release* and *Park* (disabled without an open wait, saying so). Its ready line (R169) names who picks the ticket up next under A7's groups.
- **Elsewhere.** Needs me gains *Review* and the new *Check* rows, each saying what happened, on what and why, and linking to where a person acts, as BAT-36's rows do; 2d's 24-hour `behind` row gains `claimed_unmoved` and `items_untouched`. The workflow editor gains a *Limits and timings* tab, previewed through `config.validate`. Server admin (`/admin`) gains a security section beside its workspaces (`/admin#security`); each account page, its sign-in activity. Team's grid (BAT-38) gains the `claim` permission beside `write`, shown as implied by it. The live mark follows one multi-workspace stream, falling back to `event.list`'s long-poll (ruling 14).

**The kit** has `Popover.tsx` (`web/src/ui/Popover.tsx`) and `Toast.tsx`; it gains `LeaseRing.tsx`, props documented (R52).

**Acceptance includes the screenshot pass** (every new state full, empty and at its caps; 1280×800 and 390×844 in Chromium, 1280×800 in WebKit; both themes; axe), then the critic loop on the owner's lenses (ease of use, coherency, polish, workflows, phone, accessibility), at most 3 rounds. The workflows critic walks: claim and park; take over an idle holder; break a claim; save a team-lane view; act on a notification; find stranded work.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`); acceptance is asserted as facts (rows, events, sequences, bytes).

| Fact | Test · guard |
|---|---|
| **S1.** 200 rounds per engine: one active row and one `claim.taken` a round, the rest `claim_held`, no 500; fails only with lock and index both off | `TestClaimRaceS1` · `claim_lock`, `claim_unique` |
| **S2.** box-b renewing box-a's claim: `not_holder`, row unchanged; taking over a healthy holder: `claim_held` unless forced; once box-a idles, `claim.taken_over` holds both identities, and box-a gets `claim_lost` and a notice | `TestCrossConnectionLeaseS2` · `holder_check`, `takeover_health`, `notice_claim_lost` |
| **S3.** A checkpoint and progress, then the client stops; past expiry (fake clock), exactly one `claim.expired` at `expires_at`, with holder, last progress and `handoff_exists`; a 20-minute server stop keeps live claims (G7) | `TestDeadAgentS3`, `TestRestartKeepsClaims` · `expire_once`, `restart_extend` |
| **S4.** A fresh session on box-b, history reads blocked, claims and completes a step that needs the chosen option's label from the snapshot alone; variants: no checkpoint; `impl-2` via `ready_for=me` | `TestResumeS4` · `snapshot_claims`, `ready_unheld` |
| **S6.** Long-poll and SSE clients get byte-identical text and comment within 2 s | `TestSSEMatchesLongPoll` · `sse_resume`, `sse_revoke` |
| **S8.** Holder and lease line at their limits; the 214-entry variant over 5 days (gap 23) | `e2e/25`, `e2e/36` re-run |
| Limits enforced on claiming and shown; an owner told of repeated failed sign-ins | `TestClaimWIP`, `e2e/101-lanes`; `TestSignInFailuresNotify` · `signin_notice` |
| R106 and F5, F6: a held ticket outside an active state is `claimed_unmoved`; one behind notice per response; untouched and orphaned items; `since_seq`; cues | `TestBehindReasons`, `TestOneBehindNoticePerResponse`, `TestItemsUntouched` (fake clock), `TestOrphanedItems`, `TestNoticeItemsChanged`, `TestSnapshotSinceSeq`, `TestCuesDeterministic` · `behind_flag`, `behind_notice`, `items_untouched`, `items_orphaned`, `notice_items_changed`, `snapshot_since`, `cues_extract` |

**Behaviour guards:** holders (`owed_holder`, `audience_holder`, `item_holder`); lists (`ready_groups`, `claimed_by`, `changed_since_time`, `changed_since_future`); `notices_fit`, `notify_set`, `view_owner`; operations (`rate_credential`, `rate_actor`, `clock_jumped`, `clock_behind`, `backup_first`, `stale_flags`).

**Golden sizes** cover section 5, extending 2d's `TestGoldenSizes2d`, `TestSnapshotClaimsLine` and `TestDigestFitAtLimits`. **Upgrade** (`TestUpgradeFrom2dWorld`, both engines, beside 2d's `TestUpgradeFromSlice4World`, with `2d-world.json` made by `scripts/make-upgrade-fixture.sh` from 2d's confirmed commit): the migrations; no event; section 3's defaults; active tickets unheld and in ready lists; an agent's summary edit there gets `claim_required`. **Earlier demos and specs** (R85d): every demo from `demo/slice-2a.sh` to `demo/slice-4.sh` and `demo/slice-2d.sh`, and every Playwright spec where an agent moves or edits an active ticket, claim first, so `check-all` keeps running them. **Playwright** (R84c, R103): `100-claims`, `101-lanes` (beside slice 1's `17-lanes`, which keeps today's three modes), `102-agents-strip`, `103-saved-views`, `104-notifications`, `105-takeover-break`, `106-park`, `107-security-page`, `108-claims-phone`, `109-sse-live`; `25-summary-first` and `36-decision-ticket` re-run. **The soak** (`tools/soak`) runs section 4's races beside 2d's, checking I5, I7, I9 and I17 each round.

**The load test** (`tools/load`; design 12, G12), pre-registered before any run:

- **Workload:** 50 agent sessions in two workspaces (plain renewals every 300 s, progress every 10 minutes, a write every 30 s, a feed each) and 10 humans (a board read every 20 s, a write a minute, an SSE stream each); 30 minutes per engine.
- **Pass:** no 5xx or `busy`; p99 writes ≤ 250 ms, reads ≤ 200 ms, feed delivery ≤ 2 s; reaper lag ≤ 30 s; plain renewals write no event; every check passes after.
- **Reported, not judged:** a ramp doubling writers until p99 passes 1 s, against the spike's 159 and 197 commits a second; bytes per 1,000 events (G12).
- **Where:** macOS, labelled "shared laptop", only outside timing holds; Linux on ubuntu-24.04 (ruling 13).

## 8. The demo

`demo/slice-3.sh [--engine sqlite|postgres] [--keep]`, cast as 2d's, with 60-second leases; each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | **Race:** box-a and box-b claim PA-7 (checkout flow) at once, 20 times | One winner a round |
| 2 | box-b renews box-a's claim, then tries a takeover | `not_holder`; `claim_held` |
| 3 | box-a records progress and a checkpoint; its renewal loop is **killed** (`kill -9`) | Progress in the snapshot |
| 4 | Wait past the lease and the reaper (**expire**) | One `claim.expired`, at `expires_at` |
| 5 | **Resume:** box-b claims and, from the snapshot alone, ticks the item, edits the summary, moves PA-7 | Each first time |
| 6 | box-b hands off with `release` and `park` on a wait `rev-1` closes | `ticket.unblocked`; first in `ready_for=me` |
| 7 | `impl-1` releases PA-8 unparked; `impl-2` claims it from `ready_for=me` | Claimed |
| 8 | An agent limit of 2; a third claim; `lead` breaks one | `wip_limit_reached`; `claim_lost`, a notice |
| 9 | `impl-1` reviews its own PA-9, then `rev-1` does | `review_required`; moved |
| 10 | SSE and long-poll clients see `lead`'s answer; six failed sign-ins; a 60 s server stop; `audit verify` | Byte-identical within 2 s; a notice; claims kept; "demo passed" |

`--keep` leaves stranded, parked and idle-held tickets. S2's MCP check waits for slice 5.

## 9. README

Status "slice 3". New sections: claiming (`baton call claim.take PA-7 --ttl-s 900 --move-to in-progress`) and renewing; release, park, takeover and break; limits and timings; `ready_for=me`; SSE; notices, views and notifications; rate limits and restarts; rotating a session that holds claims (`baton session start --rotate`). **Upgrading:** back up, `migrate --plan`, `migrate`, `audit verify`; tickets in progress arrive unheld, and agents must claim them before editing or moving them.

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Claims server** | `internal/api`, `problem`, `registry`, `core`, `workflow`, `ticket`, `entry`, `wait`, `workspace`, `identity`, `cli`, `client`, `app`, `apitest` (but B3's files); new `internal/claim`, seeded from the spike; the migrations; `api/openapi.json`; `schema.d.ts` | **First, a compiling contract commit:** specs, codes, config, the interfaces below as fail-closed stubs, migrations and pins, the claims block measured, OpenAPI and types, both operation tables. **Then** the server side of sections 2 to 5, and the CLI rotation |
| **B2 UI** | `web/` except `schema.d.ts` | After the design round: section 6, the Playwright specs, the screenshot pass; Team's grid and its `claim` column |
| **B3 Feed, notices, operations** | `internal/feed`, `digest`, `needs`, `seen`, `secevent`, `httpapi`, `item` (F5, F6); new `notice`, `view`, `ratelimit`, `restart`; `tools/load`, `tools/soak` | After the contract: the stream, notices, notifications, views, rate limits, restart, clock, security list, the digest's claim parts, F5 and F6 |
| **Integration** | `upgrade_test.go`, `testdata/`; `scripts/`; the demos; `README.md`; the results | After B1 and B3: the fixture from 2d's confirmed commit; earlier demos and specs claiming first (R85d); `demo/slice-3.sh` in `check-all`; the soak's races at a short count on both engines; the load test's pre-registration |

**The stages, as 2d's** (each lane stops at its context cap with a `STATUS.md`, and a fresh lane continues from it):
1. **The design round** (section 6), ruled, and the pages shown to the owner.
2. **The contract** (B1): one compiling commit with specs, codes, config, the interfaces below as fail-closed stubs, migrations and pins, OpenAPI and types, both operation tables; a fail-open parameter is refused until it is built (R173).
3. **The contract measurements:** section 5's budgets and R84d's three, each with its verdict; overruns go to the coordinator.
4. **The builders** B1, B3, then B2, with light checks, each behavioural claim with a test that is red without it.
5. **The integration lane**, which runs the soak's races at a short count and adds the demo to `check-all`.
6. **The full check:** `phase-2-build` with 2d confirmed is merged in first; `check-all` runs the soak at 1,000 rounds and every demo on both engines, the full Playwright run and the load test, one heavy run at a time (R143).
7. **Review rounds** and their folds; small items applied by the reviewer.
8. **A fresh confirmation** on the merged tip.

**Fixed interfaces** (changed only through the coordinator; 2c's, slice 4's and 2d's stand as built):

```go
type api.Holder struct{ ClaimID, Session, Actor, Connection, Role string; ExpiresAt int64; Human bool }
type HolderFunc func(c *core.Cmd, ticketID string) (*api.Holder, error)

// claim (B1), inside the caller's transaction
func Live(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.Holder, error)
func Require(c *core.Cmd, t *ticket.Ref, write string) error                 // stage 8
func EndForSessions(c *core.Cmd, sessions []string, why string) (int, error) // A4's ended sessions
func ExtendAll(c *core.Cmd, start int64) (int, error)                        // server.restarted

// app wires these; each package refuses to start unset
ticket.UseClaims(s ticket.ClaimSource) // Require, Live, EndOnClose
identity.UseClaimEnder(claim.EndForSessions)
core.UseAudience("claim", f core.AudienceFunc) // the holder beside "ticket"'s assignees
wait.UseHolder(f HolderFunc)                    // OwedFor and holder items
wait.OnLastClosed(f func(c *core.Cmd, t *ticket.Ref, parkedBy string) error)
ticket.AddBehindReason(r ticket.BehindReason)  // claimed_unmoved, items_untouched

// notice (B3), read by httpapi for each session-token reply
func For(ctx context.Context, q store.Queryer, s identity.SessionRef, budget int) ([]string, error)
```

**New edges:** `claim → ticket, wait, api, core`; `notice → claim, decision, secevent, identity`; `digest`, `needs`, `feed → claim`; never the reverse. Later migrations go above these.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| The claims block meets a full never-cut set | Measured (C1) and again under R113's names in four texts; 2d's reserve, whose floor has 1 byte to spare in the six-byte text; the block cuts itself first |
| The card's 760 bytes cannot hold the holder, the lease and the flags | Measured at the contract; ruling 22 |
| The design round delays B2 | B1 and B3 build on the contract while the round runs; B2 starts on the pages |
| 2d changes after this re-anchor | The contract reconciles with 2d's confirmed commit and its results before it writes a line |
| The port drifts from the spike's proven races | Its tests ported first |
| The owner's tickets in progress lose their implied owner | Unheld, flagged, in ready lists; the upgrade tried on a copy (O4) |
| Notices and the bell become noise | C5's immediate set; 200 bytes |
| The load test disturbs another session's timings | Local runs only outside holds |

B1's contract is the critical path. **Cut lines, in order:** shared views; the security page (its read stays); G5's backup (documented by hand); the UI on SSE (the long-poll stays; the API ships); WebKit runs. **Never cut:** claims and guards, S1 to S4, the SSE API, notices, team lanes, personal views, the bell, the load test.

## 12. Rulings needed

Each has the default this plan builds.

1. **Re-anchor (as R56)** at 2d's confirmed commit: pin its migration, port the spike's claim code and tests, measure the never-cut set with claims.
2. **The claims block** is C1's measured 2,350 bytes, never cut; an overrun cuts the block, never 2c's or 2d's parts.
3. **Claim limits count agent claims only** (the brief's limit per agent; roles by acting role), and nobody confirms past them. Humans' claims are shown, not counted.
4. **Human claims** are taken on the web, held 8 hours by the session and renewed by the human's writes, with no idle limit.
5. **`review_by_other`** reads `review.submit`'s verdicts (a `review` entry and its findings). It binds everyone; a human on the web may confirm past it, recorded and badged "self-reviewed".
6. **Codes:** `409 claim_required`, with a `fix_call` to `claim.take` with `move_to`; `422 review_required`, `park_needs_wait`, `too_many_views`.
7. **Holders replace assignees** wherever 2c let them stand in: a ticket wait's owed-by, *Unblock* rows, the `holder` item owner. In the audience the holder joins the assignees (R109g #5). Unheld tickets keep their assignees; parked ones add the parker.
8. **Upgrade:** no claim is invented, so active tickets arrive unheld; config defaults are no limits, A4's timings and `claim_takeover: [coordinator]`.
9. **Notices** derive on read from the audience and claim state since the session's `notice_seq`, at least once. **UI notifications** are C5's immediate set, in the app only; five failed sign-ins in an hour from unknown addresses reach the next sign-in and the bell.
10. **Saved views** are commands with events, for humans, 50 per person per workspace, personal unless an admin shares them.
11. **`changed_since=`** takes an RFC 3339 time, resolved under server time to the first sequence at or after it and echoed as `resolved_seq`; a future time is refused.
12. **Remaps keep claims** (2d's open item): a remap never ends or moves a claim; the holder is told.
13. **The Linux load test** is a new input of the manual check-all workflow (O2, R58), started by hand. C's 4 bytes a token stays assumed unless measured offline.
14. **SSE in the UI:** one multi-workspace stream, falling back to `event.list`'s long-poll after two failures.

Rulings 15 to 23 come from the re-anchor on 2d as built. Each states its options and the default this plan builds.

15. **The stream's operation.** One operation maps to one route (2c's ruling 19), and `event.list` holds the multi-workspace read. Options: (a) one new `event.stream` at `GET /v1/events/stream?after=PA:n,PB:m`, with `event.list`'s filters, a single workspace being the one-key case; (b) two streams, one per workspace beside `event.read` and one over `event.list`. *Default (a):* the UI and `baton wait` use one stream (ruling 14), and each open stream counts as one of a credential's 4 open reads.
16. **Where `notice_seq` lives.** 2d's `session_seq` is a touch table keyed by session and workspace. Options: (a) a `notice_seq` column on it, flushed with `seq` by `seen`; (b) a touch table of its own. *Default (a):* notices derive per workspace from that workspace's audience, so one key fits both, and one flush serves both.
17. **Activity stored or computed.** 2d computes "the newest substantive change" on read (R179 CB1-G3). Options: (a) store `substantive_at`, `substantive_by` and `active_entered_at` on `ticket` with a backfill (11001, 11004), checked against the computed value; (b) compute on read as 2d does, with one definition. *Default (b):* the contract measures `board.get` at 2,000 tickets with the staleness flags computed; it stores them only if that read passes its budget.
18. **The digest's claim parts.** Options: (a) one part, `lost_claims` then `my_other_claims`, second in R170's order (after answers, before behind), keeping its first row, count and call like the others, with the WIP line in the header, never cut; (b) both in the header, never cut. *Default (a):* a lost claim is the first thing to act on after an answer, and the header stays small.
19. **The `holder` item owner's spelling.** An owner is a handle or `role:<label>` (`internal/api/item.go:58`), and `holder` is a valid handle; only `me` and `system` are reserved (`internal/identity/account.go:30`). Options: (a) reserve `holder`, where an operator's existing actor of that name keeps it and makes the owner ambiguous on that server; (b) a form outside the handle pattern, such as `ticket:holder`, beside `role:<label>`. *Default (b):* no existing name on any operator's server collides (R147).
20. **A7's groups in `ready_for=me`.** 2d lists work in hand, then ready work, with no open wait in either (R180). *Default:* three groups in this order: work this session holds; active work nobody holds that was handed off to the caller's role or parked by it, its wait closed; then 2d's ready work. A ticket another session holds is never ready for the caller. The ready row's 434 bytes are measured again.
21. **Slice 3's flags beside "Not moved".** Options: (a) stale, unheld, stranded, idle holder and parked as flags of their own on the flags line, with only `claimed_unmoved` and `items_untouched` as behind reasons; (b) every one of them a behind reason. *Default (a):* "Not moved" means the state disagrees with the work (R106), and one card never shows one word for two things (R170).
22. **The card's budget.** At 760 bytes a card keeps 61 title characters beside 2d's members; the holder, the lease and the flags take more. Options: (a) measure at the contract and raise the budget to the smallest that keeps 61 title characters with every member at its longest, with an owner-sync row (R84d), as CM2D-G4 did; (b) keep 760 and cut the title first. *Default (a).*
23. **Playwright past ten specs.** Slice 3 has 100 to 109; 110 to 113 are taken. *Default:* a further case extends one of slice 3's ten specs; a new spec, if one is unavoidable, takes the next free number above 113, recorded in the results.

## Coordinator rulings (2026-10-12, advisor checked)

**R79.** The 14 rulings in section 12 are accepted with their defaults, with these points:
- **Ruling 3 departs from the design.** Human claims are shown but not counted against claim limits, while R34 and design 4.2 count claims. The contract edits design 4.2 in place to say what holds (R114b).
- **Ruling 8 is visible to the owner.** After the upgrade, active tickets have no holder and agents must claim before editing. It is logged in owner-sync when slice 3 lands.
- **Ruling 13 is sharpened.** Agents never dispatch GitHub Actions workflows; the owner may. Linux is measured locally, in a Docker container started from a clean base image, so the acceptance path depends on no owner action.

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [consistency review](plan-consistency-review.md) and the [tracking evaluation](agent-tracking-evaluation.md).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. 2d took 68 to 74; BAT-38 took p37 and the hotfixes 110 to 113, so slice 3's range is exactly ten (ruling 23). **Rulings since this plan:** R91 to R109, mapped in [rulings-to-plans.md](rulings-to-plans.md), with the map's 26 conflicts accepted (R109g); R143 to R183 through the re-anchor section. **Names (R113, 2026-10-16):** this plan takes the [rename step](rename-step-plan.md)'s names at its contract (R82): its section 2's map and its table of names for later slices (2.0b, ruling 29), such as `claim.actor_id` and `claim.connection_id`, `api.Holder`'s `Actor` and `Connection`, the digest's `my_other_claims`, `limits.agents`, `wip_agent` and `rate_actor`.
